//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

// The two releases of the subscriptions.
var subsDigests = map[int]string{
	1: "2e21c55d5e81745c367b5f350cbc90d760520f64c8d160612780f04cfc5de3e9",
	2: "3977c46393e86ec27ec7fea97cd96b77557034302507ed320e12c42d6f8d7bd4",
}

const (
	subsActivate     = "activateService()void"
	subsTitle        = "updateServiceTitle(uint64,string)void"
	subsPause        = "pauseService(uint64)void"
	subsUnpause      = "unpauseService(uint64)void"
	subsShutdown     = "shutdownService(uint64)void"
	subsBlock        = "block(pay,address)void"
	subsUnblock      = "unblock(address)void"
	subsGated        = "gatedSubscribe(pay,appl,address,uint64,uint64,uint64)uint64"
	subsSubscribe    = "subscribe(pay,address,uint64,uint64,uint64)uint64"
	subsGatedAsa     = "gatedSubscribeAsa(pay,axfer,appl,address,uint64,uint64,uint64)uint64"
	subsSubscribeAsa = "subscribeAsa(pay,axfer,address,uint64,uint64,uint64)uint64"
	subsDeposit      = "deposit(pay,uint64)void"
	subsDepositAsa   = "depositAsa(axfer,uint64)void"
	subsWithdraw     = "withdraw(uint64,uint64)void"
	subsUnsubscribe  = "unsubscribe(uint64)void"
	subsGatedTrigger = "gatedTriggerPayment(appl,(address,uint64))void"
	subsTrigger      = "triggerPayment((address,uint64))void"
	subsStreak       = "streakCheck((address,uint64))void"
	subsPasses       = "setPasses(uint64,address[])void"
	subsTriggerList  = "triggerList((address,uint64[])[])bool[]"
	subsIsBlocked    = "isBlocked(address,address)bool"
	subsIsShutdown   = "isShutdown(address,uint64)bool"
	subsServiceCost  = "newServiceCost(uint64)uint64"
	subsCost         = "newSubscriptionCost(address,uint64,uint64)uint64"
	subsBlockCost    = "blockCost()uint64"
	subsGetOne       = "getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	subsMustGet      = "mustGetSubscription((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	subsIsFirst      = "isFirstSubscription(address)bool"
	subsServiceList  = "getServiceList(address)uint64"
	subsGetList      = "getSubscriptionList(address)uint64"

	rewardsJoin = "optIn(pay,uint64)void"
	rewardsAlgo = "createInstantDisbursement(pay,uint64,uint64,(address,uint64)[])uint64"
	rewardsAsa  = "createInstantAsaDisbursement(pay,axfer,uint64,uint64,(address,uint64)[])uint64"
	earlyList   = "arc58_getEscrows(string[])(uint64,bool)[]"
)

const (
	subsDraft  = 10
	subsActive = 20
	subsPaused = 30
	subsDown   = 40
	subsGate   = 77
)

// joiningStand joins an asset when a method asks for it: the argument with the
// asset has it at an offset, and from is who joins.
func joiningStand(signature string, arg, at int, from string) string {
	return fmt.Sprintf(`txn NumAppArgs
bz stand
txna ApplicationArgs 0
method "%s"
!=
bnz stand
itxn_begin
int axfer
itxn_field TypeEnum
int 0
itxn_field Fee
txna ApplicationArgs %d
int %d
extract_uint64
itxn_field XferAsset
%s
dup
itxn_field Sender
itxn_field AssetReceiver
itxn_submit
stand:
`, signature, arg, at, from) + socStand
}

// akitaSubs is a contract for subscriptions in the world of the marketplace. Bob
// offers services. Alice has subscriptions and no wallet. Carol has a wallet that
// belongs to Bob and was referred by him. The contract has joined two assets, the
// coin and the prize. The escrow and the rewards contract have only joined the
// coin.
type akitaSubs struct {
	*akitaMarket
	rel   int               // 1 or 2
	bare  basics.AssetIndex // that nobody has joined
	began uint64
}

func newSubs(w *world, release int) *akitaSubs {
	x := &akitaSubs{akitaMarket: newMarket(w), rel: release}
	x.pages, x.quiet = 3, release == 1
	x.schemaOf = basics.StateSchema{NumUint: 8, NumByteSlice: 56}
	if release == 1 {
		x.schemaOf = basics.StateSchema{NumUint: 2, NumByteSlice: 1}
	}
	x.w0(func() {
		x.rewards = x.standWith("rewards", x.addrs[socOwner], joiningStand(rewardsJoin, 1, 0, "global CurrentApplicationAddress"))
		x.plugin = x.standWith("manager", x.addrs[socOwner], joiningStand(pluginOptIn, 3, 2, `byte "escrow"`+"\napp_global_get"))
	})
	x.bare = x.asset(x.addrs[socOwner], "BARE", 1<<60)
	x.owns(socCarol, x.addrs[socOwner], x.coin, 1_000_000_000)
	x.owns(socCarol, x.addrs[socOwner], x.prize, 1_000_000_000)
	x.owns(socBob, x.addrs[socOwner], x.coin, 1_000_000)
	x.owns(socBob, x.addrs[socOwner], x.prize, 1_000_000)
	x.owns(socStranger, x.addrs[socOwner], x.coin, 1_000_000)
	x.owns(socStranger, x.addrs[socOwner], x.prize, 1_000_000)
	for _, id := range []basics.AppIndex{x.rewards, x.escrow} {
		x.sign(id)
		join := x.transfer(socOwner, id.Address(), x.coin, 0)
		join.Sender = id.Address()
		x.must("setup.join", join)
	}
	x.release(x.rewards, x.rewards.Address())
	x.set(x.plugin, "escrow", addressOf(x.escrow))
	x.release(x.escrow, x.plugin.Address())
	x.set(x.dao, "pal", x.pal())
	x.set(x.dao, "aal", x.aal())
	x.set(x.dao, "subscription_fees", words(100_000, 3_000, 1_000))
	x.set(x.dao, "wallet_fees", words(1, 20_000, 3))
	x.set(x.account, "referrer", x.addrs[socBob][:])
	x.answers(x.rewards, rewardsAlgo, []byte(ok4+string(word(5))))
	x.answers(x.rewards, rewardsAsa, []byte(ok4+string(word(6))))
	x.answers(x.wallet, earlyList, x.earlyEscrows(1, uint64(x.escrow)))
	return x
}

func (x *akitaSubs) pal() []byte { return words(1, uint64(x.plugin), uint64(x.plugin), 4) }

func (x *akitaSubs) earlyEscrows(rows int, id uint64) []byte {
	list := []byte{byte(rows >> 8), byte(rows)}
	for range rows {
		list = slices.Concat(list, word(id), []byte{0x80})
	}
	return slices.Concat([]byte(ok4), list)
}

// signature completes one that the two releases write in another way.
func (x *akitaSubs) signature(name string) string {
	payout := ""
	if x.rel == 2 {
		payout = "address,"
	}
	service := "(uint8,uint64,uint64,uint64,uint64,uint64," + payout + "string,string,byte[36],uint8,byte[3])"
	switch name {
	case "create":
		if x.rel == 1 {
			return "create(string,uint64,uint64)void"
		}
		return "create(string,uint64,(string,uint64))void"
	case "new":
		return "newService(pay,uint64,uint64,uint64,uint64,uint64," + payout + "string,byte[36],uint8,byte[3])uint64"
	case "describe":
		if x.rel == 1 {
			return "setServiceDescription(uint64,byte[])void"
		}
		return "setServiceDescription(uint64,uint64,byte[])void"
	case "service":
		return "getService(address,uint64)" + service
	case "services":
		return "getServicesByAddress(address,uint64,uint64)" + service + "[]"
	case "details":
		return "getSubscriptionWithDetails((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint8," + payout + "string,string,byte[36],uint8,byte[3],uint64,uint64,uint64,address[])"
	case "escrow":
		if x.rel == 1 {
			return raffleEscrow
		}
		return escrowMove
	}
	panic(name)
}

// subsTerms are the numbers of a service.
type subsTerms struct{ interval, asset, amount, passes, gate uint64 }

func (o subsTerms) words() []byte { return words(o.interval, o.asset, o.amount, o.passes, o.gate) }

var subsLook = slices.Concat(slices.Repeat([]byte("b"), 36), []byte{7}, []byte("rgb"))

func (x *akitaSubs) service(status byte, o subsTerms, payout []byte, title, description string) []byte {
	fixed := slices.Concat([]byte{status}, o.words())
	if x.rel == 2 {
		fixed = append(fixed, payout...)
	}
	at := len(fixed) + 4 + 40
	next := at + 2 + len(title)
	return slices.Concat(fixed, []byte{byte(at >> 8), byte(at), byte(next >> 8), byte(next)}, subsLook, dynamic([]byte(title)), dynamic([]byte(description)))
}

func subsServiceBox(who basics.Address, id uint64) string {
	return "o" + string(who[:]) + string(word(id))
}
func subsKey(who basics.Address, id uint64) string { return string(who[:]) + string(word(id)) }
func subsBlocked(merchant, user basics.Address) string {
	return "b" + string(merchant[:16]) + string(user[:16])
}

// subsStored is a stored subscription.
type subsStored struct {
	to                                            basics.Address
	service, start, amount, interval, asset, gate uint64
	last, streak, escrowed                        uint64
}

func (r subsStored) bytes() []byte {
	return slices.Concat(r.to[:], words(r.service, r.start, r.amount, r.interval, r.asset, r.gate, r.last, r.streak, r.escrowed))
}

const subsEvery = 1_000 // seconds between payments

// The services of Bob.
const (
	serviceAlgo = iota + 1
	serviceGated
	serviceCoin
	serviceGatedCoin
	servicePrize
	servicePaused
	serviceDown
	serviceDraft
)

func (x *akitaSubs) services() map[uint64][]byte {
	coin, zero := uint64(x.coin), make([]byte, 32)
	return map[uint64][]byte{
		serviceAlgo:      x.service(subsActive, subsTerms{subsEvery, 0, 50_000, 2, 0}, zero, "algo", "for algos"),
		serviceGated:     x.service(subsActive, subsTerms{subsEvery, 0, 60_000, 0, subsGate}, x.addrs[socStranger][:], "gated", ""),
		serviceCoin:      x.service(subsActive, subsTerms{subsEvery, coin, 7_000, 0, 0}, x.addrs[socStranger][:], "", "for coins"),
		serviceGatedCoin: x.service(subsActive, subsTerms{subsEvery, coin, 8_000, 5, subsGate}, zero, "both", "gated, for coins"),
		servicePrize:     x.service(subsActive, subsTerms{subsEvery, uint64(x.prize), 9_000, 0, 0}, zero, "prize", ""),
		servicePaused:    x.service(subsPaused, subsTerms{subsEvery, 0, 1_000, 1, 0}, zero, "paused", ""),
		serviceDown:      x.service(subsDown, subsTerms{subsEvery, 0, 1_000, 3, 0}, zero, "closed", ""),
		serviceDraft:     x.service(subsDraft, subsTerms{subsEvery, 0, 1_000, 1, 0}, zero, "draft", "not yet"),
	}
}

// The subscriptions of Alice. A payment for all but one of them is due.
const (
	rowAlgo = iota + 1
	rowDonation
	rowCoin
	rowDown
	rowGated
	rowGatedCoin
	rowCoinDonation
	rowEarly
	rowPoor
	rowPaused
)

func (x *akitaSubs) rows() map[uint64]subsStored {
	bob, coin := x.addrs[socBob], uint64(x.coin)
	start := x.began - 10*subsEvery - 50
	last := x.began - subsEvery + 100 // in the interval before this one
	return map[uint64]subsStored{
		rowAlgo:         {bob, serviceAlgo, start, 50_000, subsEvery, 0, 0, last, 4, 200_000},
		rowDonation:     {bob, 0, start, 5_000, subsEvery, 0, 0, last - 5*subsEvery, 6, 20_000},
		rowCoin:         {bob, serviceCoin, start, 7_000, subsEvery, coin, 0, last, 2, 30_000},
		rowDown:         {bob, serviceDown, start, 1_000, subsEvery, 0, 0, last, 2, 30_000},
		rowGated:        {bob, serviceGated, start, 60_000, subsEvery, 0, subsGate, last, 1, 90_000},
		rowGatedCoin:    {bob, serviceGatedCoin, start, 8_000, subsEvery, coin, subsGate, last, 1, 8_000},
		rowCoinDonation: {bob, 0, start, 3_000, subsEvery, coin, 0, last, 9, 0},
		rowEarly:        {bob, serviceAlgo, start, 50_000, 1 << 40, 0, 0, x.began, 3, 90_000},
		rowPoor:         {bob, serviceAlgo, start, 50_000, subsEvery, 0, 0, last, 3, 49_999},
		rowPaused:       {bob, servicePaused, start, 1_000, subsEvery, 0, 0, last, 3, 9_999},
	}
}

func (x *akitaSubs) config(id uint64) any {
	if x.rel == 1 {
		return id
	}
	return escrowConfig("rev", id)
}

func (x *akitaSubs) ready(dao any) { x.placed(dao, x.config(uint64(x.escrow)), nil) }

// placed starts the contract with the services and subscriptions, and with other
// boxes in place of them.
func (x *akitaSubs) placed(dao, config any, change map[string][]byte) {
	x.t.Helper()
	state := map[string]any{"version": []byte("1"), "akita_escrow": config}
	if dao != nil {
		state["akita_dao"] = dao
	}
	x.began = x.now()
	alice, bob := x.addrs[socAlice], x.addrs[socBob]
	boxes := map[string][]byte{}
	for id, value := range x.services() {
		boxes[subsServiceBox(bob, id)] = value
	}
	for id, row := range x.rows() {
		boxes["s"+subsKey(alice, id)] = row.bytes()
	}
	boxes["m"+string(bob[:])] = word(serviceDraft + 1)
	boxes["l"+string(alice[:])] = word(rowPaused + 1)
	boxes["p"+subsKey(alice, rowAlgo)] = slices.Concat([]byte{0, 1}, bob[:])
	boxes[subsBlocked(bob, x.addrs[socStranger])] = []byte{}
	maps.Copy(boxes, change)
	x.before = func() {
		open := x.app(socOwner, "")
		open.ApplicationArgs, open.Accounts, open.Fee.Raw = [][]byte{{1}}, []basics.Address{x.addrs[socSigner]}, 2000
		x.must("setup.rekey", open)
		x.rekeyed[x.id.Address()] = socSigner
		for _, id := range []basics.AssetIndex{x.prize, x.coin} {
			join := x.transfer(socOwner, x.id.Address(), id, 0)
			join.Sender = x.id.Address()
			x.must("setup.join", join)
			x.must("setup.give", x.transfer(socOwner, x.id.Address(), id, 1_000_000))
		}
		x.release(x.id, x.id.Address())
	}
	x.place(state, boxes)
	x.before = nil
}

// group puts two empty calls in front that name what the last ones use.
func (x *akitaSubs) group(calls ...tx.Transaction) []tx.Transaction {
	apps, holders := x.app(socStranger, method(socOpUp)), x.app(socStranger, method(socOpUp))
	apps.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.plugin, x.registry, x.account, x.gate, x.rewards, x.escrow}
	holders.ForeignApps = []basics.AppIndex{x.rewards, x.escrow}
	holders.ForeignAssets = []basics.AssetIndex{x.coin, x.prize, x.bare}
	holders.Accounts = []basics.Address{x.addrs[socBob], x.addrs[socStranger]}
	return append([]tx.Transaction{apps, holders}, calls...)
}

// call names the boxes of the sender, and those of Bob and Alice that a method
// can ask for.
func (x *akitaSubs) call(from int, boxes []string, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignAssets = []basics.AssetIndex{x.coin, x.prize}
	for _, name := range boxes {
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(name)})
	}
	a.Fee.Raw = 12_000
	return a
}

