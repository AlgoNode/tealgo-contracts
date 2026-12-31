// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/factory.algo.ts,
// github.com/akita-protocol/akita-sc at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package accountfactory2 is the AbstractedAccountFactory of Akita in its
// second deployed revision, REVISION=2. It creates smart wallets, and can
// install plugins and opt in to assets for them. What both revisions share is
// in lib/factory. The manual router keeps the order of checks of the original
// program.
//
//tealgo:app global=8,56 extra=1
package accountfactory2

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/factory"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/tx"

// The escrow of the DAO that gets the fees: a (string,uint64) with its name in
// the wallet of the DAO and its application.
var escrow = Global[bytes]("akita_escrow")

// The box of a plugin with an empty name and no methods, and a byte of a box.
const (
	pluginCost = 38_900
	perByte    = 400
)

const (
	badPayment  = "ERR:IPAY"
	badReceiver = "ERR:IPMR"
	badAmount   = "ERR:IPMA"
	noEscrow    = "ERR:NESC"
	otherEscrow = "ERR:WESC"
)

type Wallet interface {
	Create(version string, dao uint64, controlled address, admin address, domain string, escrows uint64, revocation uint64, nickname string, referrer address, salt [32]byte)
	SetBio(bio string)
	Arc58_rekeyTo(to address, flash bool)
	Arc58_changeAdmin(admin address)
}

//tealgo:router
//tealgo:wire create NoOp create(uint64,(string,uint64),string,uint64,uint64,string)void
//tealgo:wire call UpdateApplication update(string)void
//tealgo:wire call NoOp updateRevocation(uint64)void
//tealgo:wire call NoOp newAccount(pay,address,address,string,address,byte[32],string,uint64,uint64[],(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)[])uint64
//tealgo:wire call NoOp cost()uint64
//tealgo:wire call NoOp updateWallet(uint64)void
//tealgo:wire call NoOp opUp()void
//tealgo:wire call NoOp initBoxedContract(string,uint64)void
//tealgo:wire call NoOp loadBoxedContract(uint64,byte[])void
//tealgo:wire call NoOp deleteBoxedContract()void
//tealgo:wire call NoOp optIn(pay,uint64)void
//tealgo:wire call NoOp optInCost(uint64)uint64
//tealgo:wire call NoOp updateAkitaDAOEscrow((string,uint64))void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
func Approve() bool {
	selector := txn.ApplicationArgs[0]
	if selector == Selector("update(string)void") {
		Assert(txn.OnCompletion == tx.ActionUpdateApplication && txn.ApplicationID != 0, "action")
		factory.Update(arg.Text(1))
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(selector == Selector("create(uint64,(string,uint64),string,uint64,uint64,string)void"), "unknown method")
		create(arg.Number(1), arg.Escrow(2), arg.Text(3), arg.Number(4), arg.Number(5), arg.Text(6))
		return true
	}
	switch selector {
	case Selector("newAccount(pay,address,address,string,address,byte[32],string,uint64,uint64[],(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)[])uint64"):
		arg.Return(Itob(newAccount(arg.Payment(1), arg.Address(1), arg.Address(2), arg.Text(3), arg.Address(4), arg.Address(5), arg.Text(6), arg.Number(7), arg.Numbers(8), txn.ApplicationArgs[9])))
	case Selector("optIn(pay,uint64)void"):
		optIn(arg.Payment(1), arg.Number(1))
	case Selector("optInCost(uint64)uint64"):
		coin := arg.Number(1)
		arg.Return(Itob(factory.JoinCost(dao.OptIns(factory.Akita, dao.Home(holder()), coin))))
	case Selector("updateAkitaDAOEscrow((string,uint64))void"):
		updateAkitaDAOEscrow(arg.Escrow(1))
	default:
		factory.Basic(selector)
	}
	return true
}

