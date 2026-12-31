//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

// The plugin, and what it calls.
const (
	plugCreate   = "create(uint64,string)void"
	plugOptIn    = "optIn(uint64,bool,uint64)void"
	plugInit     = "initDescription(uint64,uint64)void"
	plugLoad     = "loadDescription(uint64,uint64,byte[])void"
	plugService  = "newService(uint64,bool,uint64,uint64,uint64,uint64,uint64,address,string,byte[36],uint8,byte[3])uint64"
	plugTitle    = "updateServiceTitle(uint64,bool,uint64,string)void"
	plugDescribe = "setServiceDescription(uint64,bool,uint64,uint64,byte[])void"
	plugPause    = "pauseService(uint64,bool,uint64)void"
	plugShutdown = "shutdownService(uint64,bool,uint64)void"
	plugBlock    = "block(uint64,bool,address)void"
	plugUnblock  = "unblock(uint64,bool,address)void"
	plugJoin     = "subscribe(uint64,bool,uint64,address,uint64,uint64,uint64,byte[][])void"
	plugTrigger  = "triggerPayment(uint64,bool,address,uint64,byte[][])void"
	plugFund     = "fundTriggerPayment(uint64,bool,uint64)void"
	plugStreak   = "streakCheck(uint64,bool,(address,uint64))void"
	plugPasses   = "setPasses(uint64,bool,uint64,address[])void"

	subsService      = "(uint8,uint64,uint64,uint64,uint64,uint64,address,string,string,byte[36],uint8,byte[3])"
	subsSubscription = "(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	subsGetService   = "getService(address,uint64)" + subsService
	subsGet          = "getSubscription((address,uint64))" + subsSubscription
	subsList         = "getServiceList(address)uint64"
	subsOptInCost    = "optInCost(uint64)uint64"
	subsNewCost      = "newServiceCost(uint64)uint64"
	subsJoinCost     = "newSubscriptionCost(address,uint64,uint64)uint64"
	gateCheck        = "mustCheck(address,uint64,byte[][])void"
)

// subsNumbers are methods that return a number, subsSilent return nothing.
var (
	subsNumbers = []string{subsOptInCost, subsNewCost, subsJoinCost, subsList, "newService(pay,uint64,uint64,uint64,uint64,uint64,address,string,byte[36],uint8,byte[3])uint64",
		"subscribe(pay,address,uint64,uint64,uint64)uint64", "subscribeAsa(pay,axfer,address,uint64,uint64,uint64)uint64",
		"gatedSubscribe(pay,appl,address,uint64,uint64,uint64)uint64", "gatedSubscribeAsa(pay,axfer,appl,address,uint64,uint64,uint64)uint64"}
	subsSilent = []string{"optIn(pay,uint64)void", "setServiceDescription(uint64,uint64,byte[])void", "activateService()void", "updateServiceTitle(uint64,string)void", "pauseService(uint64)void",
		"shutdownService(uint64)void", "block(pay,address)void", "unblock(address)void", "triggerPayment((address,uint64))void", "gatedTriggerPayment(appl,(address,uint64))void",
		"deposit(pay,uint64)void", "depositAsa(axfer,uint64)void", "streakCheck((address,uint64))void", "setPasses(uint64,address[])void"}
)

// subscribers has the subscriptions plugin and what it needs. known is the
// wallet of a subscriber.
type subscribers struct {
	*akitaLender
	subs, gate, escrows, known basics.AppIndex
	unnamed                    bool // the next groups do not name the asset
}

func newSubscribers(w *world) *subscribers {
	x := &subscribers{akitaLender: &akitaLender{akitaWorld: newAkita(w)}}
	w.id = 1
	x.home = x.standOf(akitaWallet)
	x.subs, x.gate, x.escrows, x.known = x.standOf(akitaLong), x.stands(), x.stands(), x.stands()
	x.owns(x.subs)
	w.id = 0
	x.coins = []basics.AssetIndex{x.asset()}
	x.joins(x.subs.Address(), x.coins[0])
	x.set(x.dao, "aal", words(1, 2, 3, 4, uint64(x.subs), uint64(x.gate), 7))
	x.set(x.dao, "oal", words(1, 2, 3, uint64(x.escrows), 5))
	for _, signature := range subsNumbers {
		x.answers(x.subs, signature, slices.Concat([]byte(ok4), word(100_000)))
	}
	for _, signature := range subsSilent {
		x.answers(x.subs, signature, nil)
	}
	x.answers(x.gate, gateCheck, nil)
	x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(nil)))
	x.service("title", "text")
	x.subscription(subsRow{exists: true})
	x.people()
	x.signed()
	return x
}

