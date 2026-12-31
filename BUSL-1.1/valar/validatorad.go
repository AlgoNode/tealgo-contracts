// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file LICENSE beside this one. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/validator_ad/contract.py
// and helpers, github.com/ValarStaking/valar at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.
// Changed on 2026-12-26, 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package validatorad is the ValidatorAd of Valar. A validator offers its node
// on terms. For each delegator the contract creates a DelegatorContract from a
// program in its box and then talks to it. Its creator, the Noticeboard, makes
// every call. The manual router keeps the order of checks of the original.
//
//tealgo:app extra=1
package validatorad

import "tealgo/tx"

const result bytes = "\x15\x1f\x7c\x75"

// clearProgram is the clear program of each DelegatorContract. The AVM wants
// the same version as in the approval program, which is in the box.
const clearProgram = Template[bytes]("CLEAR")

// States.
const (
	created  bytes = "\x01"
	loading  bytes = "\x02"
	loaded   bytes = "\x03"
	agreed   bytes = "\x04"
	ready    bytes = "\x05"
	notReady bytes = "\x06"
	notLive  bytes = "\x07"
)

// The template box and the first part of the box name of an asset.
const (
	template bytes = "d"
	assetBox bytes = "asa_"
)

const seats uint64 = 14 // contracts at the same time

// Positions in the terms. All numbers have eight bytes.
const (
	roundsSetup   uint64 = 0
	roundsConfirm uint64 = 8
	roundsLeast   uint64 = 16
	roundsMost    uint64 = 24
	roundLast     uint64 = 32
)

const (
	priceCommission uint64 = 0
	priceLeast      uint64 = 8  // for each round
	priceVariable   uint64 = 16 // for each round and stake
	priceSetup      uint64 = 24
	priceAsset      uint64 = 32
)

const (
	stakeMost   uint64 = 0
	stakeGratis uint64 = 8 // in millionths
)

var (
	ErrAction     = errors.New("action")
	ErrState      = errors.New("state")
	ErrOwner      = errors.New("owner")
	ErrManager    = errors.New("manager")
	ErrBalance    = errors.New("no balance")
	ErrActive     = errors.New("active contracts")
	ErrNoTemplate = errors.New("no template")
	ErrReceiver   = errors.New("payment receiver")
	ErrAsset      = errors.New("unknown asset")
	ErrContract   = errors.New("unknown contract")
)

var noticeboard = Global[uint64]("noticeboard_app_id")
var conditions = Global[bytes]("tc_sha256")

// Terms about time, price, stake, assets to hold and warnings.
var times = Global[bytes]("T")
var prices = Global[bytes]("P")
var stakes = Global[bytes]("S")
var gating = Global[bytes]("G")
var warnings = Global[bytes]("W")

// The accounts come without a check of their length.
var owner = Global[bytes]("val_owner")
var manager = Global[bytes]("val_manager")
var info = Global[bytes]("V")
var state = Global[bytes]("state")
var active = Global[uint64]("cnt_del")
var mostActive = Global[uint64]("cnt_del_max")

// The application IDs of the active contracts, zero is a free seat.
var contracts = Global[bytes]("del_app_list")
var earned = Global[uint64]("total_algo_earned")
var generated = Global[uint64]("total_algo_fees_generated")
var tokens = Global[uint64]("cnt_asa")

//tealgo:router
//tealgo:wire create NoOp ad_create(address)uint64
//tealgo:wire call NoOp ad_config(address,address,bool,uint64)void
//tealgo:wire call DeleteApplication ad_delete(address)void
//tealgo:wire call NoOp ad_ready(address,bool)void
//tealgo:wire call NoOp ad_self_disclose(address,(byte[30],byte[60],byte[2],uint64,byte[20]))void
//tealgo:wire call NoOp ad_terms(address,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),pay)void
//tealgo:wire call NoOp ad_income(address,uint64)uint64
//tealgo:wire call NoOp ad_asa_close(address,uint64)void
//tealgo:wire call NoOp template_load_init(address,uint64,pay)void
//tealgo:wire call NoOp template_load_data(address,uint64,byte[])void
//tealgo:wire call NoOp template_load_end(address)void
//tealgo:wire call NoOp contract_create(address,address,uint64,uint64,address,(uint64,uint64),pay,txn)uint64
//tealgo:wire call NoOp keys_confirm(address,application)void
//tealgo:wire call NoOp keys_not_confirmed(application)(address,byte[100])
//tealgo:wire call NoOp keys_not_submitted(application)(address,byte[100])
//tealgo:wire call NoOp keys_submit(address,application,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))(address,byte[100])
//tealgo:wire call NoOp breach_limits(application)(bool,(uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp breach_pay(application)(address,byte[100])
//tealgo:wire call NoOp breach_suspended(application)((uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp contract_claim(application)(uint64,uint64,uint64)
//tealgo:wire call NoOp contract_expired(application)(address,byte[100])
//tealgo:wire call NoOp contract_withdraw(address,application)void
//tealgo:wire call NoOp contract_delete(address,application)(uint64,uint64)
//tealgo:wire call NoOp contract_report_expiry_soon(uint64,uint64,application)(address,byte[100])
//tealgo:wire call NoOp gas()void
//tealgo:wire call NoOp get_validator_asa(uint64)(uint64,uint64)
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	if txn.NumAppArgs == 0 {
		return false
	}
	switch txn.ApplicationArgs[0] {
	case Selector("ad_create(address)uint64"):
		Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
		Assert(txn.ApplicationID == 0, "creation")
		answer(create())
	case Selector("ad_config(address,address,bool,uint64)void"):
		called(tx.ActionNoOp)
		configure()
	case Selector("ad_delete(address)void"):
		called(tx.ActionDeleteApplication)
		remove()
	case Selector("ad_ready(address,bool)void"):
		called(tx.ActionNoOp)
		setReady()
	case Selector("ad_self_disclose(address,(byte[30],byte[60],byte[2],uint64,byte[20]))void"):
		called(tx.ActionNoOp)
		disclose()
	case Selector("ad_terms(address,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),pay)void"):
		called(tx.ActionNoOp)
		terms()
	case Selector("ad_income(address,uint64)uint64"):
		called(tx.ActionNoOp)
		answer(income())
	case Selector("ad_asa_close(address,uint64)void"):
		called(tx.ActionNoOp)
		closeAsset()
	case Selector("template_load_init(address,uint64,pay)void"):
		called(tx.ActionNoOp)
		beginTemplate()
	case Selector("template_load_data(address,uint64,byte[])void"):
		called(tx.ActionNoOp)
		loadTemplate()
	case Selector("template_load_end(address)void"):
		called(tx.ActionNoOp)
		endTemplate()
	case Selector("contract_create(address,address,uint64,uint64,address,(uint64,uint64),pay,txn)uint64"):
		called(tx.ActionNoOp)
		answer(createContract())
	case Selector("keys_confirm(address,application)void"):
		called(tx.ActionNoOp)
		confirmKeys()
	case Selector("keys_not_confirmed(application)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(notConfirmed())
	case Selector("keys_not_submitted(application)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(notSubmitted())
	case Selector("keys_submit(address,application,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(submitKeys())
	case Selector("breach_limits(application)(bool,(uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachLimits())
	case Selector("breach_pay(application)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachPay())
	case Selector("breach_suspended(application)((uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachSuspended())
	case Selector("contract_claim(application)(uint64,uint64,uint64)"):
		called(tx.ActionNoOp)
		answer(claim())
	case Selector("contract_expired(application)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(expired())
	case Selector("contract_withdraw(address,application)void"):
		called(tx.ActionNoOp)
		withdraw()
	case Selector("contract_delete(address,application)(uint64,uint64)"):
		called(tx.ActionNoOp)
		answer(deleteContract())
	case Selector("contract_report_expiry_soon(uint64,uint64,application)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(reportExpiry())
	case Selector("gas()void"):
		called(tx.ActionNoOp)
	case Selector("get_validator_asa(uint64)(uint64,uint64)"):
		called(tx.ActionNoOp)
		answer(record(assetBox + Itob(Btoi(txn.ApplicationArgs[1]))))
	default:
		return false
	}
	return true
}

func called(action uint64) {
	Assert(txn.OnCompletion == action, ErrAction)
	Assert(txn.ApplicationID != 0, "no application")
}

func answer(data bytes) { Log(result + data) }

// initialize also runs for a creation that the router then refuses.
func initialize() {
	noticeboard = 0
	conditions = ZeroBytes(32)
	times = ZeroBytes(40)
	prices = ZeroBytes(40)
	stakes = ZeroBytes(16)
	gating = ZeroBytes(32)
	warnings = ZeroBytes(16)
	owner = ZeroBytes(32)
	manager = ZeroBytes(32)
	info = ZeroBytes(120)
	state = "\x00"
	active = 0
	mostActive = 0
	contracts = ZeroBytes(112)
	earned = 0
	generated = 0
	tokens = 0
}

func number(data bytes, at uint64) uint64 { return ExtractUint64(data, at) }

func byCreator() { Assert(txn.Sender == app.Creator, "creator only") }

func byOwner(who bytes) {
	byCreator()
	Assert(owner == who, ErrOwner)
}

func in(now bytes) { Assert(state == now, ErrState) }

func least() uint64 {
	n, exists := AccountParam(app.Address, AcctMinBalance)
	Assert(exists, ErrBalance)
	return n
}

// deposit is the place of a payment before this call.
func deposit(back uint64) uint64 {
	at := txn.GroupIndex - back
	Assert(Group(at).TypeEnum == tx.KindPayment, "payment")
	return at
}

func paid(at, amount uint64) {
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	Assert(Group(at).Amount == amount, "payment amount")
}

// The validator's own calls.

func create() bytes {
	who := txn.ApplicationArgs[1]
	noticeboard = app.CallerID
	owner = who
	state = created
	return Itob(app.ID)
}

func configure() {
	who := txn.ApplicationArgs[1]
	next := txn.ApplicationArgs[2]
	live := txn.ApplicationArgs[3]
	most := Btoi(txn.ApplicationArgs[4])
	byCreator()
	now := state
	Assert(now != created && now != loading && now != loaded, "without terms")
	Assert(owner == who, ErrOwner)
	manager = next
	Assert(most <= seats, "too many contracts")
	mostActive = most
	if GetBit(live, 0) == 1 {
		state = notReady
	} else {
		state = notLive
	}
}

func remove() {
	byOwner(txn.ApplicationArgs[1])
	Assert(active == 0, ErrActive)
	Assert(tokens == 0, "assets remain")
	Assert(free() == 0, "algo remains")
	Assert(BoxDelete(template), ErrNoTemplate)
	last := AsAddress(owner)
	itxn.Submit(itxn.Payment{CloseRemainderTo: last, Amount: 0, Receiver: last, Fee: 0})
}

func free() uint64 {
	all, exists := AccountParam(app.Address, AcctBalance)
	Assert(exists, ErrBalance)
	return all - least()
}

func setReady() {
	who := txn.ApplicationArgs[1]
	on := txn.ApplicationArgs[2]
	byCreator()
	now := state
	Assert(now == ready || now == notReady, ErrState)
	Assert(manager == who, ErrManager)
	if GetBit(on, 0) == 1 {
		state = ready
	} else {
		state = notReady
	}
}

func disclose() {
	who := txn.ApplicationArgs[1]
	about := txn.ApplicationArgs[2]
	byOwner(who)
	info = about
}

func terms() {
	who := txn.ApplicationArgs[1]
	hash := txn.ApplicationArgs[2]
	time := txn.ApplicationArgs[3]
	price := txn.ApplicationArgs[4]
	stake := txn.ApplicationArgs[5]
	gates := txn.ApplicationArgs[6]
	warning := txn.ApplicationArgs[7]
	at := deposit(1)
	byOwner(who)
	before := least()
	shortest := number(time, roundsLeast)
	Assert(number(time, roundsSetup)+number(time, roundsConfirm) < shortest, "duration below setup")
	Assert(shortest <= number(time, roundsMost), "duration limits")
	Assert(number(stake, stakeGratis) <= 1_000_000, "gratis stake")
	Assert(number(time, roundLast) > global.Round, "already over")
	conditions = hash
	times = time
	prices = price
	stakes = stake
	gating = gates
	warnings = warning
	if token := number(price, priceAsset); token != 0 {
		name := assetBox + Itob(token)
		if _, known := BoxLen(name); !known {
			itxn.Submit(itxn.AssetTransfer{Amount: 0, Receiver: app.Address, Asset: token, Fee: 0})
			BoxPut(name, ZeroBytes(16))
			tokens++
		}
	}
	paid(at, least()-before)
	if state == loaded {
		state = agreed
	}
}

func income() bytes {
	who := txn.ApplicationArgs[1]
	token := Btoi(txn.ApplicationArgs[2])
	byOwner(who)
	amount := 0
	if token != 0 {
		held, joined := Holding(app.Address, token, AssetBalance)
		Assert(joined, "not opted in")
		amount = held
		itxn.Submit(itxn.AssetTransfer{Amount: amount, Receiver: AsAddress(who), Asset: token, Fee: 0})
	} else {
		amount = free()
		itxn.Submit(itxn.Payment{Amount: amount, Receiver: AsAddress(who), Fee: 0})
	}
	return Itob(amount)
}

func closeAsset() {
	who := txn.ApplicationArgs[1]
	token := Btoi(txn.ApplicationArgs[2])
	byOwner(who)
	Assert(active == 0, ErrActive)
	name := assetBox + Itob(token)
	_, known := BoxLen(name)
	Assert(known, ErrAsset)
	_ = BoxDelete(name)
	tokens--
	to := AsAddress(who)
	itxn.Submit(itxn.AssetTransfer{AssetCloseTo: to, Amount: 0, Receiver: to, Asset: token, Fee: 0})
}

// The program of the contracts comes in pieces.

func beginTemplate() {
	who := txn.ApplicationArgs[1]
	size := Btoi(txn.ApplicationArgs[2])
	at := deposit(1)
	byOwner(who)
	before := least()
	in(created)
	Assert(BoxCreate(template, size), "template exists")
	state = loading
	paid(at, least()-before)
}

func loadTemplate() {
	who := txn.ApplicationArgs[1]
	offset := Btoi(txn.ApplicationArgs[2])
	text := txn.ApplicationArgs[3]
	data := text[2:]
	byOwner(who)
	in(loading)
	BoxReplace(template, offset, data)
}

func endTemplate() {
	byOwner(txn.ApplicationArgs[1])
	in(loading)
	state = loaded
}

// Contracts with delegators.

func addressOf(id uint64) address {
	who, exists := AppParam(id, AppAddress)
	Assert(exists, "application is missing")
	return who
}

// returned is the result in the last log of a call, without its prefix.
func returned(last bytes) bytes {
	data := last[4:]
	Assert(Extract(last, 0, 4) == result, "no result")
	return data
}

// share is a part of a number in millionths, rounded down.
func share(n, part uint64) uint64 { return MulDiv(n, part, 1_000_000) }

// begin creates the application of a contract from the template.
func begin(delegator, beneficiary bytes) uint64 {
	size, exists := BoxLen(template)
	Assert(exists, ErrNoTemplate)
	first := min(size, 4096)
	head := BoxExtract(template, 0, first)
	rest := BoxExtract(template, first, size-first)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ExtraProgramPages: 1, GlobalNumByteSlice: 9, GlobalNumUint: 12,
		ClearStateProgram: clearProgram, ApprovalProgramPages: []bytes{head, rest},
		ApplicationArgs: []bytes{Selector("contract_create(address,address,uint64)uint64"), delegator, beneficiary,
			Itob(noticeboard)}})
	return Btoi(returned(InnerField(0, LastLog)))
}

// general makes the general terms of a contract. Parts for the partner come on
// top of the fees.
func general(stake uint64, partner, commissions bytes) bytes {
	each := max(share(number(prices, priceVariable), stake/1_000_000), number(prices, priceLeast))
	first := number(prices, priceSetup)
	partnerEach := 0
	partnerFirst := 0
	if partner != AddressBytes(Zero()) {
		partnerEach = share(number(commissions, 8), each)
		partnerFirst = share(number(commissions, 0), first)
	}
	price := prices
	own := Extract(price, priceCommission, 8) + Itob(each) + Itob(first) + Extract(price, priceAsset, 8)
	wait := Extract(times, roundsSetup, 16)
	all := own + partner
	return all + Itob(partnerEach) + Itob(partnerFirst) + wait
}

// limits makes the terms about the balance of the beneficiary.
func limits(stake uint64) bytes {
	most := number(stakes, stakeMost)
	Assert(stake <= most, "stake too high")
	given := min(share(stake, number(stakes, stakeGratis))+stake, most)
	return Itob(given) + Extract(warnings, 0, 16) + Extract(gating, 0, 32)
}

func createContract() bytes {
	delegator := txn.ApplicationArgs[1]
	beneficiary := txn.ApplicationArgs[2]
	rounds := Btoi(txn.ApplicationArgs[3])
	stake := Btoi(txn.ApplicationArgs[4])
	partner := txn.ApplicationArgs[5]
	commissions := txn.ApplicationArgs[6]
	at := deposit(2)
	fees := txn.GroupIndex - 1
	byCreator()
	in(ready)
	before := least()
	id := begin(delegator, beneficiary)
	fund := global.MinBalance + global.AssetOptInMinBalance
	contract := addressOf(id)
	itxn.Submit(itxn.Payment{Amount: fund, Receiver: contract, Fee: 0})
	Assert(number(times, roundsLeast) <= rounds, "too short")
	Assert(rounds <= number(times, roundsMost), "too long")
	Assert(number(times, roundLast) >= global.Round+rounds, "ends too late")
	fee := general(stake, partner, commissions)
	balance := limits(stake)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: id,
		ApplicationArgs: []bytes{Selector("contract_setup(byte[32],(uint64,uint64,uint64,uint64,address,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,(uint64,uint64)[2]),uint64)void"),
			conditions, fee, balance, Itob(rounds)}})
	// The fees go on to the contract.
	if Group(fees).TypeEnum == tx.KindPayment {
		Assert(Group(fees).Receiver == app.Address, ErrReceiver)
		InnerBegin(pay)
		InnerFee(0)
		InnerSet(Amount, Group(fees).Amount)
		InnerSet(Receiver, contract)
	} else {
		Assert(Group(fees).TypeEnum == tx.KindAssetTransfer, "payment or transfer")
		Assert(Group(fees).AssetReceiver == app.Address, ErrReceiver)
		InnerBegin(axfer)
		InnerFee(0)
		InnerSet(AssetReceiver, contract)
		InnerSet(AssetAmount, Group(fees).AssetAmount)
		InnerSet(XferAsset, Group(fees).XferAsset)
	}
	InnerNext(appl)
	InnerFee(0)
	InnerSet(ApplicationID, id)
	InnerAppend(ApplicationArgs, Selector("contract_pay(txn)void"))
	InnerSubmit()
	add(id)
	Assert(active <= mostActive, "all seats taken")
	paid(at, least()-before+fund)
	return Itob(id)
}

// seat is the place of an application, or seats if it has none.
func seat(id uint64) uint64 {
	for i := range seats {
		if number(contracts, 8*i) == id {
			return i
		}
	}
	return seats
}

func add(id uint64) {
	at := seat(0)
	Assert(at < seats, "no free seat")
	contracts = Replace(contracts, 8*at, Itob(id))
	active++
}

func leave(id uint64) {
	contracts = Replace(contracts, 8*seat(id), Itob(0))
	active--
}

// named is an entry of the array of this call.
func named(at uint64) uint64 { return txn.Applications[at] }

// listed is the contract that the call names. It has to have a seat.
func listed(arg uint64) uint64 {
	id := named(Btoi(txn.ApplicationArgs[arg]))
	byCreator()
	Assert(seat(id) < seats, ErrContract)
	return id
}

// ask calls a method without arguments and returns its result.
func ask(id uint64, method bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: id, ApplicationArgs: []bytes{method}})
	return returned(InnerField(0, LastLog))
}

// tell is the same with one argument. It returns the last log as it is.
func tell(id, action uint64, method, arg bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, OnCompletion: action, ApplicationID: id,
		ApplicationArgs: []bytes{method, arg}})
	return InnerField(0, LastLog)
}

