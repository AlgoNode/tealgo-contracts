//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/avm-abi/apps"
	"github.com/algorand/go-algorand/agreement"
	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data"
	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
	"github.com/algorand/go-algorand/ledger"
	"github.com/algorand/go-algorand/ledger/ledgercore"
	"github.com/algorand/go-algorand/ledger/simulation"
	genesis "github.com/algorand/go-algorand/ledger/testing"
	"github.com/algorand/go-algorand/logging"
	"github.com/algorand/go-algorand/protocol"
)

type pair struct{ approval, clear []byte }

type world struct {
	t       *testing.T
	l       *ledger.Ledger
	sim     *simulation.Simulator
	proto   protocol.ConsensusVersion
	addrs   []basics.Address
	keys    []*crypto.SignatureSecrets
	code    pair
	id      basics.AppIndex
	boxes   []string
	records []record
	arm     string
	rekeyed map[basics.Address]int     // accounts that another key signs for
	logic   map[basics.Address][]byte  // accounts of programs, which sign for them
	after   []tx.Transaction           // more calls at the end of each group
	rounds  basics.Round               // lifetime of each transaction, 100 by default
	earlier []basics.AppIndex          // applications tested before the current one
	tested  [][]bool                   // which calls of each record ran the tested program
	last    [2]string                  // the newest snapshot, after what it depends on
	light   bool                       // keep no traces, for scenarios with many groups
	mixed   map[basics.AppIndex][]pair // programs of more tested applications, which differ between the runs
	others  []appBox                   // boxes of other applications that the snapshot covers
	older   int                        // version of the program in setup if an original is older than AVM 8
	schema  basics.StateSchema         // global schema of setup, 57 integers and 7 byte slices by default
	inside  map[int]bool               // if set, what the tested program ran in inner calls
	paged   bool                       // the pages of the mixed ones differ too
	silent  bool                       // the first transaction of a group has no note
}

type appBox struct {
	id   basics.AppIndex
	name string
}

var gh = crypto.Hash([]byte("go2teal-m0"))

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func sha(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func word(n uint64) []byte { return binary.BigEndian.AppendUint64(nil, n) }

func unhex(s string) []byte {
	b, e := hex.DecodeString(s)
	if e != nil {
		panic(e)
	}
	return b
}

func read(t *testing.T, root, path, hash string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(os.Getenv(root), path))
	check(t, e)
	if hash != "" && sha(b) != hash {
		t.Fatalf("wrong digest for %s", path)
	}
	return b
}

func asm(t *testing.T, source string) []byte {
	t.Helper()
	a, e := avm.AssembleString(source)
	if e != nil {
		t.Fatalf("%v: %v", e, a.Errors)
	}
	return a.Program
}

func teal(t *testing.T, v int, body string) []byte {
	return asm(t, fmt.Sprintf("#pragma version %d\n#pragma autosalt false\n%s\n", v, body))
}

func open(t *testing.T, arm string, p pair) *world { return openFrom(t, arm, p) }

// A genesisChange lets a scenario start from other balances or another block.
type genesisChange func(bookkeeping.GenesisBalances, *bookkeeping.Block)

func openFrom(t *testing.T, arm string, p pair, start ...genesisChange) *world {
	proto := protocol.ConsensusFuture
	if arm == "R1" || os.Getenv("M1_AVM") == "13" {
		proto = protocol.ConsensusV43
	}
	bal, a, k := genesis.NewTestGenesis()
	bal.Timestamp = 1700000000
	blk, e := bookkeeping.MakeGenesisBlock(proto, bal, "go2teal", gh)
	check(t, e)
	for _, change := range start {
		change(bal, &blk)
	}
	blk.TxnCommitments, e = blk.PaysetCommit()
	check(t, e)
	cfg := config.GetDefaultLocal()
	cfg.Archival = true
	// In files without waiting for the disk. In memory, the node's threads lock
	// each other out and a test can fail on a busy machine.
	cfg.LedgerSynchronousMode, cfg.AccountsRebuildSynchronousMode = 0, 0
	log := logging.TestingLog(t)
	log.SetLevel(logging.Error)
	l, e := ledger.OpenLedger(log, filepath.Join(t.TempDir(), "m0"), false, ledgercore.InitState{Block: blk, Accounts: bal.Balances, GenesisHash: gh}, cfg)
	check(t, e)
	return &world{t: t, l: l, sim: simulation.MakeSimulator(&data.Ledger{Ledger: l}, true), proto: proto, addrs: append(a, bal.FeeSink, bal.RewardsPool), keys: k, code: p, arm: arm}
}

func (w *world) now() uint64 {
	h, e := w.l.BlockHdr(w.l.Latest())
	check(w.t, e)
	return uint64(h.TimeStamp)
}

func (w *world) account(a basics.Address) basics.AccountData {
	ad, _, _, e := w.l.LookupLatest(a)
	check(w.t, e)
	return ad
}

func (w *world) state() basics.TealKeyValue { return w.account(w.addrs[0]).AppParams[w.id].GlobalState }

