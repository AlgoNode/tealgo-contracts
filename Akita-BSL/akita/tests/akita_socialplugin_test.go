//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const (
	socPost        = "post(uint64,bool,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void"
	socEditPost    = "editPost(uint64,bool,byte[36],byte[32],uint64)void"
	socGatedReply  = "gatedReply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,byte[][],bool,uint64,uint64)void"
	socReply       = "reply(uint64,bool,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void"
	socGatedEdit   = "gatedEditReply(uint64,bool,byte[36],byte[32],byte[][],uint64)void"
	socEditReply   = "editReply(uint64,bool,byte[36],byte[32],uint64)void"
	socVote        = "vote(uint64,bool,byte[],uint64,bool)void"
	socEditVote    = "editVote(uint64,bool,byte[32],bool)void"
	socGatedReact  = "gatedReact(uint64,bool,byte[],uint64,uint64,byte[][])void"
	socReact       = "react(uint64,bool,byte[],uint64,uint64)void"
	socGatedFollow = "gatedFollow(uint64,bool,address,byte[][])void"
	socInit        = "initMeta(uint64,bool,address,bool,uint64,uint64,uint64)uint64"
	socModifier    = "updateSubscriptionStateModifier(uint64,bool,uint64,uint64)void"
	socCommit      = "commitStakingImpact(uint64,bool,uint64,bool)void"
	socRegister    = "registerRefType(uint64,bool,string,byte[])uint64"
	socCosts       = "mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	socPayWall     = "payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"
	socTip         = "checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)"

	socGetPost     = "getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"
	socHasPost     = "getPostExists(byte[32])bool"
	socGetMeta     = "getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"
	socHasMeta     = "getMetaExists(address)bool"
	socGetVote     = "getVote(address,byte[32])(uint64,bool)"
	socHasReaction = "getReactionExists(byte[32],uint64)bool"
	socCanCall     = "arc58_canCall(uint64,uint64,address,string,byte[4])bool"
	socImpactCost  = "stakingImpactCost(address)uint64"
	socKinds       = "registerRefType(pay,string,byte[])uint64"
	socProfile     = "initMeta(pay,address,bool,uint64,uint64,uint64)uint64"
)

// socPasses are the methods that only pass on a call, with the place of the
// contract in the list of the DAO.
var socPasses = map[string]int{
	"deleteReaction(uint64,bool,byte[32],uint64)void": 0, "updateMeta(uint64,bool,uint64,uint64,uint64,uint64,uint64,uint64)void": 0,
	"unfollow(uint64,bool,address)void": 1, "unblock(uint64,bool,address)void": 1, "follow(uint64,bool,address)void": 1, "block(uint64,bool,address)void": 1,
	"addModerator(uint64,bool,address)void": 3, "removeModerator(uint64,bool,address)void": 3, "ban(uint64,bool,address,uint64)void": 3, "flagPost(uint64,bool,byte[32])void": 3,
	"unflagPost(uint64,bool,byte[32])void": 3, "unban(uint64,bool,address)void": 3, "addAction(uint64,bool,uint64,byte[36])void": 3, "removeAction(uint64,bool,uint64)void": 3,
}

// socSilent are the methods of the contracts without a result.
var socSilent = map[int][]string{
	0: {"post(pay,axfer,uint64,byte[24],byte[36],uint64,bool,uint64,uint64)void", "editPost(pay,axfer,byte[36],byte[32],uint64)void", "gatedReply(pay,axfer,appl,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void",
		"reply(pay,axfer,uint64,byte[24],byte[36],byte[],uint64,uint64,bool,uint64,uint64)void", "gatedEditReply(pay,axfer,appl,byte[36],byte[32],uint64)void", "editReply(pay,axfer,byte[36],byte[32],uint64)void",
		"vote(pay,axfer,byte[],uint64,bool)void", "editVote(pay,axfer,byte[32],bool)void", "gatedReact(pay,axfer,appl,byte[],uint64,uint64)void", "react(pay,axfer,byte[],uint64,uint64)void", "deleteReaction(byte[32],uint64)void",
		"updateMeta(uint64,uint64,uint64,uint64,uint64,uint64)void"},
	1: {"block(pay,address)void", "unblock(address)void", "gatedFollow(pay,appl,address)void", "follow(pay,address)void", "unfollow(address)void"},
	2: {"updateSubscriptionStateModifier(pay,uint64,uint64)void", "commitStakingImpact(pay,uint64,bool)void"},
	3: {"addModerator(address)void", "removeModerator(address)void", "ban(address,uint64)void", "unban(address)void", "flagPost(byte[32])void", "unflagPost(byte[32])void", "addAction(uint64,byte[36])void", "removeAction(uint64)void"},
}

