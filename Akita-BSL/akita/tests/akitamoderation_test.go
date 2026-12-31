//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const moderationDigest = "d8436a0d4db30a530f757fbe53d14671fc0e33faf2a3d36489b9a7f61fd07cd0"

const (
	modCreate  = "create(string,uint64)void"
	modAdd     = "addModerator(address)void"
	modRemove  = "removeModerator(address)void"
	modBan     = "ban(address,uint64)void"
	modUnban   = "unban(address)void"
	modFlag    = "flagPost(byte[32])void"
	modUnflag  = "unflagPost(byte[32])void"
	modContent = "setModeratorContentFlags(byte[32],uint64)void"
	modAction  = "addAction(uint64,byte[36])void"
	modNone    = "removeAction(uint64)void"
	modBanned  = "isBanned(address)bool"
	modIs      = "isModerator(address)bool"
	modMeta    = "moderatorMeta(address)(bool,uint64)"

	socialGetPost = "getPost(byte[32])(address,uint64,uint64,bool,uint64,bool,uint8,uint64,uint64,byte[])"
	socialSetPost = "setPostModeration(byte[32],bool,uint64)void"
)

type moderation struct {
	*socWorld
	social basics.AppIndex
}

func newModeration(w *world) *moderation {
	x := &moderation{socWorld: newSoc(w, basics.StateSchema{NumUint: 1, NumByteSlice: 1}, 0, "social")}
	x.social = x.named["social"]
	x.set(x.dao, "sal", words(uint64(x.social), 2, 3, 4))
	x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), x.post(0, 0, 9)))
	x.answers(x.social, socialSetPost, nil)
	return x
}

// post is what the social contract knows of a post. The flags are whole bytes.
func (x *moderation) post(wall, against byte, flags uint64) []byte {
	return slices.Concat(x.addrs[socAlice][:], words(1_700_000_000, 3), []byte{wall}, word(4), []byte{against, 1}, words(5, flags), []byte{0, 77}, dynamic([]byte("cid")))
}

// call names all that a method can use for an account and an action.
func (x *moderation) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.social}
	boxes := []string{"d" + string(a.Sender[:])}
	if len(args) > 0 {
		for _, prefix := range []string{"d", "n", "a"} {
			if n := prefix + string(args[0]); len(args[0]) == map[string]int{"d": 32, "n": 32, "a": 8}[prefix] && !slices.Contains(boxes, n) {
				boxes = append(boxes, n)
			}
		}
	}
	for _, n := range boxes {
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(n)})
	}
	a.Fee.Raw = 5000
	return a
}

// ready has Alice as a moderator, Bob banned until a time, and action 7.
func (x *moderation) ready() {
	x.place(map[string]any{"akita_dao": uint64(x.dao), "version": []byte("1")}, map[string][]byte{
		"d" + string(x.addrs[socAlice][:]): word(0), "n" + string(x.addrs[socBob][:]): word(1_800_000_000), "a" + string(word(7)): slices.Repeat([]byte{7}, 36)})
}

func (x *moderation) everything() []tx.Transaction {
	who := func(i int) []byte { return x.addrs[i][:] }
	ref := slices.Repeat([]byte{8}, 32)
	return []tx.Transaction{
		x.byWallet(x.call(socOwner, modAdd, who(socCarol))), x.byWallet(x.call(socOwner, modAdd, who(socAlice))),
		x.byWallet(x.call(socOwner, modRemove, who(socAlice))), x.byWallet(x.call(socOwner, modRemove, who(socCarol))),
		x.call(socAlice, modBan, who(socCarol), word(5)), x.call(socAlice, modBan, who(socBob), word(5)),
		x.call(socAlice, modUnban, who(socBob)), x.call(socAlice, modUnban, who(socCarol)),
		x.call(socAlice, modFlag, ref), x.call(socAlice, modUnflag, ref), x.call(socAlice, modContent, ref, word(6)),
		x.byWallet(x.call(socOwner, modAction, word(9), slices.Repeat([]byte{9}, 36))), x.byWallet(x.call(socOwner, modAction, word(7), slices.Repeat([]byte{9}, 36))),
		x.byWallet(x.call(socOwner, modNone, word(7))), x.byWallet(x.call(socOwner, modNone, word(9))),
		x.call(socStranger, modBanned, who(socBob)), x.call(socStranger, modBanned, who(socCarol)),
		x.call(socStranger, modIs, who(socAlice)), x.call(socStranger, modIs, who(socCarol)),
		x.call(socStranger, modMeta, who(socAlice)), x.call(socStranger, modMeta, who(socCarol)),
	}
}