func (w *world) box(key string) []byte { return w.boxOf(w.id, key) }

func (w *world) boxOf(id basics.AppIndex, key string) []byte {
	b, e := w.l.LookupKv(w.l.Latest(), apps.MakeBoxKey(uint64(id), key))
	check(w.t, e)
	return b
}

// Hash canonical msgpack, preserving binary keys. Mask only the declared
// program pair at the tested applications, never inner creations or balances.
func (w *world) snapshot() string {
	var buf bytes.Buffer
	declared := maps.Clone(w.mixed)
	if declared == nil {
		declared = map[basics.AppIndex][]pair{}
	}
	for _, id := range append(w.earlier[:len(w.earlier):len(w.earlier)], w.id) {
		declared[id] = append(declared[id][:len(declared[id]):len(declared[id])], w.code)
	}
	for _, a := range append(w.addrs[:len(w.addrs):len(w.addrs)], w.id.Address()) {
		ad := w.account(a)
		cloned := false
		for id, pairs := range declared {
			p, ok := ad.AppParams[id]
			if ok && slices.ContainsFunc(pairs, func(c pair) bool {
				return bytes.Equal(p.ApprovalProgram, c.approval) && bytes.Equal(p.ClearStateProgram, c.clear)
			}) {
				if !cloned {
					ad.AppParams, cloned = maps.Clone(ad.AppParams), true
				}
				p.ApprovalProgram = nil
				p.ClearStateProgram = nil
				if _, made := w.mixed[id]; made && w.paged {
					ad.TotalExtraAppPages -= p.ExtraProgramPages
					p.ExtraProgramPages = 0
				}
				ad.AppParams[id] = p
			}
		}
		buf.Write(a[:])
		buf.Write(word(ad.MinBalance(config.Consensus[w.proto].BalanceRequirements()).Raw))
		buf.Write(protocol.Encode(&ad))
	}
	for _, k := range w.boxes {
		b := w.box(k)
		fmt.Fprintf(&buf, "%x:%t:%x;", k, b != nil, b)
	}
	for _, o := range w.others {
		b := w.boxOf(o.id, o.name)
		fmt.Fprintf(&buf, "%d/%x:%t:%x;", o.id, o.name, b != nil, b)
	}
	return sha(buf.Bytes())
}

// scope is all that a snapshot depends on besides the code. The programs of an
// application are named by their place and number, because the list only grows
// and its bytes never change. To print them took most of the time.
func (w *world) scope() string {
	b := fmt.Appendf(nil, "%p %d %d %d %d %q %v", w.l, w.l.Latest(), w.id, w.earlier, len(w.addrs), w.boxes, w.others)
	for _, id := range slices.Sorted(maps.Keys(w.mixed)) {
		b = fmt.Appendf(b, " %d:%p:%d", id, w.mixed[id], len(w.mixed[id]))
	}
	return string(b)
}

func (w *world) app(sender int, sel string, args ...[]byte) tx.Transaction {
	a := tx.Transaction{Type: protocol.ApplicationCallTx}
	a.Sender = w.addrs[sender]
	a.Fee.Raw = 1000
	a.ApplicationID = w.id
	if sel != "" {
		a.ApplicationArgs = append([][]byte{unhex(sel)}, args...)
	}
	return a
}

func (w *world) pay(sender int, amount uint64) tx.Transaction {
	a := tx.Transaction{Type: protocol.PaymentTx}
	a.Sender = w.addrs[sender]
	a.Fee.Raw = 1000
	a.Receiver = w.id.Address()
	a.Amount.Raw = amount
	return a
}

func (w *world) sign(group []tx.Transaction) []tx.SignedTxn {
	var ids tx.TxGroup
	for i := range group {
		a := &group[i]
		a.GenesisHash = gh
		a.FirstValid = w.l.Latest() + 1
		a.LastValid = a.FirstValid + cmp.Or(w.rounds, 100)
		if a.Note = nil; i > 0 || !w.silent {
			a.Note = []byte(fmt.Sprintf("M0/%d/%d", len(w.records), i))
		}
		ids.TxGroupHashes = append(ids.TxGroupHashes, crypto.Digest(a.ID()))
	}
	var signed []tx.SignedTxn
	for _, a := range group {
		if len(group) > 1 {
			a.Group = crypto.HashObj(ids)
		}
		if k, ok := w.rekeyed[a.Sender]; ok {
			signed = append(signed, a.Sign(w.keys[k]))
			continue
		}
		if program := w.logic[a.Sender]; program != nil {
			signed = append(signed, tx.SignedTxn{Txn: a, Lsig: tx.LogicSig{Logic: program}})
			continue
		}
		for i, k := range w.keys {
			if w.addrs[i] == a.Sender {
				signed = append(signed, a.Sign(k))
				break
			}
		}
	}
	if len(signed) != len(group) {
		w.t.Fatal("unknown signer")
	}
	return signed
}

