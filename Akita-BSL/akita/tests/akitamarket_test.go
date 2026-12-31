//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const marketDigest = "cf0ffd9ecf86829454c8a7cb097ffac3bdebfd093ec85b295613e287af8444a6"

// The methods of contracts that create others, and of those that earn fees.
const (
	factoryInit   = "initBoxedContract(string,uint64)void"
	factoryLoad   = "loadBoxedContract(uint64,byte[])void"
	factoryUnload = "deleteBoxedContract()void"
	escrowJoin    = "optIn(pay,uint64)void"
	escrowCost    = "optInCost(uint64)uint64"
	escrowMove    = "updateAkitaDAOEscrow((string,uint64))void"

	walletEscrows = "arc58_getEscrows(string[])(uint64,address,bool)[]"
	walletLend    = "arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"
	walletVerify  = "arc58_verifyAuthAddress()void"
	pluginOptIn   = "optIn(uint64,bool,uint64[],pay)void"
	registryGet   = "get(address)byte[]"
	merklesRead   = "verifiedRead(address,string,byte[32],byte[32][],uint64,string)string"
	prizeTransfer = "transfer(address)void"
)

const (
	marketCreate   = "create(string,string,uint64,(string,uint64))void"
	marketList     = "list(pay,axfer,uint64,uint64,uint64,address,uint64,address,string,byte[32][])uint64"
	marketListBox  = "listPrizeBox(appl,pay,uint64,uint64,uint64,address,uint64,address)uint64"
	marketGated    = "gatedPurchase(pay,appl,uint64,address)void"
	marketBuy      = "purchase(pay,uint64,address)void"
	marketGatedAsa = "gatedPurchaseAsa(axfer,appl,uint64,address)void"
	marketBuyAsa   = "purchaseAsa(axfer,uint64,address)void"
	marketDelist   = "delist(uint64)void"

	listingCreate = "create(uint64,bool,uint64,uint64,uint64,address,(address,uint64),address,uint64,uint64,address,string,uint64,(string,uint64))void"
	listingJoin   = "optin(pay,uint64)void"
	listingBuy    = "purchase(pay,address,address)void"
	listingBuyAsa = "purchaseAsa(axfer,address,address)void"
	listingDelist = "delist(address)void"
)

// akitaMarket is a marketplace with two listings, one of them behind a gate. A stand
// takes the place of every other application. The box holds a stand too, so that
// new listings accept any call.
type akitaMarket struct {
	*socWorld
	rewards, escrow, merkles, gate, registry, factory, prizeBox, account basics.AppIndex
	prize, coin                                                          basics.AssetIndex
	open, gated                                                          basics.AppIndex
}

const marketGate = 77

// marketListing is a stand that joins an asset when it is asked to.
const marketListing = `txn NumAppArgs
bz stand
txna ApplicationArgs 0
method "optin(pay,uint64)void"
!=
bnz stand
itxn_begin
int axfer
itxn_field TypeEnum
int 0
itxn_field Fee
txna ApplicationArgs 1
btoi
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
itxn_submit
stand:
` + socStand

func newMarket(w *world) *akitaMarket {
	x := &akitaMarket{socWorld: newSoc(w, basics.StateSchema{NumUint: 8, NumByteSlice: 56}, 1, "rewards", "escrow", "merkles", "gate", "registry", "factory", "account")}
	x.rewards, x.escrow, x.merkles, x.gate = x.named["rewards"], x.named["escrow"], x.named["merkles"], x.named["gate"]
	x.registry, x.factory, x.account = x.named["registry"], x.named["factory"], x.named["account"]
	x.sign(x.factory)
	x.prizeBox = x.standOf("prizeBox", x.factory.Address())
	x.joined(x.gate)
	x.joined(x.prizeBox)
	x.prize, x.coin = x.asset(x.addrs[socOwner], "PRIZE", 1<<60), x.asset(x.addrs[socOwner], "COIN", 1<<60)
	x.owns(socAlice, x.addrs[socOwner], x.prize, 1_000_000_000)
	x.owns(socAlice, x.addrs[socOwner], x.coin, 1_000_000_000)
	x.set(x.dao, "pal", x.pal())
	x.set(x.dao, "aal", x.aal())
	x.set(x.dao, "oal", x.oal())
	x.set(x.dao, "revenue_splits", []byte("\x00\x03and three splits"))
	x.escrows(1, uint64(x.escrow))
	x.answers(x.registry, registryGet, []byte(ok4+"\x00\x00"))
	x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], slices.Concat([]byte(ok4), dynamic(word(uint64(x.account)))))
	x.set(x.account, "controlled_address", x.addrs[socBob][:])
	x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic([]byte{0x30, 0x39})))
	return x
}

// sign lets the key of the test sign for a stand.
func (x *socWorld) sign(id basics.AppIndex) {
	x.t.Helper()
	x.give(id, x.addrs[socSigner])
	x.rekeyed[id.Address()] = socSigner
}

func (x *akitaMarket) pal() []byte { return words(1, uint64(x.plugin), uint64(x.plugin), 4) }
func (x *akitaMarket) aal() []byte {
	return words(1, uint64(x.rewards), 3, uint64(x.factory), 5, uint64(x.gate), 7, 8, 9, uint64(x.merkles))
}
func (x *akitaMarket) oal() []byte { return words(1, 2, 3, uint64(x.registry), 5) }

// escrows is the answer of the wallet for the escrow, and more rows like it.
func (x *akitaMarket) escrows(rows int, id uint64) {
	x.t.Helper()
	x.answers(x.wallet, walletEscrows, marketEscrows(rows, id))
}

