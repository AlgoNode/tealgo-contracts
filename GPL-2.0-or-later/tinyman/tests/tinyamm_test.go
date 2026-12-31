//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const (
	tinyAMM    = "dd63834ddcd51013ec0a22142497ad4c6d74e421e6c79149422c243346691f56"
	tinyClear7 = "18ae2b5f0cd69ba19d8565c5560b1358f51289a0710ec225f253413ca603d8e3"
)

const (
	ammBootstrap = "bootstrap"
	ammFirst     = "add_initial_liquidity"
	ammAdd       = "add_liquidity"
	ammRemove    = "remove_liquidity"
	ammSwap      = "swap"
	ammLoan      = "flash_loan"
	ammRepaid    = "verify_flash_loan"
	ammFlash     = "flash_swap"
	ammSettled   = "verify_flash_swap"
	ammFees      = "claim_fees"
	ammExtra     = "claim_extra"
	ammFee       = "set_fee"
	ammCollector = "set_fee_collector"
	ammSetter    = "set_fee_setter"
	ammManager   = "set_fee_manager"
	ammIn        = "fixed-input"
	ammOut       = "fixed-output"
	ammFlexible  = "flexible"
	ammSingle    = "single"
)

// ammWorld is the exchange with some assets.
type ammWorld struct {
	*tinyWorld
	amm    basics.AppIndex     // 0 if it is the tested application
	tokens []basics.AssetIndex // each has a higher ID than the last one
}

// ammPool is the account of a pool.
type ammPool struct {
	address basics.Address
	tokens  [2]basics.AssetIndex // the first has the higher ID
	own     basics.AssetIndex    // for the shares of the pool
}

func newAMM(w *world) *ammWorld {
	w.logic = map[basics.Address][]byte{}
	return &ammWorld{tinyWorld: &tinyWorld{world: w, slices: 3, pages: 3, locals: 12, texts: 2}}
}

func (x *ammWorld) app() basics.AppIndex {
	if x.amm != 0 {
		return x.amm
	}
	return x.id
}

// named makes an asset that all accounts but the stranger hold.
func (x *ammWorld) named(unit string, total uint64) basics.AssetIndex {
	x.t.Helper()
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw = x.addrs[tinyOwner], 1000
	issue.AssetParams = basics.AssetParams{Total: total, UnitName: unit, Freeze: x.addrs[tinyOwner], Clawback: x.addrs[tinyOwner]}
	id := x.must("setup.asset", issue).Txns[0].Txn.ApplyData.ConfigAsset
	var group []tx.Transaction
	for _, who := range []int{tinyAlice, tinyBob, tinyCarol, tinyManager} {
		group = append(group, x.transfer(who, x.addrs[who], id, 0), x.transfer(tinyOwner, x.addrs[who], id, total/5))
	}
	x.must("setup.holdings", group...)
	return id
}

func (x *ammWorld) begin() {
	x.t.Helper()
	x.tokens = nil
	x.start()
	for _, unit := range []string{"GOLD", "SILVER", "COPPER"} {
		x.tokens = append(x.tokens, x.named(unit, math.MaxUint64))
	}
}

// pool is the one of two assets, which need not exist yet.
func (x *ammWorld) pool(first, second basics.AssetIndex) *ammPool {
	program := "\x06\x80\x18" + string(word(uint64(x.app()))) + string(word(uint64(first))) + string(word(uint64(second))) + "\x81\x00[5\x004\x001\x18\x12D1\x19\x81\x01\x12D\x81\x01C"
	p := &ammPool{address: basics.Address(crypto.Hash([]byte("Program" + program))), tokens: [2]basics.AssetIndex{first, second}}
	x.logic[p.address] = []byte(program)
	x.addrs = append(x.addrs, p.address)
	return p
}

// boots is the call that makes the pool.
func (x *ammWorld) boots(p *ammPool) tx.Transaction {
	a := x.to(x.app(), tinyOwner, ammBootstrap)
	a.Sender, a.RekeyTo, a.OnCompletion, a.Fee.Raw = p.address, x.app().Address(), tx.OptInOC, 7000
	a.ForeignAssets = p.tokens[:]
	if p.tokens[1] == 0 {
		a.Fee.Raw = 6000
	}
	return a
}

// knows reads the asset of the pool and lets the accounts hold it.
func (x *ammWorld) knows(p *ammPool) {
	x.t.Helper()
	p.own = basics.AssetIndex(x.of(p, "pool_token_asset_id"))
	delete(x.logic, p.address)
	x.must("setup.join", x.transfer(tinyAlice, x.addrs[tinyAlice], p.own, 0), x.transfer(tinyBob, x.addrs[tinyBob], p.own, 0), x.transfer(tinyCarol, x.addrs[tinyCarol], p.own, 0))
}

// opens makes a pool that has as much liquidity as told.
func (x *ammWorld) opens(first, second basics.AssetIndex, amounts ...uint64) *ammPool {
	x.t.Helper()
	p := x.pool(first, second)
	x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
	x.good(x.boots(p))
	x.knows(p)
	if len(amounts) > 0 {
		x.good(x.firsts(p, tinyAlice, amounts[0], amounts[1])...)
	}
	return p
}

// of is a number in the state of the pool.
func (x *ammWorld) of(p *ammPool, key string) uint64 {
	return x.account(p.address).AppLocalStates[x.app()].KeyValue[key].Uint
}

func (x *ammWorld) reserves(p *ammPool) [2]uint64 {
	return [2]uint64{x.of(p, "asset_1_reserves"), x.of(p, "asset_2_reserves")}
}

func (x *ammWorld) held(who basics.Address, token basics.AssetIndex) uint64 {
	if token == 0 {
		return x.account(who).MicroAlgos.Raw
	}
	return x.account(who).Assets[token].Amount
}

func (x *ammWorld) wants(what string, got, want any) {
	x.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		x.t.Fatalf("%s: group %d: %s is %v, want %v", x.arm, len(x.records), what, got, want)
	}
}

// call is one of the pool, with a fee for the two inner calls that it can make.
func (x *ammWorld) call(p *ammPool, from int, method string, args ...any) tx.Transaction {
	a := x.to(x.app(), from, append([]any{method}, args...)...)
	a.Accounts, a.Fee.Raw, a.ForeignAssets = []basics.Address{p.address}, 3000, []basics.AssetIndex{p.tokens[0], p.tokens[1]}
	if p.tokens[1] == 0 {
		a.ForeignAssets = a.ForeignAssets[:1]
	}
	switch method {
	case ammFirst, ammAdd, ammExtra:
		a.ForeignAssets = append(a.ForeignAssets, p.own)
	case ammFees, ammCollector, ammSetter, ammManager:
		if who := x.state()["fee_collector"].Bytes; method == ammFees && len(who) == 32 {
			a.Accounts = append(a.Accounts, basics.Address([]byte(who)))
		}
	case ammFee:
		a.Fee.Raw = 1000
	}
	return a
}

