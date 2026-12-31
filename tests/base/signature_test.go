//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/agreement"
	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
	"github.com/algorand/go-algorand/ledger/simulation"
)

// signed loads a signature program into the approval place of a build.
func signed(t *testing.T, name string) *compiled {
	t.Helper()
	c := &compiled{source: source(t, name)}
	c.pair.approval, c.rows = program(t, name, "program")
	var meta struct {
		Kind, Address string
		Bytes         struct{ Program int }
		Transactions  int
		Files         map[string]string
	}
	check(t, json.Unmarshal(buildFile(t, name, "manifest.json"), &meta))
	size := len(c.pair.approval)
	if meta.Kind != "signature" || meta.Bytes.Program != size || meta.Transactions != (size+999)/1000 || meta.Files["program.bin"] != sha(c.pair.approval) {
		t.Fatalf("%s: manifest %+v", name, meta)
	}
	if meta.Address != account(c).String() || avm.ProgramHashIsEdwards25519Point(c.pair.approval) {
		t.Fatalf("%s: address %s", name, meta.Address)
	}
	learn(t, name, "program", c.pair.approval, c.rows)
	return c
}

func account(c *compiled) basics.Address { return basics.Address(avm.HashProgram(c.pair.approval)) }

// signer opens a ledger where the contract account of a build holds money.
func signer(t *testing.T, name string, use func(w *world, c *compiled)) {
	holder(t, name, signed(t, name), use)
}

func holder(t *testing.T, name string, c *compiled, use func(w *world, c *compiled)) {
	w := open(t, "TealGo", c.pair)
	defer w.l.Close()
	fund := w.pay(1, 5_000_000)
	fund.Receiver = account(c)
	w.must("fund", fund)
	first := len(w.records)
	use(w, c)
	save(t, "M1-"+name, w.records)
	peak, groups := 0, 0
	for _, r := range w.records[first:] {
		if strings.HasPrefix(r.Name, "spend") {
			peak, groups = max(peak, r.Cost), groups+1
		}
	}
	t.Logf("%s: %d groups, %d bytes, peak cost %d", name, groups, len(c.pair.approval), peak)
}

// attempt is one transaction. Without a delegate the contract account signs
// for itself. Plain transactions have no program.
type attempt struct {
	txn      tx.Transaction
	args     [][]byte
	plain    bool
	delegate bool                          // sender 1 has signed the program
	late     func(tx.Transaction) [][]byte // arguments that depend on the finished transaction
}

// spend runs a group and returns its result. A refusal must come from the
// named source operation or contain the text after a colon.
func (w *world) spend(c *compiled, site string, group ...attempt) simulation.TxnGroupResult {
	w.t.Helper()
	var ids tx.TxGroup
	for i := range group {
		a := &group[i].txn
		a.GenesisHash, a.FirstValid = gh, w.l.Latest()+1
		a.LastValid = a.FirstValid + 100
		if !group[i].plain && a.Sender.IsZero() {
			a.Sender = account(c)
		}
		ids.TxGroupHashes = append(ids.TxGroupHashes, crypto.Digest(a.ID()))
	}
	var stxns []tx.SignedTxn
	for _, a := range group {
		if len(group) > 1 {
			a.txn.Group = crypto.HashObj(ids)
		}
		if a.plain {
			stxns = append(stxns, a.txn.Sign(w.keys[1]))
			continue
		}
		if a.late != nil {
			a.args = a.late(a.txn)
		}
		s := tx.SignedTxn{Txn: a.txn, Lsig: tx.LogicSig{Logic: c.pair.approval, Args: a.args}}
		if a.delegate {
			s.Lsig.Sig = w.keys[1].Sign(avm.Program(c.pair.approval))
		}
		stxns = append(stxns, s)
	}
	res, e := w.simulate(stxns)
	failure := ""
	if e != nil {
		failure = e.Error()
	} else {
		failure = res.TxnGroups[0].FailureMessage
	}
	units := 0
	if e == nil {
		for _, r := range res.TxnGroups[0].Txns {
			units += r.LogicSigBudgetConsumed
		}
	}
	w.records = append(w.records, record{Name: "spend." + site, Cost: units, Failure: failure})
	text, literal := strings.CutPrefix(site, ":")
	switch {
	case (failure == "") != (site == ""):
		w.t.Fatalf("want %q: %s", site, failure)
	case site == "":
		check(w.t, w.l.AddValidatedBlock(*res.Block, agreement.Certificate{}))
		return res.TxnGroups[0]
	case literal:
		contains(w.t, failure, text)
	default:
		pc := regexp.MustCompile(`pc=(\d+)`).FindStringSubmatch(failure)
		if pc == nil {
			w.t.Fatalf("no program counter: %s", failure)
		}
		if at := c.site(w.t, pc[1]); at != site {
			w.t.Fatalf("failed at %q, want %q: %s", at, site, failure)
		}
	}
	return simulation.TxnGroupResult{}
}

const rejects = ":rejected by logic"

func (w *world) balance(a basics.Address) uint64 { return w.account(a).MicroAlgos.Raw }
