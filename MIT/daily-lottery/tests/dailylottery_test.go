//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	dailyLotteryDigest = "8a8f392d61cc5df28238e79cf58e9e37e50e8391314de5f7d7047be47b03ae73"

	lottBuy      = "buy_entries"
	lottCommit   = "execute_draw_commit"
	lottReveal   = "execute_draw_reveal"
	lottRegister = "register_winners"
	lottClaim    = "claim_prize"
	lottOptIn    = "admin_opt_in_asset"
	lottEnd      = "end_empty_cycle"
)

type dailyLottery struct{ *dailyWorld }

func (x dailyLottery) born() tx.Transaction {
	a := x.create(13, 2, 4, 0, "")
	a.ExtraProgramPages = 1
	a.ApplicationArgs = [][]byte{word(uint64(x.lott))}
	return a
}

func (x dailyLottery) admin(name string, args ...[]byte) tx.Transaction {
	a := x.named(0, name, args...)
	a.Fee.Raw = 4000
	return a
}

func (x dailyLottery) buy(from int, amount uint64) []tx.Transaction {
	a := x.named(from, lottBuy)
	a.Fee.Raw = 2000
	return []tx.Transaction{x.pay(from, amount), a}
}

func lottBox(cycle uint64) string { return "w" + string(word(cycle)) }

func (x dailyLottery) boxed(a tx.Transaction, cycle uint64) tx.Transaction {
	a.Boxes = []tx.BoxRef{{Name: []byte(lottBox(cycle))}}
	return a
}

type lottWinner struct {
	who    int
	tier   byte
	amount uint64
}

func (x dailyLottery) list(winners ...lottWinner) []byte {
	var b []byte
	for _, w := range winners {
		b = append(append(append(b, x.addrs[w.who][:]...), w.tier), word(w.amount)...)
	}
	return append(b, make([]byte, 656-len(b))...)
}

func (x dailyLottery) register(cycle uint64, list []byte) tx.Transaction {
	return x.boxed(x.admin(lottRegister, word(cycle), list), cycle)
}

func (x dailyLottery) claim(from int, cycle, index uint64) tx.Transaction {
	a := x.boxed(x.named(from, lottClaim, word(cycle), word(index)), cycle)
	a.Fee.Raw = 2000
	return a
}

// ready is an application that has LOTT and five accounts that can play.
func (x dailyLottery) ready() {
	x.runAt(0, "create", x.born())
	x.equips()
}

func (x dailyLottery) equips() {
	x.t.Helper()
	x.must("setup.fund", x.pay(0, 10_000_000))
	x.want(true, x.admin(lottOptIn))
	x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1_000_000_000))
	for i := range 5 {
		x.joins(i)
	}
}

func (x dailyLottery) joins(who int) {
	x.t.Helper()
	a := x.named(who, "")
	a.OnCompletion = tx.OptInOC
	x.want(true, x.transfer(who, x.addrs[who], x.lott, 0), a)
}

// commits ends the cycle and returns the round of the commitment.
func (x dailyLottery) commits() uint64 {
	x.t.Helper()
	x.jump(dailyDay)
	round := x.round() + 8
	x.want(true, x.admin(lottCommit))
	return round
}

// plants gives the round of the commitment its seed and stops one round before
// the reveal.
func (x dailyLottery) plants(round uint64, seed [32]byte) {
	x.waits(int(round - x.round()))
	x.seeds(seed)
	x.waits(10)
}

// drawn has a revealed draw of the cycle, with a pot of n Algo.
func (x dailyLottery) drawn(n uint64) {
	x.t.Helper()
	x.want(true, x.buy(1, n*1_000_000)...)
	round := x.commits()
	x.waits(int(round-x.round()) + 12)
	x.want(true, x.admin(lottReveal))
}

func (x dailyLottery) state0(now uint64) map[string]basics.TealValue {
	own := s(string(x.addrs[0][:]))
	return map[string]basics.TealValue{
		"cycle_id": u(1), "cycle_start": u(now), "cycle_end": u(now + dailyDay), "cycle_dur": u(dailyDay),
		"pot": u(0), "entry_price": u(1_000_000), "rollover": u(0), "lott_id": u(uint64(x.lott)), "is_paused": u(0),
		"total_entries": u(0), "unclaimed": u(0), "eng_wallet": own, "lott_wallet": own, "lott_rate": u(0), "test_mode": u(0),
	}
}

