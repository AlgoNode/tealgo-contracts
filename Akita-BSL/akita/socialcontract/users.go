// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/contract.algo.ts and base.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

//tealgo:package
package social

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"
import "tealgo/ledger"

// The deposits for the boxes, in microalgos.
const (
	emptyMBR        = 40_100 + 6_400*(release-1)
	postsMBR        = emptyMBR + 400*cidLength
	votesMBR        = 19_300
	votelistMBR     = 19_300
	reactionsMBR    = 22_100
	reactionlistMBR = 18_900
	metaMBR         = 45_300
	impactMetaMBR   = 31_700 // of the impact contract
)

// Meta is what the contract knows of a user. The bools are bytes here, because
// only their first bit counts.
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

var metas = BoxMap[address, Meta]("m")

// The paywalls, by number.
const payWalls bytes = "w"

var PayWallID = Global[uint64]("paywall_id")

// updateStreak counts the days in a row on which a user was active. A day starts
// at the time of day of the first use.
func updateStreak(who address) {
	income.Check(metas.Exists(who), "NMTA")
	last := metas.Part(who).LastActive
	today := global.LatestTimestamp - (global.LatestTimestamp-metas.Part(who).StartDate)%ledger.Day
	metas.Part(who).LastActive = global.LatestTimestamp
	if today-ledger.Day > last {
		metas.Part(who).Streak = 1
	} else if last < today {
		metas.Part(who).Streak++
	}
}

// Inputs is what the impact contract asks for.
type Inputs struct {
	HasMeta    bool
	Streak     uint64
	StartDate  uint64
	VoteCount  uint64
	IsNegative bool
}

func ImpactInputs(who address) Inputs {
	inputs := Inputs{}
	if metas.Exists(who) {
		inputs.HasMeta = true
		inputs.Streak = metas.Part(who).Streak
		inputs.StartDate = metas.Part(who).StartDate
	}
	if name := votes + AddressBytes(who); base.Exists(name) {
		sum := Decode[Votes](contents(name))
		inputs.VoteCount = sum.Count
		inputs.IsNegative = sum.IsNegative
	}
	return inputs
}

// userImpact is the weight of a user. In the first release this contract adds its
// own part.
func userImpact(who address) uint64 {
	if release == 1 {
		return number(base.Ask(impact(), Selector("getUserImpactWithoutSocial(address)uint64"), Encode(who))) + SocialImpact(who)
	}
	inputs := ImpactInputs(who)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: impact(),
		ApplicationArgs: []bytes{Selector("getUserImpactWithInputs(address,(bool,uint64,uint64,uint64,bool))uint64"), Encode(who),
			Encode(inputs)}, Fee: 0})
	return number(base.Answer(InnerField(0, LastLog)))
}

func number(answer bytes) uint64 {
	Assert(len(answer) == 8, "uint64 width")
	return Btoi(answer)
}

// SocialImpact gives up to 100 points for a streak of 60 days, 75 for two years
// and 75 for votes. Votes against a user take points away.
func SocialImpact(who address) uint64 {
	if !metas.Exists(who) {
		return 0
	}
	inputs := ImpactInputs(who)
	points := 100
	if inputs.Streak < 60 {
		points = inputs.Streak * 100 / 60
	}
	if age := global.LatestTimestamp - inputs.StartDate; age >= 2*ledger.Year {
		points += 75
	} else {
		points += age * 75 / (2 * ledger.Year)
	}
	voted := min(inputs.VoteCount*75/100_000, 75)
	if !inputs.IsNegative {
		return points + voted
	}
	if points > voted {
		return points - voted
	}
	return 0
}

// initMeta registers the sender. The wallet is the one of user, and the entry
// counts as initialized if that is the sender too.
func initMeta(payment uint64, user address, automated bool, about Facts) uint64 {
	wallet := base.WalletOf(user)
	who := txn.Sender
	income.Check(!metas.Exists(who), "EMTA")
	paid(payment, metaMBR+impactMetaMBR)
	itxn.Submit(itxn.Payment{Receiver: base.AddressOf(impact()), Amount: impactMetaMBR, Fee: 0})
	metas[who] = Meta{
		Initialized: flag(user == who)[0],
		Wallet:      wallet,
		Streak:      1,
		StartDate:   global.LatestTimestamp,
		LastActive:  global.LatestTimestamp,
		Automated:   flag(automated)[0],
	}
	if automated {
		_ = cacheMeta(Facts{})
		return 0
	}
	score := cacheMeta(about)
	if release == 1 {
		return score + SocialImpact(who)
	}
	return score + 1
}

