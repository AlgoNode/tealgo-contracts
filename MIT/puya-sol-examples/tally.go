// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/getting-started/calling-and-testing.md.
// Translated to a TealGo application, 2026-12-27.

//tealgo:app
package tally

import "github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"

// Global state holds numbers of up to 64 bits, so the sum is stored as bytes.
var sum = Global[bytes]("total")

//tealgo:bare create NoOp
func Install() { sum = Encode([32]byte{}) }

func current() uint256 { return Decode[uint256](sum) }

//tealgo:readonly
func Total() uint256 {
	nonpayable.Check()
	return current()
}

//tealgo:method
func Add(amount uint256) uint256 {
	nonpayable.Check()
	next := current() + amount
	sum = Encode(next)
	return next
}

//tealgo:clear
func Clear() bool { return true }
