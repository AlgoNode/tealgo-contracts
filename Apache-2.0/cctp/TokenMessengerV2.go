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

//tealgo:app global=7,13 extra=1
package messengerV2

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

var feeTo = Global[address]("feeRecipient")
var denyAdmin = Global[address]("denylister")
var denied = BoxMap[address, bool]("denied")

var ErrDenylister = errors.New("only denylister")

type DenylisterChanged struct {
	OldDenylister address
	NewDenylister address
}
type Denylisted struct{ Account address }
type UnDenylisted struct{ Account address }
type FeeRecipientSet struct{ FeeRecipient address }
type DepositForBurn struct {
	BurnToken                 uint64
	Amount                    uint256
	Depositor                 address
	MintRecipient             [32]byte
	DestinationDomain         uint32
	DestinationTokenMessenger [32]byte
	DestinationCaller         [32]byte
	MaxFee                    uint256
	MinFinalityThreshold      uint32
	HookData                  bytes
}
type MintAndWithdraw struct {
	MintRecipient address
	Amount        uint256
	MintToken     uint64
	Fee           uint256
}
type Transmitter interface {
	SendMessage(domain uint32, recipient, caller [32]byte, minimum uint32, body bytes)
}

// Native deployments retain all 32 recipient bytes. The standard
// constructor follows Circle's Solidity bytes32ToAddress conversion.
//
//tealgo:create
func CreateNative(transmitter uint64, bodyVersion uint32) {
	relay.Create(transmitter, bodyVersion)
	relay.NativeRecipients = 1
}

//tealgo:create
func Create(transmitter uint64, bodyVersion uint32) { relay.Create(transmitter, bodyVersion) }

//tealgo:method
func Initialize(admin, rescue, fee, denier address, minter uint64, domains []uint32, messengers [][32]byte) {
	beginInitialization(admin, rescue)
	Assert(len(domains) == len(messengers), "invalid remote configuration")
	changeDenylister(denier)
	changeRecipient(fee)
	relay.SetMinter(minter)
	for i, domain := range domains {
		relay.AddRemote(domain, messengers[i])
	}
	Emit(Initialized{Version: 1})
}

func changeDenylister(to address) {
	Assert(to != Zero(), "zero denylister")
	old := denyAdmin.GetOr(Zero())
	denyAdmin = to
	Emit(DenylisterChanged{OldDenylister: old, NewDenylister: to})
}

//tealgo:readonly
func Denylister() address { return denyAdmin.GetOr(Zero()) }

//tealgo:method
func UpdateDenylister(to address) { roles.OnlyOwner(); changeDenylister(to) }

//tealgo:method
func Denylist(who address) {
	Assert(txn.Sender == denyAdmin, ErrDenylister)
	denied[who] = true
	Emit(Denylisted{Account: who})
}

//tealgo:method
func UnDenylist(who address) {
	Assert(txn.Sender == denyAdmin, ErrDenylister)
	delete(denied, who)
	Emit(UnDenylisted{Account: who})
}

//tealgo:readonly
func IsDenylisted(who address) bool { return denied.Exists(who) }

func changeRecipient(to address) {
	Assert(to != Zero(), "zero fee recipient")
	feeTo = to
	Emit(FeeRecipientSet{FeeRecipient: to})
}

//tealgo:readonly
func FeeRecipient() address { return feeTo.GetOr(Zero()) }

//tealgo:method
func SetFeeRecipient(to address) { roles.OnlyOwner(); changeRecipient(to) }

func deposit(amount uint256, domain uint32, recipient [32]byte, token uint64, caller [32]byte, maxFee uint256, minimum uint32, hook bytes) {
	checkCallers()
	Assert(maxFee < amount, "invalid maximum fee")
	remote, body := relay.Deposit(amount, domain, recipient, token)
	payload := body + Encode(maxFee) + ZeroBytes(64) + hook
	Transmitter{ApplicationID: relay.Transmitter, Fee: 0}.SendMessage(domain, remote, caller, minimum, payload)
	Emit(DepositForBurn{BurnToken: token, Amount: amount, Depositor: AsAddress(roles.Caller()), MintRecipient: recipient, DestinationDomain: domain, DestinationTokenMessenger: remote, DestinationCaller: caller, MaxFee: maxFee, MinFinalityThreshold: minimum, HookData: hook})
}

