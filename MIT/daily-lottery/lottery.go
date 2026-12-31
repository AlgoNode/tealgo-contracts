// SPDX-License-Identifier: MIT
// Derived from the Algorand Daily Lottery, Copyright (c) 2026 Algorand Daily
// Lottery.
// License: MIT, see the file LICENSE.
// Source: lottery_contract.py,
// github.com/algodailylottery/algo-daily-lottery-verification-public at
// adba5054366d9d4059dfd4504d79d4695d66173c.
// Changed on 2026-12-28: rewritten in TealGo.

// Package dailylottery is the Algorand Daily Lottery, mainnet application
// 3380359414. In each cycle players buy entries for one Algo each. When the
// cycle is over, the creator commits to a round to come, reveals the seed that
// the randomness beacon gives for it, and registers the sixteen winners found
// with that seed off chain. Each winner claims a prize. A caller names a method
// by its name, not by a selector.
//
//tealgo:app extra=1
package dailylottery

import "tealgo/ledger"
import "tealgo/tx"

const (
	beacon           = 1615566206 // the randomness beacon of mainnet
	commitmentOffset = 8
	revealWait       = 12
)

// Shares of the pot in units of 0.01 percent.
const (
	shareTier1       = 4000 // for one winner
	shareTier2       = 2000 // for five
	shareTier3       = 1500 // for ten
	shareEngineering = 500
	shareRollover    = 500
	shareHolders     = 1500
)

type DrawStatus uint64

const (
	None DrawStatus = iota
	Committed
	Revealed
)

var (
	ErrAsset      = errors.New("no asset")
	ErrMethod     = errors.New("no such method")
	ErrGroup      = errors.New("not a group of two")
	ErrPayment    = errors.New("not a payment")
	ErrReceiver   = errors.New("payment to somebody else")
	ErrSender     = errors.New("payment of somebody else")
	ErrAmount     = errors.New("not a multiple of the price")
	ErrNoEntries  = errors.New("no entries")
	ErrPaused     = errors.New("paused")
	ErrOver       = errors.New("cycle is over")
	ErrOptIn      = errors.New("has not opted in")
	ErrCreator    = errors.New("only the creator")
	ErrNotOver    = errors.New("cycle is not over")
	ErrPending    = errors.New("draw is pending")
	ErrCommitted  = errors.New("no committed draw")
	ErrFuture     = errors.New("round has not passed")
	ErrEarly      = errors.New("too early to reveal")
	ErrSeed       = errors.New("not a seed")
	ErrRevealed   = errors.New("no revealed draw")
	ErrLength     = errors.New("not sixteen winners")
	ErrRegistered = errors.New("winners are registered")
	ErrIndex      = errors.New("no such winner")
	ErrNoDraw     = errors.New("no winners for the cycle")
	ErrWinner     = errors.New("not the winner")
	ErrClaimed    = errors.New("already claimed")
	ErrNoPrize    = errors.New("no prize")
	ErrEntries    = errors.New("cycle has entries")
)

var cycleID = Global[uint64]("cycle_id")
var cycleStart = Global[uint64]("cycle_start")
var cycleEnd = Global[uint64]("cycle_end")
var cycleDuration = Global[uint64]("cycle_dur")
var pot = Global[uint64]("pot")
var entryPrice = Global[uint64]("entry_price")
var rolloverPool = Global[uint64]("rollover")
var lottAssetID = Global[uint64]("lott_id")
var isPaused = Global[uint64]("is_paused")
var totalEntries = Global[uint64]("total_entries")
var unclaimedPrizes = Global[uint64]("unclaimed")
var engineeringWallet = Global[address]("eng_wallet")
var lottDistWallet = Global[address]("lott_wallet")

// These two have the keys of earlier values that the program no longer needs.
var commitmentRound = Global[uint64]("lott_rate")
var drawStatus = Global[DrawStatus]("test_mode")

var entriesCurrent = Local[uint64]("entries_cur")
var entryStart = Local[uint64]("entry_start")
var totalLifetime = Local[uint64]("total_life")
var lastCycle = Local[uint64]("last_cycle")