// roles are calls that name an account instead of a pool.
func (x *ammWorld) role(from int, method string, who basics.Address) tx.Transaction {
	a := x.to(x.app(), from, method)
	a.Accounts = []basics.Address{who}
	return a
}

func (x *ammWorld) extra(from int, who basics.Address, token basics.AssetIndex) tx.Transaction {
	a := x.to(x.app(), from, ammExtra)
	a.Accounts, a.ForeignAssets, a.Fee.Raw = []basics.Address{who, basics.Address([]byte(x.state()["fee_collector"].Bytes))}, []basics.AssetIndex{token}, 2000
	return a
}

// gives sends an asset or Algo to the pool.
func (x *ammWorld) gives(p *ammPool, from int, token basics.AssetIndex, amount uint64) tx.Transaction {
	if token == 0 {
		return x.sends(from, p.address, amount)
	}
	return x.transfer(from, p.address, token, amount)
}

func (x *ammWorld) firsts(p *ammPool, from int, one, two uint64) []tx.Transaction {
	a := x.call(p, from, ammFirst)
	a.Fee.Raw = 2000
	return []tx.Transaction{x.gives(p, from, p.tokens[0], one), x.gives(p, from, p.tokens[1], two), a}
}

func (x *ammWorld) adds(p *ammPool, from int, one, two, least uint64) []tx.Transaction {
	return []tx.Transaction{x.gives(p, from, p.tokens[0], one), x.gives(p, from, p.tokens[1], two), x.call(p, from, ammAdd, ammFlexible, least)}
}

func (x *ammWorld) single(p *ammPool, from, side int, amount, least uint64) []tx.Transaction {
	return []tx.Transaction{x.gives(p, from, p.tokens[side], amount), x.call(p, from, ammAdd, ammSingle, least)}
}

func (x *ammWorld) removes(p *ammPool, from int, amount, one, two uint64) []tx.Transaction {
	a := x.call(p, from, ammRemove, one, two)
	a.ForeignAssets = p.tokens[:]
	return []tx.Transaction{x.gives(p, from, p.own, amount), a}
}

func (x *ammWorld) removesOne(p *ammPool, from, side int, amount, least uint64) []tx.Transaction {
	group := x.removes(p, from, amount, least, least)
	group[1].ForeignAssets = []basics.AssetIndex{p.tokens[side]}
	return group
}

func (x *ammWorld) swaps(p *ammPool, from, side int, mode string, amount, least uint64) []tx.Transaction {
	return []tx.Transaction{x.gives(p, from, p.tokens[side], amount), x.call(p, from, ammSwap, mode, least)}
}

// owes is what the pool wants for a loan.
func (x *ammWorld) owes(p *ammPool, amount uint64) uint64 {
	return amount + amount*x.of(p, "total_fee_share")/10_000
}

// loans borrows and repays with something on top.
func (x *ammWorld) loans(p *ammPool, from int, one, two, more uint64) []tx.Transaction {
	distance := uint64(2)
	if one != 0 && two != 0 {
		distance = 3
	}
	group := []tx.Transaction{x.call(p, from, ammLoan, distance, one, two)}
	if one != 0 {
		group = append(group, x.gives(p, from, p.tokens[0], x.owes(p, one)+more))
	}
	if two != 0 || one == 0 {
		group = append(group, x.gives(p, from, p.tokens[1], x.owes(p, two)+more))
	}
	last := x.call(p, from, ammRepaid, distance)
	last.Fee.Raw = 1000
	return append(group, last)
}

// flashes takes two amounts and returns two others.
func (x *ammWorld) flashes(p *ammPool, from int, one, two, back1, back2 uint64) []tx.Transaction {
	last := x.call(p, from, ammSettled, 3)
	last.Fee.Raw = 1000
	return []tx.Transaction{x.call(p, from, ammFlash, 3, one, two), x.gives(p, from, p.tokens[0], back1), x.gives(p, from, p.tokens[1], back2), last}
}

func TestM1TinymanAMM(t *testing.T) {
	p := tinyPilot(t, "tinymanamm", "tinymanamm", tinyAMM, tinyClear7)
	run := func(name string, body func(x *ammWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newAMM(w)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", ammLife)
		run("create", ammCreate)
		run("bootstrap", ammBoots)
		run("roles", ammRoles)
		run("forms", ammForms)
		run("liquidity", ammLiquidity)
		run("swaps", ammSwaps)
		run("loans", ammLoans)
		run("flash", ammFlashes)
		run("sizes", ammSizes)
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x *ammWorld) { ammRandom(x, seed) })
		}
	})
	p.done(101) // follows the list of all actions
}

// ammLife has amounts that were worked out by hand.
func ammLife(x *ammWorld) {
	x.begin()
	gold, silver := x.tokens[0], x.tokens[1]
	p := x.opens(silver, gold)
	params := x.account(x.id.Address()).AssetParams[p.own]
	x.wants("asset", fmt.Sprint(params.Total, params.Decimals, params.UnitName, params.AssetName, params.URL, params.Reserve == p.address),
		fmt.Sprint(uint64(math.MaxUint64), 6, "TMPOOL2", "TinymanPool2.0 SILVER-GOLD", "https://tinyman.org", true))
	x.wants("metadata", params.MetadataHash, [32]byte(append(append(word(uint64(silver)), word(uint64(gold))...), make([]byte, 16)...)))
	x.good(x.firsts(p, tinyAlice, 1_000_000, 4_000_000)...)
	x.wants("shares", x.held(x.addrs[tinyAlice], p.own), 1_999_000)

	// 0.3 percent are 30, of which the protocol gets 5.
	had := x.held(x.addrs[tinyBob], gold)
	x.good(x.swaps(p, tinyBob, 0, ammIn, 10_000, 39_486)...)
	x.wants("output", x.held(x.addrs[tinyBob], gold)-had, 39_486)
	x.wants("reserves", x.reserves(p), [2]uint64{1_009_995, 3_960_514})
	x.wants("fees", x.of(p, "asset_1_protocol_fees"), 5)
	x.bad(x.swaps(p, tinyBob, 0, ammIn, 10_000, 39_486)...) // the price has changed

	// The first second of the price in 64 bits after the point.
	x.good(x.loans(p, tinyBob, 0, 10_000, 7)...)
	x.wants("reserves", x.reserves(p), [2]uint64{1_009_995, 3_960_539}) // the gift is not in it
	x.good(x.loans(p, tinyBob, 10_000, 10_000, 0)...)
	x.wants("reserves", x.reserves(p), [2]uint64{1_010_020, 3_960_564})

	// The fee can come in either asset of a flash swap.
	x.good(x.flashes(p, tinyBob, 1000, 0, 0, 4000)...)
	x.good(x.flashes(p, tinyBob, 1000, 1000, 1004, 1004)...)
	x.wants("lock", x.of(p, "lock"), 0)

	x.good(x.adds(p, tinyCarol, 1000, 4000, 1)...)
	x.good(x.single(p, tinyCarol, 0, 5000, 1)...)
	x.good(x.single(p, tinyCarol, 1, 5000, 1)...)
	x.good(x.removesOne(p, tinyCarol, 0, 1000, 1)...)
	x.good(x.removesOne(p, tinyCarol, 1, 1000, 1)...)
	x.good(x.removes(p, tinyCarol, x.held(x.addrs[tinyCarol], p.own), 1, 1)...)

	x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyManager]))
	x.good(x.call(p, tinyStranger, ammFees))
	x.bad(x.call(p, tinyStranger, ammFees)) // only once
	had = x.held(x.addrs[tinyManager], gold)
	x.good(x.extra(tinyStranger, p.address, gold))
	x.wants("gifts", x.held(x.addrs[tinyManager], gold)-had, 7)
	x.good(x.removes(p, tinyAlice, 1_999_000, 1, 1)...) // the last shares take all
	x.wants("reserves", x.reserves(p), [2]uint64{0, 0})
	x.wants("issued", x.of(p, "issued_pool_tokens"), 0)
	x.jump(100)
	x.good(x.firsts(p, tinyBob, 5000, 5000)...) // and the pool can begin again
	for range 3 {                               // a price for a single second
		x.jump(1)
		x.good(x.swaps(p, tinyBob, 0, ammIn, 1000, 1)...)
	}
}

