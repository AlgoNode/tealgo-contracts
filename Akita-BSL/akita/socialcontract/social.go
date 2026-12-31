// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/contract.algo.ts, constants.ts and types.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

// Package social is what the two releases of AkitaSocial have in common: posts,
// replies, votes and reactions, each paid for with AKTA. The template RELEASE is
// 1 or 2. The second release logs a code for each failure, stores two sets of
// flags with a post, and lets the DAO add kinds of things to write about.
//
//tealgo:package
package social

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"
import "tealgo/tx"

const release = income.Release

func contents(name bytes) bytes {
	value, found := BoxGet(name)
	Assert(found, "no box")
	return value
}

// flag is a bool as one byte.
func flag(on bool) bytes { return Encode(on) }

// pair names a user and a post by the first halves of their names.
func pair(user address, ref bytes) bytes { return AddressBytes(user)[:16] + ref[:16] }

// The contracts that belong to this one, in the list of the DAO.
func graph() uint64      { return base.Listed("sal", 1) }
func impact() uint64     { return base.Listed("sal", 2) }
func moderation() uint64 { return base.Listed("sal", 3) }

func akta() uint64 { return base.Listed("akita_assets", 0) }

func fee(i uint64) uint64 { return base.Listed("social_fees", i) }

func postFee() uint64  { return fee(0) }
func reactFee() uint64 { return fee(1) }

func IsBanned(who address) bool {
	return base.Flag(base.Ask(moderation(), Selector("isBanned(address)bool"), Encode(who)))
}

func isBlocked(user, blocked address) bool {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: graph(),
		ApplicationArgs: []bytes{Selector("isBlocked(address,address)bool"), Encode(user), Encode(blocked)}, Fee: 0})
	return base.Flag(base.Answer(InnerField(0, LastLog)))
}

func sendAkta(to address, amount uint64) {
	itxn.Submit(itxn.AssetTransfer{Asset: akta(), Receiver: to, Amount: amount, Fee: 0})
}

// Init lets the contract hold AKTA.
func Init() {
	income.Check(!base.Joined(app.Address, akta()), "AOPT")
	sendAkta(app.Address, 0)
	if release == 1 && !base.Joined(income.Escrow(), akta()) {
		income.OptEscrowIn("\x00\x0arev_social", akta(), 0)
	}
}

// Call runs the methods that both releases have.
func Call() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("init()void"):
		Init()
	case Selector("editVote(pay,axfer,byte[32],bool)void"):
		editVote(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Ref(1), base.Flag(txn.ApplicationArgs[2]))
	case Selector("deleteReaction(byte[32],uint64)void"):
		deleteReaction(Ref(1), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("initMeta(pay,address,bool,uint64,uint64,uint64)uint64"):
		base.Return(Itob(initMeta(base.Before(1, tx.KindPayment), Decode[address](txn.ApplicationArgs[1]), base.Flag(txn.ApplicationArgs[2]), facts(3))))
	case Selector("createPayWall(pay,((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"):
		base.Return(Itob(createPayWall(base.Before(1, tx.KindPayment), txn.ApplicationArgs[1])))
	case Selector("updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void"):
		ok := updateMeta(Decode[uint64](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), facts(3), Decode[uint64](txn.ApplicationArgs[6]))
		if release == 1 {
			return ok
		}
		Assert(ok, "uint64 width")
	case Selector("updateFollowerMeta(address,uint64,uint64)void"):
		updateFollowerMeta(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("getMetaExists(address)bool"):
		base.Return(flag(metas.Exists(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"):
		base.Return(Encode(metas[Decode[address](txn.ApplicationArgs[1])]))
	case Selector("getPostExists(byte[32])bool"):
		base.Return(flag(base.Exists(posts + Ref(1))))
	case Selector("getVote(address,byte[32])(uint64,bool)"):
		base.Return(getVote(Decode[address](txn.ApplicationArgs[1]), Ref(2)))
	case Selector("getVotes((address,byte[32])[])(uint64,bool)[]"):
		base.Return(getVotes(txn.ApplicationArgs[1]))
	case Selector("getReactionExists(byte[32],uint64)bool"):
		base.Return(flag(base.Exists(reactions + Ref(1) + Itob(Decode[uint64](txn.ApplicationArgs[2])))))
	case Selector("payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"):
		base.Return(Itob(payWallMBR(txn.ApplicationArgs[1])))
	case Selector("checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)"):
		base.Return(Encode(income.TipRequirements(Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))))
	case Selector("opUp()void"):
	default:
		Trap()
	}
	return true
}

// Ref reads an argument of 32 bytes.
func Ref(i uint64) bytes { return Encode(Decode[[32]byte](txn.ApplicationArgs[i])) }

// Facts name what the impact contract looks at: a subscription, an NFD and an
// NFT of Akita.
type Facts struct {
	Subscription uint64
	NFD          uint64
	NFT          uint64
}

func facts(i uint64) Facts {
	return Facts{
		Subscription: Decode[uint64](txn.ApplicationArgs[i]),
		NFD:          Decode[uint64](txn.ApplicationArgs[i+1]),
		NFT:          Decode[uint64](txn.ApplicationArgs[i+2]),
	}
}
