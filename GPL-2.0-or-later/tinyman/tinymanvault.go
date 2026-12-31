// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Governance Contracts, (c) 2024 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-governance.
// On its change date, 2026-08-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/vault/vault_approval.tl and vault_clear_state.tl,
// github.com/tinymanorg/tinyman-governance at e71136f167c6bf29d00e40f1c87d8cbdd5299033.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package tinymanvault is the Vault of Tinyman Governance, mainnet application
// 2200606875. An account locks TINY for up to four years and gets voting power,
// which falls to zero in a straight line until the lock ends. The Vault keeps
// the power of each account and of all together at every change, so that others
// can ask for the power at a time and for its sum over a time. A caller names a
// method by its name, not by a selector.
//
//tealgo:app extra=2
package tinymanvault

import "tealgo/ledger"
import "tealgo/tx"

const (
	result = "\x15\x1f\x7c\x75"

	maxLockTime            = 4 * 52 * ledger.Week
	minLockAmount          = 10_000_000
	minLockAmountIncrement = 10_000_000

	powersInBox = 21
	powerSize   = 48
)

// Slopes count in parts of 2^64.
const twoToThe64 uint128 = 1 << 64

var (
	ErrAction      = errors.New("wrong action")
	ErrCreated     = errors.New("already created")
	ErrMethod      = errors.New("no such method")
	ErrInitialized = errors.New("already initialized")
	ErrTransfer    = errors.New("no transfer before the call")
	ErrSender      = errors.New("transfer from somebody else")
	ErrType        = errors.New("not an asset transfer")
	ErrReceiver    = errors.New("transfer to somebody else")
	ErrAsset       = errors.New("not TINY")
	ErrAmount      = errors.New("amount is too small")
	ErrWeek        = errors.New("lock must end with a week")
	ErrShort       = errors.New("lock is too short")
	ErrLong        = errors.New("lock is too long")
	ErrLocked      = errors.New("lock exists")
	ErrNoLock      = errors.New("nothing is locked")
	ErrExpired     = errors.New("lock is over")
	ErrNotExpired  = errors.New("lock is not over")
	ErrNotReset    = errors.New("lock was not withdrawn")
	ErrFuture      = errors.New("time is in the future")
	ErrIndex       = errors.New("no such power")
	ErrEarly       = errors.New("power is later")
	ErrLate        = errors.New("a later power holds")
	ErrOtherWeek   = errors.New("power is of another week")
	ErrFirst       = errors.New("time is before the power")
	ErrAccount     = errors.New("no such account")
	ErrBoxes       = errors.New("one power must stay")
	ErrNoBox       = errors.New("no such box")
	ErrCheckpoints = errors.New("more checkpoints are needed first")
)

var tinyAssetID = Global[uint64]("tiny_asset_id")
var totalLockedAmount = Global[uint64]("total_locked_amount")
var totalPowerCount = Global[uint64]("total_power_count")
var lastTotalPowerTimestamp = Global[uint64]("last_total_power_timestamp")

type AccountState struct {
	LockedAmount      uint64
	LockEndTime       uint64
	PowerCount        uint64
	DeletedPowerCount uint64
}

// Power is that of an account or of all accounts, from Timestamp on. It falls
// by Slope each second. CumulativePower is the sum of all power before.
type Power struct {
	Bias            uint64
	Timestamp       uint64
	Slope           uint128
	CumulativePower uint128
}

var accountStates = BoxMap[address, AccountState]("")
var totalPowers = BoxMap[uint64, [21]Power]("tp")
var slopeChanges = BoxMap[uint64, uint128]("sc") // when a lock ends

// Events have the names of the original.
type create_lock struct {
	User         address
	LockedAmount uint64
	LockEndTime  uint64
}

type increase_lock_amount struct {
	User         address
	LockedAmount uint64
	LockEndTime  uint64
	AmountDelta  uint64
}

type extend_lock_end_time struct {
	User             address
	LockedAmount     uint64
	LockEndTime      uint64
	LockEndTimeDelta uint64
}

