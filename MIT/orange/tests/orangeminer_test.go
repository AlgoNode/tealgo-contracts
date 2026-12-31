//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/ledgercore"
	"github.com/algorand/go-algorand/protocol"
)

const (
	orangeMinerDigest = "a87f6c68cf3ef91bc23803e80e9d8ef9180282f8fdb2989f2cbe8989d7c412a0"
	orangeMinerClear  = "01ba4719c80b6fe911b091a7c05124b64eeece964e09c058ef8f9805daca546b"

	minerConfig   = "updateConfig(uint64,uint64,uint64)void"
	minerDeposit  = "deposit()void"
	minerWithdraw = "withdraw(uint64,uint64)void"
	minerRepay    = "repay(address)void"
	minerMine     = "mine()void"
	minerUpdate   = "updateApplication()void"

	// The program names these four and the account of the pool.
	minerPool  = basics.AppIndex(1_002_541_853)
	minerCoin  = basics.AppIndex(1_284_326_447)
	minerShare = basics.AssetIndex(1_294_765_516)

	minerBox    = 44_100
	minerIssuer = 9 // of the applications around, and it moves the price
	minerRival  = 5 // mines ORA alone
)

func minerPoolAccount() basics.Address {
	a, e := basics.UnmarshalChecksumAddress("TRCEY5UZGTATGTF5K3U42IMDT467D4EHV7S5MYJBMLMYARYJOZFATORMUM")
	if e != nil {
		panic(e)
	}
	return a
}

// minerStart gives the account of the pool, whose key nobody here has, its
// numbers and room for ORA.
func minerStart(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
	calm(g, b)
	b.TxnCounter = uint64(minerPool) - 1
	a := basics.AccountData{Assets: map[basics.AssetIndex]basics.AssetHolding{orangeORA: {}, minerShare: {}}}
	a.MicroAlgos.Raw = 1_000_000_000
	schema := basics.StateSchema{NumUint: 2}
	a.AppLocalStates = map[basics.AppIndex]basics.AppLocalState{minerPool: {Schema: schema, KeyValue: basics.TealKeyValue{"asset_1_reserves": u(1e12), "asset_2_reserves": u(2e9)}}}
	a.TotalAppSchema = schema
	g.Balances[minerPoolAccount()] = a
}

// A pool takes ORA and algo and gives as many shares as algo. Anybody can set
// its numbers. While the first is the number 13 it refuses.
const minerPoolBody = `txn ApplicationID
bz ready
txna ApplicationArgs 0
byte "set"
==
bnz set
txna ApplicationArgs 0
byte "unset"
==
bnz unset
txna ApplicationArgs 0
byte "join"
==
bnz join
txna ApplicationArgs 0
byte "add_liquidity"
==
assert
txna ApplicationArgs 1
byte "flexible"
==
assert
txna ApplicationArgs 2
btoi
!
assert
txn GroupIndex
int 2
==
assert
gtxn 0 AssetReceiver
txna Accounts 1
==
assert
gtxn 1 Receiver
txna Accounts 1
==
assert
txna Accounts 1
byte "asset_1_reserves"
dup2
app_local_get
dup
int 13
!=
assert
gtxn 0 AssetAmount
+
app_local_put
txna Accounts 1
byte "asset_2_reserves"
dup2
app_local_get
gtxn 1 Amount
+
app_local_put
itxn_begin
int axfer
itxn_field TypeEnum
txna Assets 0
itxn_field XferAsset
txn Sender
itxn_field AssetReceiver
gtxn 1 Amount
itxn_field AssetAmount
int 0
itxn_field Fee
itxn_submit
b ready
join:
itxn_begin
int axfer
itxn_field TypeEnum
txna Assets 0
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
int 0
itxn_field Fee
itxn_submit
b ready
set:
txna Accounts 1
byte "asset_1_reserves"
txna ApplicationArgs 1
btoi
app_local_put
txna Accounts 1
byte "asset_2_reserves"
txna ApplicationArgs 2
btoi
app_local_put
b ready
unset:
txna Accounts 1
txna ApplicationArgs 1
app_local_del
ready:
int 1`

type minerWorld struct {
	*world
	coin basics.AppIndex // the mining application
	pool basics.AppIndex
	who  basics.Address // the account of the pool
}

// next makes the ledger give this ID to the next creation.
func (x *minerWorld) next(id uint64) {
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TxnCounter = id - 1 })
}

func (x *minerWorld) helper(body string, clear []byte) tx.Transaction {
	a := x.create(20, 7, 2, 0, "")
	a.Sender = x.addrs[minerIssuer]
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 8, body), clear
	return a
}

func created(x *world, want basics.AppIndex, a tx.Transaction) {
	x.t.Helper()
	if id := x.must("setup.around", a).Txns[0].Txn.ApplyData.ApplicationID; id != want {
		x.t.Fatal("application", id, "is not", want)
	}
	x.addrs = append(x.addrs, want.Address())
}

