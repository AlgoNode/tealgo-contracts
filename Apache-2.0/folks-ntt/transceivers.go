// SPDX-License-Identifier: Apache-2.0
// Derived from the NTT contracts of Folks Finance, Copyright 2025 Folks Finance
// Private Foundation.
// License: Apache-2.0, see the files LICENSE and LICENSE.apache beside this one.
// Source: ntt_contracts/transceiver/TransceiverManager.py, types.py,
// interfaces/ITransceiver.py and errors.py,
// github.com/Folks-Finance/algorand-ntt-contracts at
// be7e004d1b9301255aa10c1fe492c615232b585e.
// Changed on 2026-12-28: rewritten in TealGo.

// Package transceivers is TransceiverManager, mainnet application 3298383942.
// It sends the messages of an application, its handler, through every
// transceiver that the admin of the handler has chosen, and counts how many of
// them have brought a message from another chain. The manual router keeps the
// order of checks of the original.
//
//tealgo:app global=1,0 extra=1
package transceivers

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/roles"
import "tealgo/tx"

var (
	errAction       = errors.New("action")
	errCreate       = errors.New("create")
	errMethod       = errors.New("method")
	errKind         = errors.New("transaction type")
	errCaller       = errors.New("Caller must be an application")
	errSource       = errors.New("Caller must be message source address")
	errReceiver     = errors.New("Unknown fee payment receiver")
	errAmount       = errors.New("Incorrect fee payment amount")
	errPaused       = errors.New("Message handler is paused")
	errNotPaused    = errors.New("Message handler is not paused")
	errAddress      = errors.New("Transceiver address unknown")
	errHandler      = errors.New("Message handler unknown")
	errMost         = errors.New("Maximum transceivers exceeded")
	errAdded        = errors.New("Transceiver was already added")
	errTransceiver  = errors.New("Unknown transceiver")
	errConfigured   = errors.New("Transceiver not configured")
	errNone         = errors.New("Message handler has zero transceivers")
	errInstructions = errors.New("Incorrect order or unknown transceiver in instructions")
	errEncoding     = errors.New("not a list of instructions")
	errAttested     = errors.New("Attestation already received")
)

// sending is a message of a handler to another chain.
type sending struct {
	ID      [32]byte
	User    [32]byte
	Source  [32]byte
	Chain   uint16
	Handler [32]byte
	Payload bytes
}

// received is a message to a handler from another chain.
type received struct {
	ID      [32]byte
	User    [32]byte
	Chain   uint16
	Source  [32]byte
	Handler [32]byte
	Payload bytes
}

type attestation struct {
	Digest      [32]byte
	Transceiver uint64
}

type transceiver interface {
	Quote_delivery_price(message sending, instruction bytes) uint64
	Send_message(fee pay, message sending, instruction bytes)
}

var most = Global[uint64]("max_transceivers")
var chosen = BoxMap[uint64, []uint64]("handler_transceivers_")
var paused = BoxMap[uint64, bool]("handler_paused_")
var attested = BoxMap[attestation, bool]("attestations_")
var counts = BoxMap[[32]byte, uint64]("num_attestations_")

type MessageHandlerAdded struct {
	Handler uint64
	Admin   address
}

type Paused struct {
	Handler  uint64
	IsPaused bool
}

type TransceiverAdded struct {
	Handler     uint64
	Transceiver uint64
}

type TransceiverRemoved struct {
	Handler     uint64
	Transceiver uint64
}

type MessageSent struct {
	Handler     uint64
	Transceiver uint64
	Message     [32]byte
}

