// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms, see the files LICENSE and LICENSE-ADDITIONAL-TERMS.md.
// It comes without any warranty. The additional terms give no
// right to use the Biatec trademarks.
// Source: contracts/BiatecClammPool.algo.ts at 76d847ea.
// Changed on 2026-12-26 to 2026-12-28: rewritten in TealGo.

//tealgo:app global=10,11 extra=3
package biatec

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/common"
import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/pool"
import "tealgo/tx"

// The concentrated liquidity pool of Biatec, mainnet application 3136517663,
// ported from contracts/BiatecClammPool.algo.ts of scholtz/BiatecCLAMM, which
// is under AGPL-3.0 with additional terms on its trademarks. The router and
// the bodies keep the order of checks of the deployed program, which decodes
// its arguments from the last to the first.
//
// Balances, liquidity and prices of the pool are 32-byte numbers in base scale,
// which has nine decimals. The deployed program runs on AVM version 10. There
// byte math fails on an operand of more than 64 bytes, and a product of three
// arguments can be longer. The type legacyuint keeps that limit.

const version bytes = "BIATEC-CLAMM-01-06-08"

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
//tealgo:wire call NoOp reconcileLiquidity(uint64,uint64,uint64,uint64)uint256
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
	case Selector("reconcileLiquidity(uint64,uint64,uint64,uint64)uint256"):
		reconcile()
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

// native is the name of the coin of this chain.
func native() bytes {
	genesis := global.GenesisHash
	if genesis == FromBase64("r20fSQI8gWe/kFZziNonSPCXLwcQmH/nxROvnnueWOk=") {
		return "Voi"
	}
	if genesis == FromBase64("PgeQVJJgx/LYKJfIEz7dbfNPuXmDyJ+O7FwQ4XL9tE8=") {
		return "Aramid"
	}
	return "Algo"
}

func label(id uint64) bytes {
	if id == 0 {
		return native()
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
	if a == b {
		pool.Backed(a, "a", LegacyBytes(pool.Pack(pool.Held("ab")+pool.Held("bb"))))
	} else {
		pool.Backed(a, "a", pool.Held("ab"))
		pool.Backed(b, "b", pool.Held("bb"))
	}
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
	minted := mint(lp, after-before)
	if pool.Held("pMinS") != pool.Held("pMaxS") {
		pool.Reprice()
	}
	pool.Reply(Itob(minted))
}

// mint sends the new liquidity to the sender in tokens. Tokens that exist
// already carry fees, so their holders keep a part.
func mint(lp uint64, added legacyuint) uint64 {
	share := added
	if added > pool.Zero() {
		out := pool.Distributed(lp, pool.Zero())
		fees := pool.Held("Lu")
		if out > pool.Zero() && fees > pool.Zero() {
			share = added * out / (out + fees)
		}
	}
	amount := Narrow[uint64](share / pool.Thousand())
	Assert(amount > 0, pool.ErrNoLiquidity)
	if added > share {
		pool.Grow("Lu", added-share)
	}
	pool.Send(txn.Sender, lp, amount)
	return amount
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
	Assert(payOut(LegacyBytes(pool.Pack(share)), a, b), "nothing to send")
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
	_ = payOut(amount, a, b)
	pool.Answer(amount / pool.Thousand())
}

// payOut sends a share of both assets and reports whether anything was sent.
func payOut(share legacyuint, a, b uint64) bool {
	first, sentA := pool.Release(share, a, "a")
	second, sentB := pool.Release(share, b, "b")
	pool.Shrink("ab", first)
	pool.Shrink("bb", second)
	pool.Keep("L", pool.Measure())
	return sentA > 0 || sentB > 0
}

func reconcile() {
	lp := common.Number(4)
	b := common.Number(3)
	a := common.Number(2)
	config := common.Number(1)
	pool.SamePool(a, b, lp)
	pool.Executive(config, false)
	out := pool.Distributed(lp, pool.Zero())
	owned := out + pool.Held("Lu") + pool.Held("Lb")
	free := pool.Zero()
	if pool.Held("L") > owned {
		free = pool.Held("L") - owned
		if out > pool.Zero() {
			pool.Grow("Lu", free)
		} else {
			pool.Grow("Lb", free)
		}
	}
	pool.Answer(free)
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
		if a == b {
			x -= pool.Held("bb")
		}
	}
	if amountB == LegacyBytes("\x01") {
		y = Legacy(pool.Available(b)) * pool.Held("bd")
		if a == b {
			y -= x
		}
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

// appCall pays and then calls any application with one or two arguments.
func appCall() {
	args := txn.ApplicationArgs[6]
	_ = common.Tail(5)
	_ = common.Tail(4)
	_ = common.Tail(3)
	call := txn.ApplicationArgs[2]
	pool.Executive(common.Number(1), true)
	to := AddressBytes(app.Address)
	amount := Btoi(Extract(call, 0, 8))
	if amount > 0 {
		to = Extract(call, 8, 32)
	}
	id := Btoi(Extract(call, 40, 8))
	note := pool.Piece(call, pool.Size(call, 56))
	fee := Btoi(Extract(call, 48, 8))
	InnerBegin(pay)
	InnerSet(Receiver, AsAddress(to))
	InnerSet(Amount, amount)
	InnerFee(0)
	count := pool.Size(args, 0)
	if count != 1 {
		Assert(count == 2, "argument count")
	}
	InnerNext(appl)
	InnerSet(ApplicationID, id)
	InnerAppend(ApplicationArgs, pool.Element(args, 0))
	if count == 2 {
		InnerAppend(ApplicationArgs, pool.Element(args, 1))
	}
	InnerSet(Note, note)
	InnerFee(fee)
	InnerSet(OnCompletion, tx.ActionNoOp)
	ScratchPut(255, args) // also left there by the deployed program
	InnerSubmit()
	covered(common.Stored("a"), common.Stored("b"))
}

//tealgo:clear version-only
func Clear() {}
