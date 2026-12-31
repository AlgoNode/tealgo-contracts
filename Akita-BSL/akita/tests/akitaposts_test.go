//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

// The two releases of AkitaSocial.
var postsDigests = map[int]string{
	1: "f856de04c19345e8e7668fe45f40fdfadf1861f6dbfd04418abdfcc932cdb006",
	2: "77c643ca5845dc6b058861e42ff19878408fc6b31f8e3b9772d1c1dbb713856f",
}

const (
	postsInit         = "init()void"
	postsEditVote     = "editVote(pay,axfer,byte[32],bool)void"
	postsUnreact      = "deleteReaction(byte[32],uint64)void"
	postsInitMeta     = "initMeta(pay,address,bool,uint64,uint64,uint64)uint64"
	postsPayWall      = "createPayWall(pay,((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"
	postsUpdateMeta   = "updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void"
	postsFollowers    = "updateFollowerMeta(address,uint64,uint64)void"
	postsRegister     = "registerRefType(pay,string,byte[])uint64"
	postsMetaExists   = "getMetaExists(address)bool"
	postsMeta         = "getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"
	postsExists       = "getPostExists(byte[32])bool"
	postsVote         = "getVote(address,byte[32])(uint64,bool)"
	postsVotes        = "getVotes((address,byte[32])[])(uint64,bool)[]"
	postsReacted      = "getReactionExists(byte[32],uint64)bool"
	postsIsBanned     = "isBanned(address)bool"
	postsSocialImpact = "getUserSocialImpact(address)uint64"
	postsInputs       = "getSocialImpactInputs(address)(bool,uint64,uint64,uint64,bool)"

	impactOutside = "getUserImpactWithoutSocial(address)uint64"
	impactGiven   = "getUserImpactWithInputs(address,(bool,uint64,uint64,uint64,bool))uint64"
	impactCached  = "cacheMeta(address,uint64,uint64,uint64)uint64"
	earlyCanCall  = "arc58_canCall(uint64,bool,address,string,byte[4])bool"
)

// akitaPosts is a social contract in the world of the subscriptions. The coin is
// AKTA. Alice writes, and Bob and the signer of the DAO have written. The signer
// has no AKTA, but a wallet that belongs to Bob. The owner is a machine, and the
// stranger is not registered.
type akitaPosts struct {
	*akitaSubs
	graph, scorer, moderation basics.AppIndex
	bots                      basics.AppIndex // an application to write about
	tip                       uint64          // for an answer
}

func newPosts(w *world, release int) *akitaPosts {
	x := &akitaPosts{akitaSubs: newSubs(w, release)}
	if release == 1 {
		x.schemaOf = basics.StateSchema{NumUint: 3, NumByteSlice: 1}
	}
	x.w0(func() {
		x.graph, x.scorer, x.moderation, x.bots = x.stand("graph"), x.stand("scorer"), x.stand("moderation"), x.stand("bots")
	})
	x.owns(socBob, x.addrs[socOwner], x.coin, 1_000_000_000)
	x.owns(socStranger, x.addrs[socOwner], x.coin, 1_000_000_000)
	x.sign(x.graph)
	x.sign(x.moderation)
	x.set(x.dao, "pal", x.pal())
	x.set(x.dao, "sal", x.sal())
	x.tip = 4_000
	if release == 1 {
		x.tip = 60_000 // more than the numbers of the two percentages
	}
	x.set(x.dao, "social_fees", x.socialFees())
	x.set(x.dao, "akita_assets", words(uint64(x.coin), 9))
	x.friendly()
	return x
}

func (x *akitaPosts) pal() []byte {
	return words(uint64(x.plugin), uint64(x.plugin), uint64(x.plugin), 4)
}
func (x *akitaPosts) sal() []byte {
	return words(9, uint64(x.graph), uint64(x.scorer), uint64(x.moderation), 5)
}

// socialFees are the fee for a post and for an answer, and the least and most for
// the escrow.
func (x *akitaPosts) socialFees() []byte { return words(5_000, x.tip, 10_000, 50_000) }

func (x *akitaPosts) userImpact() string {
	if x.rel == 1 {
		return impactOutside
	}
	return impactGiven
}

func (x *akitaPosts) canCall() string {
	if x.rel == 1 {
		return earlyCanCall
	}
	return socMayCall
}

// friendly has nobody banned or blocked.
func (x *akitaPosts) friendly() {
	x.t.Helper()
	x.answers(x.moderation, postsIsBanned, []byte(ok4+"\x00"))
	x.answers(x.graph, graphBlocked, []byte(ok4+"\x00"))
	x.answers(x.scorer, x.userImpact(), []byte(ok4+string(word(101))))
	x.answers(x.scorer, impactCached, []byte(ok4+string(word(12))))
	x.answers(x.account, x.canCall(), []byte(ok4+"\x80"))
}

// signed completes a signature that the two releases write in another way.
func (x *akitaPosts) signed(name string) string {
	flags, about := ",uint64", ",byte[],uint64"
	if x.rel == 1 {
		flags, about = "", ",byte[],uint8"
	}
	switch name {
	case "post":
		return "post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64" + flags + ")void"
	case "editPost":
		return "editPost(pay,axfer,byte[36],byte[32]" + flags + ")void"
	case "gatedReply":
		return "gatedReply(pay,axfer,appl,uint64,byte[24],byte[36]" + about + ",uint64,bool,uint64" + flags + ")void"
	case "reply":
		return "reply(pay,axfer,uint64,byte[24],byte[36]" + about + ",uint64,bool,uint64" + flags + ")void"
	case "gatedEditReply":
		return "gatedEditReply(pay,axfer,appl,byte[36],byte[32]" + flags + ")void"
	case "editReply":
		return "editReply(pay,axfer,byte[36],byte[32]" + flags + ")void"
	case "vote":
		return "vote(pay,axfer" + about + ",bool)void"
	case "gatedReact":
		return "gatedReact(pay,axfer,appl" + about + ",uint64)void"
	case "react":
		return "react(pay,axfer" + about + ",uint64)void"
	case "getPost":
		if x.rel == 1 {
			return "getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,byte[])"
		}
		return "getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"
	case "moderate":
		if x.rel == 1 {
			return "setPostFlag(byte[32],bool)void"
		}
		return "setPostModeration(byte[32],bool,uint64)void"
	case "mbr":
		if x.rel == 1 {
			return "mbr(byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
		}
		return socMBR
	case "create":
		return x.signature("create")
	}
	panic(name)
}

func fill(b byte, n int) []byte { return slices.Repeat([]byte{b}, n) }

// What there is before a test. A post has the same byte 32 times as its name.
var (
	postBob        = fill(1, 32) // by Bob
	postSigner     = fill(2, 32) // by the signer, who has no AKTA but a wallet
	postNobody     = fill(3, 32) // by the zero address
	postAlice      = fill(4, 32)
	replyAlice     = fill(5, 32) // to the post of Bob
	postAmended    = fill(6, 32) // by Alice, with an edit
	postGated      = fill(7, 32) // by Bob
	replyGated     = fill(8, 32) // by Alice, to that
	editAlice      = fill(9, 32) // an edit of a post
	editReplyAlice = fill(10, 32)
	postNew        = fill(11, 32) // not there
	postStranger   = fill(12, 32) // by somebody without an entry
	replyLost      = fill(13, 32) // by Alice, to a post that is not there
	replyShort     = fill(14, 32) // by Alice, without the name of the other post
	postOdd        = fill(15, 32) // by Alice, of a kind that is none
	replyAmended   = fill(16, 32) // by Alice, to the post of Bob, with an edit
	webPage        = []byte("https://example.org/page")
	theCID         = fill('c', 36)
)

type aPost struct {
	by           basics.Address
	at, gate     uint64
	use          bool
	wall         uint64
	against      byte
	kind         byte
	flags, moder uint64
	content      []byte
}

func onOff(on bool) byte {
	if on {
		return 0x80
	}
	return 0
}

func (x *akitaPosts) row(p aPost) []byte {
	out := slices.Concat(p.by[:], words(p.at, p.gate), []byte{onOff(p.use)}, word(p.wall), []byte{p.against, p.kind})
	if x.rel == 2 {
		out = append(out, words(p.flags, p.moder)...)
	}
	n := len(out) + 2
	return slices.Concat(out, []byte{byte(n >> 8), byte(n)}, dynamic(p.content))
}

// about is what a method takes for a kind of things: 1 to 4, and 5 for a page
// outside of the network.
func (x *akitaPosts) about(kind uint64) []byte {
	if x.rel == 1 {
		return []byte{byte(kind * 10)}
	}
	return word(kind)
}

func (x *akitaPosts) outsideKey(reference []byte) []byte {
	data := reference
	if x.rel == 2 {
		data = slices.Concat(word(5), reference)
	}
	sum := sha256.Sum256(data)
	return sum[:]
}

func postWide(id uint64) []byte { return append(word(id), make([]byte, 24)...) }

func (x *akitaPosts) meta(wallet, streak, start, last uint64, automated byte, gate, wall uint64) []byte {
	return slices.Concat([]byte{0x80}, words(wallet, streak, start, last, 3, 4), []byte{automated}, words(0, gate, wall))
}

func postVoteBox(prefix string, who basics.Address, ref []byte) string {
	return prefix + string(who[:16]) + string(ref[:16])
}

