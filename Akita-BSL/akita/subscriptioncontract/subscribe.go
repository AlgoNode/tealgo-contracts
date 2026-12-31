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

const gatedTrigger = "gatedTriggerPayment(appl,(address,uint64))void"

// wanted is what a user subscribes to. The amount and the interval only count for
// a donation, because a service has its own.
func wanted() (recipient address, amount, interval, serviceID uint64) {
	return Decode[address](txn.ApplicationArgs[1]), Decode[uint64](txn.ApplicationArgs[2]), Decode[uint64](txn.ApplicationArgs[3]), Decode[uint64](txn.ApplicationArgs[4])
}

func gatedSubscribe(payment, gateTxn uint64) uint64 {
	recipient, amount, interval, serviceID := wanted()
	canPay(amount, interval)
	throughGate(gateTxn, recipient, serviceID)
	return createSubscription(payment, recipient, amount, interval, serviceID)
}

func subscribe(payment uint64) uint64 {
	recipient, amount, interval, serviceID := wanted()
	canPay(amount, interval)
	withoutGate(recipient, serviceID)
	return createSubscription(payment, recipient, amount, interval, serviceID)
}

func gatedSubscribeAsa(payment, assetXfer, gateTxn uint64) uint64 {
	recipient, amount, interval, serviceID := wanted()
	canPay(amount, interval)
	throughGate(gateTxn, recipient, serviceID)
	return createAsaSubscription(payment, assetXfer, recipient, amount, interval, serviceID)
}

func subscribeAsa(payment, assetXfer uint64) uint64 {
	recipient, amount, interval, serviceID := wanted()
	canPay(amount, interval)
	withoutGate(recipient, serviceID)
	return createAsaSubscription(payment, assetXfer, recipient, amount, interval, serviceID)
}

func canPay(amount, interval uint64) {
	income.Check(amount >= minAmount, "MAMT")
	income.Check(interval >= minInterval, "MINV")
}

func withoutGate(merchant address, serviceID uint64) {
	if serviceID != 0 {
		income.Check(gateOf(merchant, serviceID) == 0, "HGTE")
	}
}

// throughGate asks for a check of the sender, or of the account that the wallet
// of the sender belongs to.
func throughGate(gateTxn uint64, merchant address, serviceID uint64) {
	income.Check(serviceID != 0, "NSVC")
	gate := gateOf(merchant, serviceID)
	wallet := base.WalletOf(txn.Sender)
	if release == 1 {
		Assert(base.GateCheck(gateTxn, base.OriginOf(wallet), wallet, gate), "not allowed")
	} else {
		base.Check(base.GateCheck(gateTxn, base.OriginOf(wallet), wallet, gate), "FGTE")
	}
}

func gateOf(merchant address, serviceID uint64) uint64 {
	service := serviceBox(merchant, serviceID)
	income.Check(base.Exists(service), "SDNE")
	return number(service, atGate)
}

// notBlocked looks for the sender on the list of a merchant.
func notBlocked(merchant address) {
	income.Check(!base.Exists(blockKey(merchant, txn.Sender)), "BLKD")
}

// onOffer is the box of a service that takes payments in an asset.
func onOffer(merchant address, serviceID, asset_ uint64) bytes {
	service := serviceBox(merchant, serviceID)
	income.Check(base.Exists(service), "SDNE")
	income.Check(statusOf(service) == statusActive, "SNAC")
	income.Check(number(service, atAsset) == asset_, "ASAM")
	return service
}

// terms are those of a service, or for a donation those that the user gave, with
// the deposits so far.
func terms(recipient address, amount, interval, serviceID, asset_ uint64) (price, every, gate uint64, payout address, mbr uint64) {
	notBlocked(recipient)
	if serviceID == 0 {
		return amount, interval, 0, recipient, subscriptionsMBR
	}
	service := onOffer(recipient, serviceID, asset_)
	mbr = subscriptionsMBR
	if number(service, atPasses) > 0 {
		mbr += passesMBR
	}
	return number(service, atAmount), number(service, atInterval), number(service, atGate), payoutOf(service, recipient), mbr
}

