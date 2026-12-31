// SPDX-License-Identifier: AGPL-3.0-only
// Derived from the xGov contracts, Copyright Algorand Foundation, the author that
// its pyproject.toml names.
// License: GNU Affero General Public License version 3 (AGPL-3.0), see the file
// LICENSE. No warranty.
// Source: smart_contracts/proposal/contract.py,
// github.com/algorandfoundation/xgov-beta-sc at
// 5bbfc2d4891c2020002b3012314bff016af0291c (v2.0.0).
// Changed on 2026-12-26: rewritten in TealGo, 2026-12-28: calls the library
// and shared packages, 2026-12-30: moved here, with the syntax of today.

// Package proposal is the xGov Proposal. A Registry creates one application
// for each request for a grant. The proposer describes the request, the
// committee votes on it through the Registry, and the council can still block
// it. The contract holds the proposer's deposit and one box for each voter who
// has not voted. The manual router keeps the order of checks of the original.
//
//tealgo:app global=26,3 extra=2
package proposal

import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/xgov/later"
import "github.com/AlgoNode/tealgo-contracts/AGPL-3.0/xgov/proposal"
import "tealgo/tx"

// The Registry shows these answers instead of failing.
const (
	tooManyVotes bytes = "ERR:Votes exceeded"
	noCommittee  bytes = "ERR:Empty Committee ID"
)

// Vote is logged for each voter, with the totals after it.
type Vote struct {
	Voter           address
	TotalVoters     uint32
	TotalApprovals  uint32
	TotalRejections uint32
	TotalNulls      uint32
}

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
//tealgo:wire call NoOp get_voter_box(address)(uint64,bool)
//tealgo:wire call NoOp get_voting_state()(uint32,uint32,uint32,uint32,uint32,uint32,bool,bool,bool,bool)
//tealgo:wire call NoOp op_up()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		later.Initialize(26)
		later.InitializeSums()
	}
	if txn.ApplicationArgs[0] == Selector("delete()void") {
		Assert(txn.OnCompletion == tx.ActionDeleteApplication && txn.ApplicationID != 0, proposal.ErrAction)
		proposal.Remove()
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, proposal.ErrAction)
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(address)string"), "no method")
		proposal.Answer(create())
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("open(pay,string,uint64,uint64,uint8)void"):
		later.Open()
	case Selector("upload_metadata(byte[],bool)void"):
		upload()
	case Selector("drop()string"):
		proposal.Answer(proposal.Drop())
	case Selector("submit()void"):
		later.Submit()
	case Selector("assign_voters((address,uint64)[])void"):
		later.Assign()
	case Selector("vote(address,uint64,uint64)string"):
		proposal.Answer(vote())
	case Selector("scrutiny()void"):
		scrutiny()
	case Selector("review(bool)void"):
		later.Decide()
	case Selector("fund()string"):
		proposal.Answer(later.Fund())
	case Selector("unassign_voters(address[])void"):
		unassignVoters()
	case Selector("finalize()string"):
		proposal.Answer(later.Finalize())
	case Selector("get_state()(address,uint64,string,uint64,uint64,uint64,uint64,bool,uint64,uint8,uint64,uint64,uint64,byte[32],uint64,uint64,uint64,uint64,uint64,uint64)"):
		getState()
	case Selector("get_voter_box(address)(uint64,bool)"):
		later.GetVoterBox()
	case Selector("get_voting_state()(uint32,uint32,uint32,uint32,uint32,uint32,bool,bool,bool,bool)"):
		getVotingState()
	case Selector("op_up()void"):
		return true
	default:
		Trap()
	}
	return true
}

// A quorum of zero is never reached.
func quorumReached() bool {
	least := later.Quorum
	return proposal.Voted >= least && least != 0
}

// Life of a proposal.

func create() bytes {
	later.Create()
	if proposal.Committee == "" {
		return noCommittee
	}
	return ""
}

func upload() {
	part := later.List(1)
	Assert(len(txn.ApplicationArgs[2]) == 1, later.ErrFlag)
	later.Upload(part, txn.ApplicationArgs[2] != "\x00") // any bit counts here
}

// unassign deletes the box of a voter.
func unassign(who bytes, votes uint64) {
	later.Assigned--
	proposal.AssignedVotes -= votes
	_ = BoxDelete("V" + who)
}

func vote() bytes {
	who := later.Voter(1)
	yes := later.Number(2)
	no := later.Number(3)
	proposal.ByRegistry()
	if proposal.Status != proposal.Voting {
		return proposal.WrongStatus
	}
	if !later.VoteIsOpen() {
		return proposal.VotingOver
	}
	box, exists := BoxGet("V" + who)
	if !exists {
		return proposal.UnknownVoter
	}
	votes := Btoi(box)
	if yes+no > votes {
		return tooManyVotes
	}
	proposal.Voted++
	rest := votes - yes - no
	proposal.Approvals += yes
	proposal.Rejections += no
	proposal.Nulls += rest
	unassign(who, votes)
	Emit(Vote{
		Voter:           AsAddress(who),
		TotalVoters:     Narrow[uint32](proposal.Voted),
		TotalApprovals:  Narrow[uint32](proposal.Approvals),
		TotalRejections: Narrow[uint32](proposal.Rejections),
		TotalNulls:      Narrow[uint32](proposal.Nulls),
	})
	return ""
}

// scrutiny counts after the end of the vote or once everybody has voted.
func scrutiny() {
	later.VoteIsOver()
	later.Count(quorumReached() && later.WeightedQuorumReached() && later.Majority())
}

// unassignVoters lets the daemon correct the assignment. After the vote anyone
// may remove those who did not vote. It skips voters without a box.
func unassignVoters() {
	voters := later.List(32)
	switch proposal.Status {
	case proposal.Submitted:
		proposal.ByDaemon()
	case proposal.Approved, proposal.Rejected:
		Assert(proposal.Finalized == 0, proposal.ErrStatus)
	default:
		panic(proposal.ErrStatus)
	}
	proposal.OnlyThisMethod()
	for at := 0; at < len(voters); at += 32 {
		who := Extract(voters, at, 32)
		if box, exists := BoxGet("V" + who); exists {
			unassign(who, Btoi(box))
		}
	}
}

// Views.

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

// Progress is the result of get_voting_state.
type Progress struct {
	Quorum                uint32
	WeightedQuorum        uint32
	Voters                uint32
	Approvals             uint32
	Rejections            uint32
	Nulls                 uint32
	QuorumReached         bool
	WeightedQuorumReached bool
	Majority              bool
	Plebiscite            bool
}

func getVotingState() {
	Log("\x15\x1f\x7c\x75" + Encode(Progress{
		Quorum:                Narrow[uint32](later.Quorum),
		WeightedQuorum:        Narrow[uint32](later.WeightedQuorum),
		Voters:                Narrow[uint32](proposal.Voted),
		Approvals:             Narrow[uint32](proposal.Approvals),
		Rejections:            Narrow[uint32](proposal.Rejections),
		Nulls:                 Narrow[uint32](proposal.Nulls),
		QuorumReached:         quorumReached(),
		WeightedQuorumReached: later.WeightedQuorumReached(),
		Majority:              later.Majority(),
		Plebiscite:            later.Plebiscite(),
	}))
}

//tealgo:clear
func Clear() bool { return true }
