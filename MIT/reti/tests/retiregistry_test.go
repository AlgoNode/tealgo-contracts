//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// One application is the registry of all validators, so the tests call it the
// book, and the registry of names is the only other one.
const (
	bookPoolDigest  = "a1a45e1c67c03ee4bcf3c6fe614b4020d70e40516002fb7378d71e4271000f37"
	bookClearDigest = "e7cf46a078fed4fafd0b5e3aff144802b853f8ae459a4f0c14add3314b7cc3a6"
)

const (
	bookSettings = "(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64)"

	bookCreate    = "createApplication()void"
	bookInit      = "initStakingContract(uint64)void"
	bookLoad      = "loadStakingContractData(uint64,byte[])void"
	bookFinal     = "finalizeStakingContract()void"
	bookGas       = "gas()void"
	bookDeposits  = "getMbrAmounts()(uint64,uint64,uint64,uint64)"
	bookLimits    = "getProtocolConstraints()(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	bookCount     = "getNumValidators()uint64"
	bookPools     = "getPools(uint64)(uint64,uint16,uint64)[]"
	bookPoolInfo  = "getPoolInfo((uint64,uint64,uint64))(uint64,uint16,uint64)"
	bookMost      = "getCurMaxStakePerPool(uint64)uint64"
	bookMustPay   = "doesStakerNeedToPayMBR(address)bool"
	bookStaked    = "getStakedPoolsForAccount(address)(uint64,uint64,uint64)[]"
	bookRatio     = "getTokenPayoutRatio(uint64)(uint64[24],uint64)"
	bookNodes     = "getNodePoolAssignments(uint64)((uint64[3])[8])"
	bookNames     = "getNFDRegistryID()uint64"
	bookValidator = "addValidator(pay,string," + bookSettings + ")uint64"
	bookManager   = "changeValidatorManager(uint64,address)void"
	bookSunset    = "changeValidatorSunsetInfo(uint64,uint64,uint64)void"
	bookNFD       = "changeValidatorNFD(uint64,uint64,string)void"
	bookPayee     = "changeValidatorCommissionAddress(uint64,address)void"
	bookRewards   = "changeValidatorRewardInfo(uint64,uint8,address,uint64[4],uint64,uint64)void"
	bookPool      = "addPool(pay,uint64,uint64)(uint64,uint64,uint64)"
	bookStake     = "addStake(pay,uint64,uint64)(uint64,uint64,uint64)"
	bookFind      = "findPoolForStaker(uint64,address,uint64)((uint64,uint64,uint64),bool,bool)"
	bookMove      = "movePoolToNode(uint64,uint64,uint64)void"
	bookEmpty     = "emptyTokenRewards(uint64,address)uint64"

	genuineNFD = "isValidNfdAppId(string,uint64)bool"
)

const (
	bookForValidator = 442_900
	bookForPool      = 963_500
	bookForStaker    = 74_100
	bookOnline       = 1_000 * retiUnit // so a validator can have 150 algo
	bookMostStake    = bookOnline * 15 / 100
	bookSaver        = 8 // the only account that is online
)

// online lets one account have all the online stake.
func online(amount uint64) genesisChange {
	return func(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
		b.TxnCounter = retiNFD - 1 // the first application is the registry of names
		calm(g, b)
		who := genesisAccount(bookSaver)
		for a, data := range g.Balances {
			if data.Status == basics.Online {
				data.Status = basics.Offline
				g.Balances[a] = data
			}
		}
		a := g.Balances[who]
		a.Status, a.MicroAlgos.Raw = basics.Online, amount
		a.VoteID[0], a.SelectionID[0], a.StateProofID[0], a.VoteLastValid = 1, 1, 1, 1_000_000
		g.Balances[who] = a
	}
}

// book has the registry with one validator, 1, and applications that stand for
// two of its pools, for an NFD and for the registry of names.
type book struct {
	*xgovWorld
	names, card basics.AppIndex
	pools       [2]basics.AppIndex
	token       basics.AssetIndex
	program     []byte           // of a pool
	before      []tx.Transaction // calls for budget in front of each group
}

func newBook(w *world) *book {
	w.light = true
	w.rekeyed = map[basics.Address]int{}
	x := &book{xgovWorld: &xgovWorld{world: w}, program: audit(w.t, bookPoolDigest)}
	w.id = 1 // the first application created is not the registry
	x.names = x.stand(w.addrs[retiOwner])
	if x.names != retiNFD {
		w.t.Fatal("the registry of names is", x.names)
	}
	x.answers(x.names, genuineNFD, []byte(ok4+"\x80"))
	x.card = x.nfd("alice.algo", retiOwner)
	w.id = 0
	return x
}

// nfd makes a name with an owner and other accounts that it lists.
func (x *book) nfd(name string, owner int, listed ...int) basics.AppIndex {
	x.t.Helper()
	id := x.stand(x.addrs[retiOwner])
	x.set(id, "i.name", []byte(name))
	x.set(id, "i.owner.a", x.addrs[owner][:])
	x.lists(id, listed...)
	return id
}

func (x *book) lists(id basics.AppIndex, listed ...int) {
	list := []byte{}
	for _, i := range listed {
		list = append(list, x.addrs[i][:]...)
	}
	x.set(id, "read_property", list)
}

// around makes the token and the pools. Their accounts have a key, so that
// they can report to the registry.
func (x *book) around() {
	x.t.Helper()
	x.token = x.issue()
	for i := range x.pools {
		id := x.stand(x.addrs[retiOwner])
		x.pools[i] = id
		x.set(id, "validatorId", uint64(1))
		x.set(id, "poolId", uint64(i+1))
		x.set(id, "numStakers", uint64(5))
		x.set(id, "staked", uint64(40*retiUnit))
		x.set(id, "lastPayout", uint64(3))
		x.answers(id, retiAdd, append([]byte(ok4), word(9)...))
		x.answers(id, retiPay, nil)
		x.answers(id, retiOffline, nil)
		x.takeOver(id)
	}
	join := x.transfer(retiSigner, x.addrs[retiSigner], x.token, 0)
	join.Sender = x.pools[0].Address()
	join.AssetReceiver = join.Sender
	x.must("setup.join", join)
	x.must("setup.tokens", x.transfer(retiOwner, x.pools[0].Address(), x.token, 5000), x.transfer(retiAlice, x.addrs[retiAlice], x.token, 0))
}

// info is the box of a validator. A change goes to its position.
func (x *book) info(change map[int][]byte) []byte {
	b := make([]byte, infoSize)
	put := func(at int, v []byte) { copy(b[at:], v) }
	put(0, word(1))
	put(8, x.addrs[retiOwner][:])
	put(40, x.addrs[retiManager][:])
	put(infoToken, word(uint64(x.token)))
	put(161, word(1000))
	put(169, half(10))
	put(173, half(50_000))
	put(177, x.addrs[retiPayee][:])
	put(209, word(retiUnit))
	put(225, []byte{2})
	put(infoPools, []byte{0, 2})
	put(infoStakers, word(3))
	put(infoStaked, word(50*retiUnit))
	put(infoHeldBack, word(100))
	for i, id := range x.pools {
		put(infoPool+18*i, slices.Concat(word(uint64(id)), []byte{0, 2}, word(uint64(20+10*i)*retiUnit)))
		put(900+24*i, word(uint64(id)))
	}
	for at, v := range change {
		put(at, v)
	}
	return b
}

func half(n uint32) []byte { return binary.BigEndian.AppendUint32(nil, n) }

func infoOf(n uint64) string { return "v" + string(word(n)) }

func (x *book) keysOf(who int) string { return "sps" + string(x.addrs[who][:]) }

// key names one of the two pools.
func (x *book) key(i int) []byte {
	return words(1, uint64(i+1), uint64(x.pools[i]))
}

// keys fills the places of a staker.
func (x *book) places(keys ...[]byte) []byte {
	return append(slices.Concat(keys...), make([]byte, 144)...)[:144]
}

// place starts a registry over stored values and boxes.
func (x *book) place(algo uint64, state map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id, x.schema = 0, basics.StateSchema{NumUint: 3, NumByteSlice: 1}
	all := map[string]any{"init": []byte{0x80}, "numV": uint64(1), "numStakers": uint64(9), "staked": uint64(60 * retiUnit)}
	maps.Copy(all, state)
	var list []retiGlobal
	for _, k := range slices.Sorted(maps.Keys(all)) {
		list = append(list, retiGlobal{k, all[k]})
	}
	x.setup(retiGlobals(list...), 0, 3)
	x.boxes = []string{infoOf(1), infoOf(2), "poolTemplateApprovalBytes"}
	for _, who := range []int{retiOwner, retiManager, retiAlice, retiBob, retiStranger} {
		x.boxes = append(x.boxes, x.keysOf(who))
	}
	if algo > 0 {
		x.must("setup.fund", x.pay(retiOwner, algo))
	}
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		x.putBox(x.id, name, boxes[name])
	}
	x.update()
	x.before = x.gas(2)
}

// ready is a registry in which alice stakes with the first pool.
func (x *book) ready(change map[int][]byte) {
	x.t.Helper()
	x.place(30_000_000, nil, map[string][]byte{infoOf(1): x.info(change), x.keysOf(retiAlice): x.places(x.key(0)), "poolTemplateApprovalBytes": x.program})
}

func (x *book) gas(n int) []tx.Transaction {
	var group []tx.Transaction
	for range n {
		group = append(group, x.app(retiStranger, method(bookGas)))
	}
	return group
}

func (x *book) do(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), slices.Concat(x.before, group)...)
	withoutSpares(x.world, r)
	return r
}

func (x *book) step(group ...tx.Transaction) bool {
	x.t.Helper()
	return x.do(group...).FailureMessage == ""
}

func (x *book) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.do(group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *book) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// says compares the answer of the last call.
func (x *book) says(r simulation.TxnGroupResult, want ...[]byte) {
	x.t.Helper()
	logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	if len(logs) == 0 || logs[len(logs)-1] != ok4+string(slices.Concat(want...)) {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), logs, want)
	}
}

