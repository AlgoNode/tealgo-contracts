//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	socTable = "Akita-BSL/akita/pilots-social.csv"
	socTrue  = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7" // clear programs
	socEmpty = "e7cf46a078fed4fafd0b5e3aff144802b853f8ae459a4f0c14add3314b7cc3a6"
)

const (
	socOwner = iota // creates everything
	socAlice
	socBob
	socCarol
	socStranger
	socSigner // signs for the wallet of the DAO and other rekeyed accounts
)

const (
	socUpdate = "update(string)void"
	socMove   = "updateAkitaDAO(uint64)void"
	socOpUp   = "opUp()void"
)

// socStand is a program that stands for the applications around a contract.
// It stores what a test wants and answers a method with the value under its
// selector, or under the selector and the last four bytes of the first
// argument. An empty answer is none, and so is a missing one. A number
// makes the call fail. A longer answer goes on under the key with a plus. It hands its account to a key, and it passes a call on.
const socStand = `txn ApplicationID
bz done
txn NumAppArgs
bz done
txna ApplicationArgs 0
pushbytess "bytes" "number" "none" "rekey" "send"
uncover 5
match bytes number none rekey send
txna ApplicationArgs 0
txn NumAppArgs
int 1
>
bz found
txna ApplicationArgs 1
len
int 4
<
bnz found
dup
txna ApplicationArgs 1
dup
len
int 4
-
int 4
extract3
concat
dup
int 0
swap
app_global_get_ex
bury 1
bnz own
pop
b found
own:
bury 1
found:
dup
int 0
swap
app_global_get_ex
bz unknown
dup
len
pop
swap
byte "+"
concat
int 0
swap
app_global_get_ex
bz plain
concat
b text
plain:
pop
text:
dup
len
bz quiet
log
b done
quiet:
pop
b done
unknown:
pop
pop
b done
bytes:
txna ApplicationArgs 1
txna ApplicationArgs 2
app_global_put
b done
number:
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_global_put
b done
none:
txna ApplicationArgs 1
app_global_del
b done
rekey:
itxn_begin
int pay
itxn_field TypeEnum
txna Accounts 1
itxn_field RekeyTo
itxn_submit
b done
send:
itxn_begin
int appl
itxn_field TypeEnum
int 0
itxn_field Fee
txna Accounts 1
itxn_field Sender
txna Applications 1
itxn_field ApplicationID
txna ApplicationArgs 1
btoi
itxn_field OnCompletion
txna ApplicationArgs 2
itxn_field ApprovalProgram
txna ApplicationArgs 3
itxn_field ClearStateProgram
int 4
next:
dup
txn NumAppArgs
<
bz submit
dup
txnas ApplicationArgs
itxn_field ApplicationArgs
int 1
+
b next
submit:
pop
itxn_submit
done:
int 1`

// socWorld has the applications around one contract: the DAO, its wallet, the
// plugin that updates contracts, and more stands by name.
type socWorld struct {
	*world
	dao, wallet, plugin basics.AppIndex
	named               map[string]basics.AppIndex
	schemaOf            basics.StateSchema // of the tested contract
	pages               uint32
	before              func() // runs in place while the contract gives its account to who asks
	quiet               bool   // the contract logs no codes
}

func newSoc(w *world, schema basics.StateSchema, pages uint32, stands ...string) *socWorld {
	x := &socWorld{world: w, named: map[string]basics.AppIndex{}, schemaOf: schema, pages: pages}
	w.rekeyed = map[basics.Address]int{}
	w.id = 1 // the first application created is not the tested one
	x.dao, x.wallet, x.plugin = x.stand("dao"), x.stand("wallet"), x.stand("plugin")
	for _, name := range stands {
		x.stand(name)
	}
	x.give(x.wallet, x.addrs[socSigner])
	x.rekeyed[x.wallet.Address()] = socSigner
	x.set(x.dao, "wallet", uint64(x.wallet))
	x.set(x.dao, "pal", words(1, 2, uint64(x.plugin), 4, 5, 6))
	w.id = 0
	return x
}