func (x *akitaSubs) shared(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.account}
	return a
}

// newService is the call for one service with a title.
func (x *akitaSubs) newService(from int, id uint64, o subsTerms, title string) tx.Transaction {
	args := [][]byte{word(o.interval), word(o.asset), word(o.amount), word(o.passes), word(o.gate)}
	if x.rel == 2 {
		args = append(args, x.addrs[socStranger][:])
	}
	args = append(args, dynamic([]byte(title)), subsLook[:36], subsLook[36:37], subsLook[37:])
	who := x.addrs[from]
	return x.call(from, []string{"m" + string(who[:]), subsServiceBox(who, id)}, x.signature("new"), args...)
}

func (x *akitaSubs) describes(from int, id, offset uint64, data string) tx.Transaction {
	args := [][]byte{word(offset), dynamic([]byte(data))}
	if x.rel == 2 {
		args = append([][]byte{word(id)}, args...)
	}
	who := x.addrs[from]
	a := x.call(from, []string{"m" + string(who[:]), subsServiceBox(who, id)}, x.signature("describe"), args...)
	a.Boxes = append(a.Boxes, make([]tx.BoxRef, 4)...)
	return a
}

func (x *akitaSubs) activates(from int, id uint64) tx.Transaction {
	who := x.addrs[from]
	return x.call(from, []string{"m" + string(who[:]), subsServiceBox(who, id)}, subsActivate)
}

// serves creates a service of Alice, who has none, or of Carol.
func (x *akitaSubs) serves(from int, paid uint64, o subsTerms, title string, more ...tx.Transaction) []tx.Transaction {
	calls := []tx.Transaction{x.pay(from, paid), x.newService(from, 1, o, title)}
	return x.group(append(append(calls, more...), x.activates(from, 1))...)
}

// What a payment to a referrer takes, and what a new service and the escrow of the
// first release need.
func (x *akitaSubs) referral(from int, asset basics.AssetIndex) uint64 {
	if from != socCarol {
		return 0
	}
	cost := uint64(60_600)
	if x.rel == 2 {
		cost = 67_000
	}
	if asset != 0 && asset != x.coin {
		cost += 100_000
	}
	return cost
}

func (x *akitaSubs) serviceCost(from int, asset basics.AssetIndex) uint64 {
	cost := 100_000 + 49_700 + 18_900 + x.referral(from, asset)
	if x.rel == 2 {
		cost += 12_800
	} else if asset != 0 && asset != x.coin {
		cost += 100_000
	}
	if from == socBob {
		cost -= 18_900
	}
	return cost
}

func (x *akitaSubs) cost(from int, asset basics.AssetIndex, passes bool) uint64 {
	cost := 60_500 + x.referral(from, asset)
	if from != socAlice {
		cost += 18_900
	}
	if passes {
		cost += 418_900
	}
	return cost
}

// wants are the last arguments of the methods to subscribe.
func (x *akitaSubs) wants(to basics.Address, amount, interval, service uint64) [][]byte {
	return [][]byte{to[:], word(amount), word(interval), word(service)}
}

// subBoxes are those of a new subscription to a service of Bob.
func (x *akitaSubs) subBoxes(from int, service uint64) []string {
	who, id := x.addrs[from], uint64(1)
	if from == socAlice {
		id = rowPaused + 1
	}
	return []string{"l" + string(who[:]), "s" + subsKey(who, id), subsServiceBox(x.addrs[socBob], service), subsBlocked(x.addrs[socBob], who)}
}

func (x *akitaSubs) subscribes(from int, paid, service uint64) []tx.Transaction {
	return x.group(x.pay(from, paid), x.call(from, x.subBoxes(from, service), subsSubscribe, x.wants(x.addrs[socBob], 5_000, 90, service)...))
}

func (x *akitaSubs) subscribesAsa(from int, paid uint64, asset basics.AssetIndex, amount, service uint64) []tx.Transaction {
	return x.group(x.pay(from, paid), x.transfer(from, x.id.Address(), asset, amount),
		x.call(from, x.subBoxes(from, service), subsSubscribeAsa, x.wants(x.addrs[socBob], 5_000, 90, service)...))
}

func (x *akitaSubs) gated(from int, paid, service uint64, gate tx.Transaction) []tx.Transaction {
	return x.group(x.pay(from, paid), gate, x.call(from, x.subBoxes(from, service), subsGated, x.wants(x.addrs[socBob], 5_000, 90, service)...))
}

