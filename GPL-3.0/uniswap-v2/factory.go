// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/
// UniswapV2Factory/contracts/UniswapV2Factory.sol.
// Translated CREATE and the pair registry to AVM applications.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=1,2 extra=1
package factory

var implementation = Program("GPL-3.0/uniswap-v2/pair.go")

type Pair interface {
	Create()
	Initialize(uint64, uint64)
}

var ErrForbidden = errors.New("FORBIDDEN")

type PairCreated struct {
	Token0 uint64
	Token1 uint64
	PairID uint64
	Count  uint256
}

var setter = Global[address]("setter")
var recipient = Global[address]("fee")
var count = Global[uint64]("count")
var pairs = BoxMap[uint64, uint64]("p")

//tealgo:create
func Create(initial address) {
	setter = initial
	recipient = Zero()
	count = 0
}

//tealgo:clear
func Clear() bool { return true }

//tealgo:readonly
func FeeTo() address { return recipient }

//tealgo:readonly
func FeeToSetter() address { return setter }

//tealgo:method
func SetFeeTo(to address) {
	Assert(txn.Sender == setter, ErrForbidden)
	recipient = to
}

//tealgo:method
func SetFeeToSetter(to address) {
	Assert(txn.Sender == setter, ErrForbidden)
	setter = to
}

func sorted(a, b uint64) (uint64, uint64) { return min(a, b), max(a, b) }

//tealgo:readonly
func GetPair(tokenA, tokenB uint64) uint64 {
	a, b := sorted(tokenA, tokenB)
	result, _ := BoxGet("f" + Itob(a) + Itob(b))
	return Btoi(result)
}

//tealgo:readonly
func AllPairs(index uint256) uint64 { return pairs[Narrow[uint64](index)] }

//tealgo:readonly
func AllPairsLength() uint256 { return Narrow[uint256](count) }

//tealgo:method
func CreatePair(tokenA, tokenB uint64) uint64 {
	Assert(tokenA != tokenB, "IDENTICAL_ADDRESSES")
	a, b := sorted(tokenA, tokenB)
	Assert(a != 0, "ZERO_ADDRESS")
	key := "f" + Itob(a) + Itob(b)
	_, exists := BoxGet(key)
	Assert(!exists, "PAIR_EXISTS")
	Pair{Program: implementation, Fee: 0}.Create()
	id := InnerField(0, CreatedApplicationID)
	Pair{ApplicationID: id, Fee: 0}.Initialize(a, b)
	// Reserve the account minimum and initial LP boxes before the first mint.
	itxn.Submit(itxn.Payment{Receiver: AsAddress(Hash(sha512_256, "appID"+Itob(id))), Amount: 200000, Fee: 0})
	BoxPut(key, Itob(id))
	n := count
	pairs[n] = id
	count = n + 1
	Emit(PairCreated{Token0: a, Token1: b, PairID: id, Count: Narrow[uint256](n + 1)})
	return id
}
