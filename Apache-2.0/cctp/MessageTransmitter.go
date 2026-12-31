// SPDX-License-Identifier: Apache-2.0
// Derived from Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial Limited
// and Copyright 2024 Circle Internet Group, Inc. All rights reserved. See NOTICES.
// License: Apache-2.0, see LICENSE. Dependency terms in LICENSE.MIT,
// LICENSE.OZ and LICENSE.stub for the Algorand Foundation USDC stand-in.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/cd_cctp_{transmitter,messenger,minter}/source.sol
// and cd_cctp_minter/deps/argdep_a0b86991/prepared.sol. V2 from github.com/circlefin/
// evm-cctp-contracts at 6e7513cdb2bee6bb0cddf331fe972600fc5017c9, src/v2.
// Ported to separate ARC-4 applications with native ledger authorization, 2026-12-27 and 2026-12-28.

//tealgo:app global=7,7 extra=1
package transmitter

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/lock"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/transmit"

//tealgo:bare call NoOp
func Quota() {}

//tealgo:clear
func Clear() bool { return true }

//tealgo:readonly
func Owner() address { return roles.Owner.GetOr(Zero()) }

//tealgo:readonly
func PendingOwner() address { return roles.Pending.GetOr(Zero()) }

//tealgo:method
func TransferOwnership(to address) {
	roles.OnlyOwner()
	roles.Pending = to
	Emit(roles.OwnershipTransferStarted{PreviousOwner: txn.Sender, NewOwner: to})
}

//tealgo:method
func AcceptOwnership() {
	Assert(txn.Sender == roles.Pending, roles.ErrPending)
	roles.Transfer(txn.Sender)
}

//tealgo:readonly
func Rescuer() address { return roles.Rescuer.GetOr(Zero()) }

//tealgo:method
func UpdateRescuer(to address) { roles.OnlyOwner(); roles.SetRescuer(to) }

//tealgo:method
func RescueERC20(token uint64, to address, amount uint256) {
	roles.Rescue(token, to, amount)
}

//tealgo:readonly
func Pauser() address { return lock.Pauser.GetOr(Zero()) }

//tealgo:readonly
func Paused() bool { return lock.Paused.GetOr(0) != 0 }

//tealgo:method
func UpdatePauser(to address) { roles.OnlyOwner(); lock.Update(to) }

//tealgo:method
func Pause() {
	Assert(txn.Sender == lock.Pauser, lock.ErrPauser)
	lock.Paused = 1
	Log(Hash(sha512_256, "Pause()")[:4])
}

//tealgo:method
func Unpause() {
	Assert(txn.Sender == lock.Pauser, lock.ErrPauser)
	lock.Paused = 0
	Log(Hash(sha512_256, "Unpause()")[:4])
}

//tealgo:readonly
func LocalDomain() uint32 { return Narrow[uint32](transmit.Domain) }

//tealgo:readonly
func Version() uint32 { return Narrow[uint32](transmit.Version) }

//tealgo:readonly
func MaxMessageBodySize() uint256 { return Narrow[uint256](BigBytes(transmit.Maximum.GetOr(""))) }

//tealgo:method
func SetMaxMessageBodySize(size uint256) { roles.OnlyOwner(); transmit.SetMaximum(size) }

//tealgo:readonly
func AttesterManager() address { return transmit.Manager.GetOr(Zero()) }

//tealgo:method
func UpdateAttesterManager(who address) { roles.OnlyOwner(); transmit.SetManager(who) }

//tealgo:readonly
func GetNumEnabledAttesters() uint256 { return Narrow[uint256](transmit.Count.GetOr(0)) }

//tealgo:readonly
func GetEnabledAttester(index uint256) address { return transmit.At(Narrow[uint64](index)) }

//tealgo:readonly
func IsEnabledAttester(who address) bool { return transmit.Enabled(who) }

//tealgo:method
func EnableAttester(who address) { transmit.OnlyManager(); transmit.Enable(who) }

//tealgo:method
func DisableAttester(who address) { transmit.Disable(who) }

//tealgo:readonly
func SignatureThreshold() uint256 { return Narrow[uint256](transmit.Threshold.GetOr(0)) }

