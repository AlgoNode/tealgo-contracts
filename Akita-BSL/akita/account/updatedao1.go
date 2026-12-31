// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/update-akita-dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at 09594939c1a1cb08b1b2c72d6153a34270887a29
// and c30edbd965518f4f4d1391840aee948e52560543.
// Changed on 2026-12-27: rewritten in TealGo.

// Package updatedao1 is the UpdateAkitaDAOPlugin in its first two revisions,
// REVISION=1 and REVISION=2. updatedao3.go and updatedao4.go have other
// methods. All of them share lib/updatedao. The manual router keeps the order
// of checks of the original program.
//
//tealgo:app global=1,2
package updatedao1

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import dao "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/updatedao"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(uint64,byte[])void
//tealgo:wire call NoOp setClearProgram(uint64,bool,byte[])void
//tealgo:wire call NoOp initBoxedContract(uint64,string,uint64)void
//tealgo:wire call NoOp loadBoxedContract(uint64,uint64,byte[])void
//tealgo:wire call NoOp deleteBoxedContract(uint64,bool)void
//tealgo:wire call NoOp updateApp(uint64,bool,uint64)void
//tealgo:wire call NoOp updateAkitaDaoAppIDForApp(uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp updateAkitaDaoEscrowForApp(uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp updateRevocation(uint64,bool,uint64)void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint64,byte[])void"), "unknown method")
		dao.Create(arg.Number(1), arg.Text(2))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("setClearProgram(uint64,bool,byte[])void"):
		dao.SetClearProgram(arg.Number(1), arg.Flag(2), arg.Text(3))
	case Selector("initBoxedContract(uint64,string,uint64)void"):
		dao.InitBoxedContract(arg.Number(1), arg.Text(2), arg.Number(3))
	case Selector("loadBoxedContract(uint64,uint64,byte[])void"):
		dao.LoadBoxedContract(arg.Number(1), arg.Number(2), arg.Text(3))
	case Selector("deleteBoxedContract(uint64,bool)void"):
		dao.DeleteBoxedContract(arg.Number(1), arg.Flag(2))
	case Selector("updateApp(uint64,bool,uint64)void"):
		dao.UpdateApp(arg.Number(1), arg.Flag(2), arg.Number(3))
	case Selector("updateAkitaDaoAppIDForApp(uint64,bool,uint64,uint64)void"):
		dao.UpdateAkitaDaoAppIDForApp(arg.Number(1), arg.Flag(2), arg.Number(3), arg.Number(4))
	case Selector("updateAkitaDaoEscrowForApp(uint64,bool,uint64,uint64)void"):
		dao.UpdateAkitaDaoEscrowForApp(arg.Number(1), arg.Flag(2), arg.Number(3), Selector("updateAkitaDAOEscrow(uint64)void"), arg.Word(4))
	case Selector("updateRevocation(uint64,bool,uint64)void"):
		dao.UpdateRevocation(arg.Number(1), arg.Flag(2), arg.Number(3))
	default:
		panic("unknown method")
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }
