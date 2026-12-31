//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	avm "github.com/algorand/go-algorand/data/transactions/logic"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	retiOwner = iota // of the validator, also creates everything
	retiManager
	retiAlice
	retiBob
	retiStranger
	retiPayee
	retiSigner = 9 // signs for the rekeyed registry
	retiSink   = 10
)

const (
	retiCreate   = "createApplication(uint64,uint64,uint64,uint64)void"
	retiInit     = "initStorage(pay)void"
	retiAdd      = "addStake(pay,address)uint64"
	retiRemove   = "removeStake(address,uint64)void"
	retiInfo     = "getStakerInfo(address)(address,uint64,uint64,uint64,uint64)"
	retiClaim    = "claimTokens()void"
	retiOffline  = "goOffline()void"
	retiPay      = "payTokenReward(address,uint64,uint64)void"
	retiVersion  = "updateAlgodVer(string)void"
	retiEpoch    = "epochBalanceUpdate()void"
	retiOnline   = "goOnline(pay,byte[],byte[],byte[],uint64,uint64,uint64)void"
	retiLink     = "linkToNFD(uint64,string)void"
	retiProxy    = "proxiedSetTokenPayoutRatio((uint64,uint64,uint64))(uint64[24],uint64)"
	askConfig    = "getValidatorConfig(uint64)(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64)"
	askState     = "getValidatorState(uint64)(uint16,uint64,uint64,uint64)"
	askOwners    = "getValidatorOwnerAndManager(uint64)(address,address)"
	askPool      = "getPoolAppId(uint64,uint64)uint64"
	askRatio     = "setTokenPayoutRatio(uint64)(uint64[24],uint64)"
	retiRemoved  = "stakeRemoved((uint64,uint64,uint64),address,uint64,uint64,bool)void"
	retiUpdated  = "stakeUpdatedViaRewards((uint64,uint64,uint64),uint64,uint64,uint64,uint64)void"
	retiMbr      = 100_000 + 2_500 + 400*(7+12_800)
	retiUnit     = 1_000_000 // one algo, or the least stake
	retiNFD      = 760937186
	retiBinRound = 30857
	most64       = math.MaxUint64
)

type retiConfig struct {
	manager, payee   int
	epoch, percent   uint32
	perPayout, stake uint64 // stake of the validator
	heldBack         uint64
	share            uint64 // of each pool in the tokens, in millionths
	noToken          bool
}

type retiSeat struct {
	slot                           int
	who                            int
	balance, rewarded, tokens, age uint64
}

type retiPool struct {
	*world
	registry, first basics.AppIndex // first is pool 1 when the tested pool is another
	asset           basics.AssetIndex
	set             retiConfig
	held            uint64           // tokens of the seeded pool
	earned          uint64           // algo beyond stake and minimum balance
	before          []tx.Transaction // calls in front that bring budget and references
	joined          bool
}

func (c retiConfig) answers(x *retiPool) map[string]string {
	info := make([]byte, 242)
	copy(info, word(7))
	copy(info[8:], x.addrs[retiOwner][:])
	copy(info[40:], x.addrs[c.manager][:])
	if !c.noToken {
		copy(info[153:], word(uint64(x.asset)))
	}
	copy(info[161:], word(c.perPayout))
	binary.BigEndian.PutUint32(info[169:], c.epoch)
	binary.BigEndian.PutUint32(info[173:], c.percent)
	copy(info[177:], x.addrs[c.payee][:])
	ratio := bytes.Repeat(word(c.share), 25)
	return map[string]string{
		askConfig: ok4 + string(info),
		askState:  ok4 + "\x00\x02" + string(word(3)) + string(word(c.stake)) + string(word(c.heldBack)),
		askOwners: ok4 + string(x.addrs[retiOwner][:]) + string(x.addrs[retiManager][:]),
		askPool:   ok4 + string(word(uint64(x.first))),
		askRatio:  ok4 + string(ratio),
	}
}

// newReti issues the reward token and starts the applications around the pool.
func newReti(w *world) *retiPool {
	w.t.Helper()
	x := &retiPool{world: w, set: retiConfig{manager: retiManager, payee: retiPayee, epoch: 1, percent: 50_000, perPayout: 1000, stake: 0, share: 500_000}}
	w.id = 1 // the first application created is not the pool
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw, issue.AssetParams.Total = w.addrs[0], 1000, most64
	group := []tx.Transaction{issue}
	for range 2 {
		a := w.app(0, "")
		a.ApplicationID, a.ExtraProgramPages = 0, 3
		p := answering(w.t, nil)
		a.ApprovalProgram, a.ClearStateProgram = p.approval, p.clear
		group = append(group, a)
	}
	r := w.must("setup.around", group...)
	x.asset = r.Txns[0].Txn.ApplyData.ConfigAsset
	x.registry, x.first = r.Txns[1].Txn.ApplyData.ApplicationID, r.Txns[2].Txn.ApplyData.ApplicationID
	w.addrs = append(w.addrs, x.registry.Address(), x.first.Address())
	w.rekeyed = map[basics.Address]int{x.registry.Address(): retiSigner}
	fund, seed := w.pay(0, 400_000_000_000), w.pay(0, 1_000_000)
	fund.Receiver, seed.Receiver = x.registry.Address(), x.first.Address()
	rekey, join := w.app(0, hexOf("rekey")), w.app(0, hexOf("opt"))
	rekey.ApplicationID, rekey.Accounts, rekey.Fee.Raw = x.registry, []basics.Address{w.addrs[retiSigner]}, 2000
	join.ApplicationID, join.ForeignAssets, join.Fee.Raw = x.first, []basics.AssetIndex{x.asset}, 2000
	w.must("setup.accounts", fund, seed, rekey, join, w.transfer(retiAlice, w.addrs[retiAlice], x.asset, 0), w.transfer(retiBob, w.addrs[retiBob], x.asset, 0),
		w.transfer(0, x.first.Address(), x.asset, 5000))
	x.tell(nil)
	w.id = 0
	return x
}

// tell installs the answers for the current settings, except where changed.
func (x *retiPool) tell(change map[string]string) {
	x.t.Helper()
	answers := x.set.answers(x)
	maps.Copy(answers, change)
	var group []tx.Transaction
	for id, a := range map[basics.AppIndex]map[string]string{x.registry: answers, x.first: {retiProxy: answers[askRatio]}} {
		if v, ok := change[retiProxy]; ok && id == x.first {
			a[retiProxy] = v
		}
		p, b := answering(x.t, a), x.app(0, "")
		b.ApplicationID, b.OnCompletion, b.ApprovalProgram, b.ClearStateProgram = id, tx.UpdateApplicationOC, p.approval, p.clear
		group = append(group, b)
	}
	slices.SortFunc(group, func(a, b tx.Transaction) int { return cmp.Compare(a.ApplicationID, b.ApplicationID) })
	x.must("setup.answers", group...)
}

// call pays for everything that a method can send. Without another reader the
// box takes seven references.
func (x *retiPool) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.ForeignApps = []basics.AppIndex{x.registry}
	a.Boxes = retiRefs(0)
	a.Fee.Raw = 300_000
	return a
}

func (x *retiPool) gas(n int) []tx.Transaction {
	var group []tx.Transaction
	for range n {
		group = append(group, x.app(retiStranger, method("gas()void")))
	}
	return group
}

// ready puts calls in front that supply budget and name what the pool uses.
func (x *retiPool) ready() {
	x.before = x.gas(13)
	x.before[0].Accounts = []basics.Address{x.addrs[x.set.manager], x.addrs[x.set.payee], x.addrs[retiSink], x.addrs[retiAlice]}
	x.before[0].ForeignApps = []basics.AppIndex{x.registry, x.first}
	x.before[0].ForeignAssets = []basics.AssetIndex{x.asset}
}

// next makes room for another tested application in the same world.
func (x *retiPool) next() {
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id = 0
}

func u128(n *big.Int) []byte { return n.FillBytes(make([]byte, 16)) }

