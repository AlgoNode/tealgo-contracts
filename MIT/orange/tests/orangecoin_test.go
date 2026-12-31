//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/ledgercore"
)

const (
	orangeCoinDigest = "f1cb5293aab435a7b60d8108147cc6458bfabfea047332f70360136ff0c1ddc5"
	orangeCoinClear  = "2b4c342f5433ebe591a1da77e013d1b72475562d48578dca8b84bac6651c3cb9"
	orangeCoinMine   = "mine(address)void"
	orangeCoinSupply = 4_000_000_00000000
	orangeCoinFirst  = 1_04857600
	orangeCoinStart  = 1_704_067_200
	orangeCoinMiners = 5 // accounts that take part
)

// orangeCoinModel is the contract in Go, written from the source of the original.
type orangeCoinModel struct {
	token, block, effort, count  uint64
	halving, left, mined, reward uint64
	last, current                basics.Address
	lastEffort, currentEffort    uint64
	own                          map[basics.Address]uint64 // those who have joined
	paid                         map[basics.Address]uint64
	payment                      string // log of the last call
}

func newOrangeCoinModel() *orangeCoinModel {
	return &orangeCoinModel{left: orangeCoinSupply / 2, reward: orangeCoinFirst, own: map[basics.Address]uint64{}, paid: map[basics.Address]uint64{}}
}

func (m *orangeCoinModel) state() map[string]basics.TealValue {
	return map[string]basics.TealValue{
		"token": u(m.token), "block": u(m.block), "total_effort": u(m.effort), "total_transactions": u(m.count),
		"halving": u(m.halving), "halving_supply": u(m.left), "mined_supply": u(m.mined), "miner_reward": u(m.reward),
		"last_miner": s(string(m.last[:])), "last_miner_effort": u(m.lastEffort),
		"current_miner": s(string(m.current[:])), "current_miner_effort": u(m.currentEffort), "start_timestamp": u(orangeCoinStart),
	}
}

// written is a program that stores the state.
func (m *orangeCoinModel) written() (program string) {
	state := m.state()
	for _, k := range slices.Sorted(maps.Keys(state)) {
		if v := state[k]; v.Type == basics.TealUintType {
			program += setGlobal(k, fmt.Sprintf("int %d", v.Uint))
		} else {
			program += setGlobal(k, tealBytes([]byte(v.Bytes)))
		}
	}
	return
}

func (m *orangeCoinModel) mine(round, fee uint64, to basics.Address, lastHolds bool) {
	m.payment = ""
	if now := round - round%5; now != m.block {
		if lastHolds {
			pay := m.reward
			if m.left <= pay {
				pay = m.left
			}
			m.paid[m.last] += pay
			m.payment = string(m.last[:]) + string(word(m.lastEffort))
			m.mined += pay
			if m.left -= pay; m.left == 0 {
				m.halving++
				m.left = orangeCoinSupply - m.mined
				if m.halving < 16 {
					m.left /= 2
					m.reward /= 2
				}
			}
		}
		if own, joined := m.own[m.last]; joined {
			m.own[m.last] = max(own, m.lastEffort) - m.lastEffort
		}
		m.block, m.last, m.lastEffort, m.currentEffort = now, m.current, m.currentEffort, 0
	}
	m.effort += fee
	m.count++
	m.own[to] += fee
	effort := m.own[to]
	if m.last == to {
		effort = max(effort, m.lastEffort) - m.lastEffort
	}
	if effort > m.currentEffort {
		m.current, m.currentEffort = to, effort
	}
}

type orangeCoinWorld struct {
	*world
	model *orangeCoinModel
}

func (x orangeCoinWorld) token() basics.AssetIndex {
	return basics.AssetIndex(x.state()["token"].Uint)
}

func (x orangeCoinWorld) born(args ...[]byte) tx.Transaction {
	a := x.create(11, 2, 1, 0, "")
	a.ApplicationArgs = args
	return a
}

func (x orangeCoinWorld) join(from int) tx.Transaction {
	a := x.app(from, "")
	a.OnCompletion = tx.OptInOC
	return a
}

func (x orangeCoinWorld) leave(from int) tx.Transaction {
	a := x.join(from)
	a.OnCompletion = tx.ClearStateOC
	return a
}

