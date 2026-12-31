// SPDX-License-Identifier: BUSL-1.1
// Derived from the Tinyman Order Protocol Contracts, (c) 2025 TM Distributed
// Development Ltd.
// Licensor: TM Distributed Development Ltd. License: Business Source License
// 1.1, see the file LICENSE beside this one. Non-production use only. On
// 2027-06-01 it changes to the GNU General Public License v2.0 or later.
// Source: contracts/registry/registry_approval.tl and registry_clear_state.tl,
// github.com/tinymanorg/tinyman-order-protocol at a1fa5c34c11d1da4a8b26e656fa30d0d0670c40e.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package registry is the registry of the Tinyman order protocol, mainnet
// application 3019195131. Each user has an application of their own for orders.
// The registry knows them all and the programs they may have, sets their fees,
// receives these and logs the events of all orders in one place. A caller names
// a method by its name, not by a selector.
//
//tealgo:app global=16,16 local=8,8 extra=3
package registry

import "tealgo/tx"

var (
	ErrAction      = errors.New("wrong action")
	ErrCreated     = errors.New("already created")
	ErrMethod      = errors.New("no such method")
	ErrManager     = errors.New("only the manager")
	ErrProposed    = errors.New("only the proposed manager")
	ErrPostUpdate  = errors.New("post_update must follow")
	ErrPayment     = errors.New("not a payment")
	ErrReceiver    = errors.New("payment to somebody else")
	ErrDeposit     = errors.New("payment is too small")
	ErrOptedIn     = errors.New("has not opted in to the asset")
	ErrNothing     = errors.New("nothing to claim")
	ErrEndorsed    = errors.New("already endorsed")
	ErrNotEndorsed = errors.New("not endorsed")
	ErrEntry       = errors.New("user has an application")
	ErrSender      = errors.New("created by somebody else")
	ErrType        = errors.New("not an application call")
	ErrCreation    = errors.New("not the creation of an order application")
	ErrCaller      = errors.New("not the application of the user")
	ErrOld         = errors.New("application is too old for trigger orders")
	ErrEvent       = errors.New("no such event")
	ErrUpdate      = errors.New("no such update before the call")
	ErrPast        = errors.New("version is in the past")
	ErrProgram     = errors.New("not the approved program")
)

var vaultAppID = Global[uint64]("vault_app_id")
var routerAppID = Global[uint64]("router_app_id")
var orderFeeRate = Global[uint64]("order_fee_rate")
var governorOrderFeeRate = Global[uint64]("governor_order_fee_rate")
var governorFeeRatePowerThreshold = Global[uint64]("governor_fee_rate_power_threshold")
var entryCount = Global[uint64]("entry_count")
var latestVersion = Global[uint64]("latest_version")
var proposedManager = Global[bytes]("proposed_manager")
var manager = Global[address]("manager")

// isEndorsed marks accounts that may fill recurring orders.
var isEndorsed = Local[uint64]("is_endorsed")

// entries are the applications of the users.
var entries = BoxMap[address, uint64]("e")

// AppVersion is a program for orders that a user may have.
type AppVersion struct {
	ApprovalHash [32]byte
	Unused       [950]byte
}

var versions = BoxMap[uint64, AppVersion]("v")

// Events have the names of the original.
type create_application struct {
	VaultAppID     uint64
	RouterAppID    uint64
	ManagerAddress address
}

type propose_manager struct{ NewManager address }

type accept_manager struct{ NewManager address }

type set_order_fee_rate struct{ FeeRate uint64 }

type set_governor_order_fee_rate struct{ FeeRate uint64 }

type set_governor_fee_rate_power_threshold struct{ Threshold uint64 }

type claim_fees struct {
	AssetID uint64
	Amount  uint64
}

type endorse struct{ User address }

type deendorse struct{ User address }

type user_opt_in struct{ User address }

type entry struct {
	User  address
	AppID uint64
}

type update_ordering_application struct {
	AppID   uint64
	Version uint64
}

type approve_version struct {
	Version      uint64
	ApprovalHash [32]byte
}

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication(number(1), number(2), who(3))
	case "update_application":
		Assert(txn.OnCompletion == tx.ActionUpdateApplication, ErrAction)
		updateApplication()
	case "post_update":
		called()
		onlyManager()
	case "propose_manager":
		called()
		next := who(1)
		onlyManager()
		proposedManager = AddressBytes(next)
		Emit(propose_manager{NewManager: next})
	case "accept_manager":
		called()
		acceptManager()
	case "asset_opt_in":
		called()
		assetOptIn(number(1))
	case "set_order_fee_rate":
		called()
		rate := number(1)
		onlyManager()
		orderFeeRate = rate
		Emit(set_order_fee_rate{FeeRate: rate})
	case "set_governor_order_fee_rate":
		called()
		rate := number(1)
		onlyManager()
		governorOrderFeeRate = rate
		Emit(set_governor_order_fee_rate{FeeRate: rate})
	case "set_governor_fee_rate_power_threshold":
		called()
		threshold := number(1)
		onlyManager()
		governorFeeRatePowerThreshold = threshold
		Emit(set_governor_fee_rate_power_threshold{Threshold: threshold})
	case "claim_fees":
		called()
		claimFees(number(1))
	case "endorse":
		called()
		user := who(1)
		onlyManager()
		Assert(isEndorsed.GetOr(user, 0) == 0, ErrEndorsed)
		isEndorsed[user] = 1
		Emit(endorse{User: user})
	case "deendorse":
		called()
		user := who(1)
		onlyManager()
		Assert(isEndorsed.GetOr(user, 0) != 0, ErrNotEndorsed)
		delete(isEndorsed, user)
		Emit(deendorse{User: user})
	case "user_opt_in":
		Assert(txn.OnCompletion == tx.ActionOptIn, ErrAction)
		Emit(user_opt_in{User: txn.Sender})
	case "create_entry":
		called()
		createEntry()
	case "emit_event":
		called()
		emitEvent(txn.ApplicationArgs[1], txn.ApplicationArgs[2], txn.ApplicationArgs[3])
	case "verify_update":
		called()
		verifyUpdate(number(1))
	case "approve_version":
		called()
		approveVersion(number(1), Decode[[32]byte](txn.ApplicationArgs[2]))
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func called() { Assert(txn.OnCompletion == tx.ActionNoOp, ErrAction) }

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func who(i uint64) address { return Decode[address](txn.ApplicationArgs[i]) }

func onlyManager() { Assert(txn.Sender == manager, ErrManager) }

func createApplication(vault, router uint64, by address) {
	manager = by
	vaultAppID = vault
	routerAppID = router
	orderFeeRate = 15                             // 0.15 percent
	governorOrderFeeRate = 10                     // 0.1 percent for those who have
	governorFeeRatePowerThreshold = 2_000_000_000 // more than this power, 2,000 TINY
	Emit(create_application{VaultAppID: vault, RouterAppID: router, ManagerAddress: by})
}

// updateApplication wants a call of the new program behind it.
func updateApplication() {
	onlyManager()
	next := Group(txn.GroupIndex + 1)
	Assert(next.ApplicationID == app.ID, ErrPostUpdate)
	Assert(next.ApplicationArgs[0] == "post_update", ErrPostUpdate)
}

func acceptManager() {
	proposed := proposedManager
	Assert(AddressBytes(txn.Sender) == proposed, ErrProposed)
	manager = txn.Sender
	proposedManager = ""
	Emit(accept_manager{NewManager: txn.Sender})
}

// assetOptIn wants a payment for the deposit in front of the call, except for
// an asset that the registry holds.
func assetOptIn(token uint64) {
	if token != 0 {
		if _, ok := Holding(app.Address, token, AssetBalance); ok {
			return
		}
		transfer(token, 0, app.Address)
	}
	before := Group(txn.GroupIndex - 1)
	Assert(before.TypeEnum == tx.KindPayment, ErrPayment)
	Assert(before.Receiver == app.Address, ErrReceiver)
	Assert(before.Amount >= 100_000, ErrDeposit)
}