func record(name bytes) bytes {
	entry, exists := BoxGet(name)
	Assert(exists, ErrAsset)
	return entry
}

// mark adds what a contract has paid to the totals.
func mark(paidOut bytes) {
	if token := number(paidOut, 16); token != 0 {
		name := assetBox + Itob(token)
		BoxPut(name, Replace(record(name), 0, Itob(number(record(name), 0)+number(paidOut, 0))))
		BoxPut(name, Replace(record(name), 8, Itob(number(record(name), 8)+number(paidOut, 8))))
	} else {
		earned += number(paidOut, 0)
		generated += number(paidOut, 8)
	}
}

func confirmKeys() {
	who := txn.ApplicationArgs[1]
	_ = tell(listed(2), tx.ActionNoOp, Selector("keys_confirm(address)void"), who)
}

func notConfirmed() bytes {
	id := listed(1)
	got := ask(id, Selector("keys_not_confirmed()(address,byte[100])"))
	leave(id)
	return Extract(got, 0, 132)
}

func notSubmitted() bytes {
	id := listed(1)
	got := ask(id, Selector("keys_not_submitted()(address,byte[100])"))
	leave(id)
	return Extract(got, 0, 132)
}

func submitKeys() bytes {
	who := txn.ApplicationArgs[1]
	at := Btoi(txn.ApplicationArgs[2])
	id := named(at)
	keys := txn.ApplicationArgs[3]
	byCreator()
	Assert(seat(id) < seats, ErrContract)
	Assert(manager == who, ErrManager)
	got := returned(tell(id, tx.ActionNoOp, Selector("keys_submit((uint64,uint64,uint64,byte[32],byte[32],byte[64],address))((uint64,uint64,uint64),address,byte[100])"), keys))
	mark(Extract(got, 0, 24))
	return Extract(got, 24, 132)
}