func ammCreate(x *ammWorld) {
	x.small()
	for _, args := range [][]any{{ammBootstrap}, {"other", 1}, {ammSwap, ammIn, 1}} {
		x.runAt(0, "other", x.birth(args...))
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
		a := x.birth()
		a.OnCompletion = oc
		x.runAt(0, "action", a)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
	a := x.birth()
	a.OnCompletion = tx.DeleteApplicationOC // in the same call
	x.runAt(0, "action", a)
	x.earlier, x.id = append(x.earlier, x.id), 0

	// Pools in applications with less room for them.
	x.start()
	x.tokens = []basics.AssetIndex{x.named("A", 1_000_000), x.named("B", 1_000_000)}
	room := func(locals uint64, texts int) {
		x.earlier, x.id = append(x.earlier, x.id), 0
		x.locals, x.texts = locals, texts
		x.start()
		p := x.pool(x.tokens[1], x.tokens[0])
		x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
		x.send(x.boots(p))
	}
	for n := range uint64(13) {
		room(n, 2)
	}
	room(12, 1)
	room(12, -1)

	// An application with too little Algo for its own needs.
	x.earlier, x.id = append(x.earlier, x.id), 0
	x.runAt(0, "create", x.birth())
	x.bad(x.extra(tinyBob, x.id.Address(), 0))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 199_999))
	x.bad(x.extra(tinyBob, x.id.Address(), 0))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1))
	x.bad(x.extra(tinyBob, x.id.Address(), 0))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 1))
	x.good(x.extra(tinyBob, x.id.Address(), 0))
}

func ammBoots(x *ammWorld) {
	x.begin()
	gold, silver, copper := x.tokens[0], x.tokens[1], x.tokens[2]
	few, enough := x.named("FEW", 999_999), x.named("ENOUGH", 1_000_000)
	none := x.named("", 1_000_000)
	for _, pair := range [][2]basics.AssetIndex{
		{gold, silver}, {gold, gold}, {0, gold}, {0, 0}, {few, 0}, {few, gold}, {enough, few}, {1_000_000, 0}, {1_000_000, gold}, {gold, 1}, {1_000_000, 1}, {gold, basics.AssetIndex(x.id)},
	} {
		p := x.pool(pair[0], pair[1])
		x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
		x.bad(x.boots(p))
	}
	for _, pair := range [][2]basics.AssetIndex{{enough, 0}, {none, enough}, {copper, gold}} {
		p := x.pool(pair[0], pair[1])
		x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
		wrong := func(change func(a *tx.Transaction)) {
			a := x.boots(p)
			change(&a)
			x.send(a)
		}
		wrong(func(a *tx.Transaction) { a.Sender = x.addrs[tinyAlice] })
		wrong(func(a *tx.Transaction) { a.RekeyTo = basics.Address{} })
		wrong(func(a *tx.Transaction) { a.RekeyTo = x.addrs[tinyAlice] })
		wrong(func(a *tx.Transaction) { a.ApplicationArgs = nil })
		wrong(func(a *tx.Transaction) { a.ApplicationArgs = raw("Bootstrap") })
		wrong(func(a *tx.Transaction) { a.ForeignAssets = nil })
		wrong(func(a *tx.Transaction) { a.ForeignAssets = a.ForeignAssets[:1] })
		wrong(func(a *tx.Transaction) { a.ForeignAssets = []basics.AssetIndex{silver, 0} })
		wrong(func(a *tx.Transaction) { a.ForeignAssets = []basics.AssetIndex{pair[1], pair[0]} })
		for fee := uint64(1000); fee < x.boots(p).Fee.Raw; fee += 1000 {
			wrong(func(a *tx.Transaction) { a.Fee.Raw = fee })
		}
		a := x.boots(p)
		a.ApplicationArgs = append(a.ApplicationArgs, []byte("more"))
		x.good(a)
		x.knows(p)
	}

	// Money for all steps but the last ones.
	third := x.named("THIRD", 1_000_000)
	p := x.pool(third, gold)
	for _, amount := range []uint64{949_000 - 300_000, 50_000, 100_000, 100_000, 50_000, 1_000, 41_999, 1} {
		x.must("setup.fund", x.sends(tinyOwner, p.address, amount))
		if x.send(x.boots(p)).FailureMessage == "" {
			break
		}
	}
	// The application pays for nothing.
	x.earlier, x.id = append(x.earlier, x.id), 0
	x.runAt(0, "create", x.birth())
	p = x.pool(third, gold)
	x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
	x.bad(x.boots(p))
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 100_000))
	x.good(x.boots(p))
}

