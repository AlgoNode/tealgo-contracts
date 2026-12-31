//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	deskOwner    = iota // creates the provider and everything around it
	deskBoss            // is trusted by the configuration
	deskUser            // starts and uses pools
	deskStranger        // may do nothing
	deskGas             // pays for budget
)

const deskDigest = "09abfe8cd68d1c1079c29d24479136253e35d8677e749c9afb060d2cff34cef5"

var (
	deskRow       = "(" + strings.Repeat("uint64,", 55) + "uint64)"
	deskCreate    = "createApplication()void"
	deskBootstrap = "bootstrap(uint64)void"
	deskUpdate    = "updateApplication(uint64,byte[])void"
	deskStatus    = "getCurrentStatus(uint64)" + deskRow
	deskName      = "setNativeTokenName(uint64,byte[])void"
	deskLoad      = "loadCLAMMContractData(uint64,uint64,uint64,byte[])void"
	deskNoop      = "noop(uint64)void"
	deskDeploy    = "deployPool(uint64,uint64,uint64,uint64,pay,uint64,uint64,uint64,uint64,uint64)uint64"
	deskRegister  = "registerPool()void"
	deskTrade     = "registerTrade(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)void"
	deskOnline    = "sendOnlineKeyRegistration(uint64,byte[],byte[],byte[],uint64,uint64,uint64,uint64)void"
	deskWithdraw  = "withdrawExcessAssets(uint64,uint64,uint64)uint64"
	deskPrice     = "getPrice(uint64,uint64,uint64)" + deskRow
	deskShare     = "calculateAssetBWithdrawOnLpDeposit(uint256,uint256,uint256)uint256"
)

// deskPool stands for a pool. It keeps what the provider starts it with, stores
// other values and passes calls on to the provider, which only a pool may make.
var deskPool = `txna ApplicationArgs 0
pushbytess "bytes" "number" "none" "pass"
method "` + clammBootstrap + `"
method "createApplication()void"
uncover 6
match bytes number none pass start done
err
start:
global CallerApplicationID
bz done
byte "a"
txna ApplicationArgs 1
btoi
app_global_put
byte "b"
txna ApplicationArgs 2
btoi
app_global_put
byte "f"
txna ApplicationArgs 5
btoi
app_global_put
byte "pMin"
txna ApplicationArgs 6
btoi
app_global_put
byte "pMax"
txna ApplicationArgs 7
btoi
app_global_put
byte "price"
txna ApplicationArgs 8
btoi
app_global_put
byte "c"
txna ApplicationArgs 9
btoi
app_global_put
byte "lp"
global CurrentApplicationID
app_global_put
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
pass:
itxn_begin
int appl
itxn_field TypeEnum
txna Applications 1
itxn_field ApplicationID
int 0
itxn_field Fee
int 1
store 0
more:
load 0
txn NumAppArgs
<
bz send
load 0
txnas ApplicationArgs
itxn_field ApplicationArgs
load 0
int 1
+
store 0
b more
send:
itxn_submit
done:
int 1`

// desk has a configuration and one pool that is not registered yet.
type desk struct {
	*xgovWorld
	config basics.AppIndex
	pool   basics.AppIndex
	a, b   uint64 // the assets of that pool, which need not exist
	names  map[string]bool
	gas    int // calls for budget behind each trade
}

func newDesk(w *world) *desk {
	w.t.Helper()
	w.rekeyed, w.inside, w.light = map[basics.Address]int{}, map[int]bool{}, true
	x := &desk{xgovWorld: &xgovWorld{world: w}, a: 7001, b: 7002, names: map[string]bool{}, gas: 2}
	w.id = 1 // the first application created is not the provider
	x.config = x.stand(x.addrs[deskOwner])
	x.set(x.config, "s", uint64(0))
	x.set(x.config, "u", x.addrs[deskBoss][:])
	x.set(x.config, "ef", x.addrs[deskBoss][:])
	x.pool = x.fake()
	w.id = 0
	return x
}

// fake makes a pool that no provider has started.
func (x *desk) fake() basics.AppIndex {
	x.t.Helper()
	a := x.app(deskOwner, method(deskCreate))
	a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, teal(x.t, 10, deskPool), []byte{10}
	a.GlobalStateSchema = basics.StateSchema{NumUint: 10, NumByteSlice: 11}
	id := x.must("setup.pool", a).Txns[0].Txn.ApplyData.ApplicationID
	fund := x.pay(deskOwner, 1_000_000)
	fund.Receiver = id.Address()
	x.must("setup.fund", fund)
	x.addrs = append(x.addrs, id.Address())
	x.describe(id, x.a, x.b, 1, 900, 1100, 5, 77, 1000)
	return id
}

// describe stores the state of a pool.
func (x *desk) describe(id basics.AppIndex, a, b, class, low, high, fee, token, price uint64) {
	x.t.Helper()
	for i, k := range []string{"a", "b", "c", "pMin", "pMax", "f", "lp", "price"} {
		x.set(id, k, []uint64{a, b, class, low, high, fee, token, price}[i])
	}
}

func (x *desk) born() tx.Transaction {
	a := x.create(16, 2, 0, 0, method(deskCreate))
	a.ExtraProgramPages = 3
	return a
}

// open creates the provider with its real methods.
func (x *desk) open() {
	x.t.Helper()
	x.runAt(0, "create", x.born())
	x.good(x.call(deskOwner, deskBootstrap, word(uint64(x.config))))
	x.good(x.pay(deskOwner, 10_000_000))
}

// place starts the provider over stored values and boxes.
func (x *desk) place(state map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	if x.id != 0 {
		x.earlier = append(x.earlier, x.id)
	}
	x.id, x.schema = 0, basics.StateSchema{NumUint: 18, NumByteSlice: 4}
	all := map[string]any{"B": uint64(x.config), "p1": uint64(60), "p2": uint64(86400), "p3": uint64(604800), "p4": uint64(31536000), "rpi": uint64(1), "nt": []byte("ALGO"), "rp1": uint64(x.pool)}
	for i := range 9 {
		all[fmt.Sprint("rp", i+2)] = uint64(0)
	}
	maps.Copy(all, state)
	x.setup("txn ApplicationID\nbz init\ntxn NumAppArgs\nbz ready\ntxna ApplicationArgs 0\ntxna ApplicationArgs 1\nbox_put\nb ready\ninit:\n"+putAll(all), 0, 3)
	x.must("setup.fund", x.pay(deskOwner, 100_000_000))
	for _, name := range slices.Sorted(maps.Keys(boxes)) {
		a := x.app(deskOwner, "")
		a.ApplicationArgs, a.Boxes = [][]byte{[]byte(name), boxes[name]}, []tx.BoxRef{{Name: []byte(name)}, {}}
		x.must("setup.box", a)
		x.keep(name)
	}
	x.update()
}

