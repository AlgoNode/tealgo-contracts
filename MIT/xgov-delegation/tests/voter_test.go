//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	voterDigest      = "e733d198be59d07ecde82e06348b87eb09e4b2e2ef3f1db7c34b48c62a301dbe"
	delegationClear  = "d17be8c9ad6dedb5b4394a8fdc00273a4deb4725415ff8ce151a12544b4a280a"
	delegationFiles  = "MIT/xgov-delegation/"
	representativeAt = "f256c92698866ce7444d17dce9ba2ad8e9e23d3f109db991e5ec46fe63581042"
	registryMockAt   = "394ca3452803ffb37f3ea5d41dd5c990867865ca286d95c54a452c1361119551"
)

const (
	voterCreate = "create()void"
	voterUpdate = "update()void"
	voterAssign = "assign_xgov(address,address)void"
	voterManage = "set_manager(address)void"
	voterChoose = "set_representative(uint64)void"
	voterWindow = "set_window(uint64)void"
	voterFollow = "vote_representative(uint64)void"
	voterDirect = "vote_direct(uint64,(uint64,uint64))void"
	voterYield  = "yield_voting_rights(address)void"
	voterAdd    = "add_votes(uint64)void"
	voterDelete = "delete()void"

	xgovVote     = "vote_proposal(uint64,address,uint64,uint64)void"
	xgovAccount  = "set_voting_account(address,address)void"
	xgovVotes    = "get_voter_box(address)(uint64,bool)"
	agentVote    = "get_vote(uint64)((uint64,uint64),bool)"
	agentPublish = "publish_vote(pay,uint64,(uint64,uint64))void"
)

func newXgov(w *world) *xgovWorld {
	x := &xgovWorld{world: w}
	w.rekeyed = map[basics.Address]int{}
	w.id = 1 // the first application created is not the tested one
	x.boss, x.xgovs = x.stand(x.addrs[xgovOwner]), x.stand(x.addrs[xgovOwner])
	x.takeOver(x.xgovs)
	x.agent, x.proposal = x.stand(x.addrs[xgovOwner]), x.stand(x.xgovs.Address())
	x.set(x.boss, "xgov_registry_app", uint64(x.xgovs))
	x.answers(x.agent, agentVote, voted(400_000, 600_000, true))
	x.answers(x.proposal, xgovVotes, ballots(10, true))
	x.answers(x.xgovs, xgovVote, nil)
	x.answers(x.xgovs, xgovAccount, nil)
	w.id = 0
	return x
}

func voted(approval, rejection uint64, valid bool) []byte {
	return slices.Concat([]byte(ok4), words(approval, rejection), flag(valid))
}

func ballots(votes uint64, exists bool) []byte {
	return slices.Concat([]byte(ok4), word(votes), flag(exists))
}

// voter stores the state of a voter that an account has created.
func (x *xgovWorld) voter(state map[string]any) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id = 0
	x.schema = basics.StateSchema{NumUint: 32, NumByteSlice: 32}
	x.install(putAll(state), 8, 3)
	x.must("setup.fund", x.pay(xgovOwner, 100_000))
}

// assigned is a voter that the registry can trigger once more.
func (x *xgovWorld) assigned() map[string]any {
	return map[string]any{
		"xgov_address": x.addrs[xgovMember][:], "manager_address": x.addrs[xgovManager][:], "registry_app": uint64(x.boss),
		"representative_app": uint64(x.agent), "window_ts": uint64(0), "votes_left": uint64(1),
	}
}

// ask names everything that a method can use and pays for its calls.
func (x *xgovWorld) ask(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.boss, x.xgovs, x.agent, x.proposal}
	a.Fee.Raw = 5000
	switch signature {
	case voterUpdate:
		a.OnCompletion = tx.UpdateApplicationOC
		a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
	case voterDelete:
		a.OnCompletion = tx.DeleteApplicationOC
	}
	return a
}

