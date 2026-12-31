//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

const (
	clammOwner    = iota // creates the pool and issues the assets
	clammBoss            // is trusted by the configuration
	clammUser            // holds every asset
	clammStranger        // holds nothing
)

// Three copies of this program stand in for the configuration, the identity
// provider and the pool provider of the original. They hold any values, answer
// the identity call with stored bytes and accept every notice. As the pool
// provider it also starts the pool, which only a calling application may do.
// The owner of the pool lends its account for that call and gets it back.
const clammApp = `txn NumAppArgs
bz done
txna ApplicationArgs 0
byte "int"
==
bnz int
txna ApplicationArgs 0
byte "raw"
==
bnz raw
txna ApplicationArgs 0
byte "del"
==
bnz del
txna ApplicationArgs 0
byte "start"
==
bnz start
txna ApplicationArgs 0
byte "peek"
==
bnz peek
txna ApplicationArgs 0
method "getUserShort(address,uint8)(uint8,uint64,uint64,uint64,bool)"
==
bz done
byte "answer"
app_global_get
dup
len
bz silent
log
b done
silent:
pop
b done
int:
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_global_put
b done
raw:
txna ApplicationArgs 1
txna ApplicationArgs 2
app_global_put
b done
del:
txna ApplicationArgs 1
app_global_del
b done
peek:
txn GroupIndex
int 1
-
gloads 255
log
b done
start:
itxn_begin
txna ApplicationArgs 1
btoi
switch none payment
int axfer
itxn_field TypeEnum
txna Assets 0
itxn_field XferAsset
global CurrentApplicationAddress
itxn_field AssetReceiver
b next
payment:
int pay
itxn_field TypeEnum
txna ApplicationArgs 2
btoi
itxn_field Amount
txna Accounts 2
itxn_field Receiver
next:
int 0
itxn_field Fee
itxn_next
none:
int appl
itxn_field TypeEnum
txna Accounts 1
itxn_field Sender
txna Applications 1
itxn_field ApplicationID
int 0
itxn_field Fee
int 3
store 0
more:
load 0
txn NumAppArgs
<
bz back
load 0
txnas ApplicationArgs
itxn_field ApplicationArgs
load 0
int 1
+
store 0
b more
back:
itxn_next
int pay
itxn_field TypeEnum
txna Accounts 1
dup
dup
itxn_field Sender
itxn_field Receiver
itxn_field RekeyTo
int 0
itxn_field Fee
itxn_submit
done:
int 1`

type clamm struct {
	*world
	a, b, lp                basics.AssetIndex
	config, identity, pools basics.AppIndex
	low, high, price        uint64 // in base scale
	fee, class              uint64
	sold                    uint64 // tokens outside of a seeded pool
	kind, seed              uint64 // of the transaction before the start
	payee                   basics.Address
	early                   bool // version 01-06-04, the program of TestM1Pool0604
}

const native = -1

// newCLAMM issues assets with these decimals and starts the applications
// around the pool. A pool of one asset has no second one.
func newCLAMM(w *world, decimals ...int) *clamm {
	w.t.Helper()
	x := &clamm{world: w, low: 800_000_000, high: 1_250_000_000, price: 1_000_000_000, fee: 1_000_000, class: 1, sold: 4_259_681_674, kind: 1, seed: 400_000}
	x.early = bytes.Contains(w.code.approval, []byte("BIATEC-CLAMM-01-06-04"))
	w.id = 1 // the first application created is not the pool
	var group []tx.Transaction
	for i, n := range decimals {
		if n == native {
			continue
		}
		a := tx.Transaction{Type: protocol.AssetConfigTx}
		a.Sender, a.Fee.Raw = w.addrs[clammOwner], 1000
		a.AssetParams.Total, a.AssetParams.Decimals, a.AssetParams.UnitName = ^uint64(0), uint32(n), []string{"ONE", "TWO"}[i]
		group = append(group, a)
	}
	for range 3 {
		a := w.app(clammBoss, "")
		a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, teal(w.t, 11, clammApp), teal(w.t, 11, "int 1")
		a.GlobalStateSchema = basics.StateSchema{NumUint: 8, NumByteSlice: 8}
		group = append(group, a)
	}
	r := w.must("setup.around", group...)
	var assets []basics.AssetIndex
	var apps []basics.AppIndex
	for _, a := range r.Txns {
		if id := a.Txn.ApplyData.ConfigAsset; id != 0 {
			assets = append(assets, id)
		}
		if id := a.Txn.ApplyData.ApplicationID; id != 0 {
			apps = append(apps, id)
			w.addrs = append(w.addrs, id.Address())
		}
	}
	x.config, x.identity, x.pools = apps[0], apps[1], apps[2]
	if decimals[0] != native {
		x.a, assets = assets[0], assets[1:]
	}
	if x.b = x.a; len(decimals) > 1 {
		if x.b = 0; decimals[1] != native {
			x.b = assets[0]
		}
	}
	group = []tx.Transaction{x.gift(x.pools.Address(), 10_000_000)}
	for _, id := range slices.Compact([]basics.AssetIndex{x.a, x.b}) {
		if id != 0 {
			for _, who := range []int{clammUser, clammBoss} {
				group = append(group, w.transfer(who, w.addrs[who], id, 0), w.transfer(clammOwner, w.addrs[who], id, 1<<57))
			}
		}
	}
	w.must("setup.fund", append(group,
		x.tell(x.config, "ef", w.addrs[clammBoss][:]), x.tell(x.config, "u", w.addrs[clammBoss][:]),
		x.tell(x.config, "p", uint64(x.pools)), x.tell(x.config, "i", uint64(x.identity)), x.tell(x.config, "s", uint64(0)),
		x.tell(x.config, "f", full(big.NewInt(200_000_000))), x.answers(user(1, 1, 1, false)))...)
	w.id = 0
	return x
}

func full(n *big.Int) []byte { return n.FillBytes(make([]byte, 32)) }

// user is an answer of the identity provider: class and fee multiplier.
func user(class, times, over uint64, locked bool) []byte {
	b := slices.Concat(unhex("151f7c75"), []byte{1}, word(class), word(times), word(over), []byte{0})
	if locked {
		b[len(b)-1] = 0x80
	}
	return b
}

func (x *clamm) answers(b []byte) tx.Transaction { return x.tell(x.identity, "answer", b) }

func (x *clamm) gift(to basics.Address, n uint64) tx.Transaction {
	a := x.pay(clammOwner, n)
	a.Receiver = to
	return a
}

// tell stores a value in one of the applications around the pool.
func (x *clamm) tell(id basics.AppIndex, key string, v any) tx.Transaction {
	a := x.app(clammBoss, hexOf("del"), []byte(key))
	switch v := v.(type) {
	case uint64:
		a = x.app(clammBoss, hexOf("int"), []byte(key), word(v))
	case []byte:
		a = x.app(clammBoss, hexOf("raw"), []byte(key), v)
	}
	a.ApplicationID = id
	return a
}

// call refers to everything that a method can touch and pays for all inner
// transactions.
func (x *clamm) call(from int, signature string, args ...any) tx.Transaction {
	var raw [][]byte
	for _, v := range args {
		switch v := v.(type) {
		case basics.AppIndex:
			raw = append(raw, word(uint64(v)))
		case basics.AssetIndex:
			raw = append(raw, word(uint64(v)))
		case uint64:
			raw = append(raw, word(v))
		case int:
			raw = append(raw, word(uint64(v)))
		case *big.Int:
			raw = append(raw, full(v))
		case []byte:
			raw = append(raw, v)
		}
	}
	a := x.app(from, method(signature), raw...)
	a.Fee.Raw = 20_000
	a.ForeignApps = []basics.AppIndex{x.config, x.identity, x.pools}
	for _, id := range []basics.AssetIndex{x.a, x.b, x.lp} {
		if id != 0 {
			a.ForeignAssets = append(a.ForeignAssets, id)
		}
	}
	return a
}

// coins tries wrong deposits into a pool of a coin and this asset.
func (x *clamm) coins(id basics.AssetIndex) {
	for i := range 4 {
		for j := range len(x.every()[i]) - 1 {
			for _, change := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { *a = x.transfer(clammUser, x.id.Address(), id, 1_000_000) },
				func(a *tx.Transaction) { *a = x.transfer(clammUser, x.addrs[clammBoss], id, 1_000_000) },
				func(a *tx.Transaction) { *a = x.gift(x.addrs[clammBoss], 1_000_000) },
				func(a *tx.Transaction) { *a = x.call(clammUser, "getCurrentPrice()uint64") },
				func(a *tx.Transaction) { a.Sender = x.addrs[clammBoss] },
				func(a *tx.Transaction) { a.Amount.Raw, a.AssetAmount = 0, 0 },
			} {
				group := slices.Clone(x.every()[i])
				change(&group[j])
				x.step(group...)
			}
		}
	}
}

const (
	clammBootstrap  = "bootstrap(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64"
	clammRegister   = "bootstrapStep2()void"
	clammAdd        = "addLiquidity(uint64,uint64,txn,txn,uint64,uint64,uint64)uint64"
	clammRemove     = "removeLiquidity(uint64,uint64,axfer,uint64,uint64,uint64)uint256"
	clammTake       = "removeLiquidityAdmin(uint64,uint64,uint64,uint64,uint256)uint256"
	clammReconcile  = "reconcileLiquidity(uint64,uint64,uint64,uint64)uint256"
	clammSwap       = "swap(uint64,uint64,uint64,txn,uint64,uint64,uint64)uint256"
	clammDistribute = "distributeExcessAssets(uint64,uint64,uint64,uint256,uint256)uint256"
	clammWithdraw   = "withdrawExcessAssets(uint64,uint64,uint64,uint64,uint64)uint64"
	clammOnline     = "sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void"
	clammOffline    = "sendOfflineKeyRegistration(uint64)void"
	clammCall       = "doAppCall(uint64,(uint64,byte[32],uint64,uint64,string),uint64[],uint64[],address[],byte[][])void"
	clammStatus     = "status(uint64,uint64,uint64,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	clammUpdate     = "updateApplication(uint64,byte[])void"
)

func (x *clamm) born() tx.Transaction {
	a := x.create(10, 11, 0, 0, method("createApplication()void"))
	a.ExtraProgramPages = 3
	return a
}

// start is the group in which the pool provider starts the pool.
func (x *clamm) start() []tx.Transaction {
	lend := x.gift(x.addrs[clammOwner], 0)
	lend.RekeyTo = x.pools.Address()
	inner := x.call(clammBoss, clammBootstrap, x.a, x.b, x.config, x.pools, x.fee, x.low, x.high, x.price, x.class)
	inner.ApplicationArgs = append([][]byte{[]byte("start"), word(x.kind), word(x.seed)}, inner.ApplicationArgs...)
	if inner.ApplicationID = x.pools; x.payee.IsZero() {
		x.payee = x.id.Address()
	}
	inner.Accounts = []basics.Address{x.addrs[clammOwner], x.payee}
	inner.ForeignApps = []basics.AppIndex{x.id, x.config}
	return []tx.Transaction{lend, inner}
}

// open deploys the pool through the real methods.
func (x *clamm) open() *clamm {
	x.t.Helper()
	if r := x.runAt(0, "deploy", x.born()); r.FailureMessage != "" {
		x.t.Fatal(r.FailureMessage)
	}
	x.addrs = append(x.addrs, x.id.Address())
	x.must("start", x.start()...)
	x.lp = basics.AssetIndex(x.state()["lp"].Uint)
	x.must("ready", x.gift(x.id.Address(), 1_000_000), x.call(clammStranger, clammRegister), x.transfer(clammUser, x.addrs[clammUser], x.lp, 0))
	return x
}

// seeded installs the program over the state of a pool after one deposit and
// one swap, with other 32-byte numbers for some keys. The user holds nearly
// all tokens. The assets are worth the same as in the real pool.
func (x *clamm) seeded(change map[string]*big.Int) *clamm {
	x.t.Helper()
	x.id = 1
	token := tx.Transaction{Type: protocol.AssetConfigTx}
	token.Sender, token.Fee.Raw = x.addrs[clammOwner], 1000
	token.AssetParams.Total, token.AssetParams.Decimals = 18_000_000_000_000_000_000, 6
	x.lp = x.must("setup.token", token).Txns[0].Txn.ApplyData.ConfigAsset
	x.id = 0
	init := setGlobal("s", "byte 0x80") + setGlobal("scver", "byte \"BIATEC-CLAMM-01-06-08\"")
	for _, e := range []struct {
		key string
		n   uint64
	}{{"a", uint64(x.a)}, {"b", uint64(x.b)}, {"lp", uint64(x.lp)}, {"bc", uint64(x.config)}, {"c", 1}, {"f", 1_000_000}, {"pMin", x.low}, {"pMax", x.high}, {"price", 937_271_006}, {"scale", 1_000_000_000}} {
		init += setGlobal(e.key, "int "+fmt.Sprint(e.n))
	}
	for _, e := range []struct {
		key string
		n   int64
	}{{"ab", 0x895ebd8c00}, {"bb", 0x491a1d4f08}, {"L", 0x3dfe1851318}, {"Lu", 0x13c3f301}, {"Lb", 0x4f0fcc1}, {"ad", 1000}, {"bd", 1000}, {"pMinS", 0x354fe036}, {"pMaxS", 0x42a3d844}} {
		n := big.NewInt(e.n)
		if v := change[e.key]; v != nil {
			n = v
		}
		init += setGlobal(e.key, tealBytes(full(n)))
	}
	a := x.born()
	a.ApplicationArgs = nil
	a.ApprovalProgram = teal(x.t, 10, "txn ApplicationID\nbz init\ntxn NumAppArgs\nbz ready\n"+opt+"\nb ready\ninit:\n"+init+"\nready:\nint 1")
	a.ClearStateProgram = teal(x.t, 10, "int 1")
	x.must("setup.create", a)
	x.addrs = append(x.addrs, x.id.Address())
	group := []tx.Transaction{x.gift(x.id.Address(), 1_400_000), x.transfer(clammUser, x.addrs[clammUser], x.lp, 0), x.transfer(clammOwner, x.addrs[clammUser], x.lp, x.sold)}
	for _, h := range []struct {
		id basics.AssetIndex
		n  uint64
	}{{x.a, 590_000_000}, {x.b, 313_970_741}, {x.lp, 18_000_000_000_000_000_000 - x.sold}} {
		join := x.app(clammOwner, "01")
		join.ForeignAssets, join.Fee.Raw = []basics.AssetIndex{h.id}, 2000
		group = append(group, join, x.transfer(clammOwner, x.id.Address(), h.id, h.n))
	}
	x.must("setup.fill", group...)
	b := x.app(clammOwner, "")
	b.OnCompletion, b.ApprovalProgram, b.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	x.must("setup.update", b)
	return x
}

// tryStart starts the pool. If the pool refuses, its own last instruction is
// the place of the failure, not the one of the provider. If the provider fails,
// there is no place.
func (x *clamm) tryStart(group []tx.Transaction) bool {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if r.FailureMessage == "" {
		return true
	}
	at := &x.records[len(x.records)-1].InnerFailurePC
	if *at = -1; strings.Contains(r.FailureMessage, " failed: logic eval error") {
		calls := r.Txns[1].Trace.InnerTraces
		trace := calls[len(calls)-1].ApprovalProgramTrace
		*at = trace[len(trace)-1].PC
	}
	return false
}

// direct starts a pool that names no provider, which needs none. The program
// then runs as an outer call, which the coverage counts.
func (x *clamm) direct() {
	x.t.Helper()
	if x.a == x.b {
		x.low = x.high
	}
	x.pools = 0
	x.must("setup.p", x.tell(x.config, "p", uint64(0)))
	x.runAt(0, "deploy", x.born())
	x.addrs = append(x.addrs, x.id.Address())
	for i := range 2 { // the second time it fails
		if x.step(x.pay(clammUser, 400_000), x.call(clammOwner, clammBootstrap, x.a, x.b, x.config, 0, x.fee, x.low, x.high, x.price, x.class)) != (i == 0) {
			x.t.Fatal("start", i)
		}
	}
}

func (x *clamm) deposit(id basics.AssetIndex, n uint64) tx.Transaction {
	if id == 0 {
		return x.pay(clammUser, n)
	}
	return x.transfer(clammUser, x.id.Address(), id, n)
}

func (x *clamm) add(n, m uint64) []tx.Transaction {
	return []tx.Transaction{x.deposit(x.a, n), x.deposit(x.b, m), x.call(clammUser, clammAdd, x.config, x.identity, x.a, x.b, x.lp)}
}

func (x *clamm) remove(n uint64) []tx.Transaction {
	return []tx.Transaction{x.deposit(x.lp, n), x.call(clammUser, clammRemove, x.config, x.identity, x.a, x.b, x.lp)}
}

func (x *clamm) swap(id basics.AssetIndex, n, least uint64) []tx.Transaction {
	return []tx.Transaction{x.deposit(id, n), x.call(clammUser, clammSwap, x.config, x.identity, x.pools, x.a, x.b, least)}
}

func (x *clamm) good(group ...tx.Transaction) {
	x.t.Helper()
	if !x.step(group...) {
		x.t.Fatalf("%s: %s", x.arm, x.records[len(x.records)-1].Failure)
	}
}

// reconcile books the liquidity that belongs to nobody. The earlier version has
// no such method.
func (x *clamm) reconcile() {
	x.t.Helper()
	if x.step(x.call(clammBoss, clammReconcile, x.config, x.a, x.b, x.lp)) == x.early {
		x.t.Fatalf("%s: %s", x.arm, x.records[len(x.records)-1].Failure)
	}
}

