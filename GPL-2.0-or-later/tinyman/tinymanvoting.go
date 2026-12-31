// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Governance Contracts, (c) 2024 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-governance.
// On its change date, 2026-08-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/proposal_voting/proposal_voting_approval.tl and
// proposal_voting_clear_state.tl, github.com/tinymanorg/tinyman-governance
// at e71136f167c6bf29d00e40f1c87d8cbdd5299033.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package tinymanvoting is the Proposal Voting application of Tinyman
// Governance, mainnet application 2200608887. Accounts with enough voting power
// make proposals, all accounts vote on them with the power they had at that
// moment, and an executor carries out what was accepted. The Vault knows the
// power. A caller names a method by its name, not by a selector.
//
//tealgo:app extra=1
package tinymanvoting

import "tealgo/ledger"
import "tealgo/tx"

const (
	result = "\x15\x1f\x7c\x75"
	// The first bytes of the hash of proposal(byte[59],uint64,uint64,uint64,
	// uint64,uint64,uint64,uint64,uint64,uint64,uint64,bool,bool,bool,bool,
	// address,byte[34],address). Each flag has a byte of its own, unlike ARC-4
	// wants, so this event is no record.
	proposalEvent = "\xb9\x37\x89\x2b"

	votesInBox = 192
)

// Flag is a bool in a byte of its own.
type Flag uint8

const (
	No  Flag = 0
	Yes Flag = 0x80
)

type State uint64

const (
	WaitingForApproval State = iota
	Cancelled
	Pending
	Active
	Defeated
	Succeeded
	Executed
)

var (
	ErrAction          = errors.New("wrong action")
	ErrCreated         = errors.New("already created")
	ErrMethod          = errors.New("no such method")
	ErrManager         = errors.New("only the manager")
	ErrProposalManager = errors.New("only the proposal manager")
	ErrExecutor        = errors.New("only the executor")
	ErrApproved        = errors.New("already approved")
	ErrStarted         = errors.New("voting has a start")
	ErrCancelled       = errors.New("proposal is cancelled")
	ErrExecuted        = errors.New("proposal is executed")
	ErrOver            = errors.New("voting is over")
	ErrNotStarted      = errors.New("voting has no start")
	ErrEarly           = errors.New("voting has not started")
	ErrNotOver         = errors.New("voting is not over")
	ErrQuorum          = errors.New("no quorum")
	ErrRejected        = errors.New("proposal is rejected")
	ErrThreshold       = errors.New("not enough voting power")
	ErrShare           = errors.New("not enough of all voting power")
	ErrExists          = errors.New("proposal exists")
	ErrVoted           = errors.New("already voted")
	ErrNoPower         = errors.New("no voting power")
	ErrVote            = errors.New("no such vote")
	ErrDuration        = errors.New("duration is zero")
	ErrPercent         = errors.New("more than 100 percent")
	ErrDisabled        = errors.New("already disabled")
)

var vaultAppID = Global[uint64]("vault_app_id")
var proposalIndexCounter = Global[uint64]("proposal_index_counter")
var votingDelay = Global[uint64]("voting_delay")
var votingDuration = Global[uint64]("voting_duration")
var proposalThreshold = Global[uint64]("proposal_threshold")
var proposalThresholdNumerator = Global[uint64]("proposal_threshold_numerator")
var quorumThreshold = Global[uint64]("quorum_threshold")
var manager = Global[address]("manager")
var proposalManager = Global[address]("proposal_manager")
var approvalRequirement = Global[uint64]("approval_requirement")

type Proposal struct {
	Index                    uint64
	CreationTimestamp        uint64
	VotingStartTimestamp     uint64
	VotingEndTimestamp       uint64
	SnapshotTotalVotingPower uint64
	VoteCount                uint64
	QuorumThreshold          uint64
	AgainstVotingPower       uint64
	ForVotingPower           uint64
	AbstainVotingPower       uint64
	IsApproved               Flag
	IsCancelled              Flag
	IsExecuted               Flag
	IsQuorumReached          Flag
	Proposer                 address
	ExecutionHash            [34]byte
	Executor                 address
}

