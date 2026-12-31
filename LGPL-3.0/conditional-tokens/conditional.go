// SPDX-License-Identifier: LGPL-3.0-only
// Derived from Gnosis Conditional Tokens, by Gnosis.
// License: LGPL-3.0, see LICENSE and LICENSE.GPL.
// Source: github.com/gnosis/conditional-tokens-contracts at eeefca66eb46c800a9aaab88db2064a99026fde5,
// contracts/ConditionalTokens.sol, contracts/CTHelpers.sol and contracts/ERC1155/ERC1155.sol.
// Polygon cd_pm_ctf/source.sol in puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc.
// Translated ConditionalTokens and ERC1155 to TealGo, 2026-12-27 and 2026-12-28.

//tealgo:app extra=2
package conditional

import "tealgo/tx"

var (
	ErrUnprepared = errors.New("condition not prepared")
	ErrIndexSet   = errors.New("invalid index set")
)

type ConditionPreparation struct {
	ConditionID      [32]byte
	Oracle           [20]byte
	QuestionID       [32]byte
	OutcomeSlotCount uint256
}

//tealgo:bare create NoOp
func Install() {}

func condition(oracle [20]byte, question [32]byte, count uint256) [32]byte {
	return Decode[[32]byte](Hash(keccak256, oracle[:]+question[:]+Encode(count)))
}

//tealgo:method
func PrepareCondition(oracle [20]byte, question [32]byte, count uint256) {
	Assert(count <= 256, "too many outcome slots")
	Assert(count > 1, "too few outcome slots")
	id := condition(oracle, question, count)
	// Before resolution the entire payout vector is zero. Only its length
	// needs storage, even for an 8192-byte vector.
	Assert(BoxCreate(id[:], 8), "condition already prepared")
	BoxPut(id[:], Itob(Narrow[uint64](count)))
	Emit(ConditionPreparation{ConditionID: id, Oracle: oracle, QuestionID: question, OutcomeSlotCount: count})
}

//tealgo:readonly
func GetConditionId(oracle [20]byte, question [32]byte, count uint256) [32]byte {
	return condition(oracle, question, count)
}

// BN254 base field modulus p and (p+1)/4, for CTHelpers.sqrt.
const (
	prime    = FromHex("30644e72e131a029b85045b68181585d97816a916871ca8d3c208c16d87cfd47")
	exponent = FromHex("0c19139cb84c680a6e14116da060561765e05aa45a1c72a34f082305b61f3f52")
)

// Recover the requested y parity and check whether x lies on the curve.
func ordinate(x biguint, odd uint64) (bytes, bool) {
	EnsureBudget(4200, GroupCredit)
	p := BigBytes(prime)
	square := ((x*x%p)*x + Big(3)) % p
	y := BigBytes(ModExp(Magnitude(square), exponent, prime))
	if y*y%p != square {
		return ZeroBytes(32), false
	}
	if GetBit(Encode(Narrow[uint256](y)), 255) != odd {
		y = p - y
	}
	return Encode(Narrow[uint256](y)), true
}

// The Solidity loop tries consecutive x coordinates until a point exists.
// Each attempt buys its own budget. Exhaustion must fail, never return a
// different point or a partial result.
func child(id [32]byte, indexSet uint256) bytes {
	seed := Hash(keccak256, id[:]+Encode(indexSet))
	x := BigBytes(seed)
	for {
		x = (x + Big(1)) % BigBytes(prime)
		if y, ok := ordinate(x, GetBit(seed, 0)); ok {
			return Encode(Narrow[uint256](x)) + y
		}
	}
}

// Budget top-ups issue inner app calls, so this view uses a normal method.
//
//tealgo:method
func GetCollectionId(parent, id [32]byte, indexSet uint256) [32]byte {
	return collection(parent, id, indexSet)
}

func collection(parent, id [32]byte, indexSet uint256) [32]byte {
	point := child(id, indexSet)
	raw := parent[:]
	if raw != ZeroBytes(32) {
		// Solidity takes either high bit as odd, then clears both.
		odd := GetBit(raw, 0) | GetBit(raw, 1)
		x := SetBit(SetBit(raw, 0, 0), 1, 0)
		y, ok := ordinate(BigBytes(x), odd)
		Assert(ok, "invalid parent collection ID")
		Assert(BigBytes(x) < BigBytes(prime), "ecadd failed")
		point = CurveAdd(BN254g1, point, x+y)
	}
	return Decode[[32]byte](SetBit(point[:32], 1, GetBit(point, 511)))
}

