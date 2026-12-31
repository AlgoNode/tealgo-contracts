// SPDX-License-Identifier: Apache-2.0
// Quotes Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial
// Limited and Copyright 2024 Circle Internet Group, Inc. See NOTICES.
// License: Apache-2.0, see LICENSE.

// Command reference replays the frozen Ethereum roots in a private geth StateDB.
// The output is a comparison oracle. Only call inputs are sent to the AVM app.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
)

type address = common.Address
type root struct {
	Hash           common.Hash
	From, To       address
	Block, Pos, Ts uint64
	Input          hexutil.Bytes
	OK             bool
}
type record struct {
	Index                        int
	Kind, Tx, Reason             string
	Block                        uint64
	Sender, Target, Data, Return []byte
	Logs                         [][]byte
	Boxes                        map[string][]byte
}
type engine struct {
	cfg        runtime.Config
	interfaces map[address]abi.ABI
	t, m, b, u address
	version    int
	serial     int
	emit       *json.Encoder
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read(path string) []byte { b, err := os.ReadFile(path); check(err); return b }
func load(path string, v any) { check(json.Unmarshal(read(path), v)) }
func join(b ...[]byte) []byte { return bytes.Join(b, nil) }
func pad(a address) []byte    { return common.LeftPadBytes(a[:], 32) }
func num(n int) []byte        { return common.LeftPadBytes(big.NewInt(int64(n)).Bytes(), 32) }
func call(sig string, args ...[]byte) []byte {
	return join(crypto.Keccak256([]byte(sig))[:4], join(args...))
}
func (e *engine) must(from, to address, input []byte) []byte {
	e.cfg.Origin = from
	out, _, err := runtime.Call(to, input, &e.cfg)
	if err != nil {
		reason, _ := abi.UnpackRevert(out)
		panic(fmt.Sprintf("%s %x: %v %s", to, input[:min(4, len(input))], err, reason))
	}
	return out
}
func (e *engine) deploy(dir, name string, from, to address, args ...[]byte) {
	if !strings.HasSuffix(name, "-Message") {
		iface, err := abi.JSON(bytes.NewReader(read(filepath.Join(dir, name+".abi"))))
		check(err)
		e.interfaces[to] = iface
	}
	// Execute init code at the historical home so constructor writes and
	// immutable references survive installation of the returned runtime.
	db := e.cfg.State
	db.SetCode(to, join(read(filepath.Join(dir, name+".bin")), join(args...)), 0)
	code := e.must(from, to, nil)
	if len(code) == 0 {
		panic(name)
	}
	db.SetCode(to, code, 0)
	db.SetNonce(to, 1, 0)
}
func start(dir, history string, version, domain int) *engine {
	db, err := state.New(common.Hash{}, state.NewDatabaseForTesting())
	check(err)
	e := &engine{interfaces: make(map[address]abi.ABI), cfg: runtime.Config{State: db, GasLimit: 30_000_000, Time: 1, BlockNumber: big.NewInt(1)}, version: version, emit: json.NewEncoder(os.Stdout)}
	e.u = common.HexToAddress("a0b86991c6218b36c1d19d4a2e9eb0ce3606eb48")
	e.deploy(dir, "StubERC20", address{}, e.u)
	var config []byte
	if version == 1 {
		e.deploy(dir, "transmitter-Message", address{}, common.HexToAddress("1001"))
		e.deploy(dir, "messenger-Message", address{}, common.HexToAddress("1002"))
		homes := []*address{&e.t, &e.m, &e.b}
		names := []string{"MessageTransmitter", "TokenMessenger", "TokenMinter"}
		var owners, args [][]byte
		for i, name := range []string{"transmitter", "messenger", "minter"} {
			var v struct {
				Address  address
				Creation struct{ Creator address }
				Args     string `json:"ctor_args_hex"`
			}
			load(filepath.Join(history, "cases", "cd_cctp_"+name, "case.json"), &v)
			*homes[i] = v.Address
			a := common.FromHex(v.Args)
			if i == 0 {
				copy(a, num(domain))
			}
			e.deploy(dir, names[i], v.Creation.Creator, v.Address, a)
			owners = append(owners, pad(v.Creation.Creator))
			args = append(args, a)
		}
		config = join(join(owners...), owners[0], args[0][32:64], args[2])
	} else {
		var cfg struct {
			Cases map[string]struct{ Address address }
			Init  []struct {
				Sig  string
				Args []json.RawMessage
			} `json:"init_calls"`
		}
		load(filepath.Join(history, "joint_config_v2.json"), &cfg)
		e.t = cfg.Cases["cctp2_transmitter"].Address
		e.m = cfg.Cases["cctp2_messenger"].Address
		e.b = cfg.Cases["cctp2_minter"].Address
		type dep struct {
			A address `json:"__dep__"`
		}
		role := func(i, j int) []byte {
			var d dep
			check(json.Unmarshal(cfg.Init[i].Args[j], &d))
			return pad(d.A)
		}
		var signers []dep
		check(json.Unmarshal(cfg.Init[0].Args[4], &signers))
		factory := common.HexToAddress("e7b84d8846c96bb83155da5537625c75e42d6e42")
		e.deploy(dir, "MessageTransmitterV2", factory, e.t, num(domain), num(1))
		e.deploy(dir, "TokenMessengerV2", factory, e.m, pad(e.t), num(1))
		e.deploy(dir, "TokenMinterV2", factory, e.b, pad(factory))
		// ABI heads followed by the two-element dynamic arrays in the pinned initializer.
		e.must(factory, e.t, call(cfg.Init[0].Sig, role(0, 0), role(0, 1), role(0, 2), role(0, 3),
			num(224), num(2), num(8192), num(2), pad(signers[0].A), pad(signers[1].A)))
		e.must(factory, e.m, call(cfg.Init[1].Sig, role(1, 0), role(1, 1), role(1, 2), role(1, 3), role(1, 4),
			num(224), num(320), num(2), num(1), num(6), num(2), pad(e.m), pad(e.m)))
		for i := 2; i <= 3; i++ {
			e.must(factory, e.b, call(cfg.Init[i].Sig, role(i, 0)))
		}
		config = join(role(0, 0), role(1, 0), pad(factory), role(0, 3), pad(signers[0].A),
			role(2, 0), role(3, 0), pad(signers[1].A), role(1, 2), role(0, 1), role(0, 2), role(1, 1), role(1, 3))
	}
	db.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
	r := record{Index: -1, Kind: "configure", Block: uint64(domain), Data: join(num(version-1), pad(e.t), pad(e.m), pad(e.b), config)}
	e.observe(&r)
	check(e.emit.Encode(r))
	return e
}

// Reject a fixture if any selector, argument width or dynamic offset does
// not round-trip through the compiled ABI of the actual target.
func validateCalldata(iface *abi.ABI, data []byte) error {
	method, err := iface.MethodById(data)
	if err != nil {
		return err
	}
	values, err := method.Inputs.Unpack(data[4:])
	if err != nil {
		return err
	}
	encoded, err := method.Inputs.Pack(values...)
	if err != nil {
		return err
	}
	if !bytes.Equal(encoded, data[4:]) {
		return fmt.Errorf("noncanonical calldata for %s", method.Sig)
	}
	return nil
}

func (e *engine) execute(i int, kind string, h root, reason string) {
	iface := e.interfaces[h.To]
	check(validateCalldata(&iface, h.Input))
	e.serial++
	e.cfg.State.SetTxContext(common.BigToHash(big.NewInt(int64(e.serial))), e.serial, 0)
	e.cfg.Origin = h.From
	e.cfg.BlockNumber = new(big.Int).SetUint64(h.Block)
	e.cfg.Time = h.Ts
	ret, _, err := runtime.Call(h.To, h.Input, &e.cfg)
	r := record{Index: i, Kind: kind, Tx: h.Hash.Hex(), Block: h.Block, Sender: h.From[:], Target: h.To[:], Data: h.Input, Return: ret}
	if err != nil {
		r.Reason, _ = abi.UnpackRevert(ret)
		if r.Reason == "" {
			panic(err)
		}
		r.Return = nil
	}
	if r.Reason != reason {
		panic(fmt.Sprintf("root %d %s %s: got %q want %q", i, h.Hash, kind, r.Reason, reason))
	}
	logs := e.cfg.State.GetLogs(common.BigToHash(big.NewInt(int64(e.serial))), h.Block, common.Hash{}, h.Ts)
	for _, log := range logs {
		payload := log.Address.Bytes()
		for _, topic := range log.Topics {
			payload = append(payload, topic[:]...)
		}
		r.Logs = append(r.Logs, crypto.Keccak256(payload, log.Data))
	}
	if err != nil && len(logs) != 0 {
		panic("revert emitted logs")
	}
	e.cfg.State.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
	e.observe(&r)
	check(e.emit.Encode(r))
}
func main() {
	dir, hist, file, mode := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	var roots []root
	load(file, &roots)
	if len(roots) != 300 {
		panic("incomplete window")
	}
	version := 1
	if filepath.Base(file) == "v2.json" {
		version = 2
	}
	domain := 0
	if mode == "domain" {
		domain = 9
	}
	if version == 1 {
		verifyTracked(hist, roots)
	}
	e := start(dir, hist, version, domain)
	var prev root
	seen := map[common.Hash]bool{}
	for i, h := range roots {
		if seen[h.Hash] || h.Block < prev.Block || h.Block == prev.Block && h.Pos <= prev.Pos || h.To != e.t && h.To != e.m && h.To != e.b {
			panic("invalid root order or identity")
		}
		seen[h.Hash] = true
		prev = h
		sel := hexutil.Encode(h.Input[:4])
		aux := func(to, from address, data []byte, kind, reason string) {
			x := h
			x.To = to
			x.From = from
			x.Input = data
			e.execute(-1, kind, x, reason)
		}
		if sel == "0x6fd3504e" || sel == "0x8e0250ee" {
			amount := h.Input[4:36]
			aux(e.u, h.From, call("mint(address,uint256)", pad(h.From), amount), "seed", "")
			aux(e.u, h.From, call("approve(address,uint256)", pad(e.m), amount), "approve", "")
		}
		if sel == "0x57ecfd28" && mode != "history" {
			if mode == "domain" {
				aux(e.t, h.From, h.Input, "wrong domain", "Invalid destination domain")
				return
			}
			// Repeat a valid signer without altering the signed message.
			altered := bytes.Clone(h.Input)
			offset := 4 + int(binary.BigEndian.Uint64(altered[60:68]))
			sigs := altered[offset+32:]
			copy(sigs[65:130], sigs[:65])
			aux(e.t, h.From, altered, "repeated signer", "Invalid signature order or dupe")
			msg := h.Input[100:]
			source := common.LeftPadBytes(msg[4:8], 32)
			body := msg[116:]
			if version == 2 {
				body = msg[148:]
			}
			aux(e.b, h.From, call("mint(uint32,bytes32,address,uint256)", source, body[4:36], body[36:68], body[68:100]), "unauthorized", "Caller not local TokenMessenger")
			owner := common.BytesToAddress(e.must(address{}, e.m, call("owner()")))
			remote := e.must(address{}, e.m, call("remoteTokenMessengers(uint32)", source))
			aux(e.m, owner, call("removeRemoteTokenMessenger(uint32)", source), "unlink", "")
			aux(e.t, h.From, h.Input, "nested failure", "Remote TokenMessenger unsupported")
			aux(e.m, owner, call("addRemoteTokenMessenger(uint32,bytes32)", source, remote), "relink", "")
			aux(e.t, h.From, h.Input, "retry", "")
			aux(e.t, h.From, h.Input, "duplicate", "Nonce already used")
			return
		}
		reason := ""
		if !h.OK {
			reason = "Nonce already used"
		}
		e.execute(i, sel, h, reason)
	}
	if mode != "history" {
		panic("no receive control")
	}
}

// Cross-check every overlapping tracked short cut. Older exports sometimes
// lacked transaction positions, so order is pinned by the full receipt list.
func verifyTracked(hist string, roots []root) {
	byHash := make(map[common.Hash]root)
	for _, r := range roots {
		byHash[r.Hash] = r
	}
	matched := 0
	for _, tag := range []string{"transmitter", "messenger", "minter"} {
		var v struct {
			Address address
			Txns    []root
		}
		load(filepath.Join(hist, "cases", "cd_cctp_"+tag, "case.json"), &v)
		for _, h := range v.Txns {
			if h.Block > roots[len(roots)-1].Block {
				continue
			}
			r, ok := byHash[h.Hash]
			if !ok || h.From != r.From || v.Address != r.To || h.Block != r.Block || h.Ts != r.Ts || !bytes.Equal(h.Input, r.Input) {
				panic("tracked v1 fixture differs: " + h.Hash.Hex())
			}
			matched++
		}
	}
	if matched != 34 {
		panic("incomplete v1 overlap")
	}
}