func ammRoles(x *ammWorld) {
	x.begin()
	p := x.opens(x.tokens[1], x.tokens[0], 1_000_000, 2_000_000)
	calls := func() {
		for from := tinyOwner; from <= tinyStranger; from++ {
			x.send(x.call(p, from, ammFee, 25, 7))
			for _, method := range []string{ammCollector, ammSetter, ammManager} {
				if string(x.addrs[from][:]) != x.state()["fee_manager"].Bytes {
					x.bad(x.role(from, method, x.addrs[from]))
				}
			}
			x.send(x.call(p, from, ammFees))
			x.send(x.extra(from, p.address, p.tokens[0]))
		}
	}
	calls()
	x.good(x.role(tinyOwner, ammSetter, x.addrs[tinyBob]))
	x.bad(x.call(p, tinyOwner, ammFee, 30, 6))
	x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyCarol]))
	x.good(x.role(tinyOwner, ammManager, x.addrs[tinyAlice]))
	x.bad(x.role(tinyOwner, ammManager, x.addrs[tinyOwner]))
	calls()
	for _, method := range []string{ammCollector, ammSetter, ammManager} {
		x.mangle(func() []tx.Transaction { return []tx.Transaction{x.role(tinyAlice, method, x.addrs[tinyAlice])} })
		x.lacks(func() []tx.Transaction { return []tx.Transaction{x.role(tinyAlice, method, x.addrs[tinyAlice])} })
	}
	x.good(x.role(tinyAlice, ammSetter, x.addrs[tinyBob]))
	x.mangle(func() []tx.Transaction { return []tx.Transaction{x.call(p, tinyBob, ammFee, 25, 7)} })
	for _, share := range []uint64{0, 1, 2, 99, 100, 101, math.MaxUint64} {
		for _, ratio := range []uint64{0, 2, 3, 4, 10, 11, math.MaxUint64} {
			x.send(x.call(p, tinyBob, ammFee, share, ratio))
		}
	}
	x.bad(x.role(tinyBob, ammFee, p.address))
	a := x.call(p, tinyBob, ammFee, 30, 6)
	a.Accounts = []basics.Address{x.addrs[tinyAlice]} // no pool
	x.bad(a)

	// The collector cannot take what it does not hold.
	x.good(x.role(tinyAlice, ammCollector, x.addrs[tinyStranger]))
	x.good(x.swaps(p, tinyBob, 0, ammIn, 100_000, 1)...)
	x.bad(x.call(p, tinyAlice, ammFees))
	x.good(x.role(tinyAlice, ammCollector, x.addrs[tinyCarol]))
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.call(p, tinyAlice, ammFees)} })
	x.send(x.call(p, tinyAlice, ammFees))
	x.good(x.swaps(p, tinyBob, 1, ammIn, 100_000, 1)...)
	x.mangle(func() []tx.Transaction { return []tx.Transaction{x.call(p, tinyAlice, ammFees)} })
	a = x.call(p, tinyAlice, ammFees)
	a.Accounts[0] = x.addrs[tinyAlice]
	x.bad(a)

	// Gifts to a pool and to the application.
	algo := x.opens(x.tokens[2], 0, 1_000_000, 2_000_000)
	for _, one := range []*ammPool{p, algo} {
		tokens := []basics.AssetIndex{one.tokens[0], one.tokens[1], one.own, x.tokens[1]}
		for _, token := range tokens {
			x.send(x.extra(tinyStranger, one.address, token)) // nothing there, or the deposit
			x.good(x.swaps(one, tinyBob, 0, ammIn, 50_000, 1)...)
			x.good(x.swaps(one, tinyBob, 1, ammIn, 50_000, 1)...)
			x.send(x.extra(tinyStranger, one.address, token))
			if token == x.tokens[1] && one == algo {
				continue // the pool does not hold it
			}
			from := tinyCarol
			if token == one.own {
				x.good(x.adds(one, tinyCarol, 1000, 1000, 1)...)
			}
			for _, gift := range []uint64{1, 77} {
				x.must("setup.gift", x.gives(one, from, token, gift))
				x.lacks(func() []tx.Transaction { return []tx.Transaction{x.extra(tinyStranger, one.address, token)} })
				x.must("setup.gift", x.gives(one, from, token, gift))
				x.mangle(func() []tx.Transaction { return []tx.Transaction{x.extra(tinyStranger, one.address, token)} })
			}
		}
	}
	// The issuer can take assets back, and then the pool has too few.
	for _, token := range p.tokens {
		takes := x.transfer(tinyOwner, x.addrs[tinyManager], token, 100)
		takes.AssetSender = p.address
		x.must("setup.take", takes)
		x.bad(x.extra(tinyStranger, p.address, token))
	}
	empty := x.opens(x.tokens[2], x.tokens[0])
	for _, token := range []basics.AssetIndex{empty.tokens[0], empty.tokens[1], empty.own} {
		x.bad(x.extra(tinyStranger, empty.address, token))
	}
	own := x.id.Address()
	x.good(x.extra(tinyStranger, own, 0))
	x.bad(x.extra(tinyStranger, own, 0))
	x.must("setup.gift", x.sends(tinyBob, own, 1))
	x.good(x.extra(tinyStranger, own, 0))
	x.bad(x.extra(tinyStranger, own, x.tokens[0])) // cannot hold it
	x.bad(x.extra(tinyStranger, own, p.own))
	x.bad(x.extra(tinyStranger, x.addrs[tinyBob], x.tokens[0]))
	x.bad(x.extra(tinyStranger, x.addrs[tinyBob], 0))
	x.bad(x.role(tinyStranger, ammExtra, p.address))
	x.bad(x.to(x.id, tinyStranger, ammExtra))
}

// wrongs sends a group with every fault that one transaction before the call can
// have.
func (x *ammWorld) wrongs(p *ammPool, at int, fresh func() []tx.Transaction) {
	x.t.Helper()
	change := func(how func(a *tx.Transaction)) {
		group := fresh()
		how(&group[at])
		x.send(group...)
	}
	change(func(a *tx.Transaction) { a.Sender = x.addrs[tinyManager] })
	change(func(a *tx.Transaction) {
		if a.Type == protocol.PaymentTx {
			a.Receiver = x.addrs[tinyManager]
		} else {
			a.AssetReceiver = x.addrs[tinyManager]
		}
	})
	for _, amount := range []uint64{0, 1} {
		change(func(a *tx.Transaction) {
			if a.Type == protocol.PaymentTx {
				a.Amount.Raw = amount
			} else {
				a.AssetAmount = amount
			}
		})
	}
	from := tinyBob
	change(func(a *tx.Transaction) { *a = x.sends(from, p.address, 1) })
	change(func(a *tx.Transaction) { *a = x.transfer(from, x.addrs[tinyManager], p.tokens[0], 1000) })
	change(func(a *tx.Transaction) { *a = x.role(tinyOwner, ammCollector, x.addrs[tinyManager]) })
	freezes := tx.Transaction{Type: protocol.AssetFreezeTx}
	freezes.Sender, freezes.Fee.Raw, freezes.FreezeAsset, freezes.FreezeAccount = x.addrs[tinyOwner], 1000, p.tokens[0], x.addrs[tinyManager]
	change(func(a *tx.Transaction) { *a = freezes })
	for _, token := range []basics.AssetIndex{x.tokens[0], x.tokens[1], x.tokens[2], p.own} {
		if x.account(p.address).Assets[token] != (basics.AssetHolding{}) || token == p.own {
			change(func(a *tx.Transaction) { *a = x.transfer(from, p.address, token, 1) })
		}
	}
	group := fresh()
	x.send(append(group[:at:at], group[at+1:]...)...)
}