// seed installs the program over stored values. Rows not mentioned are free.
func (x *retiPool) seed(change map[string]any, seats ...retiSeat) {
	x.t.Helper()
	box, total := make([]byte, 12800), uint64(0)
	for _, r := range seats {
		at := box[64*r.slot:]
		copy(at, x.addrs[r.who][:])
		for i, n := range []uint64{r.balance, r.rewarded, r.tokens, r.age} {
			copy(at[32+8*i:], word(n))
		}
		total += r.balance
	}
	state := map[string]any{"creatorApp": uint64(x.registry), "validatorId": 7, "poolId": 1, "numStakers": len(seats), "staked": total, "minEntryStake": retiUnit,
		"lastPayout": 0, "epochNumber": 0, "roundsPerDay": retiBinRound, "binRoundStart": 0, "rewardAccumulator": 0, "ewma": make([]byte, 16)}
	acc := new(big.Int).Mul(retiWord(total), retiWord(retiBinRound))
	state["stakeAccumulator"] = u128(acc)
	maps.Copy(state, change)
	var list []retiGlobal
	for _, k := range slices.Sorted(maps.Keys(state)) {
		list = append(list, retiGlobal{k, state[k]})
	}
	x.next()
	x.setup(retiGlobals(list...), 0, 3)
	var group []tx.Transaction
	for i := 0; i < len(box); i += 1920 {
		part := box[i:min(i+1920, len(box))]
		if i > 0 && len(bytes.Trim(part, "\x00")) == 0 {
			continue
		}
		a := x.app(0, "")
		a.ApplicationArgs = [][]byte{[]byte("stakers"), word(12800), word(uint64(i)), part}
		a.Boxes = retiRefs(0)
		group = append(group, a)
	}
	token := x.held != 0 || x.joined
	least := uint64(retiMbr)
	if token {
		least += 100_000
	}
	x.must("setup.fund", x.pay(0, least))
	x.must("setup.box", group...)
	if token {
		a := x.app(0, "01")
		a.ForeignAssets, a.Fee.Raw = []basics.AssetIndex{x.asset}, 2000
		x.must("setup.token", a, x.transfer(0, x.id.Address(), x.asset, x.held))
	}
	x.update()
	x.boxes = []string{"stakers"}
	staked := x.state()["staked"].Uint
	account := x.account(x.id.Address())
	want := account.MinBalance(config.Consensus[x.proto].BalanceRequirements()).Raw + staked + x.earned
	if want > account.MicroAlgos.Raw && want < 1<<53 {
		x.must("setup.balance", x.pay(0, want-account.MicroAlgos.Raw))
	}
	x.ready()
}

func (x *retiPool) from(a tx.Transaction) tx.Transaction {
	a.Sender = x.registry.Address()
	return a
}

func (x *retiPool) stake(who []byte, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.from(x.pay(0, amount)), x.from(x.call(0, retiAdd, who))}
}

func (x *retiPool) online(from int, fee uint64) []tx.Transaction {
	part := func(b byte, n int) []byte { return text(string(bytes.Repeat([]byte{b}, n))) }
	return []tx.Transaction{x.pay(from, fee), x.call(from, retiOnline, part(1, 32), part(2, 32), part(3, 64), word(1), word(1_000_000), word(1000))}
}

func (x *retiPool) row(slot int) []uint64 {
	b := x.box("stakers")[64*slot+32:]
	return []uint64{binary.BigEndian.Uint64(b), binary.BigEndian.Uint64(b[8:]), binary.BigEndian.Uint64(b[16:])}
}

func (x *retiPool) rows(want ...[]uint64) {
	x.t.Helper()
	for i, r := range want {
		if got := x.row(i); !slices.Equal(got, r) {
			x.t.Fatalf("%s: row %d holds %v, want %v", x.arm, i, got, r)
		}
	}
}

func (x *retiPool) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.do(group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *retiPool) logs(r simulation.TxnGroupResult, want string) {
	x.t.Helper()
	got := ""
	for _, a := range r.Txns {
		got += strings.Join(a.Txn.EvalDelta.Logs, "|")
	}
	if got != want {
		x.t.Fatalf("%s: logs %q, want %q", x.arm, got, want)
	}
}

func (x *retiPool) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.do(group...).FailureMessage == "" {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

// do runs a group and leaves the calls for more budget out of its record. How
// many a scan needs depends on its cost, so the port has other numbers there.
// Everything else has to stay equal. Such a call has no effect and no fee.
func (x *retiPool) do(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), slices.Concat(x.before, group)...)
	withoutSpares(x.world, r)
	return r
}

func withoutSpares(w *world, r simulation.TxnGroupResult) {
	w.t.Helper()
	b := &w.records[len(w.records)-1].Result
	b.Writes, b.Clear, b.Effects = nil, nil, nil
	path := []int(slices.Clone(b.FailedAt))
	for i, a := range r.Txns {
		effects := a.Txn
		if a.Trace != nil {
			var on []int // the rest of the failure's path, if it is in here
			if len(path) > 0 && path[0] == i {
				on = path[1:]
			}
			tr, n := spared(w.t, a.Trace, &effects, on)
			b.observeTrace(num(i), tr)
			asked, short := w.reserves(a.Trace)
			if r.FailureMessage == "" && n != short {
				w.t.Fatalf("%s: %d calls for budget, but %d times too little", w.arm, n, short)
			}
			if r.FailureMessage != "" {
				asked = slices.Compact(asked) // a scan may stop at another row
			}
			b.Writes = append(b.Writes, asked...)
		}
		b.Effects = append(b.Effects, protocol.Encode(&effects.ApplyData))
	}
	if len(path) > 0 {
		b.FailedAt = path
	}
}

// reserves lists what the program compares its budget with, and counts how often
// it had less. Both programs have to ask at the same places, whatever they have
// left there.
func (w *world) reserves(tr *simulation.TransactionTrace) (list []string, short int) {
	if tr.ApprovalProgramHash != crypto.Hash(w.code.approval) {
		return nil, 0
	}
	for i, op := range tr.ApprovalProgramTrace {
		if at := w.code.approval[op.PC:]; at[0] == 0x32 && avm.GlobalField(at[1]) == avm.OpcodeBudget && len(op.StackAdded) == 1 {
			least := tr.ApprovalProgramTrace[i+1].StackAdded[0].Uint
			if w.arm == "R2" || !slices.Contains(bookLater, least) {
				list = append(list, fmt.Sprint("reserve ", least))
			}
			if op.StackAdded[0].Uint < least {
				short++
			}
		}
	}
	return list, short
}

// spared returns a trace without the calls for budget and their number. It also
// takes them out of the transaction and out of the path of the failure.
func spared(t *testing.T, tr *simulation.TransactionTrace, stxn *tx.SignedTxnWithAD, on []int) (*simulation.TransactionTrace, int) {
	t.Helper()
	next, moved, dropped := *tr, map[int]int{}, 0
	next.InnerTraces = nil
	var kept []tx.SignedTxnWithAD
	inner := stxn.EvalDelta.InnerTxns
	at := -1
	if len(on) > 0 {
		at = on[0]
	}
	for i := range tr.InnerTraces {
		var own tx.SignedTxnWithAD
		if i < len(inner) {
			own = inner[i]
		}
		if slices.Contains(spares, tr.InnerTraces[i].ApprovalProgramHash) {
			a := own.Txn
			if i < len(inner) && (a.Fee.Raw != 0 || a.OnCompletion != tx.DeleteApplicationOC || a.ApplicationID != 0 || len(own.EvalDelta.Logs) != 0) {
				t.Fatal("a call for budget does more")
			}
			if i < at {
				on[0]--
			}
			dropped++
			continue
		}
		var deeper []int
		if i == at {
			deeper = on[1:]
		}
		sub, n := spared(t, &tr.InnerTraces[i], &own, deeper)
		dropped += n
		moved[i] = len(next.InnerTraces)
		next.InnerTraces = append(next.InnerTraces, *sub)
		if i < len(inner) {
			kept = append(kept, own)
		}
	}
	stxn.EvalDelta.InnerTxns = kept
	rename := func(ops []simulation.OpcodeTraceUnit) []simulation.OpcodeTraceUnit {
		ops = slices.Clone(ops)
		for i := range ops {
			var list []int
			for _, k := range ops[i].SpawnedInners {
				if n, ok := moved[k]; ok {
					list = append(list, n)
				}
			}
			ops[i].SpawnedInners = list
		}
		return ops
	}
	next.ApprovalProgramTrace, next.ClearStateProgramTrace = rename(tr.ApprovalProgramTrace), rename(tr.ClearStateProgramTrace)
	return &next, dropped
}

