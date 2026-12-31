//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	tx "github.com/algorand/go-algorand/data/transactions"
)

func (w *world) reject(name string, group ...tx.Transaction) {
	w.t.Helper()
	if w.run(name, group...).FailureMessage == "" {
		w.t.Fatalf("%s %s unexpectedly approved", w.arm, name)
	}
}
