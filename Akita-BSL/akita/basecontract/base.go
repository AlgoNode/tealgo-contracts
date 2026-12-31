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

// Package base is what the Akita contracts of this directory have in common:
// their version, the DAO that they belong to, and how they ask the DAO and
// other applications.
//
//tealgo:package
package base

import "tealgo/tx"

// Version is the text of the last deployment or update.
var Version = Global[bytes]("version")

// DAO is the application that names all others.
var DAO = Global[uint64]("akita_dao")

// Result starts the log of a method with a result.
const Result bytes = "\x15\x1f\x7c\x75"

// Check fails with a code in the log, such as ERR:NDAO. Clients read it there.
func Check(ok bool, code bytes) {
	if !ok {
		Log("ERR:" + code)
		Trap()
	}
}

// Wallet is the application that holds the funds of the DAO.
func Wallet() uint64 {
	wallet, _ := OtherGlobal[uint64](DAO.Must(), "wallet")
	return wallet
}

// AddressOf is the account of an application that exists.
func AddressOf(id uint64) address {
	who, found := AppParam(id, AppAddress)
	Assert(found, "application is missing")
	return who
}

// ByDAO lets only the wallet of the DAO go on.
func ByDAO() { Check(txn.Sender == AddressOf(Wallet()), "NDAO") }

// Listed is number i of a list of numbers that the DAO stores, such as its
// applications for plugins under "pal".
func Listed(list bytes, i uint64) uint64 { return ListedBy(DAO.Must(), list, i) }

// ListedBy asks any DAO.
func ListedBy(dao uint64, list bytes, i uint64) uint64 {
	all, _ := OtherGlobal[bytes](dao, list)
	return ExtractUint64(all, 8*i)
}

// IsUpdate finds the one method that has to come with an update. The contracts
// look for it before they check the action of any other call.
func IsUpdate() bool {
	if txn.ApplicationArgs[0] != Selector("update(string)void") {
		return false
	}
	Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "update action")
	return true
}

// IsCreation tells whether the application is new. Only one method creates it.
func IsCreation(create bytes) bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID != 0 {
		return false
	}
	Assert(txn.ApplicationArgs[0] == create, "creation method")
	return true
}

// The kinds of transactions that calls ask for.
// Before is the place of the transaction n before this call, of the given kind.
func Before(n, kind uint64) uint64 {
	at := txn.GroupIndex - n
	Assert(Group(at).TypeEnum == kind, "transaction type")
	return at
}

// Paid checks that a payment gives this application exactly an amount.
func Paid(at, amount uint64) {
	Check(Group(at).Receiver == app.Address, "IPAY")
	Check(Group(at).Amount == amount, "IPAY")
}

// Joined tells whether an account has joined an asset.
func Joined(who address, asset_ uint64) bool {
	_, found := Holding(who, asset_, AssetBalance)
	return found
}

// SplitOptInCount is how many accounts still have to join: the escrow and all
// that it pays, or none if the escrow has joined.
func SplitOptInCount(dao uint64, escrow address, asset_ uint64) uint64 {
	if Joined(escrow, asset_) {
		return 0
	}
	splits, _ := OtherGlobal[bytes](dao, "revenue_splits")
	return 1 + ExtractUint16(splits, 0)
}

// WalletOf is the application that holds the funds of an account, 0 for none.
func WalletOf(who address) uint64 {
	answer := Ask(Listed("oal", 3), Selector("get(address)byte[]"), Encode(who))
	id := Decode[bytes](answer)
	if len(id) != 8 {
		return 0
	}
	return Btoi(id)
}

// OriginOf is the account that a wallet belongs to, or the sender without one.
// It is empty for a wallet that does not say.
func OriginOf(wallet uint64) bytes {
	if wallet == 0 {
		return AddressBytes(txn.Sender)
	}
	who, _ := OtherGlobal[bytes](wallet, "controlled_address")
	return who
}

// GateCheck tells whether a call before this one asked the gate contract to let
// an account pass gate id. That call fails unless the gate is open. who comes
// from OriginOf of the same wallet, or wallet is 0.
func GateCheck(at uint64, who bytes, wallet, id uint64) bool {
	if Group(at).ApplicationID != Listed("aal", 5) || Group(at).OnCompletion != tx.ActionNoOp || Group(at).NumAppArgs != 4 ||
		Group(at).ApplicationArgs[0] != Selector("mustCheck(address,uint64,byte[][])void") {
		return false
	}
	if wallet != 0 {
		OwnerOf(wallet)
	}
	if Group(at).ApplicationArgs[1] != who || Group(at).ApplicationArgs[2] != Itob(id) {
		return false
	}
	return true
}

// OwnerOf fails for a wallet that does not say whose account it uses.
func OwnerOf(wallet uint64) {
	_, found := OtherGlobal[bytes](wallet, "controlled_address")
	Assert(found, "no account")
}

func Exists(box bytes) bool {
	_, found := BoxLen(box)
	return found
}

// Short is a number in two bytes.
func Short(n uint64) bytes { return Itob(n)[6:] }

func Refund(amount uint64) {
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: amount, Fee: 0})
}

// Return logs the result of a method.
func Return(value bytes) { Log(Result + value) }

// Move takes another DAO.
func Move(dao uint64) {
	ByDAO()
	DAO.Set(dao)
}

// Update allows a new program, if the update plugin of the DAO calls for it.
func Update(version string) {
	ByDAO()
	Check(app.CallerID == Listed("pal", 2), "IUPG")
	Version.Set(StringBytes(version))
}

// Ask calls a method with one argument and returns its result.
func Ask(id uint64, selector, arg bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{selector, arg}, Fee: 0})
	return Answer(InnerField(0, LastLog))
}

// Answer is the result in the last log of a call.
func Answer(log bytes) bytes {
	Assert(log[:4] == Result, "no answer")
	return log[4:]
}

// Flag reads a bool. Only its first bit counts.
func Flag(answer bytes) bool {
	Assert(len(answer) == 1, "bool width")
	return answer[0] >= 0x80
}
