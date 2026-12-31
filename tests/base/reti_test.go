//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"testing"
)

func audit(t *testing.T, hash string) []byte {
	return read(t, "M0_EVIDENCE", "audit/programs/"+hash, hash)
}
