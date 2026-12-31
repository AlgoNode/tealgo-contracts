// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882 (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-28 and 2026-12-29: rewritten in TealGo.

// Package council is the DAO of Akita. Who has staked both of its assets can
// propose a list of actions, pays for it, and votes. An action that passes
// changes the smart wallet of the DAO or a field of its own state.
//
//tealgo:package
package council

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/ledger"

var Version = Global[bytes]("version")
var Phase = Global[bytes]("initialized")
var Wallet = Global[uint64]("wallet")
var Limit = Global[uint64]("proposal_action_limit")
var Policy = Global[bytes]("content_policy")
var Impact = Global[uint64]("min_rewards_impact")
var Apps = Global[bytes]("aal")
var Social = Global[bytes]("sal")
var Plugins = Global[bytes]("pal")
var Others = Global[bytes]("oal")
var WalletFees = Global[bytes]("wallet_fees")
var SocialFees = Global[bytes]("social_fees")
var StakingFees = Global[bytes]("staking_fees")
var SubscriptionFees = Global[bytes]("subscription_fees")
var NFTFees = Global[bytes]("nft_fees")
var SwapFees = Global[bytes]("swap_fees")
var Assets = Global[bytes]("akita_assets")
var Splits = Global[bytes]("revenue_splits")
var NextID = Global[uint64]("proposal_id")

// The rules for proposals with an action of a kind: five numbers.
var RulesUpgrade = Global[bytes]("upgrade_app_ps")
var RulesAdd = Global[bytes]("add_plugin_ps")
var RulesUnlease = Global[bytes]("remove_execute_plugin_ps")
var RulesRemove = Global[bytes]("remove_plugin_ps")
var RulesAllow = Global[bytes]("add_allowance_ps")
var RulesForbid = Global[bytes]("remove_allowance_ps")
var RulesEscrow = Global[bytes]("new_escrow_ps")
var RulesLock = Global[bytes]("toggle_escrow_lock_ps")
var RulesFields = Global[bytes]("update_fields_ps")

// The first letters of the boxes.
const (
	proposals  bytes = "l" // by the number of a proposal
	votes      bytes = "v" // by a proposal and a voter: the vote and its power
	rules      bytes = "p" // the rules of a plugin, by its application and escrow
	executions bytes = "x" // the proposal and the action, by a lease
)

// The phases. In a new DAO its creator decides, and pays from the second on.
const (
	Fresh   bytes = "\x00"
	Partial bytes = "\x01"
	Full    bytes = "\x02"
)

// The state of a proposal.
const (
	draft    bytes = "\x00"
	voting   bytes = "\x14"
	rejected bytes = "\x1e"
	approved bytes = "\x28"
	executed bytes = "\x32"
)

// The votes.
const (
	yes     bytes = "\x0a"
	no      bytes = "\x14"
	abstain bytes = "\x1e"
)

// The kinds of actions.
const (
	upgrade    = 10
	add        = 20
	addNamed   = 21
	execute    = 30
	unlease    = 31
	remove     = 40
	unname     = 41
	allow      = 50
	forbid     = 60
	newEscrow  = 70
	toggleLock = 71
	fields     = 80
	newWallet  = 90
)

// The places in the box of a proposal. Before them stand its state and the
// content identifier. The actions are the last.
const (
	counts  = 37
	creator = 61
	opened  = 93
	created = 101
	paid    = 109
	list    = 117 // of the place of the actions
)

// The places in what a proposal costs. The first is the sum to pay.
const (
	deposit    = 8
	fee        = 16
	power      = 24
	duration   = 32
	quorum     = 40
	acceptance = 48
)

const whole = 100_000 // all, as a percentage

const (
	forbidden  = "ERR:FORB"
	badPhase   = "ERR:INIT"
	badState   = "ERR:IPST"
	noProposal = "ERR:NPRP"
	badPayment = "ERR:IPAY"
	badAction  = "ERR:IACT"
	tooEarly   = "ERR:VDUR"
)

