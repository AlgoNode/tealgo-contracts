//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"github.com/algorand/go-algorand/data/basics"
)

// What the ports of these contracts reserve. A write beyond it traps.
var (
	retiSchema = basics.StateSchema{NumUint: 11, NumByteSlice: 3}
)
