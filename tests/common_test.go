//go:build goavm_m0

// SPDX-License-Identifier: MIT

// What the tests of more than one project use.

package logic

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"math/bits"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/agreement"
	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/ledgercore"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// lastWrites keeps the last write of each box, and none if the group failed. Which
// box comes first can not be seen from outside.
func lastWrites(all []string, failed bool) (writes []string) {
	box := map[string]string{}
	for _, w := range all {
		f := strings.Split(w, "/")
		if f[2] != "3" { // boxes
			writes = append(writes, w)
			continue
		}
		box[f[0]+"/"+f[1]+"/"+f[4]] = w
	}
	if !failed {
		writes = append(writes, slices.Sorted(maps.Values(box))...)
	}
	return writes
}

// within notes where the program under test has failed in the last group, if
// another program has called it.
func (x *world) within(r simulation.TxnGroupResult) simulation.TxnGroupResult {
	if r.FailureMessage == "" || len(r.FailedAt) == 0 {
		return r
	}
	tr, own := r.Txns[r.FailedAt[0]].Trace, crypto.Hash(x.code.approval)
	for _, next := range r.FailedAt[1:] {
		if tr == nil || next >= len(tr.InnerTraces) {
			break
		}
		tr = &tr.InnerTraces[next]
		if ops := tr.ApprovalProgramTrace; len(ops) > 0 && tr.ApprovalProgramHash == own {
			x.records[len(x.records)-1].InnerFailurePC = ops[len(ops)-1].PC
		}
	}
	return r
}

const (
	folksCreator = iota
	folksBoss    // has the roles that the initialisation gives
	folksHelper  // gets others
	folksStranger
)

// folks has a contract with the library in it. ready creates and initialises
// it with a waiting time.
type folks struct {
	*world
	first func(delay uint64) tx.Transaction // creates the contract
	begin func(from, admin int) tx.Transaction
	call  func(from int, signature string, args ...[]byte) tx.Transaction
	roles [][]byte // all that the contract asks for
}

func (x *folks) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), append(group, x.after...)...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *folks) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// says compares the logs of the last call of a group with those worked out by hand.
func (x *folks) says(r simulation.TxnGroupResult, want ...[]byte) {
	x.t.Helper()
	got := r.Txns[len(r.Txns)-1-len(x.after)].Txn.EvalDelta.Logs
	if !slices.EqualFunc(got, want, func(a string, b []byte) bool { return a == string(b) }) {
		x.t.Fatalf("%s: group %d logs %x, want %x", x.arm, len(x.records), got, want)
	}
}

// until makes t the time that the next group sees.
func (x *folks) until(t uint64) {
	x.t.Helper()
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp = int64(t) })
}

func folksHolder(role []byte, who basics.Address) string {
	return "address_roles_" + string(role) + string(who[:])
}

func (x *folks) watchRoles() {
	for _, role := range x.roles {
		for _, who := range x.addrs[:folksStranger+1] {
			x.boxes = append(x.boxes, folksHolder(role, who))
		}
		x.boxes = append(x.boxes, "role_"+string(role))
	}
}

// seed starts the contract over stored values and boxes.
func (x *folks) seed(state map[string]any, boxes map[string]string) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier, x.id, x.boxes = append(x.earlier, x.id), 0, nil
	}
	x.schema = basics.StateSchema{NumUint: 16, NumByteSlice: 16}
	x.setup("txn ApplicationID\nbz init\ntxn NumAppArgs\nbz ready\ntxna ApplicationArgs 0\ntxna ApplicationArgs 1\nbox_put\nb ready\ninit:\n"+putAll(state), 0, 3)
	x.must("setup.fund", x.pay(folksCreator, 20_000_000))
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		a := x.app(folksCreator, "")
		a.ApplicationArgs, a.Boxes = [][]byte{[]byte(name), []byte(boxes[name])}, []tx.BoxRef{{Name: []byte(name)}}
		x.must("setup.box", a)
	}
	x.update()
	x.watchRoles()
}

