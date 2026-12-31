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
import "tealgo/ledger"

// The box of a post has the encoding of (address,uint64,uint64,bool,uint64,bool,
// uint8,uint64,uint64,byte[]): its creator, time, gate, paywall flag, paywall,
// verdict of the moderators, kind, flags of the creator, flags of the moderators
// and content. The first release has no flags. These are the places of the
// fields that the contract reads or writes.
const (
	posts bytes = "p"

	atCreator        = 0
	atGate           = 40
	atUsePayWall     = 48
	atPayWall        = 49
	atPolicy         = 57
	atKind           = 58
	atModeratorFlags = 67
	atContent        = 59 + 16*(release-1) // of its offset
	fixedLength      = atContent + 2
)

// The kinds of posts. An edit is a post of its own, and the edited one gets the
// name of the edit at the end of its content.
const (
	Post      bytes = "\x00"
	Reply     bytes = "\x01"
	PostEdit  bytes = "\x02"
	ReplyEdit bytes = "\x03"
)

const cidLength = 36

const editMBR = 13_200 // for the name of another post, at each end

// Draft is a post before its payment, without its name. Its content is the CID, for
// a reply then the name of the parent, and for an edit then the name of the edited
// post.
type Draft struct {
	CID    bytes
	Terms  Terms
	Kind   bytes
	Parent bytes // of a reply
	Edited bytes // by an edit
	Flags  bytes // of the creator, empty in the first release
}

// Terms are who may read or answer a post.
type Terms struct {
	GateID     uint64
	UsePayWall bool
	PayWallID  uint64
}

// NewTerms reads three arguments.
func NewTerms(i uint64) Terms {
	return Terms{
		GateID:     Decode[uint64](txn.ApplicationArgs[i]),
		UsePayWall: base.Flag(txn.ApplicationArgs[i+1]),
		PayWallID:  Decode[uint64](txn.ApplicationArgs[i+2]),
	}
}

// FlagsOf reads the flags of the creator.
func FlagsOf(i uint64) bytes { return Itob(Decode[uint64](txn.ApplicationArgs[i])) }

func isEdit(kind bytes) bool { return kind == PostEdit || kind == ReplyEdit }

func creatorOf(post bytes) address { return Decode[address](BoxExtract(post, atCreator, 32)) }

func gateOf(post bytes) uint64 { return Btoi(BoxExtract(post, atGate, 8)) }

func contentOf(post bytes) bytes { return contents(post)[fixedLength+2:] }

// NewKey is the name of a post. The time has to be that of the call, or up to a
// minute earlier.
func NewKey(timestamp uint64, nonce bytes) bytes {
	InTime(timestamp)
	return KeyOf(timestamp, nonce)
}

func InTime(timestamp uint64) {
	income.Check(global.LatestTimestamp-timestamp <= ledger.Minute, "TSOL")
}

func KeyOf(timestamp uint64, nonce bytes) bytes {
	return Hash(sha256, AddressBytes(txn.Sender)+Itob(timestamp)+nonce)
}

// Tipped looks at the payment in AKTA.
func Tipped(tip uint64, isAnswer bool) {
	token := akta()
	amount, answered := postFee(), reactFee()
	if isAnswer {
		amount = answered
	}
	income.Check(Group(tip).AssetReceiver == app.Address, "IXFR")
	income.Check(Group(tip).XferAsset == token, "IXFR")
	income.Check(Group(tip).AssetAmount == amount, "IXFR")
}

func paid(payment, amount uint64) {
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	income.Check(Group(payment).Amount == amount, "IPAY")
}

// paidForPost asks for the deposits of a post with its first vote, for the one of
// a payment to a referrer, and for more.
func paidForPost(payment, more uint64) {
	paid(payment, postsMBR+votesMBR+votelistMBR+income.ReferralFee(akta())+more)
}