func (x *akitaSubs) gatedAsa(from int, paid uint64, asset basics.AssetIndex, amount, service uint64, gate tx.Transaction) []tx.Transaction {
	return x.group(x.pay(from, paid), x.transfer(from, x.id.Address(), asset, amount), gate,
		x.call(from, x.subBoxes(from, service), subsGatedAsa, x.wants(x.addrs[socBob], 5_000, 90, service)...))
}

// passes is what Carol shows at the gate: the account behind her wallet.
func (x *akitaSubs) passesGate(from int) tx.Transaction {
	if from == socCarol {
		return x.checked(x.addrs[socBob], subsGate)
	}
	return x.checked(x.addrs[from], subsGate)
}

// rowBoxes are those of a subscription of Alice.
func (x *akitaSubs) rowBoxes(id uint64) []string {
	alice, bob := x.addrs[socAlice], x.addrs[socBob]
	list := []string{"s" + subsKey(alice, id), subsBlocked(bob, alice), "p" + subsKey(alice, id)}
	if service := x.rows()[id].service; service != 0 {
		list = append(list, subsServiceBox(bob, service))
		if service != id {
			list = append(list, "p"+subsKey(alice, service))
		}
	}
	return list
}

// own is a call of Alice for one of her subscriptions.
func (x *akitaSubs) own(id uint64, signature string, args ...[]byte) tx.Transaction {
	return x.call(socAlice, x.rowBoxes(id), signature, append([][]byte{word(id)}, args...)...)
}

// about is a call of anybody about a subscription of Alice.
func (x *akitaSubs) about(from int, id uint64, signature string) tx.Transaction {
	return x.call(from, x.rowBoxes(id), signature, []byte(subsKey(x.addrs[socAlice], id)))
}

// serviceCall is a call of Bob for one of his services.
func (x *akitaSubs) serviceCall(id uint64, signature string, args ...[]byte) tx.Transaction {
	return x.call(socBob, []string{subsServiceBox(x.addrs[socBob], id), "m" + string(x.addrs[socBob][:])}, signature, append([][]byte{word(id)}, args...)...)
}

func subsRequests(list ...[]byte) []byte {
	heads, tails := []byte{byte(len(list) >> 8), byte(len(list))}, []byte{}
	for _, item := range list {
		at := 2*len(list) + len(tails)
		heads = append(heads, byte(at>>8), byte(at))
		tails = append(tails, item...)
	}
	return append(heads, tails...)
}

func subsRequest(who basics.Address, ids ...uint64) []byte {
	return slices.Concat(who[:], []byte{0, 34, byte(len(ids) >> 8), byte(len(ids))}, words(ids...))
}

func (x *akitaSubs) triggerList(list []byte) []tx.Transaction {
	alice, bob := x.addrs[socAlice], x.addrs[socBob]
	a := x.call(socStranger, nil, subsTriggerList, list)
	var rest []tx.Transaction
	var names []string
	for id := range uint64(rowPaused + 1) {
		names = append(names, "s"+subsKey(alice, id+1))
	}
	for id := range uint64(serviceDraft) {
		names = append(names, subsServiceBox(bob, id+1))
	}
	names = append(names, subsBlocked(bob, alice))
	for part := range slices.Chunk(names, 8) {
		up := x.app(socStranger, method(socOpUp))
		for _, name := range part {
			up.Boxes = append(up.Boxes, tx.BoxRef{Name: []byte(name)})
		}
		rest = append(rest, up)
	}
	return x.group(append(rest, a)...)
}

// listed asks for a window of the services of Bob.
func (x *akitaSubs) listed(start, window uint64) []tx.Transaction {
	bob := x.addrs[socBob]
	var rooms []tx.Transaction
	for id := range uint64(serviceDraft + 2) {
		if id%8 == 0 {
			rooms = append(rooms, x.app(socStranger, method(socOpUp)))
		}
		up := &rooms[len(rooms)-1]
		up.Boxes = append(up.Boxes, tx.BoxRef{Name: []byte(subsServiceBox(bob, id))})
	}
	return x.group(append(rooms, x.call(socStranger, nil, x.signature("services"), bob[:], word(start), word(window)))...)
}

func (x *akitaSubs) views() [][]tx.Transaction {
	bob, alice := x.addrs[socBob], x.addrs[socAlice]
	list := [][]tx.Transaction{
		x.triggerList(subsRequests(subsRequest(alice, 1, 2, 3, 8), subsRequest(bob, 1), subsRequest(alice), subsRequest(alice, 9, 10, 11, 1, 1, 1))),
		x.group(x.call(socStranger, []string{subsBlocked(bob, x.addrs[socStranger])}, subsIsBlocked, bob[:], x.addrs[socStranger][:])),
		x.group(x.call(socStranger, []string{subsServiceBox(bob, serviceDown)}, subsIsShutdown, bob[:], word(serviceDown))),
		x.group(x.call(socCarol, []string{"m" + string(x.addrs[socCarol][:])}, subsServiceCost, word(uint64(x.prize)))),
		x.group(x.call(socCarol, x.subBoxes(socCarol, serviceAlgo), subsCost, bob[:], word(0), word(serviceAlgo))),
		x.group(x.call(socStranger, nil, subsBlockCost)),
		x.group(x.call(socStranger, []string{subsServiceBox(bob, 1)}, x.signature("service"), bob[:], word(1))),
		x.listed(2, 4),
		x.group(x.call(socStranger, []string{"l" + string(alice[:])}, subsIsFirst, alice[:])),
		x.group(x.call(socStranger, []string{"m" + string(bob[:])}, subsServiceList, bob[:])),
		x.group(x.call(socStranger, []string{"l" + string(alice[:])}, subsGetList, alice[:])),
	}
	for _, name := range []string{subsGetOne, subsMustGet, x.signature("details")} {
		list = append(list, x.group(x.about(socStranger, rowAlgo, name)))
	}
	return list
}

func (x *akitaSubs) escrowAnd(paid uint64, asset basics.AssetIndex) []tx.Transaction {
	return x.group(x.pay(socAlice, paid), x.call(socAlice, nil, escrowJoin, word(uint64(asset))))
}

func (x *akitaSubs) movesEscrow(id uint64) tx.Transaction {
	if x.rel == 1 {
		return x.byWallet(x.shared(socOwner, x.signature("escrow"), word(id)))
	}
	return x.byWallet(x.shared(socOwner, x.signature("escrow"), escrowConfig("other", id)))
}

func (x *akitaSubs) everything() [][]tx.Transaction {
	coin := uint64(x.coin)
	carol, stranger := x.addrs[socCarol], x.addrs[socStranger]
	bobs := func(who basics.Address) []string { return []string{subsBlocked(x.addrs[socBob], who)} }
	list := [][]tx.Transaction{
		x.serves(socAlice, x.serviceCost(socAlice, 0), subsTerms{60, 0, 4, 5, 9}, "a title", x.describes(socAlice, 1, 0, "and what it is")),
		x.serves(socCarol, x.serviceCost(socCarol, x.coin), subsTerms{60, coin, 4, 0, 0}, ""),
		x.group(x.serviceCall(serviceAlgo, subsPause)), x.group(x.serviceCall(servicePaused, subsUnpause)),
		x.group(x.serviceCall(serviceAlgo, subsShutdown)), x.group(x.activates(socBob, serviceDraft)),
		x.group(x.pay(socBob, 15_700), x.call(socBob, bobs(carol), subsBlock, carol[:])),
		x.group(x.call(socBob, bobs(stranger), subsUnblock, stranger[:])),
		x.subscribes(socAlice, x.cost(socAlice, 0, true)+50_000, serviceAlgo),
		x.subscribes(socCarol, x.cost(socCarol, 0, false)+5_000, 0),
		x.gated(socCarol, x.cost(socCarol, 0, false)+60_000, serviceGated, x.passesGate(socCarol)),
		x.subscribesAsa(socCarol, x.cost(socCarol, x.coin, false), x.coin, 7_000, serviceCoin),
		x.gatedAsa(socAlice, x.cost(socAlice, x.coin, true), x.coin, 8_000, serviceGatedCoin, x.passesGate(socAlice)),
		x.group(x.pay(socAlice, 77), x.own(rowAlgo, subsDeposit)),
		x.group(x.sends(x.coin, 88), x.own(rowCoin, subsDepositAsa)),
		x.group(x.own(rowAlgo, subsWithdraw, word(100))), x.group(x.own(rowCoin, subsWithdraw, word(100))),
		x.group(x.own(rowAlgo, subsUnsubscribe)), x.group(x.own(rowCoin, subsUnsubscribe)),
		x.group(x.checked(stranger, subsGate), x.about(socStranger, rowGated, subsGatedTrigger)),
		x.group(x.about(socStranger, rowAlgo, subsTrigger)), x.group(x.about(socStranger, rowCoin, subsTrigger)),
		x.group(x.about(socStranger, rowAlgo, subsStreak)),
		x.group(x.sharesWith(rowAlgo, carol)),
		x.escrowAnd(400_000+100_000, x.prize),
		x.group(x.call(socAlice, nil, escrowCost, word(uint64(x.prize)))),
		{x.movesEscrow(5)},
	}
	if x.rel == 2 {
		list = append(list, x.group(x.serviceCall(serviceAlgo, subsTitle, dynamic([]byte("a new title")))), x.group(x.describes(socBob, serviceAlgo, 3, "changed")))
	}
	return append(list, x.views()...)
}

func (x *akitaSubs) sharesWith(id uint64, with ...basics.Address) tx.Transaction {
	list := []byte{0, byte(len(with))}
	a := x.own(id, subsPasses)
	a.ForeignAssets = nil // room for boxes
	for _, who := range with {
		list = append(list, who[:]...)
		if name := subsBlocked(x.addrs[socBob], who); len(a.Boxes) < 8 {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(name)})
		}
	}
	a.ApplicationArgs = append(a.ApplicationArgs, list)
	return a
}

func TestM1AkitaSubscriptions1(t *testing.T) {
	socPilot(t, "subscriptions1", subsDigests[1], socEmpty, func(p *pilot) { subsScenarios(p, 1) })
}

func TestM1AkitaSubscriptions2(t *testing.T) {
	socPilot(t, "subscriptions2", subsDigests[2], socEmpty, func(p *pilot) { subsScenarios(p, 2) })
}