func short(n uint64) []byte { return binary.BigEndian.AppendUint16(nil, uint16(n)) }

// changed returns a copy of a state with some values replaced. A nil value
// removes the key.
func changed(state map[string]any, change map[string]any) map[string]any {
	next := maps.Clone(state)
	for k, v := range change {
		if v == nil {
			delete(next, k)
		} else {
			next[k] = v
		}
	}
	return next
}

func words(n ...uint64) []byte {
	var b []byte
	for _, v := range n {
		b = append(b, word(v)...)
	}
	return b
}

// leastOf is the minimum balance of an account.
func leastOf(w *world, who basics.Address) uint64 {
	return w.account(who).MinBalance(config.Consensus[w.proto].BalanceRequirements()).Raw
}

// sameTogether runs the originals and then the ports of contracts that call
// each other. Everything but the programs must be the same, and each method
// must have passed.
func sameTogether(t *testing.T, tested [2]pair, run func(w *world, arm int) map[string]int, methods ...string) {
	t.Helper()
	var steps [2][]record
	begin, end := alongside(t, "together", "together")
	var passed map[string]int // calls by method
	var accounts [2][]basics.AccountData
	for i := range tested {
		w := openFrom(t, []string{"R2", "TealGo"}[i], tested[i], tinyStart)
		begin(w)
		passed = run(w, i)
		steps[i] = w.records
		for _, who := range w.addrs {
			data := w.account(who)
			for id, app := range data.AppParams {
				app.ApprovalProgram, app.ClearStateProgram = nil, nil
				data.AppParams[id] = app
			}
			accounts[i] = append(accounts[i], data)
		}
		w.l.Close()
	}
	if len(steps[0]) != len(steps[1]) {
		t.Fatal("other number of groups")
	}
	for i, a := range steps[0] {
		b := steps[1][i]
		for _, r := range []*record{&a, &b} {
			r.Result.Before, r.Result.After = "", "" // digests that include the programs
		}
		if a.Name == b.Name && a.Name == "setup.program" {
			continue // it logs and stores the hash of a program
		}
		if a.Name != b.Name || a.Time != b.Time || !reflect.DeepEqual(a.Result, b.Result) {
			t.Fatalf("group %d: %s ends with %s, want %s", i, b.Name, b.Result.Outcome, a.Result.Outcome)
		}
	}
	if !reflect.DeepEqual(accounts[0], accounts[1]) {
		t.Fatal("the accounts differ at the end")
	}
	end(steps[0])
	t.Logf("%d groups together, passed %v", len(steps[0]), passed)
	for _, method := range methods {
		if passed[method] == 0 {
			t.Error("never passed:", method)
		}
	}
}

// counted sends a group and counts its methods if it passes.
func (x *tinyWorld) counted(passed map[string]int, group ...tx.Transaction) bool {
	ok := x.send(group...).FailureMessage == ""
	if ok {
		for _, a := range group {
			if len(a.ApplicationArgs) > 0 {
				passed[string(a.ApplicationArgs[0])]++
			}
		}
	}
	return ok
}

// Accounts of the tests of the Tinyman contracts.
const (
	tinyOwner = iota // creates everything
	tinyAlice
	tinyBob
	tinyCarol
	tinyManager
	tinyStranger // has none of the assets
)

// tinyStart begins in 2001. The tests go on for years, and a block that is later
// than the clock of this machine would not take its 25 seconds.
func tinyStart(b bookkeeping.GenesisBalances, first *bookkeeping.Block) {
	calm(b, first)
	first.TimeStamp = 1_000_000_000
}

// tinyWorld has what the tests of all Tinyman contracts need.
type tinyWorld struct {
	*world
	uints, slices, pages uint64         // of a new application
	locals               uint64         // of each kind in it
	texts                int            // of byte slices in it if not as many as numbers, or -1 for none
	filler               tx.Transaction // a call that only brings budget
	fillers              int            // of them in each group at least
	beside               []tx.BoxRef    // boxes that the fillers of the next group name
}