// Common runs the methods that both revisions have.
func Common(selector bytes) {
	switch selector {
	case Selector("partiallyInitialize()void"):
		common.Check(txn.Sender == app.Creator, forbidden)
		if common.Revision == 2 {
			common.Check(Phase == Fresh, badPhase)
		}
		Phase = Partial
	case Selector("initialize()void"):
		common.Check(txn.Sender == app.Creator, forbidden)
		Phase = Full
	case Selector("newProposal(pay,byte[36],(uint8,byte[])[])uint64"):
		propose(arg.Payment(1), arg.Fixed(1, 36), actions(2))
	case Selector("editProposal(uint64,byte[36],(uint8,byte[])[])void"):
		edit(arg.Number(1), arg.Fixed(2, 36), actions(3))
	case Selector("editProposalWithPayment(pay,uint64,byte[36],(uint8,byte[])[])void"):
		editPaid(arg.Payment(1), arg.Number(1), arg.Fixed(2, 36), actions(3))
	case Selector("deleteProposal(uint64)void"):
		withdraw(arg.Word(1))
	case Selector("submitProposal(uint64)void"):
		submit(arg.Word(1))
	case Selector("voteProposal(pay,uint64,uint8)void"):
		vote(arg.Payment(1), arg.Word(1), arg.Fixed(2, 1))
	case Selector("finalizeProposal(uint64)void"):
		finalize(arg.Word(1))
	case Selector("executeProposal(uint64)void"):
		executeAll(arg.Word(1))
	case Selector("deleteProposalVotes(uint64,address[])void"):
		dropVotes(arg.Word(1), arg.Records(2, 32))
	case Selector("setupCost()uint64"):
		arg.Return(Itob(SetupCost()))
	case Selector("proposalCost((uint8,byte[])[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		arg.Return(cost(actions(1)))
	case Selector("getProposal(uint64)(uint8,byte[36],(uint64,uint64,uint64),address,uint64,uint64,uint64,(uint8,byte[])[])"):
		box := proposals + arg.Word(1)
		common.Check(common.Exists(box), noProposal)
		arg.Return(common.Read(box))
	case Selector("mustGetExecution(byte[32])(uint64,uint64)"):
		box := executions + arg.Fixed(1, 32)
		common.Check(common.Exists(box), "ERR:NEXK")
		arg.Return(common.Read(box))
	case Selector("opUp()void"):
	default:
		panic("unknown method")
	}
}

// Update is only for the plugin that updates the contracts, with the account of
// the wallet.
func Update(text bytes) {
	common.Check(txn.Sender == dao.Home(Wallet), "ERR:NDAO")
	common.Check(ExtractUint64(Plugins, 16) == app.CallerID, "ERR:IUPG")
	Version = text
}

// call sends a method with one argument to an application.
func call(id uint64, selector bytes, first bytes) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{selector, first}, Fee: 0})
}

func callTwo(id uint64, selector bytes, first bytes, second bytes) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{selector, first, second}, Fee: 0})
}

func askTwo(id uint64, selector bytes, first bytes, second bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{selector, first, second}, Fee: 0})
	return inner.Answer(InnerField(0, LastLog))
}

// SetupCost is what the factory of wallets takes for one.
func SetupCost() uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: ExtractUint64(Apps, 88), ApplicationArgs: []bytes{Selector("cost()uint64")}, Fee: 0})
	sum := inner.Answer(InnerField(0, LastLog))
	Assert(len(sum) == 8, "length of the result")
	return Btoi(sum)
}

// actions is an argument (uint8,byte[])[]. The first revision does not look at
// its form.
func actions(n uint64) bytes {
	all := txn.ApplicationArgs[n]
	if common.Revision == 2 {
		body := all[2:]
		next := ExtractUint16(all, 0) * 2
		for i := range ExtractUint16(all, 0) {
			Assert(ExtractUint16(body, i*2) == next, "place of an action")
			Assert(ExtractUint16(body, next+1) == 3, "place of its data")
			next += 5 + ExtractUint16(body, next+3)
		}
		Assert(next+2 == len(all), "length of the actions")
	}
	return all
}

// part is a member of a list whose members have a length of their own.
func part(all bytes, i uint64) bytes {
	body := all[2:]
	end := len(body)
	if i+1 != ExtractUint16(all, 0) {
		end = ExtractUint16(body, i*2+2)
	}
	return body[ExtractUint16(body, i*2):end]
}

