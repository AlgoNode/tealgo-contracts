// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/factory.algo.ts,
// utils/base-contracts/base.ts, utils/base-contracts/factory.ts and
// utils/functions.ts, github.com/akita-protocol/akita-sc at
// bc933248de7d1ec549116f0820ba3fdf69266fbc (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-27: rewritten in TealGo.

// Package factory is what both revisions of the AbstractedAccountFactory have
// in common. The factory keeps the program of the wallets in a box.
//
//tealgo:package
package factory

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/ledger"
import "tealgo/tx"

const program bytes = "bc"

const page = 4096

// chunk is the most that one call of loadBoxedContract can bring.
const chunk = 2032

// Clear is the clear program of a wallet.
const Clear bytes = "\x0b\x81\x01\x43"

// HomeCost is what a wallet keeps, next to the least balance: the box of its
// escrow factory.
const HomeCost = 12_100

// Percentages have three decimals.
const divisor = 100_000

const (
	notDAO     = "ERR:NDAO"
	badOrder   = "ERR:ICOR"
	noProgram  = "ERR:CNST"
	badUpgrade = "ERR:IUPG"
	noUpdates  = "ERR:FUNA"
	onlyAdmin  = "ERR:ADMN"
)

var version = Global[bytes]("version")

// Akita is the application of the DAO.
var Akita = Global[uint64]("akita_dao")

// ChildVersion is the version of the program in the box.
var ChildVersion = Global[bytes]("child_contract_version")

// Escrows is the escrow factory.
var Escrows = Global[uint64]("escrow_factory")

// Revocation is the application that may remove plugins from new wallets.
var Revocation = Global[uint64]("revocation")

// Domain is a part of the names of new wallets.
var Domain = Global[bytes]("domain")

func Create(text bytes, escrows uint64, revocation uint64, domain bytes) {
	version = text
	Escrows = escrows
	Revocation = revocation
	Domain = domain
}

// ByDAO wants a call by the wallet of the DAO.
func ByDAO() { common.Check(txn.Sender == dao.Home(dao.Wallet(Akita)), notDAO) }

func UpdateRevocation(id uint64) {
	ByDAO()
	Revocation = id
}

func UpdateAkitaDAO(id uint64) {
	ByDAO()
	Akita = id
}

// Update accepts a new program for the factory from the update plugin of the
// DAO.
func Update(text bytes) {
	ByDAO()
	common.Check(dao.Listed(Akita, dao.Plugins, 2) == app.CallerID, badUpgrade)
	version = text
}

func InitBoxedContract(text bytes, size uint64) {
	ChildVersion = text
	if _, exists := BoxLen(program); exists {
		ByDAO()
		BoxResize(program, size)
	} else {
		common.Check(txn.Sender == app.Creator, notDAO)
		_ = BoxCreate(program, size)
	}
}

// LoadBoxedContract wants all chunks right behind the call that has made the
// box, by the same sender.
func LoadBoxedContract(offset uint64, data bytes) {
	call := Group(txn.GroupIndex - offset/chunk - 1)
	common.Check(call.TypeEnum == tx.KindApplicationCall, badOrder)
	common.Check(call.ApplicationID == app.ID, badOrder)
	common.Check(call.NumAppArgs == 3, badOrder)
	common.Check(call.OnCompletion == tx.ActionNoOp, badOrder)
	common.Check(call.ApplicationArgs[0] == Selector("initBoxedContract(string,uint64)void"), badOrder)
	common.Check(call.Sender == txn.Sender, badOrder)
	_, exists := BoxLen(program)
	common.Check(exists, noProgram)
	BoxReplace(program, offset, data)
}

func DeleteBoxedContract() {
	ByDAO()
	_ = BoxDelete(program)
}

// Size is the length of the program of the wallets.
func Size() uint64 {
	size, exists := BoxLen(program)
	Assert(exists, "no program")
	return size
}

func First(size uint64) bytes { return BoxExtract(program, 0, size) }

func Rest(size uint64) bytes { return BoxExtract(program, page, size-page) }

