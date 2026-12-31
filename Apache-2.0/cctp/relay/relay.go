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
package relay

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"

var Transmitter = Global[uint64]("transmitter")
var Minter = Global[uint64]("minter")
var NativeRecipients = Global[uint64]("nativeRecipients")
var Version = Global[uint64]("bodyVersion")
var Remote = BoxMap[uint32, [32]byte]("remote")

type RemoteTokenMessengerAdded struct {
	Domain         uint32
	TokenMessenger [32]byte
}
type RemoteTokenMessengerRemoved struct {
	Domain         uint32
	TokenMessenger [32]byte
}
type LocalMinterAdded struct{ LocalMinter uint64 }
type LocalMinterRemoved struct{ LocalMinter uint64 }

type Issuer interface {
	Burn(token uint64, amount uint256)
	Mint(domain uint32, token [32]byte, to address, amount uint256) uint64
	MintWithFee(domain uint32, token [32]byte, one, two address, amountOne, amountTwo uint256) uint64
}

func Create(transmitter uint64, version uint32) {
	Assert(transmitter != 0, "zero transmitter")
	Transmitter = transmitter
	Version = uint64(version)
}

func AddRemote(domain uint32, messenger [32]byte) {
	Assert(Encode(messenger) != ZeroBytes(32), "zero messenger")
	Assert(!Remote.Exists(domain), "already configured")
	Remote[domain] = messenger
	Emit(RemoteTokenMessengerAdded{Domain: domain, TokenMessenger: messenger})
}

func SetMinter(id uint64) {
	Assert(id != 0 && Minter.GetOr(0) == 0, "invalid or already configured minter")
	Minter = id
	Emit(LocalMinterAdded{LocalMinter: id})
}

func RequireMinter() uint64 {
	id := Minter
	Assert(id != 0, "missing minter")
	return id
}

func BurnBody(token bytes, recipient [32]byte, amount uint256, sender bytes) bytes {
	Assert(Encode(recipient) != ZeroBytes(32), "zero recipient")
	return Itob(Version)[4:] + token + Encode(recipient) + Encode(amount) + sender
}

// A successful transferFrom is required before burning. Any downstream
// failure rolls back the allowance, balances, supply and emitted events.
func Deposit(amount uint256, domain uint32, recipient [32]byte, token uint64) ([32]byte, bytes) {
	Assert(amount > 0, "zero amount")
	body := BurnBody(roles.ID(token), recipient, amount, roles.Caller())
	remote := Remote[domain]
	id := RequireMinter()
	dest, found := AppParam(id, AppAddress)
	Assert(found, "missing minter app")
	Assert(roles.Token{ApplicationID: token, Fee: 0}.TransferFrom(txn.Sender, dest, amount), "transfer failed")
	Issuer{ApplicationID: id, Fee: 0}.Burn(token, amount)
	return remote, body
}

func Validate(domain uint32, sender [32]byte, body bytes) ([32]byte, address, uint256) {
	Assert(app.CallerID == Transmitter, "only local transmitter")
	Assert(Encode(sender) != ZeroBytes(32) && Encode(Remote[domain]) == Encode(sender), "untrusted messenger")
	Assert(ExtractUint32(body, 0) == Version, "invalid body version")
	// Convert only the mint destination, after attestation verification.
	recipient := body[36:68]
	if NativeRecipients.GetOr(0) == 0 {
		recipient = roles.EVMAddress(recipient)
	}
	return roles.Word(body[4:36]), AsAddress(recipient), Decode[uint256](body[68:100])
}
