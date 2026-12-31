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

const raffleDigest = "14c4f2ab18d37113cbd1707b9b3fb7542a4c02db9bc33b6acf53a649a4a6cfde"

const (
	raffleCreate = "create(string,string,uint64,uint64)void"
	raffleNew    = "newRaffle(pay,axfer,uint64,uint64,uint64,uint64,uint64,uint64,address,string,byte[32][],uint64)uint64"
	raffleNewBox = "newPrizeBoxRaffle(appl,pay,uint64,uint64,uint64,uint64,uint64,uint64,address,uint64)uint64"
	raffleDelete = "deleteRaffle(uint64)void"
	raffleEscrow = "updateAkitaDAOEscrow(uint64)void"
	raffleMBR    = "mbr()(uint64,uint64,uint64)"

	childDelete = "deleteApplication()void"
	impactOf    = "getUserImpact(address)uint64"
)

// raffles is a factory of raffles in the world of the marketplace. The raffles
// that it creates run the program of the original.
type raffles struct {
	*akitaMarket
	impact basics.AppIndex
}

func newRaffles(w *world) *raffles {
	x := &raffles{akitaMarket: newMarket(w)}
	x.pages, x.quiet = 3, true
	x.w0(func() { x.impact = x.stand("impact") })
	x.set(x.dao, "sal", words(1, 2, uint64(x.impact), 4))
	x.set(x.dao, "nft_fees", raffleFees(250_000))
	x.answers(x.impact, impactOf, []byte(ok4+string(word(100))))
	return x
}

// w0 runs a setup while no contract is under test yet.
func (x *socWorld) w0(setup func()) {
	was := x.id
	x.id = 1
	setup()
	x.id = was
}

func raffleFees(creation uint64) []byte {
	return words(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, creation, 1_000, 5_000, 2_000)
}

func (x *raffles) ready(dao any) { x.readyWith(dao, uint64(x.escrow), teal(x.t, 11, socStand)) }

// call has nine empty calls before it. The first names the applications, and the
// others make room for the boxes of a new raffle, 128 KiB.
func (x *raffles) call(from int, signature string, args ...[]byte) []tx.Transaction {
	group := x.akitaMarket.call(from, signature, args...)
	var room []tx.Transaction
	for i := range raffleRoom - 1 {
		a := x.app(socStranger, method(socOpUp))
		a.Boxes = make([]tx.BoxRef, 8)
		if i == 0 {
			a.ForeignApps, a.Boxes = []basics.AppIndex{x.impact}, a.Boxes[:7]
		}
		room = append(room, a)
	}
	group[1].Fee.Raw = 40_000
	return between(group, room...)
}

const raffleRoom = 9

// raffleBefore puts transactions right before the last call.
func raffleBefore(group []tx.Transaction, before ...tx.Transaction) []tx.Transaction {
	last := len(group) - 1
	return slices.Concat(group[:last], before, group[last:])
}

type terms struct {
	asset, start, end, min, max, gate uint64
	marketplace                       int
	name                              string
	proof                             int
	weights                           uint64
}

func (x *raffles) terms(o terms) [][]byte {
	return [][]byte{word(o.asset), word(o.start), word(o.end), word(o.min), word(o.max), word(o.gate), x.addrs[o.marketplace][:]}
}

func (x *raffles) raffle(paid uint64, o terms) []tx.Transaction {
	proof := append([]byte{0, byte(o.proof)}, slices.Repeat([]byte{7}, 32*o.proof)...)
	args := append(x.terms(o), dynamic([]byte(o.name)), proof, word(o.weights))
	return raffleBefore(x.call(socAlice, raffleNew, args...), x.pay(socAlice, paid), x.sends(x.prize, 50))
}

func (x *raffles) raffleBox(paid uint64, o terms) []tx.Transaction {
	box := x.app(socAlice, method(prizeTransfer), addressOf(x.id))
	box.ApplicationID = x.prizeBox
	return raffleBefore(x.call(socAlice, raffleNewBox, append(x.terms(o), word(o.weights))...), box, x.pay(socAlice, paid))
}