// raw makes arguments: numbers, bytes, strings and addresses.
func raw(args ...any) (list [][]byte) {
	for _, a := range args {
		switch v := a.(type) {
		case int:
			list = append(list, word(uint64(v)))
		case uint64:
			list = append(list, word(v))
		case basics.AssetIndex:
			list = append(list, word(uint64(v)))
		case basics.AppIndex:
			list = append(list, word(uint64(v)))
		case string:
			list = append(list, []byte(v))
		case []byte:
			list = append(list, v)
		case basics.Address:
			list = append(list, v[:])
		default:
			panic(fmt.Sprintf("%T", v))
		}
	}
	return list
}

func (x *tinyWorld) to(id basics.AppIndex, from int, args ...any) tx.Transaction {
	a := x.app(from, "")
	a.ApplicationID, a.ApplicationArgs = id, raw(args...)
	return a
}

func (x *tinyWorld) ask(from int, args ...any) tx.Transaction { return x.to(x.id, from, args...) }

// room is the local schema of a new application.
func (x *tinyWorld) room() basics.StateSchema {
	return basics.StateSchema{NumUint: x.locals, NumByteSlice: uint64(max(cmp.Or(x.texts, int(x.locals)), 0))}
}

func (x *tinyWorld) birth(args ...any) tx.Transaction {
	a := x.create(x.uints, x.slices, 0, 0, "")
	a.LocalStateSchema = x.room()
	a.ApplicationArgs, a.ExtraProgramPages = raw(args...), uint32(x.pages)
	return a
}

// asset makes one with holdings for all accounts but the stranger.
func (x *tinyWorld) asset(each uint64) basics.AssetIndex {
	x.t.Helper()
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw = x.addrs[tinyOwner], 1000
	issue.AssetParams = basics.AssetParams{Total: ^uint64(0), Freeze: x.addrs[tinyOwner], Clawback: x.addrs[tinyOwner]}
	id := x.must("setup.asset", issue).Txns[0].Txn.ApplyData.ConfigAsset
	var group []tx.Transaction
	for _, who := range []int{tinyAlice, tinyBob, tinyCarol, tinyManager} {
		group = append(group, x.transfer(who, x.addrs[who], id, 0), x.transfer(tinyOwner, x.addrs[who], id, each))
	}
	x.must("setup.holdings", group...)
	return id
}

func (x *tinyWorld) sends(from int, to basics.Address, amount uint64) tx.Transaction {
	a := x.pay(from, amount)
	a.Receiver = to
	return a
}

func (x *tinyWorld) frozen(who basics.Address, id basics.AssetIndex, on bool) tx.Transaction {
	a := tx.Transaction{Type: protocol.AssetFreezeTx}
	a.Sender, a.Fee.Raw = x.addrs[tinyOwner], 1000
	a.FreezeAsset, a.FreezeAccount, a.AssetFrozen = id, who, on
	return a
}

// deploy installs a program that is not tested.
func (x *tinyWorld) deploy(p pair, uints, slices uint64, pages uint32, args ...any) basics.AppIndex {
	x.t.Helper()
	a := x.app(tinyOwner, "")
	a.ApplicationID, a.ApplicationArgs, a.ExtraProgramPages = 0, raw(args...), pages
	a.ApprovalProgram, a.ClearStateProgram = p.approval, p.clear
	a.GlobalStateSchema = basics.StateSchema{NumUint: uints, NumByteSlice: slices}
	a.LocalStateSchema = x.room()
	id := x.must("setup.deploy", a).Txns[0].Txn.ApplyData.ApplicationID
	x.must("setup.fund", x.sends(tinyOwner, id.Address(), 100_000_000))
	x.addrs = append(x.addrs, id.Address())
	return id
}

