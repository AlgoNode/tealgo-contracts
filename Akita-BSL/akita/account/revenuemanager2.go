// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/revenue-manager/contract.algo.ts,
// github.com/akita-protocol/akita-sc at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package revenuemanager2 is the RevenueManagerPlugin in its second deployed
// revision, REVISION=2. It can take over
// escrows from an older manager. The body is in lib/revenue. The manual
// router keeps the order of checks of the original program.
//
//tealgo:app global=1,1 extra=1
package revenuemanager2

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/revenue"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64)void
//tealgo:wire call NoOp optIn(uint64,bool,uint64[],pay)void
//tealgo:wire call NoOp newReceiveEscrow(uint64,bool,string,address,bool,bool,((uint64,string),uint8,uint64)[])void
//tealgo:wire call NoOp newReceiveEscrowWithRef(uint64,bool,string,address,bool,bool,(uint64,byte[]))void
//tealgo:wire call NoOp migrateReceiveEscrow(uint64,bool,string,(address,bool,bool,uint64,uint8,uint64,uint64,uint64),uint64[],((uint64,string),uint8,uint64)[],(uint64,byte[]),bool)void
//tealgo:wire call NoOp startEscrowDisbursement(uint64,bool)void
//tealgo:wire call NoOp processEscrowAllocation(uint64,bool,uint64[])void
//tealgo:wire call NoOp finalizeEscrowDisbursement(uint64,bool,uint64[])void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(string,uint64)void"), "unknown method")
		revenue.Create(arg.Text(1), arg.Number(2))
		return true
	}
	if txn.ApplicationArgs[0] == Selector("migrateReceiveEscrow(uint64,bool,string,(address,bool,bool,uint64,uint8,uint64,uint64,uint64),uint64[],((uint64,string),uint8,uint64)[],(uint64,byte[]),bool)void") {
		revenue.MigrateReceiveEscrow(arg.Number(1), arg.Flag(2), arg.Text(3), revenue.Info(4), arg.Numbers(5), revenue.Splits(6), revenue.Ref(7), arg.Flag(8))
	} else {
		revenue.Common(txn.ApplicationArgs[0])
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }
