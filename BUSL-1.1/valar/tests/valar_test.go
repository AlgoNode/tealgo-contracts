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
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	valarTable     = "BUSL-1.1/valar/pilots.csv"
	valarClear     = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7"
	valarBoard     = "c988e099df715e619caa6c33ca7df9d3d5aeeca3f767b6d4aa49b28a863a5dc4"
	valarAd        = "1b300b78cdfd4b8679c33adf8496d6862f0371e12c10c569065ca8b6401fd2ad"
	valarDelegator = "31d70d459c2d43f967b2b3f7da5807cdbb49bab0bdbf4164fd7cbf226897ea9c"
)

const (
	valarOwner = iota // creates everything, so it can call the tested program
	valarManager
	valarStaker // the beneficiary, registered for incentives
	valarPartner
	valarStranger
	valarIdle // never registered
	valarPoor // has none of the assets
)

// valarWorld has three assets and two applications that stand for the ad and
// the noticeboard. All of them accept the asset for the fees.
type valarWorld struct {
	*world
	fees, gate, gold basics.AssetIndex
	board, ad        basics.AppIndex
	round            uint64            // of the next call after a seed
	fund, held       uint64            // algo and asset of a seeded application
	stored           map[string][]byte // boxes of a seeded application
	children         map[string]basics.AppIndex
	most             int            // placed applications in one ledger
	costs            map[string]int // if set, the most that good calls of each method cost
}

func newValar(w *world) *valarWorld {
	w.t.Helper()
	x := &valarWorld{world: w, fund: 50_000_000, held: 50_000_000, most: 40}
	w.light = true
	x.furnish()
	return x
}

// renew opens a new ledger after many placed applications, since each of them
// makes a snapshot slower. The names of everything stay the same.
func (x *valarWorld) renew() {
	x.t.Helper()
	if len(x.earlier) < x.most {
		return
	}
	w := openFrom(x.t, x.arm, x.code)
	x.l.Close()
	x.l, x.sim, x.addrs, x.keys, x.earlier, x.children = w.l, w.sim, w.addrs, w.keys, nil, nil
	x.furnish()
}

// furnish makes the assets, the companions and the holdings.
func (x *valarWorld) furnish() {
	w := x.world
	w.t.Helper()
	w.id, w.boxes = 1, nil // the first application created is not the tested one
	var group []tx.Transaction
	for range 3 {
		issue := tx.Transaction{Type: protocol.AssetConfigTx}
		issue.Sender, issue.Fee.Raw = w.addrs[valarOwner], 1000
		issue.AssetParams = basics.AssetParams{Total: 1 << 63, Freeze: w.addrs[valarOwner], Clawback: w.addrs[valarOwner]}
		group = append(group, issue)
	}
	for range 2 {
		a, p := w.app(valarOwner, ""), answering(w.t, nil)
		a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, p.approval, p.clear
		group = append(group, a)
	}
	r := w.must("setup.around", group...)
	for i, id := range []*basics.AssetIndex{&x.fees, &x.gate, &x.gold} {
		*id = r.Txns[i].Txn.ApplyData.ConfigAsset
	}
	x.board, x.ad = r.Txns[3].Txn.ApplyData.ApplicationID, r.Txns[4].Txn.ApplyData.ApplicationID
	group = nil
	for _, id := range []basics.AppIndex{x.board, x.ad} {
		w.addrs = append(w.addrs, id.Address())
		pay, join := w.pay(valarOwner, 1_000_000), w.app(valarOwner, hexOf("opt"))
		pay.Receiver = id.Address()
		join.ApplicationID, join.ForeignAssets, join.Fee.Raw = id, []basics.AssetIndex{x.fees}, 2000
		group = append(group, pay, join)
	}
	for _, who := range []int{valarManager, valarStaker, valarPartner, valarStranger} {
		group = append(group, w.transfer(who, w.addrs[who], x.fees, 0), w.transfer(valarOwner, w.addrs[who], x.fees, 1_000_000_000))
	}
	w.must("setup.accounts", group...)
	w.must("setup.gates", w.transfer(valarStaker, w.addrs[valarStaker], x.gate, 0), w.transfer(valarOwner, w.addrs[valarStaker], x.gate, 100),
		w.transfer(valarStaker, w.addrs[valarStaker], x.gold, 0), w.transfer(valarOwner, w.addrs[valarStaker], x.gold, 7))
	w.must("setup.online", x.online(valarStaker, 2_000_000))
	x.until(41)
	w.id = 0
}