// until waits for the block before a round.
func (x *retiPool) until(round basics.Round) {
	x.t.Helper()
	for x.l.Latest()+1 < round {
		x.must("setup.wait", x.pay(0, 0))
	}
	if x.l.Latest()+1 != round {
		x.t.Fatalf("round %d has passed, now %d", round, x.l.Latest())
	}
}

// refuse sends the call against changed answers and restores them.
func (x *retiPool) refuse(change map[string]string, group ...tx.Transaction) {
	x.t.Helper()
	x.tell(change)
	x.bad(group...)
	x.tell(nil)
}

// without sends a group in which only the call itself names resources.
func (x *retiPool) without(group ...tx.Transaction) {
	x.t.Helper()
	was := x.before
	x.before = x.gas(4)
	x.bad(group...)
	x.before = was
}

// exact sends a call that makes n inner transactions with one microAlgo too
// little for each of them, and then with enough.
func (x *retiPool) exact(n uint64, group ...tx.Transaction) {
	x.t.Helper()
	for i := range n {
		x.bad(paying(1000*i+1999, group...)...)
	}
	x.good(paying(1000*n+1000, group...)...)
}

// blind takes the box or all applications away from the last call.
func blind(what string, group ...tx.Transaction) []tx.Transaction {
	group = slices.Clone(group)
	if what == "box" {
		group[len(group)-1].Boxes = nil
	} else {
		group[len(group)-1].ForeignApps = nil
	}
	return group
}

// malformed sends every number too long, every address too short or too long,
// every text without its length, and no arguments at all.
func (x *retiPool) malformed(at int, group ...tx.Transaction) {
	x.t.Helper()
	send := func(args [][]byte) {
		bad := slices.Clone(group)
		bad[at].ApplicationArgs = args
		x.bad(bad...)
	}
	args := group[at].ApplicationArgs
	send(args[:1])
	for i := 1; i < len(args); i++ {
		bad := slices.Clone(args)
		if len(args[i]) == 8 {
			bad[i] = make([]byte, 9)
		} else {
			bad[i] = []byte{1}
		}
		send(bad)
	}
}

// crowd fills all rows but one. Their stake counts from different rounds.
func crowd(free int) (seats []retiSeat) {
	for i := range 200 {
		if i != free {
			seats = append(seats, retiSeat{slot: i, who: retiPayee, balance: retiUnit, tokens: uint64(i), age: uint64(i % 60)})
		}
	}
	return seats
}

