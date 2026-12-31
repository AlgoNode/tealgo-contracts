//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/avm-abi/abi"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
)

// version is that of the builds under test. M1_AVM=13 also makes the ledger use
// consensus v43 instead of the future protocol.
var version = func() int {
	if os.Getenv("M1_AVM") == "13" {
		return 13
	}
	return 14
}()

// compiled is one build by the tealgo CLI.
type compiled struct {
	pair
	name   string
	source string
	rows   map[int]mapRow    // approval map by first program counter
	events map[string]string // failing operations of a build without a map instead
}

// bench is set by bench_test.go to load builds of another compiler and to add up
// costs. It is not in every copy of these tests.
var bench struct {
	built func(t *testing.T, name string) *compiled
	tally func(t *testing.T, name string, runs []run)
	same  func(t *testing.T, name string, candidate *compiled, a, b record)
}

// alongside is set by within_test.go to measure the calls of the original and
// then of the port. It is not in every copy of these tests either.
var alongside = func(t *testing.T, port, scenario string) (begin func(*world), end func([]record)) {
	return func(*world) {}, func([]record) {}
}

type mapRow struct {
	PC               [2]int
	Line, Start, End int
	Message          string
	Synthetic        string
}

func buildFile(t *testing.T, name, file string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(os.Getenv("M1_BUILD"), name, file))
	if _, none := os.Stat(filepath.Join(os.Getenv("M1_BUILD"), name+".refused")); none == nil {
		t.Skip(name, "needs a newer AVM")
	}
	check(t, e)
	return b
}

// program loads one binary and its map. The ledger runs the compiler's own
// bytes. The pinned assembler must make the same ones from the listing and
// agree on every program counter.
func program(t *testing.T, name, part string) ([]byte, map[int]mapRow) {
	t.Helper()
	bin, text := buildFile(t, name, part+".bin"), string(buildFile(t, name, part+".teal"))
	if name != "context" && name != "fields" && name != "conformance" { // these trap on purpose
		on := strings.Replace(text, "#pragma typetrack false", "#pragma typetrack true", 1)
		if ops, e := avm.AssembleString(on); e != nil || on == text {
			t.Fatalf("%s %s: %v: %v", name, part, e, ops.Errors)
		}
	}
	ops, e := avm.AssembleString(text)
	if e != nil {
		t.Fatalf("%s %s: %v: %v", name, part, e, ops.Errors)
	}
	if !bytes.Equal(bin, ops.Program) {
		t.Fatalf("%s %s: encoded %x, assembled %x", name, part, bin, ops.Program)
	}
	var m struct{ Instructions []mapRow }
	check(t, json.Unmarshal(buildFile(t, name, part+".map.json"), &m))
	rows, next := map[int]mapRow{}, 1
	for _, r := range m.Instructions {
		if r.PC == [2]int{} && r.Message != "" {
			continue // the assertion was optimized away
		}
		loc, ok := ops.OffsetToSource[r.PC[0]]
		if !ok || r.PC[0] != next || r.PC[1] <= next || r.Line != loc.Line+1 {
			t.Fatalf("%s %s: map row %+v, assembler line %d", name, part, r, loc.Line+1)
		}
		rows[next], next = r, r.PC[1]
	}
	if next != len(bin) || len(rows) != len(ops.OffsetToSource) {
		t.Fatalf("%s %s: map ends at %d of %d", name, part, next, len(bin))
	}
	return bin, rows
}

// source joins the contract and the packages that its manifest names, in the
// way that the maps count their bytes.
func source(t *testing.T, name string) string {
	t.Helper()
	text := string(buildFile(t, name, "source.go"))
	var meta struct {
		Imports []struct {
			Name, SHA256 string
			Start        int
		}
	}
	check(t, json.Unmarshal(buildFile(t, name, "manifest.json"), &meta))
	for _, f := range meta.Imports {
		if text += "\n"; f.Start != len(text) {
			t.Fatalf("%s: %s starts at %d, want %d", name, f.Name, f.Start, len(text))
		}
		// A broken copy brings the package file that differs.
		if own, e := os.ReadFile(filepath.Join(os.Getenv("M1_BUILD"), name, f.Name)); e == nil && sha(own) == f.SHA256 {
			text += string(own)
			continue
		}
		text += string(imported(t, f.Name, f.SHA256))
	}
	return text
}

