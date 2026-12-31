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

const graphDigest = "5c9919b47a8627101e1ccae7bee2dbbbae07326739622b62b082813436293cfe"

const (
	graphCreate   = "create(uint64,string)void"
	graphBlock    = "block(pay,address)void"
	graphUnblock  = "unblock(address)void"
	graphGated    = "gatedFollow(pay,appl,address)void"
	graphFollow   = "follow(pay,address)void"
	graphUnfollow = "unfollow(address)void"
	graphBlocked  = "isBlocked(address,address)bool"
	graphFollows  = "isFollowing(address,address)bool"
	graphIndex    = "getFollowIndex(address,address)uint64"

	socialGetMeta   = "getMeta(address)(bool,uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64,uint64,uint64)"
	socialFollowers = "updateFollowerMeta(address,uint64,uint64)void"
	gateMustCheck   = "mustCheck(address,uint64,byte[][])void"
)

type graph struct {
	*socWorld
	social, moderation, gate basics.AppIndex
}

func newGraph(w *world) *graph {
	x := &graph{socWorld: newSoc(w, basics.StateSchema{NumUint: 1, NumByteSlice: 1}, 0, "social", "moderation", "gate")}
	x.social, x.moderation, x.gate = x.named["social"], x.named["moderation"], x.named["gate"]
	x.set(x.dao, "sal", words(uint64(x.social), 2, 3, uint64(x.moderation)))
	x.set(x.dao, "aal", words(1, 2, 3, 4, 5, uint64(x.gate)))
	x.answers(x.moderation, modBanned, []byte(ok4+"\x00"))
	x.answersFor(x.moderation, modBanned, x.addrs[socBob][:], []byte(ok4+"\x80"))
	x.answers(x.social, socialGetMeta, slices.Concat([]byte(ok4), socMeta(5, 3, 0, 0)))
	x.answersFor(x.social, socialGetMeta, x.addrs[socCarol][:], slices.Concat([]byte(ok4), socMeta(0, 1, 0x80, 88)))
	x.answers(x.social, socialFollowers, nil)
	x.answers(x.gate, gateMustCheck, nil)
	x.joined(x.gate)
	return x
}

// socMeta is what the social contract knows of a user.
func socMeta(index, count uint64, automated byte, gate uint64) []byte {
	return slices.Concat([]byte{0x80}, words(11, 12, 13, 14, index, count), []byte{automated}, words(gate, 16, 17))
}

func pairBox(prefix string, a, b basics.Address) string {
	return prefix + string(a[:16]) + string(b[:16])
}

// call names the boxes between the sender and the last account.
func (x *graph) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.social, x.moderation}
	one, two := a.Sender, a.Sender
	if n := len(args); n > 0 && len(args[n-1]) == 32 {
		two = basics.Address(args[n-1])
		if n > 1 {
			one = basics.Address(args[0])
		}
	}
	for _, name := range []string{pairBox("f", two, one), pairBox("b", one, two), pairBox("b", two, one)} {
		if !slices.ContainsFunc(a.Boxes, func(b tx.BoxRef) bool { return string(b.Name) == name }) {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(name)})
		}
	}
	a.Fee.Raw = 8000
	return a
}

func (x *graph) paid(amount uint64, call tx.Transaction) []tx.Transaction {
	pay := x.pay(socAlice, amount)
	pay.Sender = call.Sender
	return []tx.Transaction{pay, call}
}

func (x *graph) gated(from int, gate uint64, call tx.Transaction) []tx.Transaction {
	who := x.addrs[from]
	check := x.to(x.gate, socSelector(gateMustCheck), who[:], word(gate), []byte{0, 0})
	check.Sender = who
	return []tx.Transaction{x.paid(31_700, call)[0], check, call}
}

// ready: Alice follows Carol and blocks the stranger.
func (x *graph) ready(dao any) {
	state := map[string]any{"version": []byte("1")}
	if dao != nil {
		state["akita_dao"] = dao
	}
	x.place(state, map[string][]byte{pairBox("f", x.addrs[socCarol], x.addrs[socAlice]): word(4), pairBox("b", x.addrs[socAlice], x.addrs[socStranger]): {}})
}

