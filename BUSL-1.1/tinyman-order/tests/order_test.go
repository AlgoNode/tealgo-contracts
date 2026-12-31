//go:build goavm_m0

// SPDX-License-Identifier: BUSL-1.1
// Derived from the Tinyman Order Protocol Contracts, (c) 2025 TM Distributed
// Development Ltd.
// Licensor: TM Distributed Development Ltd. License: Business Source License
// 1.1, see the file ../LICENSE. Non-production use only. On
// 2027-06-01 it changes to the GNU General Public License v2.0 or later.
// Source: contracts, github.com/tinymanorg/tinyman-order-protocol at
// 0963647486bb05b77f371decddf6397a823e74e7.

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	orderPut       = "put_trigger_order"
	orderCancel    = "cancel_trigger_order"
	orderStart     = "start_execute_trigger_order"
	orderEnd       = "end_execute_trigger_order"
	orderRepeat    = "put_recurring_order"
	orderStop      = "cancel_recurring_order"
	orderSwap      = "execute_recurring_order"
	orderCollect   = "collect"
	orderUpdate    = "update_application"
	orderPost      = "post_update"
	orderEntersAll = "asset_opt_in"

	orderFee = 20_000 // of each call. It pays for the inner transactions
)

// orderBegin has the state of a registry. It is updated to the original program
// when the application of the user has an entry.
const orderBegin = `txn ApplicationID
bz born
txn OnCompletion
bnz done
byte "e"
txna ApplicationArgs 0
concat
txna ApplicationArgs 1
box_put
done:
int 1
return
born:
byte "manager"
txn Sender
app_global_put
byte "vault_app_id"
txna ApplicationArgs 0
btoi
app_global_put
byte "router_app_id"
txna ApplicationArgs 1
btoi
app_global_put
byte "order_fee_rate"
int 15
app_global_put
byte "governor_order_fee_rate"
int 10
app_global_put
byte "governor_fee_rate_power_threshold"
int 2000000000
app_global_put
int 1`

// orderAround stands for the Vault, whose answer a test chooses, and for the
// router, which pays any amount for what it gets. It can also take some of the
// asset back, if the asset allows that, and pass five arguments on.
const orderAround = `txn ApplicationID
bz done
txn OnCompletion
bnz done
txna ApplicationArgs 0
pushbytess "get_tiny_power_of" "swap" "bytes" "number" "join" "call"
uncover 6
match power swap bytes number join call
done:
int 1
return
bytes:
txna ApplicationArgs 1
txna ApplicationArgs 2
app_global_put
b done
number:
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_global_put
b done
call:
itxn_begin
int appl
itxn_field TypeEnum
txna ApplicationArgs 1
btoi
itxn_field ApplicationID
txna ApplicationArgs 2
itxn_field ApplicationArgs
txna ApplicationArgs 3
itxn_field ApplicationArgs
txna ApplicationArgs 4
itxn_field ApplicationArgs
txna ApplicationArgs 5
itxn_field ApplicationArgs
txna ApplicationArgs 6
itxn_field ApplicationArgs
itxn_submit
b done
join:
itxn_begin
int axfer
itxn_field TypeEnum
txna ApplicationArgs 1
btoi
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
itxn_submit
b done
power:
txna ApplicationArgs 1
len
int 32
==
assert
byte "answer"
app_global_get
dup
len
bz quiet
log
b done
quiet:
pop
b done
swap:
global GroupSize
int 2
==
assert
gtxn 0 Amount
gtxn 0 AssetAmount
+
txna ApplicationArgs 1
btoi
==
assert
byte "out"
app_global_get
bz taken
itxn_begin
txna ApplicationArgs 3
txna ApplicationArgs 5
btoi
int 8
*
extract_uint64
dup
bz algo
itxn_field XferAsset
int axfer
itxn_field TypeEnum
byte "out"
app_global_get
itxn_field AssetAmount
txn Sender
itxn_field AssetReceiver
b submit
algo:
pop
int pay
itxn_field TypeEnum
byte "out"
app_global_get
itxn_field Amount
txn Sender
itxn_field Receiver
submit:
itxn_submit
taken:
byte "take"
app_global_get
bz done
itxn_begin
int axfer
itxn_field TypeEnum
txna ApplicationArgs 3
txna ApplicationArgs 5
btoi
int 8
*
extract_uint64
itxn_field XferAsset
byte "take"
app_global_get
itxn_field AssetAmount
txn Sender
itxn_field AssetSender
global CurrentApplicationAddress
itxn_field AssetReceiver
itxn_submit
b done`

// tradeWorld is an order application of the first account.
type tradeWorld struct {
	*orderWorld
	vault, router basics.AppIndex
	far           basics.AssetIndex // the user has no holding of it at first
}

func newTrades(w *world) *tradeWorld {
	x := &tradeWorld{orderWorld: newOrders(w)}
	around := pair{teal(w.t, 10, orderAround), teal(w.t, 10, "int 1")}
	w.id = 1
	x.vault, x.router = x.deploy(around, 8, 8, 0), x.deploy(around, 8, 8, 0)
	x.power(0)
	x.pays(1_000_000)
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw = x.addrs[tinyBob], 1000
	issue.AssetParams = basics.AssetParams{Total: math.MaxUint64, Clawback: x.router.Address()}
	x.far = x.must("setup.asset", issue).Txns[0].Txn.ApplyData.ConfigAsset
	for _, token := range []basics.AssetIndex{x.one, x.two, x.far} {
		join := x.to(x.router, tinyOwner, "join", token)
		join.Fee.Raw, join.ForeignAssets = 2000, []basics.AssetIndex{token}
		x.must("setup.join", join, x.transfer(tinyBob, x.router.Address(), token, 1<<45))
	}
	x.locals = 8
	x.registry = x.deploy(pair{teal(w.t, 10, orderBegin), teal(w.t, 10, "int 1")}, 16, 16, 3, x.vault, x.router)
	x.locals = 0
	w.id = 0
	return x
}

func (x *tradeWorld) power(n uint64) {
	x.must("setup.power", x.to(x.vault, tinyOwner, "bytes", "answer", "\x15\x1f\x7c\x75"+string(word(n))))
}

// pays chooses what the router gives for the next swap.
func (x *tradeWorld) pays(n uint64) {
	x.must("setup.pays", x.to(x.router, tinyOwner, "number", "out", n))
}

func (x *tradeWorld) takes(n uint64) {
	x.must("setup.takes", x.to(x.router, tinyOwner, "number", "take", n))
}

// born is a creation with a registry.
func (x *tradeWorld) born(registry any, foreign ...basics.AppIndex) tx.Transaction {
	a := x.birth("create_application", registry)
	a.ForeignApps = foreign
	return a
}

