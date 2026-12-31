//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// The Akita account, DAO and plugin contracts. Their sources and licence are
// named in Akita-BSL/akita/account.
const (
	akitaTable = "Akita-BSL/akita/account/pilots.csv"
	akitaClear = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7"
	akitaEmpty = "e7cf46a078fed4fafd0b5e3aff144802b853f8ae459a4f0c14add3314b7cc3a6"
)

const (
	akitaOwner = iota // creates everything that no application creates
	akitaUser
	akitaOther
	akitaStranger
	akitaPoor
	akitaSigner // signs for rekeyed applications
)

// akitaWorld has the applications around a contract. Each of them is a stand:
// it keeps the state that a test wants and answers a method with what the test
// has stored under its selector. See xgovStand.
type akitaWorld struct {
	*xgovWorld
	dao, wallet basics.AppIndex
	joined      []int           // accounts that opt in before the program is there
	lacked      map[string]bool // the kinds of groups that lacks has seen, or nil
}

func akitaPair(t *testing.T, digest string) pair {
	return pair{audit(t, digest), audit(t, akitaClear)}
}

func newAkita(w *world) *akitaWorld {
	w.light, w.inside = true, map[int]bool{}
	w.rekeyed = map[basics.Address]int{}
	x := &akitaWorld{xgovWorld: &xgovWorld{world: w}}
	w.id = 1 // the first application created is not the tested one
	x.dao, x.wallet = x.stands(), x.stands()
	x.set(x.dao, "wallet", uint64(x.wallet))
	w.id = 0
	return x
}

// stands creates a stand with room for programs of four pages.
func (x *akitaWorld) stands() basics.AppIndex {
	x.t.Helper()
	return x.standOf(xgovStand)
}