func (x *socWorld) stand(name string) basics.AppIndex { return x.standOf(name, x.addrs[socOwner]) }

// standOf lets another account create the stand.
func (x *socWorld) standOf(name string, creator basics.Address) basics.AppIndex {
	x.t.Helper()
	return x.standWith(name, creator, socStand)
}

// standWith gives the stand a program that does more.
func (x *socWorld) standWith(name string, creator basics.Address, program string) basics.AppIndex {
	x.t.Helper()
	a := x.app(socOwner, "")
	a.ApplicationID, a.Sender = 0, creator
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, program), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 16, NumByteSlice: 48}
	id := x.must("setup.stand", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(socOwner, 50_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	x.named[name] = id
	return id
}

// give gives the account of a stand to another one.
func (x *socWorld) give(id basics.AppIndex, to basics.Address) {
	x.t.Helper()
	a := x.to(id, "rekey")
	a.Accounts = []basics.Address{to}
	x.must("setup.rekey", a)
}

func (x *socWorld) to(id basics.AppIndex, name string, args ...[]byte) tx.Transaction {
	a := x.app(socOwner, hexOf(name), args...)
	a.ApplicationID, a.Fee.Raw = id, 3000
	return a
}

func (x *socWorld) set(id basics.AppIndex, key string, value any) {
	x.t.Helper()
	switch v := value.(type) {
	case nil:
		x.must("setup.none", x.to(id, "none", []byte(key)))
	case []byte:
		x.must("setup.bytes", x.to(id, "bytes", []byte(key), v))
	case uint64:
		x.must("setup.number", x.to(id, "number", []byte(key), word(v)))
	default:
		x.t.Fatalf("%T", v)
	}
}

// joined lets all accounts join a stand, so that they can leave it in a test.
func (x *socWorld) joined(id basics.AppIndex) {
	x.t.Helper()
	for i := range socStranger + 1 {
		a := x.to(id, "")
		a.ApplicationArgs, a.Sender, a.OnCompletion = nil, x.addrs[i], tx.OptInOC
		x.must("setup.join", a)
	}
}

func socSelector(signature string) string { return string(unhex(method(signature))) }

// answers sets what a stand logs, nil for no log at all.
func (x *socWorld) answers(id basics.AppIndex, signature string, with []byte) {
	x.t.Helper()
	x.answersFor(id, signature, nil, with)
}

// answersFor does so for one first argument alone.
func (x *socWorld) answersFor(id basics.AppIndex, signature string, arg, with []byte) {
	x.t.Helper()
	key := socSelector(signature)
	if arg != nil {
		key += string(arg[len(arg)-4:])
	}
	const most = 128 - 9
	if len(with) > most {
		x.set(id, key, with[:most])
		x.set(id, key+"+", with[most:])
		return
	}
	x.set(id, key, slices.Concat([]byte{}, with))
	x.set(id, key+"+", nil)
}

// place starts a contract over stored values and boxes.
func (x *socWorld) place(state map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id, x.boxes = 0, nil
	x.schema = x.schemaOf
	x.setup("txn ApplicationID\nbz init\ntxn NumAppArgs\nbz ready\ntxn NumAppArgs\nint 1\n==\nbnz rekey\ntxna ApplicationArgs 0\ntxna ApplicationArgs 1\nbox_put\nb ready\nrekey:\nitxn_begin\nint pay\nitxn_field TypeEnum\ntxna Accounts 1\nitxn_field RekeyTo\nitxn_submit\nb ready\ninit:\n"+putAll(state), 0, x.pages)
	x.must("setup.fund", x.pay(socOwner, 100_000_000))
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		a := x.app(socOwner, "")
		a.ApplicationArgs, a.Boxes = [][]byte{[]byte(name), boxes[name]}, []tx.BoxRef{{Name: []byte(name)}, {}, {}}
		x.must("setup.box", a)
		x.boxes = append(x.boxes, name)
	}
	if x.before != nil {
		x.before()
	}
	x.update()
}