// Sheet names a box with the votes of an account, one bit for each proposal.
type Sheet struct {
	Account address
	Box     uint64
}

// The name of a proposal is its CID in base32, worked out by the caller.
var proposals = BoxMap[[59]byte, Proposal]("p")
var attendance = BoxMap[Sheet, [192]bool]("a")

// Events have the names of the original.
type set_manager struct{ NewManager address }

type set_proposal_manager struct{ NewProposalManager address }

type create_proposal struct {
	User       address
	ProposalID [59]byte
}

type approve_proposal struct {
	User       address
	ProposalID [59]byte
}

type cancel_proposal struct {
	User       address
	ProposalID [59]byte
}

type execute_proposal struct {
	User       address
	ProposalID [59]byte
}

type cast_vote struct {
	User        address
	ProposalID  [59]byte
	Vote        uint64
	VotingPower uint64
}

type set_voting_delay struct{ NewVotingDelay uint64 }

type set_voting_duration struct{ NewVotingDuration uint64 }

type set_proposal_threshold struct{ NewProposalThreshold uint64 }

type set_proposal_threshold_numerator struct{ NewProposalThresholdNumerator uint64 }

type set_quorum_threshold struct{ NewQuorumThreshold uint64 }

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication(number(1))
	case "update_application":
		Assert(txn.OnCompletion == tx.ActionUpdateApplication, ErrAction)
		onlyManager()
	case "cast_vote":
		called()
		castVote(proposalID(), number(2), txn.ApplicationArgs[3])
	case "create_proposal":
		called()
		createProposal(proposalID(), Decode[[34]byte](txn.ApplicationArgs[2]), who(3))
	case "increase_budget":
		called()
		increaseBudget(number(1))
	case "get_proposal":
		called()
		getProposal(proposalID())
	case "has_voted":
		called()
		hasVoted(proposalID(), who(2))
	case "approve_proposal":
		called()
		approveProposal(proposalID())
	case "cancel_proposal":
		called()
		cancelProposal(proposalID())
	case "execute_proposal":
		called()
		executeProposal(proposalID())
	case "get_box":
		called()
		data, _ := BoxGet(txn.ApplicationArgs[1])
		Log(result + Encode(data))
	case "set_manager":
		called()
		next := who(1)
		onlyManager()
		manager = next
		Emit(set_manager{NewManager: next})
	case "set_proposal_manager":
		called()
		next := who(1)
		onlyManager()
		proposalManager = next
		Emit(set_proposal_manager{NewProposalManager: next})
	case "set_voting_delay":
		called()
		delay := number(1)
		onlyProposalManager()
		votingDelay = delay
		Emit(set_voting_delay{NewVotingDelay: delay})
	case "set_voting_duration":
		called()
		duration := number(1)
		onlyProposalManager()
		Assert(duration != 0, ErrDuration)
		votingDuration = duration
		Emit(set_voting_duration{NewVotingDuration: duration})
	case "set_proposal_threshold":
		called()
		threshold := number(1)
		onlyProposalManager()
		proposalThreshold = threshold
		Emit(set_proposal_threshold{NewProposalThreshold: threshold})
	case "set_proposal_threshold_numerator":
		called()
		numerator := number(1)
		onlyProposalManager()
		Assert(numerator <= 100, ErrPercent)
		proposalThresholdNumerator = numerator
		Emit(set_proposal_threshold_numerator{NewProposalThresholdNumerator: numerator})
	case "set_quorum_threshold":
		called()
		threshold := number(1)
		onlyProposalManager()
		quorumThreshold = threshold
		Emit(set_quorum_threshold{NewQuorumThreshold: threshold})
	case "disable_approval_requirement":
		called()
		onlyProposalManager()
		Assert(approvalRequirement != 0, ErrDisabled)
		approvalRequirement = 0
		Log("\xe1\x79\x02\xb5") // disable_approval_requirement()
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func called() { Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func proposalID() [59]byte { return Decode[[59]byte](txn.ApplicationArgs[1]) }

func who(i uint64) address { return Decode[address](txn.ApplicationArgs[i]) }

func onlyManager() { Assert(txn.Sender == manager, ErrManager) }

func onlyProposalManager() { Assert(txn.Sender == proposalManager, ErrProposalManager) }

func createApplication(vault uint64) {
	vaultAppID = vault
	proposalIndexCounter = 0
	votingDelay = 2                     // voting starts at this midnight after the approval
	votingDuration = 7                  // and lasts for so many days
	proposalThreshold = 450_000_000_000 // power that a proposer needs
	proposalThresholdNumerator = 0      // and its share in percent
	quorumThreshold = 2_250_000_000_000 // power for or abstaining that makes a quorum
	approvalRequirement = 1
	manager = txn.Sender
	proposalManager = txn.Sender
}

// increaseBudget calls the Vault as often as the caller asks for. Each call
// brings opcode budget and lets the group read more of the boxes.
func increaseBudget(calls uint64) {
	for range calls {
		itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"increase_budget"}, Fee: 0})
	}
}

