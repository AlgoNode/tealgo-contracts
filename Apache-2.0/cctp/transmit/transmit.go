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
package transmit

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/roles"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/cctp/lock"

var Domain = Global[uint64]("domain")
var Version = Global[uint64]("version")
var Maximum = Global[bytes]("maximum")
var Manager = Global[address]("manager")
var Threshold = Global[uint64]("threshold")
var Count = Global[uint64]("count")

// EnumerableSet uses swap-and-pop. Keep slot zero in global state so a v1
// deployment can install its first attester before any box funding.
var first = Global[address]("first")
var slots = BoxMap[uint64, address]("slot")
var indices = BoxMap[address, uint64]("index")
var Used = BoxMap[[32]byte, uint256]("used")

type AttesterManagerUpdated struct {
	PreviousAttesterManager address
	NewAttesterManager      address
}
type AttesterEnabled struct{ Attester address }
type AttesterDisabled struct{ Attester address }
type SignatureThresholdUpdated struct {
	OldSignatureThreshold uint256
	NewSignatureThreshold uint256
}
type MaxMessageBodySizeUpdated struct{ NewMaxMessageBodySize uint256 }
type MessageSent struct{ Message bytes }

func Configure(domain, version uint32) {
	Domain = uint64(domain)
	Version = uint64(version)
}
func SetMaximum(size uint256) {
	Maximum = Encode(size)
	Emit(MaxMessageBodySizeUpdated{NewMaxMessageBodySize: size})
}
func OnlyManager() { Assert(txn.Sender == Manager, "only attester manager") }
func SetManager(to address) {
	Assert(to != Zero(), "zero attester manager")
	old := Manager.GetOr(Zero())
	Manager = to
	Emit(AttesterManagerUpdated{PreviousAttesterManager: old, NewAttesterManager: to})
}

func Enabled(who address) bool {
	if who == Zero() {
		return false
	}
	return first.GetOr(Zero()) == who || indices.Exists(who)
}
func At(i uint64) address {
	if i == 0 {
		return first
	}
	return slots[i]
}
func Enable(who address) {
	Assert(who != Zero(), "zero attester")
	Assert(AddressBytes(who)[:12] == ZeroBytes(12), "non-Ethereum attester")
	n := Count.GetOr(0)
	if n == 0 {
		first = who
	} else {
		Assert(!Enabled(who), "attester enabled")
		slots[n] = who
		indices[who] = n
	}
	Count = n + 1
	Emit(AttesterEnabled{Attester: who})
}
func Disable(who address) {
	OnlyManager()
	n := Count
	Assert(n > 1 && n > Threshold, "too few remaining attesters")
	last := slots[n-1]
	if who == first {
		first = last
		delete(indices, last)
	} else {
		if i := indices[who]; i != n-1 {
			slots[i] = last
			indices[last] = i
		}
		delete(indices, who)
	}
	delete(slots, n-1)
	Count = n - 1
	Emit(AttesterDisabled{Attester: who})
}
func SetThreshold(value uint256) {
	old := Threshold.GetOr(0)
	n := Narrow[uint64](value)
	Assert(n != 0 && n <= Count && n != old, "invalid threshold")
	Threshold = n
	Emit(SignatureThresholdUpdated{OldSignatureThreshold: Narrow[uint256](old), NewSignatureThreshold: value})
}

// One low-s secp256k1 signature for each distinct attester in ascending
// Ethereum address order. Recover against the exact wire message.
func Verify(msg, sigs bytes) {
	lock.Active()
	threshold := Threshold
	Assert(threshold != 0 && len(sigs) == 65*threshold, "invalid attestation length")
	digest := Hash(keccak256, msg)
	prev := ZeroBytes(20)
	for i := range threshold {
		sig := Extract(sigs, i*65, 65)
		v := Btoi(sig[64:])
		Assert(v == 27 || v == 28, "bad recovery id")
		Assert(BigBytes(sig[32:64]) <= BigBytes(FromHex("7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0")), "high s")
		x, y := RecoverECDSA(Secp256k1, digest, v-27, sig[:32], sig[32:64])
		signer := Hash(keccak256, x+y)[12:]
		Assert(BigBytes(signer) > BigBytes(prev), "signature order or duplicate")
		Assert(Enabled(AsAddress(ZeroBytes(12)+signer)), "unknown attester")
		prev = signer
	}
}

func Prefix(domain uint32, recipient [32]byte, body bytes) bytes {
	lock.Active()
	Assert(Big(len(body)) <= BigBytes(Maximum.GetOr("")), "excess message body size")
	Assert(Encode(recipient) != ZeroBytes(32), "zero recipient")
	return Itob(Version)[4:] + Itob(Domain)[4:] + Encode(domain)
}

// Reserve before invoking the destination. Failed handler calls revert the
// nonce along with the rest of the transaction group.
func Receive(msg, attestation bytes, nonce [32]byte, caller bytes) uint32 {
	Verify(msg, attestation)
	Assert(ExtractUint32(msg, 8) == Domain, "incorrect destination")
	Assert(caller == ZeroBytes(32) || caller == roles.Caller(), "incorrect destination caller")
	Assert(ExtractUint32(msg, 0) == Version, "incorrect version")
	Assert(!Used.Exists(nonce), "nonce already used")
	Used[nonce] = 1
	return Decode[uint32](msg[4:8])
}
func Recipient(raw bytes) uint64 {
	// Both versions cast the signed word to an Ethereum address. The
	// resulting address must still fit a local application ID exactly.
	id := ExtractUint64(raw, 24)
	Assert(raw[12:24] == ZeroBytes(12) && id != 0, "invalid application ID")
	return id
}
