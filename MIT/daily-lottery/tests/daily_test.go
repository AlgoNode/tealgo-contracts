//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/algorand/go-algorand/data/basics"
	"github.com/algorand/go-algorand/data/bookkeeping"
	"github.com/algorand/go-algorand/data/committee"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/ledgercore"
	"github.com/algorand/go-algorand/protocol"
)

// What the tests of the Algorand Daily Lottery and of its Spin & Win share.

const (
	dailyBeaconID = basics.AppIndex(1_615_566_206) // of mainnet, which the lottery names
	dailyClear    = "d17be8c9ad6dedb5b4394a8fdc00273a4deb4725415ff8ce151a12544b4a280a"
	dailyIssuer   = 8 // of LOTT, and it can freeze it
	dailyDay      = 86_400
)

// dailyBeacon stands for the randomness beacon. It answers with the seed of the
// block that the caller names, in the form of the result of its method. A
// stored answer replaces that: the log as it is, or none for "silent".
const dailyBeacon = `txn ApplicationID
bz ready
txna ApplicationArgs 0
byte "answer"
==
bnz store
int 0
byte "answer"
app_global_get_ex
bz seed
dup
byte "silent"
==
bnz ready
log
b ready
seed:
pop
txn NumAppArgs
int 3
==
assert
txna ApplicationArgs 0
method "get(uint64,byte[])byte[]"
==
assert
txna ApplicationArgs 2
byte 0x0000
==
assert
byte 0x151f7c750020
txna ApplicationArgs 1
btoi
block BlkSeed
concat
log
b ready
store:
byte "answer"
txna ApplicationArgs 1
len
bz forget
txna ApplicationArgs 1
app_global_put
b ready
forget:
app_global_del`

type dailyWorld struct {
	*world
	lott basics.AssetIndex
}

// dailyStart makes the beacon the first thing that the ledger creates.
func dailyStart(g bookkeeping.GenesisBalances, b *bookkeeping.Block) {
	calm(g, b)
	b.TxnCounter = uint64(dailyBeaconID) - 1
}

// newDaily creates the beacon and the asset before the application under test.
func newDaily(w *world) *dailyWorld {
	x := &dailyWorld{world: w}
	x.id = 1 // of nobody
	a := x.app(0, "")
	a.ApplicationID, a.GlobalStateSchema.NumByteSlice = 0, 1
	a.ApprovalProgram, a.ClearStateProgram = teal(x.t, 11, dailyBeacon+"\nready:\nint 1"), teal(x.t, 11, "int 1")
	if id := x.must("setup.beacon", a).Txns[0].Txn.ApplyData.ApplicationID; id != dailyBeaconID {
		x.t.Fatal("the beacon is application", id)
	}
	issue := tx.Transaction{Type: protocol.AssetConfigTx}
	issuer := x.addrs[dailyIssuer]
	issue.Sender, issue.Fee.Raw = issuer, 1000
	issue.AssetParams = basics.AssetParams{Total: math.MaxUint64, Freeze: issuer, Clawback: issuer, Manager: issuer}
	x.lott = x.must("setup.issue", issue).Txns[0].Txn.ApplyData.ConfigAsset
	x.id = 0
	return x
}

// answers stores the next answers of the beacon. An empty one brings the seeds
// of the blocks back.
func (x *dailyWorld) answers(log string) {
	x.t.Helper()
	a := x.app(0, "")
	a.ApplicationID, a.ApplicationArgs = dailyBeaconID, [][]byte{[]byte("answer"), []byte(log)}
	x.must("setup.answer", a)
}

// seeds adds a block with this seed, as agreement would write one. The other
// blocks of the test ledger have the seed zero.
func (x *dailyWorld) seeds(seed [32]byte) {
	x.t.Helper()
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.BlockHeader.Seed = committee.Seed(seed) })
}

// seedAt reads the seed of a round from the ledger.
func (x *dailyWorld) seedAt(round uint64) string {
	h, e := x.l.BlockHdr(basics.Round(round))
	check(x.t, e)
	return string(h.Seed[:])
}

// round is what a program sees in the next group.
func (x *dailyWorld) round() uint64 { return uint64(x.l.Latest()) + 1 }

// clock sets what the next group sees as the latest timestamp.
func (x *dailyWorld) clock(now uint64) {
	x.t.Helper()
	x.amend(func(b *bookkeeping.Block, _ *ledgercore.StateDelta) { b.TimeStamp = int64(now) })
}

func (x *dailyWorld) waits(rounds int) {
	for range rounds {
		x.jump(3)
	}
}

// named is a call of a method by its name.
func (x *dailyWorld) named(from int, name string, args ...[]byte) tx.Transaction {
	a := x.app(from, "")
	a.ApplicationArgs = append([][]byte{[]byte(name)}, args...)
	a.ForeignAssets, a.ForeignApps = []basics.AssetIndex{x.lott}, []basics.AppIndex{dailyBeaconID}
	return a
}