func (x *graph) everything() [][]tx.Transaction {
	who := func(i int) []byte { return x.addrs[i][:] }
	return [][]tx.Transaction{
		x.paid(31_700, x.call(socAlice, graphFollow, who(socOwner))),
		x.gated(socAlice, 0, x.call(socAlice, graphGated, who(socOwner))),
		x.gated(socAlice, 88, x.call(socAlice, graphGated, who(socCarol))), // follows already
		x.gated(socOwner, 88, x.call(socOwner, graphGated, who(socCarol))),
		x.paid(31_700, x.call(socAlice, graphFollow, who(socCarol))), // has a gate
		x.paid(31_700, x.call(socStranger, graphFollow, who(socAlice))), x.paid(31_700, x.call(socAlice, graphFollow, who(socAlice))),
		x.paid(31_700, x.call(socCarol, graphFollow, who(socAlice))), x.paid(31_700, x.call(socBob, graphFollow, who(socAlice))),
		{x.call(socAlice, graphUnfollow, who(socCarol))}, {x.call(socAlice, graphUnfollow, who(socOwner))},
		x.paid(15_700, x.call(socAlice, graphBlock, who(socCarol))), x.paid(15_700, x.call(socAlice, graphBlock, who(socStranger))),
		x.paid(15_700, x.call(socAlice, graphBlock, who(socAlice))), x.paid(15_700, x.call(socBob, graphBlock, who(socAlice))),
		{x.call(socAlice, graphUnblock, who(socStranger))}, {x.call(socAlice, graphUnblock, who(socCarol))},
		{x.call(socOwner, graphBlocked, who(socAlice), who(socStranger))}, {x.call(socOwner, graphFollows, who(socAlice), who(socCarol))},
		{x.call(socOwner, graphIndex, who(socAlice), who(socCarol))}, {x.call(socOwner, graphIndex, who(socCarol), who(socAlice))},
	}
}

