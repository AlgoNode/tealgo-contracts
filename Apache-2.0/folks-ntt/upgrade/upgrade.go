// SPDX-License-Identifier: MIT
// Derived from the smart contract library of Folks Finance, Copyright (c) 2025
// Folks Finance Private Foundation.
// License: MIT, see the file ../LICENSE.library.
// Source: folks_contracts/library/Upgradeable.py, Initialisable.py and
// extensions/InitialisableWithCreator.py,
// github.com/Folks-Finance/algorand-smart-contract-library at
// 3a82609cde9c93b85b48b72f5d31937f1c295012.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package upgrade has one initialisation and upgrades with a waiting time.
//
//tealgo:package
package upgrade

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"
import "tealgo/tx"
import "tealgo/ledger"

const twoWeeks = 2 * ledger.Week

var (
	errUpdate      = errors.New("update action")
	errCreator     = errors.New("Caller must be the contract creator")
	errAgain       = errors.New("Contract already initialised")
	errStarted     = errors.New("Uninitialised contract")
	errLongDelay   = errors.New("Delay exceeds maximum allowed")
	errSoon        = errors.New("Must schedule at least min upgrade delay time in future")
	errUnscheduled = errors.New("Upgrade not scheduled")
	errEarly       = errors.New("Schedule complete ts not met")
	errProgram     = errors.New("Invalid program SHA256")
)

var initialised = Global[uint64]("is_initialised")
var version = Global[uint64]("version")
var delay = Global[bytes]("min_upgrade_delay")
var scheduled = Global[bytes]("scheduled_contract_upgrade")

// The least time between scheduling and completing an upgrade is After from
// the time From on, and Before until then.
type delays struct {
	Before uint64
	After  uint64
	From   uint64
}

type upgrade struct {
	Program [32]byte
	Time    uint64
}

type MinimumUpgradeDelayChange struct {
	Delay uint64
	Time  uint64
}

type UpgradeScheduled struct {
	Program [32]byte
	Time    uint64
}

type UpgradeCancelled struct {
	Program [32]byte
	Time    uint64
}

type UpgradeCompleted struct {
	Program [32]byte
	Version uint64
}

// Fresh and First begin every creation. Two classes of the library mark the
// contract as new, so the originals do it twice, before or after the version.
func Fresh() { initialised = 0 }

func First() { version = 1 }

// Create is what the library does in the creating method.
func Create(least uint64) {
	Assert(least <= twoWeeks, errLongDelay)
	delay = Encode(delays{After: least})
}

// Initialise works once in each version, for the creator.
func Initialise() {
	Assert(txn.Sender == app.Creator, errCreator)
	Assert(initialised == 0, errAgain)
	initialised = 1
}

func OnlyInitialised() { Assert(initialised != 0, errStarted) }

func onlyUpgrader() {
	OnlyInitialised()
	folks.Only(folks.UpgradeAdmin())
}

func activeDelay() uint64 {
	d := Decode[delays](delay)
	if global.LatestTimestamp >= d.From {
		return d.After
	}
	return d.Before
}

func checkTime(time uint64) {
	Assert(time >= global.LatestTimestamp+activeDelay(), errSoon)
}

func planned() upgrade {
	Assert(scheduled.Exists(), errUnscheduled)
	return Decode[upgrade](scheduled)
}

// Complete installs the program of the call if its digest is the scheduled one.
func Complete() {
	Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, errUpdate)
	onlyUpgrader()
	plan := planned()
	Assert(global.LatestTimestamp >= plan.Time, errEarly)
	call := Group(txn.GroupIndex)
	program := "approval"
	for i := range call.NumApprovalProgramPages {
		program += Hash(sha256, call.ApprovalProgramPages[i])
	}
	program += "clear"
	for i := range call.NumClearStateProgramPages {
		program += Hash(sha256, call.ClearStateProgramPages[i])
	}
	Assert(Encode(plan.Program) == Hash(sha256, program), errProgram)
	scheduled.Delete()
	version++
	initialised = 0
	Emit(UpgradeCompleted{Program: plan.Program, Version: version})
}

func roleArg() [16]byte { return Decode[[16]byte](folks.Wide(1, 16)) }

// Call runs a method of the library, or returns false if it is none of them.
func Call() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("update_min_upgrade_delay(uint64,uint64)void"):
		least := folks.Number(1)
		time := folks.Number(2)
		onlyUpgrader()
		Assert(least <= twoWeeks, errLongDelay)
		checkTime(time)
		d := Decode[delays](delay)
		if global.LatestTimestamp >= d.From {
			d.Before = d.After
			delay = Encode(d)
		}
		d.After = least
		delay = Encode(d)
		d.From = time
		delay = Encode(d)
		Emit(MinimumUpgradeDelayChange{Delay: least, Time: time})
	case Selector("schedule_contract_upgrade(byte[32],uint64)void"):
		program := Decode[[32]byte](folks.Wide(1, 32))
		time := folks.Number(2)
		onlyUpgrader()
		checkTime(time)
		scheduled = Encode(upgrade{Program: program, Time: time})
		Emit(UpgradeScheduled{Program: program, Time: time})
	case Selector("cancel_contract_upgrade()void"):
		onlyUpgrader()
		plan := planned()
		scheduled.Delete()
		Emit(UpgradeCancelled{Program: plan.Program, Time: global.LatestTimestamp})
	case Selector("upgradable_admin_role()byte[16]"):
		folks.Return(folks.UpgradeRole)
	case Selector("max_for_min_upgrade_delay()uint64"):
		folks.Return(Itob(twoWeeks))
	case Selector("get_active_min_upgrade_delay()uint64"):
		folks.Return(Itob(activeDelay()))
	case Selector("grant_role(byte[16],address)void"):
		what := roleArg()
		folks.GrantBySender(what, folks.Person(2))
	case Selector("revoke_role(byte[16],address)void"):
		what := roleArg()
		who := folks.Person(2)
		folks.Only(folks.AdminOf(what))
		folks.Revoke(what, who)
	case Selector("renounce_role(byte[16])void"):
		folks.Revoke(roleArg(), txn.Sender)
	case Selector("default_admin_role()byte[16]"):
		folks.Return(Encode(folks.Admin()))
	case Selector("has_role(byte[16],address)bool"):
		what := roleArg()
		folks.Return(Encode(folks.Has(what, folks.Person(2))))
	case Selector("get_role_admin(byte[16])byte[16]"):
		folks.Return(Encode(folks.AdminOf(roleArg())))
	default:
		return false
	}
	return true
}