func subsScenarios(p *pilot, release int) {
	run := func(name string, body func(x *akitaSubs)) {
		p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newSubs(w, release)) }, calm)
	}
	run("life", subsLife)
	run("create", subsCreate)
	for part := range 8 {
		run(fmt.Sprint("forms-", part), func(x *akitaSubs) {
			x.ready(uint64(x.dao))
			for i, group := range x.everything() {
				if i%8 == part {
					x.probe(group, raffleFixed(group)...)
					x.fees(group)
				}
			}
		})
	}
	run("common", func(x *akitaSubs) { x.ready(uint64(x.dao)); x.common(x.shared) })
	run("lists", func(x *akitaSubs) {
		x.ready(uint64(x.dao))
		aal, oal, pal, fees := x.aal(), x.oal(), x.pal(), words(100_000, 3_000, 1_000)
		x.stored(x.ready, x.everything, map[string][]any{
			"aal":               {aal, nil, uint64(3), []byte{}, aal[:15], aal[:16], aal[:47], aal[:48], words(1, 0, 3, 0, 5, 0)},
			"oal":               {oal, nil, uint64(3), []byte{}, oal[:31], oal[:32], words(1, 2, 3, 0)},
			"pal":               {pal, nil, uint64(3), []byte{}, pal[:15], pal[:16], words(1, 0, 3)},
			"wallet":            {uint64(x.wallet), nil, uint64(0), []byte("w"), uint64(x.plugin)},
			"revenue_splits":    {[]byte("\x00\x03and three splits"), nil, uint64(3), []byte{}, []byte{0}, []byte{0, 0}, []byte{0, 3}, []byte{1, 0}},
			"subscription_fees": {fees, nil, uint64(3), []byte{}, fees[:7], fees[:8], fees[:15], fees[:16], fees[:23], fees[:24], words(0, 0, 0), words(1, 0, 1_000), words(^uint64(0), 1, 1), words(^uint64(0)-60_000, 100_000, 0), words(5, 100_001, 0), words(5, 0, 100_001), words(5, 60_000, 60_000), words(5, 50_000, 50_000)},
			"wallet_fees":       {words(1, 20_000, 3), nil, uint64(3), []byte{}, word(0), words(1, 0)[:15], words(1, 0), words(1, 1), words(1, 100_000), words(1, 100_001), words(1, ^uint64(0))},
		})
	})
	run("absent", subsAbsent)
	run("answers", subsAnswers)
	run("terms", subsTermsOf)
	run("services", subsServices)
	run("texts", subsTexts)
	run("subscribing", subsSubscribing)
	run("own", subsOwn)
	run("time", subsTime)
	run("lists-of-triggers", subsTriggers)
	run("views", subsViews)
	run("escrow", subsEscrow)
	for seed := range uint64(3) {
		run(fmt.Sprint("random-", seed), func(x *akitaSubs) { subsRandom(x, seed) })
	}
}

type moved struct {
	to     basics.Address
	asset  basics.AssetIndex
	amount uint64
}

// pays is a good group whose last call sends these payments.
func (x *akitaSubs) pays(group []tx.Transaction, want ...moved) {
	x.t.Helper()
	var got []moved
	for _, a := range socInners(x.good(group...)) {
		switch a.Txn.Type {
		case "pay":
			got = append(got, moved{a.Txn.Receiver, 0, a.Txn.Amount.Raw})
		case "axfer":
			got = append(got, moved{a.Txn.AssetReceiver, a.Txn.XferAsset, a.Txn.AssetAmount})
		}
	}
	if !slices.Equal(got, want) {
		x.t.Fatalf("%s: group %d sent %v, want %v", x.arm, len(x.records), got, want)
	}
}

// subsLife goes through what users do and looks at the payments.
func subsLife(x *akitaSubs) {
	x.ready(uint64(x.dao))
	alice, bob, carol, stranger := x.addrs[socAlice], x.addrs[socBob], x.addrs[socCarol], x.addrs[socStranger]
	escrow := x.escrow.Address()
	payout := bob // of a service that names the stranger
	if x.rel == 2 {
		payout = stranger
	}
	reward := x.referral(socCarol, 0)

	o := subsTerms{60, 0, 4, 5, 9}
	x.good(x.serves(socAlice, x.serviceCost(socAlice, 0), o, "a title", x.describes(socAlice, 1, 0, "and what it is"))...)
	x.says(x.service(subsActive, o, stranger[:], "a title", "and what it is"), x.group(x.call(socStranger, []string{subsServiceBox(alice, 1)}, x.signature("service"), alice[:], word(1)))...)
	x.says(word(2), x.group(x.call(socStranger, []string{"m" + string(alice[:])}, subsServiceList, alice[:]))...)
	x.says([]byte{0x80}, x.group(x.call(socStranger, []string{"l" + string(bob[:])}, subsIsFirst, bob[:]))...)
	x.says([]byte{0}, x.group(x.call(socStranger, []string{"l" + string(alice[:])}, subsIsFirst, alice[:]))...)

	// A donation of 5,000: 150 and 50 are fees, a fifth of them goes to who
	// referred Carol. 11 more stay for later.
	x.pays(x.subscribes(socCarol, x.cost(socCarol, 0, false)+5_011, 0), moved{x.rewards.Address(), 0, reward + 40}, moved{escrow, 0, 160}, moved{bob, 0, 4_800})
	now := x.now()
	r := x.run("look", x.group(x.call(socStranger, []string{"s" + subsKey(carol, 1)}, subsMustGet, []byte(subsKey(carol, 1))))...)
	if got := r.Txns[2].Txn.EvalDelta.Logs; len(got) != 1 || len(got[0]) != 108 || got[0][100:] != string(word(11)) || got[0][:44] != ok4+string(bob[:])+string(word(0)) {
		x.t.Fatalf("%s: stored %x at %d", x.arm, got, now)
	}
	x.pays(x.subscribesAsa(socAlice, x.cost(socAlice, x.coin, false), x.coin, 7_005, serviceCoin), moved{escrow, x.coin, 210 + 70}, moved{payout, x.coin, 6_720})

	x.ready(uint64(x.dao)) // the time matters now
	trigger := x.group(x.about(socStranger, rowAlgo, subsTrigger))
	x.pays(trigger, moved{escrow, 0, 1_500}, moved{stranger, 0, 500}, moved{bob, 0, 48_000})
	x.refuses("CTRG", trigger...)
	coins := x.group(x.about(socStranger, rowCoin, subsTrigger))
	x.pays(coins, moved{escrow, x.coin, 210}, moved{stranger, x.coin, 70}, moved{payout, x.coin, 6_720})
	x.pays(x.group(x.checked(stranger, subsGate), x.about(socStranger, rowGated, subsGatedTrigger)), moved{escrow, 0, 1_800}, moved{stranger, 0, 600}, moved{payout, 0, 57_600})
	x.refuses("ISEQ", x.group(x.about(socStranger, rowGatedCoin, subsTrigger))...)
	streak := func(want uint64) {
		x.t.Helper()
		r := x.run("look", x.group(x.about(socStranger, rowAlgo, subsMustGet))...)
		if got := r.Txns[2].Txn.EvalDelta.Logs[0]; got[4+88:4+96] != string(word(want)) {
			x.t.Fatalf("%s: streak %x, want %d", x.arm, got[4+88:4+96], want)
		}
	}
	streak(5)
	x.jump(subsEvery)
	x.good(trigger...)
	streak(6)
	x.jump(3 * subsEvery)
	x.good(trigger...)
	streak(1)
	x.jump(3 * subsEvery)
	x.good(x.group(x.about(socStranger, rowAlgo, subsStreak))...)
	streak(0)

	x.good(x.group(x.pay(socAlice, 77), x.own(rowAlgo, subsDeposit))...)
	x.pays(x.group(x.own(rowAlgo, subsWithdraw, word(7))), moved{alice, 0, 7})
	x.pays(x.group(x.own(rowCoin, subsWithdraw, word(7))), moved{alice, x.coin, 7})
	x.pays(x.group(x.own(rowAlgo, subsUnsubscribe)), moved{alice, 0, 60_500 + 418_900 + 200_000 - 150_000 + 70})
	x.pays(x.group(x.own(rowCoin, subsUnsubscribe)), moved{alice, x.coin, 30_000 - 7_000 - 7}, moved{alice, 0, 60_500})
	x.pays(x.group(x.own(rowCoinDonation, subsUnsubscribe)), moved{alice, 0, 60_500})
	x.refuses("UDNE", x.group(x.own(rowAlgo, subsUnsubscribe))...)
	x.good(x.group(x.sharesWith(rowEarly, carol, bob))...)
	x.pays(x.group(x.call(socBob, []string{subsBlocked(bob, stranger)}, subsUnblock, stranger[:])), moved{bob, 0, 15_700})
	x.good(x.group(x.pay(socBob, 15_700), x.call(socBob, []string{subsBlocked(bob, alice)}, subsBlock, alice[:]))...)
	x.refuses("BLKD", x.subscribes(socAlice, 1_000_000, serviceAlgo)...)
	x.refuses("CTRG", x.group(x.about(socStranger, rowPoor, subsTrigger))...)
	for _, group := range [][]tx.Transaction{x.group(x.serviceCall(serviceAlgo, subsPause)), x.group(x.serviceCall(serviceAlgo, subsUnpause)), x.group(x.serviceCall(serviceAlgo, subsShutdown)), x.group(x.activates(socBob, serviceDraft))} {
		x.good(group...)
	}
	x.says([]byte{0x80}, x.group(x.call(socStranger, []string{subsServiceBox(bob, serviceAlgo)}, subsIsShutdown, bob[:], word(serviceAlgo)))...)
	x.good(x.group(x.serviceCall(serviceGated, subsPause))...)
	x.good(x.movesEscrow(5))
}

