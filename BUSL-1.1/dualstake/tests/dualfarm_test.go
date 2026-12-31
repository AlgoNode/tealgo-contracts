//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/ledgercore"
	"github.com/algorand/go-algorand/protocol"
)

const (
	farmDigest = "492db80e262c3af9bbf99bb73fbc45228b4bd2f876c4b338498d7723a3d01dc4"
	farmClear  = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7"

	farmRates     = "project_apr(application,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	farmCost      = "get_algo_cost(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64)"
	farmCostMost  = "get_algo_cost_and_max_duration(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	farmCreate    = "create_farm(application,asset,uint64,uint64)void"
	farmExtend    = "extend_duration_blocks(application,uint64)void"
	farmRaise     = "extend_amount_per_block(application,uint64)void"
	farmPayout    = "payout(application,uint64,bool)void"
	farmNoop      = "noop()void"
	farmWithdraw  = "withdraw_fees(uint64)void"
	farmLeave     = "optout(asset)void"
	farmDays      = "update_max_duration_days(uint64)void"
	farmBlocks    = "update_min_duration_blocks(uint64)void"
	farmState     = "get_state(application)(uint64,uint64,uint64,uint64)"
	farmStates    = "log_states(uint64[])void"
	farmAll       = "get_state_and_apr(uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	farmAlls      = "log_states_and_aprs(uint64[])void"
	farmProposers = "log_block_proposers(uint64,uint64)void"
)

const (
	farmManager  = 0
	farmUser     = 1
	farmReporter = 2
	farmStranger = 4
	farmPool     = 6
	farmSaver    = 8                     // the only account that is online
	farmIssuer   = 9                     // of both assets
	farmOnline   = 1_000_000 * 1_000_000 // microalgos online
	farmStake    = 100_000 * 1_000_000   // of the dualSTAKE application, a tenth
	farmSpent    = 103_000               // microalgos a block takes from the fuel
	farmPrice    = 200_000               // microalgos a block costs
	farmRoom     = 400_000               // for assets and boxes of the farm
)

// farmStand has the state that a test gives it. It is the dualSTAKE application
// and also Tinyman, with the state of the pool in the account of the caller.
const farmStand = `txn ApplicationID
bz done
txn NumAppArgs
bz done
txna ApplicationArgs 0
pushbytess "bytes" "number" "none" "join" "local" "localbytes" "localnone" 0x93239802
uncover 8
match bytes number none join local localbytes localnone swap
err
swap:
byte "swaps"
dup
app_global_get
int 1
+
app_global_put
b done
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
none:
txna ApplicationArgs 1
app_global_del
b done
local:
txn Sender
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_local_put
b done
localbytes:
txn Sender
txna ApplicationArgs 1
txna ApplicationArgs 2
app_local_put
b done
localnone:
txn Sender
txna ApplicationArgs 1
app_local_del
b done
join:
itxn_begin
int axfer
itxn_field TypeEnum
txna Assets 0
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
int 0
itxn_field Fee
itxn_submit
done:
int 1`

// farmStart lets one account have all the online stake, or nobody.
func farmStart(amount uint64) genesisChange {
	return func(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
		calm(g, b)
		b.TxnCounter = 5000 // no ID is also a place in a list
		for a, data := range g.Balances {
			if data.Status == basics.Online {
				data.Status = basics.Offline
				g.Balances[a] = data
			}
		}
		if amount == 0 {
			return
		}
		a := g.Balances[genesisAccount(farmSaver)]
		a.Status, a.MicroAlgos.Raw = basics.Online, amount
		a.VoteID[0], a.SelectionID[0], a.StateProofID[0], a.VoteLastValid = 1, 1, 1, 1_000_000
		g.Balances[genesisAccount(farmSaver)] = a
	}
}

type farmers struct {
	*folks
	stakes [2]basics.AppIndex // dualSTAKE applications
	pool   basics.AppIndex    // Tinyman
	reward basics.AssetIndex
	other  basics.AssetIndex
	online uint64
	// The reserves of the pool, of the asset first.
	reserves [2]uint64
	flipped  bool // the asset has the greater ID, as asset 1 of a pool with algo
}

func newFarmers(w *world, online uint64) *farmers {
	x := &farmers{folks: &folks{world: w}, online: online, flipped: true}
	w.id = 1 // the first application created is not the farm
	x.pool = x.stand(0)
	for i := range x.stakes {
		x.stakes[i] = x.stand(farmStake)
	}
	for _, id := range []*basics.AssetIndex{&x.reward, &x.other} {
		a := tx.Transaction{Type: protocol.AssetConfigTx}
		who := w.addrs[farmIssuer]
		a.Sender, a.Fee.Raw = who, 1000
		a.AssetParams = basics.AssetParams{Total: math.MaxUint64, Decimals: 6, Manager: who, Freeze: who, Clawback: who}
		*id = x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
		for _, i := range []int{farmManager, farmUser, farmReporter} {
			x.must("setup.join", x.transfer(i, w.addrs[i], *id, 0), x.transfer(farmIssuer, w.addrs[i], *id, 1<<60))
		}
	}
	for _, id := range x.stakes {
		x.set(id, "asa_id", uint64(x.reward))
		x.set(id, "tm2_app_id", uint64(x.pool))
		x.set(id, "lp_id", w.addrs[farmPool][:])
		x.set(id, "staked", uint64(90_000*1_000_000))
		x.set(id, "swaps", uint64(0))
		a := x.to(id, "join")
		a.ForeignAssets = []basics.AssetIndex{x.reward}
		x.must("setup.join", a)
	}
	a := x.app(farmPool, "")
	a.ApplicationID, a.OnCompletion = x.pool, tx.OptInOC
	x.must("setup.optin", a)
	x.pools(uint64(x.reward), 500_000_000_000, 40_000_000_000)
	w.id = 0
	for range 4 {
		x.after = append(x.after, x.to(x.pool, ""))
	}
	for _, id := range x.stakes {
		x.boxes = append(x.boxes, string(word(uint64(id))))
	}
	return x
}

func (x *farmers) stand(algo uint64) basics.AppIndex {
	x.t.Helper()
	a := x.app(farmIssuer, "")
	a.ApplicationID = 0
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, farmStand), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 5, NumByteSlice: 5}
	a.LocalStateSchema = basics.StateSchema{NumUint: 3, NumByteSlice: 3}
	id := x.must("setup.stand", a).Txns[0].Txn.ApplyData.ApplicationID
	if algo > 0 {
		pay := x.pay(farmIssuer, algo)
		pay.Receiver = id.Address()
		x.must("setup.fund", pay)
		x.addrs = append(x.addrs, id.Address())
	}
	return id
}

func (x *farmers) to(id basics.AppIndex, name string, args ...[]byte) tx.Transaction {
	a := x.app(farmPool, hexOf(name), args...)
	a.ApplicationID, a.Fee.Raw = id, 2000
	return a
}

func (x *farmers) set(id basics.AppIndex, key string, value any) {
	x.t.Helper()
	switch v := value.(type) {
	case nil:
		x.must("setup.none", x.to(id, "none", []byte(key)))
	case []byte:
		x.must("setup.bytes", x.to(id, "bytes", []byte(key), v))
	case uint64:
		x.must("setup.number", x.to(id, "number", []byte(key), word(v)))
	}
}

// pools sets the state of the pool. The asset with the greater ID is the first.
func (x *farmers) pools(first, one, two uint64) {
	x.t.Helper()
	x.must("setup.pool", x.to(x.pool, "local", []byte("asset_1_id"), word(first)),
		x.to(x.pool, "local", []byte("asset_1_reserves"), word(one)), x.to(x.pool, "local", []byte("asset_2_reserves"), word(two)))
	x.flipped = first != 0
	x.reserves = [2]uint64{one, two}
}

func (x *farmers) born() tx.Transaction {
	a := x.create(40, 24, 0, 0, "")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 40, NumByteSlice: 24}
	a.ExtraProgramPages = 1
	return a
}

// ready creates the farm contract with the least it needs.
func (x *farmers) ready() {
	x.t.Helper()
	x.runAt(0, "create", x.born())
	x.good(x.pay(farmManager, farmRoom))
}

func (x *farmers) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 3000
	a.ForeignApps = []basics.AppIndex{x.stakes[0], x.stakes[1], x.pool}
	a.Accounts = []basics.Address{x.addrs[farmPool]}
	a.ForeignAssets = []basics.AssetIndex{x.reward, x.other}
	a.Boxes = []tx.BoxRef{{Name: word(uint64(x.stakes[0]))}, {Name: word(uint64(x.stakes[1]))}}
	return a
}

// creates starts a farm for an application, by its place, with its payments.
func (x *farmers) creates(place byte, amount, blocks uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(farmUser, farmPrice*blocks), x.call(farmUser, farmCreate, []byte{place}, []byte{0}, word(amount), word(blocks)),
		x.transfer(farmUser, x.id.Address(), x.reward, amount*blocks)}
}

func (x *farmers) extends(place byte, blocks uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(farmUser, farmPrice*blocks), x.call(farmUser, farmExtend, []byte{place}, word(blocks)),
		x.transfer(farmUser, x.id.Address(), x.reward, x.farm(place)[1]*blocks)}
}

func (x *farmers) raises(place byte, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.call(farmUser, farmRaise, []byte{place}, word(amount)), x.transfer(farmUser, x.id.Address(), x.reward, amount*x.farm(place)[2])}
}

func (x *farmers) pays(place byte, round uint64, swap bool) tx.Transaction {
	return x.call(farmReporter, farmPayout, []byte{place}, word(round), flag(swap))
}

// farm is the box of an application, or zeros.
func (x *farmers) farm(place byte) (f [4]uint64) {
	if b := x.box(string(word(uint64(x.stakes[place-1])))); b != nil {
		for i := range f {
			f[i] = binary.BigEndian.Uint64(b[8*i:])
		}
	}
	return
}

// proposes adds a block of an application and returns its round.
func (x *farmers) proposes(who basics.Address) uint64 {
	x.t.Helper()
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.BlockHeader.Proposer = who; b.TimeStamp += 3 })
	return uint64(x.l.Latest())
}

func (x *farmers) latest() uint64 { return uint64(x.l.Latest()) }

func (x *farmers) header(round uint64) bookkeeping.BlockHeader {
	h, e := x.l.BlockHdr(basics.Round(round))
	check(x.t, e)
	return h
}

// sample is what the next group sees of the last rounds.
func (x *farmers) sample() (seconds, rounds uint64) {
	last, life := x.latest(), uint64(100)
	if x.rounds != 0 {
		life = uint64(x.rounds)
	}
	first := uint64(1)
	if valid := last + 1 + life; valid > 1001 {
		first = valid - 1001
	}
	return uint64(x.header(last).TimeStamp - x.header(first).TimeStamp), last - first
}

func bigs(ns ...uint64) *big.Int {
	all := big.NewInt(1)
	for _, n := range ns {
		all.Mul(all, new(big.Int).SetUint64(n))
	}
	return all
}

func per(a *big.Int, by uint64) uint64 {
	n := new(big.Int).Div(a, new(big.Int).SetUint64(by))
	if !n.IsUint64() {
		panic("model")
	}
	return n.Uint64()
}

// longest is the model of the greatest duration.
func (x *farmers) longest(place byte) uint64 {
	seconds, rounds := x.sample()
	balance := x.account(x.stakes[place-1].Address()).MicroAlgos.Raw
	return max(30, per(bigs(balance, 45*86400*rounds/seconds), x.online))
}

func (x *farmers) price(amount uint64) uint64 {
	if amount == 0 {
		return 0
	}
	in, out := x.reserves[0], x.reserves[1]
	if !x.flipped {
		in, out = out, in
	}
	return out - per(bigs(in, out), in+amount-30*amount/10_000) - 1
}

// everything is the model of the yearly rates.
func (x *farmers) everything(place byte, staked, example uint64) []byte {
	seconds, rounds := x.sample()
	balance := x.account(x.stakes[place-1].Address()).MicroAlgos.Raw
	blocks := per(bigs(balance, 365*86400*rounds/seconds), x.online)
	bonus, amount := x.header(x.latest()).Bonus.Raw, x.farm(place)[1]
	rate := func(each uint64) uint64 { return per(bigs(10_000, each, blocks), staked) }
	return words(balance, staked, bonus, 0, amount, x.price(amount), example, x.price(example), 10_000*seconds/rounds, x.online, blocks,
		rate(bonus), rate(x.price(amount)), rate(x.price(example)))
}