func create(akita uint64, to bytes, version bytes, escrows uint64, revocation uint64, domain bytes) {
	factory.Akita = akita
	escrow = to
	factory.Create(version, escrows, revocation, domain)
}

// holder is the application of the escrow.
func holder() uint64 { return ExtractUint64(escrow, 2) }

// newAccount creates a wallet, for its own account or for one that the caller
// has rekeyed to the factory before.
func newAccount(payment uint64, controlled address, admin address, nickname bytes, referrer address, salt address, bio bytes, extra uint64, assets bytes, plugins bytes) uint64 {
	boxes := deposits(plugins)
	fee := factory.Fee()
	cost := factory.WalletCost() + fee
	joins := ExtractUint16(assets, 0)
	joinCost := global.AssetOptInMinBalance * joins
	left, reward := fee, 0
	if fee != 0 {
		left, reward = factory.Refer(fee)
	}
	common.Check(Group(payment).Receiver == app.Address, badPayment)
	common.Check(Group(payment).Amount == cost+reward+extra+joinCost+boxes, badPayment)

	size := factory.Size()
	first, rest := factory.First(4096), factory.Rest(size)
	// The factory is the administrator until it is done.
	setup := len(bio) > 0 || ExtractUint16(plugins, 0) > 0 || joins > 0
	owner := admin
	if setup {
		owner = app.Address
	}
	Wallet{
		GlobalNumByteSlice:   30,
		GlobalNumUint:        12,
		OnCompletion:         tx.ActionNoOp,
		ExtraProgramPages:    3,
		ClearStateProgram:    factory.Clear,
		ApprovalProgramPages: []bytes{first, rest},
		Fee:                  0,
	}.Create(AsString(factory.ChildVersion), factory.Akita, controlled, owner, AsString(factory.Domain), factory.Escrows, factory.Revocation, AsString(nickname), referrer, Decode[[32]byte](AddressBytes(salt)))
	id := InnerField(0, CreatedApplicationID)
	home := dao.Home(id)
	outside := controlled != Zero()
	funds := extra
	if !outside {
		funds += joinCost
	}
	factory.Send(home, global.MinBalance+factory.HomeCost+boxes+funds)
	if outside && joinCost > 0 {
		factory.Send(controlled, joinCost)
	}
	if len(bio) > 0 {
		Wallet{ApplicationID: id, Fee: 0}.SetBio(AsString(bio))
	}
	install(id, plugins)

	who := home
	if outside {
		who = controlled
	}
	if joins > 0 {
		if !outside {
			Wallet{ApplicationID: id, Fee: 0}.Arc58_rekeyTo(app.Address, false)
		}
		for i := range joins {
			// The last one gives the account to the wallet.
			next := Zero()
			if i == joins-1 {
				next = home
			}
			itxn.Submit(itxn.AssetTransfer{RekeyTo: next, Amount: 0, Asset: ExtractUint64(assets, 2+i*8), Receiver: who, Sender: who, Fee: 0})
		}
	} else if outside {
		itxn.Submit(itxn.Payment{RekeyTo: home, Amount: 0, Receiver: controlled, Sender: controlled, Fee: 0})
	}
	if setup {
		Wallet{ApplicationID: id, Fee: 0}.Arc58_changeAdmin(admin)
	}
	if left > 0 {
		factory.Send(dao.Home(holder()), left)
	}
	return id
}

// The places in a plugin to install, which has a fixed part of 63 bytes before
// the name of its escrow and its methods.
const (
	fixed      = 63
	nameAt     = 40
	methodsAt  = 60
	methodSize = 12
)

