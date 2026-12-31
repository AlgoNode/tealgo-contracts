// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except for
// a commercial service for subscriptions or recurring payments that competes
// with theirs.
// Source: projects/akita-sc/smart_contracts/social/graph.algo.ts,
// github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package graph is AkitaSocialGraph, mainnet application 3569557033. It knows
// who follows and who blocks whom. The manual router keeps the order of checks
// of the original.
//
//tealgo:app global=1,1
package graph

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "tealgo/tx"

// Pair has the first halves of two addresses.
type Pair struct {
	User  [16]byte
	Other [16]byte
}

// Who follows a user, with the number that the follower got. Boxes of blocks
// hold nothing.
var follows = BoxMap[Pair, uint64]("f")

const blocks bytes = "b"

// Meta is what the social contract knows of a user. Its two bools are bytes
// here, because only their first bit counts.
type Meta struct {
	Initialized      byte
	Wallet           uint64
	Streak           uint64
	StartDate        uint64
	LastActive       uint64
	FollowerIndex    uint64
	FollowerCount    uint64
	Automated        byte
	FollowGateID     uint64
	AddressGateID    uint64
	DefaultPayWallID uint64
}

const metaOf = "getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"

type Social interface {
	UpdateFollowerMeta(user address, newFollowerIndex uint64, newFollowerCount uint64)
}

