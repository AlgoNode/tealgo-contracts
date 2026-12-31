// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/account/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882 (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-27, 2026-12-28 and 2026-12-29: rewritten in TealGo.

// Package state is the state of a smart wallet and what its methods share.
// The wallet controls an account, which is its own or one that is rekeyed to
// it. It lends the account, or an escrow, to a plugin for the rest of a group.
// A later call has to give it back.
//
//tealgo:package
package state

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/common"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/tx"

var Version = Global[bytes]("version")
var Akita = Global[uint64]("akita_dao")
var Admin = Global[address]("admin")
var Domain = Global[bytes]("domain")
var Controlled = Global[address]("controlled_address")
var Nickname = Global[bytes]("nickname")
var Avatar = Global[uint64]("avatar")
var Banner = Global[uint64]("banner")
var Bio = Global[bytes]("bio")
var Escrows = Global[uint64]("escrow_factory")
var Factory = Global[uint64]("factory_app")
var Revocation = Global[uint64]("revocation")
var Referrer = Global[address]("referrer")
var lastUse = Global[uint64]("last_user_interaction")
var lastChange = Global[uint64]("last_change")

// These hold while a plugin has the account: whose account it is, which plugin
// has it, and the place of the call that has lent it.
var Spending = Global[address]("spending_address")
var Current = Global[bytes]("current_plugin")
var Rekeyed = Global[uint64]("rekey_index")

// The first letters of the boxes.
const (
	Plugins    bytes = "p" // by the key of a plugin, see Key
	Named      bytes = "n" // the key of a plugin, by a name
	Escrow     bytes = "e" // by a name
	Allowances bytes = "a" // by an escrow and an asset
	Executions bytes = "x" // by a lease
	domains    bytes = "d" // the domain of a passkey, by its address
)

// The places in the box of a plugin. Behind them stands a list of methods.
const (
	delegation = 8
	lastValid  = 9
	cooldown   = 17
	flags      = 27
	lastCalled = 28
	Methods    = 44
)

// The bits of its flags.
const (
	IsAdmin    = 0
	useRounds  = 1
	useKey     = 2
	coverFees  = 3
	CanReclaim = 4
)

// A method of a plugin has a selector, a cooldown and the time of its last
// call.
const methodSize = 20

// Create stores what a new wallet starts with.
func Create(text bytes, akita uint64, controlled address, admin address, domain bytes, escrows uint64, revocation uint64, nickname bytes, referrer address) {
	Version = text
	Akita = akita
	Admin = admin
	Domain = domain
	if controlled == Zero() {
		controlled = app.Address
	}
	Controlled = controlled
	Escrows = escrows
	Spending = Zero()
	Revocation = revocation
	Nickname = nickname
	Factory = app.CallerID
	Referrer = referrer
}

// LockAt is the place of the lock in the box of an escrow. The first revision
// stores its application before it, the second one also its account.
func LockAt() uint64 {
	if common.Revision == 1 {
		return 8
	}
	return 40
}

// The places in the box of an allowance. The first byte is its kind.
const (
	most     = 1
	amount   = 9
	spent    = 17
	interval = 25
	last     = 33
	start    = 41
	byRounds = 392 // a bit
)

// The kinds of allowances: once, in every interval, or growing.
const (
	flat   = 1
	window = 2
	Drip   = 3
)

// The places in the box of an execution key. Its groups are the last.
const (
	FirstValid = 2
	LastValid  = 10
	Groups     = 18
)

// The deposits of the boxes without the text and lists in them.
const (
	pluginCost    = 38_900
	AllowanceCost = 27_700
	DomainCost    = 15_700
	perByte       = 400
)

