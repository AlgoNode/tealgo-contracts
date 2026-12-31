//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/crypto/merklesignature"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	talgoProgram = "2e2b4bfc12826113a346b85f8b4d3c9bbf40a490c23267622dd87a21d00be2b8"
	talgoClear   = "d17be8c9ad6dedb5b4394a8fdc00273a4deb4725415ff8ce151a12544b4a280a"
)

const (
	talgoInit      = "init"
	talgoMint      = "mint"
	talgoBurn      = "burn"
	talgoSync      = "sync"
	talgoClaim     = "claim_protocol_rewards"
	talgoMove      = "move_stake"
	talgoPropose   = "propose_manager"
	talgoAccept    = "accept_manager"
	talgoNode      = "set_node_manager"
	talgoStakes    = "set_stake_manager"
	talgoCollector = "set_fee_collector"
	talgoFee       = "set_protocol_fee"
	talgoMost      = "set_max_account_balance"
	talgoOnline    = "change_online_status"
)

// talWorld is the application that issues tALGO.
type talWorld struct {
	*tinyWorld
	token  basics.AssetIndex
	stakes []basics.Address // the five accounts, the first is that of the application
}

func newTalgo(w *world) *talWorld {
	w.rekeyed = map[basics.Address]int{}
	return &talWorld{tinyWorld: &tinyWorld{world: w, uints: 16, slices: 16, pages: 1}}
}

// starts makes the asset and the accounts.
func (x *talWorld) starts(from int) tx.Transaction {
	a := x.ask(from, talgoInit)
	a.Fee.Raw = 14_000
	return a
}

// knows reads what the application has created.
func (x *talWorld) knows() {
	state := x.state()
	x.token = basics.AssetIndex(state["talgo_asset_id"].Uint)
	x.stakes = nil
	for i := range 5 {
		x.stakes = append(x.stakes, basics.Address([]byte(state["account_"+string(rune('0'+i))].Bytes)))
	}
	x.addrs = append(x.addrs, x.stakes...)
	x.must("setup.join", x.transfer(tinyAlice, x.addrs[tinyAlice], x.token, 0), x.transfer(tinyBob, x.addrs[tinyBob], x.token, 0), x.transfer(tinyCarol, x.addrs[tinyCarol], x.token, 0), x.transfer(tinyOwner, x.addrs[tinyOwner], x.token, 0))
}

func (x *talWorld) opens() {
	x.t.Helper()
	x.start("create_application")
	x.good(x.starts(tinyStranger)) // anybody can do it
	x.knows()
}

// call names the four other accounts. A claim names who gets it.
func (x *talWorld) call(from int, method string, args ...any) tx.Transaction {
	a := x.ask(from, append([]any{method}, args...)...)
	a.Fee.Raw = 2000
	if len(x.stakes) > 0 {
		a.Accounts, a.ForeignAssets = x.stakes[1:], []basics.AssetIndex{x.token}
	}
	if to, ok := x.state()["fee_collector"]; ok && method == talgoClaim {
		a.Accounts = []basics.Address{basics.Address([]byte(to.Bytes))}
	}
	return a
}

func (x *talWorld) mints(from int, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.sends(from, x.id.Address(), amount), x.call(from, talgoMint, amount)}
}

func (x *talWorld) burns(from int, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.transfer(from, x.id.Address(), x.token, amount), x.call(from, talgoBurn, amount)}
}

// registers lets a node manager register keys for an account. The first payment is
// for the fee of the registration.
func (x *talWorld) registers(from, node int, fee uint64, online bool) []tx.Transaction {
	keys := tx.Transaction{Type: protocol.KeyRegistrationTx}
	keys.Sender, keys.Fee.Raw, keys.RekeyTo = x.stakes[min(node, 4)], fee, x.id.Address()
	if online {
		keys.VotePK, keys.SelectionPK, keys.StateProofPK = crypto.OneTimeSignatureVerifier{1}, crypto.VRFVerifier{2}, merklesignature.Commitment{3}
		keys.VoteFirst, keys.VoteLast, keys.VoteKeyDilution = 1, 1_000_000, 1000
	}
	x.rekeyed[keys.Sender] = from
	call := x.call(from, talgoOnline, node)
	call.Fee.Raw = 3000
	return []tx.Transaction{x.sends(from, keys.Sender, fee), call, keys}
}