// keep adds a box to the snapshots.
func (x *desk) keep(names ...string) {
	for _, n := range names {
		if !x.names[n] {
			x.names[n] = true
			x.boxes = append(x.boxes, n)
		}
	}
}

// do runs a group. A pool in front of the provider is not the place of a
// failure. The original writes a box many times for one trade and the port once,
// so only the last value counts, and none if the group fails.
func (x *desk) do(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	for _, a := range group {
		for _, b := range a.Boxes {
			if len(b.Name) > 0 {
				x.keep(string(b.Name))
			}
		}
	}
	if n := x.gas; n > 0 && group[0].ApplicationID != x.id && len(group[0].ApplicationArgs) > 2 && bytes.Equal(group[0].ApplicationArgs[1], unhex(method(deskTrade))) {
		for range n {
			more := x.app(deskGas, "") // the original needs more at the turn of a period
			more.ApplicationID = x.config
			group = append(group, more)
		}
	}
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	last := &x.records[len(x.records)-1]
	if len(r.FailedAt) > 0 && group[r.FailedAt[0]].ApplicationID != x.id && len(last.InnerPCs) > 0 {
		last.InnerFailurePC = last.InnerPCs[0]
	}
	last.Result.Writes = lastWrites(last.Result.Writes, r.FailureMessage != "")
	return r
}

func (x *desk) step(group ...tx.Transaction) bool {
	x.t.Helper()
	return x.do(group...).FailureMessage == ""
}

func (x *desk) good(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	r := x.do(group...)
	if r.FailureMessage != "" {
		x.t.Fatalf("%s: group %d: %s", x.arm, len(x.records), r.FailureMessage)
	}
	return r
}

func (x *desk) bad(group ...tx.Transaction) {
	x.t.Helper()
	if x.step(group...) {
		x.t.Fatalf("%s: group %d passed", x.arm, len(x.records))
	}
}

func (x *desk) says(r simulation.TxnGroupResult, want ...[]byte) {
	x.t.Helper()
	logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	if len(logs) == 0 || logs[len(logs)-1] != ok4+string(slices.Concat(want...)) {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), logs, want)
	}
}

func boxOf(id basics.AppIndex) string { return "p" + string(word(uint64(id))) }
func pairOf(a, b uint64) string       { return "s" + string(words(a, b)) }

// call names the configuration and the boxes that a method can use, and pays
// for its inner transactions.
func (x *desk) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 10_000
	a.ForeignApps = []basics.AppIndex{x.config}
	names := func(list ...string) {
		for _, n := range list {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(n)})
		}
	}
	switch signature {
	case deskUpdate:
		a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	case deskLoad:
		names("capb1", "capb2", "capb3", "", "", "", "")
	case deskDeploy:
		a.ForeignApps = append(a.ForeignApps, x.id)
		a.ForeignAssets = []basics.AssetIndex{0} // the coin counts as one
		names("capb1", "capb2", "", "")
	case deskStatus, deskPrice:
		names(boxOf(x.pool), pairOf(x.a, x.b))
	}
	return a
}

func (x *desk) load(size, offset uint64, data []byte) tx.Transaction {
	return x.call(deskBoss, deskLoad, word(uint64(x.config)), word(size), word(offset), text(string(data)))
}

// store loads a program for the pools, in pieces of 1,024 bytes.
func (x *desk) store(code []byte) {
	x.t.Helper()
	for at := 0; at < len(code); at += 1024 {
		x.good(x.load(uint64(len(code)), uint64(at), code[at:min(at+1024, len(code))]))
	}
}

func (x *desk) deploy(class uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(deskUser, 5_000_000), x.call(deskUser, deskDeploy, word(0), word(0), word(uint64(x.config)), word(uint64(x.id)), word(3), word(900), word(1100), word(1000), word(class))}
}

// pass lets a pool make a call.
func (x *desk) pass(from basics.AppIndex, signature string, args ...[]byte) tx.Transaction {
	s := x.state0(from)
	a := x.to(from, "pass", append([][]byte{unhex(method(signature))}, args...)...)
	a.Fee.Raw, a.ForeignApps = 10_000, []basics.AppIndex{x.id}
	names := []string{boxOf(from), pairOf(s["a"], s["b"])}
	if signature == deskRegister {
		settings := words(s["a"], s["b"], s["pMin"], s["pMax"], s["f"])
		names = append(names, "pc"+string(settings)+string(word(s["c"])),
			"fc"+string(word(uint64(from)))+string(settings)+string(word(s["lp"]))+string([]byte{byte(s["c"])}))
	}
	for _, n := range names {
		a.Boxes = append(a.Boxes, tx.BoxRef{Index: 1, Name: []byte(n)})
	}
	return a
}

// state0 has the numbers of a pool. All belong to the provider or the owner.
func (x *desk) state0(id basics.AppIndex) map[string]uint64 {
	n := map[string]uint64{}
	for _, who := range append([]basics.Address{x.addrs[deskOwner]}, x.id.Address()) {
		for k, v := range x.account(who).AppParams[id].GlobalState {
			n[k] = v.Uint
		}
	}
	return n
}

type trade struct{ from, to, a, b, feeA, feeB uint64 }

func (x *desk) trade(pool basics.AppIndex, t trade) tx.Transaction {
	return x.trades(pool, uint64(pool), x.a, x.b, t, 1_000_000_000)
}

func (x *desk) trades(caller basics.AppIndex, pool, a, b uint64, t trade, scale uint64) tx.Transaction {
	call := x.pass(caller, deskTrade, word(pool), word(a), word(b), word(t.from), word(t.to), word(t.a), word(t.b), word(t.feeA), word(t.feeB), word(scale))
	return call
}

// statistics is the content of a box, and the model of what a trade does to it.
type statistics [56]uint64

func (x *desk) statistics(name string) (s statistics) {
	x.t.Helper()
	b := x.box(name)
	if len(b) != 448 {
		x.t.Fatalf("%s: box %x has %d bytes", x.arm, name, len(b))
	}
	for i := range s {
		s[i] = binary.BigEndian.Uint64(b[8*i:])
	}
	return s
}

func (s statistics) bytes() []byte { return words(s[:]...) }

// blank has no trades. Each part is the period, six numbers of the current one
// and six of the one before: volumes, fees, average price and time.
func blank(a, b, class, price uint64, periods [4]uint64) (s statistics) {
	s[0], s[1], s[2], s[3] = a, b, class, price
	for i, n := range periods {
		s[4+13*i] = n
	}
	return s
}

// add books a trade with exact numbers. It fails where one does not fit.
func (s *statistics) add(now uint64, periods [4]uint64, t trade) bool {
	if t.a == 0 || t.b == 0 || t.feeA > t.a || t.feeB > t.b || t.from+t.to < t.from {
		return false
	}
	netA, netB, price := t.a-t.feeA, t.b-t.feeB, (t.from+t.to)/2
	s[3] = price
	for i, length := range periods {
		current, before := s[5+13*i:11+13*i], s[11+13*i:17+13*i]
		if current[5]/length != now/length {
			copy(before, current)
			at := now
			if current[5] != 0 {
				at = now - now%length
			}
			copy(current, []uint64{0, 0, 0, 0, current[4], at})
		}
		big64 := func(n uint64) *big.Int { return new(big.Int).SetUint64(n) }
		value := new(big.Int).Add(new(big.Int).Mul(big64(current[1]), big64(current[4])), new(big.Int).Mul(big64(netB), big64(price)))
		volume := new(big.Int).Add(big64(current[1]), big64(netB))
		if volume.Sign() == 0 {
			return false
		}
		current[4] = value.Div(value, volume).Uint64()
		for j, n := range []uint64{netA, netB, t.feeA, t.feeB} {
			if current[j]+n < n {
				return false
			}
			current[j] += n
		}
	}
	return true
}

var deskPeriods = [4]uint64{60, 86400, 604800, 31536000}

// books sends a trade and compares both boxes with the model.
func (x *desk) books(pool basics.AppIndex, periods [4]uint64, t trade) bool {
	x.t.Helper()
	names := []string{boxOf(pool), pairOf(x.a, x.b)}
	want := []statistics{x.statistics(names[0]), x.statistics(names[1])}
	now := x.now()
	fine := want[0].add(now, periods, t)
	fine = want[1].add(now, periods, t) && fine
	r := x.do(x.trade(pool, t))
	if (r.FailureMessage == "") != fine {
		x.t.Fatalf("%s: group %d with %+v should end with %t: %s", x.arm, len(x.records), t, fine, r.FailureMessage)
	}
	if fine {
		x.stands(names, want)
		event := slices.Concat(unhex(method("tradeEvent(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)")),
			words(uint64(pool), x.a, x.b, t.from, t.to, t.a, t.b, t.feeA, t.feeB, 1_000_000_000))
		if logs := r.Txns[0].Txn.EvalDelta.InnerTxns[0].EvalDelta.Logs; len(logs) != 1 || logs[0] != string(event) {
			x.t.Fatalf("%s: logs %x", x.arm, logs)
		}
	}
	return fine
}

func (x *desk) stands(names []string, want []statistics) {
	x.t.Helper()
	for i, n := range names {
		if got := x.statistics(n); got != want[i] {
			x.t.Fatalf("%s: group %d box %q:\n%v, want\n%v", x.arm, len(x.records), n[:1], got, want[i])
		}
	}
}

// ready is a provider with the pool and its pair registered.
func (x *desk) ready(state map[string]any, change ...func(own, pair *statistics)) {
	x.t.Helper()
	own := blank(x.a, x.b, 1, 1000, deskPeriods)
	pair := own
	for _, c := range change {
		c(&own, &pair)
	}
	x.place(state, map[string][]byte{boxOf(x.pool): own.bytes(), pairOf(x.a, x.b): pair.bytes()})
}

// forms sends a call in every malformed way. The arguments of the provider start
// at first, which is later in a call that a pool passes on.
func (x *desk) forms(first int, group ...tx.Transaction) {
	x.t.Helper()
	last := len(group) - 1
	call := group[last]
	send := func(a tx.Transaction) { x.step(append(slices.Clone(group[:last]), a)...) }
	args := call.ApplicationArgs
	if first == 0 {
		for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
			a := call
			a.ApprovalProgram, a.ClearStateProgram = nil, nil
			if a.OnCompletion = oc; oc == tx.UpdateApplicationOC {
				a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
			}
			if oc != call.OnCompletion {
				send(a)
			}
		}
		born := x.born()
		born.ApplicationArgs = args
		x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), born, x.app(deskStranger, "deadbeef"))
	}
	for i := first; i < len(args); i++ {
		a := call
		a.ApplicationArgs = args[:i]
		send(a)
		for _, change := range [][]byte{nil, args[i][:len(args[i])-1], append(slices.Clone(args[i]), 0), args[i][:min(1, len(args[i]))]} {
			a.ApplicationArgs = slices.Clone(args)
			a.ApplicationArgs[i] = change
			send(a)
		}
	}
	a := call
	a.ApplicationArgs = append(slices.Clone(args), []byte("more"))
	send(a)
	send(call)
}

// without sends a group with one reference less in its last call each time.
func (x *desk) without(group ...tx.Transaction) {
	x.t.Helper()
	last := len(group) - 1
	for i := range group[last].Boxes {
		g := slices.Clone(group)
		g[last].Boxes = slices.Delete(slices.Clone(g[last].Boxes), i, i+1)
		x.step(g...)
	}
	for i := range group[last].ForeignApps {
		if len(group[last].Boxes) > 0 && group[last].Boxes[0].Index > 0 {
			break // the boxes need it
		}
		g := slices.Clone(group)
		g[last].ForeignApps = slices.Delete(slices.Clone(g[last].ForeignApps), i, i+1)
		x.step(g...)
	}
}

func TestM1PoolProvider(t *testing.T) {
	p := newPilotIn(t, "AGPL-3.0/biatec/pilots.csv", "biatecprovider", "biatecprovider", pair{audit(t, deskDigest), []byte{10}})
	run := func(name string, body func(x *desk)) {
		p.run(name, func(w *world) { body(newDesk(w)) }, calm)
	}
	p.parallel(func() { deskScenarios(p, run) })
	p.done()
}

