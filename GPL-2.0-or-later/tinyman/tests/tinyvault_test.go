//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	lockCreate      = "create_application"
	lockBudget      = "increase_budget"
	lockInit        = "init"
	lockNew         = "create_lock"
	lockMore        = "increase_lock_amount"
	lockExtend      = "extend_lock_end_time"
	lockCheckpoints = "create_checkpoints"
	lockWithdraw    = "withdraw"
	lockPower       = "get_tiny_power_of"
	lockPowerAt     = "get_tiny_power_of_at"
	lockTotal       = "get_total_tiny_power"
	lockTotalAt     = "get_total_tiny_power_at"
	lockSumAt       = "get_cumulative_power_of_at"
	lockTotalSumAt  = "get_total_cumulative_power_at"
	lockSums        = "get_account_cumulative_power_delta"
	lockTotalSums   = "get_total_cumulative_power_delta"
	lockBox         = "get_box"
	lockPowers      = "delete_account_power_boxes"
	lockState       = "delete_account_state"
)

const tinyUnit = 1_000_000 // of TINY

// lockWorld is a Vault with its token. It works for the tested application and
// for one that stands beside another tested application.
type lockWorld struct {
	*tinyWorld
	tiny  basics.AssetIndex
	vault basics.AppIndex
}

func newLocks(w *world) *lockWorld {
	x := &lockWorld{tinyWorld: &tinyWorld{world: w, uints: 4, pages: 2, fillers: 6}}
	w.id = 1 // the first application created is not the tested one
	x.tiny = x.asset(1 << 60)
	w.id = 0
	return x
}

// open creates the tested Vault and its first power.
func (x *lockWorld) open() {
	x.t.Helper()
	x.start(lockCreate, x.tiny)
	x.use(x.id)
	x.good(x.begins())
}

// companion puts a Vault next to another application that is tested.
func (x *lockWorld) companion(vault pair) {
	x.t.Helper()
	x.id = 1
	x.use(x.deploy(vault, 4, 0, 2, lockCreate, x.tiny))
	x.must("setup.init", x.filled([]tx.Transaction{x.begins()})...)
	x.id = 0
}

func (x *lockWorld) use(id basics.AppIndex) {
	x.vault = id
	x.filler = x.to(id, tinyOwner, lockBudget)
}

func (x *lockWorld) begins() tx.Transaction {
	a := x.to(x.vault, tinyOwner, lockInit)
	a.Fee.Raw, a.ForeignAssets, a.Boxes = 2000, []basics.AssetIndex{x.tiny}, x.refs(tinyOwner)
	return a
}

// stored reads a number of the Vault.
func (x *lockWorld) stored(key string) uint64 {
	return x.account(x.addrs[tinyOwner]).AppParams[x.vault].GlobalState[key].Uint
}

// lock is the state of an account: amount, end, powers and deleted powers.
func (x *lockWorld) lock(who int) (state [4]uint64) {
	b := x.boxOf(x.vault, string(x.addrs[who][:]))
	for i := range state {
		if b != nil {
			state[i] = binary.BigEndian.Uint64(b[8*i:])
		}
	}
	return state
}

func (x *lockWorld) powerBox(who int, index uint64) string {
	return string(x.addrs[who][:]) + string(word(index/21))
}

func totalBox(index uint64) string { return "tp" + string(word(index/21)) }

// powerTime is when the power of an account began, or that of all accounts.
func (x *lockWorld) powerTime(who int, index uint64) uint64 {
	name := totalBox(index)
	if who >= 0 {
		name = x.powerBox(who, index)
	}
	if b := x.boxOf(x.vault, name); b != nil {
		return binary.BigEndian.Uint64(b[index%21*48+8:])
	}
	return 0
}

// refs are the boxes that a change by an account can use, with the new end of
// its lock. The snapshot covers them from then on.
func (x *lockWorld) refs(who int, ends ...uint64) []tx.BoxRef {
	state, count := x.lock(who), x.stored("total_power_count")
	names := []string{string(x.addrs[who][:])}
	for _, i := range []uint64{max(state[2], 1) - 1, state[2]} {
		names = append(names, x.powerBox(who, i))
	}
	for _, i := range []uint64{max(count, 1) - 1, count, count + 8} {
		names = append(names, totalBox(i))
	}
	for _, end := range append(ends, state[1]) {
		names = append(names, "sc"+string(word(end)))
	}
	if count > 0 {
		week := (x.stored("last_total_power_timestamp") + tinyWeek - 1) / tinyWeek // a checkpoint can be at the start of one
		for i := range uint64(10) {
			names = append(names, "sc"+string(word((week+i)*tinyWeek)))
		}
	}
	return x.named(names...)
}