// ends pays out all blocks of a farm.
func (x *farmers) ends(place byte) {
	x.t.Helper()
	who := x.stakes[place-1].Address()
	x.proposes(who)
	for x.farm(place)[2] > 0 {
		x.good(x.pays(place, x.proposes(who), false))
	}
}

// variants sends a group with its call at a place in every malformed way.
func (x *farmers) variants(group []tx.Transaction, at int) {
	x.t.Helper()
	send := func(change func(a *tx.Transaction)) {
		g := slices.Clone(group)
		change(&g[at])
		had := x.farm(2)[2] > 0
		if x.step(g...) && !had {
			x.ends(2) // so that the next one can start it
		}
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
		send(func(a *tx.Transaction) {
			a.OnCompletion = oc
			if oc == tx.UpdateApplicationOC {
				a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
			}
		})
	}
	args := group[at].ApplicationArgs
	for i := range args {
		for _, change := range [][][]byte{args[:i], slices.Replace(slices.Clone(args), i, i+1, nil), slices.Replace(slices.Clone(args), i, i+1, args[i][:len(args[i])-1]),
			slices.Replace(slices.Clone(args), i, i+1, append(slices.Clone(args[i]), 0)), slices.Replace(slices.Clone(args), i, i+1, bytes.Repeat([]byte{1}, 9))} {
			send(func(a *tx.Transaction) { a.ApplicationArgs = change })
		}
	}
	for _, refs := range []func(a *tx.Transaction){func(a *tx.Transaction) { a.ForeignApps = nil }, func(a *tx.Transaction) { a.ForeignAssets = nil },
		func(a *tx.Transaction) { a.Accounts = nil }, func(a *tx.Transaction) { a.Boxes = nil }} {
		send(refs)
	}
	send(func(a *tx.Transaction) { a.ApplicationArgs = append(slices.Clone(args), []byte{1}) })
	x.step(group...)
}

// calls has each method that needs no other transaction.
func (x *farmers) calls(from int) []tx.Transaction {
	ids := slices.Concat(short(3), word(uint64(x.stakes[0])), word(uint64(x.stakes[1])), word(uint64(x.stakes[0])))
	return []tx.Transaction{
		x.call(from, farmRates, []byte{1}, word(5)), x.call(from, farmCost, []byte{1}, []byte{0}, word(7)), x.call(from, farmCostMost, []byte{1}, []byte{0}, word(7)),
		x.call(from, farmNoop), x.call(from, farmWithdraw, word(1)), x.call(from, farmLeave, []byte{0}), x.call(from, farmDays, word(9)), x.call(from, farmBlocks, word(9)),
		x.call(from, farmState, []byte{1}), x.call(from, farmStates, ids), x.call(from, farmAll, word(uint64(x.stakes[0]))), x.call(from, farmAlls, ids),
		x.call(from, farmProposers, word(x.latest()-1), word(x.latest())),
	}
}

