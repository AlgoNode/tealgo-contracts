// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms at the end of the same text, see the file LICENSE-2025.
// It comes without any warranty. The additional terms give
// no right to use the Biatec trademarks.
// Source: contracts/BiatecPoolProvider.algo.ts at 595a7bdd.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=16,2 extra=1
package biatecprovider

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/common"
import "tealgo/tx"
import "tealgo/ledger"

// The pool provider of Biatec, mainnet application 3074197785. It creates the
// liquidity pools from a stored program, lists each pool that reports itself and
// keeps prices and volumes of its trades. The router and the bodies keep the
// order of checks of the deployed program, which decodes its arguments from the
// last to the first.

const version bytes = "BIATEC-PP-01-05-03"

// The program of the pools is in three boxes of up to 4,096 bytes. A pool gets
// the first two, all that an application may have.
const (
	first  bytes  = "capb1"
	second bytes  = "capb2"
	third  bytes  = "capb3"
	page   uint64 = 4096
)

// The statistics of a pool are in a box "p" with its number, those of all pools
// for a pair of assets in a box "s" with both assets. They have the two assets,
// the class, the last price and a part for each of the four periods. A part has
// the length of the period, the numbers of the current one and those of the one
// before: volumes, fees, average price and time.
const (
	header  uint64 = 32
	part    uint64 = 104
	numbers uint64 = 48
)

// tradeEvent(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
const trade bytes = "\xfc\x97\xea\x3c"

var ErrClass = errors.New("class")

//tealgo:router
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call UpdateApplication updateApplication(uint64,byte[])void
//tealgo:wire call NoOp bootstrap(uint64)void
//tealgo:wire call NoOp getCurrentStatus(uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp setNativeTokenName(uint64,byte[])void
//tealgo:wire call NoOp loadCLAMMContractData(uint64,uint64,uint64,byte[])void
//tealgo:wire call NoOp noop(uint64)void
//tealgo:wire call NoOp deployPool(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp registerPool()void
//tealgo:wire call NoOp registerTrade(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp withdrawExcessAssets(uint64,uint64,uint64)uint64
//tealgo:wire call NoOp getPrice(uint64,uint64,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp calculateAssetBWithdrawOnLpDeposit(uint256,uint256,uint256)uint256
func Approve() bool {
	if txn.ApplicationID == 0 {
		Assert(txn.OnCompletion == tx.ActionNoOp, common.ErrAction)
		Assert(txn.ApplicationArgs[0] == Selector("createApplication()void"), "create.selector")
		create()
		return true
	}
	if txn.OnCompletion == tx.ActionUpdateApplication {
		Assert(txn.ApplicationArgs[0] == Selector("updateApplication(uint64,byte[])void"), "update.selector")
		next := common.Tail(2)
		byUpdater(common.Number(1), true)
		Log(version)
		Log(next)
		GPut("scver", next)
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, common.ErrAction)
	switch txn.ApplicationArgs[0] {
	case Selector("bootstrap(uint64)void"):
		config := common.Number(1)
		Assert(txn.Sender == app.Creator, "creator only")
		GPut("B", config)
		common.Running(config)
	case Selector("getCurrentStatus(uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		Log(common.Result + statistics("p"+Itob(common.Number(1))))
	case Selector("setNativeTokenName(uint64,byte[])void"):
		name := common.Tail(2)
		byUpdater(common.Number(1), true)
		if len(name) >= 2 && Extract(name, 0, 1) == "\x00" {
			name = Extract(name, 2, len(name)-2)
		}
		Assert(len(name) > 0, "no name")
		GPut("nt", name)
	case Selector("loadCLAMMContractData(uint64,uint64,uint64,byte[])void"):
		load()
	case Selector("noop(uint64)void"):
		_ = common.Number(1)
	case Selector("deployPool(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64"):
		deploy()
	case Selector("registerPool()void"):
		registerPool()
	case Selector("registerTrade(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)void"):
		registerTrade()
	case Selector("sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void"):
		online()
	case Selector("withdrawExcessAssets(uint64,uint64,uint64)uint64"):
		amount := common.Number(3)
		id := common.Number(2)
		executive(common.Number(1))
		if id == 0 {
			itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: amount, Fee: 0})
		} else {
			itxn.Submit(itxn.AssetTransfer{Receiver: txn.Sender, Asset: id, Amount: amount, Fee: 0})
		}
		Log(common.Result + Itob(amount))
	case Selector("getPrice(uint64,uint64,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		pool := common.Number(3)
		b := common.Number(2)
		a := common.Number(1)
		if pool > 0 {
			Log(common.Result + ofPair("p"+Itob(pool), a, b))
		} else {
			Log(common.Result + statistics("s"+Itob(a)+Itob(b)))
		}
	case Selector("calculateAssetBWithdrawOnLpDeposit(uint256,uint256,uint256)uint256"):
		liquidity := wide(3)
		balance := wide(2)
		Log(common.Result + Encode(Narrow[uint256](balance*wide(1)/liquidity)))
	default:
		Trap()
	}
	return true
}