// named makes references of names, each once.
func (x *lockWorld) named(names ...string) (refs []tx.BoxRef) {
	var seen []string
	for _, n := range names {
		if slices.Contains(seen, n) {
			continue
		}
		seen = append(seen, n)
		refs = append(refs, tx.BoxRef{Name: []byte(n)})
		if box := (appBox{x.vault, n}); !slices.Contains(x.others, box) {
			x.others = append(x.others, box)
		}
	}
	return refs
}

func (x *lockWorld) paid(who int, amount uint64) tx.Transaction {
	return x.transfer(who, x.vault.Address(), x.tiny, amount)
}

// week is the end of the nth week from now.
func (x *lockWorld) week(n uint64) uint64 { return (x.now()/tinyWeek + n) * tinyWeek }

func (x *lockWorld) locks(who int, amount, end uint64) []tx.Transaction {
	a := x.to(x.vault, who, lockNew, end)
	a.Boxes = x.refs(who, end)
	return []tx.Transaction{x.paid(who, amount), a}
}

func (x *lockWorld) adds(who int, amount uint64) []tx.Transaction {
	a := x.to(x.vault, who, lockMore)
	a.Boxes = x.refs(who)
	return []tx.Transaction{x.paid(who, amount), a}
}

func (x *lockWorld) extends(who int, end uint64) tx.Transaction {
	a := x.to(x.vault, who, lockExtend, end)
	a.Boxes = x.refs(who, end)
	return a
}

func (x *lockWorld) checks() tx.Transaction {
	a := x.to(x.vault, tinyStranger, lockCheckpoints)
	a.Boxes = x.refs(tinyStranger)
	return a
}

func (x *lockWorld) withdraws(who int) tx.Transaction {
	a := x.to(x.vault, who, lockWithdraw)
	a.Fee.Raw, a.ForeignAssets, a.Boxes = 2000, []basics.AssetIndex{x.tiny}, x.refs(who)
	return a
}

// clears deletes boxes of an account, or all that it has.
func (x *lockWorld) clears(who int, count uint64, all bool) tx.Transaction {
	a := x.to(x.vault, who, lockPowers, count)
	if all {
		a = x.to(x.vault, who, lockState)
	}
	state := x.lock(who)
	names := []string{string(x.addrs[who][:])}
	for i := state[3]; i <= state[2] && i < state[3]+21*6; i += 21 {
		names = append(names, x.powerBox(who, i))
	}
	a.Fee.Raw, a.Boxes = 2000, x.named(names...)
	return a
}

// query asks about an account, or about all if it is negative. The boxes of the
// powers at the given places are named.
func (x *lockWorld) query(who int, method string, args []uint64, places ...uint64) tx.Transaction {
	var names []string
	list := []any{method}
	if who >= 0 {
		names = append(names, string(x.addrs[who][:]))
		list = append(list, x.addrs[who])
	}
	for _, i := range places {
		for _, next := range []uint64{i, i + 1} {
			if who >= 0 {
				names = append(names, x.powerBox(who, next))
			} else {
				names = append(names, totalBox(next))
			}
		}
	}
	for _, n := range args {
		list = append(list, n)
	}
	a := x.to(x.vault, tinyStranger, list...)
	a.Boxes = x.named(names...)
	return a
}

// catchUp makes checkpoints until the total power is that of the present.
func (x *lockWorld) catchUp() {
	for x.stored("last_total_power_timestamp")/tinyWeek < x.now()/tinyWeek {
		x.good(x.checks())
	}
}