func (x *akitaWorld) standOf(text string) basics.AppIndex {
	x.t.Helper()
	a := x.app(akitaOwner, "")
	a.ApplicationID, a.ExtraProgramPages = 0, 3
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, text), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 8, NumByteSlice: 48}
	id := x.must("setup.stand", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(akitaOwner, 50_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// akitaAgent is an application that calls others. It sends a payment of the
// first argument to the first account, unless that argument is empty, and then
// calls the first application with the other arguments. With three accounts it
// signs for the second one and gives that to the third. With four it signs the
// call for the last one. If the first argument is "update", the call brings a
// new program instead, which approves everything.
const akitaAgent = `txn ApplicationID
bz done
txn OnCompletion
bnz done
txn NumAppArgs
bz done
itxn_begin
txna ApplicationArgs 0
byte "update"
==
bz payment
int UpdateApplication
itxn_field OnCompletion
byte 0x0b810143
dup
itxn_field ApprovalProgram
itxn_field ClearStateProgram
b call
payment:
txna ApplicationArgs 0
len
bz call
int pay
itxn_field TypeEnum
txna ApplicationArgs 0
btoi
itxn_field Amount
txna Accounts 1
itxn_field Receiver
int 0
itxn_field Fee
txn NumAccounts
int 3
<
bnz own
txna Accounts 2
itxn_field Sender
txna Accounts 3
itxn_field RekeyTo
own:
txn NumApplications
bz send
itxn_next
call:
int appl
itxn_field TypeEnum
txna Applications 1
itxn_field ApplicationID
int 0
itxn_field Fee
txn NumAccounts
int 4
<
bnz first
txna Accounts 4
itxn_field Sender
first:
int 1
more:
dup
txn NumAppArgs
<
bz last
dup
txnas ApplicationArgs
itxn_field ApplicationArgs
int 1
+
b more
last:
pop
send:
itxn_submit
done:
int 1`

// newest is the version of the programs that replace a tested one, which cannot
// give way to one of an older version.
func newest() int { return map[bool]int{true: 13, false: 14}[os.Getenv("M1_AVM") == "13"] }

// newer is a program that approves everything.
func (x *akitaWorld) newer() []byte { return teal(x.t, newest(), "int 1") }

// aside lets the next groups create applications that are not under test. The
// result ends that.
func (x *akitaWorld) aside() func() {
	was, earlier := x.id, x.earlier
	if was != 0 {
		x.earlier = append(slices.Clone(earlier), was)
	}
	x.id = 1
	return func() { x.id, x.earlier = was, earlier }
}

// agent creates an application with that program.
func (x *akitaWorld) agent() basics.AppIndex {
	x.t.Helper()
	defer x.aside()()
	a := x.app(akitaOwner, "")
	a.ApplicationID = 0
	text := strings.Replace(akitaAgent, "0x0b810143", fmt.Sprintf("0x%02x810143", newest()), 1)
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, text), teal(x.t, 11, "int 1")
	id := x.must("setup.agent", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(akitaOwner, 50_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// through is a call of the tested application by an agent. No payment comes
// before it if paid is nil.
func (x *akitaWorld) through(agent basics.AppIndex, paid []byte, call tx.Transaction) tx.Transaction {
	a := call
	a.ApplicationID = agent
	a.ApplicationArgs = append([][]byte{paid}, call.ApplicationArgs...)
	a.Accounts = append([]basics.Address{x.id.Address()}, call.Accounts...)
	a.ForeignApps = append([]basics.AppIndex{x.id}, call.ForeignApps...)
	a.Boxes = nil
	for _, b := range call.Boxes { // of the tested application, no longer the called one
		b.Index = 1
		a.Boxes = append(a.Boxes, b)
	}
	return a
}

// seed starts the tested program over stored values and boxes. create says
// what the ledger reserves for it.
func (x *akitaWorld) seed(schema basics.StateSchema, state map[string]any, algo uint64, boxes map[string][]byte) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id = 0
	x.schema = schema
	x.setup("txn ApplicationID\nbz init\ntxn OnCompletion\nbnz ready\ntxn NumAppArgs\nbz ready\n"+
		"txna ApplicationArgs 0\ntxna ApplicationArgs 1\nbtoi\nbox_create\npop\n"+
		"txn NumAppArgs\nint 2\n==\nbnz ready\n"+
		"txna ApplicationArgs 0\nint 0\ntxna ApplicationArgs 2\nbox_replace\n"+
		"txn NumAppArgs\nint 3\n==\nbnz ready\n"+
		"txna ApplicationArgs 0\ntxna ApplicationArgs 2\nlen\ntxna ApplicationArgs 3\nbox_replace\n"+
		"b ready\ninit:\n"+putAll(state), 0, 3)
	if algo > 0 {
		x.must("setup.fund", x.pay(akitaOwner, algo))
	}
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		a, data := x.app(akitaOwner, ""), boxes[name]
		a.ApplicationArgs = [][]byte{[]byte(name), word(uint64(len(data)))}
		for part := range slices.Chunk(data, 1000) {
			if len(a.ApplicationArgs) < 4 {
				a.ApplicationArgs = append(a.ApplicationArgs, part)
			}
		}
		a.Boxes = []tx.BoxRef{{Name: []byte(name)}, {}, {}, {}, {}, {}, {}}
		x.must("setup.box", a)
	}
	for _, who := range x.joined {
		a := x.app(who, "")
		a.OnCompletion = tx.OptInOC
		x.must("setup.join", a)
	}
	x.update()
}

// signed lets a key sign for the wallet of the DAO.
func (x *akitaWorld) signed() {
	x.t.Helper()
	a := x.to(x.wallet, "rekey")
	a.Accounts = []basics.Address{x.addrs[akitaSigner]}
	x.must("setup.rekey", a)
	x.rekeyed[x.wallet.Address()] = akitaSigner
}

// byDAO is the same call from the wallet of the DAO.
func (x *akitaWorld) byDAO(a tx.Transaction) tx.Transaction {
	a.Sender = x.wallet.Address()
	return a
}

// updates tries to update the tested application through an agent, which signs
// for the wallet of the DAO if signs is set. If that works, the tested program
// is gone.
func (x *akitaWorld) updates(agent basics.AppIndex, signs bool, args ...[]byte) bool {
	x.t.Helper()
	if len(args) > 0 {
		args = append([][]byte{unhex(method("update(string)void"))}, args...)
	}
	return x.updatesBy(agent, signs, []basics.AppIndex{x.dao, x.wallet}, args...)
}

// updatesBy has all arguments, and the applications that the call names.
func (x *akitaWorld) updatesBy(agent basics.AppIndex, signs bool, names []basics.AppIndex, args ...[]byte) bool {
	x.t.Helper()
	home, to := x.wallet.Address(), agent.Address()
	lend := x.pay(akitaOwner, 0)
	lend.Sender, lend.Receiver, lend.RekeyTo = home, home, to
	x.must("setup.lend", lend)
	a := x.app(akitaUser, "")
	a.ApplicationArgs, a.ForeignApps, a.Fee.Raw = args, names, 5000
	a = x.through(agent, []byte("update"), a)
	if signs {
		a.Accounts = []basics.Address{x.id.Address(), home, home, home}
	}
	done := x.step(a)
	back := x.app(akitaUser, "")
	back.ApplicationID, back.ApplicationArgs = agent, [][]byte{word(0)}
	back.Accounts, back.Fee.Raw = []basics.Address{home, home, x.addrs[akitaSigner]}, 3000
	x.must("setup.back", back)
	return done
}

// poor pays more and more for the last call of a group, until it works.
func (x *akitaWorld) poor(group ...tx.Transaction) bool {
	x.t.Helper()
	group = slices.Clone(group)
	for i := range group {
		group[i].Fee.Raw = 1000
	}
	for fee := uint64(1000); fee <= 30_000; fee += 1000 {
		group[len(group)-1].Fee.Raw = fee
		if x.step(group...) {
			return true
		}
	}
	return false
}

func (x *akitaWorld) asset() basics.AssetIndex {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = x.addrs[akitaOwner], 1000
	a.AssetParams = basics.AssetParams{Total: 1 << 60, Manager: x.addrs[akitaOwner]}
	return x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
}

// joins opts an account in to an asset, one that a key signs for.
func (x *akitaWorld) joins(who basics.Address, id basics.AssetIndex) {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetTransferTx}
	a.Sender, a.AssetReceiver, a.XferAsset, a.Fee.Raw = who, who, id, 1000
	x.must("setup.join", a)
}

// lend hands the account of a stand to the tested application, as a wallet
// does before it calls a plugin.
func (x *akitaWorld) lend(id basics.AppIndex) {
	x.t.Helper()
	home, to := id.Address(), x.id.Address()
	auth := x.account(home).AuthAddr
	switch auth {
	case to:
		return
	case basics.Address{}, home:
		a := x.to(id, "rekey")
		a.Accounts = []basics.Address{to}
		x.must("setup.lend", a)
	default:
		x.t.Fatal("the account is lent to somebody else")
	}
}

// akitaWallet is a stand that can also give away an account that belongs to it.
const akitaWallet = `txn NumAppArgs
bz stand
txna ApplicationArgs 0
byte "lends"
==
bz stand
itxn_begin
int pay
itxn_field TypeEnum
txna Accounts 1
itxn_field Sender
txna Accounts 2
itxn_field RekeyTo
itxn_submit
int 1
return
stand:
` + xgovStand

// owns lets a key sign for a stand.
func (x *akitaWorld) owns(id basics.AppIndex) {
	x.t.Helper()
	a := x.to(id, "rekey")
	a.Accounts = []basics.Address{x.addrs[akitaSigner]}
	x.must("setup.rekey", a)
	x.rekeyed[id.Address()] = akitaSigner
}

// standBy is an akitaWallet that another stand has created.
func (x *akitaWorld) standBy(creator basics.AppIndex) basics.AppIndex {
	x.t.Helper()
	a := x.app(akitaOwner, "")
	a.Sender = creator.Address()
	a.ApplicationID, a.ExtraProgramPages = 0, 3
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, akitaWallet), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 8, NumByteSlice: 24}
	id := x.must("setup.stand", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(akitaOwner, 50_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// gives sends an asset from its owner.
func (x *akitaWorld) gives(to basics.Address, id basics.AssetIndex, amount uint64) {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetTransferTx}
	a.Sender, a.AssetReceiver, a.XferAsset, a.AssetAmount, a.Fee.Raw = x.addrs[akitaOwner], to, id, amount, 1000
	x.must("setup.give", a)
}

// akitaLender has a wallet that lends an escrow to a plugin: home is a wallet,
// and purse is the application of the escrow.
type akitaLender struct {
	*akitaWorld
	home, purse basics.AppIndex
	coins       []basics.AssetIndex
}

// fresh creates another escrow, which has these amounts of the assets.
func (x *akitaLender) fresh(amounts ...uint64) {
	x.t.Helper()
	x.purse = x.stands()
	x.owns(x.purse)
	home := x.purse.Address()
	for i, amount := range amounts {
		x.joins(home, x.coins[i])
		if amount > 0 {
			x.gives(home, x.coins[i], amount)
		}
	}
	x.set(x.home, "spending_address", home[:])
}

// plugin starts the tested program over these boxes and lends it the escrow.
func (x *akitaLender) plugin(boxes map[string][]byte) {
	x.t.Helper()
	x.seed(basics.StateSchema{NumUint: 1, NumByteSlice: 1}, map[string]any{"akita_dao": uint64(x.dao), "version": []byte("1.0")}, 50_000_000, boxes)
	home, a := x.purse.Address(), x.pay(akitaOwner, 0)
	a.Sender, a.Receiver, a.RekeyTo = home, home, x.id.Address()
	x.must("setup.lend", a)
	delete(x.rekeyed, home)
}

// lend2 lends the escrow again after the plugin has handed it back to the
// wallet, whose account a stand has.
func (x *akitaLender) lend2() {
	x.t.Helper()
	home := x.purse.Address()
	if x.account(home).AuthAddr == x.id.Address() {
		return
	}
	a := x.to(x.home, "lends")
	a.Accounts = []basics.Address{home, x.id.Address()}
	x.must("setup.lend", a)
}

// variants sends a call in malformed forms. Every one of them runs behind the
// group members that come before it.
func (x *akitaWorld) variants(create tx.Transaction, group ...tx.Transaction) {
	x.t.Helper()
	last := len(group) - 1
	send := func(a tx.Transaction) {
		x.t.Helper()
		x.step(append(slices.Clone(group[:last]), a)...)
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
		a := group[last]
		a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = oc, nil, nil
		if oc == tx.UpdateApplicationOC {
			a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
		}
		send(a)
	}
	args := group[last].ApplicationArgs
	for i := range args {
		a := group[last]
		a.ApplicationArgs = args[:i]
		send(a)
		for _, bad := range [][]byte{nil, args[i][:min(1, len(args[i]))], args[i][:max(len(args[i]), 1)-1], append(slices.Clone(args[i]), 0)} {
			a.ApplicationArgs = slices.Clone(args)
			a.ApplicationArgs[i] = bad
			send(a)
		}
	}
	a := group[last]
	a.ApplicationArgs = append(slices.Clone(args), []byte("more"))
	send(a)
	create.ApplicationArgs, create.ExtraProgramPages = args, 3
	x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), create, x.app(4, "deadbeef"))
}

