// SPDX-License-Identifier: CC0-1.0
// Derived from ARC-59 by Kadir Can Çetin, Yigit Guler, Joe Polny, Kevin
// Wellenzohn and Brian Whippo. The source names no copyright holder.
// License: CC0 1.0 Universal, see the file LICENSE.
// Source: assets/arc-0059/contracts/arc59.algo.ts,
// github.com/algorandfoundation/ARCs at 9a42d07c.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package arc59 is the ASA Inbox Router of ARC-59, mainnet application
// 2449590623. It sends an asset to its receiver, or to an inbox if the receiver
// has not joined the asset. An inbox is an account that belongs to the router.
// A box under the address of the receiver holds the address of the inbox. The
// manual router keeps the order of checks of the original.
//
//tealgo:app
package arc59

import "tealgo/send"
import "tealgo/tx"

const result bytes = "\x15\x1f\x7c\x75"

// inboxMaker is the program that creates an inbox, exactly as the original
// carries it. Its method new()address gives the account of the new application
// to the caller by a rekeying payment and returns the address. The application
// deletes itself in the same call.
const inboxMaker bytes = "\x0a\x20\x01\x01\x31\x18\x14\x81\x06\x0b\x31\x19\x08\x8d\x0c\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x21\x00\x80\x04\x15\x1f\x7c\x75\x88\x00\x04\x50\xb0\x22\x43\x8a\x00\x01\xb1\x22\xb2\x10\x31\x00\xb2\x20\x81\x00\xb2\x01\xb3\x32\x0a\x89\x80\x04\x56\x1d\x2f\xea\x36\x1a\x00\x8e\x01\xff\xd3\x00"

// SendInfo is the answer of arc59_getSendAssetInfo.
type SendInfo struct {
	Calls          uint64 // inner transactions that arc59_sendAsset makes
	Deposit        uint64 // that they need
	RouterJoined   bool
	ReceiverJoined bool
	ToClaim        uint64 // algo that the receiver lacks to claim
	ToClaimAtMost  uint64 // the same with an empty account
}

// Places of its numbers in the encoded answer.
const (
	infoCalls   uint64 = 0
	infoDeposit uint64 = 8
	infoToClaim uint64 = 17
)

//tealgo:router
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call NoOp arc59_optRouterIn(uint64)void
//tealgo:wire call NoOp arc59_getOrCreateInbox(address)address
//tealgo:wire call NoOp arc59_getSendAssetInfo(address,uint64)(uint64,uint64,bool,bool,uint64,uint64)
//tealgo:wire call NoOp arc59_sendAsset(axfer,address,uint64)address
//tealgo:wire call NoOp arc59_claim(uint64)void
//tealgo:wire call NoOp arc59_reject(uint64)void
//tealgo:wire call NoOp arc59_getInbox(address)address
//tealgo:wire call NoOp arc59_claimAlgo()void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("createApplication()void"), "create.selector")
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("arc59_optRouterIn(uint64)void"):
		send.Asset(number(1), app.Address, 0, 0)
	case Selector("arc59_getOrCreateInbox(address)address"):
		Log(result + getOrCreateInbox(person()))
	case Selector("arc59_getSendAssetInfo(address,uint64)(uint64,uint64,bool,bool,uint64,uint64)"):
		token := number(2)
		Log(result + sendAssetInfo(person(), token))
	case Selector("arc59_sendAsset(axfer,address,uint64)address"):
		Log(result + route())
	case Selector("arc59_claim(uint64)void"):
		claim()
	case Selector("arc59_reject(uint64)void"):
		reject()
	case Selector("arc59_getInbox(address)address"):
		receiver := person()
		if _, found := BoxLen(receiver); found {
			Log(result + inboxOf(receiver))
		} else {
			Log(result + AddressBytes(Zero()))
		}
	case Selector("arc59_claimAlgo()void"):
		inbox := ownInbox()
		Assert(spare(inbox) != 0, "nothing to claim")
		sendSpare(inbox)
	default:
		Trap()
	}
	return true
}

// A number may be short.
func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func person() bytes { return AddressBytes(Decode[address](txn.ApplicationArgs[1])) }

func inboxOf(receiver bytes) bytes {
	inbox, found := BoxGet(receiver)
	Assert(found, "no inbox")
	return inbox
}

func ownInbox() address { return AsAddress(inboxOf(AddressBytes(txn.Sender))) }

// spare is all algo above the minimum balance.
func spare(who address) uint64 { return Balance(who) - MinBalance(who) }

func joined(who address, token uint64) bool {
	_, found := HoldingRaw(who, token, AssetBalance)
	return found
}

func held(who address, token uint64) uint64 {
	n, _ := Holding(who, token, AssetBalance)
	return n
}

// creator stops for an asset that does not exist any more.
func creator(token uint64) address {
	who, _ := AssetParamRaw(token, AssetCreator)
	return AsAddress(CellBytes(who))
}

// Inner transactions cost nothing here. The caller pays all fees.

func sendSpare(inbox address) {
	itxn.Submit(itxn.Payment{Sender: inbox, Receiver: txn.Sender, Amount: spare(inbox), Fee: 0})
}