func TestM1TinymanVault(t *testing.T) {
	p := tinyPilot(t, "tinymanvault", "tinymanvault", tinyVault, tinyClear9)
	run := func(name string, body func(x *lockWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newLocks(w)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", lockLife)

		run("create", func(x *lockWorld) {
			x.small(lockCreate, x.tiny)
			x.runAt(0, "empty", x.birth())
			x.runAt(0, "other", x.birth(lockInit))
			x.runAt(0, "number", x.birth(lockCreate))
			x.runAt(0, "number", x.birth(lockCreate, make([]byte, 9)))
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
				a := x.birth(lockCreate, x.tiny)
				a.OnCompletion = oc
				x.runAt(0, "action", a)
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
			x.open()
			x.bad(x.ask(tinyOwner, lockCreate, x.tiny))
			x.bad(x.ask(tinyOwner, lockCreate))
			x.bad(x.begins())
			x.bad(x.ask(tinyOwner))
			x.bad(x.ask(tinyOwner, "other"))
			for _, oc := range []tx.OnCompletion{tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.ask(tinyOwner)
				if a.OnCompletion = oc; oc == tx.UpdateApplicationOC {
					a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
				}
				x.bad(a)
			}
		})

		// The start without money, without the asset and without boxes.
		run("init", func(x *lockWorld) {
			x.runAt(0, "create", x.birth(lockCreate, x.tiny))
			x.use(x.id)
			x.bad(x.checks()) // there is no power yet
			x.bad(x.query(-1, lockTotal, nil, 0))
			x.bad(x.query(-1, lockTotalAt, []uint64{x.now(), 0}, 0))
			x.bad(x.locks(tinyAlice, 10*tinyUnit, x.week(10))...)
			x.bad(x.begins())
			for _, amount := range []uint64{100_000, 300_000, 209_699} {
				x.must("setup.fund", x.sends(tinyOwner, x.vault.Address(), amount))
				x.bad(x.begins())
			}
			x.must("setup.fund", x.sends(tinyOwner, x.vault.Address(), 100_000_000))
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.begins()} })
			x.bad(x.begins())
			x.bad(x.locks(tinyAlice, 0, x.week(10))...)
			x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(10))...)
		})

		// Every method in every malformed form.
		run("forms", func(x *lockWorld) {
			x.open()
			one := func(call func() tx.Transaction) {
				x.mangle(func() []tx.Transaction { return []tx.Transaction{call()} })
			}
			x.mangle(func() []tx.Transaction { return x.locks(tinyAlice, 10*tinyUnit, x.week(10)) })
			x.good(x.locks(tinyBob, 10*tinyUnit, x.week(10))...)
			x.mangle(func() []tx.Transaction { return x.adds(tinyBob, 10*tinyUnit) })
			one(func() tx.Transaction { return x.extends(tinyBob, x.lock(tinyBob)[1]+4*tinyWeek) })
			one(x.checks)
			one(x.begins)
			one(func() tx.Transaction { return x.ask(tinyBob, lockBudget) })
			one(func() tx.Transaction { return x.query(tinyBob, lockPower, nil) })
			at := x.powerTime(tinyBob, 0)
			now := x.powerTime(tinyBob, 1)
			one(func() tx.Transaction { return x.query(tinyBob, lockPowerAt, []uint64{at, 0}, 0) })
			one(func() tx.Transaction { return x.query(-1, lockTotal, nil, x.stored("total_power_count")-1) })
			total := x.powerTime(-1, 1)
			one(func() tx.Transaction { return x.query(-1, lockTotalAt, []uint64{total, 1}, 1) })
			one(func() tx.Transaction { return x.query(tinyBob, lockSumAt, []uint64{at, 0}, 0) })
			one(func() tx.Transaction { return x.query(-1, lockTotalSumAt, []uint64{total, 1}, 1) })
			one(func() tx.Transaction { return x.query(tinyBob, lockSums, []uint64{at, now, 0, 1}, 0, 1) })
			one(func() tx.Transaction { return x.query(-1, lockTotalSums, []uint64{total, total, 1, 1}, 1) })
			one(func() tx.Transaction {
				a := x.ask(tinyStranger, lockBox, x.addrs[tinyBob])
				a.Boxes = x.named(string(x.addrs[tinyBob][:]))
				return a
			})
			one(func() tx.Transaction { return x.clears(tinyBob, 0, false) })
			one(func() tx.Transaction { return x.withdraws(tinyBob) })
			one(func() tx.Transaction { return x.clears(tinyBob, 0, true) })
			x.jump(60 * tinyWeek)
			x.catchUp()
			one(func() tx.Transaction { return x.withdraws(tinyBob) })
			one(func() tx.Transaction { return x.clears(tinyBob, 0, true) })
		})

		// What a lock needs: its transfer, its amount and its end.
		run("lock", func(x *lockWorld) {
			x.open()
			other := x.asset(1 << 40)
			end := x.week(10)
			payments := func(call func() tx.Transaction, least uint64) {
				x.bad(call())
				lock := func(change func(a *tx.Transaction)) {
					a := x.paid(tinyAlice, least)
					change(&a)
					x.bad(a, call())
				}
				lock(func(a *tx.Transaction) { a.Sender = x.addrs[tinyBob] })
				lock(func(a *tx.Transaction) { a.AssetReceiver = x.addrs[tinyBob] })
				lock(func(a *tx.Transaction) { a.AssetAmount, a.XferAsset = 0, other }) // needs no holding
				lock(func(a *tx.Transaction) { *a = x.pay(tinyAlice, least) })
				lock(func(a *tx.Transaction) { *a = x.ask(tinyAlice, lockBudget) })
				lock(func(a *tx.Transaction) { a.AssetAmount = least - 1 })
				lock(func(a *tx.Transaction) { a.AssetAmount = 0 })
			}
			locks := func() tx.Transaction { return x.locks(tinyAlice, 0, end)[1] }
			payments(locks, 10*tinyUnit)
			for _, end := range []uint64{0, end + 1, end - 1, x.week(1), x.week(4), x.week(210), x.week(209), math.MaxUint64, math.MaxUint64 / tinyWeek * tinyWeek} {
				x.bad(x.locks(tinyAlice, 10*tinyUnit, end)...)
			}
			for _, a := range [][]tx.Transaction{x.locks(tinyBob, 10*tinyUnit, x.week(5)), x.locks(tinyCarol, math.MaxUint64>>5, x.week(208))} {
				x.good(a...)
			}
			x.bad(x.adds(tinyAlice, 10*tinyUnit)...) // has no lock yet
			x.bad(x.extends(tinyAlice, x.week(20)))
			x.bad(x.withdraws(tinyAlice))
			x.bad(x.clears(tinyAlice, 0, false))
			x.bad(x.clears(tinyAlice, 0, true))
			x.good(x.locks(tinyAlice, 10*tinyUnit, end)...)
			x.bad(x.locks(tinyAlice, 10*tinyUnit, end)...)
			x.bad(x.withdraws(tinyAlice))
			payments(func() tx.Transaction { return x.adds(tinyAlice, 0)[1] }, 10*tinyUnit)
			x.good(x.adds(tinyAlice, 10*tinyUnit)...)
			for _, next := range []uint64{0, end, end + tinyWeek, end + 3*tinyWeek, end + 4*tinyWeek + 1, x.week(209), math.MaxUint64 / tinyWeek * tinyWeek} {
				x.bad(x.extends(tinyAlice, next))
			}
			x.good(x.extends(tinyAlice, end+4*tinyWeek))
			x.good(x.extends(tinyAlice, x.week(208)))
			x.bad(x.extends(tinyAlice, x.week(212)))
			// The last moment of a lock and the first after it.
			end = x.lock(tinyBob)[1]
			x.at(end - tinyWeek)
			x.catchUp()
			x.at(end - 1000)
			x.good(x.query(tinyBob, lockPower, nil))
			x.good(x.adds(tinyBob, 10*tinyUnit)...)
			for _, at := range []uint64{end - 1, end, end + 1} {
				for _, call := range []func() []tx.Transaction{
					func() []tx.Transaction { return []tx.Transaction{x.query(tinyBob, lockPower, nil)} },
					func() []tx.Transaction { return x.adds(tinyBob, 10*tinyUnit) },
					func() []tx.Transaction { return []tx.Transaction{x.extends(tinyBob, end+4*tinyWeek)} },
					func() []tx.Transaction { return []tx.Transaction{x.withdraws(tinyBob)} },
				} {
					x.at(at)
					if group := call(); at >= end || string(group[len(group)-1].ApplicationArgs[0]) != lockExtend {
						x.send(group...) // an extension in time would move the end
					}
				}
			}
		})

		// Only when a week begins can a lock have exactly the shortest or the
		// longest time.
		run("limits", func(x *lockWorld) {
			x.open()
			for range 2 {
				start := x.week(1)
				x.at(start)
				x.catchUp()
				for i, who := range []int{tinyAlice, tinyBob} {
					for _, weeks := range [][]uint64{{3, 4}, {209, 208}}[i] {
						x.at(start)
						if x.lock(who)[0] == 0 {
							x.send(x.locks(who, 10*tinyUnit, start+weeks*tinyWeek)...)
						} else {
							x.send(x.extends(who, start+weeks*tinyWeek))
						}
					}
					if r := x.records[len(x.records)-1]; x.lock(who)[0] == 0 {
						x.t.Fatal(x.arm, "no lock of", who, x.now()-start, r.Failure)
					}
				}
			}
			start := x.week(1)
			x.at(start)
			x.catchUp()
			x.at(start)
			end := x.lock(tinyAlice)[1]
			x.good(x.extends(tinyAlice, start+208*tinyWeek))
			// The last moment for an extension.
			x.at(end)
			x.catchUp()
			x.good(x.locks(tinyCarol, 10*tinyUnit, x.week(5))...)
			end = x.lock(tinyCarol)[1]
			x.at(end - tinyWeek)
			x.catchUp()
			x.at(end - 1)
			x.good(x.extends(tinyCarol, end+4*tinyWeek))
		})

		// Withdrawing without a holding and with a frozen one, and twice.
		run("withdraw", func(x *lockWorld) {
			x.open()
			x.good(x.locks(tinyAlice, 1<<60, x.week(5))...)
			x.good(x.locks(tinyBob, 1<<59, x.week(6))...)
			x.jump(8 * tinyWeek)
			x.catchUp()
			close := x.transfer(tinyAlice, x.addrs[tinyOwner], x.tiny, 0)
			close.AssetCloseTo = x.addrs[tinyOwner]
			x.must("setup.close", close)
			x.bad(x.withdraws(tinyAlice))
			x.must("setup.open", x.transfer(tinyAlice, x.addrs[tinyAlice], x.tiny, 0), x.frozen(x.addrs[tinyAlice], x.tiny, true))
			x.bad(x.withdraws(tinyAlice))
			x.must("setup.thaw", x.frozen(x.addrs[tinyAlice], x.tiny, false), x.frozen(x.vault.Address(), x.tiny, true))
			x.bad(x.withdraws(tinyAlice))
			x.must("setup.thaw", x.frozen(x.vault.Address(), x.tiny, false))
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.withdraws(tinyBob)} })
			x.good(x.withdraws(tinyAlice))
			x.bad(x.withdraws(tinyAlice))
			x.bad(x.adds(tinyAlice, 10*tinyUnit)...)
			x.bad(x.extends(tinyAlice, x.week(20)))
			x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(20))...)
			x.good(x.adds(tinyAlice, 10*tinyUnit)...)
		})

		// Too many weeks for one call.
		run("late", func(x *lockWorld) {
			x.open()
			x.good(x.locks(tinyAlice, 1000*tinyUnit, x.week(60))...)
			for _, weeks := range []uint64{8, 9, 10, 20} {
				x.jump(weeks * tinyWeek)
				x.step(x.filled(x.locks(tinyBob, 10*tinyUnit, x.week(80+weeks)))...)
				x.step(x.filled(x.adds(tinyAlice, 10*tinyUnit))...)
				x.step(x.filled([]tx.Transaction{x.extends(tinyAlice, x.week(70+2*weeks))})...)
				last := x.stored("total_power_count") - 1
				x.send(x.query(-1, lockTotal, nil, last))
				x.send(x.query(-1, lockTotalAt, []uint64{x.now(), last}, last))
				x.send(x.query(-1, lockTotalSumAt, []uint64{x.now(), last}, last))
				x.good(x.checks())
				x.good(x.checks())
				x.good(x.adds(tinyAlice, 10*tinyUnit)...)
				x.catchUp()
			}
		})

		// Questions about all moments near all powers.
		run("questions", lockQuestions)
		run("references", lockReferences)

		// More powers than one box holds, and their end.
		run("boxes", func(x *lockWorld) {
			x.open()
			x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(5))...)
			for i := range uint64(64) {
				if i%21 == 19 || i%21 == 20 {
					for _, n := range []uint64{0, 1, 2, 1 << 62, math.MaxUint64, math.MaxUint64 / 21, math.MaxUint64/21 + 1} {
						if n <= 2 && x.lock(tinyAlice)[2] > x.lock(tinyAlice)[3]+21*n {
							continue
						}
						x.bad(x.clears(tinyAlice, n, false))
					}
				}
				x.good(x.adds(tinyAlice, 10*tinyUnit)...)
				if i%5 == 0 {
					x.good(x.query(tinyAlice, lockPowerAt, []uint64{x.powerTime(tinyAlice, i), i}, i))
				}
			}
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.clears(tinyAlice, 2, false)} })
			x.good(x.clears(tinyAlice, 0, false))
			x.good(x.clears(tinyAlice, 1, false))
			x.bad(x.query(tinyAlice, lockPowerAt, []uint64{x.powerTime(tinyAlice, 21), 3}, 3))
			x.bad(x.clears(tinyAlice, 0, true)) // still locked
			x.jump(9 * tinyWeek)
			x.catchUp()
			x.good(x.withdraws(tinyAlice))
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.clears(tinyAlice, 0, true)} })
			x.good(x.clears(tinyAlice, 0, true))
			if x.boxOf(x.vault, string(x.addrs[tinyAlice][:])) != nil {
				x.t.Fatal("the state is still there")
			}
			x.good(x.query(tinyAlice, lockPower, nil))
			x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(5))...)
		})

		// A withdrawn account with two boxes left.
		run("two-boxes", func(x *lockWorld) {
			x.open()
			x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(5))...)
			for range 24 {
				x.good(x.adds(tinyAlice, 10*tinyUnit)...)
			}
			x.jump(6 * tinyWeek)
			x.catchUp()
			x.good(x.withdraws(tinyAlice))
			a := x.clears(tinyAlice, 0, true)
			a.Boxes = a.Boxes[:2] // not the second one
			x.bad(a)
			x.good(x.clears(tinyAlice, 0, true))
		})

		// Four locks that end together. Each loses almost a unit of power when it
		// is rounded down, so that the total reaches zero before its slope ends.
		run("rounding", func(x *lockWorld) {
			x.open()
			for range 6 {
				now := x.now()
				for who := tinyAlice; who <= tinyManager; who++ {
					x.at(now)
					call, amount := x.locks(who, 0, x.week(5)), uint64(10*tinyUnit)
					for left := x.week(5) - x.now(); amount*left%(208*tinyWeek) < 200*tinyWeek; amount++ {
					}
					call[0].AssetAmount = amount
					x.good(call...)
				}
				x.jump(5 * tinyWeek)
				x.catchUp()
				for who := tinyAlice; who <= tinyManager; who++ {
					x.good(x.withdraws(who))
				}
			}
		})

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x *lockWorld) { x.open(); lockRandom(x, seed, 120) })
		}
	})
	p.done()
}

