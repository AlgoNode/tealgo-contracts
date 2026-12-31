//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

// Bytes deployed at mainnet app 2714516089. The registry and, for calls from
// pool 2, the paying pool 1 keep their archived programs in every arm.
const registryDigest = "e8f578bc97e9ba5a4bfdce0a2f446dc438c5a134defb49b94db81cd50773333c"

// ValidatorInfo offsets in the 1,092-byte registry box.
const (
	infoToken    = 153
	infoPools    = 242
	infoStakers  = 244
	infoStaked   = 252
	infoHeldBack = 260
	infoPool     = 268
	infoSize     = 1092
)

// Seed boxes and the token opt-in through signed calls. The final update
// installs the archived program over this bootstrap.
const retiBoot = `txn ApplicationID
bz init
txn NumAppArgs
bz ready
txn NumAppArgs
int 1
==
bnz optin
txna ApplicationArgs 0
txna ApplicationArgs 1
btoi
box_create
pop
txna ApplicationArgs 0
txna ApplicationArgs 2
btoi
txna ApplicationArgs 3
box_replace
b ready
optin:
` + opt + `
b ready
init:
`

type retiGlobal struct {
	key string
	val any
}

func retiGlobals(kv ...retiGlobal) string {
	var b strings.Builder
	b.WriteString(retiBoot)
	for _, g := range kv {
		op := fmt.Sprintf("int %v", g.val)
		if v, ok := g.val.([]byte); ok {
			op = fmt.Sprintf("byte 0x%x", v)
		}
		fmt.Fprintf(&b, "byte %q\n%s\napp_global_put\n", g.key, op)
	}
	return b.String()
}

const (
	tokenStaker = 2
	tokenStake  = 1000000
	tokenHeld   = 5000
	tokenFunds  = 9000
)

// Roles of the tested program. Pool 1 holds the token. A withdrawal from
// pool 2 makes the registry call pool 1 as payer.
const (
	roleOne   = "one"
	roleTwo   = "two"
	rolePayer = "payer"
)

type tokenCase struct {
	role         string
	reward, held uint64
	slot         int
	acc          uint64 // Replaces the consistent accumulator when nonzero
	burn         int
	noOpt, spoof bool
}

func (c tokenCase) number() uint64 {
	if c.role == roleOne {
		return 1
	}
	return 2
}

type tokenWorld struct {
	*world
	c                      tokenCase
	registry, meter, probe basics.AppIndex
	first, caller          basics.AppIndex // Token payer and the pool called by the staker
	asset                  basics.AssetIndex
	info                   []byte
	rows                   []byte
}

func (w *world) putBox(id basics.AppIndex, name string, data []byte) {
	var group []tx.Transaction
	const chunk = 1800
	for i := 0; i < len(data); i += chunk {
		a := w.app(0, "")
		a.ApplicationID = id
		a.ApplicationArgs = [][]byte{[]byte(name), word(uint64(len(data))), word(uint64(i)), data[i:min(i+chunk, len(data))]}
		a.Boxes = make([]tx.BoxRef, 7)
		a.Boxes[0].Name = []byte(name)
		group = append(group, a)
	}
	w.must("setup.box", group...)
}

func (w *world) replace(id basics.AppIndex, p pair) {
	a := w.app(0, "")
	a.ApplicationID = id
	a.OnCompletion = tx.UpdateApplicationOC
	a.ApprovalProgram, a.ClearStateProgram = p.approval, p.clear
	w.must("setup.replace", a)
}

func infoName() string { return "v" + string(word(7)) }

func (v *tokenWorld) stakerSet() string {
	return "sps" + string(v.addrs[tokenStaker][:])
}

func (v *tokenWorld) poolKey() []byte {
	return slices.Concat(word(7), word(v.c.number()), word(uint64(v.caller)))
}

func (c tokenCase) install(w *world, original pair) *tokenWorld {
	v := &tokenWorld{world: w, c: c, asset: w.issue()}
	s := retiSeed{slot: c.slot, binSize: 30857, stake: tokenStake}
	rows, count := s.rows(w.addrs[tokenStaker])
	copy(rows[64*c.slot+48:], word(c.reward))
	v.rows = rows
	total := uint64(count) * tokenStake
	w.boxes, w.schema = []string{"stakers"}, retiSchema
	h, err := w.l.BlockHdr(w.l.Latest())
	check(w.t, err)
	// The creation itself consumes the first ID of the counter.
	self := h.TxnCounter + 1
	acc := total * 30857
	if c.acc != 0 {
		acc = c.acc
	}
	globals := func(pool uint64) string {
		return retiGlobals(retiGlobal{"creatorApp", self + 1}, retiGlobal{"validatorId", 7}, retiGlobal{"poolId", pool},
			retiGlobal{"stakeAccumulator", reti128(retiWord(acc))}, retiGlobal{"ewma", make([]byte, 16)},
			retiGlobal{"rewardAccumulator", 0}, retiGlobal{"roundsPerDay", 30857}, retiGlobal{"binRoundStart", 0},
			retiGlobal{"numStakers", count}, retiGlobal{"staked", total}, retiGlobal{"minEntryStake", 100})
	}
	mine := c.number()
	if c.role == rolePayer {
		mine = 1
	}
	w.setup(globals(mine), 0, 2)
	v.registry = w.deploy(retiGlobals(retiGlobal{"init", 1}, retiGlobal{"numV", 7}, retiGlobal{"numStakers", 300}, retiGlobal{"staked", 3 * total}), 3)
	v.first, v.caller = w.id, w.id
	var peer basics.AppIndex
	if c.role != roleOne {
		peer = w.deploy(globals(3-mine), 2)
	}
	switch c.role {
	case roleTwo:
		v.first = peer
	case rolePayer:
		v.caller = peer
	}
	if uint64(w.id) != self || v.registry != w.id+1 {
		w.t.Fatal("application ids", w.id, v.registry)
	}
	fund := []tx.Transaction{w.pay(0, total+10000000), w.pay(0, 10000000)}
	fund[1].Receiver = v.registry.Address()
	if peer != 0 {
		f := w.pay(0, total+10000000)
		f.Receiver = peer.Address()
		fund = append(fund, f)
	}
	w.must("setup.fund", fund...)
	a := w.app(0, "01")
	a.ApplicationID = v.first
	a.ForeignAssets = []basics.AssetIndex{v.asset}
	a.Fee.Raw = 2000
	group := []tx.Transaction{a, w.transfer(0, v.first.Address(), v.asset, tokenFunds)}
	if !c.noOpt {
		group = append(group, w.transfer(tokenStaker, w.addrs[tokenStaker], v.asset, 0))
	}
	w.must("setup.token", group...)

	v.info = make([]byte, infoSize)
	copy(v.info, word(7))
	copy(v.info[8:], w.addrs[0][:])
	copy(v.info[40:], w.addrs[1][:])
	copy(v.info[infoToken:], word(uint64(v.asset)))
	binary.BigEndian.PutUint16(v.info[infoPools:], uint16(c.number()))
	copy(v.info[infoStakers:], word(250))
	copy(v.info[infoStaked:], word(2*total))
	copy(v.info[infoHeldBack:], word(c.held))
	for i, id := range []basics.AppIndex{v.first, v.caller}[:c.number()] {
		p := v.info[infoPool+18*i:]
		copy(p, word(uint64(id)))
		binary.BigEndian.PutUint16(p[8:], uint16(count))
		copy(p[10:], word(total))
	}
	if c.spoof {
		v.info[infoPool+18*(c.number()-1)+7]++
	}
	w.putBox(v.caller, "stakers", rows)
	w.putBox(v.registry, infoName(), v.info)
	w.putBox(v.registry, v.stakerSet(), append(v.poolKey(), make([]byte, 120)...))
	w.others = []appBox{{v.registry, infoName()}, {v.registry, v.stakerSet()}}
	if peer != 0 {
		w.others = append(w.others, appBox{peer, "stakers"})
	}
	w.replace(v.registry, pair{audit(w.t, registryDigest), original.clear})
	if peer != 0 {
		w.replace(peer, original)
	}
	w.update()
	v.meter = w.companion("int 0\n" + strings.Repeat("!\n", c.burn%5) + "pop\ntxna ApplicationArgs 0\nbtoi\nloop:\ndup\nbz spent\nint 1\n-\nb loop\nspent:\npop").ApplicationID
	v.probe = w.companion("global OpcodeBudget\nitob\nlog").ApplicationID
	return v
}

// The first sibling carries the references that do not fit in the pool call.
// The last logs the budget left by everything before it.
func (v *tokenWorld) group(fee uint64, calls ...tx.Transaction) []tx.Transaction {
	m := v.app(0, "")
	m.ApplicationID = v.meter
	m.ApplicationArgs = [][]byte{word(uint64(v.c.burn / 5))}
	m.ForeignApps = []basics.AppIndex{v.registry, v.first}
	m.ForeignAssets = []basics.AssetIndex{v.asset}
	m.Boxes = append([]tx.BoxRef{{Index: 1, Name: []byte(infoName())}, {Index: 1, Name: []byte(v.stakerSet())}}, make([]tx.BoxRef, 3)...)
	p := v.app(0, "")
	p.ApplicationID = v.probe
	// With two calls the meter runs between them.
	g := slices.Concat(calls[:len(calls)-1], []tx.Transaction{m, calls[len(calls)-1], p})
	g[len(g)-2].Fee.Raw = fee - 1000*uint64(len(g)-1)
	return g
}

// When the tested pool is the payer its failure is nested below two archived
// programs. Bind the deepest inner program that ran. If none did, the caller
// itself failed.
func (v *tokenWorld) refuse(name string, group ...tx.Transaction) {
	if v.c.role != rolePayer {
		v.reject(name, group...)
		return
	}
	r := v.run("payer-"+name, group...)
	if r.FailureMessage == "" {
		v.t.Fatal(v.arm, name, "unexpectedly approved")
	}
	last := &v.records[len(v.records)-1]
	if n := len(last.InnerPCs); n > 0 {
		last.InnerFailurePC = last.InnerPCs[n-1]
	}
}

func (v *tokenWorld) call(sel string, args ...[]byte) tx.Transaction {
	a := v.app(tokenStaker, sel, args...)
	a.ApplicationID = v.caller
	a.ForeignApps = []basics.AppIndex{v.registry}
	a.ForeignAssets = []basics.AssetIndex{v.asset}
	a.Boxes = retiRefs(0)[:6]
	return a
}

func (v *tokenWorld) op(name string) tx.Transaction {
	switch name {
	case "claim":
		return v.call("f5892d56")
	case "partial":
		return v.call("421b5abe", v.addrs[tokenStaker][:], word(100))
	case "exit":
		return v.call("421b5abe", v.addrs[tokenStaker][:], word(0))
	}
	panic(name)
}

func sub(b []byte, n uint64) {
	x := binary.BigEndian.Uint64(b)
	if x < n {
		panic("model underflow")
	}
	copy(b, word(x-n))
}

// Expected settlement, derived from the state before the call. It checks both
// pools' holdings, the staker row, and all registry counters and boxes.
func (v *tokenWorld) settle(name string) {
	w, t, c := v.world, v.t, v.c
	params := func(id basics.AppIndex) basics.TealKeyValue { return w.account(w.addrs[0]).AppParams[id].GlobalState }
	held := func(a basics.Address) uint64 { return w.account(a).Assets[v.asset].Amount }
	pool, reg := params(v.caller), params(v.registry)
	rows, info := v.boxOf(v.caller, "stakers"), v.boxOf(v.registry, infoName())
	set := v.boxOf(v.registry, v.stakerSet())
	staker, payer := w.addrs[tokenStaker], v.first.Address()
	had, funds := held(staker), held(payer)
	row := rows[64*c.slot : 64*(c.slot+1)]
	reward := binary.BigEndian.Uint64(row[48:])
	amount, gone := uint64(0), uint64(0)
	switch name {
	case "partial":
		amount = 100
	case "exit":
		amount, gone = binary.BigEndian.Uint64(row[32:]), 1
	}
	inner := 0
	if amount != 0 {
		inner += 2
	} else if reward != 0 {
		inner++
	}
	if reward != 0 {
		inner += 2 // Config read and transfer from pool 1, or a nested payout
	}
	fee := uint64(1000 * (3 + inner))
	step := "seen-" + name
	if c.role == rolePayer && reward == 0 {
		step = "idle-" + name // The tested program does not run.
	}
	if inner != 0 {
		v.refuse("short-fee-"+name, v.group(fee-1, v.op(name))...)
	}
	r := w.must(step, v.group(fee, v.op(name))...)

	sub(row[32:], amount)
	clear(row[48:56])
	if gone == 1 {
		clear(row[:56])
		clear(set[:24])
	}
	if reward != 0 || amount != 0 {
		p := info[infoPool+18*(c.number()-1):]
		sub(p[10:], amount)
		sub(info[infoStaked:], amount)
		sub(info[infoHeldBack:], reward)
		binary.BigEndian.PutUint16(p[8:], binary.BigEndian.Uint16(p[8:])-uint16(gone))
		sub(info[infoStakers:], gone)
	}
	// The deployed registry counts the slot it is about to clear, so its
	// protocol-wide staker count never falls. Preserve that behavior.
	left := 30857 - uint64(w.l.Latest())
	acc := new(big.Int).SetBytes([]byte(pool["stakeAccumulator"].Bytes))
	acc.Sub(acc, new(big.Int).Mul(retiWord(amount), retiWord(left)))
	gotPool, gotReg := params(v.caller), params(v.registry)
	if !bytes.Equal(rows, v.boxOf(v.caller, "stakers")) || !bytes.Equal(info, v.boxOf(v.registry, infoName())) || !bytes.Equal(set, v.boxOf(v.registry, v.stakerSet())) {
		t.Fatal(w.arm, name, "boxes")
	}
	if held(staker) != had+reward || held(payer) != funds-reward {
		t.Fatal(w.arm, name, "holdings")
	}
	if gotPool["staked"].Uint != pool["staked"].Uint-amount || gotPool["numStakers"].Uint != pool["numStakers"].Uint-gone || gotPool["stakeAccumulator"].Bytes != string(reti128(acc)) || gotReg["staked"].Uint != reg["staked"].Uint-amount || gotReg["numStakers"].Uint != reg["numStakers"].Uint {
		t.Fatal(w.arm, name, "counters", gotPool, gotReg)
	}
	calls := r.Txns[1].Txn.EvalDelta.InnerTxns
	if r.GroupFeesPaid.Raw != fee {
		t.Fatal("fee", r.GroupFeesPaid)
	}
	if inner == 0 {
		if len(calls) != 0 {
			t.Fatal("unexpected settlement")
		}
		return
	}
	last := calls[len(calls)-1]
	asset := uint64(v.asset)
	if reward == 0 {
		asset = 0
	}
	const event = "retiOP_stakeRemoved(uint64,uint16,uint64,address,uint64,uint64,uint64)"
	sel := crypto.Hash([]byte(event))
	log := slices.Concat(sel[:4], word(7), word(c.number())[6:], word(uint64(v.caller)), staker[:], word(amount), word(reward), word(asset))
	if last.Txn.ApplicationID != v.registry || len(last.EvalDelta.Logs) != 1 || last.EvalDelta.Logs[0] != string(log) {
		t.Fatalf("%s %s registry event %x", w.arm, name, last.EvalDelta.Logs)
	}
	if v.first != v.caller && reward != 0 {
		pay := last.EvalDelta.InnerTxns
		if len(pay) != 1 || pay[0].Txn.ApplicationID != v.first || pay[0].Txn.Sender != v.registry.Address() || string(pay[0].Txn.ApplicationArgs[0]) != string(unhex("63f3f28b")) {
			t.Fatal("payout must go through pool 1")
		}
	}
}
