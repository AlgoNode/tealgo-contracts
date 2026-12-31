//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// The contracts that pay an executor for the delivery of an NTT transfer.
const (
	nttExecutorDigest      = "d8a26462ebf1c53590c398d9ba4984cf6253ea408ccb8eef3b64f42a40ed87b6"
	nttTokenExecutorDigest = "a770aec8bda79b28488e03a3b63aef0270b5315d304c8c57009f1c819752f8c6"
	nttEmptyClear          = "ed90f0d2da1f1d1abd773c45230651a292a90edbc12a7bf859a493a12a640ce7"

	nttxCreate  = "create(uint16,uint64)void"
	nttxAccept  = "whitelist_token_for_payment(uint64)void"
	nttxCall    = "transfer(axfer,appl,pay,axfer,uint64,(address,byte[],byte[]),(uint16,address))void"
	nttxCall2   = "transfer(axfer,appl,axfer,axfer,uint64,(address,byte[],byte[]),(uint16,address))void"
	nttxRequest = "request_execution(pay,uint16,byte[32],address,byte[],byte[],byte[])void"
	nttxAsset   = "request_execution_with_token_payment(axfer,uint16,byte[32],address,byte[],byte[],byte[])void"
)

const (
	nttxUser     = 1
	nttxReferrer = 2
	nttxIssuer   = 3 // of both assets
	nttxStranger = 4
	nttxSigner   = 5 // signs for the executor
)

// nttSenders has one of the two contracts, a program that stands for the NTT
// manager and one for the executor.
type nttSenders struct {
	*world
	stands        *xgovWorld
	coins         bool // the executor takes an asset
	ntt, executor basics.AppIndex
	asset, coin   basics.AssetIndex
}

func newNttSenders(w *world, coins bool) *nttSenders {
	x := &nttSenders{world: w, stands: &xgovWorld{world: w}, coins: coins}
	w.rekeyed = map[basics.Address]int{}
	w.id = 1 // the first application created is not the tested one
	x.ntt, x.executor = x.stands.stand(w.addrs[0]), x.stands.stand(w.addrs[0])
	x.answer(nttTransfer, append([]byte(ok4), nttID(1)...))
	x.answer(nttTransferFull, append([]byte(ok4), nttID(2)...))
	x.answer(nttPeer, slices.Concat([]byte(ok4), nttContract(nttFar), []byte{6}))
	x.stands.answers(x.executor, nttxRequest, nil)
	x.stands.answers(x.executor, nttxAsset, nil)
	x.asset, x.coin = x.issues(), x.issues()
	x.stands.takeOver(x.executor)
	at := len(w.addrs) - 1 // the executor, the last one that stands for another
	x.must("setup.join", x.transfer(at, x.executor.Address(), x.coin, 0))
	w.id = 0
	return x
}

func (x *nttSenders) answer(signature string, with []byte) { x.stands.answers(x.ntt, signature, with) }

// issues makes an asset that some accounts have.
func (x *nttSenders) issues() basics.AssetIndex {
	x.t.Helper()
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = x.addrs[nttxIssuer], 1000
	who := x.addrs[nttxIssuer]
	a.AssetParams = basics.AssetParams{Total: math.MaxUint64, Decimals: 6, Manager: who, Freeze: who, Clawback: who}
	id := x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
	for _, i := range []int{nttxUser, nttxReferrer} {
		x.must("setup.join", x.transfer(i, x.addrs[i], id, 0))
	}
	x.must("setup.tokens", x.transfer(nttxIssuer, x.addrs[nttxUser], id, math.MaxUint64))
	return id
}

func (x *nttSenders) creates(chain []byte, executor uint64) tx.Transaction {
	return x.create(1, 2, 0, 0, method(nttxCreate), chain, word(executor))
}

func (x *nttSenders) accepts(from int, id basics.AssetIndex) tx.Transaction {
	a := x.app(from, method(nttxAccept), word(uint64(id)))
	a.Fee.Raw, a.ForeignAssets = 2000, []basics.AssetIndex{id}
	return a
}

// ready creates the contract. It takes coins if it can.
func (x *nttSenders) ready() {
	x.t.Helper()
	x.runAt(0, "create", x.creates(short(nttHere), uint64(x.executor)))
	x.joins()
}

