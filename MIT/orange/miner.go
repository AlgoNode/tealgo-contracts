// SPDX-License-Identifier: MIT
// Derived from OrangeMiner, Copyright (c) 2023 Grzegorz Raczek.
// License: MIT, see the file LICENSE beside this one.
// Source: src/OrangeMiner.algo.ts, github.com/grzracz/Orange at 0470135b.
// Changed on 2026-12-28: rewritten in TealGo.

// Package orangeminer is OrangeMiner, mainnet application 1439234347. Accounts
// deposit algo together, and the contract spends it on fees in OrangeCoin. The
// ORA it wins goes into a pool with algo, and the depositors share the tokens of
// that pool.
//
//tealgo:app extra=1
package orangeminer

import "tealgo/tx"

const (
	boxCost   = 2500 + 72*400 + 32*400
	points    = 10_000
	mostInner = 256 // inner transactions of a group
	history   = "p"
)

// perUnit is 2 to the power of 64, the scale of prices and of amounts for each
// deposited microalgo.
const perUnit bytes = "\x01\x00\x00\x00\x00\x00\x00\x00\x00"

var (
	errAction   = errors.New("action")
	errMethod   = errors.New("no such method")
	errManager  = errors.New("only the manager")
	errFeeLow   = errors.New("fee is below the minimum")
	errFeeHigh  = errors.New("fee is too high")
	errMostMin  = errors.New("minimum deposit is too high")
	errLeastMin = errors.New("minimum deposit is too low")
	errRate     = errors.New("rate is too high")
	errAddress  = errors.New("address")
	errFirst    = errors.New("no transaction before")
	errPayment  = errors.New("not a payment")
	errReceiver = errors.New("payment to another account")
	errRewards  = errors.New("more than all rewards")
	errDeposit  = errors.New("more than the whole deposit")
	errEnough   = errors.New("deposit is not used up")
	errNobody   = errors.New("nobody has a deposit")
	errWinning  = errors.New("already winning")
	errMining   = errors.New("not in the mining application")
	errPool     = errors.New("not in the pool")
)

var manager = Global[address]("manager")
var miningApplication = Global[uint64]("miningApplication")
var miningToken = Global[uint64]("miningToken")
var poolAddress = Global[address]("poolAddress")
var poolApplication = Global[uint64]("poolApplication")
var poolToken = Global[uint64]("poolToken")
var minDeposit = Global[uint64]("minDeposit")
var baseTxnFee = Global[uint64]("baseTxnFee")
var marketRateBps = Global[uint64]("marketRateBps")

// Deposits that are left, algo spent from deposits and pool tokens paid out.
var totalDeposited = Global[uint64]("totalDeposited")
var totalSpent = Global[uint64]("totalSpent")
var totalWithdrawn = Global[uint64]("totalWithdrawn")

// The totals at the last update.
var lastSpent = Global[uint64]("lastSpent")
var lastRewards = Global[uint64]("lastRewards")

// Sums for each deposited microalgo, as uint128.
var spentPerToken = Global[bytes]("spentPerToken")
var rewardPerToken = Global[bytes]("rewardPerToken")

var lastPriceRound = Global[uint64]("lastPriceRound")

// pendingCost is spent already but not yet in totalSpent.
var pendingCost = Global[uint64]("pendingCost")

type balance struct {
	Deposited      uint64
	DepositedAt    uint64
	SpentPerToken  uint128
	RewardPerToken uint128
	TotalSpent     uint64
	TotalWithdrawn uint64
	Claimable      uint64
}

