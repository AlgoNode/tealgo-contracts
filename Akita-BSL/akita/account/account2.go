// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/contract.algo.ts,
// github.com/akita-protocol/akita-sc at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package account2 is the AbstractedAccount of Akita in its second deployed
// revision, a smart wallet with plugins, escrows and allowances. What the
// methods share is in lib/state. The manual router keeps the order of checks
// of the original program.
//
//tealgo:app global=12,30 extra=3
package account2

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/state"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"
import "tealgo/tx"

// Whether the factory may update the wallet, and whether anybody may ask it to.
var updates = Global[bytes]("update_settings")

var salt = Global[bytes]("salt")

const (
	badDeployer   = "ERR:BDEP"
	adminIsWallet = "ERR:ACBC"
	badUpdate     = "ERR:OACU"
	escrowExists  = "ERR:EESC"
	noName        = "ERR:ENRQ"
)

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,address,address,string,uint64,uint64,string,address,byte[32])void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp register(string)void
//tealgo:wire call NoOp setDomain(string)void
//tealgo:wire call NoOp setRevocationApp(uint64)void
//tealgo:wire call NoOp setAkitaDAO(uint64)void
//tealgo:wire call NoOp setNickname(string)void
//tealgo:wire call NoOp setAvatar(uint64)void
//tealgo:wire call NoOp setBanner(uint64)void
//tealgo:wire call NoOp setBio(string)void
//tealgo:wire call NoOp setFactoryUpdateSettings(bool,bool)void
//tealgo:wire call NoOp arc58_changeAdmin(address)void
//tealgo:wire call NoOp arc58_pluginChangeAdmin(address)void
//tealgo:wire call NoOp arc58_verifyAuthAddress()void
//tealgo:wire call NoOp arc58_rekeyTo(address,bool)void
//tealgo:wire call NoOp arc58_canCall(uint64,uint64,address,string,byte[4])bool
//tealgo:wire call NoOp arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void
//tealgo:wire call NoOp arc58_rekeyToNamedPlugin(string,uint64,string,uint64[],(uint64,uint64)[])void
//tealgo:wire call NoOp arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void
//tealgo:wire call NoOp assignDomain(address,string)void
//tealgo:wire call NoOp arc58_removePlugin(uint64,address,string)void
//tealgo:wire call NoOp arc58_addNamedPlugin(string,uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void
//tealgo:wire call NoOp arc58_removeNamedPlugin(string)void
//tealgo:wire call NoOp arc58_newEscrow(string,address)uint64
//tealgo:wire call NoOp arc58_toggleEscrowLock(string)(uint64,address,bool)
//tealgo:wire call NoOp arc58_reclaim(string,(uint64,uint64,bool)[])void
//tealgo:wire call NoOp arc58_pluginReclaim(uint64,address,string,(uint64,uint64,bool)[])void
//tealgo:wire call NoOp arc58_optInEscrow(string,uint64[])void
//tealgo:wire call NoOp arc58_pluginOptInEscrow(uint64,address,string,uint64[],pay)void
//tealgo:wire call NoOp arc58_addAllowances(string,(uint64,uint8,uint64,uint64,uint64,bool)[])void
//tealgo:wire call NoOp arc58_removeAllowances(string,uint64[])void
//tealgo:wire call NoOp arc58_addExecutionKey(byte[32],byte[32][],uint64,uint64)void
//tealgo:wire call NoOp arc58_removeExecutionKey(byte[32])void
//tealgo:wire call NoOp arc58_getAdmin()address
//tealgo:wire call NoOp arc58_getPlugins((uint64,address,string)[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]
//tealgo:wire call NoOp arc58_getNamedPlugins(string[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]
//tealgo:wire call NoOp arc58_getEscrows(string[])(uint64,address,bool)[]
//tealgo:wire call NoOp arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]
//tealgo:wire call NoOp arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]
//tealgo:wire call NoOp arc58_getDomainKeys(address[])string[]
func Approve() bool {
	if txn.ApplicationID == 0 {
		state.Rekeyed = 0
	}
	selector := txn.ApplicationArgs[0]
	if selector == Selector("update(string)void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "action")
		update(arg.Text(1))
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(selector == Selector("create(string,uint64,address,address,string,uint64,uint64,string,address,byte[32])void"), "unknown method")
		create(arg.Text(1), arg.Number(2), arg.Address(3), arg.Address(4), arg.Text(5), arg.Number(6), arg.Number(7), arg.Text(8), arg.Address(9), arg.Fixed(10, 32))
		return true
	}
	switch selector {
	case Selector("setAvatar(uint64)void"):
		state.Avatar = Btoi(state.ByAdminOnly(arg.Word(1)))
	case Selector("setBanner(uint64)void"):
		state.Banner = Btoi(state.ByAdminOnly(arg.Word(1)))
	case Selector("setFactoryUpdateSettings(bool,bool)void"):
		setFactoryUpdateSettings(arg.Flag(1), arg.Flag(2))
	case Selector("arc58_canCall(uint64,uint64,address,string,byte[4])bool"):
		state.CanCallNow(arg.Number(1), arg.Number(2), arg.Address(3), arg.Text(4), arg.Fixed(5, 4))
	case Selector("arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"):
		state.Lend(arg.Number(1), arg.Number(2), arg.Text(3), arg.Numbers(4), arg.Records(5, 16))
	case Selector("arc58_rekeyToNamedPlugin(string,uint64,string,uint64[],(uint64,uint64)[])void"):
		state.LendNamed(arg.Text(1), arg.Number(2), arg.Text(3), arg.Numbers(4), arg.Records(5, 16))
	case Selector("arc58_newEscrow(string,address)uint64"):
		newEscrow(arg.Text(1), arg.Address(2))
	case Selector("arc58_toggleEscrowLock(string)(uint64,address,bool)"):
		state.ToggleEscrowLock(arg.Text(1))
	case Selector("arc58_getEscrows(string[])(uint64,address,bool)[]"):
		state.GetEscrows(state.Names(1))
	default:
		state.Common(selector)
	}
	return true
}

func create(text bytes, akita uint64, controlled address, admin address, domain bytes, escrows uint64, revocation uint64, nickname bytes, referrer address, random bytes) {
	wallet.Check(app.CallerID != 0, badDeployer)
	wallet.Check(admin != controlled, adminIsWallet)
	state.Create(text, akita, controlled, admin, domain, escrows, revocation, nickname, referrer)
	updates = "\xc0"
	salt = random
	state.Touch()
}

func update(text bytes) {
	wallet.Check(state.ByAdmin() || GetBit(updates, 0) != 0 && txn.Sender == dao.Home(state.Factory), badUpdate)
	state.Version = text
}

func setFactoryUpdateSettings(allowed bool, automatic bool) {
	state.CheckAdmin()
	updates = SetBit(Encode(allowed), 1, state.Number1(automatic))
}

func newEscrow(name bytes, home address) {
	state.CheckAdmin()
	wallet.Check(!common.Exists(state.Escrow+name), escrowExists)
	wallet.Check(name != "", noName)
	arg.Return(Itob(state.NewEscrow(name, home)))
}

//tealgo:clear
func Clear() bool { return true }