func (x dailyLottery) player(who int, current, start, life, cycle uint64) {
	x.t.Helper()
	got := x.account(x.addrs[who]).AppLocalStates[x.id].KeyValue
	for k, n := range map[string]uint64{"entries_cur": current, "entry_start": start, "total_life": life, "last_cycle": cycle} {
		if got[k] != u(n) {
			x.t.Fatalf("%s: player %d has %s %v, want %d", x.arm, who, k, got[k], n)
		}
	}
}

// stored is an application whose state is that of a new one but for the
// changes. An earlier program wrote it, and boxes and local state too.
func (x dailyLottery) stored(changes map[string]basics.TealValue, more func()) {
	x.schema = basics.StateSchema{NumUint: 13, NumByteSlice: 2}
	x.setup(dailyStored, 4, 1)
	state := x.state0(x.now())
	for k, v := range changes {
		state[k] = v
	}
	x.storeAll(state)
	if more != nil {
		more()
	}
	x.update()
}

func TestM1DailyLottery(t *testing.T) {
	p := newPilotIn(t, "MIT/daily-lottery/pilots.csv", "dailylottery", "dailylottery", pair{audit(t, dailyLotteryDigest), audit(t, dailyClear)})
	run := func(name string, body func(x dailyLottery)) {
		p.run(name, func(w *world) { body(dailyLottery{newDaily(w)}) }, dailyStart)
	}
	p.parallel(func() {
		// Two cycles with all values worked out by hand.
		run("life", func(x dailyLottery) {
			t := x.t
			now := x.now()
			x.runAt(0, "create", x.born())
			state := x.state0(now)
			x.holds(state)
			x.want(false, x.admin(lottOptIn)) // no Algo yet
			join := x.admin(lottOptIn)
			join.Fee.Raw = 1000 // no Algo for the inner fee yet
			x.want(false, join)
			join.ForeignAssets = nil
			x.want(false, join)
			x.equips()
			x.player(1, 0, 0, 0, 0)

			x.logged("ENTRY_PURCHASED:cycle="+string(word(1))+",start="+string(word(0))+",end="+string(word(2)), x.buy(1, 3_000_000)...)
			x.logged("ENTRY_PURCHASED:cycle="+string(word(1))+",start="+string(word(3))+",end="+string(word(12)), x.buy(2, 10_000_000)...)
			x.logged("ENTRY_PURCHASED:cycle="+string(word(1))+",start="+string(word(13))+",end="+string(word(19)), x.buy(1, 7_000_000)...)
			x.player(1, 10, 0, 10, 1)
			x.player(2, 10, 3, 10, 1)
			state["total_entries"], state["pot"] = u(20), u(20_000_000)
			x.holds(state)
			if x.has(1) != 10 || x.has(2) != 10 {
				t.Fatal(x.arm, "LOTT", x.has(1), x.has(2))
			}
			x.want(false, x.admin(lottCommit))
			x.jump(dailyDay)
			x.want(false, x.buy(1, 1_000_000)...)
			x.want(false, x.admin(lottReveal))
			x.want(false, x.admin(lottEnd)) // there are entries

			round := x.round() + 8
			x.logged("DRAW_COMMITTED:cycle="+string(word(1))+",commitment_round="+string(word(round)), x.admin(lottCommit))
			state["lott_rate"], state["test_mode"] = u(round), u(1)
			x.holds(state)
			x.want(false, x.admin(lottCommit))
			seed := [32]byte{1, 2, 3, 31: 4}
			x.plants(round, seed)
			x.want(false, x.admin(lottReveal)) // one round too early
			x.waits(1)
			if x.seedAt(round) != string(seed[:]) {
				t.Fatal(x.arm, "seed")
			}
			own, app, moment := x.algo(x.addrs[0]), x.algo(x.id.Address()), x.now()
			x.logged("DRAW_REVEALED:cycle="+string(word(1))+",pot="+string(word(20_000_000))+",entries="+string(word(20))+
				",commitment_round="+string(word(round))+",t1="+string(word(8_000_000))+",t2="+string(word(4_000_000))+
				",t3="+string(word(3_000_000))+",seed="+string(seed[:]), x.admin(lottReveal))
			if x.algo(x.addrs[0]) != own+4_000_000-4000 || x.algo(x.id.Address()) != app-4_000_000 {
				t.Fatal(x.arm, "wallets")
			}
			for k, v := range map[string]uint64{"cycle_id": 2, "cycle_start": moment, "cycle_end": moment + dailyDay, "pot": 1_000_000,
				"rollover": 50_000, "total_entries": 0, "unclaimed": 15_000_000, "test_mode": 2} {
				state[k] = u(v)
			}
			x.holds(state)

			x.want(true, x.buy(2, 1_000_000)...) // the next cycle has begun
			x.player(2, 1, 0, 11, 2)
			x.want(false, x.claim(1, 1, 0))
			x.boxes = []string{lottBox(1), lottBox(2)}
			list := []lottWinner{{1, 1, 8_000_000}, {2, 2, 800_000}}
			for len(list) < 16 {
				list = append(list, lottWinner{1 + len(list)%2, 3, 300_000 + uint64(len(list))})
			}
			x.logged("WINNERS_REGISTERED:cycle="+string(word(1)), x.register(1, x.list(list...)))
			state["lott_rate"], state["test_mode"], state["pot"], state["total_entries"] = u(0), u(0), u(2_000_000), u(1)
			x.holds(state)
			x.want(false, x.register(1, x.list(list...)))
			bits, left := [4]byte{}, uint64(15_000_000)
			for _, i := range []int{0, 9, 1, 15, 8, 7} {
				w := list[i]
				x.want(false, x.claim(3, 1, uint64(i)))
				x.logged("PRIZE_CLAIMED:cycle="+string(word(1))+",winner="+string(x.addrs[w.who][:])+",tier="+string(word(uint64(w.tier)))+
					",amount="+string(word(w.amount)), x.claim(w.who, 1, uint64(i)))
				x.want(false, x.claim(w.who, 1, uint64(i)))
				bits[i/8] |= 1 << (i % 8)
				left -= w.amount
				state["unclaimed"] = u(left)
				x.holds(state)
				if got := string(x.box(lottBox(1))); got != string(x.list(list...))+string(bits[:]) {
					t.Fatalf("%s: box %x", x.arm, got)
				}
			}
			x.want(false, x.claim(1, 1, 16))
			x.want(false, x.claim(1, 2, 0))

			// The second draw takes the seed that the ledger has by itself.
			round = x.commits()
			x.waits(int(round-x.round()) + 12)
			if x.seedAt(round) != string(make([]byte, 32)) {
				t.Fatal(x.arm, "the test ledger has other seeds than zero")
			}
			if log := x.want(true, x.admin(lottReveal)); !strings.HasSuffix(log[0], ",seed="+string(make([]byte, 32))) {
				t.Fatalf("%s: %q", x.arm, log)
			}
			x.want(true, x.register(2, x.list()))
			x.want(false, x.claim(1, 2, 0)) // the winner is nobody
			x.want(false, x.admin(lottEnd))
			x.jump(dailyDay)
			moment = x.now()
			x.want(true, x.admin(lottEnd))
			got := x.state()
			if got["cycle_id"] != u(4) || got["cycle_start"] != u(moment) || got["cycle_end"] != u(moment+dailyDay) || got["pot"] != u(100_000) || got["rollover"] != u(5_000) {
				t.Fatal(x.arm, got)
			}
			x.want(false, x.app(1, "")) // no method
			for _, oc := range []tx.OnCompletion{tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				for _, from := range []int{1, 0} {
					a := x.named(from, "")
					a.OnCompletion = oc
					if oc == tx.UpdateApplicationOC {
						a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
					}
					x.want(from == 0, a)
				}
			}
		})

		run("create", func(x dailyLottery) {
			for uints := range uint64(13) {
				a := x.born()
				a.GlobalStateSchema.NumUint = uints
				x.want(false, a)
			}
			for byteSlices := range uint64(2) {
				a := x.born()
				a.GlobalStateSchema.NumByteSlice = byteSlices
				x.want(false, a)
			}
			for _, args := range [][][]byte{nil, {{}}, {word(0)}, {make([]byte, 9)}, {word(1)[:3]}} {
				a := x.born()
				a.ApplicationArgs = args
				x.want(false, a)
			}
			for _, oc := range []tx.OnCompletion{tx.CloseOutOC, tx.OptInOC, tx.DeleteApplicationOC, tx.NoOpOC} {
				for _, args := range [][][]byte{{{7}}, {word(uint64(x.lott)), []byte(lottBuy)}, {[]byte("8 bytes!")}} {
					a := x.born()
					a.OnCompletion, a.ApplicationArgs = oc, args
					x.step(a)
					if x.id != 0 {
						x.earlier, x.id = append(x.earlier, x.id), 0
					}
				}
			}
		})

		// The creation opts in and writes no local state. The first purchase has
		// to do without.
		run("creator", func(x dailyLottery) {
			a := x.born()
			a.OnCompletion = tx.OptInOC
			x.runAt(0, "create", a)
			if len(x.account(x.addrs[0]).AppLocalStates[x.id].KeyValue) != 0 {
				x.t.Fatal("local state")
			}
			x.must("setup.fund", x.pay(0, 10_000_000))
			x.want(true, x.admin(lottOptIn))
			x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1_000_000_000))
			x.must("setup.join", x.transfer(0, x.addrs[0], x.lott, 0))
			x.want(true, x.buy(0, 2_000_000)...)
			x.player(0, 2, 0, 2, 1)
			x.want(true, x.buy(0, 2_000_000)...)
			x.player(0, 4, 0, 4, 1)
		})

		// Too little room for the state of an account.
		run("local", func(x dailyLottery) {
			for uints := range uint64(5) {
				a := x.born()
				a.LocalStateSchema.NumUint = uints
				x.runAt(0, fmt.Sprintf("create%d", uints), a)
				a = x.named(1, "")
				a.OnCompletion = tx.OptInOC
				x.want(uints == 4, a)
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
		})

		run("forms", func(x dailyLottery) {
			x.ready()
			x.forms(x.born(), x.buy(1, 1_000_000)...)
			x.joins(3 + 2) // the forms of the purchase end with a clear
			x.forms(x.born(), x.admin("none"))
			x.forms(x.born(), x.admin(lottOptIn))
			x.forms(x.born(), x.admin(lottEnd))
			x.jump(dailyDay)
			x.forms(x.born(), x.admin(lottEnd))
			x.want(true, x.buy(2, 5_000_000)...)
			x.jump(dailyDay)
			x.forms(x.born(), x.admin(lottCommit))
			x.waits(30)
			x.forms(x.born(), x.admin(lottReveal))
			x.forms(x.born(), x.register(2, x.list(lottWinner{2, 1, 10}, lottWinner{2, 1, 10})))
			x.forms(x.born(), x.claim(2, 2, 1))
			x.forms(x.born(), x.claim(2, 2, 0))
			x.forms(x.born(), x.claim(2, 7, 0))
		})

		// Every payment that is not the right one.
		run("payment", func(x dailyLottery) {
			x.ready()
			for _, amount := range []uint64{0, 1, 999_999, 1_000_000, 1_000_001, 1_999_999, 2_000_000, 50_000_000} {
				x.step(x.buy(1, amount)...)
			}
			good := func() []tx.Transaction { return x.buy(1, 2_000_000) }
			x.want(false, good()[1])
			x.want(false, good()[1], good()[0])
			x.want(false, append(good(), x.pay(1, 0))...)
			x.want(false, append([]tx.Transaction{x.pay(1, 0)}, good()...)...)
			g := good()
			g[0].Receiver = x.addrs[0]
			x.want(false, g...)
			g = good()
			g[0].Sender = x.addrs[2]
			x.want(false, g...)
			x.want(false, x.transfer(1, x.id.Address(), x.lott, 1), good()[1])
			x.want(false, x.named(1, "none"), good()[1])
			g = good()
			g[1].Fee.Raw = 1000 // the application pays for the transfer
			x.want(true, g...)
			g = good()
			g[1].ForeignAssets = nil
			x.want(false, g...)
			x.want(false, x.buy(6, 1_000_000)...) // has not opted in
			a := x.named(6, "")
			a.OnCompletion = tx.OptInOC
			x.want(true, a)
			x.want(false, x.buy(6, 1_000_000)...) // nor joined LOTT
			x.want(true, x.transfer(6, x.addrs[6], x.lott, 0))
			x.want(true, x.buy(6, 1_000_000)...)
			freeze := tx.Transaction{Type: "afrz"}
			freeze.Sender, freeze.Fee.Raw, freeze.FreezeAccount, freeze.FreezeAsset, freeze.AssetFrozen = x.addrs[dailyIssuer], 1000, x.addrs[6], x.lott, true
			x.must("setup.freeze", freeze)
			x.want(false, x.buy(6, 1_000_000)...)
			// The payment also closes its account, which cannot pay the fee then.
			g = good()
			g[0].CloseRemainderTo = x.addrs[0]
			x.step(g...)
			a.OnCompletion = tx.CloseOutOC
			x.want(true, a)
			x.want(false, x.buy(6, 1_000_000)...)
			a.OnCompletion = tx.OptInOC
			x.want(true, a)
			x.player(6, 0, 0, 0, 0)
			// All LOTT is gone.
			back := tx.Transaction{Type: "axfer"}
			back.Sender, back.Fee.Raw, back.XferAsset, back.AssetSender, back.AssetReceiver, back.AssetAmount = x.addrs[dailyIssuer], 1000, x.lott, x.id.Address(), x.addrs[dailyIssuer], 1_000_000_000-60
			x.must("setup.back", back)
			for _, amount := range []uint64{9_000_000, 90_000_000, 1_000_000} {
				x.step(x.buy(1, amount)...)
			}
		})

		run("draw", func(x dailyLottery) {
			x.ready()
			by := func(a tx.Transaction, from int) tx.Transaction { a.Sender = x.addrs[from]; return a }
			all := func(from int) {
				for _, name := range []string{lottOptIn, lottEnd, lottCommit, lottReveal} {
					x.step(by(x.admin(name), from))
				}
				x.step(by(x.register(1, x.list()), from))
			}
			all(1)
			end := x.state()["cycle_end"].Uint
			x.clock(end - 1)
			x.want(false, x.admin(lottCommit))
			x.want(false, x.admin(lottEnd))
			x.want(true, x.buy(1, 1_000_000)...)
			x.clock(end)
			x.want(false, x.buy(1, 1_000_000)...)
			x.want(false, x.admin(lottEnd))
			all(1)
			round := x.round() + 8
			x.want(true, x.admin(lottCommit))
			all(1)
			for x.round() < round+12 {
				x.want(false, x.admin(lottReveal))
				x.waits(1)
			}
			for _, fee := range []uint64{1000, 1999, 2000, 2999, 3000, 3999} {
				a := x.admin(lottReveal)
				a.Fee.Raw = fee
				x.want(false, a)
			}
			a := x.admin(lottReveal)
			a.ForeignApps = nil
			x.want(false, a)
			x.want(true, x.admin(lottReveal))
			x.want(false, x.admin(lottReveal))
			all(1)
			x.want(false, x.admin(lottCommit)) // no entries
			x.want(true, x.buy(1, 1_000_000)...)
			x.jump(dailyDay)
			x.want(false, x.admin(lottCommit)) // the winners are missing
			x.want(true, x.register(9, x.list()))
			x.want(true, x.admin(lottCommit))
		})

		// Other answers than a seed, of the same and of other lengths.
		run("beacon", func(x dailyLottery) {
			x.ready()
			x.want(true, x.buy(1, 1_000_000)...)
			round := x.commits()
			x.waits(int(round-x.round()) + 12)
			head := "\x15\x1f\x7c\x75\x00\x20"
			for _, log := range []string{"silent", "x", head[:5], head, head + strings.Repeat("a", 31), head + strings.Repeat("a", 33)} {
				x.answers(log)
				x.want(false, x.admin(lottReveal))
			}
			x.answers(strings.Repeat("b", 38))
			if log := x.want(true, x.admin(lottReveal)); !strings.HasSuffix(log[0], ",seed="+strings.Repeat("b", 32)) {
				x.t.Fatalf("%s: %q", x.arm, log)
			}
			x.want(true, x.register(1, x.list()))
			// The program of the beacon refuses a round that is too old.
			x.answers("")
			x.want(true, x.buy(1, 1_000_000)...)
			x.commits()
			x.waits(1020)
			x.want(false, x.admin(lottReveal))
		})

		run("winners", func(x dailyLottery) {
			x.ready()
			x.drawn(40)
			x.boxes = []string{lottBox(1), lottBox(math.MaxUint64)}
			for _, n := range []int{0, 41, 655, 657} {
				x.want(false, x.register(1, make([]byte, n)))
			}
			a := x.register(1, x.list())
			a.Boxes = nil
			x.want(false, a)
			list := []lottWinner{{1, 1, 16_000_000}, {1, 0, 0}, {1, 255, 1}, {2, 2, 1_000_000_000}, {9, 3, 5}, {2, 9, math.MaxUint64}}
			x.want(true, x.register(math.MaxUint64, x.list(list...)))
			for i := range uint64(17) {
				for from := range 3 {
					x.step(x.claim(from, math.MaxUint64, i))
					x.step(x.claim(from, math.MaxUint64, i))
				}
			}
			x.want(false, x.claim(1, 1, 2))
			a = x.claim(9, math.MaxUint64, 4)
			a.Boxes = nil
			x.want(false, a)
			a = x.claim(9, math.MaxUint64, 4)
			a.Boxes, a.Fee.Raw = x.claim(9, math.MaxUint64, 4).Boxes, 1000 // the application pays for the prize
			x.want(true, a)
			x.want(false, a)
			// The stored sum of open prizes is smaller than the prize.
			x.drawnAgain()
			x.want(true, x.register(1, x.list(lottWinner{3, 1, 40_000_000}, lottWinner{3, 1, 10})))
			x.must("setup.fund", x.pay(0, 100_000_000))
			x.want(false, x.claim(3, 1, 0))
			x.want(true, x.claim(3, 1, 1))
		})

		// The deposit for the box of the winners.
		run("poor", func(x dailyLottery) {
			x.ready()
			x.drawn(1)
			x.want(true, x.register(1, x.list(lottWinner{1, 1, 700_000}, lottWinner{1, 1, 9_000_000})))
			x.step(x.claim(1, 1, 1))
			x.step(x.claim(1, 1, 0))
			for i := range uint64(12) {
				x.drawnAgain()
				x.want(true, x.register(2+i, x.list(lottWinner{1, 1, 600_000}, lottWinner{1, 1, 500_000}, lottWinner{1, 1, 100_000})))
				for at := range uint64(3) {
					x.step(x.claim(1, 2+i, at))
				}
			}
		})

		// Boxes of every length that an earlier program could have written.
		for _, n := range []int{0, 31, 32, 33, 40, 41, 81, 82, 200, 615, 616, 655, 656, 659, 660, 661, 1070} {
			run(fmt.Sprint("box-", n), func(x dailyLottery) {
				x.stored(map[string]basics.TealValue{"unclaimed": u(1_000_000)}, func() {
					x.must("setup.fund", x.pay(0, 10_000_000))
					list := append(slices.Repeat(append(append(x.addrs[1][:], 3), word(1_000)...), 16), make([]byte, 1070-656)...)
					x.store(0, "box", lottBox(5), list[:n])
				})
				x.boxes = []string{lottBox(5)}
				for _, from := range []int{1, 2} {
					for i := range uint64(17) {
						x.want(n == 660 && i < 16 && from == 1, x.claim(from, 5, i))
					}
				}
				x.want(false, x.claim(1, 5, 3))
			})
		}

		// State that only an earlier program can have written.
		high := func(name string, changes map[string]basics.TealValue, more func(x dailyLottery), then func(x dailyLottery)) {
			run("stored-"+name, func(x dailyLottery) {
				x.stored(changes, func() {
					if more != nil {
						more(x)
					}
				})
				x.must("setup.fund", x.pay(0, 10_000_000))
				x.want(true, x.admin(lottOptIn))
				x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1_000_000_000))
				for i := range 3 {
					x.must("setup.join", x.transfer(i, x.addrs[i], x.lott, 0))
				}
				then(x)
			})
		}
		type state = map[string]basics.TealValue
		joined := func(x dailyLottery) {
			for i := range 3 {
				a := x.app(i, "")
				a.OnCompletion = tx.OptInOC
				x.must("setup.opt", a)
			}
		}
		buys := func(x dailyLottery) {
			for _, amount := range []uint64{0, 5, 6, 7, 1_000_000, 3_000_000} {
				x.step(x.buy(1, amount)...)
				x.step(x.buy(2, amount)...)
			}
		}
		high("price-0", state{"entry_price": u(0)}, joined, buys)
		high("price-3", state{"entry_price": u(3)}, joined, buys)
		high("paused", state{"is_paused": u(1), "total_entries": u(4), "cycle_end": u(1)}, joined, func(x dailyLottery) {
			x.want(false, x.buy(1, 1_000_000)...)
			x.want(false, x.admin(lottCommit))
		})
		high("paused-open", state{"is_paused": u(1)}, joined, func(x dailyLottery) { x.want(false, x.buy(1, 1_000_000)...) })
		high("entries", state{"total_entries": u(math.MaxUint64 - 2), "entry_price": u(1)}, joined, buys)
		high("pot", state{"pot": u(math.MaxUint64 - 2_000_000)}, joined, buys)
		for _, key := range []string{"entries_cur", "total_life"} {
			high(key, nil, func(x dailyLottery) {
				joined(x)
				// Buying and joining write all four.
				for _, k := range []string{"entries_cur", "entry_start", "total_life", "last_cycle"} {
					x.store(1, "local", k, word(1))
				}
				x.store(1, "local", key, word(math.MaxUint64-2))
			}, buys)
		}
		drawing := func(change state) state {
			all := state{"lott_rate": u(1), "test_mode": u(1), "total_entries": u(3)}
			for k, v := range change {
				all[k] = v
			}
			return all
		}
		reveals := func(fund ...uint64) func(x dailyLottery) {
			return func(x dailyLottery) {
				for i, n := range fund {
					x.must("setup.fund", x.pay(4+i, n))
				}
				x.waits(15)
				x.step(x.admin(lottReveal))
				x.step(x.admin(lottReveal))
			}
		}
		// The shares of these pots do not fit into 64 bits, each one later.
		high("pot-500", drawing(state{"pot": u(math.MaxUint64/500 + 1)}), nil, reveals())
		high("pot-1500", drawing(state{"pot": u(math.MaxUint64/1500 + 1)}), nil, reveals(700_000_000_000_000))
		high("pot-4000", drawing(state{"pot": u(math.MaxUint64/4000 + 1)}), nil, reveals(700_000_000_000_000, 700_000_000_000_000))
		high("pot-3999", drawing(state{"pot": u(math.MaxUint64 / 4000)}), nil, reveals(700_000_000_000_000, 700_000_000_000_000))
		high("pot-poor", drawing(state{"pot": u(400_000_000)}), nil, reveals())
		high("pot-poorer", drawing(state{"pot": u(100_000_000)}), nil, reveals())
		high("unclaimed", drawing(state{"unclaimed": u(math.MaxUint64 - 7), "pot": u(100)}), nil, reveals())
		high("cycle", drawing(state{"cycle_id": u(math.MaxUint64)}), nil, reveals())
		high("duration", drawing(state{"cycle_dur": u(math.MaxUint64 - 5)}), nil, reveals())
		high("future", drawing(state{"lott_rate": u(1 << 40)}), nil, reveals())
		ends := func(x dailyLottery) { x.step(x.admin(lottEnd)) }
		high("end-cycle", state{"cycle_id": u(math.MaxUint64), "cycle_end": u(1)}, nil, ends)
		high("end-duration", state{"cycle_dur": u(math.MaxUint64 - 5), "cycle_end": u(1)}, nil, ends)
		// The wallets are others than the creator, and the call has to name them.
		for _, key := range []string{"eng_wallet", "lott_wallet"} {
			high(key, drawing(state{key: s("\x07" + strings.Repeat("w", 31)), "pot": u(500_000)}), nil, func(x dailyLottery) {
				who := basics.Address([]byte(x.state()[key].Bytes))
				x.addrs = append(x.addrs, who)
				x.waits(15)
				x.want(false, x.admin(lottReveal))
				a := x.admin(lottReveal)
				a.Accounts = []basics.Address{who}
				x.step(a) // too little for a new account
				gift := x.pay(0, 100_000)
				gift.Receiver = who
				x.must("setup.gift", gift)
				x.want(true, a)
			})
		}

		// Several faults at once show the order of the checks.
		for status := range uint64(3) {
			for set := range uint64(8) {
				changes := state{"test_mode": u(status), "total_entries": u(3 * (set & 1)), "is_paused": u(set >> 1 & 1), "lott_rate": u(1000)}
				if set&4 != 0 {
					changes["cycle_end"] = u(1)
				}
				high(fmt.Sprintf("order-%d%d", status, set), changes, func(x dailyLottery) {
					a := x.app(1, "")
					a.OnCompletion = tx.OptInOC
					x.must("setup.opt", a)
					x.must("setup.fund", x.pay(0, 10_000_000))
					x.store(0, "box", lottBox(8), make([]byte, 660))
				}, func(x dailyLottery) {
					for _, amount := range []uint64{0, 1_500_000, 1_000_000} {
						for _, g := range x.faults(func() []tx.Transaction { return x.buy(1, amount) }) {
							x.step(g...)
						}
						x.step(x.buy(2, amount)...) // has not opted in
					}
					for _, from := range []int{1, 0} {
						for _, a := range []tx.Transaction{
							x.admin(lottOptIn), x.admin(lottRegister), x.admin(lottRegister, nil), x.admin(lottRegister, make([]byte, 9)), x.admin(lottRegister, word(7)),
							x.register(7, nil), x.register(8, nil), x.register(8, x.list()), x.register(7, x.list()), x.admin(lottReveal), x.admin(lottCommit), x.admin(lottEnd),
						} {
							a.Sender = x.addrs[from]
							x.step(a)
						}
					}
				})
			}
		}
		// Winners by whether they are the sender, have claimed and have a prize.
		high("order-claim", nil, func(x dailyLottery) {
			var list []lottWinner
			for i := range 16 {
				list = append(list, lottWinner{who: 1 + i&1, tier: 1, amount: uint64(i>>2&1) * 1000})
			}
			x.must("setup.fund", x.pay(0, 10_000_000))
			x.store(0, "box", lottBox(5), append(x.list(list...), 0b11001100, 0b11001100, 0, 0))
		}, func(x dailyLottery) {
			for _, cycle := range []uint64{4, 5} {
				for _, from := range []int{1, 2} {
					for i := range uint64(18) {
						x.step(x.claim(from, cycle, i))
					}
				}
			}
			for _, args := range [][][]byte{nil, {nil}, {make([]byte, 9)}, {word(5)}, {make([]byte, 9), make([]byte, 9)}, {word(4), make([]byte, 9)}, {word(4), word(16)}} {
				x.step(x.named(1, lottClaim, args...))
			}
		})

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x dailyLottery) { x.lives(rand.New(rand.NewPCG(seed, 77))) })
		}
	})
	// Behind the last action, and the places of a third and fourth byte of
	// claims, for which there are no winners.
	p.done(dailyLotteryUnreached...)
}