func TestM1DualstakeFarm(t *testing.T) {
	p := newPilotIn(t, "BUSL-1.1/dualstake/farm.csv", "farm", "farm", pair{audit(t, farmDigest), audit(t, farmClear)})
	run := func(name string, body func(x *farmers)) {
		p.run(name, func(w *world) { body(newFarmers(w, farmOnline)) }, farmStart(farmOnline))
	}

	p.parallel(func() {
		run("life", func(x *farmers) {
			x.runAt(0, "create", x.born())
			state := map[string]basics.TealValue{"manager": s(string(x.addrs[farmManager][:])), "txn_fuel": u(0), "global_remaining_blocks": u(0), "max_duration_days": u(45),
				"min_duration_blocks": u(30), "ix_pb": u(100), "plat_fee_pb": u(97), "txn_fee_pb": u(3)}
			x.holds(state)
			x.good(x.pay(farmManager, 100_000))
			stake := x.stakes[0].Address()
			x.says(x.good(x.call(farmStranger, farmCost, []byte{1}, []byte{0}, word(100))), append([]byte(ok4), words(20_000_000, 100_000, 18_500, 9_700_000, 10_000_000, 300_000)...))
			most := x.longest(1)
			x.says(x.good(x.call(farmStranger, farmCostMost, []byte{1}, []byte{0}, word(100))), append([]byte(ok4), words(20_000_000, 100_000, 18_500, 9_700_000, 10_000_000, 300_000, most)...))
			x.good(x.creates(1, 2_000_000, 100)...)
			round := x.latest()
			state["txn_fuel"], state["global_remaining_blocks"] = u(100*farmSpent), u(100)
			x.holds(state)
			if x.farm(1) != [4]uint64{uint64(x.reward), 2_000_000, 100, round + 1} {
				x.t.Fatal("farm", x.farm(1), round)
			}
			x.says(x.good(x.call(farmStranger, farmState, []byte{1})), append([]byte(ok4), words(uint64(x.reward), 2_000_000, 100, round+1)...))
			x.says(x.good(x.call(farmStranger, farmCost, []byte{1}, []byte{0}, word(1))), append([]byte(ok4), words(200_000, 0, 0, 97_000, 100_000, 3_000)...))
			x.bad(x.creates(1, 2_000_000, 100)...)

			// The rates, against a model.
			want := x.everything(1, 90_000_000_000, 5_000_000)
			x.says(x.good(x.call(farmStranger, farmRates, []byte{1}, word(5_000_000))), append([]byte(ok4), want...))
			want = x.everything(2, 90_000_000_000, 0)
			x.says(x.good(x.call(farmStranger, farmRates, []byte{2}, word(0))), append([]byte(ok4), want...))
			first := words(uint64(x.reward), 2_000_000, 100, round+1)
			want = append(x.everything(1, 90_000_000_000, 9_000_000), first...)
			x.says(x.good(x.call(farmStranger, farmAll, word(uint64(x.stakes[0])))), append([]byte(ok4), want...))
			ids := slices.Concat(short(2), word(uint64(x.stakes[1])), word(uint64(x.stakes[0])))
			x.says(x.good(x.call(farmStranger, farmStates, ids)), nil, first)
			want = append(x.everything(1, 90_000_000_000, 9_000_000), first...)
			none := append(x.everything(2, 90_000_000_000, 9_000_000), make([]byte, 32)...)
			x.says(x.good(x.call(farmStranger, farmAlls, ids)), none, want)

			// Two blocks, one with a swap.
			at := x.proposes(stake)
			next := x.proposes(stake)
			before := x.account(x.addrs[farmReporter]).MicroAlgos.Raw
			r := x.good(x.pays(1, at, false))
			inner := r.Txns[0].Txn.EvalDelta.InnerTxns
			if len(inner) != 2 || inner[0].Txn.AssetAmount != 2_000_000 || inner[0].Txn.AssetReceiver != stake || inner[0].Txn.XferAsset != x.reward ||
				inner[1].Txn.Amount.Raw != 100_000 || inner[1].Txn.Receiver != x.addrs[farmReporter] || inner[0].Txn.Fee.Raw != 1000 || inner[1].Txn.Fee.Raw != 1000 {
				x.t.Fatalf("%s: %+v", x.arm, inner)
			}
			if got := x.account(x.addrs[farmReporter]).MicroAlgos.Raw; got != before+97_000 {
				x.t.Fatal("reporter", got-before)
			}
			state["txn_fuel"], state["global_remaining_blocks"] = u(99*farmSpent), u(99)
			x.holds(state)
			x.bad(x.pays(1, at, false))
			r = x.good(x.pays(1, next, true))
			inner = r.Txns[0].Txn.EvalDelta.InnerTxns
			if len(inner) != 3 || inner[0].Txn.ApplicationID != x.stakes[0] || len(inner[0].Txn.ApplicationArgs) != 1 || inner[0].Txn.Fee.Raw != 1000 {
				x.t.Fatalf("%s: %+v", x.arm, inner)
			}
			if n := x.account(x.addrs[farmIssuer]).AppParams[x.stakes[0]].GlobalState["swaps"].Uint; n != 1 {
				x.t.Fatal("swaps", n)
			}
			x.bad(x.pays(1, x.latest(), false)) // nobody of ours made that one

			// More blocks, more for each.
			x.good(x.extends(1, 12)...)
			x.good(x.raises(1, 500_000)...)
			if x.farm(1) != [4]uint64{uint64(x.reward), 2_500_000, 110, next} {
				x.t.Fatal("farm", x.farm(1))
			}
			state["txn_fuel"], state["global_remaining_blocks"] = u(110*farmSpent), u(110)
			x.holds(state)

			// A second farm of three blocks to its end.
			x.good(x.creates(2, 7, 3)...)
			x.proposes(stake) // the first block that counts is the second one after it
			for i := range 3 {
				x.good(x.pays(2, x.proposes(x.stakes[1].Address()), i == 1))
			}
			if x.box(string(word(uint64(x.stakes[1])))) != nil {
				x.t.Fatal("the farm is still there")
			}
			x.bad(x.pays(2, x.proposes(x.stakes[1].Address()), false))
			x.holds(state)

			// The manager takes what is free, up to the last microalgo.
			held := x.account(x.id.Address())
			free := held.MicroAlgos.Raw - leastOf(x.world, x.id.Address()) - 110*farmSpent
			x.bad(x.call(farmManager, farmWithdraw, word(free+1)))
			x.bad(x.call(farmUser, farmWithdraw, word(1)))
			x.good(x.call(farmManager, farmWithdraw, word(free)))
			x.bad(x.call(farmManager, farmWithdraw, word(1)))
			x.bad(x.call(farmManager, farmLeave, []byte{0})) // still has tokens
			x.bad(x.call(farmManager, farmLeave, []byte{1})) // never joined

			from := x.proposes(stake)
			x.proposes(x.addrs[3])
			x.says(x.good(x.call(farmStranger, farmProposers, word(from), word(from+1))), stake[:], x.addrs[3][:])
			x.says(x.good(x.call(farmStranger, farmNoop)))
			x.good(x.call(farmManager, farmDays, word(3)))
			x.good(x.call(farmManager, farmBlocks, word(4)))
			state["max_duration_days"], state["min_duration_blocks"] = u(3), u(4)
			x.holds(state)
			update := x.app(farmManager, "")
			update.OnCompletion, update.ApprovalProgram, update.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
			x.good(update)
			x.holds(state)
			remove := x.app(farmManager, "")
			remove.OnCompletion = tx.DeleteApplicationOC
			update.Sender, remove.Sender = x.addrs[farmUser], x.addrs[farmUser]
			x.bad(update)
			x.bad(remove)
			remove.Sender = x.addrs[farmManager]
			x.good(remove)
		})
		farmScenarios(p, run)
	})
	p.done(699) // behind a return
}

