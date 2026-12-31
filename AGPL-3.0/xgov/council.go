// SPDX-License-Identifier: AGPL-3.0-only
// Derived from the xGov contracts, Copyright Algorand Foundation, the author that
// its pyproject.toml names.
// License: GNU Affero General Public License version 3 (AGPL-3.0), see the file
// LICENSE. No warranty.
// Source: smart_contracts/council/contract.py,
// github.com/algorandfoundation/xgov-beta-sc at
// 591fe306145c7cd1d51e480de4de0949764cec29 (council-v1.1.2-mainnet).
// Changed on 2026-12-27: rewritten in TealGo, 2026-12-28: checks its
// arguments with Decode, 2026-12-30: moved here, with the syntax of today.

// Package council is the xGov Council. Its members decide together whether a
// Proposal that the committee approved is reviewed or blocked. One box marks
// each member. Another one collects the votes on a Proposal until one side has
// more than half of the members. The manual router keeps the order of checks of
// the original.
//
//tealgo:app global=2,0
package council

import "tealgo/tx"

const approved uint64 = 30 // status of a Proposal that waits for the council

const entry uint64 = 33 // bytes of one vote, the member and the flag as sent

var registry = Global[uint64]("registry_app_id")
var members = Global[uint64]("member_count")

// Reasons for which a call can fail at several places.
var (
	ErrAction = errors.New("action")
	ErrMember = errors.New("not a member")
)

// Registry knows which applications are its Proposals.
type Registry interface {
	Is_proposal(id uint64)
}

// Proposal takes the decision.
type Proposal interface {
	Review(block bool)
}

//tealgo:router
//tealgo:wire create NoOp create(uint64)void
//tealgo:wire call UpdateApplication update_council()void
//tealgo:wire call NoOp add_member(address)void
//tealgo:wire call NoOp remove_member(address)void
//tealgo:wire call NoOp vote(uint64,bool)void
//tealgo:wire call NoOp op_up()void
func Approve() bool {
	if txn.ApplicationID == 0 {
		initialize()
	}
	if txn.ApplicationArgs[0] == Selector("update_council()void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, ErrAction)
		by("xgov_manager")
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction)
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint64)void"), "no method")
		create()
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("add_member(address)void"):
		add()
	case Selector("remove_member(address)void"):
		remove()
	case Selector("vote(uint64,bool)void"):
		vote()
	case Selector("op_up()void"):
		return true
	default:
		Trap()
	}
	return true
}

// initialize also runs for a creation that the router then refuses.
func initialize() {
	self := Group(txn.GroupIndex)
	Assert(self.GlobalNumByteSlice == 0, "global byte slices")
	Assert(self.GlobalNumUint == 2, "global integers")
	Assert(self.LocalNumByteSlice == 0, "local byte slices")
	Assert(self.LocalNumUint == 0, "local integers")
	registry = 0
	members = 0
}

func number() uint64 { return Decode[uint64](txn.ApplicationArgs[1]) }

// member is the name of the box of an address in the first argument.
func member() bytes { return "M" + AddressBytes(Decode[address](txn.ApplicationArgs[1])) }

// by asks the Registry who has this role.
func by(role bytes) {
	value, exists := OtherGlobalRaw(registry, role)
	Assert(exists, "missing setting")
	Assert(txn.Sender == AsAddress(CellBytes(value)), "not allowed")
}

func create() {
	id := number()
	Assert(id != 0, "no Registry")
	registry = id
	members = 0
}

func add() {
	name := member()
	by("committee_manager")
	_, exists := BoxLen(name)
	Assert(!exists, "already a member")
	BoxPut(name, "")
	members++
}

func remove() {
	name := member()
	by("committee_manager")
	_, exists := BoxLen(name)
	Assert(exists, ErrMember)
	_ = BoxDelete(name)
	members--
}

// vote opens the box for the first vote on a Proposal. The vote that gives one
// side its majority sends the decision and removes the box.
func vote() {
	id := number()
	Assert(len(txn.ApplicationArgs[2]) == 1, "flag width")
	mine := AddressBytes(txn.Sender) + txn.ApplicationArgs[2]
	_, exists := BoxLen("M" + mine[:32])
	Assert(exists, ErrMember)
	name := "V" + txn.ApplicationArgs[1]
	_, exists = BoxLen(name)
	if !exists {
		Registry{ApplicationID: registry, Fee: 0}.Is_proposal(id)
		status, known := OtherGlobalRaw(id, "status")
		Assert(known, "not a Proposal")
		Assert(CellUint(status) == approved, "status")
		store(name, "\x00\x01"+mine)
		return
	}
	majority := members/2 + 1
	against := GetBit(txn.ApplicationArgs[2], 0)
	votes := Btoi(BoxExtract(name, 0, 2))
	for i := range votes {
		other := BoxExtract(name, i*entry+2, entry)
		Assert(other[:32] != mine[:32], "voted before")
		against += GetBit(other, 256)
	}
	all, _ := BoxGet(name)
	store(name, Replace(all+mine, 0, Itob(votes + 1)[6:]))
	if max(votes+1-against, against) >= majority {
		Proposal{ApplicationID: id, Fee: 0}.Review(against >= majority)
		_ = BoxDelete(name)
	}
}

func store(name, value bytes) {
	_ = BoxDelete(name)
	BoxPut(name, value)
}

//tealgo:clear
func Clear() bool { return true }