// opens creates the application, enters it into the registry and joins the
// assets.
func (x *tradeWorld) opens() {
	x.t.Helper()
	if r := x.runAt(0, "create", x.born(x.registry, x.registry)); r.FailureMessage != "" {
		x.t.Fatal(x.arm, r.FailureMessage)
	}
	x.entered()
	x.good(x.joins(x.one, x.two, x.far))
}

func (x *tradeWorld) entered() {
	x.t.Helper()
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 100_000_000))
	entry := x.to(x.registry, tinyOwner, x.addrs[tinyOwner], x.id)
	entry.Boxes = []tx.BoxRef{{Name: []byte(x.entry(tinyOwner))}}
	next := x.to(x.registry, tinyOwner)
	next.OnCompletion = tx.UpdateApplicationOC
	next.ApprovalProgram, next.ClearStateProgram = audit(x.t, tinyRegistry), audit(x.t, tinyClear10)
	x.must("setup.entry", entry, next)
	x.others = append(x.others, appBox{x.registry, x.entry(tinyOwner)})
}

// order is a call of the application with what it can use.
func (x *tradeWorld) order(from int, method string, args ...any) tx.Transaction {
	a := x.ask(from, append([]any{method}, args...)...)
	a.Fee.Raw = orderFee
	return a
}

func (x *tradeWorld) uses(a tx.Transaction, box string, tokens ...basics.AssetIndex) tx.Transaction {
	a.ForeignApps = []basics.AppIndex{x.registry}
	switch string(a.ApplicationArgs[0]) {
	case orderPut, orderRepeat:
		a.ForeignApps = append(a.ForeignApps, x.vault)
	case orderSwap:
		a.ForeignApps = append(a.ForeignApps, x.router)
	}
	for _, token := range tokens {
		if token != 0 {
			a.ForeignAssets = append(a.ForeignAssets, token)
		}
	}
	if a.Sender != x.addrs[tinyOwner] {
		a.Accounts = []basics.Address{x.addrs[tinyOwner]}
	}
	a.Boxes = []tx.BoxRef{{Name: []byte(box)}, {Index: 1, Name: []byte(x.entry(tinyOwner))}}
	x.known(box)
	return a
}

func (x *tradeWorld) known(box string) {
	for _, b := range x.boxes {
		if b == box {
			return
		}
	}
	x.boxes = append(x.boxes, box)
}

func (x *tradeWorld) joins(tokens ...basics.AssetIndex) tx.Transaction {
	list := make([]byte, 64)
	for i, token := range tokens {
		binary.BigEndian.PutUint64(list[8*i:], uint64(token))
	}
	a := x.order(tinyOwner, orderEntersAll, list)
	for _, token := range tokens {
		if token != 0 {
			a.ForeignAssets = append(a.ForeignAssets, token)
		}
	}
	return a
}

// moves is a payment or a transfer.
func (x *tradeWorld) moves(from int, to basics.Address, token basics.AssetIndex, n uint64) tx.Transaction {
	if token == 0 {
		return x.sends(from, to, n)
	}
	return x.transfer(from, to, token, n)
}

// next is the number of the next order.
func (x *tradeWorld) next() uint64 { return x.state()["order_count"].Uint }

func triggerBox(id uint64) string   { return "o" + string(word(id)) }
func recurringBox(id uint64) string { return "r" + string(word(id)) }

// row is a stored order, which can be gone.
func (x *tradeWorld) row(box string) []uint64 {
	b := x.box(box)
	var row []uint64
	for i := 0; i+8 <= len(b); i += 8 {
		row = append(row, binary.BigEndian.Uint64(b[i:]))
	}
	return row
}

func (x *tradeWorld) puts(token basics.AssetIndex, amount uint64, target basics.AssetIndex, least, partial, duration uint64) []tx.Transaction {
	a := x.order(tinyOwner, orderPut, token, amount, target, least, partial, duration)
	return []tx.Transaction{x.moves(tinyOwner, x.id.Address(), token, amount), x.uses(a, triggerBox(x.next()), token, target)}
}

func (x *tradeWorld) repeats(token basics.AssetIndex, amount uint64, target basics.AssetIndex, least, most, times, interval uint64) []tx.Transaction {
	a := x.order(tinyOwner, orderRepeat, token, amount, target, least, most, times, interval)
	return []tx.Transaction{x.moves(tinyOwner, x.id.Address(), token, amount*times), x.uses(a, recurringBox(x.next()), token, target)}
}

// about is a call for an order that exists.
func (x *tradeWorld) about(from int, method, box string, args ...any) tx.Transaction {
	id := binary.BigEndian.Uint64([]byte(box)[1:])
	row := x.row(box)
	a := x.order(from, method, append([]any{id}, args...)...)
	if row == nil {
		return x.uses(a, box)
	}
	return x.uses(a, box, basics.AssetIndex(row[0]), basics.AssetIndex(row[2]))
}

// fills takes a part of a trigger order and pays for it.
func (x *tradeWorld) fills(by int, id, fill, paid uint64) []tx.Transaction {
	box := triggerBox(id)
	var target basics.AssetIndex
	if row := x.row(box); row != nil {
		target = basics.AssetIndex(row[2])
	}
	return []tx.Transaction{x.about(by, orderStart, box, fill, 2), x.moves(by, x.id.Address(), target, paid), x.about(by, orderEnd, box, fill, 2)}
}

// swaps lets the first account that the registry endorses, or another one, swap
// for a recurring order.
func (x *tradeWorld) swaps(by int, id uint64, route ...basics.AssetIndex) tx.Transaction {
	box := recurringBox(id)
	if len(route) == 0 {
		if row := x.row(box); row != nil {
			route = []basics.AssetIndex{basics.AssetIndex(row[0]), basics.AssetIndex(row[2])}
		} else {
			route = make([]basics.AssetIndex, 2)
		}
	}
	list := make([]byte, 64)
	for i, token := range route {
		binary.BigEndian.PutUint64(list[8*i:], uint64(token))
	}
	return x.about(by, orderSwap, box, list, make([]byte, 256), len(route)-1)
}

func (x *tradeWorld) endorses(who int) {
	x.t.Helper()
	enter := x.book(who, bookOptIn)
	enter.OnCompletion = tx.OptInOC
	a := x.book(tinyOwner, bookEndorse, x.addrs[who])
	a.Accounts = []basics.Address{x.addrs[who]}
	x.must("setup.endorse", enter, a)
}

func (x *tradeWorld) rate(method string, n uint64) {
	x.must("setup.rate", x.book(tinyOwner, method, n))
}

// settles lets the registry receive fees in all assets.
func (x *tradeWorld) settles() {
	for _, token := range []basics.AssetIndex{x.one, x.two, x.far} {
		x.must("setup.registry", x.moves(tinyAlice, x.registry.Address(), 0, 100_000), x.asks(bookAsset, token))
	}
}

func (x *tradeWorld) held(who basics.Address, token basics.AssetIndex) uint64 {
	if token == 0 {
		return x.account(who).MicroAlgos.Raw
	}
	return x.account(who).Assets[token].Amount
}