func farmScenarios(p *pilot, run func(name string, body func(x *farmers))) {
	run("forms", func(x *farmers) {
		creates := func(a tx.Transaction) {
			if x.id != 0 {
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
		}
		for n := range uint64(9) {
			for _, b := range []uint64{0, 1} {
				a := x.born()
				a.GlobalStateSchema = basics.StateSchema{NumUint: n, NumByteSlice: b}
				creates(a)
			}
		}
		for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
			a := x.born()
			a.OnCompletion = oc
			creates(a)
		}
		creates(x.born())
		x.good(x.pay(farmManager, 2_000_000))
		for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC} {
			a := x.app(farmManager, "")
			a.OnCompletion = oc
			x.step(a)
		}
		x.step(x.app(farmManager, "deadbeef"))
		x.step(x.app(farmManager, ""), x.app(farmManager, "93239802"))
		x.variants(x.creates(1, 1000, 10), 1)
		x.variants(x.creates(2, 1000, 10), 1)
		x.variants(x.extends(1, 5), 1)
		x.variants(x.raises(1, 5), 0)
		for _, from := range []int{farmManager, farmStranger} {
			for _, a := range x.calls(from) {
				x.tries(x.born(), a)
				x.variants([]tx.Transaction{a}, 0)
			}
		}
		x.proposes(x.stakes[0].Address())
		for range 3 {
			at := x.proposes(x.stakes[0].Address())
			x.variants([]tx.Transaction{x.pays(1, at, false)}, 0)
		}
		for _, swap := range [][]byte{{}, {0}, {1}, {0x80}, {0xff}, {0, 0}} {
			a := x.pays(1, x.proposes(x.stakes[0].Address()), false)
			a.ApplicationArgs[3] = swap
			x.step(a)
		}
	})

	// The payment before the call and the deposit behind it.
	run("payments", func(x *farmers) {
		x.ready()
		type group = []tx.Transaction
		elsewhere := x.addrs[farmStranger]
		both := []func(g group, at int) group{
			func(g group, at int) group { return g },
			func(g group, at int) group { return g[at:] },
			func(g group, at int) group { return g[:at+1] },
			func(g group, at int) group { g[at+1].AssetReceiver = x.addrs[farmUser]; return g },
			func(g group, at int) group {
				g[at+1].XferAsset = x.other
				g[at+1].AssetReceiver = x.addrs[farmUser]
				return g
			},
			func(g group, at int) group { g[at+1].AssetAmount--; return g },
			func(g group, at int) group { g[at+1].AssetAmount++; return g },
			func(g group, at int) group { g[at+1].AssetAmount = 0; return g },
			func(g group, at int) group { g[at+1] = x.pay(farmUser, 5); return g },
			func(g group, at int) group { return slices.Insert(g, at+1, x.pay(farmUser, 5)) },
			func(g group, at int) group { g[at].Fee.Raw = 1000; return g },
		}
		paid := []func(g group, at int) group{
			func(g group, at int) group { g[0].Receiver = elsewhere; return g },
			func(g group, at int) group { g[0].Amount.Raw--; return g },
			func(g group, at int) group { g[0].Amount.Raw++; return g },
			func(g group, at int) group { g[0].Amount.Raw = 0; return g },
			func(g group, at int) group { g[0] = g[2]; return g },
			func(g group, at int) group { return slices.Insert(g, 1, x.pay(farmUser, 5)) },
			func(g group, at int) group { return slices.Insert(g, 0, x.pay(farmUser, 5)) },
			func(g group, at int) group { return group{g[2], g[1], g[0]} },
		}
		x.bad(x.creates(2, 1<<62, 4)...)
		x.bad(x.extends(2, 1)...)
		x.bad(x.raises(2, 1)...)
		for _, change := range slices.Concat(both, paid) {
			if x.step(change(x.creates(2, 50, 4), 1)...) {
				x.ends(2)
			}
			if x.box(string(word(uint64(x.stakes[0])))) == nil {
				x.good(x.creates(1, 50, 4)...)
			}
			x.step(change(x.extends(1, 2), 1)...)
		}
		for _, change := range both {
			x.step(change(x.raises(1, 3), 0)...)
		}
		// Another asset, and one of the application's own.
		g := x.creates(2, 50, 4)
		g[1].ApplicationArgs[2], g[2].XferAsset = []byte{1}, x.other
		x.step(g...)
	})

	run("durations", func(x *farmers) {
		x.ready()
		x.must("setup.rich", x.pay(farmIssuer, 5_000_000_000))
		x.bad(x.creates(1, 3, x.longest(1)+1)...)
		x.good(x.creates(1, 3, x.longest(1))...)
		x.good(x.pays(1, func() uint64 { x.proposes(x.stakes[0].Address()); return x.proposes(x.stakes[0].Address()) }(), false))
		for range 3 {
			more := x.longest(1) - min(x.longest(1), x.farm(1)[2])
			x.bad(x.extends(1, more+1)...)
			if more := x.longest(1) - min(x.longest(1), x.farm(1)[2]); more > 0 {
				x.good(x.extends(1, more)...)
			}
			x.until(x.now() + 100)
		}
		// Little stake, so 30 blocks are the limit.
		x.until(x.now() + 50_000_000)
		for _, blocks := range []uint64{31, 30} {
			x.step(x.creates(2, 3, blocks)...)
		}
		x.step(x.extends(2, 1)...)
		// No time between the blocks, or time that goes back.
		first := uint64(x.header(1).TimeStamp)
		for _, now := range []uint64{first, first - 1, first + 1, first + 2} {
			x.until(now)
			x.step(x.call(farmStranger, farmCostMost, []byte{1}, []byte{0}, word(1)))
			x.until(now)
			x.step(x.call(farmStranger, farmRates, []byte{1}, word(1)))
			x.until(now)
			x.step(x.extends(1, 1)...)
		}
	})

	// The rounds of the sample. The last one with a short life is at 1001.
	run("window", func(x *farmers) {
		x.ready()
		x.good(x.creates(1, 3, 20)...)
		x.light = true
		for x.latest() < 520 {
			x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp += int64(b.Round()) % 5 })
		}
		x.light = false
		for _, life := range []basics.Round{1, 100, 470, 479, 480, 481, 482, 490, 499, 500, 501, 502, 700, 999, 1000} {
			x.rounds = life
			ok := x.latest()+1+uint64(life) <= 1001 || life <= 500
			for _, a := range []tx.Transaction{x.call(farmStranger, farmCostMost, []byte{1}, []byte{0}, word(1)), x.call(farmStranger, farmRates, []byte{1}, word(1))} {
				ok = x.latest()+1+uint64(life) <= 1001 || life <= 500
				var want []byte
				if ok && len(a.ApplicationArgs) == 3 {
					want = x.everything(1, 90_000_000_000, 1)
				}
				if r := x.run(fmt.Sprintf("%04d", len(x.records)), append([]tx.Transaction{a}, x.after...)...); (r.FailureMessage == "") != ok {
					x.t.Fatalf("%s: a life of %d at round %d: %q", x.arm, life, x.latest(), r.FailureMessage)
				} else if want != nil && ok {
					x.says(r, append([]byte(ok4), want...))
				}
			}
			x.step(x.extends(1, 1)...)
			x.step(x.pays(1, 5, false))
			x.step(x.call(farmStranger, farmProposers, word(x.latest()+uint64(life)-1001), word(x.latest()+uint64(life)-1000)))
		}
	})

	farmLedgers(p, run)
	farmStored(run)
	farmRandom(run)
}

