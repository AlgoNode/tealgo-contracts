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
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	orderTable    = "BUSL-1.1/tinyman-order/pilots.csv"
	tinyOrder     = "c3da8b437b74541291221d69fc169b84044a5ad07ae72303bba1d4698372b3fb"
	tinyRegistry  = "edf6bfc25103561fbc53f12e3ed8b9544d48f8d624aec2a308cbe40638aebd6f"
	tinyClear10   = "d17be8c9ad6dedb5b4394a8fdc00273a4deb4725415ff8ce151a12544b4a280a"
	bookPost      = "post_update"
	bookUpdate    = "update_application"
	bookPropose   = "propose_manager"
	bookAccept    = "accept_manager"
	bookAsset     = "asset_opt_in"
	bookRate      = "set_order_fee_rate"
	bookGovernor  = "set_governor_order_fee_rate"
	bookThreshold = "set_governor_fee_rate_power_threshold"
	bookClaim     = "claim_fees"
	bookEndorse   = "endorse"
	bookDeendorse = "deendorse"
	bookOptIn     = "user_opt_in"
	bookEntry     = "create_entry"
	bookEmit      = "emit_event"
	bookVerify    = "verify_update"
	bookApprove   = "approve_version"
)

// orderStand is a program that stands for an order application. It can have
// any version and sends any event to a registry.
const orderStand = `txn ApplicationID
bz born
txna ApplicationArgs 0
byte "tell"
==
bnz tell
int 1
return
born:
txn NumAppArgs
int 3
<
bnz done
byte "version"
txna ApplicationArgs 2
btoi
app_global_put
done:
int 1
return
tell:
itxn_begin
int appl
itxn_field TypeEnum
txna ApplicationArgs 1
btoi
itxn_field ApplicationID
byte "emit_event"
itxn_field ApplicationArgs
txna ApplicationArgs 2
itxn_field ApplicationArgs
txna ApplicationArgs 3
itxn_field ApplicationArgs
txna ApplicationArgs 4
itxn_field ApplicationArgs
int 0
itxn_field Fee
itxn_submit
int 1
return`

// orderWorld is what the registry and an order application have around them.
type orderWorld struct {
	*tinyWorld
	one, two basics.AssetIndex
	registry basics.AppIndex
	standIn  pair
}

func newOrders(w *world) *orderWorld {
	x := &orderWorld{tinyWorld: &tinyWorld{world: w, uints: 16, slices: 16, pages: 3}}
	w.id = 1 // the first application created is not the tested one
	x.one, x.two = x.asset(1<<50), x.asset(1<<50)
	w.id = 0
	x.standIn = pair{teal(w.t, 10, orderStand), teal(w.t, 10, "int 1")}
	return x
}

// pagesHash is the hash that the registry stores for a program.
func pagesHash(program []byte) []byte {
	var hashes []byte
	for page := range slices.Chunk(program, 4096) {
		h := sha256.Sum256(page)
		hashes = append(hashes, h[:]...)
	}
	h := sha256.Sum256(hashes)
	return h[:]
}

func (x *orderWorld) entry(who int) string { return "e" + string(x.addrs[who][:]) }

func versionBox(version uint64) string { return "v" + string(word(version)) }

// names returns references to boxes of the registry.
func (x *orderWorld) names(names ...string) (refs []tx.BoxRef) {
	for _, n := range names {
		if x.registry == x.id {
			refs = append(refs, tx.BoxRef{Name: []byte(n)})
			if !slices.Contains(x.boxes, n) {
				x.boxes = append(x.boxes, n)
			}
			continue
		}
		refs = append(refs, tx.BoxRef{Index: 1, Name: []byte(n)}) // the first foreign application
	}
	return refs
}

func (x *orderWorld) book(from int, method string, args ...any) tx.Transaction {
	return x.to(x.registry, from, append([]any{method}, args...)...)
}

func (x *orderWorld) approves(version uint64, program []byte) tx.Transaction {
	a := x.book(tinyOwner, bookApprove, version, pagesHash(program))
	if x.registry != x.id {
		a.ForeignApps = []basics.AppIndex{x.registry}
	}
	a.Boxes = x.names(versionBox(version))
	return a
}

