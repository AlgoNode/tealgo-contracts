// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file LICENSE beside this one. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/noticeboard/contract.py
// and helpers, github.com/ValarStaking/valar at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.
// Changed on 2026-12-26, 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package noticeboard is the Noticeboard of Valar. Validators offer their nodes
// here, delegators choose one, and the platform sets the rules. The contract
// creates a ValidatorAd for each offer from a program in its box and passes all
// calls on. The manual router keeps the order of checks of the original.
//
//tealgo:app global=2,9 extra=1
package noticeboard

import "tealgo/tx"

const result bytes = "\x15\x1f\x7c\x75"

// clearProgram is the clear program of each ValidatorAd. The AVM wants the same
// version as in the approval program, which is in the box.
const clearProgram = Template[bytes]("CLEAR")

// States.
const (
	deployed  bytes = "\x01"
	ready     bytes = "\x02"
	suspended bytes = "\x03"
	retired   bytes = "\x04"
)

// Boxes: two programs, assets, partners, and users under their address.
const (
	adTemplate       bytes = "v"
	contractTemplate bytes = "d"
	assetBox         bytes = "asset_"
	partnerBox       bytes = "partner_"
)

// Each kind of user has a list with a number, a first and a last address.
const (
	validator  bytes  = "val_"
	delegator  bytes  = "del_"
	validators bytes  = "dll__val"
	delegators bytes  = "dll__del"
	listFirst  uint64 = 8
	listLast   uint64 = 40
)

// Positions in the box of a user: role, name of the list, neighbors in it, 110
// applications and their number.
const (
	userList   uint64 = 4
	userBefore uint64 = 12
	userAfter  uint64 = 44
	userApps   uint64 = 76
	userCount  uint64 = 956
)

// Positions in the fees of the platform.
const (
	commissionLeast uint64 = 0
	validatorFee    uint64 = 8
	delegatorFee    uint64 = 16
	adFee           uint64 = 24
	contractFee     uint64 = 32
)

const most uint64 = 1_000_000 // commission in millionths

var (
	ErrAction     = errors.New("action")
	ErrRole       = errors.New("role")
	ErrRetired    = errors.New("retired")
	ErrBalance    = errors.New("no balance")
	ErrNotJoined  = errors.New("not opted in")
	ErrReceiver   = errors.New("payment receiver")
	ErrTemplate   = errors.New("template name")
	ErrNoTemplate = errors.New("no template")
	ErrCommission = errors.New("commission too high")
	ErrContracts  = errors.New("too many contracts")
	ErrConditions = errors.New("other conditions")
)

var manager = Global[bytes]("pla_manager")
var assetManager = Global[bytes]("asset_config_manager")

// Hash of the terms and conditions.
var conditions = Global[bytes]("tc_sha256")
var prices = Global[bytes]("noticeboard_fees")
var timing = Global[bytes]("noticeboard_terms_timing")
var limits = Global[bytes]("noticeboard_terms_node")
var state = Global[bytes]("state")
var older = Global[uint64]("app_id_old")
var newer = Global[uint64]("app_id_new")

