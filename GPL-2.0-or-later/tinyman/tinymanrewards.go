// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Governance Contracts, (c) 2024 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-governance.
// On its change date, 2026-08-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/rewards/rewards_approval.tl and rewards_clear_state.tl,
// github.com/tinymanorg/tinyman-governance at e71136f167c6bf29d00e40f1c87d8cbdd5299033.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package tinymanrewards is the Rewards application of Tinyman Governance,
// mainnet application 2200608153. Each week has an amount of TINY that the
// accounts share by the voting power they had, summed over the week. The Vault
// knows that power. A caller names a method by its name, not by a selector.
//
//tealgo:app extra=1
package tinymanrewards

import "tealgo/ledger"
import "tealgo/tx"

const (
	result = "\x15\x1f\x7c\x75"
	// The first bytes of the hash of claim_rewards(address,uint64,uint64,uint64,
	// uint64[]). The list has its length but no offset, unlike ARC-4 wants, so
	// this event is no record.
	claimEvent = "\x4f\xe9\x10\x13"
)

const (
	periodsInBox = 42
	historyInBox = 16
	claimsInBox  = 8096
)

var (
	ErrAction         = errors.New("wrong action")
	ErrCreated        = errors.New("already created")
	ErrMethod         = errors.New("no such method")
	ErrManager        = errors.New("only the manager")
	ErrRewardsManager = errors.New("only the rewards manager")
	ErrNotOver        = errors.New("period is not over")
	ErrNoPeriods      = errors.New("no periods to claim")
	ErrClaimed        = errors.New("already claimed")
	ErrInitialized    = errors.New("already initialized")
	ErrNotInitialized = errors.New("not initialized")
	ErrNoReward       = errors.New("no such reward amount")
	ErrFuture         = errors.New("period starts in the future")
	ErrTooLate        = errors.New("reward amount starts after the period")
	ErrReplaced       = errors.New("a later reward amount holds")
)

var tinyAssetID = Global[uint64]("tiny_asset_id")
var vaultAppID = Global[uint64]("vault_app_id")
var firstPeriodTimestamp = Global[uint64]("first_period_timestamp")
var rewardPeriodCount = Global[uint64]("reward_period_count")
var rewardHistoryCount = Global[uint64]("reward_history_count")
var manager = Global[address]("manager")
var rewardsManager = Global[address]("rewards_manager")

// RewardPeriod is a week that is over, with the power of all accounts in it.
type RewardPeriod struct {
	TotalRewardAmount         uint64
	TotalCumulativePowerDelta uint128
}

// RewardHistory is the amount for each week from a moment on.
type RewardHistory struct {
	Timestamp    uint64
	RewardAmount uint64
}

type ClaimSheet struct {
	Account address
	Box     uint64
}

var claims = BoxMap[ClaimSheet, [8096]bool]("c")
var periods = BoxMap[uint64, [42]RewardPeriod]("rp")
var history = BoxMap[uint64, [16]RewardHistory]("rh")

// Events have the names of the original.
type create_reward_period struct {
	Index                uint64
	TotalRewardAmount    uint64
	CumulativePowerDelta uint128
}

type reward_period struct {
	Index  uint64
	Amount uint64
	Delta  uint128
}

type reward_history struct {
	Index        uint64
	Timestamp    uint64
	RewardAmount uint64
}

type init struct {
	FirstPeriodTimestamp uint64
	RewardAmount         uint64
}

type set_reward_amount struct {
	Timestamp    uint64
	RewardAmount uint64
}

type set_manager struct{ NewManager address }

type set_rewards_manager struct{ NewRewardsManager address }

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication(number(1), number(2))
	case "update_application":
		Assert(txn.OnCompletion == tx.ActionUpdateApplication, ErrAction)
		onlyManager()
	case "claim_rewards":
		called()
		claimRewards(number(1), number(2), txn.ApplicationArgs[3])
	case "increase_budget":
		called()
		increaseBudget(number(1))
	case "create_reward_period":
		called()
		createRewardPeriod(txn.ApplicationArgs[1], txn.ApplicationArgs[2], number(3))
	case "set_reward_amount":
		called()
		setRewardAmount(number(1))
	case "get_box":
		called()
		data, _ := BoxGet(txn.ApplicationArgs[1])
		Log(result + Encode(data))
	case "set_manager":
		called()
		next := who(1)
		onlyManager()
		manager = next
		Emit(set_manager{NewManager: next})
	case "set_rewards_manager":
		called()
		next := who(1)
		onlyManager()
		rewardsManager = next
		Emit(set_rewards_manager{NewRewardsManager: next})
	case "init":
		called()
		initialize(number(1))
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func called() { Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func who(i uint64) address { return Decode[address](txn.ApplicationArgs[i]) }

func onlyManager() { Assert(txn.Sender == manager, ErrManager) }

func onlyRewardsManager() { Assert(txn.Sender == rewardsManager, ErrRewardsManager) }

func createApplication(token, vault uint64) {
	tinyAssetID = token
	vaultAppID = vault
	rewardPeriodCount = 0
	rewardHistoryCount = 0
	firstPeriodTimestamp = 0
	manager = txn.Sender
	rewardsManager = txn.Sender
}

// increaseBudget calls the Vault as often as the caller asks for. Each call
// brings opcode budget and lets the group read more of the boxes.
func increaseBudget(calls uint64) {
	for range calls {
		itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"increase_budget"}, Fee: 0})
	}
}

func createRewardPeriod(powerIndex1, powerIndex2 bytes, rewardIndex uint64) {
	index := rewardPeriodCount.GetOr(0) // absent if this call creates the application
	start := periodStart(index)
	end := start + ledger.Week
	Assert(end <= global.LatestTimestamp, ErrNotOver)

	delta := totalPowerDelta(start, end, powerIndex1, powerIndex2)
	amount := rewardAmount(start, rewardIndex)
	savePeriod(RewardPeriod{TotalRewardAmount: amount, TotalCumulativePowerDelta: delta})
	Emit(create_reward_period{Index: index, TotalRewardAmount: amount, CumulativePowerDelta: delta})
}

func claimRewards(first, count uint64, powerIndexes bytes) {
	user := txn.Sender
	Assert(count != 0, ErrNoPeriods)
	timestamp := periodStart(first)
	var total uint64
	var amounts bytes
	for i := range count {
		index := first + i
		claim(user, index)

		start := timestamp + i*ledger.Week
		delta := accountPowerDelta(user, start, start+ledger.Week, Extract(powerIndexes, i*8, 8), Extract(powerIndexes, (i+1)*8, 8))

		period := periods.Part(index / periodsInBox)[index%periodsInBox]
		amount := Narrow[uint64](Big(period.TotalRewardAmount) * Big(delta) / Big(period.TotalCumulativePowerDelta))
		amounts += Itob(amount)
		total += amount
	}
	tinyTransfer(total, user)
	Log(claimEvent + AddressBytes(user) + Itob(total) + Itob(first) + Itob(count) + Itob(count)[6:8] + amounts)
}

func initialize(amount uint64) {
	onlyRewardsManager()
	Assert(rewardHistoryCount == 0, ErrInitialized)
	first := global.LatestTimestamp/ledger.Week*ledger.Week + ledger.Week
	firstPeriodTimestamp = first
	saveHistory(RewardHistory{Timestamp: first, RewardAmount: amount})
	tinyTransfer(0, app.Address)
	Emit(init{FirstPeriodTimestamp: first, RewardAmount: amount})
}

func setRewardAmount(amount uint64) {
	onlyRewardsManager()
	Assert(rewardHistoryCount != 0, ErrNotInitialized)
	saveHistory(RewardHistory{Timestamp: global.LatestTimestamp, RewardAmount: amount})
	Emit(set_reward_amount{Timestamp: global.LatestTimestamp, RewardAmount: amount})
}

func savePeriod(period RewardPeriod) {
	index := rewardPeriodCount
	_ = periods.Create(index / periodsInBox)
	periods.Part(index / periodsInBox)[index%periodsInBox] = period
	Emit(reward_period{Index: index, Amount: period.TotalRewardAmount, Delta: period.TotalCumulativePowerDelta})
	rewardPeriodCount = index + 1
}

func saveHistory(entry RewardHistory) {
	index := rewardHistoryCount
	_ = history.Create(index / historyInBox)
	history.Part(index / historyInBox)[index%historyInBox] = entry
	Emit(reward_history{Index: index, Timestamp: entry.Timestamp, RewardAmount: entry.RewardAmount})
	rewardHistoryCount = index + 1
}

func rewardAmount(timestamp, index uint64) uint64 {
	Assert(index < rewardHistoryCount, ErrNoReward)
	Assert(timestamp <= global.LatestTimestamp, ErrFuture)
	entry := history.Part(index / historyInBox)[index%historyInBox]
	Assert(entry.Timestamp <= timestamp, ErrTooLate)
	if next := index + 1; next < rewardHistoryCount {
		Assert(timestamp < history.Part(next / historyInBox)[next%historyInBox].Timestamp, ErrReplaced)
	}
	return entry.RewardAmount
}

// claim marks a period as claimed by an account.
func claim(user address, period uint64) {
	sheet := ClaimSheet{Account: user, Box: period / claimsInBox}
	_ = claims.Create(sheet)
	Assert(!claims.Part(sheet)[period%claimsInBox], ErrClaimed)
	claims.Part(sheet)[period%claimsInBox] = true
}

// periodStart also works in a call that creates the application, where the
// first timestamp is absent.
func periodStart(index uint64) uint64 { return firstPeriodTimestamp.GetOr(0) + index*ledger.Week }

func accountPowerDelta(user address, from, to uint64, index1, index2 bytes) uint128 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_account_cumulative_power_delta", AddressBytes(user), Itob(from), Itob(to), index1, index2}, Fee: 0})
	return Decode[uint128](Extract(InnerField(0, LastLog), 4, 16))
}

func totalPowerDelta(from, to uint64, index1, index2 bytes) uint128 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_total_cumulative_power_delta", Itob(from), Itob(to), index1, index2}, Fee: 0})
	return Decode[uint128](Extract(InnerField(0, LastLog), 4, 16))
}

func tinyTransfer(amount uint64, receiver address) {
	itxn.Submit(itxn.AssetTransfer{Receiver: receiver, Amount: amount, Asset: tinyAssetID, Fee: 0})
}
