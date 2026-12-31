// SPDX-License-Identifier: MIT
// Derived from the smart contract library of Folks Finance, Copyright (c) 2025
// Folks Finance Private Foundation.
// License: MIT, see the file ../LICENSE.library.
// Source: folks_contracts/library/AccessControl.py,
// github.com/Folks-Finance/algorand-smart-contract-library at
// 3a82609cde9c93b85b48b72f5d31937f1c295012.
// Changed on 2026-12-28: rewritten in TealGo.

// Package roles is for a contract that sets who is the admin of a role. It also
// has the methods for roles of a contract without package upgrade.
//
//tealgo:package
package roles

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"

type RoleAdminChanged struct {
	Role   [16]byte
	Before [16]byte
	After  [16]byte
}

// SetAdmin does not ask who calls.
func SetAdmin(what, admin [16]byte) {
	before := folks.AdminOf(what)
	folks.PutAdmin(what, admin)
	Emit(RoleAdminChanged{Role: what, Before: before, After: admin})
}

func roleArg() [16]byte { return Decode[[16]byte](folks.Wide(1, 16)) }

// Call runs a method of the library, or returns false if it is none of them.
func Call() bool {
	switch txn.ApplicationArgs[0] {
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
