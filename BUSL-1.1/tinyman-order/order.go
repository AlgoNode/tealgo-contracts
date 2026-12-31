// SPDX-License-Identifier: BUSL-1.1
// Derived from the Tinyman Order Protocol Contracts, (c) 2025 TM Distributed
// Development Ltd.
// Licensor: TM Distributed Development Ltd. License: Business Source License
// 1.1, see the file LICENSE beside this one. Non-production use only. On
// 2027-06-01 it changes to the GNU General Public License v2.0 or later.
// Source: contracts/order/order_approval.tl and order_clear_state.tl,
// github.com/tinymanorg/tinyman-order-protocol at 0963647486bb05b77f371decddf6397a823e74e7.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package order is the order application of the Tinyman order protocol. Each
// user has one, 15 are on mainnet. It holds what the user wants to exchange. A
// trigger order can be filled by anybody who pays the price, in part if the
// user allows it. A recurring order swaps an amount again and again through the
// Tinyman router, called by an account that the registry endorses. A caller
// names a method by its name, not by a selector.
//
//tealgo:app global=16,16 extra=3
package order

import "tealgo/ledger"
import "tealgo/tx"

const (
	result = "\x15\x1f\x7c\x75"

	// thisVersion grows by one with each new program.
	thisVersion = 5

	maxUint64 = 18_446_744_073_709_551_615
)

// The first bytes of two events whose data is the user, the number of the order
// and its box: trigger_order(address,uint64,…) with eleven and
// recurring_order(address,uint64,…) with twelve uint64.
const (
	triggerEvent   = "\x13\x7a\x03\xc3"
	recurringEvent = "\x6f\x8b\xfc\x9f"
)

var (
	ErrAction     = errors.New("wrong action")
	ErrCreated    = errors.New("already created")
	ErrMethod     = errors.New("no such method")
	ErrWidth      = errors.New("argument has another width")
	ErrUser       = errors.New("only the user")
	ErrVerify     = errors.New("verify_update must follow")
	ErrPostUpdate = errors.New("post_update must follow")
	ErrVersion    = errors.New("application has this version")
	ErrOrder      = errors.New("order exists")
	ErrNoOrder    = errors.New("no such order")
	ErrAmount     = errors.New("amount is zero")
	ErrTarget     = errors.New("target amount is zero")
	ErrSame       = errors.New("the two assets are the same")
	ErrOptedIn    = errors.New("has not opted in to the target")
	ErrCollect    = errors.New("collect first")
	ErrMutex      = errors.New("another execution has not ended")
	ErrDistance   = errors.New("end is too close")
	ErrFill       = errors.New("more than what is left")
	ErrWhole      = errors.New("order must be filled at once")
	ErrExpired    = errors.New("order has expired")
	ErrPair       = errors.New("start and end do not match")
	ErrType       = errors.New("other type of transaction")
	ErrReceiver   = errors.New("sent to somebody else")
	ErrAsset      = errors.New("other asset")
	ErrReceived   = errors.New("other amount")
	ErrTooLittle  = errors.New("received too little")
	ErrFee        = errors.New("fee is zero")
	ErrNothing    = errors.New("nothing to collect")
	ErrTimes      = errors.New("no recurrence")
	ErrInterval   = errors.New("interval in minutes, at least one")
	ErrRange      = errors.New("least amount above the most")
	ErrFirst      = errors.New("must be the first transaction")
	ErrCaller     = errors.New("called by an application")
	ErrEndorsed   = errors.New("sender is not endorsed")
	ErrEarly      = errors.New("too early")
	ErrRoute      = errors.New("route has other ends")
	ErrOutside    = errors.New("received amount is not in the range")
)

var userAddress = Global[address]("user_address")
var registryAppID = Global[uint64]("registry_app_id")
var registryAppAccountAddress = Global[address]("registry_app_account_address")
var vaultAppID = Global[uint64]("vault_app_id")
var routerAppID = Global[uint64]("router_app_id")
var orderCount = Global[uint64]("order_count")
var executeTriggerMutex = Global[uint64]("execute_trigger_mutex_key")
var version = Global[uint64]("version")