func marketEscrows(rows int, id uint64) []byte {
	list := []byte{byte(rows >> 8), byte(rows)}
	for range rows {
		list = slices.Concat(list, word(id), addressOf(basics.AppIndex(id)), []byte{0x80})
	}
	return slices.Concat([]byte(ok4), list)
}

func addressOf(id basics.AppIndex) []byte {
	a := id.Address()
	return a[:]
}

func escrowConfig(name string, id uint64) []byte {
	return slices.Concat([]byte{0, 10}, word(id), dynamic([]byte(name)))
}

// ready places the marketplace with its listings.
func (x *akitaMarket) ready(dao any) {
	x.readyWith(dao, escrowConfig("rev", uint64(x.escrow)), teal(x.t, 11, marketListing))
}

func (x *akitaMarket) readyWith(dao any, config any, program []byte) {
	x.t.Helper()
	state := map[string]any{"version": []byte("1"), "child_contract_version": []byte("c1"), "akita_escrow": config}
	if dao != nil {
		state["akita_dao"] = dao
	}
	boxes := map[string][]byte{}
	if program != nil {
		boxes["bc"] = program
	}
	x.before = func() {
		open := x.app(socOwner, "")
		open.ApplicationArgs, open.Accounts, open.Fee.Raw = [][]byte{{1}}, []basics.Address{x.addrs[socSigner]}, 2000
		x.must("setup.rekey", open)
		x.rekeyed[x.id.Address()] = socSigner
		x.open = x.standOf("open", x.id.Address())
		x.gated = x.standOf("gated", x.id.Address())
		for _, id := range []basics.AppIndex{x.open, x.gated} {
			x.set(id, "funder", slices.Concat(x.addrs[socBob][:], word(1_234)))
			x.sign(id)
			join := x.transfer(socOwner, id.Address(), x.coin, 0)
			join.Sender = id.Address()
			x.must("setup.join", join)
		}
		x.set(x.gated, "gate_id", uint64(marketGate))
		for _, id := range []basics.AssetIndex{x.prize, x.coin} {
			join := x.transfer(socOwner, x.id.Address(), id, 0)
			join.Sender = x.id.Address()
			x.must("setup.join", join)
		}
		x.release(x.id, x.id.Address())
	}
	x.place(state, boxes)
	x.before = nil
	x.set(x.prizeBox, "owner", addressOf(x.id))
}

// call names all applications in an empty call before the real one, which has
// room for the rest.
func (x *akitaMarket) call(from int, signature string, args ...[]byte) []tx.Transaction {
	apps := x.app(socStranger, method(socOpUp))
	apps.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.plugin, x.merkles, x.gate, x.registry, x.factory, x.prizeBox}
	a := x.shared(from, signature, args...)
	a.ForeignApps = []basics.AppIndex{x.rewards, x.escrow, x.open, x.gated}
	a.ForeignAssets = []basics.AssetIndex{x.prize, x.coin}
	a.Accounts = []basics.Address{x.addrs[socBob]}
	a.Fee.Raw = 20_000
	return []tx.Transaction{apps, a}
}

// shared is call for the methods that all contracts have.
func (x *akitaMarket) shared(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.account}
	a.Boxes = []tx.BoxRef{{Name: []byte("bc")}}
	return a
}

func between(group []tx.Transaction, before ...tx.Transaction) []tx.Transaction {
	return slices.Concat(group[:1], before, group[1:])
}

func (x *akitaMarket) sends(asset basics.AssetIndex, amount uint64) tx.Transaction {
	return x.transfer(socAlice, x.id.Address(), asset, amount)
}

// What a listing costs besides what it depends on: the application, its own
// balance and the payout of the prize or to a referrer.
const marketBase = 756_500 + 100_000

type sale struct {
	price, asset, expiration uint64
	reserved                 int
	gate                     uint64
	marketplace              int
	name                     string
	proof                    int
}

func (x *akitaMarket) offer(o sale) [][]byte {
	return [][]byte{word(o.price), word(o.asset), word(o.expiration), x.addrs[o.reserved][:], word(o.gate), x.addrs[o.marketplace][:]}
}

func (x *akitaMarket) list(paid uint64, o sale) []tx.Transaction {
	proof := []byte{0, byte(o.proof)}
	proof = append(proof, slices.Repeat([]byte{7}, 32*o.proof)...)
	return between(x.call(socAlice, marketList, append(x.offer(o), dynamic([]byte(o.name)), proof)...), x.pay(socAlice, paid), x.sends(x.prize, 50))
}

func (x *akitaMarket) listBox(paid uint64, o sale) []tx.Transaction {
	box := x.app(socAlice, method(prizeTransfer), addressOf(x.id))
	box.ApplicationID = x.prizeBox
	return between(x.call(socAlice, marketListBox, x.offer(o)...), box, x.pay(socAlice, paid))
}

func (x *akitaMarket) checked(who basics.Address, gate uint64) tx.Transaction {
	a := x.app(socStranger, method(gateMustCheck), who[:], word(gate), []byte("\x00\x00"))
	a.ApplicationID, a.ForeignApps = x.gate, []basics.AppIndex{x.account}
	return a
}

func (x *akitaMarket) buy(from int, id basics.AppIndex, amount uint64) []tx.Transaction {
	return between(x.call(from, marketBuy, word(uint64(id)), x.addrs[socBob][:]), x.pay(socAlice, amount))
}