func ammForms(x *ammWorld) {
	x.begin()
	for _, p := range []*ammPool{x.opens(x.tokens[1], x.tokens[0]), x.opens(x.tokens[2], 0)} {
		x.good(x.adds(p, tinyBob, 1000, 1000, 0)[:2]...) // nothing is called
		x.bad(x.adds(p, tinyBob, 1000, 1000, 0)...)
		first := func() []tx.Transaction { return x.firsts(p, tinyBob, 900_000, 1_000_000) }
		x.wrongs(p, 0, first)
		x.wrongs(p, 1, first)
		for _, amounts := range [][2]uint64{{1000, 1000}, {1, 1_000_000}, {1000, 1001}, {1001, 1000}} {
			x.bad(x.firsts(p, tinyBob, amounts[0], amounts[1])...)
		}
		a := first()
		a[2].ForeignAssets = a[2].ForeignAssets[:len(a[2].ForeignAssets)-1]
		x.bad(a...)
		a = first()
		a[2].Fee.Raw = 1000
		x.bad(a...)
		x.bad(x.call(p, tinyBob, ammFirst))
		x.bad(x.gives(p, tinyBob, p.tokens[0], 1000), x.call(p, tinyBob, ammFirst))
		x.good(x.firsts(p, tinyBob, 1001, 1001)...) // the smallest one
		x.bad(x.firsts(p, tinyBob, 1001, 1001)...)
		x.good(x.removes(p, tinyBob, 1, 0, 0)...)
		x.good(first()...)
		x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyManager]))

		calls := []func() []tx.Transaction{
			func() []tx.Transaction { return x.adds(p, tinyBob, 5000, 5000, 1) },
			func() []tx.Transaction { return x.single(p, tinyBob, 0, 5000, 1) },
			func() []tx.Transaction { return x.single(p, tinyBob, 1, 5000, 1) },
			func() []tx.Transaction { return x.swaps(p, tinyBob, 0, ammIn, 5000, 1) },
			func() []tx.Transaction { return x.swaps(p, tinyBob, 1, ammIn, 5000, 1) },
			func() []tx.Transaction { return x.swaps(p, tinyBob, 0, ammOut, 5000, 500) },
			func() []tx.Transaction { return x.swaps(p, tinyBob, 1, ammOut, 5000, 500) },
			func() []tx.Transaction { return x.removes(p, tinyBob, 2000, 1, 1) },
			func() []tx.Transaction { return x.removesOne(p, tinyBob, 0, 2000, 1) },
			func() []tx.Transaction { return x.removesOne(p, tinyBob, 1, 2000, 1) },
			func() []tx.Transaction { return x.loans(p, tinyBob, 1000, 0, 1) },
			func() []tx.Transaction { return x.loans(p, tinyBob, 0, 1000, 1) },
			func() []tx.Transaction { return x.loans(p, tinyBob, 1000, 1000, 1) },
			func() []tx.Transaction { return x.flashes(p, tinyBob, 1000, 1000, 1010, 1010) },
		}
		for _, call := range calls {
			x.good(call()...)
			x.mangle(call)
			for fee := call()[len(call())-1].Fee.Raw; fee > 1000; {
				fee -= 1000
				group := call()
				group[len(group)-1].Fee.Raw = fee
				x.send(group...)
			}
			for at := range len(call()) - 1 {
				if call()[at].Type != protocol.ApplicationCallTx {
					x.wrongs(p, at, call)
				}
			}
			group := call()
			x.bad(group[len(group)-1])
			group = call()
			group[len(group)-1].Accounts[0] = x.addrs[tinyAlice] // no pool
			x.bad(group...)
		}
	}
	x.bad(x.to(x.id, tinyBob))
	p := x.pool(x.tokens[2], x.tokens[0])
	x.must("setup.fund", x.sends(tinyOwner, p.address, 1_200_000))
	x.good(x.boots(p))
	x.knows(p)
	for _, method := range []string{"", "Swap", ammBootstrap, "unknown"} {
		x.bad(x.call(p, tinyBob, method))
	}
	x.send(x.swaps(p, tinyBob, 0, ammIn, 1000, 1)...) // no liquidity
	x.send(x.swaps(p, tinyBob, 0, ammOut, 1000, 1)...)
	x.send(x.loans(p, tinyBob, 1, 0, 1)...)
	x.send(x.flashes(p, tinyBob, 0, 0, 1000, 1000)...)
	x.send(x.flashes(p, tinyBob, 1, 0, 1000, 1000)...)
	x.send(x.removes(p, tinyBob, 0, 0, 0)...)
	x.send(x.single(p, tinyBob, 0, 1000, 1)...)
}

func ammLiquidity(x *ammWorld) {
	x.begin()
	p := x.opens(x.tokens[1], x.tokens[0], 1_000_000, 4_000_000)
	for _, fee := range [][2]uint64{{30, 6}, {100, 3}, {1, 10}} {
		x.good(x.call(p, tinyOwner, ammFee, fee[0], fee[1]))
		for _, amounts := range [][2]uint64{{0, 0}, {1, 1}, {1, 4}, {0, 1}, {1, 0}, {250, 1000}, {251, 1000}, {250, 1001}, {1000, 1000}, {5, 100_000}, {100_000, 0}, {0, 100_000}, {777_777, 3_333_333}} {
			x.send(x.adds(p, tinyBob, amounts[0], amounts[1], 0)...)
			x.jump(3)
		}
		for _, side := range []int{0, 1} {
			for _, amount := range []uint64{0, 1, 2, 3, 100, 10_000, 5_000_000} {
				x.send(x.single(p, tinyCarol, side, amount, 0)...)
			}
		}
	}
	// The smallest result that a caller takes.
	shares := func(run func(least uint64) []tx.Transaction, who int, token basics.AssetIndex) {
		had := x.held(x.addrs[who], token)
		x.good(run(0)...)
		got := x.held(x.addrs[who], token) - had
		for _, least := range []uint64{got + 1000, got - got/50} {
			x.send(run(least)...)
		}
	}
	shares(func(n uint64) []tx.Transaction { return x.adds(p, tinyBob, 10_000, 70_000, n) }, tinyBob, p.own)
	shares(func(n uint64) []tx.Transaction { return x.single(p, tinyBob, 0, 10_000, n) }, tinyBob, p.own)
	for side, token := range p.tokens {
		shares(func(n uint64) []tx.Transaction { return x.removesOne(p, tinyBob, side, 10_000, n) }, tinyBob, token)
	}
	issued, now := x.of(p, "issued_pool_tokens"), x.reserves(p)
	exact := [2]uint64{mulDiv(10_000, now[0], issued), mulDiv(10_000, now[1], issued)}
	x.bad(x.removes(p, tinyBob, 10_000, exact[0]+1, 0)...)
	x.bad(x.removes(p, tinyBob, 10_000, 0, exact[1]+1)...)
	x.at(x.of(p, "cumulative_price_update_timestamp") + 1) // the price counts from the first second
	x.good(x.removes(p, tinyBob, 10_000, exact[0], exact[1])...)

	group := x.removes(p, tinyBob, 10_000, 0, 0)
	group[0].Sender = x.addrs[tinyCarol] // who has shares too
	x.bad(group...)

	// Other assets than those of the pool.
	for _, assets := range [][]basics.AssetIndex{
		nil, {p.own}, {x.tokens[2]}, {0}, {p.tokens[1], p.tokens[0]}, {p.tokens[0], p.own}, {p.own, p.tokens[1]}, {p.tokens[0], p.tokens[1], p.own},
	} {
		group := x.removes(p, tinyBob, 10_000, 0, 0)
		group[1].ForeignAssets = assets
		x.bad(group...)
	}
	for _, mode := range []string{"", "Single", ammIn} {
		group := x.adds(p, tinyBob, 1000, 1000, 0)
		group[2].ApplicationArgs[1] = []byte(mode)
		x.bad(group...)
	}
	for _, amount := range []uint64{0, 1, 2, 3} {
		x.send(x.removes(p, tinyBob, amount, 0, 0)...)
		x.send(x.removesOne(p, tinyBob, 0, amount, 0)...)
		x.send(x.removesOne(p, tinyBob, 1, amount, 0)...)
	}
	x.at(x.of(p, "cumulative_price_update_timestamp") - 1) // a clock that went back
	x.bad(x.swaps(p, tinyBob, 0, ammIn, 1000, 1)...)
}

