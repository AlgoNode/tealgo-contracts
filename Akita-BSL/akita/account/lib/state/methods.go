// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882 (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-27: rewritten in TealGo.

//tealgo:package
package state

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"

// Common runs the methods that both revisions have.
func Common(selector bytes) {
	switch selector {
	case Selector("register(string)void"):
		register(arg.Text(1))
	case Selector("setDomain(string)void"):
		Domain = ByAdminOnly(arg.Text(1))
	case Selector("setRevocationApp(uint64)void"):
		Revocation = Btoi(ByAdminOnly(arg.Word(1)))
	case Selector("setAkitaDAO(uint64)void"):
		Akita = Btoi(ByAdminOnly(arg.Word(1)))
	case Selector("setNickname(string)void"):
		Nickname = ByAdminOnly(arg.Text(1))
	case Selector("setBio(string)void"):
		Bio = ByAdminOnly(arg.Text(1))
	case Selector("arc58_changeAdmin(address)void"):
		Admin = AsAddress(ByAdminOnly(arg.Fixed(1, 32)))
		Touch()
	case Selector("arc58_pluginChangeAdmin(address)void"):
		pluginChangeAdmin(arg.Address(1))
	case Selector("arc58_verifyAuthAddress()void"):
		verifyAuthAddress()
	case Selector("arc58_rekeyTo(address,bool)void"):
		rekeyTo(arg.Address(1), arg.Flag(2))
	case Selector("arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"):
		addPlugin("", 1)
	case Selector("assignDomain(address,string)void"):
		assignDomain(arg.Address(1), arg.Text(2))
	case Selector("arc58_removePlugin(uint64,address,string)void"):
		removePlugin(arg.Number(1), arg.Address(2), arg.Text(3))
	case Selector("arc58_addNamedPlugin(string,uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"):
		addPlugin(arg.Text(1), 2)
	case Selector("arc58_removeNamedPlugin(string)void"):
		removeNamedPlugin(arg.Text(1))
	case Selector("arc58_reclaim(string,(uint64,uint64,bool)[])void"):
		reclaim(arg.Text(1), arg.Records(2, 17))
	case Selector("arc58_pluginReclaim(uint64,address,string,(uint64,uint64,bool)[])void"):
		pluginReclaim(arg.Number(1), arg.Address(2), arg.Text(3), arg.Records(4, 17))
	case Selector("arc58_optInEscrow(string,uint64[])void"):
		optInEscrow(arg.Text(1), arg.Numbers(2))
	case Selector("arc58_pluginOptInEscrow(uint64,address,string,uint64[],pay)void"):
		pluginOptInEscrow(arg.Number(1), arg.Address(2), arg.Text(3), arg.Numbers(4), arg.Payment(1))
	case Selector("arc58_addAllowances(string,(uint64,uint8,uint64,uint64,uint64,bool)[])void"):
		addAllowances(arg.Text(1), arg.Records(2, 34))
	case Selector("arc58_removeAllowances(string,uint64[])void"):
		removeAllowances(arg.Text(1), arg.Numbers(2))
	case Selector("arc58_addExecutionKey(byte[32],byte[32][],uint64,uint64)void"):
		addExecutionKey(arg.Fixed(1, 32), arg.Records(2, 32), arg.Word(3), arg.Word(4))
	case Selector("arc58_removeExecutionKey(byte[32])void"):
		removeExecutionKey(arg.Fixed(1, 32))
	case Selector("arc58_getAdmin()address"):
		arg.Return(AddressBytes(Admin))
	case Selector("arc58_getPlugins((uint64,address,string)[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"):
		getPlugins(txn.ApplicationArgs[1])
	case Selector("arc58_getNamedPlugins(string[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"):
		getNamedPlugins(Names(1))
	case Selector("arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]"):
		getAllowances(arg.Text(1), arg.Numbers(2))
	case Selector("arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]"):
		getExecutions(arg.Records(1, 32))
	case Selector("arc58_getDomainKeys(address[])string[]"):
		getDomainKeys(arg.Records(1, 32))
	default:
		panic("unknown method")
	}
}