func (x *akitaPosts) boxesOf() map[string][]byte {
	alice, bob, carol, signer, owner := x.addrs[socAlice], x.addrs[socBob], x.addrs[socCarol], x.addrs[socSigner], x.addrs[socOwner]
	now := x.began
	reply := slices.Concat(theCID, postBob)
	boxes := map[string][]byte{
		"m" + string(alice[:]):  x.meta(0, 4, now-10*oneDay-500, now-oneDay-100, 0, 0, 1),
		"m" + string(bob[:]):    x.meta(uint64(x.account), 61, now-900*oneDay, now-5*oneDay, 0, 0, 0),
		"m" + string(carol[:]):  x.meta(uint64(x.account), 1, now-100, now-100, 0, subsGate, 9),
		"m" + string(signer[:]): x.meta(uint64(x.account), 30, now-400*oneDay, now-50, 0, 0, 0),
		"m" + string(owner[:]):  x.meta(0, 2, now-3*oneDay, now-oneDay, 0x80, 0, 1),
		"w" + string(word(1)):   payWall(1, 0),
		"w" + string(word(2)):   payWall(0, 1),

		"p" + string(postBob):        x.row(aPost{by: bob, at: now - 90, content: theCID}),
		"p" + string(postSigner):     x.row(aPost{by: signer, at: now - 90, content: theCID}),
		"p" + string(postNobody):     x.row(aPost{at: now - 90}),
		"p" + string(postAlice):      x.row(aPost{by: alice, at: now - 90, gate: 5, use: true, wall: 2, flags: 3, moder: 4, content: theCID}),
		"p" + string(replyAlice):     x.row(aPost{by: alice, at: now - 90, kind: 1, content: reply}),
		"p" + string(postAmended):    x.row(aPost{by: alice, at: now - 90, content: slices.Concat(theCID, []byte("a"), postNew)}),
		"p" + string(postGated):      x.row(aPost{by: bob, at: now - 90, gate: subsGate, content: theCID}),
		"p" + string(replyGated):     x.row(aPost{by: alice, at: now - 90, kind: 1, content: slices.Concat(theCID, postGated)}),
		"p" + string(editAlice):      x.row(aPost{by: alice, at: now - 90, kind: 2, content: slices.Concat(theCID, postNew)}),
		"p" + string(editReplyAlice): x.row(aPost{by: alice, at: now - 90, kind: 3, use: true, wall: 1, content: slices.Concat(reply, postNew)}),
		"p" + string(postStranger):   x.row(aPost{by: x.addrs[socStranger], at: now - 90, content: theCID}),
		"p" + string(replyAmended):   x.row(aPost{by: alice, at: now - 90, kind: 1, content: slices.Concat(theCID, postBob, []byte("a"), postNew)}),
		"p" + string(replyLost):      x.row(aPost{by: alice, at: now - 90, kind: 1, content: slices.Concat(theCID, postNew)}),
		"p" + string(replyShort):     x.row(aPost{by: alice, at: now - 90, kind: 1, content: theCID}),
		"p" + string(postOdd):        x.row(aPost{by: alice, at: now - 90, kind: 7, content: theCID}),

		"p" + string(bob[:]):                                              x.row(aPost{by: bob, at: now - 90}),
		"p" + string(postWide(uint64(x.prize))):                           x.row(aPost{by: x.addrs[socOwner], at: now - 90}),
		"p" + string(postWide(uint64(x.bots))):                            x.row(aPost{by: x.addrs[socOwner], at: now - 90}),
		"p" + string(x.outsideKey(webPage)):                               x.row(aPost{at: now - 90}),
		"v" + string(postBob):                                             append(word(100), 0),
		"v" + string(postGated):                                           append(word(0), 0x80),
		"v" + string(postSigner):                                          append(word(50), 0x80),
		"v" + string(alice[:]):                                            append(word(70_000), 0x80),
		"v" + string(bob[:]):                                              append(word(300_000), 0),
		postVoteBox("o", alice, postSigner):                               append(word(7), 0x80),
		postVoteBox("o", carol, postGated):                                append(word(9), 0),
		"r" + string(postBob) + string(word(uint64(x.prize))):             word(2),
		"r" + string(postGated) + string(word(uint64(x.coin))):            word(1),
		postVoteBox("e", carol, postBob) + string(word(uint64(x.prize))):  {},
		postVoteBox("e", alice, postGated) + string(word(uint64(x.coin))): {},
	}
	if x.rel == 2 {
		boxes["t"+string(word(5))] = slices.Concat([]byte{0, 4, 0, 9}, dynamic([]byte("url")), dynamic([]byte("text")))
	}
	return boxes
}

const oneDay = 86_400

func (x *akitaPosts) ready(dao any) { x.placed(dao, x.config(uint64(x.escrow)), nil) }

func (x *akitaPosts) placed(dao, config any, change map[string][]byte) {
	x.t.Helper()
	x.placedWith(dao, config, change, true)
}

func (x *akitaPosts) placedWith(dao, config any, change map[string][]byte, joins bool) {
	x.t.Helper()
	state := map[string]any{"version": []byte("1"), "akita_escrow": config, "paywall_id": uint64(3)}
	if x.rel == 2 {
		state["ref_type_counter"] = uint64(5)
	}
	if dao != nil {
		state["akita_dao"] = dao
	}
	x.began = x.now()
	boxes := x.boxesOf()
	for name, value := range change {
		if value == nil {
			delete(boxes, name)
		} else {
			boxes[name] = value
		}
	}
	x.before = func() {
		if !joins {
			return
		}
		open := x.app(socOwner, "")
		open.ApplicationArgs, open.Accounts, open.Fee.Raw = [][]byte{{1}}, []basics.Address{x.addrs[socSigner]}, 2000
		x.must("setup.rekey", open)
		x.rekeyed[x.id.Address()] = socSigner
		join := x.transfer(socOwner, x.id.Address(), x.coin, 0)
		join.Sender = x.id.Address()
		x.must("setup.join", join)
		x.must("setup.give", x.transfer(socOwner, x.id.Address(), x.coin, 1_000_000))
		join = x.transfer(socOwner, x.id.Address(), x.prize, 0)
		join.Sender = x.id.Address()
		x.must("setup.join", join)
		x.release(x.id, x.id.Address())
	}
	x.place(state, boxes)
	x.before = nil
}

// group puts empty calls in front that name what the last call uses.
func (x *akitaPosts) group(boxes []string, calls ...tx.Transaction) []tx.Transaction {
	apps, holders := x.app(socStranger, method(socOpUp)), x.app(socStranger, method(socOpUp))
	apps.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.plugin, x.registry, x.account, x.graph, x.scorer, x.moderation}
	holders.ForeignApps = []basics.AppIndex{x.rewards, x.escrow}
	holders.ForeignAssets = []basics.AssetIndex{x.coin, x.prize}
	holders.Accounts = []basics.Address{x.addrs[socBob], x.addrs[socSigner], x.addrs[socStranger], x.addrs[socAlice]}
	out := []tx.Transaction{apps, holders}
	for part := range slices.Chunk(boxes, 8) {
		a := x.app(socStranger, method(socOpUp))
		for _, name := range part {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(name)})
		}
		out = append(out, a)
	}
	return append(out, calls...)
}

func (x *akitaPosts) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignAssets = []basics.AssetIndex{x.prize, x.coin, x.bare}
	a.Fee.Raw = 25_000
	return a
}

func (x *akitaPosts) shared(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.account}
	return a
}

// flags is the argument that only the second release has.
func (x *akitaPosts) flags(args [][]byte) [][]byte {
	if x.rel == 2 {
		return append(args, word(6))
	}
	return args
}

var postsNonce = fill('n', 24)

// newKey is the name of a new post.
func (x *akitaPosts) newKey(from int, at uint64) []byte {
	sum := sha256.Sum256(slices.Concat(x.addrs[from][:], word(at), postsNonce))
	return sum[:]
}

func (x *akitaPosts) editKey(from int, edited []byte) []byte {
	sum := sha256.Sum256(slices.Concat(x.addrs[from][:], edited, theCID))
	return sum[:]
}

// writes are the boxes of a new post or a vote, and those that tell the impact of
// two users.
func (x *akitaPosts) writes(from int, creator basics.Address, key []byte, more ...string) []string {
	who := x.addrs[from]
	list := append([]string{"m" + string(who[:]), "v" + string(who[:]), "p" + string(key), "v" + string(key), postVoteBox("o", who, key)}, more...)
	for _, name := range []string{"m" + string(creator[:]), "v" + string(creator[:])} {
		if !slices.Contains(list, name) {
			list = append(list, name)
		}
	}
	return list
}

// deposit is what a new post costs without a tip.
func (x *akitaPosts) deposit(from int) uint64 {
	cost := uint64(46_500 + 400*36 + 19_300 + 19_300)
	if x.rel == 1 {
		cost -= 6_400
	}
	return cost + x.referral(from, x.coin)
}

type wallTerms struct {
	gate uint64
	use  bool
	wall uint64
}

func (o wallTerms) args() [][]byte { return [][]byte{word(o.gate), {onOff(o.use)}, word(o.wall)} }

func (x *akitaPosts) tips(from int, amount uint64) tx.Transaction {
	return x.transfer(from, x.id.Address(), x.coin, amount)
}

func (x *akitaPosts) posts(from int, paid, at uint64, o wallTerms) []tx.Transaction {
	args := x.flags(append([][]byte{word(at), postsNonce, theCID}, o.args()...))
	return x.group(x.writes(from, x.addrs[from], x.newKey(from, at), "w"+string(word(o.wall)), "w"+string(word(1)), "w"+string(word(9))),
		x.pay(from, paid), x.tips(from, 5_000), x.call(from, x.signed("post"), args...))
}

func (x *akitaPosts) edits(from int, paid uint64, edited []byte) []tx.Transaction {
	return x.group(x.writes(from, x.addrs[from], x.editKey(from, edited), "p"+string(edited), "w"+string(word(1)), "w"+string(word(2))),
		x.pay(from, paid), x.tips(from, 5_000), x.call(from, x.signed("editPost"), x.flags([][]byte{theCID, edited})...))
}

// thing is something to answer: the reference, its kind, the name of the post and
// its creator.
type thing struct {
	reference []byte
	kind      uint64
	key       []byte
	by        basics.Address
	gate      uint64
}

func (x *akitaPosts) things() []thing {
	bob, signer, owner, none := x.addrs[socBob], x.addrs[socSigner], x.addrs[socOwner], basics.Address{}
	return []thing{
		{postBob, 1, postBob, bob, 0}, {postSigner, 1, postSigner, signer, 0}, {postNobody, 1, postNobody, none, 0},
		{postGated, 1, postGated, bob, subsGate}, {word(uint64(x.prize)), 2, postWide(uint64(x.prize)), owner, 0},
		{bob[:], 3, bob[:], bob, 0}, {word(uint64(x.bots)), 4, postWide(uint64(x.bots)), owner, 0}, {webPage, 5, x.outsideKey(webPage), none, 0},
		{postStranger, 1, postStranger, x.addrs[socStranger], 0}, {postAlice, 1, postAlice, x.addrs[socAlice], 5},
	}
}

func (x *akitaPosts) replies(from int, paid, at uint64, to thing, o wallTerms) []tx.Transaction {
	args := x.flags(append([][]byte{word(at), postsNonce, theCID, dynamic(to.reference), x.about(to.kind)}, o.args()...))
	boxes := x.writes(from, to.by, x.newKey(from, at), "p"+string(to.key), "t"+string(word(to.kind)))
	if to.gate != 0 {
		return x.group(boxes, x.pay(from, paid), x.tips(from, x.tip), x.checked(x.addrs[from], to.gate), x.call(from, x.signed("gatedReply"), args...))
	}
	return x.group(boxes, x.pay(from, paid), x.tips(from, x.tip), x.call(from, x.signed("reply"), args...))
}

