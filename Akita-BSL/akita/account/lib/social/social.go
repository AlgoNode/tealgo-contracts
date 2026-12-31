// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/social/contract.algo.ts
// and projects/akita-sc/smart_contracts/social/base.ts,
// github.com/akita-protocol/akita-sc at
// 7fbaa0b85e3475020b673734dadb73bd542ff14a (first revision) and
// e7f174eeb0a4be2e200aca32eb7bd5cced62fadd (second revision).
// Changed on 2026-12-28: rewritten in TealGo.

// Package social is the AkitaSocialPlugin. A wallet lends it an account, and
// the plugin posts, votes, reacts and follows for that account in the social
// contracts. It pays the deposits and fees that they want. Every method takes
// the wallet and whether to give the account back, and passes on the arguments
// after them as they are.
//
//tealgo:package
package social

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"

var Version = Global[bytes]("version")

// Akita is the application of the DAO.
var Akita = Global[uint64]("akita_dao")

// The places of the contracts in the list of the DAO.
const (
	posts      = 0
	graph      = 1
	impact     = 2
	moderation = 3
)

const (
	contracts bytes = "sal"
	assets    bytes = "akita_assets"
	fees      bytes = "social_fees"
)

// The places of the two fees.
const (
	postFee  = 0
	reactFee = 1
)

// The deposits for the boxes of the contracts.
const (
	followCost    = 31_700
	blockCost     = 15_700
	postCost      = 46_500 // without the content identifier
	voteCost      = 19_300 // of each of its two boxes
	reactionCost  = 22_100
	reactedCost   = 18_900
	metaCost      = 45_300
	moderatorCost = 18_900
	actionCost    = 29_700
	kindCost      = 9_300 // without the name and the schema
	impactCost    = 31_700
	modifierCost  = 9_300
	amendmentCost = 13_200
	payWallCost   = 5_200
	payOptionCost = 6_800
	perByte       = 400
)

// newPost is the deposit for a post with its votes.
const newPost = postCost + 36*perByte + 2*voteCost

// The kinds of what somebody can react to.
const (
	aPost    = 1
	anAsset  = 2
	aUser    = 3
	aProgram = 4
)

// The size of each kind of argument, for the forms below.
const (
	word  = "\x08"
	flag  = "\x01"
	who   = "\x20" // or another key
	nonce = "\x18"
	cid   = "\x24"
	text  = "\x00"
	texts = "\xff"
)

var (
	badLength = errors.Logged("IRFL", "length of the reference")
	notDAO    = errors.Logged("NDAO", "not the DAO")
	noAsset   = errors.Logged("IAST", "no such asset")
	noApp     = errors.Logged("IAPP", "no such application")
)

// form checks the arguments of a method and returns how many there are.
func form(sizes bytes) uint64 {
	for i := range len(sizes) {
		size := uint64(sizes[i])
		if size == 0 {
			_ = arg.Whole(i + 1)
		} else if size == 255 {
			_ = arg.Texts(i + 1)
		} else {
			_ = arg.Fixed(i+1, size)
		}
	}
	return len(sizes)
}

