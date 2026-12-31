//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const tinyRouter = "b507018ab3b54351fbdc196b2aaab102511299a730ad8eb80e859560e40a81dc"

const (
	routeSwap      = "swap"
	routeOptIn     = "asset_opt_in"
	routeManager   = "set_manager"
	routeCollector = "set_extra_collector"
	routeExtra     = "claim_extra"
)

// routeStandIn is an exchange that does as a test tells it. For a swap it pays
// what its state has under "o" and the ID of the output, and gives back what is
// under "c" and the ID of the input. An account can join it and set its own
// state, which is then the state of a pool.
const routeStandIn = `txn ApplicationID
bz ok
txna ApplicationArgs 0
byte "swap"
==
bnz swap
txna ApplicationArgs 0
byte "global"
==
bnz global
txna ApplicationArgs 0
byte "hold"
==
bnz hold
txn Sender
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_local_put
b ok
global:
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_global_put
b ok
hold:
itxn_begin
int axfer
itxn_field TypeEnum
txna Assets 0
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
int 0
itxn_field Fee
itxn_submit
b ok
swap:
byte "o"
txna Assets 1
callsub pays
byte "c"
txna Assets 0
callsub pays
b ok
pays:
store 1
load 1
itob
concat
app_global_get
store 2
load 2
bz none
itxn_begin
load 1
bz algo
int axfer
itxn_field TypeEnum
load 1
itxn_field XferAsset
load 2
itxn_field AssetAmount
txn Sender
itxn_field AssetReceiver
b send
algo:
int pay
itxn_field TypeEnum
load 2
itxn_field Amount
txn Sender
itxn_field Receiver
send:
int 0
itxn_field Fee
itxn_submit
none:
retsub
ok:
int 1`

// routeWorld is the router with an exchange, which is not tested here.
type routeWorld struct {
	*ammWorld
	exchange pair
}

func newRoutes(w *world, exchange pair) *routeWorld {
	x := &routeWorld{ammWorld: newAMM(w), exchange: exchange}
	x.uints, x.slices, x.pages = 1, 2, 0
	return x
}

// stands installs the exchange and makes the assets.
func (x *routeWorld) stands() {
	x.t.Helper()
	x.id = 1 // keeps the next ones from being the tested application
	x.tokens = nil
	for _, unit := range []string{"GOLD", "SILVER", "COPPER"} {
		x.tokens = append(x.tokens, x.named(unit, math.MaxUint64))
	}
	x.amm = x.deploy(x.exchange, 16, 3, 3)
	x.id, x.locals, x.texts = 0, 0, -1
}

func (x *routeWorld) born() tx.Transaction {
	a := x.birth()
	a.ForeignApps = []basics.AppIndex{x.amm}
	return a
}

// begin makes a router that holds all assets.
func (x *routeWorld) begin() {
	x.t.Helper()
	x.stands()
	x.enters()
}

func (x *routeWorld) enters() {
	x.t.Helper()
	x.runAt(0, "create", x.born())
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
	x.good(x.joins(tinyOwner, x.tokens...))
}

func (x *routeWorld) joins(from int, tokens ...basics.AssetIndex) tx.Transaction {
	a := x.ask(from, routeOptIn)
	a.ForeignAssets, a.Fee.Raw = tokens, 1000+1000*uint64(len(tokens))
	return a
}

func (x *routeWorld) named2(from int, method string, who basics.Address) tx.Transaction {
	a := x.ask(from, method)
	a.Accounts = []basics.Address{who}
	return a
}

func (x *routeWorld) extras(from int, tokens ...basics.AssetIndex) tx.Transaction {
	a := x.joins(from, tokens...)
	a.ApplicationArgs = raw(routeExtra)
	if who := x.state()["extra_collector"].Bytes; len(who) == 32 {
		a.Accounts = []basics.Address{basics.Address([]byte(who))}
	}
	return a
}

// path is a way through two pools: the input is the asset at a place in the
// first one.
type path struct {
	one, two *ammPool
	tokens   [3]basics.AssetIndex
}

func (x *routeWorld) path(one, two *ammPool, in, middle, out basics.AssetIndex) path {
	return path{one, two, [3]basics.AssetIndex{in, middle, out}}
}

func (x *routeWorld) goes(w path, from int, mode string, amount, least uint64) []tx.Transaction {
	a := x.ask(from, routeSwap, mode, least)
	a.Accounts, a.ForeignApps, a.ForeignAssets, a.Fee.Raw = []basics.Address{w.one.address, w.two.address}, []basics.AppIndex{x.amm}, w.tokens[:], 9000
	first := x.transfer(from, x.id.Address(), w.tokens[0], amount)
	if w.tokens[0] == 0 {
		first = x.sends(from, x.id.Address(), amount)
	}
	return []tx.Transaction{first, a}
}

// side is the place of an asset in a pool.
func side(p *ammPool, token basics.AssetIndex) int {
	if p.tokens[0] == token {
		return 0
	}
	return 1
}

func (x *routeWorld) quotes(w path, amount uint64) uint64 {
	return x.quote(w.two, side(w.two, w.tokens[1]), x.quote(w.one, side(w.one, w.tokens[0]), amount))
}

func (x *routeWorld) prices(w path, amount uint64) uint64 {
	return x.price(w.one, side(w.one, w.tokens[0]), x.price(w.two, side(w.two, w.tokens[1]), amount))
}

// three has a pool for each pair of the first two assets and Algo.
func (x *routeWorld) three(size uint64) []path {
	x.t.Helper()
	gold, silver := x.tokens[0], x.tokens[1]
	both, dear, cheap := x.opens(silver, gold, size, 4*size), x.opens(gold, 0, 3*size, size), x.opens(silver, 0, size, 2*size)
	return []path{
		x.path(dear, cheap, gold, 0, silver), x.path(cheap, dear, silver, 0, gold),
		x.path(cheap, both, 0, silver, gold), x.path(dear, both, 0, gold, silver),
		x.path(both, dear, silver, gold, 0), x.path(both, cheap, gold, silver, 0),
	}
}

func TestM1TinymanRouter(t *testing.T) {
	p := tinyPilot(t, "tinymanrouter", "tinymanrouter", tinyRouter, tinyClear7)
	exchange := pair{audit(t, tinyAMM), audit(t, tinyClear7)}
	standIn := pair{teal(t, 8, routeStandIn), teal(t, 8, "int 1")}
	run := func(name string, exchange pair, body func(x *routeWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newRoutes(w, exchange)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", exchange, routeLife)
		run("create", exchange, routeCreate)
		run("forms", exchange, routeForms)
		run("roles", exchange, routeRoles)
		run("limits", exchange, routeLimits)
		run("holdings", exchange, routeHoldings)
		run("answers", standIn, routeAnswers)
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), exchange, func(x *routeWorld) { routeRandom(x, seed) })
		}
	})
	p.done(109, 812, 814, 965, 967, 1350) // follow a jump and have no label
}

// logged compares the only log of the last call.
func (x *routeWorld) logged(r simulation.TxnGroupResult, want string) {
	x.t.Helper()
	x.wants("log", fmt.Sprintf("%q", r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs), fmt.Sprintf("%q", []string{want}))
}

func routeLife(x *routeWorld) {
	x.begin()
	for _, way := range x.three(1_000_000) {
		x.must("setup.level", x.sends(tinyOwner, x.addrs[tinyBob], 100_000_000))
		want := x.quotes(way, 10_000)
		r := x.good(x.goes(way, tinyBob, ammIn, 10_000, want)...)
		in, out := string(word(uint64(way.tokens[0]))), string(word(uint64(way.tokens[2])))
		x.logged(r, "\x81\x62\xda\x9e"+in+out+string(word(10_000))+string(word(want)))
		x.bad(x.goes(way, tinyBob, ammIn, 10_000, x.quotes(way, 10_000)+1)...)

		need, had := x.prices(way, 5000), x.held(x.addrs[tinyBob], way.tokens[2])
		x.bad(x.goes(way, tinyBob, ammOut, need-1, 5000)...)
		r = x.good(x.goes(way, tinyBob, ammOut, need, 5000)...)
		x.logged(r, "\x81\x62\xda\x9e"+in+out+string(word(need))+string(word(5000)))
		if out := way.tokens[2]; out != 0 {
			x.wants("output", x.held(x.addrs[tinyBob], out)-had, 5000)
		}
		need = x.prices(way, 5000)
		r = x.good(x.goes(way, tinyBob, ammOut, need+7, 5000)...) // seven come back
		x.logged(r, "\x81\x62\xda\x9e"+in+out+string(word(need))+string(word(5000)))
		for _, token := range x.tokens {
			x.wants("rest", x.held(x.id.Address(), token), 0)
		}
	}
}