// mine names all accounts that the call can need.
func (x orangeCoinWorld) mine(from, to int, fee uint64) tx.Transaction {
	a := x.app(from, method(orangeCoinMine), x.addrs[to][:])
	a.Fee.Raw = fee
	var last basics.Address
	copy(last[:], x.state()["last_miner"].Bytes)
	a.Accounts = []basics.Address{x.addrs[to], last}
	a.ForeignAssets = []basics.AssetIndex{x.token()}
	return a
}

// want runs a group and compares the state with the model, which knows only
// calls that pass.
func (x orangeCoinWorld) want(pass bool, group ...tx.Transaction) {
	x.t.Helper()
	last := x.model.last
	holds := false
	if x.token() != 0 {
		_, holds = x.account(last).Assets[x.token()]
	}
	round := uint64(x.l.Latest()) + 1
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if (r.FailureMessage == "") != pass {
		x.t.Fatalf("%s: group %d: %q", x.arm, len(x.records), r.FailureMessage)
	}
	if !pass {
		return
	}
	for i, a := range group {
		if a.ApplicationID != x.id {
			continue
		}
		var to basics.Address
		switch a.OnCompletion {
		case tx.OptInOC:
			x.model.own[a.Sender] = 0
			if x.model.token == 0 {
				x.model.token = uint64(r.Txns[i].Txn.EvalDelta.InnerTxns[0].ApplyData.ConfigAsset)
			}
		case tx.ClearStateOC:
			delete(x.model.own, a.Sender)
		default:
			copy(to[:], a.ApplicationArgs[1])
			x.model.mine(round, a.Fee.Raw, to, holds)
			if got := fmt.Sprint(r.Txns[i].Txn.EvalDelta.Logs); got != fmt.Sprint(append([]string{}, slices.DeleteFunc([]string{x.model.payment}, func(s string) bool { return s == "" })...)) {
				x.t.Fatalf("%s: group %d: logs %q", x.arm, len(x.records), got)
			}
		}
	}
	x.holds(x.model.state())
	for i, who := range x.addrs[:orangeCoinMiners] {
		local, joined := x.account(who).AppLocalStates[x.id]
		if own, ok := x.model.own[who]; ok != joined || joined && local.KeyValue["effort"].Uint != own {
			x.t.Fatalf("%s: group %d: effort of %d is %v, want %d", x.arm, len(x.records), i, local.KeyValue, own)
		}
	}
	for who, paid := range x.model.paid {
		if x.token() != 0 && x.account(who).Assets[x.token()].Amount != paid {
			x.t.Fatalf("%s: group %d: %d ORA, want %d", x.arm, len(x.records), x.account(who).Assets[x.token()].Amount, paid)
		}
	}
}

// idle adds blocks until the given place in a turn of five rounds comes next.
func (x orangeCoinWorld) idle(place uint64) {
	for (uint64(x.l.Latest())+1)%5 != place {
		x.want(true, x.pay(9, 100_000))
	}
}

func (x orangeCoinWorld) hold(who int) tx.Transaction {
	return x.transfer(who, x.addrs[who], x.token(), 0)
}

// ready has miners, of whom the first three hold ORA, after the start.
func (x orangeCoinWorld) ready() {
	if x.id == 0 {
		x.runAt(0, "create", x.born())
	}
	x.want(true, x.pay(0, 1_000_000))
	for i := range orangeCoinMiners {
		a := x.join(i)
		a.Fee.Raw = 2000
		x.want(true, a)
	}
	for i := range 3 {
		x.want(true, x.hold(i))
	}
	if x.now() < orangeCoinStart {
		x.until(orangeCoinStart)
	}
}

// stored starts from written numbers. Only an update makes that possible.
func (x orangeCoinWorld) stored(change func(m *orangeCoinModel)) {
	change(x.model)
	x.install(x.model.written(), 1, 0)
	x.ready()
}