func subsCreate(x *akitaSubs) {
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

// subsAbsent names applications that do not exist, and leaves out what comes
// before a call.
func subsAbsent(x *akitaSubs) {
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
	for _, at := range []int{1, 5} {
		aal := x.aal()
		id := basics.AppIndex(be64(aal[8*at:]))
		copy(aal[8*at:], word(none))
		x.set(x.dao, "aal", aal)
		replace(id)
	}
	x.set(x.dao, "aal", x.aal())
	for _, list := range []struct {
		key        string
		none, good []byte
		id         basics.AppIndex
	}{{"oal", words(1, 2, 3, none), x.oal(), x.registry}, {"pal", words(1, none, 3), x.pal(), x.plugin}} {
		x.set(x.dao, list.key, list.none)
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
	x.placed(uint64(x.dao), x.config(uint64(x.plugin)), nil) // not the one that the wallet names
	replace(0)
}

// subsAnswers tries every answer of the applications around the contract.
func subsAnswers(x *akitaSubs) {
	x.ready(uint64(x.dao))
	coin := uint64(x.coin)
	referred := [][]tx.Transaction{
		x.serves(socCarol, x.serviceCost(socCarol, x.coin), subsTerms{60, coin, 4, 0, 0}, ""),
		x.serves(socCarol, x.serviceCost(socCarol, x.prize), subsTerms{60, uint64(x.prize), 4, 0, 0}, ""),
		x.subscribes(socCarol, x.cost(socCarol, 0, false)+5_000, 0),
		x.subscribes(socCarol, x.cost(socCarol, 0, false)-x.referral(socCarol, 0)+5_000, 0),
		x.subscribesAsa(socCarol, x.cost(socCarol, x.coin, false), x.coin, 7_000, serviceCoin),
		x.gated(socCarol, x.cost(socCarol, 0, false)+60_000, serviceGated, x.passesGate(socCarol)),
		x.gated(socCarol, x.cost(socCarol, 0, false)+60_000, serviceGated, x.checked(x.addrs[socCarol], subsGate)),
		x.gatedAsa(socCarol, x.cost(socCarol, x.coin, true), x.coin, 8_000, serviceGatedCoin, x.passesGate(socCarol)),
		x.group(x.passesGate(socCarol), x.about(socCarol, rowGated, subsGatedTrigger)),
		x.group(x.call(socCarol, []string{"m" + string(x.addrs[socCarol][:])}, subsServiceCost, word(uint64(x.prize)))),
		x.group(x.call(socCarol, x.subBoxes(socCarol, 0), subsCost, x.addrs[socBob][:], word(coin), word(0))),
	}
	all := func() {
		x.t.Helper()
		for _, group := range referred {
			x.dry(group...)
		}
	}
	all()
	id := dynamic(word(uint64(x.account)))
	for _, with := range append(socMalformed(id), []byte(ok4+"\x00\x00"), []byte(ok4+"\x00\x07seven b"), []byte(ok4+"\x00\x09nine byte"), []byte(ok4+"\x00"), slices.Concat([]byte(ok4), dynamic(word(0))), slices.Concat([]byte(ok4), dynamic(word(1<<40)))) {
		x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], with)
		all()
	}
	x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], slices.Concat([]byte(ok4), id))
	x.set(x.registry, socSelector(registryGet)+string(x.addrs[socCarol][28:]), uint64(0))
	all()
	x.answersFor(x.registry, registryGet, x.addrs[socCarol][:], slices.Concat([]byte(ok4), id))
	for _, key := range []string{"referrer", "controlled_address"} {
		for _, value := range []any{nil, []byte{}, make([]byte, 32), x.addrs[socBob][:31], x.addrs[socStranger][:]} {
			x.set(x.account, key, value)
			all()
			x.set(x.dao, "subscription_fees", words(0, 0, 0)) // nothing to share
			all()
			x.set(x.dao, "subscription_fees", words(100_000, 3_000, 1_000))
		}
		x.set(x.account, key, x.addrs[socBob][:])
	}
	for _, name := range []string{rewardsAlgo, rewardsAsa} {
		for _, with := range socMalformed(word(5)) {
			x.answers(x.rewards, name, with)
			all()
		}
		x.set(x.rewards, socSelector(name), uint64(0))
		all()
		x.answers(x.rewards, name, []byte(ok4+string(word(5))))
	}
	x.set(x.rewards, socSelector(rewardsJoin), uint64(0))
	all()
	x.set(x.rewards, socSelector(rewardsJoin), nil)
	for _, change := range []func(a *tx.Transaction){
		func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(socOpUp)) },
		func(a *tx.Transaction) { a.ApplicationArgs[1] = x.addrs[socAlice][:] },
		func(a *tx.Transaction) { a.ApplicationArgs[2] = word(subsGate + 1) },
		func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:3] },
		func(a *tx.Transaction) { a.ApplicationArgs = append(a.ApplicationArgs, []byte{1}) },
		func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC },
		func(a *tx.Transaction) { a.OnCompletion = tx.CloseOutOC },
		func(a *tx.Transaction) { a.ApplicationID = x.registry },
	} {
		for _, group := range [][]tx.Transaction{
			x.gated(socAlice, x.cost(socAlice, 0, false)+60_000, serviceGated, x.passesGate(socAlice)),
			x.gatedAsa(socAlice, x.cost(socAlice, x.coin, true), x.coin, 8_000, serviceGatedCoin, x.passesGate(socAlice)),
			x.group(x.passesGate(socStranger), x.about(socStranger, rowGated, subsGatedTrigger)),
		} {
			change(&group[len(group)-2])
			x.dry(group...)
		}
	}
}

// subsTermsOf tries the terms of a new service around their limits, and what
// can stand behind its creation.
func subsTermsOf(x *akitaSubs) {
	x.ready(uint64(x.dao))
	good := subsTerms{60, 0, 4, 5, 0}
	paid := x.serviceCost(socAlice, 0)
	x.good(x.serves(socAlice, paid, good, "")...)
	x.ready(uint64(x.dao))
	for _, change := range []func(o *subsTerms){
		func(o *subsTerms) { o.amount = 3 }, func(o *subsTerms) { o.interval = 59 }, func(o *subsTerms) { o.passes = 6 },
		func(o *subsTerms) { o.amount = ^uint64(0) }, func(o *subsTerms) { o.interval = ^uint64(0) }, func(o *subsTerms) { o.gate = ^uint64(0) },
		func(o *subsTerms) { o.amount, o.interval, o.passes = 0, 0, 9 },
	} {
		o := good
		change(&o)
		x.dry(x.serves(socAlice, paid, o, "title")...)
	}
	for _, n := range []int{0, 1, 127, 128, 129, 300} {
		x.dry(x.serves(socAlice, paid, good, string(slices.Repeat([]byte("t"), n)))...)
	}
	for _, from := range []int{socAlice, socBob, socCarol} {
		id := uint64(1)
		if from == socBob {
			id = serviceDraft + 1
		}
		for _, asset := range []basics.AssetIndex{0, x.coin, x.prize, x.bare, 1 << 40} {
			o := good
			o.asset = uint64(asset)
			cost := x.serviceCost(from, asset)
			for _, paid := range []uint64{0, cost - 100_000, cost - 18_900, cost - 1, cost, cost + 1, cost + 18_900, cost + 100_000} {
				x.dry(x.group(x.pay(from, paid), x.newService(from, id, o, "title"), x.activates(from, id))...)
			}
		}
	}
	// Two in one group: the first one is not a draft any more, or both are.
	second := x.newService(socAlice, 2, good, "2")
	x.dry(x.serves(socAlice, paid, good, "1", x.pay(socAlice, paid-18_900), second)...)
	x.dry(x.serves(socAlice, paid, good, "1", x.activates(socAlice, 1), x.pay(socAlice, paid-18_900), second, x.activates(socAlice, 2))...)
	head := x.group(x.pay(socAlice, paid), x.newService(socAlice, 1, good, "t"))
	other := x.checked(x.addrs[socAlice], 5)
	leaves := x.activates(socAlice, 1)
	leaves.OnCompletion = tx.CloseOutOC
	silent := x.app(socAlice, "")
	silent.ApplicationArgs = nil
	for _, rest := range [][]tx.Transaction{
		{}, {x.pay(socAlice, 1)}, {x.pay(socAlice, 1), x.activates(socAlice, 1)}, {other, x.activates(socAlice, 1)}, {x.activates(socAlice, 1), other},
		{leaves}, {leaves, x.activates(socAlice, 1)}, {silent, x.activates(socAlice, 1)}, {x.app(socStranger, method(socOpUp)), x.activates(socAlice, 1)},
		{x.app(socStranger, method(socOpUp))}, {x.activates(socBob, serviceDraft)}, {x.describes(socAlice, 1, 0, "d")},
		{x.describes(socAlice, 1, 0, "d"), x.pay(socAlice, 1), x.activates(socAlice, 1)},
	} {
		x.try(append(slices.Clone(head), rest...)...)
		x.ready(uint64(x.dao))
	}
}

// subsServices asks for every change of every service, by its owner and others.
func subsServices(x *akitaSubs) {
	x.ready(uint64(x.dao))
	bob := x.addrs[socBob]
	names := []string{subsPause, subsUnpause, subsShutdown}
	for id := range uint64(serviceDraft + 2) {
		for _, name := range names {
			x.dry(x.group(x.serviceCall(id, name))...)
		}
	}
	x.dry(x.group(x.call(socCarol, []string{subsServiceBox(x.addrs[socCarol], 1)}, subsPause, word(1)))...)
	x.dry(x.group(x.activates(socCarol, 1))...)
	x.dry(x.group(x.activates(socAlice, 1))...)
	for _, last := range []uint64{0, 1, serviceAlgo + 1, servicePaused + 1, serviceDown + 1, 50} {
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(bob[:]): word(last)})
		x.dry(x.group(x.activates(socBob, last-1))...)
		if x.rel == 1 {
			x.dry(x.group(x.describes(socBob, last-1, 0, "d"))...)
		}
	}
	// The number of the next service is at its end.
	x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"m" + string(bob[:]): word(^uint64(0)), "l" + string(bob[:]): word(^uint64(0))})
	x.dry(x.group(x.pay(socBob, x.serviceCost(socBob, 0)), x.newService(socBob, ^uint64(0), subsTerms{60, 0, 4, 0, 0}, ""), x.activates(socBob, ^uint64(0)))...)
	x.dry(x.group(x.pay(socBob, x.cost(socBob, 0, false)+5_000-18_900), x.call(socBob, []string{"l" + string(bob[:]), subsBlocked(bob, bob)}, subsSubscribe, x.wants(bob, 5_000, 60, 0)...))...)
}