// births creates an application with the program of a user.
func (x *orderWorld) births(from int, p pair, args ...any) tx.Transaction {
	a := x.app(from, "")
	a.ApplicationID, a.ApplicationArgs, a.ExtraProgramPages = 0, raw(args...), 3
	a.ApprovalProgram, a.ClearStateProgram = p.approval, p.clear
	a.GlobalStateSchema = basics.StateSchema{NumUint: 16, NumByteSlice: 16}
	a.ForeignApps = []basics.AppIndex{x.registry}
	return a
}

// enters is the group that creates an application and its entry.
func (x *orderWorld) enters(from int, p pair, version uint64, args ...any) []tx.Transaction {
	a := x.book(from, bookEntry)
	if x.registry != x.id {
		a.ForeignApps = []basics.AppIndex{x.registry}
	}
	a.Boxes = x.names(x.entry(from), versionBox(version))
	return []tx.Transaction{x.births(from, p, append([]any{"create_application", x.registry}, args...)...), a}
}

func madeIn(r simulation.TxnGroupResult) basics.AppIndex {
	return r.Txns[0].Txn.ApplyData.ApplicationID
}

func (x *orderWorld) opens() {
	x.t.Helper()
	x.locals = 8
	x.start("create_application", 77, 88, x.addrs[tinyOwner])
	x.registry = x.id
}

// tells lets a stand of a user send an event.
func (x *orderWorld) tells(stand basics.AppIndex, name string, user, data []byte) tx.Transaction {
	a := x.to(stand, tinyOwner, "tell", x.registry, name, user, data)
	a.Fee.Raw, a.ForeignApps = 2000, []basics.AppIndex{x.registry}
	if box := "e" + string(user); len(box) <= 64 {
		a.Boxes = []tx.BoxRef{{Index: 1, Name: []byte(box)}}
	}
	return a
}

var orderEvents = []string{"put_trigger_order", "update_trigger_order", "cancel_trigger_order", "put_recurring_order", "update_recurring_order", "cancel_recurring_order"}