func breachLimits() bytes {
	id := listed(1)
	got := ask(id, Selector("breach_limits()(bool,(uint64,uint64,uint64),address,byte[100])"))
	mark(Extract(got, 1, 24))
	if GetBit(got, 0) == 1 {
		leave(id)
	}
	return got
}

func breachPay() bytes {
	id := listed(1)
	got := ask(id, Selector("breach_pay()(address,byte[100])"))
	leave(id)
	return got
}

func breachSuspended() bytes {
	id := listed(1)
	got := ask(id, Selector("breach_suspended()((uint64,uint64,uint64),address,byte[100])"))
	mark(Extract(got, 0, 24))
	leave(id)
	return got
}

func claim() bytes {
	got := ask(listed(1), Selector("contract_claim()(uint64,uint64,uint64)"))
	mark(got)
	return got
}

func expired() bytes {
	id := listed(1)
	got := ask(id, Selector("contract_expired()((uint64,uint64,uint64),address,byte[100])"))
	mark(Extract(got, 0, 24))
	leave(id)
	return Extract(got, 24, 132)
}

func withdraw() {
	who := txn.ApplicationArgs[1]
	id := listed(2)
	mark(returned(tell(id, tx.ActionNoOp, Selector("contract_withdraw(address)(uint64,uint64,uint64)"), who)))
	leave(id)
}

// deleteContract also takes contracts that have no seat any more. What the ad
// had to hold for the application goes to the delegator.
func deleteContract() bytes {
	who := txn.ApplicationArgs[1]
	id := named(Btoi(txn.ApplicationArgs[2]))
	byCreator()
	before := least()
	got := returned(tell(id, tx.ActionDeleteApplication, Selector("contract_delete(address)(uint64,uint64)"), who))
	itxn.Submit(itxn.Payment{Amount: before - least(), Receiver: AsAddress(who), Fee: 0})
	return got
}

func reportExpiry() bytes {
	before := Btoi(txn.ApplicationArgs[1])
	period := Btoi(txn.ApplicationArgs[2])
	id := named(Btoi(txn.ApplicationArgs[3]))
	byCreator()
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: id,
		ApplicationArgs: []bytes{Selector("contract_report_expiry_soon(uint64,uint64)(address,byte[100])"),
			Itob(before), Itob(period)}})
	return returned(InnerField(0, LastLog))
}

//tealgo:clear
func Clear() bool { return true }
