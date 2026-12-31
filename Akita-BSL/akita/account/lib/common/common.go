// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58 and escrow,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882 (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-28: rewritten in TealGo.

// Package common has what the contracts with two revisions share.
//
//tealgo:package
package common

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"

// Revision is 1 or 2, in the order of the commits above. The second one logs
// why it refuses a call.
const Revision = Template[uint64]("REVISION")

func Check(ok bool, reason bytes) {
	if Revision == 2 {
		wallet.Check(ok, reason)
	} else {
		Assert(ok, "refused")
	}
}

func Exists(box bytes) bool {
	_, there := BoxLen(box)
	return there
}

func Read(box bytes) bytes {
	data, there := BoxGet(box)
	Assert(there, "no box")
	return data
}

// Replace is for a box that may change its length.
func Replace(box bytes, data bytes) {
	_ = BoxDelete(box)
	BoxPut(box, data)
}