func (x *tradeWorld) wants(what string, got, want any) {
	x.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		x.t.Fatalf("%s: group %d: %s is %v, want %v", x.arm, len(x.records), what, got, want)
	}
}

func TestM1TinymanOrder(t *testing.T) {
	p := newPilotIn(t, orderTable, "tinymanorder", "tinymanorder", pair{audit(t, tinyOrder), audit(t, tinyClear10)})
	run := func(name string, body func(x *tradeWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newTrades(w)) }, tinyStart)
	}
	p.parallel(func() {
		run("trigger", orderTrigger)
		run("recurring", orderRecurring)
		run("create", orderCreate)
		run("forms", orderForms)
		run("roles", orderRoles)
		run("puts", orderPuts)
		run("fills", orderFills)
		run("swaps", orderSwaps)
		run("rates", orderRates)
		run("update", orderUpdates)
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x *tradeWorld) { x.opens(); orderRandom(x, seed) })
		}
	})
	p.done(4572) // an err behind a switch
}

// orderTrigger is the life of trigger orders with the amounts worked out by
// hand.
func orderTrigger(x *tradeWorld) {
	x.opens()
	user, own, registry := x.addrs[tinyOwner], x.id.Address(), x.registry.Address()
	x.must("setup.registry", x.sends(tinyOwner, registry, 1_000_000))
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.two))

	// 1,000 of one asset for at least 2,000,000 of the other, in parts.
	x.good(x.puts(x.one, 1000, x.two, 2_000_000, 1, 0)...)
	x.wants("order", x.row(triggerBox(0)), []uint64{uint64(x.one), 1000, uint64(x.two), 2_000_000, 0, 0, 1, 15, x.now() - 25, math.MaxUint64})
	x.bad(x.fills(tinyBob, 0, 400, 799_999)...)
	had := x.held(x.addrs[tinyBob], x.one)
	x.good(x.fills(tinyBob, 0, 400, 800_000)...)
	x.wants("borrowed", x.held(x.addrs[tinyBob], x.one)-had, 400)
	x.wants("fee", x.held(registry, x.two), 1200) // 0.15 percent
	x.wants("collected", x.row(triggerBox(0))[4:6], []uint64{400, 798_800})
	x.bad(x.about(tinyOwner, orderCancel, triggerBox(0))) // must collect first
	had = x.held(user, x.two)
	x.good(x.about(tinyOwner, orderCollect, triggerBox(0), "o"))
	x.wants("paid", x.held(user, x.two)-had, 798_800)
	x.bad(x.about(tinyOwner, orderCollect, triggerBox(0), "o"))
	x.bad(x.fills(tinyBob, 0, 601, 2_000_000)...)
	x.good(x.fills(tinyCarol, 0, 100, 5_000_000)...) // more than the price
	x.good(x.about(tinyOwner, orderCollect, triggerBox(0), "o"))
	had = x.held(user, x.one)
	x.good(x.about(tinyOwner, orderCancel, triggerBox(0)))
	x.wants("returned", x.held(user, x.one)-had, 500)
	x.wants("order", x.row(triggerBox(0)), []uint64(nil))
	x.bad(x.about(tinyOwner, orderCancel, triggerBox(0)))
	x.bad(x.about(tinyOwner, orderCollect, triggerBox(0), "o"))
	x.bad(x.fills(tinyBob, 0, 1, 1_000_000)...)

	// All at once ends the order and pays the user.
	x.good(x.puts(x.one, 777, x.two, 1_000_000, 0, 1000)...)
	x.bad(x.fills(tinyBob, 1, 776, 1_000_000)...)
	x.bad(x.fills(tinyBob, 1, 777, 999_999)...)
	had = x.held(user, x.two)
	x.good(x.fills(tinyBob, 1, 777, 1_000_000)...)
	x.wants("paid", x.held(user, x.two)-had, 998_500)
	x.wants("order", x.row(triggerBox(1)), []uint64(nil))

	// The user has no holding of the target, so the order waits.
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.far))
	x.good(x.puts(0, 50_000, x.far, 1000, 0, 0)...)
	x.good(x.fills(tinyBob, 2, 50_000, 10_000)...)
	x.wants("collected", x.row(triggerBox(2))[4:6], []uint64{50_000, 9985})
	x.bad(x.about(tinyOwner, orderCollect, triggerBox(2), "o"))
	x.bad(x.fills(tinyBob, 2, 0, 0)...)       // nothing is left, and no fee
	x.good(x.fills(tinyBob, 2, 0, 10_000)...) // a gift
	x.must("setup.join", x.transfer(tinyOwner, user, x.far, 0))
	x.good(x.about(tinyOwner, orderCollect, triggerBox(2), "o"))
	x.wants("paid", x.held(user, x.far), 19_970)
	x.wants("order", x.row(triggerBox(2)), []uint64(nil))

	// Assets for Algo. The last moment is that of the end.
	x.good(x.puts(x.one, 10, 0, 1_000_000, 1, 500)...)
	end := x.row(triggerBox(3))[9]
	x.good(x.fills(tinyBob, 3, 3, 300_000)...)
	x.at(end + 1)
	x.bad(x.fills(tinyBob, 3, 3, 300_000)...)
	x.good(x.about(tinyOwner, orderCollect, triggerBox(3), "o"))
	x.good(x.about(tinyOwner, orderCancel, triggerBox(3)))
	x.good(x.puts(x.one, 10, 0, 1_000_000, 1, 500)...)
	x.at(x.row(triggerBox(4))[9])
	x.good(x.fills(tinyBob, 4, 10, 1_000_000)...)
	x.wants("left", x.held(own, x.one), 0)
	x.wants("orders", x.next(), 5)

	// The price of a part is rounded down twice, so one unit less is enough.
	x.good(x.puts(x.one, 7, x.two, 3_000_001, 1, 0)...)
	x.bad(x.fills(tinyBob, 5, 7, 2_999_999)...)
	x.good(x.fills(tinyBob, 5, 7, 3_000_000)...)
}

