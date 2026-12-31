// SPDX-License-Identifier: MIT

// Command reference evaluates the pinned Solidity port with geth. Only
// fixture data, solc JSON and reference observations cross the VM boundary.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
)

type artifact struct {
	ABI json.RawMessage
	EVM struct{ Bytecode, DeployedBytecode struct{ Object string } }
}

func contract(dir, unit, file, name string) artifact {
	var compiled struct {
		Contracts map[string]map[string]artifact
	}
	load(filepath.Join(dir, unit+".json"), &compiled)
	a := compiled.Contracts[file][name]
	if a.EVM.Bytecode.Object == "" {
		panic(name + " not compiled")
	}
	return a
}

type record struct {
	NewPool                                     []byte       `json:",omitempty"`
	Ambient                                     []actionSHUF `json:",omitempty"`
	Draws                                       []draw       `json:",omitempty"`
	Payment                                     uint64       `json:",omitempty"`
	Settled                                     uint64       `json:",omitempty"`
	Routed                                      []byte       `json:",omitempty"`
	Reward                                      []byte       `json:",omitempty"`
	Gas                                         *envelope    `json:",omitempty"`
	Hold                                        bool         `json:",omitempty"`
	Blocked                                     []byte       `json:",omitempty"`
	Changes                                     []update     `json:",omitempty"`
	Index                                       int
	Kind, Tx                                    string
	Timestamp                                   uint64
	Sender, Target, Data, Before, During, After []byte
	OK, Commit                                  bool
	Reason                                      string
	Return                                      []byte
	Logs                                        [][]byte
	Boxes                                       map[string][]byte
}
type engine struct {
	ambient            []actionSHUF
	lottery            bool
	actions            []actionSHUF
	external           bool
	rawWei             bool
	baseline           *engine
	native             bool
	inputs             string
	gas                map[string]*types.Transaction
	syncs              []string
	winners            map[string]address
	parent             *state.StateDB
	moves              *json.Encoder
	temporary          address
	expected           []historical
	lastBlock, lastPos int
	*fixture
	cfg                             runtime.Config
	callback                        abi.ABI
	alias, original                 map[address]address
	encoder                         *json.Encoder
	count, serial, success, discard int
}

func newEngine(dir string, f *fixture) *engine {
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	check(err)
	e := &engine{fixture: f, encoder: json.NewEncoder(os.Stdout), alias: map[address]address{}, original: map[address]address{}}
	e.cfg = runtime.Config{State: db, Origin: common.HexToAddress("0xdead"), GasLimit: 100_000_000, Time: 1}
	install := func(addr address, a artifact, params ...[]byte) {
		code, _, _, err := runtime.Create(join(common.FromHex(a.EVM.Bytecode.Object), join(params...)), &e.cfg)
		check(err)
		db.SetCode(addr, code, 0)
		db.SetNonce(addr, 1, 0)
	}
	install(factory, contract(dir, "UniswapV2Factory", "contracts/UniswapV2Factory.sol", "UniswapV2Factory"), pad(common.HexToAddress("0xc0a4272bb5df52134178df25d77561cfb17ce407")))
	db.SetState(factory, common.BigToHash(big.NewInt(1)), common.HexToHash("0xc0a4272bb5df52134178df25d77561cfb17ce407"))
	install(router, contract(dir, "UniswapV2Router01", "UniswapV2Router01.sol", "UniswapV2Router01"), pad(factory), pad(weth))
	token := contract(dir, "standins", "StandInERC20.sol", "StandInERC20")
	for _, t := range f.Tokens {
		db.SetCode(t, common.FromHex(token.EVM.DeployedBytecode.Object), 0)
	}
	cb := contract(dir, "standins", "ReplayRouter.sol", "ReplayRouter")
	e.callback, err = abi.JSON(bytes.NewReader(cb.ABI))
	check(err)
	var summary struct{ Integrators []address }
	load(filepath.Join(f.dir, "summary.json"), &summary)
	for _, a := range summary.Integrators {
		if db.GetCodeSize(a) == 0 {
			db.SetCode(a, common.FromHex(cb.EVM.DeployedBytecode.Object), 0)
		}
	}
	return e
}
func (e *engine) mapped(a address) address {
	if v, ok := e.alias[a]; ok {
		return v
	}
	return a
}
func (e *engine) canonical(a address) address {
	if v, ok := e.original[a]; ok {
		return v
	}
	return a
}
func (e *engine) rewrite(d []byte, offset int, convert func(address) address) []byte {
	out := bytes.Clone(d)
	for i := offset; i+32 <= len(out); i += 32 {
		if bytes.Equal(out[i:i+12], make([]byte, 12)) {
			a := convert(common.BytesToAddress(out[i : i+32]))
			copy(out[i+12:], a[:])
		}
	}
	return out
}