func TestM1TinymanRegistry(t *testing.T) {
	p := newPilotIn(t, orderTable, "tinymanregistry", "tinymanregistry", pair{audit(t, tinyRegistry), audit(t, tinyClear10)})
	run := func(name string, body func(x *orderWorld)) {
		p.run(name, func(w *world) { w.light, w.inside = true, map[int]bool{}; body(newOrders(w)) }, tinyStart)
	}
	p.parallel(func() {
		// With the original order application.
		run("life", func(x *orderWorld) {
			x.opens()
			original := pair{audit(x.t, tinyOrder), audit(x.t, tinyClear10)}
			x.good(x.approves(5, original.approval))
			alice := madeIn(x.good(x.enters(tinyAlice, original, 5)...))
			if got := x.box(x.entry(tinyAlice)); !bytes.Equal(got, word(uint64(alice))) {
				x.t.Fatalf("%s: entry %x", x.arm, got)
			}
			x.good(x.enters(tinyBob, original, 5)...)
			x.bad(x.enters(tinyAlice, original, 5)...)
			if n := x.state()["entry_count"].Uint; n != 2 {
				x.t.Fatal(x.arm, n, "entries")
			}
			// An update to a second version.
			next := pair{append(slices.Clone(original.approval), 0), original.clear}
			x.good(x.approves(6, next.approval))
			update := func(from int, version uint64, p pair) []tx.Transaction {
				a := x.to(alice, from, "update_application", version)
				a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, p.approval, p.clear
				verify := x.book(from, bookVerify, version)
				verify.Boxes = x.names(versionBox(version))
				post := x.to(alice, from, "post_update")
				post.ForeignApps = []basics.AppIndex{x.registry}
				return []tx.Transaction{a, verify, post}
			}
			x.bad(update(tinyAlice, 6, next)...) // the original has version 5 already
			x.bad(update(tinyAlice, 6, original)...)
			x.bad(update(tinyAlice, 7, next)...)
			x.bad(update(tinyBob, 6, next)...)
			// The registry gets fees and pays them out.
			x.must("setup.algo", x.sends(tinyAlice, x.registry.Address(), 200_000))
			x.good(x.sends(tinyAlice, x.registry.Address(), 100_000), x.asks(bookAsset, x.one))
			x.good(x.asks(bookAsset, x.one))
			x.must("setup.fees", x.transfer(tinyAlice, x.registry.Address(), x.one, 12_345))
			had := x.account(x.addrs[tinyOwner]).Assets[x.one].Amount
			claim := x.asks(bookClaim, x.one)
			claim.Fee.Raw = 2000
			x.good(claim)
			if got := x.account(x.addrs[tinyOwner]).Assets[x.one].Amount - had; got != 12_345 {
				x.t.Fatal(x.arm, "claimed", got)
			}
			x.bad(claim)
		})

		run("create", func(x *orderWorld) {
			x.locals = 8
			x.uints, x.slices = 5, 1
			x.small("create_application", 1, 2, x.addrs[tinyOwner])
			x.uints, x.slices = 16, 16
			for _, args := range [][]any{nil, {"other"}, {"create_application"}, {"create_application", 1}, {"create_application", 1, 2}, {"create_application", 1, 2, 3}, {"create_application", 1, make([]byte, 9), x.addrs[1]}, {"create_application", make([]byte, 9), 2, x.addrs[1]}, {bookUpdate}, {bookOptIn}} {
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.UpdateApplicationOC} {
					a := x.birth(args...)
					a.OnCompletion = oc
					x.runAt(0, "other", a)
				}
			}
			x.earlier, x.id = append(x.earlier, x.id), 0
			for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.birth("create_application", 1, 2, x.addrs[tinyOwner])
				a.OnCompletion = oc
				x.runAt(0, "action", a)
				if x.id != 0 && oc != tx.DeleteApplicationOC {
					x.bad(x.ask(tinyOwner, "create_application", 1, 2, x.addrs[tinyOwner]))
					x.bad(x.ask(tinyOwner))
				}
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
		})

		run("forms", registryForms)

		// Every method from every account, and the two steps to a new manager.
		run("roles", func(x *orderWorld) {
			x.opens()
			calls := func() {
				for from := tinyOwner; from <= tinyStranger; from++ {
					for _, method := range []string{bookRate, bookGovernor, bookThreshold} {
						x.send(x.book(from, method, 5+from))
					}
					x.send(x.book(from, bookPost))
					x.send(x.book(from, bookClaim, 0))
					x.send(x.book(from, bookEndorse, x.addrs[tinyBob]))
					x.send(x.book(from, bookDeendorse, x.addrs[tinyBob]))
					a := x.approves(uint64(from), nil)
					a.Sender = x.addrs[from]
					x.send(a)
					a = x.book(from, bookUpdate)
					a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
					x.send(a, x.book(from, bookPost))
				}
			}
			x.bad(x.book(tinyOwner, bookAccept)) // nobody is proposed
			calls()
			x.bad(x.book(tinyAlice, bookPropose, x.addrs[tinyAlice]))
			x.good(x.book(tinyOwner, bookPropose, x.addrs[tinyBob]))
			x.good(x.book(tinyOwner, bookPropose, x.addrs[tinyAlice]))
			x.bad(x.book(tinyOwner, bookAccept))
			x.bad(x.book(tinyBob, bookAccept))
			calls()
			x.good(x.book(tinyAlice, bookAccept))
			x.bad(x.book(tinyAlice, bookAccept))
			calls()
			x.bad(x.book(tinyOwner, bookPropose, x.addrs[tinyOwner]))
		})

		run("entries", registryEntries)

		// Updates of the registry need a call of the new program behind them.
		run("update", func(x *orderWorld) {
			x.opens()
			update := func() tx.Transaction {
				a := x.book(tinyOwner, bookUpdate)
				a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
				return a
			}
			x.good(update(), x.book(tinyOwner, bookPost))
			x.bad(update())
			x.bad(update(), x.book(tinyOwner, bookRate, 5))
			x.bad(update(), x.to(x.registry, tinyOwner))
			x.bad(update(), x.pay(tinyOwner, 1))
			x.bad(update(), x.book(tinyAlice, bookPost))
			x.bad(x.book(tinyOwner, bookPost), update())
			x.bad(update(), x.pay(tinyOwner, 1), x.book(tinyOwner, bookPost))
			x.earlier, x.id = append(x.earlier, x.id), 0
			other := x.registry
			x.opens()
			x.bad(update(), x.to(other, tinyOwner, bookPost))
		})

		// Each event from a stand with each version.
		run("events", func(x *orderWorld) {
			x.opens()
			x.good(x.approves(0, x.standIn.approval))
			stands := map[int]basics.AppIndex{}
			for who := tinyOwner; who <= tinyStranger; who++ {
				args := []any{who} // the version
				if who == tinyStranger {
					args = nil
				}
				stands[who] = madeIn(x.good(x.enters(who, x.standIn, 0, args...)...))
			}
			for who, stand := range []basics.AppIndex{stands[0], stands[1], stands[2], stands[3], stands[4], stands[5]} {
				for _, name := range append([]string{"", "other", "put_trigger_orders"}, orderEvents...) {
					for _, size := range []int{0, 8, 88, 96, 1012, 1013, 1400} {
						r := x.send(x.tells(stand, name, x.addrs[who][:], bytes.Repeat([]byte{byte(size)}, size)))
						known := slices.Contains(orderEvents, name) && size <= 1012
						if name == "update_trigger_order" && who != tinyManager {
							known = false // only version 4 of these
						}
						if known != (r.FailureMessage == "") {
							x.t.Fatal(x.arm, name, "of version", who, "with", size, "bytes:", r.FailureMessage)
						}
					}
				}
			}
			for _, user := range [][]byte{x.addrs[tinyBob][:], make([]byte, 32), {}, x.addrs[tinyAlice][:31], append(slices.Clone(x.addrs[tinyAlice][:]), 0), make([]byte, 63), make([]byte, 64)} {
				x.bad(x.tells(stands[tinyAlice], orderEvents[0], user, nil))
			}
			a := x.tells(stands[tinyAlice], orderEvents[0], x.addrs[tinyAlice][:], nil)
			x.good(a)
			a.Boxes = nil
			x.bad(a)
			a = x.book(tinyAlice, bookEmit, orderEvents[0], x.addrs[tinyAlice], "data") // not by an application
			a.Boxes = x.names(x.entry(tinyAlice))
			x.bad(a)
		})

		run("fees", registryFees)

		run("endorse", func(x *orderWorld) {
			x.opens()
			endorse := func(method string, who int) tx.Transaction {
				a := x.book(tinyOwner, method, x.addrs[who])
				a.Accounts = []basics.Address{x.addrs[who]}
				return a
			}
			for _, method := range []string{bookEndorse, bookDeendorse} {
				x.bad(endorse(method, tinyBob)) // has not opted in
			}
			for who := tinyOwner; who <= tinyBob; who++ {
				a := x.book(who, bookOptIn)
				x.bad(a)
				a.OnCompletion = tx.OptInOC
				x.good(a)
				x.bad(a)
				x.bad(endorse(bookDeendorse, who))
				x.good(endorse(bookEndorse, who))
				x.bad(endorse(bookEndorse, who))
				a = endorse(bookDeendorse, who)
				if who != tinyOwner {
					a.Accounts = nil
					x.bad(a)
				}
				x.good(endorse(bookDeendorse, who))
				x.bad(endorse(bookDeendorse, who))
				x.good(endorse(bookEndorse, who))
			}
			leave := x.book(tinyBob, "any")
			leave.OnCompletion = tx.ClearStateOC
			x.good(leave)
			x.bad(endorse(bookDeendorse, tinyBob))
			leave = x.book(tinyAlice, "any")
			leave.OnCompletion = tx.CloseOutOC
			x.bad(leave)
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *orderWorld) { registryRandom(x, seed) })
		}
	})
	p.done()
}

