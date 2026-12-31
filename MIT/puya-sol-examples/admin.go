// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/avm-library.md.
// Translated to a TealGo application, 2026-12-27 and 2026-12-28.

//tealgo:app
package admin

import "tealgo/tx"
import "tealgo/globals"
import "github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"

var times = Global[uint64]("calls")

//tealgo:bare create NoOp
func Install() { times = 0 }

//tealgo:readonly
func Calls() uint64 {
	nonpayable.Check()
	return times
}

//tealgo:method
func AdminOnly() {
	nonpayable.Check()
	Assert(tx.Sender() == globals.CreatorAddress(), "not the creator")
	times++
}

//tealgo:clear
func Clear() bool { return true }