func (x *talWorld) held(who int) uint64 {
	return x.account(x.addrs[who]).Assets[x.token].Amount
}

func (x *talWorld) algo(node int) uint64 { return x.account(x.stakes[node]).MicroAlgos.Raw }

func (x *talWorld) wants(what string, got, want any) {
	x.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		x.t.Fatalf("%s: group %d: %s is %v, want %v", x.arm, len(x.records), what, got, want)
	}
}

// total reads the values of the exchange: tALGO, Algo, rate and what belongs
// to the protocol.
func (x *talWorld) total() [4]uint64 {
	state := x.state()
	return [4]uint64{state["minted_talgo"].Uint, state["algo_balance"].Uint, state["rate"].Uint, state["protocol_talgo"].Uint}
}

func TestM1Talgo(t *testing.T) {
	p := tinyPilot(t, "talgo", "talgo", talgoProgram, talgoClear)
	run := func(name string, body func(x *talWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newTalgo(w)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", talgoLife)
		run("create", talgoCreate)
		run("forms", talgoForms)
		run("roles", talgoRoles)
		run("keys", talgoKeys)
		run("limits", talgoLimits)
		run("rates", talgoRates)
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x *talWorld) { talgoRandom(x, seed) })
		}
	})
	p.done()
}

func talgoLife(x *talWorld) {
	const algo = 1_000_000
	x.opens()
	params := x.account(x.id.Address()).AssetParams[x.token]
	x.wants("asset", fmt.Sprint(params.Total, params.Decimals, params.UnitName, params.AssetName, params.URL), fmt.Sprint(uint64(10_000_000_000*algo), 6, "TALGO", "tALGO", "https://tinyman.org"))
	x.wants("start", x.total(), [4]uint64{0, 0, 1e12, 0})
	x.wants("accounts", []uint64{x.algo(0), x.algo(1), x.algo(4)}, []uint64{99_600_000, 100_000, 100_000})
	for i, a := range x.stakes[1:] {
		x.wants("owner of account "+fmt.Sprint(i+1), x.account(a).AuthAddr, x.id.Address())
	}
	x.good(x.mints(tinyAlice, 1000*algo)...)
	x.wants("minted", x.held(tinyAlice), 1000*algo)
	x.wants("total", x.total(), [4]uint64{1000 * algo, 1000 * algo, 1e12, 0})

	// An account earns 100 Algo. The protocol keeps ten.
	x.must("setup.reward", x.sends(tinyOwner, x.stakes[2], 100*algo))
	x.good(x.call(tinyStranger, talgoSync))
	x.wants("total", x.total(), [4]uint64{1_009_174_311, 1100 * algo, 1_090_000_000_000, 9_174_311})
	x.good(x.mints(tinyBob, 109*algo)...)
	x.wants("minted", x.held(tinyBob), 99_999_999)
	x.good(x.mints(tinyBob, 1)...) // too little for one unit
	x.wants("minted", x.held(tinyBob), 99_999_999)

	// The Algo comes from the account that has the most.
	x.good(x.call(tinyOwner, talgoMove, 0, 3, 1150*algo))
	x.wants("moved", x.algo(3), 1150*algo+100_000)
	had := x.account(x.addrs[tinyAlice]).MicroAlgos.Raw
	x.good(x.burns(tinyAlice, 500*algo)...)
	x.wants("burned", x.account(x.addrs[tinyAlice]).MicroAlgos.Raw-had+3000, 545*algo+1)
	x.wants("left", x.algo(3), 605*algo+99_999)

	// The collector gets the part of the protocol. The original logs what is
	// left, and that is nothing.
	r := x.good(x.call(tinyStranger, talgoClaim))
	x.wants("claimed", x.held(tinyOwner), 9_174_311)
	x.wants("log", []byte(r.Txns[0].Txn.EvalDelta.Logs[0]), append(unhex(method("claim_protocol_rewards(uint64)")), word(0)...))
	x.wants("protocol", x.total()[3], 0)

	x.good(x.call(tinyOwner, talgoNode, 3, x.addrs[tinyManager]))
	x.good(x.registers(tinyManager, 3, 2_000_000, true)...)
	x.wants("online", x.account(x.stakes[3]).Status, basics.Online)
	x.wants("owner", x.account(x.stakes[3]).AuthAddr, x.id.Address())
	x.good(x.registers(tinyManager, 3, 0, false)...)
	x.wants("online", x.account(x.stakes[3]).Status, basics.Offline)

	// Everybody leaves.
	x.good(x.call(tinyOwner, talgoSync))
	x.good(x.burns(tinyBob, x.held(tinyBob))...)
	x.bad(x.burns(tinyAlice, x.held(tinyAlice))...) // no account has that much
	x.good(x.call(tinyOwner, talgoMove, 2, 3, 100*algo))
	x.good(x.burns(tinyAlice, x.held(tinyAlice))...)
	x.good(x.burns(tinyOwner, x.held(tinyOwner))...)
	x.wants("minted", x.total()[0], 0)
	x.good(x.call(tinyStranger, talgoSync)) // nothing is minted, so nothing happens
	x.good(x.mints(tinyCarol, 5*algo)...)
}