// asked has every method with good arguments. Delete is the last.
func (x *xgovWorld) asked(from int) []tx.Transaction {
	who := func(i int) []byte { return x.addrs[i][:] }
	return []tx.Transaction{
		x.ask(from, voterUpdate), x.ask(from, voterChoose, word(uint64(x.agent))), x.ask(from, voterWindow, word(0)),
		x.ask(from, voterFollow, word(uint64(x.proposal))), x.ask(from, voterDirect, word(uint64(x.proposal)), words(3, 4)),
		x.ask(from, voterYield, who(xgovStranger)), x.ask(from, voterAdd, word(1)), x.ask(from, voterManage, who(xgovManager)),
		x.ask(from, voterAssign, who(xgovMember), who(xgovManager)), x.ask(from, voterDelete),
	}
}

func (x *xgovWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *xgovWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// sent compares the arguments of the last inner call of a transaction.
func (x *xgovWorld) sent(r simulation.TxnGroupResult, at int, to basics.AppIndex, signature string, args ...[]byte) {
	x.t.Helper()
	inner := r.Txns[at].Txn.EvalDelta.InnerTxns
	if len(inner) == 0 {
		x.t.Fatal(x.arm, "no inner call")
	}
	last := inner[len(inner)-1].Txn
	want := append([][]byte{unhex(method(signature))}, args...)
	if last.ApplicationID != to || last.Fee.Raw != 0 || !slices.EqualFunc(last.ApplicationArgs, want, bytes.Equal) {
		x.t.Fatalf("%s: group %d called %d with %x, want %x", x.arm, len(x.records), last.ApplicationID, last.ApplicationArgs, want)
	}
}

// born lets the boss create a voter with the given schema and arguments. The
// programs come from the current voter.
func (x *xgovWorld) born(template basics.AppIndex, action, globalBytes, globalUints, localBytes, localUints uint64, args ...[]byte) basics.AppIndex {
	x.t.Helper()
	a := x.to(x.boss, "make", append([][]byte{word(action), word(globalBytes), word(globalUints), word(localBytes), word(localUints)}, args...)...)
	a.ForeignApps = []basics.AppIndex{template}
	// The snapshot leaves out the programs of applications that it knows.
	h, e := x.l.BlockHdr(x.l.Latest())
	check(x.t, e)
	id := basics.AppIndex(h.TxnCounter + 2)
	x.earlier = append(x.earlier, id)
	r := x.run(fmt.Sprintf("%04d.born", len(x.records)), a)
	last := &x.records[len(x.records)-1]
	if n := len(last.InnerPCs); n > 0 {
		last.InnerFailurePC = last.InnerPCs[n-1]
	}
	if r.FailureMessage != "" {
		x.earlier = x.earlier[:len(x.earlier)-1]
		return 0
	}
	if got := r.Txns[0].Txn.EvalDelta.InnerTxns[0].ApplyData.ApplicationID; got != id {
		x.t.Fatal("the new application is", got)
	}
	return id
}

// artifact assembles a program that the authors of the contracts published.
func artifact(t *testing.T, name, digest string) []byte {
	t.Helper()
	return asm(t, string(read(t, "GOAVM_ROOT", delegationFiles+name+".approval.teal", digest)))
}

func TestM1Voter(t *testing.T) {
	p := newPilotIn(t, "MIT/xgov-delegation/pilots.csv", "voter", "voter", pair{audit(t, voterDigest), audit(t, delegationClear)})
	run := func(name string, body func(x *xgovWorld)) {
		p.run(name, func(w *world) { w.inside = map[int]bool{}; body(newXgov(w)) }, calm)
	}
	p.parallel(func() {
		// A voter from its creation to its end, with the representative and
		// the stand-ins for registry and proposal of the authors.
		run("life", func(x *xgovWorld) { voterLife(t, x) })

		// Creation by an application and by an account.
		run("create", func(x *xgovWorld) {
			x.voter(x.assigned())
			template := x.id
			create := unhex(method(voterCreate))
			id := x.born(template, 0, 32, 32, 8, 8, create)
			zero := s(string(make([]byte, 32)))
			x.earlier, x.id = append(x.earlier, x.id), id
			if got := x.account(x.boss.Address()).AppParams[id].GlobalState; !maps.Equal(got, basics.TealKeyValue{"xgov_address": zero, "manager_address": zero,
				"registry_app": u(uint64(x.boss)), "representative_app": u(0), "window_ts": u(0), "votes_left": u(0)}) {
				x.t.Fatal(x.arm, got)
			}
			for i := range 4 {
				for _, d := range []uint64{math.MaxUint64, 1} {
					n := []uint64{32, 32, 8, 8}
					n[i] += d
					if d == 1 { // 64 values and 16 local ones are the limit
						n[i^1]--
					}
					x.born(template, 0, n[0], n[1], n[2], n[3], create)
					x.runAt(0, "account", x.create(n[1], n[0], n[3], n[2], method(voterCreate)))
				}
			}
			for _, action := range []uint64{0, 1, 2, 4, 5} { // the ledger refuses to clear
				x.born(template, action, 32, 32, 8, 8, create)
			}
			for _, signature := range []string{voterUpdate, voterDelete, voterAssign, "other()void"} {
				for _, action := range []uint64{0, 4, 5} {
					x.born(template, action, 32, 32, 8, 8, unhex(method(signature)))
				}
				x.runAt(0, "account", x.create(32, 32, 8, 8, method(signature)))
			}
			x.born(template, 0, 32, 32, 8, 8)
			x.born(template, 0, 32, 32, 8, 8, create, []byte("more"))
			for _, sel := range [][]byte{nil, create[:3], append(slices.Clone(create), 0)} {
				x.born(template, 0, 32, 32, 8, 8, sel)
			}
			x.runAt(0, "account", x.create(32, 32, 8, 8, method(voterCreate)))
			x.runAt(0, "account", x.create(32, 32, 8, 8, ""))
			x.bad(x.ask(xgovOwner, voterCreate))
			x.takeOver(x.boss)
			again := x.ask(xgovOwner, voterCreate)
			again.Sender = x.boss.Address()
			x.bad(again)
		})

		// Every method in every malformed form, from an account that may
		// call it.
		run("forms", func(x *xgovWorld) {
			state := x.assigned()
			state["xgov_address"], state["votes_left"] = x.addrs[xgovOwner][:], uint64(100)
			x.voter(state)
			for _, call := range x.asked(xgovOwner) {
				x.tries(x.create(32, 32, 8, 8, ""), call)
				if x.account(x.addrs[xgovOwner]).AppParams[x.id].ApprovalProgram == nil {
					x.voter(state)
				}
			}
		})

		// Every method from everybody, also if one account has two roles.
		run("roles", func(x *xgovWorld) {
			who := func(i int) []byte { return x.addrs[i][:] }
			for _, roles := range [][2][]byte{{who(xgovMember), who(xgovManager)}, {who(xgovManager), who(xgovManager)}, {make([]byte, 32), make([]byte, 32)}, {who(xgovOwner), who(xgovStranger)}} {
				for from := range xgovStranger + 1 {
					state := x.assigned()
					state["xgov_address"], state["manager_address"] = roles[0], roles[1]
					x.voter(state)
					for _, call := range x.asked(from) {
						x.step(call)
					}
				}
			}
		})

		// Each stored value absent. The program itself always writes all.
		run("absent", func(x *xgovWorld) {
			for _, k := range slices.Sorted(maps.Keys(x.assigned())) {
				state := x.assigned()
				delete(state, k)
				for _, from := range []int{xgovOwner, xgovMember, xgovManager} {
					x.voter(state)
					for _, call := range x.asked(from) {
						x.step(call)
					}
				}
			}
		})

		// The time from which the registry can trigger a vote.
		run("window", func(x *xgovWorld) {
			exact := false
			for _, seconds := range []uint64{0, 1, 100, math.MaxUint64} {
				state := x.assigned()
				state["window_ts"], state["votes_left"] = seconds, uint64(100)
				x.voter(state)
				for late := range uint64(5) {
					before := x.now()
					x.set(x.proposal, "voting_duration", seconds%1000)
					opens := 2*x.now() - before + late - 2 // a group takes the same time each
					x.set(x.proposal, "vote_opening_timestamp", opens)
					now := x.now()
					exact = exact || now == opens && seconds == 100
					if passed := x.step(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal)))); seconds <= 100 && passed != (seconds == 0 || now > opens) {
						x.t.Fatal(x.arm, "at", now, "for", opens, "passed:", passed)
					}
				}
				for _, values := range [][2]any{{nil, nil}, {nil, uint64(200)}, {uint64(200), nil}, {uint64(math.MaxUint64), uint64(0)}, {uint64(math.MaxUint64), uint64(1)}, {[]byte("x"), uint64(1)}, {uint64(1), []byte("x")}} {
					x.set(x.proposal, "vote_opening_timestamp", values[0])
					x.set(x.proposal, "voting_duration", values[1])
					x.step(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal))))
				}
			}
			if !exact {
				x.t.Fatal(x.arm, "no call at the limit itself")
			}
		})

		// Answers of the representative and of the proposal.
		run("answers", func(x *xgovWorld) {
			state := x.assigned()
			state["votes_left"] = uint64(1000)
			x.voter(state)
			follow := func() simulation.TxnGroupResult {
				return x.run(fmt.Sprintf("%04d", len(x.records)), x.ask(xgovOwner, voterFollow, word(uint64(x.proposal))))
			}
			for _, each := range []struct {
				id        basics.AppIndex
				signature string
				good      []byte
			}{{x.agent, agentVote, voted(400_000, 600_000, true)}, {x.proposal, xgovVotes, ballots(10, true)}} {
				size := len(each.good)
				for _, n := range []int{0, 1, 3, 4, 5, size - 1, size + 1, size + 8} {
					x.answers(each.id, each.signature, append(slices.Clone(each.good), make([]byte, 8)...)[:n])
					follow()
				}
				for _, change := range []struct {
					at int
					to byte
				}{{0, 0}, {3, 0}, {size - 1, 0}, {size - 1, 0x7f}, {size - 1, 0xff}} {
					answer := slices.Clone(each.good)
					answer[change.at] = change.to
					x.answers(each.id, each.signature, answer)
					follow()
				}
				x.set(each.id, string(unhex(method(each.signature))), nil) // it fails
				follow()
				x.answers(each.id, each.signature, each.good)
				follow()
			}
			x.set(x.xgovs, string(unhex(method(xgovVote))), nil)
			follow()
			x.answers(x.xgovs, xgovVote, []byte("anything"))
			follow()
			// Shares are cut down to whole votes, and the products can be too
			// large.
			const most = math.MaxUint64
			for _, n := range [][3]uint64{{10, 400_000, 600_000}, {1, 999_999, 1}, {3, 333_333, 666_667}, {3, 333_334, 1_000_000}, {0, 5, 5}, {7, 0, 0}, {5, 2_000_000, 0},
				{most / 1_000_000, 1_000_000, 0}, {most/1_000_000 + 1, 1_000_000, 0}, {most/1_000_000 + 1, 0, 1_000_000}, {most, 1, 1}, {most, 1, 2}, {most, 2, 1}, {1, most, most}, {2, most, 0}} {
				x.answers(x.agent, agentVote, voted(n[1], n[2], true))
				x.answers(x.proposal, xgovVotes, ballots(n[0], true))
				r := follow()
				if n[0] > 0 && (n[1] > most/n[0] || n[2] > most/n[0]) {
					if r.FailureMessage == "" {
						x.t.Fatal(x.arm, "no overflow", n)
					}
					continue
				}
				x.sent(r, 0, x.xgovs, xgovVote, word(uint64(x.proposal)), x.addrs[xgovMember][:], word(n[0]*n[1]/1_000_000), word(n[0]*n[2]/1_000_000))
			}
		})

		// Other applications in every place, and a registry that names no
		// other or something else.
		run("others", func(x *xgovWorld) {
			other := x.stand(x.addrs[xgovStranger+1])
			x.answers(other, agentVote, voted(1, 1, true))
			x.answers(other, xgovVotes, ballots(1, true))
			calls := func(id uint64, more ...basics.AppIndex) {
				for _, call := range []tx.Transaction{x.ask(xgovMember, voterChoose, word(id)), x.ask(xgovMember, voterDirect, word(id), words(1, 2)), x.ask(xgovOwner, voterFollow, word(id)), x.ask(xgovMember, voterYield, x.addrs[xgovManager][:])} {
					for _, listed := range []bool{true, false} {
						if listed {
							call.ForeignApps = slices.Concat(call.ForeignApps, []basics.AppIndex{other}, more)
						} else {
							call.ForeignApps = call.ForeignApps[:4]
						}
						x.step(call)
					}
				}
			}
			for _, id := range []uint64{0, 1, uint64(other), uint64(x.agent), uint64(x.xgovs), 1 << 40, math.MaxUint64} {
				state := x.assigned()
				state["votes_left"], state["representative_app"] = uint64(100), id
				x.voter(state)
				x.step(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal))))
				if id != 0 {
					call := x.ask(xgovOwner, voterFollow, word(uint64(x.proposal)))
					call.ForeignApps = append(call.ForeignApps, basics.AppIndex(id))
					if x.step(call) != (id == uint64(other) || id == uint64(x.agent)) {
						x.t.Fatal(x.arm, "representative", id)
					}
				}
				calls(id, basics.AppIndex(id))
				state = x.assigned()
				state["votes_left"], state["registry_app"] = uint64(100), id
				x.voter(state)
				calls(uint64(x.proposal), basics.AppIndex(id))
			}
			state := x.assigned()
			state["votes_left"] = uint64(100)
			x.voter(state)
			calls(uint64(x.id))
			for _, value := range []any{nil, uint64(0), uint64(1), uint64(other), uint64(x.proposal), uint64(1 << 40), []byte{}, word(uint64(x.xgovs))} {
				x.set(x.boss, "xgov_registry_app", value)
				calls(uint64(x.proposal), 1<<40)
			}
		})

		// A call without each application, and with every fee that is short.
		run("references", func(x *xgovWorld) {
			state := x.assigned()
			state["xgov_address"], state["votes_left"] = x.addrs[xgovOwner][:], uint64(100)
			x.voter(state)
			for _, call := range x.asked(xgovOwner) {
				for fee := uint64(1000); fee <= 4000; fee += 500 {
					call.Fee.Raw = fee
					if x.step(call) && call.OnCompletion == tx.DeleteApplicationOC {
						x.voter(state)
						call = x.ask(xgovOwner, voterDelete)
						break
					}
				}
				lacks := func(apps []basics.AppIndex, before ...tx.Transaction) {
					less := call
					less.ApplicationID, less.ForeignApps = x.id, apps
					x.step(append(before, less)...)
					if x.account(x.addrs[xgovOwner]).AppParams[x.id].ApprovalProgram == nil {
						x.voter(state) // the call has deleted it
					}
				}
				for i := range call.ForeignApps {
					less := slices.Delete(slices.Clone(call.ForeignApps), i, i+1)
					lacks(less)
					elsewhere := x.pay(xgovStranger, 0)
					elsewhere.Receiver = x.addrs[xgovStranger]
					lacks(less, elsewhere)
				}
				lacks(nil)
			}
			state["votes_left"] = uint64(math.MaxUint64 - 1)
			x.voter(state)
			for _, n := range []uint64{0, 2, 1, 1, 0} {
				x.step(x.ask(xgovOwner, voterAdd, word(n)))
			}
		})

		// A voter whose creator is the xGov Registry accepts the proposal 0,
		// which stands for the voter itself.
		run("self", func(x *xgovWorld) {
			x.voter(x.assigned())
			x.boss = x.stand(x.addrs[xgovOwner])
			x.xgovs = x.boss
			x.set(x.xgovs, "xgov_registry_app", uint64(x.xgovs))
			x.answers(x.xgovs, xgovVote, nil)
			x.earlier, x.id = append(x.earlier, x.id), x.born(x.id, 0, 32, 32, 8, 8, unhex(method(voterCreate)))
			x.takeOver(x.boss)
			x.proposal = x.stand(x.boss.Address())
			x.answers(x.proposal, xgovVotes, ballots(10, true))
			byBoss := func(a tx.Transaction) tx.Transaction { a.Sender = x.boss.Address(); return a }
			x.good(byBoss(x.ask(xgovOwner, voterAssign, x.addrs[xgovMember][:], x.addrs[xgovManager][:])))
			x.good(byBoss(x.ask(xgovOwner, voterAdd, word(10))))
			x.agent = x.stand(x.boss.Address())
			x.answers(x.agent, agentVote, voted(1, 1, true))
			x.good(x.ask(xgovMember, voterChoose, word(uint64(x.agent))))
			x.good(x.ask(xgovMember, voterDirect, word(0), words(1, 2)))
			x.bad(byBoss(x.ask(xgovOwner, voterFollow, word(0))))
			x.good(byBoss(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal)))))
		})

		// The end pays what is left. An asset or a box keeps it from closing.
		run("delete", func(x *xgovWorld) {
			for _, more := range []uint64{0, 1, 5_000_000} {
				x.voter(x.assigned())
				if more > 0 {
					x.must("setup.more", x.pay(xgovStranger, more))
				}
				had := x.account(x.addrs[xgovOwner]).MicroAlgos.Raw
				x.good(x.ask(xgovOwner, voterDelete))
				if got := x.account(x.addrs[xgovOwner]).MicroAlgos.Raw; got != had-5000+100_000+more {
					x.t.Fatal(x.arm, "paid", got-had)
				}
			}
		})

		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x *xgovWorld) { voterRandom(x, seed) })
		}
	})
	p.done()
}

