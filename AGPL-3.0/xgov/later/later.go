// SPDX-License-Identifier: AGPL-3.0-only
// Derived from the xGov contracts, Copyright Algorand Foundation, the author that
// its pyproject.toml names.
// License: GNU Affero General Public License version 3 (AGPL-3.0), see the file
// ../LICENSE. No warranty.
// Source: smart_contracts/proposal/contract.py,
// github.com/algorandfoundation/xgov-beta-sc at
// 5bbfc2d4891c2020002b3012314bff016af0291c (v2.0.0) and
// e6e3d4866c83d3bd56368d61d028c9b473931ac1 (v3.0.0).
// Changed on 2026-12-26: rewritten in TealGo, 2026-12-28: moved out of
// the two ports, 2026-12-30: moved here, with the syntax of today.

// Package later has what the releases v2.0.0 and v3.0.0 of the xGov Proposal
// share and v1.0.0 does not have: checked arguments, terms that are copied when
// a draft opens, and most methods. The contracts are v2.go and v3.go.
//
//tealgo:package
package later

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/xgov/proposal"
import "tealgo/tx"

// large is the highest category by the requested amount.
const large uint64 = 30

// Copied from the Registry at creation.
var OpenFee = Global[uint64]("open_proposal_fee")
var DaemonShare = Global[uint64]("daemon_operation_funding_bps")

// Terms for the category, copied when the proposer opens the draft.
var DiscussionTime = Global[uint64]("discussion_duration")
var VotingTime = Global[uint64]("voting_duration")
var Quorum = Global[uint64]("quorum_threshold")
var WeightedQuorum = Global[uint64]("weighted_quorum_threshold")

// Assigned counts the voters that have a box.
var Assigned = Global[uint64]("assigned_members")

// ErrFlag is the failure of a bool that is not one byte.
var ErrFlag = errors.New("flag width")

// Opened is logged when the draft opens.
type Opened struct {
	FundingType uint8
	Requested   uint64
	Category    uint8
}

// Submitted is logged when all voters are assigned and the vote begins.
type Submitted struct {
	VoteOpening    uint64
	VoteClosing    uint64
	Quorum         uint32
	WeightedQuorum uint32
}

// Scrutiny is the result of the vote.
type Scrutiny struct {
	Approved   bool
	Plebiscite bool
}

// Review is the decision of the council.
type Review struct {
	Veto bool
}

// Initialize gives the state its first values, but for the three sums that
// InitializeSums sets. Each release writes them in the order of its original.
func Initialize(integers uint64) {
	proposal.Schema(integers)
	proposal.Proposer = ZeroBytes(32)
	proposal.Registry = 0
	proposal.Committee = ""
	proposal.Members = 0
	proposal.MemberVotes = 0
	OpenFee = 0
	DaemonShare = 0
	proposal.OpenedAt = 0
	proposal.SubmittedAt = 0
	proposal.VoteOpenedAt = 0
	proposal.Status = proposal.Empty
	proposal.Finalized = 0
	proposal.Uploaded = 0
	proposal.Title = ""
	proposal.Category = 0
	proposal.Focus = 0
	proposal.FundingType = 0
	proposal.Requested = 0
	proposal.Locked = 0
	DiscussionTime = 0
	VotingTime = 0
	Quorum = 0
	WeightedQuorum = 0
	Assigned = 0
	proposal.AssignedVotes = 0
	proposal.Voted = 0
}

func InitializeSums() {
	proposal.Approvals = 0
	proposal.Rejections = 0
	proposal.Nulls = 0
}

// Arguments and results.

func Number(at uint64) uint64 {
	return Decode[uint64](txn.ApplicationArgs[at])
}

func Voter(at uint64) bytes {
	return AddressBytes(Decode[address](txn.ApplicationArgs[at]))
}