type withdraw struct {
	User   address
	Amount uint64
}

type delete_account_power_boxes struct {
	User          address
	BoxIndexStart uint64
	BoxCount      uint64
}

type delete_account_state struct {
	User          address
	BoxIndexStart uint64
	BoxCount      uint64
}

type slope_change struct {
	Timestamp uint64
	Slope     uint128
}

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		tinyAssetID = number(1)
		totalLockedAmount = 0
		totalPowerCount = 0
		lastTotalPowerTimestamp = 0
	case "increase_budget":
		called()
	case "create_lock":
		called()
		createLock(number(1))
	case "increase_lock_amount":
		called()
		increaseLockAmount()
	case "extend_lock_end_time":
		called()
		extendLockEndTime(number(1))
	case "create_checkpoints":
		called()
		createCheckpoints(false, 0, Big(0))
		Log("\x62\x72\x8a\x1a") // create_checkpoints()
	case "get_tiny_power_of":
		called()
		answer(Itob(tinyPowerOf(who())))
	case "get_tiny_power_of_at":
		called()
		answer(Itob(tinyPowerOfAt(who(), number(2), number(3))))
	case "get_total_tiny_power":
		called()
		answer(Itob(totalTinyPower()))
	case "get_total_tiny_power_at":
		called()
		answer(Itob(totalTinyPowerAt(number(1), number(2))))
	case "get_cumulative_power_of_at":
		called()
		answer(Encode(Narrow[uint128](cumulativePowerOfAt(who(), number(2), number(3)))))
	case "get_total_cumulative_power_at":
		called()
		answer(Encode(Narrow[uint128](totalCumulativePowerAt(number(1), number(2)))))
	case "get_account_cumulative_power_delta":
		called()
		answer(Encode(accountCumulativePowerDelta(who(), number(2), number(3), number(4), number(5))))
	case "get_total_cumulative_power_delta":
		called()
		answer(Encode(totalCumulativePowerDelta(number(1), number(2), number(3), number(4))))
	case "withdraw":
		called()
		withdrawLock()
	case "get_box":
		called()
		data, _ := BoxGet(txn.ApplicationArgs[1])
		answer(Encode(data))
	case "delete_account_power_boxes":
		called()
		deleteAccountPowerBoxes(number(1))
	case "delete_account_state":
		called()
		deleteAccountState()
	case "init":
		called()
		initialize()
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func called() { Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func who() address { return Decode[address](txn.ApplicationArgs[1]) }

func answer(b bytes) { Log(result + b) }

// initialize makes the first total power.
func initialize() {
	Assert(totalPowerCount.GetOr(0) == 0, ErrInitialized)
	saveTotalPower(0, global.LatestTimestamp, Big(0), Big(0))
	tinyTransfer(0, app.Address)
	Log("\x87\x07\xa1\xdb") // init()
}

// createLock is for accounts that never had a lock and for those that have
// withdrawn it.
func createLock(lockEndTime uint64) {
	user, now := txn.Sender, global.LatestTimestamp
	amount := receivedTinyAmount()
	Assert(amount >= minLockAmount, ErrAmount)
	Assert(lockEndTime%ledger.Week == 0, ErrWeek)
	Assert(lockEndTime >= now+4*ledger.Week, ErrShort)
	Assert(lockEndTime <= now+maxLockTime, ErrLong)

	_ = accountStates.Create(user)
	Assert(accountStates.Part(user).LockedAmount == 0, ErrLocked)
	accountStates.Part(user).LockedAmount = amount
	accountStates.Part(user).LockEndTime = lockEndTime
	index := addPower(user)

	slope := slopeOf(amount)
	bias := biasOf(slope, lockEndTime-now)
	var cumulative uint128
	if index != 0 {
		cumulative = accountPower(user, index-1).CumulativePower
	}
	saveAccountPower(user, index, Power{Bias: bias, Timestamp: now, Slope: Narrow[uint128](slope), CumulativePower: cumulative})

	createCheckpoints(true, bias, slope)
	addSlopeChange(lockEndTime, slope)
	totalLockedAmount += amount
	Emit(create_lock{User: user, LockedAmount: amount, LockEndTime: lockEndTime})
}

func increaseLockAmount() {
	user, now := txn.Sender, global.LatestTimestamp
	amount := receivedTinyAmount()
	Assert(amount >= minLockAmountIncrement, ErrAmount)

	state := accountStates[user]
	Assert(state.LockEndTime > now, ErrExpired)
	oldSlope := slopeOf(state.LockedAmount)
	state.LockedAmount += amount
	accountStates.Part(user).LockedAmount = state.LockedAmount
	index := addPower(user)

	slope := slopeOf(state.LockedAmount)
	slopeDelta := slope - oldSlope
	currentBias := biasOf(oldSlope, state.LockEndTime-now)
	bias := biasOf(slope, state.LockEndTime-now)
	biasDelta := bias - currentBias

	cumulative := accountPower(user, index-1).CumulativeAt(currentBias, now)
	saveAccountPower(user, index, Power{Bias: bias, Timestamp: now, Slope: Narrow[uint128](slope), CumulativePower: cumulative})

	createCheckpoints(true, biasDelta, slopeDelta)
	addSlopeChange(state.LockEndTime, slopeDelta)
	totalLockedAmount += amount
	Emit(increase_lock_amount{User: user, LockedAmount: state.LockedAmount, LockEndTime: state.LockEndTime, AmountDelta: amount})
}

func extendLockEndTime(lockEndTime uint64) {
	user, now := txn.Sender, global.LatestTimestamp
	state := accountStates[user]
	current := state.LockEndTime
	Assert(current > now, ErrExpired)
	Assert(lockEndTime%ledger.Week == 0, ErrWeek)
	Assert(lockEndTime <= now+maxLockTime, ErrLong)
	Assert(lockEndTime >= current+4*ledger.Week, ErrShort)

	index := addPower(user)
	accountStates.Part(user).LockEndTime = lockEndTime

	slope := slopeOf(state.LockedAmount)
	currentBias := biasOf(slope, current-now)
	bias := biasOf(slope, lockEndTime-now)
	biasDelta := bias - currentBias

	cumulative := accountPower(user, index-1).CumulativeAt(currentBias, now)
	saveAccountPower(user, index, Power{Bias: bias, Timestamp: now, Slope: Narrow[uint128](slope), CumulativePower: cumulative})

	createCheckpoints(true, biasDelta, Big(0))
	removeSlopeChange(current, slope)
	addSlopeChange(lockEndTime, slope)
	Emit(extend_lock_end_time{User: user, LockedAmount: state.LockedAmount, LockEndTime: lockEndTime, LockEndTimeDelta: lockEndTime - current})
}

// withdrawLock gives the TINY back and records that the power has gone.
func withdrawLock() {
	user := txn.Sender
	state := accountStates[user]
	amount := state.LockedAmount
	Assert(amount != 0, ErrNoLock)
	Assert(state.LockEndTime < global.LatestTimestamp, ErrNotExpired)

	index := addPower(user)
	cumulative := accountPower(user, index-1).CumulativeAt(0, state.LockEndTime)
	saveAccountPower(user, index, Power{Timestamp: state.LockEndTime, CumulativePower: cumulative})

	tinyTransfer(amount, user)
	totalLockedAmount -= amount
	accountStates.Part(user).LockedAmount = 0
	accountStates.Part(user).LockEndTime = 0
	Emit(withdraw{User: user, Amount: amount})
}

// tinyPowerOf uses the state alone, so that a caller needs fewer boxes.
func tinyPowerOf(user address) uint64 {
	now := global.LatestTimestamp
	if state, ok := accountStates[user]; ok && state.LockEndTime > now {
		return biasOf(slopeOf(state.LockedAmount), state.LockEndTime-now)
	}
	return 0
}

func tinyPowerOfAt(user address, timestamp, index uint64) uint64 {
	Assert(timestamp <= global.LatestTimestamp, ErrFuture)
	state, ok := accountStates[user]
	if !ok {
		return 0
	}
	Assert(index < state.PowerCount, ErrIndex)
	power := accountPower(user, index)
	Assert(power.Timestamp <= timestamp, ErrEarly)
	if index+1 < state.PowerCount {
		Assert(timestamp < accountPower(user, index+1).Timestamp, ErrLate)
	}
	return power.At(timestamp)
}

func totalTinyPower() uint64 {
	now := global.LatestTimestamp
	power := totalPower(totalPowerCount - 1)
	// The slope changes at the end of a week only.
	Assert(power.Timestamp/ledger.Week == now/ledger.Week, ErrOtherWeek)
	return power.At(now)
}

func totalTinyPowerAt(timestamp, index uint64) uint64 {
	Assert(index < totalPowerCount, ErrIndex)
	Assert(timestamp <= global.LatestTimestamp, ErrFuture)
	power := totalPower(index)
	Assert(power.Timestamp/ledger.Week == timestamp/ledger.Week, ErrOtherWeek)
	if power.Timestamp > timestamp {
		Assert(index == 0, ErrFirst) // before the first checkpoint
		return 0
	}
	if index+1 < totalPowerCount {
		Assert(timestamp < totalPower(index+1).Timestamp, ErrLate)
	}
	return power.At(timestamp)
}

func accountCumulativePowerDelta(user address, timestamp1, timestamp2, index1, index2 uint64) uint128 {
	if !accountStates.Exists(user) {
		Assert(max(timestamp1, timestamp2) <= global.LatestTimestamp, ErrFuture)
		panic(ErrAccount)
	}
	power1 := cumulativePowerOfAt(user, timestamp1, index1)
	power2 := cumulativePowerOfAt(user, timestamp2, index2)
	return Narrow[uint128](power2 - power1)
}

func totalCumulativePowerDelta(timestamp1, timestamp2, index1, index2 uint64) uint128 {
	power1 := totalCumulativePowerAt(timestamp1, index1)
	power2 := totalCumulativePowerAt(timestamp2, index2)
	return Narrow[uint128](power2 - power1)
}

// cumulativePowerOfAt has no sum for an account without a box. There the
// original stops later, where it uses the sum.
func cumulativePowerOfAt(user address, timestamp, index uint64) biguint {
	Assert(timestamp <= global.LatestTimestamp, ErrFuture)
	state, ok := accountStates[user]
	Assert(ok, ErrAccount)
	Assert(index < state.PowerCount, ErrIndex)
	power := accountPower(user, index)
	if power.Timestamp > timestamp {
		Assert(index == 0, ErrFirst) // before the first checkpoint
		return Big(0)
	}
	if index+1 < state.PowerCount {
		Assert(timestamp < accountPower(user, index+1).Timestamp, ErrLate)
	}
	return power.CumulativeUntil(timestamp)
}

func totalCumulativePowerAt(timestamp, index uint64) biguint {
	Assert(index < totalPowerCount, ErrIndex)
	Assert(timestamp <= global.LatestTimestamp, ErrFuture)
	power := totalPower(index)
	if power.Timestamp > timestamp {
		Assert(index == 0, ErrFirst) // before the first checkpoint
		return Big(0)
	}
	if index+1 < totalPowerCount {
		Assert(timestamp < totalPower(index+1).Timestamp, ErrLate)
	}
	Assert(power.Timestamp/ledger.Week == timestamp/ledger.Week, ErrOtherWeek)
	return power.CumulativeUntil(timestamp)
}

func deleteAccountPowerBoxes(count uint64) {
	user := txn.Sender
	state := accountStates[user]
	start := state.DeletedPowerCount / powersInBox
	deleted := state.DeletedPowerCount + count*powersInBox
	// One power stays, for the sum of the next one.
	Assert(state.PowerCount > deleted, ErrBoxes)
	accountStates.Part(user).DeletedPowerCount = deleted

	var deposit uint64
	for i := range count {
		deposit += deleteBox(AddressBytes(user) + Itob(start+i))
	}
	algoTransfer(deposit, user)
	Emit(delete_account_power_boxes{User: user, BoxIndexStart: start, BoxCount: count})
}

// deleteAccountState deletes the powers that are left and the state.
func deleteAccountState() {
	user := txn.Sender
	state := accountStates[user]
	Assert(state.LockedAmount == 0, ErrLocked)
	Assert(state.LockEndTime == 0, ErrNotReset)

	index := state.DeletedPowerCount / powersInBox
	var count, deposit uint64
	for state.PowerCount > state.DeletedPowerCount {
		deposit += deleteBox(AddressBytes(user) + Itob(index))
		count++
		index++
		state.DeletedPowerCount += powersInBox
	}
	deposit += deleteBox(AddressBytes(user))
	algoTransfer(deposit, user)
	Emit(delete_account_state{User: user, BoxIndexStart: index + 1 - count, BoxCount: count})
}

// addPower counts one more power of an account and returns its index.
func addPower(user address) uint64 {
	index := accountStates.Part(user).PowerCount
	accountStates.Part(user).PowerCount = index + 1
	return index
}

// The powers of an account are in boxes whose names begin with the account, like
// its state. Two maps cannot share the empty prefix, so these are raw boxes.
func saveAccountPower(user address, index uint64, power Power) {
	name := AddressBytes(user) + Itob(index/powersInBox)
	_ = BoxCreate(name, powersInBox*powerSize)
	data := Encode(power)
	BoxReplace(name, index%powersInBox*powerSize, data)
	Log("\x5e\xa2\xe9\x4b" + AddressBytes(user) + Itob(index) + data) // account_power(address,uint64,uint64,uint64,uint128,uint128)
}

func accountPower(user address, index uint64) Power {
	return Decode[Power](BoxExtract(AddressBytes(user)+Itob(index/powersInBox), index%powersInBox*powerSize, powerSize))
}

// saveTotalPower encodes the power once, for its box and for the event, which has
// the same fields after the index.
func saveTotalPower(bias, timestamp uint64, slope, cumulative biguint) {
	power := Itob(bias) + Itob(timestamp) + Encode(Narrow[uint128](slope)) + Encode(Narrow[uint128](cumulative))
	index := totalPowerCount.GetOr(0) // a call of init can create the application
	box := "tp" + Itob(index/powersInBox)
	_ = BoxCreate(box, powersInBox*powerSize)
	BoxReplace(box, index%powersInBox*powerSize, power)
	Log("\xc2\x59\x0a\x0a" + Itob(index) + power) // total_power(uint64,uint64,uint64,uint128,uint128)
	totalPowerCount = index + 1
	lastTotalPowerTimestamp = timestamp
}

func totalPower(index uint64) Power {
	return totalPowers.Part(index / powersInBox)[index%powersInBox]
}

// createCheckpoints brings the total power up to the present, with one power
// for each end of a week and at most nine in one call. The last one also gets
// the change by an account.
// See https://github.com/curvefi/curve-dao-contracts/blob/master/contracts/VotingEscrow.vy#L234
func createCheckpoints(event bool, biasDelta uint64, slopeDelta biguint) {
	last := totalPower(totalPowerCount - 1)
	bias, timestamp := last.Bias, last.Timestamp
	slope, cumulative := Big(last.Slope), Big(last.CumulativePower)
	now := global.LatestTimestamp
	next := timestamp / ledger.Week * ledger.Week
	none := Big(0)
	end := min(next+9*ledger.Week, now)
	for {
		next = min(next+ledger.Week, end)
		var change uint128
		if next%ledger.Week == 0 {
			change = slopeChanges.GetOr(next, 0)
		}
		time := next - timestamp
		timestamp = next
		fall := biasOf(slope, time)
		if fall > bias {
			cumulative += cumulativePower2(bias, slope)
			slope = none
			bias = 0
		} else {
			rest := bias - fall
			cumulative += cumulativePower1(bias, rest, time)
			bias = rest
		}
		if Big(change) >= slope {
			slope = none
			bias = 0
		} else {
			slope -= Big(change)
		}
		if event && next == now {
			bias += biasDelta
			slope += slopeDelta
		}
		saveTotalPower(bias, next, slope, cumulative)
		if next == end {
			break
		}
	}
	Assert(!event || next == now, ErrCheckpoints)
}

// At is the power at a later time.
func (p Power) At(timestamp uint64) uint64 {
	fall := biasOf(Big(p.Slope), timestamp-p.Timestamp)
	if fall < p.Bias {
		return p.Bias - fall
	}
	return 0
}

// CumulativeAt adds the time until a power of bias to the sum. It is right if
// the power does not reach zero before.
func (p Power) CumulativeAt(bias, timestamp uint64) uint128 {
	return Narrow[uint128](Big(p.CumulativePower) + cumulativePower1(p.Bias, bias, timestamp-p.Timestamp))
}

// CumulativeUntil is the sum up to a later time.
func (p Power) CumulativeUntil(timestamp uint64) biguint {
	time := timestamp - p.Timestamp
	fall := biasOf(Big(p.Slope), time)
	if fall < p.Bias {
		return Big(p.CumulativePower) + cumulativePower1(p.Bias, p.Bias-fall, time)
	}
	return Big(p.CumulativePower) + cumulativePower2(p.Bias, Big(p.Slope))
}

// cumulativePower1 is (old + new) * time / 2.
func cumulativePower1(oldBias, newBias, time uint64) biguint {
	return (Big(oldBias) + Big(newBias)) * Big(time) / Big(2)
}

// cumulativePower2 is for a power that reaches zero, after old / slope. That
// makes old * old / (slope * 2).
func cumulativePower2(oldBias uint64, slope biguint) biguint {
	if slope == Big(0) {
		return Big(0)
	}
	return Big(oldBias) * Big(oldBias) * Big(twoToThe64) / (slope * Big(2))
}

func biasOf(slope biguint, time uint64) uint64 {
	return Narrow[uint64](slope * Big(time) / Big(twoToThe64))
}

func slopeOf(lockedAmount uint64) biguint {
	return Big(lockedAmount) * Big(twoToThe64) / Big(maxLockTime)
}

func removeSlopeChange(timestamp uint64, slope biguint) {
	saveSlopeChange(timestamp, Big(slopeChanges[timestamp])-slope)
}

func addSlopeChange(timestamp uint64, slope biguint) {
	saveSlopeChange(timestamp, Big(slopeChanges.GetOr(timestamp, 0))+slope)
}

func saveSlopeChange(timestamp uint64, change biguint) {
	slope := Narrow[uint128](change)
	slopeChanges[timestamp] = slope
	Emit(slope_change{Timestamp: timestamp, Slope: slope})
}

// receivedTinyAmount checks the transfer in front of the call.
func receivedTinyAmount() uint64 {
	Assert(txn.GroupIndex != 0, ErrTransfer)
	transfer := Group(txn.GroupIndex - 1)
	Assert(transfer.Sender == txn.Sender, ErrSender)
	Assert(transfer.TypeEnum == tx.KindAssetTransfer, ErrType)
	Assert(transfer.AssetReceiver == app.Address, ErrReceiver)
	Assert(transfer.XferAsset == tinyAssetID, ErrAsset)
	return transfer.AssetAmount
}

// deleteBox returns the deposit that the box had. The event has the length of
// the name but no offset, unlike ARC-4 wants.
func deleteBox(name bytes) uint64 {
	before := MinBalance(app.Address)
	Assert(BoxDelete(name), ErrNoBox)
	deposit := before - MinBalance(app.Address)
	Log("\xcd\x84\x1f\x3d" + Encode(name)) // box_del(byte[])
	return deposit
}

func algoTransfer(amount uint64, receiver address) {
	itxn.Submit(itxn.Payment{Receiver: receiver, Amount: amount, Fee: 0})
}

func tinyTransfer(amount uint64, receiver address) {
	itxn.Submit(itxn.AssetTransfer{Receiver: receiver, Amount: amount, Asset: tinyAssetID, Fee: 0})
}