// covers adds the boxes of a group to what a snapshot looks at.
func (x *socWorld) covers(group []tx.Transaction) {
	for _, a := range group {
		for _, b := range a.Boxes {
			if n := string(b.Name); b.Index == 0 && n != "" && !slices.Contains(x.boxes, n) {
				x.boxes = append(x.boxes, n)
			}
		}
	}
}

func (x *socWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	x.covers(group)
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *socWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	x.covers(group)
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// try accepts any outcome, as long as it is the same for both programs.
func (x *socWorld) try(group ...tx.Transaction) bool {
	x.t.Helper()
	x.covers(group)
	return x.step(group...)
}

// dry adds a call that fails, so that the group leaves nothing behind. What
// the calls before it did is compared all the same.
func (x *socWorld) dry(group ...tx.Transaction) {
	x.t.Helper()
	x.covers(group)
	x.step(append(slices.Clone(group), x.app(socStranger, "deadbeef"))...)
}

// refuses is a good group whose last call has to log an error code and fail. A
// quiet contract only fails.
func (x *socWorld) refuses(code string, group ...tx.Transaction) {
	x.t.Helper()
	x.covers(group)
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage == "" {
		x.t.Fatalf("%s: group %d passed, want %s", x.arm, len(x.records), code)
	}
	got := r.Txns[len(group)-1].Txn.EvalDelta.Logs
	if x.quiet && len(got) == 0 {
		return
	}
	if len(got) == 0 || got[len(got)-1] != "ERR:"+code {
		x.t.Fatalf("%s: group %d logged %q, want %s: %s", x.arm, len(x.records), got, code, r.FailureMessage)
	}
}

// says is a good group whose last call returns a value.
func (x *socWorld) says(want []byte, group ...tx.Transaction) {
	x.t.Helper()
	r := x.good(group...)
	if got := r.Txns[len(group)-1].Txn.EvalDelta.Logs; len(got) == 0 || got[len(got)-1] != ok4+string(want) {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), got, want)
	}
}

// socInners are the inner transactions of the last call of a group.
func socInners(r simulation.TxnGroupResult) []tx.SignedTxnWithAD {
	return r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns
}

// probe sends a group with one thing wrong each time: another action, sender,
// fee, payment or argument, or without one of the references. The group itself
// comes last. fixed keeps a member of the group as it is.
func (x *socWorld) probe(group []tx.Transaction, fixed ...int) {
	x.t.Helper()
	with := func(i int, change func(a *tx.Transaction)) {
		bad := slices.Clone(group)
		change(&bad[i])
		x.dry(bad...)
	}
	for i, call := range group {
		if slices.Contains(fixed, i) {
			x.lacks(group, i)
			continue
		}
		for from := range socStranger + 1 {
			if x.addrs[from] != call.Sender {
				with(i, func(a *tx.Transaction) { a.Sender = x.addrs[from] })
			}
		}
		with(i, func(a *tx.Transaction) { a.Fee.Raw = 0 })
		if call.Type != protocol.ApplicationCallTx {
			with(i, func(a *tx.Transaction) {
				*a = x.app(socStranger, method(socOpUp))
			})
			for _, by := range []uint64{1, ^uint64(0)} {
				with(i, func(a *tx.Transaction) {
					if a.Type == protocol.PaymentTx {
						a.Amount.Raw += by
					} else {
						a.AssetAmount += by
					}
				})
			}
			with(i, func(a *tx.Transaction) {
				if a.Type == protocol.PaymentTx {
					a.Receiver = x.addrs[socCarol]
				} else {
					a.AssetReceiver = x.addrs[socCarol]
				}
			})
			continue
		}
		for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
			if oc != call.OnCompletion {
				with(i, func(a *tx.Transaction) {
					a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = oc, nil, nil
					if oc == tx.UpdateApplicationOC {
						a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
						if a.ApplicationID != x.id || x.isBehindOwn(group, i) {
							a.ApprovalProgram, a.ClearStateProgram = teal(x.t, version, "int 1"), teal(x.t, version, "int 1")
						}
					}
				})
			}
		}
		args := call.ApplicationArgs
		for n, arg := range args {
			with(i, func(a *tx.Transaction) { a.ApplicationArgs = args[:n] })
			changes := [][]byte{nil, append(slices.Clone(arg), 0)}
			if len(arg) > 0 {
				changes = append(changes, arg[:len(arg)-1])
			}
			for _, change := range changes {
				with(i, func(a *tx.Transaction) {
					a.ApplicationArgs = slices.Clone(args)
					a.ApplicationArgs[n] = change
				})
			}
		}
		with(i, func(a *tx.Transaction) { a.ApplicationArgs = append(slices.Clone(args), []byte("more")) })
		if call.ApplicationID == x.id && i == len(group)-1 {
			bad := slices.Clone(group)
			born := x.create(x.schemaOf.NumUint, x.schemaOf.NumByteSlice, 0, 0, "")
			born.ExtraProgramPages = x.pages
			born.ApplicationArgs = args
			if x.isBehindOwn(group, i) {
				born.ApprovalProgram, born.ClearStateProgram = teal(x.t, version, "int 1"), teal(x.t, version, "int 1")
			}
			bad[i] = born
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), append(bad, x.app(socStranger, "deadbeef"))...)
		}
		x.lacks(group, i)
	}
	for i, call := range group[:len(group)-1] { // a payment in place of a call
		if call.Type == protocol.ApplicationCallTx && !slices.Contains(fixed, i) {
			with(i, func(a *tx.Transaction) { *a = x.pay(socStranger, 1) })
		}
	}
	for i := range group { // without the member before the call
		if i < len(group)-1 && !slices.Contains(fixed, i) {
			x.dry(slices.Delete(slices.Clone(group), i, i+1)...)
		}
	}
	x.dry(group...)
}

