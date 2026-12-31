//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	donorDigest = "e9a262c034240536a1fc65f5fd832d032b4e21984219d9b9792f607d2a8e13fd"
	donorClear  = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7"
	donorMost   = 256 // inner transactions of a group
)

type donorWorld struct {
	*world
	callee basics.AppIndex
}

// newDonor creates the tested application and one that it can call.
func newDonor(w *world, body string) donorWorld {
	w.runAt(0, "create", w.create(0, 0, 0, 0, ""))
	if w.id == 0 {
		w.t.Fatal(w.arm, "not created")
	}
	return donorWorld{w, w.deploy("txn ApplicationID\nbz ready\n"+body, 0)}
}

// raise asks for n calls and pays for them.
func (x donorWorld) raise(from int, n uint64) tx.Transaction {
	return x.with(from, 1000*(min(n, 300)+1), word(n), word(uint64(x.callee)))
}

func (x donorWorld) with(from int, fee uint64, args ...[]byte) tx.Transaction {
	a := x.app(from, "")
	a.ApplicationArgs, a.Fee.Raw = args, fee
	a.ForeignApps = []basics.AppIndex{x.callee}
	return a
}

// want also counts the calls that reached the other application.
func (x donorWorld) want(calls int, group ...tx.Transaction) {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if (r.FailureMessage == "") != (calls >= 0) {
		x.t.Fatalf("%s: group %d: %q", x.arm, len(x.records), r.FailureMessage)
	}
	if calls < 0 {
		return
	}
	for _, a := range r.Txns {
		for _, inner := range a.Txn.EvalDelta.InnerTxns {
			if inner.Txn.ApplicationID != x.callee || inner.Txn.Fee.Raw != 0 {
				x.t.Fatal(x.arm, "called", inner.Txn.ApplicationID, "for", inner.Txn.Fee.Raw)
			}
			calls--
		}
	}
	if calls != 0 {
		x.t.Fatalf("%s: group %d: %d calls are missing", x.arm, len(x.records), calls)
	}
}

