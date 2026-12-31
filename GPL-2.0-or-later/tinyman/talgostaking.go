// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Liquid Staking Contracts, (c) 2024 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-staking.
// On its change date, 2026-12-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/talgo_staking/talgo_staking_approval.tl and
// talgo_staking_clear_state.tl, github.com/tinymanorg/tinyman-consensus-staking
// at a4a1035693c4a7c51866d77b1996f5c100c80b28.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package talgostaking pays TINY to those who stake their tALGO. Two are on
// mainnet. The rewards of a period fall evenly on its seconds and on all staked
// units. Who stakes gets the same amount of stALGO, which cannot be moved, and
// needs some voting power in the Vault of Tinyman Governance. A caller names a
// method by its name, not by a selector.
//
//tealgo:app global=16,16 extra=1
package talgostaking

import "tealgo/tx"

const (
	// As many units as there are of Algo.
	totalSupply = 10_000_000_000_000_000

	// perUnit scales the rewards of one unit. The rate has a limit, so that rate
	// times perUnit fits in 64 bits.
	perUnit = 1_000_000_000
	maxRate = 18_446_744_073

	maxUint64 = 18_446_744_073_709_551_615
)

// The first bytes of two events. Go has no type with the name init, and the
// data of user_state(address,uint64,uint64,uint64,uint64) is the user and the
// box.
const (
	initEvent = "\x93\x4a\x0b\x07"
	userEvent = "\x7c\x2c\x09\x63"
)

var (
	ErrAction      = errors.New("wrong action")
	ErrCreated     = errors.New("already created")
	ErrMethod      = errors.New("no such method")
	ErrManager     = errors.New("only the manager")
	ErrProposed    = errors.New("only the proposed manager")
	ErrInitialized = errors.New("already initialized")
	ErrAmount      = errors.New("amount is zero")
	ErrEnd         = errors.New("end is not in the future")
	ErrRate        = errors.New("rate is too high")
	ErrBalance     = errors.New("not enough TINY for all rewards")
	ErrEnded       = errors.New("rate has ended, apply the change first")
	ErrPast        = errors.New("time is in the past")
	ErrType        = errors.New("not an asset transfer")
	ErrReceiver    = errors.New("sent to somebody else")
	ErrPaid        = errors.New("other amount sent")
	ErrAsset       = errors.New("other asset")
	ErrPower       = errors.New("not enough voting power")
	ErrUser        = errors.New("never had a stake")
	ErrStake       = errors.New("more than the stake")
)

var vaultAppID = Global[uint64]("vault_app_id")
var tinyAssetID = Global[uint64]("tiny_asset_id")
var talgoAssetID = Global[uint64]("talgo_asset_id")
var stalgoAssetID = Global[uint64]("stalgo_asset_id")

var totalRewardAmountSum = Global[uint64]("total_reward_amount_sum")
var totalClaimedRewardAmount = Global[uint64]("total_claimed_reward_amount")
var currentRewardRatePerTime = Global[uint64]("current_reward_rate_per_time")
var currentRewardRateEnd = Global[uint64]("current_reward_rate_per_time_end_timestamp")
var accumulatedRewardsPerUnit = Global[uint64]("accumulated_rewards_per_unit")

var tinyPowerThreshold = Global[uint64]("tiny_power_threshold")
var lastUpdateTimestamp = Global[uint64]("last_update_timestamp")
var totalStakedAmount = Global[uint64]("total_staked_amount")
var totalStakerCount = Global[uint64]("total_staker_count")

var proposedManager = Global[bytes]("proposed_manager")
var manager = Global[address]("manager")

type UserState struct {
	StakedAmount       uint64
	RewardsPerUnit     uint64 // that are in AccumulatedRewards
	AccumulatedRewards uint64
	Timestamp          uint64
}

var users = BoxMap[address, UserState]("")

// Events have the names of the original.
type create_application struct {
	TalgoAssetID uint64
	TinyAssetID  uint64
	VaultAppID   uint64
	Manager      address
}

type propose_manager struct{ NewManager address }

type accept_manager struct{ NewManager address }

type set_tiny_power_threshold struct{ Threshold uint64 }

type set_reward_rate struct {
	TotalRewardAmount uint64
	Start             uint64
	End               uint64
	RatePerTime       uint64
}

type apply_rate_change struct{ RatePerTime uint64 }

