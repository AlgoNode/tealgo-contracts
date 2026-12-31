//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	voteBudget     = "increase_budget"
	voteManager    = "set_manager"
	voteProposals  = "set_proposal_manager"
	votePropose    = "create_proposal"
	voteApprove    = "approve_proposal"
	voteCancel     = "cancel_proposal"
	voteExecute    = "execute_proposal"
	voteCast       = "cast_vote"
	voteDelay      = "set_voting_delay"
	voteDuration   = "set_voting_duration"
	voteThreshold  = "set_proposal_threshold"
	voteNumerator  = "set_proposal_threshold_numerator"
	voteQuorum     = "set_quorum_threshold"
	voteNoApproval = "disable_approval_requirement"
	voteProposal   = "get_proposal"
	voteVoted      = "has_voted"
	voteBox        = "get_box"
	voteUpdate     = "update_application"
)

const tinyDay = 86_400

// voteWorld is a Proposal Voting application with the original Vault or with a
// program that gives the answers of a test.
type voteWorld struct {
	*lockWorld
	fake *xgovWorld // that program, if there is one
}

func newVotes(w *world, vault *pair) *voteWorld {
	x := &voteWorld{lockWorld: newLocks(w)}
	if vault != nil {
		x.companion(*vault)
		x.id = 1
		for i, who := range []int{tinyAlice, tinyBob, tinyCarol} {
			x.must("setup.lock", x.filled(x.locks(who, []uint64{2_000_000, 1_000_000, 600_000}[i]*tinyUnit, x.week(200)))...)
		}
		x.id = 0
	} else {
		x.id = 1
		x.fake = &xgovWorld{world: w}
		x.vault = x.fake.stand(x.addrs[tinyOwner])
		x.fake.set(x.vault, voteBudget, []byte{})
		x.filler = x.to(x.vault, tinyOwner, voteBudget)
		x.powers(1_000_000*tinyUnit, 3_000_000*tinyUnit)
		x.id = 0
	}
	x.uints, x.slices, x.pages = 8, 2, 1
	return x
}

// powers are the answers of the program instead of the Vault.
func (x *voteWorld) powers(one, all uint64) {
	x.fake.set(x.vault, lockPower, append([]byte("\x15\x1f\x7c\x75"), word(one)...))
	x.fake.set(x.vault, lockPowerAt, append([]byte("\x15\x1f\x7c\x75"), word(one)...))
	x.fake.set(x.vault, lockTotal, append([]byte("\x15\x1f\x7c\x75"), word(all)...))
}

func (x *voteWorld) begin() {
	x.t.Helper()
	x.start("create_application", x.vault)
}

func proposalID(n int) string { return fmt.Sprintf("bafkreig%051d", n) }

// tell makes a call that can use the boxes of a proposal and the Vault.
func (x *voteWorld) tell(from int, method string, args ...any) tx.Transaction {
	a := x.ask(from, append([]any{method}, args...)...)
	a.ForeignApps, a.Fee.Raw = []basics.AppIndex{x.vault}, 1000
	if len(args) > 0 {
		if id, ok := args[0].(string); ok && len(id) == 59 {
			a.Boxes = x.own("p" + id)
			if b := x.box("p" + id); b != nil && (method == voteCast || method == voteVoted) {
				who := x.addrs[from]
				if method == voteVoted {
					who = args[1].(basics.Address)
				}
				a.Boxes = append(a.Boxes, x.own("a"+string(who[:])+string(word(binary.BigEndian.Uint64(b)/192)))...)
			}
		}
	}
	return a
}

// own names boxes of the tested application.
func (x *voteWorld) own(names ...string) (refs []tx.BoxRef) {
	for _, n := range names {
		refs = append(refs, tx.BoxRef{Name: []byte(n)})
		if !slices.Contains(x.boxes, n) {
			x.boxes = append(x.boxes, n)
		}
	}
	return refs
}