func farmLedgers(p *pilot, run func(name string, body func(x *farmers))) {
	// Nobody is online.
	p.run("offline", func(w *world) {
		x := newFarmers(w, 0)
		x.ready()
		x.step(x.call(farmStranger, farmRates, []byte{1}, word(5)))
		x.step(x.call(farmStranger, farmCostMost, []byte{1}, []byte{0}, word(5)))
		x.step(x.creates(1, 5, 5)...)
	}, farmStart(0))

	// The first round of a network has no time behind it.
	p.run("first", func(w *world) {
		x := &farmers{folks: &folks{world: w}, online: farmOnline}
		stand := w.app(farmIssuer, "")
		stand.ApplicationID = 0
		stand.ApprovalProgram, stand.ClearStateProgram = teal(w.t, 11, `txn ApplicationID
bnz done
byte "tm2_app_id"
int 1
app_global_put
byte "lp_id"
byte "x"
app_global_put
byte "asa_id"
int 1
app_global_put
byte "staked"
int 1
app_global_put
done:
int 1`), teal(w.t, 11, "int 1")
		stand.GlobalStateSchema = basics.StateSchema{NumUint: 5, NumByteSlice: 5}
		id := basics.AppIndex(5000 + 2)
		pay := w.pay(farmIssuer, 1_000_000)
		pay.Receiver = id.Address()
		x.stakes = [2]basics.AppIndex{id, id}
		x.runAt(0, "create", x.born(), stand, pay)
		if w.account(w.addrs[farmIssuer]).AppParams[id].ApprovalProgram == nil {
			w.t.Fatal("the other application has another ID")
		}
		for range 3 {
			a := x.call(farmStranger, farmRates, []byte{1}, word(0))
			a.ForeignApps, a.ForeignAssets, a.Boxes = a.ForeignApps[:1], nil, a.Boxes[:1]
			x.step(a)
		}
	}, farmStart(farmOnline))

	// Applications that are no dualSTAKE, or that have no pool.
	run("recipients", func(x *farmers) {
		x.ready()
		x.good(x.creates(1, 1_000_000, 10)...)
		look := func() {
			x.t.Helper()
			for _, example := range []uint64{0, 3_000_000} {
				x.step(x.call(farmStranger, farmRates, []byte{1}, word(example)))
				x.step(x.call(farmStranger, farmRates, []byte{2}, word(example)))
			}
			x.step(x.creates(2, 5, 5)...)
			if b := x.box(string(word(uint64(x.stakes[1])))); b != nil {
				for range 5 {
					x.good(x.pays(2, func() uint64 { x.proposes(x.stakes[1].Address()); return x.proposes(x.stakes[1].Address()) }(), false))
				}
			}
		}
		look()
		good := map[string]any{"asa_id": uint64(x.reward), "tm2_app_id": uint64(x.pool), "lp_id": x.addrs[farmPool][:], "staked": uint64(90_000_000_000)}
		for _, key := range slices.Sorted(maps.Keys(good)) {
			for _, v := range []any{nil, uint64(0), uint64(7), []byte{}, make([]byte, 31), make([]byte, 32), make([]byte, 33)} {
				for _, id := range x.stakes {
					x.set(id, key, nil)
					x.set(id, key, v)
				}
				look()
			}
			for _, id := range x.stakes {
				x.set(id, key, good[key])
			}
		}
		for _, staked := range []uint64{1, 1000, math.MaxUint64} {
			x.set(x.stakes[0], "staked", staked)
			x.step(x.call(farmStranger, farmRates, []byte{1}, word(5_000_000)))
		}
		x.set(x.stakes[0], "staked", good["staked"])

		// The pool.
		for _, key := range []string{"asset_1_id", "asset_1_reserves", "asset_2_reserves"} {
			for _, a := range []tx.Transaction{x.to(x.pool, "localnone", []byte(key)), x.to(x.pool, "localbytes", []byte(key), []byte("text"))} {
				x.must("setup.pool", a)
				x.step(x.call(farmStranger, farmRates, []byte{1}, word(5)))
				x.step(x.call(farmStranger, farmRates, []byte{2}, word(5)))
				x.step(x.call(farmStranger, farmRates, []byte{2}, word(0)))
			}
			x.must("setup.pool", x.to(x.pool, "localnone", []byte(key)))
			x.must("setup.pool", x.to(x.pool, "local", []byte(key), word(1_000_000_000)))
		}
		sizes := []uint64{0, 1, 2, 1000, 1_000_000_007, 1 << 40, 1 << 63, math.MaxUint64}
		for _, first := range []uint64{0, uint64(x.reward)} {
			for _, one := range sizes {
				for _, two := range sizes {
					x.pools(first, one, two)
					for _, example := range []uint64{0, 1, 333, 334, 1_000_000, 1 << 50, math.MaxUint64/30 + 1, math.MaxUint64} {
						if example%2 == 0 || one == two {
							x.step(x.call(farmStranger, farmRates, []byte{2}, word(example)))
						}
					}
				}
			}
		}
		// The farm itself, a list place that does not exist, and an account that is empty.
		x.pools(1, 500_000_000_000, 40_000_000_000)
		for _, place := range []byte{0, 3, 4, 9} {
			x.step(x.call(farmStranger, farmRates, []byte{place}, word(1)))
			x.step(x.call(farmStranger, farmCostMost, []byte{place}, []byte{0}, word(1)))
			x.step(x.call(farmStranger, farmState, []byte{place}))
			x.step(x.call(farmStranger, farmCost, []byte{1}, []byte{place}, word(1)))
		}
		for _, id := range []uint64{0, 1, 2, 3, 9, uint64(x.pool), uint64(x.id), math.MaxUint64} {
			x.step(x.call(farmStranger, farmAll, word(id)))
			x.step(x.call(farmStranger, farmAlls, slices.Concat(short(1), word(id))))
			x.step(x.call(farmStranger, farmStates, slices.Concat(short(1), word(id))))
		}
		for _, blocks := range []uint64{0, 1, 1 << 40, math.MaxUint64 / 200_000, math.MaxUint64/200_000 + 1, math.MaxUint64 / 97_000, math.MaxUint64} {
			x.step(x.call(farmStranger, farmCost, []byte{1}, []byte{0}, word(blocks)))
			x.step(x.call(farmStranger, farmCost, []byte{2}, []byte{1}, word(blocks)))
		}
	})

	// Hardly anybody is online, so that the rates have more than eight bytes.
	p.run("tiny", func(w *world) {
		x := newFarmers(w, 1)
		x.ready()
		look := func() {
			for _, place := range []byte{1, 2} {
				x.step(x.call(farmStranger, farmRates, []byte{place}, word(0)))
				x.step(x.call(farmStranger, farmRates, []byte{place}, word(1_000_000_000_000)))
				x.step(x.call(farmStranger, farmCostMost, []byte{place}, []byte{0}, word(1)))
			}
		}
		look()
		x.good(x.creates(1, 1_000_000_000_000, 5)...)
		look()
		x.set(x.stakes[1], "staked", uint64(1))
		x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.Bonus.Raw = 10_000_000 })
		look()
		more := x.pay(farmSaver, 4_000_000_000_000_000)
		more.Receiver = x.stakes[1].Address()
		x.must("setup.stake", more)
		look()
	}, func(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
		farmStart(1)(g, b)
		who := genesisAccount(farmSaver)
		online := g.Balances[who]
		a := g.Balances[genesisAccount(farmIssuer)]
		a.MicroAlgos.Raw = 1
		a.Status, a.VoteID, a.SelectionID, a.StateProofID, a.VoteLastValid = online.Status, online.VoteID, online.SelectionID, online.StateProofID, online.VoteLastValid
		online = basics.AccountData{Status: basics.Offline, MicroAlgos: basics.MicroAlgos{Raw: 5_000_000_000_000_000}}
		g.Balances[who], g.Balances[genesisAccount(200)] = online, a
	})

	// Without money, without references and as the last of a group.
	run("short", func(x *farmers) {
		for _, group := range append([][]tx.Transaction{x.creates(1, 5, 5), x.extends(1, 5), x.raises(1, 5), {x.pays(1, 1, false)}}, func() (all [][]tx.Transaction) {
			for _, a := range x.calls(farmManager) {
				all = append(all, []tx.Transaction{a})
			}
			return
		}()...) {
			for i := range group {
				if group[i].Type == protocol.ApplicationCallTx {
					a := x.born()
					a.ApplicationArgs = group[i].ApplicationArgs
					x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
				}
			}
		}
		x.runAt(0, "create", x.born())
		x.bad(x.call(farmManager, farmWithdraw, word(0)))
		x.good(x.pay(farmManager, farmRoom))
		x.good(x.creates(1, 5, 5)...)
		after := x.after
		x.after = nil
		x.step(x.creates(2, 5, 5)[:2]...)
		x.step(x.extends(1, 5)[:2]...)
		x.step(x.raises(1, 5)[:1]...)
		x.after = after
		g := x.extends(1, 5)
		g[1].ForeignAssets, g[2].XferAsset = nil, x.other
		x.step(g...)
		poor := x.stand(0)
		x.set(poor, "asa_id", uint64(x.reward))
		x.set(poor, "tm2_app_id", uint64(x.pool))
		x.set(poor, "lp_id", x.addrs[farmPool][:])
		x.set(poor, "staked", uint64(5))
		for _, a := range []tx.Transaction{x.call(farmStranger, farmRates, []byte{2}, word(5)), x.call(farmStranger, farmCostMost, []byte{2}, []byte{0}, word(5)), x.call(farmStranger, farmAll, word(uint64(poor)))} {
			a.ForeignApps = []basics.AppIndex{x.stakes[0], poor, x.pool}
			a.Boxes = []tx.BoxRef{{Name: word(uint64(poor))}}
			x.step(a)
		}
	})

	run("payouts", func(x *farmers) {
		x.ready()
		mine := x.stakes[0].Address()
		old := x.proposes(mine)
		x.good(x.creates(1, 1000, 25)...)
		x.bad(x.pays(1, old, false))
		x.bad(x.pays(1, x.farm(1)[3], false))
		x.bad(x.pays(2, x.proposes(mine), false))
		for i := range 6 {
			at := x.proposes(mine)
			for _, round := range []uint64{0, at - 1, at + 1, at + 2, math.MaxUint64, at} {
				x.step(x.pays(1, round, i%2 == 0))
			}
			x.step(x.pays(1, at, false))
		}
		x.set(x.stakes[0], "swaps", nil)
		x.set(x.stakes[0], "swaps", []byte("no"))
		at := x.proposes(mine)
		x.bad(x.pays(1, at, true))
		x.good(x.pays(1, at, false))
		// The reward is frozen for the application, or the farm has too little.
		freeze := tx.Transaction{Type: protocol.AssetFreezeTx}
		freeze.Sender, freeze.Fee.Raw, freeze.FreezeAccount, freeze.FreezeAsset = x.addrs[farmIssuer], 1000, mine, x.reward
		freeze.AssetFrozen = true
		x.must("setup.freeze", freeze)
		at = x.proposes(mine)
		x.bad(x.pays(1, at, false))
		freeze.AssetFrozen = false
		x.must("setup.freeze", freeze)
		take := x.transfer(farmIssuer, x.addrs[farmIssuer], x.reward, x.account(x.id.Address()).Assets[x.reward].Amount-999)
		take.AssetSender = x.id.Address()
		x.must("setup.take", take)
		x.bad(x.pays(1, at, false))
		x.good(x.raises(1, 0)...)
		x.good(x.transfer(farmUser, x.id.Address(), x.reward, 1))
		x.good(x.pays(1, at, false))
		for _, list := range [][]byte{nil, {0}, short(0), short(1), slices.Concat(short(1), word(5)[:7]), slices.Concat(short(0), word(5)), slices.Concat(short(2), word(5)), slices.Concat(short(1), word(5), word(6)), short(65535)} {
			x.step(x.call(farmStranger, farmStates, list))
			x.step(x.call(farmStranger, farmAlls, list))
		}
		many := short(33)
		for range 33 {
			many = append(many, word(uint64(x.stakes[1]))...)
		}
		x.step(x.call(farmStranger, farmStates, many))
		x.step(x.call(farmStranger, farmStates, slices.Concat(short(32), many[2:])))
		now := x.latest()
		for _, ends := range [][2]uint64{{now, now}, {now, now - 1}, {now - 2, now}, {now, now + 9}, {5, 1}, {0, 1}, {1, math.MaxUint64}, {math.MaxUint64, math.MaxUint64 - 1}, {now - 31, now}, {now - 40, now}, {1, 3}} {
			x.step(x.call(farmStranger, farmProposers, word(ends[0]), word(ends[1])))
		}
	})

	run("leaving", func(x *farmers) {
		x.ready()
		x.good(x.creates(1, 9, 2)...)
		for range 2 {
			x.proposes(x.stakes[0].Address())
			x.bad(x.call(farmManager, farmLeave, []byte{0}))
			x.good(x.pays(1, x.proposes(x.stakes[0].Address()), false))
		}
		x.bad(x.call(farmUser, farmLeave, []byte{0}))
		none := x.call(farmManager, farmLeave, []byte{0})
		none.Fee.Raw = 1000
		none.ForeignApps, none.ForeignAssets = nil, none.ForeignAssets[:1]
		saved := x.after
		x.after = nil
		x.bad(none)
		x.after = saved
		x.good(x.call(farmManager, farmLeave, []byte{0}))
		if _, in := x.account(x.id.Address()).Assets[x.reward]; in {
			x.t.Fatal("still in")
		}
		x.bad(x.call(farmManager, farmLeave, []byte{0}))
		x.good(x.creates(1, 9, 2)...)
		// Without money for the new asset or box.
		x.good(x.call(farmManager, farmWithdraw, word(x.account(x.id.Address()).MicroAlgos.Raw-leastOf(x.world, x.id.Address())-2*farmSpent)))
		for _, amount := range []uint64{0, 1, math.MaxUint64} {
			x.step(x.call(farmManager, farmWithdraw, word(amount)))
		}
	})
}

