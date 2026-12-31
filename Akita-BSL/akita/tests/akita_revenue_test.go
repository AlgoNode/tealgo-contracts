//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	revSplits   = "((uint64,string),uint8,uint64)[]"
	revRef      = "(uint64,byte[])"
	revEscrow   = "(address,bool,bool,uint64,uint8,uint64,uint64,uint64)"
	revCreate   = "create(string,uint64)void"
	revOptIn    = "optIn(uint64,bool,uint64[],pay)void"
	revNew      = "newReceiveEscrow(uint64,bool,string,address,bool,bool," + revSplits + ")void"
	revNewRef   = "newReceiveEscrowWithRef(uint64,bool,string,address,bool,bool," + revRef + ")void"
	revMigrate  = "migrateReceiveEscrow(uint64,bool,string," + revEscrow + ",uint64[]," + revSplits + "," + revRef + ",bool)void"
	revStart    = "startEscrowDisbursement(uint64,bool)void"
	revProcess  = "processEscrowAllocation(uint64,bool,uint64[])void"
	revFinalize = "finalizeEscrowDisbursement(uint64,bool,uint64[])void"

	akitaDay = 86_400
)

// akitaJoins stands for the plugin that opts an account in to assets. The
// wallet names the account that has been lent to it under "joins".
const akitaJoins = `txn ApplicationID
bz done
txn NumAppArgs
int 4
<
bnz done
txna ApplicationArgs 1
btoi
byte "joins"
app_global_get_ex
bz done
store 0
itxn_begin
int axfer
itxn_field TypeEnum
load 0
itxn_field Sender
load 0
itxn_field AssetReceiver
txna ApplicationArgs 3
int 2
extract_uint64
itxn_field XferAsset
itxn_submit
done:
int 1
return`

// revenues has the revenue manager and the wallets that it works for. home is
// the wallet with the escrow purse, and other is a wallet that receives, with
// the escrow till.
type revenues struct {
	*akitaLender
	revision             int
	factory, other, till basics.AppIndex
	join                 basics.AppIndex
	names                []string // of the boxes for the next groups
	more                 int      // calls that only add budget
}

func newRevenues(w *world, revision int) *revenues {
	x := &revenues{akitaLender: &akitaLender{akitaWorld: newAkita(w)}, revision: revision, more: 2}
	w.id = 1
	x.factory = x.stands()
	x.owns(x.factory)
	x.home, x.other = x.standBy(x.factory), x.standBy(x.factory)
	x.till = x.stands()
	x.owns(x.till)
	a := x.app(akitaOwner, "")
	a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, teal(x.t, 11, akitaJoins), teal(x.t, 11, "int 1")
	x.join = x.must("setup.join", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(akitaOwner, 10_000_000)
	pay.Receiver = x.join.Address()
	x.must("setup.fund", pay)
	w.id = 0
	x.coins = []basics.AssetIndex{x.asset(), x.asset()}
	x.set(x.dao, "aal", words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(x.factory)))
	x.set(x.dao, "pal", words(uint64(x.join), 2))
	for _, id := range []basics.AppIndex{x.home, x.other} {
		x.wallets(id)
	}
	x.answers(x.other, daoEscrows, x.escrowInfo(x.till))
	x.answers(x.other, "arc58_getEscrows(string[])(uint64,bool)[]", x.escrowInfo(x.till))
	x.signed()
	return x
}

// wallets stores what a wallet of the factory has.
func (x *revenues) wallets(id basics.AppIndex) {
	x.t.Helper()
	own := id.Address()
	x.set(id, "akita_dao", uint64(x.dao))
	x.set(id, "factory_app", uint64(x.factory))
	x.set(id, "controlled_address", own[:])
	x.answers(id, daoLend, nil)
	x.answers(id, daoVerify, nil)
}

func (x *revenues) escrowInfo(id basics.AppIndex) []byte {
	home := id.Address()
	if x.revision == 1 {
		return slices.Concat([]byte(ok4), []byte{0, 1}, word(uint64(id)), flag(true))
	}
	return slices.Concat([]byte(ok4), []byte{0, 1}, word(uint64(id)), home[:], flag(true))
}

func (x *revenues) says(id basics.AppIndex, raw []byte) {
	x.t.Helper()
	signature := daoEscrows
	if x.revision == 1 {
		signature = "arc58_getEscrows(string[])(uint64,bool)[]"
	}
	x.answers(id, signature, raw)
}

// lends makes the wallet lend an escrow with this name, in the first call of a
// group.
func (x *revenues) lends(name string) {
	x.t.Helper()
	caller := x.addrs[akitaUser]
	x.set(x.home, "current_plugin", encode(x.t, "(uint64,address,string)", []any{uint64(x.id), caller[:], name}))
	x.names = []string{name}
}

func (x *revenues) key(name string) string {
	return string(slices.Concat(word(uint64(x.home)), []byte{0, 10}, dynamic([]byte(name))))
}

func (x *revenues) managed(name string, id basics.AssetIndex) string {
	return "m" + string(slices.Concat(word(uint64(x.home)), []byte{0, 18}, word(uint64(id)), dynamic([]byte(name))))
}

func (x *revenues) mark(id uint64) string {
	home := x.purse.Address()
	if x.revision == 1 {
		return "a" + string(words(uint64(x.purse), id))
	}
	return "a" + string(home[:]) + string(word(id))
}

type revPurse struct {
	source                         basics.Address
	fixed, closed                  bool // not allocatable, no opt-ins
	optins, counter, last, created uint64
	phase                          byte
}

func (x *revenues) raw(p revPurse) []byte {
	source := p.source
	if source == (basics.Address{}) {
		source = x.addrs[akitaUser]
	}
	return encode(x.t, revEscrow, []any{source[:], !p.fixed, !p.closed, p.optins, p.phase, p.counter, p.last, p.created})
}

type share struct {
	to    basics.AppIndex
	name  string
	kind  byte
	value uint64
}

func (x *revenues) splits(list ...share) []byte {
	all := []any{}
	for _, s := range list {
		all = append(all, []any{[]any{uint64(s.to), s.name}, s.kind, s.value})
	}
	return encode(x.t, revSplits, all)
}

func (x *revenues) ref(id basics.AppIndex, key string) []byte {
	return encode(x.t, revRef, []any{uint64(id), []byte(key)})
}

// begin creates a new escrow that has the assets, and the wallet knows it.
func (x *revenues) begin(amounts ...uint64) {
	x.t.Helper()
	x.fresh(amounts...)
	x.set(x.home, "rekey_index", uint64(0))
	x.says(x.home, x.escrowInfo(x.purse))
}

func (x *revenues) ready(boxes map[string][]byte, amounts ...uint64) {
	x.t.Helper()
	x.begin(amounts...)
	x.plugin(boxes)
}

