//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const impactDigest = "bd0defa3e25bdb08e01a20baef5ada78be980f0e0a026f8c1fff633064e1d1f7"

const (
	impactCreate     = graphCreate
	impactCache      = "cacheMeta(address,uint64,uint64,uint64)uint64"
	impactModifier   = "updateSubscriptionStateModifier(pay,uint64,uint64)void"
	impactCommit     = "commitStakingImpact(pay,uint64,bool)void"
	impactCheckpoint = "checkpointStakingImpact(address)(bool,uint64)"
	impactCost       = "stakingImpactCost(address)uint64"
	impactWithout    = "getUserImpactWithoutSocial(address)uint64"
	impactUser       = "getUserImpact(address)uint64"
	impactInputs     = "getUserImpactWithInputs(address,(bool,uint64,uint64,uint64,bool))uint64"
	impactSocial     = "calculateSocialImpactScore((bool,uint64,uint64,uint64,bool))uint64"
	impactMeta       = "getMeta(address)(uint64,uint64,uint64,uint64,uint64)"

	stakingCost       = "appStakeCost(address,uint64)uint64"
	stakingCommit     = "commitAppSoftStake(pay,address,uint64,uint64,bool)void"
	stakingCheckpoint = "checkpointAppSoftStake(uint64,address,uint64)(bool,uint64)"
	stakingWeighted   = "getAppWeightedStake(uint64,address,uint64,bool)(uint64,uint64)"
	subscriptionGet   = "getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	socialInputs      = "getSocialImpactInputs(address)(bool,uint64,uint64,uint64,bool)"
	nfdValid          = "isValidNfdAppId(string,uint64)bool"
	nfdField          = "readField(byte[])byte[]"
)

// nftCreator is the account that made the NFTs of Akita. Here it starts with
// algo, and a key of the test signs for it.
var nftCreator = basics.Address(unhex("0285388d5c759b63cde7e5dea5b6cd5e77bdd49bec950e14d056f29070a83897"))

type impact struct {
	*socWorld
	social, staking, subs, registry, nfd basics.AppIndex
	akta                                 basics.AssetIndex
	nft                                  map[string]basics.AssetIndex // by unit name, and one of somebody else
}

func newImpact(w *world) *impact {
	x := &impact{socWorld: newSoc(w, basics.StateSchema{NumUint: 1, NumByteSlice: 1}, 1, "social", "staking", "subs", "registry", "nfd"), nft: map[string]basics.AssetIndex{}}
	x.social, x.staking, x.subs, x.registry, x.nfd = x.named["social"], x.named["staking"], x.named["subs"], x.named["registry"], x.named["nfd"]
	x.give(x.social, x.addrs[socSigner])
	x.rekeyed[x.social.Address()] = socSigner
	x.rekeyed[nftCreator] = socSigner
	x.akta = x.asset(x.addrs[socOwner], "AKTA", 1<<60)
	for _, unit := range []string{"AKC", "AKC001", "AOG7", "AK", "", "XYZ"} {
		x.nft[unit] = x.asset(nftCreator, unit, 10)
		x.owns(socAlice, nftCreator, x.nft[unit], 1)
	}
	x.nft["other"] = x.asset(x.addrs[socOwner], "AKC", 10)
	x.owns(socAlice, x.addrs[socOwner], x.nft["other"], 1)
	x.owns(socAlice, x.addrs[socOwner], x.akta, 500_000_000_000)
	x.set(x.dao, "sal", words(uint64(x.social), 2))
	x.set(x.dao, "aal", x.aal())
	x.set(x.dao, "oal", words(1, uint64(x.registry), 3, 4, 5, 777))
	x.set(x.dao, "akita_assets", words(uint64(x.akta), 9))
	x.answers(x.staking, stakingCost, []byte(ok4+string(word(40_000))))
	x.answers(x.staking, stakingCommit, nil)
	x.answers(x.staking, stakingCheckpoint, []byte(ok4+"\x80"+string(word(5))))
	x.answers(x.staking, stakingWeighted, []byte(ok4+string(words(100_000_000_000, 15_768_000))))
	x.answers(x.subs, subscriptionGet, x.subscription(0, 0, 0, 0, 0, 0))
	x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(0x80, 2, 1_699_000_000, 1<<30, 1<<41, 4))
	x.answers(x.social, socialInputs, socInputs(0x80, 30, 1_699_990_000, 40_000, 0))
	x.answers(x.registry, nfdValid, []byte(ok4+"\x80"))
	x.set(x.nfd, "i.name", []byte("alice.algo"))
	x.set(x.nfd, "i.timeChanged", word(1_699_000_000))
	x.set(x.nfd, "i.parentAppID", word(777))
	x.set(x.nfd, "i.ver", []byte("3.16"))
	x.fields("a", "b", "c", "d")
	x.verified(x.addrs[socBob][:], x.addrs[socAlice][:])
	return x
}