// farmStored starts from values that the contract does not write itself.
func farmStored(run func(name string, body func(x *farmers))) {
	run("stored", func(x *farmers) {
		state := map[string]any{"manager": x.addrs[farmManager][:], "txn_fuel": uint64(1_000_000), "global_remaining_blocks": uint64(9), "max_duration_days": uint64(45),
			"min_duration_blocks": uint64(30), "ix_pb": uint64(100), "plat_fee_pb": uint64(97), "txn_fee_pb": uint64(3)}
		key := string(word(uint64(x.stakes[0])))
		one, two := x.stakes[0].Address(), x.stakes[1].Address()
		watched := x.boxes
		start := func(change map[string]any, box [4]uint64) {
			own := maps.Clone(state)
			for k, v := range change {
				if v == nil {
					delete(own, k)
				} else {
					own[k] = v
				}
			}
			saved := x.after
			x.after = nil
			x.seed(own, map[string]string{key: string(words(box[:]...))})
			x.boxes, x.after = watched, saved
			x.step(x.pay(farmManager, 1_000_000))
		}
		all := func() {
			x.step(x.call(farmStranger, farmState, []byte{1}))
			x.step(x.call(farmStranger, farmCost, []byte{1}, []byte{0}, word(3)))
			x.step(x.call(farmStranger, farmRates, []byte{1}, word(3)))
			x.step(x.call(farmStranger, farmAll, word(uint64(x.stakes[0]))))
			x.step(x.creates(2, 4, 4)...)
			x.step(x.extends(1, 2)...)
			x.step(x.raises(1, 2)...)
			x.proposes(one)
			x.step(x.pays(1, x.proposes(one), false))
			x.proposes(two)
			x.step(x.pays(2, x.proposes(two), true))
			x.step(x.call(farmManager, farmWithdraw, word(5)))
			x.step(x.call(farmManager, farmLeave, []byte{0}))
			x.step(x.call(farmManager, farmDays, word(5)))
		}
		usual := [4]uint64{uint64(x.reward), 5, 6, 1}
		start(nil, [4]uint64{uint64(x.reward), 5, 0, 1})
		x.says(x.good(x.pays(1, 0, false)), []byte("expired"))
		x.bad(x.pays(1, 0, false))
		// The fee of the reporter is not there.
		start(map[string]any{"global_remaining_blocks": uint64(0)}, [4]uint64{uint64(x.reward), 1, 6, 1})
		x.good(x.creates(2, 4, 4)...)
		x.good(x.call(farmManager, farmWithdraw, word(x.account(x.id.Address()).MicroAlgos.Raw-leastOf(x.world, x.id.Address())-4*farmSpent)))
		x.proposes(one)
		for range 5 {
			x.step(x.pays(1, x.proposes(one), false))
		}
		for _, box := range [][4]uint64{usual, {uint64(x.reward), 5, 0, 1}, {uint64(x.reward), 5, 1, 1}, {uint64(x.reward), math.MaxUint64, 2, 1}, {uint64(x.reward), 0, math.MaxUint64, 1},
			{uint64(x.other), 5, 6, 1}, {0, 5, 6, 1}, {uint64(x.reward), 5, 6, math.MaxUint64}, {uint64(x.reward), 1 << 40, 5, 1}} {
			start(nil, box)
			all()
		}
		for _, k := range slices.Sorted(maps.Keys(state)) {
			start(map[string]any{k: nil}, usual)
			all()
			for _, v := range []uint64{0, 1, 1 << 50, math.MaxUint64} {
				if k != "manager" && k != "max_duration_days" && k != "min_duration_blocks" {
					start(map[string]any{k: v}, usual)
					all()
				}
			}
		}
	})
}