// until lets rounds pass, so that the next group runs in the given one.
func (x *valarWorld) until(round uint64) {
	for uint64(x.l.Latest())+1 < round {
		x.must("setup.wait", x.send(valarOwner, valarOwner, 0))
	}
}

func (x *valarWorld) send(from, to int, amount uint64) tx.Transaction {
	a := x.pay(from, amount)
	a.Receiver = x.addrs[to]
	return a
}

// online registers keys. With a fee of two algo the account can earn rewards.
func (x *valarWorld) online(who int, fee uint64) tx.Transaction {
	a := tx.Transaction{Type: protocol.KeyRegistrationTx}
	a.Sender, a.Fee.Raw = x.addrs[who], fee
	a.VoteFirst, a.VoteLast, a.VoteKeyDilution = 1, 100_000, 100
	a.VotePK[0], a.SelectionPK[0], a.StateProofPK[0] = 1, 2, 3
	return a
}

// pays changes the amount of a payment, in ALGO or in an asset. A group with
// both amounts is malformed, and no program sees it.
func pays(a *tx.Transaction, change func(n uint64) uint64) {
	switch a.Type {
	case protocol.PaymentTx:
		a.Amount.Raw = change(a.Amount.Raw)
	case protocol.AssetTransferTx:
		a.AssetAmount = change(a.AssetAmount)
	}
}

func oneMore(n uint64) uint64 { return n + 1 }

func oneLess(n uint64) uint64 { return max(n, 1) - 1 }

func nothing(uint64) uint64 { return 0 }

// paysTo sends a payment to somebody else.
func paysTo(a *tx.Transaction, who basics.Address) {
	switch a.Type {
	case protocol.PaymentTx:
		a.Receiver = who
	case protocol.AssetTransferTx:
		a.AssetReceiver = who
	}
}

func (x *valarWorld) freeze(who basics.Address, id basics.AssetIndex, frozen bool) tx.Transaction {
	a := tx.Transaction{Type: protocol.AssetFreezeTx}
	a.Sender, a.Fee.Raw = x.addrs[valarOwner], 1000
	a.FreezeAsset, a.FreezeAccount, a.AssetFrozen = id, who, frozen
	return a
}

// take claws an asset back.
func (x *valarWorld) take(who basics.Address, id basics.AssetIndex, amount uint64) tx.Transaction {
	a := x.transfer(valarOwner, x.addrs[valarOwner], id, amount)
	a.AssetSender = who
	return a
}

// valarSeed opts in, or writes a part of a box.
const valarSeed = `txn ApplicationID
bz init
txn NumAppArgs
bz ready
txn NumAppArgs
int 1
==
bnz join
txna ApplicationArgs 0
txna ApplicationArgs 1
btoi
box_create
pop
txna ApplicationArgs 0
txna ApplicationArgs 2
btoi
txna ApplicationArgs 3
box_replace
b ready
join:
`

