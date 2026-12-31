// SPDX-License-Identifier: MIT
// Derived from SP1VerifierGateway by Succinct Labs and OpenZeppelin Ownable,
// Copyright (c) 2016-2023 zOS Global Limited and contributors.
// License: MIT, see LICENSE and LICENSE.OZ.
// Source: github.com/succinctlabs/sp1-contracts at 2ac5ecbbe473421a963d67e55f182e9a36576f7c,
// contracts/src/SP1VerifierGateway.sol, and github.com/OpenZeppelin/openzeppelin-contracts
// at dbb6104ce834628e473d2173bbc9d47f81a9eec3, contracts/access/Ownable.sol.
// Translated to native app IDs, box routes and inner calls, 2026-12-27 and 2026-12-28.

//tealgo:app global=0,1
package gateway

var admin = Global[address]("owner")

var (
	ErrOwner = errors.New("OwnableInvalidOwner")
	ErrLogs  = errors.New("unexpected verifier logs")
)

type Verifier interface {
	VerifyProof(key [32]byte, values, seal bytes)
}
type Route struct {
	Verifier uint64
	Frozen   bool
}

var registry = BoxMap[[4]byte, Route]("")

func setOwner(previous, next address) {
	admin = next
	Log(Hash(keccak256, "OwnershipTransferred(address,address)") + AddressBytes(previous) + AddressBytes(next))
}

//tealgo:create
func Create(initial address) {
	Assert(initial != Zero(), ErrOwner)
	setOwner(Zero(), initial)
}

//tealgo:clear
func Clear() bool { return true }

//tealgo:readonly
func Owner() address { return admin }

func onlyOwner() { Assert(txn.Sender == admin, "OwnableUnauthorizedAccount") }

//tealgo:method
func TransferOwnership(next address) {
	onlyOwner()
	Assert(next != Zero(), ErrOwner)
	setOwner(txn.Sender, next)
}

//tealgo:method
func RenounceOwnership() {
	onlyOwner()
	setOwner(txn.Sender, Zero())
}

//tealgo:readonly
func Routes(selector [4]byte) (uint64, bool) {
	route, _ := registry[selector]
	return route.Verifier, route.Frozen
}

func active(selector [4]byte) uint64 {
	route, found := registry[selector]
	Assert(found, "RouteNotFound")
	Assert(!route.Frozen, "RouteIsFrozen")
	return route.Verifier
}
func routeEvent(sig bytes, selector [4]byte, id uint64) {
	Log(Hash(keccak256, sig) + selector[:] + ZeroBytes(52) + Itob(id))
}

//tealgo:method
func AddRoute(id uint64) {
	onlyOwner()
	Assert(id != 0, "zero verifier")
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{Selector("VERIFIER_HASH()byte[32]")}, Fee: 0})
	// A pure hash query can only return its ARC-4 result. The AVM exposes
	// the direct logs here, but does not expose a callee's state delta.
	Assert(InnerField(0, NumLogs) == 1, ErrLogs)
	result := InnerField(0, LastLog)
	Assert(len(result) == 36 && result[:4] == FromHex("151f7c75"), "bad verifier result")
	selector := Decode[[4]byte](result[4:8])
	Assert(selector[:] != ZeroBytes(4), "SelectorCannotBeZero")
	Assert(!registry.Exists(selector), "RouteAlreadyExists")
	registry[selector] = Route{Verifier: id}
	routeEvent("RouteAdded(bytes4,address)", selector, id)
}

//tealgo:method
func FreezeRoute(selector [4]byte) {
	onlyOwner()
	id := active(selector)
	registry[selector] = Route{Verifier: id, Frozen: true}
	routeEvent("RouteFrozen(bytes4,address)", selector, id)
}

//tealgo:method
func VerifyProof(key [32]byte, values, seal bytes) {
	Assert(len(seal) >= 4, "short selector")
	id := active(Decode[[4]byte](seal[:4]))
	Verifier{ApplicationID: id, Fee: 0}.VerifyProof(key, values, seal)
	// Solidity's static verification call cannot emit an event. There is
	// no ABI return value for this method either.
	Assert(InnerField(0, NumLogs) == 0, ErrLogs)
}