// dataOf is the data of an action.
func dataOf(action bytes) bytes { return action[ExtractUint16(action, 1):][2:] }

// cost is what a proposal costs, and the rules for it: the strictest of all its
// actions.
func cost(all bytes) bytes {
	count := ExtractUint16(all, 0)
	body := all[2:]
	size, at := 0, 0
	if count != 0 {
		size = count * 7
		at = ExtractUint16(body, 0)
	}
	last := count * 2
	for next := 2; next < last+2; next += 2 { // where the place of the next one stands
		end := len(body)
		if next != last {
			end = ExtractUint16(body, next)
		}
		action := body[at:end]
		size += len(action) - ExtractUint16(action, 1) - 2
		at = end
	}
	boxes := 400*size + 54_500
	sum, need, time, voters, agree := 0, 0, 0, 0, 0
	for i := range count {
		kind := uint64(body[ExtractUint16(body, i*2)])
		rule := ruleOf(kind, all, i)
		sum += ExtractUint64(rule, 0)
		if kind == upgrade {
			boxes += 22_100
		} else if kind == add || kind == addNamed {
			boxes += 33_300
		}
		need, time = max(need, ExtractUint64(rule, 8)), max(time, ExtractUint64(rule, 16))
		voters, agree = max(voters, ExtractUint64(rule, 24)), max(agree, ExtractUint64(rule, 32))
	}
	sum = max(sum, boxes)
	rest := sum - boxes
	if Phase != Full && txn.Sender == app.Creator {
		sum, rest = 0, 0
	}
	return Itob(sum) + Itob(boxes) + Itob(rest) + Itob(need) + Itob(time) + Itob(voters) + Itob(agree)
}

// ruleOf has the rules for an action: the fee, the power to propose it, how
// long the vote takes, how many have to take part and to agree.
func ruleOf(kind uint64, all bytes, i uint64) bytes {
	switch kind {
	case upgrade, newWallet:
		return RulesUpgrade
	case add, addNamed:
		return RulesAdd
	case execute:
		data := dataOf(part(all, i))
		box := rulesBox(data[:8], data[ExtractUint16(data, 8):ExtractUint16(data, 42)][2:])
		common.Check(common.Exists(box), noProposal)
		return common.Read(box)
	case unlease:
		return RulesUnlease
	case remove, unname:
		return RulesRemove
	case allow:
		return RulesAllow
	case forbid:
		return RulesForbid
	case newEscrow:
		return RulesEscrow
	case toggleLock:
		return RulesLock
	}
	common.Check(kind == fields, badAction)
	return RulesFields
}

func rulesBox(plugin bytes, escrow bytes) bytes {
	return rules + plugin + "\x00\x0a" + arg.Counted(escrow)
}

// longest is the longest value that a contract can store under the key of the
// account that a wallet controls.
const longest = 110

// origin is who acts: in the first revision the account of the sender's wallet,
// if he has one. A wallet without an account gives a value that is too long, so
// that the call fails where somebody uses it.
func origin() bytes {
	if common.Revision == 2 {
		return AddressBytes(txn.Sender)
	}
	itxn.Submit(itxn.ApplicationCall{ApplicationID: ExtractUint64(Others, 24),
		ApplicationArgs: []bytes{Selector("get(address)byte[]"), AddressBytes(txn.Sender)}, Fee: 0})
	raw := inner.Answer(InnerField(0, LastLog))
	Assert(len(raw) == ExtractUint16(raw, 0)+2, "length of the result")
	id := 0
	if len(raw) == 10 {
		id = Btoi(raw[2:])
	}
	if id == 0 {
		return AddressBytes(txn.Sender)
	}
	who, known := OtherGlobalRaw(id, "controlled_address")
	if !known {
		return Itob(CellUint(who)) + Encode([103]byte{})
	}
	return CellBytes(who)
}