// filled adds calls that only bring budget and the references that do not fit
// into the last call.
func (x *tinyWorld) filled(group []tx.Transaction) []tx.Transaction {
	last := &group[len(group)-1]
	boxes := last.Boxes
	fits := 8 - len(last.Accounts) - len(last.ForeignApps) - len(last.ForeignAssets)
	last.Boxes = boxes[:min(fits, len(boxes))]
	boxes = append(boxes[len(last.Boxes):len(boxes):len(boxes)], x.beside...)
	x.beside = nil
	for n := 0; n < x.fillers || len(boxes) > 0; n++ {
		more := x.filler
		more.Boxes = boxes[:min(8, len(boxes))]
		boxes = boxes[len(more.Boxes):]
		group = append(group, more)
	}
	return group
}

func (x *tinyWorld) send(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), x.filled(group)...)
	if r.FailureMessage != "" && len(r.FailedAt) > 0 {
		x.place(r.Txns[r.FailedAt[0]].Trace)
	}
	return r
}

// place corrects where a group has failed if the outer program is another one.
// Then it is the last instruction of the tested program that this one called,
// or none.
func (x *tinyWorld) place(trace *simulation.TransactionTrace) {
	own := crypto.Hash(x.code.approval)
	if trace == nil || len(trace.ApprovalProgramTrace) == 0 || trace.ApprovalProgramHash == own {
		return
	}
	at := &x.records[len(x.records)-1].InnerFailurePC
	*at = -1
	for calls := trace.InnerTraces; len(calls) > 0; {
		last := calls[len(calls)-1]
		if n := len(last.ApprovalProgramTrace); n > 0 && last.ApprovalProgramHash == own {
			*at = last.ApprovalProgramTrace[n-1].PC
			return
		}
		calls = last.InnerTraces
	}
}

func (x *tinyWorld) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.send(group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *tinyWorld) bad(group ...tx.Transaction) {
	x.t.Helper()
	if r := x.send(group...); r.FailureMessage == "" {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// start creates the tested application and pays its deposits.
func (x *tinyWorld) start(args ...any) {
	x.t.Helper()
	if r := x.runAt(0, "create", x.birth(args...)); r.FailureMessage != "" {
		x.t.Fatal(x.arm, r.FailureMessage)
	}
	x.must("setup.fund", x.sends(tinyOwner, x.id.Address(), 100_000_000))
}

// at lets the next group see the given time, which can be that of the last one.
func (x *tinyWorld) at(moment uint64) {
	x.jump(moment - x.now() - 25) // each block takes that long
	if x.now() != moment {
		x.t.Fatal(x.arm, "the time is", x.now(), "instead of", moment)
	}
}

// mangle sends a group with each argument of its last call left out, empty, too
// short and too long, with every other action, and as a creation.
func (x *tinyWorld) mangle(fresh func() []tx.Transaction) {
	x.t.Helper()
	call := func(change func(a *tx.Transaction)) {
		for _, creates := range []bool{false, true} {
			group := fresh()
			last := &group[len(group)-1]
			change(last)
			if !creates {
				x.send(group...)
				continue
			}
			// The last call fails, so that no second application stays behind.
			born := x.birth()
			born.Fee, born.Sender, born.OnCompletion = last.Fee, last.Sender, last.OnCompletion
			born.ApplicationArgs, born.Accounts, born.Boxes = last.ApplicationArgs, last.Accounts, last.Boxes
			born.ForeignApps, born.ForeignAssets = last.ForeignApps, last.ForeignAssets
			born.Boxes = born.Boxes[:min(len(born.Boxes), 8-len(born.Accounts)-len(born.ForeignApps)-len(born.ForeignAssets))]
			*last = born
			fails := x.app(tinyOwner, "deadbeef")
			fails.OnCompletion = tx.DeleteApplicationOC
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), append(group, fails)...)
		}
	}
	for oc := range tx.DeleteApplicationOC + 1 {
		if oc == tx.ClearStateOC {
			continue
		}
		call(func(a *tx.Transaction) {
			a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = oc, nil, nil
			if oc == tx.UpdateApplicationOC {
				a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
			}
		})
	}
	group := fresh()
	args := group[len(group)-1].ApplicationArgs
	for i := range args {
		call(func(a *tx.Transaction) { a.ApplicationArgs = args[:i] })
		for _, v := range [][]byte{nil, args[i][:max(len(args[i]), 1)-1], append(slices.Clone(args[i]), 0)} {
			call(func(a *tx.Transaction) {
				a.ApplicationArgs = slices.Clone(args)
				a.ApplicationArgs[i] = v
			})
		}
	}
	call(func(a *tx.Transaction) { a.ApplicationArgs = append(slices.Clone(args), []byte("more")) })
}