func talgoCreate(x *talWorld) {
	x.uints, x.slices = 2, 8 // as many values as a creation stores
	x.small("create_application")
	for _, room := range [][2]uint64{{2, 16}, {3, 16}, {4, 16}, {5, 16}, {6, 16}, {7, 16}, {8, 16}, {9, 8}, {9, 9}, {9, 10}, {9, 11}, {9, 12}, {9, 13}} {
		x.uints, x.slices = room[0], room[1]
		x.runAt(0, "room", x.birth("create_application"))
		x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
		x.send(x.starts(tinyOwner))
		x.send(x.call(tinyOwner, talgoPropose, x.addrs[tinyOwner]))
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	x.uints, x.slices = 16, 16
	for _, args := range [][]any{nil, {"other"}, {talgoAccept}} {
		for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.DeleteApplicationOC} {
			a := x.birth(args...)
			a.OnCompletion = oc
			x.runAt(0, "other", a)
			if x.id != 0 {
				x.t.Fatal(x.arm, "created by", args)
			}
		}
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
		a := x.birth("create_application")
		a.OnCompletion = oc
		x.runAt(0, "action", a)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	// The method sync creates an application that nobody manages, if the call
	// names any asset.
	x.runAt(0, "sync", x.birth(talgoSync))
	other := x.asset5()
	sync := x.birth(talgoSync)
	sync.ForeignAssets = []basics.AssetIndex{other}
	x.runAt(0, "sync", sync)
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1_000_000))
	sync = x.call(tinyAlice, talgoSync)
	x.bad(sync)
	sync.ForeignAssets = []basics.AssetIndex{other}
	x.good(sync)
	// Its rewards are the balances of the callers. Somebody without any Algo
	// has less than the last one, and makes a rate of zero in a new application.
	closes := x.sends(tinyCarol, x.addrs[tinyOwner], 0)
	closes.CloseRemainderTo = x.addrs[tinyOwner]
	x.must("setup.close", closes)
	paid := x.pay(tinyOwner, 0)
	paid.Fee.Raw = 5000
	sync = x.call(tinyCarol, talgoSync)
	sync.Fee.Raw, sync.ForeignAssets = 0, []basics.AssetIndex{other}
	x.bad(sync, paid)
	mint := x.call(tinyCarol, talgoMint, 0)
	mint.Fee.Raw, mint.ForeignAssets = 0, sync.ForeignAssets
	paid.Receiver = x.id.Address()
	x.bad(paid, mint)
	paid.Amount.Raw, mint.ApplicationArgs[1] = 5, word(5)
	x.bad(paid, mint)
	paid.Amount.Raw = 0
	born := x.birth(talgoSync)
	born.Sender, born.Fee.Raw, born.ForeignAssets = x.addrs[tinyCarol], 0, []basics.AssetIndex{other}
	paid.Receiver = x.addrs[tinyOwner]
	x.runAt(0, "empty", paid, born)
	x.must("setup.fund", x.sends(tinyOwner, x.addrs[tinyCarol], 1_000_000_000))
	for range 2 {
		for _, a := range []tx.Transaction{
			x.call(tinyOwner, talgoStakes, x.addrs[tinyBob]), x.call(tinyOwner, talgoCollector, x.addrs[tinyCarol]), x.call(tinyOwner, talgoFee, 12),
			x.call(tinyOwner, talgoMost, uint64(1e13)), x.call(tinyOwner, talgoNode, 1, x.addrs[tinyAlice]), x.call(tinyOwner, talgoMove, 0, 1, 1000),
			x.call(tinyOwner, talgoOnline, 1), x.call(tinyOwner, talgoClaim), x.call(tinyOwner, talgoSync), x.call(tinyOwner, talgoAccept),
			x.call(tinyOwner, talgoPropose, x.addrs[tinyOwner]),
		} {
			x.send(a)
		}
		x.send(x.mints(tinyAlice, 1000)...)
		x.send(x.sends(tinyAlice, x.id.Address(), 0), x.call(tinyAlice, talgoBurn, 0))
		x.send(x.starts(tinyAlice))
		if x.stakes == nil {
			x.knows()
		}
	}
	x.earlier, x.id, x.stakes, x.token = append(x.earlier, x.id), 0, nil, 0
	// A creation that makes the asset at once has no money for it.
	x.runAt(0, "init", x.birth(talgoInit))
	x.runAt(0, "create", x.birth("create_application"))
	x.bad(x.ask(tinyOwner, "create_application"))
	x.bad(x.starts(tinyOwner)) // no money
	for _, amount := range []uint64{100_000, 100_000, 99_999, 1, 99_999, 1, 99_999, 1, 99_999} {
		x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), amount))
		x.bad(x.starts(tinyOwner))
	}
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1))
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.starts(tinyOwner)} })
	x.good(x.starts(tinyOwner))
	x.bad(x.starts(tinyOwner))
	x.knows()
	x.good(x.mints(tinyAlice, 1_000_000)...)
}