// stakedPower is what somebody has staked of an asset, for how long: all of it for
// a year counts in full.
func stakedPower(who bytes, coin uint64) uint64 {
	Assert(common.Revision == 2 || len(who) <= longest, "the wallet has an account")
	method := Selector("getInfo(address,(uint64,uint8))(uint64,uint64,uint64,uint64)")
	if common.Revision == 1 {
		method = Selector("getInfo(address,(uint64,uint8))(uint64,uint64,uint64)")
	}
	info := askTwo(ExtractUint64(Apps, 0), method, who, Itob(coin)+"\x28")
	Assert(len(info) == 16+common.Revision*8, "length of the result")
	until, now := ExtractUint64(info, 16), global.LatestTimestamp
	if until <= now || until-now < ledger.Week {
		return 0
	}
	return MulDiv(ExtractUint64(info, 0)/365, (until-now)/ledger.Day, 1_000_000)
}

// powerOf is the least that somebody has staked of the two assets.
func powerOf(who bytes) uint64 {
	first, second := ExtractUint64(Assets, 0), ExtractUint64(Assets, 8)
	if first == 0 || second == 0 {
		return 0
	}
	one := stakedPower(who, first)
	return min(one, stakedPower(who, second))
}

// check asks the validator whether the wallet could run the actions.
func check(all bytes) {
	if common.Revision == 1 {
		inspect(all)
		return
	}
	id, _ := OtherGlobalRaw(app.ID, "wallet")
	callTwo(ExtractUint64(Others, 48), Selector("validateActions(uint64,(uint8,byte[])[])void"), Itob(CellUint(id)), all)
}

func propose(payment uint64, policy bytes, all bytes) {
	who := origin()
	terms := cost(all)
	due := 0
	if Phase == Full || Phase == Partial && txn.Sender != app.Creator {
		due = ExtractUint64(terms, 0)
	}
	checkPaid(payment, due)
	check(all)
	arg.Return(Itob(store(0, policy, all, who, due, ExtractUint64(terms, power))))
}

func checkPaid(payment uint64, due uint64) {
	common.Check(Group(payment).Receiver == app.Address, badPayment)
	common.Check(Group(payment).Amount == due, badPayment)
}

func edit(id uint64, policy bytes, all bytes) {
	checkOwn(Itob(id))
	before := Btoi(BoxExtract(proposals+Itob(id), paid, 8))
	who := origin()
	terms := cost(all)
	common.Check(before >= ExtractUint64(terms, 0), "ERR:RPAY")
	check(all)
	_ = store(id, policy, all, who, ExtractUint64(terms, 0), ExtractUint64(terms, power))
}

func editPaid(payment uint64, id uint64, policy bytes, all bytes) {
	checkOwn(Itob(id))
	before := Btoi(BoxExtract(proposals+Itob(id), paid, 8))
	who := origin()
	terms := cost(all)
	due := ExtractUint64(terms, 0)
	common.Check(before < due, "ERR:NPAY")
	checkPaid(payment, due-before)
	check(all)
	_ = store(id, policy, all, who, due, ExtractUint64(terms, power))
}

// checkOwn wants a draft of the caller.
func checkOwn(id bytes) {
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	own := origin() == BoxExtract(box, creator, 32)
	common.Check(BoxExtract(box, 0, 1) == draft && own, badState)
}

// store writes a proposal. Before the DAO is complete it needs no vote, and
// then it is always a new one.
func store(id uint64, policy bytes, all bytes, who bytes, due uint64, least uint64) uint64 {
	count := ExtractUint16(all, 0)
	common.Check(count > 0, "ERR:NACT")
	common.Check(count <= Limit, "ERR:MXAC")
	state := draft
	by := AddressBytes(txn.Sender)
	if Phase != Full {
		common.Check(txn.Sender == app.Creator, forbidden)
		state = approved
		id = 0
	} else {
		common.Check(powerOf(who) >= least, "ERR:LPOW")
		by = who
	}
	since := Itob(global.LatestTimestamp)
	if id == 0 {
		id = NextID
		NextID = id + 1
	} else {
		since = BoxExtract(proposals+Itob(id), created, 8)
	}
	common.Replace(proposals+Itob(id), state+policy+Encode([24]byte{})+by+Itob(0)+since+Itob(due)+"\x00\x77"+all)
	return id
}

func withdraw(id bytes) {
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	state := BoxExtract(box, 0, 1)
	common.Check(state == draft || state == executed, badState)
	common.Check(origin() == BoxExtract(box, creator, 32), "ERR:ISND")
	_ = BoxDelete(box)
}