// posters has the social plugin and what it calls: the four contracts, a gate,
// and the wallet of an author.
type posters struct {
	*akitaLender
	revision     int
	parts        [4]basics.AppIndex // posts, graph, impact, moderation
	gate, author basics.AppIndex
	key          []byte
	unnamed      bool // the next groups do not name the assets
}

func newPosters(w *world, revision int) *posters {
	x := &posters{akitaLender: &akitaLender{akitaWorld: newAkita(w)}, revision: revision, key: bytes.Repeat([]byte{9}, 32)}
	w.id = 1
	x.home = x.standOf(akitaWallet)
	x.parts[0] = x.standOf(akitaLong)
	for i := range 3 {
		x.parts[i+1] = x.stands()
	}
	x.gate, x.author = x.stands(), x.stands()
	x.owns(x.parts[0])
	w.id = 0
	x.coins = []basics.AssetIndex{x.asset(), x.asset()}
	x.joins(x.parts[0].Address(), x.coins[0])
	x.set(x.dao, "sal", words(uint64(x.parts[0]), uint64(x.parts[1]), uint64(x.parts[2]), uint64(x.parts[3])))
	x.set(x.dao, "aal", words(1, 2, 3, 4, 5, uint64(x.gate), 7))
	x.set(x.dao, "pal", words(77, 2))
	x.set(x.dao, "social_fees", words(30, 20))
	x.set(x.dao, "akita_assets", words(uint64(x.coins[0]), 5))
	for part := range x.parts {
		for _, signature := range socSilent[part] {
			x.answers(x.parts[part], signature, nil)
		}
	}
	for _, signature := range []string{socKinds, socProfile} {
		x.answers(x.parts[0], signature, slices.Concat([]byte(ok4), word(12)))
	}
	x.answers(x.parts[2], socImpactCost, slices.Concat([]byte(ok4), word(70_000)))
	x.answers(x.gate, gateCheck, nil)
	x.world2(true, true, true, true)
	x.answers(x.parts[0], socHasReaction, append([]byte(ok4), 0))
	x.answers(x.parts[0], socGetVote, append([]byte(ok4), make([]byte, 9)...))
	user, referrer := x.addrs[akitaUser], x.addrs[akitaOther]
	x.set(x.home, "controlled_address", user[:])
	x.set(x.home, "referrer", referrer[:])
	x.signed()
	return x
}

// world2 says whether there is a post, a profile of its author, with a wallet,
// and whether that wallet lets the contract opt it in.
func (x *posters) world2(post, profile, wallet, opts bool) {
	x.t.Helper()
	x.answers(x.parts[0], socHasPost, append([]byte(ok4), flag(post)...))
	x.answers(x.parts[0], socHasMeta, append([]byte(ok4), flag(profile)...))
	x.about(x.addrs[akitaOther], x.key)
	id := uint64(0)
	if wallet {
		id = uint64(x.author)
	}
	x.profile(id)
	x.answers(x.author, socCanCall, append([]byte(ok4), flag(opts)...))
}

// long stores an answer of any length of the contract with the posts.
func (x *posters) long(signature string, raw []byte) {
	x.t.Helper()
	key, n := string(unhex(method(signature))), min(len(raw), 100)
	x.set(x.parts[0], key, slices.Concat([]byte{}, raw[:n]))
	x.set(x.parts[0], key+"+", nil)
	if n < len(raw) {
		x.set(x.parts[0], key+"+", raw[n:])
	}
}

