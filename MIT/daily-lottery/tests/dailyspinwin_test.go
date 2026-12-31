//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	dailySpinDigest = "5fff5ce8e7995740023ad5bf652d7897d27e0fdb176059025dc4624e67ee1a50"

	spinCommit   = "spin_commit"
	spinReveal   = "spin_reveal"
	spinExpire   = "expire_spin"
	spinSeed     = "seed_pot"
	spinBoxes    = "setup_tier_boxes"
	spinTiers    = "update_tier_config"
	spinMinPot   = "update_min_pot"
	spinTimeout  = "update_expire_rounds"
	spinWallets  = "set_wallets"
	spinOptIn    = "admin_opt_in_asset"
	spinWithdraw = "withdraw_excess"
	spinStakes   = "update_stake_config"
	spinPause    = "pause"
	spinUnpause  = "unpause"
)

const spinAlgo = 1_000_000

type dailySpin struct{ *dailyWorld }

func (x dailySpin) born() tx.Transaction {
	a := x.create(22, 3, 0, 0, "")
	a.ExtraProgramPages = 1
	a.ApplicationArgs = [][]byte{word(uint64(x.lott)), word(uint64(dailyBeaconID))}
	return a
}

func spinRefs(a tx.Transaction) tx.Transaction {
	a.Boxes = []tx.BoxRef{{Name: []byte("t1")}, {Name: []byte("t2")}, {Name: []byte("t3")}}
	return a
}

func (x dailySpin) admin(name string, args ...uint64) tx.Transaction {
	var list [][]byte
	for _, n := range args {
		list = append(list, word(n))
	}
	a := spinRefs(x.named(0, name, list...))
	a.Fee.Raw = 5000
	return a
}

// reveal names the player and the two wallets, which the payments need.
func (x dailySpin) reveal() tx.Transaction {
	a := x.admin(spinReveal)
	state := x.state()
	for _, key := range []string{"spinner", "eng_wallet", "lott_wallet"} {
		a.Accounts = append(a.Accounts, basics.Address([]byte(state[key].Bytes)))
	}
	return a
}

func (x dailySpin) spin(from int, tier, power, stake uint64) []tx.Transaction {
	a := x.named(from, spinCommit, word(tier), word(power))
	a.Fee.Raw = 2000
	return []tx.Transaction{x.pay(from, stake), a}
}

// stake is what the next spin of a tier costs.
func (x dailySpin) stake(tier uint64) uint64 {
	state := x.state()
	share := state["pot"].Uint * state[fmt.Sprint("pct_t", tier)].Uint / 10_000
	return min(max(share, state["min_stake"].Uint), state["max_stake"].Uint) / 1000 * 1000
}

func (x dailySpin) seed(amount uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(0, amount), x.admin(spinSeed)}
}

func (x dailySpin) ready() {
	x.runAt(0, "create", x.born())
	x.equips()
	x.want(true, x.admin(spinBoxes))
}

func (x dailySpin) equips() {
	x.t.Helper()
	x.boxes = []string{"t1", "t2", "t3"}
	x.must("setup.fund", x.pay(0, 10*spinAlgo))
	x.want(true, x.admin(spinOptIn))
	x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1_000_000_000))
	for i := range 5 {
		x.must("setup.join", x.transfer(i, x.addrs[i], x.lott, 0))
	}
}

// settles gives the committed round a seed whose segment is n, and waits until
// the reveal can pass.
func (x dailySpin) settles(n uint64) [32]byte {
	round := x.state()["commit_round"].Uint
	var seed [32]byte
	copy(seed[:], word(38*777+n))
	seed[31] = 9
	if x.round() <= round {
		x.waits(int(round - x.round()))
		x.seeds(seed)
	}
	if x.round() < round+4 {
		x.waits(int(round + 4 - x.round()))
	}
	return seed
}

func (x dailySpin) state0() map[string]basics.TealValue {
	own := s(string(x.addrs[0][:]))
	state := map[string]basics.TealValue{"eng_wallet": own, "lott_wallet": own, "spinner": s(string(make([]byte, 32)))}
	for k, n := range map[string]uint64{
		"pot": 0, "spin_state": 0, "commit_round": 0, "spin_tier": 0, "spin_stake": 0, "spin_round": 0, "spin_power": 0,
		"total_spins": 0, "total_won": 0, "total_jackpots": 0, "is_paused": 0, "lott_id": uint64(x.lott), "beacon_id": uint64(dailyBeaconID),
		"min_pot_t1": 500_000_000, "min_pot_t2": 1_000_000_000, "min_pot_t3": 2_000_000_000, "expire_rounds": 100,
		"pct_t1": 300, "pct_t2": 600, "pct_t3": 1200, "min_stake": 100_000, "max_stake": 1_000_000_000,
	} {
		state[k] = u(n)
	}
	return state
}

