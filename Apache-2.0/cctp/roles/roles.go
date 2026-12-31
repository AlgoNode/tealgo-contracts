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
package roles

var Owner = Global[address]("owner")
var Pending = Global[address]("pendingOwner")
var Rescuer = Global[address]("rescuer")

var ErrPending = errors.New("only pending owner")

type OwnershipTransferStarted struct {
	PreviousOwner address
	NewOwner      address
}
type OwnershipTransferred struct {
	PreviousOwner address
	NewOwner      address
}
type RescuerChanged struct{ NewRescuer address }

func OnlyOwner() { Assert(txn.Sender == Owner, "only owner") }
func Transfer(to address) {
	old := Owner.GetOr(Zero())
	Owner = to
	Pending = Zero()
	Emit(OwnershipTransferred{PreviousOwner: old, NewOwner: to})
}

func SetRescuer(to address) {
	Assert(to != Zero(), "zero rescuer")
	Rescuer = to
	Emit(RescuerChanged{NewRescuer: to})
}

// ARC-4 surface of the token used by all three applications.
type Token interface {
	Transfer(to address, amount uint256) bool
	TransferFrom(from, to address, amount uint256) bool
	Burn(amount uint256)
	Mint(to address, amount uint256) bool
}

// The signed payload uses padded application IDs for contract identities.
// A user account uses its native full-width AVM address.
func ID(id uint64) bytes { return ZeroBytes(24) + Itob(id) }
func Caller() bytes {
	if app.CallerID != 0 {
		return ID(app.CallerID)
	}
	return AddressBytes(txn.Sender)
}

// Solidity converts bytes32 to address by retaining the low 160 bits.
// Compare the result against the complete authenticated caller word.
func EVMAddress(raw bytes) bytes { return ZeroBytes(12) + raw[12:] }

func Word(data bytes) [32]byte { return Decode[[32]byte](data) }

// SafeERC20.safeTransfer accepts tokens that omit return data. Use the
// standard transfer selector. An ARC-4 return, if present, must be true.
// Ordinary events from a token with no return data do not encode a result.
func Rescue(token uint64, to address, amount uint256) {
	Assert(txn.Sender == Rescuer, "only rescuer")
	Assert(token != 0, "invalid token")
	itxn.Submit(itxn.ApplicationCall{ApplicationID: token, ApplicationArgs: []bytes{Selector("transfer(address,uint256)bool"), AddressBytes(to), Encode(amount)}, Fee: 0})
	if InnerField(0, NumLogs) > 0 {
		if last := InnerField(0, LastLog); len(last) >= 4 && last[:4] == FromHex("151f7c75") {
			Assert(last == FromHex("151f7c7580"), "transfer failed")
		}
	}
}