// orderRecurring is the life of recurring orders.
func orderRecurring(x *tradeWorld) {
	x.opens()
	registry := x.registry.Address()
	x.must("setup.registry", x.sends(tinyOwner, registry, 1_000_000))
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.two))
	x.power(2_000_000_001) // just enough for the lower fee
	x.good(x.repeats(x.one, 100, x.two, 900_000, 1_000_000, 3, 600)...)
	x.wants("order", x.row(recurringBox(0)), []uint64{uint64(x.one), 100, uint64(x.two), 0, 900_000, 1_000_000, 3, 600, 10, 0, x.now() - 25})
	x.bad(x.swaps(tinyCarol, 0)) // not endorsed
	x.endorses(tinyCarol)
	for _, out := range []uint64{899_999, 1_000_001, 0} {
		x.pays(out)
		x.bad(x.swaps(tinyCarol, 0))
	}
	x.pays(900_000)
	x.good(x.swaps(tinyCarol, 0))
	filled := x.now() - 25
	x.wants("order", x.row(recurringBox(0)), []uint64{uint64(x.one), 100, uint64(x.two), 899_100, 900_000, 1_000_000, 2, 600, 10, filled, x.row(recurringBox(0))[10]})
	x.bad(x.about(tinyOwner, orderStop, recurringBox(0))) // must collect first
	x.at(filled + 599)
	x.bad(x.swaps(tinyCarol, 0))
	x.pays(1_000_000)
	x.at(filled + 600)
	x.good(x.swaps(tinyCarol, 0))
	had := x.held(x.addrs[tinyOwner], x.two)
	x.good(x.about(tinyOwner, orderCollect, recurringBox(0), "r"))
	x.wants("paid", x.held(x.addrs[tinyOwner], x.two)-had, 899_100+999_000)
	x.bad(x.about(tinyOwner, orderCollect, recurringBox(0), "r"))
	had = x.held(x.addrs[tinyOwner], x.one)
	x.good(x.about(tinyOwner, orderStop, recurringBox(0)))
	x.wants("returned", x.held(x.addrs[tinyOwner], x.one)-had, 100)
	x.bad(x.about(tinyOwner, orderStop, recurringBox(0)))
	x.bad(x.about(tinyOwner, orderCollect, recurringBox(0), "r"))
	x.bad(x.swaps(tinyCarol, 0))

	// The last one ends the order, if the user can receive.
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.far))
	x.good(x.repeats(0, 5000, x.two, 0, 0, 1, 60)...)
	x.good(x.swaps(tinyCarol, 1))
	x.wants("order", x.row(recurringBox(1)), []uint64(nil))
	x.good(x.repeats(0, 5000, x.far, 0, 0, 2, 60)...)
	for range 2 {
		x.good(x.swaps(tinyCarol, 2))
		x.jump(100)
	}
	x.wants("left", x.row(recurringBox(2))[6], 0)
	x.bad(x.swaps(tinyCarol, 2))
	x.bad(x.about(tinyOwner, orderCollect, recurringBox(2), "r"))
	x.must("setup.join", x.transfer(tinyOwner, x.addrs[tinyOwner], x.far, 0))
	x.good(x.about(tinyOwner, orderCollect, recurringBox(2), "r"))
	x.wants("order", x.row(recurringBox(2)), []uint64(nil))
	x.good(x.repeats(x.two, 7, 0, 5, 1<<60, 2, 120)...)
	x.good(x.swaps(tinyCarol, 3))
}

func orderCreate(x *tradeWorld) {
	x.id = 1
	gone := x.to(x.deploy(x.standIn, 2, 2, 0, "", "", 5), tinyOwner, "any")
	gone.OnCompletion = tx.DeleteApplicationOC
	x.must("setup.gone", gone)
	x.id = 0
	x.uints, x.slices = 4, 2
	for n := range uint64(4) {
		x.uints = n
		x.runAt(0, "small", x.born(x.registry, x.registry))
	}
	for x.uints, x.slices = 4, 0; x.slices < 2; x.slices++ {
		x.runAt(0, "small", x.born(x.registry, x.registry))
	}
	x.wants("application", x.id, 0)
	x.runAt(0, "forms", x.birth())
	for _, args := range [][]any{{"other"}, {"create_application"}, {"create_application", ""}, {"create_application", make([]byte, 9)}} {
		x.runAt(0, "forms", x.birth(args...))
	}
	x.earlier, x.id = append(x.earlier, x.id), 0 // an empty number is zero, which is the application itself
	x.uints, x.slices = 16, 16
	// Registries that do not exist, that are gone and that have no values.
	for _, registry := range []basics.AppIndex{0, 1, 1 << 40, gone.ApplicationID, x.vault, x.registry} {
		for _, foreign := range [][]basics.AppIndex{nil, {registry}} {
			if registry == 0 && foreign != nil {
				continue
			}
			for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.born(registry, foreign...)
				a.OnCompletion = oc
				x.runAt(0, "registry", a)
				if x.id == 0 {
					continue
				}
				if oc != tx.DeleteApplicationOC {
					x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
					a = x.ask(tinyOwner, "create_application", registry)
					a.ForeignApps = foreign
					x.bad(a)
					x.bad(x.ask(tinyOwner))
					x.send(x.puts(0, 1000, x.one, 1000, 0, 0)...)
					x.send(x.joins(x.one))
					x.send(x.puts(0, 1000, x.one, 1000, 0, 0)...)
					x.send(x.repeats(0, 1000, x.one, 1000, 0, 1, 60)...)
					x.send(x.uses(x.order(tinyOwner, orderPost), triggerBox(0)))
				}
				x.earlier, x.id, x.boxes = append(x.earlier, x.id), 0, nil
			}
		}
	}
	// Any other method creates it as well, without the values.
	for _, args := range [][]any{{orderPost}, {orderUpdate, 6}, {orderEntersAll, make([]byte, 64)}, {orderCollect, 0, "x"}, {orderCollect, 0, "o"}} {
		for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.UpdateApplicationOC} {
			a := x.birth(args...)
			a.OnCompletion = oc
			x.runAt(0, "other", a)
			if x.id != 0 {
				x.t.Fatal(x.arm, args[0], "created")
			}
		}
	}
}

