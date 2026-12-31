// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

// Package akitasocial is the second release of AkitaSocial, mainnet application
// 3569557130. Build it with -D RELEASE=2. The package social has what the two releases
// share. The manual router keeps the order of checks of the original.
//
//tealgo:app global=8,56 extra=3
package akitasocial

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/escrowcontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/socialcontract"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,(string,uint64))void
//tealgo:wire call NoOp init()void
//tealgo:wire call NoOp post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp editPost(pay,axfer,byte[36],byte[32],uint64)void
//tealgo:wire call NoOp gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void
//tealgo:wire call NoOp gatedEditReply(pay,axfer,appl,byte[36],byte[32],uint64)void
//tealgo:wire call NoOp editReply(pay,axfer,byte[36],byte[32],uint64)void
//tealgo:wire call NoOp vote(pay,axfer,byte[],uint64,bool)void
//tealgo:wire call NoOp editVote(pay,axfer,byte[32],bool)void
//tealgo:wire call NoOp gatedReact(pay,axfer,appl,byte[],uint64,uint64)void
//tealgo:wire call NoOp react(pay,axfer,byte[],uint64,uint64)void
//tealgo:wire call NoOp deleteReaction(byte[32],uint64)void
//tealgo:wire call NoOp setPostModeration(byte[32],bool,uint64)void
//tealgo:wire call NoOp initMeta(pay,address,bool,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp createPayWall(pay,((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp updateFollowerMeta(address,uint64,uint64)void
//tealgo:wire call NoOp registerRefType(pay,string,byte[])uint64
//tealgo:wire call NoOp getSocialImpactInputs(address)(bool,uint64,uint64,uint64,bool)
//tealgo:wire call NoOp getMetaExists(address)bool
//tealgo:wire call NoOp getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)
//tealgo:wire call NoOp getPostExists(byte[32])bool
//tealgo:wire call NoOp getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])
//tealgo:wire call NoOp getVote(address,byte[32])(uint64,bool)
//tealgo:wire call NoOp getVotes((address,byte[32])[])(uint64,bool)[]
//tealgo:wire call NoOp getReactionExists(byte[32],uint64)bool
//tealgo:wire call NoOp mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)
//tealgo:wire call NoOp updateAkitaDAOEscrow((string,uint64))void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call UpdateApplication update(string)void
func Approve() bool {
	if txn.ApplicationID == 0 { // before any check, like the original
		social.PayWallID.Set(1)
		refTypeCounter.Set(4)
	}
	if base.IsUpdate() {
		base.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,uint64,(string,uint64))void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[escrow.Config](txn.ApplicationArgs[3]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void"):
		post(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[uint64](txn.ApplicationArgs[1]), nonceOf(2), cidOf(3), social.NewTerms(4), social.FlagsOf(7))
	case Selector("editPost(pay,axfer,byte[36],byte[32],uint64)void"):
		editPost(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), cidOf(1), social.Ref(2), social.FlagsOf(3))
	case Selector("gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"):
		gatedReply(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), Decode[uint64](txn.ApplicationArgs[1]), nonceOf(2), cidOf(3), Decode[bytes](txn.ApplicationArgs[4]), social.About(5), social.NewTerms(6), social.FlagsOf(9))
	case Selector("reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"):
		reply(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[uint64](txn.ApplicationArgs[1]), nonceOf(2), cidOf(3), Decode[bytes](txn.ApplicationArgs[4]), social.About(5), social.NewTerms(6), social.FlagsOf(9))
	case Selector("gatedEditReply(pay,axfer,appl,byte[36],byte[32],uint64)void"):
		gatedEditReply(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), cidOf(1), social.Ref(2), social.FlagsOf(3))
	case Selector("editReply(pay,axfer,byte[36],byte[32],uint64)void"):
		editReply(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), cidOf(1), social.Ref(2), social.FlagsOf(3))
	case Selector("vote(pay,axfer,byte[],uint64,bool)void"):
		social.Vote(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), base.Flag(txn.ApplicationArgs[3]))
	case Selector("gatedReact(pay,axfer,appl,byte[],uint64,uint64)void"):
		gatedReact(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("react(pay,axfer,byte[],uint64,uint64)void"):
		react(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer), Decode[bytes](txn.ApplicationArgs[1]), social.About(2), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("setPostModeration(byte[32],bool,uint64)void"):
		social.Moderate(social.Ref(1), base.Flag(txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))
	case Selector("registerRefType(pay,string,byte[])uint64"):
		base.Return(Itob(registerRefType(base.Before(1, tx.KindPayment), Decode[string](txn.ApplicationArgs[1]), Decode[bytes](txn.ApplicationArgs[2]))))
	case Selector("getSocialImpactInputs(address)(bool,uint64,uint64,uint64,bool)"):
		base.Return(Encode(social.ImpactInputs(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"):
		base.Return(social.GetPost(social.Ref(1)))
	case Selector("mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		base.Return(Encode(base.MBR(Decode[bytes](txn.ApplicationArgs[1]), Decode[string](txn.ApplicationArgs[2]), Decode[bytes](txn.ApplicationArgs[3]))))
	case Selector("updateAkitaDAOEscrow((string,uint64))void"):
		escrow.Update(Decode[escrow.Config](txn.ApplicationArgs[1]))
	case Selector("updateAkitaDAO(uint64)void"):
		base.Move(Decode[uint64](txn.ApplicationArgs[1]))
	default:
		return social.Call()
	}
	return true
}

func cidOf(i uint64) bytes   { return Encode(Decode[[36]byte](txn.ApplicationArgs[i])) }
func nonceOf(i uint64) bytes { return Encode(Decode[[24]byte](txn.ApplicationArgs[i])) }

// The last number that a kind of thing to write about has.
var refTypeCounter = Global[uint64]("ref_type_counter")

func create(version string, akitaDAO uint64, akitaDAOEscrow escrow.Config) {
	base.Version.Set(StringBytes(version))
	base.DAO.Set(akitaDAO)
	escrow.Escrow.Set(Encode(akitaDAOEscrow))
}

// registerRefType lets users write about another kind of things.
func registerRefType(payment uint64, name string, schema bytes) uint64 {
	base.ByDAO()
	base.Paid(payment, base.RefTypesBaseMBR+base.BoxCostPerByte*(len(name)+len(schema)))
	id := refTypeCounter.Must() + 1
	refTypeCounter.Set(id)
	_ = BoxDelete(social.RefTypes + Itob(id))
	BoxPut(social.RefTypes+Itob(id), Encode(RefType{Name: name, Schema: schema}))
	return id
}

type RefType struct {
	Name   string
	Schema bytes
}

func post(payment, tip, timestamp uint64, nonce, cid bytes, terms social.Terms, flags bytes) {
	key := social.NewKey(timestamp, nonce)
	social.Publish(payment, tip, key, social.Draft{CID: cid, Terms: terms, Kind: social.Post, Flags: flags})
}

func editPost(payment, tip uint64, cid, edited bytes, flags bytes) {
	edit := social.EditPost(edited, cid)
	social.Publish(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.PostEdit, Edited: edited, Flags: flags})
}

func gatedReply(payment, tip, gateTxn, timestamp uint64, nonce, cid, reference bytes, kind uint64, terms social.Terms, flags bytes) {
	key := social.NewKey(timestamp, nonce)
	parent := social.Parent(kind, reference)
	social.ThroughGate(gateTxn, parent)
	social.PublishReply(payment, tip, key, social.Draft{CID: cid, Terms: terms, Kind: social.Reply, Parent: parent, Flags: flags})
}

func reply(payment, tip, timestamp uint64, nonce, cid, reference bytes, kind uint64, terms social.Terms, flags bytes) {
	key := social.NewKey(timestamp, nonce)
	parent := social.Parent(kind, reference)
	social.WithoutGate(parent)
	social.PublishReply(payment, tip, key, social.Draft{CID: cid, Terms: terms, Kind: social.Reply, Parent: parent, Flags: flags})
}

func gatedEditReply(payment, tip, gateTxn uint64, cid, edited bytes, flags bytes) {
	edit, parent := social.EditReply(edited, cid)
	social.ThroughGate(gateTxn, parent)
	social.PublishReply(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.ReplyEdit, Parent: parent, Edited: edited, Flags: flags})
}

func editReply(payment, tip uint64, cid, edited bytes, flags bytes) {
	edit, parent := social.EditReply(edited, cid)
	social.WithoutGate(parent)
	social.PublishReply(payment, tip, edit.Key, social.Draft{CID: cid, Terms: edit.Terms, Kind: social.ReplyEdit, Parent: parent, Edited: edited, Flags: flags})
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

//tealgo:clear version-only
func Clear() {}