func deskScenarios(p *pilot, run func(string, func(x *desk))) {
	p.run("life", poolLife, calm)

	run("create", func(x *desk) {
		for oc := range tx.DeleteApplicationOC + 1 {
			a := x.born()
			a.OnCompletion = oc
			if oc != tx.NoOpOC && oc != tx.ClearStateOC && oc != tx.UpdateApplicationOC {
				x.bad(a)
			}
		}
		for _, args := range [][][]byte{nil, {{}}, {unhex(method(deskCreate))[:3]}, {append(unhex(method(deskCreate)), 0)}, {unhex(method(deskNoop)), word(0)}} {
			a := x.born()
			a.ApplicationArgs = args
			x.bad(a)
		}
		for i := range uint64(17) { // too small a schema
			a := x.born()
			a.GlobalStateSchema = basics.StateSchema{NumUint: i, NumByteSlice: 2}
			if i >= 15 {
				a.GlobalStateSchema = basics.StateSchema{NumUint: 16, NumByteSlice: i - 15}
			}
			fails := x.app(deskStranger, "") // so that no second application stays behind
			fails.ApplicationID, fails.ApprovalProgram, fails.ClearStateProgram = 0, teal(x.t, 8, "int 0"), teal(x.t, 8, "int 1")
			x.runAt(0, fmt.Sprintf("%04d.small", len(x.records)), a, fails)
		}
		r := x.runAt(0, "create", x.born())
		if logs := r.Txns[0].Txn.EvalDelta.Logs; len(logs) != 1 || logs[0] != "BIATEC-PP-01-05-03" {
			x.t.Fatal(logs)
		}
		state := map[string]basics.TealValue{"scver": s("BIATEC-PP-01-05-03"), "nt": s("ALGO"), "p1": u(60), "p2": u(86400), "p3": u(604800), "p4": u(31536000), "rpi": u(1)}
		for i := range 10 {
			state[fmt.Sprint("rp", i+1)] = u(0)
		}
		x.holds(state)
		x.bad(x.app(deskOwner, method(deskCreate)))
		x.bad(x.call(deskBoss, deskBootstrap, word(uint64(x.config))))
		x.bad(x.call(deskOwner, deskBootstrap, word(12345)))
		x.good(x.call(deskOwner, deskBootstrap, word(uint64(x.config))))
		state["B"] = u(uint64(x.config))
		x.holds(state)
		x.good(x.call(deskOwner, deskBootstrap, word(uint64(x.config)))) // again
		x.forms(0, x.call(deskOwner, deskBootstrap, word(uint64(x.config))))
		x.without(x.call(deskOwner, deskBootstrap, word(uint64(x.config))))
	})

	run("forms", func(x *desk) {
		x.ready(nil)
		config := word(uint64(x.config))
		x.store(bytes.Repeat([]byte{3}, 700))
		for _, a := range []tx.Transaction{
			x.call(deskStranger, deskStatus, word(uint64(x.pool))), x.call(deskStranger, deskNoop, word(3)), x.call(deskStranger, deskNoop, word(0)),
			x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(uint64(x.pool))), x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(0)),
			x.call(deskStranger, deskShare, full(big.NewInt(500)), full(big.NewInt(70)), full(big.NewInt(9))),
			x.call(deskBoss, deskUpdate, config, text("next")), x.call(deskBoss, deskName, config, text("VOI")),
			x.load(9000, 0, []byte("first")), x.load(9000, 5000, []byte("second")),
			x.call(deskBoss, deskWithdraw, config, word(0), word(5)), x.online(),
			x.call(deskStranger, "none()void"),
			x.call(deskStranger, deskRegister), x.call(deskStranger, deskTrade, words(1), words(2), words(3), words(4), words(5), words(6), words(7), words(8), words(9), words(10)),
		} {
			x.forms(0, a)
			x.without(a)
		}
		x.forms(2, x.trade(x.pool, trade{900, 1100, 50, 60, 1, 2}))
		x.without(x.trade(x.pool, trade{900, 1100, 50, 60, 1, 2}))
		x.store(teal(x.t, 10, deskPool))
		x.forms(0, x.deploy(1)...)
		x.without(x.deploy(1)...)
	})

	// Everything that the configuration decides.
	for _, key := range []string{"s", "u", "ef"} {
		run("setting-"+key, func(x *desk) {
			x.ready(nil)
			config := word(uint64(x.config))
			x.must("setup.fund", x.pay(deskOwner, 1000))
			every := func(who int, config []byte) {
				for _, a := range []tx.Transaction{
					x.call(deskOwner, deskBootstrap, config), x.call(who, deskUpdate, config, text("next")), x.call(who, deskName, config, text("VOI")),
					x.call(who, deskLoad, config, word(10), word(0), text("code")), x.call(who, deskWithdraw, config, word(0), word(5)), x.online(),
				} {
					if a.ApplicationArgs[1] = config; a.Sender != x.addrs[deskOwner] {
						a.Sender = x.addrs[who]
					}
					x.step(a)
				}
			}
			good := map[string]any{"s": uint64(0), "u": x.addrs[deskBoss][:], "ef": x.addrs[deskBoss][:]}[key]
			for _, v := range []any{good, nil, uint64(1), uint64(math.MaxUint64), []byte{}, []byte{0}, x.addrs[deskStranger][:], x.addrs[deskBoss][:31], append(x.addrs[deskBoss][:], 0)} {
				x.set(x.config, key, v)
				every(deskBoss, config)
				every(deskStranger, config)
			}
			x.set(x.config, key, good)
			every(deskBoss, word(0))
			every(deskBoss, word(uint64(x.pool)))
			every(deskBoss, word(uint64(x.id)))
			x.place(map[string]any{"B": nil}, nil)
			every(deskBoss, config)
			every(deskBoss, word(0))
			x.place(map[string]any{"B": []byte("x")}, nil)
			x.step(x.deploy(1)...)
			for _, a := range []tx.Transaction{x.online(), x.call(deskBoss, deskUpdate, config, text("next")), x.call(deskBoss, deskName, config, text("VOI")), x.load(10, 0, nil), x.call(deskBoss, deskWithdraw, config, word(0), word(5))} {
				x.bad(a)
			}
		})
	}

	run("names", func(x *desk) {
		x.open()
		config := word(uint64(x.config))
		for _, c := range []struct {
			raw, want string
			ok        bool
		}{
			{"\x00\x03VOI", "VOI", true}, {"\x00\x00VOI", "VOI", true}, {"\x00\x00\x00\x03VOI", "VOI", true}, {"\x00\x00\x07xVOI", "\x07xVOI", true}, {"\x00\x00\x00", "\x00", true},
			{"\x00\x00\x00\x00", "", false}, {"\x00\x00", "", false}, {"\x00\x00a", "a", true}, {"\x00\x00ab", "ab", true}, {"\x00\x00\x01\x00\x00", "\x01\x00\x00", true},
			{"\x00\x00" + strings.Repeat("n", 126), strings.Repeat("n", 126), true}, {"\x00\x00" + strings.Repeat("n", 127), "", false}, {"\x00\x00\x00\x00" + strings.Repeat("n", 126), strings.Repeat("n", 126), true},
		} {
			before := x.state()["nt"].Bytes
			if x.step(x.call(deskBoss, deskName, config, []byte(c.raw))) != c.ok {
				x.t.Fatalf("%s: name %q", x.arm, c.raw)
			}
			if !c.ok {
				c.want = before
			}
			if got := x.state()["nt"].Bytes; got != c.want {
				x.t.Fatalf("%s: name %q is %q", x.arm, c.raw, got)
			}
			x.step(x.call(deskBoss, deskUpdate, config, []byte(c.raw)))
		}
		x.step(x.call(deskBoss, deskUpdate, config, text(strings.Repeat("v", 123))))
		x.step(x.call(deskBoss, deskUpdate, config, text(strings.Repeat("v", 124))))
		x.step(x.call(deskBoss, deskUpdate, config, text(strings.Repeat("v", 1100))))
	})

	// The stored program: each size and offset around the ends of the boxes.
	run("load", func(x *desk) {
		x.open()
		x.good(x.load(100, 1, []byte{1})) // any piece can be the first one
		x.keep("capb1", "capb2", "capb3")
		sizes := []uint64{0, 1, 100, 4095, 4096, 4097, 8155, 8191, 8192, 8193, 12287, 12288, 12289, 1 << 40, math.MaxUint64}
		for _, size := range sizes {
			for _, offset := range []uint64{0, 1, 95, 96, 4094, 4095, 4096, 4097, 8190, 8191, 8192, 8193, 12286, 12287, 12288, 1 << 50, math.MaxUint64} {
				for _, data := range []string{"", "x", "four"} {
					x.step(x.load(size, offset, []byte(data)))
				}
				if offset == 0 {
					for i, name := range []string{"capb1", "capb2", "capb3"} {
						want := min(max(size, uint64(4096*i))-uint64(4096*i), 4096)
						if got := x.box(name); size >= 4 && uint64(len(got)) != want {
							x.t.Fatalf("%s: size %d gives box %d %d bytes", x.arm, size, i, len(got))
						}
					}
				}
			}
		}
		for n := range 8 { // not enough references for that many bytes
			a := x.load(12288, 0, []byte("x"))
			a.Boxes = a.Boxes[:n]
			x.step(a)
			a = x.load(4096, 0, []byte("x"))
			a.Boxes = append(a.Boxes[:3:3], a.Boxes[3:max(n, 3)]...)
			x.step(a)
		}
		for n := range 8 {
			x.place(nil, nil)
			a := x.load(12288, 0, []byte("x"))
			a.Boxes = a.Boxes[:n]
			x.step(a)
		}
		// Only one of the boxes is there.
		for i, name := range []string{"capb1", "capb2", "capb3"} {
			x.place(nil, map[string][]byte{name: []byte("old")})
			x.step(x.load(100, 1, []byte("x")))
			x.step(x.load(uint64(4096*i+3), 1, []byte("x")))
			x.step(x.load(uint64(4096*i+3), 0, []byte("x")))
		}
		// Without room for boxes: the account has no more than its minimum.
		x.place(nil, nil)
		drain := x.call(deskBoss, deskWithdraw, word(uint64(x.config)), word(0), word(99_900_000))
		x.good(drain)
		x.bad(x.load(100, 0, []byte("x")))
	})

	run("deploy", func(x *desk) {
		x.open()
		x.bad(x.deploy(1)...) // no program
		code := teal(x.t, 10, deskPool)
		x.store(code)
		var ring [10]uint64
		for i := range 23 {
			r := x.good(x.deploy(uint64(i % 5))...)
			id := basics.AppIndex(binary.BigEndian.Uint64([]byte(r.Txns[1].Txn.EvalDelta.Logs[0])[4:]))
			ring[(i+1)%10] = uint64(id)
			x.addrs = append(x.addrs, id.Address())
			for j, want := range ring {
				if got := x.state()[fmt.Sprint("rp", j+1)].Uint; got != want {
					x.t.Fatalf("%s: rp%d is %d, want %d", x.arm, j+1, got, want)
				}
			}
			if got := x.account(id.Address()).MicroAlgos.Raw; got != 450_000 {
				x.t.Fatal("the pool has", got)
			}
			x.set(id, "f", uint64(i)) // no two pools may have the same settings
			if i%2 == 0 {
				x.good(x.pass(id, deskRegister))
				x.bad(x.pass(id, deskRegister))
			}
		}
		change := func(f func(group []tx.Transaction)) {
			g := x.deploy(1)
			f(g)
			x.step(g...)
		}
		for _, v := range []uint64{0, 4_999_999, 5_000_001} {
			change(func(g []tx.Transaction) { g[0].Amount.Raw = v })
		}
		change(func(g []tx.Transaction) { g[0].Receiver = x.addrs[deskBoss] })
		change(func(g []tx.Transaction) { g[0] = x.transfer(deskUser, x.id.Address(), 0, 0) })
		change(func(g []tx.Transaction) { g[0] = x.call(deskUser, deskNoop, word(1)) })
		for _, class := range []uint64{4, 5, math.MaxUint64} {
			change(func(g []tx.Transaction) { g[1].ApplicationArgs[9] = word(class) })
		}
		for _, config := range []uint64{0, uint64(x.id), uint64(x.config) + 1} {
			change(func(g []tx.Transaction) { g[1].ApplicationArgs[3] = word(config) })
		}
		for _, provider := range []uint64{0, uint64(x.config), 999_999} { // any value goes to the pool
			change(func(g []tx.Transaction) { g[1].ApplicationArgs[4] = word(provider) })
		}
		for i := range uint64(4) { // an asset that does not exist
			change(func(g []tx.Transaction) { g[1].ApplicationArgs[1+i%2] = word(1 + 77_777*(i/2)) })
		}
		for fee := range uint64(5) {
			change(func(g []tx.Transaction) { g[1].Fee.Raw = 1000 * fee; g[0].Fee.Raw = 1000 })
		}
		x.step(x.deploy(1)[1]) // nothing before it
		x.step(x.deploy(1)[1], x.deploy(1)[0])
		// Programs that do not work.
		for _, code := range [][]byte{{10, 0x81, 0}, {11, 0x81, 1}, {10, 0x81, 1}, {0xff}, nil, teal(x.t, 10, "txn ApplicationID\n!"), bytes.Repeat([]byte{10}, 8192)} {
			x.step(x.load(uint64(max(len(code), 1)), 0, code[:min(len(code), 1024)]))
			x.step(x.deploy(1)...)
		}
		x.place(nil, map[string][]byte{"capb1": code}) // half of the boxes
		x.bad(x.deploy(1)...)
		x.place(nil, map[string][]byte{"capb2": code})
		x.bad(x.deploy(1)...)
		for _, at := range []any{nil, uint64(0), uint64(9), uint64(10), uint64(11), uint64(math.MaxUint64), []byte("1")} {
			x.place(map[string]any{"rpi": at}, map[string][]byte{"capb1": code, "capb2": {}})
			x.step(x.deploy(1)...)
			x.step(x.deploy(1)...)
		}
	})

	run("register", func(x *desk) {
		x.ready(nil)
		x.bad(x.pass(x.pool, deskRegister)) // it is registered
		x.bad(x.call(deskStranger, deskRegister))
		for i := range 11 { // each place in the list, and none
			state := map[string]any{"rp1": uint64(0)}
			if i < 10 {
				state[fmt.Sprint("rp", i+1)] = uint64(x.pool)
			}
			x.place(state, nil)
			if x.step(x.pass(x.pool, deskRegister)) != (i < 10) {
				x.t.Fatal(x.arm, "place", i)
			}
			if i < 10 {
				want := blank(x.a, x.b, 1, 1000, deskPeriods)
				x.stands([]string{boxOf(x.pool), pairOf(x.a, x.b)}, []statistics{want, want})
			}
		}
		x.place(nil, nil)
		x.forms(1, x.pass(x.pool, deskRegister))
		x.place(nil, nil)
		x.without(x.pass(x.pool, deskRegister))
		for _, k := range []string{"a", "b", "c", "pMin", "pMax", "f", "lp", "price"} {
			was := x.state0(x.pool)[k]
			for _, v := range []any{nil, []byte{}, []byte("12345678"), uint64(0), uint64(255), uint64(256), uint64(math.MaxUint64)} {
				x.place(nil, nil)
				x.set(x.pool, k, v)
				x.step(x.pass(x.pool, deskRegister))
			}
			x.set(x.pool, k, was)
		}
		// A second pool with the same settings, and with each one changed.
		x.place(nil, nil)
		x.good(x.pass(x.pool, deskRegister))
		x.good(x.trade(x.pool, trade{500, 700, 10, 20, 1, 2}))
		x.store(teal(x.t, 10, deskPool))
		second := x.second()
		x.bad(x.pass(second, deskRegister))
		for i, k := range []string{"a", "b", "c", "pMin", "pMax", "f"} {
			was := x.state0(second)[k]
			x.set(second, k, was+1+uint64(i))
			r := x.do(x.pass(second, deskRegister))
			if r.FailureMessage != "" {
				x.t.Fatal(k, r.FailureMessage)
			}
			n := x.state0(second)
			price := uint64(600) // the last one of the pair
			if k == "a" || k == "b" {
				price = 1000
			}
			want := blank(n["a"], n["b"], n["c"], price, deskPeriods)
			x.stands([]string{boxOf(second)}, []statistics{want})
			x.set(second, k, was)
			second = x.second()
		}
		// Boxes of another size stand in the way.
		s := x.pass(x.pool, deskRegister)
		for i := range s.Boxes {
			for _, n := range []int{1, 7, 8, 447, 448, 449} {
				x.place(nil, map[string][]byte{string(s.Boxes[i].Name): make([]byte, n)})
				x.step(x.pass(x.pool, deskRegister))
			}
		}
		for _, k := range []string{"p1", "p2", "p3", "p4", "rp1", "rp2", "rp3", "rp4", "rp5", "rp6", "rp7", "rp8", "rp9", "rp10"} {
			for _, v := range []any{nil, []byte("1"), uint64(5)} {
				state := map[string]any{"rp1": uint64(0), k: v}
				if k[0] == 'p' {
					state["rp10"] = uint64(x.pool)
				}
				x.place(state, nil)
				x.step(x.pass(x.pool, deskRegister))
			}
		}
		x.place(nil, nil) // no room for the boxes
		x.good(x.call(deskBoss, deskWithdraw, word(uint64(x.config)), word(0), word(99_900_000)))
		for range 6 {
			x.step(x.pass(x.pool, deskRegister))
			x.good(x.pay(deskOwner, 100_000))
		}
	})

	for seed := range uint64(12) {
		run(fmt.Sprint("trades-", seed), func(x *desk) { x.random(seed) })
	}

	run("trade", func(x *desk) {
		x.ready(nil)
		x.bad(x.call(deskStranger, deskTrade, words(0), words(x.a), words(x.b), words(4), words(5), words(6), words(7), words(1), words(1), words(1_000_000_000)))
		ok := trade{900, 1100, 50, 60, 1, 2}
		for _, c := range []struct {
			pool, a, b, scale uint64
			ok                bool
		}{
			{uint64(x.pool), x.a, x.b, 1_000_000_000, true}, {uint64(x.pool), x.a, x.b, 999_999_999, false}, {uint64(x.pool), x.a, x.b, 0, false}, {uint64(x.pool) + 1, x.a, x.b, 1_000_000_000, false},
			{0, x.a, x.b, 1_000_000_000, false}, {uint64(x.pool), x.a + 1, x.b, 1_000_000_000, false}, {uint64(x.pool), x.a, x.b + 1, 1_000_000_000, false}, {uint64(x.pool), x.b, x.a, 1_000_000_000, false},
		} {
			if x.step(x.trades(x.pool, c.pool, c.a, c.b, ok, c.scale)) != c.ok {
				x.t.Fatalf("%s: %+v", x.arm, c)
			}
		}
		for _, v := range []trade{{0, 0, 1, 1, 0, 0}, {1, 0, 1, 1, 0, 0}, {1, 2, 0, 5, 0, 0}, {1, 2, 5, 0, 0, 0}, {1, 2, 0, 0, 0, 0}, {1, 2, 5, 5, 5, 0}, {1, 2, 5, 5, 6, 0}, {1, 2, 5, 5, 0, 6}, {1, 2, 5, 5, 5, 5},
			{math.MaxUint64, 0, 5, 5, 0, 0}, {math.MaxUint64, 1, 5, 5, 0, 0}, {math.MaxUint64, math.MaxUint64, 5, 5, 0, 0}, {1 << 63, 1 << 63, 5, 5, 0, 0}, {1 << 63, 1<<63 - 1, 5, 5, 0, 0}} {
			x.books(x.pool, deskPeriods, v)
		}
		for fee := uint64(2000); fee <= 4000; fee += 1000 { // two calls for budget
			a := x.trade(x.pool, ok)
			a.Fee.Raw = fee
			if x.step(a) != (fee == 4000) {
				x.t.Fatal(x.arm, "fee", fee)
			}
		}
		// Without one of the boxes, and with a box of another pair.
		for _, name := range []string{boxOf(x.pool), pairOf(x.a, x.b)} {
			row := blank(x.a, x.b, 1, 1000, deskPeriods)
			x.place(nil, map[string][]byte{name: row.bytes()})
			x.step(x.trade(x.pool, ok))
			for i := range 2 {
				x.ready(nil, func(own, pair *statistics) {
					if name[0] == 'p' {
						own[i]++
					} else {
						pair[i]++
					}
				})
				x.step(x.trade(x.pool, ok))
				x.step(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(uint64(x.pool))))
				x.step(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(0)))
				x.step(x.call(deskStranger, deskStatus, word(uint64(x.pool))))
			}
		}
		x.place(nil, nil)
		x.step(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(uint64(x.pool))))
		x.step(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(0)))
		x.step(x.call(deskStranger, deskStatus, word(uint64(x.pool))))
	})

	// Each sum at its limit in each period of each box, with the others small.
	for side, name := range []string{"pool", "pair"} {
		run("limits-"+name, func(x *desk) {
			long := [4]uint64{1 << 40, 1 << 41, 1 << 42, 1 << 43} // nothing ends
			for i := range 4 {
				for j, by := range []uint64{48, 57, 3, 4} { // what the trade below adds
					for over := range uint64(2) {
						x.ready(map[string]any{"p1": long[0], "p2": long[1], "p3": long[2], "p4": long[3]}, func(own, pair *statistics) {
							for _, s := range []*statistics{own, pair} {
								for k := range 4 {
									s[10+13*k], s[6+13*k] = 1, 9
								}
							}
							[]*statistics{own, pair}[side][5+13*i+j] = math.MaxUint64 - by + over
						})
						if x.books(x.pool, long, trade{900, 1100, 51, 61, 3, 4}) != (over == 0) {
							x.t.Fatal(x.arm, "limit", i, j, over)
						}
					}
				}
				// Nothing is left of the amount, and there was nothing before.
				x.ready(map[string]any{"p1": long[0], "p2": long[1], "p3": long[2], "p4": long[3]}, func(own, pair *statistics) {
					for _, s := range []*statistics{own, pair} {
						for k := range 4 {
							s[10+13*k], s[6+13*k], s[9+13*k] = 1, 9, 55
						}
					}
					[]*statistics{own, pair}[side][6+13*i] = 0
				})
				if x.books(x.pool, long, trade{900, 1100, 51, 61, 3, 61}) {
					x.t.Fatal(x.arm, "nothing", i)
				}
			}
			for _, k := range []string{"p1", "p2", "p3", "p4"} { // lengths that the provider never writes
				for _, v := range []any{nil, uint64(0), []byte("60"), uint64(1), uint64(math.MaxUint64)} {
					x.ready(map[string]any{k: v}, func(own, pair *statistics) { own[9], own[10], pair[23] = 1, 2, 3 })
					x.step(x.trade(x.pool, trade{900, 1100, 51, 61, 3, 4}))
				}
			}
		})
	}

	run("math", func(x *desk) {
		x.ready(nil)
		most := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
		values := []*big.Int{big.NewInt(0), big.NewInt(1), big.NewInt(1_000_000_007), new(big.Int).Lsh(big.NewInt(1), 255), most}
		for _, in := range values {
			for _, balance := range values {
				for _, liquidity := range values {
					r := x.do(x.call(deskStranger, deskShare, full(in), full(balance), full(liquidity)))
					if liquidity.Sign() == 0 {
						continue
					}
					n := new(big.Int).Mul(in, balance)
					if n.Div(n, liquidity); n.BitLen() <= 256 {
						x.says(r, full(n))
					} else if r.FailureMessage == "" {
						x.t.Fatal(x.arm, "too large", n)
					}
				}
			}
		}
	})

	run("withdraw", func(x *desk) {
		id := x.issue()
		x.open()
		config := word(uint64(x.config))
		join := x.call(deskBoss, deskWithdraw, config, word(uint64(id)), word(5))
		join.ForeignAssets = []basics.AssetIndex{id}
		x.bad(join) // the provider has none, and no method to join
		// Only an earlier program can have joined.
		x.earlier, x.id = append(x.earlier, x.id), 0
		x.schema = basics.StateSchema{NumUint: 16, NumByteSlice: 2}
		x.setup("txn ApplicationID\nbz init\ntxn NumAppArgs\nbz ready\n"+opt+"\nb ready\ninit:\n"+putAll(map[string]any{"B": uint64(x.config)}), 0, 3)
		in := x.app(deskOwner, "01")
		in.ForeignAssets, in.Fee.Raw = []basics.AssetIndex{id}, 2000
		x.must("setup.join", x.pay(deskOwner, 1_000_000), in, x.transfer(deskOwner, x.id.Address(), id, 100))
		x.update()
		join.ApplicationID = x.id
		x.bad(join) // the boss has not joined
		x.good(x.transfer(deskBoss, x.addrs[deskBoss], id, 0))
		x.says(x.good(join), word(5))
		for _, c := range []struct {
			asset, amount uint64
			ok            bool
		}{{uint64(id), 0, true}, {uint64(id), 95, true}, {uint64(id), 1, false}, {uint64(id) + 1, 1, false}, {0, 0, true}, {0, 800_000, true}, {0, 800_000, false}, {0, math.MaxUint64, false}} {
			a := join
			a.ApplicationArgs = append(slices.Clone(join.ApplicationArgs[:2]), words(c.asset), words(c.amount))
			if x.step(a) != c.ok {
				x.t.Fatalf("%s: %+v", x.arm, c)
			}
		}
		for _, a := range []tx.Transaction{join, x.call(deskBoss, deskWithdraw, config, word(0), word(0))} {
			a.ApplicationArgs = slices.Clone(a.ApplicationArgs)
			a.ApplicationArgs[3], a.Fee.Raw = word(0), 1000
			x.bad(a)
			a.Fee.Raw = 2000
			x.good(a)
			a.ForeignAssets = nil
			x.step(a)
		}
	})

	run("online", func(x *desk) {
		x.ready(nil)
		x.good(x.online())
		for i, sizes := range [][]int{{0, 31, 33}, {0, 31, 33}, {0, 63, 65}} {
			for _, n := range sizes {
				a := x.online()
				a.ApplicationArgs[2+i] = text(strings.Repeat("k", n))
				x.step(a)
			}
		}
		for i := range 4 {
			for _, v := range []uint64{0, 1, 5000, 1 << 24, 1<<24 + 1, math.MaxUint64} {
				a := x.online()
				a.ApplicationArgs[5+i] = word(v)
				x.step(a)
			}
		}
		for _, fee := range []uint64{1000, 2000} {
			a := x.online()
			a.Fee.Raw = fee
			x.step(a)
		}
	})
}