// editsReply edits a reply to a post of Bob, with a gate or not.
func (x *akitaPosts) editsReply(from int, paid uint64, edited, parent []byte, gated bool) []tx.Transaction {
	boxes := x.writes(from, x.addrs[socBob], x.editKey(from, edited), "p"+string(edited), "p"+string(parent))
	args := x.flags([][]byte{theCID, edited})
	if gated {
		return x.group(boxes, x.pay(from, paid), x.tips(from, x.tip), x.checked(x.addrs[from], subsGate), x.call(from, x.signed("gatedEditReply"), args...))
	}
	return x.group(boxes, x.pay(from, paid), x.tips(from, x.tip), x.call(from, x.signed("editReply"), args...))
}

func (x *akitaPosts) votes(from int, paid uint64, to thing, up bool) []tx.Transaction {
	return x.group(x.writes(from, to.by, to.key, "t"+string(word(to.kind))), x.pay(from, paid), x.tips(from, x.tip),
		x.call(from, x.signed("vote"), dynamic(to.reference), x.about(to.kind), []byte{onOff(up)}))
}

func (x *akitaPosts) editsVote(from int, paid uint64, key []byte, by basics.Address, flip bool) []tx.Transaction {
	return x.group(x.writes(from, by, key), x.pay(from, paid), x.tips(from, x.tip), x.call(from, postsEditVote, key, []byte{onOff(flip)}))
}

func (x *akitaPosts) reactBoxes(from int, to thing, nft uint64) []string {
	who := x.addrs[from]
	list := []string{"p" + string(to.key), "m" + string(who[:]), "r" + string(to.key) + string(word(nft)), postVoteBox("e", who, to.key) + string(word(nft)), "t" + string(word(to.kind)), "v" + string(to.by[:])}
	if to.by != who {
		list = append(list, "m"+string(to.by[:]))
	}
	return list
}

func (x *akitaPosts) reacts(from int, paid uint64, to thing, nft uint64) []tx.Transaction {
	args := [][]byte{dynamic(to.reference), x.about(to.kind), word(nft)}
	if to.gate != 0 {
		return x.group(x.reactBoxes(from, to, nft), x.pay(from, paid), x.tips(from, x.tip), x.checked(x.addrs[from], to.gate), x.call(from, x.signed("gatedReact"), args...))
	}
	return x.group(x.reactBoxes(from, to, nft), x.pay(from, paid), x.tips(from, x.tip), x.call(from, x.signed("react"), args...))
}

func (x *akitaPosts) unreacts(from int, key []byte, nft uint64) []tx.Transaction {
	return x.group(x.reactBoxes(from, thing{key: key, by: x.addrs[socBob]}, nft), x.call(from, postsUnreact, key, word(nft)))
}

func (x *akitaPosts) registers(from int, paid uint64, user basics.Address, automated bool) []tx.Transaction {
	who := x.addrs[from]
	return x.group([]string{"m" + string(who[:]), "v" + string(who[:])}, x.pay(from, paid), x.call(from, postsInitMeta, user[:], []byte{onOff(automated)}, word(21), word(22), word(23)))
}

func (x *akitaPosts) changesMeta(from int, wall uint64) []tx.Transaction {
	who := x.addrs[from]
	return x.group([]string{"m" + string(who[:]), "w" + string(word(wall))}, x.call(from, postsUpdateMeta, word(31), word(32), word(33), word(34), word(35), word(wall)))
}

func (x *akitaPosts) builds(paid uint64, wall []byte, id uint64) []tx.Transaction {
	return x.group([]string{"w" + string(word(id))}, x.pay(socStranger, paid), x.call(socStranger, postsPayWall, wall))
}

func (x *akitaPosts) byApp(id basics.AppIndex, boxes []string, signature string, args ...[]byte) []tx.Transaction {
	a := x.call(socOwner, signature, args...)
	a.Sender = id.Address()
	return x.group(boxes, a)
}

func (x *akitaPosts) counts(who basics.Address) []tx.Transaction {
	return x.byApp(x.graph, []string{"m" + string(who[:])}, postsFollowers, who[:], word(71), word(72))
}

func (x *akitaPosts) moderates(key []byte, against bool) []tx.Transaction {
	args := [][]byte{key, {onOff(against)}}
	if x.rel == 2 {
		args = append(args, word(1<<40))
	}
	return x.byApp(x.moderation, []string{"p" + string(key)}, x.signed("moderate"), args...)
}

// adds is a new kind of things to write about, by the DAO.
func (x *akitaPosts) adds(paid uint64, name, schema string) []tx.Transaction {
	pay := x.pay(socOwner, paid)
	return x.group([]string{"t" + string(word(6))}, pay, x.byWallet(x.call(socOwner, postsRegister, dynamic([]byte(name)), dynamic([]byte(schema)))))
}

func (x *akitaPosts) looks(from int, name, signature string, args ...[]byte) []tx.Transaction {
	return x.group([]string{name}, x.call(from, signature, args...))
}

func (x *akitaPosts) views() [][]tx.Transaction {
	alice := x.addrs[socAlice]
	nft := uint64(x.prize)
	var pairs []byte
	boxes := []string{}
	for _, p := range []struct {
		who basics.Address
		key []byte
	}{{alice, postSigner}, {alice, postBob}, {x.addrs[socCarol], postGated}} {
		pairs = slices.Concat(pairs, p.who[:], p.key)
		boxes = append(boxes, postVoteBox("o", p.who, p.key))
	}
	list := [][]tx.Transaction{
		x.looks(socStranger, "m"+string(alice[:]), postsMetaExists, alice[:]),
		x.looks(socStranger, "m"+string(alice[:]), postsMeta, alice[:]),
		x.looks(socStranger, "p"+string(postBob), postsExists, postBob),
		x.looks(socStranger, "p"+string(postAlice), x.signed("getPost"), postAlice),
		x.looks(socStranger, postVoteBox("o", alice, postSigner), postsVote, alice[:], postSigner),
		x.group(boxes, x.call(socStranger, postsVotes, append([]byte{0, 3}, pairs...))),
		x.looks(socStranger, "r"+string(postBob)+string(word(nft)), postsReacted, postBob, word(nft)),
	}
	if x.rel == 1 {
		return append(list, x.group(nil, x.call(socStranger, postsIsBanned, alice[:])),
			x.group([]string{"m" + string(alice[:]), "v" + string(alice[:])}, x.call(socStranger, postsSocialImpact, alice[:])))
	}
	return append(list, x.group([]string{"m" + string(alice[:]), "v" + string(alice[:])}, x.call(socStranger, postsInputs, alice[:])))
}

// optInMBR is what the wallet of a creator without AKTA takes.
const optInMBR = 100_000

func (x *akitaPosts) everything() [][]tx.Transaction {
	now, bobs := x.now(), x.things()
	edit := x.deposit(socAlice) + 26_400
	list := [][]tx.Transaction{
		x.posts(socAlice, x.deposit(socAlice), now, wallTerms{8, false, 0}),
		x.posts(socCarol, x.deposit(socCarol), now-60, wallTerms{0, true, 2}),
		x.edits(socAlice, edit, postAlice),
		x.replies(socAlice, x.deposit(socAlice), now, bobs[0], wallTerms{}),
		x.replies(socCarol, x.deposit(socCarol)+optInMBR, now, bobs[1], wallTerms{0, true, 7}),
		x.replies(socAlice, x.deposit(socAlice), now, bobs[3], wallTerms{}),
		x.replies(socAlice, x.deposit(socAlice), now, bobs[7], wallTerms{}),
		x.editsReply(socAlice, edit, replyAlice, postBob, false),
		x.editsReply(socAlice, edit, replyGated, postGated, true),
		x.votes(socAlice, 19_300, bobs[0], true),
		x.votes(socCarol, 19_300, bobs[0], false),
		x.votes(socAlice, 19_300, bobs[4], true),
		x.editsVote(socAlice, 0, postSigner, x.addrs[socSigner], false),
		x.editsVote(socAlice, 0, postSigner, x.addrs[socSigner], true),
		x.reacts(socAlice, 18_900, bobs[0], uint64(x.prize)),
		x.reacts(socAlice, 41_000, bobs[5], uint64(x.prize)),
		x.reacts(socAlice, 18_900+22_100, bobs[3], uint64(x.prize)),
		x.unreacts(socAlice, postGated, uint64(x.coin)),
		x.registers(socStranger, 77_000, x.addrs[socCarol], false),
		x.registers(socStranger, 77_000, x.addrs[socStranger], true),
		x.changesMeta(socAlice, 2),
		x.builds(5_200+400*17*3, payWall(2, 1), 3),
		x.counts(x.addrs[socBob]),
		x.moderates(postBob, true),
		x.group(nil, x.call(socStranger, x.signed("mbr"), x.mbrArgs()...)),
		x.group(nil, x.call(socStranger, socPayMBR, payWall(1, 1))),
		x.group(nil, x.call(socStranger, socTipCheck, word(uint64(x.dao)), x.addrs[socSigner][:], word(uint64(x.account)))),
		{x.movesEscrow(5)},
		x.group(nil, x.call(socStranger, postsInit)),
	}
	if x.rel == 2 {
		list = append(list, x.adds(9_300+400*9, "name", "types"))
	}
	return append(list, x.views()...)
}

func (x *akitaPosts) mbrArgs() [][]byte {
	if x.rel == 1 {
		return [][]byte{dynamic([]byte("ref"))}
	}
	return [][]byte{dynamic([]byte("ref")), dynamic([]byte("name")), dynamic([]byte("schema"))}
}

func (x *akitaPosts) movesEscrow(id uint64) tx.Transaction {
	if x.rel == 1 {
		return x.byWallet(x.shared(socOwner, x.signature("escrow"), word(id)))
	}
	return x.byWallet(x.shared(socOwner, x.signature("escrow"), escrowConfig("other", id)))
}

func TestM1AkitaSocial1(t *testing.T) {
	socPilot(t, "social1", postsDigests[1], socEmpty, func(p *pilot) { postsScenarios(p, 1) })
}

func TestM1AkitaSocial2(t *testing.T) {
	socPilot(t, "social2", postsDigests[2], socEmpty, func(p *pilot) { postsScenarios(p, 2) })
}