// nextID takes the next number of the sender. It returns the deposit for the
// first one too.
func nextID() (id, mbr uint64) {
	if !subscriptionsList.Exists(txn.Sender) {
		mbr = listMBR
	}
	id = subscriptionsList.GetOr(txn.Sender, 1)
	subscriptionsList[txn.Sender] = id + 1
	return id, mbr
}

// createSubscription makes the first payment. What the user pays too much stays
// in the contract for the next ones.
func createSubscription(payment uint64, recipient address, amount, interval, serviceID uint64) uint64 {
	price, every, gate, payout, mbr := terms(recipient, amount, interval, serviceID, 0)
	id, first := nextID()
	amounts := split(price)
	leftover, referralMBR := income.SendReferralPayment(0, amounts.AkitaFee+amounts.TriggerFee)
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	total := price + (mbr + first) + referralMBR
	income.Check(Group(payment).Amount >= total, "IPAY")
	send(income.Escrow(), 0, leftover)
	send(payout, 0, amounts.LeftOver)
	keep(id, recipient, serviceID, price, every, 0, gate, Group(payment).Amount-total)
	return id
}

func createAsaSubscription(payment, assetXfer uint64, recipient address, amount, interval, serviceID uint64) uint64 {
	asset_ := Group(assetXfer).XferAsset
	price, every, gate, payout, mbr := terms(recipient, amount, interval, serviceID, asset_)
	id, first := nextID()
	amounts := split(price)
	leftover, referralMBR := income.SendReferralPayment(asset_, amounts.AkitaFee+amounts.TriggerFee)
	joined := base.Joined(income.Escrow(), asset_)
	if release == 1 && !joined {
		income.OptEscrowIn(escrowName, asset_, leftover)
	} else {
		income.Check(joined, "NOPT")
		itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: income.Escrow(), Amount: leftover, Fee: 0})
	}
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	income.Check(Group(payment).Amount == mbr+first+referralMBR, "IPAY")
	income.Check(Group(assetXfer).AssetReceiver == app.Address, "IXFR")
	income.Check(Group(assetXfer).AssetAmount >= price, "IXFR")
	itxn.Submit(itxn.AssetTransfer{Asset: asset_, Receiver: payout, Amount: amounts.LeftOver, Fee: 0})
	keep(id, recipient, serviceID, price, every, asset_, gate, Group(assetXfer).AssetAmount-price)
	return id
}

func keep(id uint64, recipient address, serviceID, amount, interval, asset_, gate, escrowed uint64) {
	subscriptions[Key{Address: txn.Sender, ID: id}] = Subscription{
		Recipient:   recipient,
		ServiceID:   serviceID,
		StartDate:   global.LatestTimestamp,
		Amount:      amount,
		Interval:    interval,
		Asset:       asset_,
		GateID:      gate,
		LastPayment: global.LatestTimestamp,
		Streak:      1,
		Escrowed:    escrowed,
	}
}

func own(id uint64) Key {
	key := Key{Address: txn.Sender, ID: id}
	income.Check(subscriptions.Exists(key), "UDNE")
	return key
}

func deposit(payment, id uint64) {
	key := own(id)
	income.Check(subscriptions.Part(key).Asset == 0, "ASAM")
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	subscriptions.Part(key).Escrowed += Group(payment).Amount
}

func depositAsa(assetXfer, id uint64) {
	key := own(id)
	income.Check(subscriptions.Part(key).Asset == Group(assetXfer).XferAsset, "ASAM")
	income.Check(Group(assetXfer).AssetReceiver == app.Address, "IARE")
	subscriptions.Part(key).Escrowed += Group(assetXfer).AssetAmount
}