// stored is an application whose state is that of a new one but for the
// changes. An earlier program wrote it, and the boxes too.
func (x dailySpin) stored(changes map[string]basics.TealValue, boxes map[string]string) {
	x.schema = basics.StateSchema{NumUint: 22, NumByteSlice: 3}
	x.setup(dailyStored, 0, 1)
	state := x.state0()
	maps.Copy(state, changes)
	x.storeAll(state)
	x.must("setup.fund", x.pay(0, 10*spinAlgo))
	for _, name := range []string{"t1", "t2", "t3"} {
		if boxes[name] != "" {
			x.store(0, "box", name, []byte(boxes[name]))
		}
	}
	x.update()
}

func TestM1DailySpinWin(t *testing.T) {
	p := newPilotIn(t, "MIT/daily-lottery/pilots.csv", "dailyspinwin", "dailyspinwin", pair{audit(t, dailySpinDigest), audit(t, dailyClear)})
	run := func(name string, body func(x dailySpin)) {
		p.run(name, func(w *world) { body(dailySpin{newDaily(w)}) }, dailyStart)
	}
	p.parallel(func() {
		// A game with all values worked out by hand.
		run("life", func(x dailySpin) {
			t := x.t
			x.runAt(0, "create", x.born())
			state := x.state0()
			x.holds(state)
			set := func(changes map[string]uint64) {
				t.Helper()
				for k, n := range changes {
					state[k] = u(n)
				}
				x.holds(state)
			}
			x.want(false, x.admin(spinOptIn)) // no Algo for the deposit yet
			join := x.admin(spinOptIn)
			join.Fee.Raw = 1000 // nor for the fee
			x.want(false, join)
			join.ForeignAssets = nil
			x.want(false, join)
			x.equips()
			x.logged("TIER_BOXES_CREATED", x.admin(spinBoxes))
			if x.box("t1") == nil || string(x.box("t1"))+string(x.box("t2"))+string(x.box("t3")) != "\x01\x01\x01\x00\x02\x02\x02\x00\x04\x04\x04\x00" {
				t.Fatal(x.arm, "boxes")
			}
			x.want(false, x.spin(1, 1, 1, 15*spinAlgo)...) // the pot is empty
			// The log reads the pot after the payment is in it.
			x.logged("POT_SEEDED:amount="+string(word(500*spinAlgo))+",pot="+string(word(1000*spinAlgo)), x.seed(500*spinAlgo)...)
			set(map[string]uint64{"pot": 500 * spinAlgo})
			x.want(false, x.spin(1, 2, 1, 30*spinAlgo)...) // too small for tier 2

			nobody := string(make([]byte, 32))
			plays := func(who int, tier, power, stake, segment, color, payout, after uint64, more map[string]uint64) {
				t.Helper()
				id := x.state()["total_spins"].Uint + 1
				round, reward := x.round(), x.has(who)
				x.logged("SPIN_STARTED:spinner="+string(x.addrs[who][:])+",tier="+string(word(tier))+",stake="+string(word(stake))+
					",power="+string(word(power))+",commit_round="+string(word(round+power))+",spin_id="+string(word(id)), x.spin(who, tier, power, stake)...)
				if x.has(who)-reward != stake/(10*spinAlgo) {
					t.Fatal(x.arm, "LOTT", x.has(who)-reward)
				}
				state["spinner"] = s(string(x.addrs[who][:]))
				set(map[string]uint64{"spin_state": 1, "commit_round": round + power, "spin_tier": tier, "spin_stake": stake, "spin_round": round, "spin_power": power})
				x.want(false, x.reveal())
				x.want(false, x.spin(who, tier, power, stake)...) // one at a time
				seed := x.settles(segment)
				before := x.algo(x.addrs[who])
				x.logged("SPIN_REVEALED:spinner="+nobody+",spin_id="+string(word(id))+",tier="+string(word(tier))+",segment="+string(word(segment))+
					",color="+string(word(color))+",payout="+string(word(payout))+",pot_after="+string(word(after))+",seed="+string(seed[:]), x.reveal())
				if x.algo(x.addrs[who])-before != payout {
					t.Fatal(x.arm, "payout", x.algo(x.addrs[who])-before)
				}
				state["spinner"] = s(nobody)
				now := map[string]uint64{"spin_state": 0, "commit_round": 0, "spin_tier": 0, "spin_stake": 0, "spin_round": 0, "spin_power": 0,
					"total_spins": id, "pot": after}
				maps.Copy(now, more)
				set(now)
			}
			// 3 percent of the pot is the stake. Then 10, 18 or 45 percent is paid.
			plays(1, 1, 3, 15_000_000, 3, 0, 0, 515_000_000, nil)
			plays(1, 1, 8, 15_450_000, 37, 0, 0, 530_450_000, nil)
			plays(2, 1, 1, 15_913_000, 2, 1, 53_045_000, 493_318_000, map[string]uint64{"total_won": 53_045_000})
			x.want(true, x.seed(1_506_682_000)...) // 2,000 Algo
			set(map[string]uint64{"pot": 2_000_000_000})
			plays(2, 3, 2, 240_000_000, 7, 2, 360_000_000, 1_880_000_000, map[string]uint64{"total_won": 413_045_000})
			own := x.algo(x.addrs[0])
			plays(1, 2, 4, 112_800_000, 1, 3, 846_000_000, 958_800_000, map[string]uint64{"total_won": 1_259_045_000, "total_jackpots": 1})
			if x.algo(x.addrs[0]) != own+2*94_000_000-5000 {
				t.Fatal(x.arm, "wallets")
			}

			// Without a seed of ours the ledger gives zero, and that is gold.
			x.want(true, x.spin(1, 1, 1, 28_764_000)...)
			x.waits(5)
			if log := x.want(true, x.reveal()); !strings.HasSuffix(log[0], ",seed="+nobody) || !strings.Contains(log[0], ",color="+string(word(3))) {
				t.Fatalf("%s: %q", x.arm, log)
			}
			set(map[string]uint64{"pot": 460_224_000, "total_spins": 6, "total_won": 1_259_045_000 + 431_460_000, "total_jackpots": 2})

			// Nobody reveals the next one.
			x.want(true, x.admin(spinMinPot, 1, 5))
			x.want(true, x.admin(spinTimeout, 20))
			set(map[string]uint64{"min_pot_t1": 5, "expire_rounds": 20})
			round := x.round()
			x.want(true, x.spin(4, 1, 1, 13_806_000)...)
			for x.round() <= round+20 {
				x.want(false, x.named(3, spinExpire))
				x.waits(1)
			}
			x.logged("SPIN_EXPIRED:spinner="+nobody+",spin_id="+string(word(7))+",forfeit="+string(word(13_806_000)), x.named(3, spinExpire))
			set(map[string]uint64{"pot": 474_030_000, "total_spins": 7})
			x.want(false, x.named(3, spinExpire))

			x.logged("GAME_PAUSED", x.admin(spinPause))
			set(map[string]uint64{"is_paused": 1})
			x.want(false, x.spin(4, 1, 1, 14_220_000)...)
			x.logged("GAME_UNPAUSED", x.admin(spinUnpause))
			set(map[string]uint64{"is_paused": 0})
			x.logged("STAKE_CONFIG_UPDATED:pct_t1="+string(word(1))+",pct_t2="+string(word(5000))+",pct_t3="+string(word(7))+
				",min="+string(word(1_000_999))+",max="+string(word(2_000_999)), x.admin(spinStakes, 1, 5000, 7, 1_000_999, 2_000_999))
			set(map[string]uint64{"pct_t1": 1, "pct_t2": 5000, "pct_t3": 7, "min_stake": 1_000_999, "max_stake": 2_000_999, "is_paused": 0})
			x.want(true, x.admin(spinMinPot, 2, 6))
			x.want(true, x.admin(spinMinPot, 3, 7))
			set(map[string]uint64{"min_pot_t2": 6, "min_pot_t3": 7})
			x.logged("TIER_UPDATED:tier="+string(word(2))+",green="+string(word(0))+",blue="+string(word(37))+",gold="+string(word(0)), x.admin(spinTiers, 2, 0, 37, 0))
			if string(x.box("t2")) != "\x00\x25\x00\x00" {
				t.Fatal(x.arm, "box")
			}
			plays(4, 1, 1, 1_000_000, 0, 3, 213_313_500, 214_313_500, map[string]uint64{"total_won": 1_903_818_500, "total_jackpots": 3})
			plays(4, 2, 1, 2_000_000, 36, 2, 38_576_430, 177_737_070, map[string]uint64{"total_won": 1_942_394_930})

			wallets := x.admin(spinWallets)
			wallets.Accounts = []basics.Address{x.addrs[5], x.addrs[6]}
			x.want(true, wallets)
			state["eng_wallet"], state["lott_wallet"] = s(string(x.addrs[5][:])), s(string(x.addrs[6][:]))
			x.holds(state)
			five, six := x.algo(x.addrs[5]), x.algo(x.addrs[6])
			plays(1, 1, 1, 1_000_000, 0, 3, 79_981_681, 80_981_681, map[string]uint64{"total_won": 2_022_376_611, "total_jackpots": 4})
			if x.algo(x.addrs[5]) != five+8_886_853 || x.algo(x.addrs[6]) != six+8_886_853 {
				t.Fatal(x.arm, "other wallets")
			}
			left := x.algo(x.id.Address()) - 81_981_681
			x.want(false, x.admin(spinWithdraw, left+1))
			own = x.algo(x.addrs[0])
			x.want(true, x.admin(spinWithdraw, left))
			if x.algo(x.addrs[0]) != own+left-5000 {
				t.Fatal(x.arm, "withdrawal")
			}
			x.want(false, x.admin(spinWithdraw, 1))
			x.holds(state)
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

		run("create", func(x dailySpin) {
			for uints := range uint64(22) {
				a := x.born()
				a.GlobalStateSchema.NumUint = uints
				x.want(false, a)
			}
			for byteSlices := range uint64(3) {
				a := x.born()
				a.GlobalStateSchema.NumByteSlice = byteSlices
				x.want(false, a)
			}
			nine := make([]byte, 9)
			for _, args := range [][][]byte{nil, {{}}, {word(0)}, {nine}, {word(1)}, {word(0), nine}, {word(1), nil}, {word(1), nine}, {word(1), word(0)}, {nil, word(1)}} {
				a := x.born()
				a.ApplicationArgs = args
				x.want(false, a)
			}
			for _, oc := range []tx.OnCompletion{tx.CloseOutOC, tx.OptInOC, tx.DeleteApplicationOC, tx.NoOpOC} {
				a := x.born()
				a.OnCompletion, a.ApplicationArgs = oc, [][]byte{{7}, []byte("8 bytes!"), []byte(spinPause)}
				x.step(a)
				if x.id != 0 {
					x.earlier, x.id = append(x.earlier, x.id), 0
				}
			}
		})

		run("forms", func(x dailySpin) {
			x.ready()
			x.want(true, x.admin(spinMinPot, 1, 1))
			x.want(true, x.seed(100*spinAlgo)...)
			x.forms(x.born(), x.seed(1*spinAlgo)...)
			for _, a := range []tx.Transaction{
				x.admin("none"), x.admin(spinBoxes), x.admin(spinTiers, 1, 9, 9, 9), x.admin(spinMinPot, 2, 900), x.admin(spinTimeout, 50),
				x.admin(spinOptIn), x.admin(spinWithdraw, 9), x.admin(spinStakes, 100, 200, 300, 100_000, 200_000), x.admin(spinPause), x.admin(spinUnpause),
				x.admin(spinWallets),
			} {
				x.forms(x.born(), a)
			}
			x.forms(x.born(), x.spin(1, 1, 1, 200_000)...)
			x.step(x.spin(1, 1, 1, 200_000)...)
			x.waits(5)
			x.forms(x.born(), x.reveal())
			x.step(x.spin(1, 1, 1, 200_000)...)
			x.waits(60)
			x.forms(x.born(), x.named(4, spinExpire))
		})

		run("creator", func(x dailySpin) {
			x.ready()
			all := func() {
				for _, a := range []tx.Transaction{
					x.admin(spinReveal), x.admin(spinBoxes), x.admin(spinTiers, 1, 9, 9, 9), x.admin(spinMinPot, 2, 900), x.admin(spinTimeout, 50),
					x.admin(spinOptIn), x.admin(spinWithdraw, 9), x.admin(spinStakes, 100, 200, 300, 100_000, 200_000), x.admin(spinPause), x.admin(spinUnpause),
				} {
					a.Sender = x.addrs[1]
					x.want(false, a)
				}
				g := x.seed(5)
				g[0].Sender, g[1].Sender = x.addrs[1], x.addrs[1]
				x.want(false, g...)
				a := x.admin(spinWallets)
				a.Sender, a.Accounts = x.addrs[1], x.addrs[1:3]
				x.want(false, a)
			}
			all()
			// What waits for the end of a spin.
			x.want(true, x.admin(spinMinPot, 1, 1))
			x.want(true, x.seed(100*spinAlgo)...)
			x.want(true, x.spin(1, 1, 1, 3*spinAlgo)...)
			all()
			x.want(false, x.admin(spinTiers, 1, 9, 9, 9))
			x.want(false, x.admin(spinWithdraw, 9))
			x.want(false, x.admin(spinStakes, 100, 200, 300, 100_000, 200_000))
			for _, a := range []tx.Transaction{x.admin(spinBoxes), x.admin(spinMinPot, 2, 900), x.admin(spinTimeout, 50), x.admin(spinPause), x.admin(spinUnpause), x.admin(spinOptIn)} {
				x.want(true, a)
			}
			x.want(true, x.seed(5)...)
			for n := range 3 {
				a := x.admin(spinWallets)
				a.Accounts = x.addrs[1 : 1+n]
				x.want(n == 2, a)
			}
		})

		run("limits", func(x dailySpin) {
			x.ready()
			x.want(true, x.seed(500*spinAlgo)...)
			const top = math.MaxUint64
			for _, tier := range []uint64{0, 1, 2, 3, 4, top} {
				x.want(tier > 0 && tier < 4, x.admin(spinTiers, tier, 1, 2, 3))
				x.want(tier > 0 && tier < 4, x.admin(spinMinPot, tier, 1000))
				for _, power := range []uint64{0, 9, top, 1, 8} {
					ok := tier > 0 && tier < 4 && power > 0 && power < 9
					stake := map[uint64]uint64{1: 300, 2: 600, 3: 1200}[tier] * x.state()["pot"].Uint / 10_000 / 1000 * 1000
					x.want(ok, x.spin(1, tier, power, stake)...)
					if ok {
						x.settles(tier + power)
						x.want(true, x.reveal())
					}
				}
			}
			for _, n := range [][3]uint64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {37, 0, 0}, {12, 13, 12}, {12, 13, 13}, {38, 0, 0}, {0, 38, 0}, {0, 0, 38},
				{top, 1, 0}, {1, top, 0}, {top, 0, 1}, {1, 0, top}, {top, 0, 0}, {0, 0, top}} {
				x.step(x.admin(spinTiers, 3, n[0], n[1], n[2]))
			}
			for _, n := range []uint64{0, 1, top} {
				x.want(n > 0, x.admin(spinMinPot, 2, n))
			}
			for _, n := range []uint64{0, 19, 20, 21, 499, 500, 501, top} {
				x.want(n >= 20 && n <= 500, x.admin(spinTimeout, n))
			}
			good := [5]uint64{100, 200, 300, 5000, 6000}
			for at, values := range [][]uint64{{0, 1, 5000, 5001, top}, {0, 1, 5000, 5001, top}, {0, 1, 5000, 5001, top}, {0, 999, 1000, 6000, 6001}, {0, 4999, 5000, 10_000_000_000, 10_000_000_001, top}} {
				for _, n := range values {
					v := good
					v[at] = n
					x.step(x.admin(spinStakes, v[:]...))
				}
			}
			for _, n := range []uint64{0, 1, x.algo(x.id.Address()), x.algo(x.id.Address()) + 1, top, 100} {
				x.step(x.admin(spinWithdraw, n))
			}
			a := x.admin(spinWithdraw, 1)
			a.Fee.Raw = 1999
			x.want(false, a)
		})

		// Every payment that is not the right one.
		run("payment", func(x dailySpin) {
			x.ready()
			for _, amount := range []uint64{0, 1, 500 * spinAlgo} {
				x.want(amount > 0, x.seed(amount)...)
			}
			x.want(true, x.admin(spinMinPot, 1, 500*spinAlgo+1))
			for _, good := range []func() []tx.Transaction{
				func() []tx.Transaction { return x.seed(7) },
				func() []tx.Transaction { return x.spin(1, 1, 1, 15*spinAlgo) },
			} {
				who := good()[0].Sender
				x.want(false, good()[1])
				x.want(false, good()[1], good()[0])
				x.want(false, append(good(), x.pay(1, 0))...)
				x.want(false, append([]tx.Transaction{x.pay(1, 0)}, good()...)...)
				g := good()
				g[0].Receiver = x.addrs[3]
				x.want(false, g...)
				g = good()
				g[0].Sender = x.addrs[2]
				x.want(false, g...)
				give := x.transfer(1, x.id.Address(), x.lott, 0)
				give.Sender = who
				x.want(false, give, good()[1])
			}
			for _, amount := range []uint64{0, 14_999_999, 15_000_001, 14_999_000, 15_001_000} {
				x.want(false, x.spin(1, 1, 1, amount)...)
			}
			good := func() []tx.Transaction { return x.spin(1, 1, 1, 15*spinAlgo) }
			g := good()
			g[1].Fee.Raw = 1999 // the caller pays for the transfer
			x.want(false, g...)
			g = good()
			g[1].ForeignAssets = nil
			x.want(false, g...)
			x.want(false, x.spin(6, 1, 1, 15*spinAlgo)...) // has not joined LOTT
			x.must("setup.join", x.transfer(6, x.addrs[6], x.lott, 0))
			back := tx.Transaction{Type: "axfer"}
			back.Sender, back.Fee.Raw, back.XferAsset, back.AssetSender, back.AssetReceiver, back.AssetAmount = x.addrs[dailyIssuer], 1000, x.lott, x.id.Address(), x.addrs[dailyIssuer], 1_000_000_000
			x.must("setup.back", back)
			x.want(false, x.spin(6, 1, 1, 15*spinAlgo)...)
			x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1))
			x.want(true, x.spin(6, 1, 1, 15*spinAlgo)...)
			x.want(false, x.spin(1, 1, 1, 15*spinAlgo)...)
		})

		run("reveal", func(x dailySpin) {
			x.ready()
			x.want(true, x.seed(500*spinAlgo)...)
			x.want(false, x.admin(spinReveal))
			for power := uint64(1); power <= 8; power += 7 {
				x.want(true, x.admin(spinMinPot, 1, 1))
				round := x.round() + power
				x.want(true, x.spin(1, 1, power, x.stake(1))...)
				for x.round() < round+4 {
					x.want(false, x.reveal())
					x.waits(1)
				}
				for _, fee := range []uint64{1000, 1999, 2000, 2999, 3000, 3999, 4000, 4999} { // gold, all four payments
					a := x.reveal()
					a.Fee.Raw = fee
					x.want(false, a)
				}
				for i := range 6 {
					a := x.reveal()
					switch i {
					case 0:
						a.ForeignApps = nil
					case 1:
						a.Accounts = nil
					case 2:
						a.Boxes = nil
					case 3:
						a.Boxes = a.Boxes[1:]
					case 4:
						a.Boxes = a.Boxes[:1]
					case 5:
						a.Accounts = a.Accounts[:1]
					}
					x.want(i > 3, a)
					if i > 3 {
						x.want(true, x.spin(1, 1, power, x.stake(1))...)
						x.waits(int(power) + 5)
					}
				}
				x.want(true, x.reveal())
			}
			// The wallets have to be named if they are others.
			wallets := x.admin(spinWallets)
			wallets.Accounts = x.addrs[5:7]
			x.want(true, wallets)
			for segment := range uint64(4) {
				x.want(true, x.spin(1, 1, 2, x.stake(1))...)
				x.settles(segment)
				for drop := range 3 {
					a := x.reveal()
					a.Accounts = append(a.Accounts[:drop:drop], a.Accounts[drop+1:]...)
					x.want(segment > 0 && (drop > 0 || segment == 3), a)
					if segment > 0 && (drop > 0 || segment == 3) {
						x.want(true, x.spin(1, 1, 2, x.stake(1))...)
						x.settles(segment)
					}
				}
				x.want(true, x.reveal())
			}
		})

		// Every segment of every tier, also of other tiers than the first ones.
		run("wheel", func(x dailySpin) {
			x.ready()
			x.want(true, x.seed(5000*spinAlgo)...)
			x.want(true, x.admin(spinTiers, 2, 5, 7, 11))
			for n := range uint64(3 * 39) {
				tier := 1 + n%3
				if n > 40 {
					tier = 2
				}
				for i := range uint64(3) {
					x.step(x.admin(spinMinPot, i+1, 1))
				}
				x.want(true, x.spin(1+int(n%4), tier, 1+n%8, x.stake(tier))...)
				x.settles(n % 38)
				x.want(true, x.reveal())
				if x.state()["pot"].Uint < 100*spinAlgo {
					x.want(true, x.seed(900*spinAlgo)...)
				}
			}
		})

		// Other answers than a seed, of the same and of other lengths.
		run("beacon", func(x dailySpin) {
			x.ready()
			x.want(true, x.seed(500*spinAlgo)...)
			x.want(true, x.spin(1, 1, 1, 15*spinAlgo)...)
			x.waits(6)
			head := "\x15\x1f\x7c\x75\x00\x20"
			for _, log := range []string{"silent", "x", head[:5], head, head + strings.Repeat("a", 31), head + strings.Repeat("a", 33)} {
				x.answers(log)
				x.want(false, x.reveal())
			}
			x.answers(strings.Repeat("\xff", 38))
			if log := x.want(true, x.reveal()); !strings.HasSuffix(log[0], ",seed="+strings.Repeat("\xff", 32)) {
				x.t.Fatalf("%s: %q", x.arm, log)
			}
			// The program of the beacon refuses a round that is too old, and the
			// spin can only expire.
			x.answers("")
			x.want(true, x.spin(1, 1, 1, 15_450_000)...)
			x.waits(1020)
			x.want(false, x.reveal())
			x.want(true, x.named(2, spinExpire))
		})

		run("boxes", func(x dailySpin) {
			x.runAt(0, "create", x.born())
			for i := range 4 {
				a := x.admin(spinBoxes)
				a.Boxes = a.Boxes[:i]
				x.want(false, a) // no Algo for the deposit, with all three
			}
			x.equips()
			for i := range 4 {
				a := x.admin(spinBoxes)
				a.Boxes = a.Boxes[:i]
				x.want(i == 3, a)
			}
			for tier := range uint64(3) {
				a := x.admin(spinTiers, tier+1, 1, 2, 3)
				a.Boxes = append(a.Boxes[:tier:tier], a.Boxes[tier+1:]...)
				x.want(false, a)
			}
		})
		run("no boxes", func(x dailySpin) {
			x.runAt(0, "create", x.born())
			x.equips()
			x.want(true, x.seed(500*spinAlgo)...)
			x.want(true, x.spin(1, 1, 1, 15*spinAlgo)...)
			x.waits(6)
			x.want(false, x.reveal())
			x.waits(100)
			x.want(true, x.named(2, spinExpire))
			x.want(true, x.admin(spinTiers, 1, 1, 0, 0)) // makes the box
			x.want(true, x.spin(1, 1, 1, 15_450_000)...)
			x.waits(6)
			x.want(true, x.reveal())
		})

		// State that only an earlier program can have written.
		type state = map[string]basics.TealValue
		tiers := map[string]string{"t1": "\x01\x01\x01\x00", "t2": "\x02\x02\x02\x00", "t3": "\x04\x04\x04\x00"}
		stored := func(name string, changes state, boxes map[string]string, then func(x dailySpin)) {
			run("stored-"+name, func(x dailySpin) {
				x.stored(changes, boxes)
				x.boxes = []string{"t1", "t2", "t3"}
				x.want(true, x.admin(spinOptIn))
				x.must("setup.lott", x.transfer(dailyIssuer, x.id.Address(), x.lott, 1_000_000_000))
				x.must("setup.join", x.transfer(1, x.addrs[1], x.lott, 0))
				then(x)
			})
		}
		const top = math.MaxUint64
		open := func(changes state) state {
			all := state{"spin_state": u(1), "commit_round": u(1), "spin_tier": u(1), "spin_stake": u(3000), "spin_round": u(1), "spin_power": u(1),
				"expire_rounds": u(20), "pot": u(1_000_000)}
			maps.Copy(all, changes)
			return all
		}
		for n, size := range map[int]string{3: "\x01\x01\x01", 5: "\x01\x01\x01\x00\x05"} {
			stored(fmt.Sprint("box-", n), open(nil), map[string]string{"t1": size, "t2": size, "t3": size}, func(x dailySpin) {
				x.want(false, x.admin(spinBoxes))
				x.waits(3)
				x.want(n == 5, x.reveal())
				x.step(x.admin(spinTiers, 2, 1, 1, 1))
			})
		}
		commits := func(x dailySpin) { x.step(x.spin(1, 1, 1, 100_000)...) }
		stored("share", state{"pot": u(top/300 + 1)}, tiers, commits)
		stored("spins", state{"pot": u(1), "total_spins": u(top), "min_pot_t1": u(1)}, tiers, commits)
		stored("tier-7", open(state{"spin_tier": u(7)}), tiers, func(x dailySpin) { x.waits(3); x.want(true, x.reveal()) })
		stored("seed", state{"pot": u(top - 10)}, tiers, func(x dailySpin) {
			for _, n := range []uint64{11, 10, 6, 5, 4} {
				x.step(x.seed(n)...)
			}
		})
		stored("seed-5", state{"pot": u(top - 10)}, tiers, func(x dailySpin) { x.want(true, x.seed(5)...) })
		stored("withdraw", state{"pot": u(top - 999_999)}, tiers, func(x dailySpin) { x.want(false, x.admin(spinWithdraw, 1)) })
		stored("expire-round", open(state{"spin_round": u(top - 19)}), tiers, func(x dailySpin) { x.want(false, x.named(1, spinExpire)) })
		expires := func(x dailySpin) { x.waits(25); x.want(false, x.named(1, spinExpire)) }
		stored("expire-pot", open(state{"pot": u(top - 2999)}), tiers, expires)
		stored("expire-spins", open(state{"total_spins": u(top)}), tiers, expires)
		// Each color with values that do not fit into 64 bits.
		for segment, part := range []uint64{4500, 1800, 1000, 0} {
			reveals := func(x dailySpin) {
				x.answers("\x15\x1f\x7c\x75\x00\x20" + string(word(uint64(segment))) + strings.Repeat("r", 24))
				x.waits(3)
				x.step(x.reveal())
			}
			name := fmt.Sprintf("color-%d-", part)
			stored(name+"stake", open(state{"spin_stake": u(top - 7)}), tiers, reveals)
			if part > 0 {
				stored(name+"pot", open(state{"pot": u(top/part + 1)}), tiers, reveals)
				stored(name+"won", open(state{"total_won": u(top - 7)}), tiers, reveals)
			} else {
				stored(name+"pot", open(state{"pot": u(top / 400)}), tiers, reveals)
			}
			stored(name+"spins", open(state{"total_spins": u(top)}), tiers, reveals)
			stored(name+"gold", open(state{"total_jackpots": u(top)}), tiers, reveals)
			for pot := range uint64(4) {
				stored(fmt.Sprint(name, pot), open(state{"pot": u(pot * 700)}), tiers, reveals)
				stored(fmt.Sprint(name, "small-", pot), open(state{"pot": u(pot)}), tiers, reveals)
			}
			// The pot is more than the application has, so one of the payments fails.
			for _, pot := range []uint64{17, 18, 19, 20, 21, 22, 60} {
				stored(fmt.Sprint(name, "poor-", pot), open(state{"pot": u(pot * spinAlgo)}), tiers, reveals)
			}
		}

		// Several faults at once show the order of the checks.
		for set := range uint64(8) {
			changes := state{"is_paused": u(set & 1), "pot": u(2_000_000), "min_pot_t1": u(1 + 3_000_000*(set>>1&1)), "spin_state": u(set >> 2), "commit_round": u(1000), "spin_round": u(1000), "beacon_id": u(5)}
			stored(fmt.Sprint("order-", set), changes, tiers, func(x dailySpin) {
				nine := make([]byte, 9)
				for _, tier := range [][]byte{nil, nine, word(0), word(4), word(1)} {
					for _, power := range [][]byte{nil, nine, word(0), word(9), word(1)} {
						g := x.spin(1, 0, 0, 5)
						g[1].ApplicationArgs = [][]byte{[]byte(spinCommit), tier, power}
						x.step(g...)
					}
					a := x.named(1, spinCommit, tier)
					x.step(x.pay(1, 5), a)
				}
				x.step(x.named(1, spinCommit))
				for _, amount := range []uint64{5, 100_000} {
					for _, g := range x.faults(func() []tx.Transaction { return x.spin(1, 1, 1, amount) }) {
						x.step(g...)
					}
				}
				for _, amount := range []uint64{0, 5} {
					for _, g := range x.faults(func() []tx.Transaction { return x.seed(amount) }) {
						x.step(g...)
					}
				}
				x.step(x.admin(spinReveal))
				x.step(x.named(1, spinReveal))
				x.step(x.named(1, spinExpire))
			})
		}
		for idle := range uint64(2) {
			stored(fmt.Sprint("order-admin-", idle), state{"spin_state": u(idle)}, tiers, func(x dailySpin) {
				for _, from := range []int{1, 0} {
					call := func(name string, args ...[]byte) {
						a := spinRefs(x.named(from, name, args...))
						a.Fee.Raw = 5000
						x.step(a)
					}
					nine := make([]byte, 9)
					// All arguments good but one or two.
					two := func(name string, good []uint64, bad ...[]byte) {
						for i := range good {
							for j := range i + 1 {
								for _, first := range bad {
									for _, second := range bad {
										var args [][]byte
										for _, n := range good {
											args = append(args, word(n))
										}
										args[i], args[j] = first, second
										call(name, args...)
									}
								}
							}
							var args [][]byte
							for _, n := range good[:i] {
								args = append(args, word(n))
							}
							call(name, args...)
						}
					}
					two(spinStakes, []uint64{1, 2, 3, 5000, 6000}, nine, word(0), word(5001), word(20_000_000_000))
					two(spinTiers, []uint64{1, 2, 3, 4}, nine, word(0), word(38), word(math.MaxUint64))
					two(spinMinPot, []uint64{2, 3}, nine, word(0))
					two(spinTimeout, []uint64{30}, nine, word(0), word(501))
					two(spinWithdraw, []uint64{1}, nine, word(0), word(11*spinAlgo), word(math.MaxUint64))
				}
			})
		}

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x dailySpin) { x.lives(rand.New(rand.NewPCG(seed, 78))) })
		}
	})
	p.done()
}