func (x *orderWorld) asks(method string, args ...any) tx.Transaction {
	a := x.book(tinyOwner, method, args...)
	for _, arg := range args {
		if token, ok := arg.(basics.AssetIndex); ok && token != 0 {
			a.ForeignAssets = []basics.AssetIndex{token}
		}
	}
	if method == bookAsset || method == bookClaim {
		a.Fee.Raw = 2000
	}
	return a
}

func registryForms(x *orderWorld) {
	x.opens()
	one := func(calls func() []tx.Transaction) {
		x.t.Helper()
		x.mangle(calls)
	}
	call := func(method string, args ...any) {
		x.t.Helper()
		one(func() []tx.Transaction { return []tx.Transaction{x.asks(method, args...)} })
	}
	for _, method := range []string{bookRate, bookGovernor, bookThreshold} {
		call(method, 5)
	}
	call(bookPost)
	call(bookPropose, x.addrs[tinyOwner])
	one(func() []tx.Transaction {
		if string(x.state()["proposed_manager"].Bytes) == "" {
			x.good(x.asks(bookPropose, x.addrs[tinyOwner]))
		}
		return []tx.Transaction{x.asks(bookAccept)}
	})
	for _, args := range [][]any{{bookEndorse, x.addrs[tinyOwner]}, {bookDeendorse, x.addrs[tinyOwner]}} {
		one(func() []tx.Transaction {
			a := x.asks(args[0].(string), args[1])
			local := x.account(x.addrs[tinyOwner]).AppLocalStates[x.id]
			on := local.KeyValue["is_endorsed"].Uint == 1
			if local.Schema == (basics.StateSchema{}) {
				return []tx.Transaction{a}
			}
			if on == (args[0] == bookEndorse) {
				x.good(x.asks(map[bool]string{true: bookDeendorse, false: bookEndorse}[on], x.addrs[tinyOwner]))
			}
			return []tx.Transaction{a}
		})
		if _, ok := x.account(x.addrs[tinyOwner]).AppLocalStates[x.id]; !ok {
			enter := x.asks(bookOptIn)
			enter.OnCompletion = tx.OptInOC
			x.good(enter)
		}
	}
	one(func() []tx.Transaction { return []tx.Transaction{x.approves(3, x.standIn.approval)} })
	x.good(x.approves(math.MaxUint64, x.standIn.approval))
	one(func() []tx.Transaction { return x.enters(tinyAlice, x.standIn, math.MaxUint64, 5) })
	one(func() []tx.Transaction {
		a := x.births(tinyBob, x.standIn, "update_application", uint64(math.MaxUint64))
		b := x.asks(bookVerify, uint64(math.MaxUint64))
		b.Boxes = x.names(versionBox(math.MaxUint64))
		return []tx.Transaction{a, b}
	})
	one(func() []tx.Transaction {
		return []tx.Transaction{x.sends(tinyAlice, x.id.Address(), 100_000), x.asks(bookAsset, x.one)}
	})
	one(func() []tx.Transaction {
		x.must("setup.fees", x.sends(tinyAlice, x.id.Address(), 1))
		return []tx.Transaction{x.asks(bookClaim, 0)}
	})
	one(func() []tx.Transaction {
		a := x.asks(bookEmit, orderEvents[0], x.addrs[tinyAlice], "data")
		a.Boxes = x.names(x.entry(tinyAlice))
		return []tx.Transaction{a}
	})
	one(func() []tx.Transaction { return []tx.Transaction{x.asks(bookUpdate), x.asks(bookPost)} })
	x.mangle(func() []tx.Transaction {
		a := x.asks(bookUpdate)
		return []tx.Transaction{a}
	})
}