func (x *revenues) call(signature string, args ...[]byte) tx.Transaction {
	a := x.app(akitaUser, method(signature), args...)
	a.Fee.Raw = 100_000
	return a
}

// with puts calls before a group that bring its applications, assets and boxes.
func (x *revenues) with(group ...tx.Transaction) []tx.Transaction {
	var all []tx.Transaction
	up := func() *tx.Transaction {
		all = append(all, x.app(akitaUser, method(facOpUp)))
		return &all[len(all)-1]
	}
	first, second := up(), (*tx.Transaction)(nil)
	first.ForeignApps, first.ForeignAssets = []basics.AppIndex{x.dao, x.factory, x.home, x.purse, x.other, x.join}, x.coins
	second = up()
	second.ForeignApps, second.ForeignAssets = []basics.AppIndex{x.till, x.wallet, noSuchApp}, x.coins
	third, fourth := up(), (*tx.Transaction)(nil)
	fourth = up()
	third = &all[2]
	for _, name := range x.names {
		key := x.key(name)
		third.Boxes = append(third.Boxes, tx.BoxRef{Name: []byte("e" + key)}, tx.BoxRef{Name: []byte("s" + key)}, tx.BoxRef{Name: []byte("r" + key)})
		for _, id := range append([]basics.AssetIndex{0}, x.coins...) {
			third.Boxes = append(third.Boxes, tx.BoxRef{Name: []byte(x.managed(name, id))})
			fourth.Boxes = append(fourth.Boxes, tx.BoxRef{Name: []byte(x.mark(uint64(id)))})
		}
	}
	for _, a := range []*tx.Transaction{third, fourth} {
		a.Boxes = slices.DeleteFunc(a.Boxes, func(b tx.BoxRef) bool { return len(b.Name) > 64 })
	}
	for range x.more {
		up()
	}
	return append(all, group...)
}

func (x *revenues) numbers(list ...uint64) []byte { return dynamicNumbers(list) }

func dynamicNumbers(list []uint64) []byte {
	return slices.Concat([]byte{byte(len(list) >> 8), byte(len(list))}, words(list...))
}

// enters opts a stand in to an asset while its account is not lent.
func (x *revenues) enters(id basics.AppIndex, coin basics.AssetIndex) {
	x.t.Helper()
	if _, ok := x.rekeyed[id.Address()]; !ok {
		x.owns(id)
	}
	x.joins(id.Address(), coin)
}

