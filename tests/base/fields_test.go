//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

// peek runs a signed group on the current ledger without adding its block.
func (w *world) peek(group ...tx.Transaction) simulation.TxnGroupResult {
	w.t.Helper()
	res, e := w.simulate(w.sign(group))
	check(w.t, e)
	return res.TxnGroups[0]
}

func (w *world) mint(sender int, name string) tx.Transaction {
	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = w.addrs[sender], 1000
	a.AssetParams = basics.AssetParams{Total: 1000003, Decimals: 6, DefaultFrozen: true, UnitName: "GLD", AssetName: name, URL: "https://example.org",
		Manager: w.addrs[1], Reserve: w.addrs[2], Freeze: w.addrs[3], Clawback: w.addrs[4]}
	copy(a.AssetParams.MetadataHash[:], "metadata of exactly 32 bytes....")
	return a
}

func (w *world) move(sender, to int, id basics.AssetIndex, amount uint64) tx.Transaction {
	a := tx.Transaction{Type: protocol.AssetTransferTx}
	a.Sender, a.Fee.Raw = w.addrs[sender], 1000
	a.XferAsset, a.AssetAmount, a.AssetReceiver = id, amount, w.addrs[to]
	return a
}