func registryEntries(x *orderWorld) {
	x.opens()
	long := pair{append(slices.Clone(x.standIn.approval), make([]byte, 6000)...), x.standIn.clear}
	exact := pair{long.approval[:4096], x.standIn.clear}
	x.bad(x.enters(tinyAlice, x.standIn, 0)...) // no version yet
	x.good(x.approves(0, x.standIn.approval))
	x.bad(x.enters(tinyAlice, long, 0)...)
	change := func(of func(group []tx.Transaction) []tx.Transaction) simulation.TxnGroupResult {
		return x.send(of(x.enters(tinyAlice, x.standIn, 0))...)
	}
	fails := func(of func(group []tx.Transaction) []tx.Transaction) {
		x.t.Helper()
		if change(of).FailureMessage == "" {
			x.t.Fatal(x.arm, "passed")
		}
	}
	first := func(f func(a *tx.Transaction)) {
		x.t.Helper()
		fails(func(g []tx.Transaction) []tx.Transaction { f(&g[0]); return g })
	}
	fails(func(g []tx.Transaction) []tx.Transaction { return g[1:] })
	fails(func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[1], g[0]} })
	fails(func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[0], x.pay(tinyAlice, 0), g[1]} })
	first(func(a *tx.Transaction) { a.Sender = x.addrs[tinyBob] })
	first(func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC })
	first(func(a *tx.Transaction) { a.ApplicationArgs = nil })
	first(func(a *tx.Transaction) { a.ApplicationArgs[0] = []byte("create_applicatio") })
	first(func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:1] })
	first(func(a *tx.Transaction) { a.ApplicationArgs[1] = word(uint64(x.id) + 1) })
	first(func(a *tx.Transaction) { a.ApplicationArgs[1] = word(uint64(x.id))[1:] })
	first(func(a *tx.Transaction) { *a = x.pay(tinyAlice, 0) })
	fails(func(g []tx.Transaction) []tx.Transaction { g[1].Boxes = nil; return g })
	fails(func(g []tx.Transaction) []tx.Transaction { g[1].Boxes = g[1].Boxes[:1]; return g })
	fails(func(g []tx.Transaction) []tx.Transaction { g[1].Boxes = g[1].Boxes[1:]; return g })
	// A call of an application that exists is not a creation, but passes.
	old := madeIn(x.good(x.births(tinyBob, x.standIn, "any")))
	x.good(x.approves(1, nil))
	g := x.enters(tinyBob, x.standIn, 1)
	g[0] = x.to(old, tinyBob, "create_application", x.id)
	x.send(g...)
	for i, p := range []pair{exact, long, {long.approval[:4097], long.clear}, {long.approval[:4095], long.clear}} {
		version := uint64(2 + i)
		x.good(x.approves(version, p.approval))
		x.good(x.enters([]int{tinyAlice, tinyCarol, tinyManager, tinyStranger}[i], p, version)...)
		verify := func(program pair, version, said uint64, method string) []tx.Transaction {
			a := x.to(old, tinyBob, method, said)
			a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, program.approval, program.clear
			b := x.asks(bookVerify, version)
			b.Boxes = x.names(versionBox(version))
			return []tx.Transaction{a, b}
		}
		for _, other := range []pair{exact, long, x.standIn} {
			if len(other.approval) > 2048*4 {
				continue
			}
			x.send(verify(other, version, version, bookUpdate)...)
		}
		x.bad(verify(p, version, version+1, bookUpdate)...)
		x.bad(verify(p, version+1, version+1, bookUpdate)...)
		x.bad(verify(p, version, version, "update")...)
		x.bad(verify(p, version, version, bookUpdate)[1])
		g := verify(p, version, version, bookUpdate)
		g[0].ApplicationArgs = g[0].ApplicationArgs[:1]
		x.bad(g...)
		g = verify(p, version, version, bookUpdate)
		g[0].ApplicationArgs = nil
		x.bad(g...)
		g = verify(p, version, version, bookUpdate)
		g[1].Boxes = nil
		x.bad(g...)
		x.bad(x.approves(version-1, nil)) // in the past
	}
	// The program of the latest version can change.
	x.good(x.approves(5, nil))
	x.good(x.approves(5, x.standIn.approval))
	a := x.approves(6, nil)
	a.Boxes = nil
	x.bad(a)
}