func submit(id bytes) {
	checkOwn(id)
	BoxReplace(proposals+id, opened, Itob(global.LatestTimestamp))
	BoxReplace(proposals+id, 0, voting)
}

// vote counts the power of a voter, who can change his mind.
func vote(payment uint64, id bytes, choice bytes) {
	if common.Revision == 2 {
		common.Check(Phase != Fresh, "ERR:NINIT")
	} else {
		Assert(Phase != Fresh, "refused")
	}
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	checkPaid(payment, 22_500)
	common.Check(BoxExtract(box, 0, 1) == voting, badState)
	who := origin()
	proposal := common.Read(box)
	if common.Revision == 2 {
		terms := cost(proposal[ExtractUint16(proposal, list):])
		common.Check(global.LatestTimestamp <= ExtractUint64(proposal, opened)+ExtractUint64(terms, duration), tooEarly)
	}
	mine := votes + id + who
	if before, voted := BoxGet(mine); voted {
		at := placeOf(before[:1])
		proposal = put(proposal, at, ExtractUint64(proposal, at)-ExtractUint64(before, 1))
	}
	weight := powerOf(who)
	common.Check(weight != 0, forbidden)
	at := placeOf(choice)
	common.Replace(box, put(proposal, at, ExtractUint64(proposal, at)+weight))
	BoxPut(mine, choice+Itob(weight))
}

// put replaces a number.
func put(b bytes, at uint64, n uint64) bytes { return b[:at] + Itob(n) + b[at+8:] }

// placeOf is where the votes for a choice are counted.
func placeOf(choice bytes) uint64 {
	switch choice {
	case yes:
		return counts
	case no:
		return counts + 8
	}
	common.Check(choice == abstain, badAction)
	return counts + 16
}

// finalize counts the votes after the time for them.
func finalize(id bytes) {
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	proposal := common.Read(box)
	common.Check(proposal[:1] == voting, badState)
	first, second := ExtractUint64(Assets, 0), ExtractUint64(Assets, 8)
	locked := 0
	if first != 0 && second != 0 {
		locked = totals(first, second)
	}
	agreed, against := ExtractUint64(proposal, counts), ExtractUint64(proposal, counts+8)
	all := agreed + against + ExtractUint64(proposal, counts+16)
	share := whole
	if common.Revision == 2 && agreed == 0 {
		share = 0
	} else if against != 0 {
		Assert(agreed < agreed+against, "somebody is against")
		share = MulDiv(agreed, whole, agreed+against)
	}
	terms := cost(proposal[ExtractUint16(proposal, list):])
	common.Check(global.LatestTimestamp > ExtractUint64(proposal, opened)+ExtractUint64(terms, duration), tooEarly)
	Assert(ExtractUint64(terms, quorum) <= whole, "a percentage")
	common.Check(all >= MulDiv(locked, ExtractUint64(terms, quorum), whole), "ERR:VPRT")
	state := rejected
	if share >= ExtractUint64(terms, acceptance) {
		state = approved
	}
	BoxReplace(box, 0, state)
}

// totals is the least that all have staked of the two assets.
func totals(first uint64, second uint64) uint64 {
	coins := "\x00\x02" + Itob(first) + Itob(second)
	if common.Revision == 1 {
		all := inner.Ask(ExtractUint64(Apps, 0), Selector("getTotals(uint64[])(uint64,uint64)[]"), coins)
		Assert(len(all) == ExtractUint16(all, 0)*16+2, "length of the result")
		return min(ExtractUint64(all, 2), ExtractUint64(all, 18))
	}
	all := inner.Ask(ExtractUint64(Apps, 0), Selector("getTotals(uint64[])(uint64,uint64,uint64)[]"), coins)
	Assert(len(all) == ExtractUint16(all, 0)*24+2, "length of the result")
	return min(ExtractUint64(all, 18), ExtractUint64(all, 42)) / 1_000_000
}