func TestM1Biatec(t *testing.T) {
	p := newPilotIn(t, "AGPL-3.0/biatec/pilots.csv", "P6", "biatec", pair{audit(t, poolDigest), []byte{10}})
	// Other chains with this genesis name their coin differently.
	home := gh
	defer func() { gh = home }()
	for name, hash := range map[string]string{"Voi": "af6d1f49023c8167bf90567388da2748f0972f0710987fe7c513af9e7b9e58e9", "Aramid": "3e0790549260c7f2d82897c8133edd6df34fb97983c89f8eec5c10e172fdb44f"} {
		copy(gh[:], unhex(hash))
		p.run("chain-"+name, func(w *world) {
			x := newCLAMM(w, native)
			x.direct()
			if got := x.account(x.id.Address()).AssetParams[basics.AssetIndex(x.state()["lp"].Uint)]; got.UnitName != name || got.AssetName != "b"+name {
				t.Fatalf("%+v", got)
			}
		})
	}
	gh = home
	p.parallel(func() { clammScenarios(p) })
	// The last name of the coin is never used, the second asset always exists in
	// a pool of two, and no deposit has a third kind.
	p.done(1304, 1305, 1306, 1424, 1945, 1946, 2093, 2094)
}

// TestM1Pool0604 runs the same scenarios on the earlier version of the pool, and
// more for the code that only it has.
func TestM1Pool0604(t *testing.T) {
	p := newPilotIn(t, "AGPL-3.0/biatec/pilots.csv", "biatec0604", "biatec0604", pair{audit(t, earlyDigest), []byte{10}})
	home := gh
	defer func() { gh = home }()
	copy(gh[:], unhex("af6d1f49023c8167bf90567388da2748f0972f0710987fe7c513af9e7b9e58e9"))
	p.run("chain", func(w *world) { // every coin has the name of the one of Algorand
		x := newCLAMM(w, native)
		x.direct()
		if got := x.account(x.id.Address()).AssetParams[basics.AssetIndex(x.state()["lp"].Uint)]; got.UnitName != "Algo" || got.AssetName != "bAlgo" {
			t.Fatalf("%+v", got)
		}
	})
	gh = home
	p.parallel(func() { clammScenarios(p); earlyScenarios(p) })
	// Four instructions as in the later version. A list for the inner call always
	// fails at the field of the applications, so nothing after it runs.
	dead := []int{1205, 1211, 1329, 1817, 1818, 1965, 1966, 6230, 6232, 6234, 6236, 6238, 6240, 6242, 6244, 6246, 6247, 6248, 6250, 6251}
	dead = append(dead, 6252, 6253, 6254, 6256, 6257, 6258, 6261, 6263, 6265, 6267, 6269, 6272, 6273, 6275, 6276, 6278)
	p.done(dead...)
}

const earlyDigest = "d5af0104faa636835883acc9096d9908b4a1e2caa6fe8d662e62b141ec8b41b1"

func earlyScenarios(p *pilot) {
	// The second asset must be the newer one, unless one of them is the coin.
	p.run("order", func(w *world) {
		x := newCLAMM(w, 6, 6)
		x.runAt(0, "deploy", x.born())
		x.addrs = append(x.addrs, x.id.Address())
		x.a, x.b = x.b, x.a
		if x.tryStart(x.start()) {
			w.t.Fatal("started")
		}
		x.low, x.high = x.high, x.low // two faults
		if x.tryStart(x.start()) {
			w.t.Fatal("started")
		}
	})
	// The executive takes more than there is of the second asset.
	p.run("scarce", func(w *world) {
		x := newCLAMM(w, 6, 6).seeded(map[string]*big.Int{"L": big.NewInt(1_000_000), "Lb": big.NewInt(1_500_000), "ab": new(big.Int)})
		x.must("setup.more", x.deposit(x.b, 2_000_000_000))
		x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, new(big.Int)))
		x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, big.NewInt(1_000_001)))
		x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, big.NewInt(1_000_000)))
	})
	// The discriminant is just above 64 bytes, and just below.
	for i := range int64(2) {
		p.run(fmt.Sprintf("discriminant-%d", i), func(w *world) {
			x := newCLAMM(w, 6, 6)
			x.low, x.high = 1_000_000_000, 1_000_000_000
			deposit, out := big.NewInt(1_000_000_000), new(big.Int).SetUint64(x.sold*1000)
			// The whole first asset comes with the deposit, so its part is all of the
			// liquidity. The discriminant is the square of that part and the tokens.
			y := minus(new(big.Int).Lsh(big.NewInt(1), 256), sum(deposit, out, big.NewInt(i)))
			x.seeded(map[string]*big.Int{"ab": new(big.Int), "bb": y, "L": y, "Lu": new(big.Int)})
			if x.step(x.add(1_000_000, 0)...) != (i == 1) {
				w.t.Fatal(x.records[len(x.records)-1].Failure)
			}
		})
	}
	// Tokens for deposits into a pool with fees, computed again from the source.
	for i := range uint64(6) {
		p.run(fmt.Sprintf("share-%d", i), func(w *world) {
			x := newCLAMM(w, 6, 6)
			random := rand.New(rand.NewPCG(i, 4))
			switch x.fee = 100_000_000; i % 3 {
			case 1:
				x.low, x.high = 999_999_999, 1_000_000_001
			case 2:
				x.low, x.high, x.price = 1_000_000_000, 1_000_000_000, 1_000_000_000
			}
			x.open()
			x.good(x.add(500_000_000, 400_000_000)...)
			for range 25 {
				n, m := random.Uint64N(1<<(1+random.IntN(33))), random.Uint64N(1<<(1+random.IntN(33)))
				switch random.IntN(4) {
				case 0:
					x.step(x.swap(x.a, 1+n, 0)...)
				case 1:
					x.step(x.swap(x.b, 1+n, 0)...)
				case 2:
					n = 0
				case 3:
					m = 0
				}
				x.deposits(n, m)
				x.deposits(m, n)
			}
			x.step(x.remove(x.account(x.addrs[clammUser]).Assets[x.lp].Amount)...)
			x.deposits(1000, 1000)
		})
	}
	// A payment with a list. The original gives each list to the inner call as
	// one value. Only a single account has the right length for that, and the
	// numbers of the applications have the wrong kind in any case.
	p.run("lists", func(w *world) {
		x := newCLAMM(w, 6, 6).open()
		x.good(x.add(500_000_000, 400_000_000)...)
		list := func(size int, items ...[]byte) []byte {
			return append([]byte{0, byte(len(items))}, slices.Concat(items...)...)
		}
		who := x.addrs[clammUser]
		none, app, asset, account := []byte{0, 0}, list(8, word(uint64(x.identity))), list(8, word(uint64(x.a))), list(32, who[:])
		for _, pay := range []uint64{0, 5, 1 << 60} {
			for _, id := range []basics.AppIndex{x.identity, 9999, 0} {
				for i := range 8 {
					a := x.sends(order(pay, who, id, 1000, "note"), []byte("hello"), []byte("there"))
					for j, v := range [][]byte{app, asset, account} {
						if i>>j&1 == 1 {
							a.ApplicationArgs[3+j] = v
						}
					}
					x.step(a)
				}
			}
		}
		for _, bad := range [][]byte{{0, 0, 1}, append([]byte{0, 0}, make([]byte, 7)...), append([]byte{0, 0}, make([]byte, 8)...), append([]byte{0, 0}, make([]byte, 31)...), append([]byte{0, 0}, make([]byte, 32)...), list(32, who[:], who[:]), none} {
			for j := range 3 {
				a := x.sends(order(5, who, x.identity, 1000, "note"), []byte("hello"), []byte("there"))
				a.ApplicationArgs[3+j] = bad
				x.step(a)
			}
		}
		// Every fault of the short form again behind a list with one account.
		good := order(5, who, x.identity, 1000, "a note")
		for n := range len(good) {
			a := x.sends(good[:n], []byte("a"), []byte("b"))
			x.step(a)
			a.ApplicationArgs[5] = account
			x.step(a)
		}
		for _, args := range [][]byte{nil, {0}, {0, 2}, {0, 2, 0}, {0, 0, 0, 0}, {0, 2, 0, 4}, {0, 2, 0, 4, 0}, {0, 2, 0, 4, 0, 5}, {0, 2, 0, 4, 0, 6, 0}, {0, 2, 0, 4, 0, 6, 0, 0}, {0, 2, 0, 4, 0, 6, 0, 0, 0}, {0, 2, 0, 4, 0, 6, 0, 0, 0, 0}, {0, 2, 0, 4, 0, 7, 0, 0, 0, 0}, {0, 0, 0, 4, 0, 6, 0, 0, 0, 0}, {0, 2, 0, 4, 0, 6, 0, 5}, {0, 2, 0, 4, 0, 6, 0, 0, 0, 9}} {
			for _, v := range [][]byte{none, account} {
				a := x.sends(good, []byte("a"))
				a.ApplicationArgs[5], a.ApplicationArgs[6] = v, args
				x.step(a)
			}
		}
		x.step(x.sends(order(5, who, x.identity, 1000, ""), []byte("a"), []byte("b"))) // no note
		for _, n := range []int{1024, 1025} {
			long := append(good[:58:58], append([]byte{byte(n >> 8), byte(n)}, make([]byte, n)...)...)
			x.step(x.sends(long, []byte("a"), []byte("b")))
		}
		for n := range 4 {
			x.step(x.sends(good, [][]byte{[]byte("a"), []byte("b"), []byte("c")}[:n]...))
		}
	})
}