// call names what a method can use of the first validator and pays for its
// calls. A transaction has room for eight names.
func (x *book) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 10_000
	a.Boxes = []tx.BoxRef{{Name: []byte(infoOf(1))}}
	template := func(n int) {
		for i := range n {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte([]string{"poolTemplateApprovalBytes", ""}[min(i, 1)])})
		}
	}
	switch signature {
	case bookInit, bookLoad:
		a.Boxes = nil
		template(3)
	case bookPool:
		template(3)
	case bookValidator, bookNFD, bookRewards:
		a.ForeignApps = []basics.AppIndex{x.names, x.card}
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(infoOf(2))})
	case bookStake:
		a.ForeignApps = []basics.AppIndex{x.names, x.card, x.pools[0], x.pools[1]}
		a.ForeignAssets = []basics.AssetIndex{x.token}
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(x.keysOf(from))})
	case askRatio, bookMove, bookEmpty:
		a.ForeignApps = x.pools[:]
		a.ForeignAssets = []basics.AssetIndex{x.token}
	case bookMustPay, bookStaked, bookFind:
		who := args[0]
		if signature == bookFind {
			who = args[1]
		}
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: append([]byte("sps"), who...)})
	case retiRemoved, retiUpdated:
		a.ForeignApps = []basics.AppIndex{x.pools[0], x.pools[1], x.card}
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(x.keysOf(retiAlice))})
	}
	return a
}

// report is a call by a pool.
func (x *book) report(i int, signature string, args ...[]byte) tx.Transaction {
	a := x.call(retiOwner, signature, args...)
	a.Sender = x.pools[i].Address()
	return a
}

func (x *book) removes(i, who int, amount, reward uint64, leaves bool) tx.Transaction {
	return x.report(i, retiRemoved, x.key(i), x.addrs[who][:], word(amount), word(reward), flag(leaves))
}

func (x *book) adds(i int, algo, reserved, commission, burned uint64) tx.Transaction {
	return x.report(i, retiUpdated, x.key(i), word(algo), word(reserved), word(commission), word(burned))
}

func (x *book) stakes(from int, amount, wanted uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(from, amount), x.call(from, bookStake, word(1), word(wanted))}
}

func (x *book) settings(change map[int][]byte) []byte { return x.info(change)[:242] }

func (x *book) validator(from int, change map[int][]byte) []tx.Transaction {
	pay := x.pay(from, bookForValidator)
	pay.Fee.Raw = 10_000_001
	return []tx.Transaction{pay, x.call(from, bookValidator, text("alice.algo"), x.settings(change))}
}

func (x *book) pool(from int, node uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(from, bookForPool), x.call(from, bookPool, word(1), word(node))}
}

func (x *book) rewards(from int, kind byte, creator []byte, assets ...uint64) tx.Transaction {
	return x.call(from, bookRewards, word(1), []byte{kind}, creator, words(append(assets, make([]uint64, 4)...)[:4]...), word(7), word(8))
}

// everything has each method in a form that passes on a ready registry.
func (x *book) everything() [][]tx.Transaction {
	alice := x.addrs[retiAlice][:]
	one := func(from int, signature string, args ...[]byte) []tx.Transaction {
		return []tx.Transaction{x.call(from, signature, args...)}
	}
	return [][]tx.Transaction{
		one(retiStranger, bookInit, word(uint64(len(x.program)))),
		one(retiStranger, bookFinal),
		one(retiStranger, bookGas),
		one(retiStranger, bookDeposits),
		one(retiStranger, bookLimits),
		one(retiStranger, bookCount),
		one(retiStranger, askConfig, word(1)),
		one(retiStranger, askState, word(1)),
		one(retiStranger, askOwners, word(1)),
		one(retiStranger, bookPools, word(1)),
		one(retiStranger, askPool, word(1), word(2)),
		one(retiStranger, bookPoolInfo, x.key(1)),
		one(retiStranger, bookMost, word(1)),
		one(retiStranger, bookMustPay, alice),
		one(retiStranger, bookStaked, alice),
		one(retiStranger, bookRatio, word(1)),
		one(retiStranger, bookNodes, word(1)),
		one(retiStranger, bookNames),
		one(retiStranger, bookFind, word(1), alice, word(5)),
		one(retiOwner, bookManager, word(1), x.addrs[retiManager][:]),
		one(retiOwner, bookSunset, word(1), word(0), word(4)),
		one(retiOwner, bookNFD, word(1), word(uint64(x.card)), text("alice.algo")),
		one(retiOwner, bookPayee, word(1), x.addrs[retiPayee][:]),
		{x.rewards(retiOwner, 3, alice, uint64(x.card))},
		x.validator(retiOwner, map[int][]byte{72: word(uint64(x.card)), 80: {4}, 113: word(uint64(x.card))}),
		x.pool(retiManager, 1),
		x.stakes(retiAlice, 2*retiUnit, 0),
		{x.report(0, askRatio, word(1))},
		{x.adds(1, 5, 6, 7, 8)},
		{x.removes(1, retiBob, 5, 6, false)},
		{x.removes(0, retiAlice, 5, 6, true)},
		one(retiManager, bookMove, word(1), word(uint64(x.pools[1])), word(1)),
	}
}

// forms sends a call in every malformed way.
func (x *book) forms(group []tx.Transaction) {
	x.t.Helper()
	last := len(group) - 1
	call := group[last]
	send := func(a tx.Transaction) { x.step(append(slices.Clone(group[:last]), a)...) }
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
		a := call
		if a.OnCompletion = oc; oc == tx.UpdateApplicationOC {
			a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
		}
		send(a)
	}
	args := call.ApplicationArgs
	for i := range args {
		a := call
		a.ApplicationArgs = args[:i]
		send(a)
		for _, change := range [][]byte{nil, args[i][:len(args[i])-1], append(slices.Clone(args[i]), 0), args[i][:min(1, len(args[i]))]} {
			a.ApplicationArgs = slices.Clone(args)
			a.ApplicationArgs[i] = change
			send(a)
		}
	}
	a := call
	a.ApplicationArgs = append(slices.Clone(args), []byte("more"))
	send(a)
	if last > 0 {
		send(call)
		x.run(fmt.Sprintf("%04d", len(x.records)), call) // nothing before it
		x.step(call)
		x.step(call, group[0])
		x.step(x.app(retiStranger, method(bookGas)), call)
		for _, change := range []func(a *tx.Transaction){
			func(a *tx.Transaction) { a.Receiver = x.addrs[retiOwner] },
			func(a *tx.Transaction) { a.Amount.Raw-- },
			func(a *tx.Transaction) { a.Amount.Raw++ },
			func(a *tx.Transaction) { a.Amount.Raw = 0 },
			func(a *tx.Transaction) { a.Fee.Raw-- },
			func(a *tx.Transaction) { a.Sender = x.addrs[retiBob] },
		} {
			pay := group[0]
			change(&pay)
			x.step(pay, call)
		}
	}
	born := x.create(3, 1, 0, 0, "")
	born.ApplicationArgs, born.ExtraProgramPages = args, 3
	x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), born, x.app(4, "deadbeef"))
}

