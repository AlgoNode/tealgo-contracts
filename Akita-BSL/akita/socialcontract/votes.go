// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

//tealgo:package
package social

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"

// Names of boxes. A vote and a reaction are kept under the halves of two names.
const (
	votes        bytes = "v" // a sum for each post or user
	voteList     bytes = "o" // who has voted
	reactions    bytes = "r" // a count for each post and NFT
	reactionList bytes = "e" // who has reacted, with nothing in it
)

// Votes is a sum of votes with its sign.
type Votes struct {
	Count      uint64
	IsNegative bool
}

// vote adds a vote of the sender with a weight, and remembers it.
func vote(post bytes, isUp bool, weight uint64) {
	updateVotes(post, isUp, weight)
	BoxPut(voteList+pair(txn.Sender, post), Itob(weight)+flag(isUp))
}

func updateVotes(post bytes, isUp bool, weight uint64) {
	sum := Votes{Count: weight, IsNegative: !isUp}
	if base.Exists(votes + post) {
		old := Decode[Votes](contents(votes + post))
		against := isUp == old.IsNegative
		switch {
		case old.Count == 0:
		case !against:
			sum.Count = old.Count + weight
		case weight == old.Count:
			sum = Votes{Count: 0, IsNegative: false}
		case weight > old.Count:
			sum.Count = weight - old.Count
		default:
			sum = Votes{Count: old.Count - weight, IsNegative: old.IsNegative}
		}
	}
	BoxPut(votes+post, Encode(sum))
}

// mayAnswer returns the creator of a post, if the sender may vote for it or react
// to it.
func mayAnswer(post bytes) address {
	income.Check(!IsBanned(txn.Sender), "BAND")
	income.Check(base.Exists(posts+post), "NPST")
	creator := creatorOf(posts + post)
	income.Check(!isBlocked(creator, txn.Sender), "BLKD")
	return creator
}

// Vote votes for a post, or for an asset, an address or an application.
func Vote(payment, tip uint64, reference bytes, kind uint64, isUp bool) {
	post, creator := Subject(kind, reference)
	if kind == aboutPost {
		income.Check(base.Exists(posts+post), "NPST")
	}
	deposit := createEmpty(posts+post, creator)
	Tipped(tip, true)
	createVote(payment, votelistMBR+deposit, post, isUp)
}

// editVote takes a vote back, or turns it around for another tip.
func editVote(payment, tip uint64, post bytes, flip bool) {
	name := voteList + pair(txn.Sender, post)
	income.Check(base.Exists(name), "NVOT")
	old := contents(name)
	wasUp := old[8] >= 0x80
	updateVotes(post, !wasUp, ExtractUint64(old, 0))
	_ = BoxDelete(name)
	if !flip {
		base.Refund(votelistMBR)
		return
	}
	Tipped(tip, true)
	createVote(payment, 0, post, !wasUp)
}

// createVote pays a part of the tip to the creator for a vote up. All of it goes
// to the escrow for a vote down.
func createVote(payment, deposit uint64, post bytes, isUp bool) {
	creator := mayAnswer(post)
	income.Check(!base.Exists(voteList+pair(txn.Sender, post)), "AVOT")
	income.Check(txn.Sender != creator, "SVOT")
	income.Check(metas.Part(txn.Sender).Automated < 0x80, "AUTO")
	updateStreak(txn.Sender)
	limits := readLimits()
	if isUp {
		paid(payment, deposit+tipCreator(creator, taxPercentage(userImpact(creator), limits)))
	} else {
		paid(payment, deposit)
		sendAkta(income.Escrow(), reactFee())
	}
	vote(post, isUp, userImpact(txn.Sender))
}

// React answers a post with an NFT of the sender.
func React(payment, tip uint64, post bytes, nft uint64) {
	Tipped(tip, true)
	creator := mayAnswer(post)
	balance, _ := Holding(txn.Sender, nft, AssetBalance)
	income.Check(balance > 0, "NONT")
	mine := reactionList + pair(txn.Sender, post) + Itob(nft)
	income.Check(!base.Exists(mine), "ARCT")
	updateStreak(txn.Sender)
	limits := readLimits()
	tax := taxPercentage(userImpact(creator), limits)
	name := reactions + post + Itob(nft)
	count, deposit := 0, reactionlistMBR
	isNew := !base.Exists(name)
	if isNew {
		deposit += reactionsMBR
	}
	if release == 1 {
		deposit += tipWith(creator, tax) // the percentage itself
	} else {
		deposit += tipCreator(creator, tax)
	}
	paid(payment, deposit)
	if !isNew {
		count = Btoi(contents(name))
	}
	BoxPut(name, Itob(count+1))
	_ = BoxCreate(mine, 0)
}

func deleteReaction(post bytes, nft uint64) {
	_ = mayAnswer(post)
	mine := reactionList + pair(txn.Sender, post) + Itob(nft)
	income.Check(base.Exists(mine), "ARCT")
	name := reactions + post + Itob(nft)
	BoxPut(name, Itob(Btoi(contents(name))-1))
	_ = BoxDelete(mine)
	base.Refund(reactionlistMBR)
}

func getVote(who address, post bytes) bytes {
	name := voteList + pair(who, post)
	income.Check(base.Exists(name), "NVOT")
	return contents(name)
}

// getVotes returns the votes of several users. list has the encoding of
// (address,byte[32])[].
func getVotes(list bytes) bytes {
	count := ExtractUint16(list, 0)
	Assert(len(list) == 2+64*count, "length")
	all := base.Short(count)
	for i := range count {
		name := voteList + list[2+64*i:18+64*i] + list[34+64*i:50+64*i]
		if base.Exists(name) {
			all += contents(name)
		} else {
			all += Itob(0) + "\x00"
		}
	}
	return all
}
