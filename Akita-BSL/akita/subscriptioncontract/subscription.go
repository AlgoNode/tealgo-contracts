// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/subscriptions/contract.algo.ts, constants.ts and types.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

// Package subscription is what the two releases of the Akita Subscriptions
// have in common. A merchant offers services, and users subscribe to them or
// donate. Everybody can trigger a payment that is due and earns a fee for it.
//
// The template RELEASE is 1 or 2. The second release logs a code for each
// failure, and a service can name an account for its income.
//
//tealgo:package
package subscription

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"
import "tealgo/tx"
import "tealgo/ledger"

const release = income.Release

// Key names a subscription by its user, or a service by its merchant. The
// numbers of each account start at 1.
type Key struct {
	Address address
	ID      uint64
}

type Subscription struct {
	Recipient   address
	ServiceID   uint64 // 0 for a donation
	StartDate   uint64
	Amount      uint64
	Interval    uint64
	Asset       uint64
	GateID      uint64
	LastPayment uint64
	Streak      uint64
	Escrowed    uint64
}

var subscriptions = BoxMap[Key, Subscription]("s")

// The next number of a user and of a merchant.
var subscriptionsList = BoxMap[address, uint64]("l")
var servicesList = BoxMap[address, uint64]("m")

// Who shares a subscription.
var passes = BoxMap[Key, []address]("p")

// Boxes of blocks hold nothing.
const blocks bytes = "b"

// The deposits for the boxes, in microalgos.
const (
	subscriptionsMBR = 60_500
	listMBR          = 18_900 // for each of the two lists
	blocksMBR        = 15_700
	passesMBR        = 418_900
)

const (
	minAmount            = 4 // base units
	minInterval          = ledger.Minute
	maxPasses            = 5
	maxTitleLength       = 128
	maxDescriptionLength = 3151
)

// The name that the wallet of the DAO has for the escrow, with its length.
const escrowName bytes = "\x00\x11rev_subscriptions"

func blockKey(merchant, user address) bytes {
	return blocks + AddressBytes(merchant)[:16] + AddressBytes(user)[:16]
}

// send moves an asset, or algos if the asset is 0.
func send(to address, asset_, amount uint64) {
	if asset_ != 0 {
		itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: to, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.Payment{Receiver: to, Amount: amount, Fee: 0})
	}
}

// Call runs the methods that both releases have.
func Call() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("activateService()void"):
		activateService()
	case Selector("pauseService(uint64)void"):
		pauseService(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("unpauseService(uint64)void"):
		unpauseService(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("shutdownService(uint64)void"):
		shutdownService(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("block(pay,address)void"):
		block(base.Before(1, tx.KindPayment), Decode[address](txn.ApplicationArgs[1]))
	case Selector("unblock(address)void"):
		unblock(Decode[address](txn.ApplicationArgs[1]))
	case Selector("gatedSubscribe(pay,appl,address,uint64,uint64,uint64)uint64"):
		base.Return(Itob(gatedSubscribe(base.Before(2, tx.KindPayment), base.Before(1, tx.KindApplicationCall))))
	case Selector("subscribe(pay,address,uint64,uint64,uint64)uint64"):
		base.Return(Itob(subscribe(base.Before(1, tx.KindPayment))))
	case Selector("gatedSubscribeAsa(pay,axfer,appl,address,uint64,uint64,uint64)uint64"):
		base.Return(Itob(gatedSubscribeAsa(base.Before(3, tx.KindPayment), base.Before(2, tx.KindAssetTransfer), base.Before(1, tx.KindApplicationCall))))
	case Selector("subscribeAsa(pay,axfer,address,uint64,uint64,uint64)uint64"):
		base.Return(Itob(subscribeAsa(base.Before(2, tx.KindPayment), base.Before(1, tx.KindAssetTransfer))))
	case Selector("deposit(pay,uint64)void"):
		deposit(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("depositAsa(axfer,uint64)void"):
		depositAsa(base.Before(1, tx.KindAssetTransfer), Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("withdraw(uint64,uint64)void"):
		withdraw(Decode[uint64](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))
	case Selector("unsubscribe(uint64)void"):
		unsubscribe(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector(gatedTrigger):
		gatedTriggerPayment(base.Before(1, tx.KindApplicationCall), Decode[Key](txn.ApplicationArgs[1]))
	case Selector("triggerPayment((address,uint64))void"):
		triggerPayment(Decode[Key](txn.ApplicationArgs[1]))
	case Selector("streakCheck((address,uint64))void"):
		streakCheck(Decode[Key](txn.ApplicationArgs[1]))
	case Selector("setPasses(uint64,address[])void"):
		setPasses(Decode[uint64](txn.ApplicationArgs[1]), Decode[[]address](txn.ApplicationArgs[2]))
	case Selector("isBlocked(address,address)bool"):
		base.Return(Encode(base.Exists(blockKey(Decode[address](txn.ApplicationArgs[1]), Decode[address](txn.ApplicationArgs[2])))))
	case Selector("isShutdown(address,uint64)bool"):
		base.Return(Encode(isShutdown(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]))))
	case Selector("newServiceCost(uint64)uint64"):
		base.Return(Itob(newServiceCost(Decode[uint64](txn.ApplicationArgs[1]))))
	case Selector("newSubscriptionCost(address,uint64,uint64)uint64"):
		base.Return(Itob(newSubscriptionCost(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))))
	case Selector("blockCost()uint64"):
		base.Return(Itob(blocksMBR))
	case Selector("getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		base.Return(getSubscription(Decode[Key](txn.ApplicationArgs[1])))
	case Selector("mustGetSubscription((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		base.Return(Encode(mustGetSubscription(Decode[Key](txn.ApplicationArgs[1]))))
	case Selector("isFirstSubscription(address)bool"):
		base.Return(Encode(!subscriptionsList.Exists(Decode[address](txn.ApplicationArgs[1]))))
	case Selector("getServiceList(address)uint64"):
		base.Return(Itob(servicesList.GetOr(Decode[address](txn.ApplicationArgs[1]), 0)))
	case Selector("getSubscriptionList(address)uint64"):
		base.Return(Itob(subscriptionsList.GetOr(Decode[address](txn.ApplicationArgs[1]), 0)))
	case Selector("opUp()void"):
	default:
		Trap()
	}
	return true
}