func TestM1AkitaModeration(t *testing.T) {
	socPilot(t, "moderation", moderationDigest, socTrue, func(p *pilot) {
		run := func(name string, body func(x *moderation)) {
			p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newModeration(w)) }, calm)
		}
		run("life", moderationLife)
		run("create", func(x *moderation) {
			born := x.creation(modCreate, dynamic([]byte("1.0")), word(uint64(x.dao)))
			x.id = 1
			fail := x.app(socStranger, "deadbeef")
			for _, args := range [][][]byte{{}, {unhex(method(modCreate))}, {unhex(method(modCreate)), {0, 0}}, {unhex(method(modCreate)), {0, 1}, word(1)}, {unhex(method(modCreate)), {0}, word(1)},
				{unhex(method(modCreate)), {0, 0}, make([]byte, 7)}, {unhex(method(modCreate)), {0, 0}, word(1), {1}}, {unhex(method(modAdd)), {0, 0}, word(1)}, {unhex(method(socUpdate)), {0, 0}, word(1)}, {{1, 2, 3}}} {
				a := born
				a.ApplicationArgs = args
				x.runAt(0, "create", a, fail)
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.DeleteApplicationOC, tx.UpdateApplicationOC} {
				a := born
				a.OnCompletion = oc
				x.runAt(0, "create", a, fail)
			}
			for _, schema := range []basics.StateSchema{{}, {NumUint: 1}, {NumByteSlice: 1}} {
				a := born
				a.GlobalStateSchema = schema
				x.runAt(0, "create", a, fail)
			}
			a := born
			a.ApplicationArgs = [][]byte{unhex(method(modCreate)), dynamic(make([]byte, 122)), word(1)}
			x.runAt(0, "create", a, fail)
		})
		run("forms", func(x *moderation) {
			x.ready()
			for _, a := range x.everything() {
				x.probe([]tx.Transaction{a})
			}
			x.gone(x.everything()[:15]...)
		})
		run("common", func(x *moderation) { x.ready(); x.common(x.call) })

		// Values that the DAO lacks or has in another form.
		run("lists", func(x *moderation) {
			x.ready()
			ref := slices.Repeat([]byte{8}, 32)
			for _, sal := range []any{nil, uint64(3), []byte{}, word(uint64(x.social))[:7], word(uint64(x.social)), words(0, 2), words(1<<50, 2), words(uint64(x.plugin))} {
				x.set(x.dao, "sal", sal)
				x.dry(x.call(socAlice, modFlag, ref))
				x.dry(x.call(socAlice, modContent, ref, word(1)))
			}
			x.set(x.dao, "sal", words(uint64(x.social)))
			for _, dao := range []uint64{0, uint64(x.social), 1 << 50} {
				x.place(map[string]any{"akita_dao": dao, "version": []byte("1")}, map[string][]byte{"d" + string(x.addrs[socAlice][:]): word(0)})
				for _, a := range x.everything() {
					x.dry(a)
				}
			}
			x.place(map[string]any{"version": []byte("1")}, map[string][]byte{"d" + string(x.addrs[socAlice][:]): word(0)})
			for _, a := range x.everything() {
				x.dry(a)
			}
			a := x.byWallet(x.call(socOwner, socUpdate, dynamic([]byte("2"))))
			a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
			x.dry(a)
			x.dry(x.byWallet(x.call(socOwner, socMove, word(1))))
		})

		// Every answer of the social contract.
		run("answers", func(x *moderation) {
			x.ready()
			ref := slices.Repeat([]byte{8}, 32)
			all := func() {
				for _, a := range []tx.Transaction{x.call(socAlice, modFlag, ref), x.call(socAlice, modUnflag, ref), x.call(socAlice, modContent, ref, word(6))} {
					x.dry(a)
				}
			}
			for _, wall := range []byte{0, 0x80, 0xff} {
				for _, against := range []byte{0, 1, 0x7f, 0x80, 0xff} {
					x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), x.post(wall, against, 1<<40)))
					all()
				}
			}
			good := x.post(0, 0, 3)
			for _, with := range socMalformed(good) {
				x.answers(x.social, socialGetPost, with)
				all()
			}
			for at := 75; at < 79; at++ { // the offset and the length of the reference
				for _, by := range []byte{1, 255} {
					bad := slices.Clone(good)
					bad[at] += by
					x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), bad))
					all()
				}
			}
			for n := range len(good) {
				x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), good[:n]))
				x.dry(x.call(socAlice, modContent, ref, word(6)))
			}
			x.set(x.social, socSelector(socialGetPost), uint64(0))
			all()
			x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), good))
			x.set(x.social, socSelector(socialSetPost), uint64(0))
			all()
			x.answers(x.social, socialSetPost, []byte("anything"))
			all()
		})
		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *moderation) { moderationRandom(x, seed) })
		}
	})
}

