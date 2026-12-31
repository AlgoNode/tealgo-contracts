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
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// All calls of a group share their budget. A test whose groups have calls to
// spare does not see that a port costs more than one call brings where the
// original does not. So each accepted call is also measured by itself: it has
// to pass with the 700 that it brings and with what its inner calls add before
// they are needed.

// ownCall is one call of an accepted group that ran a tested program.
type ownCall struct {
	index, cost int
	need        int    // the budget at its start with which it passes
	within      bool   // the one that it brings is enough
	why         string // or what the node said
}

// standing has the measured calls of one world by record.
type standing struct {
	first *standing // of the original, in the world of the port
	calls map[int][]ownCall
}

// standings has the worlds of the comparisons that run now.
var standings sync.Map

// besides measures the calls of the world that begin gets first, which is that
// of the original, and of the second one. end compares them.
func besides(t *testing.T, port, scenario string) (begin func(*world), end func([]record)) {
	var last *world // no earlier one, since a world takes much memory
	var stands []*standing
	next := func(w *world) {
		if last != nil {
			standings.Delete(last)
		}
		last = w
	}
	return func(w *world) {
			next(w)
			s := &standing{calls: map[int][]ownCall{}}
			if len(stands) == 1 {
				s.first = stands[0]
			}
			stands = append(stands, s)
			standings.Store(w, s)
		}, func(records []record) {
			t.Helper()
			next(nil)
			alone(t, port, scenario, stands[0], stands[1], records)
		}
}

// This file comes after the others that watch, since the first of them starts
// a new chain.
func init() {
	alongside = besides
	others := watch
	watch = func(w *world, signed []tx.SignedTxn, r simulation.TxnGroupResult) {
		w.t.Helper()
		others(w, signed, r)
		if s, ok := standings.Load(w); ok && r.FailureMessage == "" {
			w.measure(s.(*standing), signed, r)
		}
	}
}

// The programs that applications create to get more budget. Each is
// that of an original.
var spares = []crypto.Digest{crypto.Hash([]byte{10, 129, 1}), crypto.Hash([]byte{6, 129, 1})}

// ownBudget gives each transaction of a group its own budget at its start. The
// evaluator of the node does the rest, so an inner call adds its share when it
// starts and a program that asks for its budget gets the true answer.
type ownBudget struct {
	avm.NullEvalTracer
	group   *avm.EvalParams // the outer one
	budgets []int
	at      int   // the transaction that ran last
	least   []int // that was left of the budget of each
	spares  int   // inner calls that only bring budget
}

func (o *ownBudget) BeforeTxnGroup(ep *avm.EvalParams) {
	if o.group == nil {
		o.group = ep
	} else if slices.Contains(spares, crypto.Hash(ep.TxnGroup[0].Txn.ApprovalProgram)) {
		o.spares++
	}
}

func (o *ownBudget) BeforeTxn(ep *avm.EvalParams, index int) {
	if ep == o.group {
		if o.at = index; ep.PooledApplicationBudget != nil {
			*ep.PooledApplicationBudget = o.budgets[index]
			o.least = append(o.least, o.budgets[index])
		}
	}
}

// BeforeOpcode sees what is left. The instruction takes one unit at least,
// which counts before the first of an inner program.
func (o *ownBudget) BeforeOpcode(*avm.EvalContext) { o.see(1) }

func (o *ownBudget) AfterOpcode(*avm.EvalContext, error) { o.see(0) }

func (o *ownBudget) see(cost int) {
	if left := o.group.PooledApplicationBudget; left != nil {
		o.least[o.at] = min(o.least[o.at], *left-cost)
	}
}

// asksBudget tells whether a program can read what is left of its budget. It
// can take data for an instruction, which only costs a measurement.
func asksBudget(program []byte) bool {
	return bytes.Contains(program, []byte{0x32, byte(slices.Index(avm.GlobalFieldNames[:], "OpcodeBudget"))})
}

