// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/escrow/factory.algo.ts,
// github.com/akita-protocol/akita-sc at 4ccbd86f (REVISION=1) and
// 7fbaa0b85e3475020b673734dadb73bd542ff14a (REVISION=2).
// Changed on 2026-12-27: rewritten in TealGo.

// Package escrowfactory is the EscrowFactory of Akita in both deployed
// revisions, chosen with -D REVISION=1 or 2. It creates escrow accounts and
// knows which application or account controls a wallet. The second revision
// logs why it refuses a call. The manual router keeps the order of checks of
// the original program.
//
//tealgo:app global=0,0
package escrowfactory

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "tealgo/tx"

// The programs that the originals create, compiled from
// projects/akita-sc/smart_contracts/escrow/contract.algo.ts of the same
// commits. An escrow keeps its creator, and lets the factory rekey and delete it.
const escrow1 bytes = "\x0b\x20\x02\x01\x00\x80\x04\x24\x37\x8d\x3c\x36\x1a\x00\x8e\x01\x00\x25\x31\x19\x14\x44\x31\x18\x41\x00\x0e\x80\x04\x65\xa9\x7b\xcc\x36\x1a\x00\x8e\x01\x00\x39\x00\x80\x04\x8e\x79\x35\x8d\x36\x1a\x00\x8e\x01\x00\x0d\x00\x31\x19\x81\x05\x12\x31\x18\x10\x44\x42\x00\x40\x36\x1a\x01\x49\x23\x59\x81\x02\x08\x4b\x01\x15\x12\x44\x57\x02\x00\x80\x07\x63\x72\x65\x61\x74\x6f\x72\x4c\x67\x22\x43\x36\x1a\x01\x49\x15\x81\x20\x12\x44\x31\x00\x32\x09\x12\x44\xb1\x32\x0a\xb2\x07\xb2\x20\x23\xb2\x08\x22\xb2\x10\x23\xb2\x01\xb3\x22\x43\x31\x00\x32\x09\x12\x44\xb1\x32\x09\xb2\x09\x22\xb2\x10\x23\xb2\x01\xb3\x22\x43"
const escrow2 bytes = "\x0b\x20\x02\x01\x00\x80\x04\x24\x37\x8d\x3c\x36\x1a\x00\x8e\x01\x00\x25\x31\x19\x14\x44\x31\x18\x41\x00\x0e\x80\x04\x65\xa9\x7b\xcc\x36\x1a\x00\x8e\x01\x00\x39\x00\x80\x04\x8e\x79\x35\x8d\x36\x1a\x00\x8e\x01\x00\x0d\x00\x31\x19\x81\x05\x12\x31\x18\x10\x44\x42\x00\x50\x36\x1a\x01\x49\x23\x59\x81\x02\x08\x4b\x01\x15\x12\x44\x57\x02\x00\x80\x07\x63\x72\x65\x61\x74\x6f\x72\x4c\x67\x22\x43\x36\x1a\x01\x49\x15\x81\x20\x12\x44\x31\x00\x32\x09\x12\x40\x00\x0c\x80\x08\x45\x52\x52\x3a\x4f\x43\x43\x52\xb0\x00\xb1\x32\x0a\x4b\x01\xb2\x20\xb2\x07\x23\xb2\x08\x22\xb2\x10\x23\xb2\x01\xb3\x22\x43\x31\x00\x32\x09\x12\x40\x00\x0c\x80\x08\x45\x52\x52\x3a\x4f\x46\x43\x44\xb0\x00\xb1\x32\x09\xb2\x09\x22\xb2\x10\x23\xb2\x01\xb3\x22\x43"
const escrowClear bytes = "\x0b\x81\x01\x43"

const (
	pages    = 100_000 // for the application of an escrow
	stateKey = 50_000  // for its one stored value
	leastBox = 8_900   // for a box with a name of 16 bytes
	perByte  = 400
)

// The reasons of the second revision.
const (
	badPayment = "ERR:IPAY"
	onlyApps   = "ERR:OAPP"
	badApp     = "ERR:IAPP"
	badCreator = "ERR:ICRE"
	registered = "ERR:EREG"
	unknown    = "ERR:NREG"
	forbidden  = "ERR:FORB"
	noAccount  = "ERR:NACT"
)