// executeAll runs the actions of a proposal that has passed.
func executeAll(id bytes) {
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	proposal := common.Read(box)
	common.Check(proposal[:1] == approved, badState)
	all := proposal[ExtractUint16(proposal, list):]
	for i := range ExtractUint16(all, 0) {
		action := part(all, i)
		run(uint64(action[0]), dataOf(action), id+Itob(i))
	}
	BoxReplace(box, 0, executed)
}

func run(kind uint64, d bytes, place bytes) {
	switch kind {
	case upgrade:
		key, groups, from, to := d[8:40], d[ExtractUint16(d, 40):], d[42:50], d[50:58]
		BoxPut(executions+key, place)
		lease(key, groups, from, to)
	case execute:
		lease(d[10:42], d[ExtractUint16(d, 42):], d[44:52], d[52:60])
	case unlease:
		key := d[:32]
		call(Wallet, Selector("arc58_removeExecutionKey(byte[32])void"), key)
	case add:
		addPlugin(d, 0)
	case addNamed:
		addPlugin(d, 2)
	case remove:
		removePlugin(d, 0)
	case unname:
		removePlugin(d, 2)
	case allow:
		allows(d[ExtractUint16(d, 0):ExtractUint16(d, 2)][2:], d[ExtractUint16(d, 2):])
	case forbid:
		name, coins := d[ExtractUint16(d, 0):ExtractUint16(d, 2)], d[ExtractUint16(d, 2):]
		callTwo(Wallet, Selector("arc58_removeAllowances(string,uint64[])void"), name, coins)
	case newEscrow:
		if common.Revision == 1 {
			name := d[ExtractUint16(d, 0):]
			Assert(len(inner.Ask(Wallet, Selector("arc58_newEscrow(string)uint64"), name)) == 8, "length of the result")
		} else {
			name, holder := d[ExtractUint16(d, 0):], d[2:34]
			Assert(len(askTwo(Wallet, Selector("arc58_newEscrow(string,address)uint64"), name, holder)) == 8, "length of the result")
		}
	case toggleLock:
		name := d[ExtractUint16(d, 0):]
		if common.Revision == 1 {
			Assert(len(inner.Ask(Wallet, Selector("arc58_toggleEscrowLock(string)(uint64,bool)"), name)) == 9, "length of the result")
		} else {
			Assert(len(inner.Ask(Wallet, Selector("arc58_toggleEscrowLock(string)(uint64,address,bool)"), name)) == 41, "length of the result")
		}
	case fields:
		setField(d[ExtractUint16(d, 0):ExtractUint16(d, 2)][2:], d[ExtractUint16(d, 2):][2:])
	case newWallet:
		call(ExtractUint64(Apps, 88), Selector("updateWallet(uint64)void"), Itob(Wallet))
	}
}

// lease allows groups to use a plugin between two rounds.
func lease(key bytes, groups bytes, from bytes, to bytes) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: Wallet,
		ApplicationArgs: []bytes{Selector("arc58_addExecutionKey(byte[32],byte[32][],uint64,uint64)void"), key, groups, from, to}, Fee: 0})
}

// addPlugin takes a plugin, which can have a name before all else: then
// everything stands two bytes later. All of it is read before the first
// effect. A plugin that needs an execution key has its own rules for proposals
// to run it.
func addPlugin(d bytes, o uint64) {
	name, called := "", ""
	if o != 0 {
		name = d[ExtractUint16(d, 0):ExtractUint16(d, 42)]
		called = name[2:]
	}
	who := d[o : o+40]
	raw := d[ExtractUint16(d, o+40):ExtractUint16(d, o+59)]
	escrow, terms := raw[2:], d[o+42:o+59]
	methods := d[ExtractUint16(d, o+59):ExtractUint16(d, o+102)]
	set, costs := d[o+61:o+62], d[o+62:o+102]
	if o == 0 {
		Assert(len(d[ExtractUint16(d, 102):ExtractUint16(d, 104)]) >= 2, "a link to the source, which nobody uses")
		raw = arg.Counted(escrow)
	}
	allowances := d[ExtractUint16(d, o+104):]
	if GetBit(set, 1) != 0 {
		BoxPut(rulesBox(who[:8], escrow), costs)
	}
	InnerBegin(appl)
	InnerSet(ApplicationID, Wallet)
	if called != "" {
		InnerAppend(ApplicationArgs, Selector("arc58_addNamedPlugin(string,uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"))
		InnerAppend(ApplicationArgs, name)
	} else {
		InnerAppend(ApplicationArgs, Selector("arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"))
	}
	InnerAppend(ApplicationArgs, who[:8])
	InnerAppend(ApplicationArgs, who[8:])
	InnerAppend(ApplicationArgs, raw)
	InnerAppend(ApplicationArgs, "\x00")
	InnerAppend(ApplicationArgs, terms[:1])
	InnerAppend(ApplicationArgs, terms[1:9])
	InnerAppend(ApplicationArgs, terms[9:])
	InnerAppend(ApplicationArgs, methods)
	InnerAppend(ApplicationArgs, bit(set, 0))
	InnerAppend(ApplicationArgs, bit(set, 1))
	InnerAppend(ApplicationArgs, bit(set, 2))
	InnerAppend(ApplicationArgs, "\x00")
	InnerAppend(ApplicationArgs, bit(set, 3))
	InnerFee(0)
	InnerSubmit()
	if escrow != "" && ExtractUint16(allowances, 0) != 0 {
		allows(escrow, allowances)
	}
}