// measure finds out which calls of a group keep within their own budget. The
// recorded costs decide most of them. Up to 700 are always within. Without an
// inner call more than that never is, and with some it is not if all of them
// together bring too little. A call between these limits depends on the moment
// when it needs the budget, so the node runs it again. So it does if a tested
// program asks for its budget, since that makes more inner calls when it has
// less. A companion that does so is not noticed.
func (w *world) measure(s *standing, signed []tx.SignedTxn, r simulation.TxnGroupResult) {
	w.t.Helper()
	most := config.Consensus[w.proto].MaxAppProgramCost
	programs := []pair{w.code}
	for _, more := range w.mixed {
		programs = append(programs, more...)
	}
	tested, asks := map[crypto.Digest]bool{}, false
	for _, p := range programs {
		tested[crypto.Hash(p.approval)], tested[crypto.Hash(p.clear)] = true, true
		asks = asks || asksBudget(p.approval) || asksBudget(p.clear)
	}
	step := len(w.records)
	var calls []ownCall
	var open []int // calls to measure
	budgets := make([]int, len(signed))
	for i, done := range r.Txns {
		budgets[i] = max(r.AppBudgetAdded, most)
		if signed[i].Txn.Type != protocol.ApplicationCallTx || !ranOne(done.Trace, tested) {
			continue
		}
		c := ownCall{index: i, cost: done.AppBudgetConsumed, need: done.AppBudgetConsumed}
		c.within = c.cost <= most
		switch {
		case s.first != nil && !s.first.within(step, i): // nothing to compare
		case asks || c.cost > most && c.cost <= most*(1+innerCalls(done.Txn.ApplyData)):
			budgets[i] = most
			open = append(open, len(calls))
		}
		calls = append(calls, c)
	}
	for again := len(open) > 0; again; {
		ran, e := w.again(signed, budgets)
		at := ran.at
		failed := slices.IndexFunc(open, func(n int) bool { return calls[n].index == at })
		if e != nil && failed < 0 {
			w.t.Fatalf("%s: transaction %d of record %d fails when others have only their own budget: %v", w.arm, at, step, e)
		}
		for n, i := range open {
			calls[i].within = e == nil
			if e != nil && n == failed {
				calls[i].why, budgets[at] = e.Error(), max(r.AppBudgetAdded, most)
			}
		}
		if e == nil {
			for i := range calls {
				if n := calls[i].index; calls[i].need > most || !calls[i].within {
					calls[i].need = budgets[n] - ran.least[n]
				}
			}
			break
		}
		open = slices.Delete(open, failed, failed+1)
	}
	if len(calls) > 0 {
		s.calls[step] = calls
	}
}

// again runs a group on the state before it, with these budgets, and changes
// nothing.
func (w *world) again(signed []tx.SignedTxn, budgets []int) (*ownBudget, error) {
	w.t.Helper()
	last, e := w.l.BlockHdr(w.l.Latest())
	check(w.t, e)
	tracer := &ownBudget{budgets: budgets}
	block, e := w.l.StartEvaluator(bookkeeping.MakeBlock(last).BlockHeader, len(signed), 0, tracer)
	check(w.t, e)
	e = block.TransactionGroup(tx.WrapSignedTxnsWithAD(signed)...)
	return tracer, e
}

// standsAlone runs a group in which each call has only its own budget, and
// changes nothing. The error says why that is not enough.
func (w *world) standsAlone(group ...tx.Transaction) error {
	w.t.Helper()
	budgets := make([]int, len(group))
	for i := range budgets {
		budgets[i] = config.Consensus[w.proto].MaxAppProgramCost
	}
	_, e := w.again(w.sign(group), budgets)
	return e
}

// needs is the least budget at its start with which a call of a group passes, if
// no program asks for its budget. It changes nothing.
func (w *world) needs(index int, group ...tx.Transaction) (int, error) {
	w.t.Helper()
	const plenty = 1 << 20
	ran, e := w.again(w.sign(group), slices.Repeat([]int{plenty}, len(group)))
	if e != nil {
		return 0, e
	}
	return plenty - ran.least[index], nil
}