// The deposits while nobody has joined an asset, for four lists of weights.
const (
	raffleLists   = 4 * 13_113_300
	raffleBase    = 250_000 + 1_427_000 + 100_000 + raffleLists
	raffleForAlgo = raffleBase + 100_000 + 2*60_600 + 100_000
	raffleForCoin = raffleBase + 200_000 + 6*60_600 + 200_000
	raffleBoxAlgo = raffleBase + 60_600
	raffleBoxCoin = raffleBase + 100_000 + 4*60_600 + 100_000
)

func lasting(asset basics.AssetIndex, proof int) terms {
	return terms{asset: uint64(asset), start: 1, end: 1 << 40, min: 2, max: 9, gate: 3, marketplace: socCarol, name: "a name", proof: proof, weights: 4}
}

func (x *raffles) everything() [][]tx.Transaction {
	return [][]tx.Transaction{
		x.raffle(raffleForAlgo, lasting(0, 0)), x.raffle(raffleForCoin, lasting(x.coin, 2)),
		x.raffleBox(raffleBoxAlgo, lasting(0, 0)), x.raffleBox(raffleBoxCoin, lasting(x.coin, 0)),
		x.akitaMarket.call(socAlice, raffleDelete, word(uint64(x.open))),
		x.joins(500_000, x.coin),
		x.akitaMarket.call(socAlice, escrowCost, word(uint64(x.coin))),
		{x.byWallet(x.shared(socOwner, raffleEscrow, word(5)))},
		{x.byWallet(x.shared(socOwner, factoryInit, dynamic([]byte("c2")), word(900)))},
		x.loads(make([]byte, 100)),
		{x.byWallet(x.shared(socOwner, factoryUnload))},
		{x.shared(socStranger, raffleMBR)},
	}
}

// room is which members of a group only make room.
func raffleFixed(group []tx.Transaction) []int {
	var fixed []int
	for i, a := range group[:len(group)-1] {
		if len(a.ApplicationArgs) == 1 && string(a.ApplicationArgs[0]) == string(unhex(method(socOpUp))) {
			fixed = append(fixed, i)
		}
	}
	return fixed
}

func TestM1AkitaRaffleFactory(t *testing.T) {
	socPilot(t, "raffle", raffleDigest, socEmpty, func(p *pilot) {
		run := func(name string, body func(x *raffles)) {
			p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newRaffles(w)) }, calm)
		}
		run("life", raffleLife)
		run("create", func(x *raffles) {
			good := x.creation(raffleCreate, dynamic([]byte("1.0")), dynamic([]byte("c1")), word(uint64(x.dao)), word(uint64(x.escrow)))
			x.born(good, 1)
			good.ApplicationArgs = slices.Clone(good.ApplicationArgs)
			good.ApplicationArgs[2] = dynamic(make([]byte, 107))
			x.runAt(0, "create", good, x.app(socStranger, "deadbeef"))
		})
		for part := range 4 {
			run(fmt.Sprint("forms-", part), func(x *raffles) {
				x.ready(uint64(x.dao))
				for i, group := range x.everything() {
					if i%4 != part {
						continue
					}
					x.probe(group, raffleFixed(group)...)
					x.fees(group)
				}
			})
		}
		run("common", func(x *raffles) { x.ready(uint64(x.dao)); x.common(x.shared) })
		run("lists", func(x *raffles) {
			x.ready(uint64(x.dao))
			aal, pal, sal, fees := x.aal(), x.pal(), words(1, 2, uint64(x.impact), 4), raffleFees(250_000)
			x.stored(x.ready, x.everything, map[string][]any{
				"aal":            {aal, nil, uint64(3), []byte{}, aal[:15], aal[:16], aal[:31], aal[:32], aal[:79], words(1, 0, 3, 0, 5, 0, 7, 8, 9, 0)},
				"pal":            {pal, nil, []byte{}, pal[:23], pal[:24]},
				"sal":            {sal, nil, sal[:16]},
				"nft_fees":       {fees, nil, uint64(3), []byte{}, fees[:95], fees[:96], raffleFees(0), raffleFees(1 << 63), raffleFees(^uint64(0) - 1_400_000), raffleFees(^uint64(0) - 2_000_000), raffleFees(^uint64(0))},
				"wallet":         {uint64(x.wallet), nil, uint64(0), []byte("w"), uint64(x.plugin)},
				"revenue_splits": {[]byte("\x00\x03and three splits"), nil, uint64(3), []byte{}, []byte{0}, []byte{0, 0}, []byte{0, 3}, []byte{1, 0}},
			})
		})
		run("absent", raffleAbsent)
		run("answers", raffleAnswers)
		run("terms", raffleTerms)
		run("program", raffleProgram)
		for seed := range uint64(2) {
			run(fmt.Sprint("random-", seed), func(x *raffles) { raffleRandom(x, seed) })
		}
	})
}