func routeCreate(x *routeWorld) {
	x.stands()
	small := func(uints, slices uint64) {
		x.uints, x.slices = uints, slices
		x.runAt(0, "small", x.born())
	}
	small(0, 2)
	small(1, 0)
	small(1, 1)
	x.uints, x.slices = 1, 2
	x.runAt(0, "app", x.birth())
	for _, args := range [][]any{{routeSwap, ammIn, 1}, {"other"}, {routeOptIn}} {
		a := x.born()
		a.ApplicationArgs = raw(args...)
		x.runAt(0, "other", a)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
		a := x.born()
		a.OnCompletion = oc
		x.runAt(0, "action", a)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}

	// The money for the holdings.
	x.runAt(0, "create", x.born())
	x.bad(x.joins(tinyBob, x.tokens[0]))
	for _, amount := range []uint64{100_000, 99_999, 1} {
		x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), amount))
		x.send(x.joins(tinyBob, x.tokens[0]))
	}
	x.good(x.joins(tinyBob, x.tokens[0])) // has it already
	x.bad(x.joins(tinyBob, x.tokens[0], x.tokens[1]))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 200_000))
	x.good(x.joins(tinyBob, 0, x.tokens[0], x.tokens[1], 0, x.tokens[1], x.tokens[2]))
	x.good(x.joins(tinyBob))
	x.bad(x.joins(tinyBob, 1_000_000)) // no such asset
}

func routeForms(x *routeWorld) {
	x.begin()
	ways := x.three(1_000_000)
	single := []func() []tx.Transaction{
		func() []tx.Transaction { return []tx.Transaction{x.joins(tinyBob, x.tokens[0], x.tokens[1])} },
		func() []tx.Transaction {
			return []tx.Transaction{x.named2(tinyOwner, routeManager, x.addrs[tinyOwner])}
		},
		func() []tx.Transaction {
			return []tx.Transaction{x.named2(tinyOwner, routeCollector, x.addrs[tinyManager])}
		},
		func() []tx.Transaction {
			x.must("setup.gift", x.transfer(tinyBob, x.id.Address(), x.tokens[0], 5), x.transfer(tinyBob, x.id.Address(), x.tokens[1], 5))
			return []tx.Transaction{x.extras(tinyBob, x.tokens[0], x.tokens[1])}
		},
	}
	for _, way := range []path{ways[0], ways[2], ways[4]} {
		single = append(single,
			func() []tx.Transaction { return x.goes(way, tinyBob, ammIn, 10_000, 1) },
			func() []tx.Transaction { return x.goes(way, tinyBob, ammOut, 20_000, 2000) })
	}
	for _, call := range single {
		x.good(call()...)
		x.mangle(call)
		x.lacks(call)
	}
	for _, way := range ways {
		for _, mode := range []string{ammIn, ammOut} {
			change := func(how func(a *tx.Transaction)) {
				group := x.goes(way, tinyBob, mode, 20_000, 2000)
				how(&group[0])
				x.send(group...)
			}
			change(func(a *tx.Transaction) { a.Sender = x.addrs[tinyCarol] })
			change(func(a *tx.Transaction) {
				if a.Type == protocol.PaymentTx {
					a.Receiver = way.one.address
				} else {
					a.AssetReceiver = way.one.address
				}
			})
			change(func(a *tx.Transaction) {
				if a.Type == protocol.PaymentTx {
					a.Amount.Raw = 0
				} else {
					a.AssetAmount = 0
				}
			})
			change(func(a *tx.Transaction) { *a = x.sends(tinyBob, x.id.Address(), 20_000) })
			for _, token := range x.tokens {
				change(func(a *tx.Transaction) { *a = x.transfer(tinyBob, x.id.Address(), token, 20_000) })
			}
			change(func(a *tx.Transaction) { *a = x.joins(tinyBob) })
			group := x.goes(way, tinyBob, mode, 20_000, 2000)
			x.bad(group[1])
			x.bad(group[1], group[0])
			x.bad(append(group, group[1])...) // an input counts once, and the router has nothing else
			// Other pools and assets than those of the way.
			for _, other := range ways {
				group = x.goes(way, tinyBob, mode, 20_000, 2000)
				group[1].Accounts = []basics.Address{other.one.address, other.two.address}
				x.send(group...)
				group = x.goes(way, tinyBob, mode, 20_000, 2000)
				group[1].ForeignAssets = other.tokens[:]
				x.send(group...)
			}
			group = x.goes(way, tinyBob, mode, 20_000, 2000)
			group[1].Accounts = []basics.Address{x.addrs[tinyBob], x.addrs[tinyCarol]}
			x.bad(group...)
			for n := range 3 {
				group = x.goes(way, tinyBob, mode, 20_000, 2000)
				group[1].ForeignAssets = group[1].ForeignAssets[:n]
				x.bad(group...)
				group = x.goes(way, tinyBob, mode, 20_000, 2000)
				group[1].Accounts = group[1].Accounts[:n/2]
				x.bad(group...)
			}
			group = x.goes(way, tinyBob, mode, 20_000, 2000)
			group[1].ForeignApps = []basics.AppIndex{x.id}
			x.bad(group...)
			group = x.goes(way, tinyBob, mode, 20_000, 2000)
			group[1].ForeignApps = []basics.AppIndex{x.id, x.amm}
			x.bad(group...)
		}
	}
	for _, args := range [][]any{nil, {""}, {"Swap"}, {"other", 1}} {
		x.bad(x.ask(tinyBob, args...))
	}
}