const (
	onlyAdmin      = "ERR:ADMN"
	Forbidden      = "ERR:FORB"
	NoPlugin       = "ERR:NPLG"
	pluginExists   = "ERR:EPLG"
	noEscrow       = "ERR:NESC"
	escrowLocked   = "ERR:ESCL"
	NoExecution    = "ERR:NEXK"
	noAllowance    = "ERR:NALW"
	tooMuch        = "ERR:ALEX"
	expired        = "ERR:PEXP"
	coolsDown      = "ERR:PCLD"
	otherAuth      = "ERR:AUAM"
	noDelegation   = "ERR:ZADT"
	keyIsGlobal    = "ERR:UEKG"
	noDefault      = "ERR:ERSD"
	notBack        = "ERR:NRKB"
	notReady       = "ERR:EXNR"
	tooLate        = "ERR:EXXP"
	noGroup        = "ERR:NGRP"
	otherApp       = "ERR:CCOR"
	badAction      = "ERR:IOCN"
	noWallet       = "ERR:ISAG"
	otherWallet    = "ERR:ISVL"
	noOffset       = "ERR:MOFF"
	badSelector    = "ERR:IMSL"
	notAllowed     = "ERR:MCLD"
	notRemover     = "ERR:OARP"
	notRestricter  = "ERR:OARM"
	hasEscrow      = "ERR:APNE"
	notPlugin      = "ERR:SMAP"
	notInControl   = "ERR:PDCW"
	notAdminPlugin = "ERR:PDAP"
	onlyAdminAdds  = "ERR:OAAP"
	badPayment     = "ERR:IPAY"
	hasAllowance   = "ERR:EALW"
	otherFirst     = "ERR:EKFV"
	otherLast      = "ERR:EKLV"
)

// The first revision has too little for these.
func namedCost() uint64 {
	if common.Revision == 1 {
		return 18_900
	}
	return 20_500
}

func escrowCost() uint64 {
	if common.Revision == 1 {
		return 6_500
	}
	return 19_300
}

func executionCost() uint64 {
	if common.Revision == 1 {
		return 20_500
	}
	return 23_700
}

// Number is a uint64 in a box.
func Number(box bytes, at uint64) uint64 { return Btoi(BoxExtract(box, at, 8)) }

// Count is the length of a list in a box.
func Count(box bytes, at uint64) uint64 { return Btoi(BoxExtract(box, at, 2)) }

// Used notes that the user did something.
func Used() { lastUse = global.LatestTimestamp }

func Changed() { lastChange = global.LatestTimestamp }

func Touch() {
	Used()
	Changed()
}

// ByAdmin accepts the administrator, and passkeys of the domain of the wallet.
func ByAdmin() bool {
	if txn.Sender == Admin {
		return true
	}
	box := domains + AddressBytes(txn.Sender)
	if !common.Exists(box) {
		return false
	}
	return common.Read(box) == Domain
}

func ByRevocation() bool { return txn.Sender == dao.Home(Revocation) }

func CheckAdmin() { common.Check(ByAdmin(), onlyAdmin) }

func CheckRemover() { common.Check(ByAdmin() || ByRevocation(), notRemover) }

func CheckEscrow(name bytes) { common.Check(common.Exists(Escrow+name), noEscrow) }

func CheckUnlocked(name bytes) { common.Check(!IsLocked(name), escrowLocked) }

func IsLocked(name bytes) bool { return GetBit(common.Read(Escrow+name), LockAt()*8) != 0 }

func CheckPlugin(key bytes) { common.Check(common.Exists(Plugins+key), NoPlugin) }

func CheckExecution(lease bytes) { common.Check(common.Exists(Executions+lease), NoExecution) }

func CheckAllowance(key bytes) { common.Check(common.Exists(Allowances+key), noAllowance) }

// CheckPluginCaller wants the plugin or its caller, if not everybody may call.
func CheckPluginCaller(plugin uint64, caller address) {
	common.Check(txn.Sender == dao.Home(plugin) || txn.Sender == caller || caller == Zero(), Forbidden)
}

// Key is a (uint64,address,string): a plugin, who may call it, and the escrow
// that it gets.
func Key(plugin uint64, caller address, escrow bytes) bytes {
	return Itob(plugin) + AddressBytes(caller) + "\x00\x2a" + arg.Counted(escrow)
}

// AllowanceKey is a (string,uint64).
func AllowanceKey(escrow bytes, coin uint64) bytes {
	return "\x00\x0a" + Itob(coin) + arg.Counted(escrow)
}