// newMinerWorld has the original OrangeCoin, its token and the pool under the
// IDs of mainnet. The rival mines too, and holds ORA.
func newMinerWorld(w *world) *minerWorld {
	x := &minerWorld{world: w, coin: minerCoin, pool: minerPool, who: minerPoolAccount()}
	x.addrs = append(x.addrs, x.who)
	w.light = true
	w.id = 1 // the first application created is not the tested one
	created(w, minerPool, x.helper(minerPoolBody, teal(w.t, 8, "int 1")))
	x.next(uint64(minerCoin))
	coin := x.create(11, 2, 1, 0, "")
	coin.Sender = x.addrs[minerIssuer]
	coin.ApprovalProgram, coin.ClearStateProgram = audit(w.t, orangeCoinDigest), audit(w.t, orangeCoinClear)
	created(w, minerCoin, coin)
	for _, id := range []basics.AppIndex{minerPool, minerCoin} {
		a := x.pay(minerIssuer, 1_000_000)
		a.Receiver = id.Address()
		x.must("setup.fund", a)
	}
	join := x.app(minerRival, "")
	join.ApplicationID, join.OnCompletion, join.Fee.Raw = minerCoin, tx.OptInOC, 2000
	x.next(uint64(orangeORA) - 1) // the call itself counts too
	if id := basics.AssetIndex(func() uint64 { x.must("setup.join", join); return x.mining("token").Uint }()); id != orangeORA {
		w.t.Fatal("ORA is asset", id)
	}
	x.must("setup.hold", x.transfer(minerRival, x.addrs[minerRival], orangeORA, 0))
	x.next(uint64(minerShare))
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issue.Sender, issue.Fee.Raw = x.addrs[minerIssuer], 1000
	issue.AssetParams.Total = math.MaxUint64
	if id := x.must("setup.issue", issue).Txns[0].Txn.ApplyData.ConfigAsset; id != minerShare {
		w.t.Fatal("the share is asset", id)
	}
	held := x.app(minerIssuer, "")
	held.ApplicationID, held.ApplicationArgs, held.Fee.Raw, held.ForeignAssets = minerPool, [][]byte{[]byte("join")}, 2000, []basics.AssetIndex{minerShare}
	x.must("setup.join", held, x.transfer(minerIssuer, minerPool.Address(), minerShare, 1<<60))
	for i := range 5 {
		x.must("setup.hold", x.transfer(i, x.addrs[i], minerShare, 0))
	}
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp = orangeCoinStart })
	x.boxes = append(x.boxes, "p")
	for i := range 6 {
		x.boxes = append(x.boxes, string(x.addrs[i][:]))
	}
	w.id = 0
	return x
}

func (x *minerWorld) mining(key string) basics.TealValue {
	return x.account(x.addrs[minerIssuer]).AppParams[x.coin].GlobalState[key]
}

func (x *minerWorld) born(args ...[]byte) tx.Transaction {
	a := x.create(14, 4, 0, 0, "")
	a.ApplicationArgs, a.ExtraProgramPages = args, 1
	return a
}

// call names what a call about the box of an account needs.
func (x *minerWorld) call(from int, box basics.Address, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 3000
	a.ForeignAssets = []basics.AssetIndex{minerShare}
	a.Boxes = []tx.BoxRef{{Name: box[:]}, {Name: []byte("p")}}
	return a
}

func (x *minerWorld) config(from int, least, fee, rate uint64) tx.Transaction {
	a := x.call(from, basics.Address{}, minerConfig, word(least), word(fee), word(rate))
	a.Fee.Raw = 4000
	a.ForeignAssets = append(a.ForeignAssets, orangeORA)
	a.ForeignApps = []basics.AppIndex{x.coin}
	return a
}

func (x *minerWorld) deposit(from int, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(from, amount), x.call(from, x.addrs[from], minerDeposit)}
}

func (x *minerWorld) withdraw(from int, rewards, deposit uint64) tx.Transaction {
	return x.call(from, x.addrs[from], minerWithdraw, word(rewards), word(deposit))
}

func (x *minerWorld) repay(from, who int, amount uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(from, amount), x.call(from, x.addrs[who], minerRepay, x.addrs[who][:])}
}

func (x *minerWorld) mine(from int) tx.Transaction {
	a := x.app(from, method(minerMine))
	a.ForeignApps = []basics.AppIndex{x.coin, x.pool}
	a.ForeignAssets = []basics.AssetIndex{orangeORA, minerShare}
	var last basics.Address
	copy(last[:], x.mining("last_miner").Bytes)
	a.Accounts = []basics.Address{x.who, last}
	a.Boxes = []tx.BoxRef{{Name: []byte("p")}}
	return a
}

// price sets the numbers of the pool.
func (x *minerWorld) price(ora, algo uint64) tx.Transaction {
	a := x.app(minerIssuer, "")
	a.ApplicationID, a.ApplicationArgs = x.pool, [][]byte{[]byte("set"), word(ora), word(algo)}
	a.Accounts = []basics.Address{x.who}
	return a
}

func (x *minerWorld) rival(fee uint64) tx.Transaction {
	a := x.app(minerRival, method(orangeCoinMine), x.addrs[minerRival][:])
	a.ApplicationID, a.Fee.Raw, a.ForeignAssets = x.coin, fee, []basics.AssetIndex{orangeORA}
	var last basics.Address
	copy(last[:], x.mining("last_miner").Bytes)
	a.Accounts = []basics.Address{last}
	return a
}

func (x *minerWorld) want(pass bool, group ...tx.Transaction) {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if (r.FailureMessage == "") != pass {
		x.t.Fatalf("%s: group %d: %q", x.arm, len(x.records), r.FailureMessage)
	}
}