var balances = BoxMap[address, balance]("")

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call UpdateApplication bare
//tealgo:wire call UpdateApplication updateApplication()void
//tealgo:wire call NoOp updateConfig(uint64,uint64,uint64)void
//tealgo:wire call NoOp deposit()void
//tealgo:wire call NoOp withdraw(uint64,uint64)void
//tealgo:wire call NoOp repay(address)void
//tealgo:wire call NoOp mine()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
		Assert(txn.NumAppArgs == 0 || txn.ApplicationArgs[0] == Selector("createApplication()void"), errMethod)
		createApplication()
		return true
	}
	if txn.OnCompletion == tx.ActionUpdateApplication {
		Assert(txn.NumAppArgs == 0 || txn.ApplicationArgs[0] == Selector("updateApplication()void"), errMethod)
		onlyManager()
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	switch txn.ApplicationArgs[0] {
	case Selector("updateConfig(uint64,uint64,uint64)void"):
		rate := Btoi(txn.ApplicationArgs[3])
		fee := Btoi(txn.ApplicationArgs[2])
		updateConfig(Btoi(txn.ApplicationArgs[1]), fee, rate)
	case Selector("deposit()void"):
		amount := payment()
		updatePerToken()
		_ = updateBalance(txn.Sender, amount)
		report(txn.Sender)
	case Selector("withdraw(uint64,uint64)void"):
		depositBps := Btoi(txn.ApplicationArgs[2])
		withdraw(Btoi(txn.ApplicationArgs[1]), depositBps)
	case Selector("repay(address)void"):
		who := txn.ApplicationArgs[1]
		Assert(len(who) == 32, errAddress)
		repay(AsAddress(who))
	case Selector("mine()void"):
		mine()
	default:
		panic(errMethod)
	}
	return true
}

func createApplication() {
	manager = txn.Sender
	miningApplication = 1284326447
	miningToken = 1284444444
	poolAddress = Address("TRCEY5UZGTATGTF5K3U42IMDT467D4EHV7S5MYJBMLMYARYJOZFATORMUM")
	poolApplication = 1002541853
	poolToken = 1294765516
	minDeposit = 100_000
	baseTxnFee = 20_000
	marketRateBps = 10_500
	totalDeposited = 0
	totalSpent = 0
	totalWithdrawn = 0
	lastSpent = 0
	lastRewards = 0
	spentPerToken = Encode(uint128(0))
	rewardPerToken = Encode(uint128(0))
	lastPriceRound = 0
	pendingCost = 0
}

func onlyManager() { Assert(txn.Sender == manager, errManager) }

func report(who address) { Log(Encode(balances[who])) }

func join(id uint64) {
	itxn.Submit(itxn.AssetTransfer{Asset: id, Receiver: app.Address, Amount: 0, Fee: 0})
}

// updateConfig also makes the history of prices and joins both tokens and the
// mining application at its first call.
func updateConfig(least, fee, rate uint64) {
	onlyManager()
	Assert(fee >= global.MinTxnFee, errFeeLow)
	Assert(fee <= 20_000, errFeeHigh)
	Assert(least <= 1_000_000, errMostMin)
	Assert(least >= 50_000, errLeastMin)
	Assert(rate <= 20_000, errRate)
	if _, found := BoxLen(history); !found {
		_ = BoxCreate(history, 160)
	}
	if _, joined := Holding(app.Address, miningToken, AssetBalance); !joined {
		join(miningToken)
		itxn.Submit(itxn.ApplicationCall{ApplicationID: miningApplication, OnCompletion: tx.ActionOptIn, Fee: 0})
		join(poolToken)
	}
	minDeposit = least
	baseTxnFee = fee
	marketRateBps = rate
}

// payment is the amount of the payment that stands before this call.
func payment() uint64 {
	Assert(txn.GroupIndex > 0, errFirst)
	before := Group(txn.GroupIndex - 1)
	Assert(before.TypeEnum == tx.KindPayment, errPayment)
	Assert(before.Receiver == app.Address, errReceiver)
	return before.Amount
}

