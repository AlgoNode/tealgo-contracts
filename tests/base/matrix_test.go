//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// Compare only observable behavior. Keep the executable inputs and all
// diagnostics separately so changes in cost and implementation remain visible.
type behavior struct {
	Outcome, Before, After, Site string
	FailedAt                     simulation.TxnPath
	Ran                          int `json:",omitempty"` // programs on that path below the group that ran
	Fees                         uint64
	Paid                         []uint64
	Effects                      [][]byte
	Writes                       []string
	Clear                        []string
}

type record struct {
	InnerFailurePC int   `json:",omitempty"` // of the tested program, if that is an inner one
	InnerPCs       []int `json:",omitempty"` // last instruction of each inner program on the failed path
	Name           string
	Time           uint64
	Signed         [][]byte
	Inputs         []string
	Result         behavior
	Budget, Cost   int
	Failure        string
	Paths          [][]int
	Trace          []byte
}

func (b *behavior) addState(path string, op simulation.OpcodeTraceUnit) {
	for _, st := range op.StateChanges {
		b.Writes = append(b.Writes, fmt.Sprintf("%s/%d/%d/%d/%x/%d/%d/%x/%s", path, st.AppID, st.AppState, st.AppStateOp, st.Key, st.NewValue.Type, st.NewValue.Uint, st.NewValue.Bytes, st.Account))
	}
}

// Follow submit order, including discarded inner calls. ApplyData alone
// cannot distinguish a failed clear after a write from an empty clear.
func (b *behavior) observeTrace(path string, tr *simulation.TransactionTrace) {
	if tr.ClearStateRollback {
		mode := "false"
		if tr.ClearStateRollbackError != "" {
			mode = "trap"
		}
		b.Clear = append(b.Clear, path+":"+mode)
	}
	for _, ops := range [][]simulation.OpcodeTraceUnit{tr.ApprovalProgramTrace, tr.ClearStateProgramTrace} {
		for _, op := range ops {
			b.addState(path, op)
			for _, i := range op.SpawnedInners {
				b.observeTrace(path+"."+num(i), &tr.InnerTraces[i])
			}
		}
	}
}

// innerPCs follows the path of a failure below the group. It stops at a
// transaction without a program and at one whose program never started.
func innerPCs(r simulation.TxnGroupResult) (pcs []int) {
	tr := r.Txns[r.FailedAt[0]].Trace
	for _, i := range r.FailedAt[1:] {
		if tr == nil || i >= len(tr.InnerTraces) {
			break
		}
		tr = &tr.InnerTraces[i]
		ops := tr.ApprovalProgramTrace
		if len(ops) == 0 {
			break
		}
		pcs = append(pcs, ops[len(ops)-1].PC)
	}
	return pcs
}

// withoutTested blanks the tested program where an inner call creates or
// updates an application with it. The two runs have different ones.
func withoutTested(d tx.ApplyData, code pair) tx.ApplyData {
	d.EvalDelta.InnerTxns = slices.Clone(d.EvalDelta.InnerTxns)
	for i := range d.EvalDelta.InnerTxns {
		inner := &d.EvalDelta.InnerTxns[i]
		if bytes.Equal(inner.Txn.ApprovalProgram, code.approval) && bytes.Equal(inner.Txn.ClearStateProgram, code.clear) {
			inner.Txn.ApprovalProgram, inner.Txn.ClearStateProgram = nil, nil
		}
		inner.ApplyData = withoutTested(inner.ApplyData, code)
	}
	return d
}

func observe(target basics.AppIndex, code pair, name string, signed []tx.SignedTxn, r simulation.TxnGroupResult, now uint64, before, after string) record {
	b := behavior{Before: before, After: after, Fees: r.GroupFeesPaid.Raw, FailedAt: r.FailedAt, Outcome: "approve"}
	rec := record{Name: name, Time: now, Budget: r.AppBudgetAdded, Cost: r.AppBudgetConsumed, Failure: r.FailureMessage}
	for i, s := range signed {
		rec.Signed = append(rec.Signed, protocol.Encode(&s))
		input := s.Txn
		if input.ApplicationID == target && bytes.Equal(input.ApprovalProgram, code.approval) && bytes.Equal(input.ClearStateProgram, code.clear) {
			input.ApprovalProgram = nil
			input.ClearStateProgram = nil
		}
		// The group digest is derived from these same transactions.
		input.Group = crypto.Digest{}
		rec.Inputs = append(rec.Inputs, sha(protocol.Encode(&input)))
		a := r.Txns[i]
		b.Paid = append(b.Paid, a.FeesPaid.Raw)
		effect := withoutTested(a.Txn.ApplyData, code)
		b.Effects = append(b.Effects, protocol.Encode(&effect))
		var path []int
		if a.Trace != nil {
			tr := a.Trace
			b.observeTrace(num(i), tr)
			for _, ops := range [][]simulation.OpcodeTraceUnit{tr.ApprovalProgramTrace, tr.ClearStateProgramTrace} {
				for _, op := range ops {
					path = append(path, op.PC)
				}
			}
		}
		rec.Paths = append(rec.Paths, path)
	}
	if msg := r.FailureMessage; msg != "" {
		inner := len(r.FailedAt) > 1 // the program of the group trapped at its submission
		if inner {
			rec.InnerPCs = innerPCs(r)
			b.Ran = len(rec.InnerPCs)
		}
		switch {
		case !inner && strings.Contains(msg, "rejected by ApprovalProgram"):
			b.Outcome = "false"
		case !inner && (strings.Contains(msg, "below min") || strings.Contains(msg, "unable to change global schema")):
			b.Outcome = "post-validation"
		case strings.Contains(msg, "budget exceeded"), strings.Contains(msg, "low OpcodeBudget"):
			b.Outcome = "budget"
		case len(r.FailedAt) == 0 || len(rec.Paths[r.FailedAt[0]]) == 0:
			b.Outcome = "pre-execution"
		default:
			b.Outcome = "trap"
		}
	}
	rec.Result = b
	return rec
}

type run struct {
	Fixture, Arm, Protocol, Approval, Clear string
	Sizes                                   [2]int
	Steps                                   []record
}

func save(t *testing.T, name string, v any) {
	dir := os.Getenv("M0_OUT")
	if dir == "" {
		t.Fatal("missing M0_OUT")
	}
	b, e := json.Marshal(v)
	check(t, e)
	check(t, os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600))
}

// failurePC is the last instruction of a failed run, -1 if none ran and -2 if
// the checks after the program failed.
func failurePC(r record) string {
	if r.InnerFailurePC != 0 {
		return num(r.InnerFailurePC)
	}
	if r.Result.Outcome == "post-validation" {
		return "-2"
	}
	if r.Failure == "" {
		return "-"
	}
	if len(r.Result.FailedAt) > 0 {
		p := r.Paths[r.Result.FailedAt[0]]
		if len(p) > 0 {
			return num(p[len(p)-1])
		}
	}
	return "-1"
}

func num(n int) string { return fmt.Sprint(n) }
