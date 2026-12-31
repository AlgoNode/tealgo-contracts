// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/subscriptions/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

//tealgo:package
package subscription

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"

// The fees that the DAO sets: one amount and two shares.
func fees() bytes {
	list, _ := OtherGlobal[bytes](base.DAO.Must(), "subscription_fees")
	return list
}

func serviceCreationFee() uint64 { return ExtractUint64(fees(), 0) }

// Amounts is how a payment is split.
type Amounts struct {
	AkitaFee   uint64
	TriggerFee uint64
	LeftOver   uint64
}

func split(amount uint64) Amounts {
	list := fees()
	akitaFee := share(amount, ExtractUint64(list, 8), 2)
	triggerFee := share(amount, ExtractUint64(list, 16), 1)
	return Amounts{AkitaFee: akitaFee, TriggerFee: triggerFee, LeftOver: amount - (akitaFee + triggerFee)}
}

// share is a part of an amount in 1/1000 of a percent, but not less than least.
func share(amount, percentage, least uint64) uint64 {
	if percentage == 0 {
		return 0
	}
	part := income.Percent(amount, percentage)
	if part == 0 && amount > 0 {
		return least
	}
	return part
}