//tealgo:router
//tealgo:wire create NoOp noticeboard_deploy(uint64)uint64
//tealgo:wire call NoOp noticeboard_suspend()void
//tealgo:wire call NoOp noticeboard_migrate(uint64)void
//tealgo:wire call NoOp noticeboard_set(account,account,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64),(uint64,uint64,uint64))void
//tealgo:wire call NoOp noticeboard_key_reg((uint64,uint64,uint64,byte[32],byte[32],byte[64],address),pay)void
//tealgo:wire call NoOp noticeboard_optin_asa(asset,pay)void
//tealgo:wire call NoOp noticeboard_config_asset(uint64,(bool,uint64,uint64,uint64),pay)void
//tealgo:wire call NoOp noticeboard_income(uint64)void
//tealgo:wire call NoOp template_load_init(byte,uint64)void
//tealgo:wire call NoOp template_load_data(byte,uint64,byte[])void
//tealgo:wire call NoOp partner_config(address,(uint64,uint64),bool,pay)void
//tealgo:wire call NoOp gas()void
//tealgo:wire call NoOp user_create(byte[4],pay)void
//tealgo:wire call NoOp user_delete()void
//tealgo:wire call NoOp ad_create(uint64,pay)uint64
//tealgo:wire call NoOp ad_config(application,uint64,address,bool,uint64)void
//tealgo:wire call NoOp ad_delete(application,uint64)void
//tealgo:wire call NoOp ad_ready(address,application,uint64,bool)void
//tealgo:wire call NoOp ad_self_disclose(application,uint64,(byte[30],byte[60],byte[2],uint64,byte[20]))void
//tealgo:wire call NoOp ad_terms(application,uint64,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),uint64,pay)void
//tealgo:wire call NoOp ad_income(application,uint64,uint64)uint64
//tealgo:wire call NoOp ad_asa_close(application,uint64,uint64)void
//tealgo:wire call NoOp contract_create(address,uint64,uint64,address,application,uint64,uint64,byte[32],address,pay,txn)uint64
//tealgo:wire call NoOp keys_confirm(application,uint64,address,application,uint64)void
//tealgo:wire call NoOp keys_not_confirmed(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp keys_not_submitted(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp keys_submit(address,application,uint64,address,application,uint64,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))void
//tealgo:wire call NoOp breach_limits(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp breach_pay(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp breach_suspended(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp contract_claim(address,application,uint64,address,application,uint64)(uint64,uint64,uint64)
//tealgo:wire call NoOp contract_expired(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp contract_withdraw(application,uint64,address,application,uint64)void
//tealgo:wire call NoOp contract_delete(application,uint64,address,application,uint64)(uint64,uint64)
//tealgo:wire call NoOp contract_report_expiry_soon(address,application,uint64,address,application,uint64)void
//tealgo:wire call NoOp get_noticeboard_asset(uint64)(bool,uint64,uint64,uint64)
//tealgo:wire call NoOp get_noticeboard_user(address)(byte[4],byte[8],address,address,uint64[110],uint64)
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	if txn.NumAppArgs == 0 {
		return false
	}
	switch txn.ApplicationArgs[0] {
	case Selector("noticeboard_deploy(uint64)uint64"):
		Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
		Assert(txn.ApplicationID == 0, "creation")
		answer(deploy())
	case Selector("noticeboard_suspend()void"):
		called()
		suspend()
	case Selector("noticeboard_migrate(uint64)void"):
		called()
		migrate()
	case Selector("noticeboard_set(account,account,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64),(uint64,uint64,uint64))void"):
		called()
		configure()
	case Selector("noticeboard_key_reg((uint64,uint64,uint64,byte[32],byte[32],byte[64],address),pay)void"):
		called()
		register()
	case Selector("noticeboard_optin_asa(asset,pay)void"):
		called()
		join()
	case Selector("noticeboard_config_asset(uint64,(bool,uint64,uint64,uint64),pay)void"):
		called()
		configureAsset()
	case Selector("noticeboard_income(uint64)void"):
		called()
		income()
	case Selector("template_load_init(byte,uint64)void"):
		called()
		beginTemplate()
	case Selector("template_load_data(byte,uint64,byte[])void"):
		called()
		loadTemplate()
	case Selector("partner_config(address,(uint64,uint64),bool,pay)void"):
		called()
		configurePartner()
	case Selector("gas()void"):
		called()
	case Selector("user_create(byte[4],pay)void"):
		called()
		createUser()
	case Selector("user_delete()void"):
		called()
		deleteUser()
	case Selector("ad_create(uint64,pay)uint64"):
		called()
		answer(createAd())
	case Selector("ad_config(application,uint64,address,bool,uint64)void"):
		called()
		configureAd()
	case Selector("ad_delete(application,uint64)void"):
		called()
		deleteAd()
	case Selector("ad_ready(address,application,uint64,bool)void"):
		called()
		setReady()
	case Selector("ad_self_disclose(application,uint64,(byte[30],byte[60],byte[2],uint64,byte[20]))void"):
		called()
		disclose()
	case Selector("ad_terms(application,uint64,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),uint64,pay)void"):
		called()
		setTerms()
	case Selector("ad_income(application,uint64,uint64)uint64"):
		called()
		answer(adIncome())
	case Selector("ad_asa_close(application,uint64,uint64)void"):
		called()
		closeAsset()
	case Selector("contract_create(address,uint64,uint64,address,application,uint64,uint64,byte[32],address,pay,txn)uint64"):
		called()
		answer(createContract())
	case Selector("keys_confirm(application,uint64,address,application,uint64)void"):
		called()
		confirmKeys()
	case Selector("keys_not_confirmed(address,application,uint64,address,application,uint64)void"):
		called()
		notConfirmed()
	case Selector("keys_not_submitted(address,application,uint64,address,application,uint64)void"):
		called()
		notSubmitted()
	case Selector("keys_submit(address,application,uint64,address,application,uint64,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))void"):
		called()
		submitKeys()
	case Selector("breach_limits(address,application,uint64,address,application,uint64)void"):
		called()
		breachLimits()
	case Selector("breach_pay(address,application,uint64,address,application,uint64)void"):
		called()
		breachPay()
	case Selector("breach_suspended(address,application,uint64,address,application,uint64)void"):
		called()
		breachSuspended()
	case Selector("contract_claim(address,application,uint64,address,application,uint64)(uint64,uint64,uint64)"):
		called()
		answer(claim())
	case Selector("contract_expired(address,application,uint64,address,application,uint64)void"):
		called()
		expire()
	case Selector("contract_withdraw(application,uint64,address,application,uint64)void"):
		called()
		withdraw()
	case Selector("contract_delete(application,uint64,address,application,uint64)(uint64,uint64)"):
		called()
		answer(deleteContract())
	case Selector("contract_report_expiry_soon(address,application,uint64,address,application,uint64)void"):
		called()
		reportExpiry()
	case Selector("get_noticeboard_asset(uint64)(bool,uint64,uint64,uint64)"):
		called()
		answer(box(assetBox + Itob(Btoi(txn.ApplicationArgs[1]))))
	case Selector("get_noticeboard_user(address)(byte[4],byte[8],address,address,uint64[110],uint64)"):
		called()
		answer(box(txn.ApplicationArgs[1]))
	default:
		return false
	}
	return true
}