func (x *voteWorld) proposes(from, n int, executor int) tx.Transaction {
	a := x.tell(from, votePropose, proposalID(n), string(bytes.Repeat([]byte{byte(n)}, 34)), x.addrs[executor])
	a.Fee.Raw = 3000
	x.beside = nil
	if x.fake == nil {
		x.beside = x.named(string(x.addrs[from][:]), totalBox(x.stored("total_power_count")-1))
	}
	return a
}

// votes gives the index of the first power of the account.
func (x *voteWorld) votes(from, n int, vote uint64) tx.Transaction {
	a := x.tell(from, voteCast, proposalID(n), vote, 0)
	a.Fee.Raw = 2000
	x.beside = nil
	if x.fake == nil {
		x.beside = x.named(string(x.addrs[from][:]), x.powerBox(from, 0))
	}
	return a
}

func (x *voteWorld) asks(method string, n int) tx.Transaction {
	from := map[string]int{voteExecute: tinyBob}[method] // or the owner
	return x.tell(from, method, proposalID(n))
}

func (x *voteWorld) stage(n int, want uint64) {
	x.t.Helper()
	a := x.asks(voteProposal, n)
	x.returns(x.good(a), 0, x.box("p"+proposalID(n)), word(want))
}

// voteStart is when the voting on a proposal begins, and when it ends.
func (x *voteWorld) times(n int) (start, end uint64) {
	b := x.box("p" + proposalID(n))
	return binary.BigEndian.Uint64(b[16:]), binary.BigEndian.Uint64(b[24:])
}

func TestM1TinymanVoting(t *testing.T) {
	p := tinyPilot(t, "tinymanvoting", "tinymanvoting", tinyVoting, tinyClear9)
	vault := &pair{audit(t, tinyVault), audit(t, tinyClear9)}
	run := func(name string, vault *pair, body func(x *voteWorld)) {
		p.run(name, func(w *world) { w.light = true; body(newVotes(w, vault)) }, tinyStart)
	}
	p.parallel(func() {
		run("life", vault, voteLife)

		run("create", nil, func(x *voteWorld) {
			x.small("create_application", x.vault)
			for _, args := range [][]any{nil, {"other"}, {"create_application"}, {"create_application", make([]byte, 9)}, {voteUpdate}} {
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.UpdateApplicationOC} {
					a := x.birth(args...)
					a.OnCompletion = oc
					x.runAt(0, "other", a)
				}
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.UpdateApplicationOC} {
				a := x.birth("create_application", x.vault)
				a.OnCompletion = oc
				x.runAt(0, "action", a)
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
			x.begin()
			x.bad(x.ask(tinyOwner, "create_application", x.vault))
			x.bad(x.ask(tinyOwner))
		})

		run("forms", vault, voteForms)

		// Every method from every account, and a new manager of each kind.
		run("roles", nil, func(x *voteWorld) {
			x.begin()
			calls := func() {
				for from := tinyOwner; from <= tinyStranger; from++ {
					for _, method := range []string{voteDelay, voteDuration, voteThreshold, voteNumerator, voteQuorum} {
						for _, n := range []uint64{0, 1, 100, 101, math.MaxUint64} {
							x.send(x.tell(from, method, n))
						}
					}
					for _, method := range []string{voteApprove, voteCancel, voteExecute, voteProposal} {
						x.send(x.tell(from, method, proposalID(1)))
					}
					x.send(x.tell(from, voteNoApproval))
					a := x.ask(from, voteUpdate)
					a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
					x.send(a)
				}
			}
			calls()
			x.bad(x.tell(tinyManager, voteManager, x.addrs[tinyManager]))
			x.bad(x.tell(tinyManager, voteProposals, x.addrs[tinyManager]))
			x.good(x.tell(tinyOwner, voteProposals, x.addrs[tinyManager]))
			calls()
			x.good(x.tell(tinyOwner, voteManager, x.addrs[tinyAlice]))
			x.bad(x.tell(tinyOwner, voteProposals, x.addrs[tinyManager]))
			x.bad(x.tell(tinyManager, voteManager, x.addrs[tinyManager]))
			x.good(x.tell(tinyAlice, voteProposals, x.addrs[tinyBob]))
			calls()
			x.good(x.tell(tinyAlice, voteManager, make([]byte, 32)))
			x.bad(x.tell(tinyAlice, voteManager, x.addrs[tinyAlice]))
		})

		// Every call in every state of a proposal, at its first and last moment.
		run("stages", nil, voteStages)

		// The limits of a proposal.
		run("limits", nil, voteLimits)

		// More proposals than one sheet of votes holds.
		run("sheets", nil, func(x *voteWorld) {
			x.begin()
			x.good(x.tell(tinyOwner, voteNoApproval))
			x.fillers = 1
			for n := range 200 {
				x.good(x.proposes(tinyAlice, n, tinyBob))
			}
			x.jump(3 * tinyDay)
			for _, n := range []int{0, 1, 7, 8, 190, 191, 192, 193, 199} {
				for _, who := range []int{tinyAlice, tinyBob} {
					x.good(x.tell(tinyStranger, voteVoted, proposalID(n), x.addrs[who]))
					x.good(x.votes(who, n, 1))
					x.bad(x.votes(who, n, 1))
					x.returns(x.good(x.tell(tinyStranger, voteVoted, proposalID(n), x.addrs[who])), 0, []byte{0x80})
				}
				x.returns(x.good(x.tell(tinyStranger, voteVoted, proposalID(n), x.addrs[tinyCarol])), 0, []byte{0})
			}
		})

		// Answers of another program in the place of the Vault.
		run("answers", nil, voteAnswers)

		for seed := range uint64(5) {
			run(fmt.Sprint("random-", seed), vault, func(x *voteWorld) { voteRandom(x, seed) })
			run(fmt.Sprint("fake-", seed), nil, func(x *voteWorld) { voteRandom(x, seed) })
		}
	})
	p.done(1121) // follows a jump and has no label
}