// quote is what a swap of an amount gives.
func (x *ammWorld) quote(p *ammPool, side int, amount uint64) uint64 {
	now := x.reserves(p)
	in, out := now[side], now[1-side]
	return out - (mulDiv(in, out, in+amount-amount*x.of(p, "total_fee_share")/10_000) + 1)
}

// price is what a swap needs to give an amount.
func (x *ammWorld) price(p *ammPool, side int, amount uint64) uint64 {
	now := x.reserves(p)
	in, out := now[side], now[1-side]
	return (mulDiv(in, out, out-amount) + 1 - in) * 10_000 / (10_000 - x.of(p, "total_fee_share"))
}

func ammSwaps(x *ammWorld) {
	x.begin()
	for _, p := range []*ammPool{x.opens(x.tokens[1], x.tokens[0], 100_000_000, 7_000_000_000), x.opens(x.tokens[2], 0, 100_000_000, 7_000_000_000)} {
		for _, fee := range [][2]uint64{{30, 6}, {100, 3}, {1, 10}} {
			x.good(x.call(p, tinyOwner, ammFee, fee[0], fee[1]))
			for side := range 2 {
				for _, amount := range []uint64{1, 99, 100, 333, 334, 9999, 10_000, 1_234_567, 60_000_000} {
					x.jump(uint64(side) * 5)
					x.send(x.swaps(p, tinyBob, side, ammIn, amount, 0)...)
				}
				out := x.quote(p, side, 777_777)
				x.bad(x.swaps(p, tinyBob, side, ammIn, 777_777, out+1)...)
				x.good(x.swaps(p, tinyBob, side, ammIn, 777_777, out)...)
				for _, amount := range []uint64{1, 7, 5000, 1_000_000} {
					need := x.price(p, side, amount)
					x.send(x.swaps(p, tinyCarol, side, ammOut, need-1, amount)...)
					x.send(x.swaps(p, tinyCarol, side, ammOut, need, amount)...)
					need = x.price(p, side, amount)
					x.send(x.swaps(p, tinyCarol, side, ammOut, need+1, amount)...) // with change
					x.send(x.swaps(p, tinyCarol, side, ammOut, 3*need, amount)...)
				}
				all := x.reserves(p)[1-side]
				for _, amount := range []uint64{0, all - 1, all, all + 1, math.MaxUint64} {
					x.bad(x.swaps(p, tinyCarol, side, ammOut, 1_000_000, amount)...)
				}
			}
		}
		for _, mode := range []string{"", "Fixed-input", ammFlexible} {
			x.bad(x.swaps(p, tinyBob, 0, mode, 1000, 1)...)
		}
		for side := range 2 {
			x.send(x.swaps(p, tinyStranger, side, ammIn, 100_000, 1)...) // cannot hold the output
		}
		for _, who := range []basics.Address{p.address, x.addrs[tinyBob]} {
			x.must("setup.freeze", x.frozen(who, p.tokens[0], true))
			for side := range 2 {
				x.bad(x.swaps(p, tinyBob, side, ammIn, 100_000, 1)...)
				x.bad(x.swaps(p, tinyBob, side, ammOut, 100_000, 10)...)
			}
			x.must("setup.thaw", x.frozen(who, p.tokens[0], false))
		}
		// Several calls in one group.
		x.good(append(x.swaps(p, tinyBob, 0, ammIn, 100_000, 1), x.swaps(p, tinyBob, 1, ammIn, 100_000, 1)...)...)
		group := x.swaps(p, tinyBob, 0, ammIn, 100_000, 1)
		x.bad(append(group, group[1])...) // an input counts once
	}
}

// calls to another application that accepts all.
func (x *ammWorld) other() basics.AppIndex {
	x.t.Helper()
	locals, texts := x.locals, x.texts
	x.locals, x.texts = 0, 0
	id := x.deploy(pair{[]byte("\x06\x81\x01"), []byte("\x06\x81\x01")}, 0, 0, 0)
	x.locals, x.texts = locals, texts
	return id
}

// ends sends a loan or a flash swap with every fault that its two calls can have.
func (x *ammWorld) ends(p, second *ammPool, other basics.AppIndex, fresh func() []tx.Transaction) {
	x.t.Helper()
	for _, at := range []int{0, len(fresh()) - 1} {
		change := func(how func(a *tx.Transaction)) {
			group := fresh()
			how(&group[at])
			x.bad(group...)
		}
		change(func(a *tx.Transaction) { a.ApplicationArgs[0] = []byte("other") })
		change(func(a *tx.Transaction) { a.ApplicationArgs[0] = nil })
		for _, distance := range []uint64{0, 1, 2, 3, 4, 15, 16, math.MaxUint64} {
			if v := word(distance); string(v) != string(fresh()[at].ApplicationArgs[1]) {
				change(func(a *tx.Transaction) { a.ApplicationArgs[1] = v })
			}
		}
		change(func(a *tx.Transaction) { a.ApplicationArgs[1] = append([]byte{0}, a.ApplicationArgs[1]...) })
		change(func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:1] })
		change(func(a *tx.Transaction) { a.ApplicationArgs = nil })
		change(func(a *tx.Transaction) { a.ApplicationID = other })
		change(func(a *tx.Transaction) { a.Accounts = nil })
		change(func(a *tx.Transaction) { a.Accounts = []basics.Address{second.address} })
		change(func(a *tx.Transaction) { a.Sender = x.addrs[tinyCarol] })
		change(func(a *tx.Transaction) { a.OnCompletion = tx.CloseOutOC })
		change(func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC })
		change(func(a *tx.Transaction) { *a = x.sends(tinyBob, p.address, 1000) })
		change(func(a *tx.Transaction) {
			*a = x.to(other, tinyBob, "other", 3)
			a.OnCompletion = tx.OptInOC
		})
		change(func(a *tx.Transaction) { *a = x.role(tinyOwner, ammCollector, x.addrs[tinyManager]) })
	}
	late := fresh()
	late[0].ApplicationArgs[1] = word(math.MaxUint64)
	x.bad(append([]tx.Transaction{x.sends(tinyBob, x.addrs[tinyBob], 0)}, late...)...)
	first := fresh()[0]
	for _, i := range []int{2, 3} { // amounts of the first call
		for _, v := range [][]byte{nil, make([]byte, 9), word(math.MaxUint64)} {
			group := fresh()
			group[0].ApplicationArgs[i] = v
			x.send(group...)
		}
		group := fresh()
		group[0].ApplicationArgs = first.ApplicationArgs[:i]
		x.bad(group...)
	}
	for fee := uint64(1000); fee < first.Fee.Raw; fee += 1000 {
		group := fresh()
		group[0].Fee.Raw = fee
		x.send(group...)
	}
}

