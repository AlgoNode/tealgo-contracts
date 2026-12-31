//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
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
	rewardBudget  = "increase_budget"
	rewardInit    = "init"
	rewardPeriod  = "create_reward_period"
	rewardClaim   = "claim_rewards"
	rewardAmount  = "set_reward_amount"
	rewardManager = "set_manager"
	rewardSecond  = "set_rewards_manager"
	rewardBox     = "get_box"
	rewardUpdate  = "update_application"
)

// rewardWorld is a Rewards application with the original Vault or with a
// program that gives the answers of a test.
type rewardWorld struct {
	*voteWorld
}

func newRewards(w *world, vault *pair) *rewardWorld {
	x := &rewardWorld{newVotes(w, vault)}
	x.uints, x.slices, x.pages = 5, 2, 1
	if vault == nil {
		x.sums(1<<70, 1<<72)
	}
	return x
}

func wide(n float64) []byte {
	return words(uint64(n/math.Exp2(64)), uint64(math.Mod(n, math.Exp2(64))))
}

// sums are the powers over a time that the program answers with.
func (x *rewardWorld) sums(one, all float64) {
	x.fake.set(x.vault, lockSums, append([]byte("\x15\x1f\x7c\x75"), wide(one)...))
	x.fake.set(x.vault, lockTotalSums, append([]byte("\x15\x1f\x7c\x75"), wide(all)...))
}

func (x *rewardWorld) begin() {
	x.t.Helper()
	x.start("create_application", x.tiny, x.vault)
}

func (x *rewardWorld) holds(key string) uint64 { return x.state()[key].Uint }

func (x *rewardWorld) say(from int, method string, args ...any) tx.Transaction {
	return x.ask(from, append([]any{method}, args...)...)
}

func (x *rewardWorld) starts(from int, amount uint64) tx.Transaction {
	a := x.say(from, rewardInit, amount)
	a.Fee.Raw, a.ForeignAssets, a.Boxes = 2000, []basics.AssetIndex{x.tiny}, x.own("rh"+string(word(0)))
	return a
}

func (x *rewardWorld) pays(from int, amount uint64) tx.Transaction {
	a := x.say(from, rewardAmount, amount)
	a.Boxes = x.own("rh" + string(word(x.holds("reward_history_count")/16)))
	return a
}

// powerAt is the index of the last power that began at a time or before.
func (x *rewardWorld) powerAt(who int, at uint64) uint64 {
	count := x.stored("total_power_count")
	if who >= 0 {
		count = x.lock(who)[2]
	}
	for i := count; i > 0; i-- {
		if x.powerTime(who, i-1) <= at {
			return i - 1
		}
	}
	return 0
}

func (x *rewardWorld) periodStart(i uint64) uint64 {
	return x.holds("first_period_timestamp") + i*tinyWeek
}

// closes makes the next period, with the given entry of the reward amounts.
func (x *rewardWorld) closes(entry uint64) tx.Transaction {
	n := x.holds("reward_period_count")
	one, two := uint64(3), uint64(4)
	x.beside = nil
	if x.fake == nil {
		one, two = x.powerAt(-1, x.periodStart(n)), x.powerAt(-1, x.periodStart(n+1))
		x.beside = x.named(totalBox(one), totalBox(one+1), totalBox(two), totalBox(two+1))
	}
	a := x.say(tinyStranger, rewardPeriod, one, two, entry)
	a.Fee.Raw, a.ForeignApps = 2000, []basics.AppIndex{x.vault}
	boxes := x.own("rp" + string(word(n/42)))
	for _, i := range []uint64{entry / 16, (entry + 1) / 16} {
		if name := "rh" + string(word(i)); i < 100 && string(boxes[len(boxes)-1].Name) != name {
			boxes = append(boxes, x.own(name)...)
		}
	}
	a.Boxes = boxes
	return a
}

