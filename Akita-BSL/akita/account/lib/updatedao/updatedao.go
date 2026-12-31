// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/update-akita-dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at 09594939c1a1cb08b1b2c72d6153a34270887a29,
// c30edbd965518f4f4d1391840aee948e52560543, f9fc03b2e7f25affa85dde09ac1dae332a7e77ce
// and 7fbaa0b85e3475020b673734dadb73bd542ff14a.
// Changed on 2026-12-27: rewritten in TealGo.

// Package updatedao is the body of the UpdateAkitaDAOPlugin, with which the
// Akita DAO updates its contracts through its wallet. A new program is loaded
// into a box in the same group that uses it.
//
//tealgo:package
package updatedao

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"
import "tealgo/tx"

// Revision is 1 to 4, in the order of the commits above.
//
//	1  the first one
//	2  one byte less in a chunk
//	3  updateFactoryChildContract
//	4  reasons in the log, a version, escrows with a name, and every method
//	   wants the wallet of the DAO
const Revision = Template[uint64]("REVISION")

const page = 4096

// chunk is the most that one call of loadBoxedContract can bring.
const chunk = 2026
const firstChunk = 2027

// factoryChunk is the same for a factory, which has no argument for a wallet.
const factoryChunk = 2032

const program bytes = "bc"

const (
	notDAO    = "ERR:NDAO"
	badOrder  = "ERR:ICOR"
	noProgram = "ERR:CNST"
)

var akitaDAO = Global[uint64]("akita_dao")
var clearProgram = Global[bytes]("clear_program")

// The version of the program in the box.
var childVersion = Global[bytes]("child_contract_version")

// Akita is what the contracts of the DAO have for updates.
type Akita interface {
	UpdateAkitaDAO(dao uint64)
	UpdateRevocation(app uint64)
}

func Create(dao uint64, clear bytes) {
	akitaDAO = dao
	clearProgram = clear
}

func check(ok bool, reason bytes) {
	if Revision == 4 {
		wallet.Check(ok, reason)
	} else {
		Assert(ok, "refused")
	}
}

// fromDAO returns the account that the plugin acts for. It has to be the
// wallet of the Akita DAO.
func fromDAO(id uint64) address {
	spending, _ := OtherGlobalRaw(id, wallet.Spending)
	dao, _ := OtherGlobalRaw(akitaDAO, "wallet")
	if Revision == 4 {
		wallet.Check(id == CellUint(dao), notDAO)
	}
	home, found := AppParam(CellUint(dao), AppAddress)
	Assert(found, "application exists")
	check(CellBytes(spending) == AddressBytes(home), notDAO)
	return home
}

// loose is fromDAO in the methods that rely on the called contract before
// revision 4.
func loose(id uint64) address {
	if Revision == 4 {
		return fromDAO(id)
	}
	spending, _ := OtherGlobalRaw(id, wallet.Spending)
	return AsAddress(CellBytes(spending))
}

func SetClearProgram(id uint64, back bool, clear bytes) {
	_ = fromDAO(id)
	clearProgram = clear
	wallet.HandBack(back, id)
}

func InitBoxedContract(id uint64, version bytes, size uint64) {
	_ = fromDAO(id)
	childVersion = version
	if _, exists := BoxLen(program); exists {
		BoxResize(program, size)
	} else {
		_ = BoxCreate(program, size)
	}
}

// follows checks that a member of the group is a call of this plugin by the
// same sender.
func follows(at uint64, selector bytes) {
	call := Group(at)
	check(call.TypeEnum == tx.KindApplicationCall, badOrder)
	check(call.ApplicationID == app.ID, badOrder)
	check(call.NumAppArgs == 4, badOrder)
	check(call.OnCompletion == tx.ActionNoOp, badOrder)
	check(call.ApplicationArgs[0] == selector, badOrder)
	check(call.Sender == txn.Sender, badOrder)
}

func LoadBoxedContract(id uint64, offset uint64, data bytes) {
	_ = fromDAO(id)
	var size uint64 = chunk
	if Revision == 1 {
		size = firstChunk
	}
	follows(txn.GroupIndex-offset/size-1, Selector("initBoxedContract(uint64,string,uint64)void"))
	_, exists := BoxLen(program)
	check(exists, noProgram)
	BoxReplace(program, offset, data)
}

