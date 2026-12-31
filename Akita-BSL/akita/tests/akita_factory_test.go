//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	facPlugins = "(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)[]"
	facCreate1 = "create(uint64,uint64,string,uint64,uint64,string)void"
	facCreate2 = "create(uint64,(string,uint64),string,uint64,uint64,string)void"
	facNew1    = "newAccount(pay,address,address,string,address)uint64"
	facNew2    = "newAccount(pay,address,address,string,address,byte[32],string,uint64,uint64[]," + facPlugins + ")uint64"
	facCost    = "cost()uint64"
	facWallet  = "updateWallet(uint64)void"
	facOpUp    = "opUp()void"
	facDelete  = "deleteBoxedContract()void"
	facOptIn   = "optIn(pay,uint64)void"
	facOptCost = "optInCost(uint64)uint64"

	daoGetEscrow = "get(address)byte[]"
	daoReward    = "createInstantDisbursement(pay,uint64,uint64,(address,uint64)[])uint64"
	daoManage    = "optIn(uint64,bool,uint64[],pay)void"
	daoLend      = "arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"
	daoVerify    = "arc58_verifyAuthAddress()void"
	daoEscrows   = "arc58_getEscrows(string[])(uint64,address,bool)[]"

	facBox = "bc"
)

// akitaChild stands for the program of a wallet. It lends its account when it
// is told to, refuses the method that its nickname names and one text as its
// description, and accepts everything else.
const akitaChild = `txn ApplicationID
bnz old
txn NumAppArgs
int 9
<
bnz done
byte "refuses"
txna ApplicationArgs 8
extract 2 0
app_global_put
b done
old:
txn NumAppArgs
bz done
int 0
byte "refuses"
app_global_get_ex
bz any
txna ApplicationArgs 0
!=
assert
b lends
any:
pop
lends:
txna ApplicationArgs 0
method "arc58_rekeyTo(address,bool)void"
==
bz next
itxn_begin
int pay
itxn_field TypeEnum
txna ApplicationArgs 1
itxn_field RekeyTo
itxn_submit
next:
txna ApplicationArgs 0
method "setBio(string)void"
==
bz done
txna ApplicationArgs 1
extract 2 0
byte "no"
!=
return
done:
int 1
return`

func (x *akitaWorld) child(size int) []byte {
	code := teal(x.t, 11, akitaChild)
	if size < len(code) {
		return code[:size]
	}
	return append(code, make([]byte, size-len(code))...)
}

// factories has the account factory and what it asks: the escrow factory, the
// rewards contract, the revenue manager, and the application of an escrow.
type factories struct {
	*akitaWorld
	revision                          int
	escrows, rewards, manager, escrow basics.AppIndex
	known                             basics.AppIndex // the wallet of the user
	agent                             basics.AppIndex
	guest                             basics.AppIndex // has an account for a wallet
}

// noSuchApp is an application that does not exist.
const noSuchApp = basics.AppIndex(1 << 40)

func newFactories(w *world, revision int) *factories {
	x := &factories{akitaWorld: newAkita(w), revision: revision}
	w.id = 1
	x.escrows, x.rewards, x.manager, x.escrow = x.stands(), x.stands(), x.stands(), x.stands()
	x.known, x.agent, x.guest = x.stands(), x.akitaWorld.agent(), x.stands()
	w.id = 0
	x.boxes = []string{facBox}
	x.lists(1_000_000, 20_000)
	x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(nil)))
	x.answers(x.rewards, daoReward, slices.Concat([]byte(ok4), word(77)))
	x.answers(x.manager, daoManage, nil)
	x.answers(x.wallet, daoLend, nil)
	x.answers(x.wallet, daoVerify, nil)
	x.holds(x.escrow)
	referrer := x.addrs[akitaOther]
	x.set(x.known, "referrer", referrer[:])
	x.signed()
	return x
}

// lists stores what the DAO knows.
func (x *factories) lists(fee, percent uint64) {
	x.t.Helper()
	x.set(x.dao, "wallet_fees", words(fee, percent))
	x.set(x.dao, "oal", words(1, 2, 3, uint64(x.escrows), 5))
	x.set(x.dao, "aal", words(1, uint64(x.rewards), 3))
	x.set(x.dao, "pal", words(1, uint64(x.manager), uint64(x.agent), 4))
	x.set(x.dao, "revenue_splits", slices.Concat([]byte{0, 2}, make([]byte, 60)))
}

// holds is what the wallet of the DAO answers about its escrow.
func (x *factories) holds(id basics.AppIndex) {
	home := id.Address()
	x.answers(x.wallet, daoEscrows, slices.Concat([]byte(ok4), []byte{0, 1}, word(uint64(id)), home[:], flag(false)))
}

func (x *factories) config(name string) []byte {
	if x.revision == 1 {
		return word(uint64(x.escrow))
	}
	return encode(x.t, "(string,uint64)", []any{name, uint64(x.escrow)})
}

func (x *factories) schemaOf() basics.StateSchema {
	if x.revision == 1 {
		return basics.StateSchema{NumUint: 4, NumByteSlice: 3}
	}
	return basics.StateSchema{NumUint: 8, NumByteSlice: 16}
}