func withdraw(id, amount uint64) {
	key := own(id)
	income.Check(subscriptions.Part(key).Escrowed >= amount, "NEFN")
	send(txn.Sender, subscriptions.Part(key).Asset, amount)
	subscriptions.Part(key).Escrowed -= amount
}

// unsubscribe returns the deposits.
func unsubscribe(id uint64) {
	key := own(id)
	sub := subscriptions[key]
	refund := subscriptionsMBR
	if sub.ServiceID > 0 && number(serviceBox(sub.Recipient, sub.ServiceID), atPasses) > 0 {
		shared := Key{Address: txn.Sender, ID: sub.ServiceID}
		if passes.Exists(shared) {
			delete(passes, shared)
			refund += passesMBR
		}
	}
	if sub.Asset == 0 {
		refund += sub.Escrowed
	} else if sub.Escrowed > 0 {
		send(txn.Sender, sub.Asset, sub.Escrowed)
	}
	send(txn.Sender, 0, refund)
	delete(subscriptions, key)
}

func gatedTriggerPayment(gateTxn uint64, key Key) {
	income.Check(subscriptions.Exists(key), "UDNE")
	throughGate(gateTxn, subscriptions.Part(key).Recipient, subscriptions.Part(key).ServiceID)
	triggerPayment(key)
}

// triggerPayment pays what is due from what the user has left in the contract.
func triggerPayment(key Key) {
	if release == 1 {
		Assert(canTrigger(key), "not allowed")
	} else {
		base.Check(canTrigger(key), "CTRG")
	}
	sub := subscriptions[key]
	if sub.GateID != 0 {
		income.Check(txn.ApplicationArgs[0] == Selector(gatedTrigger), "ISEQ")
	}
	payout := sub.Recipient
	if release != 1 && sub.ServiceID != 0 {
		payout = payoutOf(serviceBox(sub.Recipient, sub.ServiceID), sub.Recipient)
	}
	amounts := split(sub.Amount)
	send(income.Escrow(), sub.Asset, amounts.AkitaFee)
	send(txn.Sender, sub.Asset, amounts.TriggerFee)
	send(payout, sub.Asset, amounts.LeftOver)
	updateStreak(key, 1)
	subscriptions.Part(key).Escrowed -= sub.Amount
	subscriptions.Part(key).LastPayment = global.LatestTimestamp
}

// canTrigger tells whether a payment is due: once in each interval since the
// start, unless the merchant has blocked the user or closed the service.
func canTrigger(key Key) bool {
	if !subscriptions.Exists(key) {
		return false
	}
	sub := subscriptions[key]
	if base.Exists(blockKey(sub.Recipient, key.Address)) {
		return false
	}
	if sub.ServiceID > 0 {
		service := serviceBox(sub.Recipient, sub.ServiceID)
		if !base.Exists(service) || statusOf(service) == statusShutdown {
			return false
		}
	}
	if sub.LastPayment >= windowStart(sub) || sub.Amount > sub.Escrowed {
		return false
	}
	return true
}

// windowStart is when the current interval began.
func windowStart(sub Subscription) uint64 {
	return global.LatestTimestamp - (global.LatestTimestamp-sub.StartDate)%sub.Interval
}

func streakCheck(key Key) { updateStreak(key, 0) }

// updateStreak counts intervals with a payment, and starts again with a number
// if the last interval had none.
func updateStreak(key Key, otherwise uint64) {
	sub := subscriptions[key]
	current := windowStart(sub)
	last := current - sub.Interval
	if sub.LastPayment < last {
		subscriptions.Part(key).Streak = otherwise
	} else if sub.LastPayment < current {
		subscriptions.Part(key).Streak++
	}
}

