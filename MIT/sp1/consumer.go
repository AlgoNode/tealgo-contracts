// SPDX-License-Identifier: MIT
// Derived from ProofApplication by Algorand Foundation.
// License: MIT, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/fixtures/ProofApplication.sol.
// Translated the synthetic fixture consumer to TealGo, 2026-12-27 and 2026-12-28.

//tealgo:app global=1,3
package consumer

var gatewayID = Global[uint64]("gateway")
var program = Global[bytes]("key")

type Gateway interface {
	VerifyProof(key [32]byte, values, seal bytes)
	Routes(selector [4]byte) (uint64, bool)
}

var count = Global[bytes]("accepted")
var last = Global[bytes]("digest")

//tealgo:create
func Create(id uint64, key [32]byte) {
	gatewayID = id
	program = key[:]
	count = ZeroBytes(32)
	last = ZeroBytes(32)
}

//tealgo:clear
func Clear() bool { return true }

//tealgo:method
func SubmitProof(values, seal bytes) [32]byte {
	digest := Hash(sha256, values)
	// Both writes must roll back if either nested application rejects.
	count = Encode(Narrow[uint256](BigBytes(count) + Big(1)))
	last = digest
	Gateway{ApplicationID: gatewayID, Fee: 0}.VerifyProof(Decode[[32]byte](program), values, seal)
	return Decode[[32]byte](digest)
}

//tealgo:readonly
func State() (uint256, [32]byte) {
	return Decode[uint256](count), Decode[[32]byte](last)
}

//tealgo:method
func RouteStatus(selector [4]byte) (uint64, bool) {
	return Gateway{ApplicationID: gatewayID, Fee: 0}.Routes(selector)
}

//tealgo:method call NoOp name=gateway readonly
func DoGateway() uint64 { return gatewayID }

//tealgo:readonly
func ProgramVKey() [32]byte { return Decode[[32]byte](program) }