// Winner is one of sixteen in the box of a cycle. Behind them are four bytes,
// where a bit is set for each claim. The bits of a byte count from the lowest.
type Winner struct {
	Who    address
	Tier   uint8
	Amount uint64
}

const winners = 16 * SizeOf[Winner]() // 656

func draw(cycle uint64) bytes { return "w" + Itob(cycle) }

//tealgo:router
func Approve() bool {
	if txn.ApplicationID == 0 {
		create(Btoi(txn.ApplicationArgs[0]))
		return true
	}
	switch txn.OnCompletion {
	case tx.ActionOptIn:
		entriesCurrent = 0
		entryStart = 0
		totalLifetime = 0
		lastCycle = 0
	case tx.ActionNoOp:
		call()
	case tx.ActionUpdateApplication, tx.ActionDeleteApplication:
		return txn.Sender == app.Creator
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func call() {
	switch txn.ApplicationArgs[0] {
	case "buy_entries":
		buyEntries()
	case "execute_draw_commit":
		commitDraw()
	case "execute_draw_reveal":
		revealDraw()
	case "register_winners":
		registerWinners()
	case "claim_prize":
		cycle := Btoi(txn.ApplicationArgs[1])
		claimPrize(cycle, Btoi(txn.ApplicationArgs[2]))
	case "admin_opt_in_asset":
		onlyCreator()
		itxn.Submit(itxn.AssetTransfer{Asset: lottAssetID, Amount: 0, Receiver: app.Address, Fee: itxn.DefaultFee()})
	case "end_empty_cycle":
		endEmptyCycle()
	default:
		panic(ErrMethod)
	}
}

func onlyCreator() { Assert(txn.Sender == app.Creator, ErrCreator) }

func create(lottAsset uint64) {
	Assert(lottAsset > 0, ErrAsset)
	cycleDuration = ledger.Day
	cycleID = 1
	cycleStart = global.LatestTimestamp
	cycleEnd = global.LatestTimestamp + ledger.Day
	pot = 0
	entryPrice = 1_000_000 // one Algo
	rolloverPool = 0
	lottAssetID = lottAsset
	isPaused = 0
	engineeringWallet = txn.Sender
	lottDistWallet = txn.Sender
	totalEntries = 0
	unclaimedPrizes = 0
	commitmentRound = 0
	drawStatus = None
}

// buyEntries takes the payment in front of the call and sends one LOTT for each
// entry.
func buyEntries() {
	Assert(global.GroupSize == 2, ErrGroup)
	paid := Group(txn.GroupIndex - 1)
	Assert(paid.TypeEnum == tx.KindPayment, ErrPayment)
	Assert(paid.Receiver == app.Address, ErrReceiver)
	Assert(paid.Sender == txn.Sender, ErrSender)
	count := paid.Amount / entryPrice
	Assert(paid.Amount == count*entryPrice, ErrAmount)
	Assert(count > 0, ErrNoEntries)
	Assert(isPaused == 0, ErrPaused)
	Assert(global.LatestTimestamp < cycleEnd, ErrOver)
	Assert(OptedIn(txn.Sender, app.ID), ErrOptIn)

	start := totalEntries
	cycle := cycleID
	totalEntries = start + count
	pot += paid.Amount

	// A creation can opt in too. It writes none of these four.
	current, first := count, start
	if lastCycle.GetOr(txn.Sender, 0) == cycle {
		current, first = entriesCurrent+count, entryStart
	}
	entriesCurrent = current
	entryStart = first
	totalLifetime = totalLifetime.GetOr(txn.Sender, 0) + count
	lastCycle = cycle
	itxn.Submit(itxn.AssetTransfer{Asset: lottAssetID, Amount: count, Receiver: txn.Sender, Fee: itxn.DefaultFee()})
	Log("ENTRY_PURCHASED:cycle=" + Itob(cycle) + ",start=" + Itob(start) + ",end=" + Itob(start+count-1))
}

// commitDraw is the first phase of a draw. It names a round to come.
func commitDraw() {
	onlyCreator()
	Assert(global.LatestTimestamp >= cycleEnd, ErrNotOver)
	Assert(totalEntries > 0, ErrNoEntries)
	Assert(isPaused == 0, ErrPaused)
	Assert(drawStatus == None, ErrPending)
	round := global.Round + commitmentOffset
	commitmentRound = round
	drawStatus = Committed
	Log("DRAW_COMMITTED:cycle=" + Itob(cycleID) + ",commitment_round=" + Itob(round))
}

// revealDraw is the second phase. It gets the seed, pays the two wallets,
// logs all that finds the winners and starts the next cycle.
func revealDraw() {
	onlyCreator()
	Assert(drawStatus == Committed, ErrCommitted)
	round := commitmentRound
	Assert(global.Round > round, ErrFuture)
	Assert(global.Round >= round+revealWait, ErrEarly)
	seed := beaconSeed(round)

	itxn.Submit(itxn.Payment{Receiver: engineeringWallet, Amount: share(shareEngineering), Fee: 0})
	itxn.Submit(itxn.Payment{Receiver: lottDistWallet, Amount: share(shareHolders), Fee: 0})
	tier1, tier2, tier3 := share(shareTier1), share(shareTier2), share(shareTier3)
	unclaimedPrizes += tier1 + tier2 + tier3
	drawStatus = Revealed
	Log("DRAW_REVEALED:cycle=" + Itob(cycleID) + ",pot=" + Itob(pot) + ",entries=" + Itob(totalEntries) +
		",commitment_round=" + Itob(round) + ",t1=" + Itob(tier1) + ",t2=" + Itob(tier2) + ",t3=" + Itob(tier3) +
		",seed=" + seed)

	cycleID++
	startCycle()
	totalEntries = 0
	pot = share(shareRollover)
	rolloverPool = share(shareRollover) // of the new pot
}

func share(part uint64) uint64 { return pot * part / 10_000 }

// beaconSeed is the last log of the beacon from the seventh byte on. Four bytes
// of a result and two for its length come before.
func beaconSeed(round uint64) bytes {
	itxn.Submit(itxn.ApplicationCall{
		ApplicationID:   beacon,
		ApplicationArgs: []bytes{Selector("get(uint64,byte[])byte[]"), Itob(round), "\x00\x00"},
		Fee:             0,
	})
	seed := InnerField(0, LastLog)[6:]
	Assert(len(seed) == 32, ErrSeed)
	return seed
}

func startCycle() {
	cycleStart = global.LatestTimestamp
	cycleEnd = global.LatestTimestamp + cycleDuration
}

func registerWinners() {
	onlyCreator()
	Assert(drawStatus == Revealed, ErrRevealed)
	cycle := Btoi(txn.ApplicationArgs[1])
	list := txn.ApplicationArgs[2]
	Assert(len(list) == winners, ErrLength)
	_, exists := BoxLen(draw(cycle))
	Assert(!exists, ErrRegistered)
	BoxPut(draw(cycle), list+"\x00\x00\x00\x00")
	drawStatus = None
	commitmentRound = 0
	Log("WINNERS_REGISTERED:cycle=" + Itob(cycle))
}

// claimPrize pays before it marks the claim. The box is written as a whole.
func claimPrize(cycle, index uint64) {
	Assert(index < 16, ErrIndex)
	list, exists := BoxGet(draw(cycle))
	Assert(exists, ErrNoDraw)
	won := Decode[Winner](Extract(list, index*SizeOf[Winner](), SizeOf[Winner]()))
	claims := list[winners : winners+4]
	bit := index ^ 7
	Assert(txn.Sender == won.Who, ErrWinner)
	Assert(GetBit(claims, bit) == 0, ErrClaimed)
	Assert(won.Amount > 0, ErrNoPrize)
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: won.Amount, Fee: itxn.DefaultFee()})
	BoxPut(draw(cycle), list[:winners]+SetBit(claims, bit, 1))
	unclaimedPrizes -= won.Amount
	Log("PRIZE_CLAIMED:cycle=" + Itob(cycle) + ",winner=" + AddressBytes(txn.Sender) +
		",tier=" + Itob(uint64(won.Tier)) + ",amount=" + Itob(won.Amount))
}

func endEmptyCycle() {
	onlyCreator()
	Assert(totalEntries == 0, ErrEntries)
	Assert(global.LatestTimestamp >= cycleEnd, ErrNotOver)
	cycleID++
	totalEntries = 0
	startCycle()
}
