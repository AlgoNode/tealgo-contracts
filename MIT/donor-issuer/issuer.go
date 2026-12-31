// SPDX-License-Identifier: MIT
// Derived from DonorIssuer, Copyright (c) 2026 m-reynaldo35.
// License: MIT, see the file LICENSE beside this one.
// Source: contracts/sync_committee/bench_app.py, github.com/m-reynaldo35/eth-avm-light-client at a7da8de0.
// Changed on 2026-12-28: rewritten in TealGo.

// Package donorissuer is DonorIssuer, mainnet application 3666047636. It calls
// another application as often as the caller asks for. Each of these inner calls
// gives 700 units of opcode budget to the group, and the caller pays its fee.
//
//tealgo:app
package donorissuer

// Every action runs the same code. The arguments have no selector: the number of
// calls and the application to call.
//
//tealgo:router
//tealgo:wire create NoOp bare
func Approve() bool {
	if txn.ApplicationID != 0 {
		n, donor := Btoi(txn.ApplicationArgs[0]), Btoi(txn.ApplicationArgs[1])
		for n > 0 {
			itxn.Submit(itxn.ApplicationCall{ApplicationID: donor, Fee: 0})
			n--
		}
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }
