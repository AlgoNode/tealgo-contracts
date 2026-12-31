// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except for
// a commercial service for subscriptions or recurring payments that competes
// with theirs.
// Source: projects/akita-sc/smart_contracts/social/impact.algo.ts,
// github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package impact is AkitaSocialImpact, mainnet application 3569556973. It gives
// every user a score that weighs votes and reactions. The score adds up what the
// user stakes, subscribes to, does, and holds. The manual router keeps the order
// of checks of the original.
//
//tealgo:app global=1,1 extra=1
package impact

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "tealgo/ledger"
import "tealgo/tx"

// Meta is what a user has registered. The score of the NFD is stored with the
// time of its last change.
type Meta struct {
	SubscriptionIndex uint64
	NFD               uint64
	NFDTimeChanged    uint64
	NFDImpact         uint64
	AkitaNFT          uint64
}

var metas = BoxMap[address, Meta]("m")

// What divides the score of each offer of Akita.
var modifiers = BoxMap[uint64, uint64]("s")

const modifierMBR = 9_300

const (
	thirtyDays = 30 * ledger.Day
	twoYears   = 2 * ledger.Year

	tenThousandAkta        = 10_000_000_000
	twoHundredThousandAkta = 200_000_000_000
	oneMillionAkta         = 1_000_000_000_000
)

const nftCreator = Address("AKCTRDK4OWNWHTPH4XPKLNWNLZ333VE35SKQ4FGQK3ZJA4FIHCLTRG3PFI")

// Inputs is what the social contract knows of a user. The bools are bytes here
// and in Subscription, because only their first bit counts.
type Inputs struct {
	HasMeta    byte
	Streak     uint64
	StartDate  uint64
	VoteCount  uint64
	IsNegative byte
}

type Subscription struct {
	Exists      byte
	Recipient   address
	ServiceID   uint64
	StartDate   uint64
	Amount      uint64
	Interval    uint64
	Asset       uint64
	GateID      uint64
	LastPayment uint64
	Streak      uint64
	Escrowed    uint64
}

const subscriptionOf = "getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
const inputsOf = "getSocialImpactInputs(address)(bool,uint64,uint64,uint64,bool)"

type Staking interface {
	AppStakeCost(who address, akta uint64) uint64
	GetAppWeightedStake(id uint64, who address, akta uint64, includeHeld bool) (uint64, uint64)
}

type NFD interface {
	ReadField(name bytes) bytes
}