// sameNeeds compares what calls need in the original and in the port. A group
// brings 700 for each call, so the port must do with as many calls.
func sameNeeds(t *testing.T, needs map[string]map[string]int) {
	t.Helper()
	calls := func(n int) int { return (n + 699) / 700 }
	for _, name := range slices.Sorted(maps.Keys(needs["R2"])) {
		a, b := needs["R2"][name], needs["TealGo"][name]
		t.Logf("%s: the original needs %d, the port %d", name, a, b)
		if b == 0 || calls(b) > calls(a) {
			t.Errorf("%s: the port needs %d calls for its budget, the original %d", name, calls(b), calls(a))
		}
	}
	if len(needs["R2"]) == 0 || len(needs["R2"]) != len(needs["TealGo"]) {
		t.Error("not the same calls")
	}
}

func (s *standing) within(step, index int) bool {
	return slices.ContainsFunc(s.calls[step], func(c ownCall) bool { return c.index == index && c.within })
}

func ranOne(tr *simulation.TransactionTrace, tested map[crypto.Digest]bool) bool {
	return tr != nil && (tested[tr.ApprovalProgramHash] || tested[tr.ClearStateProgramHash] ||
		slices.ContainsFunc(tr.InnerTraces, func(inner simulation.TransactionTrace) bool { return ranOne(&inner, tested) }))
}

func innerCalls(d tx.ApplyData) (n int) {
	for _, inner := range d.EvalDelta.InnerTxns {
		if inner.Txn.Type == protocol.ApplicationCallTx {
			n++
		}
		n += innerCalls(inner.ApplyData)
	}
	return n
}

// aloneSums counts for each port of a test: accepted calls, those of the
// original within their own budget, groups that were refused before any program
// ran, and calls for which the port needs more.
var aloneSums = struct {
	sync.Mutex
	by map[string]map[string]*[4]int
}{by: map[string]map[string]*[4]int{}}

// alone fails a test if the port needs more than one call brings where the
// original does not, or if no program has seen a group. The tables
// dearer.csv and refused.csv have what is allowed. It counts for the
// summary of the test.
func alone(t *testing.T, port, scenario string, ref, got *standing, records []record) {
	t.Helper()
	root, _, _ := strings.Cut(t.Name(), "/")
	sum, wrong := findings(t, port, scenario, ref, got, records,
		func(failure string) bool { return refusedOnPurpose(t, root, failure) }, excuses(t, &dearer, "dearer.csv"))
	// Without the optimizer the ports are not meant for one call.
	if !strings.HasSuffix(os.Getenv("M1_BUILD"), "plain") {
		for _, w := range wrong {
			t.Error(w)
		}
	}
	refused := map[string]int{}
	for _, r := range records {
		if !unseen(r) {
			continue
		}
		for _, row := range excuses(t, &refusals, "refused.csv") {
			if (row[0] == "*" || row[0] == root) && strings.Contains(r.Failure, row[1]) {
				refused[selector(t, r, append(r.Result.FailedAt, 0)[0])+": "+row[2]]++
				break
			}
		}
	}
	for _, what := range slices.Sorted(maps.Keys(refused)) {
		t.Logf("%s: %d groups refused before a program, %s", scenario, refused[what], what)
	}
	aloneSums.Lock()
	defer aloneSums.Unlock()
	ports := aloneSums.by[root]
	if ports == nil {
		ports = map[string]*[4]int{}
		aloneSums.by[root] = ports
	}
	if ports[port] == nil {
		ports[port] = &[4]int{}
	}
	var out strings.Builder
	for i, n := range sum {
		ports[port][i] += n
	}
	for _, name := range slices.Sorted(maps.Keys(ports)) {
		n := ports[name]
		fmt.Fprintf(&out, "%s\t%d\t%d\t%d\t%d\n", name, n[0], n[1], n[2], n[3])
	}
	if dir := os.Getenv("M0_OUT"); dir != "" {
		check(t, os.WriteFile(filepath.Join(dir, root+".alone"), []byte(out.String()), 0600))
	}
}