func routeRoles(x *routeWorld) {
	x.begin()
	calls := func() {
		for from := tinyOwner; from <= tinyStranger; from++ {
			x.send(x.named2(from, routeCollector, x.addrs[tinyCarol]))
			if string(x.addrs[from][:]) != x.state()["manager"].Bytes {
				x.bad(x.named2(from, routeManager, x.addrs[from]))
			}
			for _, token := range []basics.AssetIndex{0, x.tokens[0], x.tokens[1]} {
				x.must("setup.gift", x.sends(tinyBob, x.id.Address(), 3), x.transfer(tinyBob, x.id.Address(), x.tokens[0], 5))
				x.send(x.extras(from, token))
			}
		}
	}
	calls()
	x.good(x.named2(tinyOwner, routeManager, x.addrs[tinyAlice]))
	calls()
	x.good(x.extras(tinyBob))
	x.must("setup.gift", x.sends(tinyBob, x.id.Address(), 3), x.transfer(tinyBob, x.id.Address(), x.tokens[0], 5), x.transfer(tinyBob, x.id.Address(), x.tokens[2], 8))
	had := x.held(x.addrs[tinyCarol], x.tokens[2])
	x.good(x.extras(tinyBob, x.tokens[0], 0, x.tokens[1], x.tokens[2], x.tokens[0]))
	x.wants("gift", x.held(x.addrs[tinyCarol], x.tokens[2])-had, 8)
	x.must("setup.gift", x.sends(tinyBob, x.id.Address(), 3), x.transfer(tinyBob, x.id.Address(), x.tokens[0], 5))
	had = x.held(x.addrs[tinyCarol], x.tokens[1])
	x.must("setup.gift", x.transfer(tinyBob, x.id.Address(), x.tokens[1], 1))
	x.good(x.extras(tinyBob, x.tokens[1]))
	x.wants("unit", x.held(x.addrs[tinyCarol], x.tokens[1])-had, 1)
	x.bad(x.sends(tinyBob, x.addrs[tinyBob], 0), x.extras(tinyBob, 0)) // only at the start of a group
	x.good(x.named2(tinyAlice, routeCollector, x.addrs[tinyStranger]))
	x.bad(x.extras(tinyBob, x.tokens[0])) // the collector does not hold it
	x.good(x.extras(tinyBob, 0))

	// A router whose deposit is not covered.
	x.earlier, x.id = append(x.earlier, x.id), 0
	x.runAt(0, "create", x.born())
	x.bad(x.extras(tinyBob, 0))
}

func routeLimits(x *routeWorld) {
	x.begin()
	ways := x.three(1_000_000)
	for i, way := range ways {
		for _, amount := range []uint64{0, 1, 2, 100, 333, 334, 335, 700, 1000, 500_000, 90_000_000} {
			if way.tokens[0] == 0 || i < 2 {
				amount = min(amount, 5_000_000)
			}
			x.send(x.goes(way, tinyBob, ammIn, amount, 0)...)
			x.jump(3)
		}
		all, middle := x.reserves(way.two)[side(way.two, way.tokens[2])], x.reserves(way.two)[side(way.two, way.tokens[1])]
		for _, amount := range []uint64{0, 1, 10, 1000, all / 3, all - middle/1000, all - 1, all, all + 1, math.MaxUint64} {
			x.send(x.goes(way, tinyBob, ammOut, 3_000_000, amount)...)
		}
		for _, mode := range []string{"", "Fixed-input", ammFlexible} {
			x.bad(x.goes(way, tinyBob, mode, 1000, 1)...)
		}
	}
}