// raffleLife creates raffles and looks at what the factory sends.
func raffleLife(x *raffles) {
	x.ready(uint64(x.dao))
	id := x.created(x.raffle(raffleForCoin, lasting(x.coin, 2)))
	child := id.Address()
	r := x.records[len(x.records)-1]
	if r.Failure != "" || child == (basics.Address{}) {
		x.t.Fatalf("%s: %s", x.arm, r.Failure)
	}
	inner := socInners(x.good(x.raffle(raffleForCoin, lasting(x.coin, 2))...))
	child = inner[2].ApplyData.ApplicationID.Address()
	want := [][]byte{unhex(method("create(uint64,bool,uint64,uint64,uint64,address,(address,uint64),uint64,uint64,uint64,uint64,address,uint64,uint64)void")),
		word(uint64(x.prize)), {0}, word(uint64(x.coin)), word(1), word(1 << 40), x.addrs[socAlice][:], slices.Concat(x.addrs[socAlice][:], word(raffleForCoin)),
		word(0x3039), word(2), word(9), word(3), x.addrs[socCarol][:], word(uint64(x.dao)), word(uint64(x.escrow))}
	if got := inner[2].Txn.ApplicationArgs; !slices.EqualFunc(got, want, slices.Equal) {
		x.t.Fatalf("%s: created with %x", x.arm, got)
	}
	if a := inner[1].Txn; a.Receiver != x.escrow.Address() || a.Amount.Raw != 250_000 {
		x.t.Fatalf("%s: fee %v", x.arm, a)
	}
	if a := inner[3].Txn; a.Receiver != child || a.Amount.Raw != 100_000+6*60_600+200_000 {
		x.t.Fatalf("%s: funded %v", x.arm, a)
	}
	if a := inner[len(inner)-1].Txn; a.AssetReceiver != child || a.AssetAmount != 50 || a.XferAsset != x.prize {
		x.t.Fatalf("%s: sent %v", x.arm, a)
	}
	x.created(x.raffle(raffleForAlgo, lasting(0, 0)))
	x.created(x.raffleBox(raffleBoxAlgo, lasting(0, 0)))
	x.created(x.raffleBox(raffleBoxCoin, lasting(x.coin, 0)))
	x.says(words(31_700, 13_113_300, 18_900), x.shared(socStranger, raffleMBR))
	inner = socInners(x.good(x.akitaMarket.call(socAlice, raffleDelete, word(uint64(x.open)))...))
	if a := inner[1].Txn; a.Receiver != x.addrs[socBob] || a.Amount.Raw != 1_234 || inner[0].Txn.OnCompletion != tx.DeleteApplicationOC {
		x.t.Fatalf("%s: refund %v", x.arm, a)
	}
	x.good(x.joins(500_000, x.coin)...)
	x.says(word(500_000), x.akitaMarket.call(socAlice, escrowCost, word(uint64(x.coin)))...)
	x.good(x.byWallet(x.shared(socOwner, raffleEscrow, word(5))))
	if got := x.state()["akita_escrow"]; got.Uint != 5 {
		x.t.Fatalf("%s: escrow %v", x.arm, got)
	}
}

