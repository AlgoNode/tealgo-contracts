// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-28: rewritten in TealGo.

// Package akitadao1 is the DAO of Akita in its first deployed revision,
// REVISION=1. What it does is in lib/council. The manual router keeps the order
// of checks of the original program. No method of this revision writes the
// lists of applications and fees at first.
//
//tealgo:app global=5,59 extra=3
package akitadao1

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/council"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp partiallyInitialize()void
//tealgo:wire call NoOp initialize()void
//tealgo:wire call NoOp newProposal(pay,byte[36],(uint8,byte[])[])uint64
//tealgo:wire call NoOp editProposal(uint64,byte[36],(uint8,byte[])[])void
//tealgo:wire call NoOp editProposalWithPayment(pay,uint64,byte[36],(uint8,byte[])[])void
//tealgo:wire call NoOp deleteProposal(uint64)void
//tealgo:wire call NoOp submitProposal(uint64)void
//tealgo:wire call NoOp voteProposal(pay,uint64,uint8)void
//tealgo:wire call NoOp finalizeProposal(uint64)void
//tealgo:wire call NoOp executeProposal(uint64)void
//tealgo:wire call NoOp deleteProposalVotes(uint64,address[])void
//tealgo:wire call NoOp setupCost()uint64
//tealgo:wire call NoOp proposalCost((uint8,byte[])[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp getProposal(uint64)(uint8,byte[36],(uint64,uint64,uint64),address,uint64,uint64,uint64,(uint8,byte[])[])
//tealgo:wire call NoOp mustGetExecution(byte[32])(uint64,uint64)
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		council.Phase = council.Fresh
		council.Version = ""
	}
	if txn.NumAppArgs == 0 {
		return txn.OnCompletion == tx.ActionNoOp && txn.ApplicationID == 0
	}
	if txn.ApplicationArgs[0] == Selector("update(string)void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "action")
		council.Update(arg.Text(1))
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	Assert(txn.ApplicationID != 0, "no method creates it")
	council.Common(txn.ApplicationArgs[0])
	return true
}

//tealgo:clear version-only
func Clear() {}
