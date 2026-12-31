// SPDX-License-Identifier: MIT

// Command reference rebuilds the sp1_three_contracts.py campaign from the
// historical Ethereum calldata and executes three solc artifacts in geth.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"slices"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
)

type address = common.Address
type row struct {
	Kind, Tx, Failure           string
	Values, Seal, Result, State []byte
	Hops                        int
	Frozen                      bool
}
type campaign struct {
	Creator, Verifier, Gateway, Consumer address
	Key, Hash, Added, Frozen             []byte
	Rows                                 []row
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, where string) {
	if !ok {
		panic(where)
	}
}
func read(path string) []byte     { data, err := os.ReadFile(path); check(err); return data }
func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
func selector(sig string) []byte  { return crypto.Keccak256([]byte(sig))[:4] }
func word(n int) []byte           { return common.LeftPadBytes(big.NewInt(int64(n)).Bytes(), 32) }
func pad(a address) []byte        { return common.LeftPadBytes(a[:], 32) }
func pairABI() abi.Arguments {
	b, err := abi.NewType("bytes", "", nil)
	check(err)
	return abi.Arguments{{Type: b}, {Type: b}}
}
func encodePair(values, seal []byte) []byte {
	data, err := pairABI().Pack(values, seal)
	check(err)
	return data
}
func (c *campaign) collect(path string) {
	var input struct {
		Address      address
		Dependencies []struct {
			Addr address
			Dir  string
		} `json:"ctor_deps"`
		Txns []struct {
			Hash  string
			Input hexutil.Bytes
			OK    bool `json:"hist_ok"`
		}
	}
	check(json.Unmarshal(read(path), &input))
	require(input.Address == common.HexToAddress("397a5f7f3dbd538f23de225b51f532c34448da9b"), "gateway identity")
	found := false
	for _, d := range input.Dependencies {
		if d.Dir == "deps/dep_b69f2584" && d.Addr == common.HexToAddress("b69f2584cbcff99a58c4e7002e8b89af54a6f4e2") {
			found = true
		}
	}
	require(found, "verifier identity")
	keyType, err := abi.NewType("bytes32", "", nil)
	check(err)
	args := append(abi.Arguments{{Type: keyType}}, pairABI()...)
	seen := map[string]bool{}
	for _, t := range input.Txns {
		if !bytes.HasPrefix(t.Input, selector("verifyProof(bytes32,bytes,bytes)")) {
			continue
		}
		decoded, err := args.Unpack(t.Input[4:])
		check(err)
		canonical, err := args.Pack(decoded...)
		check(err)
		require(bytes.Equal(canonical, t.Input[4:]) && t.OK && len(t.Hash) == 66 && !seen[t.Hash], "invalid historical input")
		seen[t.Hash] = true
		key := decoded[0].([32]byte)
		if c.Key == nil {
			c.Key = key[:]
		}
		seal := decoded[2].([]byte)
		require(bytes.Equal(key[:], c.Key) && len(seal) == 356 && bytes.Equal(seal[:4], common.FromHex("4388a21c")), "unexpected SP1 revision or key")
		c.Rows = append(c.Rows, row{Kind: "historical", Tx: t.Hash, Values: decoded[1].([]byte), Seal: seal, Hops: 2})
	}
	require(len(c.Rows) == 24, "missing historical proofs")
	last := c.Rows[23]
	change := func(kind, failure string, hops int, edit func(*row)) {
		r := last
		r.Kind = kind
		r.Failure = failure
		r.Hops = hops
		r.Values = bytes.Clone(last.Values)
		r.Seal = bytes.Clone(last.Seal)
		edit(&r)
		c.Rows = append(c.Rows, r)
	}
	change("changed-public-values", "ProofInvalid", 2, func(r *row) { r.Values[0] ^= 1 })
	change("unknown-verifier-selector", "RouteNotFound", 1, func(r *row) { copy(r.Seal, common.FromHex("ffffffff")) })
	change("truncated-proof", "truncated proof", 2, func(r *row) { r.Seal = r.Seal[:len(r.Seal)-1] })
	change("valid-proof-after-rejections", "", 2, func(*row) {})
	// Additional controls are deliberately outside the 28-call campaign.
	change("exit", "InvalidExitCode", 2, func(r *row) { r.Seal[35] = 1 })
	change("root", "InvalidVkRoot", 2, func(r *row) { r.Seal[36] ^= 1 })
	change("frozen", "RouteIsFrozen", 1, func(r *row) { r.Frozen = true })
}

type engine struct {
	*campaign
	cfg       runtime.Config
	serial    int
	hops      []address
	selfCalls int
}

func (e *engine) finish() {
	e.cfg.State.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
	e.cfg.BlockNumber.Add(e.cfg.BlockNumber, big.NewInt(1))
	e.cfg.Time++
}
func (e *engine) deploy(name string, nonce uint64, args ...[]byte) address {
	e.cfg.State.SetNonce(e.Creator, nonce, 0)
	_, a, _, err := runtime.Create(join(read(name+".bin"), join(args...)), &e.cfg)
	check(err)
	require(a == crypto.CreateAddress(e.Creator, nonce), name+" create")
	e.finish()
	return a
}
func (e *engine) execute(to address, data, expectedError []byte) ([]byte, []*types.Log) {
	e.serial++
	e.hops = nil
	e.selfCalls = 0
	id := common.BytesToHash(word(e.serial))
	e.cfg.State.SetTxContext(id, e.serial, 0)
	result, _, err := runtime.Call(to, data, &e.cfg)
	logs := e.cfg.State.GetLogs(id, e.cfg.BlockNumber.Uint64(), common.Hash{}, e.cfg.Time)
	if expectedError == nil {
		check(err)
	} else {
		if err != vm.ErrExecutionReverted || !bytes.Equal(result, expectedError) || len(logs) != 0 {
			panic(fmt.Sprintf("call %d got %v %x want revert %x", e.serial, err, result, expectedError))
		}
	}
	e.finish()
	return result, logs
}
func (e *engine) view(to address, data []byte) []byte {
	result, logs := e.execute(to, data, nil)
	require(len(logs) == 0, "unexpected view event")
	return result
}
func (e *engine) admin(sig, event string, param []byte) []byte {
	result, logs := e.execute(e.Gateway, join(selector(sig), param), nil)
	require(len(result) == 0 && len(logs) == 1 && logs[0].Address == e.Gateway, "route event count")
	log := logs[0]
	topic := crypto.Keccak256Hash([]byte(event + "(bytes4,address)"))
	require(slices.Equal(log.Topics, []common.Hash{topic}) && bytes.Equal(log.Data, join(common.RightPadBytes(e.Hash[:4], 32), pad(e.Verifier))), "route event")
	return join(topic[:], log.Data)
}
func (r row) expectedError() []byte {
	switch r.Failure {
	case "":
		return nil
	case "truncated proof":
		return []byte{}
	case "RouteNotFound", "RouteIsFrozen":
		return join(selector(r.Failure+"(bytes4)"), common.RightPadBytes(r.Seal[:4], 32))
	default:
		return selector(r.Failure + "()")
	}
}
func (e *engine) replay() {
	e.Verifier = e.deploy("verifier", 0)
	e.Gateway = e.deploy("gateway", 1, pad(e.Creator))
	e.Hash = e.view(e.Verifier, selector("VERIFIER_HASH()"))
	require(len(e.Hash) == 32 && bytes.Equal(e.Hash[:4], e.Rows[0].Seal[:4]), "hash")
	e.Added = e.admin("addRoute(address)", "RouteAdded", pad(e.Verifier))
	require(slices.Equal(e.hops, []address{e.Verifier}), "registration must ask verifier")
	e.Consumer = e.deploy("consumer", 3, pad(e.Gateway), e.Key)
	e.execute(e.Gateway, join(selector("addRoute(address)"), pad(e.Verifier)), join(selector("RouteAlreadyExists(address)"), pad(e.Verifier)))
	route := common.RightPadBytes(e.Hash[:4], 32)
	count := 0
	var digest [32]byte
	for i := range e.Rows {
		r := &e.Rows[i]
		if r.Frozen {
			e.Frozen = e.admin("freezeRoute(bytes4)", "RouteFrozen", route)
			e.execute(e.Gateway, join(selector("freezeRoute(bytes4)"), route), r.expectedError())
		}
		input := join(selector("submitProof(bytes,bytes)"), encodePair(r.Values, r.Seal))
		result, logs := e.execute(e.Consumer, input, r.expectedError())
		require(len(logs) == 0, "submission logs")
		expectedSelf := 0
		if r.Failure == "" || r.Failure == "ProofInvalid" {
			expectedSelf = 1
		}
		require(e.selfCalls == expectedSelf, r.Kind+" verifier self-call")
		require(slices.Equal(e.hops, []address{e.Gateway, e.Verifier}[:r.Hops]), r.Kind+" trace")
		if r.Failure == "" {
			count++
			digest = sha256.Sum256(r.Values)
			require(bytes.Equal(digest[:], result), "digest")
			r.Result = result
		}
		r.State = e.view(e.Consumer, selector("state()"))
		require(bytes.Equal(r.State, join(word(count), digest[:])), r.Kind+" rollback")
		got := e.view(e.Consumer, join(selector("routeStatus(bytes4)"), route))
		flag := 0
		if r.Frozen {
			flag = 1
		}
		require(bytes.Equal(got, join(pad(e.Verifier), word(flag))), "route status")
	}
	require(count == 25, "wrong acceptance count")
}
func main() {
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	check(err)
	// Public address of the synthetic campaign creator. No key is required.
	c := &campaign{Creator: common.HexToAddress("19e7e376e7c213b7e7e7e46cc70a5dd086daff2a")}
	c.collect(os.Args[1])
	e := engine{campaign: c, cfg: runtime.Config{Origin: c.Creator, State: db, GasLimit: 15_000_000, BlockNumber: big.NewInt(1), Time: 1_780_000_000}}
	e.cfg.EVMConfig.Tracer = &tracing.Hooks{OnEnter: func(depth int, typ byte, from, to address, input []byte, gas uint64, value *big.Int) {
		if depth > 0 && from == c.Verifier && to == c.Verifier {
			require(bytes.HasPrefix(input, selector("verifyProof(uint256[8],uint256[5])")), "unexpected verifier self-call")
			e.selfCalls++
		}
		if depth > 0 && ((from == c.Consumer && to == c.Gateway) || (from == c.Gateway && to == c.Verifier)) {
			e.hops = append(e.hops, to)
		}
	}}
	e.replay()
	if len(os.Args) == 3 {
		e.inherited(os.Args[2])
	}
	check(json.NewEncoder(os.Stdout).Encode(c))
}

