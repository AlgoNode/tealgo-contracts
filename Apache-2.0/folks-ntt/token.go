// SPDX-License-Identifier: Apache-2.0
// Derived from the NTT contracts of Folks Finance, Copyright 2025 Folks Finance
// Private Foundation.
// License: Apache-2.0, see the files LICENSE and LICENSE.apache beside this one.
// Source: ntt_contracts/ntt_token/NttToken.py and NttTokenExisting.py,
// github.com/Folks-Finance/algorand-ntt-contracts at
// 57d784c69ec7e5b54e2409bb2b05af84a7378450.
// Changed on 2026-12-27: rewritten in TealGo.

// Package token is NttTokenExisting, mainnet application 3426925711. It holds
// the supply of an asset that existed before the bridge. An account with the
// role of the minter, the NTT manager, sends from it. The manual router keeps
// the order of checks of the original.
//
//tealgo:app global=3,2
package token

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/upgrade"
import "tealgo/tx"

// The first 16 bytes of the keccak256 of MINTER.
const minter bytes = "\xf0\x88\x7b\xa6\x5e\xe2\x02\x4e\xa8\x81\xd9\x1b\x74\xc2\x45\x0e"

var (
	errAction = errors.New("action")
	errCreate = errors.New("create.selector")
	errMethod = errors.New("method")
)

var held = Global[uint64]("asset_id")

type Minted struct {
	Receiver address
	Amount   uint64
}

//tealgo:router
//tealgo:wire create NoOp create(uint64)void
//tealgo:wire call UpdateApplication complete_contract_upgrade()void
//tealgo:wire call NoOp initialise(address,uint64)void
//tealgo:wire call NoOp get_asset_id()uint64
//tealgo:wire call NoOp mint(address,uint64)void
//tealgo:wire call NoOp set_minter(address)void
//tealgo:wire call NoOp minter_role()byte[16]
//tealgo:wire call NoOp update_min_upgrade_delay(uint64,uint64)void
//tealgo:wire call NoOp schedule_contract_upgrade(byte[32],uint64)void
//tealgo:wire call NoOp cancel_contract_upgrade()void
//tealgo:wire call NoOp upgradable_admin_role()byte[16]
//tealgo:wire call NoOp max_for_min_upgrade_delay()uint64
//tealgo:wire call NoOp get_active_min_upgrade_delay()uint64
//tealgo:wire call NoOp grant_role(byte[16],address)void
//tealgo:wire call NoOp revoke_role(byte[16],address)void
//tealgo:wire call NoOp renounce_role(byte[16])void
//tealgo:wire call NoOp default_admin_role()byte[16]
//tealgo:wire call NoOp has_role(byte[16],address)bool
//tealgo:wire call NoOp get_role_admin(byte[16])byte[16]
func Approve() bool {
	if txn.ApplicationID == 0 {
		upgrade.Fresh()
		upgrade.First()
		upgrade.Fresh()
	}
	if txn.ApplicationArgs[0] == Selector("complete_contract_upgrade()void") {
		upgrade.Complete()
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint64)void"), errCreate)
		upgrade.Create(folks.Number(1))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("initialise(address,uint64)void"):
		admin := folks.Person(1)
		initialise(admin, folks.Number(2))
	case Selector("get_asset_id()uint64"):
		folks.Return(Itob(held))
	case Selector("mint(address,uint64)void"):
		receiver := folks.Person(1)
		mint(receiver, folks.Number(2))
	case Selector("set_minter(address)void"):
		who := folks.Person(1)
		upgrade.OnlyInitialised()
		folks.GrantBySender(minterRole(), who)
	case Selector("minter_role()byte[16]"):
		folks.Return(minter)
	default:
		Assert(upgrade.Call(), errMethod)
	}
	return true
}

func minterRole() [16]byte { return Decode[[16]byte](minter) }

func send(id uint64, to address, amount uint64) {
	itxn.Submit(itxn.AssetTransfer{Asset: id, Receiver: to, Amount: amount, Fee: 0})
}

// initialise joins the asset. The supply arrives later.
func initialise(admin address, id uint64) {
	upgrade.Initialise()
	folks.Grant(folks.Admin(), admin)
	folks.Grant(folks.UpgradeAdmin(), admin)
	send(id, app.Address, 0)
	held = id
}

func mint(receiver address, amount uint64) {
	upgrade.OnlyInitialised()
	folks.Only(minterRole())
	send(held, receiver, amount)
	Emit(Minted{Receiver: receiver, Amount: amount})
}

//tealgo:clear
func Clear() bool { return true }
