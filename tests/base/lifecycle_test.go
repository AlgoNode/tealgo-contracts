//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	tx "github.com/algorand/go-algorand/data/transactions"
)

// The caller remains at v11 so that only the callee changes.
func (w *world) companion(body string) tx.Transaction {
	a := w.app(0, "")
	a.ApplicationID = 0
	a.ApprovalProgram = teal(w.t, 11, "txn ApplicationID\nbz done\n"+body+"\ndone:\nint 1")
	a.ClearStateProgram = teal(w.t, 11, "int 1")
	id := w.must("setup.companion", a).Txns[0].Txn.ApplyData.ApplicationID
	w.addrs = append(w.addrs, id.Address())
	a = w.app(0, "")
	a.ApplicationID = id
	return a
}