func (x *akitaMarket) buyAsa(from int, id basics.AppIndex, amount uint64) []tx.Transaction {
	return between(x.call(from, marketBuyAsa, word(uint64(id)), x.addrs[socBob][:]), x.sends(x.coin, amount))
}

func (x *akitaMarket) gatedBuy(from int, id basics.AppIndex, who basics.Address, gate uint64) []tx.Transaction {
	return between(x.call(from, marketGated, word(uint64(id)), x.addrs[socBob][:]), x.pay(socAlice, 500), x.checked(who, gate))
}

func (x *akitaMarket) gatedBuyAsa(from int, id basics.AppIndex, who basics.Address, gate uint64) []tx.Transaction {
	return between(x.call(from, marketGatedAsa, word(uint64(id)), x.addrs[socBob][:]), x.sends(x.coin, 500), x.checked(who, gate))
}

// The deposits while neither the rewards contract nor the escrow has joined an
// asset, and the escrow has three splits.
const (
	marketForAlgo = marketBase + 100_000 + 2*67_000 + 100_000
	marketForCoin = marketBase + 200_000 + 6*67_000 + 200_000 + 400_000
	marketBoxAlgo = marketBase + 67_000
	marketBoxCoin = marketBase + 100_000 + 4*67_000 + 100_000 + 400_000
)

func (x *akitaMarket) loads(chunks ...[]byte) []tx.Transaction {
	group := []tx.Transaction{x.byWallet(x.shared(socOwner, factoryInit, dynamic([]byte("c2")), word(5000)))}
	for i, chunk := range chunks {
		a := x.byWallet(x.shared(socOwner, factoryLoad, word(uint64(2032*i)), dynamic(chunk)))
		group = append(group, a)
	}
	for i := range group {
		group[i].Boxes = append(group[i].Boxes, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{})
	}
	return group
}

func (x *akitaMarket) joins(paid uint64, asset basics.AssetIndex) []tx.Transaction {
	return between(x.call(socAlice, escrowJoin, word(uint64(asset))), x.pay(socAlice, paid))
}

func (x *akitaMarket) everything() [][]tx.Transaction {
	coin := uint64(x.coin)
	carol, bob := socCarol, x.addrs[socBob]
	return [][]tx.Transaction{
		x.list(marketForAlgo, sale{price: 4, name: "x"}),
		x.list(marketForCoin, sale{price: 9, asset: coin, name: "a name", proof: 2}),
		x.listBox(marketBoxAlgo, sale{price: 4}),
		x.listBox(marketBoxCoin, sale{price: 4, asset: coin, gate: 3}),
		x.buy(socStranger, x.open, 500), x.buyAsa(socStranger, x.open, 500),
		x.gatedBuy(carol, x.gated, bob, marketGate), x.gatedBuyAsa(carol, x.gated, bob, marketGate),
		x.call(socAlice, marketDelist, word(uint64(x.open))),
		x.joins(500_000, x.coin),
		x.call(socAlice, escrowCost, word(coin)),
		{x.byWallet(x.shared(socOwner, escrowMove, escrowConfig("other", 5)))},
		{x.byWallet(x.shared(socOwner, factoryInit, dynamic([]byte("c2")), word(900)))},
		x.loads(make([]byte, 100)),
		{x.byWallet(x.shared(socOwner, factoryUnload))},
	}
}

func TestM1AkitaMarketplace(t *testing.T) {
	socPilot(t, "marketplace", marketDigest, socEmpty, func(p *pilot) {
		run := func(name string, body func(x *akitaMarket)) {
			p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newMarket(w)) }, calm)
		}
		run("life", marketLife)
		run("create", func(x *akitaMarket) {
			good := x.creation(marketCreate, dynamic([]byte("1.0")), dynamic([]byte("c1")), word(uint64(x.dao)), escrowConfig("rev", uint64(x.escrow)))
			x.born(good, 1)
			for _, long := range []struct {
				n   int
				arg []byte
			}{{2, dynamic(make([]byte, 107))}, {4, escrowConfig(string(make([]byte, 105)), 1)}} {
				a := good
				a.ApplicationArgs = slices.Clone(good.ApplicationArgs)
				a.ApplicationArgs[long.n] = long.arg
				x.runAt(0, "create", a, x.app(socStranger, "deadbeef"))
			}
			for _, config := range marketConfigs() {
				a := good
				a.ApplicationArgs = append(slices.Clone(good.ApplicationArgs[:4]), config)
				x.runAt(0, "create", a, x.app(socStranger, "deadbeef"))
			}
		})
		for part := range 4 {
			run(fmt.Sprint("forms-", part), func(x *akitaMarket) {
				x.ready(uint64(x.dao))
				for i, group := range x.everything() {
					if i%4 != part {
						continue
					}
					if group[0].ApplicationArgs != nil && string(group[0].ApplicationArgs[0]) == string(unhex(method(socOpUp))) {
						x.probe(group, 0)
					} else {
						x.probe(group)
					}
					x.fees(group)
				}
			})
		}
		run("common", func(x *akitaMarket) { x.ready(uint64(x.dao)); x.common(x.shared) })
		run("lists", func(x *akitaMarket) {
			x.ready(uint64(x.dao))
			aal, oal, pal := x.aal(), x.oal(), x.pal()
			x.stored(x.ready, x.everything, map[string][]any{
				"aal":            {aal, nil, uint64(3), []byte{}, aal[:15], aal[:16], aal[:31], aal[:32], aal[:47], aal[:48], aal[:79], words(1, 0, 3, 0, 5, 0, 7, 8, 9, 0)},
				"oal":            {oal, nil, uint64(3), []byte{}, oal[:31], oal[:32], words(1, 2, 3, 0)},
				"pal":            {pal, nil, uint64(3), []byte{}, pal[:15], pal[:16], words(1, 0, 3)},
				"wallet":         {uint64(x.wallet), nil, uint64(0), []byte("w"), uint64(x.plugin)},
				"revenue_splits": {[]byte("\x00\x03and three splits"), nil, uint64(3), []byte{}, []byte{0}, []byte{0, 0}, []byte{0, 3}, []byte{1, 0}},
			})
		})
		run("absent", marketAbsent)
		run("answers", marketAnswers)
		run("offers", marketOffers)
		run("listings", marketListings)
		run("program", marketProgram)
		run("escrow", marketEscrow)
		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *akitaMarket) { marketRandom(x, seed) })
		}
	})
}

// marketConfigs are encodings of a name and a number that are wrong.
func marketConfigs() [][]byte {
	good := escrowConfig("name", 7)
	list := [][]byte{{}, {0}, good[:9], good[:10], good[:11], good[:12], good[:15], append(slices.Clone(good), 0)}
	for _, at := range []int{0, 1, 10, 11} {
		for _, by := range []byte{1, 255} {
			bad := slices.Clone(good)
			bad[at] += by
			list = append(list, bad)
		}
	}
	return list
}

// marketCreated is the listing that a group created.
func (x *akitaMarket) created(group []tx.Transaction) basics.AppIndex {
	x.t.Helper()
	r := x.good(group...)
	for _, a := range socInners(r) {
		if a.Txn.Type == protocol.ApplicationCallTx && a.Txn.ApplicationID == 0 {
			id := a.ApplyData.ApplicationID
			logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
			if len(logs) != 1 || logs[0] != ok4+string(word(uint64(id))) {
				x.t.Fatalf("%s: logged %x for listing %d", x.arm, logs, id)
			}
			return id
		}
	}
	x.t.Fatalf("%s: no listing", x.arm)
	return 0
}

// marketLife lists, buys and delists, with a look at what the marketplace sends.
func marketLife(x *akitaMarket) {
	x.ready(uint64(x.dao))
	want := func(r []tx.SignedTxnWithAD, at int, args ...[]byte) {
		x.t.Helper()
		if got := r[at].Txn.ApplicationArgs; !slices.EqualFunc(got, args, slices.Equal) {
			x.t.Fatalf("%s: inner call %d has %x, want %x", x.arm, at, got, args)
		}
	}
	o := sale{price: 9, asset: uint64(x.coin), expiration: 5, reserved: socBob, gate: 6, marketplace: socCarol, name: "a name", proof: 2}
	group := x.list(marketForCoin, o)
	r := socInners(x.good(group...))
	id := r[1].ApplyData.ApplicationID
	child := id.Address()
	want(r, 1, unhex(method(listingCreate)), word(uint64(x.prize)), []byte{0}, word(9), word(uint64(x.coin)), word(5), x.addrs[socAlice][:],
		slices.Concat(x.addrs[socAlice][:], word(marketForCoin)), x.addrs[socBob][:], word(0x3039), word(6), x.addrs[socCarol][:],
		dynamic([]byte("c1")), word(uint64(x.dao)), escrowConfig("rev", uint64(x.escrow)))
	if a := r[2].Txn; a.Receiver != child || a.Amount.Raw != 100_000+6*67_000+200_000 {
		x.t.Fatalf("%s: funded %v", x.arm, a)
	}
	want(r, 4, unhex(method(listingJoin)), word(uint64(x.prize)))
	if a := r[5].Txn; a.AssetReceiver != child || a.AssetAmount != 50 || a.XferAsset != x.prize {
		x.t.Fatalf("%s: sent %v", x.arm, a)
	}
	want(r, 7, unhex(method(listingJoin)), word(uint64(x.coin)))
	want(r, 9, unhex(method(walletLend)), word(uint64(x.plugin)), word(1), dynamic([]byte("rev")), slices.Concat([]byte{0, 1}, word(0)), []byte{0, 0})
	if a := r[10].Txn; a.Receiver != x.escrow.Address() || a.Amount.Raw != 400_000 {
		x.t.Fatalf("%s: paid %v", x.arm, a)
	}
	want(r, 11, unhex(method(pluginOptIn)), word(uint64(x.wallet)), []byte{0x80}, slices.Concat([]byte{0, 1}, word(uint64(x.coin))))
	want(r, 12, unhex(method(walletVerify)))
	for _, group := range [][]tx.Transaction{
		x.list(marketForAlgo, sale{price: 4}), x.listBox(marketBoxAlgo, sale{price: 4}), x.listBox(marketBoxCoin, sale{price: 5, asset: uint64(x.coin)}),
	} {
		child := x.created(group)
		// The listing knows its funder now.
		x.set(child, "funder", slices.Concat(x.addrs[socBob][:], word(777)))
		buy := x.buy(socStranger, child, 500)
		buy[0].ForeignApps[7] = child
		r := socInners(x.good(buy...))
		want(r, 1, unhex(method(listingBuy)), x.addrs[socStranger][:], x.addrs[socBob][:])
		if a := r[2].Txn; a.Receiver != x.addrs[socBob] || a.Amount.Raw != 777 || r[1].Txn.OnCompletion != tx.DeleteApplicationOC {
			x.t.Fatalf("%s: refund %v", x.arm, a)
		}
		x.bad(buy...)
	}
	want(socInners(x.good(x.buyAsa(socStranger, x.open, 500)...)), 1, unhex(method(listingBuyAsa)), x.addrs[socStranger][:], x.addrs[socBob][:])
	x.good(x.gatedBuy(socCarol, x.gated, x.addrs[socBob], marketGate)...)
	x.ready(uint64(x.dao))
	x.good(x.gatedBuyAsa(socStranger, x.gated, x.addrs[socStranger], marketGate)...)
	want(socInners(x.good(x.call(socAlice, marketDelist, word(uint64(x.open)))...)), 0, unhex(method(listingDelist)), x.addrs[socAlice][:])
	x.says(word(500_000), x.call(socAlice, escrowCost, word(uint64(x.coin)))...)
	x.good(x.joins(500_000, x.coin)...)
	x.good(x.byWallet(x.shared(socOwner, escrowMove, escrowConfig("other", 5))))
	if got := x.state()["akita_escrow"]; got.Bytes != string(escrowConfig("other", 5)) {
		x.t.Fatalf("%s: escrow %x", x.arm, got.Bytes)
	}
}

