// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/marketplace/marketplace.algo.ts,
// github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package marketplace is the Akita Marketplace, mainnet application 3569557584.
// It creates an application for each asset or prize box that somebody sells, and
// passes purchases on to it. The program of these listings lies in a box. The
// manual router keeps the order of checks of the original.
//
//tealgo:app global=8,56 extra=1
package marketplace

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/escrowcontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/factorycontract"
import "tealgo/tx"

// What a listing reserves, and what its creation costs without its own balance:
// two pages of program, nine numbers and six byte values.
const (
	listingUints = 9
	listingBytes = 6
	creationMBR  = 756_500
)

// The clear program of a listing always fails.
const listingClear bytes = "\x0b\x81\x01\x43"

// The lowest price that can be split four ways.
const minPrice = 4

type Listing interface {
	Create(prize uint64, isPrizeBox bool, price uint64, paymentAsset uint64, expiration uint64, seller address, funder factory.Funder, reservedFor address, creatorRoyalty uint64, gateID uint64, marketplace address, version string, akitaDAO uint64, akitaDAOEscrow escrow.Config)
	Optin(payment pay, asset_ uint64)
	Purchase(payment pay, buyer address, marketplace address)
	PurchaseAsa(payment axfer, buyer address, marketplace address)
	Delist(caller address)
}

type PrizeBox interface {
	Transfer(newOwner address)
}

// Sale is what a seller asks for.
type Sale struct {
	Price        uint64
	PaymentAsset uint64
	Expiration   uint64
	ReservedFor  address
	GateID       uint64
	Marketplace  address
}

//tealgo:router
//tealgo:wire create NoOp create(string,string,uint64,(string,uint64))void
//tealgo:wire call NoOp list(pay,axfer,uint64,uint64,uint64,address,uint64,address,string,byte[32][])uint64
//tealgo:wire call NoOp listPrizeBox(appl,pay,uint64,uint64,uint64,address,uint64,address)uint64
//tealgo:wire call NoOp gatedPurchase(pay,appl,uint64,address)void
//tealgo:wire call NoOp purchase(pay,uint64,address)void
//tealgo:wire call NoOp gatedPurchaseAsa(axfer,appl,uint64,address)void
//tealgo:wire call NoOp purchaseAsa(axfer,uint64,address)void
//tealgo:wire call NoOp delist(uint64)void
//tealgo:wire call NoOp initBoxedContract(string,uint64)void
//tealgo:wire call NoOp loadBoxedContract(uint64,byte[])void
//tealgo:wire call NoOp deleteBoxedContract()void
//tealgo:wire call NoOp optIn(pay,uint64)void
//tealgo:wire call NoOp optInCost(uint64)uint64
//tealgo:wire call NoOp updateAkitaDAOEscrow((string,uint64))void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	if base.IsUpdate() {
		base.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,string,uint64,(string,uint64))void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[string](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]), Decode[escrow.Config](txn.ApplicationArgs[4]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("list(pay,axfer,uint64,uint64,uint64,address,uint64,address,string,byte[32][])uint64"):
		base.Return(Itob(list(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), offered(), Decode[string](txn.ApplicationArgs[7]), Decode[[][32]byte](txn.ApplicationArgs[8]))))
	case Selector("listPrizeBox(appl,pay,uint64,uint64,uint64,address,uint64,address)uint64"):
		base.Return(Itob(listPrizeBox(base.Before(2, tx.KindApplicationCall), base.Before(1, tx.KindPayment), offered())))
	case Selector("gatedPurchase(pay,appl,uint64,address)void"):
		gatedPurchase(base.Before(2, tx.KindPayment), base.Before(1, tx.KindApplicationCall), Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))
	case Selector("purchase(pay,uint64,address)void"):
		purchase(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))
	case Selector("gatedPurchaseAsa(axfer,appl,uint64,address)void"):
		gatedPurchaseAsa(base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))
	case Selector("purchaseAsa(axfer,uint64,address)void"):
		purchaseAsa(base.Before(1, tx.KindAssetTransfer), Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))
	case Selector("delist(uint64)void"):
		delist(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("initBoxedContract(string,uint64)void"):
		factory.Init(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("loadBoxedContract(uint64,byte[])void"):
		factory.Load(Decode[uint64](txn.ApplicationArgs[1]), Decode[bytes](txn.ApplicationArgs[2]))
	case Selector("deleteBoxedContract()void"):
		factory.Unload()
	case Selector("optIn(pay,uint64)void"):
		escrow.OptIn(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("optInCost(uint64)uint64"):
		base.Return(Itob(escrow.OptInCost(Decode[uint64](txn.ApplicationArgs[1]))))
	case Selector("updateAkitaDAOEscrow((string,uint64))void"):
		escrow.Update(Decode[escrow.Config](txn.ApplicationArgs[1]))
	case Selector("updateAkitaDAO(uint64)void"):
		base.Move(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("opUp()void"):
	default:
		Trap()
	}
	return true
}

func create(version, childVersion string, akitaDAO uint64, akitaDAOEscrow escrow.Config) {
	base.Version.Set(StringBytes(version))
	factory.ChildVersion.Set(StringBytes(childVersion))
	base.DAO.Set(akitaDAO)
	escrow.Escrow.Set(Encode(akitaDAOEscrow))
}

func offered() Sale {
	return Sale{
		Price:        Decode[uint64](txn.ApplicationArgs[1]),
		PaymentAsset: Decode[uint64](txn.ApplicationArgs[2]),
		Expiration:   Decode[uint64](txn.ApplicationArgs[3]),
		ReservedFor:  Decode[address](txn.ApplicationArgs[4]),
		GateID:       Decode[uint64](txn.ApplicationArgs[5]),
		Marketplace:  Decode[address](txn.ApplicationArgs[6]),
	}
}

func list(payment, assetXfer uint64, sale Sale, name string, proof [][32]byte) uint64 {
	canList(sale)
	asset_ := Group(assetXfer).XferAsset
	joins := global.AssetOptInMinBalance
	// One payment of the prize, one to a referrer, and four more if they are in
	// an asset: to the creator, two marketplaces and the seller.
	payouts := factory.DisbursementCost(1) + factory.RewardsOptInCost(asset_)
	if sale.PaymentAsset == 0 {
		payouts += factory.DisbursementCost(1)
	} else {
		joins *= 2
		payouts += factory.DisbursementCost(5) + factory.RewardsOptInCost(sale.PaymentAsset)
	}
	total := creationMBR + escrowCost(sale.PaymentAsset) + global.MinBalance + joins + payouts
	base.Paid(payment, total)
	base.Check(Group(assetXfer).Sender == txn.Sender, "IPAY")
	base.Check(Group(assetXfer).AssetReceiver == app.Address, "IPAY")
	base.Check(Group(assetXfer).AssetAmount > 0, "IPAY")
	royalty := factory.Royalties(asset_, name, proof)

	id := mint(asset_, false, sale, Group(payment).Sender, total, royalty)
	fund(id, payouts)
	join(id, global.AssetOptInMinBalance, asset_)
	itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: base.AddressOf(id), Amount: Group(assetXfer).AssetAmount, Fee: 0})
	joinPayment(id, joins, sale.PaymentAsset)
	return id
}