func (x *impact) aal() []byte { return words(uint64(x.staking), 2, 3, 4, uint64(x.subs), 6) }

// asset makes a new one.
func (x *socWorld) asset(creator basics.Address, unit string, total uint64) basics.AssetIndex {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = creator, 1000
	a.AssetParams.Total, a.AssetParams.UnitName = total, unit
	return x.must("setup.asset", a).Txns[0].Txn.ApplyData.ConfigAsset
}

// owns gives an account so much of an asset.
func (x *socWorld) owns(who int, creator basics.Address, id basics.AssetIndex, amount uint64) {
	x.t.Helper()
	x.must("setup.join", x.transfer(who, x.addrs[who], id, 0))
	a := x.transfer(who, x.addrs[who], id, amount)
	a.Sender = creator
	x.must("setup.give", a)
}

func (x *impact) subscription(exists byte, service, start, interval, last, streak uint64) []byte {
	return x.subscriptionTo(x.wallet.Address(), exists, service, start, interval, last, streak)
}

func (x *impact) subscriptionTo(to basics.Address, exists byte, service, start, interval, last, streak uint64) []byte {
	return slices.Concat([]byte(ok4), []byte{exists}, to[:], words(service, start, 100, interval, 6, 7, last, streak, 9))
}

func socInputs(meta byte, streak, start, votes uint64, negative byte) []byte {
	return slices.Concat([]byte(ok4), []byte{meta}, words(streak, start, votes), []byte{negative})
}

func (x *impact) field(name, value string) {
	x.t.Helper()
	x.answersFor(x.nfd, nfdField, []byte(name), slices.Concat([]byte(ok4), dynamic([]byte(value))))
}

func (x *impact) fields(domain, twitter, discord, telegram string) {
	x.t.Helper()
	x.field("v.domain", domain)
	x.field("v.twitter", twitter)
	x.field("v.discord", discord)
	x.field("v.telegram", telegram)
}

func (x *impact) verified(accounts ...[]byte) {
	x.t.Helper()
	x.field("v.caAlgo.0.as", string(slices.Concat(accounts...)))
}

// call names all that a method can use for an account. One call has no room for
// that, so an empty one before it names the applications.
func (x *impact) call(from basics.Address, about int, assets []basics.AssetIndex, signature string, args ...[]byte) []tx.Transaction {
	apps := x.app(socStranger, method(socOpUp))
	apps.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.social, x.staking, x.subs, x.registry, x.nfd}
	a := x.app(socOwner, method(signature), args...)
	a.Sender = from
	a.Accounts = []basics.Address{x.addrs[about]}
	a.ForeignAssets = assets
	a.Boxes = []tx.BoxRef{{Name: []byte("m" + string(x.addrs[about][:]))}, {Name: []byte("s" + string(word(2)))}}
	a.Fee.Raw = 12_000
	return []tx.Transaction{apps, a}
}

func (x *impact) bySocial(about int, signature string, args ...[]byte) []tx.Transaction {
	return x.call(x.social.Address(), about, []basics.AssetIndex{x.akta, x.nft["AKC"]}, signature, args...)
}

func (x *impact) byAnyone(about int, signature string, args ...[]byte) []tx.Transaction {
	return x.call(x.addrs[socStranger], about, []basics.AssetIndex{x.akta, x.nft["AKC"]}, signature, args...)
}

func (x *impact) cache(about int, sub uint64, nfd basics.AppIndex, nft basics.AssetIndex) []tx.Transaction {
	return x.call(x.social.Address(), about, []basics.AssetIndex{x.akta, nft}, impactCache, x.addrs[about][:], word(sub), word(uint64(nfd)), word(uint64(nft)))
}

