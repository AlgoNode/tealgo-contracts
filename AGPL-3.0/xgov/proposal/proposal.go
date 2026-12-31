// SPDX-License-Identifier: AGPL-3.0-only
// Derived from the xGov contracts, Copyright Algorand Foundation, the author that
// its pyproject.toml names.
// License: GNU Affero General Public License version 3 (AGPL-3.0), see the file
// ../LICENSE. No warranty.
// Source: smart_contracts/proposal/contract.py,
// github.com/algorandfoundation/xgov-beta-sc at
// ec0f3c22eedfde811439ffeeb8a21013b5cb6ddf (v1.0.0),
// 5bbfc2d4891c2020002b3012314bff016af0291c (v2.0.0) and
// e6e3d4866c83d3bd56368d61d028c9b473931ac1 (v3.0.0).
// Changed on 2026-12-26: rewritten in TealGo, 2026-12-28: moved out of
// the three ports, 2026-12-30: moved here, with the syntax of today.

// Package proposal has what all three releases of the xGov Proposal share: the
// state, the settings of the Registry, who may call, the money, and the methods
// drop and delete. The contracts are v1.go, v2.go and v3.go.
//
//tealgo:package
package proposal

import "tealgo/send"

// Status of a proposal.
const (
	Empty     uint64 = 0 // created and not described yet
	Draft     uint64 = 10
	Submitted uint64 = 20 // waits until all voters have a box
	Voting    uint64 = 25
	Approved  uint64 = 30
	Rejected  uint64 = 40
	Reviewed  uint64 = 45 // the council did not object
	Funded    uint64 = 50
	Blocked   uint64 = 60 // the council objected
)

// Category by the requested amount.
const (
	Small  uint64 = 10
	Medium uint64 = 20
)

const (
	proactive   uint64 = 10
	retroactive uint64 = 20
)

const (
	titleMax uint64 = 123
	Whole    uint64 = 10_000 // basis points
)

// metadata is the name of the box with the description.
const metadata bytes = "M"

// The Registry shows these answers instead of failing.
const (
	WrongStatus  bytes = "ERR:Wrong Proposal Status or finalized"
	VotingOver   bytes = "ERR:Voting Period Expired"
	UnknownVoter bytes = "ERR:Voter not found"
	VotersLeft   bytes = "ERR:There are voters assigned to this proposal"
)

// The proposer is an address and the committee a hash. Neither width is
// checked when they are read.
var Proposer = Global[bytes]("proposer")
var Registry = Global[uint64]("registry_app_id")

// Copied from the Registry at creation.
var Committee = Global[bytes]("committee_id")
var Members = Global[uint64]("committee_members")
var MemberVotes = Global[uint64]("committee_votes")

var OpenedAt = Global[uint64]("open_timestamp")
var SubmittedAt = Global[uint64]("submission_timestamp")
var VoteOpenedAt = Global[uint64]("vote_opening_timestamp")

var Status = Global[uint64]("status")
var Finalized = Global[uint64]("finalized")
var Uploaded = Global[uint64]("metadata_uploaded")

var Title = Global[bytes]("title")
var Category = Global[uint64]("funding_category")
var Focus = Global[uint64]("focus")
var FundingType = Global[uint64]("funding_type")
var Requested = Global[uint64]("requested_amount")

// The deposit, zero after it was paid back or taken.
var Locked = Global[uint64]("locked_amount")

// Votes of the voters that have a box.
var AssignedVotes = Global[uint64]("assigned_votes")

var Voted = Global[uint64]("voted_members")
var Approvals = Global[uint64]("approvals")
var Rejections = Global[uint64]("rejections")
var Nulls = Global[uint64]("nulls")

// Reasons for which a call can fail at several places.
var (
	ErrAction      = errors.New("action")
	ErrStatus      = errors.New("status")
	ErrSetting     = errors.New("missing setting")
	ErrDescription = errors.New("no description")
	ErrVotes       = errors.New("no votes")
)

// Schema checks the size of the state at a creation, also at one that the
// router then refuses.
func Schema(integers uint64) {
	self := Group(txn.GroupIndex)
	Assert(self.GlobalNumByteSlice == 3, "global byte slices")
	Assert(self.GlobalNumUint == integers, "global integers")
	Assert(self.LocalNumByteSlice == 0, "local byte slices")
	Assert(self.LocalNumUint == 0, "local integers")
}

// Results.

// Text is a string as in a result.
func Text(s bytes) bytes { return Itob(len(s))[6:] + s }

