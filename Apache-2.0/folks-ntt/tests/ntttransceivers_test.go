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
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

// The contract that sends messages through several transceivers.
const (
	nttCarrierDigest = "7db4b1367ef73e2bda3c095bda6302da7aa3a942e10cb79e5ef02a59eaaafe1a"

	nttCarrAdd        = "add_transceiver(uint64,uint64)void"
	nttCarrRemove     = "remove_transceiver(uint64,uint64)void"
	nttCarrPause      = "pause(uint64)void"
	nttCarrUnpause    = "unpause(uint64)void"
	nttCarrList       = "get_handler_transceivers(uint64)uint64[]"
	nttCarrReceive    = "attestation_received(" + nttReceived + ")void"
	nttCarrAttested   = "has_transceiver_attested(byte[32],uint64)bool"
	nttCarrAdmin      = "message_handler_admin_role(uint64)byte[16]"
	nttCarrPauser     = "message_handler_pauser_role(uint64)byte[16]"
	nttCarrUnpauser   = "message_handler_unpauser_role(uint64)byte[16]"
	nttCarrKnown      = "is_message_handler_known(uint64)bool"
	nttCarrPaused     = "is_message_handler_paused(uint64)bool"
	nttCarrConfigured = "is_transceiver_configured(uint64,uint64)bool"

	nttCarrPrice = "quote_delivery_price(" + nttSent + ",byte[])uint64"
	nttCarrSend  = "send_message(pay," + nttSent + ",byte[])void"
)

// nttCarrRelay passes a call on to the first foreign application. The second
// argument says what stands in front of it: nothing, a payment to the first
// foreign account, or a key registration. Any other call is one of a stand.
const nttCarrRelay = `txn NumAppArgs
bz stand
txna ApplicationArgs 0
byte "pass"
==
bz stand
itxn_begin
txna ApplicationArgs 1
len
bz relay_call
txna ApplicationArgs 1
len
int 8
==
bz relay_other
int pay
itxn_field TypeEnum
txna Accounts 1
itxn_field Receiver
txna ApplicationArgs 1
btoi
itxn_field Amount
b relay_next
relay_other:
int keyreg
itxn_field TypeEnum
relay_next:
int 0
itxn_field Fee
itxn_next
relay_call:
int appl
itxn_field TypeEnum
int 0
itxn_field Fee
txna Applications 1
itxn_field ApplicationID
int 2
store 0
relay_more:
load 0
txn NumAppArgs
<
bz relay_submit
load 0
txnas ApplicationArgs
itxn_field ApplicationArgs
load 0
int 1
+
store 0
b relay_more
relay_submit:
itxn_submit
int 1
return
stand:
`

func nttCarrRole(kind string, handler uint64) []byte {
	return keccak([]byte("MESSAGE_HANDLER_"+kind+"_"), word(handler))[:16]
}

// nttCarriers has applications that can be a handler or a transceiver.
type nttCarriers struct {
	*folks
	stands  *xgovWorld
	apps    []basics.AppIndex
	handler uint64 // the one that calls are about
	digest  []byte // the message that they are about
}

const (
	nttCarrHandler = 0 // places in apps
	nttCarrOther   = 1 // a second handler
	nttCarrFirst   = 2 // the first of the transceivers
)

func newNttCarriers(w *world, n int) *nttCarriers {
	x := &nttCarriers{folks: &folks{world: w}, stands: &xgovWorld{world: w}, digest: make([]byte, 32)}
	w.inside = map[int]bool{}
	w.id = 1 // the first application created is not the tested one
	for i := range nttCarrFirst + n {
		id := x.messenger()
		x.apps = append(x.apps, id)
		if i >= nttCarrFirst {
			x.answer(id, uint64(1000*i))
		}
	}
	x.handler = uint64(x.apps[nttCarrHandler])
	pay := x.pay(folksCreator, 50_000_000)
	pay.Receiver = basics.AppIndex(x.handler).Address()
	x.must("setup.fund", pay)
	w.id = 0
	return x
}