// paid puts a payment between the two calls.
func (x *impact) paid(amount uint64, group []tx.Transaction) []tx.Transaction {
	pay := x.pay(socAlice, amount)
	pay.Sender = group[1].Sender
	return []tx.Transaction{group[0], pay, group[1]}
}

// shared is call for the methods of all contracts.
func (x *impact) shared(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet}
	return a
}

// ready: Alice has registered all, Bob nothing.
func (x *impact) ready(dao any) {
	state := map[string]any{"version": []byte("1")}
	if dao != nil {
		state["akita_dao"] = dao
	}
	x.place(state, map[string][]byte{"m" + string(x.addrs[socAlice][:]): words(3, uint64(x.nfd), 1_699_000_000, 120, uint64(x.nft["AKC"])), "s" + string(word(2)): word(2)})
}

func (x *impact) everything() [][]tx.Transaction {
	alice, bob := x.addrs[socAlice][:], x.addrs[socBob][:]
	inputs := socInputs(0x80, 61, 1_600_000_000, 200_000, 0x80)[4:]
	wallet := func(group []tx.Transaction) []tx.Transaction {
		group[1].Sender = x.wallet.Address()
		return group
	}
	return [][]tx.Transaction{
		x.cache(socAlice, 0, 0, 0), x.cache(socAlice, 3, 0, 0), x.cache(socAlice, 0, x.nfd, 0), x.cache(socAlice, 0, 0, x.nft["AKC"]), x.cache(socBob, 3, x.nfd, x.nft["AKC"]), x.cache(socAlice, 5, 0, 0),
		x.paid(9_300, wallet(x.byAnyone(socAlice, impactModifier, word(2), word(7)))),
		x.paid(40_000, x.byAnyone(socAlice, impactCommit, word(5), []byte{0x80})),
		x.byAnyone(socAlice, impactCheckpoint, alice), x.byAnyone(socAlice, impactCost, alice),
		x.byAnyone(socAlice, impactWithout, alice), x.byAnyone(socAlice, impactUser, alice), x.byAnyone(socBob, impactUser, bob),
		x.bySocial(socAlice, impactInputs, alice, inputs), x.bySocial(socAlice, impactSocial, inputs),
		x.byAnyone(socAlice, impactMeta, alice), x.byAnyone(socBob, impactMeta, bob),
	}
}

func TestM1AkitaImpact(t *testing.T) {
	rich := func(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
		calm(g, b)
		g.Balances[nftCreator] = basics.AccountData{MicroAlgos: basics.MicroAlgos{Raw: 100_000_000}, AuthAddr: genesisAccount(socSigner)}
	}
	socPilot(t, "impact", impactDigest, socEmpty, func(p *pilot) {
		run := func(name string, body func(x *impact)) {
			p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newImpact(w)) }, rich)
		}
		run("life", impactLife)
		run("create", func(x *impact) {
			x.born(x.creation(impactCreate, word(uint64(x.dao)), dynamic([]byte("1.0"))), 2)
		})
		run("forms", func(x *impact) {
			x.ready(uint64(x.dao))
			for _, group := range x.everything() {
				x.probe(group, 0)
				x.fees(group)
			}
		})
		run("common", func(x *impact) { x.ready(uint64(x.dao)); x.common(x.shared) })
		run("lists", func(x *impact) {
			x.ready(uint64(x.dao))
			social := uint64(x.social)
			aal := x.aal()
			oal := words(1, uint64(x.registry), 3, 4, 5, 777)
			x.stored(x.ready, x.everything, map[string][]any{
				"sal":          {words(social, 2), nil, uint64(3), []byte{}, word(social)[:7], word(social), words(0), words(1 << 50), words(uint64(x.plugin))},
				"aal":          {aal, nil, uint64(3), []byte{}, aal[:7], aal[:8], aal[:39], words(0, 2, 3, 4, uint64(x.subs)), words(uint64(x.staking), 2, 3, 4, 0), words(1<<50, 2, 3, 4, 1<<50)},
				"oal":          {oal, nil, uint64(3), []byte{}, oal[:15], oal[:16], oal[:47], words(1, 0, 3, 4, 5, 778), words(1, 1<<50, 3, 4, 5, 6)},
				"akita_assets": {words(uint64(x.akta), 9), nil, uint64(3), []byte{}, word(uint64(x.akta))[:7], word(uint64(x.akta)), words(0), words(1 << 50)},
				"wallet":       {uint64(x.wallet), nil, uint64(0), uint64(1 << 50), []byte("w"), uint64(x.plugin)},
			})
		})
		run("absent", impactAbsent)
		run("answers", impactAnswers)
		run("names", impactNames)
		run("scores", impactScores)
		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *impact) { impactRandom(x, seed) })
		}
	})
}

