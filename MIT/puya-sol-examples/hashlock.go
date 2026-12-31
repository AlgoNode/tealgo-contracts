// SPDX-License-Identifier: MIT
// Derived from puya-sol, Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// docs/src/content/docs/reference/logic-signatures.md.
// Translated to a TealGo signature program, 2026-12-27 and 2026-12-28.

//tealgo:lsig
package hashlock

import "tealgo/lsig"

// SHA-256 of "open sesame".
const digest = FromHex("41ef4bb0b23661e66301aac36066912dac037827b4ae63a7b1165a5aa93ed4eb")

// Like the original it does not limit the fee, which the account pays, and lets
// whoever knows the secret choose the receiver. A program to use calls
// lsig.MaxFee as well and fixes the receiver. The argument has its length in
// front, as an ARC-4 value of the type byte[].
//
//tealgo:sign pay allow=fee
func Approve(argument bytes) bool {
	preimage := Decode[bytes](argument)
	lsig.NoClose()
	lsig.NoRekey()
	return Hash(sha256, preimage) == digest
}