func (x *nttCarriers) messenger() basics.AppIndex {
	x.t.Helper()
	a := x.app(folksCreator, "")
	a.ApplicationID = 0
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, nttCarrRelay+xgovStand), teal(x.t, 11, "int 1")
	a.GlobalStateSchema = basics.StateSchema{NumUint: 4, NumByteSlice: 4}
	id := x.must("setup.messenger", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(folksCreator, 1_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// answer makes an application a transceiver with a price.
func (x *nttCarriers) answer(id basics.AppIndex, price uint64) {
	x.stands.answers(id, nttCarrPrice, append([]byte(ok4), word(price)...))
	x.stands.answers(id, nttCarrSend, nil)
}

func (x *nttCarriers) id2(i int) uint64 { return uint64(x.apps[nttCarrFirst+i]) }

// about sets the handler and the message, and with them the boxes and the
// applications that the calls behind each group make available.
func (x *nttCarriers) about(handler uint64, digest []byte) {
	x.handler, x.digest = handler, digest
	names := []string{"handler_transceivers_" + string(word(handler)), "handler_paused_" + string(word(handler)), "num_attestations_" + string(digest)}
	for _, id := range x.apps {
		names = append(names, "attestations_"+string(digest)+string(word(uint64(id))))
	}
	names = names[:min(len(names), 12)]
	for _, kind := range []string{"ADMIN", "PAUSER", "UNPAUSER"} {
		role := nttCarrRole(kind, handler)
		names = append(names, "role_"+string(role))
		for _, who := range x.addrs[:folksStranger+1] {
			names = append(names, folksHolder(role, who))
		}
	}
	x.after = nil
	for part := range slices.Chunk(names, 7) {
		a := x.app(folksStranger, "")
		a.ApplicationID, a.ForeignApps = x.apps[0], []basics.AppIndex{x.id}
		for _, name := range part {
			a.Boxes = append(a.Boxes, tx.BoxRef{Index: 1, Name: []byte(name)})
		}
		x.after = append(x.after, a)
	}
	for part := range slices.Chunk(x.apps[1:], 8) {
		a := x.app(folksStranger, "")
		a.ApplicationID, a.ForeignApps = x.apps[0], part
		x.after = append(x.after, a)
	}
	for _, name := range names {
		if !slices.Contains(x.boxes, name) {
			x.boxes = append(x.boxes, name)
		}
	}
}

func (x *nttCarriers) step(group ...tx.Transaction) bool {
	x.t.Helper()
	return x.send(group...).FailureMessage == ""
}

func (x *nttCarriers) send(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	return x.within(x.run(fmt.Sprintf("%04d", len(x.records)), append(group, x.after...)...))
}

func (x *nttCarriers) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.send(group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *nttCarriers) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// calls is a call of the tested contract by an account.
func (x *nttCarriers) calls(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 100_000
	if len(args) > 1 && len(args[0]) == 16 && len(args[1]) == 32 {
		a.Boxes = []tx.BoxRef{{Name: slices.Concat([]byte("address_roles_"), args[0], args[1])}, {Name: slices.Concat([]byte("role_"), args[0])}, {Name: []byte(folksHolder(args[0], x.addrs[from]))}, {Name: []byte(folksHolder(folksZeros, x.addrs[from]))}}
	}
	return a
}

// by is a call by an application. front is what stands before it.
func (x *nttCarriers) by(id basics.AppIndex, front []byte, signature string, args ...[]byte) tx.Transaction {
	a := x.app(folksStranger, "")
	a.ApplicationID, a.Fee.Raw = id, 200_000
	a.ApplicationArgs = append([][]byte{[]byte("pass"), front, unhex(method(signature))}, args...)
	a.Accounts, a.ForeignApps = []basics.Address{x.id.Address()}, []basics.AppIndex{x.id}
	return a
}

// says compares the logs of the tested contract in the last group, also if an
// application has called it.
func (x *nttCarriers) says(r simulation.TxnGroupResult, want ...[]byte) {
	x.t.Helper()
	d := r.Txns[len(r.Txns)-1-len(x.after)].Txn.EvalDelta
	if n := len(d.InnerTxns); len(d.Logs) == 0 && n > 0 {
		d = d.InnerTxns[n-1].EvalDelta
	}
	if !slices.EqualFunc(d.Logs, want, func(a string, b []byte) bool { return a == string(b) }) {
		x.t.Fatalf("%s: group %d logs %x, want %x", x.arm, len(x.records), d.Logs, want)
	}
}

// asks compares the one answer of a readonly method.
func (x *nttCarriers) asks(want []byte, signature string, args ...[]byte) {
	x.t.Helper()
	x.says(x.good(x.calls(folksStranger, signature, args...)), append([]byte(ok4), want...))
}

func (x *nttCarriers) opens() {
	x.t.Helper()
	a := x.create(1, 0, 0, 0, "")
	a.ExtraProgramPages = 1
	x.runAt(0, "create", a)
	x.must("setup.fund", x.pay(folksCreator, 100_000_000))
	x.about(x.handler, x.digest)
}

// ready has a handler whose admin is the boss, who may also pause, with the
// first n transceivers.
func (x *nttCarriers) ready(n int) {
	x.t.Helper()
	x.opens()
	x.joins(x.apps[nttCarrHandler], n)
}

func (x *nttCarriers) joins(id basics.AppIndex, n int) {
	x.t.Helper()
	h, boss := uint64(id), x.addrs[folksBoss][:]
	x.about(h, x.digest)
	x.good(x.by(id, nil, nttAdd, boss))
	x.good(x.calls(folksBoss, folksGrant, nttCarrRole("PAUSER", h), boss))
	x.good(x.calls(folksBoss, folksGrant, nttCarrRole("UNPAUSER", h), boss))
	for i := range n {
		x.good(x.calls(folksBoss, nttCarrAdd, word(h), word(x.id2(i))))
	}
}

// setList removes and adds transceivers until these are left, in this order.
func (x *nttCarriers) setList(want []uint64) {
	x.t.Helper()
	h := word(x.handler)
	box := x.box("handler_transceivers_" + string(h))[2:]
	for len(box) > 0 {
		x.good(x.calls(folksBoss, nttCarrRemove, h, box[len(box)-8:]))
		box = box[:len(box)-8]
	}
	for _, id := range want {
		x.good(x.calls(folksBoss, nttCarrAdd, h, word(id)))
	}
}

func nttCarrMessage(source uint64, payload []byte) []byte {
	return slices.Concat(nttID(1), nttContract(5), pad32(source), short(nttFar), nttContract(6), short(132), text(string(payload)))
}

func nttCarrReceived(id, handler uint64, payload []byte) []byte {
	return slices.Concat(nttID(id), nttContract(5), short(nttFar), nttContract(6), pad32(handler), short(132), text(string(payload)))
}

// nttCarrDigest leaves out the place of the payload, which is always the same.
func nttCarrDigest(message []byte) []byte { return keccak(message[:130], message[132:]) }

type nttCarrTold struct {
	id   uint64
	data string
}

func nttCarrTell(all ...nttCarrTold) []byte {
	var heads, tails []byte
	for _, one := range all {
		heads = append(heads, short(uint64(2*len(all)+len(tails)))...)
		tails = slices.Concat(tails, word(one.id), short(10), text(one.data))
	}
	return slices.Concat(short(uint64(len(all))), heads, tails)
}

func nttCarrIDs(ids ...uint64) []byte {
	all := short(uint64(len(ids)))
	for _, id := range ids {
		all = append(all, word(id)...)
	}
	return all
}

// sent checks the calls that brought a message to each transceiver.
func (x *nttCarriers) sent(r simulation.TxnGroupResult, message []byte, prices map[uint64]uint64, told map[uint64]string, ids ...uint64) {
	x.t.Helper()
	outer := r.Txns[len(r.Txns)-1-len(x.after)].Txn.EvalDelta.InnerTxns
	got := outer[len(outer)-1].EvalDelta.InnerTxns
	if len(got) != 3*len(ids) {
		x.t.Fatalf("%s: %d inner transactions", x.arm, len(got))
	}
	for i, id := range ids {
		ask, pay, send := got[3*i].Txn, got[3*i+1].Txn, got[3*i+2].Txn
		same := func(a tx.Transaction, signature string) bool {
			return uint64(a.ApplicationID) == id && slices.EqualFunc(a.ApplicationArgs, [][]byte{unhex(method(signature)), message, text(told[id])}, slices.Equal)
		}
		if !same(ask, nttCarrPrice) || !same(send, nttCarrSend) || pay.Amount.Raw != prices[id] || pay.Receiver != basics.AppIndex(id).Address() {
			x.t.Fatalf("%s: transceiver %d got %+v %+v %+v", x.arm, id, ask, pay, send)
		}
	}
}

func TestM1NttTransceivers(t *testing.T) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/transceivers.csv", "ntttransceivers", "ntttransceivers", pair{audit(t, nttCarrierDigest), audit(t, nttEmptyClear)})
	run := func(name string, n int, body func(x *nttCarriers)) {
		p.run(name, func(w *world) { body(newNttCarriers(w, n)) }, calm)
	}
	p.parallel(func() {
		run("life", 3, func(x *nttCarriers) {
			x.opens()
			x.holds(map[string]basics.TealValue{"max_transceivers": u(32)})
			h, boss, helper, zeros := x.handler, x.addrs[folksBoss], x.addrs[folksHelper], make([]byte, 16)
			admin, pauser, unpauser := nttCarrRole("ADMIN", h), nttCarrRole("PAUSER", h), nttCarrRole("UNPAUSER", h)
			no, yes := []byte{0}, []byte{0x80}
			x.asks(no, nttCarrKnown, word(h))
			x.bad(x.calls(folksBoss, nttAdd, boss[:]))
			from := x.apps[nttCarrHandler].Address()
			changed := func(role []byte) []byte {
				return folksEvent("RoleAdminChanged(byte[16],byte[16],byte[16])", role, zeros, admin)
			}
			x.says(x.good(x.by(x.apps[nttCarrHandler], nil, nttAdd, boss[:])),
				folksEvent("RoleGranted(byte[16],address,address)", admin, boss[:], from[:]), changed(admin), changed(pauser), changed(unpauser),
				folksEvent("MessageHandlerAdded(uint64,address)", word(h), boss[:]), append([]byte(ok4), 0x80))
			x.says(x.good(x.by(x.apps[nttCarrHandler], nil, nttAdd, helper[:])), append([]byte(ok4), 0))
			x.asks(yes, nttCarrKnown, word(h))
			x.asks(admin, nttCarrAdmin, word(h))
			x.asks(pauser, nttCarrPauser, word(h))
			x.asks(unpauser, nttCarrUnpauser, word(h))
			for _, role := range [][]byte{admin, pauser, unpauser} {
				x.asks(admin, folksAdminOf, role)
			}
			x.asks(yes, folksHas, admin, boss[:])
			x.asks(no, folksHas, admin, helper[:])
			x.asks(zeros, folksAdmin)

			// Transceivers.
			x.asks(nttCarrIDs(), nttCarrList, word(h))
			for i := range 3 {
				x.bad(x.calls(folksHelper, nttCarrAdd, word(h), word(x.id2(i))))
				x.says(x.good(x.calls(folksBoss, nttCarrAdd, word(h), word(x.id2(i)))), folksEvent("TransceiverAdded(uint64,uint64)", word(h), word(x.id2(i))))
				x.bad(x.calls(folksBoss, nttCarrAdd, word(h), word(x.id2(i))))
				x.asks(yes, nttCarrConfigured, word(h), word(x.id2(i)))
			}
			a, b, c := x.id2(0), x.id2(1), x.id2(2)
			x.asks(nttCarrIDs(a, b, c), nttCarrList, word(h))
			x.asks(no, nttCarrConfigured, word(h), word(77))

			// A message costs 2000 + 3000 + 4000.
			message := nttCarrMessage(h, []byte("a payload"))
			x.asks(word(9000), nttQuote, word(h), message, nttCarrTell())
			prices := map[uint64]uint64{a: 2000, b: 3000, c: 4000}
			told := nttCarrTell(nttCarrTold{a, "one"}, nttCarrTold{c, "three"})
			r := x.good(x.by(x.apps[nttCarrHandler], word(9000), nttSend, message, told))
			x.sent(r, message, prices, map[uint64]string{a: "one", c: "three"}, a, b, c)
			sent := func(id uint64) []byte {
				return folksEvent("MessageSent(uint64,uint64,byte[32])", word(h), word(id), nttID(1))
			}
			x.says(r, sent(a), sent(b), sent(c))
			x.bad(x.by(x.apps[nttCarrHandler], word(8999), nttSend, message, told))
			x.bad(x.by(x.apps[nttCarrHandler], word(9001), nttSend, message, told))
			x.bad(x.by(x.apps[nttCarrHandler], word(9000), nttSend, message, nttCarrTell(nttCarrTold{c, ""}, nttCarrTold{a, ""})))

			// Two of three have seen the message.
			came := nttCarrReceived(3, h, []byte("from far away"))
			digest := nttCarrDigest(came)
			x.about(h, digest)
			x.asks(digest, nttDigest, came)
			for i, id := range []uint64{b, a} {
				x.asks(word(uint64(i)), nttSeen, digest)
				x.asks(no, nttCarrAttested, digest, word(id))
				x.says(x.good(x.by(basics.AppIndex(id), nil, nttCarrReceive, came)),
					folksEvent("AttestationReceived(byte[32],uint16,byte[32],uint64,byte[32],uint64)", nttID(3), short(nttFar), nttContract(6), word(h), digest, word(uint64(i+1))))
				x.bad(x.by(basics.AppIndex(id), nil, nttCarrReceive, came))
				x.asks(yes, nttCarrAttested, digest, word(id))
			}
			x.asks(word(2), nttSeen, digest)
			x.bad(x.by(x.apps[nttCarrOther], nil, nttCarrReceive, came))

			// A break.
			x.bad(x.calls(folksBoss, nttCarrPause, word(h)))
			x.good(x.calls(folksBoss, folksGrant, pauser, helper[:]))
			x.good(x.calls(folksBoss, folksGrant, unpauser, boss[:]))
			x.bad(x.calls(folksBoss, nttCarrUnpause, word(h)))
			x.says(x.good(x.calls(folksHelper, nttCarrPause, word(h))), folksEvent("Paused(uint64,bool)", word(h), yes))
			x.asks(yes, nttCarrPaused, word(h))
			x.bad(x.calls(folksHelper, nttCarrPause, word(h)))
			x.bad(x.by(x.apps[nttCarrHandler], word(9000), nttSend, message, told))
			x.bad(x.by(basics.AppIndex(c), nil, nttCarrReceive, came))
			x.asks(word(9000), nttQuote, word(h), message, nttCarrTell())
			x.bad(x.calls(folksHelper, nttCarrUnpause, word(h)))
			x.says(x.good(x.calls(folksBoss, nttCarrUnpause, word(h))), folksEvent("Paused(uint64,bool)", word(h), no))
			x.asks(no, nttCarrPaused, word(h))
			x.good(x.by(basics.AppIndex(c), nil, nttCarrReceive, came))

			// The last one takes the place of the one that goes.
			x.bad(x.calls(folksHelper, nttCarrRemove, word(h), word(a)))
			x.says(x.good(x.calls(folksBoss, nttCarrRemove, word(h), word(a))), folksEvent("TransceiverRemoved(uint64,uint64)", word(h), word(a)))
			x.asks(nttCarrIDs(c, b), nttCarrList, word(h))
			x.bad(x.calls(folksBoss, nttCarrRemove, word(h), word(a)))
			x.bad(x.by(basics.AppIndex(a), nil, nttCarrReceive, came))
			x.good(x.calls(folksBoss, nttCarrRemove, word(h), word(b)))
			x.good(x.calls(folksBoss, nttCarrRemove, word(h), word(c)))
			x.asks(nttCarrIDs(), nttCarrList, word(h))
			x.bad(x.by(x.apps[nttCarrHandler], word(0), nttSend, message, nttCarrTell()))
			x.bad(x.calls(folksStranger, nttQuote, word(h), message, nttCarrTell()))
		})

		// The deployed NTT manager and its token send and receive with it.
		p.run("manager", func(w *world) {
			m := newManagers(w, 6)
			x := &nttCarriers{folks: &folks{world: w}, stands: m.stands, digest: make([]byte, 32)}
			w.inside, w.id = map[int]bool{}, 1
			x.apps = []basics.AppIndex{m.tm, x.messenger(), x.messenger(), x.messenger()}
			for i := range 2 {
				x.answer(x.apps[nttCarrFirst+i], uint64(1000*(i+1)))
			}
			w.id = 0
			x.opens()
			tested, pad := x.id, m.tm
			w.earlier = append(w.earlier, tested) // while the manager is in its place
			m.tm = tested
			manager, pads := m.deploysBy(pad, func(id basics.AppIndex) []tx.Transaction {
				w.id = tested
				x.about(uint64(id), x.digest)
				w.id = id
				return x.after
			})
			h, boss := uint64(manager), x.addrs[folksBoss][:]
			x.about(h, x.digest)
			x.asks([]byte{0x80}, folksHas, nttCarrRole("ADMIN", h), boss)
			x.good(x.calls(folksBoss, nttCarrAdd, word(h), word(x.id2(0))))
			x.good(x.calls(folksBoss, nttCarrAdd, word(h), word(x.id2(1))))
			call := func(from int, signature string, args ...[]byte) tx.Transaction {
				w.id = manager
				a := m.calls(from, signature, args...)
				w.id = tested
				a.Fee.Raw = 30_000
				return a
			}
			x.after = append(x.after, pads...)
			for _, fee := range []uint64{3000, 5000} {
				before := x.account(m.token.Address()).Assets[m.asset].Amount
				a := call(nttUser, nttTransferFull, word(1_000_000), short(nttFar), nttContract(77), flag(false), nttCarrTell(nttCarrTold{x.id2(1), "second"}))
				pay := x.pay(nttUser, fee)
				pay.Receiver = manager.Address()
				x.good(pay, x.transfer(nttUser, m.token.Address(), m.asset, 1_000_000), a)
				if got := x.account(m.token.Address()).Assets[m.asset].Amount - before; got != 1_000_000 {
					x.t.Fatal(x.arm, "token has", got)
				}
			}
			w.id = manager
			came := m.message(9, nttFar, nttPayload(6, 5000, x.addrs[nttUser][:], nttHere))
			w.id = tested
			digest := nttCarrDigest(came)
			x.about(h, digest)
			x.after = append(x.after, pads...)
			execute := call(folksStranger, nttApproved, digest)
			run := func(want byte) {
				if got := x.good(execute).Txns[0].Txn.EvalDelta.Logs; len(got) != 1 || got[0] != ok4+string([]byte{want}) {
					x.t.Fatalf("%s: approved %x", x.arm, got)
				}
			}
			run(0)
			x.good(x.by(basics.AppIndex(x.id2(0)), nil, nttCarrReceive, came))
			run(0)
			x.good(x.by(basics.AppIndex(x.id2(1)), nil, nttCarrReceive, came))
			run(0x80)
			w.id = manager
			last := m.executes(folksStranger, came)
			last.Boxes = []tx.BoxRef{{Name: []byte("messages_executed_" + string(digest))}, {Name: []byte("inbound_queued_transfers_" + string(digest))}}
			w.id = tested
			last.Fee.Raw = 30_000
			before := m.has(nttUser)
			x.good(last)
			if got := m.has(nttUser) - before; got != 5000 {
				x.t.Fatal(x.arm, "user got", got)
			}
		}, calm)

		run("forms", 2, func(x *nttCarriers) {
			bare := x.create(1, 0, 0, 0, "")
			bare.ExtraProgramPages = 1
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := bare
				a.OnCompletion = oc
				x.runAt(0, "bare", a)
			}
			small := bare
			small.GlobalStateSchema = basics.StateSchema{}
			x.runAt(0, "schema", small)
			x.ready(2)
			h, message, came := word(x.handler), nttCarrMessage(x.handler, []byte("pay")), nttCarrReceived(1, x.handler, []byte("load"))
			for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				a := x.app(folksBoss, "")
				if a.OnCompletion = oc; oc == tx.UpdateApplicationOC {
					a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
				}
				x.bad(a)
			}
			role, who := nttCarrRole("PAUSER", x.handler), x.addrs[folksHelper][:]
			tell := nttCarrTell(nttCarrTold{x.id2(0), "x"})
			for _, call := range []tx.Transaction{
				x.app(folksBoss, "deadbeef"), x.app(folksBoss, method(nttSend), message, tell), x.calls(folksBoss, nttAdd, who), x.calls(folksBoss, nttCarrReceive, came),
				x.calls(folksBoss, nttCarrPause, h), x.calls(folksBoss, nttCarrUnpause, h), x.calls(folksBoss, nttCarrAdd, h, word(5)), x.calls(folksBoss, nttCarrRemove, h, word(5)),
				x.calls(folksBoss, nttCarrList, h), x.calls(folksBoss, nttQuote, h, message, tell), x.calls(folksBoss, nttSeen, x.digest), x.calls(folksBoss, nttCarrAttested, x.digest, word(x.id2(0))),
				x.calls(folksBoss, nttDigest, came), x.calls(folksBoss, nttCarrAdmin, h), x.calls(folksBoss, nttCarrPauser, h), x.calls(folksBoss, nttCarrUnpauser, h),
				x.calls(folksBoss, nttCarrKnown, h), x.calls(folksBoss, nttCarrPaused, h), x.calls(folksBoss, nttCarrConfigured, h, word(x.id2(1))),
				x.calls(folksBoss, folksGrant, role, who), x.calls(folksBoss, folksHas, role, who), x.calls(folksBoss, folksRevoke, role, who),
				x.calls(folksBoss, folksRenounce, role), x.calls(folksBoss, folksAdmin), x.calls(folksBoss, folksAdminOf, role),
			} {
				x.tries(bare, call)
			}
			// The same for the methods that an application calls.
			for _, c := range []struct {
				id        basics.AppIndex
				front     []byte
				signature string
				args      [][]byte
			}{
				{x.apps[nttCarrHandler], word(5000), nttSend, [][]byte{message, tell}},
				{x.apps[nttCarrFirst], nil, nttCarrReceive, [][]byte{came}},
				{x.apps[nttCarrOther], nil, nttAdd, [][]byte{who}},
			} {
				for i := range c.args {
					x.step(x.by(c.id, c.front, c.signature, c.args[:i]...))
					for _, change := range [][]byte{nil, c.args[i][:len(c.args[i])-1], append(slices.Clone(c.args[i]), 0), c.args[i][1:]} {
						bad := slices.Clone(c.args)
						bad[i] = change
						x.step(x.by(c.id, c.front, c.signature, bad...))
					}
				}
			}
			for _, front := range [][]byte{nil, {1}, word(0), word(4999), word(5001)} {
				x.bad(x.by(x.apps[nttCarrHandler], front, nttSend, message, tell))
			}
			x.good(x.by(x.apps[nttCarrHandler], word(5000), nttSend, message, tell))
			away := x.by(x.apps[nttCarrHandler], word(5000), nttSend, message, tell)
			away.Accounts = []basics.Address{x.addrs[folksBoss]}
			x.bad(away)
		})

		// Every byte that says where something is.
		run("bytes", 2, func(x *nttCarriers) {
			x.ready(2)
			x.light = true
			h := word(x.handler)
			for _, payload := range []string{"", "a payload"} {
				message := nttCarrMessage(x.handler, []byte(payload))
				came := nttCarrReceived(1, x.handler, []byte(payload))
				for i := 128; i < len(message); i++ {
					for _, by := range []byte{1, 2, 128, 255} {
						bad, worse := slices.Clone(message), slices.Clone(came)
						bad[i] += by
						worse[i] += by
						x.step(x.calls(0, nttQuote, h, bad, nttCarrTell()))
						x.step(x.calls(0, nttDigest, worse))
						x.step(x.by(x.apps[nttCarrFirst], nil, nttCarrReceive, worse))
					}
					x.bad(x.calls(0, nttQuote, h, message[:i], nttCarrTell()))
					x.bad(x.by(x.apps[nttCarrFirst], nil, nttCarrReceive, came[:i]))
				}
			}
			for i := range 32 { // the handler is a number of eight bytes
				bad := nttCarrReceived(1, x.handler, nil)
				bad[98+i]++
				x.bad(x.by(x.apps[nttCarrFirst], nil, nttCarrReceive, bad))
				wrong := nttCarrMessage(x.handler, nil)
				wrong[64+i]++
				x.bad(x.by(x.apps[nttCarrHandler], word(5000), nttSend, wrong, nttCarrTell()))
			}
			message := nttCarrMessage(x.handler, []byte("p"))
			for _, told := range [][]byte{nttCarrTell(), nttCarrTell(nttCarrTold{x.id2(0), ""}), nttCarrTell(nttCarrTold{x.id2(0), "abc"}, nttCarrTold{x.id2(1), "de"})} {
				for i := range told {
					for _, by := range []byte{1, 2, 128, 255} {
						bad := slices.Clone(told)
						bad[i] += by
						x.step(x.calls(0, nttQuote, h, message, bad))
						x.step(x.by(x.apps[nttCarrHandler], word(5000), nttSend, message, bad))
					}
					x.step(x.calls(0, nttQuote, h, message, told[:i]))
				}
				x.good(x.by(x.apps[nttCarrHandler], word(5000), nttSend, message, told))
			}
		})

		// Lists up to the greatest length, which is 32.
		run("lists", 33, func(x *nttCarriers) {
			x.ready(0)
			h := word(x.handler)
			x.bad(x.calls(folksBoss, nttCarrRemove, h, word(5)))
			x.bad(x.calls(folksBoss, nttCarrAdd, word(x.handler+1), word(5)))
			x.bad(x.calls(folksBoss, nttCarrRemove, word(x.handler+1), word(5)))
			for i := range 32 {
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(x.id2(i))))
			}
			x.bad(x.calls(folksBoss, nttCarrAdd, h, word(x.id2(32))))
			x.bad(x.calls(folksBoss, nttCarrAdd, h, word(x.id2(31))))
			var all []uint64
			var told []nttCarrTold
			for i := range 32 {
				all = append(all, x.id2(i))
				told = append(told, nttCarrTold{x.id2(i), string(rune('a' + i%26))})
			}
			x.asks(nttCarrIDs(all...), nttCarrList, h)
			x.asks([]byte{0x80}, nttCarrConfigured, h, word(x.id2(31)))
			x.asks([]byte{0}, nttCarrConfigured, h, word(x.id2(32)))
			// Prices and messages for some lengths of the list.
			message := nttCarrMessage(x.handler, []byte("to all"))
			total := uint64(0)
			for n := range 33 {
				if n > 0 {
					total += uint64(1000 * (nttCarrFirst + n - 1))
				}
				if n != 1 && n != 19 && n != 20 && n != 32 {
					continue
				}
				x.setList(all[:n])
				for _, tell := range [][]byte{nttCarrTell(), nttCarrTell(told[:n]...), nttCarrTell(told[n-1])} {
					x.asks(word(total), nttQuote, h, message, tell)
					x.step(x.by(x.apps[nttCarrHandler], word(total), nttSend, message, tell))
				}
			}
			x.bad(x.by(x.apps[nttCarrHandler], word(total), nttSend, message, nttCarrTell(told[31], told[0])))
			for _, at := range []int{0, 30, 7, 28, 3, 0} { // the first, the last, and some between
				id := all[at]
				x.good(x.calls(folksBoss, nttCarrRemove, h, word(id)))
				last := all[len(all)-1]
				all = all[:len(all)-1]
				if at < len(all) {
					all[at] = last
				}
				x.asks(nttCarrIDs(all...), nttCarrList, h)
				x.bad(x.calls(folksBoss, nttCarrRemove, h, word(id)))
			}
			for len(all) > 0 {
				x.good(x.calls(folksBoss, nttCarrRemove, h, word(all[len(all)-1])))
				all = all[:len(all)-1]
			}
			x.asks(nttCarrIDs(), nttCarrList, h)
			for _, id := range []uint64{0, math.MaxUint64} { // no application needs to exist
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(id)))
				x.bad(x.calls(folksStranger, nttQuote, h, message, nttCarrTell()))
			}
		})

		// What a transceiver can answer, and what it can cost.
		run("answers", 2, func(x *nttCarriers) {
			x.ready(2)
			h, message := word(x.handler), nttCarrMessage(x.handler, []byte("m"))
			both := func(price uint64) {
				x.step(x.calls(0, nttQuote, h, message, nttCarrTell()))
				if price > 1<<40 { // no handler has as much
					price = 0
				}
				x.step(x.by(x.apps[nttCarrHandler], word(price), nttSend, message, nttCarrTell()))
			}
			for _, i := range []int{0, 1} {
				for _, log := range [][]byte{nil, {1}, unhex("151f7c"), []byte(ok4), slices.Concat([]byte(ok4), word(1)[1:]), slices.Concat([]byte(ok4), word(1), []byte{0}),
					slices.Concat(unhex("151f7c74"), word(1)), slices.Concat(unhex("151f7c74"), word(1)[1:]), word(1), slices.Concat([]byte(ok4), word(7))} {
					x.stands.answers(basics.AppIndex(x.id2(i)), nttCarrPrice, log)
					both(7 + 1000*uint64(3-i))
				}
				x.stands.set(basics.AppIndex(x.id2(i)), string(unhex(method(nttCarrPrice))), nil)
				both(0)
				x.answer(basics.AppIndex(x.id2(i)), 1000*uint64(2+i))
				x.stands.set(basics.AppIndex(x.id2(i)), string(unhex(method(nttCarrSend))), nil)
				both(5000)
				x.answer(basics.AppIndex(x.id2(i)), 1000*uint64(2+i))
			}
			for _, prices := range [][2]uint64{{0, 0}, {0, 1}, {math.MaxUint64, 0}, {math.MaxUint64, 1}, {1, math.MaxUint64}, {1 << 63, 1 << 63}, {1 << 62, 5}} {
				x.answer(basics.AppIndex(x.id2(0)), prices[0])
				x.answer(basics.AppIndex(x.id2(1)), prices[1])
				both(prices[0] + prices[1])
			}
			// Not enough fees for all calls.
			x.answer(basics.AppIndex(x.id2(0)), 0)
			x.answer(basics.AppIndex(x.id2(1)), 0)
			for _, fee := range []uint64{1000, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000} {
				a, b := x.calls(0, nttQuote, h, message, nttCarrTell()), x.by(x.apps[nttCarrHandler], word(0), nttSend, message, nttCarrTell())
				a.Fee.Raw, b.Fee.Raw = fee, fee+2000 // the handler makes two calls
				x.step(a)
				x.step(b)
			}
			// Applications that the call does not name, do not exist or call back.
			pads := x.after
			x.after = nil
			for _, a := range pads {
				if len(a.Boxes) > 0 {
					x.after = append(x.after, a)
				}
			}
			both(0)
			x.after = pads
			for _, id := range []uint64{1_000_000, x.handler, uint64(x.id)} {
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(id)))
				both(0)
				for i := range x.after {
					if len(x.after[i].Boxes) == 0 {
						x.after = slices.Clone(pads)
						x.after[i].ForeignApps = append(slices.Clone(x.after[i].ForeignApps), basics.AppIndex(id))
						break
					}
				}
				both(0)
				x.after = pads
				x.good(x.calls(folksBoss, nttCarrRemove, h, word(id)))
			}
		})

		// Two handlers, each with its own roles, lists and breaks.
		run("roles", 2, func(x *nttCarriers) {
			x.ready(1)
			one, two := x.apps[nttCarrHandler], x.apps[nttCarrOther]
			boss, helper := x.addrs[folksBoss], x.addrs[folksHelper]
			x.about(uint64(two), x.digest)
			first := x.after
			x.good(x.by(two, nil, nttAdd, helper[:]))
			for _, from := range []int{folksCreator, folksBoss, folksHelper} {
				x.step(x.calls(from, nttCarrAdd, word(uint64(two)), word(x.id2(1))))
				x.step(x.calls(from, nttCarrRemove, word(uint64(two)), word(x.id2(1))))
				for _, kind := range []string{"ADMIN", "PAUSER", "UNPAUSER"} {
					role := nttCarrRole(kind, uint64(two))
					x.step(x.calls(from, folksGrant, role, boss[:]))
					x.step(x.calls(from, folksGrant, role, boss[:])) // again
					x.step(x.calls(from, folksRevoke, role, boss[:]))
					x.step(x.calls(from, folksRevoke, role, boss[:]))
				}
				x.bad(x.calls(from, folksGrant, folksZeros, boss[:]))
				x.bad(x.calls(from, folksGrant, folksUpgrade, boss[:]))
				x.step(x.calls(from, nttCarrPause, word(uint64(two))))
				x.step(x.calls(from, nttCarrUnpause, word(uint64(two))))
			}
			x.good(x.calls(folksHelper, folksGrant, nttCarrRole("ADMIN", uint64(two)), boss[:]))
			x.good(x.calls(folksHelper, folksRenounce, nttCarrRole("ADMIN", uint64(two))))
			x.good(x.calls(folksHelper, folksRenounce, nttCarrRole("ADMIN", uint64(two))))
			x.bad(x.calls(folksHelper, nttCarrAdd, word(uint64(two)), word(9)))
			x.good(x.calls(folksBoss, nttCarrAdd, word(uint64(two)), word(x.id2(0))))
			came := nttCarrReceived(1, uint64(two), nil)
			x.about(uint64(two), nttCarrDigest(came))
			x.good(x.calls(folksBoss, folksGrant, nttCarrRole("PAUSER", uint64(two)), boss[:]))
			x.good(x.calls(folksBoss, nttCarrPause, word(uint64(two))))
			x.bad(x.by(basics.AppIndex(x.id2(0)), nil, nttCarrReceive, came))
			x.about(uint64(one), nttCarrDigest(nttCarrReceived(1, uint64(one), nil)))
			x.good(x.by(basics.AppIndex(x.id2(0)), nil, nttCarrReceive, nttCarrReceived(1, uint64(one), nil)))
			// An account is no handler, and the message names the calling one.
			x.bad(x.pay(0, 2000), x.calls(0, nttSend, nttCarrMessage(uint64(one), nil), nttCarrTell()))
			x.bad(x.by(one, word(2000), nttSend, nttCarrMessage(uint64(two), nil), nttCarrTell()))
			x.about(uint64(two), x.digest)
			x.bad(x.by(two, word(2000), nttSend, nttCarrMessage(uint64(two), nil), nttCarrTell())) // paused
			x.good(x.calls(folksBoss, nttCarrRemove, word(uint64(two)), word(x.id2(0))))
			x.bad(x.by(two, word(2000), nttSend, nttCarrMessage(uint64(two), nil), nttCarrTell()))
			x.good(x.calls(folksBoss, folksGrant, nttCarrRole("UNPAUSER", uint64(two)), boss[:]))
			x.good(x.calls(folksBoss, nttCarrUnpause, word(uint64(two))))
			x.bad(x.by(two, word(2000), nttSend, nttCarrMessage(uint64(two), nil), nttCarrTell())) // no transceiver
			for _, id := range []uint64{x.id2(0), 123} {                                           // no handler
				x.about(id, x.digest)
				x.bad(x.by(basics.AppIndex(x.id2(0)), word(2000), nttSend, nttCarrMessage(x.id2(0), nil), nttCarrTell()))
				x.bad(x.by(basics.AppIndex(x.id2(0)), nil, nttCarrReceive, nttCarrReceived(1, id, nil)))
				x.bad(x.calls(0, nttQuote, word(id), nttCarrMessage(id, nil), nttCarrTell()))
				x.bad(x.calls(0, nttCarrList, word(id)))
				x.bad(x.calls(0, nttCarrConfigured, word(id), word(1)))
				x.bad(x.calls(folksBoss, nttCarrAdd, word(id), word(1)))
				x.bad(x.calls(folksBoss, nttCarrRemove, word(id), word(1)))
			}
			// Without the boxes that a call needs.
			x.after = first[:1]
			x.bad(x.by(one, word(2000), nttSend, nttCarrMessage(uint64(one), nil), nttCarrTell()))
			x.bad(x.by(basics.AppIndex(x.id2(0)), nil, nttCarrReceive, nttCarrReceived(1, uint64(one), nil)))
			x.bad(x.calls(folksBoss, nttCarrPause, word(uint64(one))))
		})

		// Values that no call writes.
		run("stored", 1, func(x *nttCarriers) {
			h, id := x.handler, x.id2(0)
			came := nttCarrReceived(1, h, nil)
			digest, boss := nttCarrDigest(came), x.addrs[folksBoss]
			for _, most := range []any{uint64(1), uint64(0), uint64(33), nil, []byte("text")} {
				for _, value := range []string{string(word(math.MaxUint64)), string(word(math.MaxUint64 - 1)), string(word(5))} {
					state := map[string]any{"other": uint64(1)}
					if most != nil {
						state["max_transceivers"] = most
					}
					x.after = nil
					x.seed(state, map[string]string{
						"handler_transceivers_" + string(word(h)):                 string(nttCarrIDs(id)),
						"handler_paused_" + string(word(h)):                       "\x00",
						folksHolder(nttCarrRole("ADMIN", h), boss):                "\x80",
						"num_attestations_" + string(digest):                      value,
						"attestations_" + string(digest) + string(word(h)):        "\x80",
						"attestations_" + string(nttID(1)) + string(word(1)):      "\x80",
						"role_" + string(nttCarrRole("ADMIN", h)):                 string(nttCarrRole("ADMIN", h)),
						"handler_transceivers_" + string(word(uint64(x.apps[1]))): string(nttCarrIDs(1, 1)),
					})
					x.about(h, digest)
					x.step(x.calls(folksBoss, nttCarrAdd, word(h), word(7)))
					x.step(x.calls(folksBoss, nttCarrAdd, word(h), word(8)))
					x.step(x.by(basics.AppIndex(id), nil, nttCarrReceive, came))
					x.asks(append([]byte(nil), x.box("num_attestations_"+string(digest))...), nttSeen, digest)
				}
			}
			// A mark that is false counts as none.
			x.after = nil
			x.seed(map[string]any{"max_transceivers": uint64(32)}, map[string]string{
				"handler_transceivers_" + string(word(h)):           string(nttCarrIDs(id)),
				"attestations_" + string(digest) + string(word(id)): "\x00",
			})
			x.about(h, digest)
			x.asks([]byte{0}, nttCarrAttested, digest, word(id))
			x.good(x.by(basics.AppIndex(id), nil, nttCarrReceive, came))
			x.asks([]byte{0x80}, nttCarrAttested, digest, word(id))
		})

		for seed := range uint64(3) {
			run("random-"+string(rune('0'+seed)), 6, func(x *nttCarriers) {
				r := rand.New(rand.NewPCG(seed, 218))
				x.ready(0)
				one, two := uint64(x.apps[nttCarrHandler]), uint64(x.apps[nttCarrOther])
				x.joins(x.apps[nttCarrOther], 1)
				lists := map[uint64][]uint64{one: nil, two: {x.id2(0)}}
				paused, seen, prices := map[uint64]bool{}, map[string]map[uint64]bool{}, map[uint64]uint64{}
				for i := range 6 {
					prices[x.id2(i)] = uint64(1000 * (nttCarrFirst + i))
				}
				for range 250 {
					h, id := []uint64{one, two}[r.IntN(2)], x.id2(r.IntN(6))
					list := lists[h]
					at := slices.Index(list, id)
					from := folksBoss
					if r.IntN(12) == 0 {
						from = folksHelper
					}
					expect := func(ok bool, group ...tx.Transaction) bool {
						x.t.Helper()
						if got := x.step(group...); got != ok {
							x.t.Fatalf("%s: group %d: %t, want %t", x.arm, len(x.records), got, ok)
						}
						return ok
					}
					x.about(h, x.digest)
					switch r.IntN(9) {
					case 0, 1:
						if expect(from == folksBoss && at < 0, x.calls(from, nttCarrAdd, word(h), word(id))) {
							lists[h] = append(slices.Clone(list), id)
						}
					case 2:
						if expect(from == folksBoss && at >= 0, x.calls(from, nttCarrRemove, word(h), word(id))) {
							list = slices.Clone(list)
							list[at] = list[len(list)-1]
							lists[h] = list[:len(list)-1]
						}
					case 3:
						if expect(from == folksBoss && !paused[h], x.calls(from, nttCarrPause, word(h))) {
							paused[h] = true
						}
					case 4:
						if expect(from == folksBoss && paused[h], x.calls(from, nttCarrUnpause, word(h))) {
							paused[h] = false
						}
					case 5, 6:
						message := nttCarrMessage(h, make([]byte, r.IntN(300)))
						var told []nttCarrTold
						data, total := map[uint64]string{}, uint64(0)
						for _, id := range list {
							total += prices[id]
							if r.IntN(2) == 0 {
								told = append(told, nttCarrTold{id, string(make([]byte, r.IntN(30)))})
								data[id] = told[len(told)-1].data
							}
						}
						ordered := true
						if len(told) > 1 && r.IntN(4) == 0 {
							told[0], told[1], ordered = told[1], told[0], false
						}
						x.step(x.calls(0, nttQuote, word(h), message, nttCarrTell(told...)))
						off := uint64(0)
						if r.IntN(6) == 0 {
							off = 1
						}
						a := x.by(basics.AppIndex(h), word(total+off), nttSend, message, nttCarrTell(told...))
						if ok := ordered && off == 0 && len(list) > 0 && !paused[h]; !ok {
							x.bad(a)
						} else {
							x.sent(x.good(a), message, prices, data, list...)
						}
					default:
						came := nttCarrReceived(r.Uint64N(6), h, make([]byte, r.IntN(3)))
						digest := nttCarrDigest(came)
						x.about(h, digest)
						marks := seen[string(digest)]
						if expect(at >= 0 && !paused[h] && !marks[id], x.by(basics.AppIndex(id), nil, nttCarrReceive, came)) {
							if marks == nil {
								marks = map[uint64]bool{}
								seen[string(digest)] = marks
							}
							marks[id] = true
						}
						x.asks(word(uint64(len(marks))), nttSeen, digest)
					}
					x.asks(nttCarrIDs(lists[h]...), nttCarrList, word(h))
				}
			})
		}
	})
	p.done()
}