func TestM1AkitaGraph(t *testing.T) {
	socPilot(t, "graph", graphDigest, socEmpty, func(p *pilot) {
		run := func(name string, body func(x *graph)) {
			p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newGraph(w)) }, calm)
		}
		run("life", graphLife)
		run("create", func(x *graph) {
			x.born(x.creation(graphCreate, word(uint64(x.dao)), dynamic([]byte("1.0"))), 2)
		})
		run("forms", func(x *graph) {
			x.ready(uint64(x.dao))
			for _, group := range x.everything() {
				x.probe(group)
				x.fees(group)
			}
		})
		run("common", func(x *graph) { x.ready(uint64(x.dao)); x.common(x.call) })
		run("shared", func(x *graph) { x.ready(uint64(x.dao)); x.sharedMethods(x.call) })
		run("lists", func(x *graph) {
			x.ready(uint64(x.dao))
			sal, aal := words(uint64(x.social), 2, 3, uint64(x.moderation)), words(1, 2, 3, 4, 5, uint64(x.gate))
			x.stored(x.ready, x.everything, map[string][]any{
				"sal": {sal, nil, uint64(3), []byte{}, sal[:7], sal[:8], sal[:31], words(uint64(x.social), 2, 3, 0), words(uint64(x.social), 2, 3, 1<<50), words(0, 2, 3, uint64(x.moderation)), words(1<<50, 2, 3, uint64(x.moderation))},
				"aal": {aal, nil, uint64(3), []byte{}, aal[:47], words(1, 2, 3, 4, 5, uint64(x.social))},
			})
		})

		// Each part of the call of the gate.
		run("gate", func(x *graph) {
			x.ready(uint64(x.dao))
			for _, change := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { a.ApplicationID = x.social },
				func(a *tx.Transaction) { a.OnCompletion = tx.CloseOutOC },
				func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:3] },
				func(a *tx.Transaction) { a.ApplicationArgs = append(a.ApplicationArgs, nil) },
				func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method("check(address,uint64,byte[][])bool")) },
				func(a *tx.Transaction) { a.ApplicationArgs[1] = x.addrs[socAlice][:] },
				func(a *tx.Transaction) { a.ApplicationArgs[2] = word(87) },
				func(a *tx.Transaction) { a.ApplicationArgs[2] = []byte{88} },
				func(a *tx.Transaction) { a.ApplicationArgs[3] = []byte("proof") },
			} {
				group := x.gated(socOwner, 88, x.call(socOwner, graphGated, x.addrs[socCarol][:]))
				group[1].ApplicationArgs = slices.Clone(group[1].ApplicationArgs)
				change(&group[1])
				x.dry(group...)
			}
		})

		run("answers", func(x *graph) {
			x.ready(uint64(x.dao))
			all := func() {
				for _, group := range x.everything()[:17] {
					x.dry(group...)
				}
			}
			for _, with := range append(socMalformed([]byte{0}), []byte(ok4+"\x01"), []byte(ok4+"\x7f"), []byte(ok4+"\xff")) {
				x.answers(x.moderation, modBanned, with)
				all()
			}
			x.answers(x.moderation, modBanned, []byte(ok4+"\x00"))
			metas := socMalformed(socMeta(5, 3, 0, 0))
			for _, automated := range []byte{1, 0x7f, 0x80, 0xff} {
				metas = append(metas, slices.Concat([]byte(ok4), socMeta(5, 3, automated, 0)))
			}
			for _, n := range [][2]uint64{{0, 0}, {^uint64(0), 1}, {1, ^uint64(0)}, {^uint64(0) - 1, ^uint64(0) - 1}} {
				metas = append(metas, slices.Concat([]byte(ok4), socMeta(n[0], n[1], 0, 0)))
			}
			for _, with := range metas {
				x.answers(x.social, socialGetMeta, with)
				all()
				x.answersFor(x.social, socialGetMeta, x.addrs[socCarol][:], with)
				all()
				x.answersFor(x.social, socialGetMeta, x.addrs[socCarol][:], slices.Concat([]byte(ok4), socMeta(0, 1, 0x80, 88)))
			}
			x.answers(x.social, socialGetMeta, slices.Concat([]byte(ok4), socMeta(5, 3, 0, 0)))
			x.answers(x.social, socialFollowers, []byte("anything"))
			all()
			for i, signature := range []string{socialFollowers, modBanned} {
				id := []basics.AppIndex{x.social, x.moderation}[i]
				x.set(id, socSelector(signature), uint64(0)) // refuses
				all()
				x.answers(id, signature, []byte(ok4+"\x00"))
			}
			x.set(x.social, socSelector(socialGetMeta), uint64(0))
			all()
		})
		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *graph) { graphRandom(x, seed) })
		}
	})
}

