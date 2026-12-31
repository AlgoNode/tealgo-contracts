// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file LICENSE beside this one. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/delegator_contract/contract.py
// and helpers, github.com/ValarStaking/valar at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.
// Changed on 2026-12-26, 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package delegator is the DelegatorContract of Valar. A delegator stakes with
// the node of a validator for an agreed time. The contract holds the fees and
// hands them out. Its creator, a ValidatorAd, makes every call. The manual
// router keeps the order of checks of the original.
//
//tealgo:app extra=1
package delegator

import "tealgo/tx"

const result bytes = "\x15\x1f\x7c\x75"

// States. All that have the bit 0x10 are final.
const (
	created      bytes = "\x01"
	agreed       bytes = "\x02"
	paid         bytes = "\x03"
	submitted    bytes = "\x04"
	live         bytes = "\x05"
	notSubmitted bytes = "\x10"
	notConfirmed bytes = "\x11"
	overLimits   bytes = "\x12"
	withdrawn    bytes = "\x13"
	expired      bytes = "\x14"
	suspended    bytes = "\x15"
	cannotPay    bytes = "\x16"
)

// Positions in the general terms, a tuple of 96 bytes. Neither its length nor
// that of the other terms is checked, so each part is read from the bytes.
const (
	commission     uint64 = 0 // for the platform, in millionths
	feeRound       uint64 = 8 // thousandths of a unit for each round
	feeSetup       uint64 = 16
	feeAsset       uint64 = 24 // zero is algo
	partnerAddress uint64 = 32
	partnerRound   uint64 = 64
	partnerSetup   uint64 = 72
	roundsSetup    uint64 = 80
	roundsConfirm  uint64 = 88
)

// Positions in the terms about the balance of the beneficiary.
const (
	stakeMax     uint64 = 0
	breachesMax  uint64 = 8
	breachRounds uint64 = 16
	gates        uint64 = 24 // two assets with the least amounts
)

// Messages for the manager have 100 bytes.
const (
	msgSubmit       bytes = "Message from Valar: Node has been prepared for you to stake.                                        "
	msgNotSubmitted bytes = "Message from Valar: Node runner has unfortunately not prepared a node for you.                      "
	msgNotConfirmed bytes = "Message from Valar: You have not confirmed the node that was prepared for you.                      "
	msgExpired      bytes = "Message from Valar: Your contract to stake with a node runner has ended.                            "
	msgLimits       bytes = "Message from Valar: Your balance is outside the limits agreed with the node runner. Correct it!     "
	msgLimitsEnd    bytes = "Message from Valar: Your contract has ended because you breached the terms too many times.          "
	msgSuspended    bytes = "Message from Valar: The network has suspended your account from staking. You don't stake anymore.   "
	msgCannotPay    bytes = "Message from Valar: There is an issue with your payment to the node runner. You don't stake anymore."
	msgExpiry       bytes = "Message from Valar: Your contract to stake with a node runner is expiring. Consider extending it!   "
)

var (
	ErrAction    = errors.New("action")
	ErrCreator   = errors.New("creator only")
	ErrState     = errors.New("state")
	ErrManager   = errors.New("manager")
	ErrNotJoined = errors.New("not opted in")
	ErrReceiver  = errors.New("payment receiver")
	ErrAsset     = errors.New("payment asset")
	ErrAmount    = errors.New("payment amount")
)

var noticeboard = Global[uint64]("noticeboard_app_id")
var validatorAd = Global[uint64]("validator_ad_app_id")

// General terms.
var general = Global[bytes]("G")

// Fees for all rounds.
var fee = Global[uint64]("fee_operational")
var partnerFee = Global[uint64]("fee_operational_partner")

// Terms about the balance of the beneficiary.
var balances = Global[bytes]("B")