// voteLife has one proposal of each fate.
func voteLife(x *voteWorld) {
	x.begin()
	at := x.now()
	x.good(x.proposes(tinyAlice, 1, tinyBob))
	x.bad(x.proposes(tinyBob, 1, tinyBob)) // exists
	x.good(x.proposes(tinyBob, 2, tinyBob))
	x.bad(x.proposes(tinyStranger, 3, tinyBob)) // no power
	b := x.box("p" + proposalID(1))
	if len(b) != 182 || !bytes.Equal(b[:16], words(0, at)) || !bytes.Equal(b[84:116], x.addrs[tinyAlice][:]) || !bytes.Equal(b[150:], x.addrs[tinyBob][:]) {
		x.t.Fatalf("%s: proposal %x", x.arm, b)
	}
	x.stage(1, 0)
	x.good(x.asks(voteApprove, 1))
	x.good(x.asks(voteApprove, 2))
	start, end := x.times(1)
	if start != (at/tinyDay+3)*tinyDay || end != start+7*tinyDay {
		x.t.Fatal(x.arm, "voting from", start, "to", end)
	}
	x.stage(1, 2)
	x.bad(x.votes(tinyAlice, 1, 1))
	x.at(start)
	x.stage(1, 3)
	x.good(x.votes(tinyAlice, 1, 1))
	x.bad(x.votes(tinyAlice, 1, 1))
	x.good(x.votes(tinyBob, 1, 0))
	x.good(x.votes(tinyCarol, 1, 2))
	x.good(x.votes(tinyBob, 2, 1))
	x.bad(x.votes(tinyStranger, 1, 1)) // no account in the Vault
	x.bad(x.asks(voteExecute, 1))
	x.at(end)
	x.bad(x.votes(tinyCarol, 2, 1))
	x.stage(1, 5)
	x.stage(2, 4)
	x.jump(1)
	x.bad(x.asks(voteExecute, 2))
	x.good(x.asks(voteExecute, 1))
	x.bad(x.asks(voteExecute, 1))
	x.stage(1, 6)
	x.bad(x.asks(voteCancel, 1))
	x.catchUp()
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.proposes(tinyAlice, 4, tinyBob)} })
	x.good(x.proposes(tinyAlice, 5, tinyBob))
	x.good(x.asks(voteCancel, 5))
	x.stage(5, 1)
	power := binary.BigEndian.Uint64(x.box("p" + proposalID(1))[64:])
	if want := uint64(2_000_000*tinyUnit) * 200 / 208; math.Abs(float64(power)/float64(want)-1) > 0.01 {
		x.t.Fatal(x.arm, "power for it", power, "instead of", want)
	}
}