// voterLife uses the published programs around the voter.
func voterLife(t *testing.T, x *xgovWorld) {
	who := func(i int) []byte { return x.addrs[i][:] }
	deploy := func(program []byte) basics.AppIndex {
		a := x.app(xgovOwner, "")
		a.ApplicationID, a.ExtraProgramPages = 0, 1
		a.ApprovalProgram, a.ClearStateProgram = program, teal(x.t, 10, "int 1")
		id := x.must("setup.deploy", a).Txns[0].Txn.ApplyData.ApplicationID
		pay := x.pay(xgovOwner, 5_000_000)
		pay.Receiver = id.Address()
		x.must("setup.fund", pay)
		x.addrs = append(x.addrs, id.Address())
		return id
	}
	x.voter(x.assigned())
	template := x.id
	x.xgovs = deploy(artifact(t, "XgovRegistryMock", registryMockAt))
	x.set(x.boss, "xgov_registry_app", uint64(x.xgovs))
	made := x.to(x.xgovs, "")
	made.ApplicationArgs = [][]byte{unhex(method("create_proposal()uint64"))}
	x.proposal = x.must("setup.proposal", made).Txns[0].Txn.EvalDelta.InnerTxns[0].ApplyData.ApplicationID
	x.addrs = append(x.addrs, x.proposal.Address())

	// The boss creates the representative and the voter.
	sources := deploy(teal(x.t, 10, "int 1"))
	swap := x.to(sources, "")
	swap.OnCompletion = tx.UpdateApplicationOC
	swap.ApprovalProgram, swap.ClearStateProgram = artifact(t, "Representative", representativeAt), audit(t, delegationClear)
	x.must("setup.agent", swap)
	birth := x.to(x.boss, "make", word(0), word(32), word(32), word(9), word(7), unhex(method("create(address)void")), who(xgovAgent))
	birth.ForeignApps = []basics.AppIndex{sources}
	x.agent = x.must("setup.agent", birth).Txns[0].Txn.EvalDelta.InnerTxns[0].ApplyData.ApplicationID
	x.addrs = append(x.addrs, x.agent.Address())
	x.earlier, x.id = append(x.earlier, x.id), x.born(template, 0, 32, 32, 8, 8, unhex(method(voterCreate)))
	x.must("setup.fund", x.pay(xgovOwner, 100_000))
	x.addrs = append(x.addrs, x.id.Address())

	x.takeOver(x.boss)
	mbr := uint64(2500 + 400*(2+8+16))
	fund := x.pay(xgovAgent, 100_000)
	fund.Receiver = x.agent.Address()
	x.must("setup.fund", fund)
	publish := func() {
		pay := x.pay(xgovAgent, mbr)
		pay.Receiver = x.agent.Address()
		a := x.to(x.agent, "")
		a.Sender = x.addrs[xgovAgent]
		a.ApplicationArgs = [][]byte{unhex(method(agentPublish)), word(uint64(x.proposal)), words(250_000, 750_000)}
		a.ForeignApps, a.Boxes = []basics.AppIndex{x.boss, x.xgovs, x.proposal}, []tx.BoxRef{{Name: append([]byte("pv"), word(uint64(x.proposal))...)}}
		x.must("setup.publish", pay, a)
	}
	propose := func(signature string, args ...[]byte) {
		a := x.to(x.proposal, "")
		a.ApplicationArgs = append([][]byte{unhex(method(signature))}, args...)
		a.Boxes = []tx.BoxRef{{Name: append([]byte("V"), who(xgovMember)...)}}
		x.must("setup.proposal", a)
	}
	fund = x.pay(xgovOwner, 100_000)
	fund.Receiver = x.proposal.Address()
	x.must("setup.fund", fund)
	byBoss := func(a tx.Transaction) tx.Transaction { a.Sender = x.boss.Address(); return a }
	boxes := []tx.BoxRef{{Index: 3, Name: append([]byte("pv"), word(uint64(x.proposal))...)}, {Index: 4, Name: append([]byte("V"), who(xgovMember)...)}}
	follow := func() tx.Transaction {
		a := byBoss(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal))))
		a.Boxes, a.Fee.Raw = boxes, 6000
		return a
	}

	x.bad(x.ask(xgovMember, voterChoose, word(uint64(x.agent)))) // not assigned yet
	x.bad(x.ask(xgovOwner, voterAssign, who(xgovMember), who(xgovManager)))
	x.good(byBoss(x.ask(xgovOwner, voterAssign, who(xgovMember), who(xgovMember))))
	x.bad(x.ask(xgovManager, voterManage, who(xgovManager)))
	x.good(x.ask(xgovMember, voterManage, who(xgovManager)))
	x.good(x.ask(xgovManager, voterChoose, word(uint64(x.agent))))
	x.bad(x.ask(xgovMember, voterChoose, word(uint64(x.proposal)))) // the registry did not create it
	x.good(x.ask(xgovMember, voterWindow, word(1000)))
	x.bad(follow()) // no votes
	x.good(byBoss(x.ask(xgovOwner, voterAdd, word(2))))
	x.bad(follow()) // the proposal has not opened
	propose("set_vote_open_ts(uint64)void", word(x.now()))
	propose("set_voting_duration(uint64)void", word(5000))
	x.bad(follow()) // too soon
	propose("set_voting_duration(uint64)void", word(1000))
	x.bad(follow()) // the representative has no vote
	publish()
	x.bad(follow()) // the xGov has none either
	propose("set_voter_box(address,uint64)void", who(xgovMember), word(10))
	r := x.good(follow())
	x.sent(r, 0, x.xgovs, xgovVote, word(uint64(x.proposal)), who(xgovMember), word(2), word(7))
	pause := x.to(x.agent, "")
	pause.Sender, pause.ApplicationArgs = x.addrs[xgovAgent], [][]byte{unhex(method("pause()void"))}
	x.must("setup.pause", pause)
	x.bad(follow())
	r = x.good(x.ask(xgovManager, voterDirect, word(uint64(x.proposal)), words(9, 1)))
	x.sent(r, 0, x.xgovs, xgovVote, word(uint64(x.proposal)), who(xgovMember), word(9), word(1))
	x.bad(x.ask(xgovStranger, voterDirect, word(uint64(x.proposal)), words(9, 1)))
	x.bad(x.ask(xgovManager, voterDirect, word(uint64(x.agent)), words(9, 1)))

	// The registry keeps the account that votes for the xGov in a box.
	box, at := append([]byte("x"), who(xgovMember)...), x.id.Address()
	enter := x.to(x.xgovs, "")
	enter.ApplicationArgs = [][]byte{unhex(method("set_xgov_box(address,(address,uint64,uint64,uint64))void")), who(xgovMember), slices.Concat(at[:], words(0, 0, 0))}
	enter.Boxes = []tx.BoxRef{{Name: box}}
	x.others = append(x.others, appBox{x.xgovs, string(box)})
	x.must("setup.member", enter)
	yield := x.ask(xgovManager, voterYield, who(xgovStranger))
	yield.Boxes = []tx.BoxRef{{Index: 2, Name: box}}
	x.good(yield)
	if got := x.boxOf(x.xgovs, string(box)); !bytes.HasPrefix(got, who(xgovStranger)) {
		x.t.Fatalf("%s: %x votes", x.arm, got)
	}
	x.bad(x.ask(xgovMember, voterUpdate))
	x.good(byBoss(x.ask(xgovOwner, voterUpdate)))
	x.bad(x.ask(xgovMember, voterDelete))
	had := x.account(x.boss.Address()).MicroAlgos.Raw
	x.good(byBoss(x.ask(xgovOwner, voterDelete)))
	if got := x.account(x.boss.Address()).MicroAlgos.Raw; got != had+100_000-5000 {
		x.t.Fatal(x.arm, "paid", got-had)
	}
}