// turn adds blocks until the first round of a turn comes next.
func (x *minerWorld) turn() {
	x.amend(func(*bookkeeping.Block, *ledgercore.StateDelta) {})
	for (uint64(x.l.Latest())+1)%5 != 0 {
		x.amend(func(*bookkeeping.Block, *ledgercore.StateDelta) {})
	}
}

// ready is the application after its first configuration.
func (x *minerWorld) ready(fund uint64) {
	if x.id == 0 {
		x.runAt(0, "create", x.born())
	}
	x.want(true, x.pay(0, fund))
	x.want(true, x.config(0, 100_000, 20_000, 10_500))
}

// written is a program that stores these numbers. Without a change they are those
// of a creation.
func (x *minerWorld) written(change map[string]any) string {
	zero := make([]byte, 16)
	state := map[string]any{"manager": x.addrs[0][:], "miningApplication": uint64(minerCoin), "miningToken": uint64(orangeORA), "poolAddress": x.who[:],
		"poolApplication": uint64(minerPool), "poolToken": uint64(minerShare), "minDeposit": 100_000, "baseTxnFee": 20_000, "marketRateBps": 10_500,
		"totalDeposited": 0, "totalSpent": 0, "totalWithdrawn": 0, "lastSpent": 0, "lastRewards": 0, "spentPerToken": zero, "rewardPerToken": zero, "lastPriceRound": 0, "pendingCost": 0}
	maps.Copy(state, change)
	return minerPuts(state)
}

func minerPuts(state map[string]any) (program string) {
	for _, k := range slices.Sorted(maps.Keys(state)) {
		switch v := state[k].(type) {
		case nil:
		case []byte:
			program += setGlobal(k, tealBytes(v))
		default:
			program += setGlobal(k, fmt.Sprintf("int %d", v))
		}
	}
	return
}

// fake is a mining application with these numbers. It takes every call.
func (x *minerWorld) fake(state map[string]any, called string) basics.AppIndex {
	full := map[string]any{"block": 0, "current_miner": make([]byte, 32), "miner_reward": orangeCoinFirst, "last_miner": make([]byte, 32), "last_miner_effort": 0}
	maps.Copy(full, state)
	a := x.helper("txn ApplicationID\nbnz called\n"+minerPuts(full)+"b ready\ncalled:\n"+called+"\nready:\nint 1", teal(x.t, 8, "int 1"))
	was := x.id
	x.id = 1 // it is not the tested one either
	id := x.must("setup.fake", a).Txns[0].Txn.ApplyData.ApplicationID
	x.id = was
	x.addrs = append(x.addrs, id.Address())
	x.coin = id
	return id
}

const minerEffort = "txn OnCompletion\nint OptIn\n!=\nbnz ready\ntxn Sender\nbyte \"effort\"\nint %d\napp_local_put"

