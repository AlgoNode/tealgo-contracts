//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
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

const stakingProgram = "89893d698514f57635e0df1fe9c082585c1700b528903f731dec57b325b55505"

const (
	stakeInit      = "init"
	stakePropose   = "propose_manager"
	stakeAccept    = "accept_manager"
	stakeThreshold = "set_tiny_power_threshold"
	stakeRate      = "set_reward_rate"
	stakeChange    = "apply_rate_change"
	stakeUpdate    = "update_state"
	stakeMore      = "increase_stake"
	stakeLess      = "decrease_stake"
	stakeClaim     = "claim_rewards"
)

const stakeMaxRate = 18_446_744_073

// stakeWorld is the application that pays TINY for staked tALGO, with the
// original Vault or with a program that gives the answers of a test.
type stakeWorld struct {
	*voteWorld
	talgo, stalgo basics.AssetIndex
}

func newStakes(w *world, vault *pair) *stakeWorld {
	x := &stakeWorld{voteWorld: newVotes(w, vault)}
	x.uints, x.slices, x.pages, x.fillers = 16, 16, 1, 0
	w.id = 1
	x.talgo = x.asset(1 << 60)
	w.id = 0
	return x
}

func (x *stakeWorld) born() []any {
	return []any{"create_application", x.talgo, x.tiny, x.vault, x.addrs[tinyOwner]}
}

func (x *stakeWorld) starts(from int) tx.Transaction {
	a := x.ask(from, stakeInit)
	a.Fee.Raw, a.ForeignAssets = 4000, []basics.AssetIndex{x.tiny, x.talgo}
	return a
}

// knows reads the new asset and lets the accounts hold it.
func (x *stakeWorld) knows() {
	x.t.Helper()
	x.stalgo = basics.AssetIndex(x.state()["stalgo_asset_id"].Uint)
	var group []tx.Transaction
	for _, who := range []int{tinyAlice, tinyBob, tinyCarol, tinyManager} {
		group = append(group, x.transfer(who, x.addrs[who], x.stalgo, 0))
	}
	x.must("setup.join", group...)
}

func (x *stakeWorld) begin() {
	x.t.Helper()
	x.start(x.born()...)
	x.good(x.starts(tinyOwner))
	x.knows()
}

// say is a call with all that a method can use.
func (x *stakeWorld) say(from int, method string, args ...any) tx.Transaction {
	a := x.ask(from, append([]any{method}, args...)...)
	a.ForeignApps, a.ForeignAssets = []basics.AppIndex{x.vault}, []basics.AssetIndex{x.tiny, x.talgo}
	if x.stalgo != 0 {
		a.ForeignAssets = append(a.ForeignAssets, x.stalgo)
	}
	switch method {
	case stakeMore, stakeLess, stakeClaim:
		a.Fee.Raw, a.Boxes = 3000, x.own(string(x.addrs[from][:]))
		x.beside = nil
		if x.fake == nil && method != stakeLess {
			x.beside = x.named(string(x.addrs[from][:]), x.powerBox(from, max(x.lock(from)[2], 1)-1))
		}
	}
	return a
}

func (x *stakeWorld) stakes(from int, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.transfer(from, x.id.Address(), x.talgo, amount), x.say(from, stakeMore, amount)}
}

func (x *stakeWorld) sets(from int, amount, end uint64) tx.Transaction {
	return x.say(from, stakeRate, amount, end)
}

// user is a stored state: stake, rewards of a unit, rewards and time.
func (x *stakeWorld) user(who int) (row [4]uint64) {
	if b := x.box(string(x.addrs[who][:])); b != nil {
		for i := range row {
			row[i] = binary.BigEndian.Uint64(b[8*i:])
		}
	}
	return row
}

func (x *stakeWorld) held(who int, token basics.AssetIndex) uint64 {
	return x.account(x.addrs[who]).Assets[token].Amount
}

func (x *stakeWorld) wants(what string, got, want any) {
	x.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		x.t.Fatalf("%s: group %d: %s is %v, want %v", x.arm, len(x.records), what, got, want)
	}
}

func (x *stakeWorld) funds(amount uint64) {
	x.must("setup.rewards", x.transfer(tinyManager, x.id.Address(), x.tiny, amount))
}