// Deposit takes the deposit for a box from the account that the wallet
// controls, if that is not its own.
func Deposit(cost uint64) {
	if Controlled != app.Address {
		itxn.Submit(itxn.Payment{Amount: cost, Receiver: app.Address, Sender: Controlled, Fee: 0})
	}
}

// Refund gives a deposit back.
func Refund(cost uint64) {
	if Controlled != app.Address {
		itxn.Submit(itxn.Payment{Amount: cost, Receiver: Controlled, Fee: 0})
	}
}

// Cost is the deposit for a box with this many bytes of text or lists.
func Cost(base uint64, size uint64) uint64 { return base + perByte*size }

func PluginCost(escrow bytes, methods uint64) uint64 {
	return Cost(pluginCost, methods*methodSize+len(escrow))
}

func NamedCost(name bytes) uint64 { return Cost(namedCost(), len(name)) }

func EscrowCost(name bytes) uint64 { return Cost(escrowCost(), len(name)) }

func ExecutionCost(groups uint64) uint64 { return executionCost() + groups*32*perByte }

func CheckKind(kind uint64, every uint64) {
	Assert(kind >= 1 && kind <= 3, "kind of an allowance")
	Assert(kind == flat || every > 0, "interval of an allowance")
}

// NewEscrow notes an escrow, and lets the factory make one if there is no
// account for it. It returns the application of the new one.
func NewEscrow(name bytes, home address) uint64 {
	Deposit(EscrowCost(name))
	id := 0
	if home == Zero() {
		itxn.Submit(
			itxn.Payment{Sender: Controlled, Amount: 150_000 + global.MinBalance, Receiver: dao.Home(Escrows), Fee: 0},
			itxn.ApplicationCall{Sender: Controlled, ApplicationID: Escrows, ApplicationArgs: []bytes{Selector("new(pay)uint64")}, Fee: 0},
		)
		made := inner.Answer(InnerField(1, LastLog))
		Assert(len(made) == 8, "length of the result")
		id = Btoi(made)
		if common.Revision == 1 {
			BoxPut(Escrow+name, made+"\x00")
			return id
		}
		home = dao.Home(id)
	} else {
		auth, funded := AccountParam(home, AcctAuthAddr)
		Assert(funded, "account exists")
		common.Check(auth == app.Address, otherAuth)
	}
	BoxPut(Escrow+name, Itob(id)+AddressBytes(home)+"\x00")
	return id
}

// EscrowHome is the account of an escrow.
func EscrowHome(name bytes) address {
	escrow := common.Read(Escrow + name)
	if common.Revision == 1 {
		return dao.Home(ExtractUint64(escrow, 0))
	}
	return AsAddress(escrow[8:40])
}

// OptInEscrow sends the deposits to the escrow and opts it in to assets.
func OptInEscrow(name bytes, assets bytes) {
	home := EscrowHome(name)
	count := ExtractUint16(assets, 0)
	itxn.Submit(itxn.Payment{Receiver: home, Sender: Controlled, Amount: global.AssetOptInMinBalance * count, Fee: 0})
	for i := range count {
		itxn.Submit(itxn.AssetTransfer{Sender: home, Receiver: home, Amount: 0, Asset: ExtractUint64(assets, 2+i*8), Fee: 0})
	}
}

// Reclaim takes assets out of an escrow. The list has (uint64,uint64,bool) with
// an asset, an amount and whether to close it out.
func Reclaim(name bytes, list bytes, closes bool) {
	home := EscrowHome(name)
	for i := range ExtractUint16(list, 0) {
		one := Extract(list, 2+i*17, 17)
		coin, value := ExtractUint64(one, 0), ExtractUint64(one, 8)
		if coin == 0 {
			itxn.Submit(itxn.Payment{Amount: value, Receiver: Controlled, Sender: home, Fee: 0})
			continue
		}
		if closes && GetBit(one, 128) != 0 {
			itxn.Submit(itxn.AssetTransfer{Asset: coin, Amount: value, Receiver: Controlled, AssetCloseTo: Controlled, Sender: home, Fee: 0})
		} else {
			itxn.Submit(itxn.AssetTransfer{Asset: coin, Amount: value, Receiver: Controlled, Sender: home, Fee: 0})
		}
	}
}

