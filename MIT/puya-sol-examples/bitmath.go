// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/avm-library.md.
// Translated to a TealGo application, 2026-12-27 and 2026-12-28.

//tealgo:app
package bitmath

import (
	"github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"
	"tealgo/bits"
)

//tealgo:bare create NoOp
func Install() {}

//tealgo:readonly
func Msb(x uint256) uint256 {
	nonpayable.Check()
	Assert(x != 0)
	return Narrow[uint256](bits.BitLength(x) - 1)
}

//tealgo:readonly
func Lsb(x uint256) uint256 {
	nonpayable.Check()
	Assert(x != 0)
	// x & ~(x-1) isolates the lowest set bit without a signed negation.
	low := x &^ (x - 1)
	return Narrow[uint256](bits.BitLength(low) - 1)
}

//tealgo:clear
func Clear() bool { return true }