// routeHoldings has a router or a user that cannot hold one of the assets.
func routeHoldings(x *routeWorld) {
	x.begin()
	ways := x.three(1_000_000)
	copper := x.opens(x.tokens[2], 0, 1_000_000, 1_000_000)
	silver := x.opens(x.tokens[2], x.tokens[1], 1_000_000, 1_000_000)
	for _, way := range []path{x.path(copper, ways[0].two, x.tokens[2], 0, x.tokens[1]), x.path(silver, ways[0].two, x.tokens[2], x.tokens[1], 0), x.path(ways[0].two, copper, x.tokens[1], 0, x.tokens[2])} {
		x.good(x.goes(way, tinyBob, ammIn, 10_000, 1)...)
	}
	x.earlier, x.id = append(x.earlier, x.id), 0
	x.runAt(0, "create", x.born())
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
	way := x.path(copper, ways[0].two, 0, x.tokens[2], x.tokens[1])
	way.two = silver
	x.bad(x.goes(way, tinyBob, ammIn, 10_000, 1)...)
	x.good(x.joins(tinyBob, x.tokens[2]))
	x.bad(x.goes(way, tinyBob, ammIn, 10_000, 1)...)
	x.good(x.joins(tinyBob, x.tokens[1]))
	x.good(x.goes(way, tinyBob, ammIn, 10_000, 1)...)
	x.bad(x.goes(way, tinyStranger, ammIn, 10_000, 1)...)
	for _, who := range []basics.Address{x.id.Address(), silver.address, x.addrs[tinyBob]} {
		for _, token := range x.tokens[1:] {
			x.must("setup.freeze", x.frozen(who, token, true))
			x.send(x.goes(way, tinyBob, ammIn, 10_000, 1)...)
			x.send(x.goes(way, tinyBob, ammOut, 20_000, 2000)...)
			x.must("setup.thaw", x.frozen(who, token, false))
		}
	}
	// Without any Algo to spare, there is a rest that cannot be counted.
	x.good(append(x.goes(way, tinyBob, ammIn, 10_000, 1), x.goes(way, tinyBob, ammOut, 20_000, 2000)...)...)
}

