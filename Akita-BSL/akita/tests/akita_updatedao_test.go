//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

var akitaUpdateDigests = []string{
	"29c751142004a5b97ee0bb845e447c29da4f2138742a66a072701c1b4315cf0a",
	"f918006516d59913dbb81cce4e37beb6b1de600d24d1aeb4587f682cabacec48",
	"37c05049bba8ae0610e371e6c187b9a8921c0b3157bf76f41664b17f9085ff67",
	"0d77cfce4dd988bccebc2fb701dce4fa0adc68e7be9c4d4141676913948188ed",
}

const (
	upClear    = "setClearProgram(uint64,bool,byte[])void"
	upInit     = "initBoxedContract(uint64,string,uint64)void"
	upLoad     = "loadBoxedContract(uint64,uint64,byte[])void"
	upDelete   = "deleteBoxedContract(uint64,bool)void"
	upApp      = "updateApp(uint64,bool,uint64)void"
	upDAO      = "updateAkitaDaoAppIDForApp(uint64,bool,uint64,uint64)void"
	upEscrow   = "updateAkitaDaoEscrowForApp(uint64,bool,uint64,uint64)void"
	upNamed    = "updateAkitaDaoEscrowForApp(uint64,bool,uint64,(string,uint64))void"
	upRevoke   = "updateRevocation(uint64,bool,uint64)void"
	upChild    = "updateFactoryChildContract(uint64,bool,uint64)void"
	upBox      = "bc"
	baseUpdate = "update(string)void"
	baseDAO    = "updateAkitaDAO(uint64)void"
	baseEscrow = "updateAkitaDAOEscrow(uint64)void"
	baseNamed  = "updateAkitaDAOEscrow((string,uint64))void"
	baseRevoke = "updateRevocation(uint64)void"
	baseInit   = "initBoxedContract(string,uint64)void"
	baseLoad   = "loadBoxedContract(uint64,byte[])void"
)

// daoUpdates has the plugin, the wallet of the DAO, which lends its account to
// it, and a contract to update.
type daoUpdates struct {
	*akitaWorld
	revision int
	target   basics.AppIndex
}

func newUpdates(w *world, revision int) *daoUpdates {
	x := &daoUpdates{akitaWorld: newAkita(w), revision: revision}
	home := x.wallet.Address()
	x.set(x.wallet, "spending_address", home[:])
	x.boxes = []string{upBox}
	w.id = 1
	x.renew()
	list := bytes.Repeat([]byte{7}, 88)
	x.set(x.dao, "aal", append(list, word(uint64(x.target))...))
	w.id = 0
	return x
}

// renew takes another contract to update, with room for four pages.
func (x *daoUpdates) renew() {
	x.t.Helper()
	x.target = x.stands()
	for _, signature := range x.called() {
		x.answers(x.target, signature, nil)
	}
}

// called has the methods that the plugin calls.
func (x *daoUpdates) called() []string {
	if x.revision == 4 {
		return []string{baseUpdate, baseDAO, baseNamed, baseRevoke, baseInit, baseLoad}
	}
	return []string{baseUpdate, baseDAO, baseEscrow, baseRevoke, baseInit, baseLoad}
}

func (x *daoUpdates) schema() basics.StateSchema {
	return basics.StateSchema{NumUint: 1, NumByteSlice: map[bool]uint64{true: 3, false: 2}[x.revision == 4]}
}

// padded is a program that is valid with any length from 4: zeros behind the end are never run.
func padded(size int) []byte {
	if size < 4 {
		return make([]byte, size)
	}
	return append([]byte{11, 0x81, 1, 0x43}, make([]byte, size-4)...)
}

func (x *daoUpdates) state() map[string]any {
	state := map[string]any{"akita_dao": uint64(x.dao), "clear_program": padded(4), "child_contract_version": []byte("2.0")}
	if x.revision == 4 {
		state["version"] = []byte("1.0")
	}
	return state
}

func (x *daoUpdates) ready(change map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	if x.account(x.wallet.Address()).AuthAddr != (basics.Address{}) { // lent to an earlier one
		x.wallet = x.stands()
		home := x.wallet.Address()
		x.set(x.wallet, "spending_address", home[:])
		x.set(x.dao, "wallet", uint64(x.wallet))
	}
	x.seed(x.schema(), changed(x.state(), change), 50_000_000, boxes)
	x.lend(x.wallet)
}