//tealgo:clear
func Clear() bool { return true }

// Wallet keys use the low 160 bits of Keccak(public key). Reserve the
// zero-extended uint64 namespace for app calls (and the null address).
func actor() [20]byte {
	if app.CallerID != 0 && AddressBytes(txn.Sender) == Hash(sha512_256, "appID"+Itob(app.CallerID)) {
		return Decode[[20]byte](ZeroBytes(12) + Itob(app.CallerID))
	}
	raw := Hash(keccak256, AddressBytes(txn.Sender))[12:]
	Assert(raw[:12] != ZeroBytes(12))
	return Decode[[20]byte](raw)
}

func length(id [32]byte) uint256 {
	if _, exists := BoxLen(id[:]); !exists {
		return 0
	}
	return Narrow[uint256](Btoi(BoxExtract(id[:], 0, 8)))
}

//tealgo:readonly
func GetOutcomeSlotCount(id [32]byte) uint256 { return length(id) }

func payout(id [32]byte, offset uint64) uint256 {
	if size, _ := BoxLen(id[:]); size <= 8 {
		return 0
	}
	return Decode[uint256](BoxExtract(id[:], offset, 32))
}

//tealgo:readonly
func PayoutNumerators(id [32]byte, index uint256) uint256 {
	Assert(index < length(id), "payout index out of bounds")
	return payout(id, 40+32*Narrow[uint64](index))
}

//tealgo:readonly
func PayoutDenominator(id [32]byte) uint256 { return payout(id, 8) }

type ConditionResolution struct {
	ConditionID      [32]byte
	Oracle           [20]byte
	QuestionID       [32]byte
	OutcomeSlotCount uint256
	PayoutNumerators []uint256
}

// A single AVM call can log 1024 bytes total. Large ERC-1155 batches,
// redemptions and resolutions preserve the complete ARC-28 wire record
// across ordered create-and-delete child logs. Only the parent can attach
// a receipt to this app. A failed fragment rolls back the entire operation.
var writer = Program("LGPL-3.0/conditional-tokens/events/part.go")

type Writer interface{ Fragment(data bytes) }
type EventFragments struct{ Count uint16 }

func chunks(data bytes) uint64 {
	var offset, count uint64
	for offset < len(data) {
		size := min(len(data)-offset, 1024)
		Writer{Program: writer, OnCompletion: tx.ActionDeleteApplication, Fee: 0}.Fragment(Extract(data, offset, size))
		offset += size
		count++
	}
	return count
}

func extended(head, one, two, three bytes) {
	total := chunks(head) + chunks(one) + chunks(two) + chunks(three)
	Emit(EventFragments{Count: Narrow[uint16](total)})
}

func add(a, b uint256) uint256 { return Narrow[uint256](Big(a) + Big(b)) }

//tealgo:method
func ReportPayouts(question [32]byte, payouts []uint256) {
	resolve(question, payouts, []uint256{}, []uint256{})
}

// A single AVM stack value holds at most 127 encoded numerators.
//
//tealgo:method
func ReportPayoutChunks(question [32]byte, first, second, third []uint256) {
	resolve(question, first, second, third)
}

func writePayouts(id [32]byte, start uint64, values []uint256) uint256 {
	var total uint256
	for i := range len(values) {
		EnsureBudget(300, GroupCredit)
		total = add(total, values[i])
	}
	if len(values) > 0 {
		BoxReplace(id[:], 40+32*start, Encode(values)[2:])
	}
	return total
}

func resolve(question [32]byte, a, b, c []uint256) {
	n := len(a) + len(b) + len(c)
	Assert(n > 1, "too few outcomes")
	oracle := actor()
	count := Narrow[uint256](n)
	id := condition(oracle, question, count)
	Assert(length(id) == count, ErrUnprepared)
	Assert(payout(id, 8) == 0, "already resolved")
	BoxResize(id[:], 40+32*n)
	den := writePayouts(id, 0, a)
	den = add(den, writePayouts(id, len(a), b))
	den = add(den, writePayouts(id, len(a)+len(b), c))
	Assert(den > 0, "zero payout")
	BoxReplace(id[:], 8, Encode(den))
	EnsureBudget(350, GroupCredit)
	if n <= 28 {
		values := Decode[[]uint256](Itob(n)[6:] + BoxExtract(id[:], 40, 32*n))
		Emit(ConditionResolution{ConditionID: id, Oracle: oracle, QuestionID: question, OutcomeSlotCount: count, PayoutNumerators: values})
	} else {
		// The dynamic tail starts at byte 118 of the ARC-4 tuple.
		tag := Hash(sha512_256, "ConditionResolution(byte[32],byte[20],byte[32],uint256,uint256[])")[:4]
		extended(tag+id[:]+oracle[:]+question[:]+Encode(count)+Itob(118)[6:]+Itob(n)[6:], Encode(a)[2:], Encode(b)[2:], Encode(c)[2:])
	}
}