func postsScenarios(p *pilot, release int) {
	run := func(name string, body func(x *akitaPosts)) {
		p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newPosts(w, release)) }, calm)
	}
	run("life", postsLife)
	run("create", postsCreate)
	for part := range 10 {
		run(fmt.Sprint("forms-", part), func(x *akitaPosts) {
			x.ready(uint64(x.dao))
			for i, group := range x.everything() {
				if i%10 == part {
					x.probe(group, raffleFixed(group)...)
					x.fees(group)
				}
			}
		})
	}
	run("common", func(x *akitaPosts) { x.ready(uint64(x.dao)); x.common(x.shared) })
	for part := range 3 {
		run(fmt.Sprint("lists-", part), func(x *akitaPosts) {
			x.ready(uint64(x.dao))
			sal, pal, aal, oal, fees := x.sal(), x.pal(), x.aal(), x.oal(), x.socialFees()
			x.stored(x.ready, x.everything, []map[string][]any{{
				"sal":          {sal, nil, uint64(3), []byte{}, sal[:15], sal[:16], sal[:23], sal[:24], sal[:31], sal[:32], words(1, 0, 0, 0), words(1, uint64(x.scorer), uint64(x.graph), 3)},
				"akita_assets": {words(uint64(x.coin), 9), nil, uint64(3), []byte{}, word(uint64(x.coin))[:7], word(uint64(x.coin)), words(0), words(uint64(x.prize)), words(1 << 40)},
			}, {
				"social_fees": {fees, nil, uint64(3), []byte{}, fees[:7], fees[:8], fees[:15], fees[:16], fees[:23], fees[:24], fees[:31], words(0, 0, 0, 0), words(5_000, x.tip, 50_000, 10_000), words(5_000, x.tip, 0, 100_001), words(5_000, x.tip, 100_000, 100_000), words(5_000, x.tip, 0, 1_000_000), words(1, 1, 1, 1), words(5_000, x.tip, 0, 0)},
				"wallet_fees": {words(1, 20_000, 3), nil, uint64(3), []byte{}, words(1, 0)[:15], words(1, 0), words(1, 1), words(1, 100_000), words(1, 100_001)},
			}, {
				"aal":            {aal, nil, uint64(3), []byte{}, aal[:15], aal[:16], aal[:47], aal[:48], words(1, 0, 3, 0, 5, 0)},
				"oal":            {oal, nil, uint64(3), []byte{}, oal[:31], oal[:32], words(1, 2, 3, 0)},
				"pal":            {pal, nil, uint64(3), []byte{}, pal[:7], pal[:8], pal[:15], pal[:16], words(0, 0, 3)},
				"wallet":         {uint64(x.wallet), nil, uint64(0), []byte("w"), uint64(x.plugin)},
				"revenue_splits": {[]byte("\x00\x03and three splits"), nil, uint64(3), []byte{}, []byte{0}, []byte{0, 0}, []byte{1, 0}},
			}}[part])
		})
	}
	run("absent", postsAbsent)
	run("answers", postsAnswers)
	run("payments", postsPayments)
	run("references", postsReferences)
	run("edits", postsEdits)
	run("walls", postsWalls)
	run("votes", postsVoting)
	run("reactions", postsReactions)
	run("users", postsUsers)
	run("streaks", postsStreaks)
	run("views", postsViews)
	run("tips", postsTips)
	run("init", postsBegin)
	if release == 2 {
		run("shared", func(x *akitaPosts) {
			x.ready(uint64(x.dao))
			x.set(x.dao, "pal", words(1, 2, uint64(x.plugin), 4, 5, 6))
			x.sharedMethods(func(from int, signature string, args ...[]byte) tx.Transaction {
				a := x.shared(from, signature, args...)
				a.Fee.Raw = 5000
				return a
			})
		})
	}
	for seed := range uint64(3) {
		run(fmt.Sprint("random-", seed), func(x *akitaPosts) { postsRandom(x, seed) })
	}
}

// postsLife goes through what users do and looks at payments and boxes.
func postsLife(x *akitaPosts) {
	x.ready(uint64(x.dao))
	bob, carol, alice, signer := x.addrs[socBob], x.addrs[socCarol], x.addrs[socAlice], x.addrs[socSigner]
	escrow, rewards := x.escrow.Address(), x.rewards.Address()
	x.answersFor(x.scorer, x.userImpact(), alice[:], []byte(ok4+string(word(40))))
	x.answersFor(x.scorer, x.userImpact(), bob[:], []byte(ok4+string(word(101))))
	rank := uint64(100) // of 1000
	if x.rel == 1 {
		rank += scoreOf(x.now(), 61, x.now()-900*oneDay, 300_000, false)
	}
	tax := x.tip * (50_000 - 40_000*rank/1000) / 100_000

	now := x.now()
	x.pays(x.posts(socAlice, x.deposit(socAlice), now, wallTerms{8, true, 0}), moved{escrow, x.coin, 5_000})
	key := x.newKey(socAlice, now)
	r := x.good(x.looks(socStranger, "p"+string(key), x.signed("getPost"), key)...)
	at := x.now() // of the look: the post was one block earlier
	got := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs[0]
	stored := be64([]byte(got[4+32:]))
	if want := string(x.row(aPost{by: alice, at: stored, gate: 8, use: true, flags: 6, content: theCID})); got[4:] != want || stored > at || stored < now {
		x.t.Fatalf("%s: stored %x, want %x", x.arm, got[4:], want)
	}
	x.pays(x.posts(socCarol, x.deposit(socCarol), x.now(), wallTerms{0, true, 2}),
		moved{rewards, 0, x.referral(socCarol, x.coin)}, moved{rewards, x.coin, 1_000}, moved{escrow, x.coin, 4_000})
	x.pays(x.replies(socAlice, x.deposit(socAlice), x.now(), x.things()[0], wallTerms{}), moved{escrow, x.coin, tax}, moved{bob, x.coin, x.tip - tax})
	x.pays(x.votes(socAlice, 19_300, x.things()[2], true), moved{escrow, x.coin, x.tip})
	x.pays(x.votes(socAlice, 19_300, x.things()[0], false), moved{escrow, x.coin, x.tip})
	weight := uint64(40)
	if x.rel == 1 { // nothing more, because of the votes against her
		weight += scoreOf(x.now(), 5, x.now()-10*oneDay, 70_000, true)
	}
	x.says(append(word(weight), 0), x.looks(socStranger, postVoteBox("o", alice, postBob), postsVote, alice[:], postBob)...)
	x.refuses("AVOT", x.votes(socAlice, 19_300, x.things()[0], true)...)
	x.refuses("SVOT", x.votes(socAlice, 19_300, x.things()[9], true)...)
	x.pays(x.editsVote(socAlice, 0, postBob, bob, false), moved{alice, 0, 19_300})
	x.refuses("NVOT", x.editsVote(socAlice, 0, postBob, bob, false)...)

	// The signer has no AKTA. His wallet joins it for him, and Bob gets the rest.
	direct := x.reacts(socAlice, 18_900+22_100+optInMBR, x.things()[1], uint64(x.prize))
	signerTax := x.taxFor(signer)
	x.pays(direct, moved{bob, 0, optInMBR}, moved{escrow, x.coin, signerTax}, moved{bob, x.coin, x.tip - signerTax})
	x.refuses("ARCT", direct...)
	x.pays(x.unreacts(socAlice, postSigner, uint64(x.prize)), moved{alice, 0, 18_900})
	x.refuses("ARCT", x.unreacts(socAlice, postSigner, uint64(x.prize))...)

	edit := x.deposit(socAlice) + 26_400
	x.good(x.edits(socAlice, edit, postAlice)...)
	x.refuses("EAMD", x.edits(socAlice, edit, postAlice)...)
	x.good(x.editsReply(socAlice, edit, replyAlice, postBob, false)...)
	x.good(x.editsReply(socAlice, edit, replyGated, postGated, true)...)
	x.good(x.moderates(postBob, true)...)
	x.good(x.counts(bob)...)
	score := uint64(13)
	x.says(word(score), x.registers(socStranger, 77_000, carol, false)...)
	x.refuses("EMTA", x.registers(socStranger, 77_000, carol, false)...)
	x.good(x.changesMeta(socStranger, 2)...)
	x.says(word(3), x.builds(5_200+400*17*3, payWall(2, 1), 3)...)
	x.says(word(4), x.builds(9_000_000, payWall(0, 0), 4)...)
	if x.rel == 2 {
		x.says(word(6), x.adds(9_300+400*9, "name", "types")...)
	}
}

// taxFor is the part of a tip for the escrow, with the impact 101 from outside.
func (x *akitaPosts) taxFor(who basics.Address) uint64 {
	rank := uint64(100)
	if x.rel == 1 && who == x.addrs[socSigner] {
		rank += scoreOf(x.now(), 30, x.now()-400*oneDay, 0, false)
	}
	rate := 50_000 - 40_000*rank/1000
	if x.rel == 1 {
		return rate // the first release takes the rate as the amount
	}
	return x.tip * rate / 100_000
}

func postsCreate(x *akitaPosts) {
	good := x.creation(x.signature("create"), dynamic([]byte("1.0")), word(uint64(x.dao)), escrowConfig("rev", uint64(x.escrow)))
	if x.rel == 1 {
		good.ApplicationArgs[3] = word(uint64(x.escrow))
	}
	x.born(good, 1)
	if x.rel == 1 {
		return
	}
	for _, config := range append(marketConfigs(), escrowConfig(string(make([]byte, 105)), 1)) {
		a := good
		a.ApplicationArgs = append(slices.Clone(good.ApplicationArgs[:3]), config)
		x.runAt(0, "create", a, x.app(socStranger, "deadbeef"))
	}
}

// postsAbsent names applications that do not exist, and leaves out what comes
// before a call.
func postsAbsent(x *akitaPosts) {
	x.ready(uint64(x.dao))
	const none = 1 << 40
	replace := func(id basics.AppIndex) {
		x.t.Helper()
		for _, group := range x.everything() {
			for i := range group {
				group[i].ForeignApps = slices.Clone(group[i].ForeignApps)
				if n := slices.Index(group[i].ForeignApps, id); n >= 0 {
					group[i].ForeignApps[n] = none
				}
			}
			x.dry(group...)
		}
	}
	for _, list := range []struct {
		key  string
		good []byte
		at   int
		id   basics.AppIndex
	}{
		{"sal", x.sal(), 1, x.graph}, {"sal", x.sal(), 2, x.scorer}, {"sal", x.sal(), 3, x.moderation},
		{"aal", x.aal(), 1, x.rewards}, {"aal", x.aal(), 5, x.gate}, {"oal", x.oal(), 3, x.registry}, {"pal", x.pal(), 0, x.plugin},
	} {
		bad := slices.Clone(list.good)
		copy(bad[8*list.at:], word(none))
		x.set(x.dao, list.key, bad)
		replace(list.id)
		x.set(x.dao, list.key, list.good)
	}
	x.set(x.dao, "wallet", uint64(none))
	replace(x.wallet)
	x.set(x.dao, "wallet", uint64(x.wallet))
	for _, group := range x.everything() {
		for n := range group {
			x.dry(group[n:]...)
		}
	}
	for _, id := range []uint64{none, 0} {
		x.placed(uint64(x.dao), x.config(id), nil)
		replace(x.escrow)
	}
	// A wallet that does not exist, or is no wallet.
	for _, id := range []uint64{none, uint64(x.gate)} {
		change := map[string][]byte{}
		for _, who := range []basics.Address{x.addrs[socSigner], x.addrs[socBob]} {
			change["m"+string(who[:])] = x.meta(id, 1, 0, x.now(), 0, 0, 1)
		}
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), change)
		replace(0)
	}
}

