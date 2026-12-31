// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms. The original changed its license files between the revisions
// of the contracts, so this package has both: the files ../LICENSE and
// ../LICENSE-ADDITIONAL-TERMS.md, and the file ../LICENSE-2025. It comes without any warranty. The additional terms
// give no right to use the Biatec trademarks.
// Source: contracts/BiatecClammPool.algo.ts at 76d847ea and 4e2fd246.
// Changed on 2026-12-26 to 2026-12-28: rewritten in TealGo.

//tealgo:package
package pool

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/biatec/common"
import "tealgo/tx"

// What both pools of Biatec have word for word, the ports biatec.go and
// biatec0604.go: the state, the checks of the assets and the sender, deposits
// and payments, the swap, the status and the key registration. The setup, both
// ways of liquidity and the forwarded calls differ and stay in the contracts.

const (
	Supply  uint64 = 18_000_000_000_000_000_000
	reserve uint64 = 1_000_000
)

// poolProvider is what a pool calls of the pool provider.
type poolProvider interface {
	RegisterPool()
	RegisterTrade(pool, assetA, assetB, from, to, amountA, amountB, feeA, feeB, scale uint64)
}

var (
	ErrProvider    = errors.New("wrong provider")
	ErrToken       = errors.New("lp asset")
	ErrKind        = errors.New("deposit kind")
	ErrReceiver    = errors.New("deposit receiver")
	ErrSender      = errors.New("deposit sender")
	ErrAsset       = errors.New("deposit asset")
	ErrAmount      = errors.New("zero amount")
	ErrNoLiquidity = errors.New("no liquidity")
)

func Wide(i uint64) legacyuint {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == 32, "argument width")
	return LegacyBytes(raw)
}

func Reply(data bytes)        { Log(common.Result + data) }
func Answer(n legacyuint)     { Reply(Pack(n)) }
func Pack(n legacyuint) bytes { return Encode(Narrow[uint256](n)) }

func Held(key bytes) legacyuint {
	n, _ := GRaw(key)
	return LegacyBytes(CellBytes(n))
}

func Keep(key bytes, n legacyuint)   { GPut(key, Pack(n)) }
func Grow(key bytes, n legacyuint)   { Keep(key, Held(key)+n) }
func Shrink(key bytes, n legacyuint) { Keep(key, Held(key)-n) }

func Configured(config uint64) { Assert(config == common.Stored("bc"), "wrong configuration") }

// Executive admits only the account that collects the fees.
func Executive(config uint64, mustRun bool) {
	Configured(config)
	who, found := OtherGlobalRaw(config, "ef")
	Assert(found, common.ErrSetting)
	if mustRun {
		common.Running(config)
	}
	Assert(AddressBytes(txn.Sender) == CellBytes(who), "executive only")
}

func Register() {
	done, _ := GRaw("s")
	Assert(GetBit(CellBytes(done), 0) == 0, "registered")
	pools := common.Setting(common.Stored("bc"), "p")
	poolProvider{ApplicationID: pools, Fee: 0}.RegisterPool()
	GPut("s", "\x80")
}

// Precision is the factor from the units of an asset to base scale.
func Precision(id uint64) legacyuint {
	decimals := 6
	if id > 0 {
		decimals, _ = AssetParam(id, AssetDecimals)
	}
	Assert(decimals <= 9, "decimals")
	return Legacy(Pow(10, 9-decimals))
}

func OptIn(id uint64) {
	if id > 0 {
		Send(app.Address, id, 0)
	}
}

func Send(to address, id, amount uint64) {
	if id == 0 {
		itxn.Submit(itxn.Payment{Receiver: to, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Receiver: to, Asset: id, Amount: amount, Fee: 0})
	}
}

func SameAssets(a, b uint64) {
	Assert(a == common.Stored("a"), "asset a")
	Assert(b == common.Stored("b"), "asset b")
}

func SamePool(a, b, lp uint64) {
	SameAssets(a, b)
	Assert(lp == common.Stored("lp"), ErrToken)
}

func holding(id uint64) uint64 {
	n, _ := Holding(app.Address, id, AssetBalance)
	return n
}

// Holds is what the account could pay out now.
func Holds(id uint64) uint64 {
	if id == 0 {
		return Balance(app.Address) - MinBalance(app.Address)
	}
	return holding(id)
}

// Available keeps a fixed reserve instead of the minimum balance.
func Available(id uint64) uint64 {
	if id == 0 {
		return Balance(app.Address) - reserve
	}
	return holding(id)
}

// The state of one side of the pool has keys that start with "a" or "b". The
// balance in base scale ends with "b" and the factor to it with "d". The factor
// is at most 10^9, so amounts in base scale take 12 bytes.
func Backed(id uint64, side bytes, recorded legacyuint) {
	Assert(Legacy(Available(id))*Held(side+"d") >= recorded, "not backed")
}

