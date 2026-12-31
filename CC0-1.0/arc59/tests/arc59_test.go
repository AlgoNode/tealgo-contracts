//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	arcIssuer = iota // of the assets, and of everything else around the router
	arcAlice
	arcBob
	arcCarol
	arcStranger
)

const (
	arcCreate = "createApplication()void"
	arcOptIn  = "arc59_optRouterIn(uint64)void"
	arcMake   = "arc59_getOrCreateInbox(address)address"
	arcInfo   = "arc59_getSendAssetInfo(address,uint64)(uint64,uint64,bool,bool,uint64,uint64)"
	arcSend   = "arc59_sendAsset(axfer,address,uint64)address"
	arcClaim  = "arc59_claim(uint64)void"
	arcReject = "arc59_reject(uint64)void"
	arcInbox  = "arc59_getInbox(address)address"
	arcAlgo   = "arc59_claimAlgo()void"
	arcBox    = 2_500 + 400*64
	arcLeast  = 100_000 // of an account, and for each asset
)

const arcDigest = "83343cf5061826c78b11d6aeab5a182a32a1a102afe17ac350866fa4ce3336b4"

// arcWorld has two assets and a companion that shows the scratch slot of the
// call in front of it.
type arcWorld struct {
	*world
	token, other basics.AssetIndex
	peek         tx.Transaction
	made         int // addresses without a key
}

func newArc(w *world) *arcWorld {
	x := &arcWorld{world: w}
	x.id = 1 // the first application created is not the router
	x.token, x.other = x.asset(), x.asset()
	x.peek = x.companion("txn NumAppArgs\nbz done\ntxn GroupIndex\nint 1\n-\ngloads 255\nlog")
	x.peek.ApplicationArgs = [][]byte{{1}}
	x.id = 0
	return x
}

func (x *arcWorld) asset() basics.AssetIndex {
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = x.addrs[arcIssuer], 1000
	a.AssetParams = basics.AssetParams{Total: math.MaxUint64, Manager: x.addrs[arcIssuer], Freeze: x.addrs[arcIssuer], Clawback: x.addrs[arcIssuer]}
	return x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
}

// start creates the router and gives it algo.
func (x *arcWorld) start(algo uint64) {
	x.t.Helper()
	x.runAt(0, "create", x.create(0, 0, 0, 0, method(arcCreate)))
	if algo > 0 {
		x.must("setup.fund", x.pay(arcIssuer, algo))
	}
}

// somebody returns a new address with an exact balance.
func (x *arcWorld) somebody(algo uint64) basics.Address {
	x.t.Helper()
	x.made++
	who := basics.Address{0xaa, byte(x.made)}
	x.addrs = append(x.addrs, who)
	if algo > 0 {
		a := x.pay(arcIssuer, algo)
		a.Receiver = who
		x.must("setup.somebody", a)
	}
	return who
}

func (x *arcWorld) inbox(of basics.Address) (basics.Address, bool) {
	b := x.box(string(of[:]))
	if len(b) != 32 {
		return basics.Address{}, false
	}
	return basics.Address(b), true
}

// call names all that a method can use for a receiver and pays for it.
func (x *arcWorld) call(from int, signature string, of basics.Address, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Accounts = []basics.Address{of}
	if inbox, ok := x.inbox(of); ok {
		a.Accounts = append(a.Accounts, inbox)
	}
	a.Accounts = append(a.Accounts, x.addrs[arcIssuer])
	a.ForeignAssets = []basics.AssetIndex{x.token}
	a.Boxes = []tx.BoxRef{{Name: of[:]}}
	a.Fee.Raw = 10_000
	return a
}

func (x *arcWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *arcWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

func (x *arcWorld) says(r simulation.TxnGroupResult, at int, want []byte) {
	x.t.Helper()
	if got := r.Txns[at].Txn.EvalDelta.Logs; len(got) != 1 || got[0] != ok4+string(want) {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), got, want)
	}
}