func orderForms(x *tradeWorld) {
	x.opens()
	x.settles()
	x.endorses(tinyOwner)
	x.endorses(tinyCarol)
	x.pays(1000)
	for _, calls := range []func() []tx.Transaction{
		func() []tx.Transaction { return x.puts(x.one, 100, x.two, 1000, 1, 0) },
		func() []tx.Transaction { return x.repeats(x.one, 100, x.two, 0, 0, 2, 60) },
		func() []tx.Transaction { return []tx.Transaction{x.joins(x.one, 0, x.two)} },
		func() []tx.Transaction { return []tx.Transaction{x.uses(x.order(tinyOwner, orderPost), triggerBox(0))} },
	} {
		x.mangle(calls)
		x.lacks(calls)
	}
	// These need an order each time, since each good call can end one.
	made := func(group []tx.Transaction) uint64 {
		id := x.next()
		x.must("setup.order", group...)
		return id
	}
	trigger := func() string { return triggerBox(made(x.puts(x.one, 100, x.two, 1000, 1, 0))) }
	recurring := func() string { return recurringBox(made(x.repeats(x.one, 100, x.two, 0, 0, 2, 60))) }
	number := func(box string) uint64 { return binary.BigEndian.Uint64([]byte(box)[1:]) }
	var box string
	for _, c := range []struct {
		box  func() string
		call func() []tx.Transaction
	}{
		{trigger, func() []tx.Transaction { return []tx.Transaction{x.about(tinyOwner, orderCancel, box)} }},
		{trigger, func() []tx.Transaction { return x.fills(tinyBob, number(box), 50, 1000) }},
		{trigger, func() []tx.Transaction { return x.fills(tinyBob, number(box), 50, 1000)[:1] }},
		{trigger, func() []tx.Transaction { return x.fills(tinyBob, number(box), 50, 1000)[2:] }},
		{trigger, func() []tx.Transaction {
			if row := x.row(box); row != nil && row[5] == 0 {
				x.must("setup.fill", x.fills(tinyBob, number(box), 10, 1000)...)
			}
			return []tx.Transaction{x.about(tinyOwner, orderCollect, box, "o")}
		}},
		{recurring, func() []tx.Transaction { return []tx.Transaction{x.about(tinyOwner, orderStop, box)} }},
		{recurring, func() []tx.Transaction { return []tx.Transaction{x.swaps(tinyCarol, number(box))} }},
		{recurring, func() []tx.Transaction {
			if row := x.row(box); row != nil && row[3] == 0 {
				x.must("setup.fill", x.swaps(tinyOwner, number(box)))
			}
			return []tx.Transaction{x.about(tinyOwner, orderCollect, box, "r")}
		}},
	} {
		fresh := func() []tx.Transaction {
			if row := x.row(box); box == "" || row == nil || box[0] == 'r' && row[6] < 2 || box[0] == 'o' && row[4] > 40 {
				box = c.box()
			}
			return c.call()
		}
		box = ""
		x.mangle(fresh)
		x.lacks(fresh)
		// The first call of the group can lack something as well.
		for _, change := range []func(a *tx.Transaction){
			func(a *tx.Transaction) { a.Boxes = nil },
			func(a *tx.Transaction) { a.Boxes = a.Boxes[:min(1, len(a.Boxes))] },
			func(a *tx.Transaction) { a.ForeignAssets = nil },
			func(a *tx.Transaction) { a.ForeignApps = nil; a.Boxes = nil },
			func(a *tx.Transaction) { a.ForeignApps = nil; a.Boxes = a.Boxes[:min(1, len(a.Boxes))] },
			func(a *tx.Transaction) { a.Accounts = nil },
			func(a *tx.Transaction) { a.Fee.Raw = 1000 },
		} {
			group := fresh()
			change(&group[0])
			x.send(group...)
			group = fresh()
			for i := range group {
				change(&group[i])
			}
			x.send(group...)
		}
	}
	// Any other kind of order is approved without effect.
	for _, kind := range []string{"x", "O", "\x00"} {
		x.good(x.about(tinyOwner, orderCollect, box, kind))
		x.good(x.about(tinyOwner, orderCollect, triggerBox(1<<40), kind))
		x.bad(x.about(tinyAlice, orderCollect, box, kind))
	}
}

func orderRoles(x *tradeWorld) {
	x.opens()
	x.pays(1000)
	for from := tinyStranger; from >= tinyOwner; from-- {
		x.must("setup.order", x.puts(x.one, 100, x.two, 1000, 1, 0)...)
		x.must("setup.order", x.repeats(x.one, 100, 0, 0, 0, 2, 60)...)
		id := x.next() - 2
		as := func(group ...tx.Transaction) {
			for i := range group {
				group[i].Sender = x.addrs[from]
			}
			x.send(group...)
		}
		as(x.puts(0, 100, x.two, 1000, 1, 0)...)
		as(x.repeats(0, 100, x.two, 0, 0, 2, 60)...)
		as(x.joins(x.two))
		as(x.order(from, orderPost))
		if from != tinyStranger {
			x.send(x.fills(from, id, 10, 1000)...)
		}
		as(x.about(from, orderCancel, triggerBox(id)))
		as(x.about(from, orderCollect, triggerBox(id), "o"))
		as(x.about(from, orderCancel, triggerBox(id)))
		as(x.swaps(from, id+1))
		as(x.about(from, orderCollect, recurringBox(id+1), "r"))
		as(x.about(from, orderStop, recurringBox(id+1)))
		a := x.order(from, orderUpdate, 6)
		a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
		as(a)
	}
	// Local state that is not from an endorsement.
	enter := x.book(tinyAlice, bookOptIn)
	enter.OnCompletion = tx.OptInOC
	x.must("setup.enter", enter)
	x.must("setup.order", x.repeats(x.one, 100, 0, 0, 0, 2, 60)...)
	x.bad(x.swaps(tinyAlice, x.next()-1))
}

// orderPuts tries what a new order refuses.
func orderPuts(x *tradeWorld) {
	x.opens()
	other := x.asset(1 << 40) // the application has not joined it
	for _, args := range [][6]uint64{
		{uint64(x.one), 0, uint64(x.two), 1, 0, 0},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 0},
		{uint64(x.one), 1, uint64(x.one), 1, 0, 0},
		{0, 1, 0, 1, 0, 0},
		{uint64(x.one), 1, uint64(other), 1, 0, 0},
		{uint64(x.one), 1, uint64(x.two), 1, 0, math.MaxUint64},
		{uint64(x.one), 1, uint64(x.two), 1, 0, math.MaxUint64 - x.now()},
		{uint64(x.one), 1, uint64(x.two), 1, 0, math.MaxUint64 - 2*x.now()},
		{uint64(x.one), 1, uint64(x.two), 1, 7, 1},
		{uint64(x.one), 1, uint64(x.two), math.MaxUint64, 1, 1},
		{0, 1, uint64(x.two), 1, 0, 0},
	} {
		x.send(x.puts(basics.AssetIndex(args[0]), args[1], basics.AssetIndex(args[2]), args[3], args[4], args[5])...)
	}
	for _, args := range [][7]uint64{
		{uint64(x.one), 0, uint64(x.two), 0, 0, 1, 60},
		{uint64(x.one), 1, uint64(x.one), 0, 0, 1, 60},
		{0, 1, 0, 0, 0, 1, 60},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 0, 60},
		{uint64(x.one), 1, uint64(x.one), 0, 0, 0, 0}, // two faults, the first counts
		{uint64(x.one), 1, uint64(x.two), 2, 1, 1, 59},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 1, 0},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 1, 59},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 1, 61},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 1, 90},
		{uint64(x.one), 1, uint64(x.two), 0, 0, 1, 120},
		{uint64(x.one), 1, uint64(x.two), 2, 1, 1, 60},
		{uint64(x.one), 1, uint64(x.two), 2, 2, 1, 60},
		{uint64(x.one), 1, uint64(x.two), math.MaxUint64, 0, 1, 60},
		{uint64(x.one), 1, uint64(other), 0, 0, 1, 60},
		{uint64(x.one), 1 << 32, uint64(x.two), 0, 0, 1 << 32, 60},
		{0, 3, uint64(x.two), 0, 0, 5, 60},
	} {
		x.send(x.repeats(basics.AssetIndex(args[0]), args[1], basics.AssetIndex(args[2]), args[3], args[4], args[5], args[6])...)
	}
	// The transfer before the call.
	for _, make := range []func(token basics.AssetIndex) []tx.Transaction{
		func(token basics.AssetIndex) []tx.Transaction { return x.puts(token, 100, x.two, 1000, 0, 0) },
		func(token basics.AssetIndex) []tx.Transaction { return x.repeats(token, 50, x.two, 0, 0, 2, 60) },
	} {
		for _, token := range []basics.AssetIndex{0, x.one} {
			for _, change := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { a.Amount.Raw, a.AssetAmount = min(a.Amount.Raw, 99), min(a.AssetAmount, 99) },
				func(a *tx.Transaction) {
					a.Amount.Raw, a.AssetAmount = min(a.Amount.Raw*2, 101), min(a.AssetAmount*2, 101)
				},
				func(a *tx.Transaction) { *a = x.moves(tinyOwner, x.addrs[tinyAlice], token, 100) },
				func(a *tx.Transaction) { *a = x.moves(tinyOwner, x.id.Address(), x.two, 100) },
				func(a *tx.Transaction) { *a = x.moves(tinyOwner, x.id.Address(), 0, 100) },
				func(a *tx.Transaction) { *a = x.to(x.vault, tinyOwner) },
				func(a *tx.Transaction) { a.Sender = x.addrs[tinyAlice] },
			} {
				group := make(token)
				change(&group[0])
				x.send(group...)
			}
			x.bad(make(token)[1])
		}
	}
	// Answers of the Vault.
	for _, answer := range []string{"\x15\x1f\x7c\x75" + string(word(1<<63)), "\x15\x1f\x7c\x75" + string(word(5)) + "more", string(bytes.Repeat([]byte{0}, 11)), "", string(word(1))} {
		x.must("setup.answer", x.to(x.vault, tinyOwner, "bytes", "answer", answer))
		x.send(x.puts(x.one, 100, x.two, 1000, 0, 0)...)
		x.send(x.repeats(x.one, 100, x.two, 0, 0, 2, 60)...)
	}
	// Assets to join.
	for _, tokens := range [][]basics.AssetIndex{{}, {other, x.one}, {other}, {0, 0, 0, 0, 0, 0, 0, 1 << 50}} {
		x.send(x.joins(tokens...))
	}
}