// Identity returns what the identity provider knows about the sender.
func Identity(config, provider uint64) bytes {
	Configured(config)
	Assert(provider == common.Setting(config, "i"), "wrong identity provider")
	itxn.Submit(itxn.ApplicationCall{ApplicationArgs: []bytes{
		Selector("getUserShort(address,uint8)(uint8,uint64,uint64,uint64,bool)"), AddressBytes(txn.Sender), "\x01",
	}, Fee: 0, ApplicationID: provider})
	log := InnerField(0, LastLog)
	user := Extract(log, 4, len(log)-4)
	ScratchPut(255, user) // where the deployed program leaves it for later calls
	Assert(GetBit(user, 200) == 0, "locked user")
	class := Btoi(Extract(user, 1, 8))
	Assert(class >= common.Stored("c"), "class is too low")
	Assert(class <= 4, "class is too high")
	common.Running(config)
	return user
}

// Paid checks a deposit and returns it in base scale.
func Paid(at, id uint64, side bytes) legacyuint {
	t := Group(at)
	if id > 0 {
		Assert(t.TypeEnum == tx.KindAssetTransfer, ErrKind)
		amount := Legacy(t.AssetAmount) * Held(side+"d")
		Assert(t.AssetReceiver == app.Address, ErrReceiver)
		Assert(t.XferAsset == id, ErrAsset)
		return amount
	}
	Assert(t.TypeEnum == tx.KindPayment, ErrKind)
	amount := Legacy(t.Amount) * Held(side+"d")
	Assert(t.Receiver == app.Address, ErrReceiver)
	return amount
}

// Add books a deposit and returns the liquidity before and after it.
func Add(x, y legacyuint) (legacyuint, legacyuint) {
	common.TopUp()
	before := Held("L")
	Grow("ab", x)
	Grow("bb", y)
	return before, Raise(before)
}

// Raise stores the new liquidity. It may not fall by more than the rounding
// of the assets, and then the old value stays.
func Raise(old legacyuint) legacyuint {
	next := Measure()
	if next < old {
		a := Held("ad")
		b := Held("bd")
		Assert(old-next <= a*b+a+b, "liquidity drop")
		next = old
	}
	Keep("L", next)
	return next
}

func Reprice() { GPut("price", Narrow[uint64](current())) }

func current() legacyuint {
	return Spot(Held("ab"), Held("bb"), Held("pMinS"), Held("pMaxS"), Held("L"))
}

func Measure() legacyuint {
	x := Held("ab")
	y := Held("bb")
	low := common.Stored("pMin")
	high := common.Stored("pMax")
	if low == high {
		return Flat(x, y, Legacy(low))
	}
	lowRoot := Held("pMinS")
	highRoot := Held("pMaxS")
	d := Root(Plain(x), Plain(y), Big(low), Big(high), Plain(lowRoot), Plain(highRoot))
	return Solve(x, y, lowRoot, highRoot, d)
}

func Release(share legacyuint, id uint64, side bytes) (legacyuint, uint64) {
	due := Portion(share, Held(side+"b"), Held("L"))
	amount := Narrow[uint64](due / Held(side+"d"))
	if amount > 0 {
		Send(txn.Sender, id, amount)
	}
	return due, amount
}

func Swap() {
	least := common.Number(6)
	b := common.Number(5)
	a := common.Number(4)
	t := Group(txn.GroupIndex - 1)
	pools := common.Number(3)
	provider := common.Number(2)
	config := common.Number(1)
	common.TopUp()
	common.TopUp()
	common.TopUp()
	common.TopUp()
	SameAssets(a, b)
	Assert(a != b, "staking pool")
	var amount uint64
	var forward bool
	if t.TypeEnum == tx.KindPayment {
		Assert(a == 0 || b == 0, "no native asset")
		amount = t.Amount
		Assert(amount > 0, ErrAmount)
		Assert(t.Receiver == app.Address, ErrReceiver)
		Assert(t.Sender == txn.Sender, ErrSender)
		forward = a == 0
	} else {
		Assert(t.TypeEnum == tx.KindAssetTransfer, ErrKind)
		amount = t.AssetAmount
		Assert(amount > 0, ErrAmount)
		Assert(t.AssetReceiver == app.Address, ErrReceiver)
		Assert(t.Sender == txn.Sender, ErrSender)
		Assert(t.XferAsset == a || t.XferAsset == b, ErrAsset)
		forward = t.XferAsset == a
	}
	Assert(pools == common.Setting(config, "p"), ErrProvider)
	user := Identity(config, provider)
	fee := Legacy(common.Stored("f")) * Legacy(Btoi(Extract(user, 9, 8))) / Legacy(Btoi(Extract(user, 17, 8)))
	from, sent := "b", 0
	if forward {
		from = "a"
		sent = trade("a", "b", b, amount, least, One()-fee)
	} else {
		sent = trade("b", "a", a, amount, least, One()-fee)
	}
	before := Held("L")
	after := Raise(before)
	Assert(after > Zero(), ErrNoLiquidity)
	gain := after - before
	x, y, feeA, feeB := sent, amount, 0, Narrow[uint64](Held(from+"b")*gain/after)
	if forward {
		x, y, feeA, feeB = amount, sent, feeB, 0
	}
	Credit(gain)
	next := current()
	Assert(sent > 0, "nothing traded")
	poolProvider{ApplicationID: pools, Fee: 0}.RegisterTrade(app.ID, a, b, common.Stored("price"), Narrow[uint64](next),
		x*Btoi(word(Held("ad"))), y*Btoi(word(Held("bd"))), feeA, feeB, common.Unit)
	GPut("price", Narrow[uint64](next))
	Answer(Legacy(sent))
}

// trade takes one asset and sends the other. It returns the amount sent.
func trade(from, to bytes, id, amount, least uint64, part legacyuint) uint64 {
	taken := Legacy(amount) * Held(from+"d")
	input := taken * part / One()
	due := Zero()
	if from == "a" {
		due = SellA(input, Held("ab"), Held("bb"), Held("pMinS"), Held("pMaxS"), Held("L"))
	} else {
		due = SellB(input, Held("ab"), Held("bb"), Held("pMinS"), Held("pMaxS"), Held("L"))
	}
	if due > Held(to+"b") {
		due = Held(to + "b")
	}
	units := due / Held(to+"d")
	if units*Held(to+"d") != due {
		units -= LegacyBytes("\x01")
		due = units * Held(to+"d")
	}
	sent := Narrow[uint64](units)
	Assert(sent >= least, "less than the minimum")
	Send(txn.Sender, id, sent)
	Grow(from+"b", taken)
	Shrink(to+"b", due)
	return sent
}

// Credit splits new liquidity between the users and the operator.
func Credit(gain legacyuint) {
	fee, found := OtherGlobalRaw(common.Stored("bc"), "f")
	Assert(found, common.ErrSetting)
	cut := LegacyBytes(CellBytes(fee))
	if cut == Zero() {
		Grow("Lu", gain)
	} else {
		users := gain * (One() - cut) / One()
		Grow("Lu", users)
		Grow("Lb", gain-users)
	}
}

// Size reads a length of two bytes, as in front of dynamic values.
func Size(data bytes, at uint64) uint64 { return Btoi(Extract(data, at, 2)) }

// Piece returns the dynamic bytes whose length is at a position.
func Piece(data bytes, at uint64) bytes { return Extract(data, at+2, Size(data, at)) }

func Element(list bytes, i uint64) bytes { return Piece(list, Size(list, 2+2*i)+2) }

func Online() {
	fee := common.Number(8)
	dilution := common.Number(7)
	last := common.Number(6)
	first := common.Number(5)
	proof := common.Tail(4)
	selection := common.Tail(3)
	vote := common.Tail(2)
	Executive(common.Number(1), false)
	itxn.Submit(itxn.KeyRegistration{SelectionPK: selection, StateProofPK: proof, VoteFirst: first,
		VoteKeyDilution: dilution, VoteLast: last, VotePK: vote, Fee: fee})
}

func word(n legacyuint) bytes {
	Assert(BitLen(Magnitude(n)) <= 64, "does not fit")
	return Extract(Magnitude(n), 24, 8)
}

func Status() {
	lp := common.Number(4)
	b := common.Number(3)
	a := common.Number(2)
	config := common.Number(1)
	Configured(config)
	SameAssets(a, b)
	Assert(common.Stored("lp") == lp, ErrToken)
	fee, found := OtherGlobalRaw(common.Stored("bc"), "f")
	Assert(found, common.ErrSetting)
	realA := Holds(a)
	realB := Holds(b)
	out := Itob(common.Unit) + word(Held("ab")) + word(Held("bb")) + Itob(realA) + Itob(realB)
	out = out + word(Held("pMinS")) + word(Held("pMaxS")) + word(Held("L"))
	out += Itob(Narrow[uint64](Distributed(lp, Zero())))
	out = out + word(Held("Lu")) + word(Held("Lb")) + Itob(common.Stored("a")) + Itob(common.Stored("b")) + Itob(common.Stored("lp"))
	out = out + Itob(common.Stored("price")) + Itob(common.Stored("f")) + word(LegacyBytes(CellBytes(fee))) + Itob(common.Stored("c"))
	Reply(out)
}