func TestM1TalgoStaking(t *testing.T) {
	p := tinyPilot(t, "talgostaking", "talgostaking", stakingProgram, talgoClear)
	vault := &pair{audit(t, tinyVault), audit(t, tinyClear9)}
	run := func(name string, vault *pair, body func(x *stakeWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newStakes(w, vault)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", vault, stakeLife)
		run("create", nil, stakeCreate)
		run("forms", nil, stakeForms)
		run("roles", nil, stakeRoles)
		run("rates", nil, stakeRates)
		run("limits", nil, stakeLimits)
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), vault, func(x *stakeWorld) { stakeRandom(x, seed) })
		}
	})
	p.done()
}

// stakeLife shares the rewards of a period between two accounts.
func stakeLife(x *stakeWorld) {
	x.begin()
	params := x.account(x.id.Address()).AssetParams[x.stalgo]
	x.wants("asset", fmt.Sprint(params.Total, params.Decimals, params.DefaultFrozen, params.UnitName, params.AssetName, params.URL), fmt.Sprint(uint64(1e16), 6, true, "STALGO", "Staked tALGO", "https://tinyman.org"))
	x.funds(1_000_000)
	x.good(x.stakes(tinyAlice, 300)...)
	x.bad(x.stakes(tinyStranger, 300)...) // no asset, no power
	x.wants("frozen stake", x.held(tinyAlice, x.stalgo), 300)

	// 1,000 units a second from now on.
	begin := x.now()
	x.good(x.sets(tinyOwner, 1_000_000, begin+1000))
	x.at(begin + 100)
	x.good(x.stakes(tinyBob, 700)...)
	x.at(begin + 200)
	had := x.held(tinyAlice, x.tiny)
	x.good(x.say(tinyAlice, stakeClaim))
	x.wants("rewards", x.held(tinyAlice, x.tiny)-had, 100_000+30_000-1) // the unit's part is rounded down
	x.at(begin + 300)
	x.good(x.say(tinyAlice, stakeLess, 300))
	x.wants("rewards", x.user(tinyAlice)[2], 30_000)
	x.wants("stakers", x.state()["total_staker_count"].Uint, 1)
	x.bad(x.say(tinyAlice, stakeLess, 1))
	x.good(x.say(tinyAlice, stakeClaim)) // also without a stake
	x.at(begin + 1000)
	x.good(x.say(tinyBob, stakeClaim))
	x.wants("claimed", x.state()["total_claimed_reward_amount"].Uint, 999_998)
	x.at(begin + 1001) // the rate has ended
	x.bad(x.say(tinyBob, stakeClaim))
	x.bad(x.say(tinyBob, stakeLess, 700))
	x.good(x.say(tinyStranger, stakeChange))
	x.good(x.say(tinyStranger, stakeChange)) // nothing to do
	x.good(x.say(tinyBob, stakeLess, 700))
	x.good(x.say(tinyBob, stakeClaim))
	x.wants("stakers", x.state()["total_staker_count"].Uint, 0)
	x.wants("returned", x.held(tinyBob, x.talgo), uint64(1<<60))
}

