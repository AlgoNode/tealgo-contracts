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

//tealgo:app global=6,7 extra=1
package transmitterV2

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

var initialized = Global[uint64]("initialized")

type Initialized struct{ Version uint64 }

//tealgo:readonly
func InitializedVersion() uint64 { return initialized.GetOr(0) }

func beginInitialization(admin, rescue address) {
	Assert(initialized.GetOr(0) == 0, "already initialized")
	Assert(admin != Zero(), "zero owner")
	initialized = 1
	roles.Transfer(admin)
	roles.SetRescuer(rescue)
}

type MessageReceived struct {
	Caller                    address
	SourceDomain              uint32
	Nonce                     [32]byte
	Sender                    [32]byte
	FinalityThresholdExecuted uint32
	MessageBody               bytes
}
type Handler interface {
	HandleReceiveUnfinalizedMessage(source uint32, sender [32]byte, finality uint32, body bytes) bool
	HandleReceiveFinalizedMessage(source uint32, sender [32]byte, finality uint32, body bytes) bool
}

//tealgo:create
func Create(domain, wireVersion uint32) { transmit.Configure(domain, wireVersion) }

//tealgo:method
func Initialize(admin, stopper, rescue, manager address, attesters []address, threshold, maximum uint256) {
	beginInitialization(admin, rescue)
	Assert(maximum > 0, "zero maximum")
	lock.Update(stopper)
	transmit.SetManager(manager)
	transmit.SetMaximum(maximum)
	for _, who := range attesters {
		transmit.Enable(who)
	}
	transmit.SetThreshold(threshold)
	transmit.Used[[32]byte{}] = 1
	Emit(Initialized{Version: 1})
}

//tealgo:method call NoOp name=NONCE_USED readonly
func NONCE_USED() uint256 { return 1 }

//tealgo:method
func SendMessage(domain uint32, recipient, caller [32]byte, minimum uint32, body bytes) {
	Assert(uint64(domain) != transmit.Domain, "local domain")
	prefix := transmit.Prefix(domain, recipient, body)
	// Attesters populate the nonce and executed finality before signing.
	Emit(transmit.MessageSent{Message: prefix + ZeroBytes(32) + roles.Caller() + Encode(recipient) + Encode(caller) + Encode(minimum) + ZeroBytes(4) + body})
}

//tealgo:method
func ReceiveMessage(message, attestation bytes) bool {
	Assert(len(message) >= 148, "invalid message")
	nonce := roles.Word(message[12:44])
	domain := transmit.Receive(message, attestation, nonce, message[108:140])
	id := transmit.Recipient(message[76:108])
	sender := roles.Word(message[44:76])
	finality := Decode[uint32](message[144:148])
	body := message[148:]
	if finality < 2000 {
		Assert(Handler{ApplicationID: id, Fee: 0}.HandleReceiveUnfinalizedMessage(domain, sender, finality, body), "unfinalized handler failed")
	} else {
		Assert(Handler{ApplicationID: id, Fee: 0}.HandleReceiveFinalizedMessage(domain, sender, finality, body), "finalized handler failed")
	}
	Emit(MessageReceived{Caller: txn.Sender, SourceDomain: domain, Nonce: nonce, Sender: sender, FinalityThresholdExecuted: finality, MessageBody: body})
	return true
}