func wide(i uint64) biguint {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == 32, "argument width")
	return BigBytes(raw)
}

func create() {
	Log(version)
	GPut("p1", ledger.Minute)
	GPut("p2", ledger.Day)
	GPut("p3", ledger.Week)
	GPut("p4", ledger.Year)
	GPut("rpi", 1)
	for i := range 10 {
		GPut(recent(i+1), 0)
	}
	GPut("scver", version)
	GPut("nt", "ALGO")
}

// recent is the key of one of the last ten pools, by a number from 1.
func recent(n uint64) bytes {
	if n == 10 {
		return "rp10"
	}
	return "rp" + Extract(Itob(n+48), 7, 1)
}

// Settings are in the state of another application.

func configured(config uint64) { Assert(config == common.Stored("B"), "wrong configuration") }

func byUpdater(config uint64, mustRun bool) {
	configured(config)
	who, found := OtherGlobalRaw(config, "u")
	Assert(found, common.ErrSetting)
	Assert(AddressBytes(txn.Sender) == CellBytes(who), "updater only")
	if mustRun {
		common.Running(config)
	}
}

// executive admits only the account that collects the fees.
func executive(config uint64) {
	configured(config)
	who, found := OtherGlobalRaw(config, "ef")
	Assert(found, common.ErrSetting)
	common.Running(config)
	Assert(AddressBytes(txn.Sender) == CellBytes(who), "executive only")
}

// load stores a piece of the program. The first piece makes the boxes anew.
func load() {
	data := common.Tail(4)
	offset := common.Number(3)
	size := common.Number(2)
	byUpdater(common.Number(1), false)
	_, found := BoxLen(first)
	if found && offset == 0 {
		_ = BoxDelete(first)
		_ = BoxDelete(second)
		_ = BoxDelete(third)
		found = false
	}
	if !found {
		_ = BoxCreate(first, within(size, 0))
		_ = BoxCreate(second, within(size, page))
		_ = BoxCreate(third, within(size, 2*page))
	}
	if offset < page {
		BoxReplace(first, offset, data)
	} else if offset < 2*page {
		BoxReplace(second, offset-page, data)
	} else if offset < 3*page {
		BoxReplace(third, offset-2*page, data)
	}
}

// within is how much of the program is in the box that starts at a position.
func within(size, from uint64) uint64 {
	if size < from {
		return 0
	}
	return min(size-from, page)
}

func deploy() {
	class := common.Number(9)
	start := common.Number(8)
	high := common.Number(7)
	low := common.Number(6)
	fee := common.Number(5)
	seed := Group(txn.GroupIndex - 1)
	Assert(seed.TypeEnum == tx.KindPayment, "seed kind")
	provider := common.Number(4)
	config := common.Number(3)
	b := common.Number(2)
	a := common.Number(1)
	Assert(seed.Receiver == app.Address, "seed receiver")
	Assert(seed.Amount >= 5_000_000, "seed amount")
	Assert(class <= 4, ErrClass)
	configured(config)
	itxn.Submit(itxn.ApplicationCall{ApprovalProgramPages: []bytes{program(first), program(second)}, ClearStateProgram: "\x0a",
		GlobalNumUint: 10, GlobalNumByteSlice: 11, ExtraProgramPages: 3,
		ApplicationArgs: []bytes{Selector("createApplication()void")}, Fee: 0})
	pool := InnerField(0, CreatedApplicationID)
	home, _ := AppParam(pool, AppAddress)
	itxn.Submit(itxn.Payment{Receiver: home, Amount: 450_000, Fee: 0},
		itxn.ApplicationCall{ApplicationID: pool, ApplicationArgs: []bytes{
			Selector("bootstrap(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64"),
			Itob(a), Itob(b), Itob(config), Itob(provider), Itob(fee), Itob(low), Itob(high), Itob(start), Itob(class),
		}, Assets: []uint64{a, b}, Applications: []uint64{config, provider}, Fee: 0})
	n := common.Stored("rpi") + 1
	GPut("rpi", n)
	if n > 10 {
		n = 1
		GPut("rpi", n)
	}
	GPut(recent(n), pool)
	Log(common.Result + Itob(pool))
}

func program(name bytes) bytes {
	code, found := BoxGet(name)
	Assert(found, "no program")
	return code
}