// isBehindOwn looks for an earlier call of the contract in a group, other than an
// opUp. Its inner groups have names that depend on the programs in the calls behind
// it, so these must be the same for the original and the port.
func (x *socWorld) isBehindOwn(group []tx.Transaction, i int) bool {
	return slices.ContainsFunc(group[:i], func(a tx.Transaction) bool {
		return a.ApplicationID == x.id && len(a.ApplicationArgs) > 1
	})
}

// lacks leaves each reference of one call out.
func (x *socWorld) lacks(group []tx.Transaction, i int) {
	x.t.Helper()
	with := func(change func(a *tx.Transaction)) {
		bad := slices.Clone(group)
		change(&bad[i])
		x.dry(bad...)
	}
	for n := range group[i].ForeignApps {
		with(func(a *tx.Transaction) { a.ForeignApps = slices.Delete(slices.Clone(a.ForeignApps), n, n+1) })
	}
	for n := range group[i].Accounts {
		with(func(a *tx.Transaction) { a.Accounts = slices.Delete(slices.Clone(a.Accounts), n, n+1) })
	}
	for n := range group[i].ForeignAssets {
		with(func(a *tx.Transaction) { a.ForeignAssets = slices.Delete(slices.Clone(a.ForeignAssets), n, n+1) })
	}
	for n := range group[i].Boxes {
		with(func(a *tx.Transaction) { a.Boxes = slices.Delete(slices.Clone(a.Boxes), n, n+1) })
	}
}

// fees sends a group with every fee that is too low for some inner call.
func (x *socWorld) fees(group []tx.Transaction) {
	x.t.Helper()
	bad := append(slices.Clone(group), x.app(socStranger, "deadbeef"))
	for i := range bad {
		bad[i].Fee.Raw = 1000
	}
	x.covers(bad)
	for fee := group[len(group)-1].Fee.Raw; fee > 0; fee -= 1000 {
		bad[len(group)-1].Fee.Raw = fee - 1000
		x.step(slices.Clone(bad)...)
	}
}

// byWallet makes a call come from the account of the DAO.
func (x *socWorld) byWallet(a tx.Transaction) tx.Transaction {
	a.Sender = x.wallet.Address()
	return a
}