// lockLife checks amounts and powers against values worked out here.
func lockLife(x *lockWorld) {
	x.open()
	start := x.powerTime(-1, 0)
	end := x.week(20)
	amount := uint64(1000 * tinyUnit)
	at := x.now()
	r := x.good(x.locks(tinyAlice, amount, end)...)
	power := func(amount, at uint64) []byte {
		slope := new(big.Int).Div(new(big.Int).Lsh(new(big.Int).SetUint64(amount), 64), new(big.Int).SetUint64(4*52*tinyWeek))
		return word(new(big.Int).Rsh(slope.Mul(slope, new(big.Int).SetUint64(end-at)), 64).Uint64())
	}
	if got := r.Txns[1].Txn.EvalDelta.Logs; len(got) != 4 || got[0][:4] != string(unhex(method("account_power(address,uint64,uint64,uint64,uint128,uint128)"))) || got[3][36:] != string(words(amount, end)) {
		x.t.Fatalf("%s: logs %x", x.arm, got)
	}
	x.returns(x.good(x.query(tinyAlice, lockPowerAt, []uint64{at, 0}, 0)), 0, power(amount, at))
	x.jump(3 * tinyWeek)
	now := x.now()
	x.returns(x.good(x.query(tinyAlice, lockPower, nil)), 0, power(amount, now))
	x.catchUp()
	last := x.stored("total_power_count") - 1
	x.returns(x.good(x.query(-1, lockTotalAt, []uint64{at, 1}, 1)), 0, power(amount, at))
	// The sum over the whole time is that of a triangle.
	x.jump(end - x.now() - 100)
	x.catchUp()
	x.jump(100)
	x.catchUp()
	last = x.stored("total_power_count") - 1
	sum := func(r simulation.TxnGroupResult) float64 {
		log := r.Txns[0].Txn.EvalDelta.Logs[0]
		return float64(binary.BigEndian.Uint64([]byte(log[4:])))*math.Exp2(64) + float64(binary.BigEndian.Uint64([]byte(log[12:])))
	}
	want := float64(binary.BigEndian.Uint64(power(amount, at))) * float64(end-at) / 2
	for _, a := range []tx.Transaction{
		x.query(tinyAlice, lockSums, []uint64{start, end, 0, 0}, 0),
		x.query(-1, lockTotalSums, []uint64{start, x.powerTime(-1, last), 0, last}, 0, last),
	} {
		if got := sum(x.good(a)); math.Abs(got/want-1) > 1e-6 {
			x.t.Fatal(x.arm, "sum", got, want)
		}
	}
	x.returns(x.good(x.query(tinyAlice, lockPower, nil)), 0, word(0))
	had := x.account(x.addrs[tinyAlice]).Assets[x.tiny].Amount
	x.good(x.withdraws(tinyAlice))
	if got := x.account(x.addrs[tinyAlice]).Assets[x.tiny].Amount; got != had+amount || x.stored("total_locked_amount") != 0 {
		x.t.Fatal(x.arm, "paid", got-had)
	}
}