// subsTexts writes titles and descriptions around their limits.
func subsTexts(x *akitaSubs) {
	x.ready(uint64(x.dao))
	good := subsTerms{60, 0, 4, 5, 0}
	paid := x.serviceCost(socAlice, 0)
	text := func(n int) string { return string(slices.Repeat([]byte("d"), n)) }
	const chunk = 2034
	limit := chunk // of one argument beside the others
	if x.rel == 2 {
		limit -= 8
	}
	parts := func(from int, id uint64, offset uint64, n ...int) []tx.Transaction {
		var list []tx.Transaction
		for _, n := range n {
			list = append(list, x.describes(from, id, offset, text(n)))
			offset += uint64(n)
		}
		return list
	}
	for _, group := range [][]tx.Transaction{
		parts(socAlice, 1, 0, 0), parts(socAlice, 1, 0, 1), parts(socAlice, 1, 1, 1), parts(socAlice, 1, 0, limit), parts(socAlice, 1, 0, limit, 1_000),
		parts(socAlice, 1, 0, limit, 3_151-limit), parts(socAlice, 1, 0, limit, 3_152-limit), parts(socAlice, 1, 0, 5, 5), parts(socAlice, 1, 3151, 0), parts(socAlice, 1, 3152, 0),
		parts(socAlice, 1, ^uint64(0), 1), parts(socAlice, 1, ^uint64(0), 0), parts(socAlice, 1, 1<<40, 0),
		{x.describes(socAlice, 1, 0, text(9)), x.describes(socAlice, 1, 4, "x")}, {x.describes(socAlice, 1, 0, text(9)), x.describes(socAlice, 1, 9, "x")}, {x.describes(socAlice, 1, 0, text(9)), x.describes(socAlice, 1, 10, "x")},
		{x.describes(socAlice, 1, chunk, "late")}, {x.describes(socAlice, 1, chunk-1, "late")}, {x.describes(socCarol, 1, 0, "another")},
		{x.describes(socAlice, 1, 0, text(limit)), x.describes(socAlice, 1, uint64(limit)-1, "x")},
	} {
		x.dry(x.serves(socAlice, paid, good, "title", group...)...)
	}
	// Longer ones, one call for each part, with the first release's steps.
	x.dry(x.describes(socBob, serviceDraft, 0, "alone"))
	x.dry(x.group(x.describes(socBob, serviceDraft, 0, "alone"))...)
	x.dry(x.group(x.activates(socBob, serviceDraft), x.describes(socBob, serviceDraft, 0, "late"))...)
	x.dry(x.group(x.checked(x.addrs[socAlice], 5), x.describes(socBob, serviceDraft, 0, "late"))...)
	x.dry(x.group(x.pay(socAlice, 5), x.describes(socBob, serviceDraft, 0, "late"))...)
	if x.rel == 1 {
		// Behind the call of another account, for a draft of its own, also after
		// its activation.
		x.dry(x.serves(socAlice, paid, good, "title", x.activates(socBob, serviceDraft), x.describes(socBob, serviceDraft, chunk, "late"))...)
		x.dry(x.serves(socAlice, paid, good, "title", x.describes(socBob, serviceDraft, 0, "mine"))...)
		for offset := range uint64(10) {
			x.dry(x.serves(socAlice, paid, good, "title", x.describes(socBob, serviceDraft, offset, "mine"))...)
		}
		return
	}
	for id := range uint64(serviceDraft + 2) {
		x.dry(x.group(x.describes(socBob, id, 0, "new"))...)
		x.dry(x.group(x.serviceCall(id, subsTitle, dynamic([]byte("new"))))...)
	}
	for offset := range uint64(12) {
		x.dry(x.group(x.describes(socBob, serviceAlgo, offset, ""))...)
		x.dry(x.group(x.describes(socBob, serviceAlgo, offset, "ab"))...)
		x.dry(x.group(x.describes(socBob, serviceAlgo, offset, "longer than before"))...)
	}
	for _, n := range []int{0, 1, 4, 127, 128, 129, 1_000} {
		x.dry(x.group(x.serviceCall(serviceAlgo, subsTitle, dynamic([]byte(text(n)))))...)
		x.dry(x.group(x.serviceCall(serviceGated, subsTitle, dynamic([]byte(text(n)))))...)
	}
	x.good(x.group(x.describes(socBob, serviceAlgo, 0, text(limit)))...)
	for _, n := range []int{3_150 - limit, 3_151 - limit, 3_152 - limit} {
		x.dry(x.group(x.describes(socBob, serviceAlgo, uint64(limit), text(n)))...)
	}
	x.good(x.group(x.describes(socBob, serviceAlgo, uint64(limit), text(3_151-limit)))...)
	room := x.app(socStranger, method(socOpUp))
	room.Boxes = make([]tx.BoxRef, 8)
	x.good(x.group(room, x.serviceCall(serviceAlgo, subsTitle, dynamic([]byte(text(128)))))...)
	x.dry(x.group(room, x.call(socStranger, []string{subsServiceBox(x.addrs[socBob], serviceAlgo)}, x.signature("service"), x.addrs[socBob][:], word(serviceAlgo)))...)
	x.dry(x.group(room, x.about(socStranger, rowAlgo, x.signature("details")))...)
	x.good(x.group(room, x.describes(socBob, serviceAlgo, 5, "short again"))...)
}

// subsSubscribing tries payments, services and assets for new subscriptions.
func subsSubscribing(x *akitaSubs) {
	x.ready(uint64(x.dao))
	services := x.services()
	number := func(service uint64, at int) uint64 {
		if services[service] == nil {
			return 5_000 * uint64(at&1) // the amount of a donation, and no passes
		}
		return be64(services[service][at:])
	}
	for from := range socStranger + 1 {
		for service := range uint64(serviceDraft + 2) {
			amount, passes := number(service, 17), number(service, 25) > 0 && services[service] != nil
			for _, extra := range []uint64{0, 1, 500} {
				paid := x.cost(from, 0, passes) + amount
				gate := x.passesGate(from)
				for _, by := range []uint64{paid + extra, paid - 1} {
					x.dry(x.subscribes(from, by, service)...)
					x.dry(x.gated(from, by, service, gate)...)
				}
				if from == socOwner {
					continue
				}
				for _, asset := range []basics.AssetIndex{x.coin, x.prize} {
					paid := x.cost(from, asset, passes)
					for _, sent := range []uint64{amount + extra, amount - 1} {
						x.dry(x.subscribesAsa(from, paid, asset, sent%1_000_000, service)...)
						x.dry(x.gatedAsa(from, paid, asset, sent%1_000_000, service, gate)...)
					}
					x.dry(x.subscribesAsa(from, paid+1+extra, asset, amount, service)...)
				}
			}
		}
	}
	bob := x.addrs[socBob]
	for _, o := range [][2]uint64{{3, 60}, {4, 59}, {4, 60}, {0, 0}, {5, 1 << 50}, {33, 60}, {99, 60}, {100, 60}, {1 << 63, 60}, {^uint64(0), 60}} {
		for _, service := range []uint64{0, serviceAlgo, serviceGated} {
			for _, name := range []string{subsSubscribe, subsGated, subsSubscribeAsa, subsGatedAsa} {
				a := x.call(socAlice, x.subBoxes(socAlice, service), name, x.wants(bob, o[0], o[1], service)...)
				pay, send := x.pay(socAlice, x.cost(socAlice, 0, service == serviceAlgo)+o[0]%1_000_000), x.sends(x.coin, o[0]%1_000_000)
				if name == subsSubscribeAsa || name == subsGatedAsa {
					pay = x.pay(socAlice, x.cost(socAlice, 0, false))
				}
				x.dry(x.group(map[string][]tx.Transaction{
					subsSubscribe: {pay, a}, subsGated: {pay, x.passesGate(socAlice), a},
					subsSubscribeAsa: {pay, send, a}, subsGatedAsa: {pay, send, x.passesGate(socAlice), a},
				}[name]...)...)
			}
		}
	}
	x.refuses("IPAY", x.subscribes(socAlice, x.cost(socAlice, 0, true)+49_999, serviceAlgo)...)
	x.refuses("HGTE", x.subscribes(socAlice, 1_000_000, serviceGated)...)
	x.refuses("SNAC", x.subscribes(socAlice, 1_000_000, servicePaused)...)
	x.refuses("SDNE", x.subscribes(socAlice, 1_000_000, 50)...)
	x.refuses("ASAM", x.subscribes(socAlice, 1_000_000, serviceCoin)...)
	x.refuses("NSVC", x.gated(socAlice, 1_000_000, 0, x.passesGate(socAlice))...)
	x.refuses("FGTE", x.gated(socAlice, 1_000_000, serviceGated, x.checked(bob, subsGate))...)
	x.refuses("IXFR", x.subscribesAsa(socAlice, x.cost(socAlice, x.coin, false), x.coin, 6_999, serviceCoin)...)
	if x.rel == 2 {
		x.refuses("NOPT", x.subscribesAsa(socAlice, x.cost(socAlice, x.prize, false), x.prize, 9_000, servicePrize)...)
	}
	// Sums beyond 64 bits.
	for _, amount := range []uint64{^uint64(0), ^uint64(0) - 60_500} {
		for _, asset := range []uint64{0, uint64(x.coin)} {
			x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{subsServiceBox(bob, serviceAlgo): x.service(subsActive, subsTerms{60, asset, amount, 0, 0}, make([]byte, 32), "", "")})
			x.set(x.dao, "subscription_fees", words(1, 0, 0))
			x.dry(x.subscribes(socAlice, 1_000_000, serviceAlgo)...)
			x.dry(x.subscribesAsa(socAlice, x.cost(socAlice, x.coin, false), x.coin, 5, serviceAlgo)...)
			x.set(x.dao, "subscription_fees", words(1, 100_000, 100_000))
			x.dry(x.subscribes(socAlice, 1_000_000, serviceAlgo)...)
			x.dry(x.subscribesAsa(socAlice, x.cost(socAlice, x.coin, false), x.coin, 5, serviceAlgo)...)
			x.set(x.dao, "subscription_fees", words(100_000, 3_000, 1_000))
		}
	}
}

func be64(b []byte) uint64 {
	var n uint64
	for _, c := range b[:8] {
		n = n<<8 | uint64(c)
	}
	return n
}