// UpdateWallet installs the program in a wallet. Its administrator calls this.
// The second revision wants the wallet to allow it, and lets a wallet leave it
// to anybody.
func UpdateWallet(id uint64) {
	automatic := false
	if common.Revision == 2 {
		settings, known := OtherGlobalRaw(id, "update_settings")
		common.Check(known, noUpdates)
		automatic = GetBit(CellBytes(settings), 1) != 0
		common.Check(GetBit(CellBytes(settings), 0) != 0, noUpdates)
	}
	if !automatic {
		admin, _ := OtherGlobalRaw(id, "admin")
		common.Check(CellBytes(admin) == AddressBytes(txn.Sender), onlyAdmin)
	}
	size := Size()
	first := First(min(size, page))
	rest := ""
	if size > page {
		rest = Rest(size)
	}
	// The steps have no check of the ID, like the original.
	InnerBegin(appl)
	InnerSet(ClearStateProgram, Clear)
	InnerAppend(ApprovalProgramPages, first)
	InnerAppend(ApprovalProgramPages, rest)
	InnerSet(OnCompletion, tx.ActionUpdateApplication)
	InnerSet(ApplicationID, id)
	InnerFee(0)
	InnerAppend(ApplicationArgs, Selector("update(string)void"))
	InnerAppend(ApplicationArgs, Encode(AsString(ChildVersion)))
	InnerSubmit()
}

// WalletCost is the deposit for a wallet without the fee: its program and
// state, the least balance and HomeCost.
func WalletCost() uint64 {
	if common.Revision == 1 {
		return global.MinBalance + 1_118_600
	}
	return global.MinBalance + 2_254_100
}

// rewardCost is the deposit of the rewards contract for a payment to one
// account.
func rewardCost() uint64 {
	if common.Revision == 1 {
		return 60_600
	}
	return 67_000
}

func Fee() uint64 { return dao.Listed(Akita, dao.WalletFees, 0) }

// Cost is what the sender has to pay for a new wallet.
func Cost() uint64 {
	fee := Fee()
	reward := 0
	if fee != 0 && dao.WalletOf(Akita, txn.Sender) != 0 {
		reward = rewardCost()
	}
	return WalletCost() + fee + reward
}

// Refer pays the referrer of the sender a part of a fee through the rewards
// contract. It returns what is left of the fee and what the payment has cost.
func Refer(fee uint64) (uint64, uint64) {
	id := dao.WalletOf(Akita, txn.Sender)
	if id == 0 {
		return fee, 0
	}
	referrer, _ := OtherGlobalRaw(id, "referrer")
	if CellBytes(referrer) == AddressBytes(Zero()) {
		return fee, 0
	}
	percent := dao.Listed(Akita, dao.WalletFees, 1)
	Assert(percent <= divisor, "percentage")
	part := max(MulDiv(fee, percent, divisor), 1)
	rewards := dao.Listed(Akita, dao.Apps, 1)
	cost := rewardCost()
	now := global.LatestTimestamp
	// The referrer goes in with any length.
	allocations := "\x00\x01" + CellBytes(referrer) + Itob(part)
	itxn.Submit(
		itxn.Payment{Receiver: dao.Home(rewards), Amount: cost + part, Fee: 0},
		itxn.ApplicationCall{ApplicationID: rewards,
			ApplicationArgs: []bytes{Selector("createInstantDisbursement(pay,uint64,uint64,(address,uint64)[])uint64"), Itob(now),
				Itob(now + ledger.Week), allocations}, Fee: 0},
	)
	Assert(len(inner.Answer(InnerField(1, LastLog))) == 8, "length of the result")
	return fee - part, cost
}

// Send pays from the factory. The network fee comes from the sender.
func Send(to address, amount uint64) {
	itxn.Submit(itxn.Payment{Amount: amount, Receiver: to, Fee: 0})
}

// Join opts the factory in to an asset. The payment covers this and the
// accounts that still have to follow.
func Join(coin uint64) {
	itxn.Submit(itxn.AssetTransfer{Receiver: app.Address, Asset: coin, Amount: 0, Fee: 0})
}

// JoinCost is the deposit for this many accounts besides the factory.
func JoinCost(others uint64) uint64 { return global.AssetOptInMinBalance * (1 + others) }

// Basic runs the methods that are the same in both revisions.
func Basic(selector bytes) {
	switch selector {
	case Selector("updateRevocation(uint64)void"):
		UpdateRevocation(arg.Number(1))
	case Selector("cost()uint64"):
		arg.Return(Itob(Cost()))
	case Selector("updateWallet(uint64)void"):
		UpdateWallet(arg.Number(1))
	case Selector("opUp()void"):
	case Selector("initBoxedContract(string,uint64)void"):
		InitBoxedContract(arg.Text(1), arg.Number(2))
	case Selector("loadBoxedContract(uint64,byte[])void"):
		LoadBoxedContract(arg.Number(1), arg.Text(2))
	case Selector("deleteBoxedContract()void"):
		DeleteBoxedContract()
	case Selector("updateAkitaDAO(uint64)void"):
		UpdateAkitaDAO(arg.Number(1))
	default:
		panic("unknown method")
	}
}
