//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	escNew      = "new(pay)uint64"
	escRegister = "register(pay,uint64)void"
	escDelete   = "delete(uint64)void"
	escCost     = "cost()uint64"
	escRegCost  = "registerCost()uint64"
	escExists   = "exists(address)bool"
	escGet      = "get(address)byte[]"
	escMust     = "mustGet(address)byte[]"
	escList     = "getList(address[])byte[][]"
	escMustList = "mustGetList(address[])byte[][]"

	escPrice = 250_000 // for an escrow, with the least balance of an account
	escEntry = 12_100  // for the box of an application
)

func halfOf(a basics.Address) string { return string(a[:16]) }

// escrows has the factory and two applications that use it.
type escrows struct {
	*akitaWorld
	first, second basics.AppIndex
}

func (x *escrows) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 10_000
	return a
}

// about is a call that looks at the boxes of these accounts.
func (x *escrows) about(signature string, arg []byte, who ...basics.Address) tx.Transaction {
	a := x.call(akitaUser, signature, arg)
	for _, w := range who {
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(halfOf(w))})
	}
	return a
}

// opens is the group with which an account gets an escrow.
func (x *escrows) opens(amount uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(akitaUser, amount), x.call(akitaUser, escNew)}
}

func (x *escrows) opensBy(agent basics.AppIndex, amount uint64) tx.Transaction {
	return x.through(agent, word(amount), x.call(akitaUser, escNew))
}

func (x *escrows) registers(agent, id basics.AppIndex, amount uint64) tx.Transaction {
	a := x.call(akitaUser, escRegister, word(uint64(id)))
	of := id
	if of == 0 {
		of = agent
	}
	if id != 0 {
		a.ForeignApps = []basics.AppIndex{id}
	}
	a.Boxes = []tx.BoxRef{{Name: []byte(halfOf(of.Address()))}}
	return x.through(agent, word(amount), a)
}

func (x *escrows) deletes(from int, id basics.AppIndex) tx.Transaction {
	a := x.call(from, escDelete, word(uint64(id)))
	a.ForeignApps = []basics.AppIndex{id}
	a.Boxes = []tx.BoxRef{{Name: []byte(halfOf(id.Address()))}}
	return a
}

// made is the escrow of the last group.
func made(r simulation.TxnGroupResult) (id basics.AppIndex) {
	var look func(ad []tx.SignedTxnWithAD)
	look = func(list []tx.SignedTxnWithAD) {
		for _, a := range list {
			if a.ApplicationID != 0 {
				id = a.ApplicationID
			}
			look(a.EvalDelta.InnerTxns)
		}
	}
	for _, a := range r.Txns {
		look([]tx.SignedTxnWithAD{a.Txn})
	}
	return id
}

func newEscrows(w *world) *escrows {
	x := &escrows{akitaWorld: newAkita(w)}
	x.first, x.second = x.agent(), x.agent()
	return x
}

func addresses(list ...basics.Address) []byte {
	b := []byte{0, byte(len(list))}
	for _, a := range list {
		b = append(b, a[:]...)
	}
	return b
}