func talgoForms(x *talWorld) {
	x.opens()
	one := func(call func() tx.Transaction) {
		x.t.Helper()
		x.mangle(func() []tx.Transaction { return []tx.Transaction{call()} })
		x.lacks(func() []tx.Transaction { return []tx.Transaction{call()} })
	}
	one(func() tx.Transaction { return x.starts(tinyOwner) })
	mint := func() []tx.Transaction { return x.mints(tinyAlice, 7_000_000) }
	x.mangle(mint)
	x.lacks(mint)
	burn := func() []tx.Transaction { return x.burns(tinyAlice, 5000) }
	x.mangle(burn)
	x.lacks(burn)
	reward := func(call func() tx.Transaction) func() tx.Transaction {
		return func() tx.Transaction {
			x.must("setup.reward", x.sends(tinyOwner, x.stakes[1], 1_000_000))
			return call()
		}
	}
	one(reward(func() tx.Transaction { return x.call(tinyStranger, talgoSync) }))
	one(reward(func() tx.Transaction { return x.call(tinyStranger, talgoClaim) }))
	one(func() tx.Transaction { return x.call(tinyOwner, talgoMove, 1, 2, 1000) })
	one(func() tx.Transaction { return x.call(tinyOwner, talgoNode, 2, x.addrs[tinyManager]) })
	for _, method := range []string{talgoPropose, talgoStakes, talgoCollector} {
		one(func() tx.Transaction { return x.call(tinyOwner, method, x.addrs[tinyOwner]) })
	}
	one(func() tx.Transaction { return x.call(tinyOwner, talgoFee, 11) })
	one(func() tx.Transaction { return x.call(tinyOwner, talgoMost, uint64(1e14)) })
	one(func() tx.Transaction {
		x.good(x.call(tinyOwner, talgoPropose, x.addrs[tinyOwner]))
		return x.call(tinyOwner, talgoAccept)
	})
	one(func() tx.Transaction { return x.call(tinyManager, talgoOnline, 2) })
	for _, args := range [][]any{nil, {""}, {"create_application"}, {"other", 1}, {"Mint", 5}} {
		x.bad(x.ask(tinyOwner, args...))
	}
}

