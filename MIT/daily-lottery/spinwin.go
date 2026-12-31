// SPDX-License-Identifier: MIT
// Derived from the Algorand Daily Lottery, Copyright (c) 2026 Algorand Daily
// Lottery.
// License: MIT, see the file LICENSE.
// Source: spinwin_contract.py,
// github.com/algodailylottery/algo-daily-lottery-verification-public at
// 1c8d4096f734eb2a12134bc61a60613658f8eabd.
// Changed on 2026-12-28: rewritten in TealGo.

// Package dailyspinwin is the Spin & Win of the Algorand Daily Lottery, a
// program that mainnet application 3592214441 has had. A player pays a stake, a
// share of the pot, and commits to a round to come. The creator then reveals
// the seed that the randomness beacon gives for that round. It picks one of 38
// segments of a wheel, whose color says what the player wins. One spin is open
// at a time. A caller names a method by its name, not by a selector.
//
//tealgo:app extra=1
package dailyspinwin

import "tealgo/tx"

const (
	segments   = 38
	revealWait = 4
	// 10 percent of the stake in LOTT, which has no decimals.
	stakePerLott = 10_000_000
)

// Shares of the pot in units of 0.01 percent.
const (
	shareGreen    = 1000
	shareBlue     = 1800
	shareGold     = 4500
	shareRollover = 4500 // stays after gold
	shareHolders  = 500  // the last two are paid after gold only
	sharePlatform = 500
)

type SpinState uint64

const (
	Idle SpinState = iota
	Committed
)

type Color uint64

const (
	Black Color = iota
	Green
	Blue
	Gold
)

var (
	ErrAction    = errors.New("wrong action")
	ErrMethod    = errors.New("no such method")
	ErrAsset     = errors.New("no asset")
	ErrBeacon    = errors.New("no beacon")
	ErrCreator   = errors.New("only the creator")
	ErrGroup     = errors.New("not a group of two")
	ErrPayment   = errors.New("not a payment")
	ErrReceiver  = errors.New("payment to somebody else")
	ErrSender    = errors.New("payment of somebody else")
	ErrNothing   = errors.New("no amount")
	ErrSpinning  = errors.New("a spin is open")
	ErrNoSpin    = errors.New("no spin is open")
	ErrTier      = errors.New("no such tier")
	ErrColored   = errors.New("no black segment")
	ErrColorless = errors.New("no colored segment")
	ErrBalance   = errors.New("more than the excess")
	ErrFast      = errors.New("expires too early")
	ErrSlow      = errors.New("expires too late")
	ErrShare     = errors.New("no share of the pot")
	ErrHalf      = errors.New("more than half of the pot")
	ErrLeast     = errors.New("least stake is too small")
	ErrMost      = errors.New("highest stake is below the least")
	ErrTooMuch   = errors.New("highest stake is too large")
	ErrPaused    = errors.New("paused")
	ErrNoPower   = errors.New("no power")
	ErrPower     = errors.New("too much power")
	ErrPot       = errors.New("pot is too small")
	ErrStake     = errors.New("not the stake")
	ErrFuture    = errors.New("round has not passed")
	ErrEarly     = errors.New("too early to reveal")
	ErrSeed      = errors.New("not a seed")
	ErrOpen      = errors.New("spin has not expired")
)

var pot = Global[uint64]("pot")

var spinState = Global[SpinState]("spin_state")
var commitRound = Global[uint64]("commit_round")
var spinTier = Global[uint64]("spin_tier")
var spinStake = Global[uint64]("spin_stake")
var spinRound = Global[uint64]("spin_round")
var spinPower = Global[uint64]("spin_power")
var spinner = Global[address]("spinner")

var totalSpins = Global[uint64]("total_spins")
var totalWon = Global[uint64]("total_won")
var totalJackpots = Global[uint64]("total_jackpots")

var isPaused = Global[uint64]("is_paused")
var lottAssetID = Global[uint64]("lott_id")
var beaconAppID = Global[uint64]("beacon_id")
var engineeringWallet = Global[address]("eng_wallet")
var lottDistWallet = Global[address]("lott_wallet")
var expireRounds = Global[uint64]("expire_rounds")

// The pot that a tier needs, and its stake as a share of the pot.
var minPotT1 = Global[uint64]("min_pot_t1")
var minPotT2 = Global[uint64]("min_pot_t2")
var minPotT3 = Global[uint64]("min_pot_t3")
var pctT1 = Global[uint64]("pct_t1")
var pctT2 = Global[uint64]("pct_t2")
var pctT3 = Global[uint64]("pct_t3")
var minStake = Global[uint64]("min_stake")
var maxStake = Global[uint64]("max_stake")

//tealgo:router
func Approve() bool {
	if txn.ApplicationID == 0 {
		create()
		return true
	}
	switch txn.OnCompletion {
	case tx.ActionNoOp:
		call()
	case tx.ActionUpdateApplication, tx.ActionDeleteApplication:
		return txn.Sender == app.Creator
	default:
		panic(ErrAction)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func call() {
	switch txn.ApplicationArgs[0] {
	case "spin_commit":
		commitSpin()
	case "spin_reveal":
		revealSpin()
	case "expire_spin":
		expireSpin()
	case "seed_pot":
		seedPot()
	case "setup_tier_boxes":
		onlyCreator()
		BoxPut("t1", "\x01\x01\x01\x00")
		BoxPut("t2", "\x02\x02\x02\x00")
		BoxPut("t3", "\x04\x04\x04\x00")
		Log("TIER_BOXES_CREATED")
	case "update_tier_config":
		updateTierConfig()
	case "update_min_pot":
		updateMinPot()
	case "update_expire_rounds":
		onlyCreator()
		rounds := number(1)
		Assert(rounds >= 20, ErrFast)
		Assert(rounds <= 500, ErrSlow)
		expireRounds = rounds
	case "set_wallets":
		onlyCreator()
		engineeringWallet = txn.Accounts[1]
		lottDistWallet = txn.Accounts[2]
	case "admin_opt_in_asset":
		onlyCreator()
		itxn.Submit(itxn.AssetTransfer{Asset: lottAssetID, Amount: 0, Receiver: app.Address, Fee: itxn.DefaultFee()})
	case "withdraw_excess":
		withdrawExcess()
	case "update_stake_config":
		updateStakeConfig()
	case "pause":
		onlyCreator()
		isPaused = 1
		Log("GAME_PAUSED")
	case "unpause":
		onlyCreator()
		isPaused = 0
		Log("GAME_UNPAUSED")
	default:
		panic(ErrMethod)
	}
}

func onlyCreator() { Assert(txn.Sender == app.Creator, ErrCreator) }

func onlyIdle() { Assert(spinState == Idle, ErrSpinning) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func tierNumber() uint64 {
	tier := number(1)
	Assert(tier >= 1 && tier <= 3, ErrTier)
	return tier
}

// low is the last byte of a number.
func low(n uint64) bytes { return Itob(n)[7:] }

func share(part uint64) uint64 { return pot * part / 10_000 }

// send costs nothing here. The caller pays all fees.
func send(to address, amount uint64) {
	itxn.Submit(itxn.Payment{Receiver: to, Amount: amount, Fee: 0})
}

// paid is the amount of the payment in front of the call.
func paid() uint64 {
	Assert(global.GroupSize == 2, ErrGroup)
	before := Group(txn.GroupIndex - 1)
	Assert(before.TypeEnum == tx.KindPayment, ErrPayment)
	Assert(before.Receiver == app.Address, ErrReceiver)
	Assert(before.Sender == txn.Sender, ErrSender)
	return before.Amount
}

func create() {
	lottAsset := number(0)
	Assert(lottAsset > 0, ErrAsset)
	beacon := number(1)
	Assert(beacon > 0, ErrBeacon)
	pot = 0
	spinState = Idle
	commitRound = 0
	spinTier = 0
	spinStake = 0
	spinRound = 0
	spinPower = 0
	spinner = Zero()
	totalSpins = 0
	totalWon = 0
	totalJackpots = 0
	isPaused = 0
	lottAssetID = lottAsset
	beaconAppID = beacon
	engineeringWallet = txn.Sender
	lottDistWallet = txn.Sender
	minPotT1 = 500_000_000 // 500 Algo
	minPotT2 = 1_000_000_000
	minPotT3 = 2_000_000_000
	expireRounds = 100
	pctT1 = 300 // 3 percent
	pctT2 = 600
	pctT3 = 1200
	minStake = 100_000
	maxStake = 1_000_000_000
}

// tierBox has the numbers of green, blue and gold segments and a zero.
func tierBox(tier uint64) bytes {
	switch tier {
	case 1:
		return "t1"
	case 2:
		return "t2"
	}
	return "t3"
}

func updateTierConfig() {
	onlyCreator()
	onlyIdle()
	tier := tierNumber()
	green := number(2)
	blue := number(3)
	colored := green + blue
	gold := number(4)
	colored += gold
	Assert(colored < segments, ErrColored)
	Assert(colored > 0, ErrColorless)
	BoxPut(tierBox(tier), low(green)+low(blue)+low(gold)+"\x00")
	Log("TIER_UPDATED:tier=" + Itob(tier) + ",green=" + Itob(green) + ",blue=" + Itob(blue) + ",gold=" + Itob(gold))
}

func minPot(tier uint64) uint64 {
	switch tier {
	case 1:
		return minPotT1
	case 2:
		return minPotT2
	}
	return minPotT3
}

func updateMinPot() {
	onlyCreator()
	tier := tierNumber()
	least := number(2)
	Assert(least > 0, ErrNothing)
	switch tier {
	case 1:
		minPotT1 = least
	case 2:
		minPotT2 = least
	default:
		minPotT3 = least
	}
}

func stakeShare(tier uint64) uint64 {
	switch tier {
	case 1:
		return pctT1
	case 2:
		return pctT2
	}
	return pctT3
}

func updateStakeConfig() {
	onlyCreator()
	onlyIdle()
	pct1, pct2, pct3 := stakeArgument(1), stakeArgument(2), stakeArgument(3)
	least := number(4)
	Assert(least >= 1000, ErrLeast)
	most := number(5)
	Assert(most >= least, ErrMost)
	Assert(most <= 10_000_000_000, ErrTooMuch)
	pctT1 = pct1
	pctT2 = pct2
	pctT3 = pct3
	minStake = least
	maxStake = most
	Log("STAKE_CONFIG_UPDATED:pct_t1=" + Itob(pct1) + ",pct_t2=" + Itob(pct2) + ",pct_t3=" + Itob(pct3) +
		",min=" + Itob(least) + ",max=" + Itob(most))
}

func stakeArgument(i uint64) uint64 {
	pct := number(i)
	Assert(pct >= 1, ErrShare)
	Assert(pct <= 5000, ErrHalf)
	return pct
}

// The log of seedPot reads the pot after the payment is in it.
func seedPot() {
	onlyCreator()
	amount := paid()
	Assert(amount > 0, ErrNothing)
	pot += amount
	Log("POT_SEEDED:amount=" + Itob(amount) + ",pot=" + Itob(pot+amount))
}

// withdrawExcess leaves the pot and one Algo.
func withdrawExcess() {
	onlyCreator()
	onlyIdle()
	amount := number(1)
	Assert(amount > 0, ErrNothing)
	Assert(Balance(app.Address)-amount >= pot+1_000_000, ErrBalance)
	send(txn.Sender, amount)
}

// commitSpin is the first phase of a spin. The player pays the stake, picks the
// round of the seed and gets LOTT.
func commitSpin() {
	Assert(isPaused == 0, ErrPaused)
	tier := tierNumber()
	power := number(2)
	Assert(power >= 1, ErrNoPower)
	Assert(power <= 8, ErrPower)
	Assert(pot >= minPot(tier), ErrPot)
	stake := min(max(share(stakeShare(tier)), minStake), maxStake) / 1000 * 1000
	Assert(paid() == stake, ErrStake)
	onlyIdle()
	round := global.Round + power
	id := totalSpins + 1

	spinState = Committed
	spinner = txn.Sender
	spinTier = tier
	spinStake = stake
	spinRound = global.Round
	spinPower = power
	commitRound = round
	itxn.Submit(itxn.AssetTransfer{Asset: lottAssetID, Amount: stake / stakePerLott, Receiver: txn.Sender, Fee: 0})
	Log("SPIN_STARTED:spinner=" + AddressBytes(txn.Sender) + ",tier=" + Itob(tier) + ",stake=" + Itob(stake) +
		",power=" + Itob(power) + ",commit_round=" + Itob(round) + ",spin_id=" + Itob(id))
}

// revealSpin is the second phase. The stake goes to the pot in any case.
func revealSpin() {
	onlyCreator()
	Assert(spinState == Committed, ErrNoSpin)
	round := commitRound
	Assert(global.Round > round, ErrFuture)
	Assert(global.Round >= round+revealWait, ErrEarly)
	tier := spinTier
	seed := beaconSeed(round)
	segment := ExtractUint64(seed, 0) % segments
	color := colorOf(segment, BoxExtract(tierBox(tier), 0, 4))

	var payout, holders, platform, rest uint64
	switch color {
	case Black:
		rest = pot
	case Green:
		payout = share(shareGreen)
		rest = pot - payout
	case Blue:
		payout = share(shareBlue)
		rest = pot - payout
	default:
		payout = share(shareGold)
		holders = share(shareHolders)
		platform = share(sharePlatform)
		rest = share(shareRollover)
	}
	rest += spinStake
	pot = rest
	if payout > 0 {
		send(spinner, payout)
	}
	if color == Gold {
		send(lottDistWallet, holders)
		send(engineeringWallet, platform)
	}

	id := totalSpins + 1
	totalSpins = id
	if payout > 0 {
		totalWon += payout
	}
	if color == Gold {
		totalJackpots++
	}
	release()
	Log("SPIN_REVEALED:spinner=" + AddressBytes(spinner) + ",spin_id=" + Itob(id) + ",tier=" + Itob(tier) +
		",segment=" + Itob(segment) + ",color=" + Itob(uint64(color)) + ",payout=" + Itob(payout) +
		",pot_after=" + Itob(rest) + ",seed=" + seed)
}

// colorOf counts from the gold segments up to the black ones.
func colorOf(segment uint64, counts bytes) Color {
	gold := ByteAt(counts, 2)
	blue := gold + ByteAt(counts, 1)
	switch {
	case segment < gold:
		return Gold
	case segment < blue:
		return Blue
	case segment < blue+ByteAt(counts, 0):
		return Green
	}
	return Black
}

// beaconSeed is the last log of the beacon from the seventh byte on. Four bytes
// of a result and two for its length come before.
func beaconSeed(round uint64) bytes {
	itxn.Submit(itxn.ApplicationCall{
		ApplicationID:   beaconAppID,
		ApplicationArgs: []bytes{Selector("get(uint64,byte[])byte[]"), Itob(round), "\x00\x00"},
		Fee:             0,
	})
	seed := InnerField(0, LastLog)[6:]
	Assert(len(seed) == 32, ErrSeed)
	return seed
}

// expireSpin is for everybody. The stake stays in the pot.
func expireSpin() {
	Assert(spinState == Committed, ErrNoSpin)
	Assert(global.Round > spinRound+expireRounds, ErrOpen)
	stake := spinStake
	pot += stake
	id := totalSpins + 1
	totalSpins = id
	release()
	Log("SPIN_EXPIRED:spinner=" + AddressBytes(spinner) + ",spin_id=" + Itob(id) + ",forfeit=" + Itob(stake))
}

// release makes room for the next spin. Both logs read the spinner after it.
func release() {
	spinState = Idle
	spinner = Zero()
	commitRound = 0
	spinTier = 0
	spinStake = 0
	spinRound = 0
	spinPower = 0
}