type AttestationReceived struct {
	Message     [32]byte
	SourceChain uint16
	Source      [32]byte
	Handler     uint64
	Digest      [32]byte
	Count       uint64
}

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire call NoOp add_message_handler(address)bool
//tealgo:wire call NoOp pause(uint64)void
//tealgo:wire call NoOp unpause(uint64)void
//tealgo:wire call NoOp add_transceiver(uint64,uint64)void
//tealgo:wire call NoOp remove_transceiver(uint64,uint64)void
//tealgo:wire call NoOp get_handler_transceivers(uint64)uint64[]
//tealgo:wire call NoOp quote_delivery_prices(uint64,(byte[32],byte[32],byte[32],uint16,byte[32],byte[]),(uint64,byte[])[])uint64
//tealgo:wire call NoOp send_message_to_transceivers(pay,(byte[32],byte[32],byte[32],uint16,byte[32],byte[]),(uint64,byte[])[])void
//tealgo:wire call NoOp attestation_received((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))void
//tealgo:wire call NoOp message_attestations(byte[32])uint64
//tealgo:wire call NoOp has_transceiver_attested(byte[32],uint64)bool
//tealgo:wire call NoOp calculate_message_digest((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))byte[32]
//tealgo:wire call NoOp message_handler_admin_role(uint64)byte[16]
//tealgo:wire call NoOp message_handler_pauser_role(uint64)byte[16]
//tealgo:wire call NoOp message_handler_unpauser_role(uint64)byte[16]
//tealgo:wire call NoOp is_message_handler_known(uint64)bool
//tealgo:wire call NoOp is_message_handler_paused(uint64)bool
//tealgo:wire call NoOp is_transceiver_configured(uint64,uint64)bool
//tealgo:wire call NoOp grant_role(byte[16],address)void
//tealgo:wire call NoOp revoke_role(byte[16],address)void
//tealgo:wire call NoOp renounce_role(byte[16])void
//tealgo:wire call NoOp default_admin_role()byte[16]
//tealgo:wire call NoOp has_role(byte[16],address)bool
//tealgo:wire call NoOp get_role_admin(byte[16])byte[16]
func Approve() bool {
	if txn.ApplicationID == 0 {
		most = 32
	}
	if txn.NumAppArgs == 0 {
		Assert(txn.OnCompletion == tx.ActionNoOp && txn.ApplicationID == 0, errAction)
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	Assert(txn.ApplicationID != 0, errCreate)
	switch txn.ApplicationArgs[0] {
	case Selector("add_message_handler(address)bool"):
		folks.Return(Encode(addHandler(folks.Person(1))))
	case Selector("pause(uint64)void"):
		handler := folks.Number(1)
		folks.Only(role("PAUSER_", handler))
		running(handler)
		paused[handler] = true
		Emit(Paused{Handler: handler, IsPaused: true})
	case Selector("unpause(uint64)void"):
		handler := folks.Number(1)
		folks.Only(role("UNPAUSER_", handler))
		Assert(paused.GetOr(handler, false), errNotPaused)
		paused[handler] = false
		Emit(Paused{Handler: handler})
	case Selector("add_transceiver(uint64,uint64)void"):
		handler := folks.Number(1)
		id := folks.Number(2)
		onlyAdmin(handler)
		list := chosen[handler]
		Assert(len(list) < most, errMost)
		Assert(find(list, id) == len(list), errAdded)
		replace(handler, append(list, id))
		Emit(TransceiverAdded{Handler: handler, Transceiver: id})
	case Selector("remove_transceiver(uint64,uint64)void"):
		handler := folks.Number(1)
		id := folks.Number(2)
		onlyAdmin(handler)
		remove(handler, id)
		Emit(TransceiverRemoved{Handler: handler, Transceiver: id})
	case Selector("get_handler_transceivers(uint64)uint64[]"):
		folks.Return(Encode(listOf(folks.Number(1))))
	case Selector("quote_delivery_prices(uint64,(byte[32],byte[32],byte[32],uint16,byte[32],byte[]),(uint64,byte[])[])uint64"):
		handler := folks.Number(1)
		message := Decode[sending](txn.ApplicationArgs[2])
		folks.Return(Itob(deliver(handler, message, instructions(txn.ApplicationArgs[3]), false)))
	case Selector("send_message_to_transceivers(pay,(byte[32],byte[32],byte[32],uint16,byte[32],byte[]),(uint64,byte[])[])void"):
		fee := txn.GroupIndex - 1
		Assert(Group(fee).TypeEnum == tx.KindPayment, errKind)
		message := Decode[sending](txn.ApplicationArgs[1])
		list := instructions(txn.ApplicationArgs[2])
		handler := caller()
		known(handler)
		running(handler)
		Assert(Encode(message.Source) == Encode(folks.Padded(handler)), errSource)
		price := deliver(handler, message, list, true)
		Assert(Group(fee).Receiver == app.Address, errReceiver)
		Assert(Group(fee).Amount == price, errAmount)
	case Selector("attestation_received((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))void"):
		receive(Decode[received](txn.ApplicationArgs[1]))
	case Selector("message_attestations(byte[32])uint64"):
		folks.Return(Itob(counts.GetOr(folks.Word(1), 0)))
	case Selector("has_transceiver_attested(byte[32],uint64)bool"):
		digest := folks.Word(1)
		folks.Return(Encode(attested.GetOr(attestation{Digest: digest, Transceiver: folks.Number(2)}, false)))
	case Selector("calculate_message_digest((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))byte[32]"):
		folks.Return(digestOf(Decode[received](txn.ApplicationArgs[1])))
	case Selector("message_handler_admin_role(uint64)byte[16]"):
		folks.Return(Encode(role("ADMIN_", folks.Number(1))))
	case Selector("message_handler_pauser_role(uint64)byte[16]"):
		folks.Return(Encode(role("PAUSER_", folks.Number(1))))
	case Selector("message_handler_unpauser_role(uint64)byte[16]"):
		folks.Return(Encode(role("UNPAUSER_", folks.Number(1))))
	case Selector("is_message_handler_known(uint64)bool"):
		folks.Return(Encode(chosen.Exists(folks.Number(1))))
	case Selector("is_message_handler_paused(uint64)bool"):
		folks.Return(Encode(paused.GetOr(folks.Number(1), false)))
	case Selector("is_transceiver_configured(uint64,uint64)bool"):
		handler := folks.Number(1)
		folks.Return(Encode(configured(handler, folks.Number(2))))
	default:
		Assert(roles.Call(), errMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func role(kind bytes, handler uint64) [16]byte {
	return Decode[[16]byte](Hash(keccak256, "MESSAGE_HANDLER_"+kind+Itob(handler))[:16])
}

func caller() uint64 {
	id := app.CallerID
	Assert(id != 0, errCaller)
	return id
}

func known(handler uint64) { Assert(chosen.Exists(handler), errHandler) }

func running(handler uint64) { Assert(!paused.GetOr(handler, false), errPaused) }

func onlyAdmin(handler uint64) {
	known(handler)
	folks.Only(role("ADMIN_", handler))
}

func listOf(handler uint64) []uint64 {
	list, ok := chosen[handler]
	Assert(ok, errHandler)
	return list
}

// addHandler registers the calling application once. Its admin can choose the
// transceivers and who may pause the handler.
func addHandler(who address) bool {
	handler := caller()
	if chosen.Exists(handler) {
		return false
	}
	admin := role("ADMIN_", handler)
	folks.Grant(admin, who)
	roles.SetAdmin(admin, admin)
	roles.SetAdmin(role("PAUSER_", handler), admin)
	roles.SetAdmin(role("UNPAUSER_", handler), admin)
	replace(handler, []uint64{})
	Emit(MessageHandlerAdded{Handler: handler, Admin: who})
	return true
}

func replace(handler uint64, list []uint64) {
	delete(chosen, handler)
	chosen.Set(handler, list)
}

// find returns the place of an application in the list, or its length.
func find(list []uint64, id uint64) uint64 {
	for i, other := range list {
		if other == id {
			return i
		}
	}
	return len(list)
}

func configured(handler, id uint64) bool {
	list := listOf(handler)
	return find(list, id) < len(list)
}

// remove puts the last transceiver in the place of the one that goes.
func remove(handler, id uint64) {
	list := chosen[handler]
	at := find(list, id)
	Assert(at < len(list), errTransceiver)
	rest, last := Pop(list)
	if at < len(rest) {
		rest[at] = last
	}
	replace(handler, rest)
}

func digestOf(message received) bytes {
	return Hash(keccak256, Encode(message)[:130]+Encode(message)[132:])
}

func receive(message received) {
	id := caller()
	handler := folks.Unpadded(message.Handler)
	Assert(configured(handler, id), errConfigured)
	running(handler)
	digest := Decode[[32]byte](digestOf(message))
	count := counts.GetOr(digest, 0)
	key := attestation{Digest: digest, Transceiver: id}
	Assert(!attested.GetOr(key, false), errAttested)
	attested[key] = true
	count++
	counts[digest] = count
	Emit(AttestationReceived{Message: message.ID, SourceChain: message.Chain, Source: message.Source, Handler: handler, Digest: digest, Count: count})
}

// instructions returns an argument of the type (uint64,byte[])[] as it is and
// fails for any other bytes. Decode does this too, but costs twice as much for
// each instruction. With many of them a call alone would run out of budget.
func instructions(list bytes) bytes {
	first := 2 + 2*ExtractUint16(list, 0)
	next := first // where the next one has to begin
	for at := 2; at < first; at += 2 {
		Assert(ExtractUint16(list, at)+2 == next, errEncoding)
		Assert(ExtractUint16(list, next+8) == 10, errEncoding)
		next += 12 + ExtractUint16(list, next+10)
	}
	Assert(next == len(list), errEncoding)
	return list
}

// deliver asks every transceiver of a handler for its price, and sends the
// message with it if send is set. The instructions have the order of the list.
func deliver(handler uint64, message sending, told bytes, send bool) uint64 {
	list := listOf(handler)
	Assert(len(list) != 0, errNone)
	count := ExtractUint16(told, 0)
	total, next := 0, 0
	for i := range len(list) {
		id := list[i]
		data := ""
		if next < count {
			one := 2 + ExtractUint16(told, 2+2*next)
			if ExtractUint64(told, one) == id {
				data = told[one+12:][:ExtractUint16(told, one+10)]
				next++
			}
		}
		price := transceiver{ApplicationID: id, Fee: 0}.Quote_delivery_price(message, data)
		total += price
		if send {
			where, ok := AppParam(id, AppAddress)
			Assert(ok, errAddress)
			transceiver{ApplicationID: id, Fee: 0}.Send_message(itxn.Payment{Receiver: where, Amount: price, Fee: 0}, message, data)
			Emit(MessageSent{Handler: handler, Transceiver: id, Message: message.ID})
		}
	}
	Assert(next == count, errInstructions)
	return total
}