func stakeCreate(x *stakeWorld) {
	uints, slices := x.uints, x.slices
	x.uints, x.slices = 7, 1 // as many values as a creation stores
	x.small(x.born()...)
	for _, room := range [][2]uint64{{7, 2}, {8, 1}, {8, 2}, {9, 1}, {9, 2}, {10, 2}, {11, 2}, {12, 2}, {13, 2}} {
		x.uints, x.slices = room[0], room[1]
		x.runAt(0, "room", x.birth(x.born()...))
		x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
		x.send(x.starts(tinyOwner))
		x.send(x.say(tinyOwner, stakePropose, x.addrs[tinyOwner]))
		x.send(x.say(tinyOwner, stakeUpdate))
		if x.state()["stalgo_asset_id"].Uint != 0 {
			x.knows()
			x.funds(1000)
			x.send(x.sets(tinyOwner, 1000, x.now()+1000))
			x.send(x.stakes(tinyAlice, 5)...)
			x.jump(10)
			x.send(x.say(tinyOwner, stakeUpdate))
		}
		x.earlier, x.id, x.stalgo = append(x.earlier, x.id), 0, 0
	}
	x.uints, x.slices = uints, slices

	born := x.born()
	for n := range born {
		x.runAt(0, "short", x.birth(born[:n]...))
	}
	for i := 1; i < len(born); i++ {
		args := raw(born...)
		for _, v := range [][]byte{nil, args[i][:len(args[i])-1], append([]byte{0}, args[i]...)} {
			a := x.birth(born...)
			a.ApplicationArgs[i] = v
			x.runAt(0, "form", a)
			if x.id != 0 {
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
		}
	}
	for _, method := range []string{"other", stakeUpdate, stakeAccept, stakeInit} {
		x.runAt(0, "other", x.birth(method))
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
		a := x.birth(born...)
		a.OnCompletion = oc
		x.runAt(0, "action", a)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	// The method apply_rate_change creates an application that nobody manages.
	x.runAt(0, "change", x.birth(stakeChange))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
	for range 2 {
		for _, a := range []tx.Transaction{
			x.starts(tinyOwner), x.say(tinyOwner, stakePropose, x.addrs[tinyOwner]), x.say(tinyOwner, stakeAccept), x.say(tinyOwner, stakeThreshold, 5),
			x.sets(tinyOwner, 1000, x.now()+1000), x.say(tinyOwner, stakeChange), x.say(tinyOwner, stakeUpdate), x.say(tinyAlice, stakeLess, 1), x.say(tinyAlice, stakeClaim),
		} {
			x.send(a)
		}
		x.send(x.sends(tinyAlice, x.id.Address(), 5), x.say(tinyAlice, stakeMore, 5))
	}
	x.earlier, x.id = append(x.earlier, x.id), 0

	x.runAt(0, "create", x.birth(born...))
	x.bad(x.ask(tinyOwner, born...))
	for _, amount := range []uint64{100_000, 99_999, 1, 99_999, 1, 99_999} {
		x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), amount))
		x.bad(x.starts(tinyOwner))
	}
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1))
	x.bad(x.starts(tinyAlice))
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.starts(tinyOwner)} })
	x.good(x.starts(tinyOwner))
	x.bad(x.starts(tinyOwner))
	x.knows()
	x.bad(x.stakes(tinyAlice, 5)...) // no money for the box
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 28_099))
	x.bad(x.stakes(tinyAlice, 5)...)
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1))
	x.lacks(func() []tx.Transaction { return x.stakes(tinyAlice, 5) })
	x.send(x.stakes(tinyAlice, 5)...)
}

func stakeForms(x *stakeWorld) {
	x.begin()
	x.funds(1 << 50)
	x.good(x.sets(tinyOwner, 1<<40, x.now()+1_000_000))
	many := func(call func() []tx.Transaction) {
		x.t.Helper()
		x.mangle(call)
		x.lacks(call)
	}
	one := func(call func() tx.Transaction) {
		x.t.Helper()
		many(func() []tx.Transaction { return []tx.Transaction{call()} })
	}
	one(func() tx.Transaction { return x.starts(tinyOwner) })
	one(func() tx.Transaction { return x.say(tinyOwner, stakePropose, x.addrs[tinyOwner]) })
	one(func() tx.Transaction {
		x.good(x.say(tinyOwner, stakePropose, x.addrs[tinyOwner]))
		return x.say(tinyOwner, stakeAccept)
	})
	one(func() tx.Transaction { return x.say(tinyOwner, stakeThreshold, 1000) })
	one(func() tx.Transaction { return x.sets(tinyOwner, 1<<40, x.now()+1_000_000) })
	one(func() tx.Transaction { return x.say(tinyStranger, stakeUpdate) })
	many(func() []tx.Transaction { return x.stakes(tinyAlice, 1000) })
	for _, who := range []int{tinyBob, tinyCarol, tinyManager} { // the first stake of an account asks the Vault
		x.lacks(func() []tx.Transaction { return x.stakes(who, 1000) })
	}
	one(func() tx.Transaction { return x.say(tinyAlice, stakeLess, 10) })
	one(func() tx.Transaction { return x.say(tinyAlice, stakeClaim) })
	one(func() tx.Transaction {
		if end := x.state()["current_reward_rate_per_time_end_timestamp"].Uint; end == math.MaxUint64 {
			x.good(x.sets(tinyOwner, 1000, x.now()+10))
		}
		x.jump(100)
		return x.say(tinyStranger, stakeChange)
	})
	for _, args := range [][]any{nil, {""}, x.born(), {"other", 1}, {"Init"}} {
		x.bad(x.ask(tinyOwner, args...))
	}
}