func retiScenarios(p *pilot) {
	born := func(w *world, args ...uint64) tx.Transaction {
		a := w.create(11, 3, 0, 0, method(retiCreate))
		a.ExtraProgramPages = 3
		for _, n := range args {
			a.ApplicationArgs = append(a.ApplicationArgs, word(n))
		}
		return a
	}

	// The life of a pool that the program itself created.
	p.run("life", func(w *world) {
		x := newReti(w)
		x.boxes = []string{"stakers"}
		first := uint64(w.l.Latest()) + 1
		w.runAt(0, "create", born(w, uint64(x.registry), 7, 1, retiUnit))
		if w.id == 0 {
			w.t.Fatal(w.arm, "not created: ", w.records[len(w.records)-1].Failure)
		}
		x.ready()
		held := func(want map[string]any) {
			x.t.Helper()
			got := x.state()
			for k, v := range want {
				if n, ok := v.(uint64); ok && got[k].Uint != n || !ok && got[k].Bytes != string(v.([]byte)) {
					x.t.Fatalf("%s: %s holds %v, want %v", x.arm, k, got[k], v)
				}
			}
		}
		held(map[string]any{"creatorApp": uint64(x.registry), "validatorId": uint64(7), "poolId": uint64(1), "minEntryStake": uint64(retiUnit), "lastPayout": first,
			"roundsPerDay": uint64(retiBinRound), "binRoundStart": uint64(0), "ewma": make([]byte, 16), "stakeAccumulator": make([]byte, 16)})
		alice, bob := x.addrs[retiAlice][:], x.addrs[retiBob][:]
		x.bad(x.stake(alice, 5*retiUnit)...)
		x.good(x.pay(retiOwner, retiMbr+100_000), x.call(retiOwner, retiInit))
		x.bad(x.pay(retiOwner, retiMbr+100_000), x.call(retiOwner, retiInit))
		x.good(x.transfer(0, x.id.Address(), x.asset, 10_000))
		x.good(x.stake(alice, 5*retiUnit)...)
		x.good(x.stake(bob, 3*retiUnit)...)
		since := uint64(x.l.Latest()) + 1 + 320
		x.logs(x.good(x.stake(alice, 1)...), ok4+string(word(since)))
		x.rows([]uint64{5*retiUnit + 1, 0, 0}, []uint64{3 * retiUnit, 0, 0}, []uint64{0, 0, 0})
		x.logs(x.good(x.call(retiStranger, retiInfo, alice)), ok4+string(alice)+string(word(5*retiUnit+1))+string(make([]byte, 16))+string(word(since)))
		x.good(x.call(retiManager, retiVersion, text("3.26.0 [stable]")))
		held(map[string]any{"algodVer": []byte("3.26.0 [stable]"), "numStakers": uint64(2), "staked": uint64(8*retiUnit + 1)})
		fee := config.Consensus[x.proto].Payouts.GoOnlineFee
		x.bad(x.online(retiManager, 0)...)
		x.good(x.online(retiManager, fee)...)
		if a := x.account(x.id.Address()); a.Status != basics.Online || !a.IncentiveEligible {
			x.t.Fatal(x.arm, "not online")
		}
		x.bad(x.online(retiOwner, fee)...) // now it is free
		x.good(x.online(retiOwner, 0)...)
		x.good(x.from(x.call(0, retiOffline)))
		x.good(x.call(retiOwner, retiOffline))
		// Nobody was here for a whole epoch, so tokens and algo stay.
		x.good(x.pay(retiOwner, 2*retiUnit), x.call(retiStranger, retiEpoch))
		held(map[string]any{"epochNumber": uint64(1), "lastPayout": uint64(x.l.Latest()), "staked": uint64(8*retiUnit + 1), "rewardAccumulator": uint64(0)})
		x.good(x.call(retiAlice, retiRemove, alice, word(4*retiUnit)))
		x.bad(x.call(retiAlice, retiRemove, alice, word(2)))
		x.good(x.call(retiAlice, retiClaim))
		x.good(x.call(retiManager, retiRemove, alice, word(0)))
		x.bad(x.call(retiAlice, retiRemove, alice, word(0)))
		x.good(x.stake(alice, retiUnit)...)
		x.rows([]uint64{retiUnit, 0, 0}, []uint64{3 * retiUnit, 0, 0})
		held(map[string]any{"numStakers": uint64(2), "staked": uint64(4 * retiUnit)})
		// The owner can remove a free row. That pays nothing and counts wrong.
		x.before[0].Accounts = []basics.Address{{}}
		x.good(x.call(retiOwner, retiRemove, make([]byte, 32), word(0)))
		held(map[string]any{"numStakers": uint64(1), "staked": uint64(4 * retiUnit)})
	})

	p.run("create", func(w *world) {
		all := []uint64{5, 7, 1, retiUnit}
		x := &retiPool{world: w}
		send := func(a tx.Transaction) {
			w.runAt(0, fmt.Sprintf("%04d", len(w.records)), a)
			x.next()
		}
		send(born(w))
		for i := range all {
			a := born(w, all...)
			a.ApplicationArgs[i+1] = make([]byte, 9)
			send(a)
		}
		for _, bad := range [][]uint64{{0, 1, 0, retiUnit}, {0, 0, 1, retiUnit}, {5, 0, 1, retiUnit}, {5, 7, 0, retiUnit}, {5, 7, 1, retiUnit - 1}, {0, 0, 0, 0}} {
			send(born(w, bad...))
		}
		a := born(w, all...)
		a.ApplicationArgs[0] = []byte("none")
		send(a)
		a.ApplicationArgs = nil
		send(a)
		for oc := range tx.OnCompletion(5) {
			a := born(w, all...)
			a.OnCompletion = oc + 1
			if oc+1 != tx.ClearStateOC && oc+1 != tx.UpdateApplicationOC {
				send(a)
			}
		}
		schemas := func() {
			for uints := range uint64(12) {
				for texts := range uint64(3) {
					a := born(w, all...)
					a.GlobalStateSchema.NumUint, a.GlobalStateSchema.NumByteSlice = uints, texts
					send(a)
				}
			}
		}
		schemas()
		a = born(w, all...)
		a.ApplicationArgs[1], a.ApplicationArgs[2] = []byte{5}, []byte{7} // numbers need no eight bytes
		send(a)
		send(born(w, 0, 0, 0, retiUnit)) // the template
		for w.l.Latest() < 11 {
			w.must("setup.wait", w.pay(0, 0))
		}
		// The block ten rounds before the last one is no longer available.
		w.rounds = 1000
		send(born(w, all...))
		w.rounds = 0
		schemas()
		w.runAt(0, "day", born(w, all...))
		if got := w.state()["roundsPerDay"].Uint; got != 3456 {
			w.t.Fatal(w.arm, "a day has", got)
		}
	})
	p.run("create-still", func(w *world) {
		for w.l.Latest() < 11 {
			w.must("setup.wait", w.pay(0, 0))
		}
		for uints := range uint64(12) {
			a := born(w, 5, 7, 1, retiUnit)
			a.GlobalStateSchema.NumUint = uints
			w.runAt(0, fmt.Sprintf("%04d", len(w.records)), a)
		}
		if got := w.state()["roundsPerDay"].Uint; got != retiBinRound {
			w.t.Fatal(w.arm, "a day has", got)
		}
	}, func(_ bookkeeping.GenesisBalances, b *bookkeeping.Block) { b.TimeStamp = 1 << 40 })

	p.run("forms", func(w *world) {
		x := newReti(w)
		x.joined, x.held = true, 100
		x.seed(nil, retiSeat{who: retiAlice, balance: 5 * retiUnit, tokens: 7})
		alice := x.addrs[retiAlice][:]
		calls := [][]tx.Transaction{
			{x.pay(0, 5), x.call(0, retiInit)}, x.stake(alice, retiUnit), {x.call(retiAlice, retiRemove, alice, word(1))}, {x.call(retiAlice, retiClaim)},
			{x.call(0, retiInfo, alice)}, {x.from(x.call(0, retiPay, alice, word(uint64(x.asset)), word(1)))}, {x.call(0, retiVersion, text("4"))}, {x.call(0, retiEpoch)},
			x.online(0, 2*retiUnit), {x.call(0, retiOffline)}, {x.call(0, retiLink, word(5), text("a.algo"))},
			{x.call(0, retiProxy, slices.Concat(word(7), word(2), word(uint64(x.first))))},
		}
		for _, c := range calls {
			at := len(c) - 1
			if len(c[at].ApplicationArgs) > 1 {
				x.malformed(at, c...)
			}
			if at == 1 {
				x.before = nil
				x.bad(c[1]) // first in the group
				x.ready()
				bad := slices.Clone(c)
				bad[0] = x.app(retiStranger, method("gas()void"))
				x.bad(bad...)
			}
			for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
				bad := slices.Clone(c)
				bad[at].OnCompletion = oc
				if oc == tx.UpdateApplicationOC {
					bad[at].ApprovalProgram, bad[at].ClearStateProgram = x.code.approval, x.code.clear
				}
				x.bad(bad...)
			}
		}
		x.bad(x.call(0, "deadbeef()void"))
		none := x.call(0, retiEpoch)
		none.ApplicationArgs = nil
		x.bad(none)
		// Nobody can be in, so nobody can leave. TestM1Clear runs the clear program.
		out := x.app(retiAlice, "")
		out.OnCompletion = tx.ClearStateOC
		x.bad(out)
	})

	p.run("init", func(w *world) {
		x := newReti(w)
		empty := func(change map[string]any) {
			x.next()
			state := map[string]any{"creatorApp": uint64(x.registry), "validatorId": 7, "poolId": 1}
			maps.Copy(state, change)
			var list []retiGlobal
			for _, k := range slices.Sorted(maps.Keys(state)) {
				list = append(list, retiGlobal{k, state[k]})
			}
			x.setup(retiGlobals(list...), 0, 3)
			x.update()
			x.boxes = []string{"stakers"}
			x.ready()
		}
		empty(nil)
		start := func(amount uint64) []tx.Transaction { return []tx.Transaction{x.pay(0, amount), x.call(0, retiInit)} }
		full := uint64(retiMbr + 100_000)
		x.without(blind("box", start(full)...)...)
		x.without(blind("apps", start(full)...)...)
		x.refuse(map[string]string{askConfig: "!"}, start(full)...)
		config := x.set.answers(x)[askConfig]
		for _, n := range []int{0, 3, 4 + 160} {
			x.refuse(map[string]string{askConfig: config[:n]}, start(full)...)
		}
		away := start(full)
		away[0].Receiver = x.addrs[0]
		x.bad(away...)
		x.bad(start(full - 1)...)
		x.bad(start(full + 1)...)
		small := start(full)
		small[1].Boxes = small[1].Boxes[:1] // not enough references to write so much
		x.without(small...)
		x.without(start(full)...) // names no asset
		x.asset += 99
		x.tell(nil)
		x.ready()
		x.bad(start(full)...) // no such asset
		x.asset -= 99
		x.set.noToken = true
		x.tell(nil)
		x.bad(start(full)...)
		x.good(start(retiMbr)...)
		x.set.noToken = false
		x.tell(nil)
		empty(map[string]any{"poolId": 2})
		x.bad(start(full)...)
		x.good(start(retiMbr)...)
		empty(nil)
		x.exact(2, start(full)...)
		if _, ok := x.account(x.id.Address()).Assets[x.asset]; !ok {
			x.t.Fatal(x.arm, "not joined")
		}
	})

	p.run("add", func(w *world) {
		x := newReti(w)
		alice, bob, carol := x.addrs[retiAlice][:], x.addrs[retiBob][:], x.addrs[retiStranger][:]
		mine := retiSeat{who: retiAlice, balance: 5 * retiUnit, rewarded: 3, tokens: 7, age: 2}
		x.seed(nil, mine)
		x.without(blind("box", x.stake(alice, retiUnit)...)...)
		x.without(blind("apps", x.stake(alice, retiUnit)...)...)
		x.bad(x.stake(make([]byte, 32), retiUnit)...)
		other := x.stake(alice, retiUnit)
		other[1].Sender = x.addrs[retiOwner]
		x.bad(other...)
		other = x.stake(alice, retiUnit)
		other[0].Sender = x.addrs[retiOwner]
		x.bad(other...)
		other = x.stake(alice, retiUnit)
		other[0].Receiver = x.addrs[retiOwner]
		x.bad(other...)
		x.bad(x.stake(bob, retiUnit-1)...)
		// Without budget for the scan and without the fee for more.
		was := x.before
		x.before = nil
		x.bad(paying(1000, x.stake(bob, retiUnit)...)...)
		x.before = was
		x.seed(map[string]any{"staked": uint64(most64 - 5)}, mine)
		x.bad(x.stake(alice, 6)...)
		x.seed(map[string]any{"stakeAccumulator": bytes.Repeat([]byte{255}, 16)}, mine)
		x.bad(x.stake(alice, 1)...)
		x.good(x.stake(alice, 0)...)
		huge := mine
		huge.balance = most64 - 5
		x.seed(map[string]any{"staked": 5 * retiUnit, "stakeAccumulator": make([]byte, 16)}, huge)
		x.bad(x.stake(alice, 6)...)
		x.good(x.stake(alice, 5)...)
		x.seed(map[string]any{"creatorApp": 4999}, mine) // not an application
		gone := x.stake(alice, retiUnit)
		gone[1].ForeignApps = []basics.AppIndex{4999}
		x.bad(gone...)
		offline := x.call(retiOwner, retiOffline)
		offline.ForeignApps = []basics.AppIndex{4999}
		x.bad(offline)
		tokens := x.call(retiOwner, retiPay, alice, word(uint64(x.asset)), word(1))
		tokens.ForeignApps = []basics.AppIndex{4999}
		x.bad(tokens)
		// The first free row is taken, but a later row of the same account wins.
		x.seed(nil, retiSeat{slot: 1, who: retiBob, balance: 9, age: 1}, retiSeat{slot: 3, who: retiAlice, balance: 4 * retiUnit})
		x.good(x.stake(alice, 1)...)
		x.rows([]uint64{0, 0, 0}, []uint64{9, 0, 0}, []uint64{0, 0, 0}, []uint64{4*retiUnit + 1, 0, 0})
		x.good(x.stake(carol, retiUnit)...)
		x.rows([]uint64{retiUnit, 0, 0}, []uint64{9, 0, 0})
	})

	p.run("full", func(w *world) {
		x := newReti(w)
		x.seed(nil, crowd(-1)...)
		x.bad(x.stake(x.addrs[retiAlice][:], retiUnit)...)
		x.bad(x.call(retiAlice, retiRemove, x.addrs[retiAlice][:], word(0)))
		x.bad(x.call(retiAlice, retiClaim))
		x.bad(x.call(retiAlice, retiInfo, x.addrs[retiAlice][:]))
	})
	p.run("last", func(w *world) {
		x := newReti(w)
		x.seed(map[string]any{"poolId": 2}, crowd(199)...)
		alice := x.addrs[retiAlice][:]
		x.good(x.stake(alice, 3*retiUnit)...)
		if got := x.row(199); got[0] != 3*retiUnit {
			x.t.Fatal(x.arm, "last row", got)
		}
		x.before = nil
		for _, group := range [][]tx.Transaction{
			{x.call(retiStranger, retiInfo, alice)}, x.stake(alice, 1), {x.call(retiAlice, retiRemove, alice, word(1))}, {x.call(retiAlice, retiClaim)},
		} {
			x.bad(paying(1000, group...)...)
			x.good(group...)
		}
		x.good(x.call(retiAlice, retiRemove, alice, word(0)))
	})

	p.run("remove", func(w *world) {
		x := newReti(w)
		alice := x.addrs[retiAlice][:]
		plain := retiSeat{who: retiAlice, balance: 5 * retiUnit, rewarded: 3, age: 2}
		x.seed(nil, plain)
		take := func(from int, n uint64) tx.Transaction { return x.call(from, retiRemove, alice, word(n)) }
		x.without(blind("box", take(retiAlice, 1))...)
		x.without(blind("apps", take(retiOwner, 1))...)
		x.bad(take(retiStranger, 1))
		answers := x.set.answers(x)
		for _, s := range []string{"!", "", answers[askOwners][:3], answers[askOwners][:4+31], answers[askOwners][:4+63]} {
			x.refuse(map[string]string{askOwners: s}, take(retiManager, 1))
		}
		x.bad(take(retiAlice, 5*retiUnit+1))
		x.bad(take(retiAlice, 4*retiUnit+1))
		x.without(take(retiOwner, retiUnit)) // the staker is not named
		x.without(blind("apps", take(retiAlice, retiUnit))...)
		x.bad(paying(1000, take(retiAlice, retiUnit))...)
		x.refuse(map[string]string{retiRemoved: "!"}, take(retiAlice, retiUnit))
		x.good(take(retiAlice, 4*retiUnit))
		x.good(take(retiAlice, 0))
		x.seed(map[string]any{"staked": 5}, plain)
		x.bad(take(retiAlice, 6))
		x.seed(map[string]any{"stakeAccumulator": u128(big.NewInt(5))}, plain)
		x.bad(take(retiAlice, retiUnit))
		x.seed(map[string]any{"numStakers": 0}, plain)
		x.bad(take(retiAlice, 0))

		owed := plain
		owed.tokens = 7
		x.held = 6
		x.seed(nil, owed)
		for _, get := range []tx.Transaction{take(retiAlice, retiUnit), x.call(retiAlice, retiClaim)} {
			x.bad(get) // six tokens are not enough
			x.without(blind("apps", get)...)
			x.without(get) // names no asset
			config := answers[askConfig]
			for _, s := range []string{"!", "", config[:3], config[:4+160]} {
				x.refuse(map[string]string{askConfig: s}, get)
			}
		}
		x.before[0].Accounts = nil
		x.bad(take(retiOwner, retiUnit)) // the staker is not named
		x.ready()
		x.held = 1000
		x.seed(nil, owed)
		x.without(blind("box", x.call(retiAlice, retiClaim))...)
		x.refuse(map[string]string{retiRemoved: "!"}, x.call(retiAlice, retiClaim))
		x.good(x.call(retiAlice, retiClaim))
		x.good(x.call(retiAlice, retiClaim)) // nothing left
		x.seed(nil, owed)
		x.good(take(retiManager, retiUnit))
		x.seed(nil, owed)
		x.good(take(retiAlice, 0))
		if got := x.account(x.addrs[retiAlice]).Assets[x.asset].Amount; got != 21 {
			x.t.Fatal(x.arm, "paid", got)
		}
		// Another pool only reports the tokens.
		x.held = 0
		x.seed(map[string]any{"poolId": 2}, owed)
		x.without(blind("apps", x.call(retiAlice, retiClaim))...)
		x.good(take(retiAlice, 1))
		x.seed(map[string]any{"poolId": 2}, owed)
		x.good(x.call(retiAlice, retiClaim))
		x.without(blind("box", x.call(retiAlice, retiInfo, alice))...)
	})

	p.run("rest", func(w *world) {
		x := newReti(w)
		x.joined, x.held = true, 50
		x.seed(nil, retiSeat{who: retiAlice, balance: retiUnit})
		alice, asset := x.addrs[retiAlice][:], word(uint64(x.asset))
		pay := func(token []byte, n uint64) tx.Transaction { return x.from(x.call(0, retiPay, alice, token, word(n))) }
		x.without(blind("apps", pay(asset, 1))...)
		x.bad(x.call(0, retiPay, alice, asset, word(1)))
		x.bad(pay(word(0), 1))
		x.without(pay(asset, 1))
		here := pay(asset, 1)
		here.ForeignAssets, here.Boxes = []basics.AssetIndex{x.asset}, nil
		x.without(here)
		x.bad(pay(asset, 51))
		x.good(pay(asset, 50))

		version := func(s string) tx.Transaction { return x.call(retiManager, retiVersion, text(s)) }
		x.bad(x.call(retiStranger, retiVersion, text("1")))
		x.bad(version(strings.Repeat("9", 121)))
		x.good(version(strings.Repeat("9", 120)))
		x.good(version(""))
		// Nobody checks the length in front.
		x.good(x.call(retiOwner, retiVersion, []byte("\xff\xff4.0")))

		x.without(blind("apps", x.call(0, retiOffline))...)
		x.bad(x.call(retiStranger, retiOffline))
		x.bad(paying(1000, x.from(x.call(0, retiOffline)))...)
		answers := x.set.answers(x)
		for _, s := range []string{"!", "", answers[askOwners][:3], answers[askOwners][:4+31], answers[askOwners][:4+63]} {
			x.refuse(map[string]string{askOwners: s}, x.call(retiManager, retiOffline))
		}
		without := x.call(retiManager, retiVersion, text("1"))
		x.without(blind("apps", without)...)

		fee := config.Consensus[x.proto].Payouts.GoOnlineFee
		x.bad(x.online(retiStranger, fee)...)
		for i, bad := range [][]byte{nil, text("vote"), text("selection"), text("proof"), nil, word(0)} {
			if bad != nil {
				g := x.online(retiManager, fee)
				g[1].ApplicationArgs[i] = bad
				x.bad(g...)
			}
		}
		away := x.online(retiManager, fee)
		away[0].Receiver = x.addrs[0]
		x.bad(away...)
		x.bad(x.online(retiManager, fee-1)...)
		x.good(x.online(retiManager, fee)...)

		x.bad(x.call(retiStranger, retiLink, word(5), text("a.algo")))
		x.bad(x.call(retiManager, retiLink, word(5), nil))
		link := x.call(retiManager, retiLink, word(uint64(x.first)), text("a.algo"))
		x.bad(link) // the registry of names is not named
		link.ForeignApps, link.Boxes = append(link.ForeignApps, retiNFD), nil
		x.bad(link) // and does not exist here
		link.ApplicationArgs[1] = word(4999)
		x.bad(link) // an unknown name

		key := func(of, pool uint64, id basics.AppIndex) tx.Transaction {
			a := x.call(0, retiProxy, slices.Concat(word(of), word(pool), word(uint64(id))))
			a.Sender = id.Address()
			return a
		}
		x.rekeyed[x.first.Address()] = retiSigner
		rekey := x.app(0, hexOf("rekey"))
		rekey.ApplicationID, rekey.Accounts, rekey.Fee.Raw = x.first, []basics.Address{x.addrs[retiSigner]}, 2000
		x.must("setup.rekey", rekey)
		fund := x.pay(0, 10_000_000)
		fund.Receiver = x.first.Address()
		x.must("setup.purse", fund)
		good := key(7, 2, x.first)
		x.bad(key(8, 2, x.first))
		x.bad(key(7, 1, x.first))
		x.bad(key(7, 2, x.registry))
		x.without(blind("apps", good)...)
		x.without(good) // the caller is not named
		notMine := good
		notMine.Sender = x.addrs[0]
		x.bad(notMine)
		for _, s := range []string{"!", "", ok4[:3], ok4 + "123456789"} {
			x.refuse(map[string]string{askPool: s}, good)
		}
		for _, s := range []string{"!", "", ok4[:3]} {
			x.refuse(map[string]string{askRatio: s}, good)
		}
		nobody := x.call(0, retiProxy, slices.Concat(word(7), word(2), word(4999)))
		nobody.ForeignApps = append(nobody.ForeignApps, 4999)
		nobody.Boxes = nil
		x.refuse(map[string]string{askPool: ok4 + string(word(4999))}, nobody)
		x.logs(x.good(good), answers[askRatio])
		x.seed(map[string]any{"poolId": 2}, retiSeat{who: retiAlice, balance: retiUnit})
		x.bad(key(7, 2, x.first))
		x.bad(pay(asset, 1))
	})

	// The pool pays for nothing itself.
	p.run("fees", func(w *world) {
		x := newReti(w)
		x.joined, x.held, x.earned = true, 5000, 3*retiUnit
		x.seed(nil, retiSeat{who: retiAlice, balance: 5 * retiUnit, tokens: 7})
		alice := x.addrs[retiAlice][:]
		x.exact(0, x.call(retiAlice, retiInfo, alice))
		x.exact(0, x.stake(alice, 1)...)
		x.exact(1, x.call(retiOwner, retiVersion, text("4")))
		x.exact(1, x.online(retiOwner, config.Consensus[x.proto].Payouts.GoOnlineFee)...)
		x.exact(2, x.online(retiOwner, 0)...)
		x.exact(2, x.call(retiOwner, retiOffline))
		x.exact(1, x.from(x.call(0, retiOffline)))
		x.exact(1, x.from(x.call(0, retiPay, alice, word(uint64(x.asset)), word(1))))
		x.set.manager = retiPoor
		x.tell(nil)
		x.ready()
		for i := range uint64(5) { // up to the scans, which need more
			x.bad(paying(1000*i+1999, x.call(retiStranger, retiEpoch))...)
		}
		x.exact(5, x.call(retiOwner, retiRemove, alice, word(1)))
		x.exact(3, x.call(retiOwner, retiRemove, alice, word(1))) // no tokens are left
	})

	// The registry of names has a fixed number, so the ledger starts there.
	p.run("name", func(w *world) {
		a := w.app(0, "")
		a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, teal(w.t, 11, "int 1"), teal(w.t, 11, "int 1")
		if id := w.must("setup.names", a).Txns[0].Txn.ApplyData.ApplicationID; id != retiNFD {
			w.t.Fatal("names have", id)
		}
		w.id = 0
		x := newReti(w)
		x.seed(nil)
		link := x.call(retiManager, retiLink, word(uint64(x.first)), text("a.algo"))
		link.ForeignApps, link.Boxes = append(link.ForeignApps, retiNFD), nil
		x.exact(2, link)
		r := x.good(link)
		in := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns
		self := x.id.Address()
		want := [][]byte{[]byte("verify_nfd_addr"), []byte("a.algo"), word(uint64(x.first)), self[:]}
		if got := in[len(in)-1].Txn; got.ApplicationID != retiNFD || fmt.Sprintf("%x", got.ApplicationArgs) != fmt.Sprintf("%x", want) || !slices.Equal(got.ForeignApps, []basics.AppIndex{x.first}) {
			x.t.Fatal(x.arm, "asks", got)
		}
	}, func(_ bookkeeping.GenesisBalances, b *bookkeeping.Block) { b.TxnCounter = retiNFD - 1 })

	retiBins(p)
	retiEpochs(p)
	retiRegistryLife(p)
}