func voteForms(x *voteWorld) {
	x.begin()
	one := func(call func() tx.Transaction) {
		x.t.Helper()
		x.mangle(func() []tx.Transaction { return []tx.Transaction{call()} })
	}
	n := 0
	fresh := func() int { n++; return n }
	one(func() tx.Transaction { return x.proposes(tinyAlice, fresh(), tinyBob) })
	for _, method := range []string{voteDelay, voteDuration, voteThreshold, voteNumerator, voteQuorum} {
		value := map[string]uint64{voteDelay: 2, voteDuration: 7}[method]
		one(func() tx.Transaction { return x.tell(tinyOwner, method, value) })
	}
	for _, method := range []string{voteManager, voteProposals} {
		one(func() tx.Transaction { return x.tell(tinyOwner, method, x.addrs[tinyOwner]) })
	}
	one(func() tx.Transaction {
		a := x.tell(tinyOwner, voteBudget, 1)
		a.Fee.Raw = 2000
		return a
	})
	one(func() tx.Transaction { return x.ask(tinyOwner, voteUpdate) })
	made := func(method string) func() tx.Transaction {
		return func() tx.Transaction {
			x.good(x.proposes(tinyAlice, fresh(), tinyBob))
			return x.asks(method, n)
		}
	}
	one(made(voteApprove))
	one(made(voteCancel))
	one(made(voteProposal))
	first := n
	one(func() tx.Transaction { return x.tell(tinyOwner, voteVoted, proposalID(first), x.addrs[tinyAlice]) })
	one(func() tx.Transaction {
		a := x.ask(tinyStranger, voteBox, "p"+proposalID(first))
		a.Boxes = x.own("p" + proposalID(first))
		return a
	})
	one(func() tx.Transaction { return x.tell(tinyOwner, voteNoApproval) })
	for range 60 {
		x.good(x.proposes(tinyAlice, fresh(), tinyBob))
	}
	x.jump(4 * tinyDay)
	at := n
	one(func() tx.Transaction { at--; return x.votes(tinyAlice, at, 1) })
	x.good(x.votes(tinyAlice, first+1, 1))
	for at := first; at <= n; at++ {
		x.send(x.votes(tinyAlice, at, 1))
	}
	x.jump(10 * tinyDay)
	at = n
	one(func() tx.Transaction { at--; return x.asks(voteExecute, at) })
	for _, name := range []string{"none", string(make([]byte, 65)), ""} {
		a := x.ask(tinyStranger, voteBox, name)
		x.send(a)
		if name == "none" {
			a.Boxes = x.own(name)
			x.good(a)
		}
	}
	// Calls for budget: none, many, and too many for a group.
	for _, count := range []uint64{0, 1, 5, 200, math.MaxUint64} {
		a := x.tell(tinyStranger, voteBudget, count)
		a.Fee.Raw = 1_000_000
		x.send(a)
		x.lacks(func() []tx.Transaction { a := a; a.Fee.Raw = 1000 + 1000*min(count, 6); return []tx.Transaction{a} })
	}
}

func voteStages(x *voteWorld) {
	x.begin()
	x.powers(2_000_000*tinyUnit, 3_000_000*tinyUnit)
	n := 0
	// everything tries all calls on copies of the current state.
	everything := func(stage string, prepare func(n int)) {
		for _, call := range []func(n int) tx.Transaction{
			func(n int) tx.Transaction { return x.asks(voteApprove, n) },
			func(n int) tx.Transaction { return x.asks(voteCancel, n) },
			func(n int) tx.Transaction { return x.asks(voteExecute, n) },
			func(n int) tx.Transaction { return x.tell(tinyAlice, voteExecute, proposalID(n)) },
			func(n int) tx.Transaction { return x.votes(tinyAlice, n, 1) },
			func(n int) tx.Transaction { return x.asks(voteProposal, n) },
			func(n int) tx.Transaction { return x.tell(tinyOwner, voteVoted, proposalID(n), x.addrs[tinyAlice]) },
		} {
			n++
			x.good(x.proposes(tinyAlice, n, tinyBob))
			prepare(n)
			x.send(call(n))
		}
	}
	voting := func(moment func(start, end uint64) uint64, votes ...uint64) func(n int) {
		return func(n int) {
			x.good(x.asks(voteApprove, n))
			start, end := x.times(n)
			x.at(start)
			for i, vote := range votes {
				if vote < 3 {
					x.good(x.votes(tinyBob+i, n, vote))
				}
			}
			x.at(moment(start, end))
		}
	}
	first := func(start, end uint64) uint64 { return start }
	early := func(start, end uint64) uint64 { return start - 1 }
	last := func(start, end uint64) uint64 { return end - 1 }
	over := func(start, end uint64) uint64 { return end }
	after := func(start, end uint64) uint64 { return end + 1 }
	everything("new", func(int) {})
	everything("cancelled", func(n int) { x.good(x.asks(voteCancel, n)) })
	everything("approved and cancelled", func(n int) { x.good(x.asks(voteApprove, n)); x.good(x.asks(voteCancel, n)) })
	everything("approved", voting(early))
	everything("open", voting(first))
	everything("last", voting(last, 1))
	everything("over", voting(over, 1, 1))
	everything("accepted", voting(after, 1, 1))
	everything("abstained", voting(after, 2, 2))
	everything("tied", voting(after, 1, 0, 2))
	everything("refused", voting(after, 0, 0, 1, 2))
	everything("empty", voting(after))
	everything("executed", func(n int) { voting(after, 1, 1)(n); x.good(x.asks(voteExecute, n)) })
	x.good(x.tell(tinyOwner, voteNoApproval))
	everything("unapproved", func(int) {})
	x.bad(x.asks(voteProposal, n+1))
	x.bad(x.asks(voteApprove, n+1))
	x.bad(x.asks(voteCancel, n+1))
	x.bad(x.asks(voteExecute, n+1))
	x.bad(x.votes(tinyAlice, n+1, 1))
	x.bad(x.tell(tinyOwner, voteVoted, proposalID(n+1), x.addrs[tinyAlice]))
	for _, method := range []string{voteApprove, voteCancel, voteExecute, voteProposal, voteCast, voteVoted} { // no boxes
		a := x.votes(tinyAlice, n, 1)
		switch method {
		case voteCast:
		case voteVoted:
			a = x.tell(tinyOwner, voteVoted, proposalID(n), x.addrs[tinyAlice])
		default:
			a = x.asks(method, n)
		}
		for i := range len(a.Boxes) + 1 {
			a.Boxes = a.Boxes[:len(a.Boxes)-min(i, 1)]
			x.send(a)
		}
	}
}

