// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/social/base.ts, constants.ts and
// types.ts, github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

//tealgo:package
package base

// The deposits for the boxes of the social contracts, in microalgos. Three of
// them grow with what the box holds.
const (
	FollowsMBR      = 31_700
	BlocksMBR       = 15_700
	MinPostsMBR     = 46_500
	MinPayWallMBR   = 5_200
	VotesMBR        = 19_300
	VotelistMBR     = 19_300
	ReactionsMBR    = 22_100
	ReactionlistMBR = 18_900
	MetaMBR         = 45_300
	ModeratorsMBR   = 18_900
	BannedMBR       = 18_900
	ActionsMBR      = 29_700
	RefTypesBaseMBR = 9_300
	BoxCostPerByte  = 400
)

type SocialMBR struct {
	Follows      uint64
	Blocks       uint64
	Posts        uint64
	Votes        uint64
	Votelist     uint64
	Reactions    uint64
	Reactionlist uint64
	Meta         uint64
	Moderators   uint64
	Banned       uint64
	Actions      uint64
	RefTypes     uint64
}

func MBR(ref bytes, refTypeName string, refTypeSchema bytes) SocialMBR {
	return SocialMBR{
		Follows:      FollowsMBR,
		Blocks:       BlocksMBR,
		Posts:        MinPostsMBR + BoxCostPerByte*len(ref),
		Votes:        VotesMBR,
		Votelist:     VotelistMBR,
		Reactions:    ReactionsMBR,
		Reactionlist: ReactionlistMBR,
		Meta:         MetaMBR,
		Moderators:   ModeratorsMBR,
		Banned:       BannedMBR,
		Actions:      ActionsMBR,
		RefTypes:     RefTypesBaseMBR + BoxCostPerByte*(len(refTypeName)+len(refTypeSchema)),
	}
}

// PayOption is one way to pay for a post: an asset with an amount, or a
// subscription.
type PayOption struct {
	Type         uint8
	AssetOrSubID uint64
	Amount       uint64
}

type PayWall struct {
	UserPayInfo  []PayOption
	AgentPayInfo []PayOption
}

func PayWallMBR(wall PayWall) uint64 {
	return MinPayWallMBR + BoxCostPerByte*(17*(len(wall.AgentPayInfo)+len(wall.UserPayInfo)))
}

const (
	TipDirect uint8 = 10
	TipARC58  uint8 = 20
)

// Tip is the way that a tip takes, and what the wallet needs first.
type Tip struct {
	Type uint8
	MBR  uint64
}

// TipRequirements tells how the creator of a post gets a tip in AKTA. A wallet
// that lets everybody use the plugin for joining assets can join AKTA for it.
// The releases of the wallet differ in the method to ask with, and in its
// argument for any caller.
func TipRequirements(akitaDAO uint64, creator address, wallet uint64, method, anyCaller bytes) Tip {
	akta := ListedBy(akitaDAO, "akita_assets", 0)
	if !Joined(creator, akta) && wallet != 0 && canCallOptIn(akitaDAO, wallet, method, anyCaller) {
		return Tip{Type: TipARC58, MBR: global.AssetOptInMinBalance}
	}
	return Tip{Type: TipDirect, MBR: 0}
}

func canCallOptIn(akitaDAO, wallet uint64, method, anyCaller bytes) bool {
	optIn := ListedBy(akitaDAO, "pal", 0)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: wallet, ApplicationArgs: []bytes{method, Itob(optIn), anyCaller, Encode(Zero()),
		"\x00\x00", Selector("optIn(uint64,bool,uint64[],pay)void")}, Fee: 0}) // no escrow
	return Flag(Answer(InnerField(0, LastLog)))
}
