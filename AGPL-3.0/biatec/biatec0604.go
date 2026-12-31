// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms at the end of the same text, see the file LICENSE-2025.
// It comes without any warranty. The additional terms give
// no right to use the Biatec trademarks.
// Source: contracts/BiatecClammPool.algo.ts at 4e2fd246.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=10,11 extra=3
package biatec0604

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/common"
import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/pool"
import "tealgo/tx"

// The concentrated liquidity pool of Biatec in version 01-06-04, mainnet
// application 3720384349. The file biatec.go is the port of version 01-06-08.
// This one has no reconcileLiquidity, orders the two assets, computes the tokens
// for a deposit in another way and forwards calls in other forms. The router and
// the bodies keep the order of checks of the deployed program, which decodes its
// arguments from the last to the first.
//
// Balances, liquidity and prices of the pool are 32-byte numbers in base scale,
// which has nine decimals. The deployed program runs on AVM version 10. There
// byte math fails on an operand of more than 64 bytes, and a product of three
// arguments can be longer. The type legacyuint keeps that limit.

const version bytes = "BIATEC-CLAMM-01-06-04"

//tealgo:router
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call UpdateApplication updateApplication(uint64,byte[])void
//tealgo:wire call NoOp getCurrentPrice()uint64
//tealgo:wire call NoOp getPriceDivider()uint64
//tealgo:wire call NoOp getLPTokenId()uint64
//tealgo:wire call NoOp bootstrap(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp bootstrapStep2()void
//tealgo:wire call NoOp addLiquidity(uint64,uint64,txn,txn,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp removeLiquidity(uint64,uint64,axfer,uint64,uint64,uint64)uint256
//tealgo:wire call NoOp removeLiquidityAdmin(uint64,uint64,uint64,uint64,uint256)uint256
//tealgo:wire call NoOp swap(uint64,uint64,uint64,txn,uint64,uint64,uint64)uint256
//tealgo:wire call NoOp distributeExcessAssets(uint64,uint64,uint64,uint256,uint256)uint256
//tealgo:wire call NoOp withdrawExcessAssets(uint64,uint64,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp sendOfflineKeyRegistration(uint64)void
//tealgo:wire call NoOp doAppCall(uint64,(uint64,byte[32],uint64,uint64,string),uint64[],uint64[],address[],byte[][])void
//tealgo:wire call NoOp calculateDistributedLiquidity(uint64,uint256)uint256
//tealgo:wire call NoOp calculateLiquidityFlatPrice(uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateLiquidityD(uint256,uint256,uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateLiquidityWithD(uint256,uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculatePrice(uint256,uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateAssetBWithdrawOnAssetADeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateAssetAWithdrawOnAssetBDeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateAssetAWithdrawOnLpDeposit(uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateAssetBDepositOnAssetADeposit(uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp calculateAssetADepositOnAssetBDeposit(uint256,uint256,uint256,uint256)uint256
//tealgo:wire call NoOp getRealAssetBalance(uint64)uint64
//tealgo:wire call NoOp status(uint64,uint64,uint64,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
func Approve() bool {
	if txn.ApplicationID == 0 {
		Assert(txn.OnCompletion == tx.ActionNoOp, common.ErrAction)
		Assert(txn.ApplicationArgs[0] == Selector("createApplication()void"), "create.selector")
		create()
		return true
	}
	if txn.OnCompletion == tx.ActionUpdateApplication {
		Assert(txn.ApplicationArgs[0] == Selector("updateApplication(uint64,byte[])void"), "update.selector")
		update()
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, common.ErrAction)
	// The dearest calculation has no budget left for the comparisons below.
	if txn.ApplicationArgs[0] == Selector("calculateLiquidityD(uint256,uint256,uint256,uint256,uint256,uint256)uint256") {
		highRoot := pool.Plain(pool.Wide(6))
		lowRoot := pool.Plain(pool.Wide(5))
		high := pool.Plain(pool.Wide(4))
		low := pool.Plain(pool.Wide(3))
		y := pool.Plain(pool.Wide(2))
		pool.Answer(pool.Root(pool.Plain(pool.Wide(1)), y, low, high, lowRoot, highRoot))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("getCurrentPrice()uint64"):
		pool.Reply(Itob(common.Stored("price")))
	case Selector("getPriceDivider()uint64"):
		pool.Reply(Itob(common.Stored("scale")))
	case Selector("getLPTokenId()uint64"):
		pool.Reply(Itob(common.Stored("lp")))
	case Selector("bootstrap(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64"):
		bootstrap()
	case Selector("bootstrapStep2()void"):
		pool.Register()
	case Selector("addLiquidity(uint64,uint64,txn,txn,uint64,uint64,uint64)uint64"):
		addLiquidity()
	case Selector("removeLiquidity(uint64,uint64,axfer,uint64,uint64,uint64)uint256"):
		removeLiquidity()
	case Selector("removeLiquidityAdmin(uint64,uint64,uint64,uint64,uint256)uint256"):
		removeLiquidityAdmin()
	case Selector("swap(uint64,uint64,uint64,txn,uint64,uint64,uint64)uint256"):
		pool.Swap()
	case Selector("distributeExcessAssets(uint64,uint64,uint64,uint256,uint256)uint256"):
		distribute()
	case Selector("withdrawExcessAssets(uint64,uint64,uint64,uint64,uint64)uint64"):
		withdraw()
	case Selector("sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void"):
		pool.Online()
	case Selector("sendOfflineKeyRegistration(uint64)void"):
		pool.Executive(common.Number(1), true)
		itxn.Submit(itxn.KeyRegistration{Fee: 0})
	case Selector("doAppCall(uint64,(uint64,byte[32],uint64,uint64,string),uint64[],uint64[],address[],byte[][])void"):
		appCall()
	case Selector("calculateDistributedLiquidity(uint64,uint256)uint256"):
		deposit := pool.Wide(2)
		pool.Answer(pool.Distributed(common.Number(1), deposit))
	case Selector("calculateLiquidityFlatPrice(uint256,uint256,uint256)uint256"):
		price := pool.Wide(3)
		y := pool.Wide(2)
		pool.Answer(pool.Flat(pool.Wide(1), y, price))
	case Selector("calculateLiquidityWithD(uint256,uint256,uint256,uint256,uint256)uint256"):
		d := pool.Wide(5)
		high := pool.Wide(4)
		low := pool.Wide(3)
		y := pool.Wide(2)
		pool.Answer(pool.Solve(pool.Wide(1), y, low, high, d))
	case Selector("calculatePrice(uint256,uint256,uint256,uint256,uint256)uint256"):
		liquidity := pool.Wide(5)
		high := pool.Wide(4)
		low := pool.Wide(3)
		y := pool.Wide(2)
		pool.Answer(pool.Spot(pool.Wide(1), y, low, high, liquidity))
	case Selector("calculateAssetBWithdrawOnAssetADeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256"):
		liquidity := pool.Wide(6)
		high := pool.Wide(5)
		low := pool.Wide(4)
		y := pool.Wide(3)
		x := pool.Wide(2)
		pool.Answer(pool.SellA(pool.Wide(1), x, y, low, high, liquidity))
	case Selector("calculateAssetAWithdrawOnAssetBDeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256"):
		liquidity := pool.Wide(6)
		high := pool.Wide(5)
		low := pool.Wide(4)
		y := pool.Wide(3)
		x := pool.Wide(2)
		pool.Answer(pool.SellB(pool.Wide(1), x, y, low, high, liquidity))
	case Selector("calculateAssetAWithdrawOnLpDeposit(uint256,uint256,uint256)uint256"):
		liquidity := pool.Wide(3)
		balance := pool.Wide(2)
		pool.Answer(pool.Portion(pool.Wide(1), balance, liquidity))
	case Selector("calculateAssetBDepositOnAssetADeposit(uint256,uint256,uint256,uint256)uint256"):
		y := pool.Wide(4)
		x := pool.Wide(3)
		b := pool.Wide(2)
		pool.Answer(pool.Match(pool.Wide(1), b, y, x))
	case Selector("calculateAssetADepositOnAssetBDeposit(uint256,uint256,uint256,uint256)uint256"):
		y := pool.Wide(4)
		x := pool.Wide(3)
		b := pool.Wide(2)
		pool.Answer(pool.Match(b, pool.Wide(1), x, y))
	case Selector("getRealAssetBalance(uint64)uint64"):
		pool.Reply(Itob(pool.Holds(common.Number(1))))
	case Selector("status(uint64,uint64,uint64,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		pool.Status()
	default:
		Trap()
	}
	return true
}

func create() {
	Log(version)
	GPut("scale", common.Unit)
	GPut("f", 0)
	GPut("L", common.None)
	GPut("Lb", common.None)
	GPut("Lu", common.None)
	GPut("pMax", 0)
	GPut("scver", version)
	GPut("s", "\x00")
}

func update() {
	next := common.Tail(2)
	config := common.Number(1)
	pool.Configured(config)
	who, found := OtherGlobalRaw(config, "u")
	Assert(found, common.ErrSetting)
	Assert(AddressBytes(txn.Sender) == CellBytes(who), "updater only")
	Log(version)
	Log(next)
	GPut("scver", next)
}

func bootstrap() {
	class := common.Number(9)
	start := common.Number(8)
	high := common.Number(7)
	low := common.Number(6)
	fee := common.Number(5)
	seed := Group(txn.GroupIndex - 1)
	Assert(seed.TypeEnum == tx.KindPayment, "seed kind")
	pools := common.Number(4)
	config := common.Number(3)
	b := common.Number(2)
	a := common.Number(1)
	Assert(app.CallerID == pools, "provider only")
	Assert(seed.Receiver == app.Address, "seed receiver")
	Assert(seed.Amount >= 400_000, "seed amount")
	Assert(common.Stored("pMax") == 0, "bootstrapped")
	Assert(txn.Sender == app.Creator, "creator only")
	Assert(high > 0, "no price")
	if a == b {
		Assert(low == high, "staking price")
	} else {
		if a > 0 && b > 0 {
			Assert(a < b, "asset order")
		}
		Assert(low <= high, "price range")
	}
	Assert(fee <= 100_000_000, "fee")
	Assert(!GExists("price"), "price is set")
	scaleA := pool.Precision(a)
	scaleB := pool.Precision(b)
	Assert(common.Stored("f") <= 0, "fee is set")
	Assert(pools == common.Setting(config, "p"), pool.ErrProvider)
	common.Running(config)
	GPut("bc", config)
	GPut("pMin", low)
	GPut("pMax", high)
	pool.Keep("pMinS", LegacySqrt(Legacy(low)*pool.One()))
	pool.Keep("pMaxS", LegacySqrt(Legacy(high)*pool.One()))
	GPut("ab", common.None)
	GPut("bb", common.None)
	GPut("price", start)
	GPut("a", a)
	GPut("b", b)
	GPut("lp", issue(a, b))
	GPut("f", fee)
	pool.OptIn(a)
	if a != b {
		pool.OptIn(b)
	}
	GPut("c", class)
	pool.Keep("ad", scaleA)
	pool.Keep("bd", scaleB)
	pool.Reply(Itob(common.Stored("lp")))
}

func label(id uint64) bytes {
	if id == 0 {
		return "Algo"
	}
	name, _ := AssetParamRaw(id, AssetUnitName)
	return CellBytes(name)
}

func issue(a, b uint64) uint64 {
	first := label(a)
	name := "b" + first
	short := first
	if a != b {
		name = "B-" + first + "-" + label(b)
		short = "BLP"
	}
	itxn.Submit(itxn.AssetConfig{Name: name, UnitName: short, Total: pool.Supply, Decimals: 6,
		Manager: app.Address, Reserve: app.Address, Fee: 0})
	return InnerField(0, CreatedAssetID)
}

func covered(a, b uint64) {
	pool.Backed(a, "a", pool.Held("ab"))
	pool.Backed(b, "b", pool.Held("bb"))
}

func addLiquidity() {
	lp := common.Number(5)
	b := common.Number(4)
	a := common.Number(3)
	second := txn.GroupIndex - 1
	first := txn.GroupIndex - 2
	provider := common.Number(2)
	config := common.Number(1)
	common.TopUp()
	common.TopUp()
	pool.SamePool(a, b, lp)
	_ = pool.Identity(config, provider)
	x := pool.Paid(first, a, "a")
	y := pool.Paid(second, b, "b")
	// Swaps do not store all of the liquidity that they add.
	_, _ = pool.Add(pool.Zero(), pool.Zero())
	before, after := pool.Add(x, y)
	minted := mint(lp, x, y, after, after-before)
	if pool.Held("pMinS") != pool.Held("pMaxS") {
		pool.Reprice()
	}
	pool.Reply(Itob(minted))
}

// mint sends the new liquidity to the sender in tokens, at least one.
func mint(lp uint64, x, y, after, added legacyuint) uint64 {
	share := added
	if added > pool.Zero() {
		out := pool.Distributed(lp, pool.Zero())
		if out > pool.Zero() {
			part := pool.Zero()
			if x > pool.Zero() {
				part = x * after / pool.Held("ab")
			} else if y > pool.Zero() {
				part = y * after / pool.Held("bb")
			}
			if part > pool.Zero() {
				share = fair(part, out, out+pool.Held("Lu"), added)
			}
		}
	}
	amount := Narrow[uint64](share / pool.Thousand())
	if amount == 0 && share > pool.Zero() {
		amount = 1
	}
	Assert(amount > 0, pool.ErrNoLiquidity)
	pool.Send(txn.Sender, lp, amount)
	return amount
}

// fair is the positive root of X*X + X*(all-part) - part*out, if it is not zero
// and less than the new liquidity. Tokens that exist already carry fees.
func fair(part, out, all, added legacyuint) legacyuint {
	above := part >= all
	gap := pool.Zero()
	if above {
		gap = part - all
	} else {
		gap = all - part
	}
	next := LegacySqrt(gap*gap + LegacyBytes("\x04")*part*out)
	if above {
		next += gap
	} else {
		next -= gap
	}
	next /= pool.Two()
	if next > pool.Zero() && next < added {
		return next
	}
	return added
}

func removeLiquidity() {
	lp := common.Number(5)
	b := common.Number(4)
	a := common.Number(3)
	t := Group(txn.GroupIndex - 1)
	Assert(t.TypeEnum == tx.KindAssetTransfer, pool.ErrKind)
	provider := common.Number(2)
	config := common.Number(1)
	pool.SamePool(a, b, lp)
	Assert(t.AssetReceiver == app.Address, pool.ErrReceiver)
	Assert(t.XferAsset == lp, pool.ErrAsset)
	_ = pool.Identity(config, provider)
	common.TopUp()
	common.TopUp()
	amount := Legacy(t.AssetAmount)
	share := amount * pool.Thousand()
	out := pool.Distributed(lp, amount)
	if out > pool.Zero() {
		fees := pool.Held("Lu") * share / out
		share += fees
		pool.Shrink("Lu", fees)
	}
	payOut(LegacyBytes(pool.Pack(share)), a, b, false)
	pool.Answer(share / pool.Thousand())
}

func removeLiquidityAdmin() {
	amount := pool.Wide(5)
	lp := common.Number(4)
	b := common.Number(3)
	a := common.Number(2)
	config := common.Number(1)
	pool.SamePool(a, b, lp)
	pool.Executive(config, true)
	common.TopUp()
	common.TopUp()
	if amount == pool.Zero() {
		amount = pool.Held("Lb")
	}
	Assert(amount <= pool.Held("Lb"), "more than the fees")
	pool.Shrink("Lb", amount)
	payOut(amount, a, b, true)
	pool.Answer(amount / pool.Thousand())
}

// payOut sends a share of both assets. Only the executive may ask for nothing.
func payOut(share legacyuint, a, b uint64, empty bool) {
	first, sentA := pool.Release(share, a, "a")
	second, sentB := pool.Release(share, b, "b")
	Assert(empty || sentA > 0 || sentB > 0, "nothing to send")
	x := pool.Held("ab") - first
	y := pool.Held("bb") - second
	pool.Keep("ab", x)
	pool.Keep("bb", y)
	pool.Keep("L", pool.Measure())
}

func distribute() {
	amountB := pool.Wide(5)
	amountA := pool.Wide(4)
	b := common.Number(3)
	a := common.Number(2)
	config := common.Number(1)
	common.TopUp()
	common.TopUp()
	pool.SameAssets(a, b)
	pool.Executive(config, true)
	x := pool.Held("ab") + amountA
	y := pool.Held("bb") + amountB
	if amountA == LegacyBytes("\x01") {
		x = Legacy(pool.Available(a)) * pool.Held("ad")
	}
	if amountB == LegacyBytes("\x01") {
		y = Legacy(pool.Available(b)) * pool.Held("bd")
	}
	pool.Keep("ab", x)
	pool.Keep("bb", y)
	covered(a, b)
	before := pool.Held("L")
	gain := pool.Raise(before) - before
	pool.Credit(gain)
	pool.Reprice()
	pool.Answer(gain)
}

func withdraw() {
	amountB := common.Number(5)
	amountA := common.Number(4)
	b := common.Number(3)
	a := common.Number(2)
	config := common.Number(1)
	pool.SameAssets(a, b)
	pool.Executive(config, true)
	if amountA > 0 {
		pool.Send(txn.Sender, a, amountA)
	}
	if amountB > 0 {
		pool.Send(txn.Sender, b, amountB)
	}
	covered(a, b)
	pool.Reply(Itob(amountA + amountB))
}

// appCall pays and then calls any application with two arguments. Without a
// payment it does nothing. Do not pass accounts, applications or assets: a call
// with any of these lists fails, because the AVM refuses them.
func appCall() {
	args := txn.ApplicationArgs[6]
	accounts := common.Tail(5)
	assets := common.Tail(4)
	apps := common.Tail(3)
	call := txn.ApplicationArgs[2]
	pool.Executive(common.Number(1), true)
	ScratchPut(255, call) // also left there by the deployed program
	amount := ExtractUint64(call, 0)
	if amount > 0 {
		lists := len(apps)/8+len(assets)/8+len(accounts)/32 > 0
		InnerBegin(pay)
		InnerSet(Receiver, AsAddress(Extract(call, 8, 32)))
		InnerSet(Amount, amount)
		InnerFee(0)
		InnerNext(appl)
		InnerSet(ApplicationID, ExtractUint64(call, 40))
		if lists {
			InnerAppend(Accounts, AsAddress(accounts))
		}
		InnerAppend(ApplicationArgs, pool.Element(args, 0))
		InnerAppend(ApplicationArgs, pool.Element(args, 1))
		Assert(!lists, "lists")
		InnerSet(Note, pool.Piece(call, pool.Size(call, 56)))
		InnerFee(ExtractUint64(call, 48))
		InnerSet(OnCompletion, tx.ActionNoOp)
		InnerSubmit()
	}
	covered(common.Stored("a"), common.Stored("b"))
}

//tealgo:clear version-only
func Clear() {}