func voteLimits(x *voteWorld) {
	x.begin()
	n := 0
	try := func() bool {
		n++
		r := x.send(x.proposes(tinyAlice, n, tinyBob))
		return r.FailureMessage == ""
	}
	const usual = 450_000 * tinyUnit
	for _, power := range []uint64{0, usual - 1, usual, usual + 1, math.MaxUint64} {
		x.powers(power, 100*usual)
		if try() != (power >= usual) {
			x.t.Fatal(x.arm, "threshold", power)
		}
	}
	for _, share := range []uint64{1, 33, 100} {
		x.good(x.tell(tinyOwner, voteNumerator, share))
		for _, all := range []uint64{usual, 3 * usual, 100 * usual, math.MaxUint64, 0} {
			for _, power := range []uint64{usual, all/100*share - 1, all / 100 * share, all/100*share + 1, all, math.MaxUint64} {
				x.powers(power, all)
				try()
			}
		}
	}
	x.good(x.tell(tinyOwner, voteNumerator, 0))
	x.good(x.tell(tinyOwner, voteThreshold, 0))
	x.powers(0, 0)
	x.good(x.proposes(tinyAlice, 0, tinyBob))
	// The time of the voting can be out of range.
	for _, delay := range []uint64{0, 1, math.MaxUint64, math.MaxUint64 / tinyDay, math.MaxUint64/tinyDay + 1, (math.MaxUint64 - x.now()) / tinyDay, (math.MaxUint64-x.now())/tinyDay - 1} {
		for _, duration := range []uint64{1, 7, math.MaxUint64, math.MaxUint64 / tinyDay} {
			x.good(x.tell(tinyOwner, voteDelay, delay))
			x.good(x.tell(tinyOwner, voteDuration, duration))
			x.good(x.proposes(tinyAlice, 1000+n, tinyBob))
			x.send(x.asks(voteApprove, 1000+n))
			x.send(x.asks(voteProposal, 1000+n))
			n++
		}
	}
	x.good(x.tell(tinyOwner, voteNoApproval))
	x.bad(x.tell(tinyOwner, voteNoApproval))
	x.bad(x.proposes(tinyAlice, 2000, tinyBob))
	x.good(x.tell(tinyOwner, voteDelay, 0))
	x.bad(x.proposes(tinyAlice, 2000, tinyBob))
	for _, duration := range []uint64{math.MaxUint64, math.MaxUint64/tinyDay + 1, math.MaxUint64 / tinyDay} {
		x.good(x.tell(tinyOwner, voteDuration, duration))
		x.bad(x.proposes(tinyAlice, 2000, tinyBob))
	}
	x.good(x.tell(tinyOwner, voteDuration, 1))
	for i, quorum := range []uint64{0, 1, 9, 10, 11, 20, 21, math.MaxUint64} {
		x.good(x.tell(tinyOwner, voteQuorum, quorum))
		x.good(x.proposes(tinyAlice, 3000+i, tinyBob))
	}
	x.at((x.now()/tinyDay + 1) * tinyDay)
	x.powers(10, 10)
	for i := range 8 {
		for j, who := range []int{tinyAlice, tinyBob, tinyCarol} {
			x.good(x.votes(who, 3000+i, uint64((i+j)%3)))
			x.good(x.asks(voteProposal, 3000+i))
		}
		x.bad(x.votes(tinyManager, 3000+i, 3))
		x.bad(x.votes(tinyManager, 3000+i, math.MaxUint64))
	}
	// Sums that are too large.
	for _, power := range []uint64{math.MaxUint64 - 5, math.MaxUint64 - 15} {
		x.powers(power, 0)
		for i := range 8 {
			x.send(x.votes(tinyManager, 3000+i, uint64(i%3)))
			x.send(x.votes(tinyOwner, 3000+i, uint64(i%3)))
		}
	}
	x.powers(0, 0)
	x.bad(x.votes(tinyStranger, 3000, 1))
}