func TestM1ValidatorRegistry(t *testing.T) {
	p := newPilotIn(t, "MIT/reti/pilots.csv", "retiregistry", "retiregistry", pair{audit(t, registryDigest), audit(t, bookClearDigest)})
	run := func(name string, body func(x *book)) {
		p.run(name, func(w *world) { body(newBook(w)) }, online(bookOnline))
	}
	unit := func(name string, body func(x *book)) {
		run(name, func(x *book) { x.around(); body(x) })
	}
	p.parallel(func() {
		run("life", func(x *book) { x.life() })

		unit("create", func(x *book) {
			create := func(uints, byteSlices uint64, args ...[]byte) {
				a := x.create(uints, byteSlices, 0, 0, "")
				a.ApplicationArgs, a.ExtraProgramPages = args, 3
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a, x.app(4, "deadbeef"))
			}
			x.id = 1
			good := unhex(method(bookCreate))
			for _, n := range [][2]uint64{{3, 0}, {0, 1}, {1, 1}, {2, 1}, {3, 1}, {5, 5}} {
				create(n[0], n[1], good)
			}
			create(3, 1)
			for _, signature := range []string{bookGas, bookInit, "other()void"} {
				create(3, 1, unhex(method(signature)), word(1))
			}
			x.id = 0
			a := x.create(3, 1, 0, 0, method(bookCreate))
			a.ExtraProgramPages = 3
			x.runAt(0, "create", a)
			x.holds(map[string]basics.TealValue{"init": s("\x00"), "numV": u(0), "numStakers": u(0), "staked": u(0)})
			x.before = x.gas(1)
			x.boxes = []string{"poolTemplateApprovalBytes"}
			x.bad(x.call(retiOwner, bookCreate))
			x.bad(x.call(retiOwner, "other()void"))
			x.bad(x.call(retiOwner, bookInit, word(100))) // no algo for the box
			x.good(x.pay(retiOwner, 10_000_000))
			load := func(offset uint64, data []byte) tx.Transaction {
				return x.call(retiStranger, bookLoad, word(offset), data)
			}
			x.bad(load(0, dynamic([]byte("a"))))
			x.good(x.call(retiStranger, bookInit, word(100)))
			x.good(x.call(retiStranger, bookInit, word(100)))
			for _, n := range []uint64{0, 99, 101, 32_768, 32_769, math.MaxUint64} {
				x.bad(x.call(retiStranger, bookInit, word(n)))
			}
			for _, tc := range []struct {
				at   uint64
				data []byte
				ok   bool
			}{{0, dynamic([]byte("abc")), true}, {97, dynamic([]byte("abc")), true}, {98, dynamic([]byte("abc")), false}, {100, dynamic(nil), true},
				{101, dynamic(nil), false}, {math.MaxUint64, dynamic([]byte("a")), false}, {3, []byte{9, 9, 'd'}, true}, {4, []byte{9, 9}, true}, {4, []byte{9}, false}, {4, nil, false}} {
				if x.step(load(tc.at, tc.data)) != tc.ok {
					x.t.Fatal(x.arm, "load at", tc.at)
				}
			}
			if got := x.box("poolTemplateApprovalBytes"); string(got[:4]) != "abcd" || string(got[97:]) != "abc" {
				x.t.Fatalf("%s %q", x.arm, got)
			}
			x.forms([]tx.Transaction{load(5, dynamic([]byte("e")))})
			x.good(x.call(retiStranger, bookFinal))
			x.holds(map[string]basics.TealValue{"init": s("\x80"), "numV": u(0), "numStakers": u(0), "staked": u(0)})
			x.bad(load(0, dynamic([]byte("abc"))))
			x.good(x.call(retiStranger, bookFinal))
			// Without a validator.
			for _, group := range x.everything() {
				x.step(group...)
			}
		})

		for part := range 6 {
			unit(fmt.Sprint("forms-", part), func(x *book) {
				x.ready(nil)
				for i := range x.everything() {
					if i%6 == part {
						x.ready(nil)
						group := x.everything()[i]
						x.good(group...)
						x.ready(nil)
						x.forms(x.everything()[i])
					}
				}
			})
			// Without each name, and with too little for the inner calls.
			unit(fmt.Sprint("references-", part), func(x *book) {
				x.ready(nil)
				for i := range x.everything() {
					if i%6 != part {
						continue
					}
					x.ready(nil)
					try := func(change func(a *tx.Transaction)) {
						group := x.everything()[i]
						change(&group[len(group)-1])
						if x.step(group...) {
							x.ready(nil)
						}
					}
					for fee := uint64(1000); fee < 5000; fee += 1000 {
						try(func(a *tx.Transaction) { a.Fee.Raw = fee })
					}
					call := x.everything()[i]
					last := call[len(call)-1]
					for n := range last.ForeignApps {
						try(func(a *tx.Transaction) { a.ForeignApps = slices.Delete(slices.Clone(a.ForeignApps), n, n+1) })
					}
					for n := range last.Boxes {
						try(func(a *tx.Transaction) { a.Boxes = slices.Delete(slices.Clone(a.Boxes), n, n+1) })
					}
					try(func(a *tx.Transaction) { a.ForeignAssets = nil })
					try(func(a *tx.Transaction) { a.ForeignApps, a.ForeignAssets, a.Boxes = nil, nil, nil })
				}
			})
		}
		unit("quota", func(x *book) {
			// A group in front has written all that the references allow, less
			// some bytes.
			big := x.companion("txna ApplicationArgs 0\ntxna ApplicationArgs 1\nbtoi\nbox_create\nassert").ApplicationID
			fund := x.pay(retiOwner, 1_000_000_000)
			fund.Receiver = big.Address()
			x.must("setup.big", fund)
			x.ready(nil)
			fresh := func() {
				x.place(30_000_000, nil, map[string][]byte{infoOf(1): x.info(nil), x.keysOf(retiAlice): x.places(x.key(0)), x.keysOf(retiBob): x.places(), "poolTemplateApprovalBytes": x.program})
			}
			for i := range len(x.everything()) + 2 {
				for _, spare := range []uint64{0, infoSize} {
					fresh()
					x.before = nil
					// Two that have no place yet, one of them without a box.
					group := append(x.everything(), x.stakes(retiBob, 2*retiUnit, 0), x.stakes(retiManager, 2*retiUnit, 0))[i]
					refs := uint64(0)
					for _, a := range group {
						refs += uint64(len(a.Boxes))
					}
					var fill []tx.Transaction
					for n, left := 0, (refs+uint64(1))*2048-spare; left > 0; n++ {
						size := min(left, 32_768)
						a := x.app(retiStranger, "")
						name := []byte(fmt.Sprint("big", len(x.records), n))
						a.ApplicationID, a.ApplicationArgs, a.Boxes = big, [][]byte{name, word(size)}, []tx.BoxRef{{Name: name}}
						fill = append(fill, a)
						left -= size
					}
					x.step(slices.Concat(fill, x.gas(2), group)...)
				}
			}
		})
		unit("roles", func(x *book) {
			for from := range retiPayee {
				x.ready(nil)
				for _, group := range x.everything() {
					for i := range group {
						group[i].Sender = x.addrs[from]
					}
					x.step(group...)
				}
			}
			for from := range x.pools {
				x.ready(nil)
				for _, group := range x.everything() {
					if len(group) == 1 {
						group[0].Sender = x.pools[from].Address()
						x.step(group...)
					}
				}
			}
		})

		unit("answers", func(x *book) { x.reads() })
		unit("settings", func(x *book) { x.newValidators() })
		unit("names", func(x *book) { x.namesFail() })
		for kind := byte(1); kind <= 5; kind++ {
			unit(fmt.Sprint("gate-", kind), func(x *book) { x.gates(kind) })
		}
		unit("pools", func(x *book) { x.newPools() })
		unit("nodes", func(x *book) { x.moves() })
		unit("stake", func(x *book) { x.finds() })
		unit("limits", func(x *book) { x.limits() })
		unit("children", func(x *book) { x.children() })
		unit("reports", func(x *book) { x.reports() })
		unit("callers", func(x *book) { x.callers() })
		unit("scratch", func(x *book) { x.scratch() })
		unit("shares", func(x *book) { x.shares() })
		unit("tokens", func(x *book) { x.tokens() })
		// Each in a world of its own, since a call for budget takes the number of
		// an application.
		for kind, lefts := range [][]uint64{{150, 200, 250, 900, 1200}, {250, 600, 700, 900, 1200}, {500, 600, 700, 800, 900, 1000, 1100, 1200, 1300}} {
			for _, left := range lefts {
				unit(fmt.Sprintf("budget-%d-%d", kind, left), func(x *book) { x.budget(kind, left) })
			}
		}
		unit("budget-pool", func(x *book) { x.spends() })
		for seed := range uint64(3) {
			unit(fmt.Sprint("random-", seed), func(x *book) { x.random(seed) })
		}
		// The network limits a pool before the validator is full.
		p.run("network", func(w *world) {
			x := newBook(w)
			x.around()
			most := config.Consensus[x.proto].Payouts.MaxBalance
			for _, own := range []uint64{0, 1, most - 1, most, most + 1, math.MaxUint64} {
				x.ready(map[int][]byte{217: word(own), infoPools: {0, 1}})
				x.good(x.call(retiStranger, bookMost, word(1)))
				x.good(x.call(retiStranger, bookLimits))
			}
		}, online(2_000_000_000_000_000))
	})
	p.done(3469, 3471, 3472, 3473, 3474, 3476, 3477, 4031, 5406)
}

// reads compares the answers with the box itself.
func (x *book) reads() {
	keys := x.places(x.key(1), make([]byte, 24), words(7, 8, 9))
	x.place(30_000_000, nil, map[string][]byte{infoOf(1): x.info(map[int][]byte{700: words(11, 12), 892: word(13)}), x.keysOf(retiAlice): keys, x.keysOf(retiBob): make([]byte, 144)})
	b := x.box(infoOf(1))
	ask := func(signature string, args ...[]byte) simulation.TxnGroupResult {
		return x.good(x.call(retiStranger, signature, args...))
	}
	most := config.Consensus[x.proto].Payouts.MaxBalance
	x.says(ask(bookDeposits), words(bookForValidator, bookForPool, retiMbr, bookForStaker))
	x.says(ask(bookLimits), words(1, 1_000_000, 0, 1_000_000, retiUnit, most, bookMostStake, bookOnline/10, 8, 3, 200))
	x.says(ask(bookCount), word(1))
	x.says(ask(askConfig, word(1)), b[:242])
	x.says(ask(askState, word(1)), b[242:268])
	x.says(ask(askOwners, word(1)), b[8:72])
	x.says(ask(bookPools, word(1)), []byte{0, 2}, b[268:304])
	x.says(ask(bookPoolInfo, x.key(1)), b[286:304])
	x.says(ask(bookRatio, word(1)), b[700:900])
	x.says(ask(bookNodes, word(1)), b[900:])
	x.says(ask(bookNames), word(retiNFD))
	x.says(ask(bookMost, word(1)), word(bookMostStake/2))
	x.says(ask(bookMustPay, x.addrs[retiAlice][:]), flag(false))
	x.says(ask(bookMustPay, x.addrs[retiOwner][:]), flag(true))
	x.says(ask(bookStaked, x.addrs[retiAlice][:]), []byte{0, 2}, x.key(1), words(7, 8, 9))
	x.says(ask(bookStaked, x.addrs[retiBob][:]), []byte{0, 0})
	x.says(ask(bookStaked, x.addrs[retiOwner][:]), []byte{0, 0})
	for n := uint64(1); n <= 24; n++ {
		x.says(ask(askPool, word(1), word(n)), b[268+18*(n-1):][:8])
	}
	for _, n := range []uint64{0, 25, 1 << 40, math.MaxUint64} {
		x.bad(x.call(retiStranger, askPool, word(1), word(n)))
	}
	for _, n := range []uint64{0, 1, 24, 25, 46, 47, 1 << 60, 1 << 63, (math.MaxUint64-15)/18 + 1, math.MaxUint64/18 + 2, math.MaxUint64} {
		x.step(x.call(retiStranger, bookPoolInfo, words(1, n, 0)))
	}
	for _, signature := range []string{askConfig, askState, askOwners, bookPools, bookMost, bookRatio, bookNodes} {
		for _, of := range []uint64{0, 2, math.MaxUint64} {
			a := x.call(retiStranger, signature, word(of))
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(infoOf(of))})
			x.bad(a)
		}
	}
	for _, own := range []uint64{0, 1, bookMostStake/2 - 1, bookMostStake / 2, bookMostStake/2 + 1} {
		for _, count := range []byte{0, 1, 2, 24} {
			x.ready(map[int][]byte{217: word(own), infoPools: {0, count}})
			x.step(x.call(retiStranger, bookMost, word(1)))
			x.step(x.call(retiStranger, bookPools, word(1)))
		}
	}
	x.ready(map[int][]byte{268: bytes.Repeat(slices.Concat(word(5), []byte{0, 1}, word(6)), 24)})
	x.good(x.call(retiStranger, bookPools, word(1)))
	x.ready(map[int][]byte{268: word(0)})
	x.says(x.good(x.call(retiStranger, bookPools, word(1))), []byte{0, 0})
}

