//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const (
	nttTokenDigest = "4aed24ec4175d5eda40f5b9a8dbed0f44cb5ef9b64d7dd6ff14e61ea5839dbec"
	nttClearDigest = "2566eb3bc3a24e42eb9d295f4f8c7b01d14958b5103a395de8794dcad15ea282"

	tokenCreate = "create(uint64)void"
	tokenBegin  = "initialise(address,uint64)void"
	tokenAsset  = "get_asset_id()uint64"
	tokenMint   = "mint(address,uint64)void"
	tokenMinter = "set_minter(address)void"
	tokenRole   = "minter_role()byte[16]"
)

var tokenMinterRole = unhex("f0887ba65ee2024ea881d91b74c2450e")

// tokens is the NTT token with an asset that already exists.
type tokens struct {
	*folks
	asset basics.AssetIndex
}

func newTokens(w *world) *tokens {
	x := &tokens{folks: &folks{world: w, roles: [][]byte{folksZeros, folksUpgrade, tokenMinterRole}}}
	x.first = func(delay uint64) tx.Transaction {
		a := w.create(3, 2, 0, 0, method(tokenCreate), word(delay))
		a.ExtraProgramPages = 3
		return a
	}
	x.call = func(from int, signature string, args ...[]byte) tx.Transaction {
		a := w.app(from, method(signature), args...)
		a.Boxes = x.folksRefs(from, args...)
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(folksHolder(tokenMinterRole, x.addrs[from]))})
		if len(args) > 0 && len(args[0]) == 32 {
			who := basics.Address(args[0])
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(folksHolder(tokenMinterRole, who))}, tx.BoxRef{Name: append([]byte("role_"), tokenMinterRole...)})
			if signature == tokenBegin {
				a.Boxes = []tx.BoxRef{{Name: []byte(folksHolder(folksZeros, who))}, {Name: []byte(folksHolder(folksUpgrade, who))}}
			}
			a.Accounts = []basics.Address{who}
		}
		if x.asset != 0 {
			a.ForeignAssets = []basics.AssetIndex{x.asset}
		}
		return a
	}
	x.begin = func(from, admin int) tx.Transaction {
		a := x.call(from, tokenBegin, x.addrs[admin][:], word(uint64(x.asset)))
		a.Fee.Raw = 2000
		return a
	}
	x.issues()
	return x
}

// issues makes an asset that its issuer can freeze and take back.
func (x *tokens) issues() {
	id := x.id
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = x.addrs[folksStranger], 1000
	who := x.addrs[folksStranger]
	a.AssetParams = basics.AssetParams{Total: math.MaxUint64, Decimals: 6, Manager: who, Freeze: who, Clawback: who}
	x.asset = x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
	x.id = id
}

// supplied is ready, with a minter and a supply. Two accounts have joined.
func (x *tokens) supplied(amount uint64) {
	x.t.Helper()
	x.ready(0)
	for _, i := range []int{folksHelper, folksBoss} {
		x.must("setup.join", x.transfer(i, x.addrs[i], x.asset, 0))
	}
	x.good(x.call(folksBoss, tokenMinter, x.addrs[folksHelper][:]))
	x.good(x.transfer(folksStranger, x.id.Address(), x.asset, amount))
}

func (x *tokens) mints(from, to int, amount uint64) tx.Transaction {
	a := x.call(from, tokenMint, x.addrs[to][:], word(amount))
	a.Fee.Raw = 2000
	return a
}

func (x *tokens) has(who basics.Address) uint64 { return x.account(who).Assets[x.asset].Amount }