func listPrizeBox(transfer, payment uint64, sale Sale) uint64 {
	canList(sale)
	base.Check(Group(transfer).ApplicationArgs[0] == Selector("transfer(address)void") && Group(transfer).OnCompletion == tx.ActionNoOp, "BMPT")
	box := Group(transfer).ApplicationID
	base.Check(factory.PrizeBoxOwner(box) == AddressBytes(app.Address), "NPBO")
	joins, payouts := 0, factory.DisbursementCost(1)
	if sale.PaymentAsset != 0 {
		// The box has no creator who earns a share.
		joins = global.AssetOptInMinBalance
		payouts = factory.DisbursementCost(4) + factory.RewardsOptInCost(sale.PaymentAsset)
	}
	total := creationMBR + escrowCost(sale.PaymentAsset) + global.MinBalance + joins + payouts
	base.Paid(payment, total)

	id := mint(box, true, sale, Group(payment).Sender, total, 0)
	fund(id, payouts)
	PrizeBox{ApplicationID: box, Fee: 0}.Transfer(base.AddressOf(id))
	joinPayment(id, joins, sale.PaymentAsset)
	return id
}

func canList(sale Sale) {
	base.Check(sale.Price >= minPrice, "PRLO")
	base.Check(factory.ProgramExists(), "CNST")
}

// escrowCost is what the accounts for the fees need to join the asset that the
// buyer pays with.
func escrowCost(asset_ uint64) uint64 {
	if asset_ == 0 {
		return 0
	}
	return global.AssetOptInMinBalance * base.SplitOptInCount(base.DAO.Must(), escrow.Account(), asset_)
}

