// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from Tinyman AMM V2, (c) 2022 TM Distributed Development Ltd.
// License: Business Source License 1.1, see LICENSE-amm.
// On its change date, 2026-01-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/amm_approval.tl and amm_clear_state.tl,
// github.com/tinymanorg/tinyman-amm-contracts-v2 at
// 1e23f3baabefd7b79bf28e61ab1c4436ab7d1f87.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package tinymanamm is an exchange with a pool for each pair of assets. A pool
// is the account of a small program that has given its control to this
// application, and its numbers are in the local state of that account. ALGO has
// the asset ID 0. The original is a program of AVM 7, so this port is a
// comparison and not a certified replacement: a later version accepts groups
// that AVM 7 refuses.
//
//tealgo:app global=0,3 local=12,2 extra=3
package tinymanamm

import "tealgo/tx"

const (
	poolTokenTotalSupply = 18_446_744_073_709_551_615
	lockedPoolTokens     = 1000
	assetMinTotal        = 1_000_000
	reservedAlgo         = 100_000 // for the application that addBudget makes

	byteZero    = "\x00\x00\x00\x00\x00\x00\x00\x00"
	twoToThe64  = "\x01\x00\x00\x00\x00\x00\x00\x00\x00"
	alwaysTrue  = "\x06\x81\x01"
	templateTop = "Program\x06\x80\x18" // then the application and the two assets
	templateEnd = "\x81\x00[5\x004\x001\x18\x12D1\x19\x81\x01\x12D\x81\x01C"

	swapName            = "swap"
	flashLoanName       = "flash_loan"
	verifyFlashLoanName = "verify_flash_loan"
	flashSwapName       = "flash_swap"
	verifyFlashSwapName = "verify_flash_swap"
)

var (
	ErrAction      = errors.New("wrong action")
	ErrMethod      = errors.New("no such method")
	ErrMode        = errors.New("no such mode")
	ErrManager     = errors.New("only the fee manager")
	ErrSetter      = errors.New("only the fee setter")
	ErrRekey       = errors.New("account does not go to the application")
	ErrOrder       = errors.New("first asset must have the higher ID")
	ErrNoAsset     = errors.New("no such asset")
	ErrTotal       = errors.New("too few units of the asset")
	ErrPool        = errors.New("not the account of this pool")
	ErrNothing     = errors.New("amount is zero")
	ErrShare       = errors.New("fee out of range")
	ErrRatio       = errors.New("ratio out of range")
	ErrLocked      = errors.New("locked by a flash swap, or not")
	ErrType        = errors.New("other type of transaction")
	ErrReceiver    = errors.New("sent to somebody else")
	ErrSender      = errors.New("sent by somebody else")
	ErrAsset       = errors.New("other asset")
	ErrMinimum     = errors.New("output below the minimum")
	ErrInput       = errors.New("input too small")
	ErrReserves    = errors.New("more than the reserves")
	ErrDistance    = errors.New("other call is too near")
	ErrOtherCall   = errors.New("other call does not belong to this one")
	ErrInvariant   = errors.New("pool would lose value")
	ErrInitialized = errors.New("pool has liquidity")
	ErrEmpty       = errors.New("pool has no liquidity")
	ErrPrice       = errors.New("sum of prices is too long")
	ErrAssetCount  = errors.New("one or two assets expected")
)

var feeSetter = Global[address]("fee_setter")
var feeCollector = Global[address]("fee_collector")
var feeManager = Global[address]("fee_manager")

// The state of a pool. A fee share is a part of 10,000, and the protocol gets
// one part of the fee out of so many as its ratio.
var asset1ID = Local[uint64]("asset_1_id")
var asset2ID = Local[uint64]("asset_2_id")
var poolTokenAssetID = Local[uint64]("pool_token_asset_id")
var totalFeeShare = Local[uint64]("total_fee_share")
var protocolFeeRatio = Local[uint64]("protocol_fee_ratio")
var asset1Reserves = Local[uint64]("asset_1_reserves")
var asset2Reserves = Local[uint64]("asset_2_reserves")
var issuedPoolTokens = Local[uint64]("issued_pool_tokens")
var asset1ProtocolFees = Local[uint64]("asset_1_protocol_fees")
var asset2ProtocolFees = Local[uint64]("asset_2_protocol_fees")
var lock = Local[uint64]("lock")
var asset1Price = Local[bytes]("asset_1_cumulative_price")
var asset2Price = Local[bytes]("asset_2_cumulative_price")
var priceUpdateTimestamp = Local[uint64]("cumulative_price_update_timestamp")