func ammLoans(x *ammWorld) {
	x.begin()
	other := x.other()
	asa, algo := x.opens(x.tokens[1], x.tokens[0], 1_000_000, 4_000_000), x.opens(x.tokens[2], 0, 4_000_000, 1_000_000)
	x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyManager]))
	for i, p := range []*ammPool{asa, algo} {
		second := []*ammPool{algo, asa}[i]
		for _, amounts := range [][2]uint64{{1000, 0}, {0, 1000}, {1000, 1000}, {500_000, 1}, {1, 500_000}, {0, 0}, {1_000_000, 0}, {0, 1_000_000}} {
			for _, more := range []uint64{0, 1, 500, math.MaxUint64} { // the last one is a unit too few
				x.send(x.loans(p, tinyBob, amounts[0], amounts[1], more)...)
				x.jump(2)
			}
		}
		now := x.reserves(p)
		x.good(x.loans(p, tinyBob, now[0], now[1], 0)...)
		now = x.reserves(p)
		x.bad(x.loans(p, tinyBob, now[0]+1, 0, 0)...)
		x.bad(x.loans(p, tinyBob, 0, now[1]+1, 0)...)
		for _, amounts := range [][2]uint64{{5000, 0}, {0, 5000}, {5000, 5000}} {
			fresh := func() []tx.Transaction { return x.loans(p, tinyBob, amounts[0], amounts[1], 0) }
			x.ends(p, second, other, fresh)
			for at := 1; at < len(fresh())-1; at++ {
				x.wrongs(p, at, fresh)
			}
			// Repaid by the last transactions only.
			group := fresh()
			last := group[len(group)-1]
			more := append(group[:len(group)-1:len(group)-1], x.sends(tinyBob, x.addrs[tinyBob], 0), last)
			x.bad(more...)
			d := uint64(len(more) - 1)
			more[0].ApplicationArgs[1], more[len(more)-1].ApplicationArgs = word(d), raw(ammRepaid, d)
			x.bad(more...)
			more[1], more[len(more)-2] = more[len(more)-2], more[1]
			x.send(more...)
		}
		// A second call that names the first one with another distance.
		group := x.loans(p, tinyBob, 5000, 5000, 0)
		early := x.call(p, tinyBob, ammRepaid, 2)
		x.bad(group[0], group[1], early, group[3])
		// Two loans in one group.
		x.good(append(x.loans(p, tinyBob, 5000, 0, 0), x.loans(p, tinyBob, 0, 5000, 0)...)...)
		x.good(append(x.loans(p, tinyBob, 5000, 0, 0), x.loans(second, tinyBob, 5000, 0, 0)...)...)
		// Other calls while the money is away.
		group = x.loans(p, tinyBob, 900_000, 0, 0)
		group[0].ApplicationArgs[1], group[2].ApplicationArgs[1] = word(4), word(4)
		x.send(append(append([]tx.Transaction{group[0]}, x.swaps(p, tinyBob, 0, ammIn, 1000, 1)...), group[1], group[2])...)
	}
}

func ammFlashes(x *ammWorld) {
	x.begin()
	other := x.other()
	asa, algo := x.opens(x.tokens[1], x.tokens[0], 1_000_000, 4_000_000), x.opens(x.tokens[2], 0, 4_000_000, 1_000_000)
	x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyManager]))
	for i, p := range []*ammPool{asa, algo} {
		second := []*ammPool{algo, asa}[i]
		now := x.reserves(p)
		rate := [2]uint64{max(now[1]/now[0], 1), max(now[0]/now[1], 1)}
		for _, amounts := range [][4]uint64{
			{1000, 0, 1004, 0}, {1000, 0, 1003, 0}, {1000, 0, 1000, 0}, {1000, 0, 0, 1010 * rate[0]}, {1000, 0, 0, 900 * rate[0]},
			{0, 1000, 0, 1004}, {0, 1000, 0, 1003}, {0, 1000, 0, 1000}, {0, 1000, 1010 * rate[1], 0}, {0, 1000, 900 * rate[1], 0},
			{1000, 1000, 1010, 1010}, {1000, 1000, 1000, 1000}, {1000, 1000, 0, 0}, {0, 0, 1000, 1000}, {1, 0, 100_000, 100_000}, {1, 0, 1, 0},
			{now[0], 0, now[0] + 10_000, 0}, {0, now[1], 0, now[1] + 20_000}, {now[0], now[1], now[0] * 2, now[1] * 2},
		} {
			x.send(x.flashes(p, tinyBob, amounts[0], amounts[1], amounts[2], amounts[3])...)
			x.jump(3)
		}
		now = x.reserves(p)
		x.bad(x.flashes(p, tinyBob, now[0]+1, 0, now[0]*2, 0)...)
		x.bad(x.flashes(p, tinyBob, 0, now[1]+1, 0, now[1]*2)...)
		fresh := func() []tx.Transaction { return x.flashes(p, tinyBob, 5000, 5000, 6000, 6000) }
		x.ends(p, second, other, fresh)
		// With nothing between the calls. The pool must gain something.
		group := fresh()
		group[0].ApplicationArgs[1], group[3].ApplicationArgs[1] = word(1), word(1)
		x.bad(group[0], group[3])
		// The pool is locked until the second call, and only then.
		inside := func(calls ...tx.Transaction) []tx.Transaction {
			group := fresh()
			d := uint64(2 + len(calls) + 1)
			group[0].ApplicationArgs[1], group[3].ApplicationArgs[1] = word(d), word(d)
			return append(append(append([]tx.Transaction{group[0]}, calls...), group[1:3]...), group[3])
		}
		x.good(inside(x.sends(tinyBob, x.addrs[tinyBob], 0))...)
		x.good(inside(x.swaps(second, tinyBob, 0, ammIn, 1000, 1)...)...)
		x.bad(inside(x.swaps(p, tinyBob, 0, ammIn, 1000, 1)...)...)
		x.bad(inside(x.removes(p, tinyAlice, 1000, 1, 1)...)...)
		x.bad(inside(x.loans(p, tinyBob, 1000, 0, 1)...)...)
		x.send(inside(x.call(p, tinyBob, ammFees), x.sends(tinyBob, p.address, 1))...)
		group = fresh()
		early := x.call(p, tinyBob, ammSettled, 2) // names the first call with another distance
		x.bad(group[0], group[1], early, group[3])
		x.bad(group[3])
		joins := x.to(other, tinyBob, "other")
		joins.OnCompletion = tx.OptInOC
		for _, before := range []tx.Transaction{group[1], x.to(other, tinyBob, "other"), joins} {
			for _, distance := range []uint64{0, 1, 3, 9} {
				x.bad(group[0], before, x.call(p, tinyBob, ammSettled, distance), group[3])
			}
		}
		// The asset that is not swapped is named nowhere.
		first := x.call(p, tinyBob, ammFlash, 2, 0, 1000)
		first.ForeignAssets = p.tokens[1:]
		if p.tokens[1] == 0 {
			first.ForeignAssets = nil
		}
		last := x.call(p, tinyBob, ammSettled, 2)
		last.ForeignAssets = first.ForeignAssets
		x.bad(first, x.gives(p, tinyBob, p.tokens[1], 1100), last)
		// Somebody else can bring the money, and the owner of the asset can take it.
		group = fresh()
		group[1].Sender, group[2].Sender = x.addrs[tinyCarol], x.addrs[tinyCarol]
		x.good(group...)
		for i, token := range p.tokens {
			if token == 0 {
				continue
			}
			takes := x.transfer(tinyOwner, x.addrs[tinyManager], token, 10_000)
			takes.AssetSender = p.address
			group = fresh()
			group[1+i] = takes
			x.bad(group...)
		}
		x.good(append(fresh(), fresh()...)...)
	}
}