// routeAnswers gives the router pools and swaps that Tinyman does not have.
func routeAnswers(x *routeWorld) {
	x.stands()
	x.enters()
	gold, silver, copper := x.tokens[0], x.tokens[1], x.tokens[2]
	for _, token := range x.tokens {
		holds := x.to(x.amm, tinyOwner, "hold")
		holds.ForeignAssets, holds.Fee.Raw = []basics.AssetIndex{token}, 2000
		x.must("setup.hold", holds, x.transfer(tinyBob, x.amm.Address(), token, 1<<60))
	}
	pools := []int{tinyCarol, tinyManager}
	way := path{&ammPool{address: x.addrs[pools[0]]}, &ammPool{address: x.addrs[pools[1]]}, [3]basics.AssetIndex{gold, silver, copper}}
	type state struct {
		in, out, share uint64
	}
	pays := func(kind string, token basics.AssetIndex, amount uint64) {
		x.must("setup.pays", x.to(x.amm, tinyOwner, "global", kind+string(word(uint64(token))), amount))
	}
	sets := func(i int, key string, v uint64) {
		x.must("setup.pool", x.to(x.amm, pools[i], "local", key, v))
	}
	pool := func(i int, s state) {
		sets(i, "asset_1_id", uint64(way.tokens[i+1]))
		sets(i, "asset_2_id", uint64(way.tokens[i]))
		sets(i, "asset_1_reserves", s.out)
		sets(i, "asset_2_reserves", s.in)
		sets(i, "total_fee_share", s.share)
	}
	goes := func(mode string, amount, least uint64) bool {
		group := x.goes(way, tinyBob, mode, amount, least)
		group[1].Fee.Raw = 12_000
		return x.send(group...).FailureMessage == ""
	}
	for i := range pools {
		x.bad(x.goes(way, tinyBob, ammOut, 1000, 1)...)
		a := x.to(x.amm, pools[i], "local", "lock", 0)
		a.OnCompletion = tx.OptInOC
		x.must("setup.pool", a)
		x.bad(x.goes(way, tinyBob, ammOut, 1000, 1)...) // no assets yet
		sets(i, "asset_2_id", uint64(way.tokens[i]))
		sets(i, "asset_1_id", uint64(way.tokens[i+1]))
		x.bad(x.goes(way, tinyBob, ammOut, 1000, 1)...)
	}
	for i := range pools { // everything but the fee
		sets(i, "asset_1_reserves", 1_000_000)
		sets(i, "asset_2_reserves", 1_000_000)
		x.bad(x.goes(way, tinyBob, ammOut, 1000, 1)...)
	}
	sets(1, "total_fee_share", 30)
	x.bad(x.goes(way, tinyBob, ammOut, 1000, 1)...)

	// The amounts of an input.
	for _, paid := range [][2]uint64{{0, 0}, {0, 10}, {5, 0}, {5, 10}} {
		pays("o", silver, paid[0])
		pays("o", copper, paid[1])
		for _, least := range []uint64{0, 1, 10, 11} {
			if ok := goes(ammIn, 1000, least); ok != (paid[0] > 0 && paid[1] >= least) {
				x.t.Fatal(x.arm, "paid", paid, "least", least, ok)
			}
		}
	}
	pays("c", gold, 3) // change does not matter here
	goes(ammIn, 1000, 1)
	pays("c", gold, 0)

	// The amounts for an output.
	needs := func(s state, amount uint64) uint64 {
		return (mulDiv(s.in, s.out, s.out-amount) + 1 - s.in) * 10_000 / (10_000 - s.share)
	}
	for _, s := range [][2]state{
		{{1_000_000, 1_000_000, 30}, {1_000_000, 4_000_000, 30}},
		{{1_000_000, 1_000_000, 0}, {1000, 4_000_000_000, 9999}},
		{{1 << 40, 1 << 50, 100}, {1 << 45, 1 << 33, 1}},
	} {
		pool(0, s[0])
		pool(1, s[1])
		const wanted = 777
		between := needs(s[1], wanted)
		need := needs(s[0], between)
		for _, c := range []struct {
			ok                                   bool
			amount, silver, copper, back1, back2 uint64
		}{
			{true, need, between, wanted, 0, 0},
			{true, need + 5, between, wanted, 0, 0},
			{false, need - 1, between, wanted, 0, 0},
			{false, need, between - 1, wanted, 0, 0},
			{false, need, between + 1, wanted, 0, 0},
			{false, need, between, wanted - 1, 0, 0},
			{false, need, between, wanted + 1, 0, 0},
			{false, need, between, wanted, 1, 0},
			{false, need, between, wanted, 0, 1},
		} {
			pays("o", silver, c.silver)
			pays("o", copper, c.copper)
			pays("c", gold, c.back1)
			pays("c", silver, c.back2)
			if goes(ammOut, c.amount, wanted) != c.ok {
				x.t.Fatal(x.arm, "case", c)
			}
		}
		pays("c", silver, 0)
	}
	// Numbers at the limits of the calculation.
	normal := state{1_000_000, 1_000_000, 30}
	for i := range pools {
		for _, s := range []state{
			{1_000_000, 1_000_000, 10_000}, {1_000_000, 1_000_000, 10_001}, {1_000_000, 1_000_000, math.MaxUint64}, {0, 1_000_000, 30}, {1_000_000, 0, 30}, {1_000_000, 777, 30}, {1_000_000, 778, 30},
			{math.MaxUint64, 1_000_000, 30}, {math.MaxUint64, math.MaxUint64, 30}, {1 << 62, 1 << 40, 30}, {1 << 62, 800, 30}, {1_000_000, 1_000_000, 9999},
		} {
			pool(i, s)
			pool(1-i, normal)
			goes(ammOut, 1_000_000, 777)
			goes(ammOut, 1_000_000, 0)
			goes(ammOut, 1_000_000, math.MaxUint64)
		}
	}
}

