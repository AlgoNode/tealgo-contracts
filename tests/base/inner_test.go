//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

// inners checks the inner transactions of one member: type, main operand and fee.
func inners(t *testing.T, r simulation.TxnGroupResult, at int, want ...string) []tx.SignedTxnWithAD {
	t.Helper()
	var got []string
	list := r.Txns[at].Txn.EvalDelta.InnerTxns
	for _, i := range list {
		a := i.Txn
		got = append(got, fmt.Sprintf("%s %d fee %d", a.Type, a.Amount.Raw+a.AssetAmount+uint64(a.ApplicationID), a.Fee.Raw))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("inner %q, want %q", got, want)
	}
	return list
}

func returnedID(r simulation.TxnGroupResult) uint64 {
	list := logs(r)
	return binary.BigEndian.Uint64([]byte(list[len(list)-1][4:]))
}
