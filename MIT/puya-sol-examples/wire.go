// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/avm-library.md.
// Translated to a TealGo application, 2026-12-27.

//tealgo:app
package wire

import "github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"

type Pair struct {
	A uint16
	B address
}

//tealgo:bare create NoOp
func Install() {}

//tealgo:readonly
func RoundTrip(a uint16, b address) (uint16, address) {
	nonpayable.Check()
	wire := Encode(Pair{A: a, B: b})
	pair := Decode[Pair](wire)
	return pair.A, pair.B
}

//tealgo:clear
func Clear() bool { return true }
