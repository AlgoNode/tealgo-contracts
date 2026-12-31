//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

func blob(b []byte) []byte { return append([]byte{byte(len(b) >> 8), byte(len(b))}, b...) }