// ammSizes has pools with very many units of an asset, and very few.
func ammSizes(x *ammWorld) {
	const huge = 3_000_000_000_000_000_000
	for _, amounts := range [][2]uint64{{huge, huge}, {huge, 1}, {1, huge}, {huge, 1_000_000}, {1001, 1001}, {1, 1_002_001}} {
		x.begin()
		p := x.opens(x.tokens[1], x.tokens[0], amounts[0], amounts[1])
		x.jump(1_000_000_000)
		for side := range 2 {
			in, out := amounts[side], amounts[1-side]
			for _, amount := range []uint64{1, 1000, huge / 10_000, huge / 6, huge / 4} {
				x.send(x.swaps(p, tinyBob, side, ammIn, amount, 0)...)
				x.send(x.single(p, tinyBob, side, amount, 0)...)
				x.send(x.adds(p, tinyBob, amount, 1, 0)...)
			}
			for _, amount := range []uint64{1, out - 1, out / 2, out - out/1000} {
				x.send(x.swaps(p, tinyBob, side, ammOut, min(in, huge/4), amount)...)
			}
			x.send(x.loans(p, tinyCarol, []uint64{huge / 6, 0}[side], []uint64{0, huge / 6}[side], 0)...)
			x.send(x.flashes(p, tinyCarol, 1, 0, huge/6, huge/6)...)
			own := x.held(x.addrs[tinyBob], p.own)
			for _, amount := range []uint64{1, own / 2, own} {
				x.send(x.removesOne(p, tinyBob, side, amount, 0)...)
			}
		}
		own := x.held(x.addrs[tinyBob], p.own)
		x.send(x.removes(p, tinyBob, own, 0, 0)...)
		own = x.held(x.addrs[tinyAlice], p.own)
		x.send(x.removesOne(p, tinyAlice, 0, own, 0)...)
		x.send(x.removes(p, tinyAlice, own, 0, 0)...)
		x.earlier, x.id = append(x.earlier, x.id), 0
	}
}

func ammRandom(x *ammWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 311))
	x.begin()
	size := func() uint64 { return 2000 + rng.Uint64N(1<<(12+rng.IntN(20))) }
	pools := []*ammPool{x.opens(x.tokens[1], x.tokens[0], size(), size()), x.opens(x.tokens[2], 0, size(), size())}
	passed := map[string]int{}
	send := func(name string, group []tx.Transaction) {
		if r := x.send(group...); r.FailureMessage == "" {
			passed[name]++
		}
	}
	x.good(x.role(tinyOwner, ammCollector, x.addrs[tinyManager]))
	for range 250 {
		p, who, side := pools[rng.IntN(2)], tinyAlice+rng.IntN(3), rng.IntN(2)
		now := x.reserves(p)
		some := func(of uint64) uint64 { return rng.Uint64N(of/uint64(1+rng.IntN(40)) + 3) }
		own := x.held(x.addrs[who], p.own)
		switch rng.IntN(14) {
		case 0, 1:
			send(ammIn, x.swaps(p, who, side, ammIn, some(2*now[side]), some(now[1-side]/10)))
		case 2, 3:
			want := some(now[1-side])
			need := some(now[side])
			if want < now[1-side] && rng.IntN(4) > 0 {
				need = x.price(p, side, want) + rng.Uint64N(3)
			}
			send(ammOut, x.swaps(p, who, side, ammOut, need, want))
		case 4:
			send(ammFlexible, x.adds(p, who, some(now[0]), some(now[1]), some(1000)))
		case 5:
			send(ammSingle, x.single(p, who, side, some(now[side]), some(1000)))
		case 6:
			send(ammRemove, x.removes(p, who, some(own), some(100), some(100)))
		case 7:
			send("one", x.removesOne(p, who, side, some(own), some(100)))
		case 8:
			send(ammLoan, x.loans(p, who, some(now[0])*uint64(rng.IntN(2)), some(now[1])*uint64(rng.IntN(2)), rng.Uint64N(3)))
		case 9:
			one, two := some(now[0]), some(now[1])
			send(ammFlash, x.flashes(p, who, one, two, one+some(one/20), two+some(two/20)))
		case 10:
			send(ammFees, []tx.Transaction{x.call(p, tinyStranger, ammFees)})
		case 11:
			token := []basics.AssetIndex{p.tokens[0], p.tokens[1], p.own}[rng.IntN(3)]
			send(ammExtra, []tx.Transaction{x.gives(p, tinyAlice, token, rng.Uint64N(5)), x.extra(tinyStranger, p.address, token)})
		case 12:
			send(ammFee, []tx.Transaction{x.call(p, tinyOwner, ammFee, 1+rng.Uint64N(102), 3+rng.Uint64N(9))})
		case 13:
			x.jump(rng.Uint64N(tinyWeek))
		}
	}
	for _, name := range []string{ammIn, ammOut, ammFlexible, ammSingle, ammRemove, "one", ammLoan, ammFlash, ammFees, ammExtra, ammFee} {
		if passed[name] == 0 {
			x.t.Error("never passed:", name)
		}
	}
}
