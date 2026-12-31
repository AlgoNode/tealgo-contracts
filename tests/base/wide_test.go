//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
)

// Exponents of two. -1 encodes zero, 256 the maximum uint256.
func inputD(v [6]int) [][]byte {
	var args [][]byte
	for _, p := range v {
		if p == 256 {
			args = append(args, bytes.Repeat([]byte{255}, 32))
		} else {
			args = append(args, power(p))
		}
	}
	return args
}