// claims asks for some periods.
func (x *rewardWorld) claims(who int, first, count uint64) tx.Transaction {
	var indexes []byte
	x.beside = nil
	var names []string
	for i := range min(count, 20) + 1 {
		n := i
		if x.fake == nil {
			n = x.powerAt(who, x.periodStart(first+i))
			names = append(names, string(x.addrs[who][:]), x.powerBox(who, n), x.powerBox(who, n+1))
		}
		indexes = append(indexes, word(n)...)
	}
	x.beside = x.named(names...)
	a := x.say(who, rewardClaim, first, count, indexes)
	a.Fee.Raw, a.ForeignApps, a.ForeignAssets = 2000+1000*min(count, 20), []basics.AppIndex{x.vault}, []basics.AssetIndex{x.tiny}
	var boxes []tx.BoxRef
	for _, name := range []string{"rp" + string(word(first/42)), "rp" + string(word((first+min(count, 20))/42)),
		"c" + string(x.addrs[who][:]) + string(word(first/8096)), "c" + string(x.addrs[who][:]) + string(word((first+min(count, 20))/8096))} {
		if !slices.ContainsFunc(boxes, func(b tx.BoxRef) bool { return string(b.Name) == name }) {
			boxes = append(boxes, x.own(name)...)
		}
	}
	a.Boxes = boxes
	return a
}

func (x *rewardWorld) held(who int) uint64 {
	return x.account(x.addrs[who]).Assets[x.tiny].Amount
}

// rewarded reads the amounts of a claim from its event.
func (x *rewardWorld) rewarded(r simulation.TxnGroupResult) (total uint64, each []uint64) {
	log := []byte(r.Txns[0].Txn.EvalDelta.Logs[0])
	if len(log) < 62 || !bytes.Equal(log[:4], unhex(method("claim_rewards(address,uint64,uint64,uint64,uint64[])"))) {
		x.t.Fatalf("%s: logged %x", x.arm, log)
	}
	for b := log[62:]; len(b) > 0; b = b[8:] {
		each = append(each, binary.BigEndian.Uint64(b))
	}
	return binary.BigEndian.Uint64(log[36:]), each
}

func TestM1TinymanRewards(t *testing.T) {
	p := tinyPilot(t, "tinymanrewards", "tinymanrewards", tinyRewards, tinyClear9)
	vault := &pair{audit(t, tinyVault), audit(t, tinyClear9)}
	run := func(name string, vault *pair, body func(x *rewardWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newRewards(w, vault)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", vault, rewardLife)

		run("create", nil, func(x *rewardWorld) {
			x.small("create_application", x.tiny, x.vault)
			for _, args := range [][]any{nil, {"other"}, {"create_application"}, {"create_application", 1}, {"create_application", 1, make([]byte, 9)}, {rewardUpdate}} {
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.UpdateApplicationOC} {
					a := x.birth(args...)
					a.OnCompletion = oc
					x.runAt(0, "other", a)
				}
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
				a := x.birth("create_application", x.tiny, x.vault)
				a.OnCompletion = oc
				x.runAt(0, "action", a)
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
			x.runAt(0, "create", x.birth("create_application", x.tiny, x.vault))
			x.bad(x.say(tinyOwner, "create_application", x.tiny, x.vault))
			x.bad(x.starts(tinyOwner, 5)) // no money
			for _, amount := range []uint64{100_000, 100_000, 7_699, 5000, 104_000} {
				x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), amount))
				x.send(x.starts(tinyOwner, 5))
			}
			x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 10_000_000))
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.starts(tinyOwner, 5)} })
			x.send(x.starts(tinyOwner, 5))
			x.bad(x.starts(tinyOwner, 5))
		})

		run("forms", vault, rewardForms)

		// Every method from every account, and a new manager of each kind.
		run("roles", nil, func(x *rewardWorld) {
			x.begin()
			calls := func() {
				for from := tinyOwner; from <= tinyStranger; from++ {
					x.send(x.pays(from, 5))
					x.send(x.starts(from, 5))
					x.send(x.pays(from, 5))
					a := x.ask(from, rewardUpdate)
					a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
					x.send(a)
				}
			}
			x.bad(x.say(tinyManager, rewardManager, x.addrs[tinyManager]))
			x.bad(x.say(tinyManager, rewardSecond, x.addrs[tinyManager]))
			x.good(x.say(tinyOwner, rewardSecond, x.addrs[tinyManager]))
			calls()
			x.good(x.say(tinyOwner, rewardManager, x.addrs[tinyAlice]))
			x.bad(x.say(tinyOwner, rewardSecond, x.addrs[tinyManager]))
			x.bad(x.say(tinyManager, rewardManager, x.addrs[tinyManager]))
			x.good(x.say(tinyAlice, rewardSecond, x.addrs[tinyBob]))
			calls()
			x.good(x.say(tinyAlice, rewardManager, make([]byte, 32)))
			x.bad(x.say(tinyAlice, rewardManager, x.addrs[tinyAlice]))
		})

		// The reward amounts in all places of their list and around each time.
		run("amounts", nil, rewardAmounts)

		// More periods than one box holds.
		run("periods", nil, func(x *rewardWorld) {
			x.begin()
			x.fillers = 2
			x.good(x.starts(tinyOwner, 1000))
			x.must("setup.tokens", x.transfer(tinyAlice, x.id.Address(), x.tiny, 1<<40))
			x.jump(100 * tinyWeek)
			for range 90 {
				x.good(x.closes(0))
			}
			for _, first := range []uint64{0, 41, 43, 83, 85, 88} {
				x.good(x.claims(tinyBob, first, 1))
				x.bad(x.claims(tinyBob, first, 1))
				x.good(x.claims(tinyCarol, first, 2))
				x.bad(x.claims(tinyCarol, first+1, 1))
			}
			x.send(x.claims(tinyBob, 80, 5)) // has one that was claimed
			for _, first := range []uint64{89, 90, 125, 126, 8095, 8096, math.MaxUint64, math.MaxUint64 / tinyWeek, math.MaxUint64/tinyWeek + 1} {
				for count := range uint64(3) {
					x.send(x.claims(tinyAlice, first, count))
				}
			}
		})

		run("answers", nil, rewardAnswers)

		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), vault, func(x *rewardWorld) { rewardRandom(x, seed) })
			run(fmt.Sprint("fake-", seed), nil, func(x *rewardWorld) { rewardRandom(x, seed) })
		}
	})
	p.done(614) // follows a jump and has no label
}