func claimFees(token uint64) {
	onlyManager()
	var amount uint64
	if token != 0 {
		held, ok := Holding(app.Address, token, AssetBalance)
		Assert(ok, ErrOptedIn)
		amount = held
	} else {
		amount = Balance(app.Address) - MinBalance(app.Address)
	}
	Assert(amount != 0, ErrNothing)
	transfer(token, amount, manager)
	Emit(claim_fees{AssetID: token, Amount: amount})
}

// createEntry wants the creation of the application in front of the call.
func createEntry() {
	user := txn.Sender
	Assert(entries.Create(user), ErrEntry)
	at := txn.GroupIndex - 1
	creation := Group(at)
	Assert(creation.Sender == user, ErrSender)
	Assert(creation.TypeEnum == tx.KindApplicationCall, ErrType)
	Assert(creation.OnCompletion == tx.ActionNoOp, ErrAction)
	Assert(creation.ApplicationArgs[0] == "create_application", ErrCreation)
	Assert(creation.ApplicationArgs[1] == Itob(app.ID), ErrCreation)
	verifyApprovalProgram(at, latestVersion.GetOr(0))

	id := creation.CreatedApplicationID
	entries[user] = id
	entryCount = entryCount.GetOr(0) + 1
	Emit(entry{User: user, AppID: id})
}

// emitEvent logs an event of an order application, which calls this method. The
// first bytes are those of the hash of the event with uint64 fields alone, the
// application as the first.
func emitEvent(name, user, data bytes) {
	id := app.CallerID
	Assert(id == entryOf(user), ErrCaller)
	var event bytes
	switch name {
	case "put_trigger_order":
		event = "\x71\xc5\x35\x50"
	case "update_trigger_order":
		version, _ := OtherGlobal[uint64](id, "version")
		Assert(version >= 4, ErrOld)
		event = "\x73\x63\xe4\x9b"
	case "cancel_trigger_order":
		event = "\x2e\x3c\x46\x9f"
	case "put_recurring_order":
		event = "\xc5\x44\xbe\xe9"
	case "update_recurring_order":
		event = "\x2c\xd4\xef\x7c"
	case "cancel_recurring_order":
		event = "\x8f\x78\x7e\x17"
	default:
		panic(ErrEvent)
	}
	Log(event + Itob(id) + data)
}

func entryOf(user bytes) uint64 {
	id, ok := BoxGet("e" + user)
	Assert(ok, ErrCaller)
	return Btoi(id)
}

// verifyUpdate wants the update of an order application in front of the call.
func verifyUpdate(version uint64) {
	at := txn.GroupIndex - 1
	Assert(Group(at).ApplicationArgs[0] == "update_application", ErrUpdate)
	Assert(Group(at).ApplicationArgs[1] == Itob(version), ErrUpdate)
	verifyApprovalProgram(at, version)
	Emit(update_ordering_application{AppID: Group(at).ApplicationID, Version: version})
}

// approveVersion is for the latest version, whose program can still change, or
// for a later one.
func approveVersion(version uint64, hash [32]byte) {
	onlyManager()
	Assert(version >= latestVersion.GetOr(0), ErrPast)
	latestVersion = version
	_ = versions.Create(version)
	versions.Part(version).ApprovalHash = hash
	Emit(approve_version{Version: version, ApprovalHash: hash})
}

// verifyApprovalProgram compares the hash over the hashes of the pages, which
// have 4096 bytes here.
func verifyApprovalProgram(at, version uint64) {
	Assert(versions.Exists(version), ErrProgram)
	var hashes bytes
	for i := range Group(at).NumApprovalProgramPages {
		hashes += Hash(sha256, Group(at).ApprovalProgramPages[i])
	}
	Assert(Hash(sha256, hashes) == Encode(versions.Part(version).ApprovalHash), ErrProgram)
}

// transfer sends Algo or an asset.
func transfer(token, amount uint64, receiver address) {
	if token == 0 {
		itxn.Submit(itxn.Payment{Receiver: receiver, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Receiver: receiver, Amount: amount, Asset: token, Fee: 0})
	}
}