func TestM1DonorIssuer(t *testing.T) {
	p := newPilotIn(t, "MIT/donor-issuer/pilots.csv", "donor", "donor", pair{audit(t, donorDigest), audit(t, donorClear)})
	run := func(name, body string, test func(x donorWorld)) {
		p.run(name, func(w *world) { test(newDonor(w, body)) }, donorStart)
	}
	p.parallel(func() {
		// The number of calls and the budget that they bring.
		run("numbers", "", func(x donorWorld) {
			for _, n := range []int{0, 1, 2, 3, 16, 17, 255, donorMost} {
				x.want(n, x.raise(1, uint64(n)))
				own := x.records[len(x.records)-1]
				if own.Budget != 700*(n+1) {
					x.t.Fatal(x.arm, "budget", own.Budget, "of", n)
				}
			}
			for _, n := range []uint64{donorMost + 1, 1000, 1 << 32, math.MaxUint64} {
				x.want(-1, x.raise(1, n))
			}
			// The calls of a group count together.
			x.want(donorMost, x.raise(1, 100), x.raise(2, 156))
			x.want(-1, x.raise(1, 100), x.raise(2, 157))
			x.want(-1, x.raise(1, donorMost), x.raise(2, 1))
			x.want(donorMost, x.raise(1, donorMost), x.raise(2, 0))
			x.want(12, x.raise(1, 3), x.pay(1, 100_000), x.raise(3, 4), x.raise(1, 5))
		})

		run("arguments", "", func(x donorWorld) {
			id := word(uint64(x.callee))
			x.want(-1, x.with(1, 9000))
			x.want(-1, x.with(1, 9000, word(1)))
			x.want(-1, x.with(1, 9000, word(0)))
			for i := range 11 {
				long := append(make([]byte, 10), 2)[10-i:]
				x.step(x.with(1, 9000, long, id))
				short := append(make([]byte, 10), id...)[18-i:]
				x.step(x.with(1, 9000, word(2), short))
				x.step(x.with(1, 9000, word(0), short))
				x.step(x.with(1, 9000, long, make([]byte, i)))
			}
			x.want(2, x.with(1, 9000, word(2), id, nil, []byte("more")))
			x.want(-1, x.with(1, 9000, id, word(2)))
			x.want(-1, x.with(1, 9000, unhex("deadbeef"), word(2), id))
		})

		// Every action, also in the creation. Without the application, a clear and an
		// update do not reach a program, and closing out always fails after it.
		run("actions", "", func(x donorWorld) {
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.OptInOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.raise(4, 3)
				a.OnCompletion = oc
				if oc == tx.UpdateApplicationOC {
					a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
				}
				bad := a
				bad.ApplicationArgs = bad.ApplicationArgs[:1]
				if oc != tx.ClearStateOC {
					x.want(-1, bad)
				}
				if oc == tx.ClearStateOC {
					x.want(0, a)
				} else {
					x.want(3, a)
				}
			}
			x.want(-1, x.raise(4, 3)) // it is deleted
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.DeleteApplicationOC, tx.NoOpOC} {
				x.earlier, x.id = append(x.earlier, x.id), 0
				a := x.create(0, 0, 1, 1, "")
				a.OnCompletion, a.ApplicationArgs = oc, [][]byte{word(3), []byte("not a number")}
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
			}
		})

		run("targets", "", func(x donorWorld) {
			for _, n := range []uint64{0, 1, 2} {
				for _, id := range []uint64{0, 1, 2, uint64(x.id), uint64(x.id) + 9, math.MaxUint64} {
					x.step(x.with(1, 9000, word(n), word(id)))
				}
				a := x.raise(1, n)
				a.ForeignApps = nil
				x.step(a)
			}
			// An application that does not exist can be named.
			a := x.with(1, 9000, word(1), word(9999))
			a.ForeignApps = []basics.AppIndex{9999}
			x.want(-1, a)
			for fee := range uint64(5) {
				a := x.raise(1, 3)
				a.Fee.Raw = 1000 * fee
				x.step(a)
				a.Fee.Raw = 1000*fee + 999
				x.step(a)
				x.step(a, x.pay(1, 100_000))
			}
			// The application itself has money, which it does not spend.
			x.want(0, x.pay(1, 10_000_000))
			a = x.raise(1, 3)
			a.Fee.Raw = 3999
			x.want(-1, a)
		})

		// The answers of the other application, and what it costs.
		for name, body := range map[string]string{
			"refuses":    "int 0\nreturn",
			"traps":      "err",
			"by sender":  "txn Sender\nglobal CallerApplicationAddress\n==\nassert",
			"logs":       "byte \"called\"\nlog",
			"counts":     "byte \"n\"\ndup\napp_global_get\nint 1\n+\ndup\nint 7\n%\nassert\napp_global_put",
			"works":      "int 40\nloop:\nint 1\n-\ndup\nbnz loop\npop",
			"works more": "int 250\nloop:\nint 1\n-\ndup\nbnz loop\npop",
		} {
			run(name, body, func(x donorWorld) {
				for n := range uint64(10) {
					x.step(x.raise(1, n))
				}
			})
		}

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), "byte \"n\"\ndup\napp_global_get\nint 1\n+\napp_global_put", func(x donorWorld) {
				r := rand.New(rand.NewPCG(seed, 111))
				for range 60 {
					var group []tx.Transaction
					for range 1 + r.IntN(4) {
						a := x.raise(r.IntN(6), []uint64{r.Uint64N(8), r.Uint64N(90)}[r.IntN(2)])
						a.Fee.Raw = a.Fee.Raw - 1000 + r.Uint64N(4000)
						if r.IntN(12) == 0 {
							a.ApplicationArgs = a.ApplicationArgs[:r.IntN(2)]
						}
						if r.IntN(8) == 0 {
							a = x.pay(1, r.Uint64N(200_000))
						}
						group = append(group, a)
					}
					x.step(group...)
				}
			})
		}
	})
	p.done()
}