func (x *dailyWorld) want(pass bool, group ...tx.Transaction) []string {
	x.t.Helper()
	r := x.run(fmt.Sprintf("%04d", len(x.records)), group...)
	if (r.FailureMessage == "") != pass {
		x.t.Fatalf("%s: group %d: %q", x.arm, len(x.records), r.FailureMessage)
	}
	return r.Txns[len(group)-1].Txn.EvalDelta.Logs
}

// logged is want for a call that passes with one log.
func (x *dailyWorld) logged(log string, group ...tx.Transaction) {
	x.t.Helper()
	if got := x.want(true, group...); len(got) != 1 || got[0] != log {
		x.t.Fatalf("%s: group %d logs %q, want %q", x.arm, len(x.records), got, log)
	}
}

func (x *dailyWorld) algo(who basics.Address) uint64 { return x.account(who).MicroAlgos.Raw }

func (x *dailyWorld) has(who int) uint64 { return x.account(x.addrs[who]).Assets[x.lott].Amount }

// dailyStored takes the place of the application before the tested program. It
// stores what the calls name: keys of the application, of the sender, or boxes.
const dailyStored = `txn NumAppArgs
bz ready
txna ApplicationArgs 0
byte "int"
==
bnz number
txna ApplicationArgs 0
byte "local"
==
bnz own
txna ApplicationArgs 0
byte "box"
==
bnz box
txna ApplicationArgs 1
txna ApplicationArgs 2
app_global_put
b ready
number:
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_global_put
b ready
own:
txn Sender
txna ApplicationArgs 1
txna ApplicationArgs 2
btoi
app_local_put
b ready
box:
txna ApplicationArgs 1
txna ApplicationArgs 2
box_put`

func (x *dailyWorld) store(from int, kind, key string, value []byte) {
	x.t.Helper()
	a := x.app(from, "")
	a.ApplicationArgs = [][]byte{[]byte(kind), []byte(key), value}
	if kind == "box" {
		a.Boxes = []tx.BoxRef{{Name: []byte(key)}, {}, {}}
	}
	x.must("setup.store", a)
}

func (x *dailyWorld) storeAll(state map[string]basics.TealValue) {
	x.t.Helper()
	for _, k := range slices.Sorted(maps.Keys(state)) {
		if v := state[k]; v.Type == basics.TealUintType {
			x.store(0, "int", k, word(v.Uint))
		} else {
			x.store(0, "bytes", k, []byte(v.Bytes))
		}
	}
}

// faults is a payment and a call with every set of four faults: a third member,
// another kind of transaction, another receiver and another payer.
func (x *dailyWorld) faults(good func() []tx.Transaction) (all [][]tx.Transaction) {
	for set := range 16 {
		g := good()
		if set&2 != 0 {
			give := x.transfer(1, x.id.Address(), x.lott, 0)
			give.Sender = g[0].Sender
			g[0] = give
		}
		if set&4 != 0 && set&2 != 0 {
			g[0].AssetReceiver = x.addrs[3]
		} else if set&4 != 0 {
			g[0].Receiver = x.addrs[3]
		}
		if set&8 != 0 {
			g[0].Sender = x.addrs[2]
		}
		if set&1 != 0 {
			g = append(g, x.pay(4, 0))
		}
		all = append(all, g)
	}
	return all
}

// forms sends the last call of a group in every malformed way: other actions,
// too few, too many, shorter and longer arguments, and as a creation. The
// creator can delete the application, so that comes from the others only.
func (x *dailyWorld) forms(born tx.Transaction, group ...tx.Transaction) {
	x.t.Helper()
	last := len(group) - 1
	call := group[last]
	send := func(a tx.Transaction) {
		g := slices.Clone(group)
		g[last] = a
		x.step(g...)
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.ClearStateOC, tx.UpdateApplicationOC, tx.DeleteApplicationOC} {
		a := call
		a.OnCompletion = oc
		if oc == tx.UpdateApplicationOC {
			a.ApprovalProgram, a.ClearStateProgram = x.code.approval, x.code.clear
		}
		if oc != tx.DeleteApplicationOC || a.Sender != x.addrs[0] {
			send(a)
		}
	}
	args := func(list ...[]byte) {
		a, b := call, born
		a.ApplicationArgs = list
		send(a)
		// The last call always fails, so that no second application stays behind.
		b.ApplicationArgs = list
		x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), b, x.named(4, "none"))
	}
	all := call.ApplicationArgs
	for i := range all {
		args(all[:i]...)
		for _, change := range [][]byte{nil, all[i][:len(all[i])-1], append(slices.Clone(all[i]), 0), append([]byte{0}, all[i]...)} {
			bad := slices.Clone(all)
			bad[i] = change
			args(bad...)
		}
	}
	args(append(slices.Clone(all), []byte("more"))...)
}