func Flag(at uint64) bool {
	Assert(len(txn.ApplicationArgs[at]) == 1, ErrFlag)
	return GetBit(txn.ApplicationArgs[at], 0) == 1
}

// List is an array without its count, for elements of some size.
func List(size uint64) bytes {
	count := ExtractUint16(txn.ApplicationArgs[1], 0)
	Assert(count*size+2 == len(txn.ApplicationArgs[1]), "array length")
	return txn.ApplicationArgs[1][2:]
}

// Progress of the vote.

func VoteIsOpen() bool { return global.LatestTimestamp-proposal.VoteOpenedAt <= VotingTime }

func Plebiscite() bool { return proposal.Voted == proposal.Members }

func WeightedQuorumReached() bool {
	least := WeightedQuorum
	return proposal.Approvals+proposal.Rejections+proposal.Nulls >= least && least != 0
}

func Majority() bool { return proposal.Approvals > proposal.Rejections }

// Life of a proposal.

// Create copies what cannot change any more from the Registry.
func Create() {
	who := Voter(1)
	Assert(app.CallerID != 0, "applications only")
	proposal.Proposer = who
	proposal.Registry = app.CallerID
	proposal.Committee = proposal.SettingBytes("committee_id")
	proposal.Members = proposal.Setting("committee_members")
	proposal.MemberVotes = proposal.Setting("committee_votes")
	OpenFee = proposal.Setting("open_proposal_fee")
	DaemonShare = proposal.Setting("daemon_operation_funding_bps")
}

// Open describes the request. The payment before this call is the deposit.
func Open() {
	at := txn.GroupIndex - 1
	Assert(Group(at).TypeEnum == tx.KindPayment, "payment expected")
	name := List(1)
	kind := Number(2)
	amount := Number(3)
	Assert(len(txn.ApplicationArgs[4]) == 1, "focus width")
	area := Btoi(txn.ApplicationArgs[4])
	proposal.NotPaused()
	proposal.ByProposer()
	Assert(proposal.Status == proposal.Empty && proposal.Finalized == 0, proposal.ErrStatus)
	deposit := proposal.Deposit(at, name, kind, amount)

	proposal.Title = name
	class := proposal.CategoryOf(amount, large)
	proposal.Category = class
	proposal.FundingType = kind
	proposal.Requested = amount
	proposal.Focus = area
	proposal.Locked = deposit
	Assert(amount != 0, "amount is zero")
	DiscussionTime = term(class, "discussion_duration_")
	VotingTime = term(class, "voting_duration_")
	Quorum = share(amount, "quorum_") * proposal.Members / proposal.Whole
	WeightedQuorum = share(amount, "weighted_quorum_") * proposal.MemberVotes / proposal.Whole
	proposal.Status = proposal.Draft
	proposal.OpenedAt = global.LatestTimestamp
	Emit(Opened{FundingType: Narrow[uint8](kind), Requested: amount, Category: Narrow[uint8](class)})
}

func term(class uint64, name bytes) uint64 {
	if class == proposal.Small {
		return proposal.Setting(name + "small")
	}
	if class == proposal.Medium {
		return proposal.Setting(name + "medium")
	}
	return proposal.Setting(name + "large")
}

// share is the part that must vote, in basis points. It grows with the amount
// from the setting for small requests to that for large ones.
func share(amount uint64, name bytes) uint64 {
	low := proposal.Setting(name + "small")
	more := proposal.Setting(name+"large") - low
	least := proposal.Setting("min_requested_amount")
	span := proposal.Setting("max_requested_amount_large") - least
	return low + more*(amount-least)/span
}

// Upload starts the description anew or appends to it.
func Upload(part bytes, first bool) {
	proposal.NotPaused()
	proposal.OwnDraft()
	Assert(len(part) != 0, "empty part")
	proposal.Describe(part, len(part), first)
}