func called() {
	Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
	Assert(txn.ApplicationID != 0, "no application")
}

func answer(data bytes) { Log(result + data) }

// initialize also runs for a creation that the router then refuses.
func initialize() {
	manager = ZeroBytes(32)
	assetManager = ZeroBytes(32)
	conditions = ZeroBytes(32)
	prices = ZeroBytes(40)
	timing = ZeroBytes(32)
	limits = ZeroBytes(24)
	state = "\x00"
	older = 0
	newer = 0
	GPut(validators, ZeroBytes(72))
	GPut(delegators, ZeroBytes(72))
}

func number(data bytes, at uint64) uint64 { return ExtractUint64(data, at) }

func in(now bytes) { Assert(state == now, "state") }

func byManager() { Assert(AddressBytes(txn.Sender) == manager, "manager only") }

func byManagerOrCreator() {
	Assert(AddressBytes(txn.Sender) == manager || txn.Sender == app.Creator, "manager or creator only")
}

func byEitherManager() {
	Assert(AddressBytes(txn.Sender) == manager || AddressBytes(txn.Sender) == assetManager, "managers only")
}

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

func toHere(at uint64) { Assert(Group(at).Receiver == app.Address, ErrReceiver) }

func paid(at, amount uint64) { Assert(Group(at).Amount == amount, "payment amount") }

func box(name bytes) bytes {
	data, exists := BoxGet(name)
	Assert(exists, "no such box")
	return data
}

// The platform.

func deploy() bytes {
	older = Btoi(txn.ApplicationArgs[1])
	manager = AddressBytes(app.Creator)
	assetManager = AddressBytes(app.Creator)
	state = deployed
	return Itob(app.ID)
}

func suspend() {
	in(ready)
	byManagerOrCreator()
	state = suspended
}