// lives plays at random, mostly what the state allows next.
func (x dailySpin) lives(r *rand.Rand) {
	x.ready()
	x.want(true, x.seed(2000*spinAlgo)...)
	for range 260 {
		state := x.state()
		near := func(n uint64) uint64 { return n - 1 + r.Uint64N(3) }
		switch k := r.IntN(24); {
		case k == 0:
			x.step(x.seed(r.Uint64N(900 * spinAlgo))...)
		case k == 1:
			x.step(x.admin(spinTiers, 1+r.Uint64N(3), r.Uint64N(16), r.Uint64N(16), r.Uint64N(12)))
		case k == 2:
			x.step(x.admin(spinMinPot, 1+r.Uint64N(3), r.Uint64N(300*spinAlgo)))
		case k == 3:
			least := 1000 + r.Uint64N(5*spinAlgo)
			x.step(x.admin(spinStakes, near(r.Uint64N(900)+1), 1+r.Uint64N(900), 1+r.Uint64N(5000), least, near(least+r.Uint64N(200*spinAlgo))))
		case k == 4:
			a := x.admin(spinWallets)
			a.Accounts = []basics.Address{x.addrs[r.IntN(7)], x.addrs[r.IntN(7)]}
			x.step(a)
		case k == 5:
			x.step([]tx.Transaction{x.admin(spinPause), x.admin(spinUnpause), x.admin(spinTimeout, 18+r.Uint64N(40)), x.admin(spinBoxes)}[r.IntN(4)])
		case k == 6:
			free := x.algo(x.id.Address()) - min(state["pot"].Uint+spinAlgo, x.algo(x.id.Address()))
			x.step(x.admin(spinWithdraw, near(free+1)))
		case k == 7:
			x.step([]tx.Transaction{x.reveal(), x.named(2, spinExpire)}[r.IntN(2)])
		case state["is_paused"].Uint == 1:
			x.step(x.admin(spinUnpause))
		case state["spin_state"].Uint == 0:
			tier := 1 + r.Uint64N(3)
			stake := x.stake(tier)
			if r.IntN(9) == 0 {
				stake = near(stake)
			}
			x.step(x.spin(r.IntN(6), tier, r.Uint64N(9), stake)...)
		case r.IntN(8) == 0:
			x.waits(int(state["expire_rounds"].Uint))
			x.step(x.named(3, spinExpire))
		default:
			segment := r.Uint64N(38)
			if r.IntN(3) == 0 {
				segment = r.Uint64N(3)
			}
			x.settles(segment)
			a := x.reveal()
			a.Fee.Raw = 1000 * (2 + r.Uint64N(4))
			x.step(a)
		}
	}
}