func akitaEscrow(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-escrow-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, digest))
	run := func(name string, body func(x *escrows)) {
		p.run(name, func(w *world) { body(newEscrows(w)) }, calm)
	}
	p.parallel(func() {
		run("life", func(x *escrows) {
			born := x.create(0, 0, 0, 0, "")
			born.ApplicationArgs = nil
			x.runAt(0, "create", born)
			x.good(x.pay(akitaOwner, 100_000))
			x.says(x.good(x.call(akitaUser, escCost)), word(escPrice))
			x.says(x.good(x.call(akitaUser, escRegCost)), word(escEntry))
			// An account gets an escrow and can use its account.
			r := x.good(x.opens(escPrice)...)
			mine := made(r)
			x.says(r, word(uint64(mine)))
			user := x.addrs[akitaUser]
			if a := x.account(mine.Address()); a.AuthAddr != user || a.MicroAlgos.Raw != 100_000 {
				x.t.Fatal(x.arm, "the user has not got the account")
			}
			// An application gets one too, and notes both accounts.
			r = x.good(x.opensBy(x.first, escPrice))
			escrow := made(r)
			if x.account(escrow.Address()).AuthAddr != x.first.Address() {
				x.t.Fatal(x.arm, "the agent has not got the account")
			}
			x.good(x.registers(x.first, 0, escEntry))
			x.good(x.registers(x.first, escrow, escEntry))
			x.bad(x.registers(x.first, 0, escEntry))
			x.bad(x.registers(x.first, escrow, escEntry))
			x.bad(x.registers(x.second, escrow, escEntry))
			x.bad(x.registers(x.first, mine, escEntry)) // the user has no application
			agent, home, creator := x.first.Address(), escrow.Address(), word(uint64(x.first))
			x.says(x.good(x.about(escExists, home[:], home)), flag(true))
			x.says(x.good(x.about(escExists, user[:], user)), flag(false))
			x.says(x.good(x.about(escGet, agent[:], agent)), dynamic(creator))
			x.says(x.good(x.about(escGet, user[:], user)), dynamic(nil))
			x.says(x.good(x.about(escMust, home[:], home)), dynamic(creator))
			x.bad(x.about(escMust, user[:], user))
			x.says(x.good(x.about(escList, addresses(home, user, agent), home, user, agent)), encode(x.t, "byte[][]", []any{creator, []byte{}, creator}))
			x.says(x.good(x.about(escMustList, addresses(home, agent), home, agent)), encode(x.t, "byte[][]", []any{creator, creator}))
			x.bad(x.about(escMustList, addresses(home, user), home, user))
			x.says(x.good(x.about(escMustList, addresses())), []byte{0, 0})
			// It gives the account back and gets the deposit.
			gone := x.through(x.first, nil, x.deletes(akitaUser, escrow))
			x.bad(gone)
			back := x.call(akitaUser, "")
			back.ApplicationID, back.ApplicationArgs = x.first, [][]byte{word(0)}
			back.Accounts = []basics.Address{home, home, home}
			x.good(back)
			x.bad(x.through(x.second, nil, x.deletes(akitaUser, escrow)))
			x.bad(x.deletes(akitaUser, escrow))
			before := x.account(agent).MicroAlgos.Raw
			x.good(gone)
			if got := x.account(agent).MicroAlgos.Raw - before; got != 162_100 {
				x.t.Fatal(x.arm, "returned", got)
			}
			x.bad(gone)
			x.says(x.good(x.about(escExists, home[:], home)), flag(false))
		})

		// An application that calls for an account that it controls still gets
		// the escrow and the deposit itself.
		run("signed", func(x *escrows) {
			x.seed(basics.StateSchema{}, nil, 1_000_000, nil)
			lent := x.pay(akitaStranger, 0)
			lent.RekeyTo = x.first.Address()
			x.good(lent)
			lender := x.addrs[akitaStranger]
			as := func(a tx.Transaction) tx.Transaction {
				a.Accounts = []basics.Address{a.Accounts[0], lender, x.first.Address(), lender}
				a.Fee.Raw += 1000
				return a
			}
			id := made(x.good(as(x.opensBy(x.first, escPrice))))
			home := id.Address()
			if x.account(home).AuthAddr != x.first.Address() {
				x.t.Fatal(x.arm, "the agent has not got the account")
			}
			x.good(as(x.registers(x.first, id, escEntry)))
			back := x.call(akitaUser, "")
			back.ApplicationID, back.ApplicationArgs = x.first, [][]byte{word(0)}
			back.Accounts = []basics.Address{home, home, home}
			x.good(back)
			before := x.account(x.first.Address()).MicroAlgos.Raw
			x.good(as(x.through(x.first, nil, x.deletes(akitaUser, id))))
			if got := x.account(x.first.Address()).MicroAlgos.Raw - before; got != 162_100 {
				x.t.Fatal(x.arm, "returned", got)
			}
		})

		run("create", func(x *escrows) {
			x.id = 1
			other := x.app(4, "deadbeef")
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
				a := x.create(0, 0, 0, 0, "")
				a.ApplicationArgs, a.OnCompletion = nil, oc
				x.runAt(0, "action.create", a, other)
			}
			x.runAt(0, "method.create", x.create(0, 0, 0, 0, method(escCost)), other)
			x.id = 0
			a := x.create(0, 0, 0, 0, "")
			a.ApplicationArgs = nil
			x.runAt(0, "create", a)
			bare := x.app(akitaUser, "")
			for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.DeleteApplicationOC} {
				bare.OnCompletion = oc
				x.step(bare)
			}
			// Without any algo.
			x.step(x.opens(escPrice)...)
			x.step(x.opensBy(x.first, escPrice))
			x.step(x.registers(x.first, 0, escEntry))
		})

		run("forms", func(x *escrows) {
			user := x.addrs[akitaUser]
			x.seed(basics.StateSchema{}, nil, 1_000_000, map[string][]byte{
				halfOf(x.dao.Address()): user[:16], halfOf(user): user[:16],
			})
			for _, signature := range []string{escCost, escRegCost} {
				x.variants(x.creates(), x.call(akitaUser, signature))
			}
			for _, signature := range []string{escExists, escGet, escMust} {
				x.variants(x.creates(), x.about(signature, user[:], user))
			}
			for _, signature := range []string{escList, escMustList} {
				x.variants(x.creates(), x.about(signature, addresses(user, user), user))
				for _, count := range []int{0, 1, 3, 256, 65535} {
					list := addresses(user, user)
					list[0], list[1] = byte(count>>8), byte(count)
					x.step(x.about(signature, list, user))
				}
			}
			x.variants(x.creates(), x.opens(escPrice)...)
			register := x.call(akitaUser, escRegister, word(0))
			x.variants(x.creates(), x.pay(akitaUser, escEntry), register)
			x.variants(x.creates(), x.deletes(akitaUser, x.dao))
			x.step(x.call(akitaUser, "unknown()void"))
			// Something else stands before the call, or nothing.
			for _, call := range []tx.Transaction{x.call(akitaUser, escNew), register} {
				x.step(call)
				x.step(x.call(akitaUser, escCost), call)
				for _, amount := range []uint64{0, escPrice - 1, escPrice + 1, escEntry - 1} {
					x.step(x.pay(akitaUser, amount), call)
				}
				elsewhere := x.pay(akitaUser, escPrice)
				elsewhere.Receiver = user
				x.step(elsewhere, call)
			}
			for _, amount := range []uint64{0, escPrice - 1, escPrice + 1} {
				x.step(x.opensBy(x.first, amount))
			}
			for fee := uint64(1000); fee < 7000; fee += 1000 {
				group := x.opens(escPrice)
				group[0].Fee.Raw, group[1].Fee.Raw = 1000, fee
				x.step(group...)
				a := x.opensBy(x.second, escPrice)
				a.Fee.Raw = fee + 2000 // the agent pays for its own calls
				x.step(a)
			}
		})

		run("register", func(x *escrows) {
			x.seed(basics.StateSchema{}, nil, 1_000_000, nil)
			one, two := made(x.good(x.opensBy(x.first, escPrice))), made(x.good(x.opensBy(x.second, escPrice)))
			own := made(x.good(x.opens(escPrice)...))
			for _, id := range []basics.AppIndex{0, one, two, own, x.id, x.dao, x.first, 1 << 40} {
				for _, amount := range []uint64{0, escEntry - 1, escEntry + 1, escEntry - 3200, escEntry + 3200} {
					x.step(x.registers(x.first, id, amount))
				}
				elsewhere := x.registers(x.first, id, escEntry)
				elsewhere.Accounts[0] = x.addrs[akitaUser]
				x.step(elsewhere)
				none := x.registers(x.first, id, escEntry)
				none.ApplicationArgs[0] = nil
				x.step(none)
				for n := range 2 {
					a := x.registers(x.first, id, escEntry)
					if n == 0 {
						a.Boxes = nil
					} else {
						a.ForeignApps = a.ForeignApps[:1]
					}
					x.step(a)
				}
				for _, bad := range [][]byte{nil, word(uint64(id))[1:], append(word(uint64(id)), 0)} {
					a := x.registers(x.first, id, escEntry)
					a.ApplicationArgs[2] = bad
					x.step(a)
				}
				poor := x.registers(x.first, id, escEntry)
				poor.Fee.Raw = 3000
				x.step(poor)
				x.step(x.registers(x.first, id, escEntry))
				x.step(x.registers(x.first, id, escEntry))
			}
		})

		run("delete", func(x *escrows) {
			user := x.addrs[akitaUser]
			boxes := map[string][]byte{}
			var ids []basics.AppIndex
			x.id = 1
			for _, creator := range [][]byte{
				user[:16], x.addrs[akitaOther][:16], user[:15], user[:17], user[:], nil, word(uint64(x.first)), word(uint64(x.second)), word(0), make([]byte, 100), make([]byte, 4096), make([]byte, 4097),
			} {
				id := x.stands()
				ids = append(ids, id)
				boxes[halfOf(id.Address())] = creator
			}
			x.id = 0
			ids = append(ids, x.dao, x.first, 1<<40, 0)
			x.seed(basics.StateSchema{}, nil, 20_000_000, boxes)
			for _, id := range ids {
				for _, fee := range []uint64{1000, 2000, 3000} {
					a := x.deletes(akitaUser, id)
					a.Boxes = append(a.Boxes, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{})
					a.Fee.Raw = fee
					x.step(a)
				}
				for _, agent := range []basics.AppIndex{x.first, x.second} {
					a := x.through(agent, nil, x.deletes(akitaUser, id))
					a.Boxes = append(a.Boxes, tx.BoxRef{}, tx.BoxRef{}, tx.BoxRef{})
					for n := range 2 {
						b := a
						if n == 0 {
							b.Boxes = nil
						} else {
							b.ForeignApps = a.ForeignApps[:1]
						}
						x.step(b)
					}
					for _, fee := range []uint64{2000, 3000, 4000} {
						a.Fee.Raw = fee
						x.step(a)
					}
				}
			}
		})

		run("lists", func(x *escrows) {
			boxes := map[string][]byte{}
			var who []basics.Address
			for i, size := range []int{0, 1, 8, 16, 100, 700, 1010, 1018, 4000, 4096, 4097, 4090, 4091, 4092, 4093, 4094} {
				a := basics.Address{31: byte(i), 0: byte(i + 1)}
				who = append(who, a)
				boxes[halfOf(a)] = bytes.Repeat([]byte{byte(i)}, size)
			}
			absent := basics.Address{5: 1}
			x.seed(basics.StateSchema{}, nil, 20_000_000, boxes)
			noop := x.call(akitaUser, escCost)
			for _, a := range append(slices.Clone(who), absent) {
				for _, signature := range []string{escExists, escGet, escMust} {
					call := x.about(signature, a[:], a)
					call.Boxes = append(call.Boxes, tx.BoxRef{}, tx.BoxRef{})
					x.step(call)
					call.Boxes = nil
					x.step(call)
				}
			}
			for _, signature := range []string{escList, escMustList} {
				for _, list := range [][]basics.Address{
					{}, {who[0]}, {who[5]}, {who[7]}, {who[8]}, {who[10]}, {absent}, {absent, absent}, {who[0], absent}, {absent, who[3], absent, who[2]},
					{who[2], who[2], who[2], who[2], who[2], who[2], who[2], who[2]}, {who[0], who[1], who[2], who[3], who[4]}, {who[5], who[4]}, {who[5], who[5]}, {who[6], who[2]},
					{who[9]}, {who[11]}, {who[12]}, {who[13]}, {who[14]}, {who[15]}, {who[11], who[0]}, {who[0], who[11]}, {who[0], who[12]}, {who[0], who[13]}, {who[8], who[4]}, {who[5], who[5], who[5], who[5], who[5], who[5]},
				} {
					call := x.about(signature, addresses(list...), list...)
					call.Boxes = append(call.Boxes, make([]tx.BoxRef, 8-len(call.Boxes))...)
					x.step(noop, noop, noop, noop, call)
					if len(list) > 0 {
						call.Boxes = call.Boxes[1:len(list)]
						x.step(noop, noop, noop, noop, call)
					}
				}
				many := make([]basics.Address, 60)
				for i := range many {
					many[i] = []basics.Address{who[1], who[2], absent}[i%3]
				}
				group := []tx.Transaction{}
				for i := range 15 {
					a := x.call(akitaUser, escCost)
					a.Note = []byte{byte(i)}
					group = append(group, a)
				}
				call := x.about(signature, addresses(many[:12]...), who[1], who[2], absent)
				x.step(append(group, call)...)
			}
		})

		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *escrows) {
				rng := rand.New(rand.NewPCG(seed, uint64(revision)))
				user := x.addrs[akitaUser]
				x.seed(basics.StateSchema{}, nil, 1_000_000, map[string][]byte{halfOf(x.wallet.Address()): user[:16]})
				ids := []basics.AppIndex{0, x.wallet, x.dao, x.first, x.second}
				for range 50 {
					agent := []basics.AppIndex{x.first, x.second}[rng.IntN(2)]
					id := ids[rng.IntN(len(ids))]
					home := id.Address()
					switch rng.IntN(8) {
					case 0:
						if r := x.run(fmt.Sprintf("%04d", len(x.records)), x.opensBy(agent, escPrice)); r.FailureMessage == "" {
							ids = append(ids, made(r))
						}
					case 1:
						if r := x.run(fmt.Sprintf("%04d", len(x.records)), x.opens(escPrice-uint64(rng.IntN(5)/4))...); r.FailureMessage == "" {
							ids = append(ids, made(r))
						}
					case 2, 3:
						x.step(x.registers(agent, id, escEntry))
					case 4: // the account goes back to the escrow
						if x.account(home).AuthAddr != agent.Address() {
							continue
						}
						back := x.call(akitaUser, "")
						back.ApplicationID, back.ApplicationArgs = agent, [][]byte{word(0)}
						back.Accounts = []basics.Address{home, home, home}
						x.good(back)
					case 5:
						x.step(x.through(agent, nil, x.deletes(akitaUser, id)))
					case 6:
						x.step(x.deletes(akitaUser, id))
					default:
						signature := []string{escExists, escGet, escMust}[rng.IntN(3)]
						x.step(x.about(signature, home[:], home))
						x.step(x.about([]string{escList, escMustList}[rng.IntN(2)], addresses(home, x.first.Address()), home, x.first.Address()))
					}
				}
			})
		}
	})
	p.done()
}

func (x *escrows) creates() tx.Transaction { return x.create(0, 0, 0, 0, "") }

func TestM1AkitaEscrow1(t *testing.T) {
	akitaEscrow(t, 1, "64fe677cc01c11e981f1ae017d4145e8ed3a553eabe4394dd8f5c61fc188b24a")
}

func TestM1AkitaEscrow2(t *testing.T) {
	akitaEscrow(t, 2, "17e08cb99341b19ce37a1c6422521bbf0c5c5db9c1609011bc5cdbb08feb0554")
}