// newValidators tries every setting at both sides of its limits.
func (x *book) newValidators() {
	x.ready(nil)
	nobody := make([]byte, 32)
	for _, tc := range []struct {
		at   int
		data []byte
		ok   bool
	}{
		{0, word(99), true}, {8, nobody, false}, {8, x.addrs[retiBob][:], false}, {40, nobody, false},
		{80, []byte{0}, true}, {80, []byte{1}, true}, {80, []byte{2}, true}, {80, []byte{5}, false}, {80, []byte{255}, false},
		{169, half(0), false}, {169, half(1), true}, {169, half(1_000_000), true}, {169, half(1_000_001), false},
		{173, half(0), true}, {173, half(1_000_000), true}, {173, half(1_000_001), false}, {177, nobody, false},
		{209, word(retiUnit - 1), false}, {209, word(math.MaxUint64), true},
		{217, word(math.MaxUint64), true}, {225, []byte{0}, false}, {225, []byte{1}, true}, {225, []byte{3}, true}, {225, []byte{4}, false},
		{226, word(1), false}, {226, word(math.MaxUint64), true}, {234, word(7), true},
	} {
		if x.step(x.validator(retiOwner, map[int][]byte{tc.at: tc.data})...) != tc.ok {
			x.t.Fatal(x.arm, "setting", tc.at, tc.data)
		}
		if tc.ok {
			b := x.box(infoOf(2))
			want := x.settings(map[int][]byte{tc.at: tc.data})
			copy(want, word(2))
			if !bytes.Equal(b, append(want, make([]byte, 850)...)) {
				x.t.Fatalf("%s wrote %x", x.arm, b)
			}
			x.ready(nil)
		}
	}
	x.good(x.validator(retiOwner, map[int][]byte{173: half(0), 177: nobody})...)
	x.ready(nil)
	for late := range uint64(6) { // one of these ends at this moment
		at := x.now() + late*5
		if x.step(x.validator(retiOwner, map[int][]byte{226: word(at)})...) {
			x.ready(nil)
		}
	}
	x.place(30_000_000, map[string]any{"numV": uint64(math.MaxUint64)}, nil)
	x.bad(x.validator(retiOwner, nil)...)
	// Changes of the settings.
	x.ready(nil)
	of := []byte(infoOf(1))
	holds := func(at int, want ...[]byte) {
		x.t.Helper()
		all := slices.Concat(want...)
		if got := x.box(string(of))[at:][:len(all)]; !bytes.Equal(got, all) {
			x.t.Fatalf("%s holds %x at %d, want %x", x.arm, got, at, all)
		}
	}
	x.good(x.call(retiOwner, bookManager, word(1), x.addrs[retiBob][:]))
	holds(40, x.addrs[retiBob][:])
	x.bad(x.call(retiOwner, bookManager, word(1), nobody))
	x.bad(x.call(retiBob, bookManager, word(1), nobody))
	x.good(x.call(retiOwner, bookPayee, word(1), x.addrs[retiBob][:]))
	holds(177, x.addrs[retiBob][:])
	x.bad(x.call(retiOwner, bookPayee, word(1), nobody))
	x.good(x.call(retiOwner, bookSunset, word(1), word(3), word(4)))
	holds(226, words(3, 4))
	for kind := range byte(6) {
		ok := kind < 4
		if x.step(x.rewards(retiOwner, kind, x.addrs[retiBob][:], uint64(x.card), 2, 3, 4)) != ok {
			x.t.Fatal(x.arm, "kind", kind)
		}
		if ok {
			holds(80, []byte{kind}, x.addrs[retiBob][:], words(uint64(x.card), 2, 3, 4, 7))
			holds(161, word(8))
		}
		x.step(x.rewards(retiOwner, kind, nobody, uint64(x.card)))
	}
}

// namesFail has names of every kind and answers of their registry.
func (x *book) namesFail() {
	x.ready(nil)
	all := func() {
		for _, group := range [][]tx.Transaction{
			x.validator(retiOwner, map[int][]byte{72: word(uint64(x.card))}),
			x.validator(retiOwner, map[int][]byte{80: {3}, 113: word(uint64(x.card))}),
			x.validator(retiOwner, map[int][]byte{80: {4}, 113: word(uint64(x.card))}),
			{x.call(retiOwner, bookNFD, word(1), word(uint64(x.card)), text("other"))},
			{x.rewards(retiOwner, 3, x.addrs[retiBob][:], uint64(x.card))},
			{x.adds(0, 1, 2, 3, 4)},
		} {
			if x.step(group...) {
				x.ready(map[int][]byte{72: word(uint64(x.card))})
			}
		}
	}
	x.ready(map[int][]byte{72: word(uint64(x.card))})
	all()
	for _, answer := range []string{"", "\x80", "123", ok4, ok4 + "\x00", ok4 + "\x7f", "1234\x80", ok4 + "\xff\x00"} {
		x.answers(x.names, genuineNFD, []byte(answer))
		all()
	}
	x.set(x.names, string(unhex(method(genuineNFD))), nil)
	all()
	x.answers(x.names, genuineNFD, []byte(ok4+"\x80"))
	for _, name := range []any{nil, uint64(5), []byte{}, bytes.Repeat([]byte("n"), 120)} {
		x.set(x.card, "i.name", name)
		all()
	}
	x.set(x.card, "i.name", []byte("alice.algo"))
	for _, who := range []any{nil, uint64(5), []byte{}, x.addrs[retiOwner][:31], x.addrs[retiManager][:], x.addrs[retiBob][:]} {
		x.set(x.card, "i.owner.a", who)
		all()
	}
	x.set(x.card, "i.owner.a", x.addrs[retiBob][:])
	x.ready(map[int][]byte{72: word(uint64(x.card))})
	unnamed := x.adds(1, 1, 2, 3, 4)
	unnamed.ForeignApps = x.pools[:]
	x.bad(unnamed)
	// The name goes once nobody of the validator owns it.
	for _, who := range []int{retiOwner, retiManager, retiBob} {
		x.set(x.card, "i.owner.a", x.addrs[who][:])
		x.ready(map[int][]byte{72: word(uint64(x.card))})
		x.good(x.adds(1, 1, 2, 3, 4))
		if got := binary.BigEndian.Uint64(x.box(infoOf(1))[72:]); (got != 0) != (who != retiBob) {
			x.t.Fatal(x.arm, "name", got, "of", who)
		}
	}
}

// gates tries to stake with what one kind of validator asks for.
func (x *book) gates(kind byte) {
	mine, other := uint64(x.token), uint64(x.issue()) // both of the owner
	x.must("setup.join", x.transfer(retiAlice, x.addrs[retiAlice], basics.AssetIndex(other), 0))
	x.must("setup.give", x.transfer(retiOwner, x.addrs[retiAlice], x.token, 5), x.transfer(retiOwner, x.addrs[retiAlice], basics.AssetIndex(other), 5))
	segment := x.nfd("one.alice.algo", retiAlice, retiPayee)
	x.set(segment, "i.parentAppID", word(uint64(x.card)))
	try := func(creator int, assets []uint64, least uint64, wanted ...uint64) {
		x.t.Helper()
		x.ready(map[int][]byte{80: {kind}, 81: x.addrs[creator][:], 113: words(assets...), 145: word(least)})
		for _, id := range wanted {
			group := x.stakes(retiAlice, 2*retiUnit, id)
			group[1].ForeignApps = []basics.AppIndex{x.names, x.card, segment, x.pools[0]}
			group[1].ForeignAssets = []basics.AssetIndex{x.token, basics.AssetIndex(other)}
			x.step(group...)
			group[1].ForeignAssets = nil
			x.step(group...)
			group[1].ForeignApps = []basics.AppIndex{x.names, x.pools[0]}
			group[1].ForeignAssets = []basics.AssetIndex{x.token, basics.AssetIndex(other)}
			x.step(group...)
			for _, fee := range []uint64{1000, 2000, 3000} {
				group[1].ForeignApps = []basics.AppIndex{x.names, x.card, segment, x.pools[0]}
				group[1].Fee.Raw = fee
				x.step(group...)
			}
		}
	}
	all := []uint64{0, mine, other, 1, uint64(x.card), uint64(segment)}
	switch kind {
	case 1:
		for _, least := range []uint64{0, 1, 5, 6} {
			try(retiOwner, make([]uint64, 4), least, all...)
			try(retiBob, make([]uint64, 4), least, mine)
		}
		// One is the least, even if the validator asks for zero.
		unheld := x.issue()
		x.ready(map[int][]byte{80: {1}, 81: x.addrs[retiOwner][:]})
		group := x.stakes(retiAlice, 2*retiUnit, uint64(unheld))
		group[1].ForeignApps, group[1].ForeignAssets = x.pools[:1], []basics.AssetIndex{unheld}
		x.bad(group...)
	case 2:
		for i := range 4 {
			list := make([]uint64, 4)
			list[i] = mine
			try(retiOwner, list, 0, mine, other)
		}
		try(retiOwner, []uint64{other, 7, 8, 9}, 5, all...)
		try(retiOwner, []uint64{other, 7, 8, 9}, 6, all...)
		try(retiOwner, make([]uint64, 4), 1, all...)
	case 3:
		for _, listed := range [][]int{{}, {retiOwner}, {retiBob, retiAlice, retiOwner}, {retiBob, retiAlice}} {
			x.lists(x.card, listed...)
			try(retiBob, []uint64{uint64(x.card), 0, 0, 0}, 0, all...)
		}
		zero := make([]byte, 32)
		for _, list := range [][]byte{append(zero, x.addrs[retiOwner][:]...), x.addrs[retiOwner][:31], x.addrs[retiOwner][1:], append(slices.Clone(x.addrs[retiBob][:]), 1)} {
			x.set(x.card, "read_property", list)
			try(retiBob, []uint64{uint64(x.card), 0, 0, 0}, 0, mine)
		}
		x.set(x.card, "read_property", nil) // it fails
		try(retiBob, []uint64{uint64(x.card), 0, 0, 0}, 0, mine)
		try(retiBob, []uint64{0, 0, 0, 0}, 0, mine)
	case 4:
		parent := []uint64{uint64(x.card), 0, 0, 0}
		try(retiBob, parent, 0, all...)
		try(retiBob, []uint64{uint64(segment), 0, 0, 0}, 0, uint64(segment))
		x.set(segment, "i.owner.a", x.addrs[retiBob][:])
		for _, listed := range [][]int{{}, {retiBob}, {retiBob, retiAlice}} {
			x.lists(segment, listed...)
			try(retiBob, parent, 0, uint64(segment))
		}
		for _, who := range []any{nil, uint64(3), []byte{}} {
			x.set(segment, "i.owner.a", who)
			try(retiBob, parent, 0, uint64(segment))
		}
		x.set(segment, "i.owner.a", x.addrs[retiAlice][:])
		for _, v := range []any{nil, uint64(x.card), []byte{}, make([]byte, 9), word(uint64(x.card))[4:]} {
			x.set(segment, "i.parentAppID", v)
			try(retiBob, parent, 0, uint64(segment))
		}
		x.set(segment, "i.parentAppID", word(uint64(x.card)))
		x.answers(x.names, genuineNFD, []byte(ok4+"\x00"))
		try(retiBob, parent, 0, uint64(segment))
	case 5: // no method writes this kind
		try(retiBob, make([]uint64, 4), 0, 0)
	}
}