func setPasses(id uint64, addresses []address) {
	key := own(id)
	merchant := subscriptions.Part(key).Recipient
	serviceID := subscriptions.Part(key).ServiceID
	income.Check(serviceID > 0, "NODN")
	service := serviceBox(merchant, serviceID)
	income.Check(base.Exists(service), "SDNE")
	income.Check(statusOf(service) != statusShutdown, "SSHD")
	income.Check(number(service, atPasses) >= len(addresses), "PCOF")
	for i := range len(addresses) {
		income.Check(!base.Exists(blockKey(merchant, addresses[i])), "BLKD")
	}
	delete(passes, key)
	passes.Set(key, addresses)
}

func block(payment uint64, blocked address) {
	name := blockKey(txn.Sender, blocked)
	income.Check(!base.Exists(name), "UABL")
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	income.Check(Group(payment).Amount == blocksMBR, "IPAY")
	_ = BoxCreate(name, 0)
}

func unblock(blocked address) {
	name := blockKey(txn.Sender, blocked)
	income.Check(base.Exists(name), "UNBL")
	_ = BoxDelete(name)
	send(txn.Sender, 0, blocksMBR)
}

func newSubscriptionCost(merchant address, asset_, serviceID uint64) uint64 {
	mbr := subscriptionsMBR
	if serviceID != 0 {
		service := serviceBox(merchant, serviceID)
		income.Check(base.Exists(service), "SDNE")
		if number(service, atPasses) > 0 {
			mbr += passesMBR
		}
	}
	if !subscriptionsList.Exists(txn.Sender) {
		mbr += listMBR
	}
	return mbr + income.ReferralFee(asset_)
}

// TriggerList tells for each of the subscriptions of several users whether a
// payment is due. list has the encoding of (address,uint64[])[].
func TriggerList(list bytes) bytes {
	results := []bool{}
	count, users := ExtractUint16(list, 0), list[2:]
	for i := range count {
		start, end := ExtractUint16(users, 2*i), ExtractUint16(users, 2*i+2)
		if i+1 == count {
			end = len(users)
		}
		user := users[start:end]
		ids := user[ExtractUint16(user, 32):]
		for j := range ExtractUint16(ids, 0) {
			results = append(results, canTrigger(Decode[Key](user[:32]+ids[2+8*j:10+8*j])))
		}
	}
	return Encode(results)
}

func getSubscription(key Key) bytes {
	if !subscriptions.Exists(key) {
		return "\x00" + Encode(Subscription{})
	}
	return "\x80" + Encode(subscriptions[key])
}

func mustGetSubscription(key Key) Subscription {
	income.Check(subscriptions.Exists(key), "UDNE")
	return subscriptions[key]
}

// Details returns a subscription with its service and passes. A donation has
// an empty service.
func Details(key Key) bytes {
	income.Check(subscriptions.Exists(key), "UDNE")
	sub := subscriptions[key]
	status, payout := "\x00", sub.Recipient
	look := Encode([37]byte{}) + "000"
	title, description := "\x00\x00", "\x00\x00"
	if sub.ServiceID != 0 {
		name := serviceBox(sub.Recipient, sub.ServiceID)
		income.Check(base.Exists(name), "SDNE")
		service := contents(name)
		at := ExtractUint16(service, atDescription)
		status, payout = service[:1], payoutOf(name, sub.Recipient)
		look = service[atLook:atTexts]
		title, description = service[atTexts:at], service[at:]
	}
	shared := "\x00\x00"
	if passes.Exists(key) {
		shared = Encode(passes[key])
	}
	head := AddressBytes(sub.Recipient) + Itob(sub.StartDate) + Itob(sub.Amount) + Itob(sub.Interval) + Itob(sub.Asset) + Itob(sub.GateID) + Itob(sub.ServiceID) + status
	if release != 1 {
		head += AddressBytes(payout)
	}
	const_ := len(head) + 2 + 2 + len(look) + 24 + 2
	return head + base.Short(const_) + base.Short(const_+len(title)) + look + Itob(sub.LastPayment) + Itob(sub.Streak) + Itob(sub.Escrowed) +
		base.Short(const_+len(title)+len(description)) + title + description + shared
}
