// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// examples/counter/Counter.sol.
// Translated to a TealGo application, 2026-12-27 and 2026-12-28.

//tealgo:app
package counter

import "github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"

type Incremented struct {
	Caller address
	Count  uint256
}

var value = Global[bytes]("count")
var creator = Global[address]("owner")

//tealgo:bare create NoOp
func Install() {}

// Only the creator can finish initialization, exactly once.
//
//tealgo:method call NoOp name=__postInit
func Initialize(start uint256) {
	Assert(txn.Sender == app.Creator && !creator.Exists())
	creator = txn.Sender
	value = Encode(start)
}

func current() uint256 { return Decode[uint256](value) }

//tealgo:readonly
func Count() uint256 {
	nonpayable.Check()
	return current()
}

//tealgo:readonly
func Owner() address {
	nonpayable.Check()
	return creator
}

//tealgo:method
func Increment(amount uint256) uint256 {
	nonpayable.Check()
	next := current() + amount
	value = Encode(next)
	Emit(Incremented{Caller: txn.Sender, Count: next})
	return next
}

//tealgo:clear
func Clear() bool { return true }
