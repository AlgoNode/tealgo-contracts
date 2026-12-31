// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/avm-library.md.
// Translated to a TealGo application, 2026-12-27 and 2026-12-28.

//tealgo:app
package issuer

import (
	"github.com/AlgoNode/tealgo-contracts/MIT/puya-sol-examples/nonpayable"
	"tealgo/asa"
)

var coin = Global[uint64]("asset")

var ErrCreator = errors.New("not the creator")

//tealgo:bare create NoOp
func Install() { coin = 0 }

//tealgo:method call NoOp name=asset readonly
func AssetID() uint64 {
	nonpayable.Check()
	return coin
}

//tealgo:method
func Create() uint64 {
	nonpayable.Check()
	Assert(txn.Sender == app.Creator, ErrCreator)
	Assert(coin == 0, "already created")
	id := asa.Create(1_000_000, 6, "Example", "EXM")
	coin = id
	return id
}

//tealgo:method
func Send(to address, amount uint64) {
	nonpayable.Check()
	Assert(txn.Sender == app.Creator, ErrCreator)
	asa.Transfer(coin, app.Address, to, amount)
}

//tealgo:clear
func Clear() bool { return true }