// subsOwn has Alice change each of her subscriptions.
func subsOwn(x *akitaSubs) {
	x.ready(uint64(x.dao))
	bob, carol, stranger := x.addrs[socBob], x.addrs[socCarol], x.addrs[socStranger]
	for id := range uint64(rowPaused + 2) {
		x.dry(x.group(x.pay(socAlice, 5), x.own(id, subsDeposit))...)
		for _, asset := range []basics.AssetIndex{x.coin, x.prize} {
			x.dry(x.group(x.sends(asset, 5), x.own(id, subsDepositAsa))...)
		}
		row := x.rows()[id]
		for _, n := range []uint64{0, 1, row.escrowed - 1, row.escrowed, row.escrowed + 1} {
			x.dry(x.group(x.own(id, subsWithdraw, word(n)))...)
		}
		x.dry(x.group(x.own(id, subsUnsubscribe))...)
		for n := range 7 {
			x.dry(x.group(x.sharesWith(id, slices.Repeat([]basics.Address{carol}, n)...))...)
		}
		x.dry(x.group(x.sharesWith(id, stranger))...)
		x.dry(x.group(x.sharesWith(id, carol, stranger))...)
		x.dry(x.group(x.passesGate(socCarol), x.about(socCarol, id, subsGatedTrigger))...)
		x.dry(x.group(x.passesGate(socStranger), x.about(socStranger, id, subsGatedTrigger))...)
		x.dry(x.group(x.about(socCarol, id, subsTrigger))...)
		x.dry(x.group(x.about(socCarol, id, subsStreak))...)
	}
	good := x.sharesWith(rowAlgo, carol)
	for _, list := range [][]byte{{}, {0}, {0, 0}, {0, 1}, {0, 0, 0}, {0, 2}, {255, 255}, append([]byte{0, 1}, make([]byte, 31)...), append([]byte{0, 1}, make([]byte, 33)...)} {
		a := good
		a.ApplicationArgs = append(slices.Clone(good.ApplicationArgs[:2]), list)
		x.dry(x.group(a)...)
	}
	blocks := func(from int, who basics.Address, name string) tx.Transaction {
		return x.call(from, []string{subsBlocked(x.addrs[from], who)}, name, who[:])
	}
	for _, who := range []basics.Address{carol, stranger, bob, x.addrs[socAlice]} {
		for _, paid := range []uint64{0, 15_699, 15_700, 15_701} {
			x.dry(x.group(x.pay(socBob, paid), blocks(socBob, who, subsBlock))...)
		}
		away := x.pay(socBob, 15_700)
		away.Receiver = carol
		x.dry(x.group(away, blocks(socBob, who, subsBlock))...)
		x.dry(x.group(blocks(socBob, who, subsUnblock))...)
	}
	x.good(x.group(x.pay(socBob, 15_700), blocks(socBob, carol, subsBlock))...)
	x.refuses("UABL", x.group(x.pay(socBob, 15_700), blocks(socBob, carol, subsBlock))...)
	x.good(x.group(blocks(socBob, carol, subsUnblock))...)
	x.refuses("UNBL", x.group(blocks(socBob, carol, subsUnblock))...)
	x.refuses("NODN", x.group(x.sharesWith(rowDonation, carol))...)
	x.refuses("PCOF", x.group(x.sharesWith(rowAlgo, carol, carol, carol))...)
	x.refuses("SSHD", x.group(x.sharesWith(rowDown, carol))...)
	x.refuses("NEFN", x.group(x.own(rowAlgo, subsWithdraw, word(200_001)))...)
	x.refuses("ASAM", x.group(x.pay(socAlice, 5), x.own(rowCoin, subsDeposit))...)
	x.refuses("ASAM", x.group(x.sends(x.coin, 5), x.own(rowAlgo, subsDepositAsa))...)

	// Rows with numbers at their ends, and a service that is gone.
	change := map[string][]byte{}
	alice := x.addrs[socAlice]
	put := func(id uint64, edit func(r *subsStored)) {
		r := x.rows()[id]
		edit(&r)
		change["s"+subsKey(alice, id)] = r.bytes()
	}
	x.began = x.now()
	put(rowAlgo, func(r *subsStored) { r.escrowed = ^uint64(0) })
	put(rowCoin, func(r *subsStored) { r.escrowed = ^uint64(0) })
	put(rowDonation, func(r *subsStored) { r.service, r.streak = 50, ^uint64(0) })
	put(rowGated, func(r *subsStored) { r.start = 1 << 60 })
	put(rowDown, func(r *subsStored) { r.service, r.interval = 0, 0 })
	put(rowPoor, func(r *subsStored) { r.service, r.interval = 0, ^uint64(0) })
	put(rowPaused, func(r *subsStored) { r.streak = ^uint64(0) })
	x.placed(uint64(x.dao), x.config(uint64(x.escrow)), change)
	for id := range uint64(rowPaused + 1) {
		gone := subsServiceBox(bob, 50)
		for _, group := range [][]tx.Transaction{
			x.group(x.pay(socAlice, 5), x.own(id+1, subsDeposit)), x.group(x.sends(x.coin, 5), x.own(id+1, subsDepositAsa)),
			x.group(x.own(id+1, subsUnsubscribe)), x.group(x.about(socStranger, id+1, subsTrigger)), x.group(x.about(socStranger, id+1, subsStreak)),
			x.group(x.passesGate(socStranger), x.about(socStranger, id+1, subsGatedTrigger)), x.group(x.sharesWith(id+1, carol)),
			x.group(x.about(socStranger, id+1, x.signature("details"))),
		} {
			last := &group[len(group)-1]
			if id+1 == rowDonation {
				last.Boxes = append(slices.Clone(last.Boxes), tx.BoxRef{Name: []byte(gone)}, tx.BoxRef{Name: []byte("p" + subsKey(alice, 50))})
			}
			x.dry(group...)
		}
	}
}

// subsTime lets time pass in small steps, with and without payments.
func subsTime(x *akitaSubs) {
	x.ready(uint64(x.dao))
	for step := range 30 {
		for _, id := range []uint64{rowAlgo, rowDonation, rowCoin, rowDown, rowCoinDonation, rowEarly, rowPoor} {
			x.dry(x.group(x.about(socStranger, id, subsStreak))...)
			x.dry(x.group(x.about(socStranger, id, subsTrigger))...)
		}
		switch step {
		case 3, 4, 15, 22:
			x.try(x.group(x.about(socStranger, rowAlgo, subsTrigger))...)
			x.try(x.group(x.about(socStranger, rowDonation, subsStreak))...)
		case 9, 18:
			x.try(x.group(x.about(socStranger, rowDonation, subsTrigger))...)
			x.try(x.group(x.about(socStranger, rowAlgo, subsStreak))...)
		}
		x.jump(subsEvery / 6)
	}
	// The last payment at the end or the start of an earlier interval, and calls
	// around the second when the next one begins.
	for _, paid := range []uint64{8*subsEvery - 1, 8 * subsEvery, 9*subsEvery - 1, 9 * subsEvery} {
		for by := range uint64(3) {
			start := x.now() - 5*subsEvery // the deployment takes some time
			row := subsStored{x.addrs[socBob], 0, start, 5_000, subsEvery, 0, 0, start + paid, 6, 90_000}
			x.placed(uint64(x.dao), x.config(uint64(x.escrow)), map[string][]byte{"s" + subsKey(x.addrs[socAlice], rowDonation): row.bytes()})
			x.jump(0)
			block := x.now()
			x.jump(0)
			block = x.now() - block // what a block takes by itself
			for at := start + 10*subsEvery + by - 1 - 2*block; at < start+10*subsEvery+2*block; at += block {
				x.jump(at - x.now() - block)
				if x.now() != at {
					x.t.Fatalf("now is %d, want %d", x.now(), at)
				}
				x.dry(x.group(x.about(socStranger, rowDonation, subsStreak))...)
				x.dry(x.group(x.about(socStranger, rowDonation, subsTrigger))...)
			}
		}
	}
}

// subsTriggers sends lists of all lengths and shapes.
func subsTriggers(x *akitaSubs) {
	x.ready(uint64(x.dao))
	alice := x.addrs[socAlice]
	full := subsRequests(subsRequest(alice, 1, 2, 3, 8), subsRequest(x.addrs[socBob], 1), subsRequest(alice), subsRequest(alice, 9, 10, 11, 1, 1, 1))
	for _, list := range [][]byte{subsRequests(), subsRequests(subsRequest(alice)), subsRequests(subsRequest(alice), subsRequest(alice)), subsRequests(subsRequest(alice, 1)), full} {
		x.dry(x.triggerList(list)...)
	}
	for n := range 18 {
		more := x.app(socStranger, method(socOpUp))
		again := more
		again.Fee.Raw++
		x.dry(append([]tx.Transaction{more, again}, x.triggerList(subsRequests(subsRequest(alice, slices.Repeat([]uint64{1, 8, 3}, 6)[:n]...)))...)...)
	}
	small := subsRequests(subsRequest(alice, 1), subsRequest(alice, 2, 3))
	for n := range len(small) + 1 {
		x.dry(x.triggerList(small[:n])...)
		if n < len(small) {
			for _, by := range []byte{1, 255, 8, 128} {
				bad := slices.Clone(small)
				bad[n] += by
				x.dry(x.triggerList(bad)...)
			}
		}
	}
	x.dry(x.triggerList(append(slices.Clone(small), 0))...)
	x.dry(x.triggerList(append(slices.Clone(small), make([]byte, 60)...))...)
}