// lockQuestions asks every question about moments near each power, with the
// right index and with its neighbours.
func lockQuestions(x *lockWorld) {
	x.open()
	x.send(x.query(tinyAlice, lockPower, nil)) // has no box
	for _, method := range []string{lockPowerAt, lockSumAt} {
		x.send(x.query(tinyAlice, method, []uint64{x.now(), 0}, 0))
		x.send(x.query(tinyAlice, method, []uint64{x.now() + 100, 0}, 0))
	}
	x.bad(x.query(tinyAlice, lockSumAt, []uint64{0, 7}, 7))
	x.bad(x.query(tinyAlice, lockSums, []uint64{0, 1, 7, 8}, 7))
	x.jump(100)
	x.good(x.locks(tinyAlice, 1000*tinyUnit, x.week(6))...)
	x.jump(2 * tinyWeek)
	x.good(x.adds(tinyAlice, 77*tinyUnit)...)
	x.jump(1000)
	x.good(x.extends(tinyAlice, x.week(9)))
	x.good(x.locks(tinyBob, 12_345_678, x.week(5))...)
	x.jump(6 * tinyWeek)
	x.good(x.checks())
	x.jump(6 * tinyWeek)
	x.catchUp()
	x.good(x.withdraws(tinyAlice))
	for _, who := range []int{tinyAlice, tinyBob, -1} {
		one, sum, sums := lockPowerAt, lockSumAt, lockSums
		count := x.stored("total_power_count")
		if who >= 0 {
			count = x.lock(who)[2]
		} else {
			one, sum, sums = lockTotalAt, lockTotalSumAt, lockTotalSums
		}
		var times []uint64
		for i := range count {
			times = append(times, x.powerTime(who, i))
		}
		times = append(times, x.now())
		for i := range count + 1 {
			for _, at := range []uint64{times[i] - 1, times[i], times[i] + 1, times[min(i+1, count)] - 1, times[min(i+1, count)], 0, math.MaxUint64} {
				if i > 5 && at != times[i] {
					continue
				}
				x.send(x.query(who, one, []uint64{at, i}, i))
				x.send(x.query(who, sum, []uint64{at, i}, i))
				x.send(x.query(who, sums, []uint64{times[0], at, 0, i}, 0, i))
				x.send(x.query(who, sums, []uint64{at, times[0], i, 0}, 0, i))
			}
		}
		x.send(x.query(who, one, []uint64{x.now(), math.MaxUint64}, 0))
		x.send(x.query(who, sum, []uint64{x.now(), math.MaxUint64}, 0))
		x.lacks(func() []tx.Transaction { return []tx.Transaction{x.query(who, one, []uint64{times[0], 0}, 0)} })
		x.lacks(func() []tx.Transaction { return []tx.Transaction{x.query(who, sum, []uint64{times[0], 0}, 0)} })
	}
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.query(tinyAlice, lockPower, nil)} })
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.query(-1, lockTotal, nil, 20)} })
	for _, name := range []string{string(x.addrs[tinyAlice][:]), x.powerBox(tinyAlice, 0), totalBox(0), "none", string(make([]byte, 64)), string(make([]byte, 65)), ""} {
		a := x.ask(tinyStranger, lockBox, name)
		x.send(a)
		if a.Boxes = x.named(name); len(name) != 0 && len(name) < 65 {
			x.good(a)
		}
	}
}