func migrate() {
	next := Btoi(txn.ApplicationArgs[1])
	in(suspended)
	byManagerOrCreator()
	newer = next
	state = retired
}

func configure() {
	leader := txn.Accounts[Btoi(txn.ApplicationArgs[1])]
	second := txn.Accounts[Btoi(txn.ApplicationArgs[2])]
	hash := txn.ApplicationArgs[3]
	price := txn.ApplicationArgs[4]
	time := txn.ApplicationArgs[5]
	limit := txn.ApplicationArgs[6]
	Assert(state != retired, ErrRetired)
	byManagerOrCreator()
	manager = AddressBytes(leader)
	assetManager = AddressBytes(second)
	conditions = hash
	Assert(number(price, commissionLeast) <= most, ErrCommission)
	prices = price
	timing = time
	contracts := number(limit, 16)
	Assert(contracts <= 14, ErrContracts)
	Assert(contracts >= 1, "no contracts")
	limits = limit
	state = ready
}

func register() {
	info := txn.ApplicationArgs[1]
	at := deposit(1)
	byManager()
	toHere(at)
	itxn.Submit(itxn.KeyRegistration{Fee: Group(at).Amount, VotePK: Extract(info, 24, 32),
		SelectionPK: Extract(info, 56, 32), VoteFirst: number(info, 0), VoteLast: number(info, 8),
		VoteKeyDilution: number(info, 16), StateProofPK: Extract(info, 88, 64)})
}

func join() {
	token := txn.Assets[Btoi(txn.ApplicationArgs[1])]
	at := deposit(1)
	byEitherManager()
	toHere(at)
	paid(at, global.AssetOptInMinBalance)
	itxn.Submit(itxn.AssetTransfer{Amount: 0, Receiver: app.Address, Asset: token, Fee: 0})
}

func configureAsset() {
	token := Btoi(txn.ApplicationArgs[1])
	info := txn.ApplicationArgs[2]
	at := deposit(1)
	byEitherManager()
	Assert(state != retired, ErrRetired)
	before := least()
	if token != 0 {
		_, joined := Holding(app.Address, token, AssetBalance)
		Assert(joined, ErrNotJoined)
	}
	BoxPut(assetBox+Itob(token), info)
	now := least()
	toHere(at)
	paid(at, now-before)
}

func income() {
	token := Btoi(txn.ApplicationArgs[1])
	byManager()
	if token != 0 {
		held, joined := Holding(app.Address, token, AssetBalance)
		Assert(joined, ErrNotJoined)
		itxn.Submit(itxn.AssetTransfer{Amount: held, Receiver: AsAddress(manager), Asset: token, Fee: 0})
	} else {
		all, exists := AccountParam(app.Address, AcctBalance)
		Assert(exists, ErrBalance)
		itxn.Submit(itxn.Payment{Amount: all - least(), Receiver: AsAddress(manager), Fee: 0})
	}
}

// The programs of the other contracts come in pieces.

func beginTemplate() {
	name := txn.ApplicationArgs[1]
	size := Btoi(txn.ApplicationArgs[2])
	byManager()
	in(deployed)
	Assert(name == adTemplate || name == contractTemplate, ErrTemplate)
	Assert(BoxCreate(name, size), "template exists")
}

func loadTemplate() {
	name := txn.ApplicationArgs[1]
	offset := Btoi(txn.ApplicationArgs[2])
	text := txn.ApplicationArgs[3]
	data := text[2:]
	byManager()
	in(deployed)
	Assert(name == adTemplate || name == contractTemplate, ErrTemplate)
	BoxReplace(name, offset, data)
}

func configurePartner() {
	who := txn.ApplicationArgs[1]
	commissions := txn.ApplicationArgs[2]
	remove := txn.ApplicationArgs[3]
	at := deposit(1)
	byManager()
	Assert(state != retired, ErrRetired)
	if GetBit(remove, 0) == 0 {
		before := least()
		BoxPut(partnerBox+who, commissions)
		now := least()
		toHere(at)
		paid(at, now-before)
	} else {
		Assert(BoxDelete(partnerBox+who), "unknown partner")
	}
}