// updatePerToken shares what was spent and earned since the last update.
func updatePerToken() {
	deposited := totalDeposited
	if deposited == 0 {
		return
	}
	spent := totalSpent
	spentNow := spent - lastSpent
	held, _ := Holding(app.Address, poolToken, AssetBalance)
	rewards := held + totalWithdrawn
	earnedNow := rewards - lastRewards
	spentPerToken = added(spentPerToken, spentNow, deposited)
	rewardPerToken = added(rewardPerToken, earnedNow, deposited)
	lastSpent = spent
	lastRewards = rewards
}

func added(sum bytes, amount, deposited uint64) bytes {
	return Encode(Narrow[uint128](Big(Decode[uint128](sum)) + Big(amount)*BigBytes(perUnit)/Big(deposited)))
}

// part is what a deposit has of the growth of a sum.
func part(deposited uint64, sum, before uint128) uint64 {
	return Narrow[uint64](Big(deposited) * (Big(sum) - Big(before)) / BigBytes(perUnit))
}

// updateBalance takes what was spent from the deposit of an account and adds a
// payment. It returns what was spent. It fails if that is more than there is.
func updateBalance(who address, amount uint64) uint64 {
	if !balances.Exists(who) {
		_ = balances.Create(who)
		amount -= boxCost
	}
	b := balances[who]
	totalDeposited -= b.Deposited
	spentSum, rewardSum := Decode[uint128](spentPerToken), Decode[uint128](rewardPerToken)
	spent := part(b.Deposited, spentSum, b.SpentPerToken)
	earned := part(b.Deposited, rewardSum, b.RewardPerToken)
	b.Deposited = b.Deposited + amount - spent
	b.Claimable += earned
	b.DepositedAt = global.LatestTimestamp
	b.SpentPerToken = spentSum
	b.RewardPerToken = rewardSum
	b.TotalSpent += spent
	balances[who] = b
	totalDeposited += b.Deposited
	return spent
}

func sendRewards(from address, bps uint64) {
	amount := balances.Part(from).Claimable * bps / points
	if amount > 0 {
		itxn.Submit(itxn.AssetTransfer{Asset: poolToken, Receiver: txn.Sender, Amount: amount, Fee: 0})
		totalWithdrawn += amount
		balances.Part(from).TotalWithdrawn += amount
		balances.Part(from).Claimable -= amount
	}
}

// returnDeposit keeps one microalgo for the rounding.
func returnDeposit(from address, bps uint64) {
	amount := balances.Part(from).Deposited * bps / points
	if amount > 1 {
		itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: amount - 1, Fee: 0})
	}
	totalDeposited -= amount
	balances.Part(from).Deposited -= amount
}

func withdraw(rewardsBps, depositBps uint64) {
	Assert(rewardsBps <= points, errRewards)
	Assert(depositBps <= points, errDeposit)
	updatePerToken()
	_ = updateBalance(txn.Sender, 0)
	sendRewards(txn.Sender, rewardsBps)
	returnDeposit(txn.Sender, depositBps)
	report(txn.Sender)
}

// repay closes the deposit of an account that has spent almost all or more than
// all of it. Whoever pays the difference gets a share of its rewards.
func repay(who address) {
	amount := payment()
	updatePerToken()
	deposited := balances.Part(who).Deposited
	spent := updateBalance(who, amount)
	Assert(spent+minDeposit > deposited, errEnough)
	if spent > deposited {
		sendRewards(who, points-deposited*points/spent)
	}
	returnDeposit(who, points)
	report(who)
}

// mined and miner read the state of the mining application.
func mined(key bytes) uint64 {
	n, found := OtherGlobal[uint64](miningApplication, key)
	Assert(found, errMining)
	return n
}

func miner(key bytes) address {
	who, found := OtherGlobal[address](miningApplication, key)
	Assert(found, errMining)
	return who
}

func reserve(key bytes) biguint {
	n, found := OtherLocal[uint64](poolApplication, poolAddress, key)
	Assert(found, errPool)
	return Big(n)
}