type Escrow interface {
	Create(creator bytes)
	Rekey(to address)
	Delete()
}

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire call NoOp new(pay)uint64
//tealgo:wire call NoOp register(pay,uint64)void
//tealgo:wire call NoOp delete(uint64)void
//tealgo:wire call NoOp cost()uint64
//tealgo:wire call NoOp registerCost()uint64
//tealgo:wire call NoOp exists(address)bool
//tealgo:wire call NoOp get(address)byte[]
//tealgo:wire call NoOp mustGet(address)byte[]
//tealgo:wire call NoOp getList(address[])byte[][]
//tealgo:wire call NoOp mustGetList(address[])byte[][]
func Approve() bool {
	if txn.NumAppArgs == 0 {
		return txn.OnCompletion == tx.ActionNoOp && txn.ApplicationID == 0
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	Assert(txn.ApplicationID != 0, "no application")
	switch txn.ApplicationArgs[0] {
	case Selector("new(pay)uint64"):
		arg.Return(Itob(open(arg.Payment(1))))
	case Selector("register(pay,uint64)void"):
		register(arg.Payment(1), arg.Number(1))
	case Selector("delete(uint64)void"):
		remove(arg.Number(1))
	case Selector("cost()uint64"):
		arg.Return(Itob(openCost()))
	case Selector("registerCost()uint64"):
		arg.Return(Itob(boxCost(8)))
	case Selector("exists(address)bool"):
		_, known := BoxLen(name(arg.Address(1)))
		arg.Return(Encode(known))
	case Selector("get(address)byte[]"):
		data, _ := BoxGet(name(arg.Address(1)))
		arg.Return(arg.Counted(data))
	case Selector("mustGet(address)byte[]"):
		arg.Return(arg.Counted(controller(name(arg.Address(1)))))
	case Selector("getList(address[])byte[][]"):
		list(false)
	case Selector("mustGetList(address[])byte[][]"):
		list(true)
	default:
		panic("unknown method")
	}
	return true
}

// name is the box of an account: half of its address.
func name(who address) bytes { return AddressBytes(who)[:16] }

func openCost() uint64 { return pages + stateKey + global.MinBalance }

func boxCost(size uint64) uint64 { return leastBox + size*perByte }

// paid requires the payment of exactly this amount to the factory.
func paid(at uint64, amount uint64) {
	payment := Group(at)
	if common.Revision == 2 {
		common.Check(payment.Receiver == app.Address, badPayment)
		common.Check(payment.Amount == amount, badPayment)
	} else {
		Assert(payment.Receiver == app.Address && payment.Amount == amount, "invalid payment")
	}
}

// open creates an escrow account for the application or account that calls,
// and gives it to it.
func open(payment uint64) uint64 {
	caller := app.CallerID
	owner := txn.Sender
	creator := ""
	if caller == 0 {
		creator = name(owner)
	} else {
		creator = Itob(caller)
		owner = app.CallerAddress
	}
	paid(payment, openCost())
	program := escrow1
	if common.Revision == 2 {
		program = escrow2
	}
	Escrow{
		GlobalNumByteSlice: 1,
		ClearStateProgram:  escrowClear,
		ApprovalProgram:    program,
		OnCompletion:       tx.ActionNoOp,
		Fee:                0,
	}.Create(creator)
	id := InnerField(0, CreatedApplicationID)
	holder, found := AppParam(id, AppAddress)
	Assert(found, "application exists")
	itxn.Submit(itxn.Payment{Amount: global.MinBalance, Receiver: holder, Fee: 0})
	Escrow{OnCompletion: tx.ActionNoOp, ApplicationID: id, Fee: 0}.Rekey(owner)
	return id
}

// register notes the calling application as the controller of its own account,
// with id 0, or of an escrow that it has made here.
func register(payment uint64, id uint64) {
	caller := app.CallerID
	common.Check(caller != 0, onlyApps)
	creator := Itob(caller)
	if id == 0 {
		id = caller
	} else {
		maker, found := AppParam(id, AppCreator)
		Assert(found, "application exists")
		common.Check(maker == app.Address, badApp)
		stored, _ := OtherGlobalRaw(id, "creator")
		creator = CellBytes(stored)
		common.Check(Btoi(creator) == caller, badCreator)
	}
	who := home(id)
	_, known := BoxLen(who)
	common.Check(!known, registered)
	paid(payment, boxCost(len(creator)))
	_ = BoxDelete(who)
	BoxPut(who, creator)
}

// home is the box of the account of an application.
func home(id uint64) bytes {
	who, found := AppParam(id, AppAddress)
	Assert(found, "application exists")
	return name(who)
}

// remove deletes an escrow and its box, and returns what both have cost.
func remove(id uint64) {
	who := home(id)
	creator, known := BoxGet(who)
	common.Check(known, unknown)
	receiver := txn.Sender
	if len(creator) == 8 {
		common.Check(app.CallerID == Btoi(creator), forbidden)
		receiver = app.CallerAddress
	} else {
		common.Check(name(receiver) == creator, forbidden)
	}
	Escrow{OnCompletion: tx.ActionDeleteApplication, ApplicationID: id, Fee: 0}.Delete()
	_ = BoxDelete(who)
	itxn.Submit(itxn.Payment{Amount: pages + stateKey + boxCost(len(creator)), Receiver: receiver, Fee: 0})
}

func controller(who bytes) bytes {
	creator, known := BoxGet(who)
	common.Check(known, noAccount)
	return creator
}

// list has the controllers of many accounts as byte[][]: the places of the
// texts, then the texts. Accounts without one have an empty text, or are
// refused if must is set.
func list(must bool) {
	who := txn.ApplicationArgs[1]
	count := ExtractUint16(who, 0)
	Assert(count*32+2 == len(who), "count of addresses")
	places, texts := "", ""
	for i := range count {
		creator, known := BoxGet(who[i*32+2:][:16])
		if must {
			common.Check(known, noAccount)
		}
		places += Itob(count*2 + len(texts))[6:]
		texts += arg.Counted(creator)
	}
	arg.Return(who[:2] + places + texts)
}

//tealgo:clear
func Clear() bool { return true }