// ByAdminOnly passes on what only the administrator may store.
func ByAdminOnly(value bytes) bytes {
	CheckAdmin()
	return value
}

type EscrowFactory interface {
	Register(payment pay, id uint64)
}

// register tells the escrow factory which account the wallet controls, or
// which escrow it has.
func register(name bytes) {
	id := 0
	if name != "" {
		CheckEscrow(name)
		id = ExtractUint64(common.Read(Escrow+name), 0)
		if common.Revision == 2 {
			Assert(id != 0, "the escrow has an application")
		}
	}
	escrows := Escrows
	EscrowFactory{ApplicationID: escrows, Fee: 0}.Register(itxn.Payment{Receiver: dao.Home(escrows), Amount: 12_100, Fee: 0}, id)
}

// pluginChangeAdmin is for a plugin with this right that has the account now.
func pluginChangeAdmin(admin address) {
	key := Current
	plugin := dao.Home(ExtractUint64(key, 0))
	common.Check(key[ExtractUint16(key, 40):][2:] == "", hasEscrow)
	common.Check(txn.Sender == plugin, notPlugin)
	auth, funded := AccountParam(Controlled, AcctAuthAddr)
	Assert(funded, "account exists")
	common.Check(auth == plugin, notInControl)
	box := Plugins + key
	common.Check(HasFlag(box, IsAdmin), notAdminPlugin)
	Admin = admin
	NoteUse(box)
	Changed()
}

// verifyAuthAddress wants the account back. A plugin call ends with it.
func verifyAuthAddress() {
	spending := Spending
	auth, funded := AccountParam(spending, AcctAuthAddr)
	Assert(funded, "account exists")
	own := app.Address
	if spending == Controlled && Controlled == app.Address {
		own = Zero()
	}
	common.Check(auth == own, otherAuth)
	Spending = Zero()
	Current = Itob(0) + AddressBytes(app.Address) + "\x00\x2a\x00\x00"
	Rekeyed = 0
}

// rekeyTo gives the account away, or only for the rest of the group.
func rekeyTo(to address, flash bool) {
	CheckAdmin()
	itxn.Submit(itxn.Payment{Note: "rekeying abstracted account", RekeyTo: to, Receiver: to, Sender: Controlled, Amount: 0, Fee: 0})
	if flash {
		CheckBack()
	}
	Used()
}

func CanCallNow(plugin uint64, kind uint64, who address, escrow bytes, method bytes) {
	arg.Return(Encode(CanCall(Key(plugin, Caller(kind, who), escrow), method)))
}

func LendNamed(name bytes, kind uint64, escrow bytes, offsets bytes, funds bytes) {
	Lend(Number(Named+name, 0), kind, escrow, offsets, funds)
}

// addPlugin takes its arguments from this one on.
func addPlugin(name bytes, i uint64) {
	AddPlugin(i == 2, name, arg.Number(i), arg.Address(i+1), arg.Text(i+2), arg.Flag(i+3), arg.Fixed(i+4, 1), arg.Word(i+5), arg.Word(i+6), arg.Records(i+7, 12), arg.Flag(i+8), arg.Flag(i+9), arg.Flag(i+10), arg.Flag(i+11), arg.Flag(i+12))
}

func assignDomain(who address, domain bytes) {
	common.Check(ByAdmin(), onlyAdminAdds)
	SetDomain(who, domain)
}

func removePlugin(plugin uint64, caller address, escrow bytes) {
	CheckRemover()
	key := Key(plugin, caller, escrow)
	CheckPlugin(key)
	_ = BoxDelete(Plugins + key)
	Touch()
}

func removeNamedPlugin(name bytes) {
	CheckRemover()
	box := Named + name
	common.Check(common.Exists(box), NoPlugin)
	key := common.Read(box)
	CheckPlugin(key)
	count := Count(Plugins+key, Methods)
	_ = BoxDelete(box)
	_ = BoxDelete(Plugins + key)
	Refund(NamedCost(name) + PluginCost(key[44:], count))
	Touch()
}