func registryFees(x *orderWorld) {
	x.locals = 8
	x.runAt(0, "create", x.birth("create_application", 77, 88, x.addrs[tinyManager]))
	x.registry = x.id
	claim := func(token basics.AssetIndex) tx.Transaction {
		a := x.asks(bookClaim, token)
		a.Sender, a.Accounts = x.addrs[tinyManager], nil
		return a
	}
	to := x.id.Address()
	x.send(claim(0)) // it has less than its deposit
	for _, amount := range []uint64{100_000, 0, 1, 5000} {
		x.must("setup.algo", x.sends(tinyAlice, to, amount))
		x.send(claim(0))
		x.send(claim(0))
	}
	x.bad(claim(x.one)) // has not opted in
	enter := func(before func(a *tx.Transaction), token basics.AssetIndex) simulation.TxnGroupResult {
		a := x.sends(tinyAlice, to, 100_000)
		before(&a)
		return x.send(a, x.asks(bookAsset, token))
	}
	for _, token := range []basics.AssetIndex{0, x.one} {
		for _, before := range []func(a *tx.Transaction){
			func(a *tx.Transaction) { a.Amount.Raw = 99_999 },
			func(a *tx.Transaction) { a.Receiver = x.addrs[tinyBob] },
			func(a *tx.Transaction) { *a = x.transfer(tinyAlice, x.addrs[tinyBob], x.one, 100_000) },
			func(a *tx.Transaction) { *a = x.book(tinyAlice, bookPost) },
		} {
			if enter(before, token).FailureMessage == "" {
				x.t.Fatal(x.arm, "passed")
			}
		}
		x.bad(x.asks(bookAsset, token))
		x.lacks(func() []tx.Transaction {
			return []tx.Transaction{x.sends(tinyAlice, to, 100_000), x.asks(bookAsset, token)}
		})
		if r := enter(func(*tx.Transaction) {}, token); r.FailureMessage != "" {
			x.t.Fatal(x.arm, r.FailureMessage)
		}
		enter(func(a *tx.Transaction) { a.Amount.Raw = 200_000 }, token)
		x.send(x.asks(bookAsset, token))
	}
	x.bad(claim(x.one)) // nothing there
	for _, token := range []basics.AssetIndex{x.two, 1 << 40} {
		a := x.asks(bookAsset, token)
		a.ForeignAssets = []basics.AssetIndex{token}
		x.send(x.sends(tinyAlice, to, 100_000), a)
	}
	x.must("setup.fees", x.transfer(tinyAlice, to, x.one, 1000), x.transfer(tinyAlice, to, x.two, 5))
	x.lacks(func() []tx.Transaction { return []tx.Transaction{claim(x.one)} })
	for _, frozen := range []basics.Address{to, x.addrs[tinyManager]} {
		x.must("setup.freeze", x.frozen(frozen, x.one, true))
		x.bad(claim(x.one))
		x.must("setup.thaw", x.frozen(frozen, x.one, false))
	}
	x.good(claim(x.two))
	x.send(claim(x.one)) // can be gone with a missing reference above
	x.bad(claim(x.one))
}