// raffleAbsent names applications that do not exist, and leaves out what comes
// before a call.
func raffleAbsent(x *raffles) {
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
	for at, id := range []basics.AppIndex{1: x.rewards, 3: x.factory, 9: x.merkles} {
		if id != 0 {
			aal := x.aal()
			copy(aal[8*at:], word(none))
			x.set(x.dao, "aal", aal)
			replace(id)
		}
	}
	x.set(x.dao, "aal", x.aal())
	x.set(x.dao, "wallet", uint64(none))
	replace(x.wallet)
	x.set(x.dao, "wallet", uint64(x.wallet))
	for _, group := range x.everything() {
		for n := range group {
			x.dry(group[n:]...)
		}
	}
	for _, id := range []uint64{0, none, uint64(x.dao), uint64(x.id), uint64(x.factory)} {
		group := x.akitaMarket.call(socAlice, raffleDelete, word(id))
		group[0].ForeignApps[7] = basics.AppIndex(cmpOr(id, none))
		x.dry(group...)
	}
	for _, id := range []basics.AppIndex{x.dao, x.factory, x.account} { // no prize box
		group := x.raffleBox(raffleBoxAlgo, lasting(0, 0))
		group[raffleRoom].ApplicationID = id
		x.dry(group...)
	}
	for _, owner := range []any{nil, x.addrs[socAlice][:], []byte{}, append(addressOf(x.id), 0)} {
		x.set(x.prizeBox, "owner", owner)
		x.dry(x.raffleBox(raffleBoxAlgo, lasting(0, 0))...)
	}
	x.readyWith(uint64(x.dao), uint64(none), teal(x.t, 11, socStand))
	replace(x.escrow)
	x.readyWith(uint64(x.dao), uint64(0), teal(x.t, 11, socStand))
	for _, group := range x.everything() {
		x.dry(group...)
	}
}

// raffleAnswers tries every answer of the applications around the factory, and
// every funder that a raffle can name.
func raffleAnswers(x *raffles) {
	x.ready(uint64(x.dao))
	proven := x.raffle(raffleForCoin, lasting(x.coin, 1))
	for _, royalty := range [][]byte{{}, {0}, {1}, word(0), word(1), word(49_999), word(50_000), word(50_001), word(1 << 63), make([]byte, 9)} {
		x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic(royalty)))
		x.dry(proven...)
	}
	for _, with := range append(socMalformed([]byte("\x00\x01a")), []byte(ok4+"\x00"), []byte(ok4+"\x01"), []byte(ok4+"\xff\xff")) {
		x.answers(x.merkles, merklesRead, with)
		x.dry(proven...)
	}
	x.set(x.merkles, socSelector(merklesRead), uint64(0))
	x.dry(proven...)
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(socOpUp)) },
		func(a *tx.Transaction) { a.ApplicationArgs = nil },
		func(a *tx.Transaction) { a.OnCompletion, a.Sender = tx.CloseOutOC, x.addrs[socStranger] }, // allowed here
	} {
		group := x.raffleBox(raffleBoxAlgo, lasting(0, 0))
		change(&group[raffleRoom])
		x.dry(group...)
	}
	drop := x.akitaMarket.call(socAlice, raffleDelete, word(uint64(x.open)))
	x.set(x.open, socSelector(childDelete), uint64(0))
	x.dry(drop...)
	x.answers(x.open, childDelete, nil)
	good := slices.Concat(x.addrs[socBob][:], word(1_234))
	for _, funder := range []any{nil, uint64(4), []byte{}, good[:31], good[:32], good[:39], append(slices.Clone(good), 1), slices.Concat(good[:32], word(1<<50)), good} {
		x.set(x.open, "funder", funder)
		x.dry(drop...)
	}
}