// about stores a post of an author about something.
func (x *posters) about(who basics.Address, ref []byte) []byte {
	x.t.Helper()
	raw := []byte(ret(x.t, socGetPost[strings.Index(socGetPost, ")")+1:], []any{who[:], uint64(1), uint64(2), true, uint64(4), false, byte(3), uint64(5), uint64(6), ref}))
	x.long(socGetPost, raw)
	return raw
}

func (x *posters) profile(wallet uint64) []byte {
	x.t.Helper()
	raw := []byte(ret(x.t, socGetMeta[strings.Index(socGetMeta, ")")+1:], []any{true, wallet, uint64(2), uint64(3), uint64(4), uint64(5), uint64(6), true, uint64(8), uint64(9), uint64(10)}))
	x.long(socGetMeta, raw)
	return raw
}

func (x *posters) ready() {
	x.t.Helper()
	x.fresh(1_000_000)
	x.plugin(nil)
}

func (x *posters) call(signature string, args ...[]byte) tx.Transaction {
	a := x.app(akitaUser, method(signature), args...)
	a.Fee.Raw = 20_000
	return a
}

// with puts calls before one that name everything.
func (x *posters) with(group ...tx.Transaction) []tx.Transaction {
	all := []tx.Transaction{}
	for i := range 4 {
		a := x.call(facOpUp)
		a.Note = []byte{byte(i)}
		all = append(all, a)
	}
	all[0].ForeignApps, all[0].ForeignAssets = []basics.AppIndex{x.dao, x.home, x.purse, x.parts[0], x.author}, x.coins
	all[0].Accounts = []basics.Address{x.addrs[akitaOther]}
	all[1].ForeignApps = []basics.AppIndex{x.wallet, x.parts[1], x.parts[2], x.parts[3], x.gate}
	all[1].Accounts = []basics.Address{x.addrs[akitaStranger], x.addrs[akitaOwner]}
	all[2].ForeignAssets, all[2].ForeignApps, all[2].Accounts = []basics.AssetIndex{x.coins[0], noAsset}, []basics.AppIndex{noSuchApp}, []basics.Address{x.addrs[akitaOther], x.addrs[akitaStranger], x.addrs[akitaOwner]}
	if x.unnamed {
		all[0].ForeignAssets, all[2].ForeignAssets = nil, nil
	}
	return append(all, group...)
}

// noAsset is an asset that does not exist.
const noAsset = basics.AssetIndex(1 << 40)

func (x *posters) tries(a tx.Transaction) bool {
	x.t.Helper()
	done := x.step(x.with(a)...)
	if done && x.account(x.purse.Address()).AuthAddr != x.id.Address() {
		x.lend2()
	}
	return done
}

// args starts a call for the wallet.
func (x *posters) args(back bool, more ...[]byte) [][]byte {
	return append([][]byte{word(uint64(x.home)), flag(back)}, more...)
}

func (x *posters) proof(list ...string) []byte {
	all := []any{}
	for _, a := range list {
		all = append(all, []byte(a))
	}
	return encode(x.t, "byte[][]", all)
}

var socText, socNonce = bytes.Repeat([]byte{6}, 36), bytes.Repeat([]byte{5}, 24)

func (x *posters) replies(back bool, ref []byte, kind uint64) []tx.Transaction {
	return []tx.Transaction{
		x.call(socReply, x.args(back, word(4), socNonce, socText, dynamic(ref), word(kind), word(8), []byte{0x40}, word(10), word(11))...),
		x.call(socGatedReply, x.args(back, word(4), socNonce, socText, dynamic(ref), word(kind), word(8), x.proof("a", "bc"), []byte{0x80}, word(10), word(11))...),
	}
}

func (x *posters) reacts(back bool, ref []byte, kind uint64) []tx.Transaction {
	return []tx.Transaction{
		x.call(socReact, x.args(back, dynamic(ref), word(kind), word(8))...),
		x.call(socGatedReact, x.args(back, dynamic(ref), word(kind), word(8), x.proof())...),
	}
}

func (x *posters) edits(back bool) []tx.Transaction {
	return []tx.Transaction{
		x.call(socEditReply, x.args(back, socText, x.key, word(7))...),
		x.call(socGatedEdit, x.args(back, socText, x.key, x.proof("", "x"), word(7))...),
	}
}

