// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/raffle/factory.algo.ts and base.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-27: rewritten in TealGo.

// Package raffle is the Akita RaffleFactory, mainnet application 3368394210. It
// creates an application for each raffle of an asset or a prize box. The manual
// router keeps the order of checks of the original.
//
//tealgo:app global=8,56 extra=3
package raffle

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/earlycontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/factorycontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/raffleprogram"
import "tealgo/tx"

// What a raffle reserves, and what its creation costs without its own balance:
// four pages of program, 22 numbers and eight byte values.
const (
	raffleUints = 22
	raffleBytes = 8
	creationMBR = 1_427_000
)

// The boxes of a raffle, in microalgos: for an entry, for a list of weights and
// for the entries of an address.
const (
	entriesMBR          = 31_700
	weightsMBR          = 13_113_300
	entriesByAddressMBR = 18_900
)

// What the payments from a raffle cost at most, in microalgos for each.
const disbursement = 60_600

type Costs struct {
	Entries          uint64
	Weights          uint64
	EntriesByAddress uint64
}

type Raffle interface {
	Create(prize uint64, isPrizeBox bool, ticketAsset uint64, startTimestamp uint64, endTimestamp uint64, seller address, funder factory.Funder, creatorRoyalty uint64, minTickets uint64, maxTickets uint64, gateID uint64, marketplace address, akitaDAO uint64, akitaDAOEscrow uint64)
	Optin(payment pay, asset_ uint64)
	Init(payment pay, weightListLength uint64)
	DeleteApplication()
}

type PrizeBox interface {
	Transfer(newOwner address)
}

// Terms are what a seller asks for.
type Terms struct {
	TicketAsset    uint64
	StartTimestamp uint64
	EndTimestamp   uint64
	MinTickets     uint64
	MaxTickets     uint64
	GateID         uint64
	Marketplace    address
}