// newPools fills nodes and a validator.
func (x *book) newPools() {
	x.ready(nil)
	for _, node := range []uint64{0, 9, math.MaxUint64} {
		x.bad(x.pool(retiOwner, node)...)
	}
	r := x.good(x.pool(retiOwner, 1)...) // the second place of the first node
	id := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns[0].ApplyData.ApplicationID
	x.says(r, words(1, 3, uint64(id)))
	b := x.box(infoOf(1))
	if b[243] != 3 || !bytes.Equal(b[268+36:][:8], word(uint64(id))) || !bytes.Equal(b[908:916], word(uint64(id))) {
		x.t.Fatalf("%s wrote %x", x.arm, b)
	}
	x.bad(x.pool(retiOwner, 1)...)
	for node := uint64(2); node <= 8; node++ {
		x.good(x.pool(retiManager, node)...)
	}
	for _, places := range []byte{0, 1, 3} {
		x.ready(map[int][]byte{225: {places}})
		x.step(x.pool(retiOwner, 1)...)
		x.step(x.pool(retiOwner, 3)...)
	}
	for _, count := range []byte{0, 22, 23, 24, 25} {
		x.ready(map[int][]byte{infoPools: {0, count}})
		x.step(x.pool(retiOwner, 5)...)
		x.step(x.pool(retiOwner, 5)...)
	}
	x.ready(map[int][]byte{infoPools: {1, 1}})
	x.bad(x.pool(retiOwner, 5)...)
	for _, least := range []uint64{0, retiUnit - 1} { // the pool itself refuses
		x.ready(map[int][]byte{209: word(least)})
		x.bad(x.pool(retiOwner, 5)...)
	}
	// Programs that are missing, short, or no programs.
	for _, size := range []int{0, 1, 4095, 4096, 4097, 4577, 8192, 8193, 10_000} {
		boxes := map[string][]byte{infoOf(1): x.info(nil)}
		if size > 0 {
			boxes["poolTemplateApprovalBytes"] = append(bytes.Clone(x.program), make([]byte, 10_000)...)[:size]
		}
		x.place(30_000_000, nil, boxes)
		group := x.pool(retiOwner, 5)
		for range 3 {
			group[1].Boxes = append(group[1].Boxes, tx.BoxRef{})
		}
		x.step(group...)
	}
}

func (x *book) moves() {
	move := func(id basics.AppIndex, node uint64) tx.Transaction {
		return x.call(retiOwner, bookMove, word(1), word(uint64(id)), word(node))
	}
	x.ready(nil)
	for _, node := range []uint64{0, 1, 2, 3, 8, 9, math.MaxUint64} {
		for i := range x.pools {
			if x.step(move(x.pools[i], node)) {
				x.ready(nil)
			}
		}
	}
	x.good(move(x.pools[0], 2))
	b := x.box(infoOf(1))
	if want := slices.Concat(make([]byte, 24), words(uint64(x.pools[1]), uint64(x.pools[0]))); !bytes.Equal(b[900:940], want) {
		x.t.Fatalf("%s moved to %x", x.arm, b[900:])
	}
	x.bad(move(x.pools[1], 2))
	x.good(move(x.pools[1], 8))
	x.good(move(x.pools[0], 1))
	x.bad(move(5, 1))
	x.step(move(0, 1)) // an empty place
	x.step(move(0, 5))
	for at := range 24 {
		all := make([]byte, 192)
		copy(all[8*at:], word(uint64(x.pools[1])))
		x.ready(map[int][]byte{900: all})
		x.step(move(x.pools[1], uint64(at/3+1)))
		x.step(move(x.pools[1], uint64((at/3+3)%8+1)))
	}
	full := words(9, 9, 9)
	x.ready(map[int][]byte{924: append(full, word(uint64(x.pools[0]))...), 225: {3}})
	x.bad(move(x.pools[0], 2))
	x.set(x.pools[0], string(unhex(method(retiOffline))), nil)
	x.ready(nil)
	x.bad(move(x.pools[0], 5))
}

// finds has stakers in several pools with and without room.
func (x *book) finds() {
	const algo = retiUnit
	old := words(9, 1, 5)
	find := func(of uint64, who int, amount uint64) {
		x.step(x.call(retiAlice, bookFind, word(of), x.addrs[who][:], word(amount)))
	}
	for _, keys := range [][][]byte{nil, {}, {x.key(0)}, {x.key(1)}, {old}, {old, x.key(1), x.key(0)}, {make([]byte, 24), x.key(1)}, {old, old, old, old, old, x.key(1)},
		{old, old, old, old, old, old}} {
		for _, staked := range [][2]uint64{{20, 30}, {75, 30}, {30, 75}, {75, 75}, {74, 74}} {
			boxes := map[string][]byte{infoOf(1): x.info(map[int][]byte{278: word(staked[0] * algo), 296: word(staked[1] * algo)})}
			if keys != nil {
				boxes[x.keysOf(retiAlice)] = x.places(keys...)
			}
			x.place(30_000_000, nil, boxes)
			for _, amount := range []uint64{0, algo - 1, algo, algo + 1, 45 * algo, 45*algo + 1, math.MaxUint64 - 20*algo, math.MaxUint64} {
				find(1, retiAlice, amount)
			}
			find(0, retiAlice, algo)
			find(2, retiAlice, algo)
			for _, amount := range []uint64{0, bookForStaker - 1, bookForStaker, algo, algo + bookForStaker - 1, algo + bookForStaker, 100*algo - 1, 100 * algo, 100*algo + bookForStaker} {
				if x.step(x.stakes(retiAlice, amount, 0)...) {
					x.place(30_000_000, nil, boxes)
				}
			}
		}
	}
	x.place(30_000_000, nil, map[string][]byte{infoOf(1): x.info(nil), x.keysOf(retiAlice): x.places(words(1, 0, 5))})
	find(1, retiAlice, algo)
	// Who is new, and what is counted.
	for _, tc := range []struct {
		keys              [][]byte
		validator, others uint64
	}{{nil, 1, 1}, {[][]byte{}, 1, 1}, {[][]byte{old}, 1, 0}, {[][]byte{old, x.key(0)}, 0, 0}} {
		boxes := map[string][]byte{infoOf(1): x.info(nil)}
		amount := uint64(3 * algo)
		if tc.keys != nil {
			boxes[x.keysOf(retiAlice)] = x.places(tc.keys...)
		} else {
			amount -= bookForStaker
		}
		x.place(30_000_000, nil, boxes)
		r := x.good(x.stakes(retiAlice, 3*algo, 0)...)
		x.says(r, x.key(0))
		b := x.box(infoOf(1))
		want := slices.Concat(word(3+tc.validator), word(50*algo+amount), word(100), word(uint64(x.pools[0])), []byte{0, 5}, word(40*algo))
		if !bytes.Equal(b[244:286], want) {
			x.t.Fatalf("%s wrote %x, want %x", x.arm, b[244:286], want)
		}
		x.holds(map[string]basics.TealValue{"init": s("\x80"), "numV": u(1), "numStakers": u(9 + tc.others), "staked": u(60*algo + amount)})
		inner := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns
		if inner[0].Txn.Amount.Raw != amount || inner[0].Txn.Receiver != x.pools[0].Address() {
			x.t.Fatal(x.arm, "sent", inner[0].Txn)
		}
	}
}