// deposits adds this much and compares the tokens with a model of the formula.
func (x *clamm) deposits(n, m uint64) {
	x.t.Helper()
	read := func(key string) *big.Int { return new(big.Int).SetBytes([]byte(x.state()[key].Bytes)) }
	base := big.NewInt(1000)
	tokens := func() uint64 { return x.account(x.addrs[clammUser]).Assets[x.lp].Amount }
	held, before, users := tokens(), read("L"), read("Lu")
	out := over(big.NewInt(1), new(big.Int).SetUint64(held), base)
	if !x.step(x.add(n, m)...) {
		return
	}
	added := minus(read("L"), before)
	want := added
	if held > 0 {
		in, side := n, "ab"
		if n == 0 {
			in, side = m, "bb"
		}
		part := over(read(side), new(big.Int).SetUint64(in), base, read("L"))
		// The larger root of X*X + X*(out+users-part) - part*out.
		gap := minus(part, sum(out, users))
		next := sum(over(big.NewInt(1), gap, gap), over(big.NewInt(1), big.NewInt(4), part, out))
		next.Sqrt(next)
		if next = over(big.NewInt(2), sum(next, gap)); next.Sign() > 0 && next.Cmp(added) < 0 {
			want = next
		}
	}
	if got := tokens() - held; got != max(1, over(base, want).Uint64()) {
		x.t.Fatalf("%d tokens for %d and %d, want %d", got, n, m, over(base, want))
	}
}

// The methods that only calculate, with the number of their arguments.
var clammMath = []struct {
	sig string
	n   int
}{
	{"calculateLiquidityFlatPrice(uint256,uint256,uint256)uint256", 3},
	{"calculateLiquidityD(uint256,uint256,uint256,uint256,uint256,uint256)uint256", 6},
	{"calculateLiquidityWithD(uint256,uint256,uint256,uint256,uint256)uint256", 5},
	{"calculatePrice(uint256,uint256,uint256,uint256,uint256)uint256", 5},
	{"calculateAssetBWithdrawOnAssetADeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256", 6},
	{"calculateAssetAWithdrawOnAssetBDeposit(uint256,uint256,uint256,uint256,uint256,uint256)uint256", 6},
	{"calculateAssetAWithdrawOnLpDeposit(uint256,uint256,uint256)uint256", 3},
	{"calculateAssetBDepositOnAssetADeposit(uint256,uint256,uint256,uint256)uint256", 4},
	{"calculateAssetADepositOnAssetBDeposit(uint256,uint256,uint256,uint256)uint256", 4},
}

// clammEdges are more arguments by their number, as powers of two. Minus one
// is zero and 256 the largest number. The first three vectors of six exceed the
// width of the original with products of 66, 66 and 65 bytes, the next six reach
// each other limit of the square root. The vector of three needs 301 bits.
var clammEdges = map[int][][6]int{
	3: {{100, 200, 100}, {100, 200, -1}},
	6: {{200, -1, 120, 0, 0, 0}, {170, 170, 0, 0, 180, 200}, {255, 255, 0, 200, 0, 0},
		{256, 256, 0, 0, 0, 0}, {200, 200, 0, 0, 110, 0}, {200, 256, 0, 0, -1, 0}, {200, 256, -1, 0, 0, 0}, {200, 256, -1, 0, -1, 0}, {-1, 245, 0, 0, 0, 0},
		{-1, -1, -1, 0, 1, -1}, {254, -1, 30, -1, 0, 254}, {0, 0, 0, 0, 0, -1}, {30, 30, 30, -1, -1, 30}},
}

func key(n int) []byte { return append([]byte{0, byte(n)}, bytes.Repeat([]byte{7}, n)...) }

// order is the second argument of doAppCall.
func order(pay uint64, to basics.Address, id basics.AppIndex, fee uint64, note string) []byte {
	return slices.Concat(word(pay), to[:], word(uint64(id)), word(fee), []byte{0, 58, 0, byte(len(note))}, []byte(note))
}

func (x *clamm) sends(order []byte, args ...[]byte) tx.Transaction {
	none := []byte{0, 0}
	a := x.call(clammBoss, clammCall, x.config, order, none, none, none, encode(x.t, "byte[][]", args))
	a.Accounts = []basics.Address{x.addrs[clammUser]}
	return a
}

func (x *clamm) upgrade() tx.Transaction {
	a := x.call(clammBoss, clammUpdate, x.config, append([]byte{0, 3}, "new"...))
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	return a
}

// every is one good group for each method. All succeed in this order.
func (x *clamm) every() [][]tx.Transaction {
	one := func(from int, signature string, args ...any) []tx.Transaction {
		return []tx.Transaction{x.call(from, signature, args...)}
	}
	reconcile, note := one(clammBoss, clammReconcile, x.config, x.a, x.b, x.lp), [][]byte{[]byte("hello")}
	if x.early { // it has no such method and always sends two arguments
		reconcile, note = one(clammBoss, "getLPTokenId()uint64"), append(note, []byte("there"))
	}
	groups := [][]tx.Transaction{
		x.add(3_000_000, 2_000_000), x.remove(1_000_000), x.swap(x.a, 1_000_000, 1), x.swap(x.b, 1_000_000, 1),
		one(clammBoss, clammTake, x.config, x.a, x.b, x.lp, big.NewInt(2_000_000)),
		reconcile,
		{x.deposit(x.b, 1000), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(1), big.NewInt(1_000_000))},
		{x.deposit(x.a, 700), x.deposit(x.b, 700), x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 700, 700)},
		one(clammBoss, clammOnline, x.config, key(32), key(32), key(64), 1, 1000, 30, 5000),
		one(clammBoss, clammOffline, x.config),
		{x.sends(order(5, x.addrs[clammUser], x.identity, 1000, "note"), note...)},
		{x.sends(order(0, x.addrs[clammUser], x.identity, 0, ""), []byte("del"), []byte("x"))},
		{x.upgrade()},
		one(clammStranger, clammStatus, x.config, x.a, x.b, x.lp),
		one(clammStranger, "getRealAssetBalance(uint64)uint64", x.b),
		one(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.lp, big.NewInt(5)),
		one(clammStranger, "getCurrentPrice()uint64"), one(clammStranger, "getPriceDivider()uint64"), one(clammStranger, "getLPTokenId()uint64"),
	}
	for _, m := range clammMath {
		var args []any
		for i := range m.n {
			args = append(args, big.NewInt(int64(1_000_000_000+i*1_000_000)))
		}
		groups = append(groups, one(clammStranger, m.sig, args...))
	}
	return groups
}

// with is a copy of the group with other arguments of its last call.
func with(group []tx.Transaction, change func(args [][]byte) [][]byte) []tx.Transaction {
	out := slices.Clone(group)
	last := &out[len(out)-1]
	last.ApplicationArgs = change(slices.Clone(last.ApplicationArgs))
	return out
}

func setArg(i int, v []byte) func([][]byte) [][]byte {
	return func(args [][]byte) [][]byte { args[i] = v; return args }
}

// clammModel computes a pool with big numbers from the published formulas. Each
// division rounds down.
type clammModel struct{ low, high, x, y, liquidity, users, fees *big.Int }

func newModel(low, high uint64) *clammModel {
	return &clammModel{big.NewInt(int64(low)), big.NewInt(int64(high)), new(big.Int), new(big.Int), new(big.Int), new(big.Int), new(big.Int)}
}

var clammOne = big.NewInt(1_000_000_000)

// over divides the product of the numbers.
func over(by *big.Int, numbers ...*big.Int) *big.Int {
	n := big.NewInt(1)
	for _, v := range numbers {
		n.Mul(n, v)
	}
	return n.Quo(n, by)
}

func sum(numbers ...*big.Int) *big.Int {
	n := new(big.Int)
	for _, v := range numbers {
		n.Add(n, v)
	}
	return n
}

func minus(a, b *big.Int) *big.Int { return new(big.Int).Sub(a, b) }

