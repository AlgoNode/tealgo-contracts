//go:build goavm_m0

// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file ../LICENSE. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts, github.com/ValarStaking/valar
// at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.

package logic

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

// chainStep is what a group shows except for the programs, which differ.
type chainStep struct {
	Name, Outcome string
	Time, Fees    uint64
	Paid          []uint64
	Writes        []string
	Effects       [][]byte
}

// withoutPrograms blanks the programs that a group creates, passes on or logs.
func withoutPrograms(t *testing.T, a record) chainStep {
	t.Helper()
	s := chainStep{Name: a.Name, Outcome: a.Result.Outcome, Time: a.Time, Fees: a.Result.Fees, Paid: a.Result.Paid}
	boxes := [2]string{fmt.Sprintf("/%x/", "v"), fmt.Sprintf("/%x/", "d")}
	for _, w := range a.Result.Writes {
		if !strings.Contains(w, boxes[0]) && !strings.Contains(w, boxes[1]) {
			s.Writes = append(s.Writes, w)
		}
	}
	var blank func(d *tx.ApplyData)
	blank = func(d *tx.ApplyData) {
		for i := range d.EvalDelta.InnerTxns {
			inner := &d.EvalDelta.InnerTxns[i]
			inner.Txn.ApprovalProgram, inner.Txn.ClearStateProgram = nil, nil
			if args := inner.Txn.ApplicationArgs; len(args) == 4 && bytes.Equal(args[0], unhex(method(adLoad))) {
				args[3] = args[3][:2]
			}
			blank(&inner.ApplyData)
		}
	}
	for _, raw := range a.Result.Effects {
		var d tx.ApplyData
		check(t, protocol.Decode(raw, &d))
		blank(&d)
		s.Effects = append(s.Effects, protocol.Encode(&d))
	}
	return s
}

// TestM1ValarChain runs the ports of all three contracts together. The ported
// noticeboard makes ported ads, and these make ported contracts. Everything
// but the programs must be as with the three originals. The ports are filled up
// to the same size, since the ledger takes a deposit for each byte in a box.
func TestM1ValarChain(t *testing.T) {
	clear := audit(t, valarClear)
	board, ad, contract := built(t, "noticeboard-chain"), built(t, "validatorad-chain"), built(t, "delegator")
	originals := [3][]byte{audit(t, valarBoard), audit(t, valarAd), audit(t, valarDelegator)}
	fill := func(program, original []byte) []byte {
		if len(program) > len(original) {
			t.Skip("larger than the original")
		}
		return append(bytes.Clone(program), make([]byte, len(original)-len(program))...)
	}
	children := [2][]byte{fill(ad.approval, originals[1]), fill(contract.approval, originals[2])}
	for _, token := range []bool{false, true} {
		for _, what := range []string{"life", "random"} {
			t.Run(fmt.Sprint(what, "-", token), func(t *testing.T) {
				t.Parallel()
				var steps [2][]chainStep
				begin, end := alongside(t, board.name, "chain")
				var records []record // of the originals
				var accounts [2][]basics.AccountData
				for i, p := range []pair{{originals[0], clear}, board.pair} {
					w := open(t, []string{"R2", "TealGo"}[i], p)
					begin(w)
					x := newValar(w)
					x.most = 1000
					programs := [2][]byte{originals[1], originals[2]}
					if i == 1 {
						programs = children
					}
					if what == "life" {
						valarLife(x, programs[0], programs[1], token)
					} else {
						boardRandom(x, map[bool]uint64{false: 100, true: 101}[token], programs[0], programs[1])
					}
					if i == 0 {
						records = w.records
					}
					for _, a := range w.records {
						steps[i] = append(steps[i], withoutPrograms(t, a))
					}
					for _, who := range append(w.addrs, w.id.Address()) {
						data := w.account(who)
						for id, app := range data.AppParams {
							app.ApprovalProgram, app.ClearStateProgram = nil, nil
							data.AppParams[id] = app
						}
						accounts[i] = append(accounts[i], data)
					}
					w.l.Close()
				}
				if len(steps[0]) != len(steps[1]) {
					t.Fatal("other number of groups")
				}
				for i, a := range steps[0] {
					if !reflect.DeepEqual(a, steps[1][i]) {
						t.Fatalf("group %d: %s ends with %s, want %s", i, a.Name, steps[1][i].Outcome, a.Outcome)
					}
				}
				if !reflect.DeepEqual(accounts[0], accounts[1]) {
					t.Fatal("the accounts differ at the end")
				}
				end(records)
			})
		}
	}
}

// The clear programs of all three, like TestM1Clear.
func TestM1ValarClear(t *testing.T) {
	for name, digest := range map[string]string{"delegator": valarDelegator, "validatorad": valarAd, "noticeboard": valarBoard} {
		clearing(t, name, pair{audit(t, digest), audit(t, valarClear)}, 3, false)
	}
}