func talgoRoles(x *talWorld) {
	x.start("create_application")
	calls := func() {
		for from := tinyOwner; from <= tinyStranger; from++ {
			for _, a := range []tx.Transaction{
				x.call(from, talgoStakes, x.addrs[tinyBob]), x.call(from, talgoCollector, x.addrs[tinyCarol]),
				x.call(from, talgoFee, 12), x.call(from, talgoMost, uint64(1e13)), x.call(from, talgoNode, 1, x.addrs[tinyAlice]),
				x.call(from, talgoMove, 0, 1, 1000), x.call(from, talgoClaim), x.call(from, talgoSync), x.call(from, talgoAccept),
			} {
				x.send(a)
			}
		}
	}
	calls() // before there is an asset
	x.good(x.starts(tinyStranger))
	x.knows()
	x.good(x.mints(tinyAlice, 50_000_000)...)
	x.must("setup.reward", x.sends(tinyOwner, x.stakes[4], 5_000_000))
	x.good(x.call(tinyStranger, talgoSync))
	calls()
	x.bad(x.call(tinyAlice, talgoPropose, x.addrs[tinyAlice]))
	x.good(x.call(tinyOwner, talgoPropose, x.addrs[tinyManager]))
	x.bad(x.call(tinyOwner, talgoAccept))
	x.good(x.call(tinyOwner, talgoPropose, x.addrs[tinyAlice]))
	x.bad(x.call(tinyManager, talgoAccept))
	x.good(x.call(tinyAlice, talgoAccept))
	x.bad(x.call(tinyAlice, talgoAccept)) // only once
	calls()
	for _, percent := range []uint64{0, 99, 100, 101, math.MaxUint64} {
		x.send(x.call(tinyAlice, talgoFee, percent))
	}
	for _, node := range []uint64{0, 4, 5, 6, 10, 207, 208, 255, math.MaxUint64, math.MaxUint64 - 47} {
		x.send(x.call(tinyAlice, talgoNode, node, x.addrs[tinyBob]))
		x.send(x.call(tinyBob, talgoOnline, node))
		x.send(x.call(tinyBob, talgoMove, node, 1, 5))
		x.send(x.call(tinyBob, talgoMove, 0, node, 5))
	}
}