// ready starts a factory with a program for wallets of this size.
func (x *factories) ready(name string, size int, change map[string]any) {
	x.t.Helper()
	state := map[string]any{
		"akita_dao": uint64(x.dao), "akita_escrow": x.config(name), "version": []byte("1.0"), "escrow_factory": uint64(x.escrows),
		"revocation": uint64(9), "domain": []byte("https://a"), "child_contract_version": []byte("2.0"),
	}
	if x.revision == 1 {
		state["akita_escrow"] = uint64(x.escrow)
	}
	boxes := map[string][]byte{}
	if size >= 0 {
		boxes[facBox] = x.child(min(size, 2000))
	}
	x.seed(x.schemaOf(), changed(state, change), 50_000_000, boxes)
	if size > 2000 {
		x.grow(size)
	}
}

// grow makes the box longer, with zeros.
func (x *factories) grow(size int) {
	x.t.Helper()
	a := x.byDAO(x.app(akitaOwner, method(baseInit), dynamic([]byte("2.0")), word(uint64(size))))
	x.good(x.with(a)...)
}

// with puts calls before the last one of a group that bring its boxes and
// applications.
func (x *factories) with(group ...tx.Transaction) []tx.Transaction {
	first, second, third := x.app(akitaStranger, method(facOpUp)), x.app(akitaStranger, method(facOpUp)), x.app(akitaStranger, method(facOpUp))
	first.Boxes = []tx.BoxRef{{Name: []byte(facBox)}, {}, {}, {}, {}, {}, {}, {}}
	second.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.escrows, x.rewards, x.manager, x.escrow, x.known}
	third.Accounts = []basics.Address{x.addrs[akitaUser], x.addrs[akitaOther], x.guest.Address()}
	third.ForeignApps, third.Note = []basics.AppIndex{noSuchApp}, []byte{1}
	return append([]tx.Transaction{first, second, third}, group...)
}

func (x *factories) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 30_000
	return a
}

type akitaPlugin struct {
	name    string
	methods int
	flags   byte
}

// wish is a wallet that somebody orders.
type wish struct {
	outside  bool
	nickname string
	bio      string
	extra    uint64
	assets   []basics.AssetIndex
	plugins  []akitaPlugin
	reward   uint64 // what the payment to the referrer costs
	off      uint64 // what is added to the right amount
}

func (x *factories) plugins(list []akitaPlugin) []byte {
	all, caller := []any{}, x.addrs[akitaUser]
	for i, p := range list {
		methods := []any{}
		for m := range p.methods {
			methods = append(methods, []any{[]byte{1, 2, 3, byte(m)}, uint64(m)})
		}
		on := func(n int) bool { return p.flags>>n&1 == 1 }
		all = append(all, []any{uint64(50 + i), caller[:], p.name, on(0), byte(i), uint64(1000 + i), uint64(i), methods, on(1), on(2), on(3), on(4), on(5)})
	}
	return encode(x.t, facPlugins, all)
}

func (x *factories) orders(w wish) []tx.Transaction {
	controlled, admin, referrer := basics.Address{}, x.addrs[akitaUser], x.addrs[akitaOther]
	if w.outside {
		controlled = x.guest.Address()
	}
	fee, rest := uint64(1_000_000), uint64(100_000+1_118_600)
	args := [][]byte{controlled[:], admin[:], dynamic([]byte(w.nickname)), referrer[:]}
	signature := facNew1
	if x.revision == 2 {
		signature, rest = facNew2, 100_000+2_254_100
		assets := []any{}
		for _, id := range w.assets {
			assets = append(assets, uint64(id))
		}
		args = append(args, bytes.Repeat([]byte{8}, 32), dynamic([]byte(w.bio)), word(w.extra), encode(x.t, "uint64[]", assets), x.plugins(w.plugins))
		rest += w.extra + 100_000*uint64(len(w.assets))
		for _, p := range w.plugins {
			rest += 38_900 + 400*uint64(20*p.methods+len(p.name))
		}
	}
	a := x.call(akitaUser, signature, args...)
	for _, id := range w.assets {
		if len(a.ForeignAssets) < 8 {
			a.ForeignAssets = append(a.ForeignAssets, id)
		}
	}
	return x.with(x.pay(akitaUser, fee+rest+w.reward+w.off), a)
}

// hands gives the account of the guest to the factory, which passes it on.
func (x *factories) hands() {
	x.t.Helper()
	a := x.to(x.guest, "rekey")
	a.Accounts = []basics.Address{x.id.Address()}
	x.must("setup.hand", a)
}

func (x *factories) rewardCost() uint64 {
	if x.revision == 1 {
		return 60_600
	}
	return 67_000
}

// knows says which wallet the user has.
func (x *factories) knows(raw []byte) {
	x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(raw)))
}