// Calls that stand alone, with the budget of one call, as long as the original
// can pay for its walk through the list. A port that costs more would fail
// here. The other scenarios have calls to spare. A build without the optimizer
// costs more.
func TestM1NttTransceiversAlone(t *testing.T) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/transceivers.csv", "ntttransceivers", "ntttransceivers", pair{audit(t, nttCarrierDigest), audit(t, nttEmptyClear)})
	costs := map[string]int{}
	p.run("alone", func(w *world) {
		x := newNttCarriers(w, 6)
		x.ready(0)
		h, hand, admin := word(x.handler), x.apps[nttCarrHandler], nttCarrRole("ADMIN", x.handler)
		pads, list := x.after, "handler_transceivers_"+string(h)
		alone := func(a tx.Transaction) bool {
			x.after = nil
			defer func() { x.after = pads }()
			return x.step(a)
		}
		// most is the longest list for which 700 units are enough.
		asks := func(from int, signature string, id uint64, n, most int) bool {
			a := x.calls(from, signature, h, word(id))
			a.Boxes = []tx.BoxRef{{Name: []byte(list)}, {Name: []byte(folksHolder(admin, x.addrs[from]))}}
			if n > most {
				return x.step(a)
			}
			return alone(a)
		}
		must := func(ok bool) {
			if !ok {
				x.t.Fatalf("%s: group %d", x.arm, len(x.records))
			}
		}
		var all []uint64 // the list in its order
		for n := range 33 {
			next := uint64(n + 1)
			for _, at := range []int{0, n - 1} {
				if n == 0 {
					break
				}
				id := all[at]
				ask, again, gone := 32, 32, 32 // the first one is found at once
				if at > 0 {
					ask, again, gone = 28, 20, 16
				}
				must(asks(0, nttCarrConfigured, id, n, ask))
				must(!asks(folksBoss, nttCarrAdd, id, n, again))
				must(asks(folksBoss, nttCarrRemove, id, n, gone))
				all[at] = all[n-1]
				all[n-1] = id
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(id)))
			}
			must(asks(0, nttCarrConfigured, next, n, 28))
			if n == 28 {
				costs[w.arm] = x.records[len(x.records)-1].Cost
			}
			must(!asks(folksBoss, nttCarrRemove, next, n, 17))
			a := x.calls(0, nttCarrList, h)
			a.Boxes = []tx.BoxRef{{Name: []byte(list)}}
			must(alone(a))
			if n > 0 { // a message from the last of the list
				last, id := all[n-1], x.id2(0)
				x.good(x.calls(folksBoss, nttCarrRemove, h, word(last)))
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(id)))
				came := nttCarrReceived(uint64(100+n), x.handler, nil)
				digest := nttCarrDigest(came)
				b := x.by(basics.AppIndex(id), nil, nttCarrReceive, came)
				for _, name := range []string{list, "handler_paused_" + string(h), "num_attestations_" + string(digest), "attestations_" + string(digest) + string(word(id))} {
					b.Boxes = append(b.Boxes, tx.BoxRef{Index: 1, Name: []byte(name)})
				}
				must(alone(b))
				x.good(x.calls(folksBoss, nttCarrRemove, h, word(id)))
				x.good(x.calls(folksBoss, nttCarrAdd, h, word(last)))
			}
			must(asks(folksBoss, nttCarrAdd, next, n, 18) == (n < 32))
			all = append(all, next)
		}
		x.setList(nil)
		message := nttCarrMessage(x.handler, []byte("alone"))
		for n := range 5 {
			var ids []basics.AppIndex
			var told []nttCarrTold
			total := uint64(0)
			for i := range n + 1 {
				ids = append(ids, basics.AppIndex(x.id2(i)))
				told = append(told, nttCarrTold{x.id2(i), string(make([]byte, 100))})
				total += uint64(1000 * (nttCarrFirst + i))
			}
			x.good(x.calls(folksBoss, nttCarrAdd, h, word(x.id2(n))))
			a, b := x.calls(0, nttQuote, h, message, nttCarrTell(told...)), x.by(hand, word(total), nttSend, message, nttCarrTell(told...))
			a.ForeignApps, a.Boxes = ids, []tx.BoxRef{{Name: []byte(list)}}
			b.ForeignApps = append(b.ForeignApps, ids...)
			b.Boxes = []tx.BoxRef{{Index: 1, Name: []byte(list)}, {Index: 1, Name: []byte("handler_paused_" + string(h))}}
			must(alone(a))
			if n < 4 { // a fifth is one reference more than a transaction can have
				must(alone(b))
			}
		}
	}, calm)
	t.Logf("%d groups with calls that stand alone, peak cost %v. To look for an application that is not among 28: %v", p.groups, p.peak, costs)
}