func TestM1OrangeMiner(t *testing.T) {
	p := newPilotIn(t, "MIT/orange/miner.csv", "orangeminer", "orangeminer", pair{audit(t, orangeMinerDigest), audit(t, orangeMinerClear)})
	var lock sync.Mutex
	alone := map[string]int{} // the peak cost of the calls that bring no budget
	run := func(name string, body func(x *minerWorld)) {
		p.run(name, func(w *world) {
			body(newMinerWorld(w))
			// The port writes a box once, the original each of its numbers.
			for i := range w.records {
				r := &w.records[i]
				r.Result.Writes = lastWrites(r.Result.Writes, r.Failure != "")
				if r.Budget == 700 && r.Failure == "" {
					lock.Lock()
					alone[w.arm] = max(alone[w.arm], r.Cost)
					lock.Unlock()
				}
			}
		}, minerStart)
	}
	p.parallel(func() {
		// Prices, efforts and shares worked out by hand.
		run("life", func(x *minerWorld) {
			x.runAt(0, "create", x.born())
			zero := s(string(make([]byte, 16)))
			x.holds(map[string]basics.TealValue{"manager": s(string(x.addrs[0][:])), "miningApplication": u(1284326447), "miningToken": u(1284444444), "poolAddress": s(string(x.who[:])),
				"poolApplication": u(1002541853), "poolToken": u(1294765516), "minDeposit": u(100_000), "baseTxnFee": u(20_000), "marketRateBps": u(10_500), "totalDeposited": u(0), "totalSpent": u(0),
				"totalWithdrawn": u(0), "lastSpent": u(0), "lastRewards": u(0), "spentPerToken": zero, "rewardPerToken": zero, "lastPriceRound": u(0), "pendingCost": u(0)})
			x.want(false, x.config(0, 100_000, 20_000, 10_500)) // no algo
			x.want(true, x.pay(0, 2_000_000))
			x.want(false, x.config(1, 100_000, 20_000, 10_500))
			x.want(true, x.config(0, 100_000, 20_000, 10_500))
			x.want(false, x.mine(1)) // no deposit
			x.want(true, x.deposit(1, 5_000_000)...)
			if got := x.state()["totalDeposited"].Uint; got != 5_000_000-minerBox {
				x.t.Fatal(x.arm, "deposited", got)
			}
			// The median is zero until six prices are known.
			for i := range uint64(5) {
				x.turn()
				x.want(true, x.mine(1))
				if got := x.state()["pendingCost"].Uint; got != 5000*(i+1) {
					x.t.Fatal(x.arm, "cost", got, "after", i)
				}
				x.want(false, x.mine(1)) // it is winning
			}
			x.turn()
			x.want(true, x.mine(1))
			// 1.05 of the reward of 1.048576 ORA at 0.2 algo is 220200 microalgos.
			// Four rewards are in the pool, worth 838860 microalgos.
			if got := x.state(); got["totalSpent"].Uint != 5*5000+220_200+1000+838_860 || got["pendingCost"].Uint != 0 {
				x.t.Fatal(x.arm, "spent", got["totalSpent"].Uint, got["pendingCost"].Uint)
			}
			x.want(true, x.withdraw(1, 5000, 0))
			if got := x.account(x.addrs[1]).Assets[minerShare].Amount; got != 838_859/2 {
				x.t.Fatal(x.arm, "shares", got)
			}
			if got := x.state()["totalDeposited"].Uint; got != 5_000_000-minerBox-1_085_059 {
				x.t.Fatal(x.arm, "left", got)
			}
			x.want(true, x.withdraw(1, 10_000, 10_000))
			if got := x.state(); got["totalDeposited"].Uint != 0 || got["totalWithdrawn"].Uint != 838_859 {
				x.t.Fatal(x.arm, "at the end", got["totalDeposited"].Uint, got["totalWithdrawn"].Uint)
			}
		})

		run("create", func(x *minerWorld) {
			try := func(a tx.Transaction) {
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a, x.pay(4, 1<<60))
			}
			sel := unhex(method(orangeCreate))
			for oc := range tx.DeleteApplicationOC + 1 {
				if oc == tx.ClearStateOC || oc == tx.UpdateApplicationOC {
					continue
				}
				for _, args := range [][][]byte{nil, {sel}, {unhex(method(minerMine))}} {
					a := x.born(args...)
					a.OnCompletion = oc
					try(a)
				}
			}
			for _, args := range [][][]byte{{{}}, {sel[:3]}, {append(slices.Clone(sel), 0)}, {sel, []byte("more")}, {unhex(method(minerUpdate))}} {
				try(x.born(args...))
			}
			for n := range uint64(16) {
				for b := range uint64(5) {
					a := x.born()
					a.GlobalStateSchema = basics.StateSchema{NumUint: n, NumByteSlice: b}
					try(a)
				}
			}
			x.runAt(0, "selector", x.born(sel, []byte("more")))
			x.ready(2_000_000)
		})

		run("forms", func(x *minerWorld) {
			x.ready(5_000_000)
			x.want(true, x.deposit(1, 5_000_000)...)
			x.turn()
			create := x.born()
			for _, a := range []tx.Transaction{x.config(0, 60_000, 10_000, 9000), x.withdraw(1, 10, 10), x.mine(1), x.app(0, method(orangeCreate)), x.app(1, "deadbeef"), x.app(0, method(minerUpdate))} {
				x.tries(create, a)
			}
			for _, group := range [][]tx.Transaction{x.deposit(2, 1_000_000), x.repay(2, 1, 1_000_000)} {
				before, call := group[0], group[1]
				for _, args := range [][][]byte{nil, call.ApplicationArgs[:1], append(slices.Clone(call.ApplicationArgs), nil), {call.ApplicationArgs[0], make([]byte, 31)}, {call.ApplicationArgs[0], make([]byte, 33)}} {
					a := call
					a.ApplicationArgs = args
					x.step(before, a)
				}
				x.step(call)
				x.step(call, before)
				other := before
				other.Receiver = x.addrs[3]
				x.step(other, call)
				x.step(x.transfer(2, x.id.Address(), minerShare, 0), call)
				x.step(x.app(2, method(minerMine)), call)
				x.step(before, x.pay(2, 100_000), call)
				x.step(before, call, call)
			}
			// An update is for the manager, with or without the selector.
			for _, args := range [][][]byte{nil, {unhex(method(minerUpdate))}, {unhex(method(orangeCreate))}, {{}}} {
				for _, from := range []int{1, 0} {
					a := x.app(from, "")
					a.OnCompletion, a.ApplicationArgs = tx.UpdateApplicationOC, args
					a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
					x.step(a)
				}
			}
		})

		run("config", func(x *minerWorld) {
			x.runAt(0, "create", x.born())
			first := x.config(0, 100_000, 20_000, 10_500)
			for _, money := range []uint64{100_000, 66_500, 33_400, 100_000, 100_000, 100_000, 28_500, 50_000, 100_000, 100_000} {
				x.want(true, x.pay(0, money))
				for i := range 7 {
					a := first
					switch i {
					case 0:
						a.ForeignApps = nil
					case 1:
						a.ForeignAssets = []basics.AssetIndex{orangeORA}
					case 2:
						a.ForeignAssets = []basics.AssetIndex{minerShare}
					case 3:
						a.Boxes = nil
					default:
						a.Fee.Raw = 1000 * uint64(i-3)
					}
					x.step(a)
				}
			}
			x.want(true, first)
			for _, c := range [][3]uint64{{50_000, 1000, 0}, {49_999, 1000, 0}, {1_000_000, 1000, 20_000}, {1_000_001, 1000, 20_000}, {70_000, 999, 1}, {70_000, 20_000, 1}, {70_000, 20_001, 1}, {70_000, 9000, 20_001}, {70_000, 9000, 20_000}, {0, 0, 0}, {math.MaxUint64, math.MaxUint64, math.MaxUint64}} {
				x.step(x.config(0, c[0], c[1], c[2]))
				x.step(x.config(1, c[0], c[1], c[2]))
				a := x.config(0, c[0], c[1], c[2])
				a.Fee.Raw, a.ForeignApps = 1000, nil
				x.step(a)
			}
		})

		run("references", func(x *minerWorld) {
			x.ready(5_000_000)
			x.want(true, x.deposit(1, 50_000_000)...)
			steady := func() { // with these calls the price is near the median
				for range 7 {
					x.turn()
					x.want(true, x.mine(1))
				}
			}
			steady()
			for i := range 9 {
				x.turn()
				a := x.mine(1)
				for k := range 9 {
					bad := a
					switch k {
					case 0:
						bad.ForeignApps = a.ForeignApps[:1]
					case 1:
						bad.ForeignApps = a.ForeignApps[1:]
					case 2:
						bad.ForeignAssets = a.ForeignAssets[:1]
					case 3:
						bad.ForeignAssets = a.ForeignAssets[1:]
					case 4:
						bad.Accounts = a.Accounts[:1]
					case 5:
						bad.Accounts = a.Accounts[1:]
					case 6:
						bad.Boxes = nil
					case 7:
						bad.Fee.Raw = 0
					case 8:
						bad.Fee.Raw = 5000
					}
					x.step(bad, x.pay(4, 1<<60)) // it never stays
					if k < 7 && i == 8 {
						x.step(bad)
						x.turn()
						a = x.mine(1)
					}
				}
				x.step(a)
			}
			steady()
			for i := range 3 {
				for _, group := range [][]tx.Transaction{x.deposit(1, 100_000), x.repay(2, 1, 100_000), {x.withdraw(1, 10_000, 100)}, {x.withdraw(1, 0, 100)}, {x.withdraw(3, 0, 0)}} {
					call := &group[len(group)-1]
					if i == 0 {
						call.ForeignAssets = nil
					}
					if i == 1 {
						call.Boxes = nil
					}
					if i == 2 {
						call.Fee.Raw = 1000
					}
					x.step(group...)
				}
			}
			// In a turn that somebody has begun the mining application sends nothing.
			x.turn()
			x.want(true, x.rival(20_000))
			bad := x.mine(1)
			bad.ForeignAssets = bad.ForeignAssets[1:]
			x.want(false, bad)
			// After a pause the history is written before it is read.
			for range 3 {
				x.turn()
			}
			bad = x.mine(1)
			bad.Boxes = nil
			x.want(false, bad)
			// All the deposit is out, but not the rewards. Then nothing else has
			// read the shares.
			x.want(true, x.withdraw(1, 0, 10_000))
			a := x.withdraw(1, 10_000, 0)
			a.ForeignAssets = nil
			x.want(false, a)
			x.want(true, x.withdraw(1, 10_000, 0))
		})

		run("payments", func(x *minerWorld) {
			x.ready(3_000_000)
			for _, n := range []uint64{0, 1, minerBox - 1, minerBox, minerBox + 1, 1 << 48} {
				x.step(x.deposit(1, n)...)
				x.step(x.deposit(2, n)...)
				x.step(x.repay(3, 2, n)...)
				x.step(x.repay(3, 4, n)...) // no such deposit, or one that is empty
			}
			for _, bps := range []uint64{0, 1, 5000, 9999, 10_000, 10_001, math.MaxUint64} {
				x.want(true, x.deposit(1, 300_001)...)
				x.step(x.withdraw(1, bps, 0))
				x.step(x.withdraw(1, 0, bps))
				x.step(x.withdraw(1, bps, bps))
			}
		})

		// Prices that rise, fall, repeat and stay away.
		for name, prices := range map[string][]uint64{
			"rising":  {10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130},
			"falling": {130, 120, 110, 100, 90, 80, 70, 60, 50, 40, 30, 20, 10},
			"mixed":   {50, 90, 10, 70, 30, 100, 20, 60, 40, 80, 55, 5, 200, 55, 54, 56, 100, 1},
			"equal":   {50, 50, 50, 50, 50, 50, 50, 50, 50, 50, 50, 51, 51, 49, 49},
			"zero":    {0, 0, 5, 0, 5, 5, 5, 0, 0, 3},
			"edges":   {100, 100, 100, 100, 100, 100, 100, 95, 96, 105, 104, 106, 94, 100},
		} {
			run("prices "+name, func(x *minerWorld) {
				x.ready(20_000_000)
				x.want(true, x.deposit(1, 50_000_000)...)
				for i, n := range prices {
					x.turn()
					x.want(true, x.price(1_000_000, 20*n))
					x.step(x.mine(1))
					x.want(true, x.rival(20_000))
					x.step(x.mine(2)) // for the same turn, once more
					if i%7 == 6 {
						for range 1 + i%2*7 {
							x.turn()
						}
					}
				}
			})
		}

		// The pauses after which the history begins again.
		run("pauses", func(x *minerWorld) {
			x.ready(20_000_000)
			x.want(true, x.deposit(1, 50_000_000)...)
			for range 7 {
				x.turn()
				x.want(true, x.mine(1))
			}
			for pause := uint64(5); pause < 16; pause++ {
				at := x.state()["lastPriceRound"].Uint
				for uint64(x.l.Latest())+1 < at+pause {
					x.amend(func(*bookkeeping.Block, *ledgercore.StateDelta) {})
				}
				x.step(x.mine(1))
			}
			// Two calls in one block see one price.
			x.turn()
			x.want(true, x.rival(20_000), x.mine(1), x.rival(20_000), x.rival(20_000), x.rival(20_000), x.price(1000, 3), x.mine(2))
		})

		// Rewards that are worth many fees, up to the limit of inner calls.
		for _, algo := range []uint64{1e9, 5e9, 24e9, 25e9, 26e9, 60e9, 2e12} {
			for _, fee := range []uint64{1000, 1500, 19_999} {
				run(fmt.Sprintf("worth-%d-%d", algo, fee), func(x *minerWorld) {
					x.ready(100_000_000)
					x.want(true, x.config(0, 100_000, fee, 10_000))
					x.want(true, x.deposit(1, 10_000_000)...)
					x.want(true, x.price(1e12, algo))
					for i := range 9 {
						x.turn()
						x.step(x.mine(1))
						if i%3 == 2 {
							x.want(true, x.rival(20_000))
							x.step(x.mine(1))
						}
					}
				})
			}
		}

		// Too little algo for the calls, the refund or the pool.
		for _, extra := range []uint64{0, 1500, 2500, 4500, 5500, 6500} {
			run(fmt.Sprintf("poor-%d", extra), func(x *minerWorld) {
				x.ready(495_400 + extra) // what it has to keep, and a little more
				x.want(true, x.price(1e12, 2e9))
				x.want(true, x.deposit(1, minerBox+200_000)...)
				for i := range 14 {
					x.turn()
					ok := x.step(x.mine(1))
					if !ok && i > 5 {
						x.want(true, x.pay(0, 20_000*uint64(i)))
					}
				}
			})
		}

		run("refusing pool", func(x *minerWorld) {
			x.ready(20_000_000)
			x.want(true, x.deposit(1, 50_000_000)...)
			x.want(true, x.price(13, 1))
			for range 7 {
				x.turn()
				x.step(x.mine(1))
			}
			x.want(true, x.price(0, 1))
			x.want(false, x.mine(1))
			x.turn()
			x.want(false, x.mine(1))
			for _, key := range []string{"asset_1_reserves", "asset_2_reserves"} {
				x.want(true, x.price(1000, 1))
				a := x.price(0, 0)
				a.ApplicationArgs = [][]byte{[]byte("unset"), []byte(key)}
				x.want(true, a)
				x.want(false, x.mine(1))
			}
		})

		// Deposits that are used up. Others pay the rest and get a share.
		run("repaid", func(x *minerWorld) {
			x.ready(100_000_000)
			for i, n := range []uint64{0, 700_000, 900_000, 2_000_000, 50_000} {
				if i > 0 {
					x.want(true, x.deposit(i, minerBox+n)...)
				}
			}
			for i := range 20 {
				x.turn()
				x.step(x.mine(1))
				for who := range 5 {
					for _, n := range []uint64{0, 50_000, 200_000, 1_000_000} {
						group := x.repay(3, who, n)
						x.step(append(group, x.pay(4, 1<<60))...)
						if i > 8 && (i+who)%4 == 0 {
							x.step(x.repay((who+1)%5, who, n)...)
						}
					}
					x.step(x.withdraw(who, 10_000, 0), x.pay(4, 1<<60))
				}
			}
		})

		// Numbers that no history reaches. The deposit of account 1 is 1000.
		big := func(n ...byte) []byte { return append(make([]byte, 16-len(n)), n...) }
		most := slices.Repeat([]byte{255}, 16)
		for name, change := range map[string]map[string]any{
			"spent less":       {"totalDeposited": 1, "lastSpent": 1},
			"withdrawn most":   {"totalDeposited": 1, "totalWithdrawn": uint64(math.MaxUint64)},
			"rewards less":     {"totalDeposited": 1, "lastRewards": uint64(1 << 63)},
			"spent sum":        {"totalDeposited": 1, "totalSpent": 1, "spentPerToken": most},
			"reward sum":       {"totalDeposited": 1, "totalWithdrawn": 1, "rewardPerToken": most},
			"deposited most":   {"totalDeposited": uint64(math.MaxUint64)},
			"pending most":     {"totalDeposited": 1, "pendingCost": uint64(math.MaxUint64)},
			"pending more":     {"totalDeposited": 1, "pendingCost": uint64(math.MaxUint64 - 2500)},
			"pending much":     {"totalDeposited": 1, "pendingCost": uint64(math.MaxUint64 - 4500)},
			"all spent":        {"totalDeposited": 1, "totalSpent": uint64(math.MaxUint64)},
			"almost all spent": {"totalDeposited": 1, "totalSpent": uint64(math.MaxUint64 - 5_000_000)},
			"spent 3 rewards":  {"totalDeposited": 1, "totalSpent": uint64(math.MaxUint64 - 700_000)},
			"spent 4 rewards":  {"totalDeposited": 1, "totalSpent": uint64(math.MaxUint64 - 900_000)},
			"spent 5 rewards":  {"totalDeposited": 1, "totalSpent": uint64(math.MaxUint64 - 1_100_000)},
			"least most":       {"minDeposit": uint64(math.MaxUint64)},
			"price later":      {"totalDeposited": 1, "lastPriceRound": 1 << 40},
			"no fee":           {"totalDeposited": 1, "baseTxnFee": 0},
			"small fee":        {"totalDeposited": 1, "baseTxnFee": 500},
		} {
			run("stored "+name, func(x *minerWorld) {
				x.install(x.written(change), 0, 1)
				x.want(true, x.pay(0, 50_000_000))
				x.step(x.config(0, 100_000, 20_000, 10_500))
				for i := range 9 {
					x.step(x.deposit(1, 1_000_000)...)
					x.step(x.withdraw(1, 100, 100))
					x.step(x.repay(2, 1, 100_000)...)
					if i%3 == 2 {
						x.step(x.deposit(2, 1<<42)...)
					}
					x.turn()
					x.step(x.mine(1))
				}
			})
		}

		// The price of this round is known, so the history is read only once.
		run("stored price now", func(x *minerWorld) {
			at := uint64(x.l.Latest()) + 30
			x.install(x.written(map[string]any{"totalDeposited": 1, "lastPriceRound": at}), 0, 1)
			x.want(true, x.pay(0, 50_000_000))
			x.want(true, x.config(0, 100_000, 20_000, 10_500))
			for uint64(x.l.Latest())+1 < at {
				x.amend(func(*bookkeeping.Block, *ledgercore.StateDelta) {})
			}
			a := x.mine(1)
			a.Boxes = nil
			x.want(false, a)
			x.want(true, x.mine(1))
		})

		// Boxes with numbers that no history reaches.
		row := func(deposited uint64, spent, reward []byte, total, withdrawn, claimable uint64) []byte {
			return slices.Concat(word(deposited), word(0), spent, reward, word(total), word(withdrawn), word(claimable))
		}
		zero := big()
		for name, c := range map[string]struct {
			box   []byte
			state map[string]any
		}{
			"below the total": {row(1000, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": 999}},
			"spent before":    {row(1000, big(1), zero, 0, 0, 0), map[string]any{"totalDeposited": 1000}},
			"earned before":   {row(1000, zero, big(1), 0, 0, 0), map[string]any{"totalDeposited": 1000, "lastRewards": 1 << 59}},
			"spent much":      {row(1<<62, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": uint64(1 << 62), "spentPerToken": most}},
			"earned much":     {row(1<<62, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": uint64(1 << 62), "rewardPerToken": most, "lastRewards": 1 << 59}},
			"deposit most":    {row(math.MaxUint64, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": uint64(math.MaxUint64)}},
			"spent most":      {row(10_000_000, zero, zero, math.MaxUint64, 0, 0), map[string]any{"totalDeposited": 10_000_000, "spentPerToken": big(1, 0, 0, 0, 0, 0, 0, 0, 0)}},
			"spent all":       {row(1000, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": 1000, "spentPerToken": big(3, 0, 0, 0, 0, 0, 0, 0, 0)}},
			"all of the most": {row(math.MaxUint64, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": uint64(math.MaxUint64), "spentPerToken": big(1, 0, 0, 0, 0, 0, 0, 0, 0)}},
			// The least deposit is left, so nobody may repay it.
			"just enough":     {row(200_000, zero, zero, 0, 0, 0), map[string]any{"totalDeposited": 200_000, "spentPerToken": big(128, 0, 0, 0, 0, 0, 0, 0)}},
			"used up":         {row(1000, zero, zero, 0, 0, 7_000_000), map[string]any{"totalDeposited": 1000, "spentPerToken": big(1, 128, 0, 0, 0, 0, 0, 0, 0)}},
			"used up by much": {row(1<<52, zero, zero, 0, 0, 7_000_000), map[string]any{"totalDeposited": 1 << 52, "spentPerToken": big(1, 0, 0, 0, 0, 0, 1, 0, 0)}},
			"claim most":      {row(1000, zero, zero, 0, 0, math.MaxUint64), map[string]any{"totalDeposited": 1000, "rewardPerToken": big(1, 0, 0, 0, 0, 0, 0, 0, 0)}},
			"claim more":      {row(1000, zero, zero, 0, 0, 1<<51), map[string]any{"totalDeposited": 1000}},
			"withdrawn most":  {row(1000, zero, zero, 0, math.MaxUint64, 5000), map[string]any{"totalDeposited": 1000, "lastRewards": 1 << 59}},
			"others most":     {row(1000, zero, zero, 0, 0, 5000), map[string]any{"totalDeposited": uint64(math.MaxUint64), "totalWithdrawn": 0}},
			"paid most":       {row(1000, zero, zero, 0, 0, 5000), map[string]any{"totalDeposited": 0, "totalWithdrawn": uint64(math.MaxUint64 - 2000), "lastRewards": 0}},
			"paid with none":  {row(0, zero, zero, 0, 0, 5000), map[string]any{"totalDeposited": 0, "totalWithdrawn": uint64(math.MaxUint64 - 2000)}},
		} {
			run("row "+name, func(x *minerWorld) {
				who := x.addrs[1]
				// The first program writes the box when it is called, and then goes.
				write := "txn ApplicationID\nbz born\ntxn OnCompletion\nbnz ready\n" + tealBytes(who[:]) + "\n" + tealBytes(c.box) + "\nbox_put\nb ready\nborn:\n"
				x.setup(write+x.written(c.state), 0, 1)
				x.want(true, x.pay(0, 50_000_000))
				put := x.app(0, "")
				put.Boxes = []tx.BoxRef{{Name: who[:]}}
				x.must("setup.box", put)
				x.update()
				x.must("setup.config", x.config(0, 100_000, 20_000, 10_500))
				x.must("setup.shares", x.transfer(minerIssuer, x.id.Address(), minerShare, 1<<59))
				undo := x.pay(4, 1<<60)
				for _, n := range []uint64{0, 1, 600, 5000, 1 << 49} { // the last is most of what an account has
					for _, group := range [][]tx.Transaction{x.deposit(1, n), x.repay(2, 1, n), {x.withdraw(1, 10_000, 0)}, {x.withdraw(1, 10_000, 10_000)}, {x.withdraw(1, 0, 10_000)}} {
						x.step(append(slices.Clone(group), undo)...)
					}
				}
				x.step(x.deposit(1, 600)...)
				x.step(x.repay(2, 1, 600)...)
				x.step(x.withdraw(1, 10_000, 10_000))
			})
		}

		// Other answers of the mining application.
		effort := func(n uint64) string { return fmt.Sprintf(minerEffort, n) }
		self := "txn OnCompletion\nint OptIn\n==\nbz mine\ntxn Sender\nbyte \"effort\"\nint 5\napp_local_put\nb ready\nmine:\nbyte \"last_miner\"\ntxn Sender\napp_global_put"
		for name, c := range map[string]struct {
			state  map[string]any
			called string
		}{
			"plain":      {nil, effort(0)},
			"no block":   {map[string]any{"block": nil}, effort(0)},
			"no current": {map[string]any{"current_miner": nil}, effort(0)},
			"no reward":  {map[string]any{"miner_reward": nil}, effort(0)},
			"no last":    {map[string]any{"last_miner": nil}, effort(0)},
			"no effort":  {map[string]any{"last_miner_effort": nil}, effort(0)},
			"no own":     {nil, "int 1\npop"},
			"effort":     {nil, effort(math.MaxUint64 - 3000)},
			"rich":       {map[string]any{"miner_reward": uint64(math.MaxUint64)}, effort(0)},
			"nothing":    {map[string]any{"miner_reward": 0}, effort(0)},
			"itself":     {nil, self},
			// The last inner call leaves less than another fee.
			"last":       {map[string]any{"miner_reward": 2_352_619_050}, effort(0)},
			"last more":  {map[string]any{"miner_reward": 2_400_238_100}, effort(0)},
			"itself off": {map[string]any{"last_miner_effort": 6}, self},
			"refuses":    {nil, "txn OnCompletion\nint OptIn\n==\nassert\n" + effort(0)},
		} {
			for _, algo := range []uint64{2e9, math.MaxUint64} {
				run(fmt.Sprintf("mining %s %d", name, algo), func(x *minerWorld) {
					id := x.fake(c.state, c.called)
					x.install(x.written(map[string]any{"miningApplication": uint64(id), "miningToken": uint64(minerShare), "totalDeposited": 1}), 0, 1)
					x.ready(100_000_000)
					ora := uint64(1e12)
					if algo > 2e9 {
						ora = 1
					}
					x.want(true, x.price(ora, algo))
					for i := range 8 {
						x.step(x.mine(1))
						if i == 3 {
							x.want(true, x.transfer(minerIssuer, x.id.Address(), minerShare, 1000))
						}
					}
				})
			}
		}
		// It holds ORA but has not joined the mining application.
		run("mining alone", func(x *minerWorld) {
			first := x.fake(nil, effort(0))
			x.install(x.written(map[string]any{"miningApplication": uint64(first), "totalDeposited": 1}), 0, 1)
			x.want(true, x.pay(0, 5_000_000))
			x.want(false, x.mine(1))
			x.turn()
			x.turn()
			x.want(false, x.mine(1))
		})

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x *minerWorld) {
				r := rand.New(rand.NewPCG(seed, 113))
				x.ready(20_000_000)
				x.want(true, x.price(1e12, 2e9))
				for range 200 {
					who := r.IntN(5)
					switch k := r.IntN(20); {
					case k < 7:
						if r.IntN(3) > 0 {
							x.turn()
						}
						x.step(x.mine(who))
					case k < 10:
						x.step(x.deposit(who, []uint64{r.Uint64N(200_000), minerBox + r.Uint64N(3_000_000)}[r.IntN(2)])...)
					case k < 12:
						x.step(x.withdraw(who, r.Uint64N(10_002), r.Uint64N(10_002)/uint64(1+r.IntN(4))))
					case k < 15:
						x.step(x.repay(who, r.IntN(5), r.Uint64N(1_000_000))...)
					case k < 16:
						x.step(x.config(r.IntN(4)/3, 50_000+r.Uint64N(100_000), 1000+r.Uint64N(19_100), r.Uint64N(20_100)))
					case k < 18:
						x.step(x.price(1e12, 1e9+r.Uint64N(2e9)))
					case k < 19:
						x.step(x.rival(1000 + r.Uint64N(19_001)))
					default:
						x.step(append(x.deposit(who, minerBox+r.Uint64N(1_000_000)), x.rival(20_000), x.mine(who), x.withdraw(who, 10_000, r.Uint64N(10_001)))...)
					}
				}
			})
		}
	})
	p.done(2743)
	t.Log("peak cost without inner calls of applications", alone)
}