// postsAnswers tries every answer of the applications around the contract.
func postsAnswers(x *akitaPosts) {
	x.ready(uint64(x.dao))
	all := func() {
		x.t.Helper()
		now, bobs := x.now(), x.things()
		for _, group := range [][]tx.Transaction{
			x.posts(socCarol, x.deposit(socCarol), now, wallTerms{}),
			x.replies(socAlice, x.deposit(socAlice), now, bobs[0], wallTerms{}),
			x.replies(socCarol, x.deposit(socCarol)+optInMBR, now, bobs[1], wallTerms{}),
			x.votes(socAlice, 19_300, bobs[0], true), x.votes(socAlice, 19_300, bobs[0], false),
			x.reacts(socAlice, 18_900, bobs[0], uint64(x.prize)), x.reacts(socAlice, 41_000+optInMBR, bobs[1], uint64(x.prize)), x.reacts(socAlice, 41_000, bobs[1], uint64(x.prize)),
			x.unreacts(socAlice, postGated, uint64(x.coin)), x.editsVote(socAlice, 0, postSigner, x.addrs[socSigner], true),
			x.registers(socStranger, 77_000, x.addrs[socCarol], false), x.registers(socStranger, 77_000, x.addrs[socCarol], true), x.changesMeta(socAlice, 1),
		} {
			x.dry(group...)
		}
	}
	all()
	flag := append(socMalformed([]byte{0x80}), []byte(ok4+"\x00"), []byte(ok4+"\x01"), []byte(ok4+"\x7f"), []byte(ok4+"\xff"))
	number := append(socMalformed(word(5)), slices.Concat([]byte(ok4), word(0)), slices.Concat([]byte(ok4), word(1)), slices.Concat([]byte(ok4), word(2)), slices.Concat([]byte(ok4), word(1_001)), slices.Concat([]byte(ok4), word(1_300)), slices.Concat([]byte(ok4), word(1<<62)), slices.Concat([]byte(ok4), word(^uint64(0))))
	for _, asked := range []struct {
		id   basics.AppIndex
		name string
		with [][]byte
	}{{x.moderation, postsIsBanned, flag}, {x.graph, graphBlocked, flag}, {x.account, x.canCall(), flag}, {x.scorer, x.userImpact(), number}, {x.scorer, impactCached, number}, {x.rewards, rewardsAsa, socMalformed(word(5))}} {
		for _, with := range asked.with {
			x.answers(asked.id, asked.name, with)
			all()
		}
		x.set(asked.id, socSelector(asked.name), uint64(0))
		all()
		x.answers(x.rewards, rewardsAsa, []byte(ok4+string(word(6))))
		x.friendly()
	}
	for _, name := range []string{"arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void", "arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void", walletVerify} {
		x.set(x.account, socSelector(name), uint64(0))
		all()
		x.set(x.account, socSelector(name), nil)
	}
	id := dynamic(word(uint64(x.account)))
	for _, with := range append(socMalformed(id), []byte(ok4+"\x00\x00"), []byte(ok4+"\x00\x07seven b"), []byte(ok4+"\x00\x09nine byte"), []byte(ok4+"\x00"), slices.Concat([]byte(ok4), dynamic(word(0))), slices.Concat([]byte(ok4), dynamic(word(1<<40)))) {
		x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], with)
		all()
	}
	x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], slices.Concat([]byte(ok4), id))
	for _, key := range []string{"referrer", "controlled_address"} {
		for _, value := range []any{nil, []byte{}, make([]byte, 32), x.addrs[socBob][:31], x.addrs[socStranger][:]} {
			x.set(x.account, key, value)
			all()
		}
		x.set(x.account, key, x.addrs[socBob][:])
	}
	// Fees in an asset that the rewards contract has not joined.
	x.set(x.dao, "akita_assets", words(uint64(x.prize), 9))
	inPrize := func(more uint64) []tx.Transaction {
		group := x.posts(socCarol, x.deposit(socCarol)+more, x.now(), wallTerms{})
		for i := range group {
			if group[i].Type == "axfer" {
				group[i].XferAsset = x.prize
			}
		}
		return group
	}
	x.set(x.rewards, socSelector(rewardsJoin), uint64(0))
	x.dry(inPrize(0)...)
	x.dry(inPrize(optInMBR)...)
	x.set(x.rewards, socSelector(rewardsJoin), nil)
	x.dry(inPrize(0)...)
	x.dry(inPrize(optInMBR)...)
	x.set(x.dao, "akita_assets", words(uint64(x.coin), 9))
	// The check of the gate.
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(socOpUp)) },
		func(a *tx.Transaction) { a.ApplicationArgs[1] = x.addrs[socBob][:] },
		func(a *tx.Transaction) { a.ApplicationArgs[2] = word(subsGate + 1) },
		func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:3] },
		func(a *tx.Transaction) { a.ApplicationArgs = append(a.ApplicationArgs, []byte{1}) },
		func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC },
		func(a *tx.Transaction) { a.OnCompletion = tx.CloseOutOC },
		func(a *tx.Transaction) { a.ApplicationID = x.registry },
	} {
		gated := x.things()[3]
		for _, group := range [][]tx.Transaction{
			x.replies(socAlice, x.deposit(socAlice), x.now(), gated, wallTerms{}),
			x.editsReply(socAlice, x.deposit(socAlice)+26_400, replyGated, postGated, true),
			x.reacts(socAlice, 41_000, gated, uint64(x.prize)),
		} {
			change(&group[len(group)-2])
			x.dry(group...)
		}
	}
}

// postsPayments pays too much and too little, also with another asset, and
// uses other times.
func postsPayments(x *akitaPosts) {
	x.ready(uint64(x.dao))
	now, bobs := x.now(), x.things()
	for _, by := range []uint64{0, 1, ^uint64(0), 400, 13_200, 6_400, 67_000, 60_600, 100_000, ^uint64(100_000 - 1)} {
		for _, group := range [][]tx.Transaction{
			x.posts(socAlice, x.deposit(socAlice)+by, now, wallTerms{}), x.posts(socCarol, x.deposit(socCarol)+by, now, wallTerms{}),
			x.edits(socAlice, x.deposit(socAlice)+26_400+by, postAlice), x.replies(socAlice, x.deposit(socAlice)+by, now, bobs[0], wallTerms{}),
			x.replies(socAlice, x.deposit(socAlice)+optInMBR+by, now, bobs[1], wallTerms{}), x.editsReply(socAlice, x.deposit(socAlice)+26_400+by, replyAlice, postBob, false),
			x.votes(socAlice, 19_300+by%200_000, bobs[0], true), x.votes(socAlice, 19_300+by%200_000, bobs[0], false),
			x.votes(socCarol, 19_300+optInMBR+by, bobs[1], true), x.reacts(socAlice, 18_900+by%200_000, bobs[0], uint64(x.prize)),
			x.reacts(socAlice, 41_000+by%200_000, bobs[5], uint64(x.prize)), x.registers(socStranger, 77_000+by%200_000, x.addrs[socCarol], false),
		} {
			for i := range group {
				group[i].Amount.Raw %= 1 << 40
			}
			x.dry(group...)
		}
	}
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.AssetAmount = 5_000 }, func(a *tx.Transaction) { a.AssetAmount = x.tip }, func(a *tx.Transaction) { a.AssetAmount = 0 },
		func(a *tx.Transaction) { a.XferAsset = x.prize; a.AssetReceiver = x.addrs[socCarol] }, func(a *tx.Transaction) { a.AssetReceiver = x.addrs[socBob] },
	} {
		for _, group := range [][]tx.Transaction{
			x.posts(socAlice, x.deposit(socAlice), now, wallTerms{}), x.edits(socAlice, x.deposit(socAlice)+26_400, postAlice), x.replies(socAlice, x.deposit(socAlice), now, bobs[0], wallTerms{}),
			x.replies(socAlice, x.deposit(socAlice), now, bobs[3], wallTerms{}), x.editsReply(socAlice, x.deposit(socAlice)+26_400, replyAlice, postBob, false),
			x.editsReply(socAlice, x.deposit(socAlice)+26_400, replyGated, postGated, true), x.votes(socAlice, 19_300, bobs[0], true), x.editsVote(socAlice, 0, postSigner, x.addrs[socSigner], true),
			x.reacts(socAlice, 18_900, bobs[0], uint64(x.prize)), x.reacts(socAlice, 41_000, bobs[3], uint64(x.prize)),
		} {
			for i := range group {
				if group[i].Type == "axfer" {
					change(&group[i])
				}
			}
			x.dry(group...)
		}
	}
	for _, at := range []uint64{now + 1_000_000, now + 1, now, now - 1, now - 59, now - 60, now - 61, now - 70, now - 100, 0, ^uint64(0)} {
		x.dry(x.posts(socAlice, x.deposit(socAlice), at, wallTerms{})...)
		x.dry(x.replies(socAlice, x.deposit(socAlice), at, bobs[0], wallTerms{})...)
		x.dry(x.replies(socAlice, x.deposit(socAlice), at, bobs[3], wallTerms{})...)
	}
	// The same post again.
	x.good(x.posts(socAlice, x.deposit(socAlice), now, wallTerms{})...)
	x.refuses("EPST", x.posts(socAlice, x.deposit(socAlice), now, wallTerms{})...)
	x.good(x.replies(socAlice, x.deposit(socAlice), now-1, bobs[0], wallTerms{})...)
	x.refuses("EPST", x.replies(socAlice, x.deposit(socAlice), now-1, bobs[0], wallTerms{})...)
	x.refuses("TSOL", x.posts(socAlice, x.deposit(socAlice), now-100, wallTerms{})...)
}