// The end of a bin turns two sums into an average.
func retiBins(p *pilot) {
	for _, size := range []uint64{retiUnit, 300_000 * retiUnit, 300_000*retiUnit + 1} {
		p.run(fmt.Sprint("bin-", size), func(w *world) {
			x := newReti(w)
			row := retiSeat{who: retiAlice, balance: size}
			bin := func(length, start uint64, sum *big.Int, change map[string]any) {
				state := map[string]any{"roundsPerDay": length, "binRoundStart": start, "stakeAccumulator": u128(sum), "rewardAccumulator": 12345}
				maps.Copy(state, change)
				x.seed(state, row)
			}
			whole := new(big.Int).Mul(retiWord(size), retiWord(5))
			before := u128(big.NewInt(98765))
			alice := x.addrs[retiAlice][:]
			if size == retiUnit {
				bin(5, most64-4, whole, nil)
				x.bad(x.stake(alice, 1)...)
				// Not enough budget to start with, and no fee for more.
				bin(5, 0, whole, nil)
				was := x.before
				x.before = nil
				burn := x.app(0, hexOf("burn"), word(230))
				burn.ApplicationID = x.first
				x.bad(append([]tx.Transaction{burn}, paying(1000, x.stake(alice, 1)...)...)...)
				x.before = was
				bin(5, 0, whole, map[string]any{"ewma": before, "rewardAccumulator": uint64(most64)})
				x.good(x.stake(alice, 1)...)
				bin(5, 0, big.NewInt(4), nil) // no stake on average
				x.good(x.stake(alice, 1)...)
				// The last round of a bin and the first after it.
				bin(100, 0, whole, nil)
				x.until(99)
				x.good(x.stake(alice, 1)...)
				old := x.state()["binRoundStart"].Uint
				x.good(x.stake(alice, 1)...)
				if got := x.state(); old != 0 || got["roundsPerDay"].Uint != 3456 || got["rewardAccumulator"].Uint != 0 {
					x.t.Fatal(x.arm, "bin", old, got)
				}
				return
			}
			bin(5, 0, whole, nil)
			x.good(x.stake(alice, 1)...)
			bin(5, 0, whole, map[string]any{"ewma": before})
			x.good(x.call(retiAlice, retiRemove, alice, word(1)))
			bin(5, 0, new(big.Int).Add(whole, big.NewInt(4)), map[string]any{"ewma": before})
			x.good(x.stake(alice, 1)...)
			rate := new(big.Int).Div(big.NewInt(12345*1_000_000), retiWord(size))
			rate.Div(rate.Mul(rate, big.NewInt(365)), big.NewInt(100))
			weight := int64(10)
			if size > 300_000*retiUnit {
				weight = 90
			}
			want := big.NewInt(98765 * (100 - weight) / 100)
			want.Add(want, new(big.Int).Div(rate.Mul(rate, big.NewInt(weight)), big.NewInt(100)))
			if got := []byte(x.state()["ewma"].Bytes); !bytes.Equal(got, u128(want)) {
				x.t.Fatalf("%s: average %x, want %x", x.arm, got, u128(want))
			}
		})
	}
}

