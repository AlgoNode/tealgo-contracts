// SPDX-License-Identifier: AGPL-3.0-only
// Derived from the xGov contracts, Copyright Algorand Foundation, the author that
// its pyproject.toml names.
// License: GNU Affero General Public License version 3 (AGPL-3.0), see the file
// LICENSE. No warranty.
// Source: smart_contracts/proposal/contract.py,
// github.com/algorandfoundation/xgov-beta-sc at
// ec0f3c22eedfde811439ffeeb8a21013b5cb6ddf (v1.0.0).
// Changed on 2026-12-26: rewritten in TealGo, 2026-12-28: calls the library
// and shared packages, 2026-12-30: moved here, with the syntax of today.

// Package proposal is the xGov Proposal. A Registry creates one application
// for each request for a grant. The proposer describes the request, the
// committee votes on it through the Registry, and the council can still block
// it. The contract holds the proposer's deposit and one box for each voter. The
// manual router keeps the order of checks of the original, which does not check
// the length of arguments.
//
//tealgo:app global=20,3 extra=2
package proposal

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/xgov/proposal"
import "tealgo/tx"

// The highest category by the requested amount.
const large uint64 = 33

// The Registry shows these answers instead of failing.
const (
	tooManyVotes bytes = "ERR:Votes exceeded"
	votedBefore  bytes = "ERR:Voter already voted"
	noSetting    bytes = "ERR:Missing Config"
	noCommittee  bytes = "ERR:Empty Committee ID"
	noMembers    bytes = "ERR:Wrong Committee Members"
	noVotes      bytes = "ERR:Wrong Committee Votes"
)

// Voters that have a box, and their votes.
var assigned = Global[uint64]("voters_count")

//tealgo:router
//tealgo:wire create NoOp create(address)string
//tealgo:wire call NoOp open(pay,string,uint64,uint64,uint8)void
//tealgo:wire call NoOp upload_metadata(byte[],bool)void
//tealgo:wire call NoOp drop()string
//tealgo:wire call NoOp submit()void
//tealgo:wire call NoOp assign_voters((address,uint64)[])void
//tealgo:wire call NoOp vote(address,uint64,uint64)string
//tealgo:wire call NoOp scrutiny()void
//tealgo:wire call NoOp review(bool)void
//tealgo:wire call NoOp fund()string
//tealgo:wire call NoOp unassign_voters(address[])void
//tealgo:wire call NoOp finalize()string
//tealgo:wire call DeleteApplication delete()void
//tealgo:wire call NoOp get_state()(address,uint64,string,uint64,uint64,uint64,uint64,bool,uint64,uint8,uint64,uint64,uint64,byte[32],uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp op_up()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	if txn.NumAppArgs == 0 {
		return false
	}
	switch txn.ApplicationArgs[0] {
	case Selector("create(address)string"):
		Assert(txn.OnCompletion == tx.ActionNoOp && txn.ApplicationID == 0, "creation")
		proposal.Answer(create())
	case Selector("open(pay,string,uint64,uint64,uint8)void"):
		existing(tx.ActionNoOp)
		open()
	case Selector("upload_metadata(byte[],bool)void"):
		existing(tx.ActionNoOp)
		upload()
	case Selector("drop()string"):
		existing(tx.ActionNoOp)
		proposal.Answer(proposal.Drop())
	case Selector("submit()void"):
		existing(tx.ActionNoOp)
		submit()
	case Selector("assign_voters((address,uint64)[])void"):
		existing(tx.ActionNoOp)
		assign()
	case Selector("vote(address,uint64,uint64)string"):
		existing(tx.ActionNoOp)
		proposal.Answer(vote())
	case Selector("scrutiny()void"):
		existing(tx.ActionNoOp)
		scrutiny()
	case Selector("review(bool)void"):
		existing(tx.ActionNoOp)
		review()
	case Selector("fund()string"):
		existing(tx.ActionNoOp)
		proposal.Answer(fund())
	case Selector("unassign_voters(address[])void"):
		existing(tx.ActionNoOp)
		unassignVoters()
	case Selector("finalize()string"):
		existing(tx.ActionNoOp)
		proposal.Answer(finalize())
	case Selector("delete()void"):
		existing(tx.ActionDeleteApplication)
		proposal.Remove()
	case Selector("get_state()(address,uint64,string,uint64,uint64,uint64,uint64,bool,uint64,uint8,uint64,uint64,uint64,byte[32],uint64,uint64,uint64,uint64,uint64,uint64)"):
		existing(tx.ActionNoOp)
		getState()
	case Selector("op_up()void"):
		existing(tx.ActionNoOp)
	default:
		return false
	}
	return true
}

// existing checks the action of a call that does not create the application.
func existing(action uint64) {
	Assert(txn.OnCompletion == action && txn.ApplicationID != 0, proposal.ErrAction)
}