//tealgo:router
func Approve() bool {
	if txn.ApplicationID == 0 {
		feeSetter = txn.Sender
		feeCollector = txn.Sender
		feeManager = txn.Sender
		return true
	}
	switch txn.OnCompletion {
	case tx.ActionNoOp:
		call()
	case tx.ActionOptIn:
		bootstrap()
	default:
		return false
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

// bootstrap makes a pool of the account that sends it. The account pays for all.
func bootstrap() {
	Assert(txn.ApplicationArgs[0] == "bootstrap", ErrMethod)
	this := txn.GroupIndex
	Assert(Group(this).RekeyTo == app.Address, ErrRekey)
	token1, token2 := Group(this).Assets[0], Group(this).Assets[1]
	Assert(token1 > token2, ErrOrder)
	pool := txn.Sender
	name1, name2 := unitName(token1), "ALGO"
	if token2 != 0 {
		name2 = unitName(token2)
	}
	ids := Itob(token1) + Itob(token2)
	Assert(AddressBytes(pool) == Hash(sha512_256, templateTop+Itob(app.ID)+ids+templateEnd), ErrPool)

	transfer(0, 100_000, pool, app.Address)
	itxn.Submit(itxn.AssetConfig{Sender: app.Address, UnitName: "TMPOOL2", Name: "TinymanPool2.0 " + name1 + "-" + name2,
		Total: poolTokenTotalSupply, Decimals: 6, URL: "https://tinyman.org", Reserve: pool, MetadataHash: ids + ZeroBytes(16), Fee: 0})
	poolToken := InnerField(0, CreatedAssetID)
	transfer(token1, 0, pool, pool)
	if token2 > 0 {
		transfer(token2, 0, pool, pool)
	}
	transfer(poolToken, 0, pool, pool)
	transfer(poolToken, poolTokenTotalSupply, app.Address, pool)

	asset1ID = token1
	asset2ID = token2
	poolTokenAssetID = poolToken
	totalFeeShare = 30
	protocolFeeRatio = 6
	asset1Reserves = 0
	asset2Reserves = 0
	issuedPoolTokens = 0
	asset1ProtocolFees = 0
	asset2ProtocolFees = 0
	lock = 0
	asset1Price = byteZero
	asset2Price = byteZero
	priceUpdateTimestamp = global.LatestTimestamp
}

// unitName is that of an asset with enough units for a pool.
func unitName(token uint64) bytes {
	name, ok := AssetParam(token, AssetUnitName)
	Assert(ok, ErrNoAsset)
	total, _ := AssetParam(token, AssetTotal)
	Assert(total >= assetMinTotal, ErrTotal)
	return name
}

func call() {
	switch txn.ApplicationArgs[0] {
	case "set_fee_collector":
		Assert(txn.Sender == feeManager, ErrManager)
		feeCollector = named()
	case "set_fee_setter":
		Assert(txn.Sender == feeManager, ErrManager)
		feeSetter = named()
	case "set_fee_manager":
		Assert(txn.Sender == feeManager, ErrManager)
		feeManager = named()
	case "claim_fees":
		claimFees()
	case "claim_extra":
		claimExtra()
	case "set_fee":
		setFee()
	default:
		callPool()
	}
}

// named is the account that a call is about.
func named() address { return txn.Accounts[1] }

func claimFees() {
	pool := named()
	token1, token2 := asset1ID[pool], asset2ID[pool]
	fees1, fees2 := asset1ProtocolFees[pool], asset2ProtocolFees[pool]
	Assert(fees1|fees2 != 0, ErrNothing)
	transfer(token1, fees1, pool, feeCollector)
	transfer(token2, fees2, pool, feeCollector)
	asset1ProtocolFees[pool] = 0
	asset2ProtocolFees[pool] = 0
}

// claimExtra gives the collector what a pool or the application has received
// without a call.
func claimExtra() {
	token := txn.Assets[0]
	pool := named()
	var amount uint64
	if pool == app.Address {
		amount = balance(pool, token)
		if token == 0 {
			amount -= reservedAlgo
		}
	} else if first := asset1ID[pool]; token == first {
		amount = balance(pool, first) - (asset1Reserves[pool] + asset1ProtocolFees[pool])
	} else if second := asset2ID[pool]; token == second {
		amount = balance(pool, second) - (asset2Reserves[pool] + asset2ProtocolFees[pool])
	} else if own := poolTokenAssetID[pool]; token == own {
		amount = balance(pool, own) - lockedPoolTokens - (poolTokenTotalSupply - issuedPoolTokens[pool])
	} else {
		amount = balance(pool, token)
	}
	Assert(amount != 0, ErrNothing)
	transfer(token, amount, pool, feeCollector)
}

func setFee() {
	Assert(txn.Sender == feeSetter, ErrSetter)
	share, ratio := Btoi(txn.ApplicationArgs[1]), Btoi(txn.ApplicationArgs[2])
	Assert(share <= 100, ErrShare)
	Assert(share >= 1, ErrShare)
	Assert(ratio <= 10, ErrRatio)
	Assert(ratio >= 3, ErrRatio)
	totalFeeShare[named()] = share
	protocolFeeRatio[named()] = ratio
}

func callPool() {
	pool := named()
	token1, token2 := asset1ID[pool], asset2ID[pool]
	Assert((lock[pool] != 0) == (txn.ApplicationArgs[0] == verifyFlashSwapName), ErrLocked)
	switch txn.ApplicationArgs[0] {
	case "add_initial_liquidity":
		addInitialLiquidity(pool, token1, token2)
	case "add_liquidity":
		addLiquidity(pool, token1, token2)
	case "remove_liquidity":
		removeLiquidity(pool, token1, token2)
	case swapName:
		swap(pool, token1, token2)
	case flashLoanName:
		flashLoan(pool, token1, token2)
	case verifyFlashLoanName:
		verifyFlashLoan(pool, token1, token2)
	case flashSwapName:
		flashSwap(pool, token1, token2)
	case verifyFlashSwapName:
		verifyFlashSwap(pool, token1, token2)
	default:
		panic(ErrMethod)
	}
}

func swap(pool address, token1, token2 uint64) {
	updatePriceOracle(pool)
	before := txn.GroupIndex - 1
	mode := txn.ApplicationArgs[1]
	least := Btoi(txn.ApplicationArgs[2])
	var input, amount uint64
	switch Group(before).TypeEnum {
	case tx.KindPayment:
		Assert(Group(before).Receiver == pool, ErrReceiver)
		amount = Group(before).Amount
	case tx.KindAssetTransfer:
		Assert(Group(before).AssetReceiver == pool, ErrReceiver)
		input = Group(before).XferAsset
		amount = Group(before).AssetAmount
	default:
		panic(ErrType)
	}
	Assert(Group(before).Sender == txn.Sender, ErrSender)
	Assert(amount != 0, ErrNothing)

	reserves1, reserves2 := asset1Reserves[pool], asset2Reserves[pool]
	output, supplyIn, supplyOut := token2, reserves1, reserves2
	first := input == token1
	if !first {
		Assert(input == token2, ErrAsset)
		output, supplyIn, supplyOut = token1, reserves2, reserves1
	}

	var total, poolers, protocol, swapped, out, change uint64
	switch mode {
	case "fixed-input":
		total, poolers, protocol = feesOf(pool, amount)
		swapped = amount - total
		out = outputOf(supplyIn, supplyOut, swapped)
		Assert(out != 0, ErrNothing)
		Assert(total != 0, ErrNothing)
		Assert(out >= least, ErrMinimum)
	case "fixed-output":
		out = least
		swapped = MulDiv(supplyIn, supplyOut, supplyOut-out) + 1 - supplyIn // rounded up
		total, poolers, protocol = feesFor(pool, swapped)
		Assert(out != 0, ErrNothing)
		Assert(total != 0, ErrNothing)
		Assert(amount >= swapped+total, ErrInput)
		change = amount - (swapped + total)
		if change != 0 {
			transfer(input, change, pool, txn.Sender)
		}
	default:
		panic(ErrMode)
	}

	fees1, fees2 := asset1ProtocolFees[pool], asset2ProtocolFees[pool]
	if first {
		fees1 += protocol
	} else {
		fees2 += protocol
	}
	// The product of the reserves without the fees must not fall.
	supplyIn += swapped + poolers
	supplyOut -= out
	Assert(wide(reserves1)*wide(reserves2) <= wide(supplyIn-poolers)*wide(supplyOut), ErrInvariant)
	transfer(output, out, pool, txn.Sender)

	Log("input_asset_id %i" + Itob(input))
	Log("input_amount %i" + Itob(amount))
	Log("swap_amount %i" + Itob(swapped))
	Log("change %i" + Itob(change))
	Log("output_asset_id %i" + Itob(output))
	Log("output_amount %i" + Itob(out))
	logFees(poolers, protocol, total)
	if !first {
		supplyIn, supplyOut = supplyOut, supplyIn
	}
	asset1Reserves[pool] = supplyIn
	asset2Reserves[pool] = supplyOut
	asset1ProtocolFees[pool] = fees1
	asset2ProtocolFees[pool] = fees2
}

// flashLoan lends one or both assets until the call of verify_flash_loan, which
// comes later in the group by the number in the first argument.
func flashLoan(pool address, token1, token2 uint64) {
	updatePriceOracle(pool)
	distance := Btoi(txn.ApplicationArgs[1])
	verify := txn.GroupIndex + distance
	amount1, amount2 := Btoi(txn.ApplicationArgs[2]), Btoi(txn.ApplicationArgs[3])
	if amount1 != 0 && amount2 != 0 {
		Assert(distance > 2, ErrDistance)
	} else {
		Assert(distance > 1, ErrDistance)
		Assert(amount1|amount2 != 0, ErrNothing)
	}
	mustBelong(verify, verifyFlashLoanName)
	Assert(Group(verify).Sender == txn.Sender, ErrSender)
	lend(pool, token1, token2, amount1, amount2)
}

func lend(pool address, token1, token2, amount1, amount2 uint64) {
	if amount1 != 0 {
		Assert(amount1 <= asset1Reserves[pool], ErrReserves)
		transfer(token1, amount1, pool, txn.Sender)
	}
	if amount2 != 0 {
		Assert(amount2 <= asset2Reserves[pool], ErrReserves)
		transfer(token2, amount2, pool, txn.Sender)
	}
}

// mustBelong checks the call at the other end of a flash loan or swap.
func mustBelong(other uint64, method bytes) {
	Assert(Group(other).TypeEnum == tx.KindApplicationCall, ErrType)
	Assert(Group(other).OnCompletion == tx.ActionNoOp, ErrAction)
	Assert(Group(other).ApplicationID == app.ID, ErrOtherCall)
	Assert(Group(other).ApplicationArgs[0] == method, ErrOtherCall)
	Assert(Group(other).ApplicationArgs[1] == txn.ApplicationArgs[1], ErrOtherCall)
	Assert(Group(other).Accounts[1] == named(), ErrOtherCall)
}

func verifyFlashLoan(pool address, token1, token2 uint64) {
	loan := txn.GroupIndex - Btoi(txn.ApplicationArgs[1])
	mustBelong(loan, flashLoanName)
	Assert(Group(loan).Sender == txn.Sender, ErrSender)
	amount1, amount2 := Btoi(Group(loan).ApplicationArgs[2]), Btoi(Group(loan).ApplicationArgs[3])
	var poolers1, protocol1, poolers2, protocol2 uint64
	if amount1 != 0 {
		total, poolers, protocol := feesOf(pool, amount1)
		Assert(total != 0, ErrNothing)
		at := txn.GroupIndex - 1
		if amount2 != 0 {
			at = txn.GroupIndex - 2
		}
		paid := repaid(at, token1, pool, amount1+total)
		Log("asset_1_output_amount %i" + Itob(amount1))
		Log("asset_1_input_amount %i" + Itob(paid))
		Log("asset_1_donation_amount %i" + Itob(paid-(amount1+total)))
		logFees1(poolers, protocol, total)
		poolers1, protocol1 = poolers, protocol
	}
	if amount2 != 0 {
		total, poolers, protocol := feesOf(pool, amount2)
		Assert(total != 0, ErrNothing)
		paid := repaid(txn.GroupIndex-1, token2, pool, amount2+total)
		Log("asset_2_output_amount %i" + Itob(amount2))
		Log("asset_2_input_amount %i" + Itob(paid))
		Log("asset_2_donation_amount %i" + Itob(paid-(amount2+total)))
		logFees2(poolers, protocol, total)
		poolers2, protocol2 = poolers, protocol
	}
	asset1Reserves[pool] += poolers1
	asset2Reserves[pool] += poolers2
	asset1ProtocolFees[pool] += protocol1
	asset2ProtocolFees[pool] += protocol2
}

// repaid is the amount in a transaction that returns a loan.
func repaid(at, token uint64, pool address, least uint64) uint64 {
	if token == 0 {
		Assert(Group(at).TypeEnum == tx.KindPayment, ErrType)
		Assert(Group(at).Receiver == pool, ErrReceiver)
		Assert(Group(at).Amount >= least, ErrInput)
		Assert(Group(at).Sender == txn.Sender, ErrSender)
		return Group(at).Amount
	}
	Assert(Group(at).TypeEnum == tx.KindAssetTransfer, ErrType)
	Assert(Group(at).XferAsset == token, ErrAsset)
	Assert(Group(at).AssetReceiver == pool, ErrReceiver)
	Assert(Group(at).AssetAmount >= least, ErrInput)
	Assert(Group(at).Sender == txn.Sender, ErrSender)
	return Group(at).AssetAmount
}

// flashSwap gives out assets until the call of verify_flash_swap. That one
// reads the balances in the last two logs, and until then the pool is locked.
func flashSwap(pool address, token1, token2 uint64) {
	updatePriceOracle(pool)
	distance := Btoi(txn.ApplicationArgs[1])
	Assert(distance > 1, ErrDistance)
	verify := txn.GroupIndex + distance
	mustBelong(verify, verifyFlashSwapName)
	Assert(Group(verify).Sender == txn.Sender, ErrSender)
	amount1, amount2 := Btoi(txn.ApplicationArgs[2]), Btoi(txn.ApplicationArgs[3])
	Assert(amount1|amount2 != 0, ErrNothing)
	lend(pool, token1, token2, amount1, amount2)
	Log(Itob(balance(pool, token1)))
	Log(Itob(balance(pool, token2)))
	lock[pool] = 1
}

func verifyFlashSwap(pool address, token1, token2 uint64) {
	flash := txn.GroupIndex - Btoi(txn.ApplicationArgs[1])
	mustBelong(flash, flashSwapName)
	out1, out2 := Btoi(Group(flash).ApplicationArgs[2]), Btoi(Group(flash).ApplicationArgs[3])
	had1, had2 := Btoi(Group(flash).Logs[0]), Btoi(Group(flash).Logs[1])
	in1 := balance(pool, token1) - had1
	in2 := balance(pool, token2) - had2
	reserves1, reserves2 := asset1Reserves[pool], asset2Reserves[pool]
	total1, poolers1, protocol1 := feesOf(pool, in1)
	total2, poolers2, protocol2 := feesOf(pool, in2)
	new1 := reserves1 - out1 + (in1 - protocol1)
	new2 := reserves2 - out2 + (in2 - protocol2)
	Assert(total1|total2 != 0, ErrNothing)
	Assert(wide(reserves1)*wide(reserves2) <= wide(new1-poolers1)*wide(new2-poolers2), ErrInvariant)

	Log("asset_1_output_amount %i" + Itob(out1))
	Log("asset_1_input_amount %i" + Itob(in1))
	logFees1(poolers1, protocol1, total1)
	Log("asset_2_output_amount %i" + Itob(out2))
	Log("asset_2_input_amount %i" + Itob(in2))
	logFees2(poolers2, protocol2, total2)
	lock[pool] = 0
	asset1Reserves[pool] = new1
	asset2Reserves[pool] = new2
	asset1ProtocolFees[pool] += protocol1
	asset2ProtocolFees[pool] += protocol2
}

func addInitialLiquidity(pool address, token1, token2 uint64) {
	Assert(issuedPoolTokens[pool] == 0, ErrInitialized)
	at1, at2 := txn.GroupIndex-2, txn.GroupIndex-1
	amount1 := received(at1, token1, pool)
	Assert(Group(at1).Sender == txn.Sender, ErrSender)
	Assert(amount1 != 0, ErrNothing)
	amount2 := received(at2, token2, pool)
	Assert(amount2 != 0, ErrNothing)
	Assert(Group(at2).Sender == txn.Sender, ErrSender)

	issued := small(BigSqrt(wide(amount1) * wide(amount2)))
	Assert(issued > lockedPoolTokens, ErrMinimum)
	transfer(poolTokenAssetID[pool], issued-lockedPoolTokens, pool, txn.Sender)
	asset1Reserves[pool] = amount1
	asset2Reserves[pool] = amount2
	issuedPoolTokens[pool] = issued
}

// received is the amount of an asset that a transaction sends to the pool.
func received(at, token uint64, pool address) uint64 {
	if token == 0 {
		Assert(Group(at).TypeEnum == tx.KindPayment, ErrType)
		Assert(Group(at).Receiver == pool, ErrReceiver)
		return Group(at).Amount
	}
	Assert(Group(at).TypeEnum == tx.KindAssetTransfer, ErrType)
	Assert(Group(at).AssetReceiver == pool, ErrReceiver)
	Assert(Group(at).XferAsset == token, ErrAsset)
	return Group(at).AssetAmount
}

// addLiquidity takes both assets in any proportion, or one of them. What is out
// of proportion counts as a swap and pays the fee of one.
func addLiquidity(pool address, token1, token2 uint64) {
	mode := txn.ApplicationArgs[1]
	least := Btoi(txn.ApplicationArgs[2])
	had := issuedPoolTokens[pool]
	Assert(had != 0, ErrEmpty)
	addBudget()
	updatePriceOracle(pool)

	before := txn.GroupIndex - 1
	at1 := before
	adds1, adds2 := true, true
	switch mode {
	case "flexible":
		at1 = txn.GroupIndex - 2
	case "single":
		adds1 = Group(before).XferAsset == token1
		adds2 = !adds1
		Assert(adds1 || Group(before).XferAsset == token2, ErrAsset)
	default:
		panic(ErrMode)
	}
	var amount1, amount2 uint64
	if adds1 {
		amount1 = received(at1, token1, pool)
		Assert(Group(at1).Sender == txn.Sender, ErrSender)
	}
	if adds2 {
		amount2 = received(before, token2, pool)
		Assert(Group(before).Sender == txn.Sender, ErrSender)
	}

	// The pool tokens grow like the root of the product of the reserves.
	reserves1, reserves2 := asset1Reserves[pool], asset2Reserves[pool]
	oldK := wide(reserves1) * wide(reserves2)
	reserves1 += amount1
	reserves2 += amount2
	issued := small(BigSqrt(wide(reserves1) * wide(reserves2) * wide(had) * wide(had) / oldK))
	out := issued - had

	// The larger part that is out of proportion is the swap. Because of rounding
	// both can be positive.
	part1, part2 := MulDiv(out, reserves1, issued), MulDiv(out, reserves2, issued)
	var swapped uint64
	first := true
	if amount1 > part1 {
		swapped = amount1 - part1
	}
	if amount2 > part2 && swapped <= amount2-part2 {
		swapped = amount2 - part2
		first = false
	}
	total, poolers, protocol := feesFor(pool, swapped)
	fees1, fees2 := asset1ProtocolFees[pool], asset2ProtocolFees[pool]
	var fee uint64 // in pool tokens
	if first {
		fees1 += protocol
		fee = feeInPoolTokens(total, issued, reserves1)
		reserves1 -= protocol
		Log("input_asset_id %i" + Itob(token1))
		Log("output_asset_id %i" + Itob(token2))
	} else {
		fees2 += protocol
		fee = feeInPoolTokens(total, issued, reserves2)
		reserves2 -= protocol
		Log("input_asset_id %i" + Itob(token2))
		Log("output_asset_id %i" + Itob(token1))
	}
	out -= fee
	issued -= fee
	Assert(out != 0, ErrNothing)
	Assert(out >= least, ErrMinimum)
	transfer(poolTokenAssetID[pool], out, pool, txn.Sender)
	checkPoolTokenValue(oldK, had, reserves1, reserves2, issued)

	Log("swap_amount %i" + Itob(swapped))
	logFees(poolers, protocol, total)
	asset1Reserves[pool] = reserves1
	asset2Reserves[pool] = reserves2
	issuedPoolTokens[pool] = issued
	asset1ProtocolFees[pool] = fees1
	asset2ProtocolFees[pool] = fees2
}

// feeInPoolTokens is half of the fee's part of the reserves.
func feeInPoolTokens(total, issued, reserves uint64) uint64 {
	return small(wide(total) * wide(issued) / (wide(reserves) * wide(2)))
}

// removeLiquidity returns both assets, or one of them after a swap of the other.
func removeLiquidity(pool address, token1, token2 uint64) {
	updatePriceOracle(pool)
	least1, least2 := Btoi(txn.ApplicationArgs[1]), Btoi(txn.ApplicationArgs[2])
	this := txn.GroupIndex
	before := this - 1
	removed := received(before, poolTokenAssetID[pool], pool)
	Assert(Group(before).Sender == txn.Sender, ErrSender)
	Assert(removed != 0, ErrNothing)

	reserves1, reserves2, had := asset1Reserves[pool], asset2Reserves[pool], issuedPoolTokens[pool]
	oldK := wide(reserves1) * wide(reserves2)
	amount1, amount2 := reserves1, reserves2
	var issued uint64
	if removed+lockedPoolTokens != had {
		amount1, amount2 = MulDiv(removed, reserves1, had), MulDiv(removed, reserves2, had)
		issued = had - removed
	}
	Assert(amount1 != 0 && amount2 != 0, ErrNothing)
	reserves1 -= amount1
	reserves2 -= amount2

	var protocol1, protocol2 uint64
	switch Group(this).NumAssets {
	case 2:
		Assert(Group(this).Assets[0] == token1, ErrAsset)
		Assert(Group(this).Assets[1] == token2, ErrAsset)
		Assert(amount1 >= least1, ErrMinimum)
		Assert(amount2 >= least2, ErrMinimum)
		transfer(token1, amount1, pool, txn.Sender)
		transfer(token2, amount2, pool, txn.Sender)
	case 1:
		addBudget()
		Assert(issued > 0, ErrEmpty)
		if Group(this).Assets[0] == token1 {
			reserves2, reserves1, protocol2 = swapRemoved(pool, token2, token1, amount2, amount1, reserves2, reserves1, least1)
		} else {
			Assert(Group(this).Assets[0] == token2, ErrAsset)
			reserves1, reserves2, protocol1 = swapRemoved(pool, token1, token2, amount1, amount2, reserves1, reserves2, least2)
		}
	default:
		panic(ErrAssetCount)
	}
	if issued != 0 {
		checkPoolTokenValue(oldK, had, reserves1, reserves2, issued)
	}
	asset1Reserves[pool] = reserves1
	asset2Reserves[pool] = reserves2
	issuedPoolTokens[pool] = issued
	asset1ProtocolFees[pool] += protocol1
	asset2ProtocolFees[pool] += protocol2
}

// swapRemoved swaps the removed input and pays all in the other asset. It
// returns the reserves and the fee of the protocol.
func swapRemoved(pool address, input, output, amount, amountOut, supplyIn, supplyOut, least uint64) (uint64, uint64, uint64) {
	total, poolers, protocol := feesOf(pool, amount)
	swapped := amount - total
	out := outputOf(supplyIn, supplyOut, swapped)
	supplyOut -= out
	supplyIn += swapped + poolers
	amountOut += out
	Assert(amountOut >= least, ErrMinimum)
	transfer(output, amountOut, pool, txn.Sender)
	Log("input_asset_id %i" + Itob(input))
	Log("input_amount %i" + Itob(amount))
	Log("swap_amount %i" + Itob(swapped))
	Log("output_asset_id %i" + Itob(output))
	Log("output_amount %i" + Itob(out))
	logFees(poolers, protocol, total)
	return supplyIn, supplyOut, protocol
}

// checkPoolTokenValue compares the products of the reserves for one pool token,
// with squares in place of roots.
func checkPoolTokenValue(oldK biguint, had, reserves1, reserves2, issued uint64) {
	Assert(oldK*(wide(issued)*wide(issued)) <= wide(reserves1)*wide(reserves2)*(wide(had)*wide(had)), ErrInvariant)
}

// updatePriceOracle adds the price since the last change, times the seconds.
// The sums have 64 bits after the point.
func updatePriceOracle(pool address) {
	seconds := global.LatestTimestamp - priceUpdateTimestamp[pool]
	if issuedPoolTokens[pool] != 0 && seconds != 0 {
		reserves1, reserves2 := asset1Reserves[pool], asset2Reserves[pool]
		asset1Price[pool] = priceSum(asset1Price[pool], reserves2, reserves1, seconds)
		asset2Price[pool] = priceSum(asset2Price[pool], reserves1, reserves2, seconds)
		priceUpdateTimestamp[pool] = global.LatestTimestamp
	}
}

func priceSum(before bytes, value, units, seconds uint64) bytes {
	Assert(len(before) <= 64, ErrPrice) // the byte math of AVM 7 takes no more
	return Magnitude(BigBytes(before) + wide(value)*BigBytes(twoToThe64)*wide(seconds)/wide(units))
}

// feesOf is the fee in an input: all of it, the part of the pool and that of
// the protocol.
func feesOf(pool address, amount uint64) (uint64, uint64, uint64) {
	return divided(pool, amount*totalFeeShare[pool]/10_000)
}

// feesFor is the fee on top of an amount without it.
func feesFor(pool address, amount uint64) (uint64, uint64, uint64) {
	return divided(pool, amount*10_000/(10_000-totalFeeShare[pool])-amount)
}

func divided(pool address, total uint64) (uint64, uint64, uint64) {
	protocol := total / protocolFeeRatio[pool]
	return total, total - protocol, protocol
}

// outputOf is what a swap gives if the product of the supplies stays the same.
func outputOf(supplyIn, supplyOut, amount uint64) uint64 {
	return supplyOut - (MulDiv(supplyIn, supplyOut, supplyIn+amount) + 1) // rounded down
}

func logFees(poolers, protocol, total uint64) {
	Log("poolers_fee_amount %i" + Itob(poolers))
	Log("protocol_fee_amount %i" + Itob(protocol))
	Log("total_fee_amount %i" + Itob(total))
}

func logFees1(poolers, protocol, total uint64) {
	Log("asset_1_poolers_fee_amount %i" + Itob(poolers))
	Log("asset_1_protocol_fee_amount %i" + Itob(protocol))
	Log("asset_1_total_fee_amount %i" + Itob(total))
}

func logFees2(poolers, protocol, total uint64) {
	Log("asset_2_poolers_fee_amount %i" + Itob(poolers))
	Log("asset_2_protocol_fee_amount %i" + Itob(protocol))
	Log("asset_2_total_fee_amount %i" + Itob(total))
}

// wide is a number with eight bytes for the byte math.
func wide(x uint64) biguint { return BigBytes(Itob(x)) }

// small fails if the number has more than eight bytes.
func small(x biguint) uint64 { return Btoi(Magnitude(x)) }

// balance is what an account can spend of an asset.
func balance(who address, token uint64) uint64 {
	if token == 0 {
		return Balance(who) - MinBalance(who)
	}
	n, _ := Holding(who, token, AssetBalance)
	return n
}

func transfer(token, amount uint64, from, to address) {
	if token == 0 {
		itxn.Submit(itxn.Payment{Sender: from, Receiver: to, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Sender: from, Receiver: to, Amount: amount, Asset: token, Fee: 0})
	}
}

// addBudget calls an application that exists for this call only.
func addBudget() {
	itxn.Submit(itxn.ApplicationCall{OnCompletion: tx.ActionDeleteApplication, ApprovalProgram: alwaysTrue, ClearStateProgram: alwaysTrue, Fee: 0})
}