type state struct {
	Timestamp      uint64
	RatePerTime    uint64
	RewardsPerUnit uint64
	TotalStaked    uint64
}

type increase_stake struct{ Amount uint64 }

type decrease_stake struct{ Amount uint64 }

type claim_rewards struct{ Amount uint64 }

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication(number(1), number(2), number(3), who(4))
	case "init":
		called()
		initialize()
	case "propose_manager":
		called()
		next := who(1)
		onlyManager()
		proposedManager = AddressBytes(next)
		Emit(propose_manager{NewManager: next})
	case "accept_manager":
		called()
		Assert(AddressBytes(txn.Sender) == proposedManager, ErrProposed)
		manager = txn.Sender
		proposedManager = ""
		Emit(accept_manager{NewManager: txn.Sender})
	case "set_tiny_power_threshold":
		called()
		threshold := number(1)
		onlyManager()
		tinyPowerThreshold = threshold
		Emit(set_tiny_power_threshold{Threshold: threshold})
	case "set_reward_rate":
		called()
		setRewardRate(number(1), number(2))
	case "apply_rate_change":
		called()
		applyRateChange()
	case "update_state":
		called()
		updateState(global.LatestTimestamp)
		logState()
	case "increase_stake":
		called()
		increaseStake(number(1))
	case "decrease_stake":
		called()
		decreaseStake(number(1))
	case "claim_rewards":
		called()
		claimRewards()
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

func createApplication(talgo, tiny, vault uint64, by address) {
	talgoAssetID = talgo
	tinyAssetID = tiny
	vaultAppID = vault
	manager = by
	tinyPowerThreshold = 500_000_000

	currentRewardRatePerTime = 0
	currentRewardRateEnd = maxUint64
	totalClaimedRewardAmount = 0
	Emit(create_application{TalgoAssetID: talgo, TinyAssetID: tiny, VaultAppID: vault, Manager: by})
}

// initialize makes stALGO, whose holdings are frozen from the start.
func initialize() {
	onlyManager()
	Assert(stalgoAssetID.GetOr(0) == 0, ErrInitialized)
	send(tinyAssetID, 0, app.Address)
	send(talgoAssetID, 0, app.Address)

	itxn.Submit(itxn.AssetConfig{Sender: app.Address, UnitName: "STALGO", Name: "Staked tALGO", Total: totalSupply, Decimals: 6,
		URL: "https://tinyman.org", Reserve: app.Address, Clawback: app.Address, Freeze: app.Address, DefaultFrozen: true, Fee: 0})
	token := InnerField(0, CreatedAssetID)
	stalgoAssetID = token
	Log(initEvent + Itob(token))
}

// setRewardRate gives an amount for the time from now to the end. What the
// last rate has not paid yet is free again.
func setRewardRate(amount, end uint64) {
	onlyManager()
	Assert(amount != 0, ErrAmount)
	now := global.LatestTimestamp
	Assert(end > now, ErrEnd)
	updateState(now)

	perTime := amount / (end - now)
	Assert(perTime <= maxRate, ErrRate)

	sum := totalRewardAmountSum.GetOr(0)
	claimed := totalClaimedRewardAmount
	if last := currentRewardRateEnd; now < last {
		sum -= currentRewardRatePerTime * (last - now)
	}
	sum += amount
	needed := sum - claimed
	held, _ := Holding(app.Address, tinyAssetID, AssetBalance)
	Assert(held >= needed, ErrBalance)

	totalRewardAmountSum = sum
	currentRewardRatePerTime = perTime
	currentRewardRateEnd = end
	Emit(state{Timestamp: now, RatePerTime: perTime, RewardsPerUnit: accumulatedRewardsPerUnit.GetOr(0), TotalStaked: totalStakedAmount.GetOr(0)})
	Emit(set_reward_rate{TotalRewardAmount: amount, Start: now, End: end, RatePerTime: perTime})
}

// applyRateChange ends a rate whose time is over. Before that it does nothing.
func applyRateChange() {
	end := currentRewardRateEnd.GetOr(0)
	if global.LatestTimestamp <= end {
		return
	}
	updateState(end)
	currentRewardRateEnd = maxUint64
	currentRewardRatePerTime = 0
	Emit(state{Timestamp: end, RatePerTime: 0, RewardsPerUnit: accumulatedRewardsPerUnit.GetOr(0), TotalStaked: totalStakedAmount.GetOr(0)})
	Emit(apply_rate_change{RatePerTime: 0})
}

