// SPDX-License-Identifier: MIT
// Derived from the smart contract library of Folks Finance, Copyright (c) 2025
// Folks Finance Private Foundation.
// License: MIT, see the file LICENSE beside this one.
// Source: folks_contracts/library/AccessControl.py,
// github.com/Folks-Finance/algorand-smart-contract-library at
// 3a82609cde9c93b85b48b72f5d31937f1c295012.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package folks has roles for accounts and reads the arguments of calls. The
// contracts of the bridge share it.
//
//tealgo:package
package folks

// A role is the first 16 bytes of the keccak256 of its name. Whoever has the
// role of zeros can grant and revoke every role that names no other admin.
// This is UPGRADEABLE_ADMIN.
const UpgradeRole bytes = "\xcf\x8c\xd3\x27\xb8\xa2\xe8\xe0\x51\x2a\x39\x6d\xba\x9f\x00\x7b"

var ErrRole = errors.New("Access control unauthorised account")

type holder struct {
	Role    [16]byte
	Account address
}

// Only the manager of the transceivers sets the admin of a role.
var admins = BoxMap[[16]byte, [16]byte]("role_")

// Only true is ever stored.
var holders = BoxMap[holder, bool]("address_roles_")

type RoleGranted struct {
	Role    [16]byte
	Account address
	Sender  address
}

type RoleRevoked struct {
	Role    [16]byte
	Account address
	Sender  address
}

func Admin() [16]byte { return [16]byte{} }

func UpgradeAdmin() [16]byte { return Decode[[16]byte](UpgradeRole) }

func AdminOf(what [16]byte) [16]byte { return admins.GetOr(what, [16]byte{}) }

// PutAdmin does not ask who calls, and leaves the event to package roles.
func PutAdmin(what, admin [16]byte) { admins[what] = admin }

func Has(what [16]byte, who address) bool {
	return holders.Exists(holder{Role: what, Account: who})
}

func Only(what [16]byte) { Assert(Has(what, txn.Sender), ErrRole) }

// Grant does not ask who calls.
func Grant(what [16]byte, who address) {
	if !Has(what, who) {
		holders[holder{Role: what, Account: who}] = true
		Emit(RoleGranted{Role: what, Account: who, Sender: txn.Sender})
	}
}

func Revoke(what [16]byte, who address) {
	if Has(what, who) {
		delete(holders, holder{Role: what, Account: who})
		Emit(RoleRevoked{Role: what, Account: who, Sender: txn.Sender})
	}
}

// GrantBySender needs the admin of the role.
func GrantBySender(what [16]byte, who address) {
	Only(AdminOf(what))
	Grant(what, who)
}