// Publish writes a post that answers nothing. The first vote is that of the
// creator.
func Publish(payment, tip uint64, key bytes, draft Draft) {
	Tipped(tip, false)
	income.Check(!IsBanned(txn.Sender), "BAND")
	income.Check(isReadable(draft.Terms), "IPWL")
	more := 0
	if isEdit(draft.Kind) {
		more = 2 * editMBR
	}
	paidForPost(payment, more)
	updateStreak(txn.Sender)
	score := userImpact(txn.Sender)
	store(key, draft)
	vote(key, true, score)
	leftover, _ := income.SendReferralPayment(akta(), postFee())
	sendAkta(income.Escrow(), leftover)
}

// isReadable looks for the paywall of a post, or for the one that its creator
// uses for all.
func isReadable(terms Terms) bool {
	id := terms.PayWallID
	if terms.UsePayWall && id != 0 && base.Exists(payWalls+Itob(id)) {
		return true
	}
	if id != 0 {
		return false
	}
	return !terms.UsePayWall || base.Exists(payWalls+Itob(metas.Part(txn.Sender).DefaultPayWallID))
}

// PublishReply writes an answer to a post. A part of the tip goes to the creator
// of that post.
func PublishReply(payment, tip uint64, key bytes, draft Draft) {
	Tipped(tip, true)
	income.Check(!IsBanned(txn.Sender), "BAND")
	creator := creatorOf(posts + draft.Parent)
	income.Check(!isBlocked(creator, txn.Sender), "BLKD")
	updateStreak(txn.Sender)
	more := tipCreator(creator, taxPercentage(userImpact(creator), readLimits()))
	if isEdit(draft.Kind) {
		more += 2 * editMBR
	}
	paidForPost(payment, more)
	store(key, draft)
	vote(key, true, userImpact(txn.Sender))
}

func store(key bytes, draft Draft) {
	post := posts + key
	income.Check(!base.Exists(post), "EPST")
	create(post, txn.Sender, Encode(draft.Terms), draft.Kind, draft.Flags, draft.CID+draft.Parent+draft.Edited)
}

func create(post bytes, creator address, terms, kind, flags, content bytes) {
	if release != 1 {
		flags += Itob(0) // of the moderators
	}
	_ = BoxDelete(post)
	BoxPut(post, AddressBytes(creator)+Itob(global.LatestTimestamp)+terms+"\x00"+kind+flags+base.Short(fixedLength)+base.Short(len(content))+content)
}

// createEmpty writes a post without content for an address, an asset or an
// application, so that there can be votes for it. It returns the deposit.
func createEmpty(post bytes, creator address) uint64 {
	if base.Exists(post) {
		return 0
	}
	var flags bytes
	if release != 1 {
		flags = Itob(0)
	}
	create(post, creator, Itob(0)+"\x00"+Itob(0), Post, flags, "")
	return emptyMBR
}

// Edited is what an edit takes from the edited post.
type Edited struct {
	Key     bytes // of the edit
	Terms   Terms
	Content bytes // before the edit
}

// Edit marks a post as edited. A post has one edit, and that one can be edited
// again.
func Edit(edited, cid bytes, isReply bool) Edited {
	post := posts + edited
	creator, content, kind := creatorOf(post), contentOf(post), BoxExtract(post, atKind, 1)
	terms := Terms{GateID: gateOf(post), UsePayWall: BoxExtract(post, atUsePayWall, 1) != "\x00", PayWallID: Btoi(BoxExtract(post, atPayWall, 8))}
	income.Check(creator == txn.Sender, "NEDT")
	if release == 1 {
		isOfKind(kind, isReply)
	}
	income.Check(len(content) <= lengthOf(kind), "EAMD")
	key := Hash(sha256, AddressBytes(txn.Sender)+edited+cid)
	longer := content + "a" + key
	old := contents(post)
	_ = BoxDelete(post)
	BoxPut(post, old[:fixedLength]+base.Short(len(longer))+longer)
	if release != 1 {
		isOfKind(kind, isReply)
	}
	return Edited{Key: key, Terms: terms, Content: content}
}

func isOfKind(kind bytes, isReply bool) {
	if kind == Reply || kind == ReplyEdit {
		income.Check(isReply, "ISRP")
	} else {
		income.Check(!isReply, "NARP")
	}
}

// lengthOf is how long the content of a post is that has no edit.
func lengthOf(kind bytes) uint64 {
	switch kind {
	case Reply, PostEdit:
		return cidLength + 32
	case ReplyEdit:
		return cidLength + 64
	}
	return cidLength
}

// EditReply marks a reply as edited and also returns its parent.
func EditReply(edited, cid bytes) (Edited, bytes) {
	income.Check(base.Exists(posts+edited), "NRPL")
	edit := Edit(edited, cid, true)
	return edit, edit.Content[cidLength : cidLength+32]
}

// EditPost marks a post as edited that is not a reply.
func EditPost(edited, cid bytes) Edited {
	income.Check(base.Exists(posts+edited), "NPST")
	return Edit(edited, cid, false)
}

// ThroughGate asks for a check of the sender by the gate of a post.
func ThroughGate(gateTxn uint64, parent bytes) {
	gate := gateOf(posts + parent)
	income.Check(base.GateCheck(gateTxn, AddressBytes(txn.Sender), 0, gate), "FGTE")
}

func WithoutGate(parent bytes) { income.Check(gateOf(posts+parent) == 0, "HGTE") }

// What a post can be about. The first release has the numbers 10 to 50.
const (
	kindStep   = 1 + 9*(2-release)
	aboutPost  = 1 * kindStep
	aboutAsset = 2 * kindStep
	aboutUser  = 3 * kindStep
	aboutApp   = 4 * kindStep
	aboutOther = 5 * kindStep // only in the first release
)

func About(i uint64) uint64 {
	if release == 1 {
		return Btoi(Encode(Decode[uint8](txn.ApplicationArgs[i])))
	}
	return Decode[uint64](txn.ApplicationArgs[i])
}

// Subject finds the name of the post for a reference and, for an asset, an address
// or an application, who made it.
func Subject(kind uint64, reference bytes) (bytes, address) {
	switch kind {
	case aboutPost:
		income.Check(len(reference) == 32, "IRFL")
		return reference, Zero()
	case aboutAsset:
		income.Check(len(reference) == 8, "IRFL")
		total, found := AssetParam(Btoi(reference), AssetTotal)
		Assert(found, "no asset")
		income.Check(total > 0, "IAST")
		creator, _ := AssetParam(Btoi(reference), AssetCreator)
		return padded(reference), creator
	case aboutUser:
		income.Check(len(reference) == 32, "IRFL")
		who := Decode[address](reference)
		if metas.Exists(who) {
			income.Check(metas.Part(who).AddressGateID == 0, "HGTE")
		}
		return reference, who
	case aboutApp:
		income.Check(len(reference) == 8, "IRFL")
		program, found := AppParam(Btoi(reference), AppApprovalProgram)
		Assert(found, "no application")
		income.Check(len(program) > 0, "IAPP")
		creator, _ := AppParam(Btoi(reference), AppCreator)
		return padded(reference), creator
	}
	if release == 1 {
		Assert(kind == aboutOther, "reply type")
		return Hash(sha256, reference), Zero()
	}
	income.Check(base.Exists(RefTypes+Itob(kind)), "NRTP")
	return Hash(sha256, Itob(kind)+reference), Zero()
}

func padded(reference bytes) bytes { return reference + ZeroBytes(24) }

func Exists(post bytes) { income.Check(base.Exists(posts+post), "NPST") }

// Parent is the name of the post that somebody answers. The post must exist.
func Parent(kind uint64, reference bytes) bytes {
	parent, _ := Subject(kind, reference)
	Exists(parent)
	return parent
}

// RefTypes are what the DAO has added to write about, only in the second release.
const RefTypes bytes = "t"

// Moderate writes the verdict of the moderation contract.
func Moderate(post bytes, againstPolicy bool, flags uint64) {
	income.Check(txn.Sender == base.AddressOf(moderation()), "NMDX")
	income.Check(base.Exists(posts+post), "NPST")
	BoxReplace(posts+post, atPolicy, flag(againstPolicy))
	if release != 1 {
		BoxReplace(posts+post, atModeratorFlags, Itob(flags))
	}
}

// GetPost returns the whole box of a post.
func GetPost(post bytes) bytes {
	income.Check(base.Exists(posts+post), "NPST")
	return contents(posts + post)
}
