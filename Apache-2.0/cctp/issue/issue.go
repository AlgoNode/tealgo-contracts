// SPDX-License-Identifier: Apache-2.0
// Derived from Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial Limited
// and Copyright 2024 Circle Internet Group, Inc. All rights reserved. See ../NOTICES.
// License: Apache-2.0, see ../LICENSE. Dependency terms in ../LICENSE.MIT,
// ../LICENSE.OZ and ../LICENSE.stub for the Algorand Foundation USDC stand-in.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/cd_cctp_{transmitter,messenger,minter}/source.sol
// and cd_cctp_minter/deps/argdep_a0b86991/prepared.sol. V2 from github.com/circlefin/
// evm-cctp-contracts at 6e7513cdb2bee6bb0cddf331fe972600fc5017c9, src/v2.
// Ported to separate ARC-4 applications with native ledger authorization, 2026-12-27 and 2026-12-28.

//tealgo:package
package issue

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/lock"

var Controller = Global[address]("tokenController")
var Messenger = Global[uint64]("localTokenMessenger")
var Limits = BoxMap[uint64, uint256]("limit")
var Tokens = BoxMap[[32]byte, uint64]("token")

type SetTokenController struct{ TokenController address }
type TokenPairLinked struct {
	LocalToken   uint64
	RemoteDomain uint32
	RemoteToken  [32]byte
}
type TokenPairUnlinked struct {
	LocalToken   uint64
	RemoteDomain uint32
	RemoteToken  [32]byte
}
type SetBurnLimitPerMessage struct {
	Token               uint64
	BurnLimitPerMessage uint256
}
type LocalTokenMessengerAdded struct{ LocalTokenMessenger uint64 }
type LocalTokenMessengerRemoved struct{ LocalTokenMessenger uint64 }

func OnlyController() { Assert(txn.Sender == Controller, "only token controller") }
func SetController(to address) {
	Assert(to != Zero(), "zero controller")
	Controller = to
	Emit(SetTokenController{TokenController: to})
}

func CheckMessenger() {
	lock.Active()
	Assert(app.CallerID != 0 && app.CallerID == Messenger, "only local messenger")
}

func Key(domain uint32, token [32]byte) [32]byte {
	return roles.Word(Hash(keccak256, Encode(domain)+Encode(token)))
}

func MintToken(domain uint32, token [32]byte) uint64 {
	CheckMessenger()
	id := Tokens[Key(domain, token)]
	Assert(id != 0, "unsupported mint token")
	return id
}

func Mint(token uint64, to address, amount uint256) {
	Assert(roles.Token{ApplicationID: token, Fee: 0}.Mint(to, amount), "mint failed")
}