// registerPool is called by the pool itself at the end of its start.
func registerPool() {
	pool := app.CallerID
	a := common.Setting(pool, "a")
	b := common.Setting(pool, "b")
	class := common.Setting(pool, "c")
	low := common.Setting(pool, "pMin")
	high := common.Setting(pool, "pMax")
	fee := common.Setting(pool, "f")
	token := common.Setting(pool, "lp")
	price := common.Setting(pool, "price")
	own := "p" + Itob(pool)
	_, found := BoxLen(own)
	Assert(!found, "pool is registered")
	pair := Itob(a) + Itob(b)
	settings := pair + Itob(low) + Itob(high) + Itob(fee)
	config := "pc" + settings + Itob(class)
	_, found = BoxLen(config)
	Assert(!found, "settings are registered")
	BoxPut(config, Itob(pool))
	Assert(class <= 255, ErrClass)
	BoxPut("fc"+Itob(pool)+settings+Itob(token)+Extract(Itob(class), 7, 1), Itob(pool))
	known := false
	for i := range 10 {
		known = pool == common.Stored(recent(i+1))
		if known {
			break
		}
	}
	Assert(known, "not a recent pool")
	total := "s" + pair
	_, found = BoxLen(total)
	if found {
		price = Btoi(BoxExtract(total, 24, 8))
	}
	row := pair + Itob(class) + Itob(price)
	for i := range 4 {
		row = row + Itob(period(i)) + common.None + common.None + common.None
	}
	BoxPut(own, row)
	if !found {
		BoxPut(total, row)
	}
}

func period(i uint64) uint64 { return common.Stored(Extract("p1p2p3p4", 2*i, 2)) }

func registerTrade() {
	scale := common.Number(10)
	feeB := common.Number(9)
	feeA := common.Number(8)
	amountB := common.Number(7)
	amountA := common.Number(6)
	to := common.Number(5)
	from := common.Number(4)
	b := common.Number(3)
	a := common.Number(2)
	pool := common.Number(1)
	common.TopUp()
	common.TopUp()
	Assert(pool == app.CallerID, "pool only")
	Assert(scale == common.Unit, "scale")
	Log(trade + Itob(pool) + Itob(a) + Itob(b) + Itob(from) + Itob(to) + Itob(amountA) + Itob(amountB) + Itob(feeA) + Itob(feeB) + Itob(scale))
	record("p"+Itob(pool), a, b, from, to, amountA, amountB, feeA, feeB)
	record("s"+Itob(a)+Itob(b), a, b, from, to, amountA, amountB, feeA, feeB)
}

func statistics(name bytes) bytes {
	row, found := BoxGet(name)
	Assert(found, "no statistics")
	return row
}

func word(data bytes, at uint64) uint64 { return ExtractUint64(data, at) }

// ofPair returns the statistics if they are of these two assets.
func ofPair(name bytes, a, b uint64) bytes {
	row := statistics(name)
	Assert(word(row, 0) == a, "asset a")
	Assert(word(row, 8) == b, "asset b")
	return row
}

// record adds a trade to the current part of each period.
func record(name bytes, a, b, from, to, amountA, amountB, feeA, feeB uint64) {
	row := ofPair(name, a, b)
	Assert(amountA > 0 && amountB > 0, "no amount")
	netA := amountA - feeA
	netB := amountB - feeB
	price := (from + to) / 2
	out := Extract(row, 0, 24) + Itob(price)
	for i := range 4 {
		length := period(i)
		at := header + i*part
		now := Extract(row, at+8, numbers)
		before := Extract(row, at+8+numbers, numbers)
		time := word(now, 40)
		turn := global.LatestTimestamp / length
		if time/length != turn {
			before = now
			now = common.None + Extract(now, 32, 8)
			if time == 0 {
				time = global.LatestTimestamp
			} else {
				time = turn * length
			}
		}
		feesA := word(now, 16) + feeA
		feesB := word(now, 24) + feeB
		volume := word(now, 8)
		all := volume + netB
		high, low := MulWide(volume, word(now, 32))
		more, rest := MulWide(netB, price)
		low = AddWrap(low, rest)
		if low < rest {
			high++
		}
		average := DivWide(high+more, low, all)
		out = out + Extract(row, at, 8) + Itob(word(now, 0)+netA) + Itob(all) + Itob(feesA) + Itob(feesB) + Itob(average) + Itob(time) + before
	}
	BoxReplace(name, 0, out)
}

func online() {
	fee := common.Number(8)
	dilution := common.Number(7)
	last := common.Number(6)
	start := common.Number(5)
	proofKey := common.Tail(4)
	selection := common.Tail(3)
	vote := common.Tail(2)
	executive(common.Number(1))
	itxn.Submit(itxn.KeyRegistration{SelectionPK: selection, StateProofPK: proofKey, VoteFirst: start,
		VoteKeyDilution: dilution, VoteLast: last, VotePK: vote, Fee: fee})
}

//tealgo:clear version-only
func Clear() {}