func approveProposal(id [59]byte) {
	onlyProposalManager()
	proposal := proposals[id]
	Assert(proposal.IsApproved == No, ErrApproved)
	Assert(proposal.VotingStartTimestamp == 0, ErrStarted)
	Assert(proposal.IsCancelled == No, ErrCancelled)
	start, end := votingTimes()
	proposals.Part(id).IsApproved = Yes
	proposals.Part(id).VotingStartTimestamp = start
	proposals.Part(id).VotingEndTimestamp = end
	report(id)
	Emit(approve_proposal{User: txn.Sender, ProposalID: id})
}

func cancelProposal(id [59]byte) {
	onlyProposalManager()
	proposal := proposals[id]
	Assert(proposal.IsCancelled == No, ErrCancelled)
	Assert(proposal.IsExecuted == No, ErrExecuted)
	Assert(global.LatestTimestamp < proposal.VotingEndTimestamp || proposal.VotingEndTimestamp == 0, ErrOver)
	proposals.Part(id).IsCancelled = Yes
	report(id)
	Emit(cancel_proposal{User: txn.Sender, ProposalID: id})
}

func executeProposal(id [59]byte) {
	proposal := proposals[id]
	Assert(proposal.VotingEndTimestamp != 0, ErrNotStarted)
	Assert(proposal.VotingEndTimestamp < global.LatestTimestamp, ErrNotOver)
	Assert(proposal.IsCancelled == No, ErrCancelled)
	Assert(proposal.IsExecuted == No, ErrExecuted)
	Assert(proposal.IsQuorumReached == Yes, ErrQuorum)
	Assert(proposal.ForVotingPower > proposal.AgainstVotingPower, ErrRejected)
	Assert(proposal.Executor == txn.Sender, ErrExecutor)
	proposals.Part(id).IsExecuted = Yes
	report(id)
	Emit(execute_proposal{User: txn.Sender, ProposalID: id})
}

func createProposal(id [59]byte, executionHash [34]byte, executor address) {
	user := txn.Sender
	power := votingPower(user)
	total := totalVotingPower()
	Assert(power >= proposalThreshold, ErrThreshold)
	Assert(Big(power)*Big(100) >= Big(total)*Big(proposalThresholdNumerator), ErrShare)

	Assert(proposals.Create(id), ErrExists)
	proposals.Part(id).Index = proposalIndexCounter
	proposals.Part(id).CreationTimestamp = global.LatestTimestamp
	proposals.Part(id).SnapshotTotalVotingPower = total
	proposals.Part(id).Proposer = user
	proposals.Part(id).QuorumThreshold = quorumThreshold
	proposals.Part(id).ExecutionHash = executionHash
	proposals.Part(id).Executor = executor
	if approvalRequirement == 0 {
		start, end := votingTimes()
		proposals.Part(id).VotingStartTimestamp = start
		proposals.Part(id).VotingEndTimestamp = end
	}
	proposalIndexCounter++
	report(id)
	Emit(create_proposal{User: user, ProposalID: id})
}