// Common runs the methods that both revisions have.
func Common(selector bytes) {
	switch selector {
	case Selector("post(uint64,bool,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void"):
		n := form(word + flag + word + nonce + cid + word + flag + word + word)
		withTip(Selector("post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void"), n, newPost, postFee)
	case Selector("editPost(uint64,bool,byte[36],byte[32],uint64)void"):
		n := form(word + flag + cid + who + word)
		withTip(Selector("editPost(pay,axfer,byte[36],byte[32],uint64)void"), n, newPost+amendmentCost, postFee)
	case Selector("gatedReply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,byte[][],bool,uint64,uint64)void"):
		n := form(word + flag + word + nonce + cid + text + word + word + texts + flag + word + word)
		lender, guard := gatedSpending(), guardian()
		more, gate := replyCost(lender, arg.Text(6), Btoi(txn.ApplicationArgs[7]))
		withGate(guard, Selector("gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"), n, 9, newPost+more, gate)
	case Selector("reply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"):
		n := form(word + flag + word + nonce + cid + text + word + word + flag + word + word)
		more, _ := replyCost(lent(), arg.Text(6), Btoi(txn.ApplicationArgs[7]))
		withTip(Selector("reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"), n, newPost+more, reactFee)
	case Selector("gatedEditReply(uint64,bool,byte[36],byte[32],byte[][],uint64)void"):
		n := form(word + flag + cid + who + texts + word)
		lender, guard := gatedSpending(), guardian()
		more, gate := replyCost(lender, amended(lender), aPost)
		withGate(guard, Selector("gatedEditReply(pay,axfer,appl,byte[36],byte[32],uint64)void"), n, 5, newPost+more, gate)
	case Selector("editReply(uint64,bool,byte[36],byte[32],uint64)void"):
		n := form(word + flag + cid + who + word)
		lender := lent()
		more, _ := replyCost(lender, amended(lender), aPost)
		withTip(Selector("editReply(pay,axfer,byte[36],byte[32],uint64)void"), n, newPost+more, reactFee)
	case Selector("vote(uint64,bool,byte[],uint64,bool)void"):
		n := form(word + flag + text + word + flag)
		withTip(Selector("vote(pay,axfer,byte[],uint64,bool)void"), n, voteDeposit(arg.Text(3), Btoi(txn.ApplicationArgs[4]), arg.Flag(5)), reactFee)
	case Selector("editVote(uint64,bool,byte[32],bool)void"):
		editVote(form(word + flag + who + flag))
	case Selector("gatedReact(uint64,bool,byte[],uint64,uint64,byte[][])void"):
		n := form(word + flag + text + word + word + texts)
		lender, guard := gatedSpending(), guardian()
		cost := reactionBoxes(lender)
		more, gate := replyCost(lender, arg.Text(3), Btoi(txn.ApplicationArgs[4]))
		withGate(guard, Selector("gatedReact(pay,axfer,appl,byte[],uint64,uint64)void"), n, 6, cost+more, gate)
	case Selector("react(uint64,bool,byte[],uint64,uint64)void"):
		n := form(word + flag + text + word + word)
		lender := lent()
		cost := reactionBoxes(lender)
		more, _ := replyCost(lender, arg.Text(3), Btoi(txn.ApplicationArgs[4]))
		withTip(Selector("react(pay,axfer,byte[],uint64,uint64)void"), n, cost+more, reactFee)
	case Selector("deleteReaction(uint64,bool,byte[32],uint64)void"):
		pass(posts, Selector("deleteReaction(byte[32],uint64)void"), form(word+flag+who+word))
	case Selector("gatedFollow(uint64,bool,address,byte[][])void"):
		_ = form(word + flag + who + texts)
		gatedFollow()
	case Selector("follow(uint64,bool,address)void"):
		withPayment(graph, Selector("follow(pay,address)void"), form(word+flag+who), followCost)
	case Selector("unfollow(uint64,bool,address)void"):
		pass(graph, Selector("unfollow(address)void"), form(word+flag+who))
	case Selector("block(uint64,bool,address)void"):
		withPayment(graph, Selector("block(pay,address)void"), form(word+flag+who), blockCost)
	case Selector("unblock(uint64,bool,address)void"):
		pass(graph, Selector("unblock(address)void"), form(word+flag+who))
	case Selector("addModerator(uint64,bool,address)void"):
		pass(moderation, Selector("addModerator(address)void"), form(word+flag+who))
	case Selector("removeModerator(uint64,bool,address)void"):
		pass(moderation, Selector("removeModerator(address)void"), form(word+flag+who))
	case Selector("ban(uint64,bool,address,uint64)void"):
		pass(moderation, Selector("ban(address,uint64)void"), form(word+flag+who+word))
	case Selector("flagPost(uint64,bool,byte[32])void"):
		pass(moderation, Selector("flagPost(byte[32])void"), form(word+flag+who))
	case Selector("unflagPost(uint64,bool,byte[32])void"):
		pass(moderation, Selector("unflagPost(byte[32])void"), form(word+flag+who))
	case Selector("unban(uint64,bool,address)void"):
		pass(moderation, Selector("unban(address)void"), form(word+flag+who))
	case Selector("addAction(uint64,bool,uint64,byte[36])void"):
		pass(moderation, Selector("addAction(uint64,byte[36])void"), form(word+flag+word+cid))
	case Selector("removeAction(uint64,bool,uint64)void"):
		pass(moderation, Selector("removeAction(uint64)void"), form(word+flag+word))
	case Selector("initMeta(uint64,bool,address,bool,uint64,uint64,uint64)uint64"):
		n := form(word + flag + who + flag + word + word + word)
		withPayment(posts, Selector("initMeta(pay,address,bool,uint64,uint64,uint64)uint64"), n, metaCost+impactCost)
	case Selector("updateMeta(uint64,bool,uint64,uint64,uint64,uint64,uint64,uint64)void"):
		pass(posts, Selector("updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void"), form(word+flag+word+word+word+word+word+word))
	case Selector("updateSubscriptionStateModifier(uint64,bool,uint64,uint64)void"):
		withPayment(impact, Selector("updateSubscriptionStateModifier(pay,uint64,uint64)void"), form(word+flag+word+word), modifierCost)
	case Selector("registerRefType(uint64,bool,string,byte[])uint64"):
		n := form(word + flag + text + text)
		withPayment(posts, Selector("registerRefType(pay,string,byte[])uint64"), n, kindDeposit(arg.Text(3), arg.Text(4)))
	case Selector("updateAkitaDAO(uint64)void"):
		next := arg.Number(1)
		Assert(txn.Sender == dao.Home(dao.Wallet(Akita)), notDAO)
		Akita = next
	case Selector("opUp()void"):
	case Selector("mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		arg.Return(deposits(arg.Text(1), arg.Text(2), arg.Text(3)))
	case Selector("payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"):
		arg.Return(Itob(payWallDeposit(txn.ApplicationArgs[1])))
	case Selector("checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)"):
		_ = form(word + who + word)
		more := tipCost(arg.Number(1), arg.Address(2), arg.Number(3))
		if more == 0 {
			arg.Return("\x0a" + Itob(0))
		} else {
			arg.Return("\x14" + Itob(more))
		}
	default:
		panic("unknown method")
	}
}

// Create stores the version and the DAO.
func Create(name bytes, id uint64) {
	Version = name
	Akita = id
}

// spending is the account that the wallet lends to the plugin.
func spending() address { return dao.Stored(arg.Number(1), wallet.Spending) }

// lent is the same account, before anybody looks at it.
func lent() bytes {
	spender, _ := OtherGlobalRaw(arg.Number(1), wallet.Spending)
	return CellBytes(spender)
}

// accounts has the accounts of the wallet one after another: its own, the one
// it controls, the lent one, and who has referred it.
func accounts() bytes {
	id := arg.Number(1)
	controlled, _ := OtherGlobalRaw(id, "controlled_address")
	spender, _ := OtherGlobalRaw(id, wallet.Spending)
	referrer, _ := OtherGlobalRaw(id, "referrer")
	return AddressBytes(dao.Home(id)) + CellBytes(controlled) + CellBytes(spender) + CellBytes(referrer)
}

// gatedSpending is the lent account for the methods that look at all of them.
func gatedSpending() bytes { return accounts()[64:96] }

// guardian is the contract that checks who may pass a gate.
func guardian() uint64 { return dao.Listed(Akita, dao.Apps, 5) }

func contract(place uint64) uint64 { return dao.Listed(Akita, contracts, place) }

// last is where the account goes at the end.
func last() address { return wallet.Back(arg.Flag(2), arg.Number(1)) }

// pass calls a method with the arguments from the third to the nth.
func pass(place uint64, method bytes, n uint64) {
	sender, id, back := spending(), contract(place), last()
	InnerBegin(appl)
	InnerSet(RekeyTo, back)
	InnerSet(ApplicationID, id)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, method)
	for i := range n - 2 {
		InnerAppend(ApplicationArgs, txn.ApplicationArgs[i+3])
	}
	InnerFee(0)
	InnerSubmit()
}