func voteAnswers(x *voteWorld) {
	x.begin()
	x.good(x.tell(tinyOwner, voteNoApproval))
	x.good(x.proposes(tinyAlice, 1, tinyBob))
	x.jump(3 * tinyDay)
	ok4 := []byte("\x15\x1f\x7c\x75")
	for i, answer := range [][]byte{nil, {}, ok4, append(slices.Clone(ok4), 1), append(slices.Clone(ok4), make([]byte, 7)...), append(slices.Clone(ok4), words(500_000*tinyUnit, 7)...), []byte("nothing else of 12"), append([]byte{1, 2, 3, 4}, word(math.MaxUint64)...)} {
		for _, method := range []string{lockPower, lockTotal, lockPowerAt} {
			x.powers(1_000_000*tinyUnit, 3_000_000*tinyUnit)
			if answer == nil {
				x.fake.set(x.vault, method, nil)
			} else {
				x.fake.set(x.vault, method, answer)
			}
			x.send(x.proposes(tinyAlice, 10+i, tinyBob))
			if method == lockPowerAt {
				x.send(x.votes(tinyAlice+i%5, 1, 1))
			}
		}
	}
	x.powers(1_000_000*tinyUnit, 3_000_000*tinyUnit)
	x.fillers = 0 // they would make the Vault available
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.proposes(tinyAlice, 100, tinyBob)} })
	x.good(x.proposes(tinyAlice, 101, tinyBob))
	x.jump(3 * tinyDay)
	x.lacks(func() []tx.Transaction { return []tx.Transaction{x.votes(tinyStranger, 101, 1)} })
	// Other applications in its place.
	for _, vault := range []basics.AppIndex{0, 1, x.id} {
		x.earlier, x.id = append(x.earlier, x.id), 0
		x.start("create_application", vault)
		a := x.proposes(tinyAlice, 1, tinyBob)
		a.ForeignApps = []basics.AppIndex{max(vault, 1)}
		x.send(a)
		a = x.tell(tinyAlice, voteBudget, 2)
		a.Fee.Raw, a.ForeignApps = 3000, []basics.AppIndex{max(vault, 1)}
		x.send(a)
	}
}

func voteRandom(x *voteWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 108))
	x.begin()
	n := 0
	for step := range 150 {
		if x.fake == nil && step%25 == 0 {
			x.catchUp()
		}
		who, at := rng.IntN(tinyStranger+1), max(n-rng.IntN(5), 0)
		switch rng.IntN(16) {
		case 0, 1:
			x.jump([]uint64{1, rng.Uint64N(tinyDay), rng.Uint64N(8 * tinyDay)}[rng.IntN(3)])
		case 2, 3, 4:
			if r := x.send(x.proposes(tinyAlice+rng.IntN(3), n+1, rng.IntN(tinyStranger+1))); r.FailureMessage == "" {
				n++
			}
		case 5, 6:
			x.send(x.asks(voteApprove, at))
		case 7:
			x.send(x.asks(voteCancel, at))
		case 8:
			x.send(x.tell(who, voteExecute, proposalID(at)))
			for executor := range tinyStranger + 1 {
				x.send(x.tell(executor, voteExecute, proposalID(at)))
			}
		case 9:
			method := []string{voteDelay, voteDuration, voteThreshold, voteNumerator, voteQuorum}[rng.IntN(5)]
			x.send(x.tell(tinyOwner, method, []uint64{rng.Uint64N(4), 1 + rng.Uint64N(9), rng.Uint64N(1 << 41), rng.Uint64N(110), rng.Uint64N(1 << 42)}[slices.Index([]string{voteDelay, voteDuration, voteThreshold, voteNumerator, voteQuorum}, method)]))
		case 10:
			if x.fake != nil {
				x.powers(rng.Uint64N(1<<42), rng.Uint64N(1<<43))
			}
			if rng.IntN(10) == 0 {
				x.send(x.tell(tinyOwner, voteNoApproval))
			}
		case 11:
			x.send(x.asks(voteProposal, at))
			x.send(x.tell(who, voteVoted, proposalID(at), x.addrs[rng.IntN(tinyStranger+1)]))
		default:
			x.send(x.votes(who, at, rng.Uint64N(4)))
		}
	}
}