// marketAbsent names applications that do not exist, and leaves out what comes
// before a call.
func marketAbsent(x *akitaMarket) {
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
	for _, at := range []int{1, 3, 5, 9} {
		aal := x.aal()
		copy(aal[8*at:], word(none))
		x.set(x.dao, "aal", aal)
		replace(map[int]basics.AppIndex{1: x.rewards, 3: x.factory, 5: x.gate, 9: x.merkles}[at])
	}
	x.set(x.dao, "aal", x.aal())
	x.set(x.dao, "oal", words(1, 2, 3, none))
	replace(x.registry)
	x.set(x.dao, "oal", x.oal())
	x.set(x.dao, "wallet", uint64(none))
	replace(x.wallet)
	x.set(x.dao, "wallet", uint64(x.wallet))
	for _, group := range x.everything() {
		for n := range group {
			x.dry(group[n:]...)
		}
	}
	// Prizes and listings that are none.
	for _, id := range []uint64{0, none, uint64(x.dao), uint64(x.id), uint64(x.factory)} {
		for _, group := range [][]tx.Transaction{x.buy(socStranger, 0, 5), x.buyAsa(socStranger, 0, 5), x.gatedBuy(socStranger, 0, x.addrs[socStranger], 0), x.gatedBuyAsa(socStranger, 0, x.addrs[socStranger], 0), x.call(socAlice, marketDelist, nil)} {
			last := &group[len(group)-1]
			last.ApplicationArgs[1] = word(id)
			group[0].ForeignApps[7] = basics.AppIndex(cmpOr(id, none))
			x.dry(group...)
		}
	}
	for _, id := range []basics.AppIndex{x.dao, x.factory, x.account} { // no prize box
		group := x.listBox(marketBoxAlgo, sale{price: 4})
		group[1].ApplicationID = id
		x.dry(group...)
	}
	for _, owner := range []any{nil, x.addrs[socAlice][:], []byte{}, append(addressOf(x.id), 0)} {
		x.set(x.prizeBox, "owner", owner)
		x.dry(x.listBox(marketBoxAlgo, sale{price: 4})...)
	}
	// The DAO names an escrow that is no application.
	x.readyWith(uint64(x.dao), escrowConfig("rev", none), teal(x.t, 11, marketListing))
	replace(x.escrow)
}

func cmpOr(a, b uint64) uint64 {
	if a != 0 {
		return a
	}
	return b
}