// watch sees every simulated group. The watcher compares it with the manifests.
var watch = func(w *world, signed []tx.SignedTxn, r simulation.TxnGroupResult) {}

func (w *world) simulate(signed []tx.SignedTxn) (simulation.Result, error) {
	w.t.Helper()
	res, e := w.sim.Simulate(simulation.Request{TxnGroups: [][]tx.SignedTxn{signed}, TraceConfig: simulation.ExecTraceConfig{Enable: true, Stack: true, Scratch: true, State: true}})
	if e == nil {
		watch(w, signed, res.TxnGroups[0])
	}
	return res, e
}

func (w *world) run(name string, group ...tx.Transaction) simulation.TxnGroupResult {
	w.t.Helper()
	return w.runAt(w.id, name, group...)
}

// Creation cases can target ID 0 even after a prior successful deployment.
// A separate companion with identical bytes must keep its own identity.
func (w *world) runAt(target basics.AppIndex, name string, group ...tx.Transaction) simulation.TxnGroupResult {
	w.t.Helper()
	before, now := w.last[1], w.now()
	if w.last[0] != w.scope() {
		before = w.snapshot()
	}
	signed := w.sign(group)
	res, e := w.simulate(signed)
	check(w.t, e)
	r := res.TxnGroups[0]
	if (r.FailureMessage == "") != (res.Block != nil) {
		w.t.Fatal("inconsistent validation result")
	}
	if res.Block != nil {
		check(w.t, w.l.AddValidatedBlock(*res.Block, agreement.Certificate{}))
		for _, a := range r.Txns {
			if id := a.Txn.ApplyData.ApplicationID; id != 0 && w.id == 0 {
				w.id = id
			}
		}
	}
	after := w.snapshot()
	if res.Block == nil && after != before {
		w.t.Fatal("failed group changed ledger")
	}
	w.last = [2]string{w.scope(), after}
	rec := observe(target, w.code, name, signed, r, now, before, after)
	for _, a := range r.Txns {
		if a.Trace != nil && !w.light {
			rec.Trace = append(rec.Trace, protocol.EncodeReflect(a.Trace)...)
		}
	}
	w.records = append(w.records, rec)
	own := make([]bool, len(group))
	for i, a := range group {
		created := a.ApplicationID == 0 && bytes.Equal(a.ApprovalProgram, w.code.approval)
		own[i] = created || a.ApplicationID != 0 && (a.ApplicationID == w.id || slices.Contains(w.earlier, a.ApplicationID))
	}
	w.tested = append(w.tested, own)
	if w.inside != nil && !strings.HasPrefix(name, "setup.") {
		for _, a := range r.Txns {
			w.ranInside(a.Trace)
		}
	}
	return r
}

func (w *world) ranInside(tr *simulation.TransactionTrace) {
	if tr == nil {
		return
	}
	for i := range tr.InnerTraces {
		inner := &tr.InnerTraces[i]
		if inner.ApprovalProgramHash == crypto.Hash(w.code.approval) {
			for _, op := range inner.ApprovalProgramTrace {
				w.inside[op.PC] = true
			}
		}
		w.ranInside(inner)
	}
}

func (w *world) must(name string, group ...tx.Transaction) simulation.TxnGroupResult {
	w.t.Helper()
	r := w.run(name, group...)
	if r.FailureMessage != "" {
		w.t.Fatalf("%s %s: %s", w.arm, name, r.FailureMessage)
	}
	return r
}

func (w *world) install(init string, local uint64, pages uint32) {
	w.setup("txn ApplicationID\nbnz ready\n"+init, local, pages)
	w.update()
}

func (w *world) setup(init string, local uint64, pages uint32) {
	// Populate synthetic state through a real create, then an authorized update.
	a := w.app(0, "")
	version := cmp.Or(w.older, 8)
	a.ApprovalProgram = teal(w.t, version, init+"\nready:\nint 1")
	a.ClearStateProgram = teal(w.t, version, "int 1")
	a.GlobalStateSchema = cmp.Or(w.schema, basics.StateSchema{NumUint: 57, NumByteSlice: 7})
	a.LocalStateSchema.NumUint = local
	a.ExtraProgramPages = pages
	w.must("setup.create", a)
}

func (w *world) update() {
	a := w.app(0, "")
	a.OnCompletion = tx.UpdateApplicationOC
	a.ApprovalProgram = w.code.approval
	a.ClearStateProgram = w.code.clear
	w.must("setup.update", a)
}

// deploy installs a helper application and adds its account to the snapshots.
func (w *world) deploy(body string, pages uint32) basics.AppIndex {
	a := w.app(0, "")
	a.ApplicationID = 0
	a.ApprovalProgram = teal(w.t, 8, body+"\nready:\nint 1")
	a.ClearStateProgram = teal(w.t, 8, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 20, NumByteSlice: 7}
	a.ExtraProgramPages = pages
	id := w.must("setup.create", a).Txns[0].Txn.ApplyData.ApplicationID
	w.addrs = append(w.addrs, id.Address())
	return id
}