type TriggerOrder struct {
	AssetID               uint64
	Amount                uint64
	TargetAssetID         uint64
	TargetAmount          uint64
	FilledAmount          uint64
	CollectedTargetAmount uint64
	IsPartialAllowed      uint64
	FeeRate               uint64
	CreationTimestamp     uint64
	ExpirationTimestamp   uint64
}

type RecurringOrder struct {
	AssetID               uint64
	Amount                uint64 // for each time
	TargetAssetID         uint64
	CollectedTargetAmount uint64
	MinTargetAmount       uint64
	MaxTargetAmount       uint64
	RemainingRecurrences  uint64
	Interval              uint64
	FeeRate               uint64
	LastFillTimestamp     uint64
	CreationTimestamp     uint64
}

var triggers = BoxMap[uint64, TriggerOrder]("o")
var recurrings = BoxMap[uint64, RecurringOrder]("r")

// Events have the names of the original.
type create_application struct {
	User          address
	RegistryAppID uint64
	VaultAppID    uint64
}

type update_application struct {
	User    address
	Version uint64
}

type post_update struct{ Version uint64 }

type put_trigger_order struct{ OrderID uint64 }

type cancel_trigger_order struct{ OrderID uint64 }

type start_execute_trigger_order struct {
	User     address
	OrderID  uint64
	Executor address
}

type end_execute_trigger_order struct {
	User           address
	OrderID        uint64
	Executor       address
	FillAmount     uint64
	ReceivedAmount uint64
}

type collect struct {
	OrderID               uint64
	CollectedTargetAmount uint64
}

type put_recurring_order struct{ OrderID uint64 }

type cancel_recurring_order struct{ OrderID uint64 }