// impactAbsent names applications that do not exist, sends calls without the
// payment before them, and leaves an account out that only the NFT asks for.
func impactAbsent(x *impact) {
	x.ready(uint64(x.dao))
	const none = 1 << 40
	without := func(id basics.AppIndex) {
		x.t.Helper()
		for _, group := range x.everything() {
			group[0].ForeignApps[slices.Index(group[0].ForeignApps, id)] = none
			x.dry(group...)
		}
	}
	x.set(x.dao, "sal", words(none, 2))
	without(x.social)
	x.set(x.dao, "sal", words(uint64(x.social), 2))
	x.set(x.dao, "wallet", uint64(none))
	without(x.wallet)
	x.set(x.dao, "wallet", uint64(x.wallet))
	for _, group := range x.everything() {
		x.dry(group[len(group)-1])
	}
	x.set(x.dao, "akita_assets", words(0))
	for _, group := range x.everything() {
		group[len(group)-1].Accounts = nil
		x.dry(group...)
	}
}

// impactAnswers tries every answer of the applications around the contract.
func impactAnswers(x *impact) {
	x.ready(uint64(x.dao))
	groups := x.everything()
	all := func(list ...int) {
		x.t.Helper()
		for _, i := range list {
			x.dry(groups[i]...)
		}
	}
	try := func(id basics.AppIndex, signature string, arg, good []byte, list ...int) {
		x.t.Helper()
		for _, with := range socMalformed(good[4:]) {
			x.answersFor(id, signature, arg, with)
			all(list...)
		}
		key := socSelector(signature)
		if arg != nil {
			key += string(arg[len(arg)-4:])
		}
		x.set(id, key, uint64(0)) // refuses
		all(list...)
		x.answersFor(id, signature, arg, good)
	}
	flags := func(change func(flag byte), list ...int) {
		x.t.Helper()
		for _, flag := range []byte{0, 1, 0x7f, 0x80, 0xff} {
			change(flag)
			all(list...)
		}
	}
	try(x.staking, stakingCost, nil, []byte(ok4+string(word(40_000))), 7, 9)
	try(x.staking, stakingCheckpoint, nil, []byte(ok4+"\x80"+string(word(5))), 8)
	flags(func(f byte) { x.answers(x.staking, stakingCheckpoint, slices.Concat([]byte(ok4), []byte{f}, word(1))) }, 8)
	try(x.staking, stakingWeighted, nil, []byte(ok4+string(words(100_000_000_000, 15_768_000))), 10, 11, 13)
	x.set(x.staking, socSelector(stakingCommit), uint64(0))
	all(7)
	x.answers(x.staking, stakingCommit, []byte("anything"))
	all(7)
	for _, flag := range []byte{0, 1, 0x7f, 0xff} { // passed on as they are
		x.dry(x.paid(40_000, x.byAnyone(socAlice, impactCommit, word(5), []byte{flag}))...)
	}
	sub := x.subscription(0x80, 2, 1_699_000_000, 1<<30, 1<<41, 4)
	try(x.subs, subscriptionGet, word(3), sub, 1, 11)
	flags(func(f byte) {
		x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(f, 2, 1_699_000_000, 1<<30, 1<<41, 4))
	}, 1, 11)
	now := x.now()
	for _, with := range [][]byte{
		x.subscription(0x80, 0, 1_699_000_000, 1<<30, 1<<41, 4), x.subscriptionTo(x.addrs[socBob], 0x80, 2, 1_699_000_000, 1<<30, 1<<41, 4),
		x.subscription(0x80, 2, 1_699_000_000, 0, 1<<41, 4), x.subscription(0x80, 2, 1<<60, 1<<30, 1<<41, 4), // no interval, a start in the future
		x.subscription(0x80, 2, 1_699_000_000, 1<<40, 1<<41, 4), x.subscription(0x80, 2, 1_699_000_000, ^uint64(0), 1<<41, 4),
		x.subscription(0x80, 2, 1_699_000_000, 1<<30, 0, 4), x.subscription(0x80, 9, 1_699_000_000, 1<<30, 1<<41, 4),
		x.subscription(0x80, 2, 1_699_000_000, 1<<30, 1<<41, 12), x.subscription(0x80, 2, 1_699_000_000, 1<<30, 1<<41, 1<<63),
	} {
		x.answersFor(x.subs, subscriptionGet, word(3), with)
		all(1, 11)
	}
	for last := now - 1100; last < now+600; last += 60 { // paid a period ago
		x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(0x80, 2, 1_699_000_000, 1000, last, 4))
		all(1)
	}
	x.answersFor(x.subs, subscriptionGet, word(3), sub)
	try(x.social, socialInputs, nil, socInputs(0x80, 30, 1_699_990_000, 40_000, 0), 11, 12)
	flags(func(f byte) { x.answers(x.social, socialInputs, socInputs(f, 30, 1_699_990_000, 40_000, 0)) }, 11, 12)
	flags(func(f byte) { x.answers(x.social, socialInputs, socInputs(0x80, 30, 1_699_990_000, 40_000, f)) }, 11, 12)
	try(x.registry, nfdValid, nil, []byte(ok4+"\x80"), 2)
	flags(func(f byte) { x.answers(x.registry, nfdValid, []byte(ok4+string([]byte{f}))) }, 2)
	for _, name := range []string{"v.domain", "v.twitter", "v.discord", "v.telegram"} {
		for _, value := range []string{"", "x", "a long value of a field"} {
			good := slices.Concat([]byte(ok4), dynamic([]byte(value)))
			try(x.nfd, nfdField, []byte(name), good, 2)
			all(2)
		}
	}
	list := slices.Concat([]byte(ok4), dynamic(x.addrs[socAlice][:]))
	try(x.nfd, nfdField, []byte("0.as"), list, 2)
	for _, header := range [][]byte{{0}, {0, 1}, {255, 255}} {
		x.answersFor(x.nfd, nfdField, []byte("0.as"), slices.Concat([]byte(ok4), header))
		all(2)
	}
}