// marketAnswers tries every answer of the applications around the contract.
func marketAnswers(x *akitaMarket) {
	x.ready(uint64(x.dao))
	groups := x.everything()
	all := func(list ...int) {
		x.t.Helper()
		for _, i := range list {
			x.dry(groups[i]...)
		}
	}
	refuse := func(id basics.AppIndex, signature string, list ...int) {
		x.t.Helper()
		x.set(id, socSelector(signature), uint64(0))
		all(list...)
		x.answers(id, signature, nil)
	}
	for _, with := range append(socMalformed(marketEscrows(1, uint64(x.escrow))[4:]), marketEscrows(0, 0), marketEscrows(1, 0), marketEscrows(1, uint64(x.dao)), marketEscrows(2, uint64(x.escrow)), marketEscrows(1, uint64(x.escrow))[:6], []byte(ok4+"\x00")) {
		x.answers(x.wallet, walletEscrows, with)
		all(1, 3, 9)
	}
	refuse(x.wallet, walletEscrows, 1, 3, 9)
	x.escrows(1, uint64(x.escrow))
	refuse(x.wallet, walletLend, 1, 3, 9)
	refuse(x.wallet, walletVerify, 1, 3, 9)
	refuse(x.plugin, pluginOptIn, 1, 3, 9)
	refuse(x.open, listingBuy, 4)
	refuse(x.open, listingBuyAsa, 5)
	refuse(x.gated, listingBuy, 6)
	refuse(x.gated, listingBuyAsa, 7)
	refuse(x.open, listingDelist, 8)
	refuse(x.merkles, merklesRead, 1)
	for _, royalty := range [][]byte{{}, {0}, {1}, word(0), word(1), word(5_000), word(49_999), word(50_000), word(50_001), word(1 << 63), make([]byte, 9), slices.Repeat([]byte{255}, 100)} {
		x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic(royalty)))
		all(1)
	}
	for _, with := range append(socMalformed([]byte("\x00\x01a")), []byte(ok4+"\x00"), []byte(ok4+"\x01"), []byte(ok4+"\xff\xff")) {
		x.answers(x.merkles, merklesRead, with)
		all(1)
	}
	x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic([]byte{1})))
	carol := x.addrs[socCarol][:]
	for _, with := range append(socMalformed(dynamic(word(uint64(x.account)))), []byte(ok4+"\x00"), []byte(ok4+"\x00\x00"), []byte(ok4+"\x00\x07\x00\x00\x00\x00\x00\x00\x01"),
		slices.Concat([]byte(ok4), dynamic(append(word(1), 1))), slices.Concat([]byte(ok4), dynamic(word(0))), slices.Concat([]byte(ok4), dynamic(word(1<<40)))) {
		x.answersFor(x.registry, registryGet, carol, with)
		all(6, 7)
		x.dry(x.gatedBuy(socCarol, x.gated, x.addrs[socCarol], marketGate)...)
		x.dry(x.gatedBuyAsa(socCarol, x.gated, x.addrs[socCarol], marketGate)...)
	}
	key := socSelector(registryGet) + string(carol[len(carol)-4:])
	x.set(x.registry, key, uint64(0))
	all(6, 7)
	x.answersFor(x.registry, registryGet, carol, slices.Concat([]byte(ok4), dynamic(word(uint64(x.account)))))
	// A wallet that does not say whose it is. The check of the gate has to agree
	// in all else before the original looks at it.
	for _, who := range []any{nil, []byte{}, x.addrs[socAlice][:]} {
		x.set(x.account, "controlled_address", who)
		all(6, 7)
		x.dry(x.gatedBuy(socCarol, x.gated, x.addrs[socBob], marketGate+1)...)
		for n := range 5 {
			group := slices.Clone(groups[6])
			group[2].ApplicationArgs = group[2].ApplicationArgs[:n%4]
			x.dry(group...)
		}
	}
	x.set(x.account, "controlled_address", x.addrs[socBob][:])
	// Checks of a gate that say something else.
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.ApplicationID = x.open },
		func(a *tx.Transaction) { a.OnCompletion = tx.CloseOutOC; a.Sender = x.addrs[socStranger] },
		func(a *tx.Transaction) { a.ApplicationArgs = append(a.ApplicationArgs, nil) },
		func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(prizeTransfer)) },
		func(a *tx.Transaction) { a.ApplicationArgs[1] = x.addrs[socCarol][:] },
		func(a *tx.Transaction) { a.ApplicationArgs[2] = word(marketGate + 1) },
		func(a *tx.Transaction) { a.ApplicationArgs[2] = nil },
	} {
		for _, build := range []func(int, basics.AppIndex, basics.Address, uint64) []tx.Transaction{x.gatedBuy, x.gatedBuyAsa} {
			group := build(socCarol, x.gated, x.addrs[socBob], marketGate)
			change(&group[2])
			x.dry(group...)
		}
	}
}

// marketOffers lists with every price, payment and asset around a limit.
func marketOffers(x *akitaMarket) {
	x.ready(uint64(x.dao))
	coin := uint64(x.coin)
	for _, price := range []uint64{0, 3, 4, 5, 1 << 63} {
		x.dry(x.list(marketForAlgo, sale{price: price})...)
		x.dry(x.listBox(marketBoxAlgo, sale{price: price})...)
	}
	for _, asset := range []uint64{0, coin, uint64(x.prize), 1 << 40} {
		for _, paid := range []uint64{0, marketForAlgo - 1, marketForAlgo, marketForAlgo + 1, marketForCoin - 1, marketForCoin, marketForCoin + 1, marketBoxAlgo, marketBoxCoin} {
			x.dry(x.list(paid, sale{price: 4, asset: asset})...)
			x.dry(x.listBox(paid, sale{price: 4, asset: asset})...)
		}
	}
	for _, change := range []func(group []tx.Transaction){
		func(g []tx.Transaction) { g[2].Sender = x.addrs[socOwner] },
		func(g []tx.Transaction) { g[2].AssetReceiver = x.addrs[socAlice] },
		func(g []tx.Transaction) { g[2].AssetAmount = 0 },
		func(g []tx.Transaction) { g[1].Sender = x.addrs[socBob] },
		func(g []tx.Transaction) { g[2].XferAsset = x.coin },
	} {
		for _, o := range []sale{{price: 4}, {price: 4, asset: coin, proof: 1}} {
			group := x.list(cmpOr(uint64(min(o.asset, 1))*marketForCoin, marketForAlgo), o)
			change(group)
			x.dry(group...)
		}
	}
	for _, name := range []string{"", "x", string(slices.Repeat([]byte("n"), 900))} {
		for _, proof := range []int{0, 1, 20} {
			x.dry(x.list(marketForAlgo, sale{price: 4, name: name, proof: proof})...)
		}
	}
	group := x.list(marketForAlgo, sale{price: 4})
	last := &group[len(group)-1]
	for _, bad := range [][]byte{{}, {0}, {0, 1}, {0, 0, 0}, {255, 255}, {1, 0}} {
		for _, n := range []int{7, 8} {
			args := slices.Clone(last.ApplicationArgs)
			args[n] = bad
			changed := slices.Clone(group)
			changed[len(changed)-1].ApplicationArgs = args
			x.dry(changed...)
		}
	}
	// The rewards contract has joined one asset, then the other.
	x.sign(x.rewards)
	for _, id := range []basics.AssetIndex{x.prize, x.coin} {
		join := x.transfer(socOwner, x.rewards.Address(), id, 0)
		join.Sender = x.rewards.Address()
		x.must("setup.join", join)
		for _, paid := range []uint64{marketForAlgo, marketForAlgo - 100_000, marketForCoin, marketForCoin - 100_000, marketForCoin - 200_000} {
			x.dry(x.list(paid, sale{price: 4, asset: coin})...)
			x.dry(x.list(paid, sale{price: 4})...)
		}
		x.dry(x.listBox(marketBoxCoin-100_000, sale{price: 4, asset: coin})...)
	}
}