func position(token [20]byte, col [32]byte) uint256 {
	return Decode[uint256](Hash(keccak256, token[:]+col[:]))
}

//tealgo:readonly
func GetPositionId(collateral [20]byte, col [32]byte) uint256 { return position(collateral, col) }

//tealgo:readonly
func SupportsInterface(interfaceID [4]byte) bool {
	return interfaceID[:] == FromHex("01ffc9a7") || interfaceID[:] == FromHex("d9b67a26")
}

func balance(owner [20]byte, id uint256) uint256 {
	Assert(owner[:] != ZeroBytes(20), "zero balance owner")
	value, _ := BoxGet("B" + owner[:] + Encode(id))
	return Narrow[uint256](BigBytes(value))
}

//tealgo:readonly
func BalanceOf(owner [20]byte, id uint256) uint256 { return balance(owner, id) }

//tealgo:readonly
func BalanceOfBatch(owners [][20]byte, ids []uint256) []uint256 {
	Assert(len(owners) == len(ids), "balance length mismatch")
	var values []uint256
	for i := range len(ids) {
		values = append(values, balance(owners[i], ids[i]))
	}
	return values
}

func approved(owner, operator [20]byte) bool {
	_, ok := BoxLen("A" + owner[:] + operator[:])
	return ok
}

//tealgo:readonly
func IsApprovedForAll(owner, operator [20]byte) bool { return approved(owner, operator) }

type ApprovalForAll struct {
	Account  [20]byte
	Operator [20]byte
	Approved bool
}

//tealgo:method
func SetApprovalForAll(operator [20]byte, enabled bool) {
	owner := actor()
	key := "A" + owner[:] + operator[:]
	if enabled {
		BoxPut(key, "\x01")
	} else {
		_ = BoxDelete(key)
	}
	Emit(ApprovalForAll{Account: owner, Operator: operator, Approved: enabled})
}

type TransferSingle struct {
	Operator [20]byte
	From     [20]byte
	To       [20]byte
	ID       uint256
	Value    uint256
}
type TransferBatch struct {
	Operator [20]byte
	From     [20]byte
	To       [20]byte
	IDs      []uint256
	Values   []uint256
}

func move(from, to [20]byte, id, amount uint256) {
	EnsureBudget(400, GroupCredit)
	// Zero transfers still emit events and invoke receiver hooks. Do not
	// charge a box minimum balance for an absent zero-valued position.
	if amount == 0 {
		return
	}
	if from[:] != ZeroBytes(20) {
		old := balance(from, id)
		Assert(old >= amount, "insufficient balance")
		key := "B" + from[:] + Encode(id)
		if old == amount {
			_ = BoxDelete(key)
		} else {
			BoxPut(key, Encode(Narrow[uint256](Big(old)-Big(amount))))
		}
	}
	if to[:] != ZeroBytes(20) {
		BoxPut("B"+to[:]+Encode(id), Encode(add(balance(to, id), amount)))
	}
}

func accept(to, operator, from [20]byte, ids, amounts, data bytes, batch bool) {
	// ERC-1155 calls the receiver only if code exists at the destination.
	// AVM forbids app IDs below 256 and can interpret small values as slots.
	id := Btoi(to[12:])
	if to[:12] == ZeroBytes(12) && id >= 256 {
		_, deployed := AppParam(id, AppAddress)
		if !deployed {
			return
		}
		sig := Selector("onERC1155Received(byte[20],byte[20],uint256,uint256,byte[])byte[4]")
		magic := FromHex("f23a6e61")
		if batch {
			sig = Selector("onERC1155BatchReceived(byte[20],byte[20],uint256[],uint256[],byte[])byte[4]")
			magic = FromHex("bc197c81")
		}
		itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{sig, operator[:], from[:], ids, amounts, Encode(data)}, Fee: 0})
		Assert(InnerField(0, LastLog) == FromHex("151f7c75")+magic, "receiver refused transfer")
	}
}