// withPayment does the same after a payment, and passes on the result if the
// method has one.
func withPayment(place uint64, method bytes, n uint64, cost uint64) {
	sender, id, back := spending(), contract(place), last()
	InnerBegin(pay)
	InnerSet(Amount, cost)
	InnerSet(Receiver, dao.Home(id))
	InnerSet(Sender, sender)
	InnerFee(0)
	InnerNext(appl)
	InnerSet(RekeyTo, back)
	InnerSet(ApplicationID, id)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, method)
	for i := range n - 2 {
		InnerAppend(ApplicationArgs, txn.ApplicationArgs[i+3])
	}
	InnerFee(0)
	InnerSubmit()
	if method == Selector("initMeta(pay,address,bool,uint64,uint64,uint64)uint64") || method == Selector("registerRefType(pay,string,byte[])uint64") {
		result := inner.Answer(InnerField(1, LastLog))
		Assert(len(result) == 8, "length of the result")
		arg.Return(result)
	}
}

// CommitStakingImpact asks for the deposit first. The second revision has it.
func CommitStakingImpact() {
	n := form(word + flag + word + flag)
	sender := spending()
	itxn.Submit(itxn.ApplicationCall{ApplicationID: contract(impact), Sender: sender,
		ApplicationArgs: []bytes{Selector("stakingImpactCost(address)uint64"), AddressBytes(sender)}, Fee: 0})
	cost := inner.Answer(InnerField(0, LastLog))
	Assert(len(cost) == 8, "length of the result")
	withPayment(impact, Selector("commitStakingImpact(pay,uint64,bool)void"), n, Btoi(cost))
}