// impactNames tries what the application of a name can hold.
func impactNames(x *impact) {
	x.ready(uint64(x.dao))
	register := func() {
		x.t.Helper()
		x.dry(x.cache(socAlice, 0, x.nfd, 0)...)
	}
	alice, bob, zero := x.addrs[socAlice][:], x.addrs[socBob][:], make([]byte, 32)
	for _, list := range [][][]byte{{}, {alice}, {bob}, {zero}, {zero, alice}, {bob, bob, bob, alice, zero}, {alice[:31]}, {bob, alice[:31]}, {bob[:1], alice}, {bob, alice, bob[:5]}, {bob[:3]}} {
		x.verified(list...)
		register()
	}
	who := x.zeroCache()
	x.verified(zero, zero)
	x.dry(who...)
	x.verified(alice)
	state := map[string][]any{
		"i.name":        {[]byte("alice.algo"), nil, uint64(1), []byte{}, slices.Repeat([]byte("n"), 100)},
		"i.timeChanged": {word(1_699_000_000), nil, uint64(1), []byte{}, []byte{7}, make([]byte, 9), word(1_699_000_001)},
		"i.parentAppID": {word(777), nil, uint64(777), []byte{}, word(778), make([]byte, 9), []byte{3, 9}},
		"i.ver":         {[]byte("3.16"), nil, uint64(3), []byte{}, []byte("3"), []byte("3."), []byte("2.9"), []byte("4.0")},
	}
	for _, key := range slices.Sorted(maps.Keys(state)) {
		values := state[key]
		for _, value := range append(slices.Clone(values[1:]), values[0]) {
			x.set(x.nfd, key, value)
			register()
			x.dry(x.byAnyone(socAlice, impactWithout, alice)...)
		}
	}
	for _, id := range []basics.AppIndex{1 << 40, x.plugin} {
		group := x.cache(socAlice, 0, id, 0)
		group[0].ForeignApps[6] = id
		x.dry(group...)
	}
	for _, id := range []basics.AssetIndex{x.nft["other"], x.akta, 1 << 40} {
		x.dry(x.cache(socAlice, 0, 0, id)...)
	}
}

