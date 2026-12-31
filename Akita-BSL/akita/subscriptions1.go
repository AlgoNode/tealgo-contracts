// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/subscriptions/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-28: rewritten in TealGo.

// Package subscriptions is the first release of the Akita Subscriptions, mainnet
// application 3368389628. Build it with -D RELEASE=1. The package subscription has
// what the two releases share. The manual router keeps the order of checks of
// the original.
//
//tealgo:app global=2,1 extra=3
package subscriptions

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/earlycontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/subscriptioncontract"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,uint64)void
//tealgo:wire call NoOp newService(pay,uint64,uint64,uint64,uint64,uint64,string,byte[36],uint8,byte[3])uint64
//tealgo:wire call NoOp setServiceDescription(uint64,byte[])void
//tealgo:wire call NoOp activateService()void
//tealgo:wire call NoOp pauseService(uint64)void
//tealgo:wire call NoOp unpauseService(uint64)void
//tealgo:wire call NoOp shutdownService(uint64)void
//tealgo:wire call NoOp block(pay,address)void
//tealgo:wire call NoOp unblock(address)void
//tealgo:wire call NoOp gatedSubscribe(pay,appl,address,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp subscribe(pay,address,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp gatedSubscribeAsa(pay,axfer,appl,address,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp subscribeAsa(pay,axfer,address,uint64,uint64,uint64)uint64
//tealgo:wire call NoOp deposit(pay,uint64)void
//tealgo:wire call NoOp depositAsa(axfer,uint64)void
//tealgo:wire call NoOp withdraw(uint64,uint64)void
//tealgo:wire call NoOp unsubscribe(uint64)void
//tealgo:wire call NoOp gatedTriggerPayment(appl,(address,uint64))void
//tealgo:wire call NoOp triggerPayment((address,uint64))void
//tealgo:wire call NoOp streakCheck((address,uint64))void
//tealgo:wire call NoOp setPasses(uint64,address[])void
//tealgo:wire call NoOp triggerList((address,uint64[])[])bool[]
//tealgo:wire call NoOp isBlocked(address,address)bool
//tealgo:wire call NoOp isShutdown(address,uint64)bool
//tealgo:wire call NoOp newServiceCost(uint64)uint64
//tealgo:wire call NoOp newSubscriptionCost(address,uint64,uint64)uint64
//tealgo:wire call NoOp blockCost()uint64
//tealgo:wire call NoOp getService(address,uint64)(uint8,uint64,uint64,uint64,uint64,uint64,string,string,byte[36],uint8,byte[3])
//tealgo:wire call NoOp getServicesByAddress(address,uint64,uint64)(uint8,uint64,uint64,uint64,uint64,uint64,string,string,byte[36],uint8,byte[3])[]
//tealgo:wire call NoOp getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp mustGetSubscription((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp getSubscriptionWithDetails((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint8,string,string,byte[36],uint8,byte[3],uint64,uint64,uint64,address[])
//tealgo:wire call NoOp isFirstSubscription(address)bool
//tealgo:wire call NoOp getServiceList(address)uint64
//tealgo:wire call NoOp getSubscriptionList(address)uint64
//tealgo:wire call NoOp optIn(pay,uint64)void
//tealgo:wire call NoOp optInCost(uint64)uint64
//tealgo:wire call NoOp updateAkitaDAOEscrow(uint64)void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	if base.IsUpdate() {
		early.Update(Decode[string](txn.ApplicationArgs[1]))
		return true
	}
	if base.IsCreation(Selector("create(string,uint64,uint64)void")) {
		create(Decode[string](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("newService(pay,uint64,uint64,uint64,uint64,uint64,string,byte[36],uint8,byte[3])uint64"):
		base.Return(Itob(subscription.NewService(base.Before(1, tx.KindPayment), subscription.Offered(), "", Decode[string](txn.ApplicationArgs[6]), look(7))))
	case Selector("setServiceDescription(uint64,byte[])void"):
		setServiceDescription(Decode[uint64](txn.ApplicationArgs[1]), Decode[bytes](txn.ApplicationArgs[2]))
	case Selector("triggerList((address,uint64[])[])bool[]"):
		base.Return(subscription.TriggerList(txn.ApplicationArgs[1]))
	case Selector("getService(address,uint64)(uint8,uint64,uint64,uint64,uint64,uint64,string,string,byte[36],uint8,byte[3])"):
		base.Return(subscription.Service(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2])))
	case Selector("getServicesByAddress(address,uint64,uint64)(uint8,uint64,uint64,uint64,uint64,uint64,string,string,byte[36],uint8,byte[3])[]"):
		base.Return(subscription.Services(Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3])))
	case Selector("getSubscriptionWithDetails((address,uint64))(address,uint64,uint64,uint64,uint64,uint64,uint64,uint8,string,string,byte[36],uint8,byte[3],uint64,uint64,uint64,address[])"):
		base.Return(subscription.Details(Decode[subscription.Key](txn.ApplicationArgs[1])))
	case Selector("optIn(pay,uint64)void"):
		early.OptIn(base.Before(1, tx.KindPayment), Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("optInCost(uint64)uint64"):
		base.Return(Itob(early.OptInCost(Decode[uint64](txn.ApplicationArgs[1]))))
	case Selector("updateAkitaDAOEscrow(uint64)void"):
		early.MoveEscrow(Decode[uint64](txn.ApplicationArgs[1]))
	case Selector("updateAkitaDAO(uint64)void"):
		early.Move(Decode[uint64](txn.ApplicationArgs[1]))
	default:
		return subscription.Call()
	}
	return true
}

// look reads the banner, the highlight message and the color of a new service.
func look(i uint64) bytes {
	return Encode(Decode[[36]byte](txn.ApplicationArgs[i])) + Encode(Decode[uint8](txn.ApplicationArgs[i+1])) + Encode(Decode[[3]byte](txn.ApplicationArgs[i+2]))
}

func create(version string, akitaDAO, akitaDAOEscrow uint64) {
	base.Version.Set(StringBytes(version))
	base.DAO.Set(akitaDAO)
	early.Escrow.Set(akitaDAOEscrow)
}

// How many bytes one call can carry.
const chunk = 2034

// setServiceDescription writes a part of the description of a new service. The
// parts follow the call of newService in one group, in order.
func setServiceDescription(offset uint64, data bytes) {
	Assert(txn.GroupIndex > 0, "nothing before")
	Assert(isNew(txn.GroupIndex-1-offset/chunk), "call order")
	service := subscription.OwnDraft()
	subscription.IsShort(offset, data)
	subscription.Describe(service, offset, data)
}

func isNew(at uint64) bool {
	if Group(at).TypeEnum != tx.KindApplicationCall ||
		Group(at).ApplicationID != app.ID ||
		Group(at).OnCompletion != tx.ActionNoOp ||
		Group(at).ApplicationArgs[0] != Selector("newService(pay,uint64,uint64,uint64,uint64,uint64,string,byte[36],uint8,byte[3])uint64") {
		return false
	}
	return true
}

//tealgo:clear version-only
func Clear() {}
