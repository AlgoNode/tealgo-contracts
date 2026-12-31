//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
)

// Staged setup with real ASA issuance, app opt-ins and reserve transfers.
func (w *world) issue() basics.AssetIndex {
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender = w.addrs[0]
	a.Fee.Raw = 1000
	a.AssetParams.Total = 10000
	return w.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset
}

func (w *world) transfer(from int, to basics.Address, id basics.AssetIndex, n uint64) tx.Transaction {
	a := tx.Transaction{Type: protocol.AssetTransferTx}
	a.Sender = w.addrs[from]
	a.Fee.Raw = 1000
	a.XferAsset = id
	a.AssetReceiver = to
	a.AssetAmount = n
	return a
}

const opt = `itxn_begin
int axfer
itxn_field TypeEnum
global CurrentApplicationAddress
itxn_field AssetReceiver
txna Assets 0
itxn_field XferAsset
int 0
itxn_field Fee
itxn_submit`
