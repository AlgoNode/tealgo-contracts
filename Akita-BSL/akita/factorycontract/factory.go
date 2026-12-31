// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/utils/base-contracts/factory.ts and
// utils/functions.ts, github.com/akita-protocol/akita-sc at
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package factory is what the Akita contracts that create others have in common.
// The program of their children lies in a box.
//
//tealgo:package
package factory

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "tealgo/tx"

// ChildVersion is the version of the program in the box.
var ChildVersion = Global[bytes]("child_contract_version")

// Boxed is the name of the box.
const Boxed bytes = "bc"

// How many bytes one call can load.
const chunk = 2032

func ProgramExists() bool {
	_, found := BoxLen(Boxed)
	return found
}

func Contents() bytes {
	size, found := BoxLen(Boxed)
	Assert(found, "no program")
	return BoxExtract(Boxed, 0, size)
}

// Init makes room for a program. Its creator does so once, then only the DAO.
func Init(version string, size uint64) {
	ChildVersion.Set(StringBytes(version))
	if ProgramExists() {
		base.ByDAO()
		BoxResize(Boxed, size)
	} else {
		base.Check(txn.Sender == app.Creator, "NDAO")
		_ = BoxCreate(Boxed, size)
	}
}

// Load writes one part of a program. The parts follow the call of Init in one
// group, in order.
func Load(offset uint64, data bytes) {
	base.Check(InOrder(offset), "ICOR")
	base.Check(ProgramExists(), "CNST")
	BoxReplace(Boxed, offset, data)
}

// InOrder tells whether a part is as far behind the call of Init as it should.
func InOrder(offset uint64) bool {
	at := txn.GroupIndex - offset/chunk - 1
	if Group(at).TypeEnum != tx.KindApplicationCall ||
		Group(at).ApplicationID != app.ID ||
		Group(at).NumAppArgs != 3 ||
		Group(at).OnCompletion != tx.ActionNoOp ||
		Group(at).ApplicationArgs[0] != Selector("initBoxedContract(string,uint64)void") ||
		Group(at).Sender != txn.Sender {
		return false
	}
	return true
}

func Unload() {
	base.ByDAO()
	_ = BoxDelete(Boxed)
}

// Funder is who paid for a child, and how much.
type Funder struct {
	Account address
	Amount  uint64
}

func FunderOf(child uint64) Funder {
	funder, _ := OtherGlobal[bytes](child, "funder")
	return Funder{Account: Decode[address](funder[:32]), Amount: ExtractUint64(funder, 32)}
}

// What the payments from a child cost at most, in microalgos for each.
const disbursement = 67_000

func DisbursementCost(count uint64) uint64 { return disbursement * count }

// RewardsOptInCost is what the rewards contract needs to join an asset.
func RewardsOptInCost(asset_ uint64) uint64 {
	if asset_ != 0 {
		rewards := base.AddressOf(base.Listed("aal", 1))
		if _, joined := Holding(rewards, asset_, AssetBalance); !joined {
			return global.AssetOptInMinBalance
		}
	}
	return 0
}

// PrizeBoxOwner is who owns a box that holds a prize.
func PrizeBoxOwner(box uint64) bytes {
	creator, found := AppParam(box, AppCreator)
	Assert(found, "application is missing")
	Assert(creator == base.AddressOf(base.Listed("aal", 3)), "NAPB")
	owner, stored := OtherGlobal[bytes](box, "owner")
	Assert(stored, "owner is missing")
	return owner
}

type MetaMerkles interface {
	VerifiedRead(creator address, name string, leaf [32]byte, proof [][32]byte, kind uint64, key string) string
}

const (
	royaltyDefault = 5_000
	royaltyMost    = 50_000
)

// Royalties is the share of the creator of an asset, in parts of 100,000. The
// creator proves it with a list of assets, or the default holds.
func Royalties(asset_ uint64, name string, proof [][32]byte) uint64 {
	if len(proof) == 0 {
		return royaltyDefault
	}
	creator, found := AssetParam(asset_, AssetCreator)
	Assert(found, "asset is missing")
	leaf := Decode[[32]byte](Hash(sha256, Hash(sha256, Itob(asset_))))
	royalty := StringBytes(MetaMerkles{ApplicationID: base.Listed("aal", 9), Fee: 0}.VerifiedRead(creator, name, leaf, proof, 1, AsString("royalty")))
	if len(royalty) == 0 {
		return 0
	}
	return min(Btoi(royalty), royaltyMost)
}