func getOrCreateInbox(receiver bytes) bytes {
	_, found := BoxLen(receiver)
	if found {
		return inboxOf(receiver)
	}
	itxn.Submit(itxn.ApplicationCall{ApplicationArgs: []bytes{Selector("new()address")}, OnCompletion: tx.ActionDeleteApplication,
		ApprovalProgram: inboxMaker, ClearStateProgram: "\x0a", Fee: 0})
	inbox := Extract(InnerField(0, LastLog), 4, 32)
	BoxPut(receiver, inbox)
	return inbox
}

// The original leaves the answer in scratch slot 255 whenever it reads or
// changes one of its numbers. Later calls of the group can see it there.

func part(info bytes, at uint64) uint64 {
	ScratchPut(255, info)
	return ExtractUint64(info, at)
}

func setPart(info bytes, at, n uint64) bytes {
	ScratchPut(255, info)
	return Replace(info, at, Itob(n))
}

func add(info bytes, at, n uint64) bytes { return setPart(info, at, part(info, at)+n) }

// sendAssetInfo tells what arc59_sendAsset needs for a receiver.
func sendAssetInfo(to bytes, token uint64) bytes {
	receiver := AsAddress(to)
	routerJoined := joined(app.Address, token)
	receiverJoined := joined(receiver, token)
	least := global.MinBalance
	each := global.AssetOptInMinBalance
	fee := global.MinTxnFee
	info := Encode(SendInfo{Calls: 1, Deposit: 0, RouterJoined: routerJoined, ReceiverJoined: receiverJoined, ToClaim: 0, ToClaimAtMost: least + each + fee})
	if receiverJoined {
		return info
	}
	needed := MinBalance(receiver) + each + fee
	if Balance(receiver) < needed {
		info = setPart(info, infoToClaim, needed-Balance(receiver))
	}
	if !routerJoined {
		info = add(info, infoDeposit, each)
		info = add(info, infoCalls, 1)
	}
	_, found := BoxLen(to)
	if !found {
		// Create the application, rekey its account, send the deposit, join.
		info = add(info, infoCalls, 4)
		// A box that exists for a moment shows what it costs.
		before := MinBalance(app.Address)
		BoxPut(to, AddressBytes(Zero()))
		box := MinBalance(app.Address) - before
		_ = BoxDelete(to)
		return add(info, infoDeposit, box+least+each)
	}
	inbox := AsAddress(inboxOf(to))
	if !joined(inbox, token) {
		info = add(info, infoCalls, 1)
		if Balance(inbox) < MinBalance(inbox)+each {
			info = add(info, infoCalls, 1)
			info = add(info, infoDeposit, each)
		}
	}
	if Balance(inbox) > MinBalance(inbox) && part(info, infoToClaim) != 0 {
		// Joining the asset and four more fees use up some of the spare algo.
		used := each + (part(info, infoCalls)+4)*fee
		free := spare(inbox)
		if free > used {
			free -= used
		} else {
			free = 0
		}
		// If that covers the whole number, the number stays as it is.
		if free < part(info, infoToClaim) {
			info = setPart(info, infoToClaim, part(info, infoToClaim)-free)
		}
	}
	return info
}

// route passes on the asset of the transfer in front of this call. It returns
// the account that got it.
func route() bytes {
	extra := number(2)
	to := person()
	at := txn.GroupIndex - 1
	Assert(Group(at).TypeEnum == tx.KindAssetTransfer, "asset transfer")
	Assert(Group(at).AssetReceiver == app.Address, "transfer receiver")
	receiver := AsAddress(to)
	token := Group(at).XferAsset
	if joined(receiver, token) {
		deliver(receiver, at, extra)
		return to
	}
	_, existed := BoxLen(to)
	raw := getOrCreateInbox(to)
	inbox := AsAddress(raw)
	if !joined(inbox, token) {
		deposit := global.AssetOptInMinBalance
		if !existed {
			deposit += global.MinBalance
		}
		if Balance(inbox) < MinBalance(inbox)+deposit {
			send.Payment(inbox, deposit, 0)
		}
		itxn.Submit(itxn.AssetTransfer{Sender: inbox, Receiver: inbox, Amount: 0, Asset: token, Fee: 0})
	}
	deliver(inbox, at, extra)
	return raw
}

func deliver(to address, at, extra uint64) {
	send.Asset(Group(at).XferAsset, to, Group(at).AssetAmount, 0)
	if extra != 0 {
		send.Payment(to, extra, 0)
	}
}

// claim pays the asset and the spare algo to the caller.
func claim() {
	token := number(1)
	inbox := ownInbox()
	itxn.Submit(itxn.AssetTransfer{Sender: inbox, Receiver: txn.Sender, Amount: held(inbox, token), Asset: token, AssetCloseTo: txn.Sender, Fee: 0})
	sendSpare(inbox)
}

// reject returns the asset to its creator. The caller gets the spare algo.
func reject() {
	token := number(1)
	inbox := ownInbox()
	itxn.Submit(itxn.AssetTransfer{Sender: inbox, Receiver: creator(token), Amount: held(inbox, token), Asset: token, AssetCloseTo: creator(token), Fee: 0})
	sendSpare(inbox)
}

//tealgo:clear version-only
func Clear() {}