func single(operator, from, to [20]byte, id, amount uint256, data bytes) {
	move(from, to, id, amount)
	Emit(TransferSingle{Operator: operator, From: from, To: to, ID: id, Value: amount})
	accept(to, operator, from, Encode(id), Encode(amount), data, false)
}

func multiple(operator, from, to [20]byte, ids, amounts []uint256, data bytes) {
	Assert(len(ids) == len(amounts), "batch length mismatch")
	for i := range len(ids) {
		move(from, to, ids[i], amounts[i])
	}
	EnsureBudget(500, GroupCredit)
	// A partition can also emit a single transfer and a position event.
	if len(ids) > 14 || (len(ids) > 7 && (from[:] == ZeroBytes(20) || to[:] == ZeroBytes(20))) {
		tag := Hash(sha512_256, "TransferBatch(byte[20],byte[20],byte[20],uint256[],uint256[])")[:4]
		first := Encode(ids)
		extended(tag+operator[:]+from[:]+to[:]+Itob(64)[6:]+Itob(64 + len(first))[6:], first, Encode(amounts), "")
	} else {
		Emit(TransferBatch{Operator: operator, From: from, To: to, IDs: ids, Values: amounts})
	}
	accept(to, operator, from, Encode(ids), Encode(amounts), data, true)
}

func authorize(from, to [20]byte) [20]byte {
	operator := actor()
	Assert(to[:] != ZeroBytes(20), "zero recipient")
	Assert(from[:] == operator[:] || approved(from, operator), "unauthorized")
	return operator
}

//tealgo:method
func SafeTransferFrom(from, to [20]byte, id, amount uint256, data bytes) {
	single(authorize(from, to), from, to, id, amount, data)
}

//tealgo:method
func SafeBatchTransferFrom(from, to [20]byte, ids, amounts []uint256, data bytes) {
	multiple(authorize(from, to), from, to, ids, amounts, data)
}

// A root partition exchanges collateral through the ERC20 application's
// own transfer and allowance checks. Only the authenticated caller funds
// the split and only that caller receives a merge or redemption.
func exchangeCollateral(token [20]byte, amount uint256, incoming bool) {
	Assert(token[:12] == ZeroBytes(12) && token[:] != ZeroBytes(20), "invalid token app")
	EnsureBudget(400, GroupCredit)
	InnerBegin(appl)
	InnerSet(ApplicationID, Btoi(token[12:]))
	if incoming {
		InnerAppend(ApplicationArgs, Selector("transferFrom(address,address,uint256)bool"))
		InnerAppend(ApplicationArgs, AddressBytes(txn.Sender))
		InnerAppend(ApplicationArgs, AddressBytes(app.Address))
	} else {
		InnerAppend(ApplicationArgs, Selector("transfer(address,uint256)bool"))
		InnerAppend(ApplicationArgs, AddressBytes(txn.Sender))
	}
	InnerAppend(ApplicationArgs, Encode(amount))
	InnerFee(0)
	InnerSubmit()
	Assert(InnerField(0, LastLog) == FromHex("151f7c7580"), "collateral transfer failed")
}

func mask(id [32]byte) uint256 {
	n := Narrow[uint64](length(id))
	Assert(n > 0, ErrUnprepared)
	bits := ZeroBytes(32)
	for i := range n {
		EnsureBudget(300, GroupCredit)
		bits = SetBit(bits, 255-i, 1)
	}
	return Decode[uint256](bits)
}

type PositionSplit struct {
	Stakeholder        [20]byte
	CollateralToken    [20]byte
	ParentCollectionID [32]byte
	ConditionID        [32]byte
	Partition          []uint256
	Amount             uint256
}
type PositionsMerge struct {
	Stakeholder        [20]byte
	CollateralToken    [20]byte
	ParentCollectionID [32]byte
	ConditionID        [32]byte
	Partition          []uint256
	Amount             uint256
}