// Caller is who has to call a plugin: 1 is anybody, 2 the administrator.
func Caller(kind uint64, who address) address {
	switch kind {
	case 1:
		return Zero()
	case 2:
		return app.Address
	}
	return who
}

// Now is the round or the time.
func Now(rounds bool) uint64 {
	if rounds {
		return global.Round
	}
	return global.LatestTimestamp
}

// isCooling is for revision 2, revision 1 asks it another way.
func isCooling(time uint64, called uint64, pause uint64) bool {
	if pause == 0 || called == 0 {
		return false
	}
	return time < called || time-called < pause
}

// CanCall says whether a plugin may be called with a method now.
func CanCall(key bytes, method bytes) bool {
	if !common.Exists(Plugins + key) {
		return false
	}
	plugin := common.Read(Plugins + key)
	set := plugin[flags : flags+1]
	if GetBit(set, useKey) != 0 {
		return false
	}
	count := ExtractUint16(plugin, Methods)
	allowed := count == 0
	for i := range count {
		if Extract(plugin, Methods+2+i*methodSize, 4) == method {
			allowed = true
			break
		}
	}
	time, called, pause := Now(GetBit(set, useRounds) != 0), ExtractUint64(plugin, lastCalled), ExtractUint64(plugin, cooldown)
	if common.Revision == 1 {
		return called >= time && time-called >= pause && allowed // true in the round or second of the last call only
	}
	return !isCooling(time, called, pause) && allowed
}

// givesBack says whether a member of the group gives the account back.
func givesBack(i uint64) bool {
	if Group(i).Sender == Controlled && Group(i).RekeyTo == app.Address {
		return true
	}
	return Group(i).TypeEnum == tx.KindApplicationCall && Group(i).ApplicationID == app.ID && Group(i).NumAppArgs == 1 && Group(i).OnCompletion == tx.ActionNoOp &&
		Group(i).ApplicationArgs[0] == Selector("arc58_verifyAuthAddress()void")
}

// CheckBack wants a later member of the group to give the account back.
func CheckBack() {
	back := false
	i := txn.GroupIndex + 1
	for i < global.GroupSize && !back {
		back = givesBack(i)
		i++
	}
	common.Check(back, notBack)
}

// useExecution wants this group among those of the execution key in the lease,
// and uses the key up.
func useExecution() {
	lease := txn.Lease
	CheckExecution(lease)
	box := Executions + lease
	common.Check(Number(box, FirstValid) <= global.Round, notReady)
	common.Check(Number(box, LastValid) >= global.Round, tooLate)
	found := false
	count := Count(box, Groups)
	for i := range count {
		if BoxExtract(box, Groups+2+i*32, 32) == global.GroupID {
			found = true
		}
	}
	common.Check(found, noGroup)
	RemoveExecution(lease, count)
}

func RemoveExecution(lease bytes, groups uint64) {
	_ = BoxDelete(Executions + lease)
	if common.Revision == 2 {
		Refund(ExecutionCost(groups))
	}
}

// checkPause wants the pause since the last call to be over.
func checkPause(time uint64, called uint64, pause uint64, reason bytes) {
	if common.Revision == 1 {
		common.Check(time-called >= pause, reason)
	} else if pause != 0 && called != 0 {
		common.Check(time >= called, reason)
		common.Check(time-called >= pause, reason)
	}
}