//tealgo:method
func SetSignatureThreshold(value uint256) { transmit.OnlyManager(); transmit.SetThreshold(value) }

//tealgo:readonly
func UsedNonces(nonce [32]byte) uint256 { return transmit.Used.GetOr(nonce, 0) }

var next = Global[uint64]("next")

var ErrMessage = errors.New("invalid message")

type MessageReceived struct {
	Caller       address
	SourceDomain uint32
	Nonce        uint64
	Sender       [32]byte
	MessageBody  bytes
}
type Handler interface {
	HandleReceiveMessage(source uint32, sender [32]byte, body bytes) bool
}

var nativeSenders = Global[uint64]("nativeSenders")

func configure(domain uint32, attester address, maximum, wireVersion uint32) {
	roles.Transfer(txn.Sender)
	transmit.Configure(domain, wireVersion)
	transmit.Maximum = Encode(Narrow[uint256](maximum))
	// V1's constructor silently installs the manager. Subsequent
	// updates and the v2 initializer use the emitting setter.
	transmit.Manager = txn.Sender
	transmit.Threshold = 1
	transmit.Enable(attester)
}

//tealgo:create
func Create(domain uint32, attester address, maximum, wireVersion uint32) {
	configure(domain, attester, maximum, wireVersion)
}

//tealgo:create
func CreateNative(domain uint32, attester address, maximum, wireVersion uint32) {
	configure(domain, attester, maximum, wireVersion)
	nativeSenders = 1
}

// A standard deployment must never issue a full-width native sender
// that could subsequently be replaced by a distinct padded account.
func outboundSender() bytes {
	sender := roles.Caller()
	Assert(nativeSenders.GetOr(0) != 0 || sender[:12] == ZeroBytes(12), "non-Ethereum sender")
	return sender
}

//tealgo:readonly
func NextAvailableNonce() uint64 { return next.GetOr(0) }

func send(domain uint32, recipient, caller [32]byte, body bytes, nonce uint64, sender bytes) {
	prefix := transmit.Prefix(domain, recipient, body)
	Emit(transmit.MessageSent{Message: prefix + Itob(nonce) + sender + Encode(recipient) + Encode(caller) + body})
}

func reserve() uint64 {
	n := next.GetOr(0)
	if n == 18446744073709551615 {
		next = 0
	} else {
		next = n + 1
	}
	return n
}

//tealgo:method
func SendMessage(domain uint32, recipient [32]byte, body bytes) uint64 {
	n := reserve()
	send(domain, recipient, [32]byte{}, body, n, outboundSender())
	return n
}

//tealgo:method
func SendMessageWithCaller(domain uint32, recipient, caller [32]byte, body bytes) uint64 {
	Assert(Encode(caller) != ZeroBytes(32), "zero caller")
	n := reserve()
	send(domain, recipient, caller, body, n, outboundSender())
	return n
}

//tealgo:method
func ReplaceMessage(original, attestation, body bytes, caller [32]byte) {
	transmit.Verify(original, attestation)
	Assert(len(original) >= 116, ErrMessage)
	sender := original[20:52]
	authority := sender
	if nativeSenders.GetOr(0) == 0 {
		authority = roles.EVMAddress(sender)
	}
	Assert(authority == roles.Caller(), "incorrect sender")
	Assert(ExtractUint32(original, 4) == transmit.Domain, "invalid source")
	send(Decode[uint32](original[8:12]), roles.Word(original[52:84]), caller, body, ExtractUint64(original, 12), sender)
}

//tealgo:method
func ReceiveMessage(message, attestation bytes) bool {
	Assert(len(message) >= 116, ErrMessage)
	key := roles.Word(Hash(keccak256, message[4:8]+message[12:20]))
	domain := transmit.Receive(message, attestation, key, message[84:116])
	id := transmit.Recipient(message[52:84])
	sender := roles.Word(message[20:52])
	body := message[116:]
	Assert(Handler{ApplicationID: id, Fee: 0}.HandleReceiveMessage(domain, sender, body), "handler failed")
	Emit(MessageReceived{Caller: txn.Sender, SourceDomain: domain, Nonce: ExtractUint64(message, 12), Sender: sender, MessageBody: body})
	return true
}