func ToggleEscrowLock(name bytes) {
	common.Check(ByAdmin(), Forbidden)
	CheckEscrow(name)
	BoxReplace(Escrow+name, LockAt(), Encode(!IsLocked(name)))
	Touch()
	arg.Return(common.Read(Escrow + name))
}

func reclaim(name bytes, list bytes) {
	common.Check(ByAdmin(), Forbidden)
	CheckEscrow(name)
	Reclaim(name, list, true)
}

func pluginReclaim(plugin uint64, caller address, name bytes, list bytes) {
	key := Key(plugin, caller, name)
	CheckPlugin(key)
	common.Check(HasFlag(Plugins+key, CanReclaim), Forbidden)
	CheckEscrow(name)
	CheckPluginCaller(plugin, caller)
	Reclaim(name, list, !IsLocked(name))
}

func optInEscrow(name bytes, assets bytes) {
	common.Check(ByAdmin(), Forbidden)
	CheckEscrow(name)
	CheckUnlocked(name)
	OptInEscrow(name, assets)
}

func pluginOptInEscrow(plugin uint64, caller address, name bytes, assets bytes, payment uint64) {
	CheckPlugin(Key(plugin, caller, name))
	CheckEscrow(name)
	CheckUnlocked(name)
	CheckPluginCaller(plugin, caller)
	common.Check(Group(payment).Receiver == Controlled, badPayment)
	common.Check(Group(payment).Amount == global.AssetOptInMinBalance*ExtractUint16(assets, 0), badPayment)
	OptInEscrow(name, assets)
}

// addAllowances takes a list of (uint64,uint8,uint64,uint64,uint64,bool) with
// an asset, the kind, the amount, the most that can add up, the interval and
// whether that is in rounds.
func addAllowances(name bytes, list bytes) {
	CheckAdmin()
	CheckEscrow(name)
	CheckUnlocked(name)
	count := ExtractUint16(list, 0)
	Deposit(Cost(AllowanceCost, len(name)) * count)
	for i := range count {
		one := Extract(list, 2+i*34, 34)
		kind, limit := uint64(one[8]), one[17:25]
		if common.Revision == 2 {
			CheckKind(kind, ExtractUint64(one, 25))
		}
		box := Allowances + AllowanceKey(name, ExtractUint64(one, 0))
		common.Check(!common.Exists(box), hasAllowance)
		rounds := GetBit(one, 264) != 0
		time := Itob(Now(rounds))
		used, called := Itob(0), time
		if common.Revision == 1 {
			called = used
		} else if kind == Drip {
			used = limit
		}
		BoxPut(box, one[8:9]+limit+one[9:17]+used+one[25:33]+called+time+Encode(rounds))
	}
	Touch()
}

func removeAllowances(name bytes, assets bytes) {
	common.Check(ByAdmin() || ByRevocation(), notRestricter)
	CheckEscrow(name)
	CheckUnlocked(name)
	count := ExtractUint16(assets, 0)
	Refund(Cost(AllowanceCost, len(name)) * count)
	for i := range count {
		key := AllowanceKey(name, ExtractUint64(assets, 2+i*8))
		CheckAllowance(key)
		_ = BoxDelete(Allowances + key)
	}
	Touch()
}

// addExecutionKey allows groups to use plugins without the administrator. More
// groups can follow for the same rounds.
func addExecutionKey(lease bytes, groups bytes, from bytes, until bytes) {
	CheckAdmin()
	box := Executions + lease
	count := ExtractUint16(groups, 0)
	if !common.Exists(box) {
		if common.Revision == 2 {
			Deposit(ExecutionCost(count))
		}
		common.Replace(box, "\x00\x12"+from+until+groups)
	} else {
		common.Check(BoxExtract(box, FirstValid, 8) == from, otherFirst)
		common.Check(BoxExtract(box, LastValid, 8) == until, otherLast)
		if common.Revision == 2 {
			Deposit(ExecutionCost(count) - ExecutionCost(0))
		}
		before := Count(box, Groups)
		if common.Revision == 1 {
			common.Replace(box, "\x00\x12"+from+until+Itob(before + count)[6:]+BoxExtract(box, Groups+2, before*32)+groups[2:])
			Touch()
			return
		}
		at := Groups + 2 + before*32
		BoxResize(box, at+count*32)
		BoxReplace(box, Groups, Itob(before + count)[6:])
		BoxReplace(box, at, groups[2:])
	}
	Touch()
}