// voterRandom makes calls that are mostly good.
func voterRandom(x *xgovWorld, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 105))
	pick := func(n ...uint64) uint64 { return n[rng.IntN(len(n))] }
	state := x.assigned()
	state["votes_left"] = pick(1, 5)
	x.voter(state)
	for range 60 {
		from := rng.IntN(xgovStranger + 1)
		who := x.addrs[rng.IntN(xgovStranger+1)]
		switch rng.IntN(12) {
		case 0:
			x.step(x.ask(from, voterAssign, who[:], x.addrs[rng.IntN(xgovStranger+1)][:]))
		case 1:
			x.step(x.ask(from, voterManage, who[:]))
		case 2:
			x.step(x.ask(from, voterChoose, word(pick(uint64(x.agent), uint64(x.agent), uint64(x.proposal), 0))))
		case 3:
			x.step(x.ask(from, voterWindow, word(pick(0, 10, 100, 1000))))
		case 4:
			x.step(x.ask(xgovOwner, voterAdd, word(pick(1, 2, 3))))
		case 5:
			x.set(x.proposal, "vote_opening_timestamp", x.now()-pick(0, 50, 100))
			x.set(x.proposal, "voting_duration", pick(50, 100, 500))
		case 6:
			x.answers(x.agent, agentVote, voted(pick(0, 500_000, 1_000_000), pick(0, 1, 500_000), rng.IntN(4) > 0))
			x.answers(x.proposal, xgovVotes, ballots(rng.Uint64N(1000), rng.IntN(4) > 0))
		case 7:
			x.step(x.ask(from, voterYield, who[:]))
		case 8, 9:
			x.step(x.ask(from, voterDirect, word(pick(uint64(x.proposal), uint64(x.agent))), words(rng.Uint64(), rng.Uint64())))
		default:
			x.step(x.ask(xgovOwner, voterFollow, word(uint64(x.proposal))))
		}
	}
}
