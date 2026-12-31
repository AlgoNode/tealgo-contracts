// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/plugins/subscriptions/contract.algo.ts,
// github.com/akita-protocol/akita-sc at e3d62ae942f15ee9446154f20007688966767ddc.
// Changed on 2026-12-27: rewritten in TealGo.

// Package subscriptionsplugin is the SubscriptionsPlugin of Akita. A wallet
// lends it an account, and the plugin offers services and subscribes to them
// for that account in the subscriptions contract. Every method takes the wallet
// and whether to give the account back. The manual router keeps the order of
// checks of the original program.
//
//tealgo:app global=1,1 extra=1
package subscriptionsplugin

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/dao"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/wallet"
import "tealgo/tx"

var version = Global[bytes]("version")

// akita is the application of the DAO.
var akita = Global[uint64]("akita_dao")

// The box with the description of the next service.
const description bytes = "d"

const (
	maxDescription = 3151
	chunk          = 2017 // what one call can bring
	blockCost      = 15_700
)

var (
	badLength      = errors.Logged("BDLN", "wrong length")
	badOrder       = errors.Logged("ICOR", "wrong order of calls")
	noDescription  = errors.Logged("DNIT", "no description")
	noSubscription = errors.Logged("UDNE", "no such subscription")
	noFunding      = errors.Logged("CTRG", "nothing to pay in")
	notDAO         = errors.Logged("NDAO", "not the DAO")
)

// Key is a subscription of an account.
type Key struct {
	Address address
	ID      uint64
}

type Subscriptions interface {
	OptInCost(coin uint64) uint64
	OptIn(payment pay, coin uint64)
	GetServiceList(who address) uint64
	NewServiceCost(coin uint64) uint64
	UpdateServiceTitle(id uint64, title string)
	SetServiceDescription(id uint64, offset uint64, data bytes)
	PauseService(id uint64)
	ShutdownService(id uint64)
	Block(payment pay, who address)
	Unblock(who address)
	NewSubscriptionCost(recipient address, coin uint64, id uint64) uint64
	Subscribe(payment pay, recipient address, amount uint64, interval uint64, id uint64) uint64
	SubscribeAsa(payment pay, transfer axfer, recipient address, amount uint64, interval uint64, id uint64) uint64
	TriggerPayment(key Key)
	Deposit(payment pay, id uint64)
	DepositAsa(transfer axfer, id uint64)
	StreakCheck(key Key)
}