// The accounts come from the creation without a check of their length.
var manager = Global[bytes]("del_manager")
var beneficiary = Global[bytes]("del_beneficiary")
var roundStart = Global[uint64]("round_start")
var roundEnd = Global[uint64]("round_end")
var roundEnded = Global[uint64]("round_ended")
var dilution = Global[uint64]("vote_key_dilution")
var selectionKey = Global[bytes]("sel_key")
var voteKey = Global[bytes]("vote_key")
var proofKey = Global[bytes]("state_proof_key")
var state = Global[bytes]("state")

// Hash of the terms and conditions.
var conditions = Global[bytes]("tc_sha256")
var breaches = Global[uint64]("cnt_breach_del")
var lastBreach = Global[uint64]("round_breach_last")
var lastClaim = Global[uint64]("round_claim_last")
var lastReport = Global[uint64]("round_expiry_soon_last")

//tealgo:router
//tealgo:wire create NoOp contract_create(address,address,uint64)uint64
//tealgo:wire call NoOp contract_setup(byte[32],(uint64,uint64,uint64,uint64,address,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,(uint64,uint64)[2]),uint64)void
//tealgo:wire call NoOp contract_pay(txn)void
//tealgo:wire call NoOp keys_confirm(address)void
//tealgo:wire call NoOp keys_not_confirmed()(address,byte[100])
//tealgo:wire call NoOp keys_not_submitted()(address,byte[100])
//tealgo:wire call NoOp keys_submit((uint64,uint64,uint64,byte[32],byte[32],byte[64],address))((uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp breach_limits()(bool,(uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp breach_pay()(address,byte[100])
//tealgo:wire call NoOp breach_suspended()((uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp contract_claim()(uint64,uint64,uint64)
//tealgo:wire call NoOp contract_expired()((uint64,uint64,uint64),address,byte[100])
//tealgo:wire call NoOp contract_withdraw(address)(uint64,uint64,uint64)
//tealgo:wire call DeleteApplication contract_delete(address)(uint64,uint64)
//tealgo:wire call NoOp contract_report_expiry_soon(uint64,uint64)(address,byte[100])
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	if txn.NumAppArgs == 0 {
		return false
	}
	switch txn.ApplicationArgs[0] {
	case Selector("contract_create(address,address,uint64)uint64"):
		Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
		Assert(txn.ApplicationID == 0, "creation")
		answer(create())
	case Selector("contract_setup(byte[32],(uint64,uint64,uint64,uint64,address,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,(uint64,uint64)[2]),uint64)void"):
		called(tx.ActionNoOp)
		setup()
	case Selector("contract_pay(txn)void"):
		called(tx.ActionNoOp)
		pays(txn.GroupIndex - 1)
	case Selector("keys_confirm(address)void"):
		called(tx.ActionNoOp)
		confirm()
	case Selector("keys_not_confirmed()(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(notConfirmedInTime())
	case Selector("keys_not_submitted()(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(notSubmittedInTime())
	case Selector("keys_submit((uint64,uint64,uint64,byte[32],byte[32],byte[64],address))((uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(submit())
	case Selector("breach_limits()(bool,(uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachLimits())
	case Selector("breach_pay()(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachPay())
	case Selector("breach_suspended()((uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(breachSuspended())
	case Selector("contract_claim()(uint64,uint64,uint64)"):
		called(tx.ActionNoOp)
		from(live)
		answer(claim())
	case Selector("contract_expired()((uint64,uint64,uint64),address,byte[100])"):
		called(tx.ActionNoOp)
		answer(expire())
	case Selector("contract_withdraw(address)(uint64,uint64,uint64)"):
		called(tx.ActionNoOp)
		answer(withdraw())
	case Selector("contract_delete(address)(uint64,uint64)"):
		called(tx.ActionDeleteApplication)
		answer(closeOut())
	case Selector("contract_report_expiry_soon(uint64,uint64)(address,byte[100])"):
		called(tx.ActionNoOp)
		answer(reportExpiry())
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
	validatorAd = 0
	general = ZeroBytes(96)
	fee = 0
	partnerFee = 0
	balances = ZeroBytes(56)
	manager = ZeroBytes(32)
	beneficiary = ZeroBytes(32)
	roundStart = 0
	roundEnd = 0
	roundEnded = 0
	dilution = 0
	selectionKey = ZeroBytes(32)
	voteKey = ZeroBytes(32)
	proofKey = ZeroBytes(64)
	state = "\x00"
	conditions = ZeroBytes(32)
	breaches = 0
	lastBreach = 0
	lastClaim = 0
	lastReport = 0
}

// Terms.

func term(at uint64) uint64 { return ExtractUint64(general, at) }

func limit(at uint64) uint64 { return ExtractUint64(balances, at) }

func from(before bytes) {
	Assert(txn.Sender == app.Creator, ErrCreator)
	Assert(state == before, ErrState)
}

func notOver() { Assert(roundEnd > global.Round, "already expired") }

func end(how bytes) {
	state = how
	roundEnded = global.Round
}

func message(text bytes) bytes { return manager + text }

// feeFor is the fee for some rounds.
func feeFor(each, until, since uint64) uint64 { return each * (until - since) / 1000 }

// eligible reads both assets even if the stake is already too high.
func eligible() bool {
	stake, exists := AccountParam(AsAddress(beneficiary), AcctBalance)
	Assert(exists, "beneficiary without balance")
	good := stake <= limit(stakeMax)
	both := Extract(balances, gates, 32)
	for i := range 2 {
		if token := ExtractUint64(both, i*16); token != 0 {
			held, _ := Holding(AsAddress(beneficiary), token, AssetBalance)
			good = good && held >= ExtractUint64(both, i*16+8)
		}
	}
	return good
}

// eligibleForIncentives is also false for an account without a balance.
func eligibleForIncentives() bool {
	flag, _ := AccountParam(AsAddress(beneficiary), AcctIncentiveEligible)
	return flag
}

// Inner transactions cost nothing here. The caller pays all fees.

func send(token uint64, to address, amount uint64) {
	if token == 0 {
		itxn.Submit(itxn.Payment{Amount: amount, Receiver: to, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Amount: amount, Receiver: to, Asset: token, Fee: 0})
	}
}

func accepts(who address, token uint64) bool {
	_, joined := Holding(who, token, AssetBalance)
	if !joined {
		return false
	}
	frozen, _ := Holding(who, token, AssetFrozen)
	return !frozen
}

func addressOf(id uint64) address {
	who, exists := AppParam(id, AppAddress)
	Assert(exists, "application is missing")
	return who
}

// free is the balance above the minimum.
func free() uint64 {
	all, exists := AccountParam(app.Address, AcctBalance)
	Assert(exists, "no balance")
	least, _ := AccountParam(app.Address, AcctMinBalance)
	return all - least
}

func holds(token uint64) uint64 {
	held, joined := Holding(app.Address, token, AssetBalance)
	Assert(joined, ErrNotJoined)
	return held
}

// distribute pays the validator, the platform and the partner. Whoever cannot
// take the asset gets nothing, but the result does not show that.
func distribute(amount, forPartner uint64) bytes {
	token := term(feeAsset)
	ad := validatorAd
	board := noticeboard
	partner := AsAddress(Extract(general, partnerAddress, 32))
	platform := MulDiv(amount, term(commission), 1_000_000)
	validator := amount - platform
	if token != 0 {
		Assert(holds(token) >= amount+forPartner, "insufficient balance")
		frozen, _ := Holding(app.Address, token, AssetFrozen)
		Assert(!frozen, "frozen")
		if accepts(addressOf(ad), token) {
			send(token, addressOf(ad), validator)
		}
		if accepts(addressOf(board), token) {
			send(token, addressOf(board), platform)
		}
		if partner != Zero() && accepts(partner, token) {
			send(token, partner, forPartner)
		}
	} else {
		Assert(free() >= amount+forPartner, "insufficient algo")
		send(0, addressOf(ad), validator)
		send(0, addressOf(board), platform)
		if partner != Zero() && Balance(partner) >= global.MinBalance {
			send(0, partner, forPartner)
		}
	}
	return Itob(validator) + Itob(platform) + Itob(token)
}

// giveBack returns fees to the manager if its account can take them.
func giveBack(token, amount uint64) {
	to := AsAddress(manager)
	if token != 0 {
		if accepts(to, token) {
			if held, _ := Holding(to, token, AssetBalance); held >= amount {
				send(token, to, amount)
			}
		}
	} else if Balance(to) >= global.MinBalance {
		send(0, to, amount)
	}
}

// Methods.

func create() bytes {
	owner := txn.ApplicationArgs[1]
	who := txn.ApplicationArgs[2]
	noticeboard = Btoi(txn.ApplicationArgs[3])
	validatorAd = app.CallerID
	manager = owner
	beneficiary = who
	state = created
	return Itob(app.ID)
}

func setup() {
	hash := txn.ApplicationArgs[1]
	terms := txn.ApplicationArgs[2]
	limits := txn.ApplicationArgs[3]
	rounds := Btoi(txn.ApplicationArgs[4])
	from(created)
	conditions = hash
	general = terms
	balances = limits
	now := global.Round
	roundStart = now
	until := now + rounds
	roundEnd = until
	lastClaim = now
	fee = feeFor(term(feeRound), until, now)
	partnerFee = feeFor(term(partnerRound), until, now)
	if token := term(feeAsset); token != 0 {
		send(token, app.Address, 0)
	}
	state = agreed
}

// pays checks the payment right before this call.
func pays(at uint64) {
	from(agreed)
	cost := term(feeSetup) + fee + (term(partnerSetup) + partnerFee)
	if Group(at).TypeEnum == tx.KindPayment {
		Assert(Group(at).Receiver == app.Address, ErrReceiver)
		Assert(term(feeAsset) == 0, ErrAsset)
		Assert(Group(at).Amount == cost, ErrAmount)
	} else {
		Assert(Group(at).TypeEnum == tx.KindAssetTransfer, "payment or transfer")
		Assert(Group(at).AssetReceiver == app.Address, ErrReceiver)
		Assert(term(feeAsset) == Group(at).XferAsset, ErrAsset)
		Assert(Group(at).AssetAmount == cost, ErrAmount)
	}
	Assert(eligible(), "not eligible")
	state = paid
}

func submit() bytes {
	info := txn.ApplicationArgs[1]
	from(paid)
	Assert(Extract(info, 152, 32) == beneficiary, "key beneficiary")
	Assert(ExtractUint64(info, 0) == roundStart, "first round")
	Assert(ExtractUint64(info, 8) == roundEnd, "last round")
	dilution = ExtractUint64(info, 16)
	voteKey = Extract(info, 24, 32)
	selectionKey = Extract(info, 56, 32)
	proofKey = Extract(info, 88, 64)
	Assert(global.Round <= roundStart+term(roundsSetup), "submitted too late")
	paidOut := distribute(term(feeSetup), term(partnerSetup))
	state = submitted
	return paidOut + message(msgSubmit)
}

func notSubmittedInTime() bytes {
	from(paid)
	Assert(global.Round > roundStart+term(roundsSetup), "still time to submit")
	token := term(feeAsset)
	giveBack(token, term(feeSetup)+fee+(term(partnerSetup)+partnerFee))
	end(notSubmitted)
	return message(msgNotSubmitted)
}

func confirmUntil() uint64 { return roundStart + term(roundsSetup) + term(roundsConfirm) }

func confirm() {
	given := txn.ApplicationArgs[1]
	from(submitted)
	Assert(manager == given, ErrManager)
	Assert(global.Round <= confirmUntil(), "confirmed too late")
	Assert(eligibleForIncentives(), "not registered for incentives")
	lastBreach = global.Round
	breaches = 0
	state = live
}

func notConfirmedInTime() bytes {
	from(submitted)
	Assert(global.Round > confirmUntil(), "still time to confirm")
	token := term(feeAsset)
	giveBack(token, fee+partnerFee)
	end(notConfirmed)
	return message(msgNotConfirmed)
}

// claim pays for the rounds since the last claim.
func claim() bytes {
	since := lastClaim
	Assert(since < global.Round, "already claimed")
	until := earlier()
	paidOut := distribute(feeFor(term(feeRound), until, since), feeFor(term(partnerRound), until, since))
	lastClaim = until
	return paidOut
}

// earlier is the current round or the last one of the contract.
func earlier() uint64 {
	return min(roundEnd, global.Round)
}

func breachLimits() bytes {
	from(live)
	notOver()
	Assert(lastBreach+limit(breachRounds) < global.Round, "too early after the last breach")
	Assert(!eligible(), "still eligible")
	count := breaches + 1
	breaches = count
	lastBreach = global.Round
	paidOut := claim()
	if limit(breachesMax) <= count {
		end(overLimits)
		return "\x80" + paidOut + message(msgLimitsEnd)
	}
	return "\x00" + paidOut + message(msgLimits)
}

// breachPay ends a contract whose asset is frozen or was taken away.
func breachPay() bytes {
	Assert(txn.Sender == app.Creator, ErrCreator)
	now := state
	Assert(now == live || now == submitted || now == paid, ErrState)
	token := term(feeAsset)
	Assert(token != 0, "algo cannot be frozen")
	each := term(feeRound)
	partnerEach := term(partnerRound)
	first := term(feeSetup)
	partnerFirst := term(partnerSetup)
	frozen, joined := Holding(app.Address, token, AssetFrozen)
	Assert(joined, ErrNotJoined)
	if !frozen {
		due := 0
		if now == live {
			until := earlier()
			since := lastClaim
			due = feeFor(each, until, since) + feeFor(partnerEach, until, since)
		} else {
			if now == submitted {
				first = 0
				partnerFirst = 0
			}
			due = fee + first + (partnerFee + partnerFirst)
		}
		Assert(due > holds(token), "enough funds")
	}
	end(cannotPay)
	return message(msgCannotPay)
}

func breachSuspended() bytes {
	from(live)
	notOver()
	Assert(!eligibleForIncentives(), "not suspended")
	paidOut := claim()
	end(suspended)
	return paidOut + message(msgSuspended)
}

func expire() bytes {
	from(live)
	Assert(roundEnd <= global.Round, "not yet expired")
	paidOut := claim()
	end(expired)
	return paidOut + message(msgExpired)
}

func withdraw() bytes {
	given := txn.ApplicationArgs[1]
	from(live)
	Assert(manager == given, ErrManager)
	notOver()
	paidOut := claim()
	end(withdrawn)
	return paidOut
}

// closeOut gives everything that is left to the manager.
func closeOut() bytes {
	given := txn.ApplicationArgs[1]
	Assert(txn.Sender == app.Creator, ErrCreator)
	Assert(BytesAnd(state, notSubmitted) == notSubmitted, "not ended")
	Assert(manager == given, ErrManager)
	token := term(feeAsset)
	left := 0
	if token == 0 {
		left = free()
		send(0, AsAddress(manager), left)
	} else {
		left = holds(token)
		to := AsAddress(manager)
		itxn.Submit(itxn.AssetTransfer{AssetCloseTo: to, Receiver: to, Amount: left, Asset: token, Fee: 0})
	}
	last := AsAddress(manager)
	itxn.Submit(itxn.Payment{CloseRemainderTo: last, Amount: 0, Receiver: last, Fee: 0})
	return Itob(left) + Itob(token)
}

func reportExpiry() bytes {
	before := Btoi(txn.ApplicationArgs[1])
	period := Btoi(txn.ApplicationArgs[2])
	from(live)
	Assert(global.Round+before >= roundEnd, "too soon to report")
	notOver()
	Assert(global.Round >= lastReport+period, "too soon to report again")
	lastReport = global.Round
	return message(msgExpiry)
}

//tealgo:clear
func Clear() bool { return true }