// Users.

func list(name bytes) bytes {
	data, exists := GLookup[bytes](name)
	Assert(exists, "no list")
	return data
}

func setList(name bytes, at uint64, part bytes) { GPut(name, Replace(list(name), at, part)) }

func setUser(who bytes, at uint64, part bytes) { BoxPut(who, Replace(box(who), at, part)) }

func createUser() {
	role := txn.ApplicationArgs[1]
	at := deposit(1)
	in(ready)
	before := least()
	who := AddressBytes(txn.Sender)
	_, known := BoxLen(who)
	Assert(!known, "user exists")
	fee := 0
	name := validators
	if role == validator {
		fee = number(prices, validatorFee)
	} else {
		Assert(role == delegator, ErrRole)
		fee = number(prices, delegatorFee)
		name = delegators
	}
	none := ZeroBytes(32)
	last := none
	if Extract(list(name), listFirst, 32) == none {
		setList(name, listFirst, who)
		setList(name, listLast, who)
	} else {
		last = Extract(list(name), listLast, 32)
		setList(name, listLast, who)
		setUser(last, userAfter, who)
	}
	setList(name, 0, Itob(number(list(name), 0)+1))
	BoxPut(who, role+name+last+none+ZeroBytes(888))
	now := least()
	toHere(at)
	paid(at, now-before+fee)
}

func deleteUser() {
	before := least()
	who := AddressBytes(txn.Sender)
	user := box(who)
	last := Extract(user, userBefore, 32)
	next := Extract(user, userAfter, 32)
	Assert(number(user, userCount) == 0, "active contracts")
	name := Extract(user, userList, 8)
	none := ZeroBytes(32)
	if last == none {
		setList(name, listFirst, next)
		if next == none {
			setList(name, listLast, none)
		} else {
			setUser(next, userBefore, none)
		}
	} else if next == none {
		setList(name, listLast, last)
		setUser(last, userAfter, none)
	} else {
		setUser(last, userAfter, next)
		setUser(next, userBefore, last)
	}
	setList(name, 0, Itob(number(list(name), 0)-1))
	_ = BoxDelete(who)
	itxn.Submit(itxn.Payment{Amount: before - least(), Receiver: txn.Sender, Fee: 0})
}

func hasRole(who, role bytes) { Assert(Extract(box(who), 0, 4) == role, ErrRole) }

// apps is the list of applications of a user, each with eight bytes.
func apps(who bytes) bytes { return Extract(box(who), userApps, 880) }

func entry(who bytes, at uint64) bytes {
	return Extract(apps(who), at*8, 8)
}

// belongs checks the role of a user and one of its applications.
func belongs(who bytes, id, at uint64, role bytes) {
	hasRole(who, role)
	Assert(entry(who, at) == Itob(id), "application of another user")
}

func store(who, id bytes, at uint64) {
	Assert(Btoi(entry(who, at)) == 0, "place taken")
	setUser(who, userApps, Replace(apps(who), at*8, id))
	setUser(who, userCount, Itob(number(box(who), userCount)+1))
}

func forget(who bytes, at uint64) {
	setUser(who, userApps, Replace(apps(who), at*8, Itob(0)))
	setUser(who, userCount, Itob(number(box(who), userCount)-1))
}

// Ads of validators.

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

func createAd() bytes {
	at := Btoi(txn.ApplicationArgs[1])
	payment := deposit(1)
	in(ready)
	owner := AddressBytes(txn.Sender)
	hasRole(owner, validator)
	before := least()
	size, exists := BoxLen(adTemplate)
	Assert(exists, ErrNoTemplate)
	first := min(size, 4096)
	head := BoxExtract(adTemplate, 0, first)
	rest := BoxExtract(adTemplate, first, size-first)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ExtraProgramPages: 1, GlobalNumByteSlice: 11, GlobalNumUint: 6,
		ClearStateProgram: clearProgram, ApprovalProgramPages: []bytes{head, rest},
		ApplicationArgs: []bytes{Selector("ad_create(address)uint64"), owner}})
	id := returned(InnerField(0, LastLog))
	ad := Btoi(id)
	store(owner, id, at)
	fund := global.MinBalance
	itxn.Submit(itxn.Payment{Amount: fund, Receiver: addressOf(ad), Fee: 0})
	toHere(payment)
	now := least()
	paid(payment, number(prices, adFee)+(now-before)+fund)
	return id
}