// orderFills tries what the two calls around an execution refuse.
func orderFills(x *tradeWorld) {
	x.opens()
	x.settles()
	// One order can be filled in parts, one only at once, and one is for Algo.
	ids := map[uint64]uint64{}
	fresh := func(kind uint64) uint64 {
		if id, ok := ids[kind]; ok && x.row(triggerBox(id)) != nil {
			return id
		}
		ids[kind] = x.next()
		x.must("setup.order", [][]tx.Transaction{
			x.puts(x.one, 1_000_000, x.two, 2_000_000_000, 1, 0),
			x.puts(x.one, 100, x.two, 200_000, 0, 0),
			x.puts(x.one, 1_000_000, 0, 2_000_000_000, 1, 0),
			x.puts(x.one, 1_000_000, x.two, 2_000_000_000, 1, 0),
		}[kind]...)
		return ids[kind]
	}
	changed := func(kind uint64, change func(g []tx.Transaction) []tx.Transaction) simulation.TxnGroupResult {
		return x.send(change(x.fills(tinyBob, fresh(kind), 100, 200_000))...)
	}
	for kind := range uint64(3) {
		for at := range 3 {
			for i, change := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { a.Sender = x.addrs[tinyAlice] },
				func(a *tx.Transaction) { *a = x.pay(tinyBob, 1) },
				func(a *tx.Transaction) { *a = x.moves(tinyBob, x.addrs[tinyAlice], x.two, 200_000) },
				func(a *tx.Transaction) { *a = x.moves(tinyBob, x.addrs[tinyAlice], 0, 200_000) },
				func(a *tx.Transaction) { *a = x.moves(tinyBob, x.id.Address(), x.one, 200_000) },
				func(a *tx.Transaction) { a.Amount.Raw, a.AssetAmount = a.Amount.Raw/2, a.AssetAmount/2 },
				func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC },
				func(a *tx.Transaction) { a.ApplicationID = x.vault },
				func(a *tx.Transaction) { a.ApplicationArgs = nil },
			} {
				if at == 1 && i > 5 {
					continue // the transfer between the two calls has no such fields
				}
				changed(kind, func(g []tx.Transaction) []tx.Transaction { change(&g[at]); return g })
			}
			for i := range 4 {
				for _, v := range [][]byte{word(0), word(1), word(2), word(3), word(99), []byte(orderStart), []byte(orderEnd), []byte("start")} {
					changed(kind, func(g []tx.Transaction) []tx.Transaction {
						if len(g[at].ApplicationArgs) > i {
							g[at].ApplicationArgs[i] = v
						}
						return g
					})
				}
				changed(kind, func(g []tx.Transaction) []tx.Transaction {
					g[at].ApplicationArgs = g[at].ApplicationArgs[:min(i, len(g[at].ApplicationArgs))]
					return g
				})
			}
			changed(kind, func(g []tx.Transaction) []tx.Transaction { return without(g, at) })
		}
		changed(kind, func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[2], g[1], g[0]} })
		// Another execution inside the first one, of the same and of another order.
		for _, inner := range []uint64{kind, 3} {
			changed(kind, func(g []tx.Transaction) []tx.Transaction {
				in := x.fills(tinyBob, fresh(inner), 100, 200_000)
				for _, at := range []int{0, 2} {
					g[at].ApplicationArgs[3] = word(5)
				}
				return []tx.Transaction{g[0], in[0], in[1], in[2], g[1], g[2]}
			})
		}
		// Two in a row.
		changed(kind, func(g []tx.Transaction) []tx.Transaction {
			return append(g, x.fills(tinyBob, fresh(3), 10, 200_000)...)
		})
		changed(kind, func([]tx.Transaction) []tx.Transaction {
			row := x.row(triggerBox(fresh(kind)))
			g := x.fills(tinyBob, fresh(kind), row[1]-row[4], row[3])
			g[0].Accounts, g[2].Accounts = nil, nil // the user cannot be paid
			return g
		})
		// The user ends the order while it is executed.
		changed(kind, func(g []tx.Transaction) []tx.Transaction {
			g[0].ApplicationArgs[3], g[2].ApplicationArgs[3] = word(3), word(3)
			return []tx.Transaction{g[0], x.about(tinyOwner, orderCancel, triggerBox(fresh(kind))), g[1], g[2]}
		})
		// The place of the other call is beyond any number.
		changed(kind, func(g []tx.Transaction) []tx.Transaction {
			g[0].ApplicationArgs[3] = word(math.MaxUint64)
			return []tx.Transaction{g[1], g[0], g[2]}
		})
		for _, fill := range []uint64{0, 1, 99, 101, 1_000_000, 1_000_001, 100} {
			x.send(x.fills(tinyBob, fresh(kind), fill, 2_000_000_000)...)
		}
	}
	// Frozen holdings of the user, of the application and of the sender.
	for _, token := range []basics.AssetIndex{x.one, x.two} {
		for _, who := range []basics.Address{x.addrs[tinyOwner], x.id.Address(), x.addrs[tinyBob], x.registry.Address()} {
			x.must("setup.freeze", x.frozen(who, token, true))
			x.send(x.fills(tinyBob, fresh(3), 10, 200_000)...)
			x.send(x.puts(x.two, 1, 0, 1, 0, 0)...)
			x.must("setup.thaw", x.frozen(who, token, false))
		}
	}
}