// Answer returns the reason why the call did nothing, or an empty string.
func Answer(problem bytes) { Log("\x15\x1f\x7c\x75" + Text(problem)) }

// Settings of the Registry.

func Setting(key bytes) uint64 {
	value, exists := OtherGlobalRaw(Registry, key)
	Assert(exists, ErrSetting)
	return CellUint(value)
}

func SettingBytes(key bytes) bytes {
	value, exists := OtherGlobalRaw(Registry, key)
	Assert(exists, ErrSetting)
	return CellBytes(value)
}

func NotPaused() { Assert(Setting("paused_registry") == 0, "registry is paused") }

// Who calls.

func ByProposer() { Assert(AddressBytes(txn.Sender) == Proposer, "proposer only") }

func ByRegistry() { Assert(app.CallerID == Registry, "registry only") }

func ByDaemon() {
	Assert(txn.Sender == AsAddress(SettingBytes("xgov_daemon")), "daemon only")
}

func OwnDraft() {
	ByProposer()
	Assert(Status == Draft && Finalized == 0, ErrStatus)
}

// Send costs the contract nothing but the amount. The caller pays all fees.
func Send(to address, amount uint64) { send.Payment(to, amount, 0) }

// Release pays the deposit back or to the Registry.
func Release(to address) {
	Send(to, Locked)
	Locked = 0
}

func Treasury() address {
	who, exists := AppParam(Registry, AppAddress)
	Assert(exists, "registry is missing")
	return who
}

func Balance() uint64 {
	all, exists := AccountParam(app.Address, AcctBalance)
	Assert(exists, "no balance")
	return all
}

// Deposit checks a request and the payment for it. It returns the amount that
// the proposer has to leave with the contract.
func Deposit(payment uint64, name bytes, kind, amount uint64) uint64 {
	Assert(len(name) <= titleMax, "title is too long")
	Assert(name != "", "title is empty")
	Assert(kind == proactive || kind == retroactive, "funding type")
	least := Setting("min_requested_amount")
	most := Setting("max_requested_amount_large")
	Assert(amount >= least, "amount is too low")
	Assert(amount <= most, "amount is too high")
	deposit := amount * Setting("proposal_commitment_bps") / Whole
	Assert(AddressBytes(Group(payment).Sender) == Proposer, "payment sender")
	Assert(Group(payment).Receiver == app.Address, "payment receiver")
	Assert(Group(payment).Amount == deposit, "payment amount")
	return deposit
}

// CategoryOf has the number of the highest category as a parameter, because it
// changed after the first release.
func CategoryOf(amount, large uint64) uint64 {
	first := Setting("max_requested_amount_small")
	second, exists := OtherGlobalRaw(Registry, "max_requested_amount_medium")
	Assert(exists, ErrSetting)
	if amount <= first {
		return Small
	}
	if amount <= CellUint(second) {
		return Medium
	}
	return large
}

// Describe stores the description anew or appends to it. The first release
// takes the length that the caller claims.
func Describe(part bytes, added uint64, first bool) {
	Uploaded = 1
	if first {
		_ = BoxDelete(metadata)
		BoxPut(metadata, part)
	} else {
		size, exists := BoxLen(metadata)
		Assert(exists, ErrDescription)
		BoxResize(metadata, size+added)
		BoxReplace(metadata, size, part)
	}
}

func Drop() bytes {
	ByRegistry()
	if Status != Draft || Finalized != 0 {
		return WrongStatus
	}
	Release(AsAddress(Proposer))
	_ = BoxDelete(metadata)
	Finalized = 1
	return ""
}

// OnlyThisMethod checks the whole group in its first call. Every other call
// checks the first one. The 16 is the most that a group can have.
func OnlyThisMethod() {
	if txn.GroupIndex == 0 {
		for i := 1; i < min(global.GroupSize, 16); i++ {
			sameMethod(i)
		}
	} else {
		sameMethod(0)
	}
}

func sameMethod(at uint64) {
	Assert(Group(at).ApplicationID == app.ID, "another application")
	Assert(Group(at).ApplicationArgs[0] == txn.ApplicationArgs[0], "another method")
}

// Count stores the result of the vote.
func Count(good bool) {
	if good {
		Status = Approved
	} else {
		Status = Rejected
		Release(AsAddress(Proposer))
	}
}

func Remove() {
	ByDaemon()
	Assert(Finalized != 0, "not finalized")
	_ = BoxDelete(metadata)
	to := Treasury()
	Send(to, Balance())
}