func (x *daoUpdates) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.wallet, x.dao, x.target}
	for range 5 {
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(upBox)})
	}
	a.Fee.Raw = 12_000
	return a
}

func (x *daoUpdates) id64(id basics.AppIndex) []byte { return word(uint64(id)) }

func (x *daoUpdates) inits(size int) tx.Transaction {
	return x.call(akitaUser, upInit, x.id64(x.wallet), text("3.1"), word(uint64(size)))
}

func (x *daoUpdates) loads(at int, data []byte) tx.Transaction {
	return x.call(akitaUser, upLoad, x.id64(x.wallet), word(uint64(at)), dynamic(data))
}

// brings has the calls that load a program into the box. The first revision
// counts chunks that are too large for a call, so each one needs its own start.
func (x *daoUpdates) brings(code []byte) (group []tx.Transaction) {
	group = append(group, x.inits(len(code)))
	for at := 0; at < len(code); at += 2026 {
		if at > 0 && x.revision == 1 {
			group = append(group, x.inits(len(code)))
			for k := range at / 2027 {
				group = append(group, x.loads(k*2027, nil))
			}
		}
		group = append(group, x.loads(at, code[at:min(at+2026, len(code))]))
	}
	return group
}

func (x *daoUpdates) escrow() ([]byte, string) {
	if x.revision == 4 {
		return slices.Concat([]byte{0, 10}, word(77), text("rev")), upNamed
	}
	return word(77), upEscrow
}

// everything has each method in a form that passes.
func (x *daoUpdates) everything(back bool) [][]tx.Transaction {
	w, on, to := x.id64(x.wallet), flag(back), x.id64(x.target)
	escrow, signature := x.escrow()
	last := x.loads(0, padded(9))
	all := [][]tx.Transaction{
		{x.call(akitaUser, upClear, w, on, dynamic(padded(5)))},
		{x.inits(9)},
		{x.inits(9), last},
		{x.call(akitaUser, upDelete, w, on)},
		{x.inits(9), last, x.call(akitaUser, upDAO, w, on, to, word(5))},
		{x.call(akitaUser, signature, w, on, to, escrow)},
		{x.call(akitaUser, upRevoke, w, on, word(99))},
		{x.inits(9), last, x.call(akitaUser, upApp, w, on, to)},
	}
	if x.revision > 2 {
		all = append(all, []tx.Transaction{x.inits(9), last, x.call(akitaUser, upChild, w, on, to)})
	}
	return all
}

func (x *daoUpdates) creates(args ...[]byte) tx.Transaction {
	n := x.schema()
	signature := "create(uint64,byte[])void"
	if x.revision == 4 {
		signature, args = "create(string,uint64,byte[])void", append([][]byte{text("0.9")}, args...)
	}
	a := x.create(n.NumUint, n.NumByteSlice, 0, 0, method(signature), args...)
	a.ExtraProgramPages = 3
	return a
}