// lockReferences leaves out each box, and all but the first ones. A week passes
// before each call, so that all of them make checkpoints.
func lockReferences(x *lockWorld) {
	x.open()
	x.good(x.locks(tinyAlice, 10*tinyUnit, x.week(100))...)
	x.good(x.locks(tinyBob, 10*tinyUnit, x.week(5))...)
	for i, call := range []func() []tx.Transaction{
		func() []tx.Transaction { return x.locks(tinyCarol, 10*tinyUnit, x.week(9)) },
		func() []tx.Transaction { return x.adds(tinyAlice, 10*tinyUnit) },
		func() []tx.Transaction {
			return []tx.Transaction{x.extends(tinyAlice, x.lock(tinyAlice)[1]+4*tinyWeek)}
		},
		func() []tx.Transaction { return []tx.Transaction{x.checks()} },
		func() []tx.Transaction { return []tx.Transaction{x.withdraws(tinyBob)} },
	} {
		boxes := func(change func([]tx.BoxRef) []tx.BoxRef) {
			x.catchUp()
			x.jump(tinyWeek)
			group := call()
			last := &group[len(group)-1]
			last.Boxes = change(last.Boxes)
			x.send(group...)
		}
		for n := range 12 {
			boxes(func(all []tx.BoxRef) []tx.BoxRef { return all[:min(n, len(all))] })
			if i > 0 {
				boxes(func(all []tx.BoxRef) []tx.BoxRef { return without(all, n) })
			}
		}
	}
}