var dailyLotteryUnreached = []int{295, 740, 742, 743, 744, 747, 749, 752, 754, 755, 758, 850, 852, 855, 857, 858, 861, 862, 864, 867, 868}

func (x dailyLottery) drawnAgain() {
	x.t.Helper()
	x.drawn(1)
}

// lives plays at random, mostly what the state allows next.
func (x dailyLottery) lives(r *rand.Rand) {
	x.ready()
	x.answers("")
	for range 260 {
		state := x.state()
		cycle, status, round := state["cycle_id"].Uint, state["test_mode"].Uint, state["lott_rate"].Uint
		x.boxes = nil
		for i := range min(cycle, 6) {
			x.boxes = append(x.boxes, lottBox(cycle-i))
		}
		near := func(n uint64) uint64 { return n - 1 + r.Uint64N(3) }
		switch k := r.IntN(20); {
		case k < 7:
			amount := (1 + r.Uint64N(9)) * 1_000_000
			if r.IntN(6) == 0 {
				amount = near(amount)
			}
			x.step(x.buy(r.IntN(6), amount)...)
		case k < 9:
			x.jump(dailyDay / 2)
		case k < 12:
			a := x.claim(1+r.IntN(4), near(cycle), r.Uint64N(17))
			x.step(a)
		case k == 12:
			x.step(x.admin(lottEnd))
		case k == 13: // out of order
			x.step([]tx.Transaction{x.admin(lottCommit), x.admin(lottReveal), x.register(cycle, x.list())}[r.IntN(3)])
		case status == 0:
			if x.now() < state["cycle_end"].Uint {
				x.jump(dailyDay)
			}
			x.step(x.admin(lottCommit))
		case status == 1:
			var seed [32]byte
			for i := range seed {
				seed[i] = byte(r.Uint32())
			}
			if x.round() <= round {
				x.waits(int(round - x.round()))
				x.seeds(seed)
			} else if x.round() < round+11 {
				x.waits(int(round + 11 - x.round() + r.Uint64N(2)))
			}
			a := x.admin(lottReveal)
			a.Fee.Raw = 3999 + r.Uint64N(8)
			x.step(a)
		default:
			var list []lottWinner
			for range 16 {
				list = append(list, lottWinner{1 + r.IntN(4), byte(1 + r.IntN(3)), r.Uint64N(400_000)})
			}
			x.step(x.register(near(cycle), x.list(list...)))
		}
	}
}