func removeExecutionKey(lease bytes) {
	CheckExecution(lease)
	box := Executions + lease
	common.Check(ByAdmin() || Number(box, LastValid) < global.Round, onlyAdmin)
	RemoveExecution(lease, Count(box, Groups))
	Touch()
}

// boxOr is what a box has, or something else if there is none.
func boxOr(box bytes, empty bytes) bytes {
	data, there := BoxGet(box)
	if there {
		return data
	}
	return empty
}

// The values of boxes that are not there.
const (
	noPluginInfo    = "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x2c\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	noExecutionInfo = "\x00\x12\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
)

// getPlugins takes a list of (uint64,address,string).
func getPlugins(keys bytes) {
	all := keys[2:]
	count := ExtractUint16(keys, 0)
	places, found := "", ""
	if common.Revision == 1 { // looks at nothing but the places
		for i := range count {
			end := ExtractUint16(all, i*2+2)
			if i == count-1 {
				end = len(all)
			}
			places += Itob(count*2 + len(found))[6:]
			found += boxOr(Plugins+all[ExtractUint16(all, i*2):end], noPluginInfo)
		}
		arg.Return(keys[:2] + places + found)
		return
	}
	next := count * 2
	for i := range count {
		Assert(ExtractUint16(all, i*2) == next, "place of a key")
		key := all[next:]
		Assert(ExtractUint16(key, 40) == 42, "place of the escrow")
		next += 44 + ExtractUint16(key, 42)
	}
	Assert(next == len(all), "length of the keys")
	at := count * 2
	for at < len(all) {
		size := 44 + ExtractUint16(all, at+42)
		places += Itob(count*2 + len(found))[6:]
		found += boxOr(Plugins+Extract(all, at, size), noPluginInfo)
		at += size
	}
	arg.Return(keys[:2] + places + found)
}

// Names is a string[] argument. The first revision does not look at its form.
func Names(i uint64) bytes {
	if common.Revision == 1 {
		return txn.ApplicationArgs[i]
	}
	return arg.Texts(i)
}

func getNamedPlugins(names bytes) {
	count := ExtractUint16(names, 0)
	places, found := "", ""
	for i := range count {
		places += Itob(count*2 + len(found))[6:]
		info := noPluginInfo
		if key, named := BoxGet(Named + arg.TextOf(names, i)); named {
			info = boxOr(Plugins+key, noPluginInfo)
		}
		found += info
	}
	arg.Return(names[:2] + places + found)
}

func noEscrowInfo() bytes {
	if common.Revision == 1 {
		return Encode([9]byte{})
	}
	return Encode([41]byte{})
}

func GetEscrows(names bytes) {
	found := names[:2]
	for i := range ExtractUint16(names, 0) {
		found += boxOr(Escrow+arg.TextOf(names, i), noEscrowInfo())
	}
	arg.Return(found)
}

func getAllowances(name bytes, assets bytes) {
	found := assets[:2]
	for i := range ExtractUint16(assets, 0) {
		found += boxOr(Allowances+AllowanceKey(name, ExtractUint64(assets, 2+i*8)), Encode([50]byte{}))
	}
	arg.Return(found)
}

func getExecutions(leases bytes) {
	count := ExtractUint16(leases, 0)
	places, found := "", ""
	for i := range count {
		places += Itob(count*2 + len(found))[6:]
		found += boxOr(Executions+Extract(leases, 2+i*32, 32), noExecutionInfo)
	}
	arg.Return(leases[:2] + places + found)
}

func getDomainKeys(who bytes) {
	count := ExtractUint16(who, 0)
	places, found := "", ""
	for i := range count {
		places += Itob(count*2 + len(found))[6:]
		found += arg.Counted(boxOr(DomainBox(Extract(who, 2+i*32, 32)), ""))
	}
	arg.Return(who[:2] + places + found)
}
