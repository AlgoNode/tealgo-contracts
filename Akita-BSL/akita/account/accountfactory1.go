// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/factory.algo.ts,
// github.com/akita-protocol/akita-sc at bc933248de7d1ec549116f0820ba3fdf69266fbc.
// Changed on 2026-12-27: rewritten in TealGo.

// Package accountfactory1 is the AbstractedAccountFactory of Akita in its first
// deployed revision, REVISION=1. It creates smart wallets. What both revisions
// share is in lib/factory. The manual router keeps the order of checks of the
// original program.
//
//tealgo:app global=4,3
package accountfactory1

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/factory"
import "tealgo/tx"

// The account of this application gets the fees.
var escrow = Global[uint64]("akita_escrow")

type Wallet interface {
	Create(version string, dao uint64, controlled address, admin address, domain string, escrows uint64, revocation uint64, nickname string, referrer address)
}

//tealgo:router
//tealgo:wire create NoOp create(uint64,uint64,string,uint64,uint64,string)void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateRevocation(uint64)void
//tealgo:wire call NoOp newAccount(pay,address,address,string,address)uint64
//tealgo:wire call NoOp cost()uint64
//tealgo:wire call NoOp updateWallet(uint64)void
//tealgo:wire call NoOp initBoxedContract(string,uint64)void
//tealgo:wire call NoOp loadBoxedContract(uint64,byte[])void
//tealgo:wire call NoOp deleteBoxedContract()void
//tealgo:wire call NoOp optIn(pay,uint64)void
//tealgo:wire call NoOp optInCost(uint64)uint64
//tealgo:wire call NoOp updateAkitaDAOEscrow(uint64)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	selector := txn.ApplicationArgs[0]
	if selector == Selector("update(string)void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "action")
		factory.Update(arg.Text(1))
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(selector == Selector("create(uint64,uint64,string,uint64,uint64,string)void"), "unknown method")
		create(arg.Number(1), arg.Number(2), arg.Text(3), arg.Number(4), arg.Number(5), arg.Text(6))
		return true
	}
	switch selector {
	case Selector("newAccount(pay,address,address,string,address)uint64"):
		arg.Return(Itob(newAccount(arg.Payment(1), arg.Address(1), arg.Address(2), arg.Text(3), arg.Address(4))))
	case Selector("optIn(pay,uint64)void"):
		optIn(arg.Payment(1), arg.Number(1))
	case Selector("optInCost(uint64)uint64"):
		arg.Return(Itob(factory.JoinCost(others(arg.Number(1)))))
	case Selector("updateAkitaDAOEscrow(uint64)void"):
		updateAkitaDAOEscrow(arg.Number(1))
	default:
		factory.Basic(selector)
	}
	return true
}

func create(akita uint64, to uint64, version bytes, escrows uint64, revocation uint64, domain bytes) {
	factory.Akita = akita
	escrow = to
	factory.Create(version, escrows, revocation, domain)
}

func newAccount(payment uint64, controlled address, admin address, nickname bytes, referrer address) uint64 {
	fee := factory.Fee()
	cost := factory.WalletCost() + fee
	left, reward := fee, 0
	if fee != 0 {
		left, reward = factory.Refer(fee)
	}
	Assert(Group(payment).Receiver == app.Address && Group(payment).Amount == cost+reward, "invalid payment")

	size := factory.Size()
	Wallet{
		ApprovalProgramPages: []bytes{factory.First(4096), factory.Rest(size)},
		ClearStateProgram:    factory.Clear,
		GlobalNumByteSlice:   9,
		GlobalNumUint:        9,
		ExtraProgramPages:    3,
		OnCompletion:         tx.ActionNoOp,
		Fee:                  0,
	}.Create(AsString(factory.ChildVersion), factory.Akita, controlled, admin, AsString(factory.Domain), factory.Escrows, factory.Revocation, AsString(nickname), referrer)
	id := InnerField(0, CreatedApplicationID)
	factory.Send(dao.Home(id), global.MinBalance+factory.HomeCost)
	if left > 0 {
		factory.Send(dao.Home(escrow), left)
	}
	return id
}

// others is how many accounts still have to opt in to an asset.
func others(coin uint64) uint64 { return dao.OptIns(factory.Akita, dao.Home(escrow), coin) }

func optIn(payment uint64, coin uint64) {
	cost := factory.JoinCost(others(coin))
	Assert(Group(payment).Receiver == app.Address && Group(payment).Amount == cost, "invalid payment")
	factory.Join(coin)
}

func updateAkitaDAOEscrow(id uint64) {
	factory.ByDAO()
	escrow = id
}

//tealgo:clear version-only
func Clear() {}