func talgoKeys(x *talWorld) {
	x.opens()
	x.good(x.mints(tinyAlice, 100_000_000)...)
	for node := range 5 {
		x.bad(x.registers(tinyManager, node, 1000, false)...) // nobody can
		x.good(x.call(tinyOwner, talgoNode, node, x.addrs[tinyAlice+node%4]))
	}
	for node := range 5 {
		who := tinyAlice + node%4
		x.good(x.registers(who, node, 1000, false)...)
		x.good(x.registers(who, node, 0, true)...)
		x.bad(x.registers(tinyStranger, node, 1000, false)...)
		x.bad(x.registers(tinyAlice+(node+1)%4, node, 1000, false)...)
		group := x.registers(who, node, 0, true)
		x.good(group[1:]...) // nothing to pay, so nothing before it
	}
	changed := func(change func(g []tx.Transaction) []tx.Transaction) {
		x.t.Helper()
		x.send(change(x.registers(tinyCarol, 2, 1500, true))...)
	}
	for at := range 3 {
		for _, change := range []func(a *tx.Transaction){
			func(a *tx.Transaction) { a.Sender = x.addrs[tinyBob] },
			func(a *tx.Transaction) { a.Fee.Raw++ },
			func(a *tx.Transaction) { a.Fee.Raw-- },
			func(a *tx.Transaction) { *a = x.pay(tinyCarol, 1500) },
			func(a *tx.Transaction) { *a = x.sends(tinyCarol, x.stakes[2], 1500) },
			func(a *tx.Transaction) { *a = x.sends(tinyCarol, x.stakes[2], 1499) },
			func(a *tx.Transaction) { *a = x.sends(tinyCarol, x.stakes[2], 1501) },
			func(a *tx.Transaction) { *a = x.sends(tinyCarol, x.stakes[1], 1500) },
			func(a *tx.Transaction) { *a = x.transfer(tinyCarol, x.stakes[2], x.token, 0) },
			func(a *tx.Transaction) { *a = x.ask(tinyCarol, talgoSync) },
			func(a *tx.Transaction) {
				*a = x.sends(tinyCarol, x.id.Address(), 0)
				a.Sender, a.RekeyTo = x.stakes[2], x.id.Address()
			},
		} {
			changed(func(g []tx.Transaction) []tx.Transaction { change(&g[at]); return g })
		}
		changed(func(g []tx.Transaction) []tx.Transaction { return without(g, at) })
	}
	for _, owner := range []basics.Address{{}, x.addrs[tinyCarol], x.stakes[1]} {
		changed(func(g []tx.Transaction) []tx.Transaction { g[2].RekeyTo = owner; return g })
	}
	changed(func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[1], g[2], g[0]} })
	changed(func(g []tx.Transaction) []tx.Transaction {
		return []tx.Transaction{g[0], g[1], x.pay(tinyCarol, 1), g[2]}
	})
	changed(func(g []tx.Transaction) []tx.Transaction {
		return []tx.Transaction{g[0], x.pay(tinyCarol, 1), g[1], g[2]}
	})
	// The keys of another account.
	changed(func(g []tx.Transaction) []tx.Transaction { g[1].ApplicationArgs[1] = word(1); return g })
	// Twice in one group, the second time for another account.
	x.good(x.call(tinyOwner, talgoNode, 1, x.addrs[tinyCarol]))
	x.good(append(x.registers(tinyCarol, 2, 1000, true), x.registers(tinyCarol, 1, 1000, true)...)...)
	for _, fee := range []uint64{0, 1000, 2000, 3000} {
		changed(func(g []tx.Transaction) []tx.Transaction { g[1].Fee.Raw = fee; return g })
		group := x.registers(tinyCarol, 2, 0, false)
		group[1].Fee.Raw = fee
		x.send(group[1:]...)
	}
}