// marketListings buys with every state that a listing can have.
func marketListings(x *akitaMarket) {
	x.ready(uint64(x.dao))
	good := slices.Concat(x.addrs[socBob][:], word(1_234))
	for _, funder := range []any{nil, uint64(4), []byte{}, good[:31], good[:32], good[:39], append(slices.Clone(good), 1), slices.Concat(good[:32], word(1<<50)), good} {
		x.set(x.open, "funder", funder)
		x.set(x.gated, "funder", funder)
		for _, group := range x.everything()[4:9] {
			x.dry(group...)
		}
	}
	for _, gate := range []any{nil, uint64(0), uint64(1), uint64(marketGate)} {
		x.set(x.open, "gate_id", gate)
		x.set(x.gated, "gate_id", gate)
		for _, group := range x.everything()[4:9] {
			x.dry(group...)
		}
		x.dry(x.gatedBuy(socStranger, x.open, x.addrs[socStranger], 0)...)
	}
	x.set(x.open, "gate_id", nil)
	for _, amount := range []uint64{0, 1, 1_000_000} {
		x.dry(x.buy(socAlice, x.open, amount)...)
		x.dry(x.buyAsa(socAlice, x.open, amount)...)
		group := x.gatedBuyAsa(socCarol, x.gated, x.addrs[socBob], marketGate)
		group[1].AssetAmount = amount
		x.dry(group...)
	}
	// Payments to somebody else.
	for _, group := range x.everything()[4:8] {
		group[1].Receiver, group[1].AssetReceiver = basics.Address{}, basics.Address{}
		if group[1].Type == protocol.PaymentTx {
			group[1].Receiver = x.addrs[socAlice]
		} else {
			group[1].AssetReceiver = x.addrs[socAlice]
		}
		x.dry(group...)
	}
}

// marketProgram loads the program of the listings.
func marketProgram(x *akitaMarket) {
	x.ready(uint64(x.dao))
	x.good(x.loads(make([]byte, 2032), make([]byte, 2032))...)
	room := x.app(socStranger, method(socOpUp))
	room.Boxes = make([]tx.BoxRef, 8)
	x.dry(append([]tx.Transaction{room}, x.list(marketForAlgo, sale{price: 4})...)...) // more than a value holds
	programs(x)
	for _, group := range x.everything() {
		x.dry(group...)
	}
	program := teal(x.t, 11, marketListing)
	x.good(x.shared(socOwner, factoryInit, dynamic([]byte("c3")), word(uint64(len(program)))), x.shared(socOwner, factoryLoad, word(0), dynamic(program)))
	x.created(x.list(marketForAlgo, sale{price: 4}))
	for _, program := range [][]byte{{}, {11}, {255, 1}} { // no program
		x.readyWith(uint64(x.dao), escrowConfig("rev", uint64(x.escrow)), program)
		x.dry(x.list(marketForAlgo, sale{price: 4})...)
		x.dry(x.listBox(marketBoxAlgo, sale{price: 4})...)
	}
}

// programs loads programs into the box of a contract that creates others, with
// all that can be wrong. The box is gone in the end.
func programs(x *akitaMarket) {
	x.t.Helper()
	owner := func(size uint64) tx.Transaction {
		a := x.shared(socOwner, factoryInit, dynamic([]byte("c3")), word(size))
		a.Boxes = append(a.Boxes, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{})
		return a
	}
	x.refuses("NDAO", owner(900))
	for _, size := range []uint64{0, 1, 5000, 32_768, 32_769, 1 << 63} {
		x.dry(x.byWallet(owner(size)))
	}
	long := x.byWallet(owner(9))
	long.ApplicationArgs[1] = dynamic(make([]byte, 107)) // more than a value holds
	x.dry(long)
	// Two chunks, and all that can be wrong in the call before them.
	x.good(x.loads(slices.Repeat([]byte{1}, 2032), slices.Repeat([]byte{2}, 2032))...)
	for _, change := range []func(group []tx.Transaction){
		func(g []tx.Transaction) { g[0] = x.pay(socOwner, 1); g[0].Sender = x.wallet.Address() },
		func(g []tx.Transaction) { g[0].ApplicationID = x.gate },
		func(g []tx.Transaction) { g[0].ApplicationArgs = append(g[0].ApplicationArgs, nil) },
		func(g []tx.Transaction) { g[0].ApplicationArgs = g[0].ApplicationArgs[:1] },
		func(g []tx.Transaction) { g[0] = x.byWallet(x.shared(socOwner, socMove, word(uint64(x.dao)))) },
		func(g []tx.Transaction) {
			g[0] = x.byWallet(x.shared(socOwner, socMove, word(uint64(x.dao)), nil))
		},
		func(g []tx.Transaction) {
			g[0].ApplicationID, g[0].OnCompletion, g[0].Sender = x.gate, tx.OptInOC, x.addrs[socBob]
		},
		func(g []tx.Transaction) { g[1].Sender = x.addrs[socStranger] },
		func(g []tx.Transaction) { g[1].ApplicationArgs[1] = word(2031) },
		func(g []tx.Transaction) { g[1].ApplicationArgs[1] = word(2032) },
		func(g []tx.Transaction) { g[1].ApplicationArgs[1] = word(^uint64(0)) },
		func(g []tx.Transaction) { g[2].ApplicationArgs[1] = word(2031) },
		func(g []tx.Transaction) { g[2].ApplicationArgs[1] = word(4063) },
		func(g []tx.Transaction) { g[2].ApplicationArgs[1] = word(4064) },
	} {
		group := x.loads(make([]byte, 1000), make([]byte, 1000))
		change(group)
		x.dry(group...)
	}
	for _, size := range []int{0, 1, 1999} {
		group := x.loads(make([]byte, size))
		group[0].ApplicationArgs[2] = word(1000)
		x.dry(group...)
	}
	unload := x.byWallet(x.shared(socOwner, factoryUnload))
	unload.Boxes = append(unload.Boxes, tx.BoxRef{}, tx.BoxRef{})
	load := x.loads(make([]byte, 9))
	x.dry(load[0], unload, load[1])
	group := x.loads(make([]byte, 9), make([]byte, 9))
	group[1] = unload
	x.dry(group...) // the box is gone again
	x.good(unload)
	x.dry(unload)
	x.refuses("NDAO", x.byWallet(owner(900)))
	for _, size := range []uint64{0, 32_769, 1 << 63} {
		x.dry(owner(size))
	}
}