// zeroCache registers the name for the account of zeros.
func (x *impact) zeroCache() []tx.Transaction {
	group := x.cache(socAlice, 0, x.nfd, 0)
	group[1].ApplicationArgs[1] = make([]byte, 32)
	group[1].Boxes = []tx.BoxRef{{Name: []byte("m" + string(make([]byte, 32)))}}
	return group
}

// scoreOf is what the contract should give for social inputs, written from the
// rules and not from the programs.
func scoreOf(now, streak, start, votes uint64, negative bool) uint64 {
	score := min(streak*100/60, 100) + min((now-start)*75/63_072_000, 75)
	swing := min(votes*75/100_000, 75)
	if negative {
		return score - min(score, swing)
	}
	return score + swing
}

func stakeOf(amount, age uint64) uint64 {
	if amount < 10_000_000_000 || age < 2_592_000 {
		return 0
	}
	return min(age, 31_536_000) * (min(amount, 200_000_000_000) * 250 / 200_000_000_000) / 31_536_000
}

// impactScores checks the limits of every part against the model.
func impactScores(x *impact) {
	x.ready(uint64(x.dao))
	alice, bob := x.addrs[socAlice][:], x.addrs[socBob][:]
	start := x.now() - 1_000_000
	x.says(word(0), x.bySocial(socAlice, impactSocial, socInputs(0, 60, start, 1, 0)[4:])...)
	for _, streak := range []uint64{0, 1, 29, 59, 60, 61, 1 << 62} {
		for _, votes := range []uint64{0, 1, 1_333, 1_334, 99_999, 100_000, 101_333, 101_334, 1 << 50} {
			for _, negative := range []byte{0, 0x80} {
				group := x.bySocial(socAlice, impactSocial, socInputs(0x80, streak, start, votes, negative)[4:])
				if streak > 61 {
					x.dry(group...)
					continue
				}
				x.says(word(scoreOf(start+1_000_000, streak, start, votes, negative != 0)), group...)
			}
		}
	}
	for _, age := range []uint64{0, 840_960, 63_071_000, 63_072_000, 63_073_000, 1 << 30} {
		x.dry(x.bySocial(socAlice, impactSocial, socInputs(0x80, 0, x.now()-age, 0, 0)[4:])...)
	}
	for _, in := range [][]byte{socInputs(0x80, 1<<63, start, 0, 0), socInputs(0x80, 0, x.now()+100_000, 0, 0), socInputs(0x80, 0, start, 1<<60, 0)} { // too much, or in the future
		x.dry(x.bySocial(socAlice, impactSocial, in[4:])...)
	}
	// Bob has nothing but a stake.
	for _, amount := range []uint64{0, 9_999_999_999, 10_000_000_000, 123_456_789_012, 199_999_999_999, 200_000_000_000, 1 << 63} {
		for _, age := range []uint64{0, 2_591_999, 2_592_000, 31_535_999, 31_536_000, 1 << 63} {
			x.answers(x.staking, stakingWeighted, slices.Concat([]byte(ok4), words(amount, age)))
			x.says(word(max(1, stakeOf(amount, age))), x.byAnyone(socBob, impactWithout, bob)...)
		}
	}
	x.answers(x.staking, stakingWeighted, slices.Concat([]byte(ok4), words(0, 0)))
	// What Alice subscribes to, and by what the DAO divides it.
	without := x.byAnyone(socAlice, impactWithout, alice)
	const rest = 120 + 25 + 50 // the name, half a million AKTA and the NFT
	for _, by := range []uint64{1, 2, 7, 251, 0} {
		group := x.byAnyone(socAlice, impactModifier, word(2), word(by))
		group[1].Sender = x.wallet.Address()
		x.good(x.paid(9_300, group)...)
		for _, streak := range []uint64{0, 1, 11, 12, 13, 1 << 62} {
			x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(0x80, 2, 1_699_000_000, 1<<30, 1<<41, streak))
			if by == 0 {
				x.dry(without...)
				continue
			}
			want := streak * 20 / by
			if streak >= 12 {
				want = 250 / by
			}
			x.says(word(rest+want), without...)
		}
	}
	x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(0, 0, 0, 0, 0, 0))
	// AKTA that Alice holds, at both sides of each limit.
	held := uint64(500_000_000_000)
	for _, amount := range []uint64{0, 9_999_999_999, 10_000_000_000, 20_000_000_000, 999_999_999_999, 1_000_000_000_000, 1_000_000_000_001} {
		give := x.transfer(socAlice, x.addrs[socOwner], x.akta, held)
		if held > 0 {
			x.must("setup.give", give)
		}
		x.must("setup.give", x.transfer(socOwner, x.addrs[socAlice], x.akta, amount))
		held = amount
		want := uint64(0)
		if amount >= 10_000_000_000 {
			want = min(amount, 1_000_000_000_000) * 50 / 1_000_000_000_000
		}
		x.says(word(170+want), without...)
	}
	// NFTs by their unit names.
	for _, unit := range []string{"AKC001", "AOG7", "AK", "", "XYZ"} {
		x.good(x.cache(socAlice, 0, 0, x.nft[unit])...)
		x.says(word(50+map[string]uint64{"AKC001": 50, "AOG7": 25}[unit]), x.call(x.addrs[socStranger], socAlice, []basics.AssetIndex{x.akta, x.nft[unit]}, impactWithout, alice)...)
	}
	// Sold after the registration, or of somebody else, or gone.
	x.good(x.cache(socAlice, 0, 0, x.nft["AKC"])...)
	x.must("setup.sell", func() tx.Transaction {
		a := x.transfer(socAlice, nftCreator, x.nft["AKC"], 1)
		return a
	}())
	x.says(word(50), without...)
	x.refuses("NONT", x.cache(socAlice, 0, 0, x.nft["AKC"])...)
	for _, id := range []uint64{uint64(x.nft["other"]), 1 << 40} {
		x.place(map[string]any{"version": []byte("1"), "akita_dao": uint64(x.dao)}, map[string][]byte{"m" + string(alice): words(0, 0, 0, 0, id)})
		x.dry(x.call(x.addrs[socStranger], socAlice, []basics.AssetIndex{x.akta, basics.AssetIndex(id)}, impactWithout, alice)...)
	}
}