// births tries to create the contract in all wrong ways. born gives the right
// call, or one with other arguments. The selectors are of methods that do not
// create.
func (x *akitaWorld) births(born func(args ...[]byte) tx.Transaction, selectors ...string) {
	x.t.Helper()
	x.id = 1
	other := x.app(4, "deadbeef")
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
		a := born()
		a.OnCompletion = oc
		x.runAt(0, "action.create", a, other)
	}
	for _, selector := range append(selectors, "", "deadbeef") {
		a := born()
		a.ApplicationArgs[0] = unhex(selector)
		x.runAt(0, "method.create", a, other)
		a.ApplicationArgs = nil
		x.runAt(0, "none.create", a, other)
	}
	none := born()
	none.ApplicationArgs = none.ApplicationArgs[:1]
	x.runAt(0, "few.create", none, other)
	args := born().ApplicationArgs[1:]
	for i := range args {
		for n := range len(args[i]) {
			bad := slices.Clone(args)
			bad[i] = args[i][:n]
			x.runAt(0, "short.create", born(bad...), other)
		}
		bad := slices.Clone(args)
		bad[i] = append(slices.Clone(args[i]), 0)
		x.runAt(0, "long.create", born(bad...), other)
		if i > 0 {
			x.runAt(0, "few.create", born(args[:i]...), other)
		}
	}
	x.rooms(born(), other)
	x.id = 0
}