func built(t *testing.T, name string) *compiled {
	t.Helper()
	if bench.built != nil {
		return bench.built(t, name)
	}
	c := &compiled{name: name, source: source(t, name)}
	c.pair.approval, c.rows = program(t, name, "approval")
	var clear map[int]mapRow
	c.clear, clear = program(t, name, "clear")
	if int(c.pair.approval[0]) != version || int(c.clear[0]) != version {
		t.Fatal("wrong program version")
	}
	var meta struct {
		Bytes struct{ Approval, Clear int }
		Files map[string]string
	}
	check(t, json.Unmarshal(buildFile(t, name, "manifest.json"), &meta))
	if meta.Bytes.Approval != len(c.pair.approval) || meta.Bytes.Clear != len(c.clear) {
		t.Fatalf("%s: %d + %d bytes, manifest %+v", name, len(c.pair.approval), len(c.clear), meta.Bytes)
	}
	if meta.Files["approval.bin"] != sha(c.pair.approval) || meta.Files["clear.bin"] != sha(c.clear) {
		t.Fatalf("%s: wrong digest in the manifest", name)
	}
	learn(t, name, "approval", c.pair.approval, c.rows)
	learn(t, name, "clear", c.clear, clear)
	return c
}

// site names the source operation behind a failing PC. Assertions use their
// message, other operations their exact source text.
func (c *compiled) site(t *testing.T, pc string) string {
	t.Helper()
	var n int
	_, e := fmt.Sscan(pc, &n)
	check(t, e)
	r, ok := c.rows[n]
	if !ok {
		t.Fatalf("pc %s has no map row", pc)
	}
	if r.Message != "" {
		return r.Message
	}
	return oneLine(c.source[r.Start:r.End])
}

// oneLine joins source text, because a literal can take several lines with
// aligned fields. Texts that differ only in such space count as equal.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// both runs one scenario on the original and on the candidate. The frozen site
// of a failure is a message or source text, or several split by bars.
func both(t *testing.T, name string, original pair, candidate *compiled, exercise func(*world), site func(record) string, start ...genesisChange) []run {
	t.Helper()
	var runs []run
	var looked []inputs
	begin, end := alongside(t, candidate.name, name)
	for i, p := range []pair{original, candidate.pair} {
		w := openFrom(t, []string{"R2", "TealGo"}[i], p, start...)
		looked = append(looked, inputs{})
		tracked.Store(w, looked[i])
		begin(w)
		func() { defer func() { w.l.Close() }(); exercise(w) }() // the ledger can be a later one
		tracked.Delete(w)
		runs = append(runs, run{name, w.arm, string(w.proto), sha(p.approval), sha(p.clear), [2]int{len(p.approval), len(p.clear)}, w.records})
	}
	if bench.tally != nil {
		bench.tally(t, name, runs)
	}
	ref, got := runs[0].Steps, runs[1].Steps
	if len(ref) != len(got) {
		t.Fatal("scenario length changed")
	}
	end(ref)
	for i, a := range ref {
		b := got[i]
		if a.Name != b.Name || a.Time != b.Time || !reflect.DeepEqual(a.Inputs, b.Inputs) || !reflect.DeepEqual(a.Result, b.Result) {
			t.Errorf("%s %s: %s vs %s, %s | %s", name, a.Name, a.Result.Outcome, b.Result.Outcome, a.Failure, b.Failure)
			continue
		}
		if a.Failure == "" {
			continue
		}
		if pc := failurePC(a); pc[0] == '-' { // no operation failed
			if pc != failurePC(b) {
				t.Errorf("%s %s failed at %s, want %s: %s", name, a.Name, failurePC(b), pc, b.Failure)
			}
			continue
		}
		want := oneLine(site(a))
		if candidate.events != nil {
			bench.same(t, name, candidate, a, b)
			continue
		}
		if at := candidate.site(t, failurePC(b)); !slices.Contains(strings.Split(want, "|"), oneLine(at)) {
			t.Errorf("%s %s failed at %q, want %q: %s", name, a.Name, at, want, b.Failure)
		}
		x, on := looked[0].of(i, a)
		y, too := looked[1].of(i, b)
		if on && (!too || !x.fits(y)) { // otherwise another program failed
			t.Errorf("%s %s failed at %q for %q, want %q: %s", name, a.Name, want, y, x, b.Failure)
		}
	}
	return runs
}

// method hashes a signature without compiler code.
func method(signature string) string {
	sum := sha512.Sum512_256([]byte(signature))
	return hex.EncodeToString(sum[:4])
}

func hexOf(s string) string { return hex.EncodeToString([]byte(s)) }

// encode uses the reference ABI codec as an independent source of vectors.
func encode(t *testing.T, kind string, v any) []byte {
	t.Helper()
	k, e := abi.TypeOf(kind)
	check(t, e)
	b, e := k.Encode(v)
	check(t, e)
	return b
}

func ret(t *testing.T, kind string, v any) string {
	return "\x15\x1f\x7c\x75" + string(encode(t, kind, v))
}

func contains(t *testing.T, s, part string) {
	t.Helper()
	if !strings.Contains(s, part) {
		t.Fatalf("want %q in %q", part, s)
	}
}