// impactLife checks results that are known without the original.
func impactLife(x *impact) {
	alice, bob := x.addrs[socAlice][:], x.addrs[socBob][:]
	x.must("create", x.creation(impactCreate, word(uint64(x.dao)), dynamic([]byte("1.0"))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(uint64(x.dao))})
	x.must("setup.fund", x.pay(socOwner, 10_000_000))
	x.good(x.shared(socStranger, socOpUp))
	nft := x.nft["AKC"]
	x.refuses("NSOC", x.byAnyone(socAlice, impactCache, alice, word(0), word(0), word(0))...)
	x.refuses("NSUB", x.cache(socAlice, 5, 0, 0)...)
	x.refuses("NONT", x.cache(socBob, 0, 0, nft)...)
	x.refuses("NANT", x.cache(socAlice, 0, 0, x.nft["other"])...)
	x.refuses("NONF", func() []tx.Transaction { return x.cache(socCarol, 0, x.nfd, 0) }()...)
	x.answers(x.registry, nfdValid, []byte(ok4+"\x00"))
	x.refuses("NNFD", x.cache(socAlice, 0, x.nfd, 0)...)
	x.answers(x.registry, nfdValid, []byte(ok4+"\x80"))
	x.says(word(150), x.cache(socAlice, 3, x.nfd, nft)...)
	x.fields("", "b", "", "d")
	x.set(x.nfd, "i.parentAppID", nil)
	x.says(word(80), x.cache(socAlice, 3, x.nfd, nft)...)
	x.set(x.nfd, "i.ver", []byte("2.16"))
	x.says(word(50), x.cache(socAlice, 3, x.nfd, nft)...)
	x.says(words(3, uint64(x.nfd), 1_699_000_000, 50, uint64(nft)), x.byAnyone(socAlice, impactMeta, alice)...)

	modify := func(by, amount uint64) []tx.Transaction {
		group := x.byAnyone(socAlice, impactModifier, word(2), word(by))
		group[1].Sender = x.wallet.Address()
		return x.paid(amount, group)
	}
	x.refuses("NDAO", x.paid(9_300, x.byAnyone(socAlice, impactModifier, word(2), word(4)))...)
	x.refuses("IPAY", modify(4, 9_299)...)
	// 125 for half the stake, half of that for half a year.
	const base = 62 + 50 + 25 + 50
	x.says(word(base), x.byAnyone(socAlice, impactWithout, alice)...)
	x.good(modify(4, 9_300)...)
	x.says(word(base+20), x.byAnyone(socAlice, impactWithout, alice)...)
	x.set(x.dao, "akita_assets", words(0))
	x.says(word(50+50+20), x.byAnyone(socAlice, impactWithout, alice)...)
	x.says(word(1), x.byAnyone(socBob, impactWithout, bob)...)
	x.set(x.dao, "akita_assets", words(uint64(x.akta)))
	x.set(x.nfd, "i.timeChanged", word(1_699_000_001))
	x.refuses("CNFD", x.byAnyone(socAlice, impactUser, alice)...)
	x.refuses("NSOC", x.byAnyone(socAlice, impactInputs, alice, socInputs(0, 0, 0, 0, 0)[4:])...)
	x.refuses("NSOC", x.byAnyone(socAlice, impactSocial, socInputs(0, 0, 0, 0, 0)[4:])...)
	x.says(word(62+100+75), x.bySocial(socBob, impactInputs, bob, socInputs(0x80, 60, 1, 0, 0)[4:])...)

	x.says(word(40_000), x.byAnyone(socAlice, impactCost, alice)...)
	x.says(slices.Concat([]byte{0x80}, word(5)), x.byAnyone(socAlice, impactCheckpoint, alice)...)
	x.refuses("IPAY", x.paid(39_999, x.byAnyone(socAlice, impactCommit, word(5), []byte{0x80}))...)
	in := socInners(x.good(x.paid(40_000, x.byAnyone(socAlice, impactCommit, word(5), []byte{0x80}))...))
	pay, stake := in[1].Txn, in[2].Txn
	want := [][]byte{unhex(method(stakingCommit)), x.addrs[socStranger][:], word(uint64(x.akta)), word(5), {0x80}}
	if pay.Receiver != x.staking.Address() || pay.Amount.Raw != 40_000 || stake.ApplicationID != x.staking || !slices.EqualFunc(stake.ApplicationArgs, want, slices.Equal) {
		x.t.Fatalf("%s: staked %v %x", x.arm, pay.PaymentTxnFields, stake.ApplicationArgs)
	}
	x.good(x.byWallet(x.shared(socOwner, socMove, word(77))))
	x.holds(map[string]basics.TealValue{"version": s("1.0"), "akita_dao": u(77)})
}