// lockRandom makes calls that are mostly good, with some weeks between them.
func lockRandom(x *lockWorld, seed uint64, steps int) {
	rng := rand.New(rand.NewPCG(seed, 107))
	for range steps {
		who := tinyAlice + rng.IntN(3)
		state := x.lock(who)
		switch rng.IntN(14) {
		case 0, 1:
			x.jump([]uint64{1, 86_400, rng.Uint64N(tinyWeek), rng.Uint64N(12 * tinyWeek)}[rng.IntN(4)])
		case 2, 3:
			x.send(x.locks(who, tinyUnit*(rng.Uint64N(1<<20)+9), x.week(4+rng.Uint64N(20)))...)
		case 4, 5:
			x.send(x.adds(who, tinyUnit*(rng.Uint64N(1000)+9))...)
		case 6:
			x.send(x.extends(who, max(state[1], x.week(0))+tinyWeek*(3+rng.Uint64N(12))))
		case 7:
			x.send(x.checks())
		case 8:
			x.send(x.withdraws(who))
		case 9:
			x.send(x.clears(who, rng.Uint64N(2), rng.IntN(2) == 0))
		case 10:
			x.send(x.query(who, lockPower, nil))
			x.send(x.query(-1, lockTotal, nil, x.stored("total_power_count")-1))
		default:
			method := rng.IntN(2)
			names, count := [2]string{lockPowerAt, lockSumAt}, state[2]
			if rng.IntN(2) == 0 {
				who, names, count = -1, [2]string{lockTotalAt, lockTotalSumAt}, x.stored("total_power_count")
			}
			i := rng.Uint64N(count + 1)
			at := x.powerTime(who, i)
			x.send(x.query(who, names[method], []uint64{at + rng.Uint64N(tinyWeek), i}, i))
			from := rng.Uint64N(i + 1)
			name := map[bool]string{true: lockSums, false: lockTotalSums}[who >= 0]
			x.send(x.query(who, name, []uint64{x.powerTime(who, from), at + rng.Uint64N(1000), from, i}, from, i))
		}
	}
}