// checkGroup looks at the members of the group from here to the one that gives
// the account back. All calls between have to go to the plugin, with this
// wallet as the first argument and a method that it may use now. The offsets
// are the places of the methods in the box of the plugin.
func checkGroup(key bytes, header bytes, offsets bytes) {
	box := Plugins + key
	set := header[flags : flags+1]
	if GetBit(set, useKey) != 0 && !ByAdmin() {
		useExecution()
	}
	time := Now(GetBit(set, useRounds) != 0)
	called, pause := ExtractUint64(header, lastCalled), ExtractUint64(header, cooldown)
	common.Check(time <= ExtractUint64(header, lastValid), expired)
	checkPause(time, called, pause, coolsDown)
	used := 0
	i := txn.GroupIndex + 1
	for i < global.GroupSize && !givesBack(i) {
		if Group(i).TypeEnum == tx.KindApplicationCall {
			common.Check(Group(i).ApplicationID == ExtractUint64(key, 0), otherApp)
			common.Check(Group(i).OnCompletion == tx.ActionNoOp, badAction)
			common.Check(Group(i).NumAppArgs > 1, noWallet)
			common.Check(Btoi(Group(i).ApplicationArgs[1]) == app.ID, otherWallet)
			checkPause(time, called, pause, coolsDown)
			if ExtractUint16(header, Methods) > 0 {
				common.Check(used < ExtractUint16(offsets, 0), noOffset)
				checkMethod(box, Group(i).ApplicationArgs[0], ExtractUint64(offsets, 2+used*8), time)
			}
			BoxReplace(box, lastCalled, Itob(time))
			called = time
			used++
		}
		i++
	}
	common.Check(i < global.GroupSize, notBack)
}

// checkMethod wants the method at a place of the list, and notes its use.
func checkMethod(box bytes, selector bytes, offset uint64, time uint64) {
	common.Check(len(selector) == 4, badSelector)
	at := Methods + 2 + offset*methodSize
	method := BoxExtract(box, at, methodSize)
	pause := ExtractUint64(method, 4)
	common.Check(method[:4] == selector, notAllowed)
	checkPause(time, ExtractUint64(method, 12), pause, notAllowed)
	if pause > 0 {
		BoxReplace(box, at+12, Itob(time))
	}
}

// spend takes from an allowance.
func spend(box bytes, value uint64) {
	allowance, there := BoxGet(box)
	common.Check(there, noAllowance)
	kind, each := uint64(allowance[0]), ExtractUint64(allowance, interval)
	if common.Revision == 2 {
		CheckKind(kind, each)
	}
	time := Now(GetBit(allowance, byRounds) != 0)
	limit, before := ExtractUint64(allowance, amount), ExtractUint64(allowance, spent)
	since, called := ExtractUint64(allowance, start), ExtractUint64(allowance, last)
	after := 0
	if kind == Drip {
		if common.Revision == 1 || called != 0 {
			since = called
		}
		left := min((time-since)/each*limit+before, ExtractUint64(allowance, most))
		common.Check(left >= value, tooMuch)
		after = left - value
	} else if common.Revision == 1 && kind != flat && kind != window {
		BoxReplace(box, last, Itob(time)) // no kind that is known, no limit
		return
	} else if kind == window && time-(time-since)%each > called {
		common.Check(limit >= value, tooMuch)
		after = value
	} else {
		common.Check(limit-before >= value, tooMuch)
		after = before + value
	}
	BoxReplace(box, spent, Itob(after))
	BoxReplace(box, last, Itob(time))
}

// fund sends what the plugin asks for to the escrow, as far as the allowances
// go. The list has (uint64,uint64) with an asset and an amount.
func fund(name bytes, home address, list bytes) {
	escrow := arg.Counted(name)
	for at := 2; at < len(list); at += 16 {
		coin, value := ExtractUint64(list, at), ExtractUint64(list, at+8)
		spend(Allowances+"\x00\x0a"+Itob(coin)+escrow, value)
		if coin != 0 {
			itxn.Submit(itxn.AssetTransfer{Asset: coin, Amount: value, Receiver: home, Sender: Controlled, Fee: 0})
		} else {
			itxn.Submit(itxn.Payment{Amount: value, Receiver: home, Sender: Controlled, Fee: 0})
		}
	}
}

