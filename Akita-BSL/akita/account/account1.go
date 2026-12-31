// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/contract.algo.ts,
// github.com/akita-protocol/akita-sc at 286af4f9241f382839bdb7ff4dd44d283da36882.
// Changed on 2026-12-27: rewritten in TealGo.

// Package account1 is the AbstractedAccount of Akita in its first deployed
// revision, REVISION=1, a smart wallet with plugins, escrows and allowances. What the
// methods share is in lib/state. The manual router keeps the order of checks
// of the original program.
//
//tealgo:app global=9,9 extra=3
package account1

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/state"
import "tealgo/tx"

//tealgo:router
//tealgo:wire create NoOp create(string,uint64,address,address,string,uint64,uint64,string,address)void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp register(string)void
//tealgo:wire call NoOp setDomain(string)void
//tealgo:wire call NoOp setRevocationApp(uint64)void
//tealgo:wire call NoOp setAkitaDAO(uint64)void
//tealgo:wire call NoOp setNickname(string)void
//tealgo:wire call NoOp setAvatar(uint64)void
//tealgo:wire call NoOp setBanner(uint64)void
//tealgo:wire call NoOp setBio(string)void
//tealgo:wire call NoOp arc58_changeAdmin(address)void
//tealgo:wire call NoOp arc58_pluginChangeAdmin(address)void
//tealgo:wire call NoOp arc58_verifyAuthAddress()void
//tealgo:wire call NoOp arc58_rekeyTo(address,bool)void
//tealgo:wire call NoOp arc58_canCall(uint64,bool,address,string,byte[4])bool
//tealgo:wire call NoOp arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void
//tealgo:wire call NoOp arc58_rekeyToNamedPlugin(string,bool,string,uint64[],(uint64,uint64)[])void
//tealgo:wire call NoOp arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void
//tealgo:wire call NoOp assignDomain(address,string)void
//tealgo:wire call NoOp arc58_removePlugin(uint64,address,string)void
//tealgo:wire call NoOp arc58_addNamedPlugin(string,uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void
//tealgo:wire call NoOp arc58_removeNamedPlugin(string)void
//tealgo:wire call NoOp arc58_newEscrow(string)uint64
//tealgo:wire call NoOp arc58_toggleEscrowLock(string)(uint64,bool)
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
//tealgo:wire call NoOp arc58_getEscrows(string[])(uint64,bool)[]
//tealgo:wire call NoOp arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]
//tealgo:wire call NoOp arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]
//tealgo:wire call NoOp arc58_getDomainKeys(address[])string[]
//tealgo:wire call NoOp mbr(string,uint64,string,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64)
//tealgo:wire call NoOp balance(uint64[])uint64[]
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
		Assert(selector == Selector("create(string,uint64,address,address,string,uint64,uint64,string,address)void"), "unknown method")
		create(arg.Text(1), arg.Number(2), arg.Address(3), arg.Address(4), arg.Text(5), arg.Number(6), arg.Number(7), arg.Text(8), arg.Address(9))
		return true
	}
	switch selector {
	case Selector("setAvatar(uint64)void"):
		state.Avatar = held(arg.Number(1))
	case Selector("setBanner(uint64)void"):
		state.Banner = held(arg.Number(1))
	case Selector("arc58_canCall(uint64,bool,address,string,byte[4])bool"):
		state.CanCallNow(arg.Number(1), kind(2), arg.Address(3), arg.Text(4), arg.Fixed(5, 4))
	case Selector("arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void"):
		state.Lend(arg.Number(1), kind(2), arg.Text(3), arg.Numbers(4), arg.Records(5, 16))
	case Selector("arc58_rekeyToNamedPlugin(string,bool,string,uint64[],(uint64,uint64)[])void"):
		state.LendNamed(arg.Text(1), kind(2), arg.Text(3), arg.Numbers(4), arg.Records(5, 16))
	case Selector("arc58_newEscrow(string)uint64"):
		newEscrow(arg.Text(1))
	case Selector("arc58_toggleEscrowLock(string)(uint64,bool)"):
		state.ToggleEscrowLock(arg.Text(1))
	case Selector("arc58_getEscrows(string[])(uint64,bool)[]"):
		state.GetEscrows(state.Names(1))
	case Selector("mbr(string,uint64,string,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64)"):
		costs(arg.Text(1), arg.Number(2), arg.Text(3), arg.Number(4))
	case Selector("balance(uint64[])uint64[]"):
		arg.Return(balances(arg.Numbers(1)))
	default:
		state.Common(selector)
	}
	return true
}

// kind is 1 for a plugin that anybody may call.
func kind(i uint64) uint64 { return state.Number1(arg.Flag(i)) }

func create(text bytes, akita uint64, controlled address, admin address, domain bytes, escrows uint64, revocation uint64, nickname bytes, referrer address) {
	Assert(app.CallerID != 0, "an application creates it")
	Assert(admin != controlled, "the administrator is not the account")
	state.Create(text, akita, controlled, admin, domain, escrows, revocation, nickname, referrer)
	state.Touch()
}

func update(text bytes) {
	Assert(state.ByAdmin() || txn.Sender == dao.Home(state.Factory), "administrator or factory")
	state.Version = text
}

// held passes on an asset that the wallet has.
func held(coin uint64) uint64 {
	state.CheckAdmin()
	Assert(ExtractUint64(balances("\x00\x01"+Itob(coin)), 2) > 0, "holds the asset")
	return coin
}

func newEscrow(name bytes) {
	state.CheckAdmin()
	Assert(!common.Exists(state.Escrow+name), "no such escrow")
	Assert(name != "", "name of the escrow")
	arg.Return(Itob(state.NewEscrow(name, Zero())))
}

// costs are the deposits for boxes with these names and numbers of methods and
// groups.
func costs(escrow bytes, methods uint64, name bytes, groups uint64) {
	home := state.EscrowCost(escrow)
	arg.Return(Itob(state.PluginCost(escrow, methods)) + Itob(state.NamedCost(name)) + Itob(home) + Itob(state.Cost(state.AllowanceCost, len(escrow))) +
		Itob(state.ExecutionCost(groups)) + Itob(state.Cost(state.DomainCost, len(name))) + Encode(common.Exists(state.Escrow+escrow)) + Itob(global.MinBalance+162_100+home))
}

type Staking interface {
	GetEscrowInfo(who address, coin uint64) Stake
}

// Stake is what an account has in the staking contract.
type Stake struct {
	Hard uint64
	Lock uint64
}

// balances are what the wallet has of each asset, and what the account that it
// controls has staked. Asset 0 is Algo.
func balances(assets bytes) bytes {
	all := assets[:2]
	// Of a list that the compiler knows, it finds the count only in this form.
	for i := range Btoi(assets[:2]) {
		coin := ExtractUint64(assets, 2+i*8)
		amount := 0
		if coin == 0 {
			has, funded := AccountParam(app.Address, AcctBalance)
			Assert(funded, "account funded")
			amount = has
		} else if owned, joined := Holding(app.Address, coin, AssetBalance); joined {
			amount = owned
		}
		stake := Staking{ApplicationID: dao.Listed(state.Akita, dao.Apps, 0), Fee: 0}.GetEscrowInfo(state.Controlled, coin)
		all += Itob(amount + stake.Hard + stake.Lock)
	}
	return all
}

//tealgo:clear
func Clear() bool { return true }