//tealgo:router
//tealgo:wire create NoOp create(uint64,string)void
//tealgo:wire call NoOp optIn(uint64,bool,uint64)void
//tealgo:wire call NoOp initDescription(uint64,uint64)void
//tealgo:wire call NoOp loadDescription(uint64,uint64,byte[])void
//tealgo:wire call NoOp newService(uint64,bool,uint64,uint64,uint64,uint64,uint64,address,string,byte[36],uint8,byte[3])uint64
//tealgo:wire call NoOp updateServiceTitle(uint64,bool,uint64,string)void
//tealgo:wire call NoOp setServiceDescription(uint64,bool,uint64,uint64,byte[])void
//tealgo:wire call NoOp pauseService(uint64,bool,uint64)void
//tealgo:wire call NoOp shutdownService(uint64,bool,uint64)void
//tealgo:wire call NoOp block(uint64,bool,address)void
//tealgo:wire call NoOp unblock(uint64,bool,address)void
//tealgo:wire call NoOp subscribe(uint64,bool,uint64,address,uint64,uint64,uint64,byte[][])void
//tealgo:wire call NoOp triggerPayment(uint64,bool,address,uint64,byte[][])void
//tealgo:wire call NoOp fundTriggerPayment(uint64,bool,uint64)void
//tealgo:wire call NoOp streakCheck(uint64,bool,(address,uint64))void
//tealgo:wire call NoOp setPasses(uint64,bool,uint64,address[])void
//tealgo:wire call NoOp updateAkitaDAO(uint64)void
//tealgo:wire call NoOp opUp()void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint64,string)void"), "unknown method")
		create(arg.Number(1), arg.Text(2))
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("optIn(uint64,bool,uint64)void"):
		optIn(arg.Number(1), arg.Flag(2), arg.Number(3))
	case Selector("initDescription(uint64,uint64)void"):
		_ = arg.Word(1)
		initDescription(arg.Number(2))
	case Selector("loadDescription(uint64,uint64,byte[])void"):
		_ = arg.Word(1)
		loadDescription(arg.Number(2), arg.Text(3))
	case Selector("newService(uint64,bool,uint64,uint64,uint64,uint64,uint64,address,string,byte[36],uint8,byte[3])uint64"):
		id, back := arg.Number(1), arg.Flag(2)
		every, coin, amount, passes, guard := arg.Word(3), arg.Word(4), arg.Word(5), arg.Word(6), arg.Word(7)
		to, title, banner, message, color := arg.Fixed(8, 32), arg.Whole(9), arg.Fixed(10, 36), arg.Fixed(11, 1), arg.Fixed(12, 3)
		arg.Return(Itob(newService(id, back, coin, every+coin+amount+passes+guard+to, title, banner, message, color)))
	case Selector("updateServiceTitle(uint64,bool,uint64,string)void"):
		updateServiceTitle(arg.Number(1), arg.Flag(2), arg.Number(3), arg.Text(4))
	case Selector("setServiceDescription(uint64,bool,uint64,uint64,byte[])void"):
		setServiceDescription(arg.Number(1), arg.Flag(2), arg.Number(3), arg.Number(4), arg.Text(5))
	case Selector("pauseService(uint64,bool,uint64)void"):
		pauseService(arg.Number(1), arg.Flag(2), arg.Number(3))
	case Selector("shutdownService(uint64,bool,uint64)void"):
		shutdownService(arg.Number(1), arg.Flag(2), arg.Number(3))
	case Selector("block(uint64,bool,address)void"):
		block(arg.Number(1), arg.Flag(2), arg.Address(3))
	case Selector("unblock(uint64,bool,address)void"):
		unblock(arg.Number(1), arg.Flag(2), arg.Address(3))
	case Selector("subscribe(uint64,bool,uint64,address,uint64,uint64,uint64,byte[][])void"):
		subscribe(arg.Number(1), arg.Flag(2), arg.Number(3), arg.Address(4), arg.Number(5), arg.Number(6), arg.Number(7), arg.Texts(8))
	case Selector("triggerPayment(uint64,bool,address,uint64,byte[][])void"):
		triggerPayment(arg.Number(1), arg.Flag(2), arg.Address(3), arg.Number(4), arg.Texts(5))
	case Selector("fundTriggerPayment(uint64,bool,uint64)void"):
		fundTriggerPayment(arg.Number(1), arg.Flag(2), arg.Number(3))
	case Selector("streakCheck(uint64,bool,(address,uint64))void"):
		streakCheck(arg.Number(1), arg.Flag(2), arg.Fixed(3, 40))
	case Selector("setPasses(uint64,bool,uint64,address[])void"):
		setPasses(arg.Number(1), arg.Flag(2), arg.Number(3), arg.Addresses(4))
	case Selector("updateAkitaDAO(uint64)void"):
		updateAkitaDAO(arg.Number(1))
	case Selector("opUp()void"):
	default:
		panic("unknown method")
	}
	return true
}

func create(id uint64, text bytes) {
	version = text
	akita = id
}

func updateAkitaDAO(id uint64) {
	Assert(txn.Sender == dao.Home(dao.Wallet(akita)), notDAO)
	akita = id
}

// spending is the account that the wallet has lent.
func spending(id uint64) address { return dao.Stored(id, wallet.Spending) }

// subscriptions and gate are two contracts that the DAO knows.
func subscriptions() uint64 { return dao.Listed(akita, dao.Apps, 4) }
func gate() uint64          { return dao.Listed(akita, dao.Apps, 5) }

// optIn opts the subscriptions contract in to an asset, and with it the escrow
// of the DAO and all that share its revenue.
func optIn(id uint64, back bool, coin uint64) {
	who, to := spending(id), subscriptions()
	cost := Subscriptions{ApplicationID: to, Sender: who, Fee: 0}.OptInCost(coin)
	Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.OptIn(
		itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: cost, Fee: 0}, coin)
}

func initDescription(size uint64) {
	Assert(size <= maxDescription, badLength)
	if _, exists := BoxLen(description); exists {
		BoxResize(description, size)
	} else {
		_ = BoxCreate(description, size)
	}
}