// joins gives the contract its minimum balance, and the coin if it takes that.
func (x *nttSenders) joins() {
	x.t.Helper()
	x.must("setup.fund", x.pay(0, 200_000))
	if x.coins {
		x.good(x.accepts(nttxStranger, x.coin))
	}
}

func (x *nttSenders) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	return (&folks{world: x.world}).good(group...)
}

func (x *nttSenders) bad(group ...tx.Transaction) {
	x.t.Helper()
	(&folks{world: x.world}).bad(group...)
}

func nttxArgs(refund basics.Address, quote, relay string) []byte {
	return slices.Concat(refund[:], short(36), short(uint64(38+len(quote))), text(quote), text(relay))
}

func nttxFees(dbps uint64, to basics.Address) []byte { return append(short(dbps), to[:]...) }

// nttxFee is the part of the referrer, from 128 bits.
func nttxFee(amount, dbps uint64) uint64 {
	high, low := bits.Mul64(amount, dbps)
	fee, _ := bits.Div64(high, low, 100_000)
	return fee
}

func (x *nttSenders) signature() string {
	if x.coins {
		return nttxCall2
	}
	return nttxCall
}

// pays is the transaction that pays the executor.
func (x *nttSenders) pays(from int, amount uint64) tx.Transaction {
	if x.coins {
		return x.transfer(from, x.id.Address(), x.coin, amount)
	}
	return x.pay(from, amount)
}

// sends is a complete group: tokens to the token contract, the transfer, the
// payment of the executor, the part of the referrer and the call.
func (x *nttSenders) sends(amount, dbps, pay uint64) []tx.Transaction {
	fee := nttxFee(amount, dbps)
	sent := x.app(nttxUser, method(nttTransfer), word(amount-fee), short(nttFar), nttContract(77))
	sent.ApplicationID = x.ntt
	call := x.app(nttxUser, method(x.signature()), word(amount), nttxArgs(x.addrs[nttxUser], "a quote", "relay"), nttxFees(dbps, x.addrs[nttxReferrer]))
	call.Fee.Raw, call.ForeignApps, call.ForeignAssets = 4000, []basics.AppIndex{x.ntt, x.executor}, []basics.AssetIndex{x.coin}
	return []tx.Transaction{
		x.transfer(nttxUser, x.addrs[nttxUser], x.asset, amount-fee), sent, x.pays(nttxUser, pay),
		x.transfer(nttxUser, x.addrs[nttxReferrer], x.asset, fee), call,
	}
}

// with changes copies of the transactions and their arguments.
func nttxWith(group []tx.Transaction, change func(g []tx.Transaction)) []tx.Transaction {
	g := slices.Clone(group)
	for i := range g {
		g[i].ApplicationArgs = slices.Clone(g[i].ApplicationArgs)
	}
	change(g)
	return g
}

// payment changes who gets the payment for the executor, and adds to it. The
// node refuses a payment with fields of an asset before any program runs.
func (x *nttSenders) payment(t *tx.Transaction, to basics.Address, more uint64) {
	if x.coins {
		t.AssetReceiver, t.AssetAmount = to, t.AssetAmount+more
		return
	}
	t.Receiver, t.Amount.Raw = to, t.Amount.Raw+more
}

// requested checks the two inner groups of the last call.
func (x *nttSenders) requested(r simulation.TxnGroupResult, pay uint64, args ...[]byte) {
	x.t.Helper()
	inner := r.Txns[len(r.Txns)-1-len(x.after)].Txn.EvalDelta.InnerTxns
	if len(inner) != 3 {
		x.t.Fatalf("%s: group %d: %d inner transactions", x.arm, len(x.records), len(inner))
	}
	fee, peer, ask, name := inner[1].Txn, inner[0].Txn, inner[2].Txn, nttxRequest
	paid := fee.Amount.Raw == pay && fee.Receiver == x.executor.Address() && fee.Type == protocol.PaymentTx
	if x.coins {
		name = nttxAsset
		paid = fee.AssetAmount == pay && fee.AssetReceiver == x.executor.Address() && fee.XferAsset == x.coin
	}
	if !paid || peer.ApplicationID != x.ntt || !slices.EqualFunc(peer.ApplicationArgs, [][]byte{unhex(method(nttPeer)), args[0]}, bytes.Equal) ||
		ask.ApplicationID != x.executor || !slices.EqualFunc(ask.ApplicationArgs, append([][]byte{unhex(method(name))}, args...), bytes.Equal) {
		x.t.Fatalf("%s: group %d: inner transactions %+v", x.arm, len(x.records), inner)
	}
}