// named is an application of the array of this call.
func named(arg uint64) uint64 {
	return txn.Applications[Btoi(txn.ApplicationArgs[arg])]
}

func own(ad, at uint64) { belongs(AddressBytes(txn.Sender), ad, at, validator) }

func configureAd() {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	second := txn.ApplicationArgs[3]
	live := txn.ApplicationArgs[4]
	contracts := Btoi(txn.ApplicationArgs[5])
	own(ad, at)
	Assert(number(limits, 16) >= contracts, ErrContracts)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("ad_config(address,address,bool,uint64)void"), AddressBytes(txn.Sender),
			second, live, Itob(contracts)}})
}

func deleteAd() {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	own(ad, at)
	before := least()
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad, OnCompletion: tx.ActionDeleteApplication,
		ApplicationArgs: []bytes{Selector("ad_delete(address)void"), AddressBytes(txn.Sender)}})
	forget(AddressBytes(txn.Sender), at)
	itxn.Submit(itxn.Payment{Amount: before - least(), Receiver: txn.Sender, Fee: 0})
}

// setReady is for the manager of an ad, whom the ad knows.
func setReady() {
	owner := txn.ApplicationArgs[1]
	ad := named(2)
	at := Btoi(txn.ApplicationArgs[3])
	on := txn.ApplicationArgs[4]
	belongs(owner, ad, at, validator)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("ad_ready(address,bool)void"), AddressBytes(txn.Sender), on}})
}

func disclose() {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	about := txn.ApplicationArgs[3]
	in(ready)
	own(ad, at)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("ad_self_disclose(address,(byte[30],byte[60],byte[2],uint64,byte[20]))void"),
			AddressBytes(txn.Sender), about}})
}

// checkPrice compares a price with the limits of the platform for its asset.
func checkPrice(price bytes) {
	commission := number(price, 0)
	Assert(commission <= most, ErrCommission)
	Assert(number(prices, commissionLeast) <= commission, "commission too low")
	info := box(assetBox + Itob(number(price, 32)))
	Assert(GetBit(info, 0) == 1, "asset not allowed")
	Assert(number(price, 8) >= number(info, 1), "least fee too low")
	Assert(number(price, 16) >= number(info, 9), "variable fee too low")
	Assert(number(price, 24) >= number(info, 17), "setup fee too low")
}

// setTerms also copies the program of the contracts into a new ad.
func setTerms() {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	hash := txn.ApplicationArgs[3]
	time := txn.ApplicationArgs[4]
	price := txn.ApplicationArgs[5]
	stake := txn.ApplicationArgs[6]
	gates := txn.ApplicationArgs[7]
	warning := txn.ApplicationArgs[8]
	storage := Btoi(txn.ApplicationArgs[9])
	payment := deposit(1)
	in(ready)
	own(ad, at)
	Assert(conditions == hash, ErrConditions)
	Assert(number(time, 16) >= number(timing, 0), "too short")
	Assert(number(time, 24) <= number(timing, 8), "too long")
	checkPrice(price)
	largest := number(stake, 0)
	Assert(number(limits, 0) >= largest, "stake too high")
	Assert(number(limits, 8) <= largest, "stake too low")
	now, exists := OtherGlobal[bytes](ad, "state")
	Assert(exists, "ad without state")
	if now == deployed {
		copyTemplate(ad, storage)
	}
	toHere(payment)
	itxn.Submit(
		itxn.Payment{Fee: 0, Receiver: addressOf(ad), Amount: Group(payment).Amount - storage},
		itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
			ApplicationArgs: []bytes{Selector("ad_terms(address,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),pay)void"),
				AddressBytes(txn.Sender), hash, time, price, stake, gates, warning}},
	)
}