// withTip does it after a payment and a fee in the asset of the platform.
func withTip(method bytes, n uint64, cost uint64, fee uint64) {
	sender, id := spending(), contract(posts)
	tipped(sender, id, dao.Home(id), method, n, cost, dao.Listed(Akita, assets, 0), dao.Listed(Akita, fees, fee))
}

func tipped(sender address, id uint64, home address, method bytes, n uint64, cost uint64, coin uint64, tip uint64) {
	back := last()
	InnerBegin(pay)
	InnerSet(Amount, cost)
	InnerSet(Receiver, home)
	InnerSet(Sender, sender)
	InnerFee(0)
	InnerNext(axfer)
	InnerSet(AssetReceiver, home)
	InnerSet(AssetAmount, tip)
	InnerSet(XferAsset, coin)
	InnerSet(Sender, sender)
	InnerFee(0)
	InnerNext(appl)
	InnerSet(RekeyTo, back)
	InnerSet(ApplicationID, id)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, method)
	for i := range n - 2 {
		InnerAppend(ApplicationArgs, txn.ApplicationArgs[i+3])
	}
	InnerFee(0)
	InnerSubmit()
}

const mustCheck = "mustCheck(address,uint64,byte[][])void"

// withGate also asks the gate of the post, with the argument at place skip. The
// contract does not get that one.
func withGate(guard uint64, method bytes, n uint64, skip uint64, cost uint64, gate uint64) {
	all := accounts()
	sender, id, back := AsAddress(all[64:96]), contract(posts), last()
	home, coin, tip := dao.Home(id), dao.Listed(Akita, assets, 0), dao.Listed(Akita, fees, reactFee)
	InnerBegin(pay)
	InnerSet(Amount, cost)
	InnerSet(Receiver, home)
	InnerSet(Sender, sender)
	InnerFee(0)
	InnerNext(axfer)
	InnerSet(AssetReceiver, home)
	InnerSet(AssetAmount, tip)
	InnerSet(XferAsset, coin)
	InnerSet(Sender, sender)
	InnerFee(0)
	InnerNext(appl)
	InnerSet(ApplicationID, guard)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, Selector(mustCheck))
	InnerAppend(ApplicationArgs, all[32:64])
	InnerAppend(ApplicationArgs, Itob(gate))
	InnerAppend(ApplicationArgs, txn.ApplicationArgs[skip])
	InnerFee(0)
	InnerNext(appl)
	InnerSet(RekeyTo, back)
	InnerSet(ApplicationID, id)
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, method)
	for i := range n - 2 {
		if i+3 != skip {
			InnerAppend(ApplicationArgs, txn.ApplicationArgs[i+3])
		}
	}
	InnerFee(0)
	InnerSubmit()
}

// ask calls a method of the social contract for the sender. The second argument
// can be empty: then the method has only one.
func ask(sender address, method bytes, first bytes, second bytes) bytes {
	InnerBegin(appl)
	InnerSet(ApplicationID, contract(posts))
	InnerSet(Sender, sender)
	InnerAppend(ApplicationArgs, method)
	InnerAppend(ApplicationArgs, first)
	if second != "" {
		InnerAppend(ApplicationArgs, second)
	}
	InnerFee(0)
	InnerSubmit()
	return inner.Answer(InnerField(0, LastLog))
}