func talgoLimits(x *talWorld) {
	x.opens()
	x.good(x.mints(tinyAlice, 10_000_000)...)
	// The first account must not have more than the limit after the payment.
	for _, more := range []uint64{0, 1, 2} {
		x.good(x.call(tinyOwner, talgoMost, x.algo(0)+1))
		x.send(x.mints(tinyAlice, more)...)
	}
	x.good(x.call(tinyOwner, talgoMost, uint64(math.MaxUint64)))
	x.good(x.mints(tinyAlice, 1_000_000_000_000)...)
	// The payment before a mint, and the transfer before a burn.
	for kind, fresh := range []func() []tx.Transaction{
		func() []tx.Transaction { return x.mints(tinyAlice, 5000) },
		func() []tx.Transaction { return x.burns(tinyAlice, 5000) },
	} {
		other := x.asset5()
		for _, change := range []func(a *tx.Transaction){
			func(a *tx.Transaction) {
				a.Amount.Raw, a.AssetAmount = min(a.Amount.Raw, 4999), min(a.AssetAmount, 4999)
			},
			func(a *tx.Transaction) {
				a.Amount.Raw, a.AssetAmount = min(a.Amount.Raw*2, 5001), min(a.AssetAmount*2, 5001)
			},
			func(a *tx.Transaction) { *a = x.sends(tinyAlice, x.stakes[1], 5000) },
			func(a *tx.Transaction) { *a = x.sends(tinyAlice, x.id.Address(), 5000) },
			func(a *tx.Transaction) { *a = x.transfer(tinyAlice, x.id.Address(), x.token, 5000) },
			func(a *tx.Transaction) { *a = x.transfer(tinyAlice, x.addrs[tinyBob], x.token, 5000) },
			func(a *tx.Transaction) { *a = x.transfer(tinyAlice, x.addrs[tinyBob], other, 5000) },
			func(a *tx.Transaction) { *a = x.ask(tinyAlice, talgoSync) },
			func(a *tx.Transaction) { a.Sender = x.addrs[tinyOwner] },
		} {
			group := fresh()
			change(&group[0])
			x.send(group...)
		}
		x.bad(fresh()[1])
		group := fresh()
		x.bad(group[1], group[0])
		x.send(append(fresh(), fresh()[1:]...)...) // the second one has a call before it
		x.send(append(fresh(), fresh()...)...)
		for _, amount := range []uint64{0, 1, uint64(kind), math.MaxUint64} {
			group := fresh()
			group[1].ApplicationArgs[1] = word(amount)
			group[0].Amount.Raw, group[0].AssetAmount = min(group[0].Amount.Raw, amount), min(group[0].AssetAmount, amount)
			x.send(group...)
		}
	}
	x.bad(x.transfer(tinyAlice, x.id.Address(), x.asset5(), 0), x.call(tinyAlice, talgoBurn, 0))
	// Somebody without the asset cannot mint.
	x.bad(x.mints(tinyStranger, 5000)...)
	// More than any single account has.
	for node := range 4 {
		x.good(x.call(tinyOwner, talgoMove, 0, node+1, 240_000_000_000))
	}
	x.bad(x.burns(tinyAlice, 900_000_000_000)...)
	for node := range 5 { // each one is the richest once
		x.good(x.call(tinyOwner, talgoMove, 0, node%5, 1_000_000))
		x.good(x.burns(tinyAlice, 1_000_000)...)
		x.must("setup.reward", x.sends(tinyOwner, x.stakes[node], 400_000_000_000))
		x.good(x.burns(tinyAlice, 2_000_000)...)
	}
	// Each account has more than the one before, which is the longest way.
	for node := range 5 {
		x.must("setup.reward", x.sends(tinyOwner, x.stakes[node], x.algo(0)+uint64(node)*10_000_000_000_000-x.algo(node)+30_000_000_000_000))
	}
	x.good(x.burns(tinyAlice, 1_000_000)...)
	x.good(x.call(tinyOwner, talgoMost, uint64(math.MaxUint64)))
	x.good(x.mints(tinyAlice, 1_000_000)...)
	// Moves of too much, of all, to itself and of nothing.
	for _, amount := range []uint64{0, x.algo(1) - 100_000, 1, math.MaxUint64} {
		for _, pair := range [][2]int{{1, 2}, {1, 1}, {2, 0}} {
			x.send(x.call(tinyOwner, talgoMove, pair[0], pair[1], amount))
		}
	}
	// The collector cannot receive.
	x.must("setup.reward", x.sends(tinyOwner, x.stakes[1], 1_000_000))
	x.good(x.call(tinyOwner, talgoSync))
	x.good(x.call(tinyOwner, talgoCollector, x.addrs[tinyStranger]))
	x.bad(x.call(tinyBob, talgoClaim))
	x.good(x.call(tinyOwner, talgoCollector, x.addrs[tinyCarol]))
	x.good(x.call(tinyBob, talgoClaim))
	// tALGO that somebody gives away counts as burned.
	before := x.total()
	x.must("setup.gift", x.transfer(tinyAlice, x.id.Address(), x.token, 5_000_000))
	x.good(x.call(tinyBob, talgoSync))
	x.wants("minted", x.total()[0], before[0]-5_000_000)
}

