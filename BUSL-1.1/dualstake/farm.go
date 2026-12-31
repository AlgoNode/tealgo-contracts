// SPDX-License-Identifier: BUSL-1.1
// Derived from dualSTAKE Farms, (c) 2025 Myth Finance.
// Licensor: Myth Finance. License: Business Source License 1.1, see the file
// LICENSE beside this one. Non-production use only, apart from the uses listed at
// Algorand mainnet application 2921310717. On 2028-01-01 at the latest it changes
// to the GNU General Public License v2.0 or later.
// Source: projects/dualstakefarm-contracts/smart_contracts/dualstakefarm/contract.py
// and common, github.com/MythFinance/dualSTAKE-farm at
// 039e9cd4e1b2f6d368e902c49cad4e88beef0fde.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package farm is DualstakeFarm, mainnet application 2933417632. Anybody can add
// a reward in some asset to the blocks that a dualSTAKE application proposes.
// Whoever reports such a block gets a fee in algo that the farm has paid in
// advance. The manual router keeps the loose arguments of the original.
//
//tealgo:app global=40,24 extra=1
package farm

import "tealgo/tx"
import "tealgo/ledger"

// Terms of a farm.
const (
	mostDays    = 45
	leastBlocks = 30
)

// The costs of a block in minimum fees.
const (
	reporterFees = 100
	platformFees = 97
	innerFees    = 3
)

const (
	yearSeconds         = ledger.Year
	mostSeconds         = mostDays * ledger.Day
	leastSample         = 500
	boxCost             = 5*8*400 + 2500
	basisPoints         = 10_000
	poolFeePoints       = 30
	exampleAmount       = 9_000_000
	result        bytes = "\x15\x1f\x7c\x75"
)

var (
	errAction  = errors.New("action")
	errPhase   = errors.New("phase")
	errKind    = errors.New("transaction type")
	errAccount = errors.New("application account")
	errLogged  = errors.New("logged")
)

// What the contract logs before it fails.
const (
	unauthorized    bytes = "ERR:UNAUTH"
	noPool          bytes = "ERR:TM STT"
	noDualStake     bytes = "ERR:DS STT"
	shortSample     bytes = "ERR:BLK RNGE"
	payReceiver     bytes = "ERR:PAY RCV"
	payAmount       bytes = "ERR:PAY AMT"
	depositAsset    bytes = "ERR:AXFER ID"
	depositReceiver bytes = "ERR:AXFER RCV"
	depositAmount   bytes = "ERR:AXFER AMT"
	tooLong         bytes = "ERR:DURATION"
	farmExists      bytes = "ERR:EXISTS"
	noPayment       bytes = "ERR:NO PAY"
	otherAsset      bytes = "ERR:APP ASA"
	noFarm          bytes = "ERR:NO FARM"
	paidBefore      bytes = "ERR:PAST"
	notProposer     bytes = "ERR:NOT BLK PROP"
	tooMuch         bytes = "ERR:OVER"
	notJoined       bytes = "ERR:NOT OPTED"
	notEmpty        bytes = "ERR:BALANCE"
)

var manager = Global[address]("manager")
var fuel = Global[uint64]("txn_fuel")
var blocksLeft = Global[uint64]("global_remaining_blocks")
var maxDays = Global[uint64]("max_duration_days")
var minBlocks = Global[uint64]("min_duration_blocks")
var reporterRate = Global[uint64]("ix_pb")
var platformRate = Global[uint64]("plat_fee_pb")
var innerRate = Global[uint64]("txn_fee_pb")

// farm is what an application gets for each block that it proposes.
type farm struct {
	Asset     uint64
	Amount    uint64
	Remaining uint64
	Last      uint64
}

// The key is the ID of the dualSTAKE application.
var farms = BoxMap[uint64, farm]("")

type costs struct {
	Total    uint64
	Join     uint64
	Box      uint64
	Platform uint64
	Reporter uint64
	Inner    uint64
}

// rewards are yearly rates in basis points and what they come from. The amounts
// in algo are the prices on Tinyman.
type rewards struct {
	Balance      uint64
	Staked       uint64
	Bonus        uint64
	Payout       uint64
	Amount       uint64
	AmountAlgo   uint64
	Example      uint64
	ExampleAlgo  uint64
	RoundTime    uint64
	Online       uint64
	YearlyBlocks uint64
	BaseRate     uint64
	FarmRate     uint64
	ExampleRate  uint64
}