// says asks for a bool.
func says(sender address, method bytes, first bytes, second bytes) bool {
	answer := ask(sender, method, first, second)
	Assert(len(answer) == 1, "length of the result")
	return GetBit(answer, 0) != 0
}

// getPost is a post: its author, two numbers of which the second is its gate,
// and others, and at last what it is about.
func getPost(sender address, key bytes) bytes {
	post := ask(sender, Selector("getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"), key, "")
	Assert(ExtractUint16(post, 75) == 77, "place of the reference")
	Assert(ExtractUint16(post, 77)+79 == len(post), "length of the reference")
	return post
}

func getMeta(sender address, user bytes) bytes {
	meta := ask(sender, Selector("getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"), user, "")
	Assert(len(meta) == 74, "length of the result")
	return meta
}

// amended is what the post in the fourth argument is about.
func amended(lender bytes) bytes {
	return getPost(AsAddress(lender), txn.ApplicationArgs[4])[79:][:32]
}

// about looks at a post, or at what somebody reacts to: the deposit if the
// contract does not know it yet, its author, his wallet, and its gate.
func about(lender bytes, ref bytes, kind uint64) (uint64, address, uint64, uint64) {
	Assert(len(ref) == 32, "length of the reference")
	sender := AsAddress(lender)
	cost, author, home, gate := 0, Zero(), 0, 0
	if kind == aPost || says(sender, Selector("getPostExists(byte[32])bool"), ref, "") {
		post := getPost(sender, ref)
		author, gate = AsAddress(post[:32]), ExtractUint64(post, 40)
	} else {
		cost = postCost
		author = authorOf(ref, kind)
	}
	if says(sender, Selector("getMetaExists(address)bool"), AddressBytes(author), "") {
		home = ExtractUint64(getMeta(sender, AddressBytes(author)), 1)
	}
	return cost, author, home, gate
}

// replyCost adds what a fee for the author costs. It also returns the gate.
func replyCost(lender bytes, ref bytes, kind uint64) (uint64, uint64) {
	cost, author, home, gate := about(lender, ref, kind)
	return cost + tipCost(Akita, author, home), gate
}

// reactionBoxes is the deposit for a reaction, the first of its kind or not.
func reactionBoxes(lender bytes) uint64 {
	ref := arg.Text(3)
	Assert(len(ref) == 32, "length of the reference")
	if says(AsAddress(lender), Selector("getReactionExists(byte[32],uint64)bool"), ref, txn.ApplicationArgs[5]) {
		return reactedCost
	}
	return reactionCost + reactedCost
}

// voteDeposit is the deposit for a vote. Only a vote for something pays its
// author.
func voteDeposit(ref bytes, kind uint64, up bool) uint64 {
	cost, author, home, _ := about(lent(), keyOf(ref, kind), kind)
	if up {
		cost += tipCost(Akita, author, home)
	}
	return cost + voteCost
}

// keyOf is the key of what a vote is about. The contract knows whether there is
// such a kind.
func keyOf(ref bytes, kind uint64) bytes {
	switch kind {
	case aPost, aUser:
		Assert(len(ref) == 32, badLength)
		return ref
	case anAsset:
		Assert(len(ref) == 8, badLength)
		total, found := AssetParam(Btoi(ref), AssetTotal)
		Assert(found, "asset exists")
		Assert(total != 0, noAsset)
	case aProgram:
		Assert(len(ref) == 8, badLength)
		code, found := AppParam(Btoi(ref), AppApprovalProgram)
		Assert(found, "application exists")
		Assert(len(code) > 0, noApp)
	default:
		return Hash(sha256, Itob(kind)+ref)
	}
	return ref + Encode([24]byte{})
}

