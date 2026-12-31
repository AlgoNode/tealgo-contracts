//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	valCheck = "validateActions(uint64,(uint8,byte[])[])void"

	valPluginInfo = "(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"
	valPlugins    = "arc58_getPlugins((uint64,address,string)[])" + valPluginInfo
	valNamed      = "arc58_getNamedPlugins(string[])" + valPluginInfo
	valExecutions = "arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]"
	valAllowances = "arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]"

	valMethods = "(byte[4],uint64)[]"
	valSpends  = "(uint64,uint8,uint64,uint64,uint64,bool)[]"
	valOptions = "string,uint8,uint64,uint64," + valMethods + ",bool,bool,bool,bool,uint64,uint64,uint64,uint64,uint64,string," + valSpends + ")"
)

// akitaAnswers is a wallet that says what a test has stored: a box with the
// name of the selector has the answer. A second box can have the answer to one
// question, behind the hash of its arguments.
const akitaAnswers = `txn ApplicationID
bz done
txn OnCompletion
bnz done
txn NumAppArgs
bz done
txna ApplicationArgs 0
byte "store"
==
bz answer
txna ApplicationArgs 1
box_del
pop
txna ApplicationArgs 1
txna ApplicationArgs 2
box_put
b done
answer:
txna ApplicationArgs 1
txn NumAppArgs
int 3
<
bnz key
txna ApplicationArgs 2
concat
key:
sha256
txna ApplicationArgs 0
byte "!"
concat
box_get
bz any
dup
cover 2
extract 0 32
==
bz any
extract 32 0
b say
any:
txna ApplicationArgs 0
box_get
assert
say:
dup
len
bz done
log
done:
int 1
return`

type validator struct {
	*akitaWorld
	escrows string // the method that has them in this revision
}

func (x *validator) store(name string, raw []byte) {
	x.t.Helper()
	a := x.app(akitaOwner, hexOf("store"), []byte(name), raw)
	a.ApplicationID = x.wallet
	a.Boxes = []tx.BoxRef{{Name: []byte(name)}, {}}
	x.must("setup.answer", a)
}

// answer stores what a method returns, also for one question only.
func (x *validator) answer(raw []byte, signature string, args ...[]byte) {
	x.t.Helper()
	name := string(unhex(method(signature)))
	if len(args) == 0 {
		x.store(name, raw)
		return
	}
	key := sha256.Sum256(slices.Concat(args...))
	x.store(name+"!", append(key[:], raw...))
}

// record is what the wallet knows of a plugin.
func (x *validator) record(start, lastValid uint64, methods int, rounds, key bool) []any {
	list := []any{}
	for i := range methods {
		list = append(list, []any{[]byte{1, 2, 3, byte(i)}, uint64(i), uint64(5)})
	}
	return []any{uint64(7), byte(2), lastValid, uint64(3), list, true, rounds, key, false, true, uint64(8), start}
}

func (x *validator) logged(kind string, list ...any) []byte { return []byte(ret(x.t, kind, list)) }

func (x *validator) escrowInfo(there bool) []byte {
	if x.escrows == "arc58_getEscrows(string[])(uint64,bool)[]" {
		id := uint64(0)
		if there {
			id = 1
		}
		return x.logged("(uint64,bool)[]", []any{id, true})
	}
	who := make([]byte, 32)
	if there {
		who[31] = 1
	}
	return x.logged("(uint64,address,bool)[]", []any{uint64(9), who, true})
}

func (x *validator) execution(groups int) []byte {
	list := []any{}
	for range groups {
		list = append(list, bytes.Repeat([]byte{4}, 32))
	}
	return x.logged("(byte[32][],uint64,uint64)[]", []any{list, uint64(1), uint64(2)})
}

func (x *validator) allowed(starts ...uint64) []byte {
	list := []any{}
	for i, start := range starts {
		list = append(list, []any{byte(i), uint64(1), uint64(2), uint64(3), uint64(4), uint64(5), start, true})
	}
	return x.logged("(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]", list...)
}