// updates lets the plugin update the contract to a small program. The wallet
// has to belong to the plugin then.
func (x *socWorld) updates(args ...[]byte) tx.Transaction {
	a := x.to(x.plugin, "send", append([][]byte{word(uint64(tx.UpdateApplicationOC)), teal(x.t, version, "int 1"), teal(x.t, version, "int 1")}, args...)...)
	a.Accounts = []basics.Address{x.wallet.Address()}
	a.ForeignApps = []basics.AppIndex{x.id, x.dao, x.wallet}
	a.Fee.Raw = 5000
	return a
}

// relayed is dry for a call that a stand passes on to the tested contract. The
// failure of interest is that of the inner call.
func (x *socWorld) relayed(group ...tx.Transaction) {
	x.t.Helper()
	x.dry(group...)
	last := &x.records[len(x.records)-1]
	if n := len(last.InnerPCs); n > 0 {
		last.InnerFailurePC = last.InnerPCs[n-1]
	}
}

// common runs what all contracts have in common: opUp, the change of the DAO and
// the update. x is ready, and call names the applications of a method.
func (x *socWorld) common(call func(from int, signature string, args ...[]byte) tx.Transaction) {
	x.t.Helper()
	x.probe([]tx.Transaction{call(socStranger, socOpUp)})
	x.probe([]tx.Transaction{x.byWallet(call(socOwner, socMove, word(uint64(x.dao))))})
	for _, text := range []string{"", "2", "version 2.0.1"} {
		x.refuses("IUPG", func() tx.Transaction {
			a := x.byWallet(call(socOwner, socUpdate, dynamic([]byte(text))))
			a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
			return a
		}())
	}
	a := x.byWallet(call(socOwner, socUpdate, dynamic([]byte("2"))))
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	x.probe([]tx.Transaction{a})
	// The text can say another length than it has.
	for _, text := range [][]byte{{0}, {0, 1}, {0, 0, 0}, {255, 255, 1}} {
		a.ApplicationArgs = [][]byte{unhex(method(socUpdate)), text}
		x.dry(a)
	}
	// Lists that the DAO does not have.
	a.ApplicationArgs = [][]byte{unhex(method(socUpdate)), dynamic([]byte("2"))}
	good := words(1, 2, uint64(x.plugin), 4, 5, 6)
	for _, pal := range []any{nil, uint64(7), good[:23], good[:24], []byte{}} {
		x.set(x.dao, "pal", pal)
		x.dry(a)
	}
	x.set(x.dao, "pal", good)
	for _, wallet := range []any{nil, uint64(0), uint64(1 << 40), []byte("w"), uint64(x.plugin)} {
		x.set(x.dao, "wallet", wallet)
		x.dry(a)
		x.dry(x.byWallet(call(socOwner, socMove, word(1))))
	}
	x.gone(a, x.byWallet(call(socOwner, socMove, word(1))))
	// The plugin itself.
	x.release(x.wallet, x.plugin.Address())
	text := dynamic(slices.Repeat([]byte("v"), 100))
	x.earlier = append(x.earlier, x.id)
	x.set(x.dao, "pal", words(1, 2, uint64(x.wallet)))
	x.relayed(x.updates(unhex(method(socUpdate)), text)) // another plugin
	x.set(x.dao, "pal", good)
	x.relayed(x.updates(unhex(method(socUpdate)), dynamic(slices.Repeat([]byte("v"), 150)))) // too long to store
	short := x.updates(unhex(method(socUpdate)), text)
	short.ForeignApps = short.ForeignApps[:2]
	x.relayed(short)
	x.good(x.updates(unhex(method(socUpdate)), text))
	if got := x.state()["version"]; got.Bytes != string(text[2:]) {
		x.t.Fatalf("%s: version %q", x.arm, got.Bytes)
	}
}