// editVote pays only if the vote changes, and the author only for a vote that
// is now for the post.
func editVote(n uint64) {
	sender, ref := spending(), txn.ApplicationArgs[3]
	vote := ask(sender, Selector("getVote(address,byte[32])(uint64,bool)"), AddressBytes(sender), ref)
	Assert(len(vote) == 9, "length of the result")
	id := contract(posts)
	home := dao.Home(id)
	cost, tip, coin := 0, 0, dao.Listed(Akita, assets, 0)
	if arg.Flag(4) {
		tip = dao.Listed(Akita, fees, reactFee)
		if GetBit(vote, 64) == 0 {
			_, author, place, _ := about(AddressBytes(sender), ref, aPost)
			cost = tipCost(Akita, author, place)
		}
	}
	tipped(sender, id, home, Selector("editVote(pay,axfer,byte[32],bool)void"), n, cost, coin, tip)
}

// gatedFollow follows somebody with a gate.
func gatedFollow() {
	all := accounts()
	sender, gate, id, back := AsAddress(all[64:96]), guardian(), contract(graph), last()
	rule := getMeta(sender, txn.ApplicationArgs[3])[50:58]
	itxn.Submit(
		itxn.Payment{Amount: followCost, Receiver: dao.Home(id), Sender: sender, Fee: 0},
		itxn.ApplicationCall{ApplicationID: gate, Sender: sender,
			ApplicationArgs: []bytes{Selector(mustCheck), all[32:64], rule, txn.ApplicationArgs[4]}, Fee: 0},
		itxn.ApplicationCall{RekeyTo: back, ApplicationID: id, Sender: sender,
			ApplicationArgs: []bytes{Selector("gatedFollow(pay,appl,address)void"), txn.ApplicationArgs[3]}, Fee: 0},
	)
}

func kindDeposit(name bytes, schema bytes) uint64 {
	return kindCost + perByte*(len(name)+len(schema))
}

// deposits has the deposits of all boxes: a follower, a block, a post, a vote
// and the list of votes, a reaction and the list of them, a profile, a
// moderator, a ban, an action, and a kind of reference.
func deposits(content bytes, name bytes, schema bytes) bytes {
	return Itob(followCost) + Itob(blockCost) + Itob(postCost+perByte*len(content)) + Itob(voteCost) + Itob(voteCost) + Itob(reactionCost) + Itob(reactedCost) +
		Itob(metaCost) + Itob(moderatorCost) + Itob(moderatorCost) + Itob(actionCost) + Itob(kindDeposit(name, schema))
}

// payWallDeposit takes two lists of (uint8,uint64,uint64), the ways to pay for
// people and for programs.
func payWallDeposit(wall bytes) uint64 {
	Assert(ExtractUint16(wall, 0) == 4, "place of the first list")
	first := ExtractUint16(wall, 4)
	second := first*17 + 6
	Assert(ExtractUint16(wall, 2) == second, "place of the second list")
	count := ExtractUint16(wall, second)
	Assert(second+2+count*17 == len(wall), "length of the lists")
	return payWallCost + payOptionCost*(first+count)
}

// authorOf is who gets the fee for what is not a post.
func authorOf(ref bytes, kind uint64) address {
	switch kind {
	case aUser:
		return AsAddress(ref)
	case anAsset:
		creator, found := AssetParam(ExtractUint64(ref, 0), AssetCreator)
		Assert(found, "asset exists")
		return creator
	case aProgram:
		creator, found := AppParam(ExtractUint64(ref, 0), AppCreator)
		Assert(found, "application exists")
		return creator
	}
	return Zero()
}

// tipCost is what the contract needs to opt an account in to the asset of the
// platform, if its wallet lets it do that. Otherwise the fee goes elsewhere.
func tipCost(akita uint64, author address, home uint64) uint64 {
	_, joined := Holding(author, dao.Listed(akita, assets, 0), AssetBalance)
	if joined || home == 0 {
		return 0
	}
	itxn.Submit(itxn.ApplicationCall{ApplicationID: home,
		ApplicationArgs: []bytes{Selector("arc58_canCall(uint64,uint64,address,string,byte[4])bool"),
			Itob(dao.Listed(akita, dao.Plugins, 0)), Itob(1), AddressBytes(Zero()), "\x00\x00",
			Selector("optIn(uint64,bool,uint64[],pay)void")}, Fee: 0})
	answer := inner.Answer(InnerField(0, LastLog))
	Assert(len(answer) == 1, "length of the result")
	if GetBit(answer, 0) == 0 {
		return 0
	}
	return global.AssetOptInMinBalance
}