func akitaFactory(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-factory-", revision)
	p := newPilotIn(t, akitaTable, family, family, pair{audit(t, digest), audit(t, akitaEmpty)})
	run := func(name string, body func(x *factories)) {
		p.run(name, func(w *world) {
			x := newFactories(w, revision)
			if slices.Contains([]string{"life", "wallets", "lists", "order", "updates", "assets", "plugins"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	createWith := map[int]string{1: facCreate1, 2: facCreate2}[revision]
	escrowWith := map[int]string{1: "updateAkitaDAOEscrow(uint64)void", 2: "updateAkitaDAOEscrow((string,uint64))void"}[revision]
	born := func(x *factories, args ...[]byte) tx.Transaction {
		if args == nil {
			args = [][]byte{word(uint64(x.dao)), x.config("rev"), dynamic([]byte("1.0")), word(uint64(x.escrows)), word(9), dynamic([]byte("https://a"))}
		}
		s := x.schemaOf()
		a := x.create(s.NumUint, s.NumByteSlice, 0, 0, method(createWith), args...)
		a.ExtraProgramPages = 1
		return a
	}
	p.parallel(func() {
		run("life", func(x *factories) {
			x.runAt(0, "create", born(x))
			x.good(x.pay(akitaOwner, 10_000_000))
			code := x.child(5000)
			chunk := func(from int, offset int, data []byte) tx.Transaction {
				return x.call(from, baseLoad, word(uint64(offset)), dynamic(data))
			}
			x.good(x.with(x.call(akitaOwner, baseInit, dynamic([]byte("2.0")), word(5000)), chunk(akitaOwner, 0, code[:2032]), chunk(akitaOwner, 2032, code[2032:4064]), chunk(akitaOwner, 4064, code[4064:]))...)
			if !bytes.Equal(x.box(facBox), code) {
				x.t.Fatal(x.arm, "not loaded")
			}
			deposit := map[int]uint64{1: 1_218_600, 2: 2_354_100}[revision]
			x.says(x.good(x.with(x.call(akitaUser, facCost))...), word(deposit+1_000_000))
			token, second := x.asset(), x.asset()
			w := wish{nickname: "nick"}
			if revision == 2 {
				w = wish{nickname: "nick", bio: "about me", extra: 5000, assets: []basics.AssetIndex{token, second}, plugins: []akitaPlugin{{"esc", 2, 0b010101}, {"", 0, 0b101010}}}
			}
			r := x.good(x.orders(w)...)
			id := made(r)
			x.says(r, word(uint64(id)))
			got := x.account(id.Address())
			if got.AuthAddr != (basics.Address{}) || revision == 2 && len(got.Assets) != 2 {
				x.t.Fatal(x.arm, "the wallet is not ready", got.AuthAddr, got.Assets)
			}
			// The user has a wallet, and somebody has referred it.
			x.knows(word(uint64(x.known)))
			x.says(x.good(x.with(x.call(akitaUser, facCost))...), word(deposit+1_000_000+x.rewardCost()))
			x.bad(x.orders(w)...)
			w.reward = x.rewardCost()
			was := x.account(x.rewards.Address()).MicroAlgos.Raw
			x.good(x.orders(w)...)
			if got := x.account(x.rewards.Address()).MicroAlgos.Raw - was; got != w.reward+200_000 {
				x.t.Fatal(x.arm, "the referrer got", got)
			}
			// The factory opts in, and is updated by the DAO.
			x.good(x.with(x.pay(akitaUser, map[int]uint64{1: 400_000, 2: 400_000}[revision]), x.coin(x.call(akitaUser, facOptIn, word(uint64(token)))))...)
			if len(x.account(x.id.Address()).Assets) != 1 {
				x.t.Fatal(x.arm, "the factory has not opted in")
			}
			x.good(x.with(x.byDAO(x.call(akitaUser, baseRevoke, word(33))))...)
			x.good(x.with(x.byDAO(x.call(akitaUser, escrowWith, x.config("other"))))...)
			x.good(x.with(x.byDAO(x.call(akitaUser, facDelete)))...)
			x.bad(x.orders(w)...)
			x.good(x.with(x.byDAO(x.call(akitaUser, baseDAO, word(uint64(x.dao)))))...)
			if !x.updates(x.agent2(), true, dynamic([]byte("3.0"))) {
				x.t.Fatal(x.arm, "no update")
			}
		})

		if revision == 2 {
			run("together", func(x *factories) { akitaTogether(x, false) })
			run("ports", func(x *factories) { akitaTogether(x, true) })
		}

		run("create", func(x *factories) {
			x.id = 1
			other := x.app(4, "deadbeef")
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
				a := born(x)
				a.OnCompletion = oc
				x.runAt(0, "action.create", a, other)
			}
			for _, selector := range []string{"", method(facCost), method("update(string)void"), "deadbeef"} {
				a := born(x)
				a.ApplicationArgs[0] = unhex(selector)
				x.runAt(0, "method.create", a, other)
				a.ApplicationArgs = nil
				x.runAt(0, "none.create", a, other)
			}
			none := born(x)
			none.ApplicationArgs = none.ApplicationArgs[:1]
			x.runAt(0, "few.create", none, other)
			args := born(x).ApplicationArgs[1:]
			for i := range args {
				for n := range len(args[i]) {
					bad := slices.Clone(args)
					bad[i] = args[i][:n]
					x.runAt(0, "short.create", born(x, bad...), other)
					bad[i] = slices.Clone(args[i])
					bad[i][n] ^= 1
					x.runAt(0, "changed.create", born(x, bad...), other)
				}
				bad := slices.Clone(args)
				bad[i] = append(slices.Clone(args[i]), 0)
				x.runAt(0, "long.create", born(x, bad...), other)
				if i > 0 {
					x.runAt(0, "few.create", born(x, args[:i]...), other)
				}
			}
			x.rooms(born(x), other)
			x.id = 0
			x.runAt(0, "create", born(x))
			// Nothing is loaded yet.
			for _, signature := range []string{facCost, facDelete, facOpUp} {
				x.step(x.with(x.call(akitaUser, signature))...)
			}
			x.step(x.with(x.call(akitaUser, facWallet, word(uint64(x.known))))...)
		})

		run("forms", func(x *factories) {
			x.ready("", 4500, nil)
			w := word(uint64(x.known))
			token := x.asset()
			user := x.addrs[akitaUser]
			x.set(x.known, "admin", user[:])
			x.set(x.known, "update_settings", []byte{0x80})
			create := x.create(0, 0, 0, 0, "")
			tries := func(group ...tx.Transaction) { x.variants(create, x.with(group...)...) }
			tries(x.call(akitaUser, facCost))
			tries(x.call(akitaUser, facOpUp))
			tries(x.call(akitaUser, facWallet, w))
			tries(x.call(akitaUser, baseRevoke, w))
			tries(x.byDAO(x.call(akitaUser, baseRevoke, w)))
			tries(x.byDAO(x.call(akitaUser, escrowWith, x.config("name"))))
			x.step(x.with(x.call(akitaUser, escrowWith, x.config("name")))...)
			x.step(x.with(x.call(akitaUser, baseDAO, word(5)))...)
			x.step(x.with(x.call(akitaUser, facDelete))...)
			tries(x.byDAO(x.call(akitaUser, baseDAO, word(uint64(x.dao)))))
			tries(x.byDAO(x.call(akitaUser, baseInit, dynamic([]byte("v")), word(4500))))
			tries(x.byDAO(x.call(akitaUser, baseInit, dynamic([]byte("v")), word(4500))), x.byDAO(x.call(akitaUser, baseLoad, word(5), dynamic([]byte("ab")))))
			tries(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(token)))))
			tries(x.coin(x.call(akitaUser, facOptCost, word(uint64(token)))))
			order := wish{nickname: "n", bio: "b", assets: []basics.AssetIndex{token}, plugins: []akitaPlugin{{"e", 1, 1}}}
			x.variants(create, x.orders(order)...)
			tries(x.byDAO(x.call(akitaUser, facDelete)))
			tries(x.call(akitaUser, "update(string)void", dynamic([]byte("v"))))
			x.step(x.with(x.call(akitaUser, "unknown()void"))...)
			x.step(x.app(akitaUser, ""))
		})

		run("wallets", func(x *factories) {
			x.ready("", 4500, nil)
			a, b, c := x.asset(), x.asset(), x.asset()
			all := []wish{{}, {nickname: "a longer nickname"}, {outside: true}}
			if revision == 2 {
				for _, outside := range []bool{false, true} {
					for _, o := range []wish{
						{bio: "x"}, {bio: "no"}, {extra: 1}, {extra: 200_000}, {assets: []basics.AssetIndex{a}}, {assets: []basics.AssetIndex{a, b, c}}, {assets: []basics.AssetIndex{a, a}}, {assets: []basics.AssetIndex{12345}},
						{plugins: []akitaPlugin{{"", 0, 0}}}, {plugins: []akitaPlugin{{"name", 3, 0x3f}, {"b", 0, 0x15}, {"", 1, 0x2a}}},
						{bio: "all", extra: 7, assets: []basics.AssetIndex{b, c}, plugins: []akitaPlugin{{"z", 1, 1}, {"y", 2, 2}}},
					} {
						o.outside = outside
						all = append(all, o)
					}
				}
			}
			for _, reward := range []uint64{0, x.rewardCost()} {
				if reward > 0 {
					x.knows(word(uint64(x.known)))
				}
				for _, o := range all {
					o.reward = reward
					if o.outside {
						x.guest = x.stands()
						x.step(x.orders(o)...) // not handed over
						x.hands()
					}
					x.step(x.orders(o)...)
					for _, off := range []uint64{1, 1<<64 - 1, 100_000} {
						o.off = off
						x.step(x.orders(o)...)
					}
				}
			}
			x.knows(nil)
			for _, signature := range []string{"setBio(string)void", "arc58_addPlugin" + strings.TrimSuffix(facPlugins, "[]") + "void", "arc58_rekeyTo(address,bool)void", "arc58_changeAdmin(address)void"} {
				o := wish{nickname: string(unhex(method(signature)))}
				x.step(x.orders(o)...)
				if o.outside = true; revision == 2 {
					o.outside, o.bio, o.assets, o.plugins = false, "bio", []basics.AssetIndex{a}, []akitaPlugin{{"n", 1, 1}}
				}
				x.step(x.orders(o)...)
			}
			group := x.orders(wish{})
			group[3].Receiver = x.addrs[akitaUser]
			x.step(group...)
			group = x.orders(wish{})
			x.step(group[4])
			x.step(x.call(akitaUser, facOptIn, word(5)))
			x.step(group[:3]...)
			x.step(append(group[:3], group[4])...)
			for _, fee := range []uint64{1000, 2000, 3000, 4000, 5000} {
				group = x.orders(wish{})
				for i := range group {
					group[i].Fee.Raw = 1000
				}
				group[4].Fee.Raw = fee
				x.step(group...)
			}
			if revision == 2 {
				for _, extra := range []uint64{1<<64 - 1, 1<<64 - 3_354_101, 1<<64 - 3_354_100, 1<<64 - 3_454_100} {
					o := wish{assets: []basics.AssetIndex{a}}
					group = x.orders(o)
					group[4].ApplicationArgs[7] = word(extra)
					x.step(group...)
				}
			}
		})

		run("lists", func(x *factories) { // what the DAO and others say
			x.ready("rev", 4500, nil)
			token := x.asset()
			w := wish{reward: x.rewardCost()}
			all := func() {
				x.step(x.with(x.call(akitaUser, facCost))...)
				x.step(x.orders(w)...)
				o := w
				o.reward = 0
				x.step(x.orders(o)...)
				x.step(x.with(x.coin(x.call(akitaUser, facOptCost, word(uint64(token)))))...)
				x.step(x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(token)))))...)
				x.step(x.with(x.byDAO(x.call(akitaUser, baseRevoke, word(1))))...)
			}
			x.knows(word(uint64(x.known)))
			all()
			for _, fees := range [][]uint64{{0, 0}, {1, 0}, {1, 100_000}, {1_000_000, 0}, {1_000_000, 100_000}, {1_000_000, 100_001}, {99, 1000}, {100, 1000}, {1<<64 - 1, 5}, {1<<64 - 2_000_000, 5}} {
				x.lists(fees[0], fees[1])
				x.step(x.with(x.call(akitaUser, facCost))...)
				group := x.orders(w)
				group[3].Amount.Raw += fees[0] - 1_000_000
				x.step(group...)
				group[3].Amount.Raw -= x.rewardCost()
				x.step(group...)
			}
			x.lists(1_000_000, 20_000)
			for _, list := range []struct {
				name string
				size int
			}{{"wallet_fees", 16}, {"oal", 32}, {"aal", 16}, {"pal", 24}, {"revenue_splits", 2}} {
				for _, n := range []int{0, 1, 7, 8, 9, 15, 16, 23, 24, 31, 32} {
					if n < list.size {
						x.set(x.dao, list.name, make([]byte, n))
						all()
					}
				}
				x.set(x.dao, list.name, nil)
				all()
				x.lists(1_000_000, 20_000)
			}
			for _, id := range []any{nil, uint64(0), uint64(1 << 40)} {
				x.set(x.dao, "wallet", id)
				all()
			}
			x.set(x.dao, "wallet", uint64(noSuchApp))
			for _, a := range []tx.Transaction{
				x.call(akitaUser, escrowWith, x.config("name")), x.call(akitaUser, baseDAO, word(5)), x.call(akitaUser, baseInit, dynamic([]byte("v")), word(4500)), x.call(akitaUser, facDelete),
			} {
				x.step(x.with(x.byDAO(a))...)
			}
			x.set(x.dao, "wallet", uint64(x.wallet))
			paid := x.orders(w)
			for n := 8; n < 16; n++ {
				x.set(x.dao, "wallet_fees", append(word(1_000_000), make([]byte, n-8)...))
				x.step(paid...)
			}
			x.lists(1_000_000, 20_000)
			for _, fee := range []uint64{1000, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000} {
				group := x.orders(w)
				for i := range group {
					group[i].Fee.Raw = 1000
				}
				group[4].Fee.Raw = fee
				x.step(group...)
			}
			for _, id := range []basics.AppIndex{noSuchApp, 1<<40 + 1} {
				x.set(x.dao, "aal", words(1, uint64(id), 3))
				x.step(paid...)
			}
			x.lists(1_000_000, 20_000)
			for _, raw := range [][]byte{nil, {}, []byte(ok4), []byte("wrong"), slices.Concat([]byte(ok4), []byte{0}), slices.Concat([]byte(ok4), []byte{0, 1}), slices.Concat([]byte(ok4), []byte{0, 0, 1}), slices.Concat([]byte("abcd"), dynamic(word(1)))} {
				x.answers(x.escrows, daoGetEscrow, raw)
				all()
			}
			for _, raw := range [][]byte{nil, word(0), word(uint64(x.known))[1:], append(word(uint64(x.known)), 0), word(1 << 40), word(uint64(x.dao)), x.addrs[akitaUser][:16]} {
				x.knows(raw)
				all()
			}
			x.knows(word(uint64(x.known)))
			for _, referrer := range []any{nil, make([]byte, 32), []byte("short"), []byte{}, uint64(5)} {
				x.set(x.known, "referrer", nil)
				x.set(x.known, "referrer", referrer)
				all()
			}
			who := x.addrs[akitaOther]
			x.set(x.known, "referrer", nil)
			x.set(x.known, "referrer", who[:])
			for _, raw := range [][]byte{nil, []byte(ok4), word(7), slices.Concat([]byte(ok4), word(7)[1:]), slices.Concat([]byte(ok4), word(7), []byte{0}), {1, 2}} {
				x.answers(x.rewards, daoReward, raw)
				x.step(x.orders(w)...)
			}
		})

		run("order", func(x *factories) { // the calls that load a program
			load := func(from int, offset uint64, data []byte) tx.Transaction {
				return x.call(from, baseLoad, word(offset), dynamic(data))
			}
			inits := func(from int, size uint64) tx.Transaction {
				return x.call(from, baseInit, dynamic([]byte("v")), word(size))
			}
			more := func(a tx.Transaction) tx.Transaction {
				a.ApplicationArgs = append(slices.Clone(a.ApplicationArgs), nil)
				return a
			}
			signer := akitaOwner
			for _, size := range []int{-1, 4500} {
				x.ready("", size, nil)
				elsewhere := inits(signer, 9)
				elsewhere.ApplicationID = x.known
				x.set(x.known, string(unhex(method(baseInit))), []byte{1})
				for _, before := range [][]tx.Transaction{
					{}, {inits(signer, 9)}, {x.byDAO(inits(signer, 9))}, {inits(akitaUser, 9)}, {x.pay(signer, 1)}, {elsewhere}, {more(inits(signer, 9))}, {inits(signer, 9), load(signer, 0, []byte("ab"))}, {inits(signer, 9), x.byDAO(x.call(signer, facDelete))},
					{x.byDAO(inits(signer, 9)), x.byDAO(load(signer, 0, []byte("ab")))}, {x.byDAO(inits(signer, 9)), x.byDAO(x.call(signer, facDelete))}, {x.call(signer, facOpUp, nil, nil)},
				} {
					for _, call := range []tx.Transaction{
						load(signer, 0, []byte("ab")), load(signer, 7, []byte("ab")), load(signer, 8, []byte("ab")), load(signer, 2031, nil), load(signer, 2032, nil), load(signer, 4063, nil), load(signer, 4064, nil), load(signer, 1<<63, nil), load(signer, 2032*20, nil),
					} {
						x.step(append(x.with(before...), call)...)
						call.Sender = x.wallet.Address()
						x.step(append(x.with(before...), call)...)
						if size < 0 { // the box may be there now
							x.step(x.with(x.byDAO(x.call(signer, facDelete)))...)
						}
					}
				}
			}
			x.ready("", 4500, nil)
			for i := range uint64(9) {
				x.step(append(x.with(x.byDAO(inits(signer, 9)), x.pay(signer, 1)), x.byDAO(load(signer, 2032*i, []byte("ab"))))...)
			}
			// Leaving with a call that looks right runs the clear program only.
			x.joined = []int{akitaOwner}
			x.ready("", 4500, nil)
			leaves := inits(akitaOwner, 9)
			leaves.OnCompletion = tx.ClearStateOC
			x.bad(append(x.with(leaves), load(akitaOwner, 0, []byte("ab")))...)
		})

		run("sizes", func(x *factories) {
			user := x.addrs[akitaUser]
			for _, size := range []int{-1, 0, 1, 1000, 4095, 4096, 4097, 5000, 8191, 8192, 8193} {
				x.ready("", size, nil)
				x.step(x.orders(wish{})...)
				target := x.stands()
				x.set(target, "admin", user[:])
				x.set(target, "update_settings", []byte{0x80})
				call := x.call(akitaUser, facWallet, word(uint64(target)))
				call.ForeignApps = []basics.AppIndex{target}
				x.step(x.with(call)...)
				x.step(x.with(x.byDAO(x.call(akitaUser, baseInit, dynamic([]byte("v")), word(uint64(size+1)))))...)
			}
			// The version has to fit next to its name.
			x.ready("", 100, nil)
			for _, n := range []int{105, 106, 107, 200} {
				x.step(x.with(x.byDAO(x.call(akitaUser, baseInit, dynamic(make([]byte, n)), word(100))))...)
			}
			x.step(x.with(x.byDAO(x.call(akitaUser, baseInit, dynamic(nil), word(40_000))))...)
			for _, size := range []uint64{0, 9, 20_000, 40_000} {
				x.ready("", -1, nil)
				x.step(x.with(x.call(akitaUser, baseInit, dynamic(nil), word(size)))...)
				x.step(x.with(x.call(akitaOwner, baseInit, dynamic(nil), word(size)))...)
				x.step(x.with(x.call(akitaOwner, baseInit, dynamic(nil), word(size)))...)
				x.step(x.with(x.call(akitaUser, facDelete))...)
				x.step(x.with(x.byDAO(x.call(akitaUser, facDelete)))...)
				x.step(x.with(x.byDAO(x.call(akitaUser, facDelete)))...)
			}
		})

		run("updates", func(x *factories) {
			x.ready("", 4500, nil)
			user, other := x.addrs[akitaUser], x.addrs[akitaOther]
			// A number as settings is a gap: the port cannot see the type of the value.
			for _, settings := range []any{nil, []byte{}, []byte{0}, []byte{0x80}, []byte{0x40}, []byte{0xc0}, []byte{0x3f}, []byte{0x80, 1}} {
				for _, admin := range []any{nil, user[:], other[:], uint64(1)} {
					target := x.stands()
					if settings != nil {
						x.set(target, "update_settings", settings)
					}
					if admin != nil {
						x.set(target, "admin", admin)
					}
					call := x.call(akitaUser, facWallet, word(uint64(target)))
					call.ForeignApps = []basics.AppIndex{target}
					x.step(x.with(call)...)
				}
			}
			call := x.call(akitaUser, facWallet, word(1<<40))
			x.step(x.with(call)...)
			// The factory itself: only the plugin of the DAO may do it.
			try := func(signs bool, args ...[]byte) {
				if x.updates(x.agent, signs, args...) {
					x.ready("", 4500, nil)
				}
			}
			x.pal(x.agent)
			x.updatesBy(x.agent, true, []basics.AppIndex{x.dao, x.wallet}, unhex(method("update(string)void")))
			for _, names := range [][]basics.AppIndex{{x.dao}, {x.wallet}} {
				x.updatesBy(x.agent, true, names, unhex(method("update(string)void")), dynamic([]byte("3.0")))
			}
			x.set(x.dao, "wallet", uint64(noSuchApp))
			x.updatesBy(x.agent, true, []basics.AppIndex{x.dao, noSuchApp}, unhex(method("update(string)void")), dynamic([]byte("3.0")))
			x.set(x.dao, "wallet", uint64(x.wallet))
			for _, args := range [][][]byte{{dynamic(make([]byte, 121))}, {dynamic(make([]byte, 122))}, {dynamic([]byte("3.0"))}, {nil}, {{0}}, {{0, 2, 1}}, {{0, 0, 1}}, {}, {dynamic(nil), nil}} {
				try(true, args...)
				try(false, args...)
			}
			for _, id := range []basics.AppIndex{0, x.dao} {
				x.pal(id)
				try(true, dynamic([]byte("3.0")))
			}
			x.set(x.dao, "pal", make([]byte, 23))
			try(true, dynamic([]byte("3.0")))
			x.set(x.dao, "pal", nil)
			try(true, dynamic([]byte("3.0")))
			direct := x.byDAO(x.call(akitaUser, "update(string)void", dynamic([]byte("3"))))
			direct.OnCompletion, direct.ApprovalProgram, direct.ClearStateProgram = tx.UpdateApplicationOC, x.newer(), x.newer()
			x.step(x.with(direct)...)
			// A number where a list should be.
			x.set(x.dao, "pal", uint64(3))
			try(true, dynamic([]byte("3.0")))
		})

		run("assets", func(x *factories) {
			for _, name := range []string{"rev", ""} {
				x.pal(x.agent)
				x.ready(name, 100, nil)
				x.holds(x.escrow)
				token, held := x.asset(), x.asset()
				x.escrowJoins(held)
				for _, id := range []basics.AssetIndex{token, held, 0, 12345} {
					x.step(x.with(x.coin(x.call(akitaUser, facOptCost, word(uint64(id)))))...)
					for _, amount := range []uint64{0, 100_000, 200_000, 300_000, 399_999, 400_001, 400_000, 100_000} {
						call := x.coin(x.call(akitaUser, facOptIn, word(uint64(id))))
						x.step(x.with(x.pay(akitaUser, amount), call)...)
						elsewhere := x.pay(akitaUser, amount)
						elsewhere.Receiver = x.addrs[akitaUser]
						x.step(x.with(elsewhere, call)...)
					}
					x.step(x.with(x.coin(x.call(akitaUser, facOptIn, word(uint64(id)))))...)
				}
				// What the wallet of the DAO says about the escrow.
				home := x.escrow.Address()
				right := slices.Concat([]byte(ok4), []byte{0, 1}, word(uint64(x.escrow)), home[:], flag(false))
				two := slices.Concat([]byte(ok4), []byte{0, 2}, right[6:], right[6:])
				tries := [][]byte{nil, []byte(ok4), {1, 2, 3}, two, slices.Concat([]byte(ok4), []byte{0, 0}), append(slices.Clone(right), 0), slices.Concat([]byte("abcd"), right[4:]), slices.Concat([]byte(ok4), []byte{0, 1}, word(0), right[14:]), slices.Concat([]byte(ok4), []byte{0, 1}, word(5), right[14:])}
				for n := 4; n < len(right); n += 5 {
					tries = append(tries, right[:n])
				}
				for _, raw := range tries {
					x.answers(x.wallet, daoEscrows, raw)
					x.step(x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(x.asset())))))...)
				}
				x.holds(x.escrow)
				for _, silent := range []struct {
					id        basics.AppIndex
					signature string
				}{{x.wallet, daoLend}, {x.wallet, daoVerify}, {x.wallet, daoEscrows}, {x.manager, daoManage}} {
					x.set(silent.id, string(unhex(method(silent.signature))), nil)
					x.step(x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(x.asset())))))...)
					x.answers(x.wallet, daoLend, nil)
					x.answers(x.wallet, daoVerify, nil)
					x.answers(x.manager, daoManage, nil)
					x.holds(x.escrow)
				}
				group := x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(x.asset())))))
				group[4].Fee.Raw = 4000
				x.step(group...)
			}
			for _, manager := range []basics.AppIndex{noSuchApp, noSuchApp + 1} {
				x.ready("rev", 100, nil)
				x.set(x.dao, "pal", words(1, uint64(manager), uint64(x.agent), 4))
				x.step(x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(x.asset())))))...)
				x.lists(1_000_000, 20_000)
			}
			if known := x.escrow; revision == 2 {
				x.escrow = noSuchApp
				for _, name := range []string{"", "rev"} {
					x.ready(name, 4500, nil)
					token := x.asset()
					x.escrow = known
					for _, a := range []tx.Transaction{x.coin(x.call(akitaUser, facOptCost, word(uint64(token)))), x.coin(x.call(akitaUser, facOptIn, word(uint64(token))))} {
						x.step(x.with(x.pay(akitaUser, 100_000), a)...)
					}
					x.step(x.orders(wish{})...)
					x.escrow = noSuchApp
				}
				x.escrow = known
				raw := x.config("rev")
				x.ready("", 100, nil)
				for i := range raw {
					for _, bad := range [][]byte{raw[:i], flipped(raw, i, 1)} {
						x.step(x.with(x.byDAO(x.call(akitaUser, escrowWith, bad)))...)
					}
				}
			} else {
				x.ready("", 100, map[string]any{"akita_escrow": uint64(noSuchApp)})
				token := x.asset()
				x.step(x.with(x.coin(x.call(akitaUser, facOptCost, word(uint64(token)))))...)
				x.step(x.with(x.pay(akitaUser, 400_000), x.coin(x.call(akitaUser, facOptIn, word(uint64(token)))))...)
				x.ready("", 4500, map[string]any{"akita_escrow": uint64(noSuchApp)})
				x.step(x.orders(wish{})...)
			}
		})

		if revision == 2 {
			run("plugins", func(x *factories) {
				x.ready("", 4500, nil)
				group := x.orders(wish{plugins: []akitaPlugin{{"ab", 1, 0x2a}, {"", 2, 0x15}}})
				right := group[4].ApplicationArgs[9]
				try := func(raw []byte) {
					group[4].ApplicationArgs = slices.Clone(group[4].ApplicationArgs)
					group[4].ApplicationArgs[9] = raw
					x.step(group...)
				}
				for i := range right {
					try(right[:i])
					for _, by := range []byte{1, 0x80} {
						bad := slices.Clone(right)
						bad[i] ^= by
						try(bad)
					}
				}
				try(append(slices.Clone(right), 0))
				group = x.orders(wish{assets: []basics.AssetIndex{x.asset()}})
				for _, raw := range [][]byte{{0, 1}, {0, 0, 1}, {0, 2, 0, 0, 0, 0, 0, 0, 0, 1}, {0xff, 0xff}} {
					bad := slices.Clone(group)
					bad[4].ApplicationArgs = slices.Clone(group[4].ApplicationArgs)
					bad[4].ApplicationArgs[8] = raw
					x.step(bad...)
				}
			})
		}

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *factories) {
				rng := rand.New(rand.NewPCG(seed, uint64(revision)))
				x.ready([]string{"", "rev"}[seed%2], 4500, nil)
				assets := []basics.AssetIndex{x.asset(), x.asset(), x.asset()}
				reward := uint64(0)
				for range 40 {
					switch rng.IntN(8) {
					case 0:
						reward = x.rewardCost() - reward
						if reward > 0 {
							x.knows(word(uint64(x.known)))
						} else {
							x.knows(nil)
						}
					case 1:
						fee := uint64(rng.IntN(2) * 1_000_000)
						x.lists(fee, uint64(rng.IntN(100_002)))
						x.lists(1_000_000, uint64(rng.IntN(100_002)))
					case 2:
						x.step(x.with(x.call(akitaUser, facCost))...)
					case 3:
						x.step(x.with(x.pay(akitaUser, 100_000*uint64(1+3*rng.IntN(2))), x.coin(x.call(akitaUser, facOptIn, word(uint64(assets[rng.IntN(3)])))))...)
					case 4:
						a := x.call(akitaUser, []string{baseRevoke, facWallet, facOptCost}[rng.IntN(3)], word(uint64(x.known)))
						if rng.IntN(2) == 0 {
							a = x.byDAO(a)
						}
						x.step(x.with(a)...)
					default:
						o := wish{nickname: string(make([]byte, rng.IntN(40))), reward: reward}
						if revision == 2 {
							o.bio, o.extra, o.assets = string(make([]byte, rng.IntN(3))), uint64(rng.IntN(3)), assets[:rng.IntN(4)]
							for range rng.IntN(3) {
								o.plugins = append(o.plugins, akitaPlugin{string(make([]byte, rng.IntN(9))), rng.IntN(3), byte(rng.IntN(64))})
							}
						}
						if rng.IntN(6) == 0 {
							o.off = 1
						}
						x.step(x.orders(o)...)
					}
				}
			})
		}
	})
	p.done()
}

