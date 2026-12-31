// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/avm-library.md.
// Translated to a TealGo application, 2026-12-27.

//tealgo:app
package staged

import "tealgo/scratch"
import "github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"

const slot uint64 = 11

//tealgo:bare create NoOp
func Install() {}

//tealgo:method
func Stage(value uint64) {
	nonpayable.Check()
	scratch.Store(slot, value)
}

//tealgo:readonly
func Read(stageCall uint64) uint64 {
	nonpayable.Check()
	return scratch.Load(stageCall, slot)
}

//tealgo:clear
func Clear() bool { return true }