func (x *desk) online() tx.Transaction {
	key := func(b string, n int) []byte { return text(strings.Repeat(b, n)) }
	return x.call(deskBoss, deskOnline, word(uint64(x.config)), key("v", 32), key("s", 32), key("p", 64), word(1), word(1_000_000), word(1000), word(1000))
}

// second is a new pool with the same settings, started by the provider.
func (x *desk) second() basics.AppIndex {
	x.t.Helper()
	a, b := x.a, x.b
	r := x.good(x.deploy(1)...)
	id := basics.AppIndex(binary.BigEndian.Uint64([]byte(r.Txns[1].Txn.EvalDelta.Logs[0])[4:]))
	x.addrs = append(x.addrs, id.Address())
	x.describe(id, a, b, 1, 900, 1100, 5, 77, 1000)
	return id
}

// random sends trades of all sizes over a few minutes, days, weeks and years.
func (x *desk) random(seed uint64) {
	x.t.Helper()
	rng := rand.New(rand.NewPCG(seed, 106))
	x.place(nil, nil)
	x.good(x.pass(x.pool, deskRegister))
	size := func() uint64 { return rng.Uint64() >> rng.IntN(64) }
	most := uint64(1) << min(20+4*seed, 62)
	for range 40 {
		t := trade{rng.Uint64N(most), rng.Uint64N(most), 1 + rng.Uint64N(most), 1 + rng.Uint64N(most), 0, 0}
		t.feeA, t.feeB = rng.Uint64N(t.a+1), rng.Uint64N(t.b+1)
		if rng.IntN(6) == 0 {
			t = trade{size(), size(), size(), size(), size(), size()}
		}
		x.books(x.pool, deskPeriods, t)
		x.jump([]uint64{0, 1, 25, 59, 60, 61, 3600, 86399, 86400, 500_000, 604_800, 20_000_000, 31_536_000}[rng.IntN(13)])
	}
	x.good(x.call(deskStranger, deskStatus, word(uint64(x.pool))))
}