//tealgo:router
//tealgo:wire create NoOp create(uint64,string)void
//tealgo:wire call NoOp cacheMeta(address,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp updateSubscriptionStateModifier(pay,uint64,uint64)void
//tealgo:wire call NoOp commitStakingImpact(pay,uint64,bool)void
//tealgo:wire call NoOp checkpointStakingImpact(address)(bool,uint64)
//tealgo:wire call NoOp stakingImpactCost(address)uint64
//tealgo:wire call NoOp getUserImpactWithoutSocial(address)uint64
//tealgo:wire call NoOp getUserImpact(address)uint64
//tealgo:wire call NoOp getUserImpactWithInputs(address,(bool,uint64,uint64,uint64,bool))uint64
//tealgo:wire call NoOp calculateSocialImpactScore((bool,uint64,uint64,uint64,bool))uint64
//tealgo:wire call NoOp getMeta(address)(uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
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
	case Selector("cacheMeta(address,uint64,uint64,uint64)uint64"):
		base.Return(Itob(cacheMeta(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]), Decode[uint64](txn.ApplicationArgs[4]))))
	case Selector("updateSubscriptionStateModifier(pay,uint64,uint64)void"):
		updateSubscriptionStateModifier(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("commitStakingImpact(pay,uint64,bool)void"):
		commitStakingImpact(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]), Decode[byte](txn.ApplicationArgs[2]))
	case Selector("checkpointStakingImpact(address)(bool,uint64)"):
		base.Return(checkpointStakingImpact(Decode[address](txn.ApplicationArgs[1])))
	case Selector("stakingImpactCost(address)uint64"):
		base.Return(Itob(stakeCost(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getUserImpactWithoutSocial(address)uint64"):
		base.Return(Itob(userImpact(Decode[address](txn.ApplicationArgs[1]), 0)))
	case Selector("getUserImpact(address)uint64"):
		who := Decode[address](txn.ApplicationArgs[1])
		inputs := Decode[Inputs](base.Ask(base.Listed("sal", 0), Selector(inputsOf), Encode(who)))
		base.Return(Itob(userImpact(who, socialImpact(inputs))))
	case Selector("getUserImpactWithInputs(address,(bool,uint64,uint64,uint64,bool))uint64"):
		who := Decode[address](txn.ApplicationArgs[1])
		inputs := Decode[Inputs](txn.ApplicationArgs[2])
		bySocial()
		base.Return(Itob(userImpact(who, socialImpact(inputs))))
	case Selector("calculateSocialImpactScore((bool,uint64,uint64,uint64,bool))uint64"):
		inputs := Decode[Inputs](txn.ApplicationArgs[1])
		bySocial()
		base.Return(Itob(socialImpact(inputs)))
	case Selector("getMeta(address)(uint64,uint64,uint64,uint64,uint64)"):
		base.Return(Encode(metas[Decode[address](txn.ApplicationArgs[1])]))
	case Selector("updateAkitaDAO(uint64)void"):
		base.Move(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("opUp()void"):
	default:
		Trap()
	}
	return true
}

func create(akitaDAO uint64, version string) {
	base.Version.Set(StringBytes(version))
	base.DAO.Set(akitaDAO)
}

// cacheMeta registers what a user has, after a look at each part of it.
func cacheMeta(who address, subscriptionIndex, nfd, nft uint64) uint64 {
	bySocial()
	if subscriptionIndex != 0 {
		active, _, _ := subscribed(who, subscriptionIndex)
		base.Check(active, "NSUB")
	}
	changed, impact := 0, 0
	if nfd != 0 {
		base.Check(isNFD(nfd), "NNFD")
		base.Check(verifiedOnNFD(who, nfd), "NONF")
		changed = changedAt(nfd)
		impact = nfdImpact(nfd)
	}
	if nft != 0 {
		base.Check(creatorOf(nft) == nftCreator, "NANT")
		base.Check(balanceOf(who, nft) != 0, "NONT")
	}
	metas[who] = Meta{SubscriptionIndex: subscriptionIndex, NFD: nfd, NFDTimeChanged: changed, NFDImpact: impact, AkitaNFT: nft}
	return impact
}

func updateSubscriptionStateModifier(payment, subscriptionIndex, newModifier uint64) {
	base.ByDAO()
	modifiers[subscriptionIndex] = newModifier
	base.Paid(payment, modifierMBR)
}

// commitStakingImpact stakes AKTA of the sender for this application, softly:
// it stays with the sender. The payment is for the boxes of the staking contract.
func commitStakingImpact(payment, amount uint64, inheritRoot byte) {
	staking := base.Listed("aal", 0)
	akta := base.Listed("akita_assets", 0)
	cost := Staking{ApplicationID: staking, Fee: 0}.AppStakeCost(txn.Sender, akta)
	base.Paid(payment, cost)
	itxn.Submit(
		itxn.Payment{Receiver: base.AddressOf(staking), Amount: cost, Fee: 0},
		itxn.ApplicationCall{ApplicationID: staking,
			ApplicationArgs: []bytes{Selector("commitAppSoftStake(pay,address,uint64,uint64,bool)void"), Encode(txn.Sender), Itob(akta),
				Itob(amount), Encode(inheritRoot)}, Fee: 0},
	)
}

// checkpointStakingImpact lets anybody record that a user holds less than the
// stake says. It passes the answer on as it is.
func checkpointStakingImpact(who address) bytes {
	staking := base.Listed("aal", 0)
	akta := base.Listed("akita_assets", 0)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: staking,
		ApplicationArgs: []bytes{Selector("checkpointAppSoftStake(uint64,address,uint64)(bool,uint64)"), Itob(app.ID), Encode(who),
			Itob(akta)}, Fee: 0})
	check := base.Answer(InnerField(0, LastLog))
	Assert(len(check) == 9, "check width")
	return check
}

func stakeCost(who address) uint64 {
	staking := base.Listed("aal", 0)
	return Staking{ApplicationID: staking, Fee: 0}.AppStakeCost(who, base.Listed("akita_assets", 0))
}

func bySocial() { base.Check(txn.Sender == base.AddressOf(base.Listed("sal", 0)), "NSOC") }

// userImpact is the score of a user, 1 at least. What the user does in the
// social contract gives up to 250 of it.
func userImpact(who address, social uint64) uint64 {
	meta := Meta{}
	if metas.Exists(who) {
		meta = metas[who]
	}
	staked := stakingImpact(who)              // up to 250
	subscriber := subscriberImpact(who, meta) // up to 250
	name := 0                                 // up to 150
	if meta.NFD != 0 {
		base.Check(meta.NFDTimeChanged == changedAt(meta.NFD), "CNFD")
		name = meta.NFDImpact
	}
	held := heldImpact(who) // up to 50
	nft := 0                // up to 50
	if meta.AkitaNFT != 0 {
		nft = nftImpact(who, meta.AkitaNFT)
	}
	total := staked + subscriber + social + name + held + nft
	if total == 0 {
		return 1
	}
	return total
}

func socialImpact(inputs Inputs) uint64 {
	if inputs.HasMeta < 0x80 {
		return 0
	}
	// A streak of 60 days gives 100.
	impact := 100
	if inputs.Streak < 60 {
		impact = inputs.Streak * 100 / 60
	}
	// Two years give 75.
	age := global.LatestTimestamp - inputs.StartDate
	if age >= twoYears {
		impact += 75
	} else {
		impact += age * 75 / twoYears
	}
	// 100,000 votes give or take 75.
	if inputs.VoteCount > 0 {
		votes := min(inputs.VoteCount*75/100_000, 75)
		if inputs.IsNegative < 0x80 {
			impact += votes
		} else if impact > votes {
			impact -= votes
		} else {
			impact = 0
		}
	}
	return impact
}