// stored runs groups while the contract knows no DAO, or an application that is
// none, and while the DAO has each of the values under a key. place puts the
// contract back, with a number for the DAO or nil.
func (x *socWorld) stored(place func(dao any), everything func() [][]tx.Transaction, lists map[string][]any) {
	x.t.Helper()
	for _, key := range slices.Sorted(maps.Keys(lists)) {
		for _, value := range lists[key][1:] {
			x.set(x.dao, key, value)
			for _, group := range everything() {
				x.dry(group...)
			}
		}
		x.set(x.dao, key, lists[key][0])
	}
	for _, dao := range []any{nil, uint64(0), uint64(x.plugin), uint64(1 << 50)} {
		place(dao)
		renew := x.byWallet(x.app(socOwner, method(socUpdate), dynamic([]byte("2"))))
		renew.OnCompletion, renew.ApprovalProgram, renew.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
		move := x.byWallet(x.app(socOwner, method(socMove), word(1)))
		renew.ForeignApps = []basics.AppIndex{x.dao, x.wallet, x.plugin}
		move.ForeignApps = renew.ForeignApps
		for _, group := range append(everything(), []tx.Transaction{renew}, []tx.Transaction{move}) {
			x.dry(group...)
		}
	}
	place(uint64(x.dao))
}

// creation is the call that creates the contract.
func (x *socWorld) creation(signature string, args ...[]byte) tx.Transaction {
	a := x.create(x.schemaOf.NumUint, x.schemaOf.NumByteSlice, 0, 0, method(signature), args...)
	a.ExtraProgramPages = x.pages
	return a
}

// born tries every malformed creation, and the right one with a failing call
// behind it. texts is the place of the version, which can be too long to store.
func (x *socWorld) born(good tx.Transaction, texts int) {
	x.t.Helper()
	x.id = 1
	fail := x.app(socStranger, "deadbeef")
	wrong := func(change func(a *tx.Transaction)) {
		a := good
		a.ApplicationArgs = slices.Clone(good.ApplicationArgs)
		change(&a)
		x.runAt(0, "create", a, fail)
	}
	wrong(func(*tx.Transaction) {})
	for n, arg := range good.ApplicationArgs {
		wrong(func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:n] })
		wrong(func(a *tx.Transaction) { a.ApplicationArgs[n] = arg[:len(arg)-1] })
		wrong(func(a *tx.Transaction) { a.ApplicationArgs[n] = append(slices.Clone(arg), 0) })
		wrong(func(a *tx.Transaction) { a.ApplicationArgs[n] = nil })
	}
	wrong(func(a *tx.Transaction) { a.ApplicationArgs = append(a.ApplicationArgs, []byte("more")) })
	wrong(func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(socUpdate)) })
	wrong(func(a *tx.Transaction) { a.ApplicationArgs[0] = unhex(method(socOpUp)) })
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.DeleteApplicationOC, tx.UpdateApplicationOC} {
		wrong(func(a *tx.Transaction) { a.OnCompletion = oc })
	}
	for _, schema := range []basics.StateSchema{{}, {NumUint: 1}, {NumByteSlice: 1}} {
		wrong(func(a *tx.Transaction) { a.GlobalStateSchema = schema })
	}
	wrong(func(a *tx.Transaction) { a.ApplicationArgs[texts] = dynamic(make([]byte, 122)) })
}

// gone names a wallet that does not exist, and calls that ask for it.
func (x *socWorld) gone(calls ...tx.Transaction) {
	x.t.Helper()
	const none = 1 << 40
	x.set(x.dao, "wallet", uint64(none))
	for _, a := range calls {
		a.ForeignApps = slices.Clone(a.ForeignApps)
		a.ForeignApps[slices.Index(a.ForeignApps, x.wallet)] = none
		x.dry(a)
	}
	x.set(x.dao, "wallet", uint64(x.wallet))
}

// release takes the account of a stand from the key that signs for it.
func (x *socWorld) release(id basics.AppIndex, to basics.Address) {
	x.t.Helper()
	a := x.pay(socOwner, 0)
	a.Sender, a.Receiver, a.RekeyTo = id.Address(), id.Address(), to
	x.must("setup.rekey", a)
	delete(x.rekeyed, id.Address())
}