// limits has totals at the most that a validator can have, and numbers that no
// call gets to.
func (x *book) limits() {
	const algo = retiUnit
	for _, total := range []uint64{0, bookMostStake - 2*algo - 1, bookMostStake - 2*algo, bookMostStake, math.MaxUint64 - 2*algo, math.MaxUint64} {
		x.ready(map[int][]byte{infoStaked: word(total)})
		x.step(x.stakes(retiAlice, 2*algo, 0)...)
	}
	for _, at := range []uint64{0, 1, math.MaxUint64} {
		x.ready(map[int][]byte{226: word(at)})
		x.step(x.stakes(retiAlice, 2*algo, 0)...)
	}
	for late := range uint64(6) {
		x.ready(nil)
		x.must("setup.sunset", x.call(retiOwner, bookSunset, word(1), word(x.now()+late*5), word(0)))
		x.step(x.stakes(retiAlice, 2*algo, 0)...)
	}
	// No such validator, then one too many of everything.
	x.ready(nil)
	missing := x.stakes(retiAlice, 2*algo, 0)
	missing[1].ApplicationArgs[1] = word(2)
	missing[1].Boxes = append(missing[1].Boxes, tx.BoxRef{Name: []byte(infoOf(2))})
	x.bad(missing...)
	x.ready(map[int][]byte{infoStakers: word(math.MaxUint64)})
	x.bad(x.stakes(retiBob, 2*algo, 0)...)
	for _, k := range []string{"numStakers", "staked"} {
		x.place(30_000_000, map[string]any{k: uint64(math.MaxUint64)}, map[string][]byte{infoOf(1): x.info(nil)})
		x.bad(x.stakes(retiBob, 2*algo, 0)...)
	}
	for _, count := range []byte{0, 1, 3} {
		x.ready(map[int][]byte{infoPools: {0, count}})
		x.step(x.stakes(retiAlice, 2*algo, 0)...)
		x.step(x.stakes(retiAlice, 60*algo, 0)...)
	}
}

// children has pools that answer in other ways.
func (x *book) children() {
	id := x.pools[0]
	try := func() {
		if x.step(x.stakes(retiAlice, 2*retiUnit, 0)...) {
			x.ready(nil)
		}
	}
	x.ready(nil)
	for _, answer := range []string{"", "12", "123", "1234", "12345", ok4 + "12345678", ok4 + "123456789"} {
		x.answers(id, retiAdd, []byte(answer))
		try()
	}
	x.set(id, string(unhex(method(retiAdd))), nil)
	try()
	x.answers(id, retiAdd, []byte(ok4+"12345678"))
	for _, k := range []string{"numStakers", "staked"} {
		for _, v := range []any{nil, uint64(0), uint64(65_535), uint64(65_536), uint64(math.MaxUint64)} {
			x.set(id, k, v)
			try()
		}
		x.set(id, k, uint64(5))
	}
}

// reports has pools that add and remove stake.
func (x *book) reports() {
	const most = math.MaxUint64
	x.ready(nil)
	r := x.good(x.adds(1, 5, 6, 7, 8))
	b := x.box(infoOf(1))
	if !bytes.Equal(b[252:268], words(50*retiUnit+5, 106)) || !bytes.Equal(b[296:304], word(30*retiUnit+5)) {
		x.t.Fatalf("%s wrote %x", x.arm, b)
	}
	if got := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs; got[0] != string(slices.Concat(unhex("b3e47c3d"), word(1), []byte{0, 2}, word(uint64(x.pools[1])), words(7, 8, 5, 6))) {
		x.t.Fatalf("%s logged %x", x.arm, got)
	}
	for _, change := range []map[int][]byte{nil, {278: word(0), infoStaked: word(1)}, {278: word(0), infoStaked: word(0)}} {
		x.ready(change)
		for _, n := range [][2]uint64{{0, 0}, {most, 0}, {0, most}, {most - 60*retiUnit, 0}, {most - 60*retiUnit + 1, 0}, {most - 50*retiUnit, 0}, {0, most - 100}, {0, most - 99}} {
			if x.step(x.adds(0, n[0], n[1], most, most)) {
				x.ready(change)
			}
		}
	}
	x.place(30_000_000, map[string]any{"staked": uint64(most)}, map[string][]byte{infoOf(1): x.info(nil)})
	x.bad(x.adds(0, 1, 0, 0, 0))
	x.good(x.adds(0, 0, 1, 0, 0))

	// Removals of every size, with and without tokens.
	for _, change := range []map[int][]byte{nil, {infoToken: word(0)}, {infoStaked: word(5)}, {infoStakers: word(0)}, {276: {0, 0}, 294: {0, 0}}} {
		for i := range x.pools {
			for _, n := range [][2]uint64{{0, 0}, {5, 0}, {0, 5}, {5, 100}, {5, 101}, {20 * retiUnit, 0}, {20*retiUnit + 1, 0}, {6, 1}, {most, most}} {
				for _, leaves := range []bool{false, true} {
					x.place(30_000_000, nil, map[string][]byte{infoOf(1): x.info(change), x.keysOf(retiAlice): x.places(x.key(i))})
					x.step(x.removes(i, retiAlice, n[0], n[1], leaves))
				}
			}
		}
	}
	x.place(30_000_000, map[string]any{"staked": uint64(4)}, map[string][]byte{infoOf(1): x.info(nil), x.keysOf(retiAlice): x.places(x.key(0))})
	x.bad(x.removes(0, retiAlice, 5, 0, true))
	x.good(x.removes(0, retiAlice, 4, 0, true))
	// The places of a staker.
	old := words(9, 1, 5)
	for _, keys := range [][][]byte{nil, {}, {old}, {x.key(1)}, {x.key(0), x.key(1)}, {old, x.key(0)}, {x.key(0), x.key(0)}, {words(1, 1, 7)}, {old, old, old, old, old, x.key(0)}} {
		boxes := map[string][]byte{infoOf(1): x.info(nil)}
		if keys != nil {
			boxes[x.keysOf(retiAlice)] = x.places(keys...)
		}
		x.place(30_000_000, nil, boxes)
		x.step(x.removes(0, retiAlice, 5, 0, true))
		x.step(x.removes(0, retiAlice, 5, 7, false))
		x.step(x.removes(1, retiAlice, 5, 7, true))
	}
	for _, leaves := range []byte{0x7f, 0xff, 1} {
		x.ready(nil)
		a := x.removes(0, retiAlice, 5, 0, true)
		a.ApplicationArgs[5] = []byte{leaves}
		x.step(a)
	}
	// Pool 1 refuses to pay.
	x.ready(nil)
	x.set(x.pools[0], string(unhex(method(retiPay))), nil)
	x.bad(x.removes(1, retiBob, 5, 6, false))
	x.good(x.removes(0, retiBob, 5, 6, false))
}

// scratch reads what the registry leaves in slot 255 for the rest of the group.
func (x *book) scratch() {
	peek := x.companion("txn GroupIndex\nint 1\n-\ngloads 255\ndup\nlen\nassert\nlog")
	saw := func(want []byte, group ...tx.Transaction) {
		x.t.Helper()
		r := x.good(append(group, peek)...)
		if logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs; len(logs) != 1 || logs[0] != string(want) {
			x.t.Fatalf("%s: slot 255 has %x, want %x", x.arm, logs, want)
		}
	}
	x.ready(nil)
	saw(slices.Concat(x.key(0), []byte{0}), x.stakes(retiAlice, 2*retiUnit, 0)...)
	x.ready(nil)
	saw(slices.Concat(x.key(0), []byte{0xc0}), x.stakes(retiBob, 2*retiUnit, 0)...)
	x.ready(nil)
	saw([]byte{0x80}, x.removes(0, retiAlice, 5, 0, true))
}

// callers has keys that do not fit the caller.
func (x *book) callers() {
	id := uint64(x.pools[0])
	x.ready(nil)
	for _, key := range [][]byte{words(1, 1, id), words(0, 1, id), words(2, 1, id), words(1, 0, id), words(1, 2, id), words(1, 3, id), words(1, 24, id), words(1, 25, id),
		words(1, math.MaxUint64, id), words(1, 1, uint64(x.pools[1])), words(1, 2, uint64(x.pools[1])), words(1, 1, 0)} {
		for _, group := range [][]tx.Transaction{{x.adds(0, 1, 2, 3, 4)}, {x.removes(0, retiAlice, 1, 1, false)}} {
			group[0].ApplicationArgs[1] = key
			group[0].Boxes = append(group[0].Boxes, tx.BoxRef{Name: []byte(infoOf(binary.BigEndian.Uint64(key)))})
			x.step(group...)
		}
	}
	for _, k := range []string{"validatorId", "poolId"} {
		for _, v := range []any{nil, uint64(0), uint64(2)} {
			x.set(x.pools[0], k, v)
			x.step(x.adds(0, 1, 2, 3, 4))
			x.step(x.removes(0, retiAlice, 1, 1, false))
		}
		x.set(x.pools[0], k, uint64(1))
	}
	x.good(x.adds(0, 1, 2, 3, 4))
}

// shares divides the tokens of an epoch of ten rounds.
func (x *book) shares() {
	ask := func(i int) bool { return x.step(x.report(i, askRatio, word(1))) }
	for _, change := range []map[int][]byte{nil, {infoPools: {0, 0}}, {infoPools: {0, 1}}, {infoPools: {0, 24}}, {infoStaked: word(0)}, {infoStaked: word(3)}, {268: word(0)},
		{278: word(math.MaxUint64), infoStaked: word(math.MaxUint64)}, {278: word(math.MaxUint64), infoStaked: word(1)}, {278: word(0)}, {169: half(0), 892: word(5)}} {
		x.ready(change)
		ask(1)
		ask(0)
		ask(0)
	}
	x.ready(nil)
	x.good(x.report(0, askRatio, word(1)))
	if b := x.box(infoOf(1)); !bytes.Equal(b[700:716], words(400_000, 600_000)) || !bytes.Equal(b[892:900], word(uint64(x.l.Latest()))) {
		x.t.Fatalf("%s wrote %x", x.arm, b[700:])
	}
	// Later in the same epoch, after a payout, and in later epochs.
	round := uint64(x.l.Latest())
	for _, last := range []uint64{3, round, 0} {
		x.set(x.pools[0], "lastPayout", last)
		for range 13 {
			ask(0)
		}
	}
	for _, v := range []any{nil, uint64(7)} {
		x.set(x.pools[0], "lastPayout", v)
		x.ready(map[int][]byte{892: word(7)})
		ask(0)
	}
	x.set(x.pools[0], "lastPayout", uint64(7))
	for back := range uint64(25) {
		x.ready(map[int][]byte{892: word(uint64(x.l.Latest()) - back)})
		ask(0)
	}
	a := x.report(0, askRatio, word(2))
	a.Boxes[0].Name = []byte(infoOf(2))
	x.bad(a)
}