// raffleTerms tries terms and payments around their limits. The raffle refuses
// some of them itself.
func raffleTerms(x *raffles) {
	x.ready(uint64(x.dao))
	for _, asset := range []basics.AssetIndex{0, x.coin, x.prize, 1 << 40} {
		for _, paid := range []uint64{0, raffleForAlgo - 1, raffleForAlgo, raffleForAlgo + 1, raffleForCoin - 1, raffleForCoin, raffleForCoin + 1, raffleBoxAlgo, raffleBoxCoin} {
			x.dry(x.raffle(paid, lasting(asset, 0))...)
			x.dry(x.raffleBox(paid, lasting(asset, 0))...)
		}
	}
	for _, weights := range []uint64{0, 1, 3, 5, 16, 1 << 40, 1 << 41, 1 << 63, ^uint64(0)} {
		o := lasting(0, 0)
		o.weights = weights
		paid := raffleForAlgo - raffleLists + min(weights, 16)*13_113_300
		x.dry(x.raffle(paid, o)...)
		x.dry(x.raffleBox(paid-160_600-100_000, o)...)
	}
	for _, change := range []func(o *terms){
		func(o *terms) { o.end = 1 }, func(o *terms) { o.end = x.now() }, func(o *terms) { o.start = 1 << 50 },
		func(o *terms) { o.name = "" }, func(o *terms) { o.name = string(make([]byte, 900)) },
	} {
		o := lasting(0, 1)
		change(&o)
		x.dry(x.raffle(raffleForAlgo, o)...)
	}
	for _, change := range []func(group []tx.Transaction){
		func(g []tx.Transaction) { g[1].Sender = x.addrs[socOwner] },
		func(g []tx.Transaction) { g[1].AssetReceiver = x.addrs[socAlice] },
		func(g []tx.Transaction) { g[1].AssetAmount = 0 },
		func(g []tx.Transaction) { g[0].Sender = x.addrs[socBob] },
		func(g []tx.Transaction) { g[1].XferAsset = x.coin },
	} {
		group := x.raffle(raffleForAlgo, lasting(0, 0))
		change(group[raffleRoom:])
		x.dry(group...)
	}
	group := x.raffle(raffleForAlgo, lasting(0, 0))
	last := &group[len(group)-1]
	for _, bad := range [][]byte{{}, {0}, {0, 1}, {0, 0, 0}, {255, 255}, {1, 0}} {
		for _, n := range []int{8, 9} {
			changed := slices.Clone(group)
			changed[len(changed)-1].ApplicationArgs = slices.Clone(last.ApplicationArgs)
			changed[len(changed)-1].ApplicationArgs[n] = bad
			x.dry(changed...)
		}
	}
	// The rewards contract joins one asset, then the other, and at last the escrow.
	x.sign(x.rewards)
	for _, id := range []basics.AssetIndex{x.prize, x.coin} {
		join := x.transfer(socOwner, x.rewards.Address(), id, 0)
		join.Sender = x.rewards.Address()
		x.must("setup.join", join)
		for _, less := range []uint64{0, 100_000, 200_000} {
			x.dry(x.raffle(raffleForCoin-less, lasting(x.coin, 0))...)
			x.dry(x.raffle(raffleForAlgo-less, lasting(0, 0))...)
			x.dry(x.raffleBox(raffleBoxCoin-less, lasting(x.coin, 0))...)
		}
	}
	for _, paid := range []uint64{100_000, 499_999, 500_000, 500_001} {
		x.dry(x.joins(paid, x.coin)...)
		x.dry(x.joins(paid, 1<<40)...)
	}
	x.sign(x.escrow)
	join := x.transfer(socOwner, x.escrow.Address(), x.coin, 0)
	join.Sender = x.escrow.Address()
	x.must("setup.join", join)
	x.set(x.dao, "revenue_splits", nil) // not needed any more
	x.good(x.joins(100_000, x.coin)...)
	x.says(word(100_000), x.akitaMarket.call(socAlice, escrowCost, word(uint64(x.coin)))...)
}

// raffleProgram loads the program that later releases create raffles from.
func raffleProgram(x *raffles) {
	x.ready(uint64(x.dao))
	programs(x.akitaMarket)
}

// raffleRandom runs groups with random values that stay on the ledger.
func raffleRandom(x *raffles, seed uint64) {
	r := socRandom(seed)
	x.ready(uint64(x.dao))
	for n := range 60 {
		o := lasting(socPick(r, 0, x.coin), socPick(r, 0, 3))
		o.start, o.end = r.Uint64N(9), socPick(r, uint64(1<<41), 1<<50, r.Uint64N(20))
		o.min, o.max, o.gate, o.marketplace = r.Uint64(), r.Uint64(), r.Uint64N(3), r.IntN(5)
		switch r.IntN(5) {
		case 0:
			x.try(x.raffle(socPick(r, uint64(raffleForAlgo), raffleForCoin), o)...)
		case 1:
			o.proof = 0
			x.try(x.raffleBox(socPick(r, uint64(raffleBoxAlgo), raffleBoxCoin), o)...)
		case 2:
			x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic(word(r.Uint64N(100_000)))))
			x.answers(x.impact, impactOf, []byte(ok4+string(word(r.Uint64N(1_000)))))
		case 3:
			x.try(x.joins(socPick(r, uint64(500_000), 100_000), socPick(r, x.coin, x.prize))...)
		case 4:
			x.try(x.akitaMarket.call(r.IntN(5), raffleDelete, word(uint64(x.open)))...)
		}
		if n%12 == 11 {
			x.ready(uint64(x.dao))
		}
	}
}