// people stores the accounts that the wallets know.
func (x *subscribers) people() {
	x.t.Helper()
	user, referrer := x.addrs[akitaUser], x.addrs[akitaOther]
	x.set(x.home, "controlled_address", user[:])
	x.set(x.home, "referrer", referrer[:])
	x.set(x.known, "controlled_address", referrer[:])
}

// long stores an answer of any length.
func (x *subscribers) long(signature string, raw []byte) {
	x.t.Helper()
	key, n := string(unhex(method(signature))), min(len(raw), 100)
	x.set(x.subs, key, slices.Concat([]byte{}, raw[:n]))
	x.set(x.subs, key+"+", nil)
	if n < len(raw) {
		x.set(x.subs, key+"+", raw[n:])
	}
}

func (x *subscribers) service(title, text string) []byte {
	x.t.Helper()
	who := x.addrs[akitaOther]
	raw := []byte(ret(x.t, subsService, []any{byte(20), uint64(1), uint64(2), uint64(3), uint64(4), uint64(5), who[:], title, text, make([]byte, 36), byte(6), []byte{7, 8, 9}}))
	x.long(subsGetService, raw)
	return raw
}

type subsRow struct {
	exists                                         bool
	start, amount, interval, asset, paid, escrowed uint64
}

func (x *subscribers) subscription(s subsRow) []byte {
	x.t.Helper()
	who := x.addrs[akitaOther]
	raw := []byte(ret(x.t, subsSubscription, []any{s.exists, who[:], uint64(9), s.start, s.amount, s.interval, s.asset, uint64(12), s.paid, uint64(13), s.escrowed}))
	x.long(subsGet, raw)
	return raw
}

func (x *subscribers) ready(boxes map[string][]byte, amounts ...uint64) {
	x.t.Helper()
	x.fresh(amounts...)
	x.plugin(boxes)
}

func (x *subscribers) call(signature string, args ...[]byte) tx.Transaction {
	a := x.app(akitaUser, method(signature), args...)
	a.Fee.Raw = 20_000
	return a
}

// with puts calls before a group that bring its applications, assets and box.
func (x *subscribers) with(group ...tx.Transaction) []tx.Transaction {
	first, second := x.app(akitaUser, method(facOpUp)), x.app(akitaUser, method(facOpUp))
	first.ForeignApps, first.ForeignAssets = []basics.AppIndex{x.dao, x.home, x.purse, x.subs, x.gate, x.escrows, x.known}, x.coins
	second.Boxes = []tx.BoxRef{{Name: []byte("d")}, {}, {}, {}, {}, {}}
	second.ForeignApps = []basics.AppIndex{x.wallet, noSuchApp}
	if x.unnamed {
		first.ForeignAssets = nil
	}
	return append([]tx.Transaction{first, second}, group...)
}

func (x *subscribers) args(list ...string) []byte {
	all := []any{}
	for _, a := range list {
		all = append(all, []byte(a))
	}
	return encode(x.t, "byte[][]", all)
}

func (x *subscribers) numbered(back bool, n uint64) [][]byte {
	return [][]byte{word(uint64(x.home)), flag(back), word(n)}
}

// joining is a subscription of the escrow to a service.
func (x *subscribers) joining(back bool, asset basics.AssetIndex, amount uint64, args ...string) tx.Transaction {
	to := x.addrs[akitaOther]
	return x.call(plugJoin, word(uint64(x.home)), flag(back), word(uint64(asset)), to[:], word(amount), word(30), word(3), x.args(args...))
}

func (x *subscribers) trigger(back bool, args ...string) tx.Transaction {
	who := x.addrs[akitaPoor]
	return x.call(plugTrigger, word(uint64(x.home)), flag(back), who[:], word(4), x.args(args...))
}

func (x *subscribers) serve(back bool) tx.Transaction {
	to := x.addrs[akitaOther]
	return x.call(plugService, word(uint64(x.home)), flag(back), word(1), word(uint64(x.coins[0])), word(3), word(4), word(5), to[:], dynamic([]byte("title")), bytes.Repeat([]byte{6}, 36), []byte{7}, []byte{8, 9, 10})
}