func stakeRoles(x *stakeWorld) {
	x.start(x.born()...)
	x.send(x.sets(tinyOwner, 1<<30, x.now()+1000)) // the application holds no TINY yet
	calls := func() {
		for from := tinyOwner; from <= tinyStranger; from++ {
			for _, a := range []tx.Transaction{
				x.starts(from), x.say(from, stakeThreshold, 7), x.sets(from, 1<<30, x.now()+1000), x.say(from, stakeAccept),
				x.say(from, stakeUpdate), x.say(from, stakeChange), x.say(from, stakeClaim), x.say(from, stakeLess, 1),
			} {
				x.send(a)
			}
			x.send(x.stakes(from, 100)...)
		}
	}
	calls()
	x.knows()
	x.funds(1 << 50)
	calls()
	x.bad(x.say(tinyAlice, stakePropose, x.addrs[tinyAlice]))
	x.good(x.say(tinyOwner, stakePropose, x.addrs[tinyManager]))
	x.bad(x.say(tinyOwner, stakeAccept))
	x.good(x.say(tinyOwner, stakePropose, x.addrs[tinyAlice]))
	x.bad(x.say(tinyManager, stakeAccept))
	x.good(x.say(tinyAlice, stakeAccept))
	x.bad(x.say(tinyAlice, stakeAccept)) // only once
	calls()
}

func stakeRates(x *stakeWorld) {
	x.begin()
	now := x.now()
	for _, args := range [][2]uint64{{0, now + 10}, {0, 0}, {1, now}, {1, now - 1}, {1, 0}, {1, now + 1}} { // no rewards here yet
		x.bad(x.sets(tinyOwner, args[0], args[1]))
	}
	// The balance must cover all of the rewards.
	x.funds(1000)
	now = x.now()
	x.bad(x.sets(tinyOwner, 1001, now+7))
	x.good(x.sets(tinyOwner, 1000, now+7)) // a remainder stays with the sum
	x.at(now + 7)                          // the last moment
	x.good(x.say(tinyStranger, stakeChange))
	x.at(now + 7)
	x.good(x.say(tinyStranger, stakeUpdate))
	x.at(now + 8)
	x.bad(x.say(tinyStranger, stakeUpdate))
	x.bad(x.sets(tinyOwner, 1, x.now()+100)) // the change comes first
	x.good(x.say(tinyStranger, stakeChange))
	x.good(x.say(tinyStranger, stakeUpdate))
	x.bad(x.sets(tinyOwner, 1, x.now()+100)) // 1,000 were promised
	x.funds(999)
	x.good(x.sets(tinyOwner, 999, x.now()+1000)) // less than one unit a second
	x.good(x.stakes(tinyAlice, 77)...)
	x.good(x.stakes(tinyBob, 1)...)
	x.funds(math.MaxInt32)

	over := func() {
		if x.state()["current_reward_rate_per_time_end_timestamp"].Uint < x.now() {
			x.good(x.say(tinyStranger, stakeChange))
		}
	}
	// A new rate before the end of the last one frees what is left.
	for _, args := range [][2]uint64{{100_000, 500}, {200_000, 1000}, {50_000, 1}, {50_000, 100}, {70_000, 69_999}} {
		x.good(x.sets(tinyOwner, args[0], x.now()+args[1]))
		x.send(x.say(tinyAlice, stakeClaim))
		x.jump(args[1] / 2)
		over()
	}
	sum, claimed := x.state()["total_reward_amount_sum"].Uint, x.state()["total_claimed_reward_amount"].Uint
	free := x.rewards() - (sum - claimed)
	left := x.state()["current_reward_rate_per_time"].Uint * (x.state()["current_reward_rate_per_time_end_timestamp"].Uint - x.now())
	x.bad(x.sets(tinyOwner, free+left+1, x.now()+1_000_000))
	x.good(x.sets(tinyOwner, free+left, x.now()+1_000_000))

	x.funds(1 << 21)
	x.good(x.sets(tinyOwner, 1<<20, x.now()+100))
	x.at(x.state()["current_reward_rate_per_time_end_timestamp"].Uint - 1) // its last second is free
	x.good(x.sets(tinyOwner, 100, x.now()+100))

	// The highest rate.
	x.funds(1 << 58)
	over()
	x.good(x.stakes(tinyBob, 1<<50)...)
	for _, seconds := range []uint64{1, 5, 1000} {
		over()
		x.bad(x.sets(tinyOwner, (stakeMaxRate+1)*seconds, x.now()+seconds))
		x.good(x.sets(tinyOwner, (stakeMaxRate+1)*seconds-1, x.now()+seconds))
	}
	x.jump(1000)
	over()
	x.bad(x.sets(tinyOwner, math.MaxUint64, x.now()+math.MaxInt64)) // with the earlier ones it is too much
	x.good(x.sets(tinyOwner, 5, math.MaxUint64))                    // for ever, and nothing for each second
	x.good(x.say(tinyStranger, stakeChange))
	x.jump(1000)
	x.good(x.say(tinyAlice, stakeClaim))
	x.at(x.state()["last_update_timestamp"].Uint - 1) // a clock that went back
	x.bad(x.say(tinyStranger, stakeUpdate))
}

