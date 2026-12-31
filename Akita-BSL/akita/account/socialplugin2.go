// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/social/contract.algo.ts,
// github.com/akita-protocol/akita-sc at e7f174eeb0a4be2e200aca32eb7bd5cced62fadd.
// Changed on 2026-12-28: rewritten in TealGo.

// Package socialplugin2 is the AkitaSocialPlugin in its second deployed
// revision, which can also commit staked assets for the impact of an account.
// The body is in lib/social. The manual router keeps the order of checks of the
// original program.
//
//tealgo:app global=1,1 extra=1
package socialplugin2

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/social"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64)void
//tealgo:wire call NoOp post(uint64,bool,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp editPost(uint64,bool,byte[36],byte[32],uint64)void
//tealgo:wire call NoOp gatedReply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,byte[][],bool,uint64,uint64)void
//tealgo:wire call NoOp reply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp gatedEditReply(uint64,bool,byte[36],byte[32],byte[][],uint64)void
//tealgo:wire call NoOp editReply(uint64,bool,byte[36],byte[32],uint64)void
//tealgo:wire call NoOp vote(uint64,bool,byte[],uint64,bool)void
//tealgo:wire call NoOp editVote(uint64,bool,byte[32],bool)void
//tealgo:wire call NoOp gatedReact(uint64,bool,byte[],uint64,uint64,byte[][])void
//tealgo:wire call NoOp react(uint64,bool,byte[],uint64,uint64)void
//tealgo:wire call NoOp deleteReaction(uint64,bool,byte[32],uint64)void
//tealgo:wire call NoOp gatedFollow(uint64,bool,address,byte[][])void
//tealgo:wire call NoOp follow(uint64,bool,address)void
//tealgo:wire call NoOp unfollow(uint64,bool,address)void
//tealgo:wire call NoOp block(uint64,bool,address)void
//tealgo:wire call NoOp unblock(uint64,bool,address)void
//tealgo:wire call NoOp addModerator(uint64,bool,address)void
//tealgo:wire call NoOp removeModerator(uint64,bool,address)void
//tealgo:wire call NoOp ban(uint64,bool,address,uint64)void
//tealgo:wire call NoOp flagPost(uint64,bool,byte[32])void
//tealgo:wire call NoOp unflagPost(uint64,bool,byte[32])void
//tealgo:wire call NoOp unban(uint64,bool,address)void
//tealgo:wire call NoOp addAction(uint64,bool,uint64,byte[36])void
//tealgo:wire call NoOp removeAction(uint64,bool,uint64)void
//tealgo:wire call NoOp initMeta(uint64,bool,address,bool,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp updateMeta(uint64,bool,uint64,uint64,uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp updateSubscriptionStateModifier(uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp commitStakingImpact(uint64,bool,uint64,bool)void
//tealgo:wire call NoOp registerRefType(uint64,bool,string,byte[])uint64
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call NoOp mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(string,uint64)void"), "unknown method")
		social.Create(arg.Text(1), arg.Number(2))
		return true
	}
	if txn.ApplicationArgs[0] == Selector("commitStakingImpact(uint64,bool,uint64,bool)void") {
		social.CommitStakingImpact()
	} else {
		social.Common(txn.ApplicationArgs[0])
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }
