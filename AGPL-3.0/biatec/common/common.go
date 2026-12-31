// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms. The original changed its license files between the revisions
// of the contracts, so this package has both: the files ../LICENSE and
// ../LICENSE-ADDITIONAL-TERMS.md, and the file ../LICENSE-2025. It comes without any warranty. The additional terms
// give no right to use the Biatec trademarks.
// Source: contracts/BiatecClammPool.algo.ts at 76d847ea and 4e2fd246 and
// contracts/BiatecPoolProvider.algo.ts at 595a7bdd.
// Changed on 2026-12-26 to 2026-12-28: rewritten in TealGo.

//tealgo:package
package common

import "tealgo/tx"

// What the two pools and the pool provider of Biatec have word for word: the
// ports biatec.go, biatec0604.go and biatecprovider.go. It is reading arguments
// and settings, and the call that buys budget.

const (
	Result bytes  = "\x15\x1f\x7c\x75" // in front of every answer
	Unit   uint64 = 1_000_000_000      // is 1.0 in base scale
	None   bytes  = "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
)

var (
	ErrAction  = errors.New("action")
	ErrSetting = errors.New("setting is missing")
)

func Number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

// Tail drops the length in front of dynamic bytes.
func Tail(i uint64) bytes { return txn.ApplicationArgs[i][2:] }

// Stored reads a number, which is zero before the first write.
func Stored(key bytes) uint64 {
	n, _ := GRaw(key)
	return CellUint(n)
}

func Setting(config uint64, key bytes) uint64 {
	n, found := OtherGlobalRaw(config, key)
	Assert(found, ErrSetting)
	return CellUint(n)
}

func Running(config uint64) { Assert(Setting(config, "s") == 0, "paused") }

// TopUp buys 700 units with an application that is deleted at once.
func TopUp() {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApprovalProgram: "\x0a\x81\x01", ClearStateProgram: "\x0a\x81\x01", OnCompletion: tx.ActionDeleteApplication})
}