func (x *subscribers) describes(size uint64) tx.Transaction {
	return x.call(plugInit, word(uint64(x.home)), word(size))
}

func (x *subscribers) load(offset uint64, data []byte) tx.Transaction {
	return x.call(plugLoad, word(uint64(x.home)), word(offset), dynamic(data))
}

// simple are the methods that pass on a call.
func (x *subscribers) simple(back bool) []tx.Transaction {
	who := x.addrs[akitaPoor]
	home := word(uint64(x.home))
	return []tx.Transaction{
		x.call(plugOptIn, x.numbered(back, uint64(x.coins[0]))...),
		x.call(plugTitle, append(x.numbered(back, 5), dynamic([]byte("another title")))...),
		x.call(plugDescribe, append(x.numbered(back, 5), word(6), dynamic([]byte("another text")))...),
		x.call(plugPause, x.numbered(back, 5)...),
		x.call(plugShutdown, x.numbered(back, 5)...),
		x.call(plugBlock, home, flag(back), who[:]),
		x.call(plugUnblock, home, flag(back), who[:]),
		x.call(plugStreak, home, flag(back), slices.Concat(who[:], word(7))),
		x.call(plugPasses, append(x.numbered(back, 5), encode(x.t, "address[]", []any{who[:], who[:]}))...),
	}
}

// each are calls of all methods that use the wallet.
func (x *subscribers) each(back bool) [][]tx.Transaction {
	all := [][]tx.Transaction{{x.joining(back, 0, 50)}, {x.joining(back, x.coins[0], 50)}, {x.joining(back, 0, 50, "a", "bc")}, {x.joining(back, x.coins[0], 50, "")}, {x.trigger(back)}, {x.trigger(back, "a")},
		{x.call(plugFund, x.numbered(back, 4)...)}, {x.describes(3), x.load(0, []byte("abc")), x.serve(back)}}
	for _, a := range x.simple(back) {
		all = append(all, []tx.Transaction{a})
	}
	return all
}