func akitaRevenue(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-revenue-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, digest))
	run := func(name string, body func(x *revenues)) {
		p.run(name, func(w *world) {
			x := newRevenues(w, revision)
			if slices.Contains([]string{"create", "life", "splits", "optins", "start", "process", "finalize", "migrate"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	born := func(x *revenues, args ...[]byte) tx.Transaction {
		if args == nil {
			args = [][]byte{dynamic([]byte("1.0")), word(uint64(x.dao))}
		}
		a := x.create(1, 1, 0, 0, method(revCreate), args...)
		a.ExtraProgramPages = 2
		return a
	}
	const all = 100_000
	p.parallel(func() {
		run("create", func(x *revenues) {
			x.births(func(args ...[]byte) tx.Transaction { return born(x, args...) }, method(facOpUp), method(revStart))
			x.id = 0
			x.runAt(0, "create", born(x))
			x.good(x.with(x.byDAO(x.call(baseDAO, word(uint64(x.wallet)))))...)
			x.bad(x.with(x.call(baseDAO, word(uint64(x.dao))))...)
			x.step(x.app(akitaUser, "deadbeef"))
			x.step(x.app(akitaUser, ""))
			x.step(x.app(akitaUser, method(revCreate), born(x).ApplicationArgs[1:]...))
		})

		run("life", func(x *revenues) {
			x.ready(nil)
			x.lends("rev")
			source, home := x.addrs[akitaUser], word(uint64(x.home))
			list := x.splits(share{x.other, "", 20, 25_000}, share{x.other, "till", 10, 7}, share{x.home, "", 30, 0})
			x.good(x.with(x.call(revNew, home, flag(false), dynamic([]byte("rev")), source[:], flag(true), flag(true), list))...)
			coin := x.coins[0]
			pay := x.pay(akitaUser, 100_000)
			pay.Receiver = x.purse.Address()
			x.good(x.with(pay, x.call(revOptIn, home, flag(true), x.numbers(uint64(coin))))...)
			x.gives(x.purse.Address(), coin, 1001)
			if x.account(x.purse.Address()).AuthAddr != x.home.Address() {
				x.t.Fatal(x.arm, "the escrow is not back at its wallet")
			}
			x.lend2()
			for _, id := range []basics.AppIndex{x.home, x.other, x.till} {
				x.enters(id, coin)
			}
			algo := x.account(x.till.Address()).MicroAlgos.Raw
			x.good(x.with(x.call(revStart, home, flag(false)))...)
			x.good(x.with(x.call(revProcess, home, flag(false), x.numbers(uint64(coin))))...)
			x.good(x.with(x.call(revProcess, home, flag(false), x.numbers(0)))...)
			x.good(x.with(x.call(revFinalize, home, flag(false), x.numbers(0)))...)
			x.good(x.with(x.call(revFinalize, home, flag(true), x.numbers(uint64(coin))))...)
			for id, want := range map[basics.AppIndex]uint64{x.other: 250, x.till: 7, x.home: 744} {
				if got := x.account(id.Address()).Assets[coin].Amount; got != want {
					x.t.Fatal(x.arm, "a receiver has", got, "and not", want)
				}
			}
			if got := x.account(x.till.Address()).MicroAlgos.Raw; got != algo+7 {
				x.t.Fatal(x.arm, "the till has", got-algo, "more")
			}
		})

		run("splits", func(x *revenues) {
			x.ready(nil)
			x.lends("rev")
			source, home := x.addrs[akitaUser], word(uint64(x.home))
			lists := [][]share{
				{}, {{x.other, "", 20, all}}, {{x.other, "till", 20, all}}, {{x.other, "", 20, all - 1}}, {{x.other, "", 20, all + 1}}, {{x.other, "", 30, 0}}, {{x.other, "", 30, 1}},
				{{x.other, "", 10, 5}}, {{x.other, "", 10, 0}}, {{x.other, "", 20, 0}}, {{x.other, "", 0, 5}}, {{x.other, "", 0, 0}}, {{x.other, "", 255, 1}}, {{0, "", 20, all}}, {{x.dao, "", 20, all}},
				{{x.other, "", 20, 1}, {x.other, "", 20, all - 1}}, {{x.other, "", 20, all}, {x.other, "", 30, 0}}, {{x.other, "", 20, all - 1}, {x.other, "till", 30, 0}}, {{x.other, "", 30, 0}, {x.other, "", 20, all}}, {{x.other, "", 30, 0}, {x.other, "", 30, 0}},
				{{x.other, "", 10, 5}, {x.other, "", 20, all}}, {{x.other, "", 10, 5}, {x.other, "", 20, all - 1}}, {{x.other, "", 10, 5}, {x.other, "", 30, 0}}, {{x.other, "", 10, 5}, {x.other, "", 20, 1}, {x.other, "", 30, 0}}, {{x.other, "", 10, 5}, {x.other, "", 0, 1}},
				{{x.other, "", 20, 1 << 63}, {x.other, "", 20, 1 << 63}}, {{x.home, "", 20, all / 2}, {x.home, "me", 20, all / 2}}, {{x.other, "", 20, all}, {x.other, "", 0, 1}},
			}
			ten := []share{}
			for i := range 11 {
				ten = append(ten, share{x.other, []string{"", "a", "longer"}[i%3], 20, all / 10})
				if i > 7 {
					lists = append(lists, slices.Clone(ten))
				}
			}
			n := 0
			for _, list := range lists {
				raw := x.splits(list...)
				for _, flags := range [][2]bool{{true, false}, {false, true}} {
					name := fmt.Sprint("n", n)
					n++
					x.names = []string{name}
					x.step(x.with(x.call(revNew, home, flag(false), dynamic([]byte(name)), source[:], flag(flags[0]), flag(flags[1]), raw))...)
					if len(raw) < 110 {
						x.set(x.dao, "splits", raw)
						x.names = []string{name + "r"}
						x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte(name+"r")), source[:], flag(flags[0]), flag(flags[1]), x.ref(x.dao, "splits")))...)
					}
				}
			}
			// The same once more, and names of all lengths.
			good := x.splits(share{x.other, "", 20, all})
			many := slices.Clone(good) // a value of the state has no room for eleven
			many[1] = 11
			x.set(x.dao, "splits", many)
			x.names = []string{"many"}
			x.step(x.with(x.call(revNewRef, word(uint64(x.home)), flag(false), dynamic([]byte("many")), source[:], flag(true), flag(true), x.ref(x.dao, "splits")))...)
			x.set(x.dao, "splits", good)
			for _, name := range []string{"same", "same", "", string(make([]byte, 42)), string(make([]byte, 43)), string(make([]byte, 44)), string(make([]byte, 60))} {
				x.names = []string{name}
				x.step(x.with(x.call(revNew, home, flag(false), dynamic([]byte(name)), source[:], flag(true), flag(true), good))...)
				x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte(name)), source[:], flag(true), flag(true), x.ref(x.dao, "splits")))...)
			}
			// References.
			x.names = []string{"ref"}
			for _, ref := range [][]byte{x.ref(0, "splits"), x.ref(x.dao, ""), x.ref(0, ""), x.ref(x.dao, "none"), x.ref(x.dao, "wallet"), x.ref(x.home, "controlled_address"), x.ref(1<<40, "splits")} {
				x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte("ref")), source[:], flag(true), flag(true), ref))...)
				x.names = append(x.names[:0], "ref"+fmt.Sprint(len(x.records)))
			}
		})

		run("forms", func(x *revenues) {
			x.ready(nil)
			x.lends("rev")
			source, home := x.addrs[akitaUser], word(uint64(x.home))
			create := x.create(1, 1, 0, 0, "")
			list := x.splits(share{x.other, "", 20, 1}, share{x.other, "till", 30, 0})
			tries := func(group ...tx.Transaction) {
				x.t.Helper()
				x.variants(create, x.with(group...)...)
			}
			tries(x.call(revNew, home, flag(false), dynamic([]byte("bad")), source[:], flag(true), flag(true), list))
			x.names = []string{"cut"}
			for i := range list {
				x.step(x.with(x.call(revNew, home, flag(false), dynamic([]byte("cut")), source[:], flag(true), flag(true), list[:i]))...)
				for _, by := range []byte{1, 0x80} {
					bad := slices.Clone(list)
					bad[i] ^= by
					name := fmt.Sprint("cut", i, by)
					x.names = []string{name}
					x.step(x.with(x.call(revNew, home, flag(false), dynamic([]byte(name)), source[:], flag(true), flag(true), bad))...)
				}
			}
			x.set(x.dao, "splits", x.splits(share{x.other, "", 20, all}))
			x.names = []string{"other"}
			tries(x.call(revNewRef, home, flag(false), dynamic([]byte("other")), source[:], flag(true), flag(true), x.ref(x.dao, "splits")))
			ref := x.ref(x.dao, "splits")
			for i := range ref {
				for _, by := range []byte{1, 0x80} {
					bad := slices.Clone(ref)
					bad[i] ^= by
					name := fmt.Sprint("ref", i, by)
					x.names = []string{name}
					x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte(name)), source[:], flag(true), flag(true), bad))...)
				}
			}
			now := x.now()
			start := x.raw(revPurse{created: now - 3*akitaDay})
			x.ready(map[string][]byte{"e" + x.key("rev"): start, "s" + x.key("rev"): list, x.managed("rev", x.coins[0]): {}}, 1000)
			x.lends("rev")
			tries(x.call(revStart, home, flag(false)))
			x.ready(map[string][]byte{"e" + x.key("rev"): x.raw(revPurse{phase: 20, optins: 1}), "s" + x.key("rev"): list, x.managed("rev", x.coins[0]): {}}, 1000)
			tries(x.call(revProcess, home, flag(false), x.numbers(0)))
			x.ready(map[string][]byte{"e" + x.key("rev"): x.raw(revPurse{phase: 30, optins: 1, counter: 40})}, 0)
			tries(x.call(revFinalize, home, flag(false), x.numbers(0)))
			x.ready(map[string][]byte{"e" + x.key("rev"): x.raw(revPurse{})})
			pay := x.pay(akitaUser, 100_000)
			pay.Receiver = x.purse.Address()
			tries(pay, x.call(revOptIn, home, flag(false), x.numbers(uint64(x.coins[0]))))
			tries(x.call(facOpUp))
			tries(x.byDAO(x.call(baseDAO, word(uint64(x.dao)))))
			if revision == 2 {
				x.ready(nil, 5)
				x.names = []string{"mig"}
				tries(x.call(revMigrate, home, flag(false), dynamic([]byte("mig")), start, x.numbers(), list, x.ref(0, ""), flag(false)))
			}
		})

		run("optins", func(x *revenues) {
			boxes := map[string][]byte{}
			box := func(name string, p revPurse) { boxes["e"+x.key(name)] = x.raw(p) }
			box("open", revPurse{})
			box("closed", revPurse{closed: true})
			box("busy", revPurse{phase: 20})
			box("last", revPurse{phase: 30, optins: 7})
			box("full", revPurse{optins: 1<<64 - 1})
			maker, stand := x.addrs[akitaOwner], x.home.Address()
			box("app", revPurse{source: maker})
			box("nobody", revPurse{source: stand})
			agent := x.agent()
			for _, back := range []bool{false, true} {
				for _, name := range []string{"open", "closed", "busy", "last", "full", "app", "nobody", "none", ""} {
					x.ready(boxes)
					x.lends(name)
					home, coin := word(uint64(x.home)), uint64(x.coins[0])
					pay := x.pay(akitaUser, 200_000)
					pay.Receiver = x.purse.Address()
					send := func(from int, amount uint64, ids ...uint64) {
						x.t.Helper()
						p, a := pay, x.call(revOptIn, home, flag(back), x.numbers(ids...))
						p.Amount.Raw, a.Sender = amount, x.addrs[from]
						if x.step(x.with(p, a)...) && back {
							x.lend2()
						}
					}
					x.step(x.with(pay, x.call(revOptIn, home, flag(back), x.numbers()))...)
					send(akitaUser, 99_999, coin)
					elsewhere := pay
					elsewhere.Receiver = x.addrs[akitaOther]
					x.step(x.with(elsewhere, x.call(revOptIn, home, flag(back), x.numbers(coin)))...)
					x.set(x.home, "rekey_index", uint64(7))
					send(akitaUser, 100_000, coin)
					x.set(x.home, "rekey_index", uint64(6))
					by := x.pay(akitaOther, 100_000)
					by.Receiver = x.purse.Address()
					x.step(x.with(by, x.call(revOptIn, home, flag(back), x.numbers(coin)))...)
					x.set(x.home, "rekey_index", uint64(0))
					send(akitaUser, 100_000, 0)
					send(akitaUser, 100_000, 12345)
					send(akitaUser, 200_000, coin, coin)
					send(akitaUser, 199_999, coin, uint64(x.coins[1]))
					send(akitaUser, 200_000, coin, uint64(x.coins[1]))
					send(akitaUser, 100_000, coin)
					// By an application, whose creator is the source of one escrow.
					a := x.call(revOptIn, home, flag(back), x.numbers(uint64(x.coins[1])))
					a.ForeignAssets = nil
					group := x.with(x.app(akitaUser, method(facOpUp)))
					x.set(x.home, "rekey_index", uint64(0))
					a = x.through(agent, word(100_000), a)
					a.Accounts = []basics.Address{x.purse.Address()}
					x.step(append(group, a)...)
				}
			}
			for _, index := range []any{nil, uint64(20), []byte("abc")} {
				x.ready(boxes)
				x.lends("open")
				x.set(x.home, "rekey_index", nil)
				x.set(x.home, "rekey_index", index)
				pay := x.pay(akitaUser, 100_000)
				pay.Receiver = x.purse.Address()
				x.step(x.with(pay, x.call(revOptIn, word(uint64(x.home)), flag(false), x.numbers(uint64(x.coins[0]))))...)
				x.set(x.home, "rekey_index", nil)
			}
		})

		run("start", func(x *revenues) {
			now := x.now()
			boxes := map[string][]byte{}
			names := []string{"none", ""}
			box := func(p revPurse) {
				name := fmt.Sprint("s", len(boxes))
				names = append(names, name)
				boxes["e"+x.key(name)] = x.raw(p)
			}
			born := now - 5*akitaDay - 1000
			window := born + 5*akitaDay
			for _, p := range []revPurse{
				{created: born}, {created: born, fixed: true}, {created: born, phase: 20}, {created: born, phase: 30}, {created: born, counter: 1}, {created: born, last: window - 1}, {created: born, last: window}, {created: born, last: window + 1},
				{}, {created: 1 << 63}, {created: now + 100_000}, {created: born, optins: 5, closed: true, last: window - akitaDay}, {created: now - 10}, {created: now - 10, last: now - 10},
			} {
				box(p)
			}
			x.ready(boxes)
			for _, name := range names {
				for _, back := range []bool{false, true} {
					x.lends(name)
					if x.step(x.with(x.call(revStart, word(uint64(x.home)), flag(back)))...) && back {
						x.lend2()
					}
					x.step(x.with(x.call(revStart, word(uint64(x.home)), flag(back)))...)
				}
			}
			if x.box("e" + x.key("s0"))[41] != 20 {
				x.t.Fatal(x.arm, "not started")
			}
		})

		run("wallets", func(x *revenues) {
			now := x.now()
			list := x.splits(share{x.other, "", 20, all})
			fresh := func() {
				x.t.Helper()
				for _, id := range []basics.AppIndex{x.home, x.other} {
					for _, key := range []string{"akita_dao", "factory_app", "controlled_address"} {
						x.set(id, key, nil)
					}
					x.wallets(id)
				}
				x.begin(0)
				x.plugin(map[string][]byte{
					"e" + x.key("rev"): x.raw(revPurse{created: now - 3*akitaDay}), "e" + x.key("two"): x.raw(revPurse{phase: 20}), "s" + x.key("two"): list,
					"e" + x.key("three"): x.raw(revPurse{phase: 30, counter: 1}), x.mark(0): {}, x.managed("rev", x.coins[1]): {},
				})
			}
			each := func() {
				x.t.Helper()
				home, source := word(uint64(x.home)), x.addrs[akitaUser]
				for _, name := range []string{"rev", "two", "three"} {
					x.lends(name)
					pay := x.pay(akitaUser, 100_000)
					pay.Receiver = x.purse.Address()
					calls := map[string][]tx.Transaction{
						"rev":   {x.call(revStart, home, flag(false))},
						"two":   {x.call(revProcess, home, flag(false), x.numbers(0))},
						"three": {x.call(revFinalize, home, flag(false), x.numbers(0))},
					}[name]
					x.step(x.with(calls...)...)
					if name == "rev" {
						x.step(x.with(pay, x.call(revOptIn, home, flag(false), x.numbers(uint64(x.coins[0]))))...)
						for i, signature := range []string{revNew, revNewRef, revMigrate} {
							fresh := fmt.Sprint("w", len(x.records), i)
							x.names = []string{fresh}
							args := [][]byte{home, flag(false), dynamic([]byte(fresh)), source[:], flag(true), flag(true), [][]byte{list, x.ref(x.dao, "splits"), nil}[i]}
							if i == 2 {
								args = [][]byte{home, flag(false), dynamic([]byte(fresh)), x.raw(revPurse{created: now}), x.numbers(), list, x.ref(0, ""), flag(false)}
							}
							if i < 2 || revision == 2 {
								x.step(x.with(x.call(signature, args...))...)
							}
						}
					}
				}
			}
			x.set(x.dao, "splits", list)
			fresh()
			each()
			home := x.home.Address()
			for _, id := range []basics.AppIndex{x.home, x.other} {
				for _, key := range []string{"akita_dao", "factory_app", "controlled_address"} {
					for _, value := range []any{nil, uint64(0), uint64(x.dao), uint64(x.factory), home[:], []byte{1}} {
						if value == uint64(x.dao) && key == "akita_dao" || value == uint64(x.factory) && key == "factory_app" {
							continue
						}
						fresh()
						x.set(id, key, nil)
						x.set(id, key, value)
						each()
					}
				}
			}
			// A number as this address is a gap: the port cannot see the type of the value.
			for _, value := range []any{nil, home[:], []byte{1}} {
				fresh()
				x.set(x.home, "spending_address", nil)
				x.set(x.home, "spending_address", value)
				each()
				x.set(x.home, "spending_address", nil)
			}
			for _, raw := range [][]byte{nil, words(1, 2, 3), words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12), words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(x.dao)), words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(x.factory))} {
				fresh()
				x.set(x.dao, "aal", nil)
				if raw != nil {
					x.set(x.dao, "aal", raw)
				}
				each()
			}
			// A wallet that the factory has not created.
			fresh()
			was := x.home
			x.home = x.stands()
			fresh()
			each()
			x.home = was
			// What the wallet says about the escrow.
			fresh()
			right := x.escrowInfo(x.purse)
			zero := append(slices.Clone(right[:14]), make([]byte, len(right)-14)...)
			copy(zero[6:14], make([]byte, 8))
			answers := [][]byte{nil, []byte(ok4), {}, {1, 2, 3}, append(slices.Clone(right), 0), slices.Concat([]byte("abcd"), right[4:]), zero, x.escrowInfo(x.dao), x.escrowInfo(noSuchApp), slices.Concat([]byte(ok4), []byte{0, 0}), slices.Concat([]byte(ok4), []byte{0, 2}, right[6:], right[6:])}
			for n := 4; n < len(right); n += 3 {
				answers = append(answers, right[:n])
			}
			for i, raw := range answers {
				fresh()
				x.says(x.home, raw)
				each()
				x.says(x.home, x.escrowInfo(x.purse))
				x.says(x.other, raw)
				x.lends("two")
				for j, name := range []string{"", "till"} {
					name2 := fmt.Sprint("a", i, "-", j)
					x.names = []string{name2}
					source := x.addrs[akitaUser]
					x.step(x.with(x.call(revNew, word(uint64(x.home)), flag(false), dynamic([]byte(name2)), source[:], flag(true), flag(true), x.splits(share{x.other, name, 20, all})))...)
				}
				x.says(x.other, x.escrowInfo(x.till))
			}
			// The plugin of the wallet.
			for _, raw := range []any{nil, uint64(1), []byte{}, make([]byte, 41), make([]byte, 42), make([]byte, 44), append(make([]byte, 40), 0, 42, 0, 0), append(make([]byte, 40), 0, 42, 0, 9), append(make([]byte, 40), 0, 43, 0, 0)} {
				fresh()
				x.lends("rev")
				x.set(x.home, "current_plugin", nil)
				x.set(x.home, "current_plugin", raw)
				for _, a := range []tx.Transaction{x.call(revStart, word(uint64(x.home)), flag(false)), x.call(revProcess, word(uint64(x.home)), flag(false), x.numbers(0)), x.call(revFinalize, word(uint64(x.home)), flag(false), x.numbers(0))} {
					x.step(x.with(a)...)
				}
			}
			for _, id := range []uint64{0, 1 << 40} {
				fresh()
				for _, a := range []tx.Transaction{x.call(revStart, word(id), flag(false)), x.call(revProcess, word(id), flag(false), x.numbers(0)), x.call(revFinalize, word(id), flag(true), x.numbers(0))} {
					x.step(x.with(a)...)
				}
			}
			for _, id := range []any{nil, uint64(noSuchApp)} {
				x.set(x.dao, "wallet", id)
				x.step(x.with(x.byDAO(x.call(baseDAO, word(5))))...)
			}
		})

		run("process", func(x *revenues) {
			for _, joins := range []bool{false, true} {
				if joins {
					x.enters(x.till, x.coins[0])
					x.enters(x.other, x.coins[0])
				}
				for _, amounts := range [][]uint64{{}, {0, 0}, {1000}, {1000, 1}, {7, 100_000}} {
					for i, list := range [][]share{
						{{x.other, "", 20, all}}, {{x.other, "till", 20, 33_333}, {x.other, "", 20, 66_667}}, {{x.other, "", 10, 7}, {x.other, "till", 30, 0}}, {{x.other, "", 10, 1000}, {x.other, "", 30, 0}}, {{x.other, "", 10, 1001}, {x.home, "", 30, 0}},
						{{x.other, "", 20, 1}, {x.other, "", 10, 1}, {x.other, "till", 30, 0}}, {{x.home, "", 20, all}}, {{x.other, "", 10, 5}, {x.other, "", 20, all}}, {{x.other, "", 10, 1}}, {{x.other, "", 20, all}, {x.other, "", 0, 1}}, {},
						{{x.other, "", 20, 50_000}, {x.other, "", 30, 0}}, {{x.other, "", 0, 0}},
					} {
						if !joins && i > 3 {
							break
						}
						raw := x.splits(list...)
						name := []string{"rev", "two"}[i%2]
						p := revPurse{phase: 20, optins: uint64(len(amounts))}
						boxes := map[string][]byte{"e" + x.key(name): x.raw(p), x.managed(name, x.coins[0]): {}, x.managed(name, x.coins[1]): {}}
						if len(raw) < 110 && i%3 == 0 {
							x.set(x.dao, "splits", raw)
							boxes["r"+x.key(name)] = x.ref(x.dao, "splits")
						} else {
							boxes["s"+x.key(name)] = raw
						}
						x.ready(boxes, amounts...)
						x.lends(name)
						home := word(uint64(x.home))
						for _, ids := range [][]uint64{{}, {uint64(x.coins[0])}, {uint64(x.coins[0])}, {0}, {0}, {0, uint64(x.coins[1])}, {uint64(x.coins[1])}} {
							x.step(x.with(x.call(revProcess, home, flag(false), x.numbers(ids...)))...)
						}
					}
				}
			}
		})

		run("process.odd", func(x *revenues) {
			list := x.splits(share{x.other, "", 20, all})
			set := func(name string, p revPurse, more map[string][]byte, amounts ...uint64) {
				x.t.Helper()
				boxes := map[string][]byte{"e" + x.key(name): x.raw(p)}
				for k, v := range more {
					boxes[k] = v
				}
				x.ready(boxes, amounts...)
				x.lends(name)
			}
			home := func() []byte { return word(uint64(x.home)) }
			do := func(back bool, ids ...uint64) bool {
				x.t.Helper()
				return x.step(x.with(x.call(revProcess, home(), flag(back), x.numbers(ids...)))...)
			}
			for _, p := range []revPurse{{}, {phase: 30}, {phase: 20, counter: 1}, {phase: 20, optins: 1}, {phase: 20, optins: 1<<64 - 1}, {phase: 20, counter: 1<<64 - 1}} {
				set("rev", p, map[string][]byte{"s" + x.key("rev"): list})
				do(true, 0)
			}
			set("rev", revPurse{phase: 20}, nil)
			do(false, 0)
			set("rev", revPurse{phase: 20, optins: 2}, map[string][]byte{"s" + x.key("rev"): list}, 100, 100)
			do(false, uint64(x.coins[0])) // not registered
			x.lends("none")
			do(false, 0)
			x.lends("")
			do(false, 0)
			set("rev", revPurse{phase: 20, optins: 2}, map[string][]byte{"s" + x.key("rev"): list, x.managed("rev", x.coins[0]): {}})
			do(false, uint64(x.coins[0])) // the escrow does not have it
			for _, ref := range [][]byte{x.ref(0, "splits"), x.ref(x.dao, ""), x.ref(x.dao, "none"), x.ref(x.dao, "wallet"), x.ref(x.dao, "splits")} {
				x.set(x.dao, "splits", list)
				set("rev", revPurse{phase: 20}, map[string][]byte{"r" + x.key("rev"): ref})
				do(false, 0)
			}
			// Splits that nobody has checked.
			three := x.splits(share{x.other, "", 20, 5}, share{x.other, "", 30, 0})
			again := func() {
				set("rev", revPurse{phase: 20, optins: 1 << 40}, map[string][]byte{"r" + x.key("rev"): x.ref(x.dao, "splits")})
			}
			again()
			try := func(splits []byte) {
				if x.set(x.dao, "splits", splits); do(false, 0) {
					again() // it has another phase now
				}
			}
			for i := range three {
				for _, by := range []byte{1, 2, 0x80} {
					bad := slices.Clone(three)
					bad[i] ^= by
					try(bad)
				}
				try(three[:i])
			}
			for place := range 24 { // of the receiver
				bad := slices.Clone(list)
				bad[5] = byte(place)
				try(bad)
			}
			many := []share{}
			for range 11 {
				many = append(many, share{x.other, "", 20, all / 11})
			}
			x.set(x.dao, "splits", nil)
			for _, n := range []int{9, 10, 11} {
				many[n-1].value = all - uint64(n-1)*(all/11)
				set("rev", revPurse{phase: 20}, map[string][]byte{"s" + x.key("rev"): x.splits(many[:n]...)})
				x.more = 8
				do(false, 0)
				x.more = 2
				many[n-1].value = all / 11
			}
			// The receiver opts in on demand.
			for _, name := range []string{"", "till"} {
				for _, there := range []string{"right", "silent", "poor", "missing", "origin"} {
					coin := x.asset()
					x.coins[0] = coin
					set("rev", revPurse{phase: 20, optins: 1}, map[string][]byte{"s" + x.key("rev"): x.splits(share{x.other, name, 20, all}), x.managed("rev", coin): {}}, 500)
					who, to := x.other.Address(), x.other
					if name != "" {
						who, to = x.till.Address(), x.till
					}
					if _, ok := x.rekeyed[who]; !ok {
						x.owns(to)
					}
					a := x.pay(akitaOwner, 0)
					a.Sender, a.Receiver, a.RekeyTo = who, who, x.join.Address()
					x.must("setup.lend", a)
					x.set(x.other, "joins", who[:])
					switch there {
					case "silent":
						x.set(x.other, "joins", nil)
					case "poor":
						x.set(x.other, string(unhex(method(daoVerify))), nil)
					case "missing":
						x.set(x.dao, "pal", nil)
					case "origin":
						x.set(x.other, "controlled_address", nil)
					}
					if do(false, uint64(coin)) != (there == "right") {
						x.t.Fatal(x.arm, name, there)
					}
					x.wallets(x.other)
					x.set(x.dao, "pal", nil)
					x.set(x.dao, "pal", words(uint64(x.join), 2))
					x.other = x.standBy(x.factory)
					x.till = x.stands()
					x.wallets(x.other)
					x.says(x.other, x.escrowInfo(x.till))
				}
			}
			for _, back := range []bool{true, false} {
				set("rev", revPurse{phase: 20}, map[string][]byte{"s" + x.key("rev"): list})
				do(back, 0)
				do(back, 0)
			}
			set("rev", revPurse{phase: 20}, map[string][]byte{"s" + x.key("rev"): list})
			group := x.with(x.call(revProcess, home(), flag(false), x.numbers(0)))
			for i := range group {
				group[i].Fee.Raw = 1000
			}
			x.step(group...)
		})

		run("finalize", func(x *revenues) {
			for _, phase := range []byte{0, 20, 30} {
				for _, open := range []uint64{0, 1, 2, 3} {
					marks := map[string][]byte{}
					x.begin()
					for i, id := range []uint64{0, uint64(x.coins[0]), uint64(x.coins[1])} {
						if uint64(i) < open {
							marks[x.mark(id)] = []byte{}
						}
					}
					marks["e"+x.key("rev")] = x.raw(revPurse{phase: phase, counter: open, optins: 2})
					x.plugin(marks)
					x.lends("rev")
					home := word(uint64(x.home))
					for _, ids := range [][]uint64{{}, {uint64(x.coins[1]), uint64(x.coins[1])}, {0, 0, 0, 0}, {0}, {0}, {uint64(x.coins[0]), uint64(x.coins[1])}, {uint64(x.coins[0])}} {
						back := len(ids) == 1
						if x.step(x.with(x.call(revFinalize, home, flag(back), x.numbers(ids...)))...) && back {
							x.lend2()
						}
					}
					x.lends("none")
					x.step(x.with(x.call(revFinalize, home, flag(false), x.numbers(0)))...)
					x.lends("")
					x.step(x.with(x.call(revFinalize, home, flag(false), x.numbers(0)))...)
				}
			}
		})

		run("edges", func(x *revenues) {
			home, source := word(uint64(x.home)), x.addrs[akitaUser]
			list := x.splits(share{x.other, "", 20, all})
			open := func(name string, p revPurse, amounts ...uint64) {
				x.t.Helper()
				x.ready(map[string][]byte{"e" + x.key(name): x.raw(p), "s" + x.key(name): list, x.managed(name, x.coins[0]): {}}, amounts...)
				x.lends(name)
			}
			// The payment before it.
			open("rev", revPurse{})
			for _, ids := range [][]uint64{{}, {uint64(x.coins[1])}} {
				x.step(x.call(revOptIn, home, flag(false), x.numbers(ids...)))
				x.step(x.with(x.call(revOptIn, home, flag(false), x.numbers(ids...)))...)
			}
			x.set(x.home, "current_plugin", append(make([]byte, 40), 0, 100))
			x.step(x.with(x.call(revStart, home, flag(false)))...)
			// What the calls inside cost.
			for _, back := range []bool{false, true} {
				open("rev", revPurse{created: x.now() - 3*akitaDay}, 1000)
				pay := x.pay(akitaUser, 100_000)
				pay.Receiver = x.purse.Address()
				coin := x.asset()
				was := x.coins
				x.coins = []basics.AssetIndex{was[0], coin}
				for _, group := range [][]tx.Transaction{
					{pay, x.call(revOptIn, home, flag(back), x.numbers(uint64(coin)))}, {x.call(revStart, home, flag(back))}, {x.call(revProcess, home, flag(back), x.numbers(0))}, {x.call(revFinalize, home, flag(back), x.numbers(0))},
				} {
					if x.poor(x.with(group...)...) && back {
						x.lend2()
					}
				}
				x.coins = was
				for i, a := range []tx.Transaction{x.call(revNew, home, flag(back), dynamic([]byte("new0")), source[:], flag(true), flag(true), list), x.call(revNewRef, home, flag(back), dynamic([]byte("new1")), source[:], flag(true), flag(true), x.ref(x.dao, "splits"))} {
					x.set(x.dao, "splits", list)
					x.names = []string{fmt.Sprint("new", i)}
					if x.poor(x.with(a)...) && back {
						x.lend2()
					}
				}
			}
			// The receivers.
			x.enters(x.other, x.coins[0])
			open("rev", revPurse{phase: 20, optins: 1}, 1000)
			x.poor(x.with(x.call(revProcess, home, flag(false), x.numbers(uint64(x.coins[0]))))...)
			coin := x.asset()
			x.coins[0] = coin
			open("rev", revPurse{phase: 20, optins: 1}, 1000)
			group := x.with(x.call(revProcess, home, flag(false), x.numbers(uint64(coin))))
			group[0].ForeignApps = slices.DeleteFunc(slices.Clone(group[0].ForeignApps), func(id basics.AppIndex) bool { return id == x.dao })
			x.step(group...)
			list = x.splits(share{x.other, "till", 20, all})
			right := x.escrowInfo(x.till)
			for _, raw := range [][]byte{nil, {}, []byte(ok4), append(slices.Clone(right), 0), right[:len(right)-1], slices.Concat([]byte("abcd"), right[4:]), right[:5], slices.Concat([]byte(ok4), []byte{0, 0}), x.escrowInfo(noSuchApp), right} {
				open("rev", revPurse{phase: 20, optins: 1})
				x.says(x.other, raw)
				x.poor(x.with(x.call(revProcess, home, flag(false), x.numbers(0)))...)
			}
			list = x.splits(share{x.other, "", 20, all})
			for _, raw := range []any{nil, []byte("short"), make([]byte, 33)} {
				open("rev", revPurse{phase: 20, optins: 1})
				x.set(x.other, "controlled_address", nil)
				x.set(x.other, "controlled_address", raw)
				x.step(x.with(x.call(revProcess, home, flag(false), x.numbers(0)))...)
			}
			x.wallets(x.other)
			for _, n := range []int{8, 9, 10, 11} {
				x.names = []string{"cut"}
				x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte("cut")), source[:], flag(true), flag(true), x.ref(x.dao, "splits")[:n]))...)
			}
			for _, raw := range [][]byte{{}, {0}, {0, 0}} { // splits without a count
				x.set(x.dao, "none", raw)
				x.names = []string{"cut"}
				x.step(x.with(x.call(revNewRef, home, flag(false), dynamic([]byte("cut")), source[:], flag(true), flag(true), x.ref(x.dao, "none")))...)
			}
			// Names that fit into the key of one box and not of the other.
			for _, n := range []int{40, 42, 43, 44, 45, 51, 52} {
				name := string(make([]byte, n))
				boxes := map[string][]byte{}
				if n <= 51 {
					boxes["e"+x.key(name)] = x.raw(revPurse{})
				}
				x.ready(boxes)
				x.lends(name)
				pay := x.pay(akitaUser, 100_000)
				pay.Receiver = x.purse.Address()
				x.step(x.with(pay, x.call(revOptIn, home, flag(false), x.numbers(uint64(x.coins[0]))))...)
				x.names = nil
				x.step(x.with(x.call(revStart, home, flag(false)))...)
			}
			// A factory that is gone.
			open("rev", revPurse{created: x.now() - 3*akitaDay})
			x.set(x.dao, "aal", words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(noSuchApp)))
			x.set(x.home, "factory_app", uint64(noSuchApp))
			x.step(x.with(x.call(revStart, home, flag(false)))...)
			x.set(x.dao, "aal", words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(x.factory)))
			x.wallets(x.home)
			// An account that nobody has paid.
			open("rev", revPurse{created: x.now() - 3*akitaDay})
			nobody := basics.Address{7}
			x.set(x.home, "spending_address", nil)
			x.set(x.home, "spending_address", nobody[:])
			group = x.with(x.call(revStart, home, flag(false)))
			group[1].Accounts = []basics.Address{nobody}
			x.step(group...)
			x.set(x.home, "spending_address", nil)
			// More marks than the counter says.
			x.begin()
			x.plugin(map[string][]byte{x.mark(0): {}, "e" + x.key("rev"): x.raw(revPurse{phase: 30, optins: 2})})
			x.lends("rev")
			x.step(x.with(x.call(revFinalize, home, flag(false), x.numbers(0)))...)
		})

		if revision == 2 {
			run("migrate", func(x *revenues) {
				now := x.now()
				x.ready(map[string][]byte{"e" + x.key("old"): x.raw(revPurse{}), x.managed("held", x.coins[0]): {}}, 1, 1)
				x.lends("rev")
				list := x.splits(share{x.other, "", 20, all})
				x.set(x.dao, "splits", list)
				x.set(x.dao, "empty", []byte{0, 0})
				many := []share{}
				for range 11 {
					many = append(many, share{x.other, "", 20, all / 11})
				}
				free := x.asset()
				n := 0
				try := func(name string, p revPurse, ids []uint64, splits, ref []byte, use bool) bool {
					x.t.Helper()
					if name == "" {
						name = fmt.Sprint("m", n)
						n++
					}
					x.names = []string{name}
					group := x.with(x.call(revMigrate, word(uint64(x.home)), flag(n%2 == 5), dynamic([]byte(name)), x.raw(p), x.numbers(ids...), splits, ref, flag(use)))
					return x.step(group...)
				}
				none, empty := x.ref(0, ""), x.splits()
				ref := x.ref(x.dao, "splits")
				ok := revPurse{created: now - 100}
				if !try("", ok, nil, list, none, false) || !try("", ok, nil, empty, ref, true) || !try("", revPurse{created: now - 100, optins: 2, last: now - 50}, []uint64{uint64(x.coins[0]), uint64(x.coins[1])}, list, none, false) {
					x.t.Fatal(x.arm, "not migrated")
				}
				for _, p := range []revPurse{{}, {created: now + 100_000}, {created: 1}, {created: now, last: now + 100_000}, {created: 1, phase: 20}, {created: 1, counter: 1}, {created: 1, phase: 30, counter: 1}, {created: 1, optins: 1}, {created: 1, fixed: true, closed: true}} {
					try("", p, nil, list, none, false)
					try("", p, nil, empty, ref, true)
				}
				for _, use := range []bool{false, true} {
					for _, splits := range [][]byte{empty, list, x.splits(share{x.other, "", 20, 5}), x.splits(many...), x.splits(share{x.dao, "", 20, all})} {
						for _, r := range [][]byte{none, ref, x.ref(0, "splits"), x.ref(x.dao, ""), x.ref(x.dao, "none"), x.ref(x.dao, "empty"), x.ref(x.dao, "wallet")} {
							try("", ok, nil, splits, r, use)
						}
					}
				}
				x.set(x.dao, "splits", nil)
				long := x.splits(share{x.other, "", 20, all})
				long[1] = 11
				x.set(x.dao, "splits", long)
				try("", ok, nil, empty, ref, true)
				x.set(x.dao, "splits", list)
				a, b := uint64(x.coins[0]), uint64(x.coins[1])
				coins := x.coins
				for _, ids := range [][]uint64{{0}, {a}, {a, a}, {a, b}, {uint64(free)}, {12345}, {a, b, a}} {
					if x.coins = coins; ids[0] == uint64(free) {
						x.coins = []basics.AssetIndex{coins[0], free}
					}
					p := ok
					p.optins = uint64(len(ids))
					try("", p, ids, list, none, false)
					try("", p, ids, empty, ref, true)
					p.optins++
					try("", p, ids, list, none, false)
				}
				x.coins = coins
				p := ok
				p.optins = 1
				migrates := func(p revPurse, ids []uint64, splits, ref []byte, use bool) []tx.Transaction {
					name := fmt.Sprint("m", n)
					n++
					x.names = []string{name}
					return x.with(x.call(revMigrate, word(uint64(x.home)), flag(false), dynamic([]byte(name)), x.raw(p), x.numbers(ids...), splits, ref, flag(use)))
				}
				for i := range list {
					x.step(migrates(ok, nil, list[:i], none, false)...)
					x.step(migrates(ok, nil, flipped(list, i, 1), none, false)...)
					x.step(migrates(ok, nil, flipped(list, i, 0x80), none, false)...)
				}
				for i := range ref {
					x.step(migrates(ok, nil, empty, ref[:i], true)...)
					x.step(migrates(ok, nil, empty, flipped(ref, i, 1), true)...)
					x.step(migrates(ok, nil, empty, flipped(ref, i, 0x80), true)...)
				}
				// The first element claims 200 bytes more than there are.
				claims := x.splits(share{x.other, "", 20, 5}, share{x.other, "", 30, 0})
				claims[5], claims[28] = claims[5]+200, 200
				x.step(migrates(ok, nil, claims, none, false)...)
				group := migrates(p, []uint64{a}, list, none, false)
				group[0].ForeignAssets, group[1].ForeignAssets = nil, nil
				x.step(group...)
				try(string(make([]byte, 43)), p, []uint64{a}, list, none, false)
				try(string(make([]byte, 44)), p, []uint64{a}, list, none, false)
				try("held", p, []uint64{a}, list, none, false)
				try("held", p, []uint64{b}, list, none, false)
				try("old", ok, nil, list, none, false)
				try(string(make([]byte, 43)), ok, nil, list, none, false)
				try(string(make([]byte, 44)), ok, nil, list, none, false)
				x.names = []string{"back"}
				back := x.call(revMigrate, word(uint64(x.home)), flag(true), dynamic([]byte("back")), x.raw(ok), x.numbers(), list, none, flag(false))
				x.step(x.with(back)...)
				x.names = []string{"after"}
				back.ApplicationArgs = slices.Clone(back.ApplicationArgs)
				back.ApplicationArgs[3] = dynamic([]byte("after"))
				x.step(x.with(back)...)
				x.names = nil
				back.ApplicationArgs[3] = dynamic(nil)
				x.step(x.with(back)...)
			})
		}

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *revenues) {
				rng := rand.New(rand.NewPCG(seed, uint64(revision)))
				x.enters(x.other, x.coins[0])
				x.enters(x.till, x.coins[0])
				x.enters(x.other, x.coins[1])
				x.enters(x.till, x.coins[1])
				for range 12 {
					list, left := []share{}, uint64(all)
					for range rng.IntN(4) {
						to := share{x.other, []string{"", "till"}[rng.IntN(2)], []byte{10, 20, 20}[rng.IntN(3)], 1 + rng.Uint64N(300)}
						if to.kind == 20 {
							to.value = 1 + rng.Uint64N(left/2)
							left -= to.value
						}
						list = append(list, to)
					}
					if rng.IntN(4) > 0 {
						list = append(list, share{x.other, "", 30, 0})
					} else {
						list = append(list, share{x.other, "", 20, left - uint64(rng.IntN(8)/7)})
					}
					x.ready(map[string][]byte{"e" + x.key("rev"): x.raw(revPurse{optins: 2, created: x.now() - 9*akitaDay}), "s" + x.key("rev"): x.splits(list...), x.managed("rev", x.coins[0]): {}, x.managed("rev", x.coins[1]): {}}, rng.Uint64N(5000), rng.Uint64N(1<<40))
					x.lends("rev")
					home := word(uint64(x.home))
					x.step(x.with(x.call(revStart, home, flag(false)))...)
					ids := []uint64{0, uint64(x.coins[0]), uint64(x.coins[1])}
					rng.Shuffle(3, func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
					cut := rng.IntN(4)
					x.step(x.with(x.call(revProcess, home, flag(false), x.numbers(ids[:cut]...)))...)
					x.step(x.with(x.call(revProcess, home, flag(false), x.numbers(ids[cut:]...)))...)
					cut = rng.IntN(4)
					x.step(x.with(x.call(revFinalize, home, flag(false), x.numbers(ids[:cut]...)))...)
					x.step(x.with(x.call(revFinalize, home, flag(false), x.numbers(ids[cut:]...)))...)
				}
			})
		}
	})
	// The assets that all receivers get a call for are a constant list with
	// Algo, so the original never sends another one there.
	p.done(map[int][]int{
		1: {2199, 2200, 2202, 2205, 2207, 2208, 2210, 2212, 2214, 2216, 2218, 2220, 2222, 2223},
		2: {3064, 3065, 3067, 3070, 3072, 3073, 3075, 3077, 3079, 3081, 3083, 3085, 3087, 3088},
	}[revision]...)
}

func TestM1AkitaRevenue1(t *testing.T) {
	akitaRevenue(t, 1, "d9f9aee50d8e09acfc69f31628b4dc0f3f1f1fea560b185e73b1673bec8d9b6e")
}

func TestM1AkitaRevenue2(t *testing.T) {
	akitaRevenue(t, 2, "64d7fe6b3bc3c20e3885bd78e06dfd58314ee9e4e614c2dc260d39f7a4aa1229")
}