// coin names the asset of the last argument and who may have it.
func (x *factories) coin(a tx.Transaction) tx.Transaction {
	raw := a.ApplicationArgs[len(a.ApplicationArgs)-1]
	id := basics.AssetIndex(0)
	for _, b := range raw {
		id = id<<8 | basics.AssetIndex(b)
	}
	if id > 0 && id < 1<<40 {
		a.ForeignAssets = []basics.AssetIndex{id}
		a.Accounts = append(slices.Clone(a.Accounts), x.escrow.Address()) // does it have the asset?
	}
	return a
}

// agent2 is the agent as the plugin that may update.
func (x *factories) agent2() basics.AppIndex {
	x.pal(x.agent)
	return x.agent
}

func (x *factories) pal(update basics.AppIndex) {
	x.set(x.dao, "pal", nil)
	x.set(x.dao, "pal", words(1, uint64(x.manager), uint64(update), 4))
}

// escrowJoins opts the escrow in to an asset. Its account is lent for it.
func (x *factories) escrowJoins(id basics.AssetIndex) {
	x.t.Helper()
	home := x.escrow.Address()
	if _, ok := x.rekeyed[home]; !ok {
		a := x.to(x.escrow, "rekey")
		a.Accounts = []basics.Address{x.addrs[akitaSigner]}
		x.must("setup.rekey", a)
		x.rekeyed[home] = akitaSigner
	}
	x.joins(home, id)
}

func TestM1AkitaFactory1(t *testing.T) {
	akitaFactory(t, 1, "18bff0620ca6f78fbc277ef87093800031b2cb115d9a9817b16e24a95ae60ace")
}

func TestM1AkitaFactory2(t *testing.T) {
	akitaFactory(t, 2, "f01f9bc7bc7fe7b80521336d220c617db664e4cb47e2adeea8dae3673e180d00")
}