// inherited exercises the public Verifier methods that the historical
// gateway never invokes directly. Keep these observations separate so the
// pinned 28-call campaign and its digest remain unchanged.
func (e *engine) inherited(path string) {
	require(bytes.Equal(e.view(e.Consumer, selector("gateway()")), pad(e.Gateway)), "gateway getter")
	require(bytes.Equal(e.view(e.Consumer, selector("programVKey()")), e.Key), "programVKey getter")
	const (
		compress = "compressProof(uint256[8])"
		raw      = "verifyProof(uint256[8],uint256[5])"
		packed   = "verifyCompressedProof(uint256[4],uint256[5])"
	)
	type observation struct {
		Signature, Failure string
		Args               [][]byte
		Result             []byte
	}
	var calls []observation
	observe := func(sig, failure string, args ...[]byte) []byte {
		var expected []byte
		if failure != "" {
			expected = selector(failure + "()")
		}
		result, logs := e.execute(e.Verifier, join(selector(sig), join(args...)), expected)
		require(len(logs) == 0, "unexpected proof log")
		if failure != "" {
			result = nil
		} else if sig == compress {
			require(len(result) == 128, "compressed proof length")
		} else {
			require(len(result) == 0, "proof return")
		}
		calls = append(calls, observation{sig, failure, args, result})
		return result
	}
	for i, r := range e.Rows[:24] {
		digest := sha256.Sum256(r.Values)
		digest[0] &= 31
		inputs := join(e.Key, digest[:], r.Seal[4:100])
		proof := r.Seal[100:]
		observe(raw, "", proof, inputs)
		compressed := observe(compress, "", proof)
		observe(packed, "", compressed, inputs)
		if i != 0 {
			continue
		}
		zeros := make([]byte, 256)
		infinity := observe(compress, "", zeros)
		require(bytes.Equal(infinity, zeros[:128]), "infinity")
		observe(packed, "ProofInvalid", infinity, inputs)
		change := func(value []byte, at int, mask byte) []byte {
			v := bytes.Clone(value)
			v[at] ^= mask
			return v
		}
		// Exercise each infinity branch independently and a malformed point
		// in each of A, B and C supplied directly to the pairing check.
		for _, span := range [][2]int{{0, 64}, {64, 192}, {192, 256}} {
			partial := bytes.Clone(proof)
			clear(partial[span[0]:span[1]])
			c := observe(compress, "", partial)
			observe(packed, "ProofInvalid", c, inputs)
			observe(raw, "ProofInvalid", change(proof, span[1]-1, 1), inputs)
		}
		// Flip G1 A, G2, or G1 C signs independently and corrupt the G2 hint.
		for _, index := range []int{31, 95, 127} {
			observe(packed, "ProofInvalid", change(compressed, index, 1), inputs)
		}
		observe(packed, "ProofInvalid", change(compressed, 95, 2), inputs)
		observe(compress, "ProofInvalid", change(proof, 63, 1))
		observe(compress, "ProofInvalid", change(proof, 159, 1))
		modulus := common.FromHex("30644e72e131a029b85045b68181585d97816a916871ca8d3c208c16d87cfd47")
		observe(compress, "ProofInvalid", join(modulus, proof[32:]))
		observe(packed, "ProofInvalid", join(compressed[:32], modulus, compressed[64:]), inputs)
		order := common.FromHex("30644e72e131a029b85045b68181585d2833e84879b9709143e1f593f0000001")
		for j := range 5 {
			bad := bytes.Clone(inputs)
			copy(bad[32*j:], order)
			observe(raw, "PublicInputNotInField", proof, bad)
			observe(packed, "PublicInputNotInField", compressed, bad)
		}
		observe(raw, "ProofInvalid", proof, change(inputs, 63, 1))
	}
	out, err := json.Marshal(calls)
	check(err)
	check(os.WriteFile(path, out, 0600))
}