// cacheMeta returns the number in the answer.
func cacheMeta(about Facts) uint64 { return number(cache(about)) }

func cache(about Facts) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: impact(),
		ApplicationArgs: []bytes{Selector("cacheMeta(address,uint64,uint64,uint64)uint64"), AddressBytes(txn.Sender),
			Itob(about.Subscription), Itob(about.NFD), Itob(about.NFT)}, Fee: 0})
	return base.Answer(InnerField(0, LastLog))
}

// updateMeta changes the settings of the sender. The first release rejects a wrong
// answer of the impact contract with its result.
func updateMeta(followGateID, addressGateID uint64, about Facts, defaultPayWallID uint64) bool {
	who := txn.Sender
	income.Check(metas.Exists(who), "NMTA")
	if release == 1 {
		metas.Part(who).FollowGateID = followGateID
		metas.Part(who).AddressGateID = addressGateID
		income.Check(base.Exists(payWalls+Itob(defaultPayWallID)), "NPWL")
		metas.Part(who).DefaultPayWallID = defaultPayWallID
	} else {
		income.Check(base.Exists(payWalls+Itob(defaultPayWallID)), "NPWL")
		meta := metas.Must(who)
		meta.FollowGateID = followGateID
		meta.AddressGateID = addressGateID
		meta.DefaultPayWallID = defaultPayWallID
		metas[who] = meta
	}
	return len(cache(about)) == 8
}

// updateFollowerMeta is only for the graph contract.
func updateFollowerMeta(who address, newFollowerIndex, newFollowerCount uint64) {
	income.Check(txn.Sender == base.AddressOf(graph()), "NGRF")
	metas.Part(who).FollowerIndex = newFollowerIndex
	metas.Part(who).FollowerCount = newFollowerCount
}

// payWallMBR reads the lengths of the two lists. Only the second release checks
// the whole encoding.
func payWallMBR(wall bytes) uint64 {
	if release != 1 {
		return base.PayWallMBR(Decode[base.PayWall](wall))
	}
	agents := ExtractUint16(wall, 2)
	return base.MinPayWallMBR + 17*base.BoxCostPerByte*(ExtractUint16(wall[agents:], 0)+ExtractUint16(wall[ExtractUint16(wall, 0):agents], 0))
}

func createPayWall(payment uint64, wall bytes) uint64 {
	mbr := payWallMBR(wall)
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	income.Check(Group(payment).Amount >= mbr, "IPAY")
	id := PayWallID.Must()
	PayWallID.Set(id + 1)
	_ = BoxDelete(payWalls + Itob(id))
	BoxPut(payWalls+Itob(id), wall)
	return id
}

// Limits are the least and the most that the escrow takes of a tip.
type Limits struct {
	Least uint64
	Most  uint64
}

func readLimits() Limits { return Limits{Least: fee(2), Most: fee(3)} }

// taxPercentage is the part of a tip for the escrow, in 1/1000 of a percent. It
// falls from the third of the fees to the second with the impact of the creator.
func taxPercentage(rank uint64, limits Limits) uint64 {
	if rank > 1 {
		rank--
	} else {
		rank = 1
	}
	return limits.Most - (limits.Most-limits.Least)*rank/1000
}

func tipCreator(creator address, percentage uint64) uint64 {
	return tipWith(creator, income.Percent(reactFee(), percentage))
}

// tipWith shares a tip between the escrow, a referrer and the creator of a post.
// It returns the deposit for the case that the wallet of the creator has to join
// AKTA first.
func tipWith(creator address, tax uint64) uint64 {
	if creator == Zero() {
		sendAkta(income.Escrow(), reactFee())
		return 0
	}
	wallet := 0
	if metas.Exists(creator) {
		wallet = metas.Part(creator).Wallet
	}
	tip := income.TipRequirements(base.DAO.Must(), creator, wallet)
	leftover, _ := income.SendReferralPayment(akta(), tax)
	remainder := reactFee() - tax
	if tip.Type == base.TipARC58 {
		income.SendThroughWallet(wallet, akta(), income.Escrow(), leftover, remainder)
		return tip.MBR
	}
	if remainder > 0 && base.Joined(creator, akta()) {
		itxn.Submit(
			itxn.AssetTransfer{Asset: akta(), Receiver: income.Escrow(), Amount: leftover, Fee: 0},
			itxn.AssetTransfer{Asset: akta(), Receiver: creator, Amount: remainder, Fee: 0},
		)
	} else {
		sendAkta(income.Escrow(), leftover+remainder)
	}
	return 0
}