// graphLife checks results that are known without the original.
func graphLife(x *graph) {
	who := func(i int) []byte { return x.addrs[i][:] }
	no, yes := []byte{0}, []byte{0x80}
	x.must("create", x.creation(graphCreate, word(uint64(x.dao)), dynamic([]byte("1.0"))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(uint64(x.dao))})
	x.must("setup.fund", x.pay(socOwner, 1_000_000))
	x.good(x.call(socStranger, socOpUp))
	follows := func(want []byte) {
		x.t.Helper()
		x.says(want, x.call(socStranger, graphFollows, who(socAlice), who(socOwner)))
	}
	// The last inner call of a change tells the social contract about it.
	told := func(at int, index, count uint64, group ...tx.Transaction) {
		x.t.Helper()
		in := socInners(x.good(group...))
		if got := in[at].Txn; got.ApplicationID != x.social || !slices.EqualFunc(got.ApplicationArgs, [][]byte{unhex(method(socialFollowers)), who(socOwner), word(index), word(count)}, slices.Equal) {
			x.t.Fatalf("%s: told %x", x.arm, got.ApplicationArgs)
		}
	}
	follow := x.paid(31_700, x.call(socAlice, graphFollow, who(socOwner)))
	follows(no)
	told(4, 6, 4, follow...)
	follows(yes)
	x.says(word(6), x.call(socStranger, graphIndex, who(socAlice), who(socOwner)))
	x.refuses("AFLW", follow...)
	x.refuses("NFLW", x.call(socOwner, graphUnfollow, who(socAlice)))
	told(2, 5, 2, x.call(socAlice, graphUnfollow, who(socOwner)))
	follows(no)
	x.refuses("NFLW", x.call(socAlice, graphUnfollow, who(socOwner)))
	x.refuses("IPAY", x.paid(31_699, x.call(socAlice, graphFollow, who(socOwner)))...)
	x.refuses("SFLW", x.paid(31_700, x.call(socAlice, graphFollow, who(socAlice)))...)
	x.refuses("BAND", x.paid(31_700, x.call(socBob, graphFollow, who(socOwner)))...)
	x.refuses("AUTO", x.paid(31_700, x.call(socCarol, graphFollow, who(socOwner)))...)
	x.refuses("HGTE", x.paid(31_700, x.call(socAlice, graphFollow, who(socCarol)))...)
	x.refuses("FGTE", x.gated(socAlice, 87, x.call(socAlice, graphGated, who(socCarol)))...)
	x.good(x.gated(socAlice, 88, x.call(socAlice, graphGated, who(socCarol)))...)
	x.says(word(1), x.call(socStranger, graphIndex, who(socAlice), who(socCarol)))

	block := x.paid(15_700, x.call(socOwner, graphBlock, who(socAlice)))
	x.good(block...)
	x.good(append(block, x.call(socStranger, socOpUp))...) // once more changes nothing
	x.says(yes, x.call(socStranger, graphBlocked, who(socOwner), who(socAlice)))
	x.says(no, x.call(socStranger, graphBlocked, who(socAlice), who(socOwner)))
	x.refuses("BLKD", follow...)
	x.refuses("SBLK", x.paid(15_700, x.call(socAlice, graphBlock, who(socAlice)))...)
	x.refuses("BAND", x.paid(15_700, x.call(socBob, graphBlock, who(socAlice)))...)
	x.refuses("IPAY", x.paid(15_701, x.call(socAlice, graphBlock, who(socOwner)))...)
	x.refuses("BAND", x.call(socBob, graphUnblock, who(socAlice)))
	x.refuses("BAND", x.call(socBob, graphUnfollow, who(socAlice)))
	in := socInners(x.good(x.call(socOwner, graphUnblock, who(socAlice))))
	if back := in[len(in)-1].Txn; back.Receiver != x.addrs[socOwner] || back.Amount.Raw != 15_700 || back.Fee.Raw != 0 {
		x.t.Fatal(x.arm, "refund", back)
	}
	x.refuses("UNBK", x.call(socOwner, graphUnblock, who(socAlice)))
	x.good(follow...)
	x.good(x.byWallet(x.call(socOwner, socMove, word(77))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(77)})
}

func graphRandom(x *graph, seed uint64) {
	r := socRandom(seed)
	x.ready(uint64(x.dao))
	for range 300 {
		if r.IntN(10) == 0 {
			x.answers(x.social, socialGetMeta, slices.Concat([]byte(ok4), socMeta(r.Uint64N(9), r.Uint64N(3), 0, socPick(r, uint64(0), 0, 5))))
		}
		from := socPick(r, socOwner, socAlice, socAlice, socStranger, socCarol, socBob)
		who, other := x.addrs[r.IntN(socStranger+1)][:], x.addrs[r.IntN(socStranger+1)][:]
		x.try(socPick(r,
			x.paid(31_700, x.call(from, graphFollow, who)), x.paid(31_700, x.call(from, graphFollow, who)),
			x.gated(from, socPick(r, uint64(0), 5, 88), x.call(from, graphGated, who)),
			[]tx.Transaction{x.call(from, graphUnfollow, who)}, []tx.Transaction{x.call(from, graphUnblock, who)},
			x.paid(15_700, x.call(from, graphBlock, who)), x.paid(15_699+uint64(r.IntN(3)), x.call(from, graphBlock, who)),
			[]tx.Transaction{x.call(from, graphBlocked, who, other)}, []tx.Transaction{x.call(from, graphFollows, who, other)},
			[]tx.Transaction{x.call(from, graphIndex, who, other)})...)
	}
}