// findings compares what the calls of the original and of the port need, and
// says what is wrong. The numbers are those of aloneSums.
func findings(t *testing.T, port, scenario string, ref, got *standing, records []record, meant func(failure string) bool, allowed [][]string) (sum [4]int, wrong []string) {
	t.Helper()
	broken := os.Getenv("M1_MUTANT") // a broken copy may cost as much as the port
	for _, step := range slices.Sorted(maps.Keys(ref.calls)) {
		for _, a := range ref.calls[step] {
			sum[0]++
			if !a.within {
				if a.why != "" && !strings.Contains(a.why, "udget") {
					t.Logf("OTHER %s %s: call %d, %s: %s", scenario, records[step].Name, a.index, selector(t, records[step], a.index), a.why)
				}
				continue
			}
			sum[1]++
			at := slices.IndexFunc(got.calls[step], func(b ownCall) bool { return b.index == a.index })
			if at < 0 || got.calls[step][at].within {
				continue // a call that the port did not accept is reported by the comparison
			}
			b, name := got.calls[step][at], selector(t, records[step], a.index)
			sum[3]++
			why := "dearer.csv has no row for it"
			for _, r := range allowed {
				if r[0] != port && (broken == "" || !strings.HasPrefix(scenario, r[0]+"-")) || r[1] != strconv.Itoa(version) || r[2] != name && method(r[2]) != name && !strings.HasPrefix(hexOf(r[2]), name) {
					continue
				}
				most, e := strconv.Atoi(r[3])
				check(t, e)
				switch {
				case strings.TrimSpace(r[4]) == "":
					why = "its row in dearer.csv has no reason"
				case b.need > most:
					why = "its row in dearer.csv allows " + r[3]
				default:
					why = ""
				}
			}
			if why != "" {
				wrong = append(wrong, fmt.Sprintf("DEARER %s %s: call %d, %s: the original costs %d and needs %d, the port costs %d and needs %d, and %s: %s",
					scenario, records[step].Name, a.index, name, a.cost, a.need, b.cost, b.need, why, b.why))
			}
		}
	}
	for _, r := range records {
		if unseen(r) {
			sum[2]++
			if !meant(r.Failure) {
				wrong = append(wrong, fmt.Sprintf("UNSEEN %s %s: no program has seen %s: %s", scenario, r.Name, selector(t, r, append(r.Result.FailedAt, 0)[0]), r.Failure))
			}
		}
	}
	return sum, wrong
}

// unseen tells whether the node refused a group before any program ran.
func unseen(r record) bool {
	return r.Failure != "" && !slices.ContainsFunc(r.Paths, func(path []int) bool { return len(path) > 0 })
}

// excuseList is a table that is read once.
type excuseList struct {
	sync.Once
	rows [][]string
	e    error
}

var refusals, dearer excuseList

// excuses reads all tables of a name, one of each project and those that are for
// every port.
func excuses(t *testing.T, r *excuseList, name string) [][]string {
	t.Helper()
	r.Do(func() {
		for _, place := range []string{"tests", "*/*"} {
			files, e := filepath.Glob(filepath.Join(os.Getenv("GOAVM_ROOT"), place, name))
			check(t, e)
			for _, file := range files {
				if text, e := os.ReadFile(file); e != nil {
					r.e = e
				} else {
					list := csv.NewReader(bytes.NewReader(text))
					list.Comment = '#'
					rows, e := list.ReadAll()
					r.rows, r.e = append(r.rows, rows...), cmp.Or(r.e, e)
				}
			}
		}
	})
	check(t, r.e)
	return r.rows
}

// refusedOnPurpose tells whether a test says that it sends groups which the
// node refuses for this reason.
func refusedOnPurpose(t *testing.T, test, failure string) bool {
	t.Helper()
	return slices.ContainsFunc(excuses(t, &refusals, "refused.csv"), func(r []string) bool {
		return (r[0] == "*" || r[0] == test) && strings.Contains(failure, r[1])
	})
}

