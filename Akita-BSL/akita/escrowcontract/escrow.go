// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/utils/base-contracts/base.ts and
// utils/functions.ts, github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package escrow is what the Akita contracts that earn fees have in common. The
// fees go to an escrow account of the DAO, which splits them among several
// accounts. This package lets the contract and those accounts join an asset.
//
//tealgo:package
package escrow

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"

// Config names the escrow and the application that holds it.
type Config struct {
	Name string
	App  uint64
}

// Escrow has the encoding of a Config.
var Escrow = Global[bytes]("akita_escrow")

func AppID() uint64 { return ExtractUint64(Escrow.Must(), 2) }

func Account() address { return base.AddressOf(AppID()) }

// Update takes another escrow from the DAO.
func Update(config Config) {
	base.ByDAO()
	Escrow.Set(Encode(config))
}

// OptIn lets this contract join an asset, and the escrow too, if it has a name.
func OptIn(payment, asset_ uint64) {
	escrow := Account()
	count := base.SplitOptInCount(base.DAO.Must(), escrow, asset_)
	base.Check(Group(payment).Receiver == app.Address, "IPMR")
	base.Check(Group(payment).Amount == global.AssetOptInMinBalance*(1+count), "IPMA")
	itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: app.Address, Amount: 0, Fee: 0})
	if count > 0 && ExtractUint16(Escrow.Must(), 10) != 0 {
		OptEscrowIn(asset_)
	}
}

func OptInCost(asset_ uint64) uint64 {
	dao := base.DAO.Must()
	return global.AssetOptInMinBalance * (1 + base.SplitOptInCount(dao, Account(), asset_))
}

// OptEscrowIn lets the escrow and the accounts that it pays join an asset. The
// wallet of the DAO lends its account to the plugin that manages the revenue,
// the plugin does the work, and the wallet checks that it has its account back.
func OptEscrowIn(asset_ uint64) {
	wallet := base.Wallet()
	plugin := base.Listed("pal", 1)
	config := Escrow.Must()
	name := config[10:]
	id := escrowNamed(wallet, name)
	base.Check(id != 0, "NESC")
	base.Check(id == ExtractUint64(config, 2), "WESC")
	escrow := base.AddressOf(id)
	cost := global.AssetOptInMinBalance * base.SplitOptInCount(base.DAO.Must(), escrow, asset_)
	// Any caller may use the plugin, but only its method for joining, and without
	// loans.
	itxn.Submit(
		itxn.ApplicationCall{ApplicationID: wallet, Fee: 0,
			ApplicationArgs: []bytes{Selector("arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"),
				Itob(plugin), Itob(1), name, "\x00\x01" + Itob(0), "\x00\x00"}},
		itxn.Payment{Receiver: escrow, Amount: cost, Fee: 0},
		itxn.ApplicationCall{ApplicationID: plugin, Fee: 0,
			ApplicationArgs: []bytes{Selector("optIn(uint64,bool,uint64[],pay)void"), Itob(wallet), "\x80", "\x00\x01" + Itob(asset_)}},
		itxn.ApplicationCall{ApplicationID: wallet, ApplicationArgs: []bytes{Selector("arc58_verifyAuthAddress()void")}, Fee: 0},
	)
}

// escrowNamed asks a wallet for the application of one escrow. name begins with
// its length.
func escrowNamed(wallet uint64, name bytes) uint64 {
	answer := base.Ask(wallet, Selector("arc58_getEscrows(string[])(uint64,address,bool)[]"), "\x00\x01\x00\x02"+name)
	Assert(2+41*ExtractUint16(answer, 0) == len(answer), "escrow list")
	return ExtractUint64(answer, 2)
}