// rewards is the TINY of the application.
func (x *stakeWorld) rewards() uint64 { return x.account(x.id.Address()).Assets[x.tiny].Amount }

func stakeLimits(x *stakeWorld) {
	x.begin()
	x.funds(1 << 40)
	x.good(x.sets(tinyOwner, 1<<39, x.now()+1_000_000))
	// The transfer before a stake.
	for _, change := range []func(g []tx.Transaction){
		func(g []tx.Transaction) { g[0].AssetAmount-- },
		func(g []tx.Transaction) { g[0].AssetAmount++ },
		func(g []tx.Transaction) { g[0].AssetReceiver = x.addrs[tinyBob] },
		func(g []tx.Transaction) { g[0].Sender = x.addrs[tinyBob] },
		func(g []tx.Transaction) { g[0] = x.transfer(tinyAlice, x.id.Address(), x.tiny, 100) },
		func(g []tx.Transaction) { g[0] = x.sends(tinyAlice, x.id.Address(), 100) },
		func(g []tx.Transaction) { g[0] = x.say(tinyAlice, stakeUpdate) },
		func(g []tx.Transaction) { g[0], g[1] = g[1], g[0] },
	} {
		for _, who := range []int{tinyAlice, tinyCarol} {
			group := x.stakes(who, 100)
			change(group)
			x.send(group...)
			group = x.stakes(tinyAlice, 0)
			change(group)
			x.send(group...)
		}
	}
	x.bad(x.say(tinyAlice, stakeMore, 100))
	group := x.stakes(tinyAlice, 100)
	x.bad(append(group, group[1])...) // a transfer counts once
	x.bad(x.stakes(tinyAlice, 0)...)

	// The power of the account.
	limit := x.state()["tiny_power_threshold"].Uint
	for _, power := range []uint64{0, limit - 1, limit, limit + 1, math.MaxUint64} {
		x.powers(power, power)
		for _, who := range []int{tinyAlice, tinyManager} {
			x.send(x.stakes(who, 10)...)
			x.jump(50)
			x.send(x.say(who, stakeClaim))
			x.send(x.say(who, stakeLess, 5))
		}
	}
	x.good(x.say(tinyOwner, stakeThreshold, uint64(math.MaxUint64)))
	x.jump(50)
	x.good(x.say(tinyAlice, stakeClaim))
	x.good(x.say(tinyOwner, stakeThreshold, 0))
	ok := []byte("\x15\x1f\x7c\x75")
	for _, answer := range [][]byte{nil, {}, ok, append(slices.Clone(ok), make([]byte, 7)...), append(slices.Clone(ok), make([]byte, 9)...), []byte("nothing else")} {
		if answer == nil {
			x.fake.set(x.vault, lockPower, nil)
		} else {
			x.fake.set(x.vault, lockPower, answer)
		}
		x.jump(50)
		x.send(x.say(tinyAlice, stakeClaim))
		x.send(x.stakes(tinyBob, 10)...)
		x.send(x.say(tinyBob, stakeLess, x.user(tinyBob)[0]))
	}
	x.powers(1<<40, 1<<41)

	// Less, to the last unit.
	x.good(x.stakes(tinyBob, 1000)...)
	stake := x.user(tinyBob)[0]
	for _, amount := range []uint64{0, stake + 1, math.MaxUint64, 1, stake, stake - 1, 1} {
		x.send(x.say(tinyBob, stakeLess, amount))
	}
	x.wants("stake", x.user(tinyBob)[0], 0)
	x.bad(x.say(tinyBob, stakeLess, 0))
	x.good(x.stakes(tinyBob, 1000)...) // again the first one
	x.good(append(x.stakes(tinyBob, 10), x.say(tinyBob, stakeLess, 500), x.say(tinyBob, stakeLess, 510), x.say(tinyBob, stakeClaim))...)

	// Accounts that cannot send or receive.
	x.good(x.stakes(tinyCarol, 1000)...)
	x.jump(100)
	for _, token := range []basics.AssetIndex{x.tiny, x.talgo} {
		for _, who := range []basics.Address{x.addrs[tinyCarol], x.id.Address()} {
			x.must("setup.freeze", x.frozen(who, token, true))
			x.send(x.say(tinyCarol, stakeClaim))
			x.send(x.say(tinyCarol, stakeLess, 1))
			x.send(x.stakes(tinyCarol, 1)...)
			x.must("setup.thaw", x.frozen(who, token, false))
		}
	}
	x.must("setup.join", x.transfer(tinyOwner, x.addrs[tinyOwner], x.talgo, 0))
	x.bad(x.stakes(tinyOwner, 1000)...) // has not joined the new asset
	// Shares do not move without the application.
	x.bad(x.transfer(tinyCarol, x.addrs[tinyBob], x.stalgo, 5), x.say(tinyCarol, stakeUpdate))
	// Other applications in the place of the Vault.
	for _, vault := range []basics.AppIndex{0, 1, x.id} {
		x.earlier, x.id, x.stalgo = append(x.earlier, x.id), 0, 0
		x.start("create_application", x.talgo, x.tiny, vault, x.addrs[tinyOwner])
		x.good(x.starts(tinyOwner))
		x.knows()
		group := x.stakes(tinyAlice, 5)
		group[1].ForeignApps = []basics.AppIndex{max(vault, 1)}
		x.bad(group...)
	}
}