func (x *posters) votes(back bool, ref []byte, kind uint64, up byte) tx.Transaction {
	return x.call(socVote, x.args(back, dynamic(ref), word(kind), []byte{up})...)
}

// each are calls of all methods that use the wallet.
func (x *posters) each(back bool) []tx.Transaction {
	all := slices.Concat(x.replies(back, x.key, 1), x.reacts(back, x.key, 1), x.edits(back))
	who := x.addrs[akitaPoor]
	all = append(all, x.votes(back, x.key, 1, 0x80), x.votes(back, x.key, 1, 0),
		x.call(socPost, x.args(back, word(4), socNonce, socText, word(6), []byte{1}, word(8), word(9))...),
		x.call(socEditPost, x.args(back, socText, x.key, word(7))...),
		x.call(socEditVote, x.args(back, x.key, flag(true))...), x.call(socEditVote, x.args(back, x.key, flag(false))...),
		x.call(socGatedFollow, x.args(back, who[:], x.proof("a"))...),
		x.call(socInit, x.args(back, who[:], []byte{0x80}, word(4), word(5), word(6))...),
		x.call(socModifier, x.args(back, word(4), word(5))...),
		x.call(socRegister, x.args(back, dynamic([]byte("a kind")), dynamic([]byte("its schema")))...))
	if x.revision == 2 {
		all = append(all, x.call(socCommit, x.args(back, word(4), []byte{0x80})...))
	}
	for _, signature := range slices.Sorted(func(yield func(string) bool) {
		for signature := range socPasses {
			if !yield(signature) {
				return
			}
		}
	}) {
		args := x.args(back)
		list := strings.Split(signature[strings.Index(signature, "(")+1:strings.Index(signature, ")")], ",")
		for i, kind := range list[2:] {
			switch kind {
			case "uint64":
				args = append(args, word(uint64(i+3)))
			case "byte[36]":
				args = append(args, socText)
			default:
				args = append(args, who[:])
			}
		}
		all = append(all, x.call(signature, args...))
	}
	return all
}