func TestM1OrangeCoin(t *testing.T) {
	p := newPilotIn(t, "MIT/orange/coin.csv", "orangecoin", "orangecoin", pair{audit(t, orangeCoinDigest), audit(t, orangeCoinClear)})
	run := func(name string, body func(x orangeCoinWorld)) {
		p.run(name, func(w *world) { body(orangeCoinWorld{w, newOrangeCoinModel()}) }, donorStart)
	}
	p.parallel(func() {
		// Efforts and rewards worked out by hand.
		run("life", func(x orangeCoinWorld) {
			x.runAt(0, "create", x.born())
			x.want(false, x.join(0)) // no algo
			x.want(true, x.pay(0, 1_000_000))
			x.want(false, x.join(0)) // no fee for the token
			x.ready()
			c := x.account(x.addrs[0]).AppParams[x.id]
			if c.GlobalState["halving_supply"].Uint != orangeCoinSupply/2 {
				x.t.Fatal(x.arm, "supply")
			}
			coin := x.account(x.id.Address()).AssetParams[x.token()]
			if coin.Total != orangeCoinSupply || coin.Decimals != 8 || coin.UnitName != "ORA" || coin.AssetName != "Orange" || coin.Manager != x.id.Address() || coin.Reserve != x.id.Address() || !coin.Freeze.IsZero() || !coin.Clawback.IsZero() {
				x.t.Fatal(x.arm, "token", coin)
			}
			x.idle(0)
			x.want(true, x.mine(0, 0, 3000))
			x.want(true, x.mine(1, 1, 5000)) // leads
			x.want(true, x.mine(0, 0, 1500))
			x.want(true, x.mine(3, 0, 1000)) // for another account, 5500 now
			x.idle(1)
			x.want(true, x.mine(2, 2, 2000)) // the next turn begins, nobody has won before
			x.idle(1)
			x.want(true, x.mine(1, 1, 2000)) // pays account 0
			if x.model.paid[x.addrs[0]] != orangeCoinFirst || x.model.own[x.addrs[0]] != 0 || x.model.own[x.addrs[1]] != 7000 {
				x.t.Fatal(x.arm, "first reward", x.model)
			}
			x.idle(1)
			x.want(false, x.mine(1, 1, 1000)) // no fee for the reward
			x.want(true, x.mine(4, 4, 20_000))
			x.want(false, x.mine(4, 4, 20_001))
			x.idle(1)
			x.want(true, x.mine(1, 1, 2000))
			x.idle(1)
			x.want(true, x.mine(1, 1, 2000)) // account 4 has won without ORA
			if x.model.paid[x.addrs[4]] != 0 || x.model.mined != 3*orangeCoinFirst {
				x.t.Fatal(x.arm, "mined", x.model.mined)
			}
		})

		run("create", func(x orangeCoinWorld) {
			sel := unhex(method(orangeCreate))
			// The payment always fails, so that no application stays behind.
			try := func(a tx.Transaction) {
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a, x.pay(4, 1<<60))
			}
			for oc := range tx.DeleteApplicationOC + 1 {
				if oc == tx.ClearStateOC || oc == tx.UpdateApplicationOC {
					continue
				}
				for _, args := range [][][]byte{nil, {sel}, {unhex(method(orangeCoinMine)), make([]byte, 32)}} {
					a := x.born(args...)
					a.OnCompletion = oc
					try(a)
				}
			}
			for _, args := range [][][]byte{{{}}, {sel[:3]}, {append(slices.Clone(sel), 0)}, {sel, []byte("more")}} {
				try(x.born(args...))
			}
			for n := range uint64(12) {
				for b := range uint64(3) {
					a := x.born()
					a.GlobalStateSchema = basics.StateSchema{NumUint: n, NumByteSlice: b}
					try(a)
				}
			}
			short := x.born()
			short.LocalStateSchema = basics.StateSchema{}
			x.runAt(0, "short", short)
			x.want(true, x.pay(0, 1_000_000))
			a := x.join(1)
			a.Fee.Raw = 2000
			x.want(false, a)
			x.earlier, x.id = []basics.AppIndex{x.id}, 0
			x.runAt(0, "selector", x.born(sel, []byte("more")))
			x.ready()
		})

		run("forms", func(x orangeCoinWorld) {
			x.runAt(0, "create", x.born())
			x.tries(x.born(), x.mine(1, 1, 1000)) // nobody has joined
			x.ready()
			for _, oc := range []tx.OnCompletion{tx.CloseOutOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.join(0)
				if a.OnCompletion = oc; oc == tx.UpdateApplicationOC {
					a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
				}
				x.want(false, a)
			}
			x.want(false, x.join(1)) // twice
			x.want(true, x.leave(1))
			x.want(false, x.mine(1, 1, 2000))
			x.want(true, x.join(1))
			x.tries(x.born(), x.mine(1, 1, 2000))
			x.tries(x.born(), x.app(1, method(orangeCreate)))
			x.tries(x.born(), x.app(1, "deadbeef", x.addrs[0][:]))
		})

		run("start", func(x orangeCoinWorld) {
			x.runAt(0, "create", x.born())
			x.want(true, x.pay(0, 1_000_000))
			for i := range orangeCoinMiners {
				a := x.join(i)
				a.Fee.Raw = 2000
				x.want(true, a)
			}
			x.want(false, x.mine(1, 1, 2000))
			x.until(orangeCoinStart - 1)
			x.want(false, x.mine(1, 1, 2000))
			x.until(orangeCoinStart)
			x.want(true, x.mine(1, 1, 2000))
		})

		run("references", func(x orangeCoinWorld) {
			x.ready()
			for turn := range 6 {
				x.idle(uint64(turn % 5))
				for range 3 {
					a := x.mine(2, turn%5, 3000)
					for i := range 4 {
						bad := a
						switch i {
						case 0:
							bad.Accounts = a.Accounts[:1]
						case 1:
							bad.Accounts = a.Accounts[1:]
						case 2:
							bad.ForeignAssets = nil
						case 3:
							bad.Accounts, bad.ForeignAssets = nil, nil
						}
						x.want(x.passes(bad), bad)
					}
					x.want(true, a)
				}
			}
			for fee := uint64(0); fee < 5000; fee += 500 {
				x.idle(0)
				for _, extra := range []uint64{0, 1000, 2000} {
					helper := x.pay(8, 100_000)
					helper.Fee.Raw = 1000 + extra
					group := []tx.Transaction{helper, x.mine(1, 1, fee)}
					x.want(x.passes(group...), group...)
				}
			}
		})

		// Winners who leave the application, ORA or both, and come back.
		run("leaving", func(x orangeCoinWorld) {
			x.ready()
			for i := range 4 {
				x.idle(0)
				x.want(true, x.mine(1, 1, 5000))
				if i&1 != 0 {
					x.want(true, x.leave(1))
				}
				if i&2 != 0 {
					gone := x.transfer(1, x.id.Address(), x.token(), 0)
					gone.AssetCloseTo = x.id.Address()
					delete(x.model.paid, x.addrs[1])
					x.want(true, gone)
				}
				x.idle(0)
				x.want(true, x.mine(2, 2, 2000)) // account 1 is the last winner
				if i == 1 {
					x.want(true, x.join(1)) // with less effort than it has won with
					x.want(true, x.mine(1, 1, 1000))
				}
				x.idle(0)
				x.want(true, x.mine(2, 2, 2000))
				if x.model.own[x.addrs[1]] != 0 {
					x.t.Log(x.arm, "effort left", x.model.own[x.addrs[1]])
				}
				if _, joined := x.model.own[x.addrs[1]]; !joined {
					x.want(true, x.join(1))
				}
				if i&2 != 0 {
					x.want(true, x.hold(1))
				}
			}
			// Several calls and a leave in one group.
			x.idle(0)
			x.want(true, x.mine(1, 1, 3000), x.mine(2, 2, 3000), x.mine(1, 1, 3000), x.mine(0, 2, 3000))
			x.want(true, x.mine(1, 1, 2000), x.leave(1), x.mine(2, 2, 2000))
		})

		// Every halving, with a supply that lasts for a few turns.
		for _, halving := range []uint64{0, 1, 13, 14, 15, 16} {
			for _, part := range []uint64{1, 99, 100, 101, 250} {
				run(fmt.Sprintf("halving-%d-%d", halving, part), func(x orangeCoinWorld) {
					x.stored(func(m *orangeCoinModel) {
						m.halving, m.reward, m.left = halving, 100, part
						m.mined = orangeCoinSupply - 5000 - part
					})
					for i := range 9 {
						if x.model.halving > 16 {
							x.want(false, x.mine(0, 0, 2000))
							break
						}
						x.idle(0)
						x.want(true, x.mine(i%3, i%3, 2000))
					}
				})
			}
		}

		// Stored numbers that no history reaches.
		for name, change := range map[string]func(m *orangeCoinModel){
			"over":          func(m *orangeCoinModel) { m.halving = 17 },
			"far over":      func(m *orangeCoinModel) { m.halving = math.MaxUint64 },
			"empty":         func(m *orangeCoinModel) { m.left, m.mined, m.halving = 0, orangeCoinSupply, 16 },
			"mined most":    func(m *orangeCoinModel) { m.mined = math.MaxUint64 - 5 },
			"mined more":    func(m *orangeCoinModel) { m.mined, m.left = orangeCoinSupply, 50 },
			"mined at last": func(m *orangeCoinModel) { m.mined, m.left, m.halving = orangeCoinSupply, 50, 15 },
			"no reward":     func(m *orangeCoinModel) { m.reward = 0 },
			"effort":        func(m *orangeCoinModel) { m.effort = math.MaxUint64 - 4000 },
			"count":         func(m *orangeCoinModel) { m.count = math.MaxUint64 - 2 },
			"last effort":   func(m *orangeCoinModel) { m.lastEffort = math.MaxUint64 },
			"current":       func(m *orangeCoinModel) { m.currentEffort = 1 << 40 },
		} {
			run("stored "+name, func(x orangeCoinWorld) {
				x.stored(change)
				for i := range 12 {
					a := x.mine(i%3, i%3, 2000)
					x.want(x.passes(a), a)
				}
			})
		}
		run("stored own effort", func(x orangeCoinWorld) {
			x.model.token = 9999 // there is no such asset
			x.setup("txn ApplicationID\nbz born\ntxn OnCompletion\nint OptIn\n!=\ntxn Sender\n"+tealBytes(x.addrs[5][:])+"\n==\n||\nbnz ready\ntxn Sender\nbyte \"effort\"\nint 18446744073709549115\napp_local_put\nb ready\nborn:\n"+x.model.written(), 1, 0)
			for i := range orangeCoinMiners {
				x.must("setup.join", x.join(i))
				x.model.own[x.addrs[i]] = math.MaxUint64 - 2500
			}
			x.must("setup.join", x.join(5)) // without a number
			x.update()
			x.until(orangeCoinStart)
			for i := range 8 {
				a := x.mine(1, 1+i%2, 1000)
				x.want(x.passes(a), a)
			}
			x.want(false, x.mine(1, 5, 1000))
		})

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x orangeCoinWorld) {
				r := rand.New(rand.NewPCG(seed, 112))
				if seed%2 == 0 {
					x.stored(func(m *orangeCoinModel) {
						m.halving, m.reward = 9, 1<<11
						m.left = 1 << 12
						m.mined = orangeCoinSupply - 1<<13
					})
				} else {
					x.ready()
				}
				for range 220 {
					who := r.IntN(orangeCoinMiners)
					_, joined := x.model.own[x.addrs[who]]
					switch r.IntN(14) {
					case 0:
						x.want(true, x.pay(9, 100_000))
						continue
					case 1:
						if joined {
							x.want(true, x.leave(who))
							continue
						}
					case 2:
						if _, has := x.account(x.addrs[who]).Assets[x.token()]; has {
							gone := x.transfer(who, x.id.Address(), x.token(), 0)
							gone.AssetCloseTo = x.id.Address()
							delete(x.model.paid, x.addrs[who])
							x.want(true, gone)
							continue
						}
						x.want(true, x.hold(who))
						continue
					}
					if !joined && r.IntN(3) > 0 {
						x.want(true, x.join(who))
						continue
					}
					var group []tx.Transaction
					for range 1 + r.IntN(8)/6 {
						group = append(group, x.mine(r.IntN(8), who, []uint64{1000, 2000, 2000, 1000 + r.Uint64N(4000), 19_999 + r.Uint64N(3)}[r.IntN(5)]))
					}
					x.want(x.passes(group...), group...)
				}
			})
		}
	})
	p.done()
}

// passes says whether a group would pass, without keeping it.
func (x orangeCoinWorld) passes(group ...tx.Transaction) bool {
	return x.peek(slices.Clone(group)...).FailureMessage == ""
}

// until sets the time of the last block.
func (x orangeCoinWorld) until(time int64) {
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp = time })
}