// rewardLife lets three accounts share the rewards of some weeks.
func rewardLife(x *rewardWorld) {
	x.begin()
	x.good(x.starts(tinyOwner, 1000*tinyUnit))
	x.must("setup.tokens", x.transfer(tinyManager, x.id.Address(), x.tiny, 1<<50))
	if first := x.periodStart(0); first%tinyWeek != 0 || first <= x.now() || first > x.now()+tinyWeek {
		x.t.Fatal(x.arm, "first period", first)
	}
	x.bad(x.closes(0)) // it is not over
	for range 6 {
		x.jump(tinyWeek)
		x.catchUp()
	}
	for x.periodStart(x.holds("reward_period_count")+1) <= x.now() {
		x.good(x.closes(0))
	}
	x.bad(x.closes(0))
	count := x.holds("reward_period_count")
	if count < 5 {
		x.t.Fatal(x.arm, count, "periods")
	}
	sum := make([]uint64, count)
	for _, who := range []int{tinyAlice, tinyBob, tinyCarol} {
		had := x.held(who)
		total, each := x.rewarded(x.good(x.claims(who, 0, count)))
		if x.held(who) != had+total || len(each) != int(count) {
			x.t.Fatal(x.arm, "paid", x.held(who)-had, "of", total)
		}
		for i, n := range each {
			sum[i] += n
		}
		x.bad(x.claims(who, 0, count))
	}
	for _, n := range sum { // they have all the power, and each part is rounded down
		if n > 1000*tinyUnit || n < 1000*tinyUnit-3 {
			x.t.Fatal(x.arm, "shared", sum)
		}
	}
	x.bad(x.claims(tinyStranger, 0, 1))
}