func akitaSocialPluginTest(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-social-plugin-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, digest))
	run := func(name string, body func(x *posters)) {
		p.run(name, func(w *world) {
			x := newPosters(w, revision)
			if slices.Contains([]string{"create", "all", "wallets"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	p.parallel(func() {
		run("create", func(x *posters) {
			signature := map[int]string{1: "create(string,uint64,uint64)void", 2: "create(string,uint64)void"}[revision]
			born := func(args ...[]byte) tx.Transaction {
				if args == nil {
					args = [][]byte{dynamic([]byte("1.0")), word(uint64(x.dao)), word(3)}[:4-revision]
				}
				a := x.create(1, 1, 0, 0, method(signature), args...)
				a.ExtraProgramPages = 3
				return a
			}
			x.births(born, method(facOpUp), method(socPost))
			x.runAt(0, "create", born())
			x.fresh()
			x.good(x.with(x.byDAO(x.call(baseDAO, word(uint64(x.wallet)))))...)
			x.bad(x.with(x.call(baseDAO, word(uint64(x.dao))))...)
			x.step(x.app(akitaUser, "deadbeef"))
			x.step(x.app(akitaUser, method(socCommit)))
		})

		run("all", func(x *posters) {
			x.ready()
			for _, back := range []bool{false, true} {
				for _, a := range x.each(back) {
					before := x.account(x.parts[0].Address()).MicroAlgos.Raw
					if !x.tries(a) {
						x.t.Fatalf("%s: refused: %x", x.arm, a.ApplicationArgs[0])
					}
					if string(a.ApplicationArgs[0]) == string(unhex(method(socPost))) {
						if got := x.account(x.parts[0].Address()).MicroAlgos.Raw - before; got != 99_500 {
							x.t.Fatal(x.arm, "a post costs", got)
						}
					}
				}
			}
			coins := x.account(x.parts[0].Address()).Assets[x.coins[0]].Amount
			x.tries(x.call(socPost, x.args(false, word(4), socNonce, socText, word(6), []byte{1}, word(8), word(9))...))
			if got := x.account(x.parts[0].Address()).Assets[x.coins[0]].Amount - coins; got != 30 {
				x.t.Fatal(x.arm, "the fee is", got)
			}
		})

		run("forms", func(x *posters) {
			x.ready()
			create := x.create(1, 1, 0, 0, "")
			who := x.addrs[akitaOther]
			all := append(x.each(false), x.call(socCosts, dynamic(socText), dynamic([]byte("abc")), dynamic([]byte{1})), x.call(socPayWall, x.wall(2, 1)), x.call(socTip, word(uint64(x.dao)), who[:], word(uint64(x.author))), x.byDAO(x.call(baseDAO, word(uint64(x.dao)))), x.call(facOpUp))
			for _, a := range all {
				x.variants(create, x.with(a)...)
			}
			for a := range uint64(4) {
				for b := range uint64(3) {
					raw := x.wall(a, b)
					x.tries(x.call(socPayWall, raw))
					for at := range min(len(raw), 8) {
						x.tries(x.call(socPayWall, flipped(raw, at, 1)))
						x.tries(x.call(socPayWall, raw[:at]))
					}
					second := 6 + 17*int(a)
					x.tries(x.call(socPayWall, flipped(raw, second+1, 1)))
					x.tries(x.call(socPayWall, append(slices.Clone(raw), 0)))
					x.tries(x.call(socPayWall, raw[:len(raw)-1]))
				}
			}
			for _, n := range []int{0, 1, 36, 900} {
				x.tries(x.call(socCosts, dynamic(make([]byte, n)), dynamic(make([]byte, n/3)), dynamic(make([]byte, n/2))))
			}
			for _, raw := range [][]byte{x.proof("a", "bc", ""), {0}, {0, 1}, {0, 2, 0, 4, 0, 5, 0, 0, 0, 0}, {0, 2, 0, 4, 0, 6, 0, 0, 0, 0, 1}, {0, 1, 0, 2, 0, 9}, {0, 2, 0, 4}, {0, 1, 0, 2}, {0, 1, 0, 2, 0}} {
				for _, a := range []tx.Transaction{x.each(false)[1], x.each(false)[3], x.each(false)[5]} {
					for i, arg := range a.ApplicationArgs {
						if i > 2 && (bytes.Equal(arg, x.proof("a", "bc")) || bytes.Equal(arg, x.proof()) || bytes.Equal(arg, x.proof("", "x"))) {
							a.ApplicationArgs[i] = raw
						}
					}
					x.tries(a)
				}
				x.tries(x.call(socGatedFollow, x.args(false, who[:], raw)...))
			}
		})

		// What the post is, who has made it, and whether he can be paid.
		run("authors", func(x *posters) {
			x.ready()
			asset, app := append(word(uint64(x.coins[0])), make([]byte, 24)...), append(word(uint64(x.home)), make([]byte, 24)...)
			none := append(word(1<<40), make([]byte, 24)...)
			stranger := x.addrs[akitaStranger]
			refs := [][]byte{x.key, stranger[:], asset, app, none, asset[:8], app[:8], none[:8], x.key[:31], nil}
			for bits := range 16 {
				x.world2(bits&1 == 0, bits&2 == 0, bits&4 == 0, bits&8 == 0)
				for i, ref := range refs {
					for kind := range uint64(6) {
						for up := range byte(2) {
							x.tries(x.votes(false, ref, kind, up<<7))
						}
						if bits < 8 && i < 5 || i == 8 && bits < 2 {
							for _, a := range append(x.replies(false, ref, kind), x.reacts(false, ref, kind)...) {
								x.tries(a)
							}
						}
					}
				}
				for _, a := range x.edits(false) {
					x.tries(a)
				}
				for _, was := range []byte{0, 0x80} {
					x.answers(x.parts[0], socGetVote, append(append([]byte(ok4), make([]byte, 8)...), was))
					x.answers(x.parts[0], socHasReaction, append([]byte(ok4), was))
					for _, change := range []bool{false, true} {
						x.tries(x.call(socEditVote, x.args(change, x.key, flag(change))...))
					}
					for _, a := range x.reacts(false, x.key, 1) {
						x.tries(a)
					}
				}
			}
			// An author who has the asset gets his fee himself.
			x.world2(true, true, true, true)
			x.joins(x.addrs[akitaOther], x.coins[0])
			for _, a := range x.each(false) {
				x.tries(a)
			}
			empty := x.asset0()
			for _, id := range []basics.AssetIndex{empty, x.coins[1]} {
				a := x.votes(false, word(uint64(id)), 2, 0x80)
				group := x.with(a)
				group[2].ForeignAssets = append(slices.Clone(group[2].ForeignAssets), empty)
				x.step(group...)
			}
		})

		// Contracts that answer in wrong ways.
		run("answers", func(x *posters) {
			x.ready()
			x.world2(true, true, true, true)
			who := x.addrs[akitaOther]
			post, meta := x.about(who, x.key), x.profile(uint64(x.author))
			yes := append([]byte(ok4), 0x80)
			vote, eight := append([]byte(ok4), make([]byte, 9)...), append([]byte(ok4), make([]byte, 8)...)
			reply, react, votes := x.replies(false, x.key, 2)[0], x.reacts(false, x.key, 1), x.votes(false, x.key, 1, 0x80)
			tip := x.call(socTip, word(uint64(x.dao)), who[:], word(uint64(x.author)))
			for _, c := range []struct {
				who       basics.AppIndex
				signature string
				right     []byte
				calls     []tx.Transaction
			}{
				{x.parts[0], socHasPost, yes, []tx.Transaction{reply}}, {x.parts[0], socHasMeta, yes, []tx.Transaction{reply, votes}}, {x.parts[0], socHasReaction, yes, react},
				{x.parts[0], socGetVote, vote, []tx.Transaction{x.call(socEditVote, x.args(false, x.key, flag(true))...)}}, {x.author, socCanCall, yes, []tx.Transaction{reply, tip}},
				{x.parts[0], socKinds, eight, []tx.Transaction{x.call(socRegister, x.args(false, dynamic([]byte("a")), dynamic([]byte("b")))...)}},
				{x.parts[0], socProfile, eight, []tx.Transaction{x.call(socInit, x.args(false, who[:], flag(true), word(4), word(5), word(6))...)}},
				{x.parts[2], socImpactCost, eight, []tx.Transaction{x.call(socCommit, x.args(false, word(4), flag(true))...)}},
				{x.parts[0], socGetPost, post, append(x.edits(false), votes)}, {x.parts[0], socGetMeta, meta, []tx.Transaction{votes, x.call(socGatedFollow, x.args(false, who[:], x.proof("a"))...)}},
			} {
				put := func(raw []byte) {
					if c.signature == socGetPost || c.signature == socGetMeta {
						x.long(c.signature, raw)
					} else {
						x.answers(c.who, c.signature, raw)
					}
				}
				wrong := [][]byte{nil, {}, []byte(ok4)[:3], []byte(ok4), slices.Concat([]byte("oops"), c.right[4:]), c.right[:len(c.right)-1], append(slices.Clone(c.right), 0)}
				if c.signature == socGetPost {
					wrong = append(wrong, flipped(c.right, 80, 1), flipped(c.right, 82, 1), c.right[:81], c.right[:82])
					for _, n := range []int{0, 8, 31} {
						wrong = append(wrong, x.about(who, x.key[:n]))
					}
				}
				for _, raw := range wrong {
					put(raw)
					for _, a := range c.calls {
						x.tries(a)
					}
				}
				put(c.right)
			}
			x.about(who, append(slices.Clone(x.key), 4)) // the edit of a post is about two
			for _, a := range x.edits(false) {
				x.tries(a)
			}
		})

		// The lists of the DAO and the accounts of the wallet.
		run("wallets", func(x *posters) {
			x.ready()
			x.world2(false, true, true, true)
			for _, list := range []string{"sal", "aal", "pal", "social_fees", "akita_assets"} {
				var was string
				for _, app := range []basics.AppIndex{x.dao} {
					was = x.account(x.addrs[akitaOwner]).AppParams[app].GlobalState[list].Bytes
				}
				for _, n := range []int{-1, 0, 8, 16, 24, 31, 40, 47} {
					x.set(x.dao, list, nil)
					if n > len(was) {
						continue
					}
					if n >= 0 {
						x.set(x.dao, list, []byte(was[:n]))
					}
					for _, a := range x.each(false) {
						x.tries(a)
					}
				}
				x.set(x.dao, list, []byte(was))
			}
			user := x.addrs[akitaUser]
			for _, key := range []string{"controlled_address", "referrer", "spending_address"} {
				was := x.account(x.addrs[akitaOwner]).AppParams[x.home].GlobalState[key].Bytes
				for _, value := range [][]byte{nil, user[:], user[:31], {}} {
					x.set(x.home, key, nil)
					if value != nil {
						x.set(x.home, key, value)
					}
					for _, a := range x.each(false) {
						x.tries(a)
					}
				}
				x.set(x.home, key, []byte(was))
			}
			// Several of them too short.
			names := []string{"controlled_address", "spending_address", "referrer"}
			known := x.account(x.addrs[akitaOwner]).AppParams[x.home].GlobalState
			for _, sizes := range [][3]int{{0, 0, 0}, {31, 32, 0}, {0, 32, 0}, {32, 31, 0}, {32, 0, 0}, {0, 0, 31}, {31, 31, 1}, {0, 31, 32}} {
				for i, key := range names {
					x.set(x.home, key, nil)
					x.set(x.home, key, []byte(known[key].Bytes)[:min(sizes[i], len(known[key].Bytes))])
				}
				for _, a := range x.each(false) {
					x.tries(a)
				}
			}
			for _, key := range names {
				x.set(x.home, key, nil)
				x.set(x.home, key, []byte(known[key].Bytes))
			}
			for _, id := range []uint64{0, 1 << 40, uint64(x.gate)} {
				for _, a := range append(x.each(false), x.each(true)...) {
					a.ApplicationArgs[1] = word(id)
					x.tries(a)
				}
			}
			who := x.addrs[akitaOther]
			for _, home := range []uint64{0, uint64(x.author), uint64(x.gate), 1 << 40} {
				for _, akita := range []uint64{0, uint64(x.dao), uint64(x.gate)} {
					x.tries(x.call(socTip, word(akita), who[:], word(home)))
				}
			}
			for _, sum := range []uint64{0, 1 << 40, 1 << 63} { // more than the account has
				x.set(x.dao, "social_fees", words(sum, sum))
				for _, a := range x.each(false) {
					x.tries(a)
				}
			}
			x.set(x.dao, "wallet", nil)
			x.tries(x.byDAO(x.call(baseDAO, word(5))))
			x.set(x.dao, "wallet", uint64(x.wallet))
			x.seed(basics.StateSchema{NumUint: 1, NumByteSlice: 1}, map[string]any{"version": []byte("1.0")}, 1_000_000, nil)
			for _, a := range append(x.each(false), x.byDAO(x.call(baseDAO, word(5)))) {
				x.tries(a)
			}
		})

		// Applications that do not exist, fees that are too small, and answers
		// that are asked for in another way.
		run("edges", func(x *posters) {
			x.ready()
			sal, aal := words(uint64(x.parts[0]), uint64(x.parts[1]), uint64(x.parts[2]), uint64(x.parts[3])), words(1, 2, 3, 4, 5, uint64(x.gate), 7)
			who := x.addrs[akitaOther]
			for i := range 5 {
				list, name := slices.Clone(sal), "sal"
				copy(list[min(8*i, 24):], word(uint64(noSuchApp)))
				if i == 4 {
					list, name = slices.Clone(aal), "aal"
					copy(list[40:], word(uint64(noSuchApp)))
				}
				x.set(x.dao, name, list)
				for _, a := range x.each(false) {
					x.tries(a)
				}
				x.set(x.dao, "sal", sal)
				x.set(x.dao, "aal", aal)
			}
			for _, back := range []bool{true, false} {
				for _, a := range x.each(back) {
					if !x.poor(x.with(a)...) {
						x.t.Fatalf("%s: refused: %x", x.arm, a.ApplicationArgs[0])
					}
					if back {
						x.lend2()
					}
				}
			}
			missing := append(word(uint64(noSuchApp)), make([]byte, 24)...)
			kinds := func() {
				for kind := range uint64(6) {
					for _, ref := range [][]byte{x.key, missing, missing[:8], append(word(uint64(x.coins[0])), make([]byte, 24)...)} {
						for _, a := range slices.Concat(x.replies(false, ref, kind), x.reacts(false, ref, kind), []tx.Transaction{x.votes(false, ref, kind, 0x80)}) {
							x.tries(a)
						}
					}
				}
			}
			home := x.purse.Address()
			for _, post := range []bool{false, true} {
				x.world2(post, true, true, true)
				kinds()
				for _, raw := range [][]byte{home[:31], {}} {
					x.set(x.home, "spending_address", nil)
					x.set(x.home, "spending_address", raw)
					kinds()
				}
				x.set(x.home, "spending_address", nil)
				x.set(x.home, "spending_address", home[:])
			}
			for _, post := range []bool{false, true} {
				for _, profile := range []bool{false, true} {
					x.world2(post, profile, true, true)
					x.unnamed = true
					for _, a := range append(x.each(false), x.votes(false, x.key, 3, 0x80), x.votes(false, x.key, 3, 0)) {
						x.tries(a)
					}
					x.unnamed = false
				}
			}
			// A wallet that has few of its accounts.
			for lost := range 8 {
				for i, key := range []string{"controlled_address", "spending_address", "referrer"} {
					if lost>>i&1 == 1 {
						x.set(x.home, key, nil)
					}
				}
				for _, a := range x.each(false) {
					x.tries(a)
				}
				user := x.addrs[akitaUser]
				x.set(x.home, "controlled_address", user[:])
				x.set(x.home, "spending_address", home[:])
				x.set(x.home, "referrer", who[:])
			}
			x.profile(uint64(noSuchApp))
			for _, a := range x.each(false) {
				x.tries(a)
			}
			x.tries(x.call(socTip, word(uint64(noSuchApp)), who[:], word(uint64(x.author))))
			x.tries(x.call(socTip, word(uint64(x.dao)), who[:], word(uint64(noSuchApp))))
			x.set(x.dao, "wallet", uint64(noSuchApp))
			x.tries(x.byDAO(x.call(baseDAO, word(5))))
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *posters) {
				rng := rand.New(rand.NewPCG(seed, 9))
				x.ready()
				for range 200 {
					if rng.IntN(4) == 0 {
						x.world2(rng.IntN(2) == 0, rng.IntN(4) > 0, rng.IntN(4) > 0, rng.IntN(2) == 0)
					}
					back := rng.IntN(6) == 0
					all := append(x.each(back), x.votes(back, word(uint64(x.home)), 4, byte(rng.IntN(256))), x.votes(back, word(uint64(x.coins[0])), 2, byte(rng.IntN(256))), x.votes(back, x.key, rng.Uint64N(7), 0x80))
					x.tries(all[rng.IntN(len(all))])
				}
			})
		}
	})
	// An application always has a program, so the original never refuses one
	// without it.
	p.done(3110, 3120, 3121)
}

// wall has two lists of ways to pay.
func (x *posters) wall(first, second uint64) []byte {
	list := func(n uint64) []any {
		all := []any{}
		for i := range n {
			all = append(all, []any{byte(10), i, i + 5})
		}
		return all
	}
	return encode(x.t, "((uint8,uint64,uint64)[],(uint8,uint64,uint64)[])", []any{list(first), list(second)})
}

func TestM1AkitaSocialPlugin1(t *testing.T) {
	akitaSocialPluginTest(t, 1, "a58d15d2b3c01f32b0be3a79ffc1e4748693550e645cef517f67a5e0c66dbea3")
}

func TestM1AkitaSocialPlugin2(t *testing.T) {
	akitaSocialPluginTest(t, 2, "b9c7e0d91178d80b26df0aff01e8f3017a438052273ec9aef01116c130053e75")
}

// asset0 is an asset of which nothing exists.
func (x *posters) asset0() basics.AssetIndex {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = x.addrs[akitaOwner], 1000
	a.AssetParams = basics.AssetParams{Manager: x.addrs[akitaOwner]}
	return x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
}