// marketEscrow joins assets with an escrow that has joined, has no name, or has
// other splits.
func marketEscrow(x *akitaMarket) {
	for _, name := range []string{"rev", "", "a longer name of an escrow"} {
		x.readyWith(uint64(x.dao), escrowConfig(name, uint64(x.escrow)), teal(x.t, 11, marketListing))
		for _, splits := range []uint64{0, 1, 3} {
			x.set(x.dao, "revenue_splits", append([]byte{0, byte(splits)}, make([]byte, 20)...))
			for _, paid := range []uint64{100_000, 100_000 * (2 + splits), 100_000*(2+splits) - 1, 100_000*(2+splits) + 1} {
				x.dry(x.joins(paid, x.coin)...)
				x.dry(x.joins(paid, 1<<40)...)
			}
			x.dry(x.call(socAlice, escrowCost, word(uint64(x.coin)))...)
			x.dry(x.list(marketForCoin-300_000+100_000*splits, sale{price: 4, asset: uint64(x.coin)})...)
		}
	}
	for _, config := range marketConfigs() {
		x.dry(x.byWallet(x.shared(socOwner, escrowMove, config)))
	}
	x.dry(x.byWallet(x.shared(socOwner, escrowMove, escrowConfig(string(make([]byte, 105)), 1))))
	x.refuses("NDAO", x.shared(socOwner, escrowMove, escrowConfig("x", 1)))
	x.sign(x.escrow)
	join := x.transfer(socOwner, x.escrow.Address(), x.coin, 0)
	join.Sender = x.escrow.Address()
	x.must("setup.join", join)
	x.set(x.dao, "revenue_splits", nil) // not needed any more
	x.good(x.joins(100_000, x.coin)...)
	x.says(word(100_000), x.call(socAlice, escrowCost, word(uint64(x.coin)))...)
	x.created(x.list(marketForCoin-400_000, sale{price: 4, asset: uint64(x.coin)}))
	x.created(x.listBox(marketBoxCoin-400_000, sale{price: 4, asset: uint64(x.coin)}))
	for _, group := range x.everything() {
		x.dry(group...)
	}
}

// marketRandom runs groups with random values that stay on the ledger.
func marketRandom(x *akitaMarket, seed uint64) {
	r := socRandom(seed)
	x.ready(uint64(x.dao))
	for range 150 {
		o := sale{price: socPick(r, 3, 4, r.Uint64()), asset: socPick(r, 0, uint64(x.coin)), expiration: r.Uint64(), reserved: r.IntN(5), gate: r.Uint64N(3), marketplace: r.IntN(5), name: string(make([]byte, r.IntN(40))), proof: socPick(r, 0, 0, 3)}
		who := r.IntN(socStranger + 1)
		id := socPick(r, x.open, x.gated)
		gate := socPick(r, uint64(0), marketGate)
		at := socPick(r, x.addrs[who], x.addrs[socBob])
		switch r.IntN(9) {
		case 0:
			x.try(x.list(socPick(r, uint64(marketForAlgo), marketForCoin), o)...)
		case 1:
			x.try(x.listBox(socPick(r, uint64(marketBoxAlgo), marketBoxCoin), o)...)
		case 2:
			x.try(x.buy(who, id, r.Uint64N(1000))...)
		case 3:
			x.try(x.buyAsa(who, id, r.Uint64N(1000))...)
		case 4:
			x.try(x.gatedBuy(who, id, at, gate)...)
		case 5:
			x.try(x.gatedBuyAsa(who, id, at, gate)...)
		case 6:
			x.answers(x.merkles, merklesRead, slices.Concat([]byte(ok4), dynamic(word(r.Uint64N(100_000)))))
		case 7:
			x.try(x.joins(socPick(r, uint64(500_000), 100_000), socPick(r, x.coin, x.prize))...)
		case 8:
			x.try(x.call(who, marketDelist, word(uint64(id)))...)
			x.ready(uint64(x.dao))
		}
	}
}