// tokens empties a pool that a stand plays. It sends nothing, so only a pool
// without spare tokens can be emptied.
func (x *book) tokens() {
	empty := func(from int) bool { return x.step(x.call(from, bookEmpty, word(1), x.addrs[retiAlice][:])) }
	for _, held := range []uint64{0, 4999, 5000, 5001} {
		for _, change := range []map[int][]byte{{}, {infoToken: word(0)}, {268: word(0)}, {infoToken: word(77)}} {
			change[infoHeldBack] = word(held)
			x.ready(change)
			empty(retiManager)
			empty(retiOwner)
		}
	}
	x.ready(map[int][]byte{infoHeldBack: word(5000)})
	x.says(x.good(x.call(retiOwner, bookEmpty, word(1), x.addrs[retiAlice][:])), word(0))
	x.forms([]tx.Transaction{x.call(retiOwner, bookEmpty, word(1), x.addrs[retiAlice][:])})
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.ForeignApps = nil }, func(a *tx.Transaction) { a.ForeignAssets = nil }, func(a *tx.Transaction) { a.Boxes = nil }, func(a *tx.Transaction) { a.Fee.Raw = 1000 }} {
		a := x.call(retiOwner, bookEmpty, word(1), x.addrs[retiAlice][:])
		change(&a)
		x.bad(a)
	}
	x.set(x.pools[0], string(unhex(method(retiPay))), nil)
	empty(retiOwner)
}

// budget leaves little budget for a call, so that it may have to ask for more.
// In between, a call has enough at its first look and too little for the rest.
func (x *book) budget(kind int, left uint64) {
	burn := x.companion("txna ApplicationArgs 0\nbtoi\nloop:\ndup\nbz spent\nint 1\n-\nb loop\nspent:\npop")
	burn.ApplicationArgs = [][]byte{word((1400 - 20 - left) / 5)}
	x.ready(nil)
	x.before = []tx.Transaction{burn}
	group := [][]tx.Transaction{
		{x.removes(0, retiAlice, 5, 0, true)},
		{x.call(retiStranger, bookFind, word(1), x.addrs[retiAlice][:], word(60*retiUnit))},
		x.stakes(retiAlice, 2*retiUnit, 0),
	}[kind]
	if left < 300 {
		short := slices.Clone(group)
		short[0].Fee.Raw = 1000
		x.bad(short...)
	}
	x.good(group...)
}

// spends has a pool that leaves too little budget to the registry.
func (x *book) spends() {
	a := x.create(2, 0, 0, 0, "")
	a.ApprovalProgram = teal(x.t, 11, "txn ApplicationID\nbz init\nint 390\nloop:\ndup\nbz spent\nint 1\n-\nb loop\nspent:\npop\nbyte 0x151f7c750000000000000009\nlog\nb done\ninit:\n"+
		setGlobal("numStakers", "int 5")+setGlobal("staked", "int 40000000")+"done:\nint 1")
	a.ClearStateProgram = teal(x.t, 11, "int 1")
	x.pools[0] = x.must("setup.pool", a).Txns[0].Txn.ApplyData.ApplicationID
	fund := x.pay(retiOwner, 1_000_000)
	fund.Receiver = x.pools[0].Address()
	x.must("setup.fund", fund)
	x.addrs = append(x.addrs, fund.Receiver)
	x.ready(nil)
	group := x.stakes(retiAlice, 2*retiUnit, 0)
	group[1].Fee.Raw = 3000
	x.bad(group...)
	group[1].Fee.Raw = 4000
	x.good(group...)
}

// random lets the pools and three stakers report at random. The stands follow
// what the registry has sent them.
func (x *book) random(seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 105))
	pick := func(n ...uint64) uint64 { return n[rng.IntN(len(n))] }
	x.ready(map[int][]byte{278: word(0), 296: word(0), 276: {0, 0}, 294: {0, 0}, infoStaked: word(0), infoStakers: word(0)})
	x.place(30_000_000, map[string]any{"staked": uint64(0), "numStakers": uint64(0)}, map[string][]byte{infoOf(1): x.box(infoOf(1)), "poolTemplateApprovalBytes": x.program})
	for range 60 {
		i, who := rng.IntN(2), []int{retiAlice, retiBob, retiManager}[rng.IntN(3)]
		switch rng.IntN(8) {
		case 0, 1, 2:
			x.step(x.stakes(who, pick(1, 2, 20, 60, 80)*retiUnit, 0)...)
		case 3, 4:
			a := x.removes(i, who, pick(0, 1, 2, 20)*retiUnit, pick(0, 0, 3), rng.IntN(2) == 0)
			a.Boxes[1].Name = []byte(x.keysOf(who))
			x.step(a)
		case 5:
			x.step(x.adds(i, pick(0, 5, retiUnit), pick(0, 9), 1, 2))
		case 6:
			x.step(x.report(0, askRatio, word(1)))
		default:
			x.set(x.pools[i], "staked", pick(0, 10, 40, 75)*retiUnit)
			x.set(x.pools[i], "numStakers", pick(0, 1, 9))
		}
	}
}

// life runs the registry with real pools, a token and two stakers.
func (x *book) life() {
	who := func(i int) []byte { return x.addrs[i][:] }
	x.token = x.issue()
	x.must("setup.join", x.transfer(retiAlice, x.addrs[retiAlice], x.token, 0), x.transfer(retiBob, x.addrs[retiBob], x.token, 0))
	born := x.create(3, 1, 0, 0, method(bookCreate))
	born.ExtraProgramPages = 3
	x.runAt(0, "create", born)
	x.addrs = append(x.addrs, x.id.Address())
	x.boxes = []string{infoOf(1), x.keysOf(retiAlice), x.keysOf(retiBob), "poolTemplateApprovalBytes"}
	send := func(group ...tx.Transaction) simulation.TxnGroupResult {
		x.t.Helper()
		r := x.run(fmt.Sprintf("%04d", len(x.records)), slices.Concat(x.before, group)...)
		stripped(x.world, r)
		if r.FailureMessage != "" {
			x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
		}
		return r
	}
	send(x.pay(retiOwner, 10_000_000))
	send(x.call(retiOwner, bookInit, word(uint64(len(x.program)))))
	for at := 0; at < len(x.program); at += 1000 {
		send(x.call(retiOwner, bookLoad, word(uint64(at)), dynamic(x.program[at:min(at+1000, len(x.program))])))
	}
	send(x.call(retiOwner, bookFinal))
	r := send(x.validator(retiOwner, map[int][]byte{72: word(uint64(x.card)), 169: half(1), 217: word(60 * retiUnit)})...)
	x.says(r, word(1))
	for i := range x.pools {
		r = send(x.pool(retiManager, 1)...)
		x.pools[i] = r.Txns[1].Txn.EvalDelta.InnerTxns[0].ApplyData.ApplicationID
		x.says(r, words(1, uint64(i+1), uint64(x.pools[i])))
		x.addrs = append(x.addrs, x.pools[i].Address())
		x.others = append(x.others, appBox{x.pools[i], "stakers"})
	}
	to := func(from, i int, signature string, args ...[]byte) tx.Transaction {
		a := x.app(from, method(signature), args...)
		a.ApplicationID, a.Boxes, a.Fee.Raw = x.pools[i], retiRefs(0), 200_000
		return a
	}
	pays := func(from, i int, amount uint64) tx.Transaction {
		a := x.pay(from, amount)
		a.Receiver = x.pools[i].Address()
		return a
	}
	// Calls in front name what all others use.
	x.before = x.gas(9)
	for i := range x.pools {
		x.before[i].ForeignApps, x.before[i].Boxes = []basics.AppIndex{x.pools[i]}, retiRefs(1)
	}
	x.before[2].Boxes = []tx.BoxRef{{Name: []byte(infoOf(1))}, {Name: []byte(x.keysOf(retiAlice))}, {Name: []byte(x.keysOf(retiBob))}}
	x.before[2].ForeignApps, x.before[2].ForeignAssets = []basics.AppIndex{x.names, x.card}, []basics.AssetIndex{x.token}
	x.before[3].Accounts = []basics.Address{x.addrs[retiManager], x.addrs[retiPayee], x.addrs[retiSink], x.addrs[retiAlice]}
	x.before[4].Accounts = []basics.Address{x.addrs[retiBob], x.pools[0].Address(), x.pools[1].Address()}
	// What an account holds needs both names in one transaction.
	x.before[5].ForeignApps, x.before[5].ForeignAssets = x.pools[:], []basics.AssetIndex{x.token}
	x.before[6].Accounts, x.before[6].ForeignAssets = x.before[3].Accounts, []basics.AssetIndex{x.token}
	x.before[7].Accounts, x.before[7].ForeignAssets = x.before[4].Accounts, []basics.AssetIndex{x.token}
	// Alone these need no names, and a transaction has room for eight.
	bare := func(from int, signature string, args ...[]byte) tx.Transaction {
		a := x.app(from, method(signature), args...)
		a.Fee.Raw = 200_000
		return a
	}
	send(pays(retiOwner, 0, retiMbr+100_000), to(retiOwner, 0, retiInit))
	send(pays(retiOwner, 1, retiMbr), to(retiOwner, 1, retiInit))
	send(x.transfer(retiOwner, x.pools[0].Address(), x.token, 9_000))

	stake := func(from int, amount uint64) simulation.TxnGroupResult {
		x.t.Helper()
		return send(x.pay(from, amount), bare(from, bookStake, word(1), word(0)))
	}
	state := func(numbers ...uint64) { // stakers, stake, tokens held, then stakers and stake of each pool
		x.t.Helper()
		b := x.box(infoOf(1))
		got := []uint64{binary.BigEndian.Uint64(b[244:]), binary.BigEndian.Uint64(b[252:]), binary.BigEndian.Uint64(b[260:])}
		for i := range x.pools {
			got = append(got, uint64(binary.BigEndian.Uint16(b[276+18*i:])), binary.BigEndian.Uint64(b[278+18*i:]))
		}
		if !slices.Equal(got, numbers) {
			x.t.Fatalf("%s: group %d: totals %v, want %v", x.arm, len(x.records), got, numbers)
		}
		if n := x.state()["staked"].Uint; n != numbers[1] {
			x.t.Fatal(x.arm, "staked", n)
		}
		if n := x.world.state()["numStakers"].Uint; n > 3 {
			x.t.Fatal(x.arm, "stakers", n)
		}
	}
	const algo = retiUnit
	stake(retiAlice, 40*algo+bookForStaker)
	state(1, 40*algo, 0, 1, 40*algo, 0, 0)
	stake(retiBob, 30*algo+bookForStaker)
	state(2, 70*algo, 0, 1, 40*algo, 1, 30*algo)
	stake(retiAlice, 10*algo)
	stake(retiAlice, 20*algo) // over the limit of the first pool
	state(2, 100*algo, 0, 1, 50*algo, 2, 50*algo)
	x.says(send(bare(retiStranger, bookStaked, who(retiAlice))), []byte{0, 2}, words(1, 1, uint64(x.pools[0])), words(1, 2, uint64(x.pools[1])))

	// Epochs of one round. Stake counts 320 rounds after it came.
	send(pays(retiStranger, 0, 5*algo), to(retiStranger, 0, retiEpoch))
	for x.l.Latest() < 420 {
		x.must("setup.wait", x.pay(retiStranger, 0))
	}
	for i := range x.pools {
		send(pays(retiStranger, i, 5*algo), to(retiStranger, i, retiEpoch))
	}
	b := x.box(infoOf(1))
	if held := binary.BigEndian.Uint64(b[260:]); held == 0 || binary.BigEndian.Uint64(b[700:]) == 0 || binary.BigEndian.Uint64(b[252:]) <= 100*algo {
		x.t.Fatalf("%s: no rewards in %x", x.arm, b[242:716])
	}
	// The name has a new owner, so the next report drops it.
	x.set(x.card, "i.owner.a", x.addrs[retiBob][:])
	send(pays(retiStranger, 1, 5*algo), to(retiStranger, 1, retiEpoch))
	if !bytes.Equal(x.box(infoOf(1))[72:80], make([]byte, 8)) {
		x.t.Fatal(x.arm, "the name is still there")
	}
	// Tokens of the second pool come from the first.
	had, _ := x.tokensOf(retiBob)
	send(to(retiBob, 1, retiClaim))
	if got, _ := x.tokensOf(retiBob); got <= had {
		x.t.Fatal(x.arm, "no tokens")
	}
	send(to(retiAlice, 0, retiRemove, who(retiAlice), word(5*algo)))
	send(bare(retiOwner, bookMove, word(1), word(uint64(x.pools[1])), word(4)))
	free, _ := x.tokensOf(retiAlice)
	send(bare(retiOwner, bookEmpty, word(1), who(retiAlice)))
	if got, _ := x.tokensOf(retiAlice); got <= free {
		x.t.Fatal(x.arm, "no tokens left")
	}
	send(to(retiAlice, 0, retiRemove, who(retiAlice), word(0)))
	send(to(retiManager, 1, retiRemove, who(retiAlice), word(0)))
	x.says(send(bare(retiStranger, bookStaked, who(retiAlice))), []byte{0, 0})
	send(to(retiBob, 1, retiRemove, who(retiBob), word(0)))
	state(0, 0, 0, 0, 0, 0, 0)
	stake(retiAlice, 3*algo) // the box is still there
	send(bare(retiOwner, bookSunset, word(1), word(x.now()), word(0)))
	if r := x.run(fmt.Sprintf("%04d", len(x.records)), slices.Concat(x.before, []tx.Transaction{x.pay(retiAlice, algo), bare(retiAlice, bookStake, word(1), word(0))})...); r.FailureMessage == "" {
		x.t.Fatal(x.arm, "past the end")
	}
}