func akitaUpdates(t *testing.T, revision int) {
	family := fmt.Sprint("akita-update-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, akitaUpdateDigests[revision-1]))
	run := func(name string, body func(x *daoUpdates)) {
		p.run(name, func(w *world) { body(newUpdates(w, revision)) }, calm)
	}
	p.parallel(func() {
		run("life", func(x *daoUpdates) {
			born := x.creates(word(uint64(x.dao)), dynamic(padded(4)))
			x.runAt(0, "create", born)
			want := map[string]basics.TealValue{"akita_dao": u(uint64(x.dao)), "clear_program": s(string(padded(4)))}
			if revision == 4 {
				want["version"] = s("0.9")
			}
			x.holds(want)
			x.good(x.pay(akitaOwner, 20_000_000))
			x.lend(x.wallet)
			w, home := x.id64(x.wallet), x.wallet.Address()
			// A program of two pages in three calls, then the update.
			code := append(padded(5000), 1, 0x43)
			chunk := map[bool]int{true: 2027, false: 2026}[revision == 1]
			x.good(append(x.brings(code), x.call(akitaUser, upApp, w, flag(true), x.id64(x.target)))...)
			got := x.account(x.addrs[akitaOwner]).AppParams[x.target]
			if !bytes.Equal(got.ApprovalProgram, code) || !bytes.Equal(got.ClearStateProgram, padded(4)) || !bytes.Equal(x.box(upBox), code) {
				x.t.Fatal(x.arm, "not updated")
			}
			if x.account(home).AuthAddr != (basics.Address{}) {
				x.t.Fatal(x.arm, "the wallet has not got its account back")
			}
			x.bad(x.call(akitaUser, upClear, w, flag(true), dynamic(nil))) // so the plugin cannot use it any more
			x.lend(x.wallet)
			// The number of calls before a chunk comes from its place.
			for _, at := range []int{chunk - 1, chunk, 2*chunk - 1, 2 * chunk} {
				group := []tx.Transaction{x.inits(6000)}
				for k := range at / chunk {
					group = append(group, x.loads(k*chunk, []byte{1}))
				}
				x.good(append(group, x.loads(at, []byte("mark")))...)
				if !bytes.Equal(x.box(upBox)[at:at+4], []byte("mark")) {
					x.t.Fatal(x.arm, "chunk at", at)
				}
				x.bad(append(slices.Clone(group[:len(group)-1]), x.loads(at, []byte("mark")))...)
			}
			if revision > 2 {
				x.renew()
				for _, size := range []int{2032, 2033, 4064, 6000} {
					x.lend(x.wallet)
					code := append(padded(size-1), 9)
					r := x.good(append(x.brings(code), x.call(akitaUser, upChild, w, flag(true), x.id64(x.target)))...)
					sent := []byte{}
					inner := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns
					for i, a := range inner[1:] {
						sent = append(sent, a.Txn.ApplicationArgs[2][2:]...)
						if (a.Txn.RekeyTo == home) != (i == len(inner)-2) {
							x.t.Fatal(x.arm, "rekeyed in", i)
						}
					}
					if !bytes.Equal(sent, code) || !bytes.Equal(inner[0].Txn.ApplicationArgs[2], word(uint64(size))) {
						x.t.Fatal(x.arm, "sent", len(sent), "want", size)
					}
				}
				x.lend(x.wallet)
			}
			x.good(x.call(akitaUser, upDelete, w, flag(false)))
			if x.box(upBox) != nil {
				x.t.Fatal(x.arm, "box")
			}
			x.good(x.call(akitaUser, upClear, w, flag(true), dynamic([]byte{11})))
			x.bad(x.call(akitaUser, upDelete, w, flag(true)))
		})

		run("create", func(x *daoUpdates) {
			good := x.creates(word(uint64(x.dao)), dynamic(padded(4)))
			x.id = 1
			for i := range good.ApplicationArgs {
				for _, bad := range [][]byte{nil, good.ApplicationArgs[i][:len(good.ApplicationArgs[i])-1], append(slices.Clone(good.ApplicationArgs[i]), 0)} {
					a := good
					a.ApplicationArgs = slices.Clone(good.ApplicationArgs)
					a.ApplicationArgs[i] = bad
					x.runAt(0, "bad.create", a, x.app(4, "deadbeef"))
				}
				a := good
				a.ApplicationArgs = good.ApplicationArgs[:i]
				x.runAt(0, "short.create", a, x.app(4, "deadbeef"))
			}
			for _, clear := range [][]byte{make([]byte, 128-len("clear_program")), make([]byte, 129-len("clear_program"))} {
				x.runAt(0, "long.create", x.creates(word(1), dynamic(clear)), x.app(4, "deadbeef"))
			}
			for _, schema := range []basics.StateSchema{{}, {NumByteSlice: 3}, {NumUint: 1}, {NumUint: 1, NumByteSlice: 1}} {
				a := good
				a.GlobalStateSchema = schema
				x.runAt(0, "schema.create", a, x.app(4, "deadbeef"))
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.DeleteApplicationOC} {
				a := good
				a.OnCompletion = oc
				x.runAt(0, "action.create", a, x.app(4, "deadbeef"))
			}
			if revision == 4 {
				a := good
				a.ApplicationArgs = slices.Clone(good.ApplicationArgs)
				a.ApplicationArgs[1] = text(string(make([]byte, 122)))
				x.runAt(0, "version.create", a, x.app(4, "deadbeef"))
			}
			x.id = 0
			x.runAt(0, "create", good)
			for _, group := range x.everything(true) { // no algo, and no account
				x.step(group...)
			}
		})

		// Every method in malformed forms.
		run("forms", func(x *daoUpdates) {
			x.ready(nil, map[string][]byte{upBox: padded(9)})
			for i := range x.everything(false) {
				x.renew()
				group := x.everything(false)[i]
				x.variants(x.creates(), group...)
				for _, b := range []byte{0x7f, 0xff, 1} { // only the first bit counts
					a := group[len(group)-1]
					if len(a.ApplicationArgs) > 2 && len(a.ApplicationArgs[2]) == 1 {
						a.ApplicationArgs = slices.Clone(a.ApplicationArgs)
						a.ApplicationArgs[2] = []byte{b}
						x.step(append(group[:len(group)-1:len(group)-1], a)...)
						x.lend(x.wallet)
					}
				}
			}
			_, signature := x.escrow()
			for _, escrow := range [][]byte{nil, {0}, {0, 10}, slices.Concat([]byte{0, 10}, word(7)), slices.Concat([]byte{0, 10}, word(7), []byte{0}),
				slices.Concat([]byte{0, 10}, word(7), []byte{0, 0}), slices.Concat([]byte{0, 11}, word(7), []byte{0, 0, 0}), slices.Concat([]byte{0, 9}, word(7), []byte{0, 0}),
				slices.Concat([]byte{0, 10}, word(7), []byte{0, 1}), slices.Concat([]byte{0, 10}, word(7), []byte{0, 1, 'x'}), slices.Concat([]byte{0, 10}, word(7), []byte{255, 255, 'x'})} {
				x.step(x.call(akitaUser, signature, x.id64(x.wallet), flag(false), x.id64(x.target), escrow))
			}
			x.step(x.call(akitaUser, "unknown()void"))
			x.step(x.app(akitaUser, ""))
		})

		// Wallets and DAOs in every state.
		run("states", func(x *daoUpdates) {
			box := map[string][]byte{upBox: padded(9)}
			x.ready(nil, box)
			home := x.wallet.Address()
			other := x.stands()
			x.set(other, "spending_address", home[:])
			all := func() {
				for i, back := range []bool{false, true} {
					for _, group := range x.everything(back) {
						if x.step(group...) && i > 0 {
							x.lend(x.wallet)
						}
						if len(group) > 1 && x.step(group[len(group)-1]) && i > 0 {
							x.lend(x.wallet)
						}
					}
				}
				x.renew()
			}
			all()
			for _, spending := range []any{nil, uint64(1), []byte{}, home[:31], append(slices.Clone(home[:]), 0), x.addrs[akitaOther][:]} {
				x.set(x.wallet, "spending_address", spending)
				all()
			}
			x.set(x.wallet, "spending_address", home[:])
			for _, wallet := range []any{nil, uint64(0), uint64(other), uint64(1 << 40), word(uint64(x.wallet))} {
				x.set(x.dao, "wallet", wallet)
				all()
			}
			// Another wallet that names the same account.
			real := x.wallet
			for _, id := range []basics.AppIndex{other, 0, 1 << 40, x.id} {
				x.wallet = id
				for _, named := range []basics.AppIndex{real, id} {
					x.set(x.dao, "wallet", uint64(named))
					for _, group := range x.everything(false) {
						x.step(group...)
						x.step(group[len(group)-1])
					}
				}
			}
			x.wallet = real
			x.set(x.dao, "wallet", uint64(real))
			list := bytes.Repeat([]byte{7}, 88)
			for _, apps := range []any{nil, uint64(4), []byte{}, list, append(slices.Clone(list), word(uint64(x.target))[:7]...), append(slices.Clone(list), word(0)...)} {
				x.set(x.dao, "aal", apps)
				x.step(x.call(akitaUser, upRevoke, x.id64(x.wallet), flag(false), word(99)))
			}
			for _, change := range []map[string]any{
				{"akita_dao": nil}, {"akita_dao": uint64(0)}, {"akita_dao": uint64(1 << 40)}, {"clear_program": nil}, {"child_contract_version": nil},
				{"clear_program": []byte{}}, {"clear_program": []byte{99}}, {"child_contract_version": []byte{}}, {"child_contract_version": make([]byte, 100)},
			} {
				x.ready(change, box)
				home = x.wallet.Address()
				for _, back := range []bool{false, true} {
					for _, group := range slices.Backward(x.everything(back)) {
						x.step(group[len(group)-1])
						x.step(group...)
						if x.account(home).AuthAddr != x.id.Address() {
							x.lend(x.wallet)
						}
					}
				}
			}
		})

		// Fees, references and accounts.
		run("references", func(x *daoUpdates) {
			box := map[string][]byte{upBox: padded(9)}
			x.ready(nil, box)
			for i := range x.everything(true) {
				for _, back := range []bool{false, true} {
					last := len(x.everything(back)[i]) - 1
					try := func(change func(a *tx.Transaction)) {
						x.t.Helper()
						group := x.everything(back)[i]
						for j := range group[:last] { // what they bring is no help
							group[j].Fee.Raw = 1000
						}
						change(&group[last])
						if x.step(group...) && back {
							x.lend(x.wallet)
						}
						if last > 0 && x.step(group[last]) && back {
							x.lend(x.wallet)
						}
						if x.account(x.addrs[akitaOwner]).AppParams[x.target].ApprovalProgram[2] == 1 {
							x.renew()
						}
					}
					for fee := uint64(1000); fee < 5000; fee += 1000 {
						try(func(a *tx.Transaction) { a.Fee.Raw = fee })
					}
					for n := range 3 {
						try(func(a *tx.Transaction) { a.ForeignApps = slices.Delete(slices.Clone(a.ForeignApps), n, n+1) })
					}
					try(func(a *tx.Transaction) { a.Boxes = nil })
					try(func(a *tx.Transaction) { a.ForeignApps, a.Boxes = nil, nil })
				}
			}
			// The account belongs to somebody else.
			x.seed(x.schema(), x.state(), 50_000_000, box)
			for _, back := range []bool{false, true} {
				for _, group := range x.everything(back) {
					x.step(group...)
				}
			}
			// A contract that refuses.
			x.ready(nil, box)
			for _, signature := range x.called() {
				x.set(x.target, string(unhex(method(signature))), nil)
				for _, group := range x.everything(false) {
					x.step(group...)
				}
				x.answers(x.target, signature, nil)
			}
		})

		// What stands before a call in its group.
		run("order", func(x *daoUpdates) {
			x.ready(nil, map[string][]byte{upBox: padded(9)})
			w := x.id64(x.wallet)
			elsewhere := func(a tx.Transaction) tx.Transaction { a.ApplicationID = x.target; return a }
			by := func(from int, a tx.Transaction) tx.Transaction { a.Sender = x.addrs[from]; return a }
			with := func(a tx.Transaction, more ...[]byte) tx.Transaction {
				a.ApplicationArgs = append(slices.Clone(a.ApplicationArgs), more...)
				return a
			}
			load := x.loads(0, []byte("ab"))
			_, signature := x.escrow()
			x.set(x.target, string(unhex(method(upInit))), []byte{1})
			x.set(x.target, string(unhex(method(upLoad))), []byte{1})
			for _, before := range [][]tx.Transaction{
				{}, {x.inits(9)}, {x.inits(9), x.call(akitaUser, upDelete, w, flag(false))}, {load}, {x.inits(9), load}, {x.inits(9), x.pay(akitaUser, 1)}, {x.inits(9), load, x.pay(akitaUser, 1)},
				{elsewhere(x.inits(9))}, {x.inits(9), elsewhere(load)}, {by(akitaOther, x.inits(9))}, {x.inits(9), load, by(akitaOther, load)}, {x.inits(9), by(akitaOther, load)},
				{with(x.inits(9), nil)}, {x.inits(9), with(load, nil)}, {x.call(akitaUser, upDelete, w, flag(false))}, {x.call(akitaUser, upClear, w, flag(false), dynamic(padded(4)))},
				{x.inits(9), x.call(akitaUser, signature, w, flag(false), x.id64(x.target), word(1))},
			} {
				for _, call := range []tx.Transaction{load, x.loads(2025, nil), x.loads(2026, nil), x.loads(2027, nil), x.loads(math.MaxInt64, nil), x.call(akitaUser, upApp, w, flag(false), x.id64(x.target)), x.call(akitaUser, upChild, w, flag(false), x.id64(x.target))} {
					x.step(append(slices.Clone(before), call)...)
				}
				x.renew()
				x.set(x.target, string(unhex(method(upInit))), []byte{1})
				x.set(x.target, string(unhex(method(upLoad))), []byte{1})
			}
			// Leaving with a call that looks like one of these runs the clear
			// program only.
			x.joined = []int{akitaUser}
			for n := range 3 {
				x.ready(nil, map[string][]byte{upBox: padded(9)})
				w := x.id64(x.wallet)
				group := [][]tx.Transaction{
					{x.inits(9), x.loads(0, []byte("ab"))},
					{x.loads(0, []byte("ab")), x.call(akitaUser, upApp, w, flag(false), x.id64(x.target))},
					{x.loads(0, []byte("ab")), x.call(akitaUser, upChild, w, flag(false), x.id64(x.target))},
				}[n]
				group[0].OnCompletion = tx.ClearStateOC
				if n < 2 || revision > 2 {
					x.bad(group...)
				}
			}
		})

		// Boxes of every size, also none.
		run("sizes", func(x *daoUpdates) {
			var w []byte
			ready := func(boxes map[string][]byte) {
				x.ready(nil, boxes)
				w = x.id64(x.wallet) // it may be another one
			}
			for _, size := range []int{-1, 0, 1, 3, 4, 2031, 2032, 2033, 4064, 4095, 4096, 4097, 4100, 8191, 8192, 8193, 9000, 12_288} {
				boxes := map[string][]byte{upBox: padded(max(size, 0))}
				if size < 0 {
					boxes = nil
				}
				ready(boxes)
				for _, back := range []bool{false, true} {
					for _, signature := range []string{upApp, upChild} {
						// Nothing but a load can stand before it, and a load of
						// nothing needs a box.
						load := x.call(akitaUser, upLoad, w, word(0), dynamic(nil))
						for _, before := range [][]tx.Transaction{{x.inits(max(size, 0)), load}} {
							call := x.call(akitaUser, signature, w, flag(back), x.id64(x.target))
							call.Boxes = append(call.Boxes, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{})[:8-3]
							call.Fee.Raw = 100_000
							x.step(append(before, call)...)
							if x.account(x.wallet.Address()).AuthAddr != x.id.Address() {
								x.lend(x.wallet)
							}
						}
					}
				}
				x.renew()
				for _, next := range []int{0, 10, 5000} {
					x.step(x.inits(next))
					if size > 5*2048 { // more than the call may read
						x.step(x.inits(next), x.loads(0, nil))
					}
				}
				for _, at := range []int{0, 1990, 2026} {
					for _, n := range []int{0, 1, 100} {
						x.step(x.inits(2026), x.loads(0, nil), x.loads(at, make([]byte, n)))
						x.step(x.inits(2026), x.loads(at, make([]byte, n)))
					}
				}
			}
			ready(nil)
			for _, size := range []uint64{32_768, 32_769, math.MaxUint64} {
				x.step(x.call(akitaUser, upInit, w, text("v"), word(size)))
			}
			ready(map[string][]byte{upBox: padded(9)})
			for _, size := range []uint64{32_769, math.MaxUint64} {
				x.step(x.call(akitaUser, upInit, w, text("v"), word(size)))
			}
			for n := 100; n < 112; n++ { // a state value has 128 bytes with its key
				x.step(x.call(akitaUser, upInit, w, text(string(make([]byte, n))), word(5)))
				x.step(x.call(akitaUser, upClear, w, flag(false), dynamic(make([]byte, n+9))))
			}
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *daoUpdates) {
				rng := rand.New(rand.NewPCG(seed, uint64(revision)))
				x.ready(nil, map[string][]byte{upBox: padded(9)})
				home := x.wallet.Address()
				for range 60 {
					all := x.everything(rng.IntN(3) == 0)
					group := all[rng.IntN(len(all))]
					if rng.IntN(3) == 0 {
						more := all[rng.IntN(len(all))]
						group = append(slices.Clone(group), more...)
					}
					if rng.IntN(4) == 0 {
						i, j := rng.IntN(len(group)), rng.IntN(len(group))
						group = slices.Clone(group)
						group[i], group[j] = group[j], group[i]
					}
					if rng.IntN(6) == 0 {
						group[rng.IntN(len(group))].Sender = x.addrs[akitaOther]
					}
					x.step(group...)
					if x.account(home).AuthAddr != x.id.Address() {
						x.lend(x.wallet)
					}
					if len(x.records)%7 == 0 {
						x.renew()
					}
				}
			})
		}
	})
	if revision == 4 {
		p.done(1540, 1542, 1543) // no box: the call before has found it
	} else {
		p.done()
	}
}

func TestM1AkitaUpdateDAO1(t *testing.T) { akitaUpdates(t, 1) }
func TestM1AkitaUpdateDAO2(t *testing.T) { akitaUpdates(t, 2) }
func TestM1AkitaUpdateDAO3(t *testing.T) { akitaUpdates(t, 3) }
func TestM1AkitaUpdateDAO4(t *testing.T) { akitaUpdates(t, 4) }
