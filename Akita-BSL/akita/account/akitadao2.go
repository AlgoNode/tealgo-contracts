// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

// Package akitadao2 is the DAO of Akita in its second deployed revision,
// REVISION=2. What it does is in lib/council. The manual router keeps the order
// of checks of the original program.
//
//tealgo:app global=5,59 extra=3
package akitadao2

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/council"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,byte[36],uint64,(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64),((uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64)),((uint64,string),uint8,uint64)[])void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp setup(string,byte[32])uint64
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
	selector := txn.ApplicationArgs[0]
	if selector == Selector("update(string)void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "action")
		council.Update(arg.Text(1))
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(selector == Selector("create(string,uint64,byte[36],uint64,(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64),((uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64)),((uint64,string),uint8,uint64)[])void"), "unknown method")
		create(arg.Text(1), arg.Word(2), arg.Fixed(3, 36), arg.Number(4), arg.Fixed(5, 208), arg.Fixed(6, 264), arg.Fixed(7, 360), splits(8))
		return true
	}
	if selector == Selector("setup(string,byte[32])uint64") {
		setup(arg.Whole(1), arg.Fixed(2, 32))
		return true
	}
	council.Common(selector)
	return true
}

// splits is an argument ((uint64,string),uint8,uint64)[].
func splits(at uint64) bytes {
	all := txn.ApplicationArgs[at]
	body := all[2:]
	next := ExtractUint16(all, 0) * 2
	for n := range ExtractUint16(all, 0) {
		Assert(ExtractUint16(body, n*2) == next, "place of a share")
		one := body[next:]
		Assert(ExtractUint16(one, 0) == 11, "place of an escrow")
		Assert(ExtractUint16(one, 19) == 10, "place of its name")
		next += ExtractUint16(one, 21) + 23
	}
	Assert(next+2 == len(all), "length of the shares")
	return all
}

// create takes the applications, the fees and the rules for proposals each as
// one record of numbers, and stores them in the lists that the other contracts
// read.
func create(text bytes, akta bytes, policy bytes, impact uint64, apps bytes, fees bytes, rule bytes, shares bytes) {
	common.Check(text != "", "ERR:IVER")
	council.Version = text
	council.Limit = 5
	council.Assets = akta + Itob(0)
	council.Policy = policy
	council.Impact = impact
	council.Apps = apps[:88] + apps[176:184]
	council.Social = apps[120:152]
	council.Plugins = apps[96:120]
	council.Others = apps[152:176] + apps[184:200] + apps[88:96] + apps[200:208]
	council.WalletFees = fees[:16]
	council.SocialFees = fees[16:48]
	council.StakingFees = fees[48:72]
	council.SubscriptionFees = fees[72:96]
	council.NFTFees = fees[96:216]
	council.SwapFees = fees[216:232]
	council.RulesUpgrade = rule[:40]
	council.RulesAdd = rule[40:80]
	council.RulesUnlease = rule[80:120]
	council.RulesRemove = rule[120:160]
	council.RulesAllow = rule[160:200]
	council.RulesForbid = rule[200:240]
	council.RulesEscrow = rule[240:280]
	council.RulesLock = rule[280:320]
	council.RulesFields = rule[320:360]
	council.Splits = shares
	council.NextID = 1
}

// setup orders the smart wallet of the DAO.
func setup(nickname bytes, salt bytes) {
	_, there := OtherGlobalRaw(app.ID, "wallet")
	common.Check(!there, "ERR:WSUP")
	cost := council.SetupCost()
	factory := ExtractUint64(council.Apps, 88)
	itxn.Submit(
		itxn.Payment{Receiver: dao.Home(factory), Amount: cost, Fee: 0},
		itxn.ApplicationCall{ApplicationID: factory,
			ApplicationArgs: []bytes{Selector("newAccount(pay,address,address,string,address,byte[32],string,uint64,uint64[],(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)[])uint64"),
				AddressBytes(Zero()), AddressBytes(app.Address), nickname, AddressBytes(Zero()), salt, "\x00\x00", Itob(0),
				"\x00\x00", "\x00\x00"}, Fee: 0},
	)
	made := inner.Answer(InnerField(1, LastLog))
	Assert(len(made) == 8, "length of the result")
	council.Wallet = Btoi(made)
	arg.Return(made)
}

//tealgo:clear version-only
func Clear() {}