// selector names a call by its first argument.
func selector(t *testing.T, r record, index int) string {
	t.Helper()
	var s tx.SignedTxn
	check(t, protocol.Decode(r.Signed[index], &s))
	if s.Txn.Type != protocol.ApplicationCallTx {
		return cmp.Or(string(s.Txn.Type), "no type")
	}
	if len(s.Txn.ApplicationArgs) == 0 {
		return fmt.Sprintf("no arguments, action %d", s.Txn.OnCompletion)
	}
	return fmt.Sprintf("%x", s.Txn.ApplicationArgs[0][:min(4, len(s.Txn.ApplicationArgs[0]))])
}

// TestM1Within plants what the check is for. The port of a small program needs
// more than one call brings, and only the tables may excuse that, with a reason
// and up to a limit. A group with too many arguments reaches no program.
func TestM1Within(t *testing.T) {
	code := func(rounds int) pair { // only a call with an argument works
		ops, e := avm.AssembleString(fmt.Sprintf("#pragma version %d\ntxn NumAppArgs\nbz done\n%sdone:\nint 1\n", version, strings.Repeat("int 1\npop\n", rounds)))
		check(t, e)
		return pair{ops.Program, ops.Program}
	}
	compare := func(ref, got pair, meant bool, allowed ...string) (sum [4]int, wrong []string) {
		var stands []*standing
		var records []record
		for i, p := range []pair{ref, got} {
			w := open(t, []string{"R2", "TealGo"}[i], p)
			defer func() { w.l.Close() }()
			w.id = w.must("setup.create", w.create(0, 0, 0, 0, "")).Txns[0].Txn.ApplyData.ApplicationID
			s := &standing{calls: map[int][]ownCall{}}
			if stands = append(stands, s); i == 1 {
				s.first = stands[0]
			}
			standings.Store(w, s)
			spare := w.app(1, "")
			spare.ApplicationArgs = nil
			w.run("work", w.app(1, hexOf("work")), spare)
			w.run("form", w.app(1, hexOf("work"), make([][]byte, 16)...), spare)
			standings.Delete(w)
			if i == 0 {
				records = w.records
			}
		}
		var rows [][]string
		if len(allowed) > 0 {
			rows = [][]string{allowed}
		}
		return findings(t, "port", "planted", stands[0], stands[1], records, func(string) bool { return meant }, rows)
	}
	avmNow, cheap, dear := strconv.Itoa(version), code(10), code(390)
	for _, c := range []struct {
		name     string
		got      pair
		meant    bool
		row, say []string
	}{
		{"as cheap", cheap, true, nil, nil},
		{"too dear", dear, true, nil, []string{"DEARER", "has no row"}},
		{"with a reason", dear, true, []string{"port", avmNow, "work", "850", "planted"}, nil},
		{"without a reason", dear, true, []string{"port", avmNow, "work", "850", " "}, []string{"DEARER", "has no reason"}},
		{"dearer than its row", dear, true, []string{"port", avmNow, "work", "750", "planted"}, []string{"DEARER", "allows 750"}},
		{"of another port", dear, true, []string{"other", avmNow, "work", "850", "planted"}, []string{"DEARER", "has no row"}},
		{"of another method", dear, true, []string{"port", avmNow, "rest", "850", "planted"}, []string{"DEARER", "has no row"}},
		{"malformed", cheap, false, nil, []string{"UNSEEN", "no program has seen"}},
	} {
		sum, wrong := compare(cheap, c.got, c.meant, c.row...)
		if sum[2] != 1 || (sum[3] == 1) != (len(c.got.approval) != len(cheap.approval)) {
			t.Errorf("%s: counted %v", c.name, sum)
		}
		if len(wrong) != min(len(c.say), 1) {
			t.Errorf("%s: %q", c.name, wrong)
			continue
		}
		for _, part := range c.say {
			if !strings.Contains(wrong[0], part) {
				t.Errorf("%s: %q does not have %q", c.name, wrong[0], part)
			}
		}
	}
	t.Log("eight planted cases")
}