// TestM1NttTransceiversMost counts the instructions that a call can have which
// brings its own budget and no more. The port must not take fewer than the
// original. The other calls of the group bring references only.
func TestM1NttTransceiversMost(t *testing.T) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/transceivers.csv", "ntttransceivers", "ntttransceivers", pair{audit(t, nttCarrierDigest), audit(t, nttEmptyClear)})
	kinds := []string{"price", "price for an application", "message of an application"}
	took := map[string]*[3]int{}
	p.run("most", func(w *world) {
		x := newNttCarriers(w, 32)
		x.ready(0)
		h, hand, message := word(x.handler), x.apps[nttCarrHandler], nttCarrMessage(x.handler, []byte("to all"))
		var most, ended [3]int
		var told []nttCarrTold
		total := uint64(0)
		for n := 1; n <= 32; n++ {
			x.good(x.calls(folksBoss, nttCarrAdd, h, word(x.id2(n-1))))
			told = append(told, nttCarrTold{x.id2(n - 1), "to one"})
			total += uint64(1000 * (nttCarrFirst + n - 1))
			for i, a := range []tx.Transaction{
				x.calls(0, nttQuote, h, message, nttCarrTell(told...)),
				x.by(hand, nil, nttQuote, h, message, nttCarrTell(told...)),
				x.by(hand, word(total), nttSend, message, nttCarrTell(told...)),
			} {
				e := x.standsAlone(append([]tx.Transaction{a}, x.after...)...)
				if e != nil && ended[i] == 0 {
					ended[i] = n
					x.t.Logf("%s: %s with %d instructions: %s", x.arm, kinds[i], n, e)
				} else if e == nil && ended[i] == 0 {
					most[i] = n
				}
				// Twenty events of 52 bytes are more than a program can log.
				if x.step(a) != (i < 2 || n < 20) {
					x.t.Fatalf("%s: %s with %d instructions", x.arm, kinds[i], n)
				}
			}
		}
		took[w.arm] = &most
	})
	for i, kind := range kinds {
		original, port := took["R2"][i], took["TealGo"][i]
		t.Logf("%s: the original takes %d instructions, the port %d", kind, original, port)
		if port < original {
			t.Errorf("%s: the port takes fewer", kind)
		}
	}
}