// deposits checks the places in a list of plugins, and returns what their boxes
// cost.
func deposits(plugins bytes) uint64 {
	all := plugins[2:]
	count := ExtractUint16(plugins, 0)
	next := count * 2
	cost := 0
	for i := range count {
		Assert(ExtractUint16(all, i*2) == next, "place of a plugin")
		plugin := all[next:]
		Assert(ExtractUint16(plugin, nameAt) == fixed, "place of the name")
		name := ExtractUint16(plugin, fixed)
		Assert(ExtractUint16(plugin, methodsAt) == fixed+2+name, "place of the methods")
		methods := ExtractUint16(plugin, fixed+2+name)
		next += fixed + 4 + name + methods*methodSize
		cost += pluginCost + perByte*(20*methods+name)
	}
	Assert(next == len(all), "length of the plugins")
	return cost
}

// install adds the plugins to a wallet, one call for each.
func install(id uint64, plugins bytes) {
	at := 2 + 2*ExtractUint16(plugins, 0)
	for at < len(plugins) {
		plugin := plugins[at:]
		list := fixed + 2 + ExtractUint16(plugin, fixed)
		end := list + 2 + methodSize*ExtractUint16(plugin, list)
		// The application and the caller, and after two flags the kind of delegation,
		// the last valid time and the cooldown.
		itxn.Submit(itxn.ApplicationCall{ApplicationID: id, Fee: 0,
			ApplicationArgs: []bytes{Selector("arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"),
				plugin[:8], plugin[8:40], plugin[fixed:list], flag(plugin, 336), plugin[43:44], plugin[44:52], plugin[52:60], plugin[list:end],
				flag(plugin, 496), flag(plugin, 497), flag(plugin, 498), flag(plugin, 499), flag(plugin, 500)}})
		at += end
	}
}

// flag is a bit of a plugin as an argument.
func flag(plugin bytes, bit uint64) bytes { return Encode(GetBit(plugin, bit) != 0) }

// optIn opts in to an asset, and with a named escrow also the escrow and all
// that share its revenue.
func optIn(payment uint64, coin uint64) {
	to := dao.Home(holder())
	others := dao.OptIns(factory.Akita, to, coin)
	common.Check(Group(payment).Receiver == app.Address, badReceiver)
	common.Check(Group(payment).Amount == factory.JoinCost(others), badAmount)
	factory.Join(coin)
	name := escrow[12:]
	if others > 0 && len(name) > 0 {
		follow(coin, name, to)
	}
}

// follow lets the escrow and all that share opt in through the revenue manager.
// The wallet of the DAO lends it the escrow in the same group.
func follow(coin uint64, name bytes, to address) {
	bank := dao.Wallet(factory.Akita)
	manager := dao.Listed(factory.Akita, dao.Plugins, 1)
	known := inner.Ask(bank, Selector("arc58_getEscrows(string[])(uint64,address,bool)[]"), inner.One(name))
	Assert(ExtractUint16(known, 0)*41+2 == len(known), "length of the result")
	id := ExtractUint64(known, 2)
	common.Check(id != 0, noEscrow)
	common.Check(id == holder(), otherEscrow)

	// Anybody may call the plugin, with its first method and no allowances.
	itxn.Submit(
		itxn.ApplicationCall{ApplicationID: bank,
			ApplicationArgs: []bytes{Selector("arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"),
				Itob(manager), Itob(1), arg.Counted(name), "\x00\x01" + Itob(0), "\x00\x00"}, Fee: 0},
		itxn.Payment{Receiver: to, Amount: dao.OptIns(factory.Akita, to, coin) * global.AssetOptInMinBalance, Fee: 0},
		itxn.ApplicationCall{ApplicationID: manager,
			ApplicationArgs: []bytes{Selector("optIn(uint64,bool,uint64[],pay)void"), Itob(bank), Encode(true), "\x00\x01" + Itob(coin)}, Fee: 0},
		itxn.ApplicationCall{ApplicationID: bank, ApplicationArgs: []bytes{Selector("arc58_verifyAuthAddress()void")}, Fee: 0},
	)
}

func updateAkitaDAOEscrow(to bytes) {
	factory.ByDAO()
	escrow = to
}

//tealgo:clear version-only
func Clear() {}