func partitionPositions(token [20]byte, parent, id [32]byte, partition []uint256, amount uint256, split bool) {
	Assert(len(partition) > 1, "empty or singleton partition")
	full := mask(id)
	free := full
	var ids []uint256
	var amounts []uint256
	caller := actor()
	var zero [20]byte
	for i := range len(partition) {
		part := partition[i]
		Assert(part > 0 && part < full, ErrIndexSet)
		Assert(part&free == part, "partition not disjoint")
		free ^= part
		ids = append(ids, position(token, collection(parent, id, part)))
		amounts = append(amounts, amount)
	}
	if !split {
		multiple(caller, caller, zero, ids, amounts, "")
	}
	if free == 0 && parent[:] == ZeroBytes(32) {
		exchangeCollateral(token, amount, split)
	} else {
		underlying := parent
		if free != 0 {
			underlying = collection(parent, id, full^free)
		}
		base := position(token, underlying)
		if split {
			single(caller, caller, zero, base, amount, "")
		} else {
			single(caller, zero, caller, base, amount, "")
		}
	}
	if split {
		multiple(caller, zero, caller, ids, amounts, "")
	}
	if len(partition) > 20 {
		sig := "PositionSplit(byte[20],byte[20],byte[32],byte[32],uint256[],uint256)"
		if !split {
			sig = "PositionsMerge(byte[20],byte[20],byte[32],byte[32],uint256[],uint256)"
		}
		extended(Hash(sha512_256, sig)[:4]+caller[:]+token[:]+parent[:]+id[:]+Itob(138)[6:]+Encode(amount), Encode(partition), "", "")
	} else if split {
		Emit(PositionSplit{Stakeholder: caller, CollateralToken: token, ParentCollectionID: parent, ConditionID: id, Partition: partition, Amount: amount})
	} else {
		Emit(PositionsMerge{Stakeholder: caller, CollateralToken: token, ParentCollectionID: parent, ConditionID: id, Partition: partition, Amount: amount})
	}
}

//tealgo:method
func SplitPosition(token [20]byte, parent, id [32]byte, partition []uint256, amount uint256) {
	partitionPositions(token, parent, id, partition, amount, true)
}

//tealgo:method
func MergePositions(token [20]byte, parent, id [32]byte, partition []uint256, amount uint256) {
	partitionPositions(token, parent, id, partition, amount, false)
}

type PayoutRedemption struct {
	Redeemer           [20]byte
	CollateralToken    [20]byte
	ParentCollectionID [32]byte
	ConditionID        [32]byte
	IndexSets          []uint256
	Payout             uint256
}

func numerator(id [32]byte, set uint256) uint256 {
	// Each iteration clears the most significant selected outcome.
	// The caller already checked the complete mask against this condition.
	bits := Encode(set)
	var total uint256
	for bits != ZeroBytes(32) {
		EnsureBudget(350, GroupCredit)
		j := BitLen(bits) - 1
		total = add(total, payout(id, 40+32*j))
		bits = SetBit(bits, 255-j, 0)
	}
	return total
}

//tealgo:method
func RedeemPositions(token [20]byte, parent, id [32]byte, sets []uint256) {
	den := payout(id, 8)
	Assert(den > 0, "unresolved condition")
	full := mask(id)
	caller := actor()
	var zero [20]byte
	var total uint256
	for i := range len(sets) {
		set := sets[i]
		Assert(set > 0 && set < full, ErrIndexSet)
		pos := position(token, collection(parent, id, set))
		num := numerator(id, set)
		if stake := balance(caller, pos); stake > 0 {
			product := Narrow[uint256](Big(stake) * Big(num))
			total = add(total, Narrow[uint256](Big(product)/Big(den)))
			if len(sets) > 4 {
				move(caller, zero, pos, stake)
				tag := Hash(sha512_256, "TransferSingle(byte[20],byte[20],byte[20],uint256,uint256)")[:4]
				extended(tag+caller[:]+caller[:]+zero[:]+Encode(pos)+Encode(stake), "", "", "")
			} else {
				single(caller, caller, zero, pos, stake, "")
			}
		}
	}
	if total > 0 {
		if parent[:] == ZeroBytes(32) {
			exchangeCollateral(token, total, false)
		} else {
			single(caller, zero, caller, position(token, parent), total, "")
		}
	}
	if len(sets) > 18 {
		tag := Hash(sha512_256, "PayoutRedemption(byte[20],byte[20],byte[32],byte[32],uint256[],uint256)")[:4]
		extended(tag+caller[:]+token[:]+parent[:]+id[:]+Itob(138)[6:]+Encode(total), Encode(sets), "", "")
	} else {
		Emit(PayoutRedemption{Redeemer: caller, CollateralToken: token, ParentCollectionID: parent, ConditionID: id, IndexSets: sets, Payout: total})
	}
}