// subsViews reads every service and subscription.
func subsViews(x *akitaSubs) {
	x.ready(uint64(x.dao))
	bob, alice := x.addrs[socBob], x.addrs[socAlice]
	for id := range uint64(rowPaused + 2) {
		for _, name := range []string{subsGetOne, subsMustGet, x.signature("details")} {
			x.dry(x.group(x.about(socStranger, id, name))...)
			x.good(x.group(x.about(socStranger, 1, subsGetOne))...)
		}
	}
	x.good(x.group(x.sharesWith(rowEarly, bob, x.addrs[socCarol]))...)
	x.good(x.group(x.about(socStranger, rowEarly, x.signature("details")))...)
	zero := x.service(subsActive, subsTerms{subsEvery, 0, 50_000, 2, 0}, make([]byte, 32), "algo", "for algos")
	x.says(zero, x.group(x.call(socStranger, []string{subsServiceBox(bob, 1)}, x.signature("service"), bob[:], word(1)))...)
	x.says(make([]byte, 105), x.group(x.about(socStranger, 99, subsGetOne))...)
	var names []string
	for id := range uint64(serviceDraft + 2) {
		names = append(names, subsServiceBox(bob, id))
		x.dry(x.group(x.call(socStranger, []string{subsServiceBox(bob, id)}, x.signature("service"), bob[:], word(id)))...)
		x.dry(x.group(x.call(socStranger, []string{subsServiceBox(bob, id)}, subsIsShutdown, bob[:], word(id)))...)
		for from := range socStranger + 1 {
			for _, asset := range []basics.AssetIndex{0, x.coin, x.prize, x.bare} {
				x.dry(x.group(x.call(from, x.subBoxes(from, id), subsCost, bob[:], word(uint64(asset)), word(id)))...)
			}
		}
	}
	room := func(name string) tx.Transaction {
		up := x.app(socStranger, method(socOpUp))
		up.Boxes = []tx.BoxRef{{Name: []byte(name)}}
		return up
	}
	for start := range uint64(serviceDraft + 2) {
		for _, window := range []uint64{0, 1, 2, 3, 5, 9, 1 << 40, ^uint64(0) - start, ^uint64(0) - start + 1, ^uint64(0)} {
			x.dry(x.listed(start, window)...)
		}
	}
	for _, who := range x.addrs[:socStranger+1] {
		x.good(x.group(x.call(socStranger, []string{"l" + string(who[:])}, subsIsFirst, who[:]))...)
		x.good(x.group(x.call(socStranger, []string{"l" + string(who[:])}, subsGetList, who[:]))...)
		x.good(x.group(x.call(socStranger, []string{"m" + string(who[:])}, subsServiceList, who[:]))...)
		x.good(x.group(x.call(socStranger, []string{subsBlocked(bob, who)}, subsIsBlocked, bob[:], who[:]))...)
	}
	for from := range socStranger + 1 {
		for _, asset := range []basics.AssetIndex{0, x.coin, x.prize, x.bare} {
			x.dry(x.group(x.call(from, []string{"m" + string(x.addrs[from][:])}, subsServiceCost, word(uint64(asset))))...)
		}
	}
	x.says(word(x.cost(socCarol, x.prize, true)), x.group(x.call(socCarol, x.subBoxes(socCarol, serviceAlgo), subsCost, bob[:], word(uint64(x.prize)), word(serviceAlgo)))...)
	x.says(word(x.serviceCost(socCarol, x.prize)), x.group(x.call(socCarol, []string{"m" + string(x.addrs[socCarol][:])}, subsServiceCost, word(uint64(x.prize))))...)
	x.says(word(15_700), x.group(x.call(socStranger, nil, subsBlockCost))...)
	// Services with long texts: more than a program can hold or log.
	for _, n := range []int{300, 700, 900, 1_500} {
		change := map[string][]byte{}
		for id := range uint64(3) {
			change[subsServiceBox(bob, id+1)] = x.service(subsActive, subsTerms{subsEvery, 0, 50_000, 2, 0}, alice[:], "long", string(make([]byte, n)))
		}
		x.placed(uint64(x.dao), x.config(uint64(x.escrow)), change)
		for window := range uint64(4) {
			x.dry(x.listed(1, window)...)
		}
		x.dry(x.group(room(names[8]), x.about(socStranger, rowAlgo, x.signature("details")))...)
	}
}

// subsEscrow lets the contract and the escrow join assets.
func subsEscrow(x *akitaSubs) {
	x.ready(uint64(x.dao))
	for _, paid := range []uint64{0, 100_000, 499_999, 500_000, 500_001} {
		for _, asset := range []basics.AssetIndex{x.bare, x.prize, x.coin, 1 << 40} {
			x.dry(x.escrowAnd(paid, asset)...)
		}
	}
	walk := func() [][]tx.Transaction {
		return [][]tx.Transaction{
			x.escrowAnd(500_000, x.prize),
			x.serves(socAlice, x.serviceCost(socAlice, x.prize), subsTerms{60, uint64(x.prize), 4, 1, 0}, "t"),
			x.serves(socCarol, x.serviceCost(socCarol, x.prize), subsTerms{60, uint64(x.prize), 4, 1, 0}, "t"),
			x.subscribesAsa(socAlice, x.cost(socAlice, x.prize, false), x.prize, 9_000, servicePrize),
			x.subscribesAsa(socCarol, x.cost(socCarol, x.prize, false), x.prize, 9_000, 0),
		}
	}
	all := func() {
		x.t.Helper()
		for _, group := range walk() {
			x.dry(group...)
		}
	}
	for _, id := range []uint64{0, uint64(x.gate), uint64(x.escrow)} {
		for rows := range 3 {
			if x.rel == 1 {
				x.answers(x.wallet, earlyList, x.earlyEscrows(rows, id))
			} else {
				x.escrows(rows, id)
			}
			all()
		}
	}
	pal := x.pal()
	for _, list := range [][]byte{nil, {}, pal[:7], pal[:8], pal[:15], pal[:16], words(1, 0, 3), words(1, uint64(x.gate), 3)} {
		if list == nil {
			x.set(x.dao, "pal", nil)
		} else {
			x.set(x.dao, "pal", list)
		}
		all()
	}
	x.set(x.dao, "pal", pal)
	name, good := walletEscrows, marketEscrows(1, uint64(x.escrow))
	if x.rel == 1 {
		name, good = earlyList, x.earlyEscrows(1, uint64(x.escrow))
	}
	for _, with := range append(socMalformed(good[4:]), []byte(ok4+"\x00\x02"), []byte(ok4+"\x00")) {
		x.answers(x.wallet, name, with)
		all()
	}
	x.answers(x.wallet, name, good)
	for _, refuse := range []struct {
		id   basics.AppIndex
		name string
	}{{x.wallet, "arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void"}, {x.wallet, walletLend}, {x.wallet, walletVerify}, {x.wallet, name}, {x.rewards, rewardsAsa}} {
		x.set(refuse.id, socSelector(refuse.name), uint64(0))
		all()
		x.set(refuse.id, socSelector(refuse.name), nil)
		x.answers(x.wallet, name, good)
		x.answers(x.rewards, rewardsAsa, []byte(ok4+string(word(6))))
	}
	// For good, each in a world where the escrow has not joined yet.
	groups := walk()
	if x.rel == 1 {
		r := x.good(groups[3]...)
		sent := socInners(r)
		last := sent[len(sent)-2].Txn // before the payment to Bob
		if last.AssetReceiver != x.escrow.Address() || last.AssetAmount != 360 {
			x.t.Fatalf("%s: sent %v", x.arm, last)
		}
	} else {
		x.good(groups[0]...)
	}
	all()
	x.set(x.rewards, socSelector(rewardsJoin), uint64(0))
	all()
	x.set(x.rewards, socSelector(rewardsJoin), nil)
	x.dry(x.serves(socAlice, x.serviceCost(socAlice, x.coin), subsTerms{60, uint64(x.prize), 4, 1, 0}, "t")...)
	x.dry(x.escrowAnd(100_000, x.prize)...)
	x.says(word(100_000), x.group(x.call(socAlice, nil, escrowCost, word(uint64(x.prize))))...)
	x.says(word(500_000), x.group(x.call(socAlice, nil, escrowCost, word(uint64(x.bare))))...)
	x.good(x.movesEscrow(77))
	if x.rel == 2 {
		for _, config := range marketConfigs() {
			x.dry(x.byWallet(x.shared(socOwner, escrowMove, config)))
		}
		x.placed(uint64(x.dao), escrowConfig("", uint64(x.escrow)), nil) // an escrow without a name joins nothing
		x.dry(x.escrowAnd(500_000, x.bare)...)
	}
}

// subsRandom runs random calls that stay on the ledger.
func subsRandom(x *akitaSubs, seed uint64) {
	r := socRandom(seed + 40)
	x.ready(uint64(x.dao))
	for n := range 150 {
		id, service := 1+r.Uint64N(rowPaused), r.Uint64N(serviceDraft+1)
		from := socPick(r, socAlice, socCarol)
		switch r.IntN(16) {
		case 0, 1, 2:
			x.try(x.group(x.about(socPick(r, socStranger, socCarol), id, subsTrigger))...)
		case 3:
			x.try(x.group(x.passesGate(socStranger), x.about(socStranger, id, subsGatedTrigger))...)
		case 4:
			x.try(x.group(x.about(socStranger, id, subsStreak))...)
		case 5:
			x.try(x.group(x.pay(socAlice, r.Uint64N(90_000)), x.own(id, subsDeposit))...)
		case 6:
			x.try(x.group(x.sends(x.coin, r.Uint64N(9_000)), x.own(id, subsDepositAsa))...)
		case 7:
			x.try(x.group(x.own(id, subsWithdraw, word(r.Uint64N(40_000))))...)
		case 8:
			x.try(x.group(x.serviceCall(max(service, 1), socPick(r, subsPause, subsUnpause)))...)
		case 9:
			x.try(x.subscribes(from, x.cost(from, 0, r.IntN(2) == 0)+socPick(r, uint64(5_000), 50_000, 100_000), service)...)
		case 10:
			x.try(x.subscribesAsa(from, x.cost(from, x.coin, false), x.coin, 5_000+r.Uint64N(5_000), socPick(r, 0, uint64(serviceCoin)))...)
		case 11:
			x.try(x.group(x.sharesWith(id, x.addrs[r.IntN(5)], x.addrs[r.IntN(5)]))...)
		case 12:
			if r.IntN(4) == 0 {
				x.try(x.group(x.own(id, subsUnsubscribe))...)
			}
		case 13:
			x.jump(r.Uint64N(1_500))
		case 14:
			x.set(x.dao, "subscription_fees", words(100_000, r.Uint64N(9_000), r.Uint64N(9_000)))
		case 15:
			x.try(x.group(x.call(socBob, []string{subsBlocked(x.addrs[socBob], x.addrs[socAlice])}, subsUnblock, x.addrs[socAlice][:]))...)
		}
		if n%50 == 49 {
			x.ready(uint64(x.dao))
		}
	}
}
