// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/logic-signatures.md.
// Translated to a TealGo signature program, 2026-12-27.

//tealgo:lsig
package lowfee

// This is no complete program, do not sign it. Like the original it shows one
// check, the limit of the fee. Whoever holds the signature can send all money of
// the account to anywhere, close it or take it over with a rekey, so the
// directive has to allow that. A program to use calls lsig.NoRekey, NoClose and
// NoAssetClose of tealgo/lsig too, and fixes the kind, the receiver and the
// amount. See examples/testdata/subscription.go.
//
//tealgo:sign any allow=rekey,close,asset-close
func Approve() bool { return txn.Fee <= 1_000 }
