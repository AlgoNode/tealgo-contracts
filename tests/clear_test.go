//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"os"
	"strings"
	"testing"

	tx "github.com/algorand/go-algorand/data/transactions"
)

// clears has the lines of each project, by the name of the test.
var clears = map[string][]func(*testing.T){}

// These contracts refuse every opt-in, so no scenario of theirs reaches the
// clear program. Here an account joins an earlier program of the application.
// The update to the real pair then keeps its local state.
func TestM1Clear(t *testing.T) {
	if len(clears[t.Name()]) == 0 {
		t.Skip("no project here has one")
	}
	for _, run := range clears[t.Name()] {
		run(t)
	}
}

// Apart from the others, because there is no plain build of these, or none that
// fits into the pages.
func TestM1BiatecClear(t *testing.T) {
	if len(clears[t.Name()]) == 0 {
		t.Skip("no project here has one")
	}
	for _, run := range clears[t.Name()] {
		run(t)
	}
}

// clearing runs the clear programs of a port and its original. A program that
// is only a version byte always fails. The account leaves all the same, but
// the call is marked as rolled back.
func clearing(t *testing.T, name string, original pair, pages uint32, fails bool) {
	t.Run(name, func(t *testing.T) {
		build := name
		if m := os.Getenv("M1_MUTANT"); m != "" {
			if !strings.HasSuffix(m, "-"+name) {
				t.SkipNow()
			}
			build = m
		}
		none := func(a record) string { t.Fatal("a program failed", a.Name, a.Failure); return "" }
		both(t, "F7-"+name, original, built(t, build), func(w *world) {
			w.older = min(int(original.approval[0]), 8)
			w.setup("txn OnCompletion\nint OptIn\n!=\nbnz ready\ntxn Sender\nbyte \"n\"\nint 7\napp_local_put", 1, pages)
			for who := range 3 {
				a := w.app(who, "")
				a.OnCompletion = tx.OptInOC
				w.must("setup.opt", a)
			}
			w.update()
			clear := func(who int, sel string, args ...[]byte) tx.Transaction {
				a := w.app(who, sel, args...)
				a.OnCompletion = tx.ClearStateOC
				return a
			}
			leaves := func(label string, who int, group ...tx.Transaction) {
				t.Helper()
				if state := w.account(w.addrs[who]).AppLocalStates[w.id]; state.KeyValue["n"].Uint != 7 {
					t.Fatal("no local state to clear")
				}
				tr := w.must(label, group...).Txns[len(group)-1].Trace
				if tr.ClearStateRollback != fails || !fails && len(tr.ClearStateProgramTrace) == 0 {
					t.Fatalf("%s %s: rollback %t, %d instructions", w.arm, label, tr.ClearStateRollback, len(tr.ClearStateProgramTrace))
				}
				if _, ok := w.account(w.addrs[who]).AppLocalStates[w.id]; ok {
					t.Fatal("local state survived")
				}
			}
			leaves("clear", 0, clear(0, ""))
			w.reject("missing", clear(0, ""))
			leaves("arguments", 1, clear(1, "deadbeef", make([]byte, 100)))
			leaves("group", 2, w.pay(1, 100_000), clear(2, ""))
			w.reject("stranger", clear(3, ""))
		}, none)
	})
}