// postsReferences names every kind of thing in every wrong way.
func postsReferences(x *akitaPosts) {
	x.ready(uint64(x.dao))
	now := x.now()
	carol, signer := x.addrs[socCarol], x.addrs[socSigner]
	none := basics.Address{}
	things := append(x.things(),
		thing{postNew, 1, postNew, none, 0}, thing{postBob[:31], 1, postBob, none, 0}, thing{append(slices.Clone(postBob), 1), 1, postBob, none, 0}, thing{nil, 1, postBob, none, 0},
		thing{word(uint64(x.coin)), 2, postWide(uint64(x.coin)), x.addrs[socOwner], 0}, thing{word(uint64(x.bare)), 2, postWide(uint64(x.bare)), x.addrs[socOwner], 0}, thing{word(1 << 40), 2, postWide(1 << 40), none, 0}, thing{word(0), 2, postWide(0), none, 0}, thing{word(uint64(x.prize))[:7], 2, postWide(uint64(x.prize)), none, 0}, thing{append(word(uint64(x.prize)), 0), 2, postWide(uint64(x.prize)), none, 0},
		thing{carol[:], 3, carol[:], carol, 0}, thing{signer[:], 3, signer[:], signer, 0}, thing{x.addrs[socStranger][:], 3, x.addrs[socStranger][:], x.addrs[socStranger], 0}, thing{carol[:31], 3, carol[:], carol, 0}, thing{none[:], 3, none[:], none, 0}, thing{x.addrs[socAlice][:], 3, x.addrs[socAlice][:], x.addrs[socAlice], 0},
		thing{word(uint64(x.gate)), 4, postWide(uint64(x.gate)), x.addrs[socOwner], 0}, thing{word(1 << 40), 4, postWide(1 << 40), none, 0}, thing{word(0), 4, postWide(0), none, 0}, thing{word(uint64(x.bots))[:7], 4, postWide(uint64(x.bots)), none, 0},
		thing{webPage[:4], 5, x.outsideKey(webPage[:4]), none, 0}, thing{nil, 5, x.outsideKey(nil), none, 0}, thing{webPage, 6, postNew, none, 0}, thing{webPage, 0, postNew, none, 0}, thing{postBob, 20, postBob, none, 0},
	)
	for _, to := range things {
		apps := x.app(socStranger, method(socOpUp))
		apps.ForeignApps = []basics.AppIndex{x.bots, x.gate}
		apps.ForeignAssets = []basics.AssetIndex{x.bare}
		for _, group := range [][]tx.Transaction{
			x.replies(socAlice, x.deposit(socAlice), now, to, wallTerms{}), x.reacts(socAlice, 41_000, to, uint64(x.prize)),
			x.votes(socAlice, 19_300, to, true), x.votes(socAlice, 19_300, to, false), x.votes(socAlice, 19_300+46_500, to, true), x.votes(socAlice, 19_300+40_100, to, true), x.votes(socAlice, 19_300+46_500, to, false), x.votes(socAlice, 19_300+40_100, to, false),
		} {
			x.dry(append([]tx.Transaction{apps}, group...)...)
		}
		other := to
		if other.gate == 0 {
			other.gate = subsGate
			x.dry(append([]tx.Transaction{apps}, x.replies(socAlice, x.deposit(socAlice), now, other, wallTerms{})...)...)
			other.gate = 5
		} else {
			other.gate = 0
		}
		x.dry(append([]tx.Transaction{apps}, x.replies(socAlice, x.deposit(socAlice), now, other, wallTerms{})...)...)
		x.dry(append([]tx.Transaction{apps}, x.reacts(socAlice, 41_000, other, uint64(x.prize))...)...)
	}
	x.refuses("NPST", x.replies(socAlice, x.deposit(socAlice), now, things[10], wallTerms{})...)
	x.refuses("IRFL", x.votes(socAlice, 19_300, things[11], true)...)
	x.refuses("HGTE", x.replies(socAlice, x.deposit(socAlice), now, thing{postGated, 1, postGated, x.addrs[socBob], 0}, wallTerms{})...)
	x.refuses("HGTE", x.votes(socAlice, 19_300+46_500, thing{carol[:], 3, carol[:], carol, 0}, true)...)
	x.refuses("FGTE", x.reacts(socAlice, 41_000, thing{postGated, 1, postGated, x.addrs[socBob], 5}, uint64(x.prize))...)
	// An asset without a unit.
	empty := x.asset(x.addrs[socOwner], "ZERO", 0)
	for _, up := range []bool{true, false} {
		apps := x.app(socStranger, method(socOpUp))
		apps.ForeignAssets = []basics.AssetIndex{empty}
		x.refuses("IAST", append([]tx.Transaction{apps}, x.votes(socAlice, 19_300, thing{word(uint64(empty)), 2, postWide(uint64(empty)), x.addrs[socOwner], 0}, up)...)...)
	}
	// A vote for something new writes an empty post.
	group := x.votes(socAlice, 19_300+x.empty(), thing{signer[:], 3, signer[:], signer, 0}, true)
	group[len(group)-3].Amount.Raw += optInMBR
	x.good(group...)
	r := x.good(x.looks(socStranger, "p"+string(signer[:]), x.signed("getPost"), signer[:])...)
	got := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs[0]
	if want := string(x.row(aPost{by: signer, at: be64([]byte(got[36:]))})); got[4:] != want {
		x.t.Fatalf("%s: stored %x, want %x", x.arm, got[4:], want)
	}
}

func (x *akitaPosts) empty() uint64 {
	if x.rel == 1 {
		return 40_100
	}
	return 46_500
}

// postsEdits edits every kind of post, also of others.
func postsEdits(x *akitaPosts) {
	x.ready(uint64(x.dao))
	edit := x.deposit(socAlice) + 26_400
	for _, key := range [][]byte{postBob, postAlice, replyAlice, postAmended, postGated, replyGated, editAlice, editReplyAlice, postNew, replyLost, replyShort, replyAmended, postOdd} {
		x.dry(x.edits(socAlice, edit, key)...)
		for _, parent := range [][]byte{postBob, postGated, postNew} {
			x.dry(x.editsReply(socAlice, edit, key, parent, false)...)
			x.dry(x.editsReply(socAlice, edit, key, parent, true)...)
		}
	}
	x.refuses("HGTE", x.editsReply(socAlice, edit, replyGated, postGated, false)...)
	x.refuses("NEDT", x.edits(socAlice, edit, postBob)...)
	x.refuses("NEDT", x.editsReply(socCarol, edit, replyAlice, postBob, false)...)
	x.refuses("ISRP", x.edits(socAlice, edit, replyAlice)...)
	x.refuses("NARP", x.editsReply(socAlice, edit, postAlice, postBob, false)...)
	x.refuses("NPST", x.edits(socAlice, edit, postNew)...)
	x.refuses("NRPL", x.editsReply(socAlice, edit, postNew, postBob, false)...)
	x.refuses("EAMD", x.edits(socAlice, edit, postAmended)...)
	x.refuses("FGTE", x.editsReply(socAlice, edit, replyAlice, postBob, true)...)
	// An edit of an edit, and each of their contents.
	for _, first := range [][]byte{postAlice, editAlice, postOdd} {
		x.good(x.edits(socAlice, edit, first)...)
		second := x.editKey(socAlice, first)
		x.good(x.edits(socAlice, edit, second)...)
		x.refuses("EAMD", x.edits(socAlice, edit, second)...)
		for _, key := range [][]byte{first, second} {
			x.good(x.looks(socStranger, "p"+string(key), x.signed("getPost"), key)...)
		}
	}
	for _, first := range [][]byte{replyAlice, editReplyAlice} {
		x.good(x.editsReply(socAlice, edit, first, postBob, false)...)
		second := x.editKey(socAlice, first)
		x.good(x.editsReply(socAlice, edit, second, postBob, false)...)
		x.refuses("EAMD", x.editsReply(socAlice, edit, second, postBob, false)...)
		for _, key := range [][]byte{first, second} {
			x.good(x.looks(socStranger, "p"+string(key), x.signed("getPost"), key)...)
		}
	}
	// Contents at the limit of a post without an edit.
	for n := range 9 {
		content := make([]byte, 36+n*16)
		for kind := range byte(5) {
			key := fill(20+byte(n)*5+kind, 32)
			x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"p" + string(key): x.row(aPost{by: x.addrs[socAlice], kind: kind, content: content})})
			x.dry(x.edits(socAlice, edit, key)...)
			x.dry(x.editsReply(socAlice, edit, key, make([]byte, 32), false)...)
			if n > 3 {
				break
			}
		}
	}
}

// postsWalls posts with every setting of a paywall.
func postsWalls(x *akitaPosts) {
	x.ready(uint64(x.dao))
	for _, from := range []int{socAlice, socCarol, socBob, socOwner, socStranger} {
		for _, use := range []bool{false, true} {
			for _, wall := range []uint64{0, 1, 2, 3, ^uint64(0)} {
				o := wallTerms{0, use, wall}
				x.dry(x.posts(from, x.deposit(from), x.now(), o)...)
			}
		}
	}
	x.refuses("IPWL", x.posts(socAlice, x.deposit(socAlice), x.now(), wallTerms{0, false, 1})...)
	x.refuses("IPWL", x.posts(socCarol, x.deposit(socCarol), x.now(), wallTerms{0, true, 0})...)
	x.refuses("NMTA", x.posts(socStranger, x.deposit(socStranger), x.now(), wallTerms{})...)
	for users := range 4 {
		for agents := range 4 {
			for _, by := range []uint64{0, 1, ^uint64(0)} {
				x.dry(x.builds(5_200+400*17*uint64(users+agents)+by, payWall(users, agents), 3)...)
			}
		}
	}
	x.refuses("IPAY", x.builds(5_199, payWall(0, 0), 3)...)
	wall := payWall(2, 1)
	for n := range len(wall) + 1 {
		x.dry(x.builds(1_000_000, wall[:n], 3)...)
		if n < 6 || n == 40 || n == 41 {
			for _, by := range []byte{1, 255} {
				bad := slices.Clone(wall)
				bad[n] += by
				x.dry(x.builds(1_000_000, bad, 3)...)
			}
		}
	}
	x.good(x.builds(9_000_000, payWall(3, 2), 3)...)
}