// Lend rekeys the account or an escrow to a plugin until the group gives it
// back.
func Lend(plugin uint64, kind uint64, escrow bytes, offsets bytes, funds bytes) {
	key := Key(plugin, Caller(kind, txn.Sender), escrow)
	if kind == 2 {
		CheckAdmin()
	}
	CheckPlugin(key)
	Current = key
	box := Plugins + key
	header := BoxExtract(box, 0, Methods+2)
	id := ExtractUint64(header, 0)
	if common.Revision == 2 && escrow != "" || id != 0 {
		home := Zero()
		if id != 0 {
			home = dao.Home(id)
		} else {
			home = EscrowHome(escrow)
		}
		Spending = home
		if common.Revision == 1 {
			home = EscrowHome(escrow)
		}
		fund(escrow, home, funds)
	} else {
		Spending = Controlled
	}
	checkGroup(key, header, offsets)

	if GetBit(header, flags*8+coverFees) != 0 {
		itxn.Submit(itxn.Payment{
			Sender:   Spending,
			Receiver: txn.Sender,
			Amount:   min(txn.Fee, 272*global.MinTxnFee), // 256 inner and 16 outer transactions
			RekeyTo:  dao.Home(plugin),
			Note:     "rekeying to plugin app & reimbursing caller",
			Fee:      0,
		})
	} else {
		itxn.Submit(itxn.Payment{
			Sender:   Spending,
			Receiver: Spending,
			RekeyTo:  dao.Home(plugin),
			Amount:   0,
			Note:     "rekeying to plugin app",
			Fee:      0,
		})
	}
	Rekeyed = txn.GroupIndex
	NoteUse(box)
}

// HasFlag says whether a plugin is there and has a flag.
func HasFlag(box bytes, flag uint64) bool {
	return common.Exists(box) && GetBit(BoxExtract(box, flags, 1), flag) != 0
}

// NoteUse counts the call of a plugin as one of the user, if it acts for him.
func NoteUse(box bytes) {
	if BoxExtract(box, delegation, 1) == "\x01" {
		Used()
	}
}

// AddPlugin allows a plugin, with a name or none. The settings are the flags of
// the box and whether the plugin gets the escrow for calls without one.
func AddPlugin(hasName bool, name bytes, plugin uint64, caller address, escrow bytes, admin bool, acts bytes, valid bytes, pause bytes, methods bytes, rounds bool, byKey bool, covers bool, reclaims bool, isDefault bool) {
	CheckAdmin()
	named := name != "" || common.Revision == 1 && hasName // revision 1 takes an empty name
	common.Check(!named || !common.Exists(Named+name), pluginExists)
	common.Check(acts != "\x01" || caller != Zero(), noDelegation)
	common.Check(!byKey || caller == Zero(), keyIsGlobal)
	asked := escrow
	if isDefault {
		common.Check(escrow != "", noDefault)
		asked = ""
	}
	key := Key(plugin, caller, asked)
	box := Plugins + key
	if common.Revision == 1 && named {
		common.Replace(Named+name, key) // and what the plugin had is lost
	} else {
		common.Check(!common.Exists(box), pluginExists)
	}
	count := ExtractUint16(methods, 0)
	list := methods[:2]
	for i := range count {
		list += Extract(methods, 2+i*12, 12) + Itob(0)
	}
	cost := PluginCost(asked, count)
	if named {
		cost += NamedCost(name)
	}
	Deposit(cost)

	id := 0
	if escrow != "" {
		if common.Exists(Escrow + escrow) {
			id = ExtractUint64(common.Read(Escrow+escrow), 0)
		} else {
			id = NewEscrow(escrow, Zero())
		}
	}
	if common.Revision == 2 {
		Assert(!isDefault || id != 0, "the escrow has an application")
	}
	set := SetBit(Encode(admin), useRounds, Number1(rounds))
	set = SetBit(set, useKey, Number1(byKey))
	set = SetBit(set, coverFees, Number1(covers))
	set = SetBit(set, CanReclaim, Number1(reclaims && escrow != ""))
	common.Replace(box, Itob(id)+acts+valid+pause+"\x00\x2c"+set+Itob(0)+Itob(Now(rounds))+list)
	if common.Revision == 2 && named {
		common.Replace(Named+name, key)
	}
	Touch()
}

// Number1 is a bool as a number.
func Number1(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// SetDomain gives a passkey a domain.
func SetDomain(who address, domain bytes) {
	Deposit(Cost(DomainCost, len(domain)))
	common.Replace(domains+AddressBytes(who), domain)
}

func DomainBox(who bytes) bytes { return domains + who }