// knows makes a wallet that has everything, or nothing.
func (x *validator) knows(all bool) {
	x.t.Helper()
	for _, signature := range x.methods() {
		x.store(string(unhex(method(signature)))+"!", make([]byte, 32))
	}
	start, groups := uint64(0), 0
	if all {
		start, groups = 1, 2
	}
	info := x.logged(valPluginInfo, x.record(start, 1<<40, 1, false, true))
	x.answer(info, valPlugins)
	x.answer(info, valNamed)
	x.answer(x.escrowInfo(all), x.escrows)
	x.answer(x.execution(groups), valExecutions)
	x.answer(x.allowed(start, start), valAllowances)
}

func (x *validator) born(selector string, args ...[]byte) tx.Transaction {
	a := x.create(0, 0, 0, 0, selector, args...)
	a.ExtraProgramPages = 1
	return a
}

type akitaAction struct {
	kind byte
	data []byte
}

func (x *validator) actions(list ...akitaAction) []byte {
	all := []any{}
	for _, a := range list {
		all = append(all, []any{a.kind, a.data})
	}
	return encode(x.t, "(uint8,byte[])[]", all)
}

// call has two calls before it that bring boxes and budget.
func (x *validator) call(raw []byte) []tx.Transaction {
	help, also := x.app(akitaUser, ""), x.app(akitaOther, "")
	help.ApplicationID, also.ApplicationID = x.wallet, x.wallet
	for _, signature := range x.methods() {
		help.Boxes = append(help.Boxes, tx.BoxRef{Name: unhex(method(signature))})
		also.Boxes = append(also.Boxes, tx.BoxRef{Name: unhex(method(signature) + hexOf("!"))})
	}
	a := x.app(akitaUser, method(valCheck), word(uint64(x.wallet)), raw)
	a.ForeignApps = []basics.AppIndex{x.wallet}
	a.Fee.Raw = 20_000
	return []tx.Transaction{help, also, a}
}

func (x *validator) methods() []string {
	return []string{valPlugins, valNamed, valExecutions, valAllowances, x.escrows}
}

// one is a proposal with this action between two that need no check.
func (x *validator) one(kind byte, data []byte) []tx.Transaction {
	return x.call(x.actions(akitaAction{90, nil}, akitaAction{kind, data}, akitaAction{90, []byte("x")}))
}

func (x *validator) settings(values ...uint64) []byte {
	b := []byte{}
	for _, v := range values {
		b = append(b, word(v)...)
	}
	return b
}

// options are the fields that both kinds of new plugins end with.
func (x *validator) options(key bool, settings []uint64) []any {
	list := []any{"escrow", byte(1), uint64(2), uint64(3), []any{[]any{[]byte{1, 2, 3, 4}, uint64(6)}}, false, key, true, false}
	for _, v := range settings {
		list = append(list, v)
	}
	return append(list, "https://x", []any{[]any{uint64(1), byte(2), uint64(3), uint64(4), uint64(5), true}})
}

var fair = []uint64{0, 1, 1, 1001, 1001}

func (x *validator) plugin(key bool, settings []uint64) []byte {
	caller := x.addrs[akitaUser]
	return encode(x.t, "(uint64,address,"+valOptions, append([]any{uint64(5), caller[:]}, x.options(key, settings)...))
}

func (x *validator) named(name string) []byte {
	caller := x.addrs[akitaUser]
	return encode(x.t, "(string,uint64,address,"+valOptions, append([]any{name, uint64(5), caller[:]}, x.options(true, fair)...))
}

func (x *validator) upgrade(groups int, first, last uint64) []byte {
	list := []any{}
	for i := range groups {
		list = append(list, bytes.Repeat([]byte{byte(i)}, 32))
	}
	return encode(x.t, "(uint64,byte[32],byte[32][],uint64,uint64)", []any{uint64(5), make([]byte, 32), list, first, last})
}

func (x *validator) spends(escrow string, assets ...uint64) []byte {
	list := []any{}
	for _, a := range assets {
		list = append(list, []any{a, byte(1), uint64(2), uint64(3), uint64(4), true})
	}
	return encode(x.t, "(string,"+valSpends+")", []any{escrow, list})
}

func (x *validator) unspends(escrow string, assets ...uint64) []byte {
	list := []any{}
	for _, a := range assets {
		list = append(list, a)
	}
	return encode(x.t, "(string,uint64[])", []any{escrow, list})
}