// postsVoting has votes of all weights against all sums.
func postsVoting(x *akitaPosts) {
	bob := x.addrs[socBob]
	sums := []struct {
		count    uint64
		negative byte
	}{{0, 0}, {0, 0x80}, {40, 0}, {40, 0x80}, {39, 0}, {41, 0x80}, {200, 0}, {200, 0x80}, {1, 0}, {1, 0x80}, {^uint64(0), 0}}
	for i, sum := range sums {
		change := map[string][]byte{"v" + string(postBob): append(word(sum.count), sum.negative), postVoteBox("o", x.addrs[socCarol], postBob): append(word(40), onOff(i%2 == 0))}
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), change)
		for _, weight := range []uint64{0, 1, 40, 41, 200, 1_000} {
			x.answersFor(x.scorer, x.userImpact(), x.addrs[socAlice][:], []byte(ok4+string(word(weight))))
			for _, up := range []bool{true, false} {
				x.dry(x.votes(socAlice, 19_300, x.things()[0], up)...)
			}
		}
		for _, flip := range []bool{true, false} {
			x.dry(x.editsVote(socCarol, 0, postBob, bob, flip)...)
			x.dry(x.editsVote(socCarol, 1, postBob, bob, flip)...)
		}
	}
	x.ready(uint64(x.dao))
	for from := range socStranger + 1 {
		for _, to := range x.things() {
			for _, up := range []bool{true, false} {
				x.dry(x.votes(from, 19_300, to, up)...)
				x.dry(x.votes(from, 19_300+optInMBR, to, up)...)
				x.dry(x.editsVote(from, 0, to.key, to.by, up)...)
				x.dry(x.editsVote(from, optInMBR, to.key, to.by, up)...)
			}
		}
	}
	x.refuses("AUTO", x.votes(socOwner, 19_300, x.things()[0], true)...)
	x.good(x.editsVote(socAlice, 0, postSigner, x.addrs[socSigner], true)...)
	x.says(append(word(1000), 0), x.looks(socStranger, postVoteBox("o", x.addrs[socAlice], postSigner), postsVote, x.addrs[socAlice][:], postSigner)...)
	x.answers(x.moderation, postsIsBanned, []byte(ok4+"\x80"))
	x.refuses("BAND", x.votes(socAlice, 19_300, x.things()[0], true)...)
	x.refuses("BAND", x.posts(socAlice, x.deposit(socAlice), x.now(), wallTerms{})...)
	x.refuses("BAND", x.replies(socAlice, x.deposit(socAlice), x.now(), x.things()[0], wallTerms{})...)
	x.refuses("BAND", x.unreacts(socAlice, postGated, uint64(x.coin))...)
	x.friendly()
	x.answers(x.graph, graphBlocked, []byte(ok4+"\x80"))
	x.refuses("BLKD", x.votes(socAlice, 19_300, x.things()[0], true)...)
	x.refuses("BLKD", x.replies(socAlice, x.deposit(socAlice), x.now(), x.things()[0], wallTerms{})...)
	x.refuses("BLKD", x.reacts(socAlice, 18_900, x.things()[0], uint64(x.prize))...)
}

// postsReactions uses NFTs that the sender has, had or never had.
func postsReactions(x *akitaPosts) {
	x.ready(uint64(x.dao))
	for from := range socStranger + 1 {
		for _, to := range x.things() {
			for _, nft := range []uint64{uint64(x.prize), uint64(x.coin), uint64(x.bare)} {
				for _, paid := range []uint64{18_900, 41_000, 41_000 + optInMBR} {
					x.dry(x.reacts(from, paid, to, nft)...)
				}
				x.dry(x.unreacts(from, to.key, nft)...)
			}
		}
	}
	x.refuses("NONT", x.reacts(socAlice, 41_000, x.things()[0], uint64(x.bare))...)
	// All of an asset is gone.
	x.owns(socAlice, x.addrs[socOwner], x.bare, 0)
	x.refuses("NONT", x.reacts(socAlice, 41_000, x.things()[0], uint64(x.bare))...)
	x.dry(x.unreacts(socAlice, postNew, 1)...)
	for _, count := range []uint64{0, 1, ^uint64(0)} {
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{
			"r" + string(postBob) + string(word(uint64(x.prize))):                        word(count),
			postVoteBox("e", x.addrs[socCarol], postBob) + string(word(uint64(x.prize))): {},
		})
		x.dry(x.reacts(socAlice, 18_900, x.things()[0], uint64(x.prize))...)
		x.dry(x.unreacts(socCarol, postBob, uint64(x.prize))...)
	}
	for range 2 {
		x.try(x.unreacts(socCarol, postBob, uint64(x.prize))...)
	}
	x.good(x.reacts(socAlice, 41_000, x.things()[5], uint64(x.prize))...)
	x.good(x.reacts(socCarol, 18_900, x.things()[5], uint64(x.prize))...)
	x.good(x.unreacts(socAlice, x.addrs[socBob][:], uint64(x.prize))...)
	x.says([]byte{0x80}, x.looks(socStranger, "r"+string(x.addrs[socBob][:])+string(word(uint64(x.prize))), postsReacted, x.addrs[socBob][:], word(uint64(x.prize)))...)
}

// postsUsers registers and changes users.
func postsUsers(x *akitaPosts) {
	x.ready(uint64(x.dao))
	stranger := x.addrs[socStranger]
	for _, from := range []int{socAlice, socStranger} {
		for _, user := range x.addrs[:socStranger+1] {
			for _, automated := range []bool{true, false} {
				x.dry(x.registers(from, 77_000, user, automated)...)
			}
		}
		for _, wall := range []uint64{0, 1, 2, 3} {
			x.dry(x.changesMeta(from, wall)...)
		}
	}
	x.refuses("NPWL", x.changesMeta(socAlice, 3)...)
	x.refuses("NMTA", x.changesMeta(socStranger, 1)...)
	for _, who := range []basics.Address{x.addrs[socBob], stranger} {
		x.dry(x.counts(who)...)
		group := x.counts(who)
		group[len(group)-1].Sender = x.addrs[socAlice]
		x.dry(group...)
	}
	for _, key := range [][]byte{postBob, postNew} {
		for _, against := range []bool{true, false} {
			group := x.moderates(key, against)
			x.dry(group...)
			group[len(group)-1].Sender = x.addrs[socAlice]
			x.dry(group...)
		}
	}
	x.refuses("NPST", x.moderates(postNew, true)...)
	x.good(x.moderates(postBob, true)...)
	x.good(x.looks(socStranger, "p"+string(postBob), x.signed("getPost"), postBob)...)
	x.good(x.moderates(postBob, false)...)
	// Votes for a user before the entry.
	for _, votes := range []uint64{0, 1_333, 1_334, 100_000, 101_334, 1 << 62} {
		for _, negative := range []byte{0, 0x80} {
			x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"v" + string(stranger[:]): append(word(votes), negative)})
			x.dry(x.registers(socStranger, 77_000, stranger, false)...)
		}
	}
	x.ready(uint64(x.dao))
	x.good(x.registers(socStranger, 77_000, stranger, false)...)
	x.good(x.looks(socStranger, "m"+string(stranger[:]), postsMeta, stranger[:])...)
	if x.rel == 1 {
		return
	}
	for _, text := range [][2]string{{"", ""}, {"a", ""}, {"", "b"}, {string(fill('n', 300)), string(fill('s', 400))}} {
		cost := 9_300 + 400*uint64(len(text[0])+len(text[1]))
		for _, by := range []uint64{0, 1, ^uint64(0)} {
			x.dry(x.adds(cost+by, text[0], text[1])...)
		}
	}
	good := x.adds(9_300+400*9, "name", "types")
	for _, arg := range []int{1, 2} {
		for _, text := range [][]byte{{}, {0}, {0, 1}, {0, 0, 0}, {255, 255, 1}} {
			group := slices.Clone(good)
			last := &group[len(group)-1]
			last.ApplicationArgs = slices.Clone(last.ApplicationArgs)
			last.ApplicationArgs[arg] = text
			x.dry(group...)
		}
	}
	stranger1 := slices.Clone(good)
	stranger1[len(good)-1].Sender = x.addrs[socAlice]
	x.refuses("NDAO", stranger1...)
	x.says(word(6), good...)
	x.good(x.votes(socAlice, 19_300+46_500, thing{webPage, 6, x.keyOfKind(6, webPage), basics.Address{}, 0}, true)...)
}

func (x *akitaPosts) keyOfKind(kind uint64, reference []byte) []byte {
	sum := sha256.Sum256(append(word(kind), reference...))
	return sum[:]
}

// postsStreaks has users come back after every time.
func postsStreaks(x *akitaPosts) {
	alice := x.addrs[socAlice]
	x.ready(uint64(x.dao))
	now := x.now()
	for _, start := range []uint64{0, 500, oneDay - 1, oneDay, 10 * oneDay, 10*oneDay + 5, 730 * oneDay, 729*oneDay + 80_000} {
		for _, last := range []uint64{0, 1, 5, 400, oneDay - 1, oneDay, oneDay + 1, 2*oneDay - 1, 2 * oneDay, 3 * oneDay} {
			if last > start+oneDay {
				continue
			}
			x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(alice[:]): x.meta(0, 59, now-start, now-last, 0, 0, 1)})
			x.dry(x.votes(socAlice, 19_300, x.things()[0], false)...)
			x.dry(x.replies(socAlice, x.deposit(socAlice), x.now(), x.things()[0], wallTerms{})...)
			x.dry(x.views()[len(x.views())-1]...)
		}
	}
	// Entries with times that lie ahead or at the start.
	for _, meta := range [][]byte{x.meta(0, ^uint64(0), 0, 0, 0, 0, 1), x.meta(0, ^uint64(0), now-1, now-oneDay, 0, 0, 1), x.meta(0, 60, 1<<60, 1<<60, 0, 0, 1), x.meta(0, 61, now-1, 1<<60, 0, 0, 1), x.meta(0, 0, 0, 1<<60, 0, 0, 1)} {
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(alice[:]): meta})
		x.dry(x.votes(socAlice, 19_300, x.things()[0], false)...)
		x.dry(x.views()[len(x.views())-1]...)
	}
	// Votes in the score.
	for _, votes := range []uint64{0, 1_333, 1_334, 50_000, 100_000, 101_334, 200_000, 1 << 62} {
		for _, negative := range []byte{0, 0x80} {
			for _, meta := range [][]byte{x.meta(0, 1, now-9*oneDay, now-9*oneDay, 0, 0, 1), x.meta(0, 60, now-731*oneDay, now-1, 0, 0, 1), nil} {
				x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(alice[:]): meta, "v" + string(alice[:]): append(word(votes), negative)})
				x.dry(x.views()[len(x.views())-1]...)
				x.dry(x.votes(socAlice, 19_300, x.things()[0], false)...)
			}
		}
	}
}