// place creates the application with stored values and then installs the
// program. The next call runs in x.round.
func (x *valarWorld) place(state map[string]any, assets ...basics.AssetIndex) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id = 0
	var init strings.Builder
	for _, k := range slices.Sorted(maps.Keys(state)) {
		if v, ok := state[k].([]byte); ok {
			init.WriteString(setGlobal(k, tealBytes(v)))
		} else {
			init.WriteString(setGlobal(k, fmt.Sprint("int ", state[k])))
		}
	}
	a := x.app(valarOwner, "")
	a.ApprovalProgram = teal(x.t, 8, valarSeed+opt+"\nb ready\ninit:\n"+init.String()+"ready:\nint 1")
	a.ClearStateProgram = teal(x.t, 8, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 20, NumByteSlice: 20}
	a.ExtraProgramPages = 3
	x.must("setup.create", a)
	var group []tx.Transaction
	if x.fund > 0 {
		group = append(group, x.pay(valarOwner, x.fund))
	}
	for _, id := range assets {
		join := x.app(valarOwner, "01")
		join.ForeignAssets, join.Fee.Raw = []basics.AssetIndex{id}, 2000
		group = append(group, join)
		if x.held > 0 {
			group = append(group, x.transfer(valarOwner, x.id.Address(), id, x.held))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(x.stored)) {
		value := x.stored[name]
		for at := 0; at == 0 || at < len(value); at += 1800 {
			put := x.app(valarOwner, "")
			put.ApplicationArgs = [][]byte{[]byte(name), word(uint64(len(value))), word(uint64(at)), value[at:min(at+1800, len(value))]}
			put.Boxes = []tx.BoxRef{{Name: []byte(name)}, {}, {}, {}, {}, {}, {}, {}}
			group = append(group, put)
		}
	}
	for len(group) > 15 {
		x.must("setup.fill", group[:15]...)
		group = group[15:]
	}
	a = x.app(valarOwner, "")
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	x.must("setup.update", append(group, a)...)
}

func (x *valarWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	last := r.Txns[len(r.Txns)-1] // the cost has that of its inner calls
	if args := last.Txn.Txn.ApplicationArgs; x.costs != nil && len(args) > 0 {
		x.costs[string(args[0])] = max(x.costs[string(args[0])], last.AppBudgetConsumed)
	}
	return r
}