// initialize also runs for a creation that the router then refuses.
func initialize() {
	proposal.Schema(20)
	proposal.Proposer = ZeroBytes(32)
	proposal.Registry = 0
	proposal.Title = ""
	proposal.OpenedAt = 0
	proposal.SubmittedAt = 0
	proposal.VoteOpenedAt = 0
	proposal.Status = proposal.Empty
	proposal.Finalized = 0
	proposal.Category = 0
	proposal.Focus = 0
	proposal.FundingType = 0
	proposal.Requested = 0
	proposal.Locked = 0
	proposal.Committee = ""
	proposal.Members = 0
	proposal.MemberVotes = 0
	proposal.Voted = 0
	proposal.Approvals = 0
	proposal.Rejections = 0
	proposal.Nulls = 0
	assigned = 0
	proposal.AssignedVotes = 0
	proposal.Uploaded = 0
}

// Arguments and results.

func arguments(n uint64) { Assert(txn.NumAppArgs > n, "too few arguments") }

// count is the length that an array claims to have.
func count() uint64 { return ExtractUint16(txn.ApplicationArgs[1], 0) }

// forCategory is the name of a setting for the category of the proposal.
func forCategory(name bytes) bytes {
	class := proposal.Category
	if class == proposal.Small {
		return name + "small"
	}
	if class == proposal.Medium {
		return name + "medium"
	}
	return name + "large"
}

// Progress of the vote.

// voteIsOpen has the second result false if the Registry has no such term.
func voteIsOpen() (bool, bool) {
	passed := global.LatestTimestamp - proposal.VoteOpenedAt
	value, exists := OtherGlobalRaw(proposal.Registry, forCategory("voting_duration_"))
	if !exists {
		return false, false
	}
	return passed <= CellUint(value), true
}

// Life of a proposal.

func create() bytes {
	arguments(1)
	Assert(app.CallerID != 0, "applications only")
	proposal.Proposer = txn.ApplicationArgs[1]
	proposal.Registry = app.CallerID
	id := proposal.SettingBytes("committee_id")
	if id == "" {
		return noCommittee
	}
	size, exists := OtherGlobalRaw(proposal.Registry, "committee_members")
	if !exists {
		return noSetting
	}
	if CellUint(size) == 0 {
		return noMembers
	}
	votes, exists := OtherGlobalRaw(proposal.Registry, "committee_votes")
	if !exists {
		return noSetting
	}
	if CellUint(votes) == 0 {
		return noVotes
	}
	proposal.Committee = id
	proposal.Members = CellUint(size)
	proposal.MemberVotes = CellUint(votes)
	return ""
}

// open describes the request. The payment before this call is the deposit.
func open() {
	at := txn.GroupIndex - 1
	Assert(Group(at).TypeEnum == tx.KindPayment, "payment expected")
	arguments(4)
	proposal.NotPaused()
	proposal.ByProposer()
	Assert(proposal.Status == proposal.Empty && proposal.Finalized == 0, proposal.ErrStatus)
	name := txn.ApplicationArgs[1][2:]
	kind := Btoi(txn.ApplicationArgs[2])
	amount := Btoi(txn.ApplicationArgs[3])
	deposit := proposal.Deposit(at, name, kind, amount)

	proposal.Title = name
	proposal.Category = proposal.CategoryOf(amount, large)
	proposal.FundingType = kind
	proposal.Requested = amount
	proposal.Focus = Btoi(txn.ApplicationArgs[4])
	proposal.Locked = deposit
	proposal.OpenedAt = global.LatestTimestamp
	proposal.Status = proposal.Draft
}

// upload starts the description anew or appends to it.
func upload() {
	arguments(2)
	proposal.NotPaused()
	proposal.OwnDraft()
	added := count()
	Assert(added != 0, "empty part")
	part := txn.ApplicationArgs[1][2:]
	proposal.Describe(part, added, txn.ApplicationArgs[2] != "\x00") // any bit counts here
}

func submit() {
	proposal.NotPaused()
	proposal.OwnDraft()
	Assert(global.LatestTimestamp-proposal.OpenedAt >= proposal.Setting(forCategory("discussion_duration_")), "too early")
	proposal.Status = proposal.Submitted
	proposal.SubmittedAt = global.LatestTimestamp
	fee := proposal.Setting("open_proposal_fee")
	Assert(proposal.Uploaded != 0, proposal.ErrDescription)
	share := proposal.Setting("daemon_operation_funding_bps")
	proposal.Send(AsAddress(proposal.SettingBytes("xgov_daemon")), fee*share/proposal.Whole)
}

func assign() {
	arguments(1)
	proposal.ByDaemon()
	Assert(proposal.Status == proposal.Submitted, proposal.ErrStatus)
	proposal.OnlyThisMethod()
	voters := txn.ApplicationArgs[1][2:]
	for i := range count() {
		entry := Extract(voters, i*40, 40)
		who := entry[:32]
		votes := ExtractUint64(entry, 32)
		_, exists := BoxLen("V" + who)
		Assert(!exists, "voter has a box")
		Assert(votes != 0, proposal.ErrVotes)
		BoxPut("V"+who, Itob(votes)+"\x00")
		assigned++
		proposal.AssignedVotes += votes
	}
	if assigned == proposal.Members {
		Assert(proposal.AssignedVotes == proposal.MemberVotes, "sum of votes")
		proposal.Status = proposal.Voting
		proposal.VoteOpenedAt = global.LatestTimestamp
	}
}