func (x *validator) field(name string, value []byte) []byte {
	return encode(x.t, "(string,byte[])", []any{name, value})
}

// wanted has an action of each kind. The first ones want a wallet that has
// what they name, the last ones one that has not.
func (x *validator) wanted() (there, absent, free []akitaAction) {
	caller := x.addrs[akitaUser]
	lease := bytes.Repeat([]byte{3}, 32)
	there = []akitaAction{
		{30, encode(x.t, "(uint64,string,byte[32],byte[32][],uint64,uint64)", []any{uint64(5), "escrow", lease, []any{lease}, uint64(1), uint64(2)})},
		{31, lease},
		{40, encode(x.t, "(uint64,address,string)", []any{uint64(5), caller[:], "escrow"})},
		{41, encode(x.t, "(string,uint64,address,string)", []any{"name", uint64(5), caller[:], "escrow"})},
		{60, x.unspends("escrow", 4, 5)},
		{71, encode(x.t, "(string)", []any{"escrow"})},
	}
	absent = []akitaAction{
		{20, x.plugin(true, fair)}, {21, x.named("name")}, {50, x.spends("escrow", 4, 5)}, {70, encode(x.t, "(string)", []any{"escrow"})},
	}
	free = []akitaAction{
		{10, x.upgrade(2, 1, 2)}, {80, x.field("content_policy", make([]byte, 36))}, {80, x.field("proposal_action_limit", word(1))},
		{80, x.field("min_rewards_impact", word(1000))}, {80, x.field("upgrade_app_ps", x.settings(fair...))}, {90, nil},
	}
	return
}