func orderSwaps(x *tradeWorld) {
	x.opens()
	x.endorses(tinyCarol)
	x.settles()
	x.good(x.repeats(x.one, 100, x.two, 0, 0, 50, 60)...)
	x.good(x.repeats(x.one, 100, x.far, 0, 0, 50, 60)...)
	x.good(x.repeats(x.two, 100, 0, 1000, 2000, 50, 60)...)
	x.good(x.repeats(0, 100, x.two, 1000, 2000, 50, 60)...)
	for id := range uint64(4) {
		x.pays(1500)
		x.good(x.swaps(tinyCarol, id))
		x.bad(x.swaps(tinyCarol, id)) // too early
		x.jump(100)
		x.bad(x.pay(tinyCarol, 0), x.swaps(tinyCarol, id)) // not the first one
		row := x.row(recurringBox(id))
		from, to := basics.AssetIndex(row[0]), basics.AssetIndex(row[2])
		for _, route := range [][]basics.AssetIndex{{to, from}, {from, from}, {to, to}, {from}, {from, x.one, to}, {from, 5, 6, 7, 8, 9, 10, to}} {
			x.send(x.swaps(tinyCarol, id, route...))
			x.jump(100)
		}
		for _, swaps := range []uint64{0, 2, 7, 8, 9, 1 << 61, math.MaxUint64} {
			a := x.swaps(tinyCarol, id)
			a.ApplicationArgs[4] = word(swaps)
			x.send(a)
			x.jump(100)
		}
		for _, out := range []uint64{0, 1, 666, 667, 999, 1000, 2000, 2001, 1 << 44, 1 << 50} {
			x.pays(out)
			x.send(x.swaps(tinyCarol, id))
			x.jump(100)
		}
		x.pays(1500)
		x.send(x.swaps(tinyCarol, id), x.about(tinyOwner, orderCollect, recurringBox(id), "r"))
		x.jump(100)
		x.bad(x.to(x.vault, tinyCarol), x.swaps(tinyCarol, id))
		// Called by another application.
		a := x.swaps(tinyCarol, id)
		call := x.to(x.vault, tinyCarol, "call", x.id)
		call.ApplicationArgs = append(call.ApplicationArgs, a.ApplicationArgs...)
		call.Fee.Raw, call.ForeignApps, call.Boxes = orderFee, []basics.AppIndex{x.id}, []tx.BoxRef{{Index: 1, Name: []byte(recurringBox(id))}}
		x.bad(call)
	}
	// The router takes some of the target away.
	x.takes(1000)
	x.pays(2500)
	x.good(x.swaps(tinyCarol, 1))
	x.jump(100)
	x.pays(0)
	x.bad(x.swaps(tinyCarol, 1))
	x.takes(0)
	// The router is the application of a swap, which is not endorsed.
	x.must("setup.freeze", x.frozen(x.id.Address(), x.one, true))
	x.bad(x.swaps(tinyCarol, 0))
	x.must("setup.freeze", x.frozen(x.id.Address(), x.one, false), x.frozen(x.router.Address(), x.one, true))
	x.bad(x.swaps(tinyCarol, 0))
}

// orderRates has every fee rate and voting power at its limits.
func orderRates(x *tradeWorld) {
	x.opens()
	x.endorses(tinyOwner)
	x.pays(1 << 40)
	registry := x.registry.Address()
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.two))
	x.must("setup.registry", x.moves(tinyAlice, registry, 0, 100_000), x.asks(bookAsset, x.far))
	fill := func() {
		id := x.next()
		x.good(x.puts(x.one, 1000, x.two, 1000, 1, 0)...)
		x.send(x.fills(tinyBob, id, 1000, 1000)...)
		x.send(x.fills(tinyBob, id, 1000, 1<<40)...)
		x.good(x.repeats(x.one, 1000, x.two, 0, 0, 1, 60)...)
		x.send(x.swaps(tinyOwner, id+1))
	}
	for _, power := range []uint64{0, 2_000_000_000, 2_000_000_001, math.MaxUint64} {
		x.power(power)
		fill()
	}
	for _, rate := range []uint64{0, 1, 9999, 10_000, 10_001, 1 << 40, math.MaxUint64} {
		x.rate(bookGovernor, rate)
		fill()
	}
	x.rate(bookThreshold, math.MaxUint64)
	x.rate(bookRate, 10_000)
	fill()
	// Amounts near the limit of uint64.
	x.rate(bookRate, 15)
	for _, amounts := range [][2]uint64{{1, math.MaxUint64}, {3, math.MaxUint64}, {7, 1 << 63}, {1 << 50, 1}, {1 << 50, 1<<50 + 7}} {
		id := x.next()
		x.good(x.puts(x.one, amounts[0], x.far, amounts[1], 1, 0)...)
		for _, fill := range []uint64{1, amounts[0] / 3, amounts[0]} {
			x.send(x.fills(tinyBob, id, fill, 1<<62)...)
			x.send(x.fills(tinyBob, id, fill, 667)...)
			x.send(x.about(tinyOwner, orderCollect, triggerBox(id), "o"))
		}
	}
}

