//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	tx "github.com/algorand/go-algorand/data/transactions"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
	"github.com/algorand/go-algorand/protocol"
)

// A pilot is a complete deployed program and its port. Its table lists the
// operations of the original that can fail and where the port fails instead.
type pilot struct {
	t       *testing.T
	family  string
	old     pair
	port    *compiled
	sites   map[string][]string
	hit     map[string]bool
	reached map[int]bool // program counters of the original
	groups  int
	peak    [2]int
	lock    sync.Mutex // guards the results above
	group   *testing.T // of scenarios that run in parallel
	failed  atomic.Bool
	only    string // the scenario that must catch a broken copy, or empty for any
	first   string // the one of the parallel scenarios to try, or empty for all, see copy in run.sh
}

func newPilotIn(t *testing.T, table, family, name string, old pair) *pilot {
	list := csv.NewReader(bytes.NewReader(read(t, "GOAVM_ROOT", table, "")))
	list.Comment = '#'
	rows, e := list.ReadAll()
	check(t, e)
	p := &pilot{t: t, family: family, old: old, port: built(t, name), sites: map[string][]string{}, hit: map[string]bool{}, reached: map[int]bool{}}
	if m := os.Getenv("M1_MUTANT"); m != "" {
		p.port = built(t, m)
		only, _ := os.ReadFile(filepath.Join(os.Getenv("M1_BUILD"), m, "scenario"))
		p.only = string(only)
		p.first = os.Getenv("M1_FIRST")
	}
	for _, r := range rows[1:] {
		if r[0] == family {
			p.sites[r[1]] = r
		}
	}
	return p
}

func (p *pilot) run(name string, exercise func(w *world), start ...genesisChange) {
	p.t.Helper()
	if p.only != "" && p.only != name {
		return
	}
	if p.group != nil {
		if p.first != "" && p.first != strings.ReplaceAll(name, " ", "_") {
			return
		}
		p.group.Run(name, func(t *testing.T) { t.Parallel(); p.scenario(t, name, exercise, start...) })
		return
	}
	p.scenario(p.t, name, exercise, start...)
}

// parallel runs the scenarios that body starts at the same time.
func (p *pilot) parallel(body func()) {
	p.t.Run("scenarios", func(t *testing.T) { p.group = t; body() })
	p.group = nil
	if p.t.Failed() {
		p.t.FailNow()
	}
}

func (p *pilot) scenario(t *testing.T, name string, exercise func(w *world), start ...genesisChange) {
	t.Helper()
	if p.failed.Load() && os.Getenv("M1_MUTANT") != "" {
		t.SkipNow() // one difference is enough to catch a seeded fault
	}
	defer func() { p.failed.CompareAndSwap(false, t.Failed()) }()
	var tested [][]bool // companions do not count as reached
	var inside map[int]bool
	runs := both(t, p.family+"-"+name, p.old, p.port, func(w *world) {
		exercise(w)
		if w.arm == "R2" {
			tested, inside = w.tested, w.inside
		}
	}, func(a record) string {
		r := p.sites[failurePC(a)]
		if r == nil || r[2] == "-" {
			t.Fatalf("%s %s: %s failed at unlisted pc %s: %s", p.family, name, a.Name, failurePC(a), a.Failure)
		}
		p.lock.Lock()
		defer p.lock.Unlock()
		p.hit[r[1]] = true
		return r[2]
	}, start...)
	p.lock.Lock()
	defer p.lock.Unlock()
	for pc := range inside {
		p.reached[pc] = true
	}
	for step, a := range runs[0].Steps {
		p.groups++
		p.peak = [2]int{max(p.peak[0], a.Cost), max(p.peak[1], runs[1].Steps[step].Cost)}
		for i, raw := range a.Signed {
			var s tx.SignedTxn
			check(t, protocol.Decode(raw, &s))
			if s.Txn.OnCompletion != tx.ClearStateOC && !strings.HasPrefix(a.Name, "setup.") && tested[step][i] {
				for _, pc := range a.Paths[i] {
					p.reached[pc] = true
				}
			}
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// done requires every listed site and every instruction of the original,
// except for the instructions named here.
func (p *pilot) done(unreached ...int) {
	p.t.Helper()
	if p.only != "" || p.first != "" { // the scenario has seen no difference, so the copy is not caught
		return
	}
	for _, pc := range slices.SortedFunc(maps.Keys(p.sites), func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) }) {
		r := p.sites[pc]
		if (r[3] == "") != p.hit[pc] {
			p.t.Errorf("site %v: failed there: %t", r, p.hit[pc])
		}
	}
	text, e := avm.Disassemble(p.old.approval)
	check(p.t, e)
	ops, e := avm.AssembleString(strings.Replace(text, "\n", "\n#pragma typetrack false\n", 1))
	if e != nil || !bytes.Equal(ops.Program, p.old.approval) {
		p.t.Fatal("lossy decode", e)
	}
	for pc := range ops.OffsetToSource {
		if p.reached[pc] == slices.Contains(unreached, pc) {
			p.t.Errorf("instruction %d of the original: reached %t", pc, p.reached[pc])
		}
	}
	p.t.Logf("%s: %d groups, bytes %v vs %v, peak cost %v", p.family, p.groups,
		[2]int{len(p.old.approval), len(p.old.clear)}, [2]int{len(p.port.approval), len(p.port.clear)}, p.peak)
}

// setGlobal stores a TEAL value.
func setGlobal(k, v string) string { return tealBytes([]byte(k)) + "\n" + v + "\napp_global_put\n" }

func (w *world) step(group ...tx.Transaction) bool {
	w.t.Helper()
	return w.run(fmt.Sprintf("%04d", len(w.records)), append(group, w.after...)...).FailureMessage == ""
}

// tries sends a call in every malformed way: other actions, too few, too many,
// shorter and longer arguments, and as a creation. Its own action comes only
// with other arguments, since a deletion would leave nothing to try.
func (w *world) tries(create tx.Transaction, call tx.Transaction) {
	for oc := range tx.DeleteApplicationOC + 1 {
		if oc == call.OnCompletion && oc != tx.UpdateApplicationOC {
			continue
		}
		a := call
		a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = oc, nil, nil
		if oc == tx.UpdateApplicationOC {
			a.ApprovalProgram, a.ClearStateProgram = w.code.approval, w.code.clear
		}
		w.step(a)
	}
	args := call.ApplicationArgs
	send := func(args ...[]byte) {
		a, born := call, create
		a.ApplicationArgs = args
		w.step(a)
		// The last call always fails, so that no second application stays behind.
		born.ApplicationArgs, born.Accounts, born.Boxes = args, call.Accounts, call.Boxes
		w.runAt(0, fmt.Sprintf("%04d.create", len(w.records)), born, w.app(4, "deadbeef"))
	}
	for i := range args {
		send(args[:i]...)
		for _, change := range [][]byte{nil, args[i][:len(args[i])-1], append(slices.Clone(args[i]), 0)} {
			bad := slices.Clone(args)
			bad[i] = change
			send(bad...)
		}
	}
	send(append(slices.Clone(args), []byte("more"))...)
}