func postsViews(x *akitaPosts) {
	x.ready(uint64(x.dao))
	for _, who := range x.addrs[:socStranger+2] {
		x.dry(x.looks(socStranger, "m"+string(who[:]), postsMetaExists, who[:])...)
		x.dry(x.looks(socStranger, "m"+string(who[:]), postsMeta, who[:])...)
		both := []string{"m" + string(who[:]), "v" + string(who[:])}
		if x.rel == 1 {
			x.dry(x.group(both, x.call(socStranger, postsSocialImpact, who[:]))...)
			x.dry(x.group(nil, x.call(socStranger, postsIsBanned, who[:]))...)
		} else {
			x.dry(x.group(both, x.call(socStranger, postsInputs, who[:]))...)
		}
		for _, key := range [][]byte{postBob, postSigner, postGated} {
			x.dry(x.looks(socStranger, postVoteBox("o", who, key), postsVote, who[:], key)...)
		}
	}
	for n := range byte(17) {
		key := fill(n, 32)
		x.dry(x.looks(socStranger, "p"+string(key), postsExists, key)...)
		x.dry(x.looks(socStranger, "p"+string(key), x.signed("getPost"), key)...)
		for _, nft := range []uint64{uint64(x.prize), uint64(x.coin), 1} {
			x.dry(x.looks(socStranger, "r"+string(key)+string(word(nft)), postsReacted, key, word(nft))...)
		}
	}
	x.refuses("NPST", x.looks(socStranger, "p"+string(postNew), x.signed("getPost"), postNew)...)
	alice, carol := x.addrs[socAlice], x.addrs[socCarol]
	one := []string{postVoteBox("o", alice, postSigner), postVoteBox("o", carol, postGated), postVoteBox("o", alice, postBob)}
	row := slices.Concat(alice[:], postSigner)
	other := slices.Concat(carol[:], postGated)
	missing := slices.Concat(alice[:], postBob)
	x.says(slices.Concat([]byte{0, 3}, word(7), []byte{0x80}, word(0), []byte{0}, word(9), []byte{0}),
		x.group(one, x.call(socStranger, postsVotes, slices.Concat([]byte{0, 3}, row, missing, other)))...)
	for n := range 28 {
		x.dry(x.group(one, x.call(socStranger, postsVotes, slices.Concat([]byte{0, byte(n)}, slices.Repeat(row, n))))...)
	}
	for _, list := range [][]byte{{}, {0}, {0, 0}, {0, 1}, {1, 0}, slices.Concat([]byte{0, 1}, row[:63]), slices.Concat([]byte{0, 1}, row, []byte{0}), slices.Concat([]byte{0, 2}, row), slices.Concat([]byte{0, 0}, row), slices.Concat([]byte{255, 255}, row)} {
		x.dry(x.group(one, x.call(socStranger, postsVotes, list))...)
	}
	for _, n := range []int{0, 1, 36, 500, 1_500} {
		args := x.mbrArgs()
		args[0] = dynamic(make([]byte, n))
		x.dry(x.group(nil, x.call(socStranger, x.signed("mbr"), args...))...)
	}
	for _, wall := range [][]byte{payWall(0, 0), payWall(5, 7), payWall(1, 0), {0, 4, 0, 6, 0, 0, 0}, {0, 5, 0, 6, 0, 0, 0, 0}} {
		x.dry(x.group(nil, x.call(socStranger, socPayMBR, wall))...)
	}
	// Posts that are too long for a log.
	x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"p" + string(postNew): x.row(aPost{content: make([]byte, 940)}), "p" + string(postBob): x.row(aPost{content: make([]byte, 965)})})
	x.dry(x.looks(socStranger, "p"+string(postNew), x.signed("getPost"), postNew)...)
	x.dry(x.looks(socStranger, "p"+string(postBob), x.signed("getPost"), postBob)...)
}

// postsTips tries every way of a tip to a creator.
func postsTips(x *akitaPosts) {
	x.ready(uint64(x.dao))
	bobs := x.things()
	all := func() {
		x.t.Helper()
		for _, from := range []int{socAlice, socCarol} {
			for _, to := range []thing{bobs[0], bobs[1], bobs[2], bobs[8]} {
				for _, more := range []uint64{0, optInMBR} {
					x.dry(x.reacts(from, 41_000+more, to, uint64(x.coin))...)
					x.dry(x.votes(from, 19_300+more, to, true)...)
					x.dry(x.replies(from, x.deposit(from)+more, x.now(), to, wallTerms{})...)
				}
			}
		}
	}
	was := x.tip
	for _, fees := range [][3]uint64{{4_000, 10_000, 50_000}, {60_000, 10_000, 50_000}, {4_000, 0, 0}, {4_000, 100_000, 100_000}, {1, 10_000, 50_000}, {40_000, 10_000, 50_000}, {4_000, 4_000, 4_000}, {4_000, 3_999, 3_999}, {4_000, 4_001, 4_001}, {4_000, 1, 1}} {
		x.tip = fees[0]
		x.set(x.dao, "social_fees", words(5_000, fees[0], fees[1], fees[2]))
		all()
	}
	x.tip = was
	x.set(x.dao, "social_fees", x.socialFees())
	for _, impact := range []uint64{0, 1, 2, 3, 999, 1_000, 1_001, 1_002, 1_250, 1_251, 1_252, 1_300} {
		x.answers(x.scorer, x.userImpact(), []byte(ok4+string(word(impact))))
		all()
	}
	x.friendly()
	x.answers(x.account, x.canCall(), []byte(ok4+"\x00"))
	all()
	x.good(x.reacts(socAlice, 41_000, bobs[1], uint64(x.prize))...)
	// Somebody without AKTA and without a wallet.
	signer := x.addrs[socSigner]
	x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(signer[:]): x.meta(0, 1, x.now(), x.now(), 0, 0, 1)})
	x.friendly()
	all()
	x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(signer[:]): nil})
	all()
}

// postsBegin lets a new contract join AKTA.
func postsBegin(x *akitaPosts) {
	x.ready(uint64(x.dao))
	x.refuses("AOPT", x.group(nil, x.call(socStranger, postsInit))...)
	begin := func(config any) []tx.Transaction {
		x.placedWith(uint64(x.dao), config, nil, false)
		return x.group(nil, x.call(socStranger, postsInit))
	}
	group := begin(x.config(uint64(x.escrow)))
	x.probe(group, raffleFixed(group)...)
	x.fees(group)
	x.pays(group, moved{x.id.Address(), x.coin, 0})
	x.refuses("AOPT", group...)
	// With an asset that the escrow has not joined.
	x.set(x.dao, "akita_assets", words(uint64(x.prize), 9))
	group = begin(x.config(uint64(x.escrow)))
	x.probe(group, raffleFixed(group)...)
	x.fees(group)
	for _, id := range []uint64{0, uint64(x.gate), uint64(x.escrow)} {
		for rows := range 3 {
			x.answers(x.wallet, earlyList, x.earlyEscrows(rows, id))
			x.dry(group...)
		}
	}
	good := x.earlyEscrows(1, uint64(x.escrow))
	for _, with := range append(socMalformed(good[4:]), []byte(ok4+"\x00\x02"), []byte(ok4+"\x00")) {
		x.answers(x.wallet, earlyList, with)
		x.dry(group...)
	}
	x.answers(x.wallet, earlyList, good)
	for _, name := range []string{"arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void", walletLend, walletVerify, earlyList} {
		x.set(x.wallet, socSelector(name), uint64(0))
		x.dry(group...)
		x.set(x.wallet, socSelector(name), nil)
		x.answers(x.wallet, earlyList, good)
	}
	for _, splits := range []any{nil, uint64(3), []byte{}, []byte{0}, []byte{0, 0}, []byte{1, 0}} {
		x.set(x.dao, "revenue_splits", splits)
		x.dry(group...)
	}
	x.set(x.dao, "revenue_splits", []byte("\x00\x03and three splits"))
	for _, key := range []string{"pal", "wallet"} {
		x.set(x.dao, key, nil)
		x.dry(group...)
	}
	x.set(x.dao, "pal", x.pal())
	x.set(x.dao, "wallet", uint64(x.wallet))
	if x.rel == 1 {
		x.pays(group, moved{x.id.Address(), x.prize, 0}, moved{x.escrow.Address(), 0, 400_000})
	} else {
		x.pays(group, moved{x.id.Address(), x.prize, 0})
	}
	x.good(x.movesEscrow(77))
	if x.rel == 2 {
		for _, config := range marketConfigs() {
			x.dry(x.byWallet(x.shared(socOwner, escrowMove, config)))
		}
	}
}

// postsRandom runs random calls that stay on the ledger.
func postsRandom(x *akitaPosts, seed uint64) {
	r := socRandom(seed + 60)
	x.ready(uint64(x.dao))
	var mine [][]byte // posts of Alice and Carol
	for n := range 120 {
		from := socPick(r, socAlice, socAlice, socCarol)
		all := x.things()
		for _, key := range mine[max(0, len(mine)-3):] {
			by := x.addrs[socAlice]
			all = append(all, thing{key, 1, key, by, 0})
		}
		to := all[r.IntN(len(all))]
		more := socPick(r, 0, uint64(optInMBR), 0)
		switch r.IntN(12) {
		case 0, 1:
			at := x.now() - r.Uint64N(62)
			o := socPick(r, wallTerms{}, wallTerms{0, true, 2}, wallTerms{subsGate, false, 0}, wallTerms{0, true, 0})
			if x.try(x.posts(from, x.deposit(from), at, o)...) {
				mine = append(mine, x.newKey(from, at))
			}
		case 2, 3:
			x.try(x.replies(from, x.deposit(from)+more, x.now()-r.Uint64N(50), to, wallTerms{})...)
		case 4, 5:
			x.try(x.votes(from, 19_300+more, to, r.IntN(2) == 0)...)
		case 6:
			x.try(x.editsVote(from, more, to.key, to.by, r.IntN(2) == 0)...)
		case 7, 8:
			x.try(x.reacts(from, socPick(r, uint64(18_900), 41_000)+more, to, socPick(r, uint64(x.prize), uint64(x.coin)))...)
		case 9:
			x.try(x.unreacts(from, to.key, socPick(r, uint64(x.prize), uint64(x.coin)))...)
		case 10:
			if len(mine) > 0 {
				x.try(x.edits(from, x.deposit(from)+26_400, mine[r.IntN(len(mine))])...)
			}
		case 11:
			x.jump(r.Uint64N(2 * oneDay))
			x.answers(x.scorer, x.userImpact(), []byte(ok4+string(word(r.Uint64N(300)))))
		}
		if n%60 == 59 {
			x.ready(uint64(x.dao))
			mine = nil
		}
	}
}