func rewardForms(x *rewardWorld) {
	x.begin()
	one := func(call func() tx.Transaction) {
		x.t.Helper()
		x.mangle(func() []tx.Transaction { return []tx.Transaction{call()} })
	}
	one(func() tx.Transaction { return x.starts(tinyOwner, 1000*tinyUnit) })
	one(func() tx.Transaction { return x.pays(tinyOwner, 1000*tinyUnit) })
	x.must("setup.tokens", x.transfer(tinyManager, x.id.Address(), x.tiny, 1<<50))
	for range 25 {
		x.jump(tinyWeek)
		x.catchUp()
	}
	one(func() tx.Transaction { return x.closes(0) })
	for x.periodStart(x.holds("reward_period_count")+1) <= x.now() {
		x.send(x.closes(x.holds("reward_history_count") - 1))
		x.good(x.closes(x.holds("reward_history_count") - 1))
	}
	period := uint64(0)
	one(func() tx.Transaction { period++; return x.claims(tinyAlice, period-1, 1) })
	for _, method := range []string{rewardManager, rewardSecond} {
		one(func() tx.Transaction { return x.say(tinyOwner, method, x.addrs[tinyOwner]) })
	}
	budget := func(count uint64) tx.Transaction {
		a := x.say(tinyStranger, rewardBudget, count)
		a.Fee.Raw, a.ForeignApps = 1000+1000*min(count, 250), []basics.AppIndex{x.vault}
		return a
	}
	one(func() tx.Transaction { return budget(1) })
	for _, count := range []uint64{0, 1, 5, 200, math.MaxUint64} {
		x.send(budget(count))
		x.lacks(func() []tx.Transaction { return []tx.Transaction{budget(min(count, 6))} })
	}
	one(func() tx.Transaction { return x.ask(tinyOwner, rewardUpdate) })
	one(func() tx.Transaction {
		a := x.say(tinyStranger, rewardBox, "rh"+string(word(0)))
		a.Boxes = x.own("rh" + string(word(0)))
		return a
	})
	for _, name := range []string{"none", string(make([]byte, 65)), ""} {
		a := x.say(tinyStranger, rewardBox, name)
		x.send(a)
		if name == "none" {
			a.Boxes = x.own(name)
			x.good(a)
		}
	}
}

func rewardAmounts(x *rewardWorld) {
	x.begin()
	x.bad(x.pays(tinyOwner, 5))
	x.good(x.starts(tinyOwner, 7))
	first := x.periodStart(0)
	x.bad(x.closes(0))
	x.at(first + tinyWeek - 1)
	x.bad(x.closes(0))
	x.at(first + tinyWeek)
	x.good(x.closes(0))
	x.at(first + tinyWeek) // an amount from the moment when a period begins
	x.good(x.pays(tinyOwner, 100))
	x.at(first + 2*tinyWeek - 1) // and from the moment before the next one
	x.good(x.pays(tinyOwner, 101))
	for i := range uint64(40) {
		x.at(first + (3+i)*tinyWeek + i%3 - 1)
		x.good(x.pays(tinyOwner, 200+i))
		if i%8 == 0 {
			x.at(first + (3+i)*tinyWeek + i%3)
			x.good(x.pays(tinyOwner, math.MaxUint64-i)) // two for one period
		}
	}
	count := x.holds("reward_history_count")
	for x.periodStart(x.holds("reward_period_count")+1) <= x.now() {
		n := x.holds("reward_period_count")
		for _, entry := range []uint64{count, count - 1, math.MaxUint64, 0} {
			x.send(x.closes(entry))
		}
		for entry := max(n, 3) - 3; entry < min(n+9, count) && x.holds("reward_period_count") == n; entry++ {
			x.send(x.closes(entry))
		}
		if x.holds("reward_period_count") == n {
			x.t.Fatal(x.arm, "no amount for period", n)
		}
	}
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.pays(tinyOwner, 1)} })
}