func routeRandom(x *routeWorld, seed uint64) map[string]int {
	rng := rand.New(rand.NewPCG(seed, 313))
	x.begin()
	ways := x.three(100_000 + rng.Uint64N(5_000_000))
	x.good(x.named2(tinyOwner, routeCollector, x.addrs[tinyManager]))
	passed := map[string]int{}
	send := func(name string, group ...tx.Transaction) {
		if r := x.send(group...); r.FailureMessage == "" {
			passed[name]++
		}
	}
	for range 200 {
		way, who := ways[rng.IntN(len(ways))], tinyAlice+rng.IntN(3)
		switch rng.IntN(8) {
		case 0, 1, 2:
			amount := 10 + rng.Uint64N(1<<(5+rng.IntN(16)))
			send(ammIn, x.goes(way, who, ammIn, amount, rng.Uint64N(amount))...)
		case 3, 4, 5:
			want := 1 + rng.Uint64N(x.reserves(way.two)[side(way.two, way.tokens[2])]/uint64(3+rng.IntN(50)))
			need := x.reserves(way.one)[side(way.one, way.tokens[0])]
			if rng.IntN(5) > 0 {
				if middle := x.price(way.two, side(way.two, way.tokens[1]), want); middle < x.reserves(way.one)[side(way.one, way.tokens[1])] {
					need = x.prices(way, want) + rng.Uint64N(4) - 1
				}
			}
			send(ammOut, x.goes(way, who, ammOut, min(need, 50_000_000), want)...)
		case 6:
			token := way.tokens[rng.IntN(3)]
			send(routeExtra, x.extras(tinyBob, token, x.tokens[rng.IntN(3)]))
			gift := x.transfer(who, x.id.Address(), token, rng.Uint64N(100))
			if token == 0 {
				gift = x.sends(who, x.id.Address(), rng.Uint64N(100))
			}
			x.must("setup.gift", gift)
		case 7:
			x.jump(rng.Uint64N(tinyWeek))
			send(routeOptIn, x.joins(who, way.tokens[:]...))
		}
	}
	for _, name := range []string{ammIn, ammOut, routeExtra, routeOptIn} {
		if passed[name] == 0 {
			x.t.Error("never passed:", name)
		}
	}
	return passed
}

// TestM1TinymanRoutes runs the ports of the router and of the exchange together.
func TestM1TinymanRoutes(t *testing.T) {
	clear := audit(t, tinyClear7)
	exchanges := []pair{{audit(t, tinyAMM), clear}, built(t, "tinymanamm").pair}
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			sameTogether(t, [2]pair{{audit(t, tinyRouter), clear}, built(t, "tinymanrouter").pair}, func(w *world, arm int) map[string]int {
				return routeRandom(newRoutes(w, exchanges[arm]), seed)
			}, ammIn, ammOut, routeExtra, routeOptIn)
		})
	}
}

// TestM1TinymanSharing has the groups for which these ports are no replacement.
// A program of AVM 7 can only use what its own call names. From AVM 9 on it can
// also use what the other transactions of the group name.
func TestM1TinymanSharing(t *testing.T) {
	clear := audit(t, tinyClear7)
	exchange := pair{audit(t, tinyAMM), clear}
	outcomes := func(original pair, port string, run func(w *world) simulation.TxnGroupResult) {
		t.Helper()
		for i, code := range []pair{original, built(t, port).pair} {
			w := openFrom(t, []string{"R2", "TealGo"}[i], code, tinyStart)
			r := run(w)
			w.l.Close()
			if passed := r.FailureMessage == ""; passed != (i == 1) || i == 0 && !strings.Contains(r.FailureMessage, "unavailable A") {
				t.Errorf("%s with %s: %q", port, w.arm, r.FailureMessage)
			}
		}
	}
	// The change of a swap comes in an asset that only the transfer names.
	outcomes(exchange, "tinymanamm", func(w *world) simulation.TxnGroupResult {
		x := newAMM(w)
		x.begin()
		p := x.opens(x.tokens[1], x.tokens[0], 1_000_000, 1_000_000)
		group := x.swaps(p, tinyBob, 0, ammOut, 50_000, 10_000)
		group[1].ForeignAssets = p.tokens[1:]
		return x.send(group...)
	})
	// The collector is named by its own transaction alone.
	outcomes(pair{audit(t, tinyRouter), clear}, "tinymanrouter", func(w *world) simulation.TxnGroupResult {
		x := newRoutes(w, exchange)
		x.begin()
		x.must("setup.gift", x.transfer(tinyBob, x.id.Address(), x.tokens[0], 5))
		x.good(x.named2(tinyOwner, routeCollector, x.addrs[tinyCarol]))
		claims := x.extras(tinyBob, x.tokens[0])
		claims.Accounts = nil
		return x.send(claims, x.transfer(tinyCarol, x.addrs[tinyCarol], x.tokens[0], 0))
	})
}
