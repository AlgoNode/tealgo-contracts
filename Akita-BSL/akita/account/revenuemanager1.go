// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/revenue-manager/contract.algo.ts,
// github.com/akita-protocol/akita-sc at e3d62ae942f15ee9446154f20007688966767ddc.
// Changed on 2026-12-27: rewritten in TealGo.

// Package revenuemanager1 is the RevenueManagerPlugin in its first deployed
// revision, REVISION=1. The body is in lib/revenue. The manual
// router keeps the order of checks of the original program.
//
//tealgo:app global=1,1 extra=1
package revenuemanager1

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/revenue"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64)void
//tealgo:wire call NoOp optIn(uint64,bool,uint64[],pay)void
//tealgo:wire call NoOp newReceiveEscrow(uint64,bool,string,address,bool,bool,((uint64,string),uint8,uint64)[])void
//tealgo:wire call NoOp newReceiveEscrowWithRef(uint64,bool,string,address,bool,bool,(uint64,byte[]))void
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
	revenue.Common(txn.ApplicationArgs[0])
	return true
}

//tealgo:clear
func Clear() bool { return true }