// lacks sends a group without each reference of its last call, and with every
// fee that is too small.
func (x *tinyWorld) lacks(fresh func() []tx.Transaction) {
	x.t.Helper()
	drop := func(change func(a *tx.Transaction)) {
		group := fresh()
		change(&group[len(group)-1])
		x.send(group...)
	}
	group := fresh()
	call := group[len(group)-1]
	for i := range call.Accounts {
		drop(func(a *tx.Transaction) { a.Accounts = without(a.Accounts, i) })
	}
	for i := range call.ForeignApps {
		drop(func(a *tx.Transaction) {
			a.ForeignApps = without(a.ForeignApps, i)
			a.Boxes = slices.DeleteFunc(slices.Clone(a.Boxes), func(b tx.BoxRef) bool { return b.Index > uint64(len(a.ForeignApps)) })
		})
	}
	for i := range call.ForeignAssets {
		drop(func(a *tx.Transaction) { a.ForeignAssets = without(a.ForeignAssets, i) })
	}
	for i := range call.Boxes {
		drop(func(a *tx.Transaction) { a.Boxes = without(a.Boxes, i) })
	}
	for fee := call.Fee.Raw; fee > 1000; {
		fee -= 1000
		drop(func(a *tx.Transaction) { a.Fee.Raw = fee })
	}
}

// without returns a list without one element, which can be missing already.
func without[T any](list []T, i int) []T {
	if i >= len(list) {
		return list
	}
	return slices.Delete(slices.Clone(list), i, i+1)
}

// small creates the application with each schema that has less room.
func (x *tinyWorld) small(args ...any) {
	x.t.Helper()
	uints, slices := x.uints, x.slices
	for n := range uints {
		x.uints = n
		x.runAt(0, "small", x.birth(args...))
	}
	x.uints = uints
	for n := range slices {
		x.slices = n
		x.runAt(0, "small", x.birth(args...))
	}
	x.slices = slices
	if x.id != 0 {
		x.t.Fatal(x.arm, "created")
	}
}

// donorStart leaves room below the IDs, so that no ID is also a place in a list.
func donorStart(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
	calm(g, b)
	b.TxnCounter = 5000
}

const (
	orangeCreate = "createApplication()void"
	orangeORA    = basics.AssetIndex(1_284_444_444) // the only asset it takes
)

// answering is a registry or another pool that logs fixed answers. The answer
// "!" stops it. A call to "rekey" gives its account to another key, "opt" joins
// an asset and "burn" spends budget.
func answering(t *testing.T, answers map[string]string) pair {
	top, end := "txn ApplicationID\nbz done\ntxn NumAppArgs\nbz done\n", ""
	jump := func(name, label string) {
		top += "txna ApplicationArgs 0\n" + tealBytes([]byte(name)) + "\n==\nbnz " + label + "\n"
	}
	jump("rekey", "rekey")
	jump("opt", "opt")
	jump("burn", "burn")
	for i, signature := range slices.Sorted(maps.Keys(answers)) {
		label := fmt.Sprint("answer", i)
		jump(string(unhex(method(signature))), label)
		end += label + ":\n"
		if answers[signature] == "!" {
			end += "err\n"
		} else if answers[signature] != "" {
			end += tealBytes([]byte(answers[signature])) + "\nlog\n"
		}
		end += "b done\n"
	}
	return pair{teal(t, 11, top+"b done\nrekey:\nitxn_begin\nint pay\nitxn_field TypeEnum\ntxna Accounts 1\nitxn_field RekeyTo\nitxn_submit\nb done\nopt:\n"+opt+"\nb done\nburn:\ntxna ApplicationArgs 1\nbtoi\nloop:\ndup\nbz spent\nint 1\n-\nb loop\nspent:\npop\nb done\n"+end+"done:\nint 1"), teal(t, 11, "int 1")}
}

const ok4 = "\x15\x1f\x7c\x75"

func text(s string) []byte { return append(binary.BigEndian.AppendUint16(nil, uint16(len(s))), s...) }

// paying changes the fee of the last call. Everything inside costs 1000.
func paying(fee uint64, group ...tx.Transaction) []tx.Transaction {
	group = slices.Clone(group)
	group[len(group)-1].Fee.Raw = fee
	return group
}

// calm stops the rewards of the protocol, so that amounts are round.
func calm(_ bookkeeping.GenesisBalances, b *bookkeeping.Block) {
	b.RewardsRate, b.RewardsResidue = 0, 0
}

func genesisAccount(i byte) basics.Address {
	return basics.Address(crypto.GenerateSignatureSecrets(crypto.Seed{i}).SignatureVerifier)
}

const (
	xgovOwner = iota // creates everything that no application creates
	xgovMember
	xgovManager
	xgovAgent // the representative
	xgovStranger
	xgovSigner // signs for rekeyed applications
)

// xgovStand is a program that stands for the applications around a contract.
// It stores what a test wants, answers a method with the value under its
// selector, creates applications with the programs of another one, and hands
// its account to a key.
const xgovStand = `txn ApplicationID
bz done
txn NumAppArgs
bz done
txn OnCompletion
bnz done
txna ApplicationArgs 0
pushbytess "bytes" "number" "none" "rekey" "make"
uncover 5
match bytes number none rekey make
int 0
txna ApplicationArgs 0
app_global_get_ex
assert
dup
len
bz quiet
log
b done
quiet:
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
make:
itxn_begin
int appl
itxn_field TypeEnum
txna Applications 1
app_params_get AppApprovalProgram
assert
itxn_field ApprovalProgram
txna Applications 1
app_params_get AppClearStateProgram
assert
itxn_field ClearStateProgram
txna ApplicationArgs 1
btoi
itxn_field OnCompletion
txna ApplicationArgs 2
btoi
itxn_field GlobalNumByteSlice
txna ApplicationArgs 3
btoi
itxn_field GlobalNumUint
txna ApplicationArgs 4
btoi
itxn_field LocalNumByteSlice
txna ApplicationArgs 5
btoi
itxn_field LocalNumUint
int 3
itxn_field ExtraProgramPages
int 0
itxn_field Fee
txn NumAppArgs
int 6
==
bnz send
txna ApplicationArgs 6
itxn_field ApplicationArgs
txn NumAppArgs
int 7
==
bnz send
txna ApplicationArgs 7
itxn_field ApplicationArgs
send:
itxn_submit
done:
int 1`

// xgovWorld has the applications around a voter: one that creates voters and
// representatives as its registry does, the xGov Registry, which
// creates proposals, a representative and a proposal.
type xgovWorld struct {
	*world
	boss, xgovs, agent, proposal basics.AppIndex
}

func flag(on bool) []byte {
	if on {
		return []byte{0x80}
	}
	return []byte{0}
}

// stand creates an application that anybody can tell what to say.
func (x *xgovWorld) stand(creator basics.Address) basics.AppIndex {
	x.t.Helper()
	a := x.app(xgovOwner, "")
	a.Sender, a.ApplicationID = creator, 0
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, xgovStand), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 8, NumByteSlice: 8}
	id := x.must("setup.stand", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(xgovOwner, 50_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// takeOver lets a key sign for a stand. From then on it cannot make any calls
// by itself.
func (x *xgovWorld) takeOver(id basics.AppIndex) {
	a := x.to(id, "rekey")
	a.Accounts = []basics.Address{x.addrs[xgovSigner]}
	x.must("setup.rekey", a)
	x.rekeyed[id.Address()] = xgovSigner
}

func (x *xgovWorld) to(id basics.AppIndex, name string, args ...[]byte) tx.Transaction {
	a := x.app(xgovOwner, hexOf(name), args...)
	a.ApplicationID, a.Fee.Raw = id, 3000
	return a
}

func (x *xgovWorld) set(id basics.AppIndex, key string, value any) {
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

func (x *xgovWorld) answers(id basics.AppIndex, signature string, with []byte) {
	x.t.Helper()
	x.set(id, string(unhex(method(signature))), slices.Concat([]byte{}, with))
}

func putAll(state map[string]any) string {
	init := ""
	for _, k := range slices.Sorted(maps.Keys(state)) {
		switch v := state[k].(type) {
		case []byte:
			init += setGlobal(k, tealBytes(v))
		case uint64:
			init += setGlobal(k, fmt.Sprint("int ", v))
		case string: // TEAL
			init += setGlobal(k, v)
		}
	}
	return init
}

func dynamic(b []byte) []byte { return append([]byte{byte(len(b) >> 8), byte(len(b))}, b...) }

// childless is what a group shows except for programs, which differ.
func childless(t *testing.T, a record) (shown struct {
	Outcome string
	Fees    uint64
	Writes  []string
	Effects [][]byte
}) {
	t.Helper()
	shown.Outcome, shown.Fees = a.Result.Outcome, a.Result.Fees
	for _, w := range a.Result.Writes {
		if !slices.ContainsFunc([]string{"sc_vot", "sc_rep", "poolTemplateApprovalBytes"}, func(box string) bool { return strings.Contains(w, fmt.Sprintf("/%x/", box)) }) {
			shown.Writes = append(shown.Writes, w)
		}
	}
	var blank func(d *tx.ApplyData)
	blank = func(d *tx.ApplyData) {
		for i := range d.EvalDelta.InnerTxns {
			inner := &d.EvalDelta.InnerTxns[i]
			inner.Txn.ApprovalProgram, inner.Txn.ClearStateProgram = nil, nil
			blank(&inner.ApplyData)
		}
	}
	for _, raw := range a.Result.Effects {
		var d tx.ApplyData
		check(t, protocol.Decode(raw, &d))
		blank(&d)
		shown.Effects = append(shown.Effects, protocol.Encode(&d))
	}
	return shown
}

// amend adds a block that no protocol run would produce: later than allowed or
// with other contents of boxes.
func (w *world) amend(change func(b *bookkeeping.Block, d *ledgercore.StateDelta)) {
	w.t.Helper()
	tick := w.pay(9, 0)
	tick.Receiver = w.addrs[9]
	res, e := w.simulate(w.sign([]tx.Transaction{tick}))
	check(w.t, e)
	b, d := res.Block.Block(), res.Block.Delta()
	change(&b, &d)
	check(w.t, w.l.AddValidatedBlock(ledgercore.MakeValidatedBlock(b, d), agreement.Certificate{}))
}

func (w *world) jump(seconds uint64) {
	w.t.Helper()
	w.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp += int64(seconds) })
}

func mulDiv(a, b, c uint64) uint64 {
	high, low := bits.Mul64(a, b)
	q, _ := bits.Div64(high, low, c)
	return q
}