func registryRandom(x *orderWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 111))
	x.opens()
	version := uint64(0)
	programs := []pair{x.standIn}
	x.good(x.approves(0, x.standIn.approval))
	stands := []basics.AppIndex{}
	for range 150 {
		who := rng.IntN(tinyStranger + 1)
		switch rng.IntN(9) {
		case 0:
			p := pair{append(slices.Clone(x.standIn.approval), make([]byte, rng.IntN(7000))...), x.standIn.clear}
			next := version + rng.Uint64N(3) - 1
			if r := x.send(x.approves(next, p.approval)); r.FailureMessage == "" {
				version, programs = next, append(programs, p)
			}
		case 1, 2:
			group := x.enters(who, programs[len(programs)-1-rng.IntN(min(2, len(programs)))], version, rng.IntN(7))
			if r := x.send(group...); r.FailureMessage == "" {
				stands = append(stands, madeIn(r))
			}
		case 3, 4, 5:
			if len(stands) > 0 {
				x.send(x.tells(stands[rng.IntN(len(stands))], orderEvents[rng.IntN(6)], x.addrs[who][:], make([]byte, rng.IntN(200))))
			}
		case 6:
			a := x.book(who, bookOptIn)
			a.OnCompletion = tx.OptInOC
			x.send(a)
		case 7:
			a := x.asks([]string{bookEndorse, bookDeendorse}[rng.IntN(2)], x.addrs[who])
			a.Accounts = []basics.Address{x.addrs[who]}
			x.send(a)
		default:
			if rng.IntN(2) == 0 {
				x.send(x.sends(tinyAlice, x.id.Address(), 100_000+rng.Uint64N(1000)), x.asks(bookAsset, []basics.AssetIndex{0, x.one, x.two}[rng.IntN(3)]))
			}
			x.send(x.transfer(tinyAlice, x.id.Address(), x.one, rng.Uint64N(1000)))
			x.send(x.asks(bookClaim, []basics.AssetIndex{0, x.one, x.two}[rng.IntN(3)]))
		}
	}
}
