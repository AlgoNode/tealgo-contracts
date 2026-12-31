// SPDX-License-Identifier: MIT
// Derived from the xGov delegation contracts, Copyright (c) 2026 Valar Solutions GmbH.
// License: MIT, see the file LICENSE beside this one.
// Source: projects/xgov-delegation/smart_contracts/voter/contract.py and helpers,
// github.com/ValarStaking/xgov-delegation at 3344fe50eba40b0c63a684c84582706e743e3141.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package voter votes in the xGov program for one xGov, like mainnet
// application 3406033702 and six more. A DelegationRegistry creates it and
// assigns it to the xGov. It votes as a chosen representative does when the
// registry asks, or directly for the xGov and its manager. The manual router
// keeps the order of checks of the original.
//
//tealgo:app global=32,32 local=8,8
package voter

import "tealgo/tx"

const result bytes = "\x15\x1f\x7c\x75"

// Shares of a representative are in millionths.
const whole uint64 = 1_000_000

var (
	ErrAction   = errors.New("action")
	ErrProposal = errors.New("invalid proposal")
)

var xgov = Global[address]("xgov_address")
var manager = Global[address]("manager_address")

// The DelegationRegistry. It names the application of the xGov Registry.
var registry = Global[uint64]("registry_app")
var representative = Global[uint64]("representative_app")

// Seconds before the end of a vote in which the registry can trigger it.
// Zero is always.
var window = Global[uint64]("window_ts")
var votesLeft = Global[uint64]("votes_left")

//tealgo:router
//tealgo:wire create NoOp create()void
//tealgo:wire call UpdateApplication update()void
//tealgo:wire call NoOp assign_xgov(address,address)void
//tealgo:wire call NoOp set_manager(address)void
//tealgo:wire call NoOp set_representative(uint64)void
//tealgo:wire call NoOp set_window(uint64)void
//tealgo:wire call NoOp vote_representative(uint64)void
//tealgo:wire call NoOp vote_direct(uint64,(uint64,uint64))void
//tealgo:wire call NoOp yield_voting_rights(address)void
//tealgo:wire call NoOp add_votes(uint64)void
//tealgo:wire call DeleteApplication delete()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	switch txn.ApplicationArgs[0] {
	case Selector("update()void"):
		called(tx.ActionUpdateApplication)
		byCreator()
	case Selector("delete()void"):
		called(tx.ActionDeleteApplication)
		byCreator()
		itxn.Submit(itxn.Payment{CloseRemainderTo: app.Creator, Amount: 0, Receiver: app.Creator, Fee: 0})
	default:
		Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
		if txn.ApplicationID == 0 {
			create()
		} else {
			call()
		}
	}
	return true
}

func called(action uint64) {
	Assert(txn.OnCompletion == action, ErrAction)
	Assert(txn.ApplicationID != 0, "no application")
}

func create() {
	Assert(txn.ApplicationArgs[0] == Selector("create()void"), "create.selector")
	Assert(app.CallerID != 0, "created by an application")
	registry = app.CallerID
	// The original writes these a second time.
	xgov = Zero()
	manager = Zero()
	representative = 0
	window = 0
	votesLeft = 0
}

func call() {
	switch txn.ApplicationArgs[0] {
	case Selector("assign_xgov(address,address)void"):
		who := person(1)
		by := person(2)
		byCreator()
		xgov = who
		manager = by
	case Selector("set_manager(address)void"):
		by := person(1)
		byOwner()
		manager = by
	case Selector("set_representative(uint64)void"):
		id := Btoi(number())
		byOwner()
		representative = id
		Assert(creatorOf(id) == app.Creator, "unrelated application")
	case Selector("set_window(uint64)void"):
		seconds := Btoi(number())
		byOwner()
		window = seconds
	case Selector("vote_representative(uint64)void"):
		follow()
	case Selector("vote_direct(uint64,(uint64,uint64))void"):
		proposal := number()
		votes := txn.ApplicationArgs[2]
		Assert(len(votes) == 16, "votes width")
		byOwner()
		Assert(valid(proposal), ErrProposal)
		vote(proposal, Extract(votes, 0, 8), Extract(votes, 8, 8))
	case Selector("yield_voting_rights(address)void"):
		to := person(1)
		Assert(owner() || txn.Sender == app.Creator, "xGov, manager or creator only")
		itxn.Submit(itxn.ApplicationCall{ApplicationID: xgovRegistry(),
			ApplicationArgs: []bytes{Selector("set_voting_account(address,address)void"), AddressBytes(xgov),
				AddressBytes(to)}, Fee: 0})
	case Selector("add_votes(uint64)void"):
		more := number()
		byCreator()
		votesLeft += Btoi(more)
	default:
		Trap()
	}
}