func (x *valarWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// says checks the only log of the last transaction.
func (x *valarWorld) says(r simulation.TxnGroupResult, parts ...[]byte) {
	x.t.Helper()
	want := "\x15\x1f\x7c\x75" + string(bytes.Join(parts, nil))
	got := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	if len(got) != 1 || got[0] != want {
		x.t.Fatalf("%s: group %d logged %q, want %q", x.arm, len(x.records), got, want)
	}
}

// keeps checks stored values, uint64 or bytes.
func (x *valarWorld) keeps(want map[string]any) {
	x.t.Helper()
	state := x.state()
	for k, v := range want {
		got := state[k]
		if b, ok := v.([]byte); ok && got.Bytes != string(b) || !ok && fmt.Sprint(got.Uint) != fmt.Sprint(v) {
			x.t.Fatalf("%s: group %d: %s holds %v, want %v", x.arm, len(x.records), k, got, v)
		}
	}
}

func (x *valarWorld) asa(who basics.Address, id basics.AssetIndex) uint64 {
	return x.account(who).Assets[id].Amount
}

// without sends a group once for every resource that its last call can leave
// out. Then another call of the group names the resource instead, so that the
// program can use it but not each pair with it. Each time it starts afresh.
func (x *valarWorld) without(fresh func() []tx.Transaction) {
	x.t.Helper()
	drop := func(change func(a, other *tx.Transaction)) {
		for _, helper := range []basics.AppIndex{0, x.board, x.ad} {
			group := fresh()
			last := len(group) - 1
			other := x.app(valarOwner, "")
			other.ApplicationID = helper
			change(&group[last], &other)
			if helper != 0 {
				group = slices.Insert(group, 0, other)
			}
			x.step(group...)
		}
	}
	group := fresh()
	call := group[len(group)-1]
	for i, id := range call.Accounts {
		drop(func(a, other *tx.Transaction) {
			a.Accounts, other.Accounts = slices.Delete(slices.Clone(a.Accounts), i, i+1), []basics.Address{id}
		})
	}
	for i, id := range call.ForeignApps {
		drop(func(a, other *tx.Transaction) {
			a.ForeignApps, other.ForeignApps = slices.Delete(slices.Clone(a.ForeignApps), i, i+1), []basics.AppIndex{id}
		})
	}
	for i, id := range call.ForeignAssets {
		drop(func(a, other *tx.Transaction) {
			a.ForeignAssets, other.ForeignAssets = slices.Delete(slices.Clone(a.ForeignAssets), i, i+1), []basics.AssetIndex{id}
		})
	}
	drop(func(a, other *tx.Transaction) { a.Accounts, a.ForeignApps, a.ForeignAssets = nil, nil, nil })
}

// wide sends a group with each argument of its last call nine bytes long.
func (x *valarWorld) wide(fresh func() []tx.Transaction) {
	x.t.Helper()
	for i := 1; ; i++ {
		group := fresh()
		args := group[len(group)-1].ApplicationArgs
		if i >= len(args) {
			return
		}
		args[i] = make([]byte, 9)
		x.step(group...)
	}
}

// mangle sends a group with each argument of its last call left out, empty, too
// short and too long, and with every other action. Each time it starts afresh.
func (x *valarWorld) mangle(fresh func() []tx.Transaction) {
	x.t.Helper()
	call := func(change func(a *tx.Transaction)) {
		group := fresh()
		change(&group[len(group)-1])
		x.step(group...)
	}
	for oc := range tx.DeleteApplicationOC + 1 {
		call(func(a *tx.Transaction) {
			a.OnCompletion = oc
			if oc == tx.UpdateApplicationOC {
				a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
			}
		})
	}
	group := fresh()
	args := group[len(group)-1].ApplicationArgs
	for i := range args {
		call(func(a *tx.Transaction) { a.ApplicationArgs = args[:i] })
		if i == 0 {
			continue
		}
		for _, v := range [][]byte{nil, args[i][:max(len(args[i]), 1)-1], append(slices.Clone(args[i]), 0)} {
			call(func(a *tx.Transaction) {
				a.ApplicationArgs = slices.Clone(args)
				a.ApplicationArgs[i] = v
			})
		}
	}
	call(func(a *tx.Transaction) { a.ApplicationArgs = append(slices.Clone(args), []byte("more")) })
}

// spliced returns bytes with a number put at a position.
func spliced(b []byte, at int, n uint64) []byte {
	b = slices.Clone(b)
	binary.BigEndian.PutUint64(b[at:], n)
	return b
}

func valarMessage(text string) []byte {
	return fmt.Appendf(nil, "Message from Valar: %-80s", text)
}

// valarFake is a program with fixed answers. "@" stands for the ID of the
// program itself, "+" opts in to the asset for fees and "!" makes it fail. The
// entry without a name runs when the program is created.
func valarFake(x *valarWorld, version int, answers map[string]string) []byte {
	top, end := "", ""
	for i, signature := range slices.Sorted(maps.Keys(answers)) {
		if signature == "" {
			continue
		}
		top += fmt.Sprintf("txna ApplicationArgs 0\nbyte 0x%s\n==\nbnz a%d\n", method(signature), i)
		end += fmt.Sprintf("a%d:\n", i)
		switch v := answers[signature]; v {
		case "!":
			end += "err\n"
		case "@":
			end += "byte 0x151f7c75\nglobal CurrentApplicationID\nitob\nconcat\nlog\nb done\n"
		case "+":
			end += fmt.Sprintf("itxn_begin\nint axfer\nitxn_field TypeEnum\nint %d\nitxn_field XferAsset\nglobal CurrentApplicationAddress\nitxn_field AssetReceiver\nint 0\nitxn_field Fee\nitxn_submit\nb done\n", x.fees)
		case "":
			end += "b done\n"
		default:
			end += tealBytes([]byte(v)) + "\nlog\nb done\n"
		}
	}
	return teal(x.t, version, "txn ApplicationID\nbnz old\n"+answers[""]+"old:\ntxn NumAppArgs\nbz done\n"+top+"b done\n"+end+"done:\nint 1")
}