// loadDescription wants all chunks right behind the call of initDescription.
func loadDescription(offset uint64, data bytes) {
	Assert(offset+len(data) <= maxDescription, badLength)
	call := Group(txn.GroupIndex - offset/chunk - 1)
	Assert(call.TypeEnum == tx.KindApplicationCall, badOrder)
	Assert(call.ApplicationID == app.ID, badOrder)
	Assert(call.NumAppArgs == 3, badOrder)
	Assert(call.OnCompletion == tx.ActionNoOp, badOrder)
	Assert(call.ApplicationArgs[0] == Selector("initDescription(uint64,uint64)void"), badOrder)
	Assert(call.Sender == txn.Sender, badOrder)
	_, exists := BoxLen(description)
	Assert(exists, noDescription)
	BoxReplace(description, offset, data)
}

// newService creates a service, describes it and activates it. The description
// is loaded right before this call. numbers are the interval, asset, amount,
// passes and gate, and the account that is paid. It returns the ID.
func newService(id uint64, back bool, coin bytes, numbers bytes, title bytes, banner bytes, message bytes, color bytes) uint64 {
	who := spending(id)
	at := txn.GroupIndex - 1
	Assert(txn.GroupIndex > 2, badOrder)
	call := Group(at)
	Assert(call.TypeEnum == tx.KindApplicationCall, badOrder)
	Assert(call.ApplicationID == app.ID, badOrder)
	Assert(call.NumAppArgs == 4, badOrder)
	Assert(call.OnCompletion == tx.ActionNoOp, badOrder)
	Assert(call.ApplicationArgs[0] == Selector("loadDescription(uint64,uint64,byte[])void"), badOrder)

	to := subscriptions()
	service := max(Subscriptions{ApplicationID: to, Sender: who, Fee: 0}.GetServiceList(who), 1)
	cost := Subscriptions{ApplicationID: to, Sender: who, Fee: 0}.NewServiceCost(Btoi(coin))
	InnerBegin(pay)
	InnerSet(Sender, who)
	InnerSet(Receiver, dao.Home(to))
	InnerSet(Amount, cost)
	InnerFee(0)
	InnerNext(appl)
	InnerSet(ApplicationID, to)
	InnerSet(Sender, who)
	InnerAppend(ApplicationArgs, Selector("newService(pay,uint64,uint64,uint64,uint64,uint64,address,string,byte[36],uint8,byte[3])uint64"))
	for i := range 5 {
		InnerAppend(ApplicationArgs, Extract(numbers, i*8, 8))
	}
	InnerAppend(ApplicationArgs, numbers[40:])
	InnerAppend(ApplicationArgs, title)
	InnerAppend(ApplicationArgs, banner)
	InnerAppend(ApplicationArgs, message)
	InnerAppend(ApplicationArgs, color)
	InnerFee(0)
	size, exists := BoxLen(description)
	Assert(exists, "no description")
	InnerNext(appl)
	InnerSet(ApplicationID, to)
	InnerSet(Sender, who)
	InnerAppend(ApplicationArgs, Selector("setServiceDescription(uint64,uint64,byte[])void"))
	InnerAppend(ApplicationArgs, Itob(service))
	InnerAppend(ApplicationArgs, Itob(0))
	InnerAppend(ApplicationArgs, arg.Counted(BoxExtract(description, 0, min(size, chunk))))
	InnerFee(0)
	if size > chunk {
		InnerNext(appl)
		InnerSet(ApplicationID, to)
		InnerSet(Sender, who)
		InnerAppend(ApplicationArgs, Selector("setServiceDescription(uint64,uint64,byte[])void"))
		InnerAppend(ApplicationArgs, Itob(service))
		InnerAppend(ApplicationArgs, Itob(chunk))
		InnerAppend(ApplicationArgs, arg.Counted(BoxExtract(description, chunk, size-chunk)))
		InnerFee(0)
	}
	InnerNext(appl)
	InnerSet(ApplicationID, to)
	InnerSet(Sender, who)
	InnerAppend(ApplicationArgs, Selector("activateService()void"))
	InnerFee(0)
	InnerSubmit()
	return Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.GetServiceList(who) - 1
}