type dualStake interface {
	Swap_or_fail()
}

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire call UpdateApplication bare
//tealgo:wire call DeleteApplication bare
//tealgo:wire call NoOp project_apr(application,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp get_algo_cost(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp get_algo_cost_and_max_duration(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp create_farm(application,asset,uint64,uint64)void
//tealgo:wire call NoOp extend_duration_blocks(application,uint64)void
//tealgo:wire call NoOp extend_amount_per_block(application,uint64)void
//tealgo:wire call NoOp payout(application,uint64,bool)void
//tealgo:wire call NoOp noop()void
//tealgo:wire call NoOp withdraw_fees(uint64)void
//tealgo:wire call NoOp optout(asset)void
//tealgo:wire call NoOp update_max_duration_days(uint64)void
//tealgo:wire call NoOp update_min_duration_blocks(uint64)void
//tealgo:wire call NoOp get_state(application)(uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp log_states(uint64[])void
//tealgo:wire call NoOp get_state_and_apr(uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp log_states_and_aprs(uint64[])void
//tealgo:wire call NoOp log_block_proposers(uint64,uint64)void
func Approve() bool {
	if txn.ApplicationID == 0 {
		manager = txn.Sender
		fuel = 0
		blocksLeft = 0
		maxDays = mostDays
		minBlocks = leastBlocks
		reporterRate = reporterFees
		platformRate = platformFees
		innerRate = innerFees
	}
	if txn.NumAppArgs == 0 {
		switch txn.OnCompletion {
		case tx.ActionNoOp:
			Assert(txn.ApplicationID == 0, errPhase)
		case tx.ActionUpdateApplication, tx.ActionDeleteApplication: // update or delete
			Assert(txn.ApplicationID != 0, errPhase)
			onlyManager()
		default:
			return false
		}
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("project_apr(application,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		called()
		id := appArg()
		answer(Encode(rates(id, number(2))))
	case Selector("get_algo_cost(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64)"):
		called()
		id := appArg()
		held := assetArg(2)
		answer(Encode(cost(id, held, number(3))))
	case Selector("get_algo_cost_and_max_duration(application,asset,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		called()
		id := appArg()
		held := assetArg(2)
		answer(Encode(cost(id, held, number(3))) + Itob(longest(id)))
	case Selector("create_farm(application,asset,uint64,uint64)void"):
		called()
		id := appArg()
		held := assetArg(2)
		amount := number(3)
		create(id, held, amount, number(4))
	case Selector("extend_duration_blocks(application,uint64)void"):
		called()
		id := appArg()
		extend(id, number(2))
	case Selector("extend_amount_per_block(application,uint64)void"):
		called()
		id := appArg()
		raise(id, number(2))
	case Selector("payout(application,uint64,bool)void"):
		called()
		id := appArg()
		round := number(2)
		payout(id, round, txn.ApplicationArgs[3] != "\x00")
	case Selector("noop()void"):
		called()
	case Selector("withdraw_fees(uint64)void"):
		called()
		withdraw(number(1))
	case Selector("optout(asset)void"):
		called()
		leave(assetArg(1))
	case Selector("update_max_duration_days(uint64)void"):
		called()
		days := number(1)
		onlyManager()
		maxDays = days
	case Selector("update_min_duration_blocks(uint64)void"):
		called()
		blocks := number(1)
		onlyManager()
		minBlocks = blocks
	case Selector("get_state(application)(uint64,uint64,uint64,uint64)"):
		called()
		answer(Encode(farms[appArg()]))
	case Selector("log_states(uint64[])void"):
		called()
		for i := 0; i < listed(); i++ {
			if id := entry(i); farms.Exists(id) {
				Log(Encode(farms[id]))
			} else {
				Log("")
			}
		}
	case Selector("get_state_and_apr(uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		called()
		answer(everything(number(1)))
	case Selector("log_states_and_aprs(uint64[])void"):
		called()
		for i := 0; i < listed(); i++ {
			Log(everything(entry(i)))
		}
	case Selector("log_block_proposers(uint64,uint64)void"):
		called()
		round := number(1)
		end := number(2) + 1
		for round < end {
			Log(Encode(Block(round, BlkProposer)))
			round++
		}
	default:
		return false
	}
	return true
}

// called is what each method asks first.
func called() {
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	Assert(txn.ApplicationID != 0, errPhase)
}

func answer(value bytes) { Log(result + value) }

func ensure(ok bool, text bytes) {
	if !ok {
		Log(text)
		panic(errLogged)
	}
}

// number takes any argument of up to eight bytes.
func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func appArg() uint64 { return txn.Applications[number(1)] }

func assetArg(i uint64) uint64 { return txn.Assets[number(i)] }

// listed is the length of the list in the first argument, which can have more
// bytes behind it.
func listed() uint64 { return ExtractUint16(txn.ApplicationArgs[1], 0) }

func entry(i uint64) uint64 { return ExtractUint64(txn.ApplicationArgs[1], 2+8*i) }

func onlyManager() { ensure(txn.Sender == manager, unauthorized) }

func accountOf(id uint64) address {
	who, ok := AppParam(id, AppAddress)
	Assert(ok, errAccount)
	return who
}

func balanceOf(id uint64) uint64 {
	held, ok := AccountParam(accountOf(id), AcctBalance)
	Assert(ok, errAccount)
	return held
}

func reporterFee() uint64 { return reporterRate * global.MinTxnFee }

// spent is what a block takes from the fuel.
func spent() uint64 { return innerRate*global.MinTxnFee + reporterFee() }

// total is the price of so many blocks.
func total(blocks uint64) uint64 { return (spent() + platformRate*global.MinTxnFee) * blocks }

// sample gives the seconds and the number of the last rounds.
func sample() (uint64, uint64) {
	call := Group(txn.GroupIndex)
	last := call.FirstValid - 1
	first := 1
	if call.LastValid > 1001 {
		first = call.LastValid - 1001
	}
	rounds := last - first
	ensure(first <= 1 || rounds >= leastSample, shortSample)
	return Block(last, BlkTimestamp) - Block(first, BlkTimestamp), rounds
}

// longest is the number of blocks that the application can expect in 45 days.
func longest(id uint64) uint64 {
	balance := balanceOf(id)
	seconds, rounds := sample()
	return max(MulDiv(balance, mostSeconds*rounds/seconds, OnlineStake()), leastBlocks)
}

func lasts(id, blocks uint64) {
	most := longest(id)
	if most < blocks {
		Log(Itob(most))
		Log(tooLong)
		panic(errLogged)
	}
}

func cost(id, held, blocks uint64) costs {
	join := 0
	if _, ok := Holding(app.Address, held, AssetBalance); !ok {
		join = global.AssetOptInMinBalance
	}
	box := 0
	if !farms.Exists(id) {
		box = boxCost
	}
	return costs{
		Total:    total(blocks),
		Join:     join,
		Box:      box,
		Platform: platformRate * global.MinTxnFee * blocks,
		Reporter: reporterFee() * blocks,
		Inner:    innerRate * global.MinTxnFee * blocks,
	}
}

// paid checks the transaction before the call.
func paid(due uint64) {
	payment := Group(txn.GroupIndex - 1)
	Assert(payment.TypeEnum == tx.KindPayment, errKind)
	ensure(payment.Receiver == app.Address, payReceiver)
	ensure(payment.Amount == due, payAmount)
}

// deposited checks the transaction after the call. More is fine.
func deposited(held, amount uint64) {
	deposit := Group(txn.GroupIndex + 1)
	Assert(deposit.TypeEnum == tx.KindAssetTransfer, errKind)
	ensure(deposit.XferAsset == held, depositAsset)
	ensure(deposit.AssetReceiver == app.Address, depositReceiver)
	ensure(deposit.AssetAmount >= amount, depositAmount)
}

func send(held uint64, to address, amount, fee uint64) {
	itxn.Submit(itxn.AssetTransfer{Asset: held, Receiver: to, Amount: amount, Fee: fee})
}

func payOut(amount, fee uint64) {
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: amount, Fee: fee})
}

func refuel(blocks uint64) {
	fuel += spent() * blocks
	blocksLeft += blocks
}

// create starts a farm. The asset arrives in the next transaction, so that the
// contract can join it here.
func create(id, held, amount, blocks uint64) {
	ensure(!farms.Exists(id), farmExists)
	ensure(txn.GroupIndex != 0, noPayment)
	paid(cost(id, held, blocks).Total)
	deposited(held, amount*blocks)
	lasts(id, blocks)
	own, _ := OtherGlobal[uint64](id, "asa_id")
	ensure(own == held, otherAsset)
	if _, ok := Holding(app.Address, held, AssetBalance); !ok {
		send(held, app.Address, 0, 0)
	}
	farms[id] = farm{Asset: held, Amount: amount, Remaining: blocks, Last: global.Round + 1}
	refuel(blocks)
}

func farmOf(id uint64) farm {
	ensure(farms.Exists(id), noFarm)
	return farms[id]
}

func extend(id, blocks uint64) {
	f := farmOf(id)
	paid(cost(id, f.Asset, blocks).Total)
	deposited(f.Asset, f.Amount*blocks)
	f.Remaining += blocks
	lasts(id, f.Remaining)
	farms[id] = f
	refuel(blocks)
}

func raise(id, amount uint64) {
	f := farmOf(id)
	deposited(f.Asset, amount*f.Remaining)
	f.Amount += amount
	farms[id] = f
}

// payout sends the reward for one block, to be called in the order of blocks.
func payout(id, round uint64, swap bool) {
	f := farmOf(id)
	if f.Remaining == 0 {
		delete(farms, id)
		Log("expired")
		return
	}
	ensure(round > f.Last, paidBefore)
	ensure(Block(round, BlkProposer) == accountOf(id), notProposer)
	fee := global.MinTxnFee
	if swap {
		dualStake{ApplicationID: id, Fee: fee}.Swap_or_fail()
	}
	send(f.Asset, accountOf(id), f.Amount, fee)
	payOut(reporterFee(), fee)
	f.Last = round
	f.Remaining--
	if f.Remaining == 0 {
		delete(farms, id)
	} else {
		farms[id] = f
	}
	fuel -= 3*fee + reporterFee()
	blocksLeft--
}

// withdraw leaves what the farms still need.
func withdraw(amount uint64) {
	onlyManager()
	least, ok := AccountParam(app.Address, AcctMinBalance)
	Assert(ok, errAccount)
	locked := least + blocksLeft*spent()
	ensure(locked+amount <= Balance(app.Address), tooMuch)
	payOut(amount, 0)
}

func leave(held uint64) {
	onlyManager()
	left, ok := Holding(app.Address, held, AssetBalance)
	ensure(ok, notJoined)
	ensure(left == 0, notEmpty)
	itxn.Submit(itxn.AssetTransfer{AssetCloseTo: manager, Amount: 0, Receiver: manager, Asset: held, Fee: 0})
}

// price is what the pool gives for an amount of the asset, after its fee.
func price(tinyman uint64, pool address, amount uint64) uint64 {
	first, ok := OtherLocalRaw(tinyman, pool, "asset_1_id")
	cellOne, okOne := OtherLocalRaw(tinyman, pool, "asset_1_reserves")
	cellTwo, okTwo := OtherLocalRaw(tinyman, pool, "asset_2_reserves")
	ensure(ok && okOne && okTwo, noPool)
	one := CellUint(cellOne)
	two := CellUint(cellTwo)
	in := amount - amount*poolFeePoints/basisPoints
	if CellUint(first) != 0 {
		return two - MulDiv(one, two, one+in) - 1
	}
	return one - MulDiv(one, two, two+in) - 1
}

// yearly is the rate in basis points, or zero without stake.
func yearly(each, blocks, staked uint64) uint64 {
	if staked == 0 {
		return 0
	}
	return Btoi(Magnitude(Big(basisPoints) * Big(each) * Big(blocks) / Big(staked)))
}

func rates(id, example uint64) rewards {
	tinyman, okTinyman := OtherGlobalRaw(id, "tm2_app_id")
	pool, okPool := OtherGlobalRaw(id, "lp_id")
	_, okAsset := OtherGlobalRaw(id, "asa_id")
	stake, okStaked := OtherGlobalRaw(id, "staked")
	ensure(okAsset && okTinyman && okPool && okStaked, noDualStake)

	r := rewards{Example: example}
	if f, ok := farms[id]; ok {
		r.Amount = f.Amount
	}
	if r.Amount != 0 {
		r.AmountAlgo = price(CellUint(tinyman), AsAddress(CellBytes(pool)), r.Amount)
	}
	if example != 0 {
		r.ExampleAlgo = price(CellUint(tinyman), AsAddress(CellBytes(pool)), example)
	}
	r.Balance = balanceOf(id)
	r.Online = OnlineStake()
	r.Bonus = Block(txn.FirstValid-1, BlkBonus)
	seconds, rounds := sample()
	r.RoundTime = basisPoints * seconds / rounds
	r.YearlyBlocks = MulDiv(yearSeconds*rounds/seconds, r.Balance, r.Online)
	staked := CellUint(stake)
	r.Staked = staked
	r.BaseRate = yearly(r.Bonus, r.YearlyBlocks, staked)
	r.FarmRate = yearly(r.AmountAlgo, r.YearlyBlocks, staked)
	r.ExampleRate = yearly(r.ExampleAlgo, r.YearlyBlocks, staked)
	return r
}

// everything is the rates and the farm, or zeros without one.
func everything(id uint64) bytes {
	f := Encode(farms.GetOr(id, farm{}))
	return Encode(rates(id, exampleAmount)) + f
}

//tealgo:clear
func Clear() bool { return true }