func bit(set bytes, i uint64) bytes { return SetBit("\x00", 0, GetBit(set, i)) }

func removePlugin(d bytes, o uint64) {
	name, called := "", ""
	if o != 0 {
		name = d[ExtractUint16(d, 0):ExtractUint16(d, 42)]
		called = name[2:]
	}
	who, raw := d[o:o+40], d[ExtractUint16(d, o+40):]
	escrow := raw[2:]
	if o == 0 {
		raw = arg.Counted(escrow)
	}
	if box := rulesBox(who[:8], escrow); common.Exists(box) {
		_ = BoxDelete(box)
	}
	if called != "" {
		call(Wallet, Selector("arc58_removeNamedPlugin(string)void"), name)
		return
	}
	itxn.Submit(itxn.ApplicationCall{ApplicationID: Wallet,
		ApplicationArgs: []bytes{Selector("arc58_removePlugin(uint64,address,string)void"), who[:8], who[8:], raw}, Fee: 0})
}

func allows(escrow bytes, all bytes) {
	callTwo(Wallet, Selector("arc58_addAllowances(string,(uint64,uint8,uint64,uint64,uint64,bool)[])void"), arg.Counted(escrow), all)
}

// setField changes the state. A name that is not known changes nothing.
func setField(name bytes, value bytes) {
	switch name {
	case "content_policy":
		Assert(len(value) == 36, "length of the policy")
		Policy = value
	case "proposal_action_limit":
		Limit = Btoi(value)
	case "min_rewards_impact":
		Impact = Btoi(value)
	case "aal":
		Apps = value
	case "sal":
		Social = value
	case "pal":
		Plugins = value
	case "oal":
		Others = value
	case "wallet_fees":
		WalletFees = value
	case "social_fees":
		SocialFees = value
	case "staking_fees":
		StakingFees = value
	case "subscription_fees":
		SubscriptionFees = value
	case "nft_fees":
		NFTFees = value
	case "swap_fees":
		SwapFees = value
	case "akita_assets":
		Assets = value
	case "upgrade_app_ps":
		RulesUpgrade = value
	case "add_plugin_ps":
		RulesAdd = value
	case "remove_plugin_ps":
		RulesRemove = value
	case "add_allowance_ps":
		RulesAllow = value
	case "remove_allowance_ps":
		RulesForbid = value
	case "new_escrow_ps":
		RulesEscrow = value
	case "update_fields_ps":
		RulesFields = value
	case "revenue_splits":
		Splits = value
	}
}

// dropVotes frees the boxes of votes after the count.
func dropVotes(id bytes, who bytes) {
	box := proposals + id
	common.Check(common.Exists(box), noProposal)
	state := BoxExtract(box, 0, 1)
	common.Check(state == approved || state == rejected || state == executed, badState)
	for i := range ExtractUint16(who, 0) {
		mine := votes + id + Extract(who, 2+i*32, 32)
		common.Check(common.Exists(mine), "ERR:NPVT")
		_ = BoxDelete(mine)
	}
}
