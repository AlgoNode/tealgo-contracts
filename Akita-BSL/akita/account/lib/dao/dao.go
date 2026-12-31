// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/utils/functions.ts,
// github.com/akita-protocol/akita-sc at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package dao reads what the Akita DAO stores for the other contracts. Its
// global state holds lists of numbers, such as the applications of the
// platform or the fees.
//
//tealgo:package
package dao

// The lists of applications.
const (
	Apps      bytes = "aal"
	Plugins   bytes = "pal"
	OtherApps bytes = "oal"
)

// WalletFees has the fee for a new wallet and the percentage for who has
// referred its user.
const WalletFees bytes = "wallet_fees"

// Splits are the accounts that share the revenue.
const Splits bytes = "revenue_splits"

// Listed is a number of a list, which is counted from 0.
func Listed(dao uint64, list bytes, i uint64) uint64 {
	all, _ := OtherGlobalRaw(dao, list)
	return ExtractUint64(CellBytes(all), i*8)
}

// Wallet is the smart wallet that the DAO acts with.
func Wallet(dao uint64) uint64 {
	id, _ := OtherGlobalRaw(dao, "wallet")
	return CellUint(id)
}

// Stored is an account in the global state of an application.
func Stored(id uint64, key bytes) address {
	who, _ := OtherGlobalRaw(id, key)
	return AsAddress(CellBytes(who))
}

// Home is the account of an application.
func Home(id uint64) address {
	who, found := AppParam(id, AppAddress)
	Assert(found, "application exists")
	return who
}

type EscrowFactory interface {
	Get(who address) bytes
}

// WalletOf asks the escrow factory for the smart wallet of an account, or 0.
func WalletOf(dao uint64, who address) uint64 {
	data := EscrowFactory{ApplicationID: Listed(dao, OtherApps, 3), Fee: 0}.Get(who)
	if len(data) != 8 {
		return 0
	}
	return Btoi(data)
}

// OptIns is how many accounts still have to opt in before revenue in an asset
// can go to an escrow of the DAO: none, or the escrow and all that share.
func OptIns(dao uint64, escrow address, coin uint64) uint64 {
	_, joined := Holding(escrow, coin, AssetBalance)
	if joined {
		return 0
	}
	splits, _ := OtherGlobalRaw(dao, Splits)
	return ExtractUint16(CellBytes(splits), 0) + 1
}