type action struct {
	Parent *big.Int
	Target address
	Data   []byte
}

func (e *engine) calls(r *root, row *record) (address, []byte) {
	from, to := r.Root.From, r.Root.To
	if r.Who == "eoa" {
		if len(r.Before)+len(r.During)+len(r.After) != 0 {
			panic("EOA actions")
		}
		e.cfg.Origin = from
		return e.mapped(to), e.rewrite(row.Data, 4, e.mapped)
	}
	e.cfg.Origin = common.HexToAddress("0xdead")
	var calls []action
	add := func(parent int, target address, data []byte) {
		calls = append(calls, action{big.NewInt(int64(parent)), e.mapped(target), e.rewrite(data, 4, e.mapped)})
	}
	appendTransfers := func(parent int, xs []transfer) []byte {
		var b []byte
		for _, x := range xs {
			d := x.Input
			owner := from
			switch {
			case bytes.Equal(d[:4], selector("transfer(address,uint256)")):
				d = d[4:]
			case bytes.Equal(d[:4], selector("transferFrom(address,address,uint256)")):
				owner = common.BytesToAddress(d[4:36])
				d = d[36:]
			default:
				panic("unknown transfer")
			}
			b = append(b, join(x.To[:], owner[:], d[12:32], d[32:64])...)
			add(parent, x.To, x.Input)
		}
		return b
	}
	row.Before = appendTransfers(-1, r.Before)
	main := len(calls)
	if to != zero {
		add(-1, to, row.Data)
	}
	row.During = appendTransfers(main, r.During)
	row.After = appendTransfers(-1, r.After)
	data, err := e.callback.Pack("run", calls, big.NewInt(int64(main)))
	check(err)
	return from, data
}