func impactRandom(x *impact, seed uint64) {
	r := socRandom(seed)
	x.ready(uint64(x.dao))
	flag := func() byte { return socPick(r, byte(0), 0x80, 0x80) }
	for range 120 {
		who := socPick(r, socAlice, socBob)
		x.answers(x.staking, stakingWeighted, slices.Concat([]byte(ok4), words(r.Uint64N(250_000_000_000), r.Uint64N(40_000_000))))
		x.answersFor(x.subs, subscriptionGet, word(3), x.subscription(flag(), 2+r.Uint64N(2), x.now()-r.Uint64N(1<<20), 1+r.Uint64N(1<<20), x.now()-r.Uint64N(1<<20), r.Uint64N(16)))
		inputs := socInputs(flag(), r.Uint64N(80), x.now()-r.Uint64N(80_000_000), r.Uint64N(150_000), flag())
		x.answers(x.social, socialInputs, inputs)
		x.set(x.nfd, "i.timeChanged", word(1_699_000_000+r.Uint64N(2)))
		nft := x.nft[socPick(r, "AKC", "AOG7", "XYZ")]
		modify := x.byAnyone(who, impactModifier, word(2), word(r.Uint64N(5)))
		modify[1].Sender = x.wallet.Address()
		seen := x.addrs[who][:]
		groups := [][]tx.Transaction{x.cache(who, socPick(r, uint64(0), 3), socPick(r, 0, x.nfd), socPick(r, 0, nft)), x.paid(9_300, modify)}
		for _, group := range [][]tx.Transaction{x.byAnyone(who, impactUser, seen), x.byAnyone(who, impactWithout, seen), x.bySocial(who, impactInputs, seen, inputs[4:]), x.bySocial(who, impactSocial, inputs[4:])} {
			group[1].ForeignAssets = []basics.AssetIndex{x.akta, x.nft["AKC"], x.nft["AOG7"], x.nft["XYZ"]}
			groups = append(groups, group)
		}
		for _, group := range groups {
			x.try(group...)
		}
	}
}