// initialize runs before the router, also for a creation that it refuses.
func initialize() {
	Assert(txn.GlobalNumByteSlice == 32, "global byte slices")
	Assert(txn.GlobalNumUint == 32, "global numbers")
	Assert(txn.LocalNumByteSlice == 8, "local byte slices")
	Assert(txn.LocalNumUint == 8, "local numbers")
	xgov = Zero()
	registry = 0
	representative = 0
	window = 0
	votesLeft = 0
	manager = Zero()
}

func person(i uint64) address { return Decode[address](txn.ApplicationArgs[i]) }

func number() bytes {
	raw := txn.ApplicationArgs[1]
	Assert(len(raw) == 8, "uint64 width")
	return raw
}

func byCreator() { Assert(txn.Sender == app.Creator, "creator only") }

func owner() bool { return txn.Sender == xgov || txn.Sender == manager }

func byOwner() { Assert(owner(), "xGov or manager only") }

func creatorOf(id uint64) address {
	who, found := AppParam(id, AppCreator)
	Assert(found, "application is missing")
	return who
}

// xgovRegistry is zero if the DelegationRegistry does not name one.
func xgovRegistry() uint64 {
	id, _ := OtherGlobalRaw(registry, "xgov_registry_app")
	return CellUint(id)
}

// valid tells whether the xGov Registry has created the proposal.
func valid(proposal bytes) bool {
	by := creatorOf(Btoi(proposal))
	who, found := AppParam(xgovRegistry(), AppAddress)
	Assert(found, "registry is missing")
	return by == who
}

func ofProposal(id uint64, key bytes) uint64 {
	n, _ := OtherGlobalRaw(id, key)
	return CellUint(n)
}

// Inner transactions cost nothing here. The caller pays all fees.

func vote(proposal, approvals, rejections bytes) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: xgovRegistry(),
		ApplicationArgs: []bytes{Selector("vote_proposal(uint64,address,uint64,uint64)void"), proposal,
			AddressBytes(xgov), approvals, rejections}, Fee: 0})
}

// answer is the result that an inner call logs, with its exact size.
func answer(data bytes, size uint64) bytes {
	rest := data[4:]
	Assert(len(rest) == size, "answer width")
	Assert(Extract(data, 0, 4) == result, "no answer")
	return rest
}

// follow votes as the representative does.
func follow() {
	proposal := number()
	byCreator()
	Assert(valid(proposal), ErrProposal)
	left := votesLeft
	Assert(left != 0, "no votes left")
	votesLeft = left - 1
	if window != 0 {
		id := Btoi(proposal)
		end := ofProposal(id, "vote_opening_timestamp") + ofProposal(id, "voting_duration")
		Assert(global.LatestTimestamp > end-window, "too soon to vote")
	}
	_, found := AppParam(representative, AppCreator)
	Assert(found, "representative is missing")
	itxn.Submit(itxn.ApplicationCall{ApplicationID: representative,
		ApplicationArgs: []bytes{Selector("get_vote(uint64)((uint64,uint64),bool)"), proposal}, Fee: 0})
	shares := answer(InnerField(0, LastLog), 17)
	Assert(GetBit(shares, 128) != 0, "representative has no vote")

	itxn.Submit(itxn.ApplicationCall{ApplicationID: Btoi(proposal),
		ApplicationArgs: []bytes{Selector("get_voter_box(address)(uint64,bool)"), AddressBytes(xgov)}, Fee: 0})
	mine := answer(InnerField(0, LastLog), 9)
	Assert(GetBit(mine, 64) != 0, "xGov has no votes")
	votes := ExtractUint64(mine, 0)
	approvals := votes * ExtractUint64(shares, 0) / whole
	rejections := votes * ExtractUint64(shares, 8) / whole
	vote(proposal, Itob(approvals), Itob(rejections))
}

//tealgo:clear
func Clear() bool { return true }