func DeleteBoxedContract(id uint64, back bool) {
	_ = fromDAO(id)
	_ = BoxDelete(program)
	wallet.HandBack(back, id)
}

// loaded checks that the call before this one has loaded the program.
func loaded() {
	follows(txn.GroupIndex-1, Selector("loadBoxedContract(uint64,uint64,byte[])void"))
}

func UpdateApp(id uint64, back bool, target uint64) {
	if Revision == 4 {
		_ = fromDAO(id)
	}
	spending, _ := OtherGlobalRaw(id, wallet.Spending)
	loaded()
	size, exists := BoxLen(program)
	Assert(exists, "no program")
	first := BoxExtract(program, 0, min(size, page))
	rest := ""
	if size > page {
		rest = BoxExtract(program, page, size-page)
	}
	version := AsString(childVersion)
	// The steps have no check of the target, like the original.
	InnerBegin(appl)
	InnerSet(ClearStateProgram, clearProgram)
	InnerSet(RekeyTo, wallet.Back(back, id))
	InnerAppend(ApprovalProgramPages, first)
	InnerAppend(ApprovalProgramPages, rest)
	InnerSet(OnCompletion, tx.ActionUpdateApplication)
	InnerSet(ApplicationID, target)
	InnerSet(Sender, AsAddress(CellBytes(spending)))
	InnerFee(0)
	InnerAppend(ApplicationArgs, Selector("update(string)void"))
	InnerAppend(ApplicationArgs, Encode(version))
	InnerSubmit()
}

func UpdateAkitaDaoAppIDForApp(id uint64, back bool, target uint64, dao uint64) {
	sender := loose(id)
	Akita{RekeyTo: wallet.Back(back, id), ApplicationID: target, Sender: sender, Fee: 0}.UpdateAkitaDAO(dao)
}

// UpdateAkitaDaoEscrowForApp passes the escrow on as it came. It was a number
// before revision 4 and has a name since.
func UpdateAkitaDaoEscrowForApp(id uint64, back bool, target uint64, selector bytes, escrow bytes) {
	sender := loose(id)
	itxn.Submit(itxn.ApplicationCall{RekeyTo: wallet.Back(back, id), ApplicationID: target, Sender: sender,
		ApplicationArgs: []bytes{selector, escrow}, Fee: 0})
}

func UpdateRevocation(id uint64, back bool, revocation uint64) {
	sender := fromDAO(id)
	apps, _ := OtherGlobalRaw(akitaDAO, "aal")
	factory := ExtractUint64(CellBytes(apps), 88)
	Akita{RekeyTo: wallet.Back(back, id), ApplicationID: factory, Sender: sender, Fee: 0}.UpdateRevocation(revocation)
}

// UpdateFactoryChildContract sends the program to a factory, which creates new
// contracts from it. The factory wants all chunks in one group. The last one
// hands the account back.
func UpdateFactoryChildContract(id uint64, back bool, factory uint64) {
	sender := fromDAO(id)
	loaded()
	size, exists := BoxLen(program)
	check(exists, noProgram)
	version := childVersion

	InnerBegin(appl)
	InnerSet(ApplicationID, factory)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, Selector("initBoxedContract(string,uint64)void"))
	InnerAppend(ApplicationArgs, arg.Counted(version))
	InnerAppend(ApplicationArgs, Itob(size))
	InnerFee(0)
	for offset := 0; offset < size; offset += factoryChunk {
		each := min(size-offset, factoryChunk)
		data := BoxExtract(program, offset, each)
		InnerNext(appl)
		InnerSet(RekeyTo, wallet.Back(back && offset+each >= size, id))
		InnerSet(ApplicationID, factory)
		InnerSet(Sender, sender)
		InnerAppend(ApplicationArgs, Selector("loadBoxedContract(uint64,byte[])void"))
		InnerAppend(ApplicationArgs, Itob(offset))
		InnerAppend(ApplicationArgs, arg.Counted(data))
		InnerFee(0)
	}
	InnerSubmit()
}
