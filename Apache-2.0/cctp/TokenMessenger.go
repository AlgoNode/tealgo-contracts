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

//tealgo:app global=4,3 extra=1
package messenger

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/relay"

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
func LocalMessageTransmitter() uint64 { return relay.Transmitter }

//tealgo:readonly
func MessageBodyVersion() uint32 { return Narrow[uint32](relay.Version) }

//tealgo:readonly
func LocalMinter() uint64 { return relay.Minter.GetOr(0) }

//tealgo:method
func AddLocalMinter(id uint64) { roles.OnlyOwner(); relay.SetMinter(id) }

//tealgo:method
func RemoveLocalMinter() {
	roles.OnlyOwner()
	id := relay.RequireMinter()
	relay.Minter = 0
	Emit(relay.LocalMinterRemoved{LocalMinter: id})
}

//tealgo:readonly
func RemoteTokenMessengers(domain uint32) [32]byte {
	v, _ := relay.Remote[domain]
	return v
}

//tealgo:method
func AddRemoteTokenMessenger(domain uint32, messenger [32]byte) {
	roles.OnlyOwner()
	relay.AddRemote(domain, messenger)
}

//tealgo:method
func RemoveRemoteTokenMessenger(domain uint32) {
	roles.OnlyOwner()
	messenger := relay.Remote[domain]
	delete(relay.Remote, domain)
	Emit(relay.RemoteTokenMessengerRemoved{Domain: domain, TokenMessenger: messenger})
}

var ErrBody = errors.New("invalid burn message")

type Transmitter interface {
	SendMessage(domain uint32, recipient [32]byte, body bytes) uint64
	SendMessageWithCaller(domain uint32, recipient, caller [32]byte, body bytes) uint64
	ReplaceMessage(original, attestation, body bytes, caller [32]byte)
}
type DepositForBurn struct {
	Nonce                     uint64
	BurnToken                 address
	Amount                    uint256
	Depositor                 address
	MintRecipient             [32]byte
	DestinationDomain         uint32
	DestinationTokenMessenger [32]byte
	DestinationCaller         [32]byte
}
type MintAndWithdraw struct {
	MintRecipient address
	Amount        uint256
	MintToken     uint64
}

// Native deployments retain all 32 recipient bytes. The standard
// constructor follows Circle's Solidity bytes32ToAddress conversion.
//
//tealgo:create
func CreateNative(transmitter uint64, bodyVersion uint32) {
	roles.Transfer(txn.Sender)
	relay.Create(transmitter, bodyVersion)
	relay.NativeRecipients = 1
}

//tealgo:create
func Create(transmitter uint64, bodyVersion uint32) {
	roles.Transfer(txn.Sender)
	relay.Create(transmitter, bodyVersion)
}

func deposit(amount uint256, domain uint32, recipient [32]byte, token uint64, caller [32]byte) uint64 {
	Assert(relay.NativeRecipients.GetOr(0) != 0 || roles.Caller()[:12] == ZeroBytes(12), "non-Ethereum depositor")
	remote, body := relay.Deposit(amount, domain, recipient, token)
	id := relay.Transmitter
	var nonce uint64
	if Encode(caller) == ZeroBytes(32) {
		nonce = Transmitter{ApplicationID: id, Fee: 0}.SendMessage(domain, remote, body)
	} else {
		nonce = Transmitter{ApplicationID: id, Fee: 0}.SendMessageWithCaller(domain, remote, caller, body)
	}
	Emit(DepositForBurn{Nonce: nonce, BurnToken: AsAddress(roles.ID(token)), Amount: amount, Depositor: AsAddress(roles.Caller()), MintRecipient: recipient, DestinationDomain: domain, DestinationTokenMessenger: remote, DestinationCaller: caller})
	return nonce
}

//tealgo:method call NoOp name=depositForBurn
func DoDepositForBurn(amount uint256, domain uint32, recipient [32]byte, token uint64) uint64 {
	return deposit(amount, domain, recipient, token, [32]byte{})
}

//tealgo:method
func DepositForBurnWithCaller(amount uint256, domain uint32, recipient [32]byte, token uint64, caller [32]byte) uint64 {
	Assert(Encode(caller) != ZeroBytes(32), "zero caller")
	return deposit(amount, domain, recipient, token, caller)
}

//tealgo:method
func ReplaceDepositForBurn(original, attestation bytes, caller, recipient [32]byte) {
	Assert(len(original) == 116+132, ErrBody)
	body := original[116:]
	depositor := body[100:132]
	authority := depositor
	if relay.NativeRecipients.GetOr(0) == 0 {
		authority = roles.EVMAddress(depositor)
	}
	Assert(authority == roles.Caller(), "incorrect depositor")
	amount := Decode[uint256](body[68:100])
	replacement := relay.BurnBody(body[4:36], recipient, amount, depositor)
	Transmitter{ApplicationID: relay.Transmitter, Fee: 0}.ReplaceMessage(original, attestation, replacement, caller)
	Emit(DepositForBurn{Nonce: ExtractUint64(original, 12), BurnToken: AsAddress(roles.EVMAddress(body[4:36])), Amount: amount, Depositor: AsAddress(roles.Caller()), MintRecipient: recipient, DestinationDomain: Decode[uint32](original[8:12]), DestinationTokenMessenger: roles.Word(original[52:84]), DestinationCaller: caller})
}

//tealgo:method
func HandleReceiveMessage(domain uint32, sender [32]byte, body bytes) bool {
	Assert(len(body) == 132, ErrBody)
	token, to, amount := relay.Validate(domain, sender, body)
	local := relay.Issuer{ApplicationID: relay.RequireMinter(), Fee: 0}.Mint(domain, token, to, amount)
	Emit(MintAndWithdraw{MintRecipient: to, Amount: amount, MintToken: local})
	return true
}