func akitaValidator(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-validator-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, digest))
	run := func(name string, body func(x *validator)) {
		p.run(name, func(w *world) {
			x := &validator{akitaWorld: newAkita(w), escrows: "arc58_getEscrows(string[])(uint64,bool)[]"}
			if revision == 2 {
				x.escrows = "arc58_getEscrows(string[])(uint64,address,bool)[]"
			}
			x.id = 1
			a := x.app(akitaOwner, "")
			a.ApplicationID = 0
			a.ApprovalProgram, a.ClearStateProgram = teal(t, 11, akitaAnswers), teal(t, 11, "int 1")
			x.wallet = x.must("setup.wallet", a).Txns[0].Txn.ApplyData.ApplicationID
			pay := x.pay(akitaOwner, 50_000_000)
			pay.Receiver = x.wallet.Address()
			x.must("setup.fund", pay)
			x.id = 0
			if name != "create" {
				x.runAt(0, "create", x.born(method("create()void")))
				x.good(x.pay(akitaOwner, 100_000))
			}
			body(x)
		}, calm)
	}
	p.parallel(func() {
		run("create", func(x *validator) {
			x.id = 1
			other := x.app(4, "deadbeef")
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
				a := x.born(method("create()void"))
				a.OnCompletion = oc
				x.runAt(0, "action.create", a, other)
			}
			for _, selector := range []string{"", method(valCheck), "4c5c61", "4c5c61ba00"} {
				x.runAt(0, "method.create", x.born(selector), other)
			}
			x.id = 0
			x.runAt(0, "create", x.born(method("create()void"), []byte("more")))
			for _, selector := range []string{"", method("create()void"), "10d53c", "deadbeef"} {
				x.step(x.app(akitaUser, selector))
			}
			// Without any algo: the call has to pay for the wallet.
			x.knows(true)
			_, _, free := x.wanted()
			x.good(x.call(x.actions(free...))...)
		})

		run("life", func(x *validator) {
			x.knows(true)
			there, absent, free := x.wanted()
			for _, a := range there {
				x.good(x.one(a.kind, a.data)...)
			}
			for _, a := range absent {
				x.bad(x.one(a.kind, a.data)...)
			}
			x.good(x.call(x.actions(free...))...)
			x.good(x.call(x.actions(there[1], there[4], there[5]))...)
			x.good(x.call(x.actions(there[0], there[3]))...)
			x.good(x.call(x.actions(there[2], free[4]))...)
			x.knows(false)
			for _, a := range there {
				x.bad(x.one(a.kind, a.data)...)
			}
			for _, a := range absent {
				x.good(x.one(a.kind, a.data)...)
			}
			x.good(x.call(x.actions(absent[2], absent[3]))...)
			x.good(x.call(x.actions(absent[0], absent[1]))...)
			// The answer belongs to the plugin, caller and escrow of the question.
			caller := x.addrs[akitaUser]
			x.answer(x.logged(valPluginInfo, x.record(1, 1<<40, 0, false, true)), valPlugins,
				encode(x.t, "(uint64,address,string)[]", []any{[]any{uint64(5), caller[:], "escrow"}}))
			x.good(x.call(x.actions(there[2]))...)
			x.bad(x.call(x.actions(absent[0]))...)
			x.bad(x.call(x.actions(there[0]))...)
			x.answer(x.logged(valPluginInfo, x.record(1, 1<<40, 0, false, true)), valPlugins,
				encode(x.t, "(uint64,address,string)[]", []any{[]any{uint64(5), make([]byte, 32), "escrow"}}))
			x.good(x.call(x.actions(there[0]))...)
			x.answer(x.logged(valPluginInfo, x.record(1, 1<<40, 0, false, true)), valNamed, encode(x.t, "string[]", []any{"name"}))
			x.good(x.call(x.actions(there[3]))...)
			x.bad(x.call(x.actions(absent[1]))...)
			x.answer(x.escrowInfo(true), x.escrows, encode(x.t, "string[]", []any{"escrow"}))
			x.good(x.call(x.actions(there[5]))...)
			x.bad(x.call(x.actions(absent[3]))...)
			x.answer(x.execution(1), valExecutions, encode(x.t, "byte[32][]", []any{bytes.Repeat([]byte{3}, 32)}))
			x.good(x.call(x.actions(there[1]))...)
			x.answer(x.allowed(1, 1), valAllowances, dynamic([]byte("escrow")), encode(x.t, "uint64[]", []any{uint64(4), uint64(5)}))
			x.good(x.call(x.actions(there[4]))...)
			x.bad(x.call(x.actions(absent[2]))...)
		})

		run("forms", func(x *validator) {
			x.knows(true)
			_, _, free := x.wanted()
			raw := x.actions(free[5], free[1], akitaAction{90, []byte("xyz")})
			x.variants(x.born(""), x.call(raw)...)
			x.step(x.call(x.actions())...)
			for i := range raw {
				x.step(x.call(raw[:i])...)
				for _, by := range []byte{1, 0x80} {
					bad := slices.Clone(raw)
					bad[i] ^= by
					x.step(x.call(bad)...)
				}
			}
			for kind := range 256 {
				x.step(x.call(x.actions(akitaAction{byte(kind), nil}))...)
			}
			// The wallet cannot be asked.
			there, _, _ := x.wanted()
			for _, a := range there {
				group := x.one(a.kind, a.data)
				group[2].Fee.Raw = 1000
				x.step(group...)
				group[0].ApplicationID, group[1].ApplicationID = x.dao, x.dao
				group[2].Fee.Raw, group[2].ForeignApps = 20_000, nil
				x.step(group...)
				group = x.one(a.kind, a.data)
				group[0].Boxes = nil
				x.step(group...)
				for _, id := range []uint64{0, uint64(x.id), uint64(x.dao), 1 << 40} {
					group = x.one(a.kind, a.data)
					group[2].ApplicationArgs[1] = word(id)
					group[2].ForeignApps = append(group[2].ForeignApps, x.dao)
					x.step(group...)
				}
			}
		})

		for _, all := range []bool{true, false} {
			run(fmt.Sprint("data-", all), func(x *validator) {
				x.knows(all)
				list, absent, free := x.wanted()
				if !all {
					list = append(absent, free...)
				}
				for _, a := range list {
					for i := range a.data {
						x.step(x.one(a.kind, a.data[:i])...)
						bad := slices.Clone(a.data)
						bad[i] ^= 1
						x.step(x.one(a.kind, bad)...)
						if i < 64 {
							bad[i] = 0xff
							x.step(x.one(a.kind, bad)...)
						}
					}
					x.step(x.one(a.kind, append(slices.Clone(a.data), 0))...)
				}
			})
		}

		run("places", func(x *validator) { // cut data whose places point into what is left
			x.knows(false)
			places := map[uint64][]int{10: {40}, 20: {40, 59}, 21: {0, 42}, 30: {8, 42}, 40: {40}, 41: {0, 42}, 50: {0, 2}, 60: {0, 2}, 70: {0}, 71: {0}, 80: {0, 2}}
			list, absent, free := x.wanted()
			seen := map[uint64]bool{}
			for _, a := range slices.Concat(list, absent, free) {
				if seen[uint64(a.kind)] {
					continue
				}
				seen[uint64(a.kind)] = true
				for _, at := range [][2]byte{{0, 2}, {4, 8}, {0, 0}} {
					data := slices.Clone(a.data)
					for i, place := range places[uint64(a.kind)] {
						data[place], data[place+1] = 0, at[i]
					}
					for n := range min(len(data), 110) {
						x.step(x.one(a.kind, data[:n])...)
					}
				}
			}
		})

		run("values", func(x *validator) {
			x.knows(false)
			x.step(x.one(10, x.upgrade(0, 1, 2))...)
			for _, first := range []uint64{0, 1, 2, 1 << 63} {
				for _, last := range []uint64{0, 1, 2, 3, 1 << 63, 1<<64 - 1} {
					x.step(x.one(10, x.upgrade(1, first, last))...)
				}
			}
			names := []string{"content_policy", "proposal_action_limit", "min_rewards_impact", "aal", "sal", "pal", "oal", "wallet_fees", "social_fees", "staking_fees", "subscription_fees", "nft_fees", "swap_fees", "akita_assets", "revenue_splits"}
			lists := []string{"upgrade_app_ps", "add_plugin_ps", "remove_plugin_ps", "add_allowance_ps", "remove_allowance_ps", "new_escrow_ps", "update_fields_ps"}
			for _, name := range append(append(names, lists...), "", "a", "aa", "wallet", "initialized", "content_policy ") {
				for _, value := range [][]byte{nil, word(0), word(1), word(1000), word(1001), word(1 << 63), make([]byte, 7), make([]byte, 9), make([]byte, 35), make([]byte, 36), make([]byte, 37), x.settings(fair...)} {
					x.step(x.one(80, x.field(name, value))...)
				}
			}
			for i := range fair {
				for _, v := range []uint64{0, 1, 999, 1000, 1001, 99_999, 100_000, 100_001, 1<<64 - 1} {
					s := slices.Clone(fair)
					s[i] = v
					x.step(x.one(80, x.field(lists[i], x.settings(s...)))...)
					x.step(x.one(20, x.plugin(true, s))...)
					x.step(x.one(20, x.plugin(false, s))...)
				}
			}
			for n := range 48 {
				x.step(x.one(80, x.field(lists[n%7], append(x.settings(fair...), make([]byte, 8)...)[:n]))...)
			}
			for _, n := range []int{0, 1, 2, 9, 20, 40} {
				x.step(x.one(50, x.spends("", make([]uint64, n)...))...)
				x.step(x.one(60, x.unspends("a longer name", make([]uint64, n)...))...)
			}
			for _, n := range []int{0, 1, 300, 1500} {
				x.step(x.one(21, x.named(string(bytes.Repeat([]byte("n"), n))))...)
			}
			// A list of allowances that ends too soon, or has something behind it.
			list := x.spends("e", 1, 2, 3)
			for _, count := range []byte{0, 1, 2, 4, 255} {
				bad := slices.Clone(list)
				bad[len(bad)-3*34-1] = count
				x.step(x.one(50, bad)...)
			}
			// The first of the bad actions decides.
			x.step(x.call(x.actions(akitaAction{10, x.upgrade(1, 0, 0)}, akitaAction{99, nil}))...)
			x.step(x.call(x.actions(akitaAction{99, nil}, akitaAction{10, x.upgrade(1, 0, 0)}))...)
		})

		run("answers", func(x *validator) {
			x.knows(true)
			there, absent, _ := x.wanted()
			two := x.logged(valPluginInfo, x.record(1, 1<<40, 2, true, true), x.record(1, 1, 0, false, false))
			for _, c := range []struct {
				signature string
				answer    []byte
				actions   []akitaAction
			}{
				{valPlugins, two, []akitaAction{absent[0], there[0]}},
				{valNamed, two, []akitaAction{absent[1]}},
				{x.escrows, x.escrowInfo(true), []akitaAction{absent[3]}},
				{x.escrows, append(x.escrowInfo(true)[:4], encode(x.t, x.escrows[len("arc58_getEscrows(string[])"):], x.pair())...), []akitaAction{there[5]}},
				{valExecutions, append(x.execution(1)[:4], encode(x.t, "(byte[32][],uint64,uint64)[]", []any{[]any{[]any{make([]byte, 32)}, uint64(1), uint64(2)}, []any{[]any{}, uint64(3), uint64(4)}})...), []akitaAction{there[1]}},
				{valAllowances, x.allowed(1, 0), []akitaAction{absent[2], there[4]}},
			} {
				try := func(raw []byte) {
					x.answer(raw, c.signature)
					for _, a := range c.actions {
						x.step(x.one(a.kind, a.data)...)
					}
				}
				try(c.answer)
				for i := range c.answer {
					try(c.answer[:i])
					bad := slices.Clone(c.answer)
					bad[i] ^= 1
					try(bad)
				}
				try(append(slices.Clone(c.answer), 0))
				try(append(slices.Clone(c.answer[:4]), 0, 0))
				x.knows(true)
			}
			for _, starts := range [][]uint64{{}, {0}, {1}, {0, 1}, {1, 0}, {0, 0}, {1, 1}, {0, 0, 1}, {1, 1, 0}, make([]uint64, 20), {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}} {
				x.answer(x.allowed(starts...), valAllowances)
				for _, a := range []akitaAction{absent[2], there[4]} {
					help := x.app(akitaOther, "") // only adds budget
					help.ApplicationID = x.wallet
					more := help
					more.Fee.Raw++
					x.step(append([]tx.Transaction{help, more}, x.one(a.kind, a.data)...)...)
				}
			}
			for _, rounds := range []bool{true, false} {
				for _, key := range []bool{true, false} {
					for _, start := range []uint64{0, 1} {
						// The call comes two rounds later. A block takes 25 seconds.
						for _, more := range []uint64{0, 1, 2, 3, 4, 24, 25, 26, 49, 50, 51} {
							for _, last := range []uint64{uint64(x.l.Latest()) + more, x.now() + more, more, -more} {
								x.answer(x.logged(valPluginInfo, x.record(start, last, 0, rounds, key)), valPlugins)
								x.step(x.one(30, there[0].data)...)
							}
						}
					}
				}
			}
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *validator) {
				rng := rand.New(rand.NewPCG(seed, uint64(revision)))
				for range 80 {
					if rng.IntN(4) == 0 {
						x.knows(rng.IntN(2) == 0)
					}
					there, absent, free := x.wanted()
					all := slices.Concat(there, absent, free)
					var list []akitaAction
					for range 1 + rng.IntN(3) {
						list = append(list, all[rng.IntN(len(all))])
					}
					raw := x.actions(list...)
					if rng.IntN(6) == 0 {
						raw[rng.IntN(len(raw))] = byte(rng.IntN(256))
					}
					x.step(x.call(raw)...)
				}
			})
		}
	})
	p.done()
}

// pair is a list of two escrows, the first of which is missing.
func (x *validator) pair() []any {
	if x.escrows == "arc58_getEscrows(string[])(uint64,bool)[]" {
		return []any{[]any{uint64(0), true}, []any{uint64(1), false}}
	}
	return []any{[]any{uint64(1), make([]byte, 32), true}, []any{uint64(0), bytes.Repeat([]byte{1}, 32), false}}
}

func TestM1AkitaValidator1(t *testing.T) {
	akitaValidator(t, 1, "f22766563b9e8bc4a9cc1462a32afe7f73f7891deac3dae2f53baa6cfdd540c9")
}

func TestM1AkitaValidator2(t *testing.T) {
	akitaValidator(t, 2, "aa41f1b74d7d6444bf9a1fc7cb7afcf470f8cd03a57406f24ad9ae9049b2242e")
}
