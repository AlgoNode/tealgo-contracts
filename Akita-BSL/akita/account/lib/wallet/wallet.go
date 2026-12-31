// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/utils/functions.ts,
// github.com/akita-protocol/akita-sc at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package wallet has what the plugins of an AbstractedAccount share. While a
// plugin runs, the wallet has rekeyed one of its accounts to it. That account
// is the sender of what the plugin does, and the plugin hands it back.
//
//tealgo:package
package wallet

// Spending is the key of the wallet with the account that a plugin acts for.
const Spending bytes = "spending_address"

// Check logs a reason before the call fails, so that a client can show it.
func Check(ok bool, reason bytes) {
	if !ok {
		Log(reason)
		panic("logged reason")
	}
}

// Back is the address to rekey to: the wallet, or nobody for now.
func Back(back bool, wallet uint64) address {
	if !back {
		return Zero()
	}
	home, found := AppParam(wallet, AppAddress)
	Assert(found, "application exists")
	return home
}

// HandBack gives the account back to its wallet without another transaction.
func HandBack(back bool, wallet uint64) {
	if back {
		spending, _ := OtherGlobalRaw(wallet, Spending)
		itxn.Submit(itxn.Payment{RekeyTo: Back(back, wallet), Amount: 0, Receiver: AsAddress(CellBytes(spending)), Sender: AsAddress(CellBytes(spending)), Fee: 0})
	}
}