func rewardAnswers(x *rewardWorld) {
	x.begin()
	x.good(x.starts(tinyOwner, 1_000_000))
	x.jump(200 * tinyWeek)
	x.fillers = 1
	ok4 := []byte("\x15\x1f\x7c\x75")
	for _, answer := range [][]byte{nil, {}, ok4, append(slices.Clone(ok4), make([]byte, 15)...), append(slices.Clone(ok4), words(1, 2, 3)...), []byte("nothing else of 20 b"), []byte("nothing else")} {
		if answer == nil {
			x.fake.set(x.vault, lockTotalSums, nil)
		} else {
			x.fake.set(x.vault, lockTotalSums, answer)
		}
		x.send(x.closes(0))
	}
	x.sums(5, 0) // nobody has any power
	x.good(x.closes(0))
	period := x.holds("reward_period_count")
	x.sums(5, 1)
	x.good(x.closes(0))
	x.bad(x.claims(tinyAlice, period-1, 1)) // divided by zero
	x.bad(x.claims(tinyAlice, period, 1))   // more than there is
	x.must("setup.tokens", x.transfer(tinyManager, x.id.Address(), x.tiny, 5_000_000))
	x.good(x.claims(tinyAlice, period, 1)) // five times the reward
	from := x.now()
	x.good(x.pays(tinyOwner, math.MaxUint64))
	x.jump(2 * tinyWeek)
	for _, all := range []float64{1, 2, 1 << 40, math.Exp2(127)} {
		x.sums(1, all)
		for x.periodStart(x.holds("reward_period_count")) < from {
			x.good(x.closes(0))
		}
		for range 4 {
			x.good(x.closes(1))
			x.jump(tinyWeek)
		}
	}
	last := x.holds("reward_period_count")
	for _, one := range []float64{math.Exp2(127), math.Exp2(64), 1 << 63, 3, 2, 1, 0} { // what fails can be claimed later
		x.sums(one, 1)
		for n := last - 16; n < last; n++ {
			x.send(x.claims(tinyBob, n, 1))
			if n%3 == 0 {
				x.send(x.claims(tinyCarol, n, 3)) // the total can be too large
			}
		}
	}
	for _, answer := range [][]byte{nil, {}, ok4, append(slices.Clone(ok4), make([]byte, 15)...), append(slices.Clone(ok4), words(0, 2, 3)...)} {
		if answer == nil {
			x.fake.set(x.vault, lockSums, nil)
		} else {
			x.fake.set(x.vault, lockSums, answer)
		}
		x.send(x.claims(tinyManager, 5, 1))
	}
	x.sums(0, 1)
	x.fillers = 0 // they would make the Vault available
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.claims(tinyCarol, 20, 1)} })
	x.jump(tinyWeek)
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.closes(1)} })
	for _, change := range []func(b []byte) []byte{func(b []byte) []byte { return nil }, func(b []byte) []byte { return b[:8] }, func(b []byte) []byte { return b[:15] }, func(b []byte) []byte { return append(b, 1, 2, 3) }} {
		a := x.claims(tinyCarol, 25, 1)
		a.ApplicationArgs[3] = change(a.ApplicationArgs[3])
		x.send(a)
	}
	x.sums(1, 1)
	x.bad(x.claims(tinyStranger, 5, 1)) // has not opted in
	// Other applications in the place of the Vault.
	for _, vault := range []basics.AppIndex{0, 1, x.id} {
		x.earlier, x.id = append(x.earlier, x.id), 0
		x.start("create_application", x.tiny, vault)
		x.good(x.starts(tinyOwner, 5))
		x.jump(2 * tinyWeek)
		a := x.closes(0)
		a.ForeignApps = []basics.AppIndex{max(vault, 1)}
		x.send(a)
		a = x.say(tinyAlice, rewardBudget, 2)
		a.Fee.Raw, a.ForeignApps = 3000, []basics.AppIndex{max(vault, 1)}
		x.send(a)
	}
}

func rewardRandom(x *rewardWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 109))
	x.begin()
	x.good(x.starts(tinyOwner, rng.Uint64N(1<<40)))
	x.must("setup.tokens", x.transfer(tinyManager, x.id.Address(), x.tiny, 1<<45))
	for range 120 {
		count := x.holds("reward_period_count")
		switch rng.IntN(12) {
		case 0, 1:
			x.jump(rng.Uint64N(3 * tinyWeek))
			if x.fake == nil {
				x.catchUp()
			} else {
				all := float64(rng.Uint64N(1<<60) + 1)
				x.sums(math.Floor(all*rng.Float64()), all)
			}
		case 2:
			x.send(x.pays(tinyOwner, rng.Uint64N(1<<40)))
		case 3, 4, 5, 6:
			for entry := range x.holds("reward_history_count") {
				x.send(x.closes(entry))
			}
		default:
			x.send(x.claims(tinyAlice+rng.IntN(3), rng.Uint64N(count+1), rng.Uint64N(6)))
		}
	}
}