// vote marks the box of the voter with its ninth byte.
func vote() bytes {
	arguments(3)
	proposal.ByRegistry()
	if proposal.Status != proposal.Voting {
		return proposal.WrongStatus
	}
	running, exists := voteIsOpen()
	if !exists {
		return noSetting
	}
	if !running {
		return proposal.VotingOver
	}
	yes := Btoi(txn.ApplicationArgs[2])
	no := Btoi(txn.ApplicationArgs[3])
	box, exists := BoxGet("V" + txn.ApplicationArgs[1])
	if !exists {
		return proposal.UnknownVoter
	}
	if GetBit(box, 64) == 1 {
		return votedBefore
	}
	votes := ExtractUint64(box, 0)
	if yes+no > votes {
		return tooManyVotes
	}
	BoxPut("V"+txn.ApplicationArgs[1], Itob(votes)+"\x80")
	proposal.Voted++
	rest := votes - yes - no
	proposal.Approvals += yes
	proposal.Rejections += no
	proposal.Nulls += rest
	return ""
}

// scrutiny counts after the end of the vote or once everybody has voted.
func scrutiny() {
	proposal.NotPaused()
	Assert(proposal.Status == proposal.Voting, proposal.ErrStatus)
	running, exists := voteIsOpen()
	Assert(exists, proposal.ErrSetting)
	Assert(!running || proposal.Voted == proposal.Members, "vote is open")
	least := proposal.Setting(forCategory("quorum_")) * proposal.Members / proposal.Whole
	share := proposal.Setting(forCategory("weighted_quorum_"))
	total := proposal.Approvals + proposal.Rejections + proposal.Nulls
	leastVotes := share * proposal.MemberVotes / proposal.Whole
	proposal.Count(proposal.Voted >= least && total >= leastVotes && proposal.Approvals > proposal.Rejections)
}

func review() {
	arguments(1)
	block := GetBit(txn.ApplicationArgs[1], 0) == 1
	council := AsAddress(proposal.SettingBytes("xgov_council"))
	Assert(txn.Sender == council, "council only")
	Assert(proposal.Status == proposal.Approved, proposal.ErrStatus)
	if block {
		proposal.Status = proposal.Blocked
		proposal.Release(proposal.Treasury())
	} else {
		proposal.Status = proposal.Reviewed
	}
}

func fund() bytes {
	proposal.ByRegistry()
	if proposal.Status != proposal.Reviewed {
		return proposal.WrongStatus
	}
	proposal.Status = proposal.Funded
	proposal.Release(AsAddress(proposal.Proposer))
	return ""
}

// unassignVoters lets the daemon correct the assignment. After the end anyone
// may remove the voters. It skips those without a box.
func unassignVoters() {
	arguments(1)
	switch proposal.Status {
	case proposal.Submitted:
		proposal.ByDaemon()
	case proposal.Funded, proposal.Blocked, proposal.Rejected:
		Assert(proposal.Finalized == 0, proposal.ErrStatus)
	default:
		panic(proposal.ErrStatus)
	}
	proposal.OnlyThisMethod()
	voters := txn.ApplicationArgs[1][2:]
	for i := range count() {
		name := "V" + Extract(voters, i*32, 32)
		if box, exists := BoxGet(name); exists {
			assigned--
			proposal.AssignedVotes -= ExtractUint64(box, 0)
			_ = BoxDelete(name)
		}
	}
}

// finalize ends a proposal. All that the contract can spare goes to the
// Registry.
func finalize() bytes {
	proposal.ByRegistry()
	if proposal.Finalized != 0 {
		return proposal.WrongStatus
	}
	now := proposal.Status
	if now != proposal.Empty && now != proposal.Draft && now != proposal.Funded && now != proposal.Blocked && now != proposal.Rejected {
		return proposal.WrongStatus
	}
	if assigned != 0 {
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

func getState() {
	head := proposal.Proposer + Itob(proposal.Registry)
	name := proposal.Title
	Log("\x15\x1f\x7c\x75" + head + "\x00\xbc" +
		Itob(proposal.OpenedAt) + Itob(proposal.SubmittedAt) + Itob(proposal.VoteOpenedAt) + Itob(proposal.Status) +
		SetBit("\x00", 0, proposal.Finalized) + Itob(proposal.Category) + Encode(Narrow[uint8](proposal.Focus)) +
		Itob(proposal.FundingType) + Itob(proposal.Requested) + Itob(proposal.Locked) + proposal.Committee +
		Itob(proposal.Members) + Itob(proposal.MemberVotes) + Itob(proposal.Voted) +
		Itob(proposal.Approvals) + Itob(proposal.Rejections) + Itob(proposal.Nulls) + proposal.Text(name))
}

//tealgo:clear
func Clear() bool { return true }