func (m *clammModel) roots() (*big.Int, *big.Int) {
	low, high := over(big.NewInt(1), m.low, clammOne), over(big.NewInt(1), m.high, clammOne)
	return low.Sqrt(low), high.Sqrt(high)
}

// grow solves the quadratic equation of the pool and returns the new part.
func (m *clammModel) grow() *big.Int {
	low, high := m.roots()
	var args [][]byte
	for _, v := range []*big.Int{m.x, m.y, m.low, m.high, low, high} {
		args = append(args, full(v))
	}
	d := new(big.Int).SetBytes([]byte(referenceD(args))[4:])
	ratio := over(high, big.NewInt(2), low, clammOne)
	next := over(minus(sum(clammOne, clammOne), ratio), clammOne, sum(over(clammOne, m.x, low), over(high, m.y, clammOne), d))
	gain := minus(next, m.liquidity)
	m.liquidity = next
	return gain
}

func (m *clammModel) price() *big.Int {
	low, high := m.roots()
	return over(sum(m.x, over(high, m.liquidity, clammOne)), sum(m.y, over(clammOne, m.liquidity, low)), clammOne)
}

func (m *clammModel) matches(x *clamm, tokens uint64) {
	x.t.Helper()
	got := x.state()
	for key, want := range map[string]*big.Int{"ab": m.x, "bb": m.y, "L": m.liquidity, "Lu": m.users, "Lb": m.fees} {
		if got[key].Bytes != string(full(want)) {
			x.t.Fatalf("%s is %x, want %x", key, got[key].Bytes, want)
		}
	}
	if got["price"].Uint != m.price().Uint64() {
		x.t.Fatalf("price %d, want %d", got["price"].Uint, m.price())
	}
	if held := x.account(x.addrs[clammUser]).Assets[x.lp].Amount; held != tokens {
		x.t.Fatalf("%d tokens, want %d", held, tokens)
	}
}