// advance pays for the inbox that a call further on in the same group creates.
func (x *arcWorld) advance(position uint64) tx.Transaction {
	h, e := x.l.BlockHdr(x.l.Latest())
	check(x.t, e)
	a := x.pay(arcIssuer, arcLeast)
	a.Receiver = basics.AppIndex(h.TxnCounter + position + 2).Address()
	return a
}

// make creates an inbox and keeps its address in the snapshots.
func (x *arcWorld) make(of basics.Address) basics.Address {
	x.t.Helper()
	x.bad(x.call(arcStranger, arcMake, of, of[:])) // the new account has nothing
	r := x.good(x.advance(1), x.call(arcStranger, arcMake, of, of[:]))
	inbox, ok := x.inbox(of)
	if !ok {
		x.t.Fatal(x.arm, "no inbox")
	}
	x.says(r, 1, inbox[:])
	x.addrs = append(x.addrs, inbox)
	return inbox
}

func (x *arcWorld) join(who int, token basics.AssetIndex) {
	x.must("setup.join", x.transfer(who, x.addrs[who], token, 0), x.transfer(arcIssuer, x.addrs[who], token, 1000))
}

func (x *arcWorld) optIn(token basics.AssetIndex) {
	a := x.call(arcStranger, arcOptIn, x.addrs[arcStranger], word(uint64(token)))
	a.ForeignAssets = []basics.AssetIndex{token}
	x.good(a)
}

// send is a transfer to the router and the call that passes it on.
func (x *arcWorld) send(from int, to basics.Address, amount, extra uint64) []tx.Transaction {
	return []tx.Transaction{x.transfer(from, x.id.Address(), x.token, amount), x.call(from, arcSend, to, to[:], word(extra))}
}

func (x *arcWorld) least(who basics.Address) uint64 { return leastOf(x.world, who) }

func (x *arcWorld) has(who basics.Address, token basics.AssetIndex) (uint64, bool) {
	h, ok := x.account(who).Assets[token]
	return h.Amount, ok
}

// answer works out arc59_getSendAssetInfo from the ledger. The second result
// tells whether the original leaves something in slot 255.
func (x *arcWorld) answer(of basics.Address) (info []byte, touched bool) {
	calls, deposit, lacks := uint64(1), uint64(0), uint64(0)
	_, router := x.has(x.id.Address(), x.token)
	_, receiver := x.has(of, x.token)
	done := func() []byte {
		flags := byte(0)
		if router {
			flags |= 0x80
		}
		if receiver {
			flags |= 0x40
		}
		return slices.Concat(words(calls, deposit), []byte{flags}, words(lacks, 201_000))
	}
	if receiver {
		return done(), false
	}
	if need, got := x.least(of)+101_000, x.account(of).MicroAlgos.Raw; got < need {
		lacks, touched = need-got, true
	}
	if !router {
		calls, deposit, touched = calls+1, deposit+arcLeast, true
	}
	inbox, found := x.inbox(of)
	if !found {
		calls, deposit = calls+4, deposit+arcBox+2*arcLeast
		return done(), true
	}
	least, got := x.least(inbox), x.account(inbox).MicroAlgos.Raw
	if _, ok := x.has(inbox, x.token); !ok {
		calls, touched = calls+1, true
		if got < least+arcLeast {
			calls, deposit = calls+1, deposit+arcLeast
		}
	}
	if got > least {
		touched = true
		if lacks > 0 {
			spare, used := got-least, arcLeast+(calls+4)*1000
			free := uint64(0)
			if spare > used {
				free = spare - used
			}
			if free < lacks {
				lacks -= free
			}
		}
	}
	return done(), touched
}

func (x *arcWorld) ask(of basics.Address) {
	x.t.Helper()
	want, touched := x.answer(of)
	group := []tx.Transaction{x.call(arcStranger, arcInfo, of, of[:], word(uint64(x.token)))}
	if touched {
		group = append(group, x.peek)
	}
	x.says(x.good(group...), 0, want)
}