// moderationLife checks results that are known without the original.
func moderationLife(x *moderation) {
	who := func(i int) []byte { return x.addrs[i][:] }
	no, yes := []byte{0}, []byte{0x80}
	x.covers([]tx.Transaction{x.call(socAlice, modAdd, who(socAlice))})
	x.must("create", x.creation(modCreate, dynamic([]byte("1.0")), word(uint64(x.dao))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(uint64(x.dao))})
	x.must("setup.fund", x.pay(socOwner, 1_000_000))
	x.good(x.call(socStranger, socOpUp))
	x.says(no, x.call(socStranger, modIs, who(socAlice)))
	x.says(make([]byte, 9), x.call(socStranger, modMeta, who(socAlice)))
	x.refuses("NDAO", x.call(socAlice, modAdd, who(socAlice)))
	x.good(x.byWallet(x.call(socOwner, modAdd, who(socAlice))))
	x.refuses("EMOD", x.byWallet(x.call(socOwner, modAdd, who(socAlice))))
	x.says(yes, x.call(socStranger, modIs, who(socAlice)))
	x.says(append([]byte{0x80}, word(0)...), x.call(socStranger, modMeta, who(socAlice)))
	x.refuses("NMOD", x.call(socBob, modBan, who(socBob), word(1)))
	until := x.now() + 1000
	x.good(x.call(socAlice, modBan, who(socBob), word(until)))
	x.refuses("EBAN", x.call(socAlice, modBan, who(socBob), word(until)))
	x.says(yes, x.call(socStranger, modBanned, who(socBob)))
	x.says(no, x.call(socStranger, modBanned, who(socCarol)))
	x.good(x.call(socAlice, modUnban, who(socBob)))
	x.refuses("NBAN", x.call(socAlice, modUnban, who(socBob)))
	x.refuses("NMOD", x.call(socBob, modUnban, who(socBob)))
	// At the last second somebody is not banned any more.
	before := x.now()
	x.good(x.call(socStranger, socOpUp))
	each := x.now() - before // the time that a group takes
	for late := range uint64(3) {
		x.good(x.call(socAlice, modBan, who(socBob), word(x.now()+each+late-1)))
		x.says(map[bool][]byte{true: yes, false: no}[late == 2], x.call(socStranger, modBanned, who(socBob)))
		x.good(x.call(socAlice, modUnban, who(socBob)))
	}
	ref := slices.Repeat([]byte{8}, 32)
	sent := func(a tx.Transaction, flagged []byte, flags uint64) {
		x.t.Helper()
		in := socInners(x.good(a))
		if last := in[len(in)-1].Txn; len(in) != 2 || last.ApplicationID != x.social || last.Fee.Raw != 0 || !slices.EqualFunc(last.ApplicationArgs, [][]byte{unhex(method(socialSetPost)), ref, flagged, word(flags)}, slices.Equal) {
			x.t.Fatalf("%s: sent %x", x.arm, last.ApplicationArgs)
		}
	}
	x.refuses("NMOD", x.call(socBob, modFlag, ref))
	x.refuses("NMOD", x.call(socBob, modUnflag, ref))
	x.refuses("NMOD", x.call(socBob, modContent, ref, word(1)))
	sent(x.call(socAlice, modFlag, ref), yes, 9)
	sent(x.call(socAlice, modUnflag, ref), no, 9)
	sent(x.call(socAlice, modContent, ref, word(6)), no, 6)
	x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), x.post(0, 0x80, 1)))
	sent(x.call(socAlice, modUnflag, ref), no, 1)
	sent(x.call(socAlice, modContent, ref, word(6)), yes, 6)
	cid := slices.Repeat([]byte{4}, 36)
	x.refuses("NDAO", x.call(socAlice, modAction, word(3), cid))
	x.good(x.byWallet(x.call(socOwner, modAction, word(3), cid)))
	x.refuses("EACT", x.byWallet(x.call(socOwner, modAction, word(3), cid)))
	if !slices.Equal(x.box("a"+string(word(3))), cid) {
		x.t.Fatal(x.arm, "action")
	}
	x.refuses("NDAO", x.call(socAlice, modNone, word(3)))
	x.good(x.byWallet(x.call(socOwner, modNone, word(3))))
	x.refuses("EACT", x.byWallet(x.call(socOwner, modNone, word(3))))
	x.refuses("NDAO", x.call(socAlice, modRemove, who(socAlice)))
	x.good(x.byWallet(x.call(socOwner, modRemove, who(socAlice))))
	x.refuses("NMOD", x.byWallet(x.call(socOwner, modRemove, who(socAlice))))
	x.good(x.byWallet(x.call(socOwner, socMove, word(77))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(77)})
}

// moderationRandom sends calls with arguments from small sets, so that they
// meet the same accounts, posts and actions again.
func moderationRandom(x *moderation, seed uint64) {
	r := socRandom(seed)
	x.ready()
	for range 300 {
		if r.IntN(10) == 0 {
			x.answers(x.social, socialGetPost, slices.Concat([]byte(ok4), x.post(socPick(r, byte(0), 0x80), socPick(r, byte(0), 0x80), r.Uint64())))
		}
		who := x.addrs[r.IntN(socStranger+1)][:]
		ref := slices.Repeat([]byte{byte(r.IntN(3))}, 32)
		from := socPick(r, socAlice, socAlice, socAlice, socCarol, socBob)
		a := socPick(r,
			x.byWallet(x.call(socOwner, modAdd, who)), x.byWallet(x.call(socOwner, modRemove, who)),
			x.call(from, modBan, who, word(x.now()+uint64(r.IntN(9)))), x.call(from, modUnban, who),
			x.call(from, modFlag, ref), x.call(from, modUnflag, ref), x.call(from, modContent, ref, word(r.Uint64())),
			x.byWallet(x.call(socOwner, modAction, word(uint64(r.IntN(3))), slices.Repeat(ref, 2)[:36])), x.byWallet(x.call(socOwner, modNone, word(uint64(r.IntN(3))))),
			x.call(from, modBanned, who), x.call(from, modIs, who), x.call(from, modMeta, who))
		if r.IntN(8) == 0 {
			a.Sender = x.addrs[r.IntN(socStranger+1)]
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte("d" + string(a.Sender[:]))})
		}
		x.try(a)
	}
}