// stakingImpact grows with the amount up to 200,000 AKTA and with the time up
// to a year. It needs 10,000 AKTA and thirty days.
func stakingImpact(who address) uint64 {
	akta := base.Listed("akita_assets", 0)
	if akta == 0 {
		return 0
	}
	amount, age := Staking{ApplicationID: base.Listed("aal", 0), Fee: 0}.GetAppWeightedStake(app.ID, who, akta, true)
	if amount < tenThousandAkta || age < thirtyDays {
		return 0
	}
	most := min(amount, twoHundredThousandAkta) * 250 / twoHundredThousandAkta
	return min(age, ledger.Year) * most / ledger.Year
}

func subscriberImpact(who address, meta Meta) uint64 {
	active, service, streak := subscribed(who, meta.SubscriptionIndex)
	if !active || !modifiers.Exists(service) {
		return 0
	}
	if streak >= 12 {
		return 250 / modifiers[service]
	}
	return streak * 20 / modifiers[service]
}

// subscribed tells whether a user pays Akita for an offer, which one, and for
// how many periods in a row. Service 0 is a donation.
func subscribed(who address, id uint64) (bool, uint64, uint64) {
	info := Decode[Subscription](base.Ask(base.Listed("aal", 4), Selector(subscriptionOf), Encode(who)+Itob(id)))
	if info.Exists < 0x80 {
		return false, 0, 0
	}
	toAkita := info.Recipient == base.AddressOf(base.Wallet())
	now := global.LatestTimestamp
	previous := now - ((now-info.StartDate)%info.Interval + info.Interval)
	if !toAkita || info.ServiceID == 0 {
		previous = ^uint64(0) // no payment counts
	}
	return info.LastPayment > previous, info.ServiceID, info.Streak
}

func heldImpact(who address) uint64 {
	akta := base.Listed("akita_assets", 0)
	if akta == 0 {
		return 0
	}
	balance := balanceOf(who, akta)
	if balance < tenThousandAkta {
		return 0
	}
	return min(balance, oneMillionAkta) * 50 / oneMillionAkta
}

func nftImpact(who address, nft uint64) uint64 {
	unit, found := AssetParam(nft, AssetUnitName)
	Assert(found, "asset is missing")
	balance := balanceOf(who, nft)
	if creatorOf(nft) == nftCreator && balance > 0 {
		kind := unit[:min(3, len(unit))]
		if kind == "AKC" {
			return 50
		}
		if kind == "AOG" {
			return 25
		}
	}
	return 0
}

// An NFD is a name with an application of its own.
// ERR:INFD cannot happen and is left out.

func isNFD(nfd uint64) bool {
	name := stored(nfd, "i.name")
	registry := base.Listed("oal", 1)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: registry,
		ApplicationArgs: []bytes{Selector("isValidNfdAppId(string,uint64)bool"), Encode(name), Itob(nfd)}, Fee: 0})
	return base.Flag(base.Answer(InnerField(0, LastLog)))
}

// verifiedOnNFD looks for an account in the list of verified ones.
func verifiedOnNFD(who address, nfd uint64) bool {
	list := field(nfd, "v.caAlgo.0.as")
	for i := range (len(list) + 31) / 32 {
		one := list[32*i : min(32*i+32, len(list))]
		if one != AddressBytes(Zero()) && one == AddressBytes(who) {
			return true
		}
	}
	return false
}

func changedAt(nfd uint64) uint64 { return Btoi(stored(nfd, "i.timeChanged")) }

func stored(nfd uint64, key bytes) bytes {
	value, found := OtherGlobal[bytes](nfd, key)
	Assert(found, "the name lacks a value")
	return value
}

// nfdImpact is 50 for any name, 50 more for one under that of Akita, and up to
// 50 for verified fields.
func nfdImpact(nfd uint64) uint64 {
	impact := 50
	parent, found := OtherGlobal[bytes](nfd, "i.parentAppID")
	if found && Btoi(parent) == base.Listed("oal", 5) {
		impact = 100
	}
	version := stored(nfd, "i.ver")
	if version[:min(2, len(version))] != "3." {
		return impact
	}
	domain := field(nfd, "v.domain")
	twitter := field(nfd, "v.twitter")
	discord := field(nfd, "v.discord")
	telegram := field(nfd, "v.telegram")
	if len(domain) > 0 {
		impact += 10
	}
	if len(twitter) > 0 {
		impact += 20
	}
	if len(discord) > 0 {
		impact += 10
	}
	if len(telegram) > 0 {
		impact += 10
	}
	return impact
}

func field(nfd uint64, name bytes) bytes { return NFD{ApplicationID: nfd, Fee: 0}.ReadField(name) }

func creatorOf(nft uint64) address {
	creator, found := AssetParam(nft, AssetCreator)
	Assert(found, "asset is missing")
	return creator
}

func balanceOf(who address, id uint64) uint64 {
	balance, _ := Holding(who, id, AssetBalance)
	return balance
}

//tealgo:clear version-only
func Clear() {}