type execute_recurring_order struct {
	User           address
	OrderID        uint64
	Filler         address
	Amount         uint64
	ReceivedAmount uint64
}

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication(number(1))
	case "update_application":
		Assert(txn.OnCompletion == tx.ActionUpdateApplication, ErrAction)
		updateApplication(number(1))
	case "post_update":
		called()
		postUpdate()
	case "asset_opt_in":
		called()
		assetOptIn(sized(1, 64))
	case "put_trigger_order":
		called()
		putTriggerOrder(number(1), number(2), number(3), number(4), number(5), number(6))
	case "cancel_trigger_order":
		called()
		cancelTriggerOrder(number(1))
	case "start_execute_trigger_order":
		called()
		startExecuteTriggerOrder(number(1), number(2), number(3))
	case "end_execute_trigger_order":
		called()
		endExecuteTriggerOrder(number(1), number(2), number(3))
	case "put_recurring_order":
		called()
		putRecurringOrder(number(1), number(2), number(3), number(4), number(5), number(6), number(7))
	case "cancel_recurring_order":
		called()
		cancelRecurringOrder(number(1))
	case "execute_recurring_order":
		called()
		executeRecurringOrder(number(1), sized(2, 64), sized(3, 256), number(4))
	case "collect":
		called()
		collectAmount(number(1), sized(2, 1))
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func called() { Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func sized(i, size uint64) bytes {
	b := txn.ApplicationArgs[i]
	Assert(len(b) == size, ErrWidth)
	return b
}

// onlyUser returns the user, who has to be the sender.
func onlyUser() address {
	user := userAddress
	Assert(txn.Sender == user, ErrUser)
	return user
}

func createApplication(registry uint64) {
	userAddress = txn.Sender
	registryAppID = registry
	if receiver, ok := AppParam(registry, AppAddress); ok {
		registryAppAccountAddress = receiver
	} else {
		GPut("registry_app_account_address", 0) // as the original
	}
	vault := registered(registry, "vault_app_id")
	vaultAppID = vault
	routerAppID = registered(registry, "router_app_id")
	version = thisVersion
	Emit(create_application{User: txn.Sender, RegistryAppID: registry, VaultAppID: vault})
}

// registered is a number of the registry, or zero.
func registered(registry uint64, key bytes) uint64 {
	n, _ := OtherGlobal[uint64](registry, key)
	return n
}

// updateApplication wants two calls behind it: the registry checks the program,
// and the new program ends the update.
func updateApplication(next uint64) {
	_ = onlyUser()
	verify := txn.GroupIndex + 1
	Assert(Group(verify).ApplicationID == registryAppID, ErrVerify)
	Assert(Group(verify).ApplicationArgs[0] == "verify_update", ErrVerify)
	Assert(Group(verify).ApplicationArgs[1] == Itob(next), ErrVerify)
	post := txn.GroupIndex + 2
	Assert(Group(post).ApplicationID == app.ID, ErrPostUpdate)
	Assert(Group(post).ApplicationArgs[0] == "post_update", ErrPostUpdate)
	Emit(update_application{User: txn.Sender, Version: next})
}

func postUpdate() {
	_ = onlyUser()
	Assert(thisVersion > version, ErrVersion)
	registry := registryAppID
	vaultAppID = registered(registry, "vault_app_id")
	routerAppID = registered(registry, "router_app_id")
	version = thisVersion
	Emit(post_update{Version: thisVersion})
}

// assetOptIn does not ask for the deposits.
func assetOptIn(tokens bytes) {
	_ = onlyUser()
	for i := range 8 {
		token := part(tokens, i)
		if token != 0 {
			if _, ok := Holding(app.Address, token, AssetBalance); !ok {
				transfer(token, 0, app.Address)
			}
		}
	}
}

func putTriggerOrder(token, amount, target, targetAmount, partial, duration uint64) {
	user := onlyUser()
	id := orderCount.GetOr(0)
	Assert(triggers.Create(id), ErrOrder)
	Assert(amount > 0, ErrAmount)
	Assert(targetAmount > 0, ErrTarget)
	Assert(token != target, ErrSame)
	var expiration uint64 = maxUint64
	if duration != 0 {
		expiration = global.LatestTimestamp + duration
	}
	optedIn(target)
	checkReceived(token, amount)
	rate := feeRate()

	triggers.Part(id).AssetID = token
	triggers.Part(id).Amount = amount
	triggers.Part(id).TargetAssetID = target
	triggers.Part(id).TargetAmount = targetAmount
	triggers.Part(id).FilledAmount = 0
	triggers.Part(id).CollectedTargetAmount = 0
	triggers.Part(id).IsPartialAllowed = partial
	triggers.Part(id).FeeRate = rate
	triggers.Part(id).CreationTimestamp = global.LatestTimestamp
	triggers.Part(id).ExpirationTimestamp = expiration
	orderCount = id + 1

	data := Itob(id) + Encode(triggers[id])
	tellRegistry("put_trigger_order", user, data)
	Log(triggerEvent + AddressBytes(user) + data)
	Emit(put_trigger_order{OrderID: id})
}

// cancelTriggerOrder returns what is not filled. What was paid for the rest must
// be collected before.
func cancelTriggerOrder(id uint64) {
	user := onlyUser()
	order := triggers[id]
	left := order.Amount - order.FilledAmount
	Assert(order.CollectedTargetAmount == 0, ErrCollect)
	transfer(order.AssetID, left, user)

	tellRegistry("cancel_trigger_order", user, Itob(id))
	Log(triggerEvent + AddressBytes(user) + Itob(id) + Encode(order))
	Emit(cancel_trigger_order{OrderID: id})
	delete(triggers, id)
}

// checkPair compares the other end of an execution with the arguments here.
func checkPair(at uint64, method bytes, id, fill, distance uint64) {
	Assert(Group(at).Sender == txn.Sender, ErrPair)
	Assert(Group(at).TypeEnum == tx.KindApplicationCall, ErrPair)
	Assert(Group(at).OnCompletion == tx.ActionNoOp, ErrPair)
	Assert(Group(at).ApplicationID == app.ID, ErrPair)
	Assert(Group(at).ApplicationArgs[0] == method, ErrPair)
	Assert(Group(at).ApplicationArgs[1] == Itob(id), ErrPair)
	Assert(Group(at).ApplicationArgs[2] == Itob(fill), ErrPair)
	Assert(Group(at).ApplicationArgs[3] == Itob(distance), ErrPair)
}

// startExecuteTriggerOrder lends the amount to the sender, who can do anything
// with it until the call of end_execute_trigger_order in the same group.
func startExecuteTriggerOrder(id, fill, distance uint64) {
	order := triggers[id]
	Assert(executeTriggerMutex.GetOr(0) == 0, ErrMutex)
	executeTriggerMutex = 1
	Assert(distance >= 2, ErrDistance)
	order.checkFill(fill)
	Assert(global.LatestTimestamp <= order.ExpirationTimestamp, ErrExpired)
	checkPair(txn.GroupIndex+distance, "end_execute_trigger_order", id, fill, distance)

	transfer(order.AssetID, fill, txn.Sender)
	Emit(start_execute_trigger_order{User: userAddress, OrderID: id, Executor: txn.Sender})
}

func (o TriggerOrder) checkFill(fill uint64) {
	left := o.Amount - o.FilledAmount
	if o.IsPartialAllowed != 0 {
		Assert(fill <= left, ErrFill)
	} else {
		Assert(fill == left, ErrWhole)
	}
}

// endExecuteTriggerOrder wants the price for the filled part in the transfer
// before the call.
func endExecuteTriggerOrder(id, fill, distance uint64) {
	order := triggers[id]
	user := userAddress
	executeTriggerMutex = 0
	checkPair(txn.GroupIndex-distance, "start_execute_trigger_order", id, fill, distance)

	least := order.TargetAmount
	if order.IsPartialAllowed != 0 {
		least = minimumAmount(order.Amount, order.TargetAmount, fill)
	}
	received := receivedTarget(order.TargetAssetID, least)
	order.checkFill(fill)
	order.FilledAmount += fill
	triggers.Part(id).FilledAmount = order.FilledAmount

	fee := feeAmount(received, order.FeeRate)
	order.CollectedTargetAmount += received - fee
	triggers.Part(id).CollectedTargetAmount = order.CollectedTargetAmount

	data := Itob(id) + Encode(order)
	tellRegistry("update_trigger_order", user, data)
	Log(triggerEvent + AddressBytes(user) + data)
	Emit(end_execute_trigger_order{User: user, OrderID: id, Executor: txn.Sender, FillAmount: fill, ReceivedAmount: received})

	transfer(order.TargetAssetID, fee, registryAppAccountAddress)
	canReceive := holds(user, order.TargetAssetID)
	if order.Amount == order.FilledAmount && canReceive {
		transfer(order.TargetAssetID, order.CollectedTargetAmount, user)
		delete(triggers, id)
	}
}

// collectAmount pays out what an order has received so far.
func collectAmount(id uint64, kind bytes) {
	user := onlyUser()
	var target, amount uint64
	switch kind {
	case "o":
		order := triggers[id]
		target, amount = order.TargetAssetID, order.CollectedTargetAmount
		order.CollectedTargetAmount = 0
		triggers.Part(id).CollectedTargetAmount = 0
		Log(triggerEvent + AddressBytes(user) + Itob(id) + Encode(order))
		if order.Amount == order.FilledAmount {
			delete(triggers, id)
		}
	case "r":
		order := recurrings[id]
		target, amount = order.TargetAssetID, order.CollectedTargetAmount
		order.CollectedTargetAmount = 0
		recurrings.Part(id).CollectedTargetAmount = 0
		Log(recurringEvent + AddressBytes(user) + Itob(id) + Encode(order))
		if order.RemainingRecurrences == 0 {
			delete(recurrings, id)
		}
	default:
		return // the original approves any other kind
	}
	Assert(amount != 0, ErrNothing)
	transfer(target, amount, user)
	Emit(collect{OrderID: id, CollectedTargetAmount: amount})
}

func putRecurringOrder(token, amount, target, least, most, times, interval uint64) {
	user := onlyUser()
	id := orderCount.GetOr(0)
	Assert(recurrings.Create(id), ErrOrder)
	Assert(amount > 0, ErrAmount)
	Assert(token != target, ErrSame)
	Assert(times > 0, ErrTimes)
	Assert(interval >= ledger.Minute, ErrInterval)
	Assert(interval%ledger.Minute == 0, ErrInterval)
	if most == 0 {
		most = maxUint64
	}
	Assert(least <= most, ErrRange)
	optedIn(target)
	checkReceived(token, amount*times)
	rate := feeRate()

	recurrings.Part(id).AssetID = token
	recurrings.Part(id).Amount = amount
	recurrings.Part(id).TargetAssetID = target
	recurrings.Part(id).CollectedTargetAmount = 0
	recurrings.Part(id).MinTargetAmount = least
	recurrings.Part(id).MaxTargetAmount = most
	recurrings.Part(id).RemainingRecurrences = times
	recurrings.Part(id).Interval = interval
	recurrings.Part(id).FeeRate = rate
	recurrings.Part(id).LastFillTimestamp = 0
	recurrings.Part(id).CreationTimestamp = global.LatestTimestamp
	orderCount = id + 1

	data := Itob(id) + Encode(recurrings[id])
	tellRegistry("put_recurring_order", user, data)
	Log(recurringEvent + AddressBytes(user) + data)
	Emit(put_recurring_order{OrderID: id})
}

func cancelRecurringOrder(id uint64) {
	user := onlyUser()
	order := recurrings[id]
	Assert(order.CollectedTargetAmount == 0, ErrCollect)
	transfer(order.AssetID, order.Amount*order.RemainingRecurrences, user)

	tellRegistry("cancel_recurring_order", user, Itob(id))
	Log(recurringEvent + AddressBytes(user) + Itob(id) + Encode(order))
	Emit(cancel_recurring_order{OrderID: id})
	delete(recurrings, id)
}

// executeRecurringOrder swaps once. The sender chooses the route.
func executeRecurringOrder(id uint64, route, pools bytes, swaps uint64) {
	order := recurrings[id]
	user := userAddress
	Assert(txn.GroupIndex == 0, ErrFirst)
	Assert(app.CallerID == 0, ErrCaller)
	endorsed, _ := OtherLocal[uint64](registryAppID, txn.Sender, "is_endorsed")
	Assert(endorsed != 0, ErrEndorsed)
	Assert(global.LatestTimestamp >= order.LastFillTimestamp+order.Interval, ErrEarly)
	Assert(part(route, 0) == order.AssetID, ErrRoute)
	Assert(part(route, swaps) == order.TargetAssetID, ErrRoute)

	received := swap(order.Amount, order.MinTargetAmount, route, pools, swaps)
	Assert(received >= order.MinTargetAmount && received <= order.MaxTargetAmount, ErrOutside)
	fee := feeAmount(received, order.FeeRate)

	order.RemainingRecurrences--
	recurrings.Part(id).RemainingRecurrences = order.RemainingRecurrences
	order.LastFillTimestamp = global.LatestTimestamp
	recurrings.Part(id).LastFillTimestamp = order.LastFillTimestamp
	order.CollectedTargetAmount += received - fee
	recurrings.Part(id).CollectedTargetAmount = order.CollectedTargetAmount

	data := Itob(id) + Encode(order)
	tellRegistry("update_recurring_order", user, data)
	Log(recurringEvent + AddressBytes(user) + data)
	Emit(execute_recurring_order{User: user, OrderID: id, Filler: txn.Sender, Amount: order.Amount, ReceivedAmount: received})

	transfer(order.TargetAssetID, fee, registryAppAccountAddress)
	canReceive := holds(user, order.TargetAssetID)
	if order.RemainingRecurrences == 0 && canReceive {
		transfer(order.TargetAssetID, order.CollectedTargetAmount, user)
		delete(recurrings, id)
	}
}

// swap sends the amount to the router and returns what came back, measured by
// the balance.
func swap(amount, least uint64, route, pools bytes, swaps uint64) uint64 {
	router, _ := AppParam(routerAppID, AppAddress)
	from, to := part(route, 0), part(route, swaps)
	before := available(to)
	if from == 0 {
		InnerBegin(pay)
		InnerSet(Receiver, router)
		InnerSet(Amount, amount)
		InnerFee(0)
	} else {
		InnerBegin(axfer)
		InnerSet(AssetReceiver, router)
		InnerSet(AssetAmount, amount)
		InnerSet(XferAsset, from)
		InnerFee(0)
	}
	InnerNext(appl)
	InnerFee(0)
	InnerSet(ApplicationID, routerAppID)
	InnerAppend(ApplicationArgs, "swap")
	InnerAppend(ApplicationArgs, Itob(amount))
	InnerAppend(ApplicationArgs, Itob(least))
	InnerAppend(ApplicationArgs, route)
	InnerAppend(ApplicationArgs, pools)
	InnerAppend(ApplicationArgs, Itob(swaps))
	InnerSubmit()
	return available(to) - before
}

// available is what the application can spend of Algo or of an asset.
func available(token uint64) uint64 {
	if token == 0 {
		return Balance(app.Address) - MinBalance(app.Address)
	}
	held, _ := Holding(app.Address, token, AssetBalance)
	return held
}

// minimumAmount is the price of a part, rounded down twice.
func minimumAmount(amount, targetAmount, fill uint64) uint64 {
	rate := Big(targetAmount) * Big(maxUint64) / Big(amount)
	return Narrow[uint64](Big(fill) * rate / Big(maxUint64))
}

// feeAmount counts the rate in parts of 10,000. The fee must not be zero.
func feeAmount(received, rate uint64) uint64 {
	fee := Narrow[uint64](Big(received) * Big(rate) / Big(10_000))
	Assert(fee != 0, ErrFee)
	return fee
}

// feeRate is lower for a user with enough voting power.
func feeRate() uint64 {
	power := votingPower(userAddress)
	registry := registryAppID
	if power > registered(registry, "governor_fee_rate_power_threshold") {
		return registered(registry, "governor_order_fee_rate")
	}
	return registered(registry, "order_fee_rate")
}

func votingPower(user address) uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: vaultAppID, ApplicationArgs: []bytes{"get_tiny_power_of", AddressBytes(user)}, Fee: 0})
	return ExtractUint64(InnerField(0, LastLog), 4)
}

// tellRegistry lets the registry log an event.
func tellRegistry(event bytes, user address, data bytes) {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApplicationID: registryAppID, ApplicationArgs: []bytes{"emit_event", event, AddressBytes(user), data}})
}

func optedIn(token uint64) {
	if token != 0 {
		_, ok := Holding(app.Address, token, AssetBalance)
		Assert(ok, ErrOptedIn)
	}
}

// holds is true for Algo and for an asset that the account can receive.
func holds(who address, token uint64) bool {
	if token == 0 {
		return true
	}
	_, ok := Holding(who, token, AssetBalance)
	return ok
}

// checkReceived compares the transfer before the call.
func checkReceived(token, amount uint64) {
	at := txn.GroupIndex - 1
	if token == 0 {
		Assert(Group(at).TypeEnum == tx.KindPayment, ErrType)
		Assert(Group(at).Receiver == app.Address, ErrReceiver)
		Assert(Group(at).Amount == amount, ErrReceived)
	} else {
		Assert(Group(at).TypeEnum == tx.KindAssetTransfer, ErrType)
		Assert(Group(at).AssetReceiver == app.Address, ErrReceiver)
		Assert(Group(at).XferAsset == token, ErrAsset)
		Assert(Group(at).AssetAmount == amount, ErrReceived)
	}
}

// receivedTarget returns the amount of the transfer before the call.
func receivedTarget(token, least uint64) uint64 {
	at := txn.GroupIndex - 1
	if token == 0 {
		Assert(Group(at).TypeEnum == tx.KindPayment, ErrType)
		Assert(Group(at).Receiver == app.Address, ErrReceiver)
		Assert(Group(at).Amount >= least, ErrTooLittle)
		return Group(at).Amount
	}
	Assert(Group(at).TypeEnum == tx.KindAssetTransfer, ErrType)
	Assert(Group(at).AssetReceiver == app.Address, ErrReceiver)
	Assert(Group(at).XferAsset == token, ErrAsset)
	Assert(Group(at).AssetAmount >= least, ErrTooLittle)
	return Group(at).AssetAmount
}

// part is a number of a list of uint64.
func part(list bytes, i uint64) uint64 { return ExtractUint64(list, i*8) }

// transfer sends Algo or an asset.
func transfer(token, amount uint64, receiver address) {
	if token == 0 {
		itxn.Submit(itxn.Payment{Receiver: receiver, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Receiver: receiver, Amount: amount, Asset: token, Fee: 0})
	}
}