func clammScenarios(p *pilot) {
	most := bytes.Repeat([]byte{255}, 32)
	// pool is a running pool with two deposits, and some fees after a swap.
	pool := func(w *world, decimals ...int) *clamm {
		x := newCLAMM(w, decimals...).open()
		x.good(x.add(500_000_000, 400_000_000)...)
		x.good(x.swap(x.a, 90_000_000, 1)...)
		return x
	}
	p.run("every", func(w *world) {
		x := pool(w, 6, 6)
		for _, group := range x.every() {
			x.good(group...)
		}
	})
	// A deposit and a trade in each direction with expected numbers.
	p.run("model", func(w *world) {
		x := newCLAMM(w, 6, 6).open()
		m := newModel(x.low, x.high)
		base := big.NewInt(1000) // one unit has three decimals less
		m.x, m.y = over(big.NewInt(1), big.NewInt(500_000_000), base), over(big.NewInt(1), big.NewInt(400_000_000), base)
		tokens := over(base, m.grow()).Uint64()
		x.good(x.add(500_000_000, 400_000_000)...)
		m.matches(x, tokens)
		low, high := m.roots()
		both := over(clammOne, low, high)
		for i, n := range []int64{90_000_000, 20_000_000} {
			in := over(big.NewInt(1), big.NewInt(n), base)
			net := over(clammOne, in, minus(clammOne, big.NewInt(1_000_000)))
			most := over(clammOne, over(clammOne, both, net), m.liquidity)
			var due *big.Int
			if i == 0 {
				due = over(sum(over(clammOne, net, high), over(clammOne, m.x, high), m.liquidity), sum(most, over(clammOne, over(clammOne, high, net), m.y)), clammOne)
			} else {
				share := over(clammOne, net, m.liquidity)
				due = over(sum(over(clammOne, both, m.liquidity), over(clammOne, high, net), over(clammOne, high, m.y)), sum(share, over(clammOne, over(clammOne, high, net), m.x)), clammOne)
			}
			units := over(base, due)
			if over(big.NewInt(1), units, base).Cmp(due) != 0 { // the pool keeps one more unit
				units.Sub(units, big.NewInt(1))
			}
			out := over(big.NewInt(1), units, base)
			if i == 0 {
				m.x, m.y = sum(m.x, in), minus(m.y, out)
			} else {
				m.x, m.y = minus(m.x, out), sum(m.y, in)
			}
			gain := m.grow()
			users := over(clammOne, gain, big.NewInt(800_000_000)) // Biatec takes 20 percent
			m.users, m.fees = sum(m.users, users), sum(m.fees, minus(gain, users))
			id := []basics.AssetIndex{x.a, x.b}[i]
			if x.step(x.swap(id, uint64(n), units.Uint64()+1)...) {
				w.t.Fatal("less than the minimum")
			}
			r := x.run(fmt.Sprintf("trade-%d", i), x.swap(id, uint64(n), units.Uint64())...)
			if r.FailureMessage != "" || r.Txns[1].Txn.EvalDelta.Logs[0] != "\x15\x1f\x7c\x75"+string(full(units)) {
				w.t.Fatalf("%s, want %d units", r.FailureMessage, units)
			}
			m.matches(x, tokens)
		}
	})
	// Each method with other arguments, in the wrong number and length.
	for part := range 4 {
		p.run(fmt.Sprintf("forms-%d", part), func(w *world) {
			x := pool(w, 6, 6)
			for i := range x.every() {
				if i%4 != part {
					continue
				}
				n := len(x.every()[i][len(x.every()[i])-1].ApplicationArgs)
				x.step(with(x.every()[i], func(args [][]byte) [][]byte { // the first check decides
					for j := range args[1:] {
						args[j+1] = make([]byte, 33)
					}
					return args
				})...)
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.CloseOutOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
					group := slices.Clone(x.every()[i])
					last := &group[len(group)-1]
					if last.OnCompletion == oc {
						continue
					}
					last.OnCompletion, last.ApprovalProgram, last.ClearStateProgram = oc, nil, nil
					if oc == tx.UpdateApplicationOC {
						last.ApprovalProgram, last.ClearStateProgram = w.code.approval, w.code.clear
					}
					x.step(group...)
				}
				x.step(with(x.every()[i], func(args [][]byte) [][]byte { return append(args, []byte("more")) })...)
				for j := range n {
					x.step(with(x.every()[i], func(args [][]byte) [][]byte { return args[:j] })...)
					old := x.every()[i]
					arg := old[len(old)-1].ApplicationArgs[j]
					next := slices.Clone(arg)
					next[len(next)-1]++
					for _, v := range [][]byte{nil, {5}, arg[:len(arg)-1], append(slices.Clone(arg), 0), next, make([]byte, len(arg)), bytes.Repeat([]byte{255}, len(arg))} {
						x.step(with(x.every()[i], setArg(j, v))...)
					}
				}
			}
		})
	}
	p.run("born", func(w *world) {
		x := newCLAMM(w, 6, 6)
		for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
			a := x.born()
			a.OnCompletion = oc
			x.step(a)
		}
		for _, args := range [][][]byte{nil, {}, {{1}}, {unhex("d1717fe5")}} {
			a := x.born()
			a.ApplicationArgs = args
			x.step(a)
		}
		for n := range uint64(3) {
			a := x.born()
			a.GlobalStateSchema.NumUint = n
			x.step(a)
		}
		for n := range uint64(5) {
			a := x.born()
			a.GlobalStateSchema.NumByteSlice = n
			x.step(a)
		}
		if w.id != 0 {
			w.t.Fatal("created")
		}
		x.open()
	})
	// Every method before the pool has started, when the state has no entries.
	p.run("fresh", func(w *world) {
		x := newCLAMM(w, 6, 6)
		x.runAt(0, "deploy", x.born())
		x.addrs = append(x.addrs, x.id.Address())
		x.must("rich", x.gift(x.id.Address(), 2_000_000))
		x.step(x.call(clammUser, clammRegister))
		for i := range x.every() {
			x.step(x.every()[i]...)
			zero := with(x.every()[i], func(args [][]byte) [][]byte {
				for j := range args {
					if len(args[j]) == 8 {
						args[j] = make([]byte, 8)
					}
				}
				return args
			})
			x.step(zero...)
		}
	})
	// Small schemas fail at the first entry that has no room.
	for n := range uint64(13) {
		p.run(fmt.Sprintf("room-%d", n), func(w *world) {
			x := newCLAMM(w, 6, 6)
			a := x.born()
			if n < 7 {
				a.GlobalStateSchema.NumUint = 3 + n
			} else {
				a.GlobalStateSchema.NumByteSlice = n - 2
			}
			x.runAt(0, "deploy", a)
			x.tryStart(x.start())
		})
	}
	// Starts that the pool refuses.
	p.run("start", func(w *world) {
		x := newCLAMM(w, 6, 6)
		x.runAt(0, "deploy", x.born())
		x.addrs = append(x.addrs, x.id.Address())
		fails := func(change func(y *clamm), group func(g []tx.Transaction)) {
			w.t.Helper()
			y := *x
			if change != nil {
				change(&y)
			}
			g := y.start()
			if group != nil {
				group(g)
			}
			if y.tryStart(g) {
				w.t.Fatal("started")
			}
			x.world.records = y.world.records
		}
		direct := x.call(clammBoss, clammBootstrap, x.a, x.b, x.config, x.pools, x.fee, x.low, x.high, x.price, x.class)
		x.step(direct)
		x.step(x.pay(clammUser, 400_000), direct)
		x.step(x.pay(clammUser, 400_000), x.call(clammOwner, clammBootstrap, x.a, x.b, x.config, 0, x.fee, x.low, x.high, x.price, x.class))
		fails(func(y *clamm) { y.kind = 0 }, nil)
		fails(func(y *clamm) { y.kind = 2 }, nil)
		fails(func(y *clamm) { y.payee = x.addrs[clammUser] }, nil)
		fails(func(y *clamm) { y.seed-- }, nil)
		fails(nil, func(g []tx.Transaction) { g[1].Accounts[0] = x.pools.Address() }) // not the creator
		fails(func(y *clamm) { y.high = 0 }, nil)
		fails(func(y *clamm) { y.low = y.high + 1 }, nil)
		fails(func(y *clamm) { y.b = y.a }, nil)
		fails(func(y *clamm) { y.fee = 100_000_001 }, nil)
		fails(func(y *clamm) { y.config = 0 }, nil)
		fails(func(y *clamm) { y.config = y.identity }, func(g []tx.Transaction) { g[1].ForeignApps = append(g[1].ForeignApps, x.identity) })
		fails(nil, func(g []tx.Transaction) { g[1].ForeignApps = g[1].ForeignApps[:1] })
		fails(nil, func(g []tx.Transaction) { g[1].ForeignAssets = nil })
		fails(nil, func(g []tx.Transaction) { g[1].ForeignAssets = g[1].ForeignAssets[:1] })
		for j := 4; j < 13; j++ { // each argument that is no number
			fails(nil, func(g []tx.Transaction) { g[1].ApplicationArgs[j] = make([]byte, 9) })
			fails(nil, func(g []tx.Transaction) { g[1].ApplicationArgs = g[1].ApplicationArgs[:j] })
		}
		for _, v := range []any{nil, uint64(x.config), []byte("x")} {
			x.must("setup.p", x.tell(x.config, "p", v))
			fails(nil, nil)
		}
		x.must("setup.p", x.tell(x.config, "p", uint64(x.pools)))
		for _, v := range []any{nil, uint64(1), []byte("x")} {
			x.must("setup.s", x.tell(x.config, "s", v))
			fails(nil, nil)
		}
		x.must("setup.s", x.tell(x.config, "s", uint64(0)))
		for fee, ok := uint64(0), false; !ok; { // the last one pays for all
			fee += 1000
			g := x.start()
			g[1].Fee.Raw = fee
			ok = x.tryStart(g)
		}
		x.tryStart(x.start()) // twice
		cheap, blind := x.call(clammStranger, clammRegister), x.call(clammStranger, clammRegister)
		cheap.Fee.Raw, blind.ForeignApps = 1000, nil
		x.step(cheap)
		x.step(blind)
		x.good(x.call(clammStranger, clammRegister))
		x.step(x.call(clammStranger, clammRegister))
	})
	// The coins of a new pool are less than the reserve.
	for _, d := range [][]int{{native, 6}, {6, native}} {
		p.run(fmt.Sprintf("poor-%d", d), func(w *world) {
			x := newCLAMM(w, d...)
			x.runAt(0, "deploy", x.born())
			x.addrs = append(x.addrs, x.id.Address())
			x.must("start", x.start()...)
			x.lp = basics.AssetIndex(x.state()["lp"].Uint)
			for i := range x.every() {
				x.step(x.every()[i]...)
			}
			x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 0, 0))
			for i := range int64(3) {
				x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(i&1), big.NewInt(i>>1)))
			}
			x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 1<<50, 1<<50))
		})
	}
	for _, d := range [][]int{{6, 0}, {native, 9}, {9, native}, {native}, {6}} {
		p.run(fmt.Sprintf("direct-%d", d), func(w *world) { newCLAMM(w, d...).direct() })
	}
	for _, d := range [][]int{{10, 6}, {6, 10}, {native, 10}, {10}} {
		p.run(fmt.Sprintf("decimals-%d", d), func(w *world) {
			x := newCLAMM(w, d...)
			x.runAt(0, "deploy", x.born())
			x.addrs = append(x.addrs, x.id.Address())
			if len(d) == 1 {
				x.low = x.high
			}
			x.tryStart(x.start())
		})
	}

	// Stored numbers of any size, and amounts of any size from the executive.
	sizes := []*big.Int{new(big.Int), big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), 64), new(big.Int).Lsh(big.NewInt(1), 127), new(big.Int).Lsh(big.NewInt(1), 255), new(big.Int).SetBytes(most)}
	for _, key := range []string{"", "ab", "bb", "L", "Lu", "Lb"} {
		for i, n := range sizes {
			if key == "" && i > 0 {
				break
			}
			p.run(fmt.Sprintf("size-%s-%d", key, i), func(w *world) {
				x := newCLAMM(w, 6, 6).seeded(map[string]*big.Int{key: n})
				x.step(x.call(clammStranger, clammStatus, x.config, x.a, x.b, x.lp))
				x.step(x.remove(4_259_681_674)...)
				for i := range x.every() {
					x.step(x.every()[i]...)
				}
			})
		}
	}
	for i, change := range []map[string]*big.Int{
		{"ab": sizes[0], "bb": sizes[0], "L": sizes[0], "ad": sizes[1], "bd": sizes[1]},
		{"L": sizes[0], "ab": new(big.Int).Lsh(sizes[1], 70)}, {"L": sizes[0], "bb": new(big.Int).Lsh(sizes[1], 70), "ad": sizes[1]},
		{"Lu": sizes[5]}, {"Lb": sizes[5]}, {"L": big.NewInt(4e12)}, {"L": big.NewInt(4e12), "ab": sizes[0]}, {"L": sizes[4], "bb": sizes[4]},
	} {
		p.run(fmt.Sprintf("odd-%d", i), func(w *world) {
			x := newCLAMM(w, 6, 6)
			if i == 0 {
				x.sold = 20_000_000_000_000_000
			}
			x.seeded(change)
			x.must("setup.more", x.deposit(x.a, 2_000_000_000), x.deposit(x.b, 2_000_000_000))
			x.step(x.call(clammStranger, clammStatus, x.config, x.a, x.b, x.lp))
			x.step(x.remove(4_259_681_674)...)
			for _, fee := range []int64{0, 1e8} {
				x.must("setup.fee", x.tell(x.config, "f", full(big.NewInt(fee))))
				x.step(x.swap(x.a, 1, 0)...)
				x.step(x.swap(x.b, 1, 0)...)
				x.step(x.swap(x.a, 1_000_000, 0)...)
				x.step(x.swap(x.b, 1_000_000, 0)...)
				x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(5_000_000_000), big.NewInt(5_000_000_000)))
			}
			x.step(x.remove(1_000_000)...)
		})
	}
	// Small random amounts in pools of extreme prices. The liquidity of a few units
	// is so coarse that it can vanish and that the price can pass 64 bits.
	for i := range uint64(4) {
		p.run(fmt.Sprintf("search-%d", i), func(w *world) {
			x := newCLAMM(w, 9, 9)
			random := rand.New(rand.NewPCG(i, 1))
			switch i % 3 {
			case 0:
				x.low, x.high = 1, ^uint64(0)
			case 1:
				x.low, x.high, x.fee = 1<<63, ^uint64(0), 0
			case 2:
				x.fee = 0
			}
			x.open()
			x.step(x.swap(x.a, 2, 0)...)
			for range 60 {
				n, m := 1+random.Uint64N(1<<(1+random.IntN(40))), random.Uint64N(1<<(1+random.IntN(40)))
				switch random.IntN(5) {
				case 0:
					x.step(x.add(n, m)...)
				case 1:
					x.step(x.add(0, n)...)
				case 2:
					x.step(x.swap(x.b, n, 0)...)
				case 3:
					x.step(x.swap(x.a, n, 0)...)
				case 4:
					x.step(x.deposit(x.b, n), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, new(big.Int), new(big.Int).SetUint64(n)))
				}
			}
		})
	}
	p.run("steep", func(w *world) {
		x := newCLAMM(w, 9, 9)
		x.low, x.high = 1<<62, ^uint64(0)
		x.open()
		for n := uint64(1); n < 1<<60; n = n*27 + 13 {
			x.step(x.add(1, n)...)
			x.step(x.swap(x.b, n, 0)...)
		}
	})
	p.run("whale", func(w *world) {
		x := newCLAMM(w, 6, 6).open()
		x.must("rich", x.transfer(clammOwner, x.id.Address(), x.a, 18_000_000_000_000_000_001))
		x.step(x.call(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.a, new(big.Int)))
		x.step(x.call(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.a, big.NewInt(1)))
		x.must("rich", x.transfer(clammOwner, x.id.Address(), x.b, 1<<63))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, uint64(1<<63), uint64(1<<63)))
	})
	// The amounts are too large in base scale for the notice of the trade.
	p.run("bulk", func(w *world) {
		x := newCLAMM(w, 0, 0)
		x.low, x.high, x.price = 8_000_000_000, 9_000_000_000, 8_500_000_000
		x.open()
		x.good(x.add(10_000_000_000, 85_000_000_000)...)
		x.good(x.swap(x.b, 10_000_000_000, 0)...)
		x.step(x.swap(x.b, 20_000_000_000, 0)...)
		x.step(x.swap(x.a, 2_500_000_000, 0)...)
	})
	// The price passes 64 bits when the fees arrive.
	p.run("dear", func(w *world) {
		x := newCLAMM(w, 9, 9)
		x.low, x.high = 18446742974197923840, ^uint64(0)
		x.open()
		x.step(x.add(1, 730_195_722)...)
		x.step(x.deposit(x.b, 7_086_389_031_567), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, new(big.Int), big.NewInt(7_086_389_031_567)))
	})
	p.run("amounts", func(w *world) {
		x := pool(w, 6, 6)
		for _, n := range sizes {
			for _, m := range sizes {
				x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, n, m))
			}
			x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, n))
			x.step(x.call(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.lp, n))
			x.step(x.call(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.a, n))
		}
	})

	// Values around the pool that are absent, of the other kind or refused.
	for _, c := range []struct {
		key    string
		values []any
	}{
		{"ef", []any{nil, uint64(5), []byte("x")}}, {"u", []any{nil, uint64(5), []byte("x")}}, {"p", []any{nil, uint64(5), []byte("x")}},
		{"i", []any{nil, uint64(5), []byte("x")}}, {"s", []any{nil, uint64(1), []byte("x")}},
		{"f", []any{nil, uint64(5), []byte{}, make([]byte, 32), make([]byte, 65), full(big.NewInt(1e9)), full(big.NewInt(1e9 + 1)), most}},
	} {
		p.run("config-"+c.key, func(w *world) {
			x := pool(w, 6, 6)
			for _, v := range c.values {
				x.must("setup.told", x.tell(x.config, c.key, v))
				for i := range x.every()[:14] {
					x.step(x.every()[i]...)
				}
			}
		})
	}
	p.run("identity", func(w *world) {
		x := pool(w, 6, 6)
		good := user(1, 3, 2, false)
		for _, answer := range [][]byte{
			nil, {}, good[:3], good[:4], good[:12], good[:13], good[:20], good[:28], good[:29], append(good[:30:30], 255), user(1, 1, 1, true),
			user(0, 1, 1, false), user(4, 1, 1, false), user(5, 1, 1, false), user(1, 1, 0, false), user(1, 0, 1, false), user(1, 1000, 1, false), user(1, 1001, 1, false), user(1, ^uint64(0), 1, false), good,
		} {
			x.must("setup.answer", x.answers(answer))
			for i := range 4 {
				x.step(append(x.every()[i], x.tell(x.identity, "seen", uint64(1)))...)
			}
		}
	})
	// The deployed program leaves values in a slot that later calls can read.
	p.run("slot", func(w *world) {
		x := pool(w, 6, 6)
		for _, i := range []int{0, 1, 2, 10, 11} {
			peek := x.app(clammStranger, hexOf("peek"))
			peek.ApplicationID = x.config
			x.good(append(x.every()[i], peek)...)
		}
	})
	p.run("deposits", func(w *world) {
		x := pool(w, 6, 6)
		for i := range 4 {
			for j := range len(x.every()[i]) - 1 {
				for _, change := range []func(a *tx.Transaction){
					func(a *tx.Transaction) { *a = x.pay(clammUser, 1000) },
					func(a *tx.Transaction) { *a = x.call(clammUser, "getCurrentPrice()uint64") },
					func(a *tx.Transaction) { a.AssetReceiver = x.addrs[clammBoss] },
					func(a *tx.Transaction) { a.XferAsset = x.a + x.b - min(a.XferAsset, x.b) },
					func(a *tx.Transaction) { *a = x.transfer(clammUser, x.id.Address(), x.lp, 1) },
					func(a *tx.Transaction) { a.Sender = x.addrs[clammBoss] },
					func(a *tx.Transaction) { a.AssetAmount = 0 },
					func(a *tx.Transaction) { a.AssetAmount = 1 },
				} {
					group := slices.Clone(x.every()[i])
					change(&group[j])
					x.step(group...)
				}
				x.step(x.every()[i][j+1:]...)
			}
		}
		x.step(x.pay(clammUser, 5), x.swap(x.a, 5, 0)[1])
	})
	p.run("coin", func(w *world) {
		x := pool(w, native, 6)
		x.coins(x.b)
		for i := range x.every() {
			x.step(x.every()[i]...)
		}
		x.step(x.call(clammStranger, "getRealAssetBalance(uint64)uint64", 0))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 500_000_000, 0))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 500_900_000, 0))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 591_700_000, 0)) // less than the reserve is left
		x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(1), big.NewInt(1)))
		x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, full(big.NewInt(1e18)), new(big.Int)))
	})
	p.run("coin-second", func(w *world) {
		x := pool(w, 6, native)
		x.coins(x.a)
		for i := range x.every() {
			x.step(x.every()[i]...)
		}
		x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(1), big.NewInt(1)))
	})
	// Pools of one asset have one price and no swaps.
	for _, d := range []int{native, 6} {
		p.run(fmt.Sprintf("staking-%d", d), func(w *world) {
			x := newCLAMM(w, d)
			x.low, x.high, x.price = 1_000_000_000, 1_000_000_000, 1_000_000_000
			x.open()
			x.good(x.add(500_000_000, 400_000_000)...)
			x.good(x.add(500_000_000, 0)...)
			x.step(x.swap(x.a, 1_000_000, 0)...)
			for i := range x.every() {
				x.step(x.every()[i]...)
			}
			for _, n := range [][2]int64{{0, 1}, {1, 0}, {1, 1}, {0, 5000}, {1 << 50, 0}, {1 << 50, 1}} {
				x.step(x.deposit(x.a, 9000), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(n[0]), big.NewInt(n[1])))
			}
			half := new(big.Int).Lsh(big.NewInt(1), 255)
			x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, half, half))
			x.good(x.add(500_000_000, 1)...)
			x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 1_000_000, 900_000_000))
		})
	}
	// The last tokens leave liquidity behind that belongs to nobody.
	p.run("empty", func(w *world) {
		x := newCLAMM(w, 6, 6)
		x.low, x.high = 999_999_999, 1_000_000_001
		x.open()
		x.step(x.swap(x.a, 1_000_000, 0)...)
		x.good(x.add(5_000_000, 4_000_000)...)
		for _, n := range []uint64{1_000_000, 1_234_567, 777_777} {
			x.good(x.swap(x.a, n, 1)...)
		}
		all := x.account(x.addrs[clammUser]).Assets[x.lp].Amount
		x.good(x.remove(all)...)
		x.good(x.call(clammStranger, "calculateDistributedLiquidity(uint64,uint256)uint256", x.lp, new(big.Int)))
		x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, new(big.Int)))
		x.reconcile()
		x.good(x.add(5_000_000, 5_000_000)...)
	})
	// Without a fee the rounding can lower the liquidity. The pool then keeps the
	// old one, if the difference is below the value of one unit of each asset.
	p.run("free", func(w *world) {
		x := newCLAMM(w, 0, 6)
		x.low, x.high, x.fee = 1, 2_000_000_000, 0
		x.open()
		x.good(x.add(943_733, 95_331_955)...)
		x.good(x.swap(x.b, 28_828, 0)...)
		x.good(x.swap(x.a, 31_570_926, 0)...)
		old := x.state()["L"].Bytes
		x.good(x.swap(x.b, 570_925, 0)...)
		if x.state()["L"].Bytes != old {
			w.t.Fatal("the liquidity should stay")
		}
	})
	// The liquidity may fall by 1000 * 1000 + 1000 + 1000 with these assets.
	for i := range int64(2) {
		p.run(fmt.Sprintf("drop-%d", i), func(w *world) {
			x := newCLAMM(w, 6, 6).seeded(map[string]*big.Int{"L": big.NewInt(0x3dfe1851318 + 1_002_000 + i)})
			if x.step(x.call(clammBoss, clammDistribute, x.config, x.a, x.b, new(big.Int), new(big.Int))) != (i == 0) {
				w.t.Fatal(x.records[len(x.records)-1].Failure)
			}
		})
	}
	// All tokens are in the pool, but not all of its liquidity.
	p.run("orphan", func(w *world) {
		x := newCLAMM(w, 6, 6)
		x.sold = 0
		x.seeded(nil)
		x.reconcile()
		x.reconcile()
	})
	p.run("fees", func(w *world) {
		x := pool(w, 6, 6)
		for i := range x.every()[:12] {
			for fee := uint64(1000); fee < 10_000; fee += 1000 {
				group := x.every()[i]
				group[len(group)-1].Fee.Raw = fee
				if x.step(group...) {
					break
				}
			}
		}
	})
	p.run("resources", func(w *world) {
		x := pool(w, 6, 6)
		for i := range x.every()[:16] {
			for _, strip := range []func(a *tx.Transaction){
				func(a *tx.Transaction) { a.ForeignApps = nil }, func(a *tx.Transaction) { a.ForeignAssets = nil },
				func(a *tx.Transaction) { a.ForeignApps = a.ForeignApps[:1] }, func(a *tx.Transaction) { a.ForeignApps = a.ForeignApps[:2] },
				func(a *tx.Transaction) { a.ForeignAssets = a.ForeignAssets[:1] }, func(a *tx.Transaction) { a.ForeignAssets = a.ForeignAssets[:2] },
			} {
				group := x.every()[i]
				strip(&group[len(group)-1])
				x.step(group...)
			}
		}
	})
	p.run("calls", func(w *world) {
		x := pool(w, 6, 6)
		who := x.addrs[clammUser]
		for n := range 4 {
			x.step(x.sends(order(0, who, x.identity, 0, "n"), [][]byte{[]byte("a"), []byte("b"), []byte("c")}[:n]...))
		}
		good := order(7, who, x.identity, 1000, "a note")
		for n := range len(good) {
			x.step(x.sends(good[:n], []byte("a")))
		}
		for _, args := range [][]byte{nil, {0}, {0, 1}, {0, 1, 0}, {0, 1, 0, 2}, {0, 1, 0, 2, 0}, {0, 1, 0, 2, 0, 5}, {0, 2, 0, 4}, {0, 2, 0, 4, 0, 0}, {0, 2, 0, 4, 0, 5, 0, 0}, {0, 2, 0, 4, 0, 4, 0, 0, 1}} {
			a := x.sends(good, []byte("a"))
			a.ApplicationArgs[6] = args
			x.step(a)
		}
		x.step(x.sends(order(1<<60, who, x.identity, 0, ""), []byte("a"))) // too much
		x.step(x.sends(order(0, who, x.identity, 1<<60, ""), []byte("a"))) // likewise
		x.step(x.sends(order(0, who, 9999, 0, ""), []byte("a")))
		x.step(x.sends(order(0, who, x.identity, 0, ""), []byte("int"))) // the called program fails
		x.step(x.sends(order(0, who, x.pools, 0, ""), []byte("del"), []byte("a")))
		for _, k := range [][3]int{{31, 32, 64}, {32, 31, 64}, {32, 32, 63}, {0, 0, 0}} {
			x.step(x.call(clammBoss, clammOnline, x.config, key(k[0]), key(k[1]), key(k[2]), 1, 1000, 30, 5000))
		}
		x.step(x.call(clammBoss, clammOnline, x.config, key(32), key(32), key(64), 1000, 1, 30, 5000))
		x.step(x.call(clammBoss, clammOnline, x.config, key(32), key(32), key(64), 1, 1000, 30, 1<<60))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 1, 0))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 0, 1))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 1<<60, 0))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, 0, 1<<60))
		x.step(x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, ^uint64(0), 1))
	})

	// Calculations over the whole range, each with its own seed.
	for i, m := range clammMath {
		p.run(fmt.Sprintf("math-%d", i), func(w *world) {
			x := newCLAMM(w, 6, 6).open()
			for _, v := range clammEdges[m.n] {
				var args []any
				for _, b := range inputD(v)[:m.n] {
					args = append(args, b)
				}
				x.step(x.call(clammStranger, m.sig, args...))
			}
			random := rand.New(rand.NewPCG(uint64(i), 7))
			for range 150 {
				var args []any
				for range m.n {
					n := random.IntN(258)
					switch {
					case n == 257:
						args = append(args, most)
						continue
					case random.IntN(3) == 0 && len(args) > 0:
						args = append(args, args[random.IntN(len(args))])
						continue
					case random.IntN(3) == 0:
						n = 30
					}
					args = append(args, power(n-1))
				}
				x.step(x.call(clammStranger, m.sig, args...))
			}
		})
	}
	for name, decimals := range map[string][]int{"assets": {6, 6}, "coin": {native, 2}, "nine": {9, 0}, "second": {6, native}} {
		p.run("life-"+name, func(w *world) {
			x := newCLAMM(w, decimals...).open()
			one := func(id basics.AssetIndex) uint64 { // of the first asset that has this ID
				n := decimals[0]
				if id != x.a {
					n = decimals[1]
				}
				if n == native {
					n = 6
				}
				return uint64(math.Pow10(n))
			}
			x.good(x.add(500*one(x.a), 400*one(x.b))...)
			x.good(x.add(30*one(x.a), 30*one(x.b))...)
			x.good(x.swap(x.a, 20*one(x.a), 1)...)
			x.good(x.swap(x.b, 10*one(x.b), 0)...)
			x.good(x.remove(10_000_000)...)
			x.good(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, new(big.Int)))
			x.reconcile()
			x.good(x.deposit(x.a, one(x.a)), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(1), big.NewInt(1)))
			x.good(x.deposit(x.a, one(x.a)), x.call(clammBoss, clammWithdraw, x.config, x.a, x.b, one(x.a), 0))
			x.good(x.call(clammStranger, clammStatus, x.config, x.a, x.b, x.lp))
			x.good(x.call(clammBoss, clammOffline, x.config))
			x.good(x.call(clammBoss, clammOnline, x.config, key(32), key(32), key(64), 1, 1000, 30, 5000))
		})
	}
	p.run("root", func(w *world) {
		x := newCLAMM(w, 6, 6).open()
		for _, v := range [][6]int{{0, 0, 0, 0, 0, 0}, {12, 10, 5, 7, 9, 10}, {64, 60, 25, 30, 30, 31}, {96, 96, 30, 30, 30, 30}, {128, 128, 30, 30, 30, 30}, {160, 160, 30, 30, 30, 30}, {192, 192, 30, 30, 30, 30}, {220, 220, 30, 30, 30, 30}, {224, 224, 30, 30, 30, 30}, {230, 230, 30, 30, 30, 30}, {110, 120, 128, 128, 110, 110}, {225, 200, 30, 30, 30, 30}, {225, 200, 60, 60, 60, 60}, {200, 200, 80, 80, 80, 80}, {120, 120, 20, 20, 120, 120}, {112, 112, 112, 112, 112, 112}, {240, 240, 30, 30, 29, 30}, {236, 244, 30, 32, 29, 30}} {
			var args []any
			raw := inputD(v)
			for _, b := range raw {
				args = append(args, b)
			}
			r := x.run(fmt.Sprint(v), x.call(clammUser, clammMath[1].sig, args...))
			if r.FailureMessage == "" {
				sameLogs(w.t, r, referenceD(raw))
			}
		}
	})
	for _, r := range [][2]uint64{{999_999_999, 1_000_000_001}, {1, 1 << 63}, {1 << 62, 1<<62 + 1}, {1, 2}} {
		p.run(fmt.Sprintf("vast-%x-%x", r[0], r[1]), func(w *world) {
			x := newCLAMM(w, 0, 0)
			x.low, x.high = r[0], r[1]
			x.open()
			k := 54
			for k > 3 && !x.step(x.add(1<<k, 1<<k)...) {
				k -= 3
			}
			x.step(x.add(1<<(k-3), 1<<(k-3))...)
			for _, n := range []uint64{1, 9_000_000_000, 1000, 20_000_000_000} {
				x.step(x.swap(x.a, n, 0)...)
				x.step(x.swap(x.b, n, 0)...)
			}
			x.step(x.remove(1 << 30)...)
			x.step(x.call(clammBoss, clammTake, x.config, x.a, x.b, x.lp, new(big.Int)))
			x.step(x.call(clammBoss, clammReconcile, x.config, x.a, x.b, x.lp))
			x.step(x.deposit(x.a, 1<<54), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, big.NewInt(1), big.NewInt(1)))
			x.step(x.deposit(x.a, 1<<54), x.call(clammBoss, clammDistribute, x.config, x.a, x.b, new(big.Int).Lsh(big.NewInt(1e9), 54), big.NewInt(0)))
			x.step(x.call(clammStranger, clammStatus, x.config, x.a, x.b, x.lp))
		})
	}
}