// lacks sends a group without each reference of its last call. Then another
// call of the group names it, so that only the pairs with it are missing.
func (x *arcWorld) lacks(fresh func() []tx.Transaction) {
	x.t.Helper()
	drop := func(change func(a, other *tx.Transaction)) {
		for _, elsewhere := range []bool{false, true} {
			group, other := fresh(), x.app(arcStranger, method(arcInbox), make([]byte, 32))
			other.ApplicationID, other.ApplicationArgs = x.peek.ApplicationID, nil
			change(&group[len(group)-1], &other)
			if elsewhere {
				group = slices.Insert(group, 0, other)
			}
			x.step(group...)
		}
	}
	group := fresh()
	call := group[len(group)-1]
	for i, who := range call.Accounts {
		drop(func(a, other *tx.Transaction) {
			a.Accounts, other.Accounts = slices.Delete(slices.Clone(a.Accounts), i, i+1), []basics.Address{who}
		})
	}
	drop(func(a, other *tx.Transaction) { other.ForeignAssets, a.ForeignAssets = a.ForeignAssets, nil })
	drop(func(a, other *tx.Transaction) { a.Boxes = nil })
	drop(func(a, other *tx.Transaction) { a.Boxes, a.Accounts, a.ForeignAssets = nil, nil, nil })
}

// fees sends a group with every fee from the least up to what it needs for n
// inner transactions. Then it passes.
func (x *arcWorld) fees(n uint64, group ...tx.Transaction) {
	x.t.Helper()
	for i := range n {
		x.bad(paying(1000*i+1999, group...)...)
	}
	x.good(paying(1000*n+1000, group...)...)
}

// placed starts the router over boxes that hold the given bytes.
func (x *arcWorld) placed(boxes map[string][]byte) {
	x.t.Helper()
	x.setup("txn NumAppArgs\nbz ready\ntxna ApplicationArgs 0\ntxna ApplicationArgs 1\nbox_put", 0, 0)
	x.must("setup.fund", x.pay(arcIssuer, 10_000_000))
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		a := x.app(arcIssuer, "")
		a.ApplicationArgs, a.Boxes = [][]byte{[]byte(name), boxes[name]}, []tx.BoxRef{{Name: []byte(name)}}
		x.must("setup.box", a)
	}
	x.update()
}