func copyTemplate(ad, storage uint64) {
	size, exists := BoxLen(contractTemplate)
	Assert(exists, ErrNoTemplate)
	itxn.Submit(
		itxn.Payment{Fee: 0, Receiver: addressOf(ad), Amount: storage},
		itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
			ApplicationArgs: []bytes{Selector("template_load_init(address,uint64,pay)void"), AddressBytes(txn.Sender), Itob(size)}},
	)
	// The last piece is shorter, or empty.
	for i := range size/1024 + 1 {
		length := min(size-i*1024, 1024)
		data := BoxExtract(contractTemplate, i*1024, length)
		itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
			ApplicationArgs: []bytes{Selector("template_load_data(address,uint64,byte[])void"),
				AddressBytes(txn.Sender), Itob(i * 1024), Extract(Itob(length), 6, 2) + data}})
	}
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("template_load_end(address)void"), AddressBytes(txn.Sender)}})
}

func adIncome() bytes {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	token := Btoi(txn.ApplicationArgs[3])
	own(ad, at)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("ad_income(address,uint64)uint64"), AddressBytes(txn.Sender), Itob(token)}})
	return returned(InnerField(0, LastLog))
}

func closeAsset() {
	ad := named(1)
	at := Btoi(txn.ApplicationArgs[2])
	token := Btoi(txn.ApplicationArgs[3])
	own(ad, at)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("ad_asa_close(address,uint64)void"), AddressBytes(txn.Sender),
			Itob(token)}})
}

// Contracts of delegators.

func createContract() bytes {
	beneficiary := txn.ApplicationArgs[1]
	rounds := Btoi(txn.ApplicationArgs[2])
	stake := Btoi(txn.ApplicationArgs[3])
	owner := txn.ApplicationArgs[4]
	ad := named(5)
	at := Btoi(txn.ApplicationArgs[6])
	place := Btoi(txn.ApplicationArgs[7])
	hash := txn.ApplicationArgs[8]
	partner := txn.ApplicationArgs[9]
	payment := deposit(2)
	fees := txn.GroupIndex - 1
	in(ready)
	who := AddressBytes(txn.Sender)
	hasRole(who, delegator)
	belongs(owner, ad, at, validator)
	Assert(conditions == hash, ErrConditions)
	theirs, _ := OtherGlobal[bytes](ad, "tc_sha256")
	Assert(theirs == conditions, "ad with other conditions")
	toHere(payment)
	to := addressOf(ad)
	rest := Group(payment).Amount - number(prices, contractFee)
	kind := Group(fees).TypeEnum
	if kind == tx.KindPayment {
		toHere(fees)
	} else {
		Assert(kind == tx.KindAssetTransfer, "payment or transfer")
		Assert(Group(fees).AssetReceiver == app.Address, ErrReceiver)
	}
	commissions, known := BoxGet(partnerBox + partner)
	if !known {
		partner = ZeroBytes(32)
		commissions = ZeroBytes(16)
	}
	InnerBegin(pay)
	InnerFee(0)
	InnerSet(Amount, rest)
	InnerSet(Receiver, to)
	if kind == tx.KindPayment {
		InnerNext(pay)
		InnerFee(0)
		InnerSet(Amount, Group(fees).Amount)
		InnerSet(Receiver, to)
	} else {
		InnerNext(axfer)
		InnerFee(0)
		InnerSet(AssetReceiver, to)
		InnerSet(AssetAmount, Group(fees).AssetAmount)
		InnerSet(XferAsset, Group(fees).XferAsset)
	}
	InnerNext(appl)
	InnerFee(0)
	InnerSet(ApplicationID, ad)
	InnerAppend(ApplicationArgs, Selector("contract_create(address,address,uint64,uint64,address,(uint64,uint64),pay,txn)uint64"))
	InnerAppend(ApplicationArgs, who)
	InnerAppend(ApplicationArgs, beneficiary)
	InnerAppend(ApplicationArgs, Itob(rounds))
	InnerAppend(ApplicationArgs, Itob(stake))
	InnerAppend(ApplicationArgs, partner)
	InnerAppend(ApplicationArgs, commissions)
	InnerSubmit()
	id := returned(InnerField(2, LastLog))
	store(who, id, place)
	return id
}