func stakeRandom(x *stakeWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 307))
	x.begin()
	x.funds(1 << 50)
	passed := map[string]int{}
	send := func(name string, group ...tx.Transaction) simulation.TxnGroupResult {
		r := x.send(group...)
		if r.FailureMessage == "" {
			passed[name]++
		}
		return r
	}
	for range 200 {
		who := tinyAlice + rng.IntN(3)
		if x.state()["current_reward_rate_per_time_end_timestamp"].Uint < x.now() && rng.IntN(3) > 0 {
			send(stakeChange, x.say(tinyStranger, stakeChange))
		}
		switch rng.IntN(10) {
		case 0, 1, 2:
			send(stakeMore, x.stakes(who, rng.Uint64N(1<<(5+rng.IntN(40))))...)
		case 3, 4:
			send(stakeLess, x.say(who, stakeLess, rng.Uint64N(x.user(who)[0]*10/9+2)))
		case 5, 6:
			send(stakeClaim, x.say(who, stakeClaim))
		case 7:
			send(stakeRate, x.sets(tinyOwner, rng.Uint64N(1<<(10+rng.IntN(38))), x.now()+1+rng.Uint64N(3*tinyDay)))
		case 8:
			x.jump(rng.Uint64N(tinyDay))
		case 9:
			x.jump(rng.Uint64N(300))
			send(stakeUpdate, x.say(tinyStranger, stakeUpdate))
			send(stakeThreshold, x.say(tinyOwner, stakeThreshold, []uint64{0, 500 * tinyUnit, 900_000 * tinyUnit}[rng.IntN(3)]))
		}
	}
	for _, method := range []string{stakeMore, stakeLess, stakeClaim, stakeRate, stakeChange, stakeUpdate} {
		if passed[method] == 0 {
			x.t.Error("never passed:", method)
		}
	}
}
