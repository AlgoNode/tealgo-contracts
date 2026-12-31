// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except for
// a commercial service for subscriptions or recurring payments that competes
// with theirs.
// Source: projects/akita-sc/smart_contracts/social/moderation.algo.ts,
// github.com/akita-protocol/akita-sc at
// 7fbaa0b85e3475020b673734dadb73bd542ff14a.
// Changed on 2026-12-27: rewritten in TealGo.

// Package moderation is AkitaSocialModeration, mainnet application 3569557176.
// The DAO names moderators and the actions that posts can have. Moderators ban
// accounts and flag posts. The manual router keeps the order of checks of the
// original.
//
//tealgo:app global=1,1
package moderation

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"

var moderators = BoxMap[address, uint64]("d")
var banned = BoxMap[address, uint64]("n") // until when
var actions = BoxMap[uint64, [36]byte]("a")

// Post is what the social contract knows of a post. The two flags are bools
// there. Only their first bit counts.
type Post struct {
	Creator        address
	Timestamp      uint64
	GateID         uint64
	UsePayWall     byte
	PayWallID      uint64
	AgainstPolicy  byte
	PostType       uint8
	CreatorFlags   uint64
	ModeratorFlags uint64
	Ref            bytes
}

type Social interface {
	SetPostModeration(ref [32]byte, flagged bool, flags uint64)
}

//tealgo:router
//tealgo:wire create NoOp create(string,uint64)void
//tealgo:wire call NoOp addModerator(address)void
//tealgo:wire call NoOp removeModerator(address)void
//tealgo:wire call NoOp ban(address,uint64)void
//tealgo:wire call NoOp unban(address)void
//tealgo:wire call NoOp flagPost(byte[32])void
//tealgo:wire call NoOp unflagPost(byte[32])void
//tealgo:wire call NoOp setModeratorContentFlags(byte[32],uint64)void
//tealgo:wire call NoOp addAction(uint64,byte[36])void
//tealgo:wire call NoOp removeAction(uint64)void
//tealgo:wire call NoOp isBanned(address)bool
//tealgo:wire call NoOp isModerator(address)bool
//tealgo:wire call NoOp moderatorMeta(address)(bool,uint64)
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	if base.IsUpdate() {
		base.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,uint64)void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("addModerator(address)void"):
		addModerator(Decode[address](txn.ApplicationArgs[1]))
	case Selector("removeModerator(address)void"):
		removeModerator(Decode[address](txn.ApplicationArgs[1]))
	case Selector("ban(address,uint64)void"):
		ban(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("unban(address)void"):
		unban(Decode[address](txn.ApplicationArgs[1]))
	case Selector("flagPost(byte[32])void"):
		flagPost(Decode[[32]byte](txn.ApplicationArgs[1]))
	case Selector("unflagPost(byte[32])void"):
		unflagPost(Decode[[32]byte](txn.ApplicationArgs[1]))
	case Selector("setModeratorContentFlags(byte[32],uint64)void"):
		setModeratorContentFlags(Decode[[32]byte](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("addAction(uint64,byte[36])void"):
		addAction(Decode[uint64](txn.ApplicationArgs[1]), Decode[[36]byte](txn.ApplicationArgs[2]))
	case Selector("removeAction(uint64)void"):
		removeAction(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("isBanned(address)bool"):
		base.Return(Encode(isBanned(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("isModerator(address)bool"):
		base.Return(Encode(isModerator(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("moderatorMeta(address)(bool,uint64)"):
		base.Return(Encode(moderatorMeta(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("updateAkitaDAO(uint64)void"):
		updateAkitaDAO(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("opUp()void"):
	default:
		Trap()
	}
	return true
}

func create(version string, akitaDAO uint64) {
	base.Version.Set(StringBytes(version))
	base.DAO.Set(akitaDAO)
}

func addModerator(address_ address) {
	base.ByDAO()
	base.Check(!moderators.Exists(address_), "EMOD")
	moderators[address_] = 0
}

func removeModerator(address_ address) {
	base.ByDAO()
	base.Check(moderators.Exists(address_), "NMOD")
	delete(moderators, address_)
}

func ban(address_ address, expiration uint64) {
	byModerator()
	base.Check(!banned.Exists(address_), "EBAN")
	banned[address_] = expiration
}

func unban(address_ address) {
	byModerator()
	base.Check(banned.Exists(address_), "NBAN")
	delete(banned, address_)
}

func flagPost(ref [32]byte) {
	byModerator()
	applyModeration(ref, true, true, 0, false)
}

func unflagPost(ref [32]byte) {
	byModerator()
	applyModeration(ref, true, false, 0, false)
}

func setModeratorContentFlags(ref [32]byte, flags uint64) {
	byModerator()
	applyModeration(ref, false, false, flags, true)
}

func addAction(actionAppID uint64, content [36]byte) {
	base.ByDAO()
	base.Check(!actions.Exists(actionAppID), "EACT")
	actions[actionAppID] = content
}

func removeAction(actionAppID uint64) {
	base.ByDAO()
	base.Check(actions.Exists(actionAppID), "EACT")
	delete(actions, actionAppID)
}

func isBanned(account_ address) bool {
	until, found := banned[account_]
	return found && until > global.LatestTimestamp
}

func isModerator(account_ address) bool { return moderators.Exists(account_) }

// Moderator is what moderatorMeta tells. Nothing ever sets the time.
type Moderator struct {
	Exists     bool
	LastActive uint64
}

func moderatorMeta(user address) Moderator {
	lastActive, exists := moderators[user]
	return Moderator{Exists: exists, LastActive: lastActive}
}

func updateAkitaDAO(akitaDAO uint64) { base.Move(akitaDAO) }

func byModerator() { base.Check(moderators.Exists(txn.Sender), "NMOD") }

// applyModeration changes one of the two marks of a post and keeps the other.
func applyModeration(ref [32]byte, updateFlagged, flagged bool, flags uint64, updateFlags bool) {
	social := base.Listed("sal", 0)
	post := Decode[Post](base.Ask(social, Selector("getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"), Encode(ref)))
	if !updateFlagged {
		flagged = post.AgainstPolicy >= 0x80
	}
	if !updateFlags {
		flags = post.ModeratorFlags
	}
	Social{ApplicationID: social, Fee: 0}.SetPostModeration(ref, flagged, flags)
}

//tealgo:clear
func Clear() bool { return true }
