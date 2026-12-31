//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const (
	orangeMake   = "createQuadrant(uint64,uint64)void"
	orangeColor  = "updatePixel(byte[],uint64,uint64,uint64)void"
	orangeDigest = "282119807d3f01d54db26a2bd562eeef1d18e6665f30f77b2fc8190135caed8f"
	orangeBox    = 2_500 + 400*(2+90*90)
	orangeIssuer = 9 // of ORA, and it can freeze and take it back
	orangeAlone  = 5 // has not joined ORA
)

// The program names the asset and the bonfire of mainnet. So the asset is the
// first thing that the ledger creates, and the bonfire, whose key nobody here
// has, starts with room for it.
func orangeStart(bonfire bool) genesisChange {
	return func(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
		calm(g, b)
		b.TxnCounter = uint64(orangeORA) - 1
		if bonfire {
			a := basics.AccountData{Assets: map[basics.AssetIndex]basics.AssetHolding{orangeORA: {}}}
			a.MicroAlgos.Raw = 1_000_000
			g.Balances[orangeBonfire()] = a
		}
	}
}

// newOrange issues ORA to some accounts.
func newOrange(w *world) orangeWorld {
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issuer := w.addrs[orangeIssuer]
	issue.Sender, issue.Fee.Raw = issuer, 1000
	issue.AssetParams = basics.AssetParams{Total: math.MaxUint64, Freeze: issuer, Clawback: issuer, Manager: issuer}
	if id := w.must("setup.issue", issue).Txns[0].Txn.ApplyData.ConfigAsset; id != orangeORA {
		w.t.Fatal("ORA is asset", id)
	}
	for i := range orangeAlone {
		w.must("setup.join", w.transfer(i, w.addrs[i], orangeORA, 0), w.transfer(orangeIssuer, w.addrs[i], orangeORA, 1_000_000))
	}
	return orangeWorld{w}
}

func orangeBonfire() basics.Address {
	a, e := basics.UnmarshalChecksumAddress("BNFIREKGRXEHCFOEQLTX3PU5SUCMRKDU7WHNBGZA4SXPW42OAHZBP7BPHY")
	if e != nil {
		panic(e)
	}
	return a
}

type orangeWorld struct{ *world }

func (x orangeWorld) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignAssets = []basics.AssetIndex{orangeORA}
	a.Accounts = []basics.Address{orangeBonfire()}
	a.Boxes = []tx.BoxRef{{Name: []byte{0, 0}}, {}, {}, {}, {}}
	return a
}

func (x orangeWorld) born(args ...[]byte) tx.Transaction {
	a := x.create(1, 1, 0, 0, "", args...)
	a.GlobalStateSchema = basics.StateSchema{NumUint: 2, NumByteSlice: 1}
	a.ApplicationArgs = args
	return a
}

func (x orangeWorld) quadrant(col, row uint64) tx.Transaction {
	a := x.call(1, orangeMake, word(col), word(row))
	a.Fee.Raw = 2000
	a.Boxes[0].Name = []byte{byte(col), byte(row)}
	return a
}

// pixel is a transfer and the call that takes no fee of its own.
func (x orangeWorld) pixel(from int, name []byte, col, row, color, amount uint64) []tx.Transaction {
	paid := x.transfer(from, x.id.Address(), orangeORA, amount)
	paid.Fee.Raw = 3000
	a := x.call(from, orangeColor, append([]byte{0, byte(len(name))}, name...), word(col), word(row), word(color))
	a.Fee.Raw, a.Boxes[0].Name = 0, name[:min(len(name), 64)]
	return []tx.Transaction{paid, a}
}

func (x orangeWorld) want(pass bool, group ...tx.Transaction) {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if (r.FailureMessage == "") != pass {
		x.t.Fatalf("%s: group %d: %q", x.arm, len(x.records), r.FailureMessage)
	}
}