func updateServiceTitle(id uint64, back bool, service uint64, title bytes) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.UpdateServiceTitle(service, AsString(title))
}

func setServiceDescription(id uint64, back bool, service uint64, offset uint64, data bytes) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.SetServiceDescription(service, offset, data)
}

func pauseService(id uint64, back bool, service uint64) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.PauseService(service)
}

func shutdownService(id uint64, back bool, service uint64) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.ShutdownService(service)
}

func block(id uint64, back bool, whom address) {
	who, to := spending(id), subscriptions()
	Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.Block(
		itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: blockCost, Fee: 0}, whom)
}

func unblock(id uint64, back bool, whom address) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.Unblock(whom)
}

func streakCheck(id uint64, back bool, key bytes) {
	who := spending(id)
	Subscriptions{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.StreakCheck(Decode[Key](key))
}

func setPasses(id uint64, back bool, service uint64, whom bytes) {
	who := spending(id)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: subscriptions(), Sender: who, RekeyTo: wallet.Back(back, id),
		ApplicationArgs: []bytes{Selector("setPasses(uint64,address[])void"), Itob(service), whom}, Fee: 0})
}

// ask calls a method of the subscriptions contract that returns a record.
func ask(to uint64, who address, method bytes, key bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: to, Sender: who, ApplicationArgs: []bytes{method, key}, Fee: 0})
	return inner.Answer(InnerField(0, LastLog))
}

// getSubscription returns a subscription, of which these are the places.
func getSubscription(to uint64, who address, key bytes) bytes {
	result := ask(to, who, Selector("getSubscription((address,uint64))(bool,address,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"), key)
	Assert(len(result) == 105, "length of a subscription")
	return result
}

const (
	started     = 41
	price       = 49
	interval    = 57
	paidIn      = 65
	gateID      = 73
	lastPayment = 81
	escrowed    = 97
)

// serviceGate asks for the gate of a service, which has a title and a
// description at its end.
func serviceGate(to uint64, who address, recipient address, service uint64) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: to, Sender: who,
		ApplicationArgs: []bytes{Selector("getService(address,uint64)(uint8,uint64,uint64,uint64,uint64,uint64,address,string,string,byte[36],uint8,byte[3])"),
			AddressBytes(recipient), Itob(service)}, Fee: 0})
	result := inner.Answer(InnerField(0, LastLog))
	title, text := ExtractUint16(result, 73), ExtractUint16(result, 75)
	Assert(title == 117, "place of the title")
	next := title + 2 + ExtractUint16(result[title:], 0)
	Assert(text == next, "place of the description")
	Assert(next+2+ExtractUint16(result[text:], 0) == len(result), "length of a service")
	return result[33:41]
}

// subscribe subscribes to a service for Algo or an asset. args are for the gate
// of the service, if it has one.
func subscribe(id uint64, back bool, coin uint64, recipient address, amount uint64, every uint64, service uint64, args bytes) {
	home := dao.Home(id)
	controlled, _ := OtherGlobalRaw(id, "controlled_address")
	lent, _ := OtherGlobalRaw(id, wallet.Spending)
	referrer, _ := OtherGlobalRaw(id, "referrer")
	accounts := AddressBytes(home) + CellBytes(controlled) + CellBytes(lent) + CellBytes(referrer)
	origin, who := accounts[32:64], AsAddress(accounts[64:96])
	to := subscriptions()
	cost := Subscriptions{ApplicationID: to, Sender: who, Fee: 0}.NewSubscriptionCost(recipient, coin, service)
	if ExtractUint16(args, 0) == 0 {
		if coin == 0 {
			_ = Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.Subscribe(
				itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: amount + cost, Fee: 0},
				recipient, amount, every, service)
		} else {
			_ = Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.SubscribeAsa(
				itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: cost, Fee: 0},
				itxn.AssetTransfer{Sender: who, Receiver: dao.Home(to), Asset: coin, Amount: amount, Fee: 0},
				recipient, amount, every, service)
		}
		return
	}
	// The gate is called in the same group.
	guard := gate()
	key := serviceGate(to, who, recipient, service)
	logged := ""
	if coin == 0 {
		itxn.Submit(
			itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: amount + cost, Fee: 0},
			itxn.ApplicationCall{ApplicationID: guard, Sender: who,
				ApplicationArgs: []bytes{Selector("mustCheck(address,uint64,byte[][])void"), origin, key, args}, Fee: 0},
			itxn.ApplicationCall{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id),
				ApplicationArgs: []bytes{Selector("gatedSubscribe(pay,appl,address,uint64,uint64,uint64)uint64"), AddressBytes(recipient),
					Itob(amount), Itob(every), Itob(service)}, Fee: 0},
		)
		logged = InnerField(2, LastLog)
	} else {
		itxn.Submit(
			itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: cost, Fee: 0},
			itxn.AssetTransfer{Sender: who, Receiver: dao.Home(to), Amount: amount, Asset: coin, Fee: 0},
			itxn.ApplicationCall{ApplicationID: guard, Sender: who,
				ApplicationArgs: []bytes{Selector("mustCheck(address,uint64,byte[][])void"), origin, key, args}, Fee: 0},
			itxn.ApplicationCall{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id),
				ApplicationArgs: []bytes{Selector("gatedSubscribeAsa(pay,axfer,appl,address,uint64,uint64,uint64)uint64"),
					AddressBytes(recipient), Itob(amount), Itob(every), Itob(service)}, Fee: 0},
		)
		logged = InnerField(3, LastLog)
	}
	Assert(len(inner.Answer(logged)) == 8, "result is a uint64")
}