func TestM1AkitaSubscriptions(t *testing.T) {
	const family = "akita-subscriptions"
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, "bb0dc73fcced35b4eca5cc236c305bdeb54e2e194c5b64813e4b8f4d137daa3f"))
	run := func(name string, body func(x *subscribers)) {
		p.run(name, func(w *world) {
			x := newSubscribers(w)
			if slices.Contains([]string{"create", "life", "funding", "description"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	due := func(x *subscribers) subsRow { // a payment of 70 is due, and 20 are there
		return subsRow{exists: true, start: x.now() - 1000, amount: 70, interval: 100, escrowed: 20}
	}
	p.parallel(func() {
		run("create", func(x *subscribers) {
			born := func(args ...[]byte) tx.Transaction {
				if args == nil {
					args = [][]byte{word(uint64(x.dao)), dynamic([]byte("1.0"))}
				}
				a := x.create(1, 1, 0, 0, method(plugCreate), args...)
				a.ExtraProgramPages = 3
				return a
			}
			x.births(born, method(facOpUp), method(plugFund))
			x.runAt(0, "create", born())
			x.fresh()
			x.good(x.with(x.byDAO(x.call(baseDAO, word(uint64(x.wallet)))))...)
			x.bad(x.with(x.call(baseDAO, word(uint64(x.dao))))...)
			x.step(x.app(akitaUser, "deadbeef"))
			x.step(x.app(akitaUser, ""))
			again := x.app(akitaUser, method(plugCreate), born().ApplicationArgs[1:]...)
			x.step(again)
		})

		run("life", func(x *subscribers) {
			x.ready(nil, 1000)
			x.subscription(due(x))
			for _, back := range []bool{false, true} {
				for _, group := range x.each(back) {
					x.good(x.with(group...)...)
					if back {
						if x.account(x.purse.Address()).AuthAddr != x.home.Address() {
							x.t.Fatal(x.arm, "the escrow is not back at its wallet")
						}
						x.lend2()
					}
				}
			}
			if got := x.account(x.subs.Address()).Assets[x.coins[0]].Amount; got != 200 {
				x.t.Fatal(x.arm, "the platform has", got)
			}
			// Two parts of a description, and the ID that the service got.
			text := bytes.Repeat([]byte("0123456789"), 316)[:3151]
			x.answers(x.subs, subsList, slices.Concat([]byte(ok4), word(12)))
			r := x.good(x.with(x.describes(3151), x.load(0, text[:2017]), x.load(2017, text[2017:]), x.serve(false))...)
			x.says(r, word(11))
			if !slices.ContainsFunc(r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns, func(a tx.SignedTxnWithAD) bool {
				args := a.Txn.ApplicationArgs
				return len(args) == 4 && bytes.Equal(args[3], dynamic(text[2017:]))
			}) {
				x.t.Fatal(x.arm, "the end of the description is not there")
			}
		})

		run("forms", func(x *subscribers) {
			x.ready(nil, 1_000_000)
			x.subscription(due(x))
			create := x.create(1, 1, 0, 0, "")
			for _, group := range x.each(false) {
				x.variants(create, x.with(group...)...)
			}
			x.variants(create, x.with(x.describes(9))...)
			x.variants(create, x.with(x.describes(9), x.load(1, []byte("abc")))...)
			x.variants(create, x.with(x.call(facOpUp))...)
			x.variants(create, x.with(x.byDAO(x.call(baseDAO, word(uint64(x.dao)))))...)
			for _, call := range []tx.Transaction{x.joining(false, 0, 5, "ab", "", "c"), x.trigger(false, "ab", "", "c")} {
				last := len(call.ApplicationArgs) - 1
				list := call.ApplicationArgs[last]
				for i := range list {
					for _, raw := range [][]byte{list[:i], flipped(list, i, 1), flipped(list, i, 0x80)} {
						a := call
						a.ApplicationArgs = slices.Clone(call.ApplicationArgs)
						a.ApplicationArgs[last] = raw
						x.step(x.with(a)...)
					}
				}
			}
			for n := range 4 {
				who := x.addrs[akitaPoor]
				list := []any{}
				for range n {
					list = append(list, who[:])
				}
				x.step(x.with(x.call(plugPasses, append(x.numbered(false, 5), encode(x.t, "address[]", list))...))...)
			}
		})

		run("description", func(x *subscribers) {
			text := bytes.Repeat([]byte("0123456789"), 316)
			x.ready(nil, 0)
			x.step(x.with(x.load(0, []byte("ab")))...)
			x.step(x.with(x.describes(5), x.load(0, []byte("ab")), x.serve(false))...)
			for _, size := range []uint64{0, 1, 3, 2016, 2017, 2018, 3150, 3151, 3152, 1 << 20, 1<<64 - 1} {
				x.step(x.with(x.describes(size))...)
				for _, offset := range []uint64{0, 1, 2016, 2017, 2018, 3149, 3150, 3151, 4034, 1<<64 - 2, 1<<64 - 1} {
					for _, data := range [][]byte{nil, text[:2], text[:2000]} {
						x.step(x.with(x.describes(min(size, 3151)), x.load(offset, data))...)
						x.step(x.with(x.describes(min(size, 3151)), x.load(0, nil), x.load(offset, data))...)
					}
				}
				x.step(x.with(x.describes(min(size, 3151)), x.load(0, nil), x.serve(false))...)
			}
			// What stands before a call of loadDescription.
			more := func(a tx.Transaction) tx.Transaction {
				a.ApplicationArgs = append(slices.Clone(a.ApplicationArgs), nil)
				return a
			}
			by := func(who int, a tx.Transaction) tx.Transaction { a.Sender = x.addrs[who]; return a }
			elsewhere := x.describes(5)
			elsewhere.ApplicationID = x.gate
			x.set(x.gate, string(unhex(method(plugInit))), []byte{1})
			before := []tx.Transaction{x.describes(5), more(x.describes(5)), by(akitaOther, x.describes(5)), elsewhere, x.pay(akitaUser, 1), x.call(facOpUp), x.call(facOpUp, nil, nil), x.load(0, nil)}
			for _, a := range before {
				x.step(x.with(a, x.load(0, []byte("ab")))...)
				x.step(x.with(a, x.call(facOpUp), x.load(2017, nil))...)
			}
			// And before a call of newService.
			other := x.load(0, []byte("ab"))
			other.ApplicationID = x.gate
			x.set(x.gate, string(unhex(method(plugLoad))), []byte{1})
			for _, a := range []tx.Transaction{x.load(0, []byte("ab")), more(x.load(0, []byte("ab"))), by(akitaOther, x.load(0, []byte("ab"))), other, x.pay(akitaUser, 1), x.call(facOpUp), x.call(facOpUp, nil, nil, nil), x.describes(5)} {
				d := x.describes(5)
				d.Sender = a.Sender
				x.step(x.with(d, a, x.serve(false))...)
			}
			x.step(x.with(x.serve(false))...)
			// Its place in the group. The references stand in the calls.
			group := x.with()
			init, load, serve := x.describes(5), x.load(0, []byte("ab")), x.serve(false)
			init.Boxes, serve.ForeignApps, serve.ForeignAssets = []tx.BoxRef{{Name: []byte("d")}}, group[0].ForeignApps, group[0].ForeignAssets
			x.step(init, load, serve)
			x.step(x.call(facOpUp), init, load, serve)
			x.step(serve)
			x.step(load)
			x.step(x.load(2017, nil))
			x.step(init, load)
			// Leaving with a call that looks right runs the clear program only.
			x.joined = []int{akitaUser}
			x.ready(map[string][]byte{"d": []byte("abcde")}, 0)
			leaves := x.describes(5)
			leaves.OnCompletion = tx.ClearStateOC
			x.bad(x.with(leaves, x.load(0, []byte("ab")))...)
			x.joined = nil
		})

		run("answers", func(x *subscribers) {
			x.ready(nil, 1_000_000)
			x.subscription(due(x))
			calls := func(back bool) {
				x.t.Helper()
				for _, group := range x.each(back) {
					x.step(x.with(group...)...)
				}
			}
			for _, signature := range subsNumbers {
				for _, raw := range [][]byte{nil, {}, []byte(ok4), word(7), slices.Concat([]byte(ok4), word(7)[1:]), slices.Concat([]byte(ok4), word(7), []byte{0}), {1, 2}, slices.Concat([]byte(ok4), word(0)), slices.Concat([]byte(ok4), word(1)), slices.Concat([]byte(ok4), word(1<<64-1)), slices.Concat([]byte(ok4), word(1<<50))} {
					x.set(x.subs, string(unhex(method(signature))), nil)
					if raw != nil {
						x.answers(x.subs, signature, raw)
					}
					calls(false)
				}
				x.answers(x.subs, signature, slices.Concat([]byte(ok4), word(100_000)))
			}
			for _, signature := range append(slices.Clone(subsSilent), gateCheck) {
				id := x.subs
				if signature == gateCheck {
					id = x.gate
				}
				x.set(id, string(unhex(method(signature))), nil)
				calls(false)
				x.answers(id, signature, []byte("ignored"))
				calls(false)
				x.answers(id, signature, nil)
			}
			gated := func() {
				x.step(x.with(x.joining(false, 0, 5, "a"))...)
			}
			for _, texts := range [][2]string{{"", ""}, {"a", ""}, {"", "b"}, {"abcdefg", "hij"}} {
				raw := x.service(texts[0], texts[1])
				gated()
				for i := range raw {
					x.long(subsGetService, raw[:i])
					gated()
					x.long(subsGetService, flipped(raw, i, 0x80))
					gated()
				}
				x.long(subsGetService, append(slices.Clone(raw), 0))
				gated()
			}
			raw := x.subscription(due(x))
			for i := range raw {
				for _, bad := range [][]byte{raw[:i], flipped(raw, i, 0x80)} {
					x.long(subsGet, bad)
					x.step(x.with(x.trigger(false, "a"))...)
					x.step(x.with(x.call(plugFund, x.numbered(false, 4)...))...)
				}
			}
			x.long(subsGet, append(slices.Clone(raw), 0))
			x.step(x.with(x.trigger(false, "a"))...)
			x.subscription(due(x))
			// The wallet of the subscriber.
			for _, raw := range [][]byte{nil, {}, []byte(ok4), []byte("wrong"), slices.Concat([]byte(ok4), []byte{0}), slices.Concat([]byte(ok4), []byte{0, 1}), slices.Concat([]byte("abcd"), dynamic(word(1))),
				slices.Concat([]byte(ok4), dynamic(word(uint64(x.known)))), slices.Concat([]byte(ok4), dynamic(word(uint64(x.known)))[:9]), slices.Concat([]byte(ok4), dynamic(word(uint64(x.known))[1:])), slices.Concat([]byte(ok4), dynamic(word(0))),
				slices.Concat([]byte(ok4), dynamic(word(1<<40))), slices.Concat([]byte(ok4), dynamic(word(uint64(x.gate))))} {
				x.set(x.escrows, string(unhex(method(daoGetEscrow))), nil)
				if raw != nil {
					x.answers(x.escrows, daoGetEscrow, raw)
				}
				x.step(x.with(x.trigger(false, "a"))...)
				x.step(x.with(x.trigger(false))...)
			}
		})

		run("wallets", func(x *subscribers) {
			x.ready(nil, 1_000_000)
			x.subscription(due(x))
			calls := func(back bool) {
				x.t.Helper()
				for _, group := range x.each(back) {
					x.step(x.with(group...)...)
				}
			}
			home, user := x.purse.Address(), x.addrs[akitaUser]
			for _, key := range []string{"spending_address", "controlled_address", "referrer"} {
				for _, value := range []any{nil, uint64(0), user[:], []byte{}, []byte{1, 2}, home[:31], append(slices.Clone(home[:]), 0)} {
					x.set(x.home, key, nil)
					x.set(x.home, key, value)
					calls(false)
				}
				x.set(x.home, key, nil)
				x.set(x.home, "spending_address", home[:])
				x.people()
			}
			for _, key := range []string{"aal", "oal"} {
				for _, raw := range []any{nil, uint64(0), words(1, 2, 3), words(1, 2, 3, 4), words(1, 2, 3, 4, 5), words(1, 2, 3, 4, uint64(x.subs)), words(1, 2, 3, uint64(x.escrows)), words(1, 2, 3, 0, 0, 0), words(1, 2, 3, 4, uint64(x.subs), uint64(x.gate))[:47], words(1, 2, 3, 4, uint64(x.subs), uint64(x.gate))} {
					x.set(x.dao, key, nil)
					x.set(x.dao, key, raw)
					calls(false)
				}
				x.set(x.dao, key, nil)
				x.set(x.dao, "aal", words(1, 2, 3, 4, uint64(x.subs), uint64(x.gate), 7))
			}
			x.set(x.dao, "oal", words(1, 2, 3, uint64(x.escrows), 5))
			for _, id := range []uint64{0, 1 << 40, uint64(x.known)} {
				for _, back := range []bool{false, true} {
					for _, group := range x.each(back) {
						group = slices.Clone(group)
						last := &group[len(group)-1]
						last.ApplicationArgs = slices.Clone(last.ApplicationArgs)
						last.ApplicationArgs[1] = word(id)
						x.step(x.with(group...)...)
					}
				}
			}
			for _, fee := range []uint64{1000, 2000, 3000, 4000} {
				for _, group := range x.each(false) {
					group = x.with(group...)
					group[len(group)-1].Fee.Raw = fee
					x.step(group...)
				}
			}
			for _, group := range x.each(true) { // once handed back, no call works
				if x.step(x.with(group...)...) {
					x.step(x.with(group...)...)
					x.lend2()
				}
			}
			x.set(x.dao, "wallet", nil)
			x.step(x.with(x.byDAO(x.call(baseDAO, word(5))))...)
		})

		run("funding", func(x *subscribers) {
			x.ready(nil, 1_000_000)
			coin := uint64(x.coins[0])
			for _, asset := range []uint64{0, coin, 12345} {
				for _, amounts := range [][2]uint64{{70, 20}, {20, 70}, {5, 5}, {1, 0}, {0, 0}, {1 << 63, 0}} {
					now := x.now()
					for _, times := range [][3]uint64{{now - 1000, 100, 0}, {now - 1000, 100, now}, {now - 1000, 100, now - 99}, {now - 1000, 100, now - 50}, {now - 1000, 100, now - 101}, {now - 1000, 1, now - 1}, {now - 1000, 0, 0}, {now + 1_000_000, 100, 0}, {now, 1 << 40, now}, {now - 1000, 1 << 40, now - 1000}, {now - 1000, 1 << 40, now - 1001}} {
						for _, exists := range []bool{true, false} {
							x.subscription(subsRow{exists, times[0], amounts[0], times[1], asset, times[2], amounts[1]})
							x.step(x.with(x.call(plugFund, x.numbered(false, 4)...))...)
							if !exists {
								break
							}
						}
					}
				}
			}
			for _, amount := range []uint64{0, 1, 1000, 1_000_001, 1<<64 - 100_000, 1<<64 - 1} {
				for _, args := range [][]string{nil, {""}, {"a", "b"}} {
					for _, asset := range []basics.AssetIndex{0, x.coins[0], 12345} {
						x.step(x.with(x.joining(false, asset, amount, args...))...)
					}
				}
			}
		})

		// Applications that do not exist, and fees that are too small.
		run("edges", func(x *subscribers) {
			x.ready(nil, 1_000_000)
			x.subscription(due(x))
			calls := func() {
				x.t.Helper()
				for _, group := range x.each(false) {
					x.step(x.with(group...)...)
				}
			}
			none := uint64(noSuchApp)
			for _, list := range [][]uint64{{1, 2, 3, 4, none, uint64(x.gate), 7}, {1, 2, 3, 4, uint64(x.subs), none, 7}} {
				x.set(x.dao, "aal", words(list...))
				calls()
			}
			x.set(x.dao, "aal", words(1, 2, 3, 4, uint64(x.subs), uint64(x.gate), 7))
			x.set(x.dao, "oal", words(1, 2, 3, none, 5))
			calls()
			x.set(x.dao, "oal", words(1, 2, 3, uint64(x.escrows), 5))
			x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(word(none))))
			calls()
			x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(nil)))
			x.unnamed = true
			for _, asset := range []uint64{0, uint64(x.coins[0])} {
				x.subscription(subsRow{exists: true, start: x.now() - 1000, amount: 70, interval: 100, escrowed: 20, asset: asset})
				calls()
			}
			x.unnamed = false
			for _, asset := range []uint64{0, uint64(x.coins[0])} {
				for _, known := range [][]byte{nil, word(uint64(x.known))} {
					x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(known)))
					for _, back := range []bool{true, false} {
						for _, group := range x.each(back) {
							x.subscription(subsRow{exists: true, start: x.now() - 1000, amount: 70, interval: 100, escrowed: 20, asset: asset})
							if x.poor(x.with(group...)...) && back {
								x.lend2()
							}
						}
					}
				}
			}
			// A wallet that has few of its accounts.
			home := x.purse.Address()
			for lost := range 8 {
				for i, key := range []string{"controlled_address", "spending_address", "referrer"} {
					if lost>>i&1 == 1 {
						x.set(x.home, key, nil)
					}
				}
				calls()
				x.set(x.home, "spending_address", home[:])
				x.people()
			}
			x.set(x.dao, "wallet", none)
			x.step(x.with(x.byDAO(x.call(baseDAO, word(5))))...)
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *subscribers) {
				rng := rand.New(rand.NewPCG(seed, 5))
				x.ready(nil, 1_000_000)
				for range 80 {
					x.subscription(subsRow{rng.IntN(9) > 0, x.now() - rng.Uint64N(5000), rng.Uint64N(100), 1 + rng.Uint64N(500), uint64(x.coins[0]) * uint64(rng.IntN(2)), x.now() - rng.Uint64N(900), rng.Uint64N(60)})
					x.answers(x.subs, subsJoinCost, slices.Concat([]byte(ok4), word(rng.Uint64N(200_000))))
					x.answers(x.subs, subsList, slices.Concat([]byte(ok4), word(rng.Uint64N(3))))
					if rng.IntN(3) == 0 {
						x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(word(uint64(x.known))[:8*rng.IntN(2)])))
					}
					back := rng.IntN(3) == 0
					list := x.each(back)
					group := list[rng.IntN(len(list))]
					last := &group[len(group)-1]
					if rng.IntN(4) == 0 {
						i := 1 + rng.IntN(len(last.ApplicationArgs)-1)
						if raw := last.ApplicationArgs[i]; len(raw) > 0 {
							last.ApplicationArgs[i] = flipped(raw, rng.IntN(len(raw)), byte(rng.IntN(256)))
						}
					}
					if x.step(x.with(group...)...) && back {
						x.lend2()
					}
				}
			})
		}
	})
	// initDescription stands before loadDescription and always leaves a box.
	p.done(661, 671, 672)
}