// orderUpdates goes to a fixed program and from an older version.
func orderUpdates(x *tradeWorld) {
	x.opens()
	next := pair{teal(x.t, version, orderAround), teal(x.t, version, "int 1")}
	approved := func(n uint64, program []byte) {
		a := x.book(tinyOwner, bookApprove, n, pagesHash(program))
		a.Boxes = []tx.BoxRef{{Name: []byte(versionBox(n))}}
		x.must("setup.fund", x.sends(tinyOwner, x.registry.Address(), 1_000_000))
		x.must("setup.version", a)
	}
	approved(5, make([]byte, 10))
	approved(6, next.approval)
	group := func(n uint64) []tx.Transaction {
		a := x.order(tinyOwner, orderUpdate, n)
		a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, next.approval, next.clear
		verify := x.book(tinyOwner, bookVerify, n)
		verify.Boxes = []tx.BoxRef{{Name: []byte(versionBox(n))}}
		return []tx.Transaction{a, verify, x.order(tinyOwner, orderPost)}
	}
	changed := func(change func(g []tx.Transaction) []tx.Transaction) {
		x.t.Helper()
		x.bad(change(group(6))...)
	}
	x.mangle(func() []tx.Transaction { return group(6)[:1] })
	x.bad(group(5)...)
	x.bad(group(7)...)
	for at := range 3 {
		changed(func(g []tx.Transaction) []tx.Transaction { return without(g, at) })
		changed(func(g []tx.Transaction) []tx.Transaction { g[at] = x.pay(tinyOwner, 1); return g })
		changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationID = x.vault; return g })
		changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationArgs = nil; return g })
		changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationArgs[0] = []byte("other"); return g })
		if at < 2 {
			changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationArgs = g[at].ApplicationArgs[:1]; return g })
			changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationArgs[1] = word(5); return g })
			changed(func(g []tx.Transaction) []tx.Transaction { g[at].ApplicationArgs[1] = []byte{6}; return g })
		}
	}
	changed(func(g []tx.Transaction) []tx.Transaction { return g[:2] })
	changed(func(g []tx.Transaction) []tx.Transaction { return g[:1] })
	changed(func(g []tx.Transaction) []tx.Transaction { g[0].Sender = x.addrs[tinyAlice]; return g })
	changed(func(g []tx.Transaction) []tx.Transaction {
		g[0].OnCompletion, g[0].ApprovalProgram, g[0].ClearStateProgram = tx.NoOpOC, nil, nil
		return g
	})
	x.bad(x.uses(x.order(tinyOwner, orderPost), triggerBox(0))) // has this version
	x.good(group(6)...)
	// Applications of an older and of a newer program.
	for _, stored := range []uint64{0, 4, 5, 6, math.MaxUint64} {
		x.earlier, x.id, x.boxes = append(x.earlier, x.id), 0, nil
		x.schema = basics.StateSchema{NumUint: 16, NumByteSlice: 16}
		x.install(setGlobal("user_address", "txn Sender")+setGlobal("registry_app_id", fmt.Sprint("int ", x.registry))+
			setGlobal("vault_app_id", "int 1")+setGlobal("router_app_id", "int 2")+setGlobal("version", fmt.Sprint("int ", stored)), 0, 3)
		a := x.uses(x.order(tinyOwner, orderPost), triggerBox(0))
		b := a
		b.ForeignApps, b.Boxes = nil, nil
		x.bad(b)
		b = a
		b.Sender = x.addrs[tinyAlice]
		x.bad(b)
		x.send(a)
		x.send(a)
	}
}

// orderRandom mixes the calls of an open application and counts those that pass.
func orderRandom(x *tradeWorld, seed uint64) map[string]int {
	rng := rand.New(rand.NewPCG(seed, 112))
	passed := map[string]int{}
	x.settles()
	x.endorses(tinyCarol)
	tokens := []basics.AssetIndex{0, x.one, x.two, x.far}
	pick := func() basics.AssetIndex { return tokens[rng.IntN(4)] }
	size := func() uint64 { return rng.Uint64N(1 << (4 + rng.IntN(18))) }
	for range 250 {
		// Mostly an order that is open, else any number.
		some := func(box func(uint64) string) uint64 {
			n := x.next()
			for id := range n {
				if id = n - 1 - id; x.row(box(id)) != nil && rng.IntN(3) == 0 {
					return id
				}
			}
			return rng.Uint64N(n + 1)
		}
		switch rng.IntN(12) {
		case 0, 1:
			token := tokens[rng.IntN(3)]
			x.counted(passed, x.puts(token, size(), pick(), 600+size(), rng.Uint64N(2), rng.Uint64N(3000)*rng.Uint64N(2))...)
		case 2:
			token := tokens[rng.IntN(3)]
			x.counted(passed, x.repeats(token, size(), pick(), size()/16, (1<<20+size())*rng.Uint64N(2), 1+rng.Uint64N(3), 60*(1+rng.Uint64N(3)))...)
		case 3, 4, 5:
			id := some(triggerBox)
			row := x.row(triggerBox(id))
			if row == nil {
				row = make([]uint64, 10)
			}
			fill, paid := row[1]-row[4], row[3]
			if rng.IntN(2) == 0 {
				fill = rng.Uint64N(fill + 1)
				paid = uint64(float64(paid) * float64(fill) / float64(row[1]+1))
			}
			if row[2] != uint64(x.far) || rng.IntN(5) > 0 {
				paid += rng.Uint64N(2000)
			}
			x.counted(passed, x.fills(tinyBob, id, fill, paid)...)
		case 6, 7:
			x.pays(600 + size())
			x.counted(passed, x.swaps(tinyCarol, some(recurringBox)))
		case 8:
			id := some(triggerBox)
			x.counted(passed, x.about(tinyOwner, orderCollect, triggerBox(id), "o"))
			x.counted(passed, x.about(tinyOwner, orderCancel, triggerBox(id)))
		case 9:
			id := some(recurringBox)
			x.counted(passed, x.about(tinyOwner, orderCollect, recurringBox(id), "r"))
			x.counted(passed, x.about(tinyOwner, orderStop, recurringBox(id)))
		case 10:
			x.power(rng.Uint64N(4_000_000_000))
			if rng.IntN(20) == 0 {
				x.counted(passed, x.transfer(tinyOwner, x.addrs[tinyOwner], x.far, 0))
			}
		default:
			x.jump(rng.Uint64N(1000))
		}
	}
	return passed
}

// TestM1TinymanOrders runs the ports of the registry and of the order
// application together, from the approval of the program to the last order.
func TestM1TinymanOrders(t *testing.T) {
	clear := audit(t, tinyClear10)
	registries := []pair{{audit(t, tinyRegistry), clear}, built(t, "tinymanregistry").pair}
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			sameTogether(t, [2]pair{{audit(t, tinyOrder), clear}, built(t, "tinymanorder").pair}, func(w *world, arm int) map[string]int {
				x := newTrades(w)
				w.id, x.locals = 1, 8
				x.registry = x.deploy(registries[arm], 16, 16, 3, "create_application", x.vault, x.router, x.addrs[tinyOwner])
				w.id, x.locals = 0, 0
				x.must("setup.program", x.approves(1, w.code.approval))
				x.good(x.enters(tinyOwner, w.code, 1)...)
				x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 100_000_000))
				x.good(x.joins(x.one, x.two, x.far))
				return orderRandom(x, seed)
			}, orderPut, orderCancel, orderStart, orderEnd, orderRepeat, orderStop, orderSwap, orderCollect)
		})
	}
}

func TestM1TinymanOrderClear(t *testing.T) {
	for name, digest := range map[string]string{"tinymanregistry": tinyRegistry, "tinymanorder": tinyOrder} {
		clearing(t, name, pair{audit(t, digest), audit(t, tinyClear10)}, 3, false)
	}
}