// triggerPayment makes a payment that is due, for anybody. A gate looks at the
// account that the wallet of the subscriber controls, if there is a wallet.
func triggerPayment(id uint64, back bool, subscriber address, subscription uint64, args bytes) {
	lent, _ := OtherGlobalRaw(id, wallet.Spending)
	to := subscriptions()
	key := AddressBytes(subscriber) + Itob(subscription)
	if ExtractUint16(args, 0) == 0 {
		Subscriptions{ApplicationID: to, Sender: AsAddress(CellBytes(lent)), RekeyTo: wallet.Back(back, id), Fee: 0}.TriggerPayment(Decode[Key](key))
		return
	}
	guard := gate()
	origin, found := AddressBytes(subscriber), true
	if home := dao.WalletOf(akita, subscriber); home != 0 {
		controlled, stored := OtherGlobalRaw(home, "controlled_address")
		if found = stored; stored {
			origin = CellBytes(controlled)
		}
	}
	who := AsAddress(CellBytes(lent))
	known := getSubscription(to, who, key)
	Assert(found, "the wallet has an account")
	itxn.Submit(
		itxn.ApplicationCall{ApplicationID: guard, Sender: who,
			ApplicationArgs: []bytes{Selector("mustCheck(address,uint64,byte[][])void"), origin, Extract(known, gateID, 8), args}, Fee: 0},
		itxn.ApplicationCall{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id),
			ApplicationArgs: []bytes{Selector("gatedTriggerPayment(appl,(address,uint64))void"), key}, Fee: 0},
	)
}

// fundTriggerPayment adds what is missing for the next payment of a
// subscription, once it is due.
func fundTriggerPayment(id uint64, back bool, subscription uint64) {
	who, to := spending(id), subscriptions()
	known := getSubscription(to, who, AddressBytes(who)+Itob(subscription))
	Assert(GetBit(known, 0) != 0, noSubscription)
	now := global.LatestTimestamp
	window := now - (now-ExtractUint64(known, started))%ExtractUint64(known, interval)
	Assert(ExtractUint64(known, lastPayment) < window, noFunding)
	missing := 0
	if ExtractUint64(known, price) > ExtractUint64(known, escrowed) {
		missing = ExtractUint64(known, price) - ExtractUint64(known, escrowed)
	}
	Assert(missing > 0, noFunding)
	coin := ExtractUint64(known, paidIn)
	if coin == 0 {
		Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.Deposit(
			itxn.Payment{Sender: who, Receiver: dao.Home(to), Amount: missing, Fee: 0}, subscription)
	} else {
		Subscriptions{ApplicationID: to, Sender: who, RekeyTo: wallet.Back(back, id), Fee: 0}.DepositAsa(
			itxn.AssetTransfer{Sender: who, Receiver: dao.Home(to), Asset: coin, Amount: missing, Fee: 0}, subscription)
	}
}

//tealgo:clear
func Clear() bool { return true }