// TestM1TinymanVaultCheckpoints lets one to ten weeks pass and compares what a
// call needs that makes the checkpoints of them, by itself or before a change of
// a lock. No lock, locks that go on and locks that end in this time.
func TestM1TinymanVaultCheckpoints(t *testing.T) {
	p := tinyPilot(t, "tinymanvault", "tinymanvault", tinyVault, tinyClear9)
	needs := map[string]map[string]int{"R2": {}, "TealGo": {}}
	for _, kind := range []string{"none", "long", "ending"} {
		p.run(kind, func(w *world) {
			w.light = true
			x := newLocks(w)
			x.open()
			x.jump(100)
			if kind != "none" {
				x.good(x.locks(tinyAlice, 1000*tinyUnit, x.week(150))...)
			}
			if kind == "ending" {
				x.good(x.locks(tinyBob, 1<<50, x.week(5))...)
				x.good(x.extends(tinyAlice, x.week(154)))
				x.good(x.locks(tinyOwner, 12_345_678, x.week(7))...)
			}
			for weeks := range 11 {
				groups := map[string][]tx.Transaction{"checkpoints": {x.checks()}}
				if kind != "ending" && weeks < 9 {
					groups["new lock"] = x.locks(tinyBob, 50*tinyUnit, x.week(20))
				}
				if kind != "none" && weeks < 9 {
					groups["larger lock"] = x.adds(tinyAlice, 77*tinyUnit)
					groups["longer lock"] = []tx.Transaction{x.extends(tinyAlice, x.week(200))}
				}
				for _, name := range slices.Sorted(maps.Keys(groups)) {
					index := len(groups[name]) - 1
					n, e := x.needs(index, x.filled(groups[name])...)
					if e != nil {
						t.Fatal(x.arm, kind, weeks, name, e)
					}
					needs[x.arm][fmt.Sprintf("%s, %s, %02d weeks", kind, name, weeks)] = n
				}
				x.jump(tinyWeek)
			}
		}, tinyStart)
	}
	sameNeeds(t, needs)
}