func TestM1ARC59(t *testing.T) {
	p := newPilotIn(t, "CC0-1.0/arc59/pilots.csv", "arc59", "arc59", pair{audit(t, arcDigest), audit(t, "01ba4719c80b6fe911b091a7c05124b64eeece964e09c058ef8f9805daca546b")})
	run := func(name string, body func(x *arcWorld)) { p.run(name, func(w *world) { body(newArc(w)) }, calm) }
	p.parallel(func() {
		// An asset goes to an inbox, is claimed and rejected, and then goes
		// to the receiver itself. The amounts are worked out by hand.
		run("life", func(x *arcWorld) {
			x.start(0)
			alice, router := x.addrs[arcAlice], x.id.Address()
			x.boxes = []string{string(alice[:])}
			x.join(arcBob, x.token)
			x.says(x.good(x.call(arcStranger, arcInbox, alice, alice[:])), 0, make([]byte, 32))
			x.bad(x.call(arcStranger, arcMake, alice, alice[:])) // the box costs algo
			x.good(x.pay(arcBob, 2*arcLeast))
			x.optIn(x.token)
			x.ask(alice)
			x.good(x.pay(arcBob, arcBox+2*arcLeast), x.send(arcBob, alice, 70, 0)[0], x.send(arcBob, alice, 70, 0)[1])
			inbox, ok := x.inbox(alice)
			if n, _ := x.has(inbox, x.token); !ok || n != 70 || x.account(inbox).MicroAlgos.Raw != 2*arcLeast || x.account(inbox).AuthAddr != router {
				x.t.Fatal(x.arm, "inbox", x.account(inbox))
			}
			if x.account(router).MicroAlgos.Raw != x.least(router) {
				x.t.Fatal(x.arm, "router keeps", x.account(router).MicroAlgos.Raw)
			}
			x.addrs = append(x.addrs, inbox)
			x.says(x.good(x.call(arcStranger, arcInbox, alice, alice[:])), 0, inbox[:])
			x.ask(alice)
			x.bad(x.call(arcAlice, arcAlgo, alice)) // nothing above the minimum
			more := append([]tx.Transaction{x.pay(arcBob, 5000)}, x.send(arcBob, alice, 30, 5000)...)
			x.good(more...)
			before := x.account(alice).MicroAlgos.Raw
			x.good(x.call(arcAlice, arcAlgo, alice))
			if got := x.account(alice).MicroAlgos.Raw; got != before+5000-10_000 {
				x.t.Fatal(x.arm, "algo", got-before)
			}
			x.bad(x.call(arcAlice, arcClaim, alice, word(uint64(x.token)))) // alice has not joined
			x.good(x.transfer(arcAlice, alice, x.token, 0), x.call(arcAlice, arcClaim, alice, word(uint64(x.token))))
			if n, _ := x.has(alice, x.token); n != 100 || x.account(inbox).MicroAlgos.Raw != arcLeast {
				x.t.Fatal(x.arm, "claimed", n, x.account(inbox))
			}
			x.ask(alice)
			x.good(append([]tx.Transaction{x.pay(arcBob, 7)}, x.send(arcBob, alice, 1, 7)...)...)
			if n, _ := x.has(alice, x.token); n != 101 {
				x.t.Fatal(x.arm, "directly", n)
			}
			// Alice leaves the asset, gets some again and does not want it.
			leave := x.transfer(arcAlice, x.addrs[arcBob], x.token, 0)
			leave.AssetCloseTo = x.addrs[arcBob]
			x.good(leave)
			x.good(append([]tx.Transaction{x.pay(arcBob, arcLeast)}, x.send(arcBob, alice, 9, 0)...)...)
			issued, _ := x.has(x.addrs[arcIssuer], x.token)
			x.good(x.call(arcAlice, arcReject, alice, word(uint64(x.token))))
			if n, _ := x.has(x.addrs[arcIssuer], x.token); n != issued+9 {
				x.t.Fatal(x.arm, "returned", n-issued)
			}
			x.bad(x.call(arcAlice, arcReject, alice, word(uint64(x.token))))
		})

		run("create", func(x *arcWorld) {
			for oc := range tx.DeleteApplicationOC + 1 {
				a := x.create(0, 0, 0, 0, method(arcCreate))
				a.OnCompletion = oc
				if oc != tx.NoOpOC && oc != tx.ClearStateOC && oc != tx.UpdateApplicationOC {
					x.bad(a)
				}
			}
			for _, args := range [][][]byte{nil, {{}}, {unhex(method(arcCreate))[:3]}, {append(unhex(method(arcCreate)), 0)}, {unhex(method(arcInbox)), make([]byte, 32)}} {
				a := x.create(0, 0, 0, 0, "")
				a.ApplicationArgs = args
				x.bad(a)
			}
			x.good(x.create(0, 0, 0, 0, method(arcCreate), []byte("more")))
			x.bad(x.app(0, method(arcCreate)))
		})

		run("forms", func(x *arcWorld) {
			x.start(5_000_000)
			alice := x.addrs[arcAlice]
			x.boxes = []string{string(alice[:])}
			x.join(arcAlice, x.other)
			x.join(arcBob, x.token)
			x.optIn(x.token)
			x.make(alice)
			x.good(x.send(arcBob, alice, 500, 9)...)
			born := x.create(0, 0, 0, 0, "")
			id := word(uint64(x.token))
			for _, a := range []tx.Transaction{
				x.call(arcStranger, arcOptIn, alice, id), x.call(arcStranger, arcMake, alice, alice[:]), x.call(arcStranger, arcInfo, alice, alice[:], id),
				x.call(arcStranger, arcInbox, alice, alice[:]), x.call(arcAlice, arcAlgo, alice), x.call(arcAlice, arcClaim, alice, id), x.call(arcAlice, arcReject, alice, id), x.call(arcAlice, "none()void", alice),
				x.call(arcBob, arcSend, alice, alice[:], word(1)), // first in the group
			} {
				x.tries(born, a)
			}
			for i, change := range [][]byte{nil, {5}, make([]byte, 9), alice[:31], append(alice[:], 0)} {
				for at := range 2 {
					g := x.send(arcBob, alice, 5, 5)
					g[1].ApplicationArgs = slices.Clone(g[1].ApplicationArgs)
					g[1].ApplicationArgs[at+1] = change
					if x.step(g...) != (at == 1 && i < 2) {
						x.t.Fatal(x.arm, "argument", at, i)
					}
				}
			}
			g := x.send(arcBob, alice, 5, 5)
			g[1].ApplicationArgs = g[1].ApplicationArgs[:2]
			x.bad(g...)
			for _, front := range []tx.Transaction{x.pay(arcBob, 1), x.call(arcBob, arcInbox, alice, alice[:]), x.transfer(arcBob, alice, x.other, 0), x.transfer(arcAlice, x.addrs[arcAlice], x.other, 0)} {
				x.bad(front, x.send(arcBob, alice, 5, 5)[1])
			}
		})

		run("references", func(x *arcWorld) {
			x.start(5_000_000)
			alice, carol := x.addrs[arcAlice], x.addrs[arcCarol]
			x.boxes = []string{string(alice[:]), string(carol[:])}
			x.join(arcBob, x.token)
			id := word(uint64(x.token))
			x.lacks(func() []tx.Transaction { return []tx.Transaction{x.call(arcBob, arcOptIn, alice, id)} })
			x.fees(1, x.call(arcBob, arcOptIn, alice, id))
			for _, of := range []basics.Address{alice, carol} {
				if of == alice {
					x.make(alice)
				}
				x.lacks(func() []tx.Transaction { return []tx.Transaction{x.call(arcBob, arcInfo, of, of[:], id)} })
				x.lacks(func() []tx.Transaction { return []tx.Transaction{x.call(arcBob, arcInbox, of, of[:])} })
				x.lacks(func() []tx.Transaction { return x.send(arcBob, of, 5, 7) })
				x.lacks(func() []tx.Transaction { return []tx.Transaction{x.call(arcBob, arcMake, of, of[:])} })
			}
			// Alice has joined the asset, and her inbox still holds some.
			inbox, _ := x.inbox(alice)
			filled := func() {
				if n, _ := x.has(inbox, x.token); n == 0 {
					if _, ok := x.has(alice, x.token); ok {
						leave := x.transfer(arcAlice, x.addrs[arcBob], x.token, 0)
						leave.AssetCloseTo = x.addrs[arcBob]
						x.good(leave)
					}
					x.good(x.send(arcBob, alice, 5, 7)...)
					x.good(x.transfer(arcAlice, alice, x.token, 0))
				}
				a := x.pay(arcBob, 5)
				a.Receiver = inbox
				x.good(a)
			}
			for _, signature := range []string{arcClaim, arcReject, arcAlgo} {
				x.lacks(func() []tx.Transaction {
					filled()
					return []tx.Transaction{x.call(arcAlice, signature, alice, id)}
				})
			}
		})

		// Another application of the group uses up what may be written.
		run("quota", func(x *arcWorld) {
			x.start(5_000_000)
			alice := x.addrs[arcAlice]
			x.boxes = []string{string(alice[:])}
			big := x.companion("byte \"big\"\nint 4096\nbox_create\nassert")
			big.ApplicationArgs, big.Boxes = [][]byte{{1}}, []tx.BoxRef{{Name: []byte("big")}}
			fund := x.pay(arcIssuer, 5_000_000)
			fund.Receiver = big.ApplicationID.Address()
			x.must("setup.big", fund)
			for _, a := range []tx.Transaction{x.call(arcBob, arcMake, alice, alice[:]), x.call(arcBob, arcInfo, alice, alice[:], word(uint64(x.token)))} {
				x.bad(big, x.advance(2), a)
			}
		})

		// The caller pays for all inner calls.
		run("fees", func(x *arcWorld) {
			x.start(5_000_000)
			alice, carol := x.addrs[arcAlice], x.addrs[arcCarol]
			x.boxes = []string{string(alice[:]), string(carol[:])}
			x.join(arcBob, x.token)
			id := word(uint64(x.token))
			x.optIn(x.token)
			x.fees(2, x.advance(1), x.call(arcBob, arcMake, alice, alice[:])) // the creation and its own payment
			x.fees(0, x.call(arcBob, arcMake, alice, alice[:]))
			x.fees(0, x.call(arcBob, arcInfo, carol, carol[:], id))
			x.fees(0, x.call(arcBob, arcInbox, carol, carol[:]))
			x.fees(4, x.send(arcBob, alice, 5, 7)...) // deposit, opt-in, transfer, extra
			x.fees(1, x.send(arcBob, alice, 5, 0)...)
			x.fees(1, x.call(arcAlice, arcAlgo, alice))
			x.fees(6, x.send(arcBob, carol, 5, 7)...)
			x.good(x.transfer(arcAlice, alice, x.token, 0))
			x.fees(2, x.send(arcBob, alice, 5, 7)...)
			x.fees(2, x.call(arcAlice, arcClaim, alice, id))
			x.fees(2, x.call(arcCarol, arcReject, carol, id))
		})

		// The answer for every combination of accounts, with the balances around
		// each limit.
		for _, router := range []bool{false, true} {
			for _, state := range []string{"none", "made", "joined", "other"} {
				run(fmt.Sprintf("info-%t-%s", router, state), func(x *arcWorld) {
					x.start(5_000_000)
					x.join(arcBob, x.other)
					if router {
						x.optIn(x.token)
					}
					for _, algo := range []uint64{0, arcLeast, 201_000 - 7000, 201_000 - 1, 201_000, 201_001, 1_000_000} {
						of := x.somebody(algo)
						x.boxes = []string{string(of[:])}
						if state == "none" {
							x.ask(of)
							continue
						}
						inbox, has := x.make(of), uint64(0)
						to := func(n uint64) {
							if n > has {
								a := x.pay(arcIssuer, n-has)
								a.Receiver = inbox
								x.must("setup.spare", a)
								has = n
							}
						}
						x.ask(of)
						if state == "joined" || state == "other" {
							was := x.token
							if state == "other" {
								x.token = x.other
							}
							x.join(arcBob, x.token)
							x.optIn(x.token)
							x.good(x.send(arcBob, of, 1, 0)...)
							x.token = was
							has = 2 * arcLeast
							x.ask(of)
						}
						least := x.least(inbox)
						lacks := uint64(0)
						if algo < 201_000 {
							lacks = 201_000 - max(algo, 0)
						}
						for calls := uint64(1); calls < 5; calls++ {
							for _, n := range []uint64{0, 1, arcLeast - 1, arcLeast, arcLeast + (calls+4)*1000, arcLeast + (calls+4)*1000 + 1, arcLeast + (calls+4)*1000 + lacks - 1, arcLeast + (calls+4)*1000 + lacks} {
								if least+n > has {
									to(least + n)
									x.ask(of)
								}
							}
						}
						to(3_000_000)
						x.ask(of)
					}
				})
			}
		}
		run("info-receiver", func(x *arcWorld) {
			x.start(5_000_000)
			alice := x.addrs[arcAlice]
			x.boxes = []string{string(alice[:])}
			x.ask(alice)
			x.join(arcAlice, x.token)
			x.ask(alice)
			x.make(alice)
			x.ask(alice)
			x.optIn(x.token)
			x.ask(alice)
			x.ask(x.id.Address()) // the router asks about itself
			// The temporary box must be affordable at the end only.
			x.good(x.call(arcStranger, arcInfo, x.addrs[arcBob], x.addrs[arcBob][:], word(uint64(x.token))))
			x.token = 999
			x.ask(alice)
		})

		// Every way through a transfer.
		run("send", func(x *arcWorld) {
			alice, carol := x.addrs[arcAlice], x.addrs[arcCarol]
			x.boxes = []string{string(alice[:]), string(carol[:])}
			x.start(arcLeast)
			x.join(arcBob, x.token)
			x.bad(x.send(arcBob, alice, 5, 0)...) // the router has not joined
			x.bad(x.call(arcBob, arcOptIn, alice, word(uint64(x.token))))
			x.good(x.pay(arcBob, arcLeast))
			x.optIn(x.token)
			x.optIn(x.token) // again
			x.bad(x.call(arcBob, arcOptIn, alice, word(999)))
			away := x.send(arcBob, alice, 5, 0)
			away[0].AssetReceiver = x.addrs[arcIssuer]
			x.bad(away...)
			x.bad(x.send(arcBob, alice, 5, 0)...)                                                                // no algo for the box
			x.bad(append([]tx.Transaction{x.pay(arcBob, arcBox)}, x.send(arcBob, alice, 5, 0)...)...)            // nor for the inbox
			x.bad(append([]tx.Transaction{x.pay(arcBob, arcBox+arcLeast)}, x.send(arcBob, alice, 5, 0)...)...)   // nor for the asset
			x.bad(append([]tx.Transaction{x.pay(arcBob, arcBox+2*arcLeast)}, x.send(arcBob, alice, 5, 1)...)...) // nor for the rest
			x.good(append([]tx.Transaction{x.pay(arcBob, arcBox+2*arcLeast)}, x.send(arcBob, alice, 0, 0)...)...)
			inbox, _ := x.inbox(alice)
			x.addrs = append(x.addrs, inbox)
			for _, extra := range []uint64{0, 1, math.MaxUint64} {
				if x.step(x.send(arcBob, alice, 5, extra)...) != (extra == 0) {
					x.t.Fatal(x.arm, "extra", extra)
				}
			}
			x.good(x.pay(arcBob, 1_000_000))
			// An inbox with enough algo gets no deposit.
			x.join(arcBob, x.other)
			x.optIn(x.other)
			for i, spare := range []uint64{arcLeast - 1, 1, arcLeast} {
				was := x.token
				if i > 0 {
					x.token = x.asset()
					x.join(arcBob, x.token)
					x.optIn(x.token)
				} else {
					x.token = x.other
				}
				need := x.least(inbox) + spare
				if has := x.account(inbox).MicroAlgos.Raw; has < need {
					a := x.pay(arcBob, need-has)
					a.Receiver = inbox
					x.good(a)
				}
				x.good(x.send(arcBob, alice, 5, 0)...)
				x.token = was
			}
			// An inbox that exists already but was never used.
			x.make(carol)
			x.good(x.send(arcBob, carol, 5, 3)...)
			// The sender passes everything on and leaves the asset.
			all := x.send(arcBob, carol, 0, 0)
			all[0].AssetCloseTo = x.id.Address()
			x.good(all...)
			// To an account that has joined, to the sender and to the router itself.
			x.join(arcAlice, x.token)
			x.good(x.send(arcAlice, alice, 5, 0)...)
			x.good(x.send(arcAlice, alice, 5, 1)...)
			x.bad(x.send(arcAlice, alice, 5, 1<<60)...)
			x.good(x.send(arcAlice, x.id.Address(), 5, 1)...)
			freeze := func(who basics.Address, on bool) {
				a := tx.Transaction{Type: protocol.AssetFreezeTx}
				a.Sender, a.Fee.Raw, a.FreezeAccount, a.FreezeAsset, a.AssetFrozen = x.addrs[arcIssuer], 1000, who, x.token, on
				x.must("setup.freeze", a)
			}
			freeze(alice, true)
			x.bad(x.send(arcAlice, carol, 1, 0)...)
			x.join(arcBob, x.token)
			x.bad(x.send(arcBob, alice, 5, 0)...)
			// Frozen inboxes neither take nor give.
			carols, _ := x.inbox(carol)
			freeze(carols, true)
			x.bad(x.send(arcBob, carol, 5, 0)...)
			x.join(arcCarol, x.other)
			for _, signature := range []string{arcClaim, arcReject} {
				x.step(x.call(arcCarol, signature, carol, word(uint64(x.token))))
			}
			freeze(carols, false)
			x.good(x.transfer(arcCarol, carol, x.token, 0))
			x.good(x.call(arcCarol, arcClaim, carol, word(uint64(x.token))))
		})

		run("claim", func(x *arcWorld) {
			x.start(5_000_000)
			alice := x.addrs[arcAlice]
			x.boxes = []string{string(alice[:])}
			x.join(arcBob, x.token)
			x.optIn(x.token)
			id := word(uint64(x.token))
			x.bad(x.call(arcAlice, arcClaim, alice, id)) // no inbox
			x.bad(x.call(arcAlice, arcReject, alice, id))
			x.bad(x.call(arcAlice, arcAlgo, alice))
			inbox := x.make(alice)
			for _, signature := range []string{arcClaim, arcReject, arcAlgo} {
				x.bad(x.call(arcAlice, signature, alice, id)) // an empty one, which has not joined
			}
			give := x.pay(arcBob, 1)
			give.Receiver = inbox
			x.good(give)
			x.good(x.call(arcAlice, arcAlgo, alice))
			x.good(x.send(arcBob, alice, 5, 0)...)
			x.bad(x.call(arcAlice, arcReject, alice, word(999)))
			x.bad(x.call(arcAlice, arcClaim, alice, word(999)))
			// Its creator can destroy an asset that lies in no other account.
			rare := x.asset()
			was := x.token
			x.token = rare
			x.good(x.transfer(arcAlice, alice, rare, 0))
			x.optIn(rare)
			x.good(x.send(arcIssuer, x.addrs[arcCarol], 0, 0)...)
			carol := x.addrs[arcCarol]
			x.boxes = append(x.boxes, string(carol[:]))
			destroy := tx.Transaction{Type: protocol.AssetConfigTx}
			destroy.Sender, destroy.Fee.Raw, destroy.ConfigAsset = x.addrs[arcIssuer], 1000, rare
			x.must("setup.destroy", destroy)
			x.ask(carol)
			x.bad(x.call(arcCarol, arcReject, carol, word(uint64(rare))))
			x.step(x.call(arcCarol, arcClaim, carol, word(uint64(rare))))
			x.bad(x.send(arcAlice, carol, 0, 0)...)
			x.token = was
			// The creator has an inbox of its own and rejects to itself.
			issuer := x.addrs[arcIssuer]
			x.boxes = append(x.boxes, string(issuer[:]))
			x.make(issuer)
			x.good(x.call(arcIssuer, arcInfo, issuer, issuer[:], id))
		})

		// Boxes that the router never writes, and an inbox of somebody else.
		for _, value := range [][]byte{nil, make([]byte, 32), {5}, make([]byte, 31), make([]byte, 33), bytes.Repeat([]byte{7}, 1100)} {
			run(fmt.Sprint("box-", len(value), "-", len(value) > 0 && value[0] == 0), func(x *arcWorld) {
				alice, carol := x.addrs[arcAlice], x.addrs[arcCarol]
				x.boxes = []string{string(alice[:]), string(carol[:])}
				x.placed(map[string][]byte{string(alice[:]): value, string(carol[:]): x.addrs[arcStranger][:]})
				x.join(arcBob, x.token)
				x.join(arcStranger, x.token)
				x.optIn(x.token)
				id := word(uint64(x.token))
				for i, of := range []basics.Address{alice, carol} {
					who := []int{arcAlice, arcCarol}[i]
					x.step(x.call(who, arcInbox, of, of[:]))
					x.step(x.call(who, arcMake, of, of[:]))
					x.step(x.call(who, arcInfo, of, of[:], id))
					x.step(x.send(arcBob, of, 5, 5)...)
					x.step(x.call(who, arcClaim, of, id))
					x.step(x.call(who, arcReject, of, id))
					x.step(x.call(who, arcAlgo, of))
				}
			})
		}
	})
	p.done(753)
}