//tealgo:router
//tealgo:wire create NoOp create(uint64,string)void
//tealgo:wire call NoOp block(pay,address)void
//tealgo:wire call NoOp unblock(address)void
//tealgo:wire call NoOp gatedFollow(pay,appl,address)void
//tealgo:wire call NoOp follow(pay,address)void
//tealgo:wire call NoOp unfollow(address)void
//tealgo:wire call NoOp isBlocked(address,address)bool
//tealgo:wire call NoOp isFollowing(address,address)bool
//tealgo:wire call NoOp getFollowIndex(address,address)uint64
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call NoOp mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64
//tealgo:wire call NoOp checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)
func Approve() bool {
	if base.IsUpdate() {
		base.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(uint64,string)void")) {
		create(Decode[uint64](txn.ApplicationArgs[1]), Decode[string](txn.ApplicationArgs[2]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("block(pay,address)void"):
		block(base.Before(1, tx.KindPayment), Decode[address](txn.ApplicationArgs[1]))
	case Selector("unblock(address)void"):
		unblock(Decode[address](txn.ApplicationArgs[1]))
	case Selector("gatedFollow(pay,appl,address)void"):
		gatedFollow(base.Before(2, tx.KindPayment), base.Before(1, tx.KindApplicationCall), Decode[address](txn.ApplicationArgs[1]))
	case Selector("follow(pay,address)void"):
		follow(base.Before(1, tx.KindPayment), Decode[address](txn.ApplicationArgs[1]))
	case Selector("unfollow(address)void"):
		unfollow(Decode[address](txn.ApplicationArgs[1]))
	case Selector("isBlocked(address,address)bool"):
		base.Return(Encode(isBlocked(Decode[address](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))))
	case Selector("isFollowing(address,address)bool"):
		base.Return(Encode(isFollowing(Decode[address](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))))
	case Selector("getFollowIndex(address,address)uint64"):
		base.Return(Encode(getFollowIndex(Decode[address](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]))))
	case Selector("updateAkitaDAO(uint64)void"):
		updateAkitaDAO(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("opUp()void"):
	case Selector("mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		base.Return(Encode(base.MBR(Decode[bytes](txn.ApplicationArgs[1]), Decode[string](txn.ApplicationArgs[2]), Decode[bytes](txn.ApplicationArgs[3]))))
	case Selector("payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"):
		base.Return(Encode(base.PayWallMBR(Decode[base.PayWall](txn.ApplicationArgs[1]))))
	case Selector("checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)"):
		base.Return(Encode(base.TipRequirements(Decode[uint64](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]),
			Selector("arc58_canCall(uint64,uint64,address,string,byte[4])bool"), Itob(1))))
	default:
		Trap()
	}
	return true
}

func create(akitaDao uint64, version string) {
	base.DAO.Set(akitaDao)
	base.Version.Set(StringBytes(version))
}

func block(mbrPayment uint64, address_ address) {
	notBanned()
	base.Check(txn.Sender != address_, "SBLK")
	base.Paid(mbrPayment, base.BlocksMBR)
	_ = BoxCreate(blk(txn.Sender, address_), 0)
}

func unblock(address_ address) {
	notBanned()
	key := blk(txn.Sender, address_)
	base.Check(base.Exists(key), "UNBK")
	_ = BoxDelete(key)
	base.Refund(base.BlocksMBR)
}

func gatedFollow(mbrPayment uint64, gateTxn uint64, address_ address) {
	gate := getMeta(address_).FollowGateID
	base.Check(Group(gateTxn).ApplicationID == base.Listed("aal", 5) &&
		Group(gateTxn).OnCompletion == tx.ActionNoOp &&
		Group(gateTxn).NumAppArgs == 4 &&
		Group(gateTxn).ApplicationArgs[0] == Selector("mustCheck(address,uint64,byte[][])void") &&
		Group(gateTxn).ApplicationArgs[1] == AddressBytes(txn.Sender) &&
		Group(gateTxn).ApplicationArgs[2] == Itob(gate), "FGTE")
	base.Paid(mbrPayment, base.FollowsMBR)
	createFollow(txn.Sender, address_)
}

func follow(mbrPayment uint64, address_ address) {
	base.Check(getMeta(address_).FollowGateID == 0, "HGTE")
	base.Paid(mbrPayment, base.FollowsMBR)
	createFollow(txn.Sender, address_)
}

func unfollow(address_ address) {
	notBanned()
	key := flw(address_, txn.Sender)
	base.Check(follows.Exists(key), "NFLW")
	meta := getMeta(address_)
	updateFollowerMeta(address_, meta.FollowerIndex, meta.FollowerCount-1)
	delete(follows, key)
	base.Refund(base.FollowsMBR)
}

func isBlocked(user address, blocked address) bool { return base.Exists(blk(user, blocked)) }

func isFollowing(follower address, user address) bool { return follows.Exists(flw(user, follower)) }

func getFollowIndex(follower address, user address) uint64 { return follows[flw(user, follower)] }

func updateAkitaDAO(akitaDAO uint64) { base.Move(akitaDAO) }

func isBanned(who address) bool {
	return base.Flag(base.Ask(base.Listed("sal", 3), Selector("isBanned(address)bool"), Encode(who)))
}

func notBanned() { base.Check(!isBanned(txn.Sender), "BAND") }

func half(who address) bytes { return AddressBytes(who)[:16] }

func blk(user, blocked address) bytes { return blocks + half(user) + half(blocked) }

func flw(user, follower address) Pair { return Decode[Pair](half(user) + half(follower)) }

func getMeta(who address) Meta {
	return Decode[Meta](base.Ask(base.Listed("sal", 0), Selector(metaOf), Encode(who)))
}

func updateFollowerMeta(who address, index, count uint64) {
	Social{ApplicationID: base.Listed("sal", 0), Fee: 0}.UpdateFollowerMeta(who, index, count)
}

func createFollow(sender, who address) {
	base.Check(!isBanned(sender), "BAND")
	base.Check(!base.Exists(blk(who, sender)), "BLKD")
	base.Check(sender != who, "SFLW")
	// Automated accounts cannot follow.
	base.Check(getMeta(sender).Automated < 0x80, "AUTO")
	key := flw(who, sender)
	base.Check(!follows.Exists(key), "AFLW")
	meta := getMeta(who)
	follows[key] = meta.FollowerIndex + 1
	updateFollowerMeta(who, meta.FollowerIndex+1, meta.FollowerCount+1)
}

//tealgo:clear version-only
func Clear() {}