func (x *book) tokensOf(who int) (uint64, bool) {
	h, ok := x.account(x.addrs[who]).Assets[x.token]
	return h.Amount, ok
}

// stripped is withoutSpares for groups in which the pools ask for budget too.
func stripped(w *world, r simulation.TxnGroupResult) {
	w.t.Helper()
	b := &w.records[len(w.records)-1].Result
	b.Writes, b.Clear, b.Effects = nil, nil, nil
	for i, a := range r.Txns {
		effects := a.Txn
		if a.Trace != nil {
			tr, _ := spared(w.t, a.Trace, &effects, nil)
			b.observeTrace(num(i), tr)
		}
		b.Effects = append(b.Effects, protocol.Encode(&effects.ApplyData))
	}
}

// TestM1ValidatorChain runs the ports of the registry and of the pool together. All
// but the programs must be as with the two originals. The registry copies the
// program in parts and wants more than 4,096 bytes, so the smaller port is
// filled up to the size of the original.
func TestM1ValidatorChain(t *testing.T) {
	pool, registry := built(t, "reti"), built(t, "retiregistry-chain")
	original := audit(t, bookPoolDigest)
	if len(pool.approval) > len(original) {
		t.Skip("larger than the original")
	}
	var steps [2][]record
	begin, end := alongside(t, registry.name, "chain")
	for i, p := range []pair{{audit(t, registryDigest), audit(t, bookClearDigest)}, registry.pair} {
		w := openFrom(t, []string{"R2", "TealGo"}[i], p, online(bookOnline))
		begin(w)
		x := newBook(w)
		if i == 1 {
			x.program = append(bytes.Clone(pool.approval), make([]byte, len(original)-len(pool.approval))...)
		}
		x.life()
		steps[i] = w.records
		w.l.Close()
	}
	if len(steps[0]) != len(steps[1]) {
		t.Fatal("other number of groups")
	}
	for i, a := range steps[0] {
		b := steps[1][i]
		if !reflect.DeepEqual(childless(t, a), childless(t, b)) {
			t.Errorf("group %d: %s ends with %s, want %s: %s | %s", i, a.Name, b.Result.Outcome, a.Result.Outcome, b.Failure, a.Failure)
		}
	}
	end(steps[0])
	t.Logf("%d groups with ported pools", len(steps[0]))
}

// bookLater has the limits at which only the port asks for more budget. The
// original has had its last request there, but has less left to do.
// TestM1ValidatorRegistryBudget shows that it does not ask more often for that.
var bookLater = []uint64{54, 80, 172}

// TestM1ValidatorRegistryBudget looks for a pool and stakes with every budget, in
// steps, that a call can have at its start. Where the original passes the port has
// to pass, with no more calls for budget, since the caller pays for them. Only the
// last pool has room.
func TestM1ValidatorRegistryBudget(t *testing.T) {
	p := newPilotIn(t, "MIT/reti/pilots.csv", "retiregistry", "retiregistry", pair{audit(t, registryDigest), audit(t, bookClearDigest)})
	type outcome struct {
		asked int // calls for budget
		e     error
	}
	seen := map[string]map[string]outcome{"R2": {}, "TealGo": {}}
	p.run("budget", func(w *world) {
		x := newBook(w)
		x.around()
		other := words(9, 1, 5)
		for _, n := range []uint64{1, 2, 3, 5, 8, 12, 17, 24} {
			change := map[int][]byte{infoPools: short(n)}
			for i := range n {
				stake := uint64(75 * retiUnit)
				if i == n-1 {
					stake = 0
				}
				change[infoPool+18*int(i)] = slices.Concat(word(uint64(x.pools[0])), []byte{0, 2}, word(stake))
			}
			here := words(1, n, uint64(x.pools[0]))
			for i, keys := range [][][]byte{nil, {}, {other, other, other, other, other}, {other, make([]byte, 24), other}, {here}, {other, other, other, other, other, here}} {
				boxes := map[string][]byte{infoOf(1): x.info(change)}
				if keys != nil {
					boxes[x.keysOf(retiAlice)] = x.places(keys...)
				}
				x.place(30_000_000, nil, boxes)
				for _, call := range [][]tx.Transaction{x.stakes(retiAlice, 2*retiUnit, 0), {x.call(retiStranger, bookFind, word(1), x.addrs[retiAlice][:], word(2*retiUnit))}} {
					signed := w.sign(append(slices.Clone(x.before), call...))
					for budget := 440; budget <= 1100; budget += 5 {
						ran, e := w.again(signed, slices.Repeat([]int{budget}, len(signed)))
						if e != nil && !strings.Contains(e.Error(), "budget") {
							t.Fatal(e)
						}
						seen[w.arm][fmt.Sprintf("%d transactions, %d pools, keys %d, budget %d", len(call), n, i, budget)] = outcome{ran.spares, e}
					}
				}
			}
		}
	}, online(bookOnline))
	var both, port, fewer int
	for name, a := range seen["R2"] {
		b := seen["TealGo"][name]
		switch {
		case a.e == nil && b.e != nil:
			t.Errorf("%s: only the original passes, with %d calls for budget: %v", name, a.asked, b.e)
		case a.e != nil && b.e == nil:
			port++
		case a.e == nil:
			both++
			if b.asked > a.asked {
				t.Errorf("%s: %d calls for budget in the original, %d in the port", name, a.asked, b.asked)
			} else if b.asked < a.asked {
				fewer++
			}
		}
	}
	t.Logf("%d calls: both pass %d times, only the port %d times. The port asks for budget less often in %d", len(seen["R2"]), both, port, fewer)
}