func TestM1NttToken(t *testing.T) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/token.csv", "ntttoken", "ntttoken", pair{audit(t, nttTokenDigest), audit(t, nttClearDigest)})
	run := func(name string, body func(x *tokens)) {
		p.run(name, func(w *world) { body(newTokens(w)) }, calm)
	}
	p.parallel(func() {
		folksScenarios(func(name string, body func(x *folks)) { run(name, func(x *tokens) { body(x.folks) }) })

		run("life", func(x *tokens) {
			minter, boss := x.addrs[folksHelper][:], x.addrs[folksBoss][:]
			x.runAt(0, "create", x.first(7))
			state := map[string]basics.TealValue{"is_initialised": u(0), "version": u(1), "min_upgrade_delay": s(string(words(0, 7, 0)))}
			x.holds(state)
			x.bad(x.call(folksCreator, tokenAsset)) // nothing there yet
			x.bad(x.mints(folksHelper, folksBoss, 1))
			x.bad(x.call(folksBoss, tokenMinter, minter))
			x.bad(x.begin(folksCreator, folksBoss)) // no algo
			x.good(x.pay(0, 20_000_000))
			x.bad(x.begin(folksBoss, folksBoss))
			x.watchRoles()
			x.says(x.good(x.begin(folksCreator, folksBoss)),
				folksEvent("RoleGranted(byte[16],address,address)", folksZeros, boss, x.addrs[folksCreator][:]),
				folksEvent("RoleGranted(byte[16],address,address)", folksUpgrade, boss, x.addrs[folksCreator][:]))
			state["is_initialised"], state["asset_id"] = u(1), u(uint64(x.asset))
			x.holds(state)
			x.bad(x.begin(folksCreator, folksBoss))
			x.says(x.good(x.call(folksStranger, tokenAsset)), slices.Concat([]byte(ok4), word(uint64(x.asset))))
			x.says(x.good(x.call(folksStranger, tokenRole)), slices.Concat([]byte(ok4), tokenMinterRole))
			x.must("setup.join", x.transfer(folksBoss, x.addrs[folksBoss], x.asset, 0))
			x.bad(x.call(folksHelper, tokenMinter, minter))
			x.good(x.call(folksBoss, tokenMinter, minter))
			x.bad(x.mints(folksHelper, folksBoss, 1)) // no supply
			x.good(x.transfer(folksStranger, x.id.Address(), x.asset, 1000))
			x.bad(x.mints(folksBoss, folksBoss, 10))
			x.says(x.good(x.mints(folksHelper, folksBoss, 10)), folksEvent("Minted(address,uint64)", boss, word(10)))
			if x.has(x.addrs[folksBoss]) != 10 || x.has(x.id.Address()) != 990 {
				x.t.Fatal(x.arm, "balances")
			}
			x.good(x.mints(folksHelper, folksBoss, 990))
			x.bad(x.mints(folksHelper, folksBoss, 1))
			x.good(x.mints(folksHelper, folksBoss, 0))
			x.good(x.call(folksBoss, folksRevoke, tokenMinterRole, minter))
			x.good(x.transfer(folksStranger, x.id.Address(), x.asset, 1000))
			x.bad(x.mints(folksHelper, folksBoss, 10))
			x.holds(state)
		})

		run("mint", func(x *tokens) {
			x.supplied(10_000)
			for _, amount := range []uint64{0, 1, 9_999, 10_000, 10_001, 1 << 32, math.MaxUint64} {
				x.step(x.mints(folksHelper, folksBoss, amount))
			}
			x.good(x.transfer(folksStranger, x.id.Address(), x.asset, 10_000))
			for _, to := range []int{folksCreator, folksBoss, folksHelper, folksStranger} { // the first has not joined
				x.step(x.mints(folksHelper, to, 5))
			}
			short := x.mints(folksHelper, folksBoss, 5)
			short.Fee.Raw = 1999
			x.bad(short)
			for i := range 3 {
				a := x.mints(folksHelper, folksBoss, 5)
				switch i {
				case 0:
					a.ForeignAssets = nil
				case 1:
					a.Accounts = nil
				case 2:
					a.Boxes = nil
				}
				x.step(a)
			}
			for _, who := range []basics.Address{x.id.Address(), x.addrs[folksBoss]} {
				for _, on := range []bool{true, false} {
					a := tx.Transaction{Type: protocol.AssetFreezeTx}
					a.Sender, a.Fee.Raw, a.FreezeAccount, a.FreezeAsset, a.AssetFrozen = x.addrs[folksStranger], 1000, who, x.asset, on
					x.must("setup.freeze", a)
					x.step(x.mints(folksHelper, folksBoss, 5))
				}
			}
			x.good(x.mints(folksHelper, folksBoss, 5), x.mints(folksHelper, folksHelper, 6))
		})

		run("forms", func(x *tokens) {
			x.supplied(10_000)
			create := x.first(5)
			for _, a := range []tx.Transaction{
				x.mints(folksHelper, folksBoss, 5), x.call(folksBoss, tokenMinter, x.addrs[folksStranger][:]), x.call(folksBoss, tokenAsset),
				x.call(folksBoss, tokenRole), x.begin(folksCreator, folksBoss), x.first(6),
			} {
				a.ApplicationID = x.id
				if string(a.ApplicationArgs[0]) == string(unhex(method(tokenCreate))) {
					a.ApprovalProgram, a.ClearStateProgram, a.ExtraProgramPages, a.GlobalStateSchema = nil, nil, 0, basics.StateSchema{}
				}
				x.tries(create, a)
			}
			fresh := newTokensAt(x.world)
			x.runAt(0, "create", fresh.first(0))
			x.good(x.pay(0, 20_000_000))
			x.watchRoles()
			for _, change := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { a.Fee.Raw = 1000 },
				func(a *tx.Transaction) { a.ForeignAssets = nil },
				func(a *tx.Transaction) { a.Boxes = a.Boxes[:1] },
				func(a *tx.Transaction) { a.Boxes = a.Boxes[1:] },
				func(a *tx.Transaction) { a.ApplicationArgs[2] = word(7) },
				func(a *tx.Transaction) { a.ApplicationArgs[1] = a.ApplicationArgs[1][:31] },
				func(a *tx.Transaction) { a.ApplicationArgs[1] = nil },
				func(a *tx.Transaction) { a.ApplicationArgs[2] = nil },
				func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:2] },
				func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:1] },
			} {
				a := x.begin(folksCreator, folksBoss)
				a.ApplicationArgs = slices.Clone(a.ApplicationArgs)
				change(&a)
				x.bad(a)
			}
			x.good(x.begin(folksCreator, folksBoss))
		})

		run("create", func(x *tokens) {
			for _, delay := range []uint64{0, 1, folksTwoWeeks - 1, folksTwoWeeks, folksTwoWeeks + 1, math.MaxUint64} {
				if x.id != 0 {
					x.earlier, x.id = append(x.earlier, x.id), 0
				}
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), x.first(delay))
			}
			for _, lacks := range []basics.StateSchema{{}, {NumUint: 1}, {NumUint: 1, NumByteSlice: 2}, {NumUint: 2}, {NumUint: 2, NumByteSlice: 1}} {
				if x.id != 0 {
					x.earlier, x.id = append(x.earlier, x.id), 0
				}
				a := x.first(3)
				a.GlobalStateSchema = lacks
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
			}
			// Room for creation, but not for the asset or a plan.
			x.good(x.pay(0, 20_000_000))
			x.watchRoles()
			x.bad(x.begin(folksCreator, folksBoss))
			x.earlier, x.id = append(x.earlier, x.id), 0
			a := x.first(0)
			a.GlobalStateSchema.NumByteSlice = 1
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
			x.good(x.pay(0, 20_000_000))
			x.good(x.begin(folksCreator, folksBoss))
			x.bad(x.call(folksBoss, folksSchedule, make([]byte, 32), word(x.now()+9)))
		})
	})
	// Branches behind a branch or a return.
	p.done(330, 336, 342, 348, 354, 360, 366, 372, 378, 384, 390, 396, 402, 408, 414, 420, 426, 453, 470)
}

// newTokensAt goes on in the same ledger with an application of its own.
func newTokensAt(w *world) *tokens {
	w.earlier, w.id, w.boxes = append(w.earlier, w.id), 0, nil
	return newTokens(w)
}
