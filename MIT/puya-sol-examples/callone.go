// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/logic-signatures.md.
// Translated to a TealGo signature program, 2026-12-27.

//tealgo:lsig
package callone

import (
	"tealgo/lsig"
	"tealgo/tx"
)

const (
	called    uint64 = 1234
	maxFee    uint64 = 2_000
	lastRound uint64 = 60_000_000
)

// Approve allows NoOp calls of one application, with no rekey and a capped
// fee, up to a last round. Until then anybody who has the signature can repeat
// the call, so the account can lose all its Algos in fees.
//
//tealgo:sign appl
func Approve() bool {
	lsig.NoRekey()
	lsig.MaxFee(maxFee)
	return txn.ApplicationID == called && txn.OnCompletion == tx.ActionNoOp && txn.LastValid <= lastRound
}