//tealgo:method call NoOp name=depositForBurn
func DoDepositForBurn(amount uint256, domain uint32, recipient [32]byte, token uint64, caller [32]byte, maxFee uint256, minimum uint32) {
	deposit(amount, domain, recipient, token, caller, maxFee, minimum, "")
}

//tealgo:method
func DepositForBurnWithHook(amount uint256, domain uint32, recipient [32]byte, token uint64, caller [32]byte, maxFee uint256, minimum uint32, hook bytes) {
	Assert(len(hook) > 0, "empty hook")
	deposit(amount, domain, recipient, token, caller, maxFee, minimum, hook)
}

func receive(domain uint32, sender [32]byte, body bytes) bool {
	Assert(len(body) >= 228, "invalid burn message")
	token, to, amount := relay.Validate(domain, sender, body)
	expiration := Decode[uint256](body[196:228])
	Assert(expiration == 0 || expiration > Narrow[uint256](global.Round), "expired message")
	fee := Decode[uint256](body[164:196])
	Assert((fee == 0 || fee < amount) && fee <= Decode[uint256](body[132:164]), "invalid fee")
	net := Narrow[uint256](Big(amount) - Big(fee))
	id := relay.RequireMinter()
	var local uint64
	if fee > 0 {
		local = relay.Issuer{ApplicationID: id, Fee: 0}.MintWithFee(domain, token, to, feeTo, net, fee)
	} else {
		local = relay.Issuer{ApplicationID: id, Fee: 0}.Mint(domain, token, to, net)
	}
	Emit(MintAndWithdraw{MintRecipient: to, Amount: net, MintToken: local, Fee: fee})
	return true
}

//tealgo:method
func HandleReceiveFinalizedMessage(domain uint32, sender [32]byte, finality uint32, body bytes) bool {
	return receive(domain, sender, body)
}

//tealgo:method
func HandleReceiveUnfinalizedMessage(domain uint32, sender [32]byte, finality uint32, body bytes) bool {
	Assert(finality >= 500, "unsupported finality")
	return receive(domain, sender, body)
}

// An inner call has no tx.origin. Bind each deposit path to the same
// following top-level transaction. A zero-length step separates paths.
// Each nonempty step contains the child index and canonical msgpack.
var origin = Global[address]("origin")
var next = Global[uint64]("nextDeposit")
var count = Global[uint64]("depositCount")

// Each global value holds three 32-byte IDs. Seven slots suffice for
// all complete deposit paths that fit the 4096-byte argument stack value.
func page(i uint64) bytes { return "deposits" + Itob(i/3) }

//tealgo:method
func AuthorizeDeposit(path []bytes) {
	Assert(app.CallerID == 0 && txn.GroupIndex+1 < global.GroupSize && len(path) > 0, "missing outer call")
	parent := Group(txn.GroupIndex + 1)
	id := parent.TxID
	var n uint64
	ids := ZeroBytes(0)
	for _, step := range path {
		if len(step) == 0 {
			Assert(id != parent.TxID && n < 20, "invalid deposit path")
			ids += id
			if n%3 == 2 {
				GPut(page(n), ids)
				ids = ZeroBytes(0)
			}
			n++
			id = parent.TxID
		} else {
			Assert(len(step) > 8, "invalid inner transaction")
			id = Hash(sha512_256, "TX"+id+step)
		}
	}
	Assert(id != parent.TxID, "empty deposit path")
	GPut(page(n), ids+id)
	origin = parent.Sender
	count = n + 1
	next = 0
}

func checkCallers() {
	Assert(!denied.Exists(txn.Sender), "denied depositor")
	if app.CallerID != 0 {
		i := next.GetOr(0)
		total := count.GetOr(0)
		Assert(i < total, "missing deposit origin")
		ids := GMust[bytes](page(i))
		Assert(txn.TxID == Extract(ids, (i%3)*32, 32), "unverified deposit origin")
		Assert(!denied.Exists(origin), "denied origin")
		if i%3 == 2 || i+1 == total {
			GDelete(page(i))
		}
		if i+1 == total {
			count = 0
			next = 0
			origin = Zero()
		} else {
			next = i + 1
		}
	}
}