func (x *nttSenders) request(message []byte) []byte {
	return text(string(slices.Concat([]byte("ERN1"), short(nttHere), pad32(uint64(x.ntt)), message)))
}

func TestM1NttExecutor(t *testing.T) { nttSenderTest(t, "executor", nttExecutorDigest, false) }

func TestM1NttTokenExecutor(t *testing.T) {
	nttSenderTest(t, "tokenexecutor", nttTokenExecutorDigest, true)
}

func nttSenderTest(t *testing.T, contract, digest string, coins bool) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/"+contract+".csv", "ntt"+contract, "ntt"+contract, pair{audit(t, digest), audit(t, nttEmptyClear)})
	run := func(name string, body func(x *nttSenders)) {
		p.run(name, func(w *world) { body(newNttSenders(w, coins)) }, calm)
	}
	p.parallel(func() {
		run("life", func(x *nttSenders) {
			user, referrer := x.addrs[nttxUser], x.addrs[nttxReferrer]
			x.runAt(0, "create", x.creates(short(nttHere), uint64(x.executor)))
			name := "NttManagerWithExecutor-0.0.1"
			if coins {
				name = "NttManagerWithTokenPaymentExecutor-0.0.1"
			}
			state := map[string]basics.TealValue{"executor_version": s(name), "our_chain": s(string(short(nttHere))), "executor": u(uint64(x.executor))}
			x.holds(state)
			x.bad(x.sends(1_000_000, 0, 7000)...) // no minimum balance, or no coin
			if coins {
				x.bad(x.accepts(nttxUser, x.coin))
			}
			x.must("setup.fund", x.pay(0, 200_000))
			if coins {
				x.good(x.accepts(nttxUser, x.coin))
				if h, ok := x.account(x.id.Address()).Assets[x.coin]; !ok || h.Amount != 0 {
					x.t.Fatal(x.arm, "holding")
				}
				x.good(x.accepts(nttxUser, x.coin))
			}
			args := func(message []byte) [][]byte {
				return [][]byte{short(nttFar), nttContract(nttFar), user[:], text("a quote"), x.request(message), text("relay")}
			}
			// 0.25 percent of ten tokens is 25,000 units.
			before := x.account(referrer).Assets[x.asset].Amount
			x.requested(x.good(x.sends(10_000_000, 250, 7000)...), 7000, args(nttID(1))...)
			if got := x.account(referrer).Assets[x.asset].Amount - before; got != 25_000 {
				x.t.Fatal(x.arm, "referrer has", got)
			}
			x.requested(x.good(x.sends(10_000_000, 0, 0)...), 0, args(nttID(1))...)
			full := x.sends(10_000_000, 250, 9000)
			full[1].ApplicationArgs = append([][]byte{unhex(method(nttTransferFull))}, append(full[1].ApplicationArgs[1:], []byte{0}, []byte{0, 0})...)
			x.requested(x.good(full...), 9000, args(nttID(2))...)
			if a := x.account(x.id.Address()); a.MicroAlgos.Raw != 200_000 || a.Assets[x.coin].Amount != 0 {
				x.t.Fatalf("%s: the contract keeps %+v", x.arm, a)
			}
			x.holds(state)
		})

		// The deployed NTT manager and its token, which checks the tokens sent.
		p.run("manager", func(w *world) {
			m := newManagers(w, 6)
			ntt, pads := m.deploys()
			x := &nttSenders{world: w, stands: m.stands, coins: coins, ntt: ntt, asset: m.asset}
			w.rekeyed = map[basics.Address]int{}
			w.id = 1
			x.executor, x.coin = x.stands.stand(w.addrs[0]), x.issues()
			x.stands.answers(x.executor, nttxRequest, nil)
			x.stands.answers(x.executor, nttxAsset, nil)
			x.stands.takeOver(x.executor)
			x.must("setup.join", x.transfer(len(w.addrs)-1, x.executor.Address(), x.coin, 0))
			x.must("setup.join", x.transfer(nttxReferrer, x.addrs[nttxReferrer], x.asset, 0))
			w.id = 0
			x.ready()
			x.after = pads
			group := func(n, amount, dbps uint64) []tx.Transaction {
				g := x.sends(amount, dbps, 6000)
				tested := w.id
				w.id = x.ntt
				call := m.calls(nttxUser, nttTransfer, word(amount-nttxFee(amount, dbps)), short(nttFar), nttContract(77))
				w.id = tested
				call.ApplicationID, call.Boxes = x.ntt, []tx.BoxRef{{Name: []byte("outbound_queued_transfers_" + string(nttID(n)))}}
				g[1], g[0].AssetReceiver = call, m.token.Address()
				pay := x.pay(nttxUser, 5000)
				pay.Receiver = x.ntt.Address()
				return append([]tx.Transaction{pay}, g...)
			}
			for n, amount := range []uint64{1_000_000, 123_400_000, 5} {
				before := x.account(m.token.Address()).Assets[x.asset].Amount
				r := x.good(group(uint64(n+1), amount, 1000)...)
				x.requested(r, 6000, short(nttFar), nttContract(nttFar), x.addrs[nttxUser][:], text("a quote"), x.request(nttID(uint64(n+1))), text("relay"))
				if got := x.account(m.token.Address()).Assets[x.asset].Amount - before; got != amount-nttxFee(amount, 1000) {
					x.t.Fatal(x.arm, "token has", got)
				}
			}
			wrong := group(4, 1_000_000, 1000)
			wrong[5].ApplicationArgs[1] = word(1_000_001)
			x.bad(wrong...)
		}, calm)

		run("create", func(x *nttSenders) {
			again := func() {
				if x.id != 0 {
					x.earlier, x.id = append(x.earlier, x.id), 0
				}
			}
			good := x.creates(short(nttHere), uint64(x.executor))
			x.runAt(0, "good", good)
			for _, schema := range []basics.StateSchema{{}, {NumUint: 1}, {NumUint: 1, NumByteSlice: 1}, {NumByteSlice: 2}, {NumUint: 2, NumByteSlice: 3}} {
				again()
				a := good
				a.GlobalStateSchema = schema
				x.runAt(0, "schema", a)
			}
			for _, id := range []uint64{0, 1, math.MaxUint64} {
				again()
				x.runAt(0, "number", x.creates(short(math.MaxUint16), id))
			}
			x.tries(good, x.app(nttxUser, method(nttxCreate), short(nttHere), word(uint64(x.executor))))
			x.tries(good, x.app(nttxUser, "deadbeef"))
			x.tries(good, x.app(nttxUser, method(x.signature()), word(1), nttxArgs(x.addrs[1], "", ""), nttxFees(1, x.addrs[2])))
		})

		// Amounts and parts at every side of a unit, against 128 bits.
		run("parts", func(x *nttSenders) {
			x.ready()
			x.light = true
			for _, amount := range []uint64{0, 1, 99_999, 100_000, 100_001, 12_345_678_901, 1 << 62, math.MaxUint64} {
				for _, dbps := range []uint64{0, 1, 9999, 50_000, 65_535} {
					x.must("setup.back", x.transfer(nttxReferrer, x.addrs[nttxUser], x.asset, x.account(x.addrs[nttxReferrer]).Assets[x.asset].Amount))
					g := x.sends(amount, dbps, 1)
					x.good(g...)
					for _, by := range []uint64{1, math.MaxUint64} {
						if dbps > 0 && amount < 1<<62 && g[3].AssetAmount+by < 1<<62 {
							x.must("setup.back", x.transfer(nttxReferrer, x.addrs[nttxUser], x.asset, x.account(x.addrs[nttxReferrer]).Assets[x.asset].Amount))
							x.bad(nttxWith(g, func(g []tx.Transaction) { g[3].AssetAmount += by })...)
						}
						x.bad(nttxWith(g, func(g []tx.Transaction) { g[1].ApplicationArgs[1] = word(amount - g[3].AssetAmount + by) })...)
					}
				}
			}
		})

		// Each transaction in front of the call.
		run("group", func(x *nttSenders) {
			x.ready()
			g := x.sends(1_000_000, 100, 500)
			call := g[4:]
			for n := range 4 {
				x.bad(g[n+1:]...)
				x.bad(append(slices.Clone(g[:n]), slices.Clone(g[n+1:])...)...)
			}
			kinds := []tx.Transaction{x.pay(nttxUser, 1), x.transfer(nttxUser, x.id.Address(), x.coin, 1), x.app(nttxUser, method(nttTransfer)), {Type: protocol.KeyRegistrationTx}}
			kinds[2].ApplicationID = x.ntt
			kinds[3].Sender, kinds[3].Fee.Raw = x.addrs[nttxUser], 1000
			for at := range 4 {
				for _, k := range kinds {
					x.step(nttxWith(g, func(g []tx.Transaction) { g[at] = k })...)
				}
			}
			x.good(append([]tx.Transaction{x.pay(0, 1)}, g...)...)
			x.bad(append(slices.Clone(g), x.pay(0, 1), call[0])...)
			for _, change := range []func(g []tx.Transaction){
				func(g []tx.Transaction) { g[2].Sender = x.addrs[0] },
				func(g []tx.Transaction) { g[4].Sender = x.addrs[0] },
				func(g []tx.Transaction) { g[2].Sender, g[4].Sender = x.addrs[nttxIssuer], x.addrs[nttxIssuer] },
				func(g []tx.Transaction) { x.payment(&g[2], x.addrs[nttxUser], 0) },
				func(g []tx.Transaction) { x.payment(&g[2], x.id.Address(), 1) },
				func(g []tx.Transaction) { g[3].XferAsset = x.coin },
				func(g []tx.Transaction) { g[0].XferAsset = x.coin },
				func(g []tx.Transaction) { g[0].XferAsset, g[3].XferAsset = x.coin, x.coin },
				func(g []tx.Transaction) { g[3].Sender = x.addrs[nttxReferrer] },
				func(g []tx.Transaction) { g[0].Sender, g[0].AssetReceiver = x.addrs[nttxIssuer], x.addrs[nttxUser] },
				func(g []tx.Transaction) { g[3].AssetReceiver = x.addrs[nttxUser] },
				func(g []tx.Transaction) { g[4].ApplicationArgs[3] = nttxFees(100, x.addrs[nttxUser]) },
				func(g []tx.Transaction) { g[4].ApplicationArgs[3] = nttxFees(101, x.addrs[nttxReferrer]) },
				func(g []tx.Transaction) { g[4].ApplicationArgs[1] = word(2_000_000) },
				func(g []tx.Transaction) { g[1].Sender = x.addrs[nttxStranger] },
			} {
				x.step(nttxWith(g, change)...)
			}
			if x.coins { // another asset, which the contract does not have
				x.bad(nttxWith(g, func(g []tx.Transaction) { g[2].XferAsset = x.asset })...)
				x.must("setup.fund", x.pay(0, 100_000))
				x.good(x.accepts(nttxUser, x.asset))
				x.bad(nttxWith(g, func(g []tx.Transaction) { g[2].XferAsset = x.asset })...) // nor does the executor
			}
		})

		// What the transfer in front of the call can look like.
		run("transfer", func(x *nttSenders) {
			x.ready()
			g := x.sends(1_000_000, 100, 500)
			joined := x.app(nttxUser, "", nil)
			joined.ApplicationID, joined.OnCompletion = x.ntt, tx.OptInOC
			x.must("setup.opt-in", joined)
			for _, oc := range []tx.OnCompletion{tx.CloseOutOC, tx.ClearStateOC, tx.OptInOC, tx.DeleteApplicationOC} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[1].OnCompletion = oc })...)
			}
			x.answer(nttCompleteOut, append([]byte(ok4), nttID(1)...))
			for _, args := range [][][]byte{
				nil, {unhex(method(nttTransfer))}, {unhex(method(nttTransfer)), word(999_000)}, {unhex(method(nttTransferFull)), word(999_000)},
				{unhex(method(nttCompleteOut)), word(999_000), short(nttFar)}, {unhex(method(nttTransferFull)), word(999_000), short(nttFar)},
			} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[1].ApplicationArgs = args })...)
			}
			for _, chain := range [][]byte{nil, {2}, {0, 0, 2}, {1, 0, 0}, word(nttFar), word(math.MaxUint16), word(1 << 16), word(math.MaxUint64), append(word(0), 2)} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[1].ApplicationArgs[2] = chain })...)
			}
			for _, amount := range [][]byte{nil, {1}, unhex("0f3e58"), append(word(0), 2), append([]byte{0}, word(999_000)...), word(998_999)} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[1].ApplicationArgs[1] = amount })...)
			}
			for _, log := range [][]byte{nil, {1}, unhex("151f7c"), unhex("151f7c75"), unhex("151f7c76"), unhex("151f7c7501"), append([]byte{0}, ok4...),
				append([]byte(ok4), make([]byte, 31)...), append([]byte(ok4), make([]byte, 33)...), append([]byte(ok4), make([]byte, 100)...), nttID(1)} {
				x.answer(nttTransfer, log)
				x.step(g...)
			}
			// A transfer that creates an application has none that could answer.
			x.answer(nttTransfer, append([]byte(ok4), nttID(1)...))
			born := x.create(0, 0, 0, 0, method(nttTransfer), word(999_000), short(nttFar))
			born.ApprovalProgram, born.ClearStateProgram = teal(x.t, 11, "byte 0x151f7c7501\nlog\nint 1"), teal(x.t, 11, "int 1")
			x.bad(nttxWith(g, func(g []tx.Transaction) { g[1] = born })...)
		})

		// What the manager answers when it is asked for the peer.
		run("answers", func(x *nttSenders) {
			x.ready()
			g := x.sends(1_000_000, 100, 500)
			peer := slices.Concat(nttContract(9), []byte{3})
			for _, log := range [][]byte{nil, {1}, unhex("151f7c"), []byte(ok4), slices.Concat([]byte(ok4), peer), slices.Concat([]byte(ok4), peer[1:]),
				slices.Concat([]byte(ok4), peer, []byte{0}), slices.Concat(unhex("151f7c74"), peer), slices.Concat(unhex("151f7c74"), peer[1:]), peer} {
				x.answer(nttPeer, log)
				x.step(g...)
			}
			x.stands.set(x.ntt, string(unhex(method(nttPeer))), nil)
			x.bad(g...)
			x.answer(nttPeer, slices.Concat([]byte(ok4), peer))
			for _, name := range []string{nttxRequest, nttxAsset} {
				x.stands.set(x.executor, string(unhex(method(name))), nil)
			}
			x.bad(g...)
		})

		run("forms", func(x *nttSenders) {
			x.ready()
			g := x.sends(1_000_000, 100, 500)
			send := func(args ...[]byte) {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[4].ApplicationArgs = args })...)
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				x.step(nttxWith(g, func(g []tx.Transaction) {
					if g[4].OnCompletion = oc; oc == tx.UpdateApplicationOC {
						g[4].ApprovalProgram, g[4].ClearStateProgram = x.code.approval, x.code.clear
					}
				})...)
			}
			args := g[4].ApplicationArgs
			for i := range args {
				send(args[:i]...)
				for _, change := range [][]byte{nil, args[i][:len(args[i])-1], append(slices.Clone(args[i]), 0), args[i][1:]} {
					bad := slices.Clone(args)
					bad[i] = change
					send(bad...)
				}
			}
			send(append(slices.Clone(args), []byte("more"))...)
			send(unhex(method(nttxCreate)), short(nttHere), word(uint64(x.executor)))
			// Both texts empty, and every byte of the offsets and lengths changed.
			for _, quote := range []string{"", "quote"} {
				for _, relay := range []string{"", "r"} {
					good := nttxArgs(x.addrs[0], quote, relay)
					send(args[0], args[1], good, args[3])
					for i := 32; i < len(good); i++ {
						for _, by := range []byte{1, 2, 255, 128} {
							bad := slices.Clone(good)
							bad[i] += by
							send(args[0], args[1], bad, args[3])
						}
						send(args[0], args[1], good[:i], args[3])
					}
				}
			}
			// The calls to the executor have longer arguments than this one.
			for _, n := range []int{100, 1000, 1700, 1720, 1721, 1722, 1723, 1724, 1725, 1726, 1727, 1728, 1729, 1730, 1731, 1750, 1800, 1900, 1950} {
				for _, front := range []int{0, 1, n / 2, n} {
					send(args[0], args[1], nttxArgs(x.addrs[0], string(make([]byte, front)), string(make([]byte, n-front))), args[3])
				}
			}
			if !x.coins {
				x.step(x.accepts(nttxUser, x.coin))
				return
			}
			x.tries(x.creates(short(nttHere), 1), x.accepts(nttxUser, x.coin))
			x.bad(x.accepts(nttxUser, 0))
			x.bad(x.accepts(nttxUser, 999_999))
			x.bad(x.accepts(nttxUser, x.asset)) // no algo
			lacks := x.accepts(nttxUser, x.coin)
			lacks.ForeignAssets = nil
			x.bad(lacks)
			lacks = x.accepts(nttxUser, x.coin)
			lacks.Fee.Raw = 1999
			x.bad(lacks)
		})

		// Fees, references and executors that do not exist.
		run("references", func(x *nttSenders) {
			x.ready()
			g := x.sends(1_000_000, 100, 500)
			for _, fee := range []uint64{1000, 1999, 2000, 3999, 4000} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[4].Fee.Raw = fee })...)
			}
			for _, apps := range [][]basics.AppIndex{nil, {x.ntt}, {x.executor}} {
				x.step(nttxWith(g, func(g []tx.Transaction) { g[4].ForeignApps = apps })...)
			}
			x.step(nttxWith(g, func(g []tx.Transaction) { g[4].ForeignAssets = nil })...)
			for _, executor := range []uint64{0, 1, 999_999, uint64(x.ntt), math.MaxUint64} {
				x.earlier, x.id = append(x.earlier, x.id), 0
				x.runAt(0, "create", x.creates(short(nttHere), executor))
				x.joins()
				for _, named := range []bool{true, false} {
					x.step(nttxWith(x.sends(1_000_000, 100, 500), func(g []tx.Transaction) {
						if named {
							g[4].ForeignApps = append(g[4].ForeignApps, basics.AppIndex(executor))
						}
					})...)
				}
			}
		})

		// Values that no creation writes.
		run("stored", func(x *nttSenders) {
			for _, chain := range []any{nil, uint64(8), []byte{}, short(3), []byte("a longer name")} {
				for _, executor := range []any{uint64(x.executor), nil, []byte("text")} {
					if x.id != 0 {
						x.earlier, x.id = append(x.earlier, x.id), 0
					}
					state := map[string]any{"executor_version": []byte("x")}
					for k, v := range map[string]any{"our_chain": chain, "executor": executor} {
						if v != nil {
							state[k] = v
						}
					}
					x.install(putAll(state), 0, 0)
					x.joins()
					x.step(x.sends(1_000_000, 100, 500)...)
				}
			}
		})

		for seed := range uint64(3) {
			run("random-"+string(rune('0'+seed)), func(x *nttSenders) {
				x.ready()
				r := rand.New(rand.NewPCG(seed, 217))
				letters := func(n int) string {
					b := make([]byte, r.IntN(n))
					for i := range b {
						b[i] = byte(r.Uint32())
					}
					return string(b)
				}
				passed := 0
				for range 150 {
					amount := r.Uint64N(1 << (1 + r.UintN(40)))
					dbps, pay := r.Uint64N(1<<16), r.Uint64N(5000)
					chain, message := r.Uint64N(1<<16), []byte(letters(60))
					x.answer(nttTransfer, append([]byte(ok4), message...))
					contract := keccak([]byte(letters(9)))
					x.answer(nttPeer, slices.Concat([]byte(ok4), contract, []byte{byte(r.Uint32())}))
					g := x.sends(amount, dbps, pay)
					quote, relay, refund := letters(300), letters(200), x.addrs[r.IntN(6)]
					g[1].ApplicationArgs[2] = short(chain)
					g[4].ApplicationArgs[2] = nttxArgs(refund, quote, relay)
					if r.IntN(3) > 0 {
						x.requested(x.good(g...), pay, short(chain), contract, refund[:], text(quote), x.request(message), text(relay))
						passed++
						continue
					}
					at := r.IntN(5)
					if at < 4 {
						g[at].Sender = x.addrs[1+r.IntN(2)]
					}
					switch r.IntN(6) {
					case 0:
						g[3].AssetAmount += r.Uint64N(3)
					case 1:
						g[4].ApplicationArgs[1+r.IntN(3)][r.IntN(8)]++
					case 2:
						g[1].ApplicationArgs[1+r.IntN(2)][r.IntN(2)]++
					case 3:
						x.payment(&g[2], x.addrs[1], 0)
					case 4:
						g[4].Sender = x.addrs[r.IntN(3)]
					}
					x.step(g...)
				}
				if passed < 80 {
					x.t.Fatal("only", passed, "groups passed for certain")
				}
			})
		}
	})
	p.done()
}
