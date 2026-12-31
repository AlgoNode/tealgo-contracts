//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"fmt"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

func u(n uint64) basics.TealValue { return basics.TealValue{Type: basics.TealUintType, Uint: n} }

func s(b string) basics.TealValue { return basics.TealValue{Type: basics.TealBytesType, Bytes: b} }

// fixture opens one ledger for a build and saves its record at the end.
func fixture(t *testing.T, name string, use func(w *world, c *compiled)) {
	c := built(t, name)
	w := open(t, "TealGo", c.pair)
	defer w.l.Close()
	use(w, c)
	save(t, t.Name(), w.records)
	peak := 0
	for _, r := range w.records {
		peak = max(peak, r.Cost)
	}
	t.Logf("%s: %d groups, %d + %d bytes, peak cost %d", name, len(w.records), len(c.pair.approval), len(c.clear), peak)
}

func (w *world) create(uints, byteSlices, localUints, localBytes uint64, sel string, args ...[]byte) tx.Transaction {
	a := w.app(0, sel, args...)
	a.ApplicationID = 0
	a.ApprovalProgram, a.ClearStateProgram = w.code.approval, w.code.clear
	a.GlobalStateSchema = basics.StateSchema{NumUint: uints, NumByteSlice: byteSlices}
	a.LocalStateSchema = basics.StateSchema{NumUint: localUints, NumByteSlice: localBytes}
	return a
}

// discarded is the outcome of a group whose clear program fails. The ledger
// approves the group and removes the local state all the same.
const discarded = "discarded"

// clears checks that each clear program of an approved group ran, and that it
// approved or, if discarded is true, failed. Nothing else tells these apart.
func (w *world) clears(r simulation.TxnGroupResult, discarded bool) {
	w.t.Helper()
	for i, a := range r.Txns {
		if a.Txn.Txn.OnCompletion != tx.ClearStateOC || a.Txn.Txn.ApplicationID == 0 {
			continue
		}
		if tr := a.Trace; tr.ClearStateRollback != discarded || !discarded && len(tr.ClearStateProgramTrace) == 0 {
			w.t.Fatalf("clear program of member %d: rollback %t %s, %d instructions", i, tr.ClearStateRollback, tr.ClearStateRollbackError, len(tr.ClearStateProgramTrace))
		}
	}
}

// ends asserts the outcome class and, for failures, the source operation.
func (w *world) ends(c *compiled, outcome, site string, group ...tx.Transaction) simulation.TxnGroupResult {
	w.t.Helper()
	failing := outcome == discarded
	if failing {
		outcome = "approve"
	}
	target := w.id
	if group[0].ApplicationID == 0 {
		target = 0
	}
	name := fmt.Sprintf("%02d.%s.%s", len(w.records), outcome, site)
	r := w.runAt(target, name, group...)
	last := &w.records[len(w.records)-1]
	if last.Result.Outcome != outcome {
		w.t.Fatalf("%s: got %s: %s", name, last.Result.Outcome, r.FailureMessage)
	}
	if outcome == "approve" {
		w.clears(r, failing)
	}
	if outcome == "trap" || site != "" {
		last.Result.Site = c.site(w.t, failurePC(*last)) // TestOtherRecords compares it
	}
	if site != "" && oneLine(last.Result.Site) != oneLine(site) {
		w.t.Fatalf("%s: failed at %q: %s", name, last.Result.Site, r.FailureMessage)
	}
	return r
}

func logs(r simulation.TxnGroupResult) []string { return r.Txns[0].Txn.EvalDelta.Logs }

func (w *world) holds(want map[string]basics.TealValue) {
	w.t.Helper()
	got := w.state()
	if len(got) != len(want) {
		w.t.Fatalf("state %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			w.t.Fatalf("key %s holds %v, want %v", k, got[k], v)
		}
	}
}

func sameLogs(t *testing.T, r simulation.TxnGroupResult, want ...string) {
	t.Helper()
	got := logs(r)
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Fatalf("logs %q, want %q", got, want)
	}
}

// tealBytes is a TEAL instruction that pushes b.
func tealBytes(b []byte) string { return fmt.Sprintf("byte 0x%x", b) }
