// SPDX-License-Identifier: MIT
// Derived from the smart contract library of Folks Finance, Copyright (c) 2025
// Folks Finance Private Foundation.
// License: MIT, see the file LICENSE beside this one.
// Source: folks_contracts/library/BytesUtils.py,
// github.com/Folks-Finance/algorand-smart-contract-library at
// 3a82609cde9c93b85b48b72f5d31937f1c295012.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:package
package folks

var (
	errWidth  = errors.New("argument width")
	errUnsafe = errors.New("Unsafe conversion of bytes32 to uint64")
)

func Return(value bytes) { Log("\x15\x1f\x7c\x75" + value) }

// Wide is an argument of n bytes.
func Wide(i, n uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == n, errWidth)
	return raw
}

func Number(i uint64) uint64 { return Btoi(Wide(i, 8)) }

func Person(i uint64) address { return AsAddress(Wide(i, 32)) }

func Word(i uint64) [32]byte { return Decode[[32]byte](Wide(i, 32)) }

// Padded is a number in 32 bytes.
func Padded(n uint64) [32]byte { return Decode[[32]byte](Encode(Narrow[uint256](n))) }

// Unpadded is the number in 32 bytes that must not need more than eight.
func Unpadded(word [32]byte) uint64 {
	n := ExtractUint64(Encode(word), 24)
	Assert(Encode(word) == Encode(Padded(n)), errUnsafe)
	return n
}
