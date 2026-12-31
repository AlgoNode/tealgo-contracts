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

//tealgo:app global=2,5
package minterV2

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/lock"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/issue"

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

//tealgo:create
func Create(controller address) { roles.Transfer(txn.Sender); issue.SetController(controller) }

//tealgo:readonly
func TokenController() address { return issue.Controller }

//tealgo:method
func SetTokenController(controller address) { roles.OnlyOwner(); issue.SetController(controller) }

//tealgo:readonly
func LocalTokenMessenger() uint64 { return issue.Messenger.GetOr(0) }

//tealgo:method
func AddLocalTokenMessenger(id uint64) {
	roles.OnlyOwner()
	Assert(id != 0 && issue.Messenger.GetOr(0) == 0, "invalid messenger or already configured")
	issue.Messenger = id
	Emit(issue.LocalTokenMessengerAdded{LocalTokenMessenger: id})
}

//tealgo:method
func RemoveLocalTokenMessenger() {
	roles.OnlyOwner()
	id := issue.Messenger
	Assert(id != 0, "no local messenger")
	issue.Messenger = 0
	Emit(issue.LocalTokenMessengerRemoved{LocalTokenMessenger: id})
}

//tealgo:readonly
func RemoteTokensToLocalTokens(key [32]byte) uint64 { return issue.Tokens.GetOr(key, 0) }

//tealgo:readonly
func GetLocalToken(domain uint32, token [32]byte) uint64 {
	return issue.Tokens.GetOr(issue.Key(domain, token), 0)
}

//tealgo:method
func LinkTokenPair(local uint64, domain uint32, remote [32]byte) {
	issue.OnlyController()
	k := issue.Key(domain, remote)
	Assert(issue.Tokens.GetOr(k, 0) == 0, "pair linked")
	issue.Tokens[k] = local
	Emit(issue.TokenPairLinked{LocalToken: local, RemoteDomain: domain, RemoteToken: remote})
}

//tealgo:method
func UnlinkTokenPair(local uint64, domain uint32, remote [32]byte) {
	issue.OnlyController()
	k := issue.Key(domain, remote)
	Assert(issue.Tokens.GetOr(k, 0) != 0, "no pair")
	delete(issue.Tokens, k)
	Emit(issue.TokenPairUnlinked{LocalToken: local, RemoteDomain: domain, RemoteToken: remote})
}

//tealgo:readonly
func BurnLimitsPerMessage(token uint64) uint256 { return issue.Limits.GetOr(token, 0) }

//tealgo:method
func SetMaxBurnAmountPerMessage(token uint64, amount uint256) {
	issue.OnlyController()
	issue.Limits[token] = amount
	Emit(issue.SetBurnLimitPerMessage{Token: token, BurnLimitPerMessage: amount})
}

//tealgo:method
func Burn(token uint64, amount uint256) {
	issue.CheckMessenger()
	limit := issue.Limits.GetOr(token, 0)
	Assert(limit > 0 && amount <= limit, "burn limit exceeded")
	roles.Token{ApplicationID: token, Fee: 0}.Burn(amount)
}

//tealgo:method
func Mint(domain uint32, burnToken [32]byte, to address, amount uint256) uint64 {
	token := issue.MintToken(domain, burnToken)
	issue.Mint(token, to, amount)
	return token
}

// ARC-4 name for the six-argument overload of mint.

//tealgo:method
func MintWithFee(domain uint32, burnToken [32]byte, one, two address, amountOne, amountTwo uint256) uint64 {
	token := issue.MintToken(domain, burnToken)
	issue.Mint(token, one, amountOne)
	issue.Mint(token, two, amountTwo)
	return token
}