const retiPoor = 13      // the other pool has little money
const retiFirstScan = 10 // calls for budget that end in the second scan

// Epochs of ten rounds that begin at round 60. Rows from that round on
// came too late, rows from round 51 on get a part.
const retiBegin = 60

func retiEpochs(p *pilot) {
	settle := func(x *retiPool) tx.Transaction { return x.call(retiStranger, retiEpoch) }
	ready := func(w *world) *retiPool {
		x := newReti(w)
		x.set.epoch = 10
		x.earned = 3 * retiUnit
		x.tell(nil)
		return x
	}
	two := []retiSeat{{slot: 0, who: retiAlice, balance: 5 * retiUnit}, {slot: 2, who: retiBob, balance: 3 * retiUnit, rewarded: 5, tokens: 2, age: 50}}
	four := append(slices.Clone(two), retiSeat{slot: 3, who: retiPayee, balance: 7 * retiUnit, age: 53}, retiSeat{slot: 4, who: retiOwner, balance: retiUnit, tokens: 1, age: 60},
		retiSeat{slot: 5, who: retiManager, balance: 2*retiUnit + 1, age: 51}, retiSeat{slot: 199, who: retiStranger, balance: 4 * retiUnit, rewarded: 1, age: 59})

	p.run("epoch-asks", func(w *world) {
		x := ready(w)
		x.joined, x.held = true, 5000
		x.seed(nil, two...)
		second := func() {
			x.held = 0
			x.seed(map[string]any{"poolId": 2}, two...)
		}
		x.until(retiBegin)
		all := x.set.answers(x)
		x.without(blind("apps", settle(x))...)
		for _, s := range []string{"!", "", all[askConfig][:3], all[askConfig][:4+172]} {
			x.refuse(map[string]string{askConfig: s}, settle(x))
		}
		x.set.epoch = 0
		x.refuse(nil, settle(x))
		x.set.epoch = 1000
		x.refuse(nil, settle(x))
		x.set.epoch = 10
		x.tell(nil)
		for _, s := range []string{"!", "", ok4[:3]} {
			x.refuse(map[string]string{askRatio: s}, settle(x))
			x.refuse(map[string]string{askState: s}, settle(x))
		}
		x.refuse(map[string]string{askState: all[askState][:4+25]}, settle(x))
		x.set.heldBack = 5001
		x.refuse(nil, settle(x))
		x.set.heldBack = 0
		lacks := func(change func(a *tx.Transaction)) {
			x.ready()
			change(&x.before[0])
			x.bad(settle(x))
			x.ready()
		}
		lacks(func(a *tx.Transaction) { a.ForeignAssets = nil })
		x.set.perPayout, x.set.share = 2*retiUnit, most64
		x.tell(nil)
		x.held = 2 * retiUnit
		x.seed(nil, two...)
		x.bad(settle(x))
		x.set.perPayout, x.set.share = 1000, 500_000
		x.tell(nil)
		for _, n := range []uint64{0, 26, 1 << 62} {
			x.held = 0
			x.seed(map[string]any{"poolId": n}, two...)
			x.bad(settle(x))
		}
		second()
		for _, s := range []string{"!", "", ok4[:3], ok4 + "123456789", ok4 + string(word(0)), ok4 + string(word(4999))} {
			x.refuse(map[string]string{askPool: s}, settle(x))
		}
		for _, s := range []string{"!", "", ok4[:3]} {
			x.refuse(map[string]string{retiProxy: s}, settle(x))
		}
		x.refuse(map[string]string{retiUpdated: "!"}, settle(x))
	})

	p.run("epoch-money", func(w *world) {
		x := ready(w)
		x.set.noToken = true
		x.tell(nil)
		x.seed(nil, two...)
		x.until(retiBegin)
		config := x.set.answers(x)[askConfig]
		x.refuse(map[string]string{askConfig: config[:4+176]}, settle(x))
		x.refuse(map[string]string{askConfig: config[:4+208]}, settle(x))
		lacks := func(who int) {
			x.ready()
			x.before[0].Accounts = slices.DeleteFunc(x.before[0].Accounts, func(a basics.Address) bool { return a == x.addrs[who] })
			x.bad(settle(x))
			x.ready()
		}
		lacks(retiManager)
		lacks(retiPayee)
		x.bad(paying(3000, settle(x))...) // nothing left for the commission
		x.set.manager = retiPoor
		x.tell(nil)
		x.ready()
		x.bad(paying(3000, settle(x))...)
		x.addrs = append(x.addrs, basics.Address{1, 2, 3}) // has never had money
		x.set.manager = len(x.addrs) - 1
		x.tell(nil)
		x.ready()
		x.bad(settle(x))
		x.set.manager, x.set.percent = retiManager, 2_000_000
		x.refuse(nil, settle(x))
		x.set.stake = 1
		x.refuse(nil, settle(x))
		x.refuse(map[string]string{askConfig: x.set.answers(x)[askConfig][:4+176]}, settle(x))
		x.set.percent = 50_000
		x.tell(nil)
		lacks(retiSink)
		x.bad(paying(3000, settle(x))...)
		x.set.stake, x.set.percent = 0, 0
		x.tell(nil)
		// The scans run out of budget and of fees, the first or the second.
		was := x.before
		x.before = x.before[:1]
		x.bad(paying(3000, settle(x))...)
		x.bad(paying(3000+1000*retiFirstScan, settle(x))...)
		x.before = was
		x.seed(map[string]any{"staked": uint64(1 << 62)}, two...)
		x.bad(settle(x))
		x.earned = most64 // one less than nothing
		x.seed(nil, two...)
		x.bad(settle(x))
		x.earned = 3 * retiUnit
		x.seed(map[string]any{"rewardAccumulator": uint64(most64)}, two...)
		x.bad(settle(x))
		x.seed(map[string]any{"stakeAccumulator": bytes.Repeat([]byte{255}, 16)}, two...)
		x.bad(settle(x))
	}, calm)

	// Stored numbers that do not fit together stop each sum on its own.
	type odd struct {
		tokens, algo uint64
		state        map[string]any
		seats        []retiSeat
	}
	const full, part, late = 0, 55, 60
	one := func(tokens, algo, staked uint64, r retiSeat) odd {
		r.who = retiAlice
		return odd{tokens, algo, map[string]any{"staked": staked}, []retiSeat{r}}
	}
	pair := func(tokens, algo, staked uint64, a, b retiSeat) odd {
		a.who, b.who, b.slot = retiAlice, retiBob, 1
		return odd{tokens, algo, map[string]any{"staked": staked}, []retiSeat{a, b}}
	}
	const billion = 1_000_000_000
	rich := uint64(most64) / (billion + 1)
	odds := []odd{
		pair(0, 2*retiUnit, 10, retiSeat{balance: most64, age: late}, retiSeat{balance: 1, age: late}),
		pair(0, 2*retiUnit, 10, retiSeat{balance: most64, age: late}, retiSeat{balance: 1, age: part}),
		one(1<<56, 0, 10, retiSeat{balance: most64, age: part}),
		one(36893488147419104, 0, 10, retiSeat{balance: most64, age: part}),
		one(1000, 0, 0, retiSeat{balance: 10, age: part}),
		one(0, 2*retiUnit, 0, retiSeat{balance: 10, age: part}),
		one(1000, 0, 1, retiSeat{balance: most64, age: part}),
		one(0, 2*retiUnit, 1, retiSeat{balance: most64, age: part}),
		one(1000, 0, 100, retiSeat{balance: retiUnit, age: part}),
		one(0, 2*retiUnit, 100, retiSeat{balance: retiUnit, age: part}),
		one(1000, 0, retiUnit, retiSeat{balance: retiUnit, tokens: most64, age: part}),
		one(0, 2*retiUnit, retiUnit, retiSeat{balance: retiUnit, rewarded: most64, age: part}),
		one(0, 2*retiUnit, 5, retiSeat{balance: 10, age: late}),
		one(1000, 0, 1, retiSeat{balance: most64, age: full}),
		one(1000, 0, retiUnit, retiSeat{balance: retiUnit, tokens: most64, age: full}),
		pair(1, 0, 1, retiSeat{balance: 1 << 63, age: full}, retiSeat{balance: 1 << 63, age: full}),
		one(0, 2*retiUnit, 1, retiSeat{balance: most64, age: full}),
		one(0, 2*retiUnit, 2*retiUnit, retiSeat{balance: 1 << 63, age: full}),
		one(0, 2*retiUnit, retiUnit, retiSeat{balance: retiUnit, rewarded: most64, age: full}),
		pair(0, 2*retiUnit, retiUnit, retiSeat{balance: 1 << 62, age: full}, retiSeat{balance: 1 << 62, age: full}),
		pair(0, billion, rich+billion, retiSeat{balance: rich, age: full}, retiSeat{balance: rich + billion - 1, age: late}),
	}
	for n := range 3 {
		p.run(fmt.Sprint("epoch-odd-", n), func(w *world) {
			x := ready(w)
			x.set.percent, x.set.share = 0, retiUnit
			for i, o := range odds {
				if i%3 != n {
					continue
				}
				x.set.noToken, x.set.perPayout = o.tokens == 0, o.tokens
				x.tell(nil)
				x.held, x.joined, x.earned = o.tokens, true, o.algo
				begin := (x.l.Latest() + 17) / 10 * 10
				seats := slices.Clone(o.seats)
				for i := range seats {
					if seats[i].age != full {
						seats[i].age += uint64(begin) - retiBegin
					}
				}
				x.seed(o.state, seats...)
				x.until(begin)
				x.bad(settle(x))
			}
		}, calm)
	}

	// Whole epochs. Each starts from its own pool.
	for _, e := range []struct {
		name  string
		pool  uint64
		held  uint64
		algo  uint64
		set   func(c *retiConfig)
		seats []retiSeat
	}{
		{"tokens", 1, 5000, 3 * retiUnit, func(c *retiConfig) {}, four},
		{"second", 2, 0, 3 * retiUnit, func(c *retiConfig) { c.perPayout = 0 }, four},
		{"only-tokens", 1, 1000, 0, func(c *retiConfig) {}, two},
		{"few-tokens", 1, 999, retiUnit - 1, func(c *retiConfig) {}, two},
		{"small", 1, 0, retiUnit, func(c *retiConfig) { c.noToken = true }, two},
		{"no-commission", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken, c.percent = true, 0 }, four[2:]},
		{"refill", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken, c.manager = true, retiPoor }, two},
		{"refill-and-pay", 1, 0, 100 * retiUnit, func(c *retiConfig) { c.noToken, c.manager = true, retiPoor }, two},
		{"own-payee", 1, 0, 100 * retiUnit, func(c *retiConfig) { c.noToken, c.manager, c.payee = true, retiPoor, retiPoor }, two},
		{"tiny-commission", 1, 5000, 19, func(c *retiConfig) {}, two},
		{"saturated", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken, c.stake = true, 2_000_000 }, two},
		{"nearly", 1, 5000, 3 * retiUnit, func(c *retiConfig) { c.stake = 1_000_001 }, four},
		{"at-limit", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken, c.stake = true, 1_000_000 }, two},
		{"all-to-sink", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken, c.stake = true, 1<<60 }, two},
		{"all-late", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken = true }, four[3:4]},
		{"crowd", 1, 5000, 300 * retiUnit, func(c *retiConfig) { c.epoch = 60 }, crowd(60)},
		{"nobody", 1, 0, 3 * retiUnit, func(c *retiConfig) { c.noToken = true }, nil},
	} {
		p.run("epoch-"+e.name, func(w *world) {
			x := ready(w)
			e.set(&x.set)
			x.tell(nil)
			x.joined, x.held, x.earned = !x.set.noToken && e.pool == 1, e.held, e.algo
			x.seed(map[string]any{"poolId": e.pool}, e.seats...)
			before := x.state()
			x.until(retiBegin)
			x.good(settle(x))
			x.bad(settle(x)) // once in an epoch
			after := x.state()
			if e.name == "small" { // 950000 for eight parts of stake
				x.rows([]uint64{5593750, 593750, 0}, []uint64{0, 0, 0}, []uint64{3356250, 356255, 2})
				if after["staked"].Uint != before["staked"].Uint+950_000 || after["rewardAccumulator"].Uint != 950_000 || after["epochNumber"].Uint != 1 || after["lastPayout"].Uint != retiBegin {
					x.t.Fatal(x.arm, "small", after)
				}
			}
			if e.name == "tokens" { // 2850000 and 500 tokens, for 0.7, 0.9 and 0.1 of the epoch
				x.rows([]uint64{6206393, 1206393, 212}, []uint64{0, 0, 0}, []uint64{3723835, 723840, 129}, []uint64{7634772, 634772, 111},
					[]uint64{1000000, 0, 1}, []uint64{2233182, 233181, 40})
				if got := x.row(199); !slices.Equal(got, []uint64{4051818, 51819, 9}) || after["staked"].Uint != 24850000 {
					x.t.Fatal(x.arm, "tokens", got, after)
				}
			}
			if e.name != "tokens" {
				return
			}
			x.good(x.call(retiAlice, retiClaim))
			x.until(retiBegin + 10)
			x.good(x.pay(0, 2*retiUnit), settle(x))
		}, func(g bookkeeping.GenesisBalances, _ *bookkeeping.Block) {
			// Ten algo are online, so one algo is the limit.
			who := genesisAccount(8)
			a := g.Balances[who]
			a.Status, a.MicroAlgos.Raw = basics.Online, 10_000_000
			a.VoteID[0], a.SelectionID[0], a.StateProofID[0], a.VoteLastValid = 1, 1, 1, 1_000_000
			g.Balances[who] = a
		}, calm)
	}

	// A commission above 2**64 needs more algo than one account has.
	p.run("epoch-commission", func(w *world) {
		x := ready(w)
		x.set.noToken, x.set.percent = true, math.MaxUint32
		x.tell(nil)
		x.earned = 5_000_000_000_000_000
		x.seed(nil, two...)
		x.until(retiBegin)
		x.bad(settle(x))
		x.set.stake = 1
		x.refuse(nil, settle(x))
	}, func(g bookkeeping.GenesisBalances, _ *bookkeeping.Block) {
		a := genesisAccount(retiOwner)
		b := g.Balances[a]
		b.MicroAlgos.Raw = 7_000_000_000_000_000
		g.Balances[a] = b
	})
}