func castVote(id [59]byte, vote uint64, powerIndex bytes) {
	user, now := txn.Sender, global.LatestTimestamp
	proposal := proposals[id]
	Assert(proposal.IsCancelled == No, ErrCancelled)
	Assert(proposal.VotingStartTimestamp != 0, ErrNotStarted)
	Assert(proposal.VotingStartTimestamp <= now, ErrEarly)
	Assert(now < proposal.VotingEndTimestamp, ErrOver)

	sheet, place := voteOf(user, proposal.Index)
	_ = attendance.Create(sheet)
	Assert(!attendance.Part(sheet)[place], ErrVoted)
	attendance.Part(sheet)[place] = true

	power := votingPowerAt(user, proposal.CreationTimestamp, powerIndex)
	Assert(power != 0, ErrNoPower)
	switch vote {
	case 0:
		proposals.Part(id).AgainstVotingPower = proposal.AgainstVotingPower + power
	case 1:
		proposal.ForVotingPower += power
		proposals.Part(id).ForVotingPower = proposal.ForVotingPower
	case 2:
		proposal.AbstainVotingPower += power
		proposals.Part(id).AbstainVotingPower = proposal.AbstainVotingPower
	default:
		panic(ErrVote)
	}
	if proposal.QuorumThreshold <= proposal.ForVotingPower+proposal.AbstainVotingPower {
		proposals.Part(id).IsQuorumReached = Yes
	}
	proposals.Part(id).VoteCount = proposal.VoteCount + 1
	report(id)
	Emit(cast_vote{User: user, ProposalID: id, Vote: vote, VotingPower: power})
}

func getProposal(id [59]byte) {
	proposal := proposals[id]
	Log(result + Encode(proposal) + Itob(uint64(proposal.State())))
}

func hasVoted(id [59]byte, user address) {
	sheet, place := voteOf(user, proposals.Part(id).Index)
	voted := attendance.Exists(sheet) && attendance.Part(sheet)[place]
	Log(result + Encode(voted))
}

// voteOf is the box and the bit for the vote of an account on a proposal.
func voteOf(user address, index uint64) (Sheet, uint64) {
	return Sheet{Account: user, Box: index / votesInBox}, index % votesInBox
}

// votingTimes lets the voting begin some days after the next midnight.
func votingTimes() (start, end uint64) {
	start = global.LatestTimestamp/ledger.Day*ledger.Day + ledger.Day + votingDelay*ledger.Day
	end = start + votingDuration*ledger.Day
	return
}

// report logs the proposal after each change.
func report(id [59]byte) { Log(proposalEvent + Encode(id) + Encode(proposals[id])) }

func (p Proposal) State() State {
	now := global.LatestTimestamp
	switch {
	case p.IsCancelled == Yes:
		return Cancelled
	case p.IsExecuted == Yes:
		return Executed
	case p.VotingStartTimestamp == 0:
		return WaitingForApproval
	case now < p.VotingStartTimestamp:
		return Pending
	case now < p.VotingEndTimestamp:
		return Active
	case p.IsQuorumReached == No, p.ForVotingPower <= p.AgainstVotingPower:
		return Defeated
	}
	return Succeeded
}

func votingPower(user address) uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_tiny_power_of", AddressBytes(user)}, Fee: 0})
	return ExtractUint64(InnerField(0, LastLog), 4)
}

func votingPowerAt(user address, timestamp uint64, powerIndex bytes) uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_tiny_power_of_at", AddressBytes(user), Itob(timestamp), powerIndex}, Fee: 0})
	return ExtractUint64(InnerField(0, LastLog), 4)
}

func totalVotingPower() uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_total_tiny_power"}, Fee: 0})
	return ExtractUint64(InnerField(0, LastLog), 4)
}