// Submit ends the discussion and pays the daemon.
func Submit() {
	proposal.NotPaused()
	proposal.OwnDraft()
	Assert(global.LatestTimestamp-proposal.OpenedAt >= DiscussionTime, "too early")
	Assert(proposal.Uploaded != 0, proposal.ErrDescription)
	daemon := AsAddress(proposal.SettingBytes("xgov_daemon"))
	proposal.Send(daemon, OpenFee*DaemonShare/proposal.Whole)
	proposal.Status = proposal.Submitted
	proposal.SubmittedAt = global.LatestTimestamp
}

func Assign() {
	voters := List(40)
	proposal.ByDaemon()
	Assert(proposal.Status == proposal.Submitted, proposal.ErrStatus)
	proposal.OnlyThisMethod()
	for at := 0; at < len(voters); at += 40 {
		who := Extract(voters, at, 32)
		votes := ExtractUint64(voters, at+32)
		_, exists := BoxLen("V" + who)
		Assert(!exists, "voter has a box")
		Assert(votes != 0, proposal.ErrVotes)
		BoxPut("V"+who, Itob(votes))
		Assigned++
		proposal.AssignedVotes += votes
	}
	if Assigned == proposal.Members {
		Assert(proposal.AssignedVotes == proposal.MemberVotes, "sum of votes")
		proposal.Status = proposal.Voting
		now := global.LatestTimestamp
		proposal.VoteOpenedAt = now
		Emit(Submitted{
			VoteOpening:    now,
			VoteClosing:    VotingTime + now,
			Quorum:         Narrow[uint32](Quorum),
			WeightedQuorum: Narrow[uint32](WeightedQuorum),
		})
	}
}

// VoteIsOver checks that the time has passed or everybody has voted.
func VoteIsOver() {
	proposal.NotPaused()
	Assert(proposal.Status == proposal.Voting, proposal.ErrStatus)
	Assert(!VoteIsOpen() || Plebiscite(), "vote is open")
}

// Count stores the result of the vote.
func Count(good bool) {
	proposal.Count(good)
	Emit(Scrutiny{Approved: good, Plebiscite: Plebiscite()})
}

// Decide is the method review.
func Decide() {
	block := Flag(1)
	council := AsAddress(proposal.SettingBytes("xgov_council"))
	Assert(txn.Sender == council, "council only")
	Assert(proposal.Status == proposal.Approved, proposal.ErrStatus)
	Assert(Assigned == 0, "voters are left")
	if block {
		proposal.Status = proposal.Blocked
		proposal.Release(proposal.Treasury())
	} else {
		proposal.Status = proposal.Reviewed
		proposal.Release(AsAddress(proposal.Proposer))
	}
	Emit(Review{Veto: block})
}

func Fund() bytes {
	proposal.ByRegistry()
	if proposal.Status != proposal.Reviewed {
		return proposal.WrongStatus
	}
	proposal.Status = proposal.Funded
	return ""
}

// Finalize ends a proposal. All that the contract can spare goes to the
// Registry.
func Finalize() bytes {
	proposal.ByRegistry()
	if proposal.Finalized != 0 {
		return proposal.WrongStatus
	}
	now := proposal.Status
	if now != proposal.Empty && now != proposal.Draft && now != proposal.Funded && now != proposal.Blocked && now != proposal.Rejected {
		return proposal.WrongStatus
	}
	if Assigned != 0 {
		return proposal.VotersLeft
	}
	if now == proposal.Draft {
		proposal.Release(AsAddress(proposal.Proposer))
	}
	to := proposal.Treasury()
	proposal.Send(to, proposal.Balance()-MinBalance(app.Address))
	proposal.Finalized = 1
	return ""
}

func GetVoterBox() {
	if box, exists := BoxGet("V" + Voter(1)); exists {
		Log("\x15\x1f\x7c\x75" + Itob(Btoi(box)) + "\x80")
	} else {
		Log("\x15\x1f\x7c\x75" + ZeroBytes(9))
	}
}