func (e *engine) execute(i int, r *root, data []byte) bool {
	row := record{Index: i, Tx: r.Tx, Kind: r.Kind, Sender: r.Root.From.Bytes(), Target: r.Root.To.Bytes(), Data: data, Timestamp: e.Times[r.Block], Boxes: map[string][]byte{}}
	row.Hold = r.Hold
	if e.lottery && i >= 0 {
		row.Ambient = e.ambient
		e.ambient = nil
	}
	if e.external {
		e.beforeDraws(r, &row)
	}
	if e.trace && !e.lottery {
		e.advance(r, &row)
		if !e.native && r.Kind == "Router01.removeLiquidityETHWithPermit" && common.BytesToAddress(data[4:36]) == shuf {
			// The WETH adaptation folds pair -> router -> recipient into one transfer. Both original SHUF legs must be exempt.
			recipient := common.BytesToAddress(data[164:196])
			if e.slot(shuf, 4, router)[31] != 1 || e.slot(shuf, 5, router)[31] != 1 || e.slot(shuf, 5, recipient)[31] != 0 {
				panic("unsupported routed transfer")
			}
			row.Routed = recipient[:]
			k := common.BytesToHash(hash(pad(recipient), word(5)))
			e.cfg.State.SetState(shuf, k, common.BytesToHash(word(1)))
			defer e.cfg.State.SetState(shuf, k, common.Hash{})
		}
		if i >= 0 && !e.native {
			row.Gas = e.gasCheck(r)
		}
	}
	db := e.cfg.State
	e.serial++
	txid := common.BigToHash(big.NewInt(int64(e.serial)))
	db.SetTxContext(txid, e.serial, 0)
	e.cfg.Time = row.Timestamp
	var prior *state.StateDB
	if e.native {
		prior = db.Copy()
	}
	snap := db.Snapshot()
	nativeCall := e.native && strings.Contains(r.Kind, "ETH")
	var output []byte
	var err error
	if nativeCall {
		output, err = e.settle(&row, r)
	} else {
		to, input := e.calls(r, &row)
		if e.native && !e.external {
			e.provisionWETH(r, &row)
		}
		output, _, err = runtime.Call(to, input, &e.cfg)
	}
	row.OK = err == nil
	row.Commit = row.OK && r.Root.Error == ""
	if e.trace {
		// Commit according to execution, enclosing frames and the independently
		// measured Ethereum gas failure. The root status remains a test oracle.
		row.Commit = row.OK && !r.Frame && row.Gas == nil && !(e.native && e.gas[r.Tx] != nil)
	}
	if !row.OK {
		row.Reason, _ = abi.UnpackRevert(output)
		if row.Reason == "" {
			row.Reason = err.Error()
		}
	} else {
		if r.Who == "contract" && !nativeCall {
			decoded, err := e.callback.Unpack("run", output)
			check(err)
			output = decoded[0].([]byte)
		}
		for _, log := range db.GetLogs(txid, 0, common.Hash{}, row.Timestamp) {
			e.event(&row, log)
		}
		row.Return = e.rewrite(output, 0, e.canonical)
		if row.Gas != nil && !bytes.Equal(row.Return, row.Gas.Control) {
			panic("gas control result differs")
		}
		if r.Kind == "pair.transferFrom" {
			e.allowance(&row, r.Root.To, common.BytesToAddress(data[4:36]), r.Root.From)
		}
		if bytes.HasPrefix(data, selector(removeSig)) {
			p := e.ByTokens[tokens(common.BytesToAddress(data[4:36]), common.BytesToAddress(data[36:68]))]
			e.allowance(&row, p, r.Root.From, router)
		}
	}
	if e.external {
		e.afterDraws(&row)
	}
	if !row.Commit && !(r.Hold && row.OK) {
		if prior != nil {
			db = prior
			e.cfg.State = db
		} else {
			db.RevertToSnapshot(snap)
		}
		if p := e.temporary; p != zero {
			delete(e.original, e.alias[p])
			delete(e.alias, p)
			e.temporary = zero
		}
	}
	if r.Blocked != zero {
		db.SetState(r.Blocked, common.BytesToHash(word(6)), common.Hash{})
	}
	db.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
	if e.lottery && row.Commit {
		for k, v := range row.Boxes {
			if strings.HasPrefix(k, "66") {
				p := common.BytesToAddress(v)
				pair := e.Pairs[p]
				if pair.Token0 == shuf || pair.Token1 == shuf {
					e.lotteryCall(shuf, "identify(address,uint256)", pad(e.mapped(p)), pad(p))
					row.NewPool = v
				}
			}
		}
	}
	if i >= 0 {
		if row.OK {
			e.success++
			if !row.Commit {
				e.discard++
			}
		}
		e.count++
	} else if !row.Commit {
		panic("setup failed")
	}
	if len(e.expected) > 0 && i >= 2 {
		want := e.expected[i-2]
		if !slices.Equal(want.TraceAddress, r.Root.TraceAddress) || r.Tx != want.Tx || r.Kind != want.Kind || row.OK != want.OK || !bytes.Equal(row.Return, want.Output) {
			panic("flash mainnet mismatch")
		}
	}
	check(e.encoder.Encode(row))
	return row.Commit
}
func (e *engine) root(r *root) {
	if r.Block < e.lastBlock || r.Block == e.lastBlock && r.TxPos < e.lastPos {
		panic("order changed")
	}
	e.lastBlock, e.lastPos = r.Block, r.TxPos
	if e.lottery {
		e.advanceLottery(r)
	}
	d, approval := e.adapt(r)
	if e.baseline != nil {
		d = e.denominate(r, d, approval)
	}
	if (r.Hold || e.trace && approval != nil && r.Root.Error != "") && e.parent == nil {
		e.parent = e.cfg.State
		e.cfg.State = e.parent.Copy()
	}
	if e.parent != nil && !r.Hold {
		defer func() { e.cfg.State = e.parent; e.parent = nil }()
	}
	// The unscaled fixture authenticates the historical permit. Keep
	// the reference approval atomic even if denomination changes slippage.
	var beforeApproval *state.StateDB
	if approval != nil && e.native {
		beforeApproval = e.cfg.State.Copy()
	}
	if approval != nil {
		if e.trace {
			approval.Hold = r.Root.Error != ""
			if !approval.Hold {
				e.nonces[[2]address{approval.Root.To, approval.Root.From}]++
			}
		}
		e.execute(-1, approval, approval.Root.Input)
	}
	// Transfers outside a reverted frame commit independently.
	setup := func(xs []transfer) {
		if len(xs) > 0 {
			s := &root{Block: r.Block, Tx: r.Tx, Kind: "setup.transfer", Who: "contract", Before: xs}
			s.Root.From = r.Root.From
			e.execute(-1, s, nil)
		}
	}
	if r.Root.Error != "" && !r.Frame {
		setup(r.Before)
		r.Before = nil
	}
	tail := r.After
	if r.Root.Error != "" && !r.Frame {
		r.After = nil
	}
	if committed := e.execute(e.count, r, d); beforeApproval != nil && !committed {
		e.cfg.State = beforeApproval
	}
	if r.Root.Error != "" && !r.Frame {
		setup(tail)
	}
}
func main() {
	if len(os.Args) != 3 {
		panic("reference <compiler-output> <fixture>")
	}
	e := newEngine(os.Args[1], openFixture(os.Args[2]))
	if dir := os.Getenv("UNI_TRACE"); dir != "" {
		e.lottery = os.Getenv("UNI_LOTTERY") == "1"
		e.configure(os.Args[1], dir)
	}
	if dir := os.Getenv("UNI_NATIVE"); dir != "" {
		if e.trace {
			exactPool(os.Args[1], e.dir, dir)
		}
		e.enableNative(dir)
		e.baseline = newEngine(os.Args[1], openFixture(e.dir))
		if e.trace {
			e.baseline.lottery = e.lottery
			e.baseline.configure(os.Args[1], dir)
			if e.lottery {
				b := e.baseline
				b.enableNative(dir)
				b.rawWei = true
				b.startLottery(os.Args[1])
				b.openInventory(os.Args[1], "baseline")
			}
		}
		e.baseline.encoder = json.NewEncoder(io.Discard)
	}
	if os.Getenv("UNI_EXTERNAL") == "1" {
		if !e.native {
			panic("native settlement required")
		}
		if e.trace && os.Getenv("UNI_LOTTERY") == "1" {
			e.startLottery(os.Args[1])
		}
		e.openInventory(os.Args[1], filepath.Base(e.dir))
	}
	if os.Getenv("UNI_MOVES") == "1" {
		file, err := os.Create(filepath.Join(os.Args[1], filepath.Base(e.dir)+".moves"))
		check(err)
		defer file.Close()
		e.moves = json.NewEncoder(file)
	}
	if filepath.Base(e.dir) == "fixture_flash" {
		flash := e
		if e.native {
			flash = e.baseline
		}
		load(filepath.Join(e.dir, "expect.json"), &flash.expected)
		if len(flash.expected) != 4 {
			panic("flash expectations")
		}
	}
	e.replay(func(r *root) {
		if e.native {
			original := *r
			if e.lottery {
				original.Blocked = zero
			}
			r.Before = slices.Clone(r.Before)
			r.During = slices.Clone(r.During)
			r.After = slices.Clone(r.After)
			defer e.baseline.root(&original)
			// The priced external run never suppresses a transfer based on historical child failures.
			if e.external {
				r.Blocked = zero
			}
		}
		e.root(r)
	})
	if e.lottery && len(e.actions) != 0 {
		panic("unapplied SHUF actions")
	}
	if e.native && e.trace {
		e.baseline.checkCoverage()
	}
	if e.trace && !e.native {
		e.checkCoverage()
	}
	if filepath.Base(e.dir) == "fixture_flash" {
		if e.count != 6 || len(e.alias) != 1 {
			panic("incomplete flash fixture")
		}
	} else {
		last := common.HexToAddress("0x7a0dc9150178816752c19c6c31b4254e752ac7e4")
		if e.lastBlock != 10091969 || e.lastPos != 34 || len(e.alias) != 81 || len(e.Pairs) != 82 || e.Pairs[last].Pair != last || e.alias[last] != zero {
			panic("unexpected pair inventory at cutoff")
		}
	}
	fmt.Fprintf(os.Stderr, "%d roots, %d successes (%d evaluated only), %d reverts, %d pairs, %d setup calls\n", e.count, e.success, e.discard, e.count-e.success, len(e.alias), e.serial-e.count)
}

type historical struct {
	Tx, Kind     string
	TraceAddress []int
	OK           bool
	Output       hexutil.Bytes
}