// rooms creates the application with too little room in its state.
func (x *akitaWorld) rooms(a, other tx.Transaction) {
	x.t.Helper()
	full := a.GlobalStateSchema
	for n := range full.NumUint {
		a.GlobalStateSchema = basics.StateSchema{NumUint: n, NumByteSlice: full.NumByteSlice}
		x.runAt(0, "schema.create", a, other)
	}
	for n := range full.NumByteSlice {
		a.GlobalStateSchema = basics.StateSchema{NumUint: full.NumUint, NumByteSlice: n}
		x.runAt(0, "schema.create", a, other)
	}
}

func (x *akitaWorld) says(r simulation.TxnGroupResult, want ...[]byte) {
	x.t.Helper()
	got := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	if len(got) == 0 || got[len(got)-1] != ok4+string(slices.Concat(want...)) {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), got, want)
	}
}

// run also says where the tested program failed if an agent called it.
func (x *akitaWorld) run(name string, group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	x.lacks(group)
	return x.within(x.world.run(name, group...))
}

// lacks runs the first group of each kind that works without each of the
// things that it names: accounts, applications, assets and boxes.
func (x *akitaWorld) lacks(group []tx.Transaction) {
	x.t.Helper()
	kind := ""
	for _, a := range group {
		if a.ApplicationID == x.id && len(a.ApplicationArgs) > 0 {
			kind += string(a.ApplicationArgs[0]) + "."
		}
	}
	if x.lacked == nil || x.id <= 1 || kind == "" || x.lacked[kind] || x.peek(group...).FailureMessage != "" {
		return
	}
	x.lacked[kind] = true
	try := func(i int, change func(a *tx.Transaction)) {
		all := slices.Clone(group)
		change(&all[i])
		if x.peek(all...).FailureMessage != "" { // or nothing asks for it
			x.run(fmt.Sprintf("%04d", len(x.records)), all...)
		}
	}
	for i, a := range group {
		if a.Type != protocol.ApplicationCallTx || a.ApplicationID != x.id && len(a.ApplicationArgs) > 1 {
			continue // another program needs what the call names
		}
		for k := range a.Accounts {
			try(i, func(a *tx.Transaction) { a.Accounts = slices.Delete(slices.Clone(a.Accounts), k, k+1) })
		}
		for k := range a.ForeignAssets {
			try(i, func(a *tx.Transaction) { a.ForeignAssets = slices.Delete(slices.Clone(a.ForeignAssets), k, k+1) })
		}
		for k, b := range a.Boxes {
			if len(b.Name) > 0 {
				try(i, func(a *tx.Transaction) { a.Boxes = slices.Clone(a.Boxes); a.Boxes[k] = tx.BoxRef{} })
			}
		}
		for k := range a.ForeignApps {
			try(i, func(a *tx.Transaction) {
				a.ForeignApps, a.Boxes = slices.Delete(slices.Clone(a.ForeignApps), k, k+1), slices.Clone(a.Boxes)
				for j, b := range a.Boxes {
					if b.Index == uint64(k+1) {
						a.Boxes[j] = tx.BoxRef{}
					} else if b.Index > uint64(k+1) {
						a.Boxes[j].Index--
					}
				}
			})
		}
	}
}

func (x *akitaWorld) step(group ...tx.Transaction) bool {
	x.t.Helper()
	return x.run(fmt.Sprintf("%04d", len(x.records)), group...).FailureMessage == ""
}

func (x *akitaWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *akitaWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// flipped returns bytes with some bits of one of them changed.
func flipped(b []byte, at int, bits byte) []byte {
	b = slices.Clone(b)
	b[at] ^= bits
	return b
}

// akitaLong is a stand whose answers can be longer than a value. The rest of
// such an answer stands under the selector and a plus sign.
const akitaLong = `txn NumAppArgs
bz stand
int 0
txna ApplicationArgs 0
byte "+"
concat
app_global_get_ex
bz absent
txna ApplicationArgs 0
app_global_get
swap
concat
log
int 1
return
absent:
pop
stand:
` + xgovStand