// The deployed registry around the port, with its own boxes and events.
func retiRegistryLife(p *pilot) {
	for _, role := range []string{roleOne, roleTwo, rolePayer} {
		for _, op := range []string{"claim", "partial", "exit"} {
			if role == rolePayer && op != "claim" {
				continue
			}
			p.run("registry-"+role+"-"+op, func(w *world) {
				v := tokenCase{role: role, reward: 1234, held: tokenHeld, slot: 3}.install(w, p.old)
				v.probe = w.companion("").ApplicationID // the usual one logs the budget
				v.settle(op)
			})
		}
	}
	// The registry sends the payment and the call in an inner group.
	p.run("forwarded", func(w *world) {
		id := retiSeed{slot: 1, binSize: 5, stake: retiUnit, rewards: 100}.install(w)
		w.must("0000", addStake(w, id, 0, 5, 100_000))
	})
}

func TestM1Reti(t *testing.T) {
	p := newPilotIn(t, "MIT/reti/pilots.csv", "reti", "reti", pair{audit(t, "a1a45e1c67c03ee4bcf3c6fe614b4020d70e40516002fb7378d71e4271000f37"), audit(t, "e7cf46a078fed4fafd0b5e3aff144802b853f8ae459a4f0c14add3314b7cc3a6")})
	p.parallel(func() { retiScenarios(p) })
	p.done(1539, 1808) // behind an instruction that always fails
}
