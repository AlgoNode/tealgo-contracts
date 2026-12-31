//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"bytes"
	"fmt"
	"math/big"
	"strings"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

// The synthetic registry can receive stakeRemoved, burn a fixed budget in
// a signed sibling, or issue the validator's zero-fee pay + addStake group.
const retiRegistry = `txn ApplicationID
bz done
global CallerApplicationID
bnz done
txn NumAppArgs
bz burn
itxn_begin
int pay
itxn_field TypeEnum
txna ApplicationArgs 1
btoi
itxn_field Amount
txna ApplicationArgs 3
itxn_field Receiver
int 0
itxn_field Fee
itxn_next
int appl
itxn_field TypeEnum
byte 0xf9c70cbd
itxn_field ApplicationArgs
txna Applications 1
itxn_field ApplicationID
txna ApplicationArgs 2
itxn_field ApplicationArgs
int 0
itxn_field Fee
itxn_submit
b done
burn:
int 0
`

type retiSeed struct {
	slot                          int
	empty                         bool
	binSize, stake, rewards, ewma uint64
	burn                          int
}

func retiWord(x uint64) *big.Int { return new(big.Int).SetUint64(x) }

func reti128(x *big.Int) []byte { return x.FillBytes(make([]byte, 16)) }

func retiRefs(index uint64) []tx.BoxRef {
	refs := make([]tx.BoxRef, 7)
	refs[0] = tx.BoxRef{Index: index, Name: []byte("stakers")}
	return refs
}

func (s retiSeed) rows(owner basics.Address) ([]byte, int) {
	box := make([]byte, 12800)
	count := 0
	for i := 0; i < 200 && s.stake != 0; i++ {
		row := box[64*i : 64*(i+1)]
		if i == s.slot {
			if s.empty {
				continue
			}
			copy(row, owner[:])
		} else {
			copy(row[24:], word(uint64(i+1)))
		}
		copy(row[32:], word(s.stake))
		copy(row[40:], word(17))
		copy(row[56:], word(3))
		count++
	}
	return box, count
}

func (s retiSeed) install(w *world) basics.AppIndex {
	box, count := s.rows(w.addrs[0])
	total := uint64(count) * s.stake
	acc := new(big.Int).Mul(retiWord(total), retiWord(s.binSize))
	w.boxes, w.schema = []string{"stakers"}, retiSchema
	w.setup(fmt.Sprintf(`txn ApplicationID
bz init
txn NumAppArgs
bz ready
byte "stakers"
int 12800
box_create
pop
byte "stakers"
txna ApplicationArgs 1
btoi
txna ApplicationArgs 2
box_replace
b ready
init:
byte "creatorApp"
global CurrentApplicationID
int 1
+
app_global_put
byte "validatorId"
int 7
app_global_put
byte "poolId"
int 2
app_global_put
byte "stakeAccumulator"
byte 0x%x
app_global_put
byte "ewma"
byte 0x%x
app_global_put
byte "rewardAccumulator"
int %d
app_global_put
byte "roundsPerDay"
int %d
app_global_put
byte "binRoundStart"
int 0
app_global_put
byte "numStakers"
int %d
app_global_put
byte "staked"
int %d
app_global_put
byte "minEntryStake"
int 100
app_global_put`, reti128(acc), reti128(retiWord(s.ewma)), s.rewards, s.binSize, count, total), 0, 2)
	a := w.app(0, "")
	a.ApplicationID = 0
	a.ApprovalProgram = teal(w.t, 11, retiRegistry+strings.Repeat("!\n", s.burn)+"pop\ndone:\nint 1")
	a.ClearStateProgram = teal(w.t, 11, "int 1")
	id := w.must("setup.registry", a).Txns[0].Txn.ApplyData.ApplicationID
	if id != w.id+1 {
		w.t.Fatal("registry id")
	}
	w.addrs = append(w.addrs, id.Address())
	fund := w.pay(0, 10000000)
	fund.Receiver = id.Address()
	w.must("setup.fund", w.pay(0, total+10000000), fund)
	// 31 records leave room for the offset and marker in the 2048-byte argument limit.
	var writes []tx.Transaction
	for i := 0; i < len(box); i += 31 * 64 {
		a := w.app(0, "01", word(uint64(i)), box[i:min(i+31*64, len(box))])
		a.Boxes = retiRefs(0)
		writes = append(writes, a)
	}
	w.must("setup.box", writes...)
	w.update()
	if !bytes.Equal(box, w.box("stakers")) {
		w.t.Fatal("seed box mismatch")
	}
	return id
}

func addStake(w *world, id basics.AppIndex, staker int, amount, fee uint64) tx.Transaction {
	receiver := w.id.Address()
	a := w.app(0, "01", word(amount), w.addrs[staker][:], receiver[:])
	a.ApplicationID = id
	a.ForeignApps = []basics.AppIndex{w.id}
	a.Boxes = retiRefs(1)
	a.Fee.Raw = fee
	return a
}