// asset5 is an asset that is not tALGO.
func (x *talWorld) asset5() basics.AssetIndex {
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw = x.addrs[tinyAlice], 1000
	issue.AssetParams = basics.AssetParams{Total: 1 << 40}
	id := x.must("setup.asset", issue).Txns[0].Txn.ApplyData.ConfigAsset
	x.must("setup.join", x.transfer(tinyBob, x.addrs[tinyBob], id, 0))
	return id
}

// talgoRates makes one unit worth very much and almost nothing.
func talgoRates(x *talWorld) {
	x.opens()
	x.good(x.call(tinyOwner, talgoMost, uint64(math.MaxUint64)))
	x.good(x.mints(tinyAlice, 1)...)
	for _, percent := range []uint64{100, 0, 1, 99, 100} { // of one unit's rewards
		x.good(x.call(tinyOwner, talgoFee, percent))
		for _, reward := range []uint64{1, 100, 101, 10_000_000} {
			x.must("setup.reward", x.sends(tinyOwner, x.stakes[1], reward))
			x.send(x.call(tinyStranger, talgoSync))
			x.send(x.mints(tinyBob, 1_000_000)...)
			x.send(x.burns(tinyBob, x.held(tinyBob)/2)...)
		}
	}
}

func talgoRandom(x *talWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 211))
	x.opens()
	for node := range 5 {
		x.good(x.call(tinyOwner, talgoNode, node, x.addrs[tinyManager]))
	}
	passed := map[string]int{}
	send := func(name string, group ...tx.Transaction) simulation.TxnGroupResult {
		r := x.send(group...)
		if r.FailureMessage == "" {
			passed[name]++
		}
		return r
	}
	for range 250 {
		who := tinyAlice + rng.IntN(3)
		switch rng.IntN(12) {
		case 0, 1, 2:
			send(talgoMint, x.mints(who, rng.Uint64N(1<<(10+rng.IntN(32))))...)
		case 3, 4, 5:
			send(talgoBurn, x.burns(who, rng.Uint64N(x.held(who)*10/9+1))...)
		case 6, 7:
			x.must("setup.reward", x.sends(tinyOwner, x.stakes[rng.IntN(5)], rng.Uint64N(1<<(10+rng.IntN(28)))))
		case 8:
			send(talgoSync, x.call(who, talgoSync))
		case 9:
			from, to := rng.IntN(5), rng.IntN(5)
			send(talgoMove, x.call(tinyOwner, talgoMove, from, to, rng.Uint64N(x.algo(from)*5/4)))
		case 10:
			send(talgoClaim, x.call(who, talgoClaim))
		case 11:
			send(talgoOnline, x.registers(tinyManager, rng.IntN(5), []uint64{0, 1000, 2_000_000}[rng.IntN(3)], rng.IntN(2) == 0)...)
			send(talgoFee, x.call(tinyOwner, talgoFee, rng.Uint64N(101)))
		}
	}
	for _, method := range []string{talgoMint, talgoBurn, talgoSync, talgoMove, talgoClaim, talgoOnline} {
		if passed[method] == 0 {
			x.t.Error("never passed:", method)
		}
	}
}