// The methods that contracts for posts share. They only compute deposits and ask
// a wallet.
const (
	socMBR      = "mbr(byte[],string,byte[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	socPayMBR   = "payWallMbr(((uint8,uint64,uint64)[],(uint8,uint64,uint64)[]))uint64"
	socTipCheck = "checkTipMbrRequirements(uint64,address,uint64)(uint8,uint64)"
	socMayCall  = "arc58_canCall(uint64,uint64,address,string,byte[4])bool"
)

// payWall encodes a pay wall with so many options for users and for agents.
func payWall(users, agents int) []byte {
	list := func(n int) []byte {
		out := []byte{byte(n >> 8), byte(n)}
		for i := range n {
			out = slices.Concat(out, []byte{byte(i)}, words(uint64(i), 7))
		}
		return out
	}
	first := list(users)
	return slices.Concat([]byte{0, 4, byte((4 + len(first)) >> 8), byte(4 + len(first))}, first, list(agents))
}

func (x *socWorld) sharedMethods(call func(from int, signature string, args ...[]byte) tx.Transaction) {
	x.t.Helper()
	text := func(n int) []byte { return dynamic(slices.Repeat([]byte("r"), n)) }
	deposits := func(ref, name, schema int) []byte {
		return words(31_700, 15_700, uint64(46_500+400*ref), 19_300, 19_300, 22_100, 18_900, 45_300, 18_900, 18_900, 29_700, uint64(9_300+400*(name+schema)))
	}
	for _, n := range [][3]int{{0, 0, 0}, {32, 4, 9}, {1000, 1, 0}, {1, 0, 900}} {
		x.says(deposits(n[0], n[1], n[2]), call(socStranger, socMBR, text(n[0]), text(n[1]), text(n[2])))
	}
	x.probe([]tx.Transaction{call(socStranger, socMBR, text(3), text(2), text(1))})
	for _, n := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {3, 4}, {60, 50}} {
		x.says(word(uint64(5_200+400*17*(n[0]+n[1]))), call(socStranger, socPayMBR, payWall(n[0], n[1])))
	}
	x.probe([]tx.Transaction{call(socStranger, socPayMBR, payWall(2, 1))})
	wall := payWall(2, 1)
	for n := range len(wall) + 1 {
		x.dry(call(socStranger, socPayMBR, wall[:n]))
		if n < 6 || n == 40 || n == 41 {
			for _, by := range []byte{1, 255} {
				bad := slices.Clone(wall)
				bad[n] += by
				x.dry(call(socStranger, socPayMBR, bad))
			}
		}
	}

	// An account that has joined AKTA, one that has not, and all that the
	// wallet of the latter can say.
	akta := x.issue()
	joined, other := x.addrs[0][:], x.addrs[socCarol][:]
	tip := func(who []byte, wallet basics.AppIndex) tx.Transaction {
		a := call(socStranger, socTipCheck, word(uint64(x.dao)), who, word(uint64(wallet)))
		a.Accounts = []basics.Address{basics.Address(who)}
		a.ForeignAssets, a.ForeignApps = []basics.AssetIndex{akta}, []basics.AppIndex{x.dao, x.wallet}
		a.Boxes = nil
		return a
	}
	x.set(x.dao, "akita_assets", words(uint64(akta), 9))
	direct, plugin := append([]byte{10}, word(0)...), append([]byte{20}, word(100_000)...)
	x.answers(x.wallet, socMayCall, []byte(ok4+"\x80"))
	x.says(direct, tip(joined, x.wallet))
	x.says(direct, tip(other, 0))
	asked := socInners(x.good(tip(other, x.wallet)))
	want := [][]byte{unhex(method(socMayCall)), word(1), word(1), make([]byte, 32), {0, 0}, unhex(method("optIn(uint64,bool,uint64[],pay)void"))}
	if len(asked) != 1 || !slices.EqualFunc(asked[0].Txn.ApplicationArgs, want, slices.Equal) {
		x.t.Fatalf("%s: asked %v", x.arm, asked)
	}
	x.says(plugin, tip(other, x.wallet))
	x.probe([]tx.Transaction{tip(other, x.wallet)})
	for _, with := range append(socMalformed([]byte{0x80}), []byte(ok4+"\x00"), []byte(ok4+"\x01"), []byte(ok4+"\x7f"), []byte(ok4+"\xff")) {
		x.answers(x.wallet, socMayCall, with)
		x.dry(tip(other, x.wallet))
	}
	x.answers(x.wallet, socMayCall, []byte(ok4+"\x80"))
	good := words(1, 2, uint64(x.plugin), 4, 5, 6)
	for _, pal := range []any{nil, uint64(7), good[:7], good[:8], []byte{}} {
		x.set(x.dao, "pal", pal)
		x.dry(tip(other, x.wallet))
	}
	x.set(x.dao, "pal", good)
	for _, list := range []any{nil, uint64(7), word(uint64(akta))[:7], word(uint64(akta)), words(0), words(1 << 40), []byte{}} {
		x.set(x.dao, "akita_assets", list)
		x.dry(tip(other, x.wallet))
		x.dry(tip(joined, x.wallet))
	}
	for _, dao := range []uint64{0, uint64(x.plugin), 1 << 40} {
		a := tip(other, x.wallet)
		a.ApplicationArgs[1] = word(dao)
		x.dry(a)
	}
	x.set(x.dao, "akita_assets", words(uint64(akta), 9))
}

// socMalformed gives answers of other lengths and with other first bytes. good is
// the right one behind the four bytes of a result.
func socMalformed(good []byte) [][]byte {
	full := slices.Concat([]byte(ok4), good)
	list := [][]byte{nil, full[:1], full[:3], full[:4], append(slices.Clone(full), 0), slices.Concat([]byte("\x15\x1f\x7c\x76"), good)}
	if len(good) > 0 {
		list = append(list, full[:len(full)-1])
	}
	return list
}

func socRandom(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 109)) }

// socPilot compares the port of one deployed program.
func socPilot(t *testing.T, name, digest, clear string, body func(p *pilot)) {
	p := newPilotIn(t, socTable, "akita-"+name, "akita-"+name, pair{audit(t, digest), audit(t, clear)})
	p.parallel(func() { body(p) })
	p.done(socDead[name]...)
}

// socDead are instructions of the originals that no input reaches.
// ERR:INFD of the impact contract cannot happen and is left out. The marketplace
// never sends an asset with the call that lets the escrow join it. AkitaSocial
// takes its fees in an asset and never pays rewards in Algos, and no application
// has an empty program.
// The second release of the Subscriptions looks twice whether a service exists.
var socDead = map[string][]int{
	"impact":         {2267, 2277, 2278},
	"marketplace":    {3824, 3825, 3827, 3829, 3830, 3832, 3834, 3836, 3838, 3840, 3842, 3844, 3845},
	"subscriptions2": {7116, 7118, 7119, 7554, 7556, 7557, 8144, 8146, 8148},
	"social1":        {881, 882, 884, 885, 887, 888, 890, 892, 893, 895, 897, 898, 900, 901, 903, 904, 906, 907, 909, 910, 916, 918, 919, 921, 923, 925, 927, 929, 931, 933, 934, 936, 937, 940, 941, 944, 945, 948, 949, 950, 951, 952, 953, 954, 955, 956},
	"social2":        {987, 988, 990, 991, 993, 994, 996, 998, 999, 1001, 1003, 1004, 1006, 1007, 1009, 1010, 1012, 1013, 1015, 1016, 1018, 1020, 1026, 1028, 1029, 1031, 1033, 1035, 1037, 1039, 1041, 1042, 1044, 1045, 1047, 1048, 1051, 1052, 1055, 1056, 1057, 1058, 1059, 1060, 1061, 1062, 1063, 4798, 4808, 4809},
}

func socPick[T any](r *rand.Rand, list ...T) T { return list[r.IntN(len(list))] }