func dig(fee uint64) {
	itxn.Submit(itxn.ApplicationCall{
		ApplicationArgs: []bytes{Selector("mine(address)void"), Encode(app.Address)}, ApplicationID: miningApplication, Fee: fee,
	})
}

// updatePrice returns the price of ORA in the pool and puts it into the history.
// That has the last ten prices in rising order. It takes one price in a round
// and starts again after ten rounds without a price.
func updatePrice() biguint {
	rounds := global.Round - lastPriceRound
	ora := reserve("asset_1_reserves")
	price := reserve("asset_2_reserves") * BigBytes(perUnit) / ora
	if rounds > 0 {
		if rounds > 10 {
			BoxPut(history, Encode([10]uint128{}))
		}
		old, _ := BoxGet(history)
		insert := Encode(Narrow[uint128](price))
		if price < BigBytes(Extract(old, 0, 16)) {
			BoxPut(history, insert+Extract(old, 0, 144))
		} else {
			at := 16
			for at < 160 && price > BigBytes(Extract(old, at, 16)) {
				at += 16
			}
			BoxPut(history, Extract(old, 16, at-16)+insert+Extract(old, at, 160-at))
		}
	}
	lastPriceRound = global.Round
	return price
}

func addLiquidity(ora, algo uint64) {
	itxn.Submit(
		itxn.AssetTransfer{Asset: miningToken, Amount: ora, Receiver: poolAddress, Fee: 0},
		itxn.Payment{Amount: algo, Receiver: poolAddress, Fee: 0},
		itxn.ApplicationCall{
			ApplicationID: poolApplication, ApplicationArgs: []bytes{"add_liquidity", "flexible", Itob(0)},
			Assets: []uint64{poolToken}, Accounts: []address{poolAddress}, Fee: 0,
		},
	)
	totalSpent += algo + pendingCost
	pendingCost = 0
}

// mine spends on fees what the reward for this turn is worth in algo, and puts
// the ORA of earlier turns into the pool if its price is near the median.
func mine() {
	Assert(totalDeposited > 0, errNobody)
	newTurn := global.Round/5*5 != mined("block")
	current := miner("current_miner")
	Assert(newTurn || app.Address != current, errWinning)

	// The first call brings budget, and the numbers of this turn.
	fee, calls := global.MinTxnFee, 3
	if newTurn {
		fee += global.MinTxnFee
		calls++
	}
	dig(fee)
	pendingCost += fee

	price := updatePrice()
	median := BigBytes(BoxExtract(history, 64, 16))
	best := price
	if median <= price {
		best = median
	}
	reward := mined("miner_reward")
	worth := Narrow[uint64](Big(marketRateBps) * Big(reward) * best / (Big(points) * BigBytes(perUnit)))

	last := miner("last_miner")
	lastEffort := mined("last_miner_effort")
	effort, found := OtherLocal[uint64](miningApplication, app.Address, "effort")
	Assert(found, errMining)
	if last == app.Address {
		effort -= lastEffort
	}

	left := 2 * global.MinTxnFee
	ora, _ := Holding(app.Address, miningToken, AssetBalance)
	near := ora > 0 && Big(95)*median/Big(100) < price && Big(105)*median/Big(100) > price
	if near {
		left += 5 * global.MinTxnFee
		calls += 5
	}
	if worth > effort+left {
		left = worth - effort
	}
	for left > 0 && calls < mostInner {
		calls++
		fee = min(left, baseTxnFee)
		if calls != mostInner && fee != left && left < global.MinTxnFee+fee {
			fee -= global.MinTxnFee
		}
		left -= fee
		pendingCost += fee
		dig(fee)
	}
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: global.MinTxnFee, Fee: 0})
	pendingCost += global.MinTxnFee
	if near {
		addLiquidity(ora, Narrow[uint64](Big(ora)*price/BigBytes(perUnit)))
	}
}

//tealgo:clear version-only
func Clear() {}