// both checks the owners of a contract and of an ad. The arguments from the
// given one on are the contract, its place, the owner of the ad, the ad and its
// place. It returns the contract, its place and the ad.
func both(who bytes, from uint64) (uint64, uint64, uint64) {
	contract := named(from)
	at := Btoi(txn.ApplicationArgs[from+1])
	owner := txn.ApplicationArgs[from+2]
	ad := named(from + 3)
	place := Btoi(txn.ApplicationArgs[from+4])
	belongs(who, contract, at, delegator)
	belongs(owner, ad, place, validator)
	return contract, at, ad
}

// forward passes a call on that names only the contract. The first argument is
// the delegator.
func forward(method bytes) bytes {
	contract, _, ad := both(txn.ApplicationArgs[1], 2)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{method, "\x01"}, Applications: []uint64{contract}})
	return returned(InnerField(0, LastLog))
}

// notify sends a text to the account in front of it. An account without the
// least balance gets none.
func notify(message bytes) {
	who := AsAddress(Extract(message, 0, 32))
	text := Extract(message, 32, 100)
	if Balance(who) >= global.MinBalance {
		itxn.Submit(itxn.Payment{Fee: 0, Note: text, Amount: 0, Receiver: who})
	}
}

func confirmKeys() {
	who := AddressBytes(txn.Sender)
	contract, _, ad := both(who, 1)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("keys_confirm(address,application)void"), who, "\x01"},
		Applications:    []uint64{contract}})
}

func notConfirmed() { notify(forward(Selector("keys_not_confirmed(application)(address,byte[100])"))) }

func notSubmitted() { notify(forward(Selector("keys_not_submitted(application)(address,byte[100])"))) }

func submitKeys() {
	who := txn.ApplicationArgs[1]
	contract := named(2)
	at := Btoi(txn.ApplicationArgs[3])
	owner := txn.ApplicationArgs[4]
	ad := named(5)
	place := Btoi(txn.ApplicationArgs[6])
	keys := txn.ApplicationArgs[7]
	belongs(who, contract, at, delegator)
	belongs(owner, ad, place, validator)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("keys_submit(address,application,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))(address,byte[100])"),
			AddressBytes(txn.Sender), "\x01", keys}, Applications: []uint64{contract}})
	notify(returned(InnerField(0, LastLog)))
}

func breachLimits() {
	got := forward(Selector("breach_limits(application)(bool,(uint64,uint64,uint64),address,byte[100])"))
	notify(Extract(got, 25, 132))
}

func breachPay() { notify(forward(Selector("breach_pay(application)(address,byte[100])"))) }

func breachSuspended() {
	got := forward(Selector("breach_suspended(application)((uint64,uint64,uint64),address,byte[100])"))
	notify(Extract(got, 24, 132))
}

func claim() bytes { return forward(Selector("contract_claim(application)(uint64,uint64,uint64)")) }

func expire() { notify(forward(Selector("contract_expired(application)(address,byte[100])"))) }

func withdraw() {
	who := AddressBytes(txn.Sender)
	contract, _, ad := both(who, 1)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("contract_withdraw(address,application)void"), who, "\x01"},
		Applications:    []uint64{contract}})
}

func deleteContract() bytes {
	who := AddressBytes(txn.Sender)
	contract, at, ad := both(who, 1)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("contract_delete(address,application)(uint64,uint64)"), who, "\x01"},
		Applications:    []uint64{contract}})
	got := returned(InnerField(0, LastLog))
	forget(who, at)
	return got
}

func reportExpiry() {
	contract, _, ad := both(txn.ApplicationArgs[1], 2)
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: ad,
		ApplicationArgs: []bytes{Selector("contract_report_expiry_soon(uint64,uint64,application)(address,byte[100])"),
			Itob(number(timing, 16)), Itob(number(timing, 24)), "\x01"}, Applications: []uint64{contract}})
	notify(returned(InnerField(0, LastLog)))
}

//tealgo:clear
func Clear() bool { return true }
