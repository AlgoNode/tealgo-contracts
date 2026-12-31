// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-28: rewritten in TealGo.

// Package akitasocial is the first release of AkitaSocial, mainnet application
// 3368393551. Build it with -D RELEASE=1. The package social has what the two releases
// share. The manual router keeps the order of checks of the original.
//
//tealgo:app global=3,1 extra=3
package akitasocial

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/earlycontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/socialcontract"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,uint64)void
//tealgo:wire call NoOp init()void
//tealgo:wire call NoOp post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64)void
//tealgo:wire call NoOp editPost(pay,axfer,byte[36],byte[32])void
//tealgo:wire call NoOp gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint8,uint64,bool,uint64)void
//tealgo:wire call NoOp reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint8,uint64,bool,uint64)void
//tealgo:wire call NoOp gatedEditReply(pay,axfer,appl,byte[36],byte[32])void
//tealgo:wire call NoOp editReply(pay,axfer,byte[36],byte[32])void
//tealgo:wire call NoOp vote(pay,axfer,byte[],uint8,bool)void
//tealgo:wire call NoOp editVote(pay,axfer,byte[32],bool)void
//tealgo:wire call NoOp gatedReact(pay,axfer,appl,byte[],uint8,uint64)void
//tealgo:wire call NoOp react(pay,axfer,byte[],uint8,uint64)void
//tealgo:wire call NoOp deleteReaction(byte[32],uint64)void
//tealgo:wire call NoOp setPostFlag(byte[32],bool)void
//tealgo:wire call NoOp initMeta(pay,address,bool,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp createPayWall(pay,((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp updateFollowerMeta(address,uint64,uint64)void
//tealgo:wire call NoOp isBanned(address)bool
//tealgo:wire call NoOp getUserSocialImpact(address)uint64
//tealgo:wire call NoOp getMetaExists(address)bool
//tealgo:wire call NoOp getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)
//tealgo:wire call NoOp getPostExists(byte[32])bool
//tealgo:wire call NoOp getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,byte[])
//tealgo:wire call NoOp getVote(address,byte[32])(uint64,bool)
//tealgo:wire call NoOp getVotes((address,byte[32])[])(uint64,bool)[]
//tealgo:wire call NoOp getReactionExists(byte[32],uint64)bool
//tealgo:wire call NoOp mbr(byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)
//tealgo:wire call NoOp updateAkitaDAOEscrow(uint64)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call UpdateApplication update(string)void
func Approve() bool {
	if txn.ApplicationID == 0 { // before any check, like the original
		social.PayWallID.Set(1)
	}
	if base.IsUpdate() {
		early.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,uint64,uint64)void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64)void"):
		post(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[uint64](txn.ApplicationArgs[1]), nonceOf(2), cidOf(3), social.NewTerms(4))
	case Selector("editPost(pay,axfer,byte[36],byte[32])void"):
		editPost(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), cidOf(1), social.Ref(2))
	case Selector("gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint8,uint64,bool,uint64)void"):
		gatedReply(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), answer())
	case Selector("reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint8,uint64,bool,uint64)void"):
		reply(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), answer())
	case Selector("gatedEditReply(pay,axfer,appl,byte[36],byte[32])void"):
		gatedEditReply(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), cidOf(1), social.Ref(2))
	case Selector("editReply(pay,axfer,byte[36],byte[32])void"):
		editReply(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), cidOf(1), social.Ref(2))
	case Selector("vote(pay,axfer,byte[],uint8,bool)void"):
		social.Vote(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), base.Flag(txn.ApplicationArgs[3]))
	case Selector("gatedReact(pay,axfer,appl,byte[],uint8,uint64)void"):
		gatedReact(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("react(pay,axfer,byte[],uint8,uint64)void"):
		react(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("setPostFlag(byte[32],bool)void"):
		social.Moderate(social.Ref(1), base.Flag(txn.ApplicationArgs[2]), 0)
	case Selector("isBanned(address)bool"):
		base.Return(Encode(social.IsBanned(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getUserSocialImpact(address)uint64"):
		base.Return(Itob(social.SocialImpact(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,byte[])"):
		base.Return(social.GetPost(social.Ref(1)))
	case Selector("mbr(byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		base.Return(deposits(Decode[bytes](txn.ApplicationArgs[1])))
	case Selector("updateAkitaDAOEscrow(uint64)void"):
		early.MoveEscrow(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("updateAkitaDAO(uint64)void"):
		early.Move(Decode[uint64](txn.ApplicationArgs[1]))
	default:
		return social.Call()
	}
	return true
}

func cidOf(i uint64) bytes   { return Encode(Decode[[36]byte](txn.ApplicationArgs[i])) }
func nonceOf(i uint64) bytes { return Encode(Decode[[24]byte](txn.ApplicationArgs[i])) }

// Answer has the arguments of the two methods for a new reply.
type Answer struct {
	Time      uint64
	Nonce     bytes
	CID       bytes
	Reference bytes
	Kind      uint64
	Terms     social.Terms
}

func answer() Answer {
	return Answer{
		Time:      Decode[uint64](txn.ApplicationArgs[1]),
		Nonce:     nonceOf(2),
		CID:       cidOf(3),
		Reference: Decode[bytes](txn.ApplicationArgs[4]),
		Kind:      social.About(5),
		Terms:     social.NewTerms(6),
	}
}

func create(version string, akitaDAO, akitaDAOEscrow uint64) {
	base.Version.Set(StringBytes(version))
	base.DAO.Set(akitaDAO)
	early.Escrow.Set(akitaDAOEscrow)
}

func post(payment, tip, timestamp uint64, nonce, cid bytes, terms social.Terms) {
	key := social.NewKey(timestamp, nonce)
	social.Publish(payment, tip, key, social.Draft{CID: cid, Terms: terms, Kind: social.Post})
}

func editPost(payment, tip uint64, cid, edited bytes) {
	edit := social.EditPost(edited, cid)
	social.Publish(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.PostEdit, Edited: edited})
}

func gatedReply(payment, tip, gateTxn uint64, a Answer) {
	parent, _ := social.Subject(a.Kind, a.Reference)
	social.InTime(a.Time)
	social.Exists(parent)
	social.ThroughGate(gateTxn, parent)
	social.PublishReply(payment, tip, social.KeyOf(a.Time, a.Nonce), social.Draft{CID: a.CID, Terms: a.Terms, Kind: social.Reply, Parent: parent})
}

func reply(payment, tip uint64, a Answer) {
	parent, _ := social.Subject(a.Kind, a.Reference)
	social.InTime(a.Time)
	social.Exists(parent)
	social.WithoutGate(parent)
	social.PublishReply(payment, tip, social.KeyOf(a.Time, a.Nonce), social.Draft{CID: a.CID, Terms: a.Terms, Kind: social.Reply, Parent: parent})
}

// gatedEditReply also looks up the wallet of the sender, like the original, which
// makes no use of it.
func gatedEditReply(payment, tip, gateTxn uint64, cid, edited bytes) {
	_ = base.WalletOf(txn.Sender)
	edit, parent := social.EditReply(edited, cid)
	social.ThroughGate(gateTxn, parent)
	social.PublishReply(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.ReplyEdit, Parent: parent, Edited: edited})
}

func editReply(payment, tip uint64, cid, edited bytes) {
	edit, parent := social.EditReply(edited, cid)
	social.WithoutGate(parent)
	social.PublishReply(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.ReplyEdit, Parent: parent, Edited: edited})
}

func gatedReact(payment, tip, gateTxn uint64, reference bytes, kind, nft uint64) {
	parent := social.Parent(kind, reference)
	social.ThroughGate(gateTxn, parent)
	social.React(payment, tip, parent, nft)
}

func react(payment, tip uint64, reference bytes, kind, nft uint64) {
	parent := social.Parent(kind, reference)
	social.WithoutGate(parent)
	social.React(payment, tip, parent, nft)
}

// deposits returns what the boxes of the social contracts cost. A post had no
// flags yet.
func deposits(cid bytes) bytes {
	var name string
	all := base.MBR(cid, name, "")
	all.Posts -= 6_400
	return Encode(all)[:88]
}

//tealgo:clear version-only
func Clear() {}