// updateState adds the rewards of one unit since the last time.
func updateState(timestamp uint64) {
	last := lastUpdateTimestamp.GetOr(0)
	staked := totalStakedAmount.GetOr(0)
	Assert(timestamp <= currentRewardRateEnd.GetOr(0), ErrEnded)
	perTime := currentRewardRatePerTime.GetOr(0)
	Assert(last <= timestamp, ErrPast)
	if staked != 0 {
		accumulatedRewardsPerUnit = accumulatedRewardsPerUnit.GetOr(0) + perTime*perUnit/staked*(timestamp-last)
	}
	lastUpdateTimestamp = timestamp
}

func logState() {
	Emit(state{Timestamp: global.LatestTimestamp, RatePerTime: currentRewardRatePerTime, RewardsPerUnit: accumulatedRewardsPerUnit.GetOr(0), TotalStaked: totalStakedAmount.GetOr(0)})
}

// updateUserState comes after updateState.
func updateUserState(user address) {
	total := accumulatedRewardsPerUnit.GetOr(0)
	row := users[user]
	rewards := MulDiv(row.StakedAmount, total-row.RewardsPerUnit, perUnit)
	users.Part(user).AccumulatedRewards = row.AccumulatedRewards + rewards
	users.Part(user).RewardsPerUnit = total
	users.Part(user).Timestamp = global.LatestTimestamp
}

func logUser(user address) { Log(userEvent + AddressBytes(user) + Encode(users[user])) }

func increaseStake(amount uint64) {
	user := txn.Sender
	_ = users.Create(user)
	Assert(amount > 0, ErrAmount)
	updateState(global.LatestTimestamp)
	updateUserState(user)

	before := txn.GroupIndex - 1
	Assert(Group(before).TypeEnum == tx.KindAssetTransfer, ErrType)
	Assert(Group(before).AssetReceiver == app.Address, ErrReceiver)
	Assert(Group(before).AssetAmount == amount, ErrPaid)
	Assert(Group(before).XferAsset == talgoAssetID, ErrAsset)

	staked := users.Part(user).StakedAmount
	if staked == 0 {
		needsPower(user)
		totalStakerCount = totalStakerCount.GetOr(0) + 1
	}
	users.Part(user).StakedAmount = staked + amount
	itxn.Submit(itxn.AssetTransfer{Sender: app.Address, AssetSender: app.Address, Receiver: user, Amount: amount, Asset: stalgoAssetID.GetOr(0), Fee: 0})
	totalStakedAmount = totalStakedAmount.GetOr(0) + amount

	logState()
	logUser(user)
	Emit(increase_stake{Amount: amount})
}

func decreaseStake(amount uint64) {
	user := txn.Sender
	Assert(users.Exists(user), ErrUser)
	updateState(global.LatestTimestamp)
	updateUserState(user)

	staked := users.Part(user).StakedAmount
	Assert(amount > 0, ErrAmount)
	Assert(amount <= staked, ErrStake)
	staked -= amount
	users.Part(user).StakedAmount = staked
	itxn.Submit(itxn.AssetTransfer{Sender: app.Address, AssetSender: user, Receiver: app.Address, Amount: amount, Asset: stalgoAssetID, Fee: 0})
	send(talgoAssetID, amount, user)
	if staked == 0 {
		totalStakerCount -= 1
	}
	totalStakedAmount -= amount

	logState()
	logUser(user)
	Emit(decrease_stake{Amount: amount})
}

func claimRewards() {
	user := txn.Sender
	Assert(users.Exists(user), ErrUser)
	updateState(global.LatestTimestamp)
	updateUserState(user)

	amount := users.Part(user).AccumulatedRewards
	if amount != 0 {
		needsPower(user)
		totalClaimedRewardAmount += amount
		send(tinyAssetID, amount, user)
		users.Part(user).AccumulatedRewards = 0
	}

	logState()
	logUser(user)
	Emit(claim_rewards{Amount: amount})
}

func needsPower(user address) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_tiny_power_of", AddressBytes(user)}, Fee: 0})
	power := ExtractUint64(InnerField(0, LastLog), 4)
	Assert(power >= tinyPowerThreshold, ErrPower)
}

func send(token, amount uint64, receiver address) {
	itxn.Submit(itxn.AssetTransfer{Sender: app.Address, Receiver: receiver, Amount: amount, Asset: token, Fee: 0})
}