// mint creates a listing. It returns the deposit to the funder at the end.
func mint(prize uint64, isPrizeBox bool, sale Sale, funder address, deposit, royalty uint64) uint64 {
	Listing{
		ApprovalProgram:    factory.Contents(),
		ClearStateProgram:  listingClear,
		ExtraProgramPages:  1,
		GlobalNumByteSlice: listingBytes,
		GlobalNumUint:      listingUints,
		Fee:                0,
	}.Create(prize, isPrizeBox, sale.Price, sale.PaymentAsset, sale.Expiration, txn.Sender,
		factory.Funder{Account: funder, Amount: deposit}, sale.ReservedFor, royalty, sale.GateID, sale.Marketplace,
		AsString(factory.ChildVersion.Must()), base.DAO.Must(), Decode[escrow.Config](escrow.Escrow.Must()))
	return InnerField(0, CreatedApplicationID)
}

func fund(id, payouts uint64) {
	itxn.Submit(itxn.Payment{Receiver: base.AddressOf(id), Amount: global.MinBalance + payouts, Fee: 0})
}

func join(id, amount, asset_ uint64) {
	Listing{ApplicationID: id, Fee: 0}.Optin(itxn.Payment{Receiver: base.AddressOf(id), Amount: amount, Fee: 0}, asset_)
}

// joinPayment lets a listing and the accounts for the fees join the asset that
// the buyer pays with.
func joinPayment(id, amount, asset_ uint64) {
	if asset_ != 0 {
		join(id, amount, asset_)
		if !base.Joined(escrow.Account(), asset_) {
			escrow.OptEscrowIn(asset_)
		}
	}
}

func gatedPurchase(payment, gateTxn, id uint64, marketplace address) {
	throughGate(gateTxn, id)
	buy(payment, id, marketplace)
}

func purchase(payment, id uint64, marketplace address) {
	withoutGate(id)
	buy(payment, id, marketplace)
}

func gatedPurchaseAsa(assetXfer, gateTxn, id uint64, marketplace address) {
	throughGate(gateTxn, id)
	buyAsa(assetXfer, id, marketplace)
}

func purchaseAsa(assetXfer, id uint64, marketplace address) {
	withoutGate(id)
	buyAsa(assetXfer, id, marketplace)
}

func delist(id uint64) {
	isListing(id)
	funder := factory.FunderOf(id)
	Listing{ApplicationID: id, OnCompletion: tx.ActionDeleteApplication, Fee: 0}.Delist(txn.Sender)
	refund(funder)
}

func isListing(id uint64) {
	creator, found := AppParam(id, AppCreator)
	Assert(found, "application is missing")
	base.Check(creator == app.Address, "NALS")
}

func gateOf(id uint64) uint64 {
	gate, _ := OtherGlobal[uint64](id, "gate_id")
	return gate
}

func withoutGate(id uint64) {
	isListing(id)
	base.Check(gateOf(id) == 0, "HGTE")
}

// throughGate asks for a check of the buyer, or of the account that the wallet
// of the buyer belongs to.
func throughGate(gateTxn, id uint64) {
	wallet := base.WalletOf(txn.Sender)
	origin := base.OriginOf(wallet)
	isListing(id)
	base.Check(base.GateCheck(gateTxn, origin, wallet, gateOf(id)), "FGTE")
}

// buy reads the funder first, because the call deletes the listing.
func buy(payment, id uint64, marketplace address) {
	base.Check(Group(payment).Receiver == app.Address, "IPAY")
	funder := factory.FunderOf(id)
	Listing{ApplicationID: id, OnCompletion: tx.ActionDeleteApplication, Fee: 0}.Purchase(itxn.Payment{Receiver: base.AddressOf(id), Amount: Group(payment).Amount, Fee: 0}, txn.Sender, marketplace)
	refund(funder)
}

func buyAsa(assetXfer, id uint64, marketplace address) {
	base.Check(Group(assetXfer).AssetReceiver == app.Address, "IXFR")
	base.Check(Group(assetXfer).AssetAmount > 0, "IXFR")
	funder := factory.FunderOf(id)
	// Like the original, this call has the action NoOp.
	Listing{ApplicationID: id, Fee: 0}.PurchaseAsa(itxn.AssetTransfer{Asset: Group(assetXfer).XferAsset, Receiver: base.AddressOf(id), Amount: Group(assetXfer).AssetAmount, Fee: 0}, txn.Sender, marketplace)
	refund(funder)
}

func refund(funder factory.Funder) {
	itxn.Submit(itxn.Payment{Receiver: funder.Account, Amount: funder.Amount, Fee: 0})
}

//tealgo:clear version-only
func Clear() {}