// ready has the quadrant 0,0 and money for more.
func (x orangeWorld) ready() {
	x.addrs = append(x.addrs, orangeBonfire())
	x.boxes = []string{"\x00\x00", "\x00\x01"}
	x.runAt(0, "create", x.born())
	x.must("setup.fund", x.pay(0, 100_000_000))
	x.want(true, x.quadrant(0, 0))
}

func (x orangeWorld) has(who basics.Address) uint64 { return x.account(who).Assets[orangeORA].Amount }

func TestM1OrangePlace(t *testing.T) {
	p := newPilotIn(t, "MIT/orangeplace/pilots.csv", "orangeplace", "orangeplace", pair{audit(t, orangeDigest), []byte{10}})
	run := func(name string, body func(x orangeWorld), start genesisChange) {
		p.run(name, func(w *world) { body(newOrange(w)) }, start)
	}
	p.parallel(func() {
		// Prices, pixels and payments worked out by hand.
		run("life", func(x orangeWorld) {
			x.addrs = append(x.addrs, orangeBonfire())
			x.runAt(0, "create", x.born())
			state := map[string]basics.TealValue{"ora": u(uint64(orangeORA)), "cost": u(1), "bonfire": s(string(bonfireBytes()))}
			x.holds(state)
			own := x.id.Address()
			x.want(false, x.quadrant(0, 0)) // no algo
			x.want(true, x.pay(0, 200_000+9*orangeBox))
			short := x.quadrant(0, 0)
			short.Fee.Raw = 1999
			x.want(false, short)
			for col := range uint64(3) {
				for row := range uint64(3) {
					x.boxes = append(x.boxes, string([]byte{byte(col), byte(row)}))
					x.want(true, x.quadrant(col, row))
					x.want(false, x.quadrant(col, row))
				}
			}
			x.want(false, x.quadrant(3, 0))
			x.want(false, x.quadrant(0, 3))
			picture := make([]byte, 90*90)
			for i, p := range []struct{ col, row, color, amount uint64 }{{0, 0, 1, 1}, {89, 0, 255, 2}, {0, 89, 7, 50}, {89, 89, 9, 4}, {89, 89, 0, 6}} {
				before, burnt := x.has(x.addrs[2]), x.has(orangeBonfire())
				x.want(true, x.pixel(2, []byte{0, 1}, p.col, p.row, p.color, p.amount)...)
				picture[p.row*90+p.col] = byte(p.color)
				price := uint64(i) + 1
				state["cost"] = u(price + 1)
				x.holds(state)
				if string(x.box("\x00\x01")) != string(picture) {
					x.t.Fatal(x.arm, "picture", i)
				}
				switch {
				case p.amount == price && (x.has(orangeBonfire()) <= burnt || x.has(own) != 0):
					x.t.Fatal(x.arm, "bonfire", i)
				case p.amount > price && before-x.has(x.addrs[2]) != price:
					x.t.Fatal(x.arm, "change", i)
				}
			}
			x.want(false, x.pixel(2, []byte{0, 1}, 0, 0, 0, 5)...)
		}, orangeStart(true))

		run("create", func(x orangeWorld) {
			sel := unhex(method(orangeCreate))
			for oc := range tx.DeleteApplicationOC + 1 {
				a := x.born()
				a.OnCompletion = oc
				if oc != tx.NoOpOC && oc != tx.ClearStateOC && oc != tx.UpdateApplicationOC {
					x.want(false, a)
				}
			}
			for _, args := range [][][]byte{{{}}, {sel[:3]}, {append(slices.Clone(sel), 0)}, {unhex(method(orangeMake)), word(0), word(0)}} {
				x.want(false, x.born(args...))
			}
			for _, lacks := range []basics.StateSchema{{NumUint: 1, NumByteSlice: 1}, {NumUint: 0, NumByteSlice: 1}, {NumUint: 2}} {
				a := x.born()
				a.GlobalStateSchema = lacks
				x.want(false, a)
			}
			x.want(true, x.born(sel, []byte("more")))
			x.want(false, x.app(0, method(orangeCreate)))
			x.earlier, x.id = []basics.AppIndex{x.id}, 0
			x.want(true, x.born())
		}, orangeStart(true))

		run("forms", func(x orangeWorld) {
			x.ready()
			x.tries(x.born(), x.quadrant(0, 1))
			x.tries(x.born(), x.call(1, "none()void"))
			x.tries(x.born(), x.pixel(1, []byte{0, 0}, 1, 1, 1, 9)[1])
			for at := range 5 {
				for _, change := range [][]byte{nil, {5}, {0, 0}, make([]byte, 7), make([]byte, 9), {9, 9, 0, 0}, {9, 9, 0, 0, 0}} {
					g := x.pixel(1, []byte{0, 0}, 1, 1, 1, 100)
					g[1].ApplicationArgs = slices.Clone(g[1].ApplicationArgs)
					g[1].ApplicationArgs[at] = change
					x.step(g...)
				}
				g := x.pixel(1, []byte{0, 0}, 1, 1, 1, 100)
				g[1].ApplicationArgs = g[1].ApplicationArgs[:at]
				x.want(false, g...)
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.DeleteApplicationOC} {
				g := x.pixel(1, []byte{0, 0}, 1, 1, 1, 100)
				g[1].OnCompletion = oc
				x.want(false, g...)
			}
		}, orangeStart(true))

		run("limits", func(x orangeWorld) {
			x.ready()
			for _, n := range []uint64{0, 1, 2, 3, 89, 90, 91, 255, 256, 257, 1 << 32, math.MaxUint64} {
				x.step(x.quadrant(n, 1))
				x.step(x.quadrant(1, n))
				for at := range 3 {
					v := [3]uint64{5, 6, 7}
					v[at] = n
					x.step(x.pixel(1, []byte{0, 0}, v[0], v[1], v[2], 100)...)
				}
			}
			for _, name := range [][]byte{nil, {0}, {2, 2}, {0, 0, 0}, make([]byte, 64), make([]byte, 65)} {
				x.want(false, x.pixel(1, name, 1, 1, 1, 100)...)
			}
		}, orangeStart(true))

		// Every payment that is not the right one.
		run("payment", func(x orangeWorld) {
			x.ready()
			pixel := func(amount uint64) []tx.Transaction { return x.pixel(1, []byte{0, 0}, 1, 1, 1, amount) }
			for range 4 {
				x.want(true, pixel(9)...)
			}
			for amount := range uint64(8) {
				x.step(pixel(amount)...)
			}
			fee := pixel(100)
			fee[1].Fee.Raw = 1000
			x.want(false, fee...)
			for _, extra := range []uint64{999, 1999, 2999} { // of 3,000 for three transactions
				g := pixel(100)
				g[0].Fee.Raw = extra
				x.want(false, g...)
			}
			alone := pixel(100)[1]
			x.want(false, alone)
			alone.Fee.Raw = 2000
			x.want(false, alone)
			x.want(false, alone, x.pay(1, 5))
			g := pixel(100)
			g[0].AssetReceiver = x.addrs[0]
			x.want(false, g...)
			rich := x.pay(1, 100)
			rich.Fee.Raw = 5000
			x.want(false, rich, pixel(100)[1])
			g = pixel(100)
			x.want(false, g[0], x.pay(1, 0), g[1]) // not directly in front
			x.want(false, g[1], g[0])
			// A transfer of nobody else pays, but one transfer can stand for one call only.
			x.want(false, append(pixel(100), pixel(100)[1])...)
			x.want(true, append(pixel(100), pixel(100)...)...)
			other := x.issue()
			x.must("setup.other", x.appOptIn(other))
			g = pixel(0) // the application need not join the other asset for that
			g[0].XferAsset = other
			x.want(false, g...)
			// The sender leaves the asset with the payment and cannot take the change.
			leaves := x.pixel(3, []byte{0, 0}, 1, 1, 1, 100)
			leaves[0].AssetCloseTo = x.addrs[0]
			x.want(false, leaves...)
			leaves[0].AssetCloseTo = x.id.Address()
			x.want(false, leaves...)
			// Somebody without ORA uses the transfer of another account.
			lent := pixel(100)
			lent[1].Sender = x.addrs[orangeAlone]
			x.want(false, lent...)
			exact := pixel(x.price())
			exact[1].Sender = x.addrs[orangeAlone]
			x.want(true, exact...)
			// More ORA than the payment lies in the application.
			x.want(true, x.transfer(2, x.id.Address(), orangeORA, 777))
			x.want(true, pixel(100)...)
			x.want(true, pixel(x.price())...)
			if x.has(x.id.Address()) != 0 {
				x.t.Fatal(x.arm, "ORA left")
			}
			for _, on := range []bool{true, false} {
				for _, who := range []basics.Address{x.id.Address(), x.addrs[1], orangeBonfire()} {
					a := tx.Transaction{Type: protocol.AssetFreezeTx}
					a.Sender, a.Fee.Raw, a.FreezeAccount, a.FreezeAsset, a.AssetFrozen = x.addrs[orangeIssuer], 1000, who, orangeORA, on
					x.must("setup.freeze", a)
					x.step(x.pixel(2, []byte{0, 0}, 1, 1, 1, 100)...)
					x.step(x.pixel(2, []byte{0, 0}, 1, 1, 1, x.price())...)
					a.AssetFrozen = false
					x.must("setup.thaw", a)
				}
			}
		}, orangeStart(true))

		run("references", func(x orangeWorld) {
			x.ready()
			for i := range 4 {
				for _, amount := range []uint64{100, 0} {
					make := x.quadrant(0, 1)
					g := x.pixel(1, []byte{0, 0}, 1, 1, 1, max(amount, x.price()))
					for _, a := range []*tx.Transaction{&make, &g[1]} {
						switch i {
						case 0:
							a.ForeignAssets = nil
						case 1:
							a.Accounts = nil
						case 2:
							a.Boxes = nil
						case 3:
							a.Boxes = a.Boxes[:3] // too few bytes may be read
						}
					}
					x.step(g...)
					x.step(make)
				}
			}
		}, orangeStart(true))

		// Without a bonfire that takes ORA only a payment above the price works.
		run("no bonfire", func(x orangeWorld) {
			x.ready()
			for range 3 {
				x.want(false, x.pixel(1, []byte{0, 0}, 1, 1, 1, x.price())...)
				x.want(true, x.pixel(1, []byte{0, 0}, 1, 1, 1, x.price()+1)...)
			}
		}, orangeStart(false))

		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x orangeWorld) {
				x.ready()
				r := rand.New(rand.NewPCG(seed, 110))
				near := func(n uint64) uint64 { return n - 1 + r.Uint64N(3) }
				for range 150 {
					if r.IntN(10) == 0 {
						x.step(x.quadrant(r.Uint64N(4), r.Uint64N(4)))
						continue
					}
					col, row, color := r.Uint64N(90), r.Uint64N(90), r.Uint64N(256)
					switch r.IntN(12) {
					case 0:
						col = near(90)
					case 1:
						row = near(90)
					case 2:
						color = near(256)
					}
					x.step(x.pixel(r.IntN(6), []byte{0, byte(r.IntN(8) / 6)}, col, row, color, near(x.price()))...)
				}
			}, orangeStart(true))
		}
	})
	p.done()
}

func bonfireBytes() []byte { a := orangeBonfire(); return a[:] }

func (x orangeWorld) price() uint64 { return x.state()["cost"].Uint }

// appOptIn gives account 1 the other asset. The application never joins it.
func (x orangeWorld) appOptIn(id basics.AssetIndex) tx.Transaction {
	return x.transfer(1, x.addrs[1], id, 0)
}