//tealgo:router
//tealgo:wire create NoOp create(string,string,uint64,uint64)void
//tealgo:wire call NoOp newRaffle(pay,axfer,uint64,uint64,uint64,uint64,uint64,uint64,address,string,byte[32][],uint64)uint64
//tealgo:wire call NoOp newPrizeBoxRaffle(appl,pay,uint64,uint64,uint64,uint64,uint64,uint64,address,uint64)uint64
//tealgo:wire call NoOp deleteRaffle(uint64)void
//tealgo:wire call NoOp initBoxedContract(string,uint64)void
//tealgo:wire call NoOp loadBoxedContract(uint64,byte[])void
//tealgo:wire call NoOp deleteBoxedContract()void
//tealgo:wire call NoOp optIn(pay,uint64)void
//tealgo:wire call NoOp optInCost(uint64)uint64
//tealgo:wire call NoOp updateAkitaDAOEscrow(uint64)void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call NoOp mbr()(uint64,uint64,uint64)
func Approve() bool {
	if base.IsUpdate() {
		early.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,string,uint64,uint64)void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[string](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]), Decode[uint64](txn.ApplicationArgs[4]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("newRaffle(pay,axfer,uint64,uint64,uint64,uint64,uint64,uint64,address,string,byte[32][],uint64)uint64"):
		base.Return(Itob(newRaffle(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), offered(), Decode[string](txn.ApplicationArgs[8]), Decode[[][32]byte](txn.ApplicationArgs[9]), Decode[uint64](txn.ApplicationArgs[10]))))
	case Selector("newPrizeBoxRaffle(appl,pay,uint64,uint64,uint64,uint64,uint64,uint64,address,uint64)uint64"):
		base.Return(Itob(newPrizeBoxRaffle(base.Before(2, tx.KindApplicationCall), base.Before(1, tx.KindPayment), offered(), Decode[uint64](txn.ApplicationArgs[8]))))
	case Selector("deleteRaffle(uint64)void"):
		deleteRaffle(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("initBoxedContract(string,uint64)void"):
		initProgram(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("loadBoxedContract(uint64,byte[])void"):
		loadProgram(Decode[uint64](txn.ApplicationArgs[1]), Decode[bytes](txn.ApplicationArgs[2]))
	case Selector("deleteBoxedContract()void"):
		unloadProgram()
	case Selector("optIn(pay,uint64)void"):
		early.OptIn(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("optInCost(uint64)uint64"):
		base.Return(Itob(early.OptInCost(Decode[uint64](txn.ApplicationArgs[1]))))
	case Selector("updateAkitaDAOEscrow(uint64)void"):
		early.MoveEscrow(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("updateAkitaDAO(uint64)void"):
		early.Move(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("opUp()void"):
	case Selector("mbr()(uint64,uint64,uint64)"):
		base.Return(Encode(Costs{Entries: entriesMBR, Weights: weightsMBR, EntriesByAddress: entriesByAddressMBR}))
	default:
		Trap()
	}
	return true
}

func create(version, childVersion string, akitaDAO, akitaDAOEscrow uint64) {
	base.Version.Set(StringBytes(version))
	factory.ChildVersion.Set(StringBytes(childVersion))
	base.DAO.Set(akitaDAO)
	early.Escrow.Set(akitaDAOEscrow)
}

func offered() Terms {
	return Terms{
		TicketAsset:    Decode[uint64](txn.ApplicationArgs[1]),
		StartTimestamp: Decode[uint64](txn.ApplicationArgs[2]),
		EndTimestamp:   Decode[uint64](txn.ApplicationArgs[3]),
		MinTickets:     Decode[uint64](txn.ApplicationArgs[4]),
		MaxTickets:     Decode[uint64](txn.ApplicationArgs[5]),
		GateID:         Decode[uint64](txn.ApplicationArgs[6]),
		Marketplace:    Decode[address](txn.ApplicationArgs[7]),
	}
}

func newRaffle(payment, assetXfer uint64, terms Terms, name string, proof [][32]byte, weights uint64) uint64 {
	Assert(Group(assetXfer).AssetReceiver == app.Address, "asset receiver")
	Assert(Group(assetXfer).AssetAmount > 0, "asset amount")
	prize := Group(assetXfer).XferAsset
	royalty := factory.Royalties(prize, name, proof)
	id := mint(false, payment, prize, terms, royalty, weights)
	join(id, prize)
	itxn.Submit(itxn.AssetTransfer{Asset: prize, Receiver: base.AddressOf(id), Amount: Group(assetXfer).AssetAmount, Fee: 0})
	return id
}

func newPrizeBoxRaffle(transfer, payment uint64, terms Terms, weights uint64) uint64 {
	Assert(Group(transfer).ApplicationArgs[0] == Selector("transfer(address)void"), "prize box transfer")
	box := Group(transfer).ApplicationID
	Assert(factory.PrizeBoxOwner(box) == AddressBytes(app.Address), "prize box owner")
	id := mint(true, payment, box, terms, 0, weights)
	PrizeBox{ApplicationID: box, Fee: 0}.Transfer(base.AddressOf(id))
	return id
}

// mint takes the payment, creates a raffle and gives it what it needs.
func mint(isPrizeBox bool, payment, prize uint64, terms Terms, royalty, weights uint64) uint64 {
	// One payment to a referrer. An asset as the prize needs one more, and
	// tickets for an asset need four for the sellers of an asset, or three.
	joins, payouts := 0, disbursement
	if !isPrizeBox {
		joins = global.AssetOptInMinBalance
		payouts = 2*disbursement + factory.RewardsOptInCost(prize)
	}
	if terms.TicketAsset != 0 {
		joins += global.AssetOptInMinBalance
		payouts += 3*disbursement + factory.RewardsOptInCost(terms.TicketAsset)
		if !isPrizeBox {
			payouts += disbursement
		}
	}
	lists := weights * weightsMBR
	fee := base.Listed("nft_fees", 11)
	total := fee + creationMBR + (global.MinBalance + joins + payouts) + lists
	early.Paid(payment, total)
	itxn.Submit(itxn.Payment{Receiver: early.EscrowAccount(), Amount: fee, Fee: 0})

	Raffle{
		ApprovalProgramPages:   []bytes{raffleprogram.First, raffleprogram.Second},
		ClearStateProgramPages: []bytes{raffleprogram.Clear},
		ExtraProgramPages:      2,
		GlobalNumByteSlice:     raffleBytes,
		GlobalNumUint:          raffleUints,
		Fee:                    0,
	}.Create(prize, isPrizeBox, terms.TicketAsset, terms.StartTimestamp, terms.EndTimestamp, txn.Sender,
		factory.Funder{Account: Group(payment).Sender, Amount: total}, royalty, terms.MinTickets, terms.MaxTickets,
		terms.GateID, terms.Marketplace, base.DAO.Must(), early.Escrow.Must())
	id := InnerField(0, CreatedApplicationID)
	itxn.Submit(itxn.Payment{Receiver: base.AddressOf(id), Amount: global.MinBalance + payouts, Fee: 0})
	if terms.TicketAsset != 0 {
		join(id, terms.TicketAsset)
	}
	Raffle{ApplicationID: id, Fee: 0}.Init(itxn.Payment{Receiver: base.AddressOf(id), Amount: lists, Fee: 0}, weights)
	return id
}

func join(id, asset_ uint64) {
	Raffle{ApplicationID: id, Fee: 0}.Optin(itxn.Payment{Receiver: base.AddressOf(id), Amount: global.AssetOptInMinBalance, Fee: 0}, asset_)
}

// deleteRaffle deletes a raffle that is over and returns its deposit.
func deleteRaffle(id uint64) {
	creator, found := AppParam(id, AppCreator)
	Assert(found, "application is missing")
	Assert(creator == app.Address, "not a raffle")
	funder := factory.FunderOf(id)
	Raffle{ApplicationID: id, OnCompletion: tx.ActionDeleteApplication, Fee: 0}.DeleteApplication()
	itxn.Submit(itxn.Payment{Receiver: funder.Account, Amount: funder.Amount, Fee: 0})
}

// initProgram makes room for a program. The creator of this contract does so
// once, then only the DAO.
func initProgram(version string, size uint64) {
	factory.ChildVersion.Set(StringBytes(version))
	if factory.ProgramExists() {
		early.ByDAO()
		BoxResize(factory.Boxed, size)
	} else {
		Assert(txn.Sender == app.Creator, "not the creator")
		_ = BoxCreate(factory.Boxed, size)
	}
}

// loadProgram writes one part of a program. The parts follow the call of
// initBoxedContract in one group, in order.
func loadProgram(offset uint64, data bytes) {
	Assert(factory.InOrder(offset), "call order")
	Assert(factory.ProgramExists(), "no room")
	BoxReplace(factory.Boxed, offset, data)
}

func unloadProgram() {
	early.ByDAO()
	_ = BoxDelete(factory.Boxed)
}

//tealgo:clear version-only
func Clear() {}
