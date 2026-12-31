// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/utils/base-contracts/base.ts,
// factory.ts and utils/functions.ts, github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-27: rewritten in TealGo.

// Package early is what the first release of the Akita contracts that earn fees
// does in another way than the second one: no failure has a code in the log, and
// the escrow for the fees has no name.
//
//tealgo:package
package early

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"

// Escrow is the application that holds the escrow for the fees.
var Escrow = Global[uint64]("akita_escrow")

func EscrowAccount() address { return base.AddressOf(Escrow.Must()) }

// ByDAO lets only the wallet of the DAO go on.
func ByDAO() { Assert(txn.Sender == base.AddressOf(base.Wallet()), "not the DAO") }

// Paid checks that a payment gives this application exactly an amount.
func Paid(at, amount uint64) {
	Assert(Group(at).Receiver == app.Address, "payment receiver")
	Assert(Group(at).Amount == amount, "payment amount")
}

// Move takes another DAO.
func Move(dao uint64) {
	ByDAO()
	base.DAO.Set(dao)
}

// MoveEscrow takes another escrow from the DAO.
func MoveEscrow(id uint64) {
	ByDAO()
	Escrow.Set(id)
}

// Update allows a new program, if the update plugin of the DAO calls for it.
func Update(version string) {
	ByDAO()
	Assert(app.CallerID == base.Listed("pal", 2), "not the update plugin")
	base.Version.Set(StringBytes(version))
}

// OptIn lets this contract join an asset. The escrow does not join. The payment
// is the same as if it did.
func OptIn(payment, asset_ uint64) {
	Paid(payment, OptInCost(asset_))
	itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: app.Address, Amount: 0, Fee: 0})
}

func OptInCost(asset_ uint64) uint64 {
	dao := base.DAO.Must()
	return global.AssetOptInMinBalance * (1 + base.SplitOptInCount(dao, EscrowAccount(), asset_))
}