func farmRandom(run func(name string, body func(x *farmers))) {
	for seed := range uint64(6) {
		run(fmt.Sprint("random-", seed), func(x *farmers) {
			r := rand.New(rand.NewPCG(seed, 110))
			x.ready()
			if seed%2 == 0 {
				x.pools(0, 70_000_000_000+r.Uint64N(1e9), 900_000_000_000+r.Uint64N(1e9))
			}
			for range 170 {
				place := byte(1 + r.IntN(2))
				amount, blocks := r.Uint64N(5_000_000), 1+r.Uint64N(6)
				switch r.IntN(14) {
				case 0, 1:
					x.step(x.creates(place, amount, blocks)...)
				case 2:
					if x.farm(place)[2] > 0 {
						x.step(x.extends(place, blocks)...)
					}
				case 3:
					x.step(x.raises(place, amount)...)
				case 4, 5, 6, 7, 8:
					who := x.stakes[r.IntN(2)].Address()
					if r.IntN(4) > 0 {
						who = x.stakes[place-1].Address()
					}
					x.step(x.pays(place, x.proposes(who)-r.Uint64N(8)/7, r.IntN(3) == 0))
				case 9:
					x.step(x.call([]int{farmManager, farmUser}[r.IntN(2)], farmWithdraw, word(r.Uint64N(600_000))))
				case 10:
					x.step(x.call(farmManager, farmLeave, []byte{byte(r.IntN(2))}))
				case 11:
					want := x.everything(place, 90_000_000_000, amount)
					x.says(x.good(x.call(farmStranger, farmRates, []byte{place}, word(amount))), append([]byte(ok4), want...))
				case 12:
					all := x.calls(farmStranger)
					x.step(all[r.IntN(len(all))])
				case 13:
					x.pools(uint64(x.reward)*r.Uint64N(2), 1+r.Uint64N(1<<45), 1+r.Uint64N(1<<45))
				}
			}
		})
	}
}