// poolLife has the deployed program of a real pool, version 01-06-04. The
// provider starts it, lists it and hears of its trades.
func poolLife(w *world) {
	c := newCLAMM(w, 6, 6)
	c.early, w.inside, w.light = true, map[int]bool{}, true
	x := &desk{xgovWorld: &xgovWorld{world: w}, config: c.config, a: uint64(c.a), b: uint64(c.b), names: map[string]bool{}}
	x.open()
	provider := x.id
	c.pools = provider
	x.addrs = append(x.addrs, provider.Address())
	x.must("setup.p", x.tell(c.config, "p", uint64(provider)))
	x.store(audit(w.t, earlyDigest))
	start := []tx.Transaction{x.pay(deskUser, 5_000_000), x.call(deskUser, deskDeploy, words(x.a), words(x.b), words(uint64(c.config)), words(uint64(provider)), words(c.fee), words(c.low), words(c.high), words(c.price), words(1))}
	start[1].Fee.Raw, start[1].ForeignAssets = 20_000, []basics.AssetIndex{c.a, c.b}
	r := x.good(start...)
	pool := basics.AppIndex(binary.BigEndian.Uint64([]byte(r.Txns[1].Txn.EvalDelta.Logs[0])[4:]))
	x.pool = pool
	x.addrs = append(x.addrs, pool.Address())
	state := x.state0(pool)
	c.lp = basics.AssetIndex(state["lp"])
	// send passes a group to the pool. The last call names the boxes.
	send := func(build func() []tx.Transaction) simulation.TxnGroupResult {
		w.id = pool
		group := build()
		w.id = provider
		settings := words(x.a, x.b, state["pMin"], state["pMax"], state["f"])
		boxes := x.call(deskStranger, deskNoop, word(1))
		for _, n := range []string{boxOf(pool), pairOf(x.a, x.b), "pc" + string(settings) + string(word(1)), "fc" + string(word(uint64(pool))) + string(settings) + string(word(state["lp"])) + "\x01"} {
			boxes.Boxes = append(boxes.Boxes, tx.BoxRef{Name: []byte(n)})
		}
		return x.good(append(group, boxes)...)
	}
	send(func() []tx.Transaction {
		return []tx.Transaction{c.gift(pool.Address(), 1_000_000), c.call(clammStranger, clammRegister), c.transfer(clammUser, x.addrs[clammUser], c.lp, 0)}
	})
	names := []string{boxOf(pool), pairOf(x.a, x.b)}
	want := blank(x.a, x.b, 1, c.price, deskPeriods)
	x.stands(names, []statistics{want, want})
	send(func() []tx.Transaction { return c.add(600_000_000, 500_000_000) })
	for i, seconds := range []uint64{1, 1, 45, 60, 86400, 5, 604_800, 31_536_000, 0, 0} {
		now := w.now()
		r := send(func() []tx.Transaction {
			return c.swap([]basics.AssetIndex{c.a, c.b}[i%2], uint64(1_000_000+77_777*i), 0)
		})
		event := ""
		for _, inner := range r.Txns[1].Txn.EvalDelta.InnerTxns {
			if inner.Txn.ApplicationID == provider {
				event = inner.EvalDelta.Logs[0]
			}
		}
		if len(event) != 84 {
			w.t.Fatalf("event %x", event)
		}
		n := func(i int) uint64 { return binary.BigEndian.Uint64([]byte(event[4+8*i:])) }
		if !want.add(now, deskPeriods, trade{n(3), n(4), n(5), n(6), n(7), n(8)}) {
			w.t.Fatal("trade")
		}
		x.stands(names, []statistics{want, want})
		w.jump(seconds)
	}
	x.says(x.good(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(uint64(pool)))), want.bytes())
	x.says(x.good(x.call(deskStranger, deskPrice, word(x.a), word(x.b), word(0))), want.bytes())
	x.says(x.good(x.call(deskStranger, deskStatus, word(uint64(pool)))), want.bytes())
}

// tell stores a value in the configuration of newCLAMM.
func (x *desk) tell(id basics.AppIndex, key string, n uint64) tx.Transaction {
	a := x.app(deskBoss, hexOf("int"), []byte(key), word(n))
	a.ApplicationID = id
	return a
}
