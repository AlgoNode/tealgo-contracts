// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Liquid Staking Contracts, (c) 2024 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-staking.
// On its change date, 2026-12-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/talgo/talgo_approval.tl and talgo_clear_state.tl,
// github.com/tinymanorg/tinyman-consensus-staking at 95d9dc26ee0c452849a2c8734527d3475df0dc53.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package talgo is the liquid staking application of Tinyman. Two are on
// mainnet. It issues tALGO for Algo and holds the Algo in five accounts, which
// can be online and earn rewards for all holders. For each account a node
// manager registers the keys. A stake manager moves Algo between the accounts.
// The protocol keeps a part of the rewards. A caller names a method by its
// name, not by a selector.
//
//tealgo:app global=16,16 extra=1
package talgo

import "tealgo/tx"

const (
	// As many units as there are of Algo.
	totalSupply = 10_000_000_000_000_000

	// rateScaler is the rate at which one tALGO is worth one Algo.
	rateScaler = 1_000_000_000_000

	// auxProgram gives its account to the application that creates it.
	auxProgram = "\x0a\xb1\x81\x01\xb2\x10\x31\x00\xb2\x07\x31\x00\xb2\x20\x81\x00\xb2\x01\xb3\x81\x01\x43"
	auxClear   = "\x0a\x81\x01"

	// The first bytes of init(uint64,address,address,address,address,address).
	// Go has no type with the name init.
	initEvent = "\xaf\x6e\x73\xac"
)

var (
	ErrAction      = errors.New("wrong action")
	ErrCreated     = errors.New("already created")
	ErrMethod      = errors.New("no such method")
	ErrInitialized = errors.New("already initialized")
	ErrManager     = errors.New("only the manager")
	ErrProposed    = errors.New("only the proposed manager")
	ErrNode        = errors.New("only the manager of the node")
	ErrStake       = errors.New("only the manager of the stake")
	ErrAmount      = errors.New("other amount")
	ErrReceiver    = errors.New("sent to somebody else")
	ErrAsset       = errors.New("other asset")
	ErrFull        = errors.New("first account is full")
	ErrFee         = errors.New("fee above 100 percent")
	ErrIndex       = errors.New("no such account")
	ErrKeys        = errors.New("a key registration must follow")
	ErrPaid        = errors.New("fee of the registration is not paid")
)

var manager = Global[address]("manager")
var proposedManager = Global[bytes]("proposed_manager")
var stakeManager = Global[address]("stake_manager")
var feeCollector = Global[address]("fee_collector")
var protocolFee = Global[uint64]("protocol_fee") // percent
var maxAccountBalance = Global[uint64]("max_account_balance")
var initialBalance = Global[uint64]("initial_balance")
var talgoAssetID = Global[uint64]("talgo_asset_id")
var mintedTalgo = Global[uint64]("minted_talgo")
var algoBalance = Global[uint64]("algo_balance")
var rate = Global[uint64]("rate") // Algo for tALGO, times rateScaler
var totalRewards = Global[uint64]("total_rewards")
var protocolTalgo = Global[uint64]("protocol_talgo")

// The first account is that of the application.
var account0 = Global[address]("account_0")
var account1 = Global[address]("account_1")
var account2 = Global[address]("account_2")
var account3 = Global[address]("account_3")
var account4 = Global[address]("account_4")

// The manager of each account is in "node_manager_" and the digit of the account.

// Events have the names of the original.
type create_application struct{ Manager address }

type created struct { // the data of the event init
	Asset    uint64
	Accounts [5]address
}

type rate_update struct{ Rate uint64 }

type mint struct {
	User        address
	AlgoAmount  uint64
	TalgoAmount uint64
}

type burn struct {
	User        address
	TalgoAmount uint64
	AlgoAmount  uint64
}

type claim_protocol_rewards struct{ Left uint64 }

type propose_manager struct{ NewManager address }

type accept_manager struct{ NewManager address }

type set_node_manager struct {
	NodeIndex  uint64
	NewManager address
}

type set_stake_manager struct{ NewManager address }

type set_fee_collector struct{ NewCollector address }

type set_protocol_fee struct{ Percent uint64 }

type set_max_account_balance struct{ Amount uint64 }

type change_online_status struct{ NodeIndex uint64 }

type move_stake struct {
	From   uint64
	To     uint64
	Amount uint64
}

//tealgo:router
func Approve() bool {
	switch txn.ApplicationArgs[0] {
	case "create_application":
		Assert(txn.ApplicationID == 0, ErrCreated)
		createApplication()
	case "init":
		called()
		initialize()
	case "mint":
		called()
		mintTalgo(number(1))
	case "burn":
		called()
		burnTalgo(number(1))
	case "sync":
		called()
		updateRewardsAndRate(0, 0)
		Emit(rate_update{Rate: rate})
	case "claim_protocol_rewards":
		called()
		transferTalgo(feeCollector, protocolTalgo.GetOr(0))
		protocolTalgo = 0
		Emit(claim_protocol_rewards{Left: 0}) // the original reads it after it is zero
	case "move_stake":
		called()
		moveStake(number(1), number(2), number(3))
	case "propose_manager":
		called()
		next := who(1)
		onlyManager()
		proposedManager = AddressBytes(next)
		Emit(propose_manager{NewManager: next})
	case "accept_manager":
		called()
		Assert(AddressBytes(txn.Sender) == proposedManager, ErrProposed)
		manager = txn.Sender
		proposedManager = ""
		Emit(accept_manager{NewManager: txn.Sender})
	case "set_node_manager":
		called()
		node, next := number(1), who(2)
		onlyManager()
		Assert(node < 5, ErrIndex)
		GPut("node_manager_"+digit(node), next)
		Emit(set_node_manager{NodeIndex: node, NewManager: next})
	case "set_stake_manager":
		called()
		next := who(1)
		onlyManager()
		stakeManager = next
		Emit(set_stake_manager{NewManager: next})
	case "set_fee_collector":
		called()
		next := who(1)
		onlyManager()
		feeCollector = next
		Emit(set_fee_collector{NewCollector: next})
	case "set_protocol_fee":
		called()
		percent := number(1)
		onlyManager()
		Assert(percent <= 100, ErrFee)
		protocolFee = percent
		Emit(set_protocol_fee{Percent: percent})
	case "set_max_account_balance":
		called()
		amount := number(1)
		onlyManager()
		maxAccountBalance = amount
		Emit(set_max_account_balance{Amount: amount})
	case "change_online_status":
		called()
		changeOnlineStatus(number(1))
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

// createApplication gives all roles to the creator. The nodes have no manager.
func createApplication() {
	manager = txn.Sender
	for i := range 5 {
		GPut("node_manager_"+digit(i), Zero())
	}
	stakeManager = txn.Sender
	feeCollector = txn.Sender
	protocolFee = 10
	// An online account with more than 70 million Algo earns nothing. The rest
	// is room for rewards.
	maxAccountBalance = 65_000_000_000_000
	Emit(create_application{Manager: txn.Sender})
}

// initialize makes the asset and the accounts. The first is that of the
// application.
func initialize() {
	Assert(talgoAssetID.GetOr(0) == 0, ErrInitialized)
	initialBalance = Balance(app.Address)

	itxn.Submit(itxn.AssetConfig{Sender: app.Address, UnitName: "TALGO", Name: "tALGO", Total: totalSupply, Decimals: 6,
		URL: "https://tinyman.org", Reserve: app.Address, Fee: 0})
	token := InnerField(0, CreatedAssetID)
	talgoAssetID = token

	mintedTalgo = 0
	algoBalance = 0
	rate = rateScaler
	totalRewards = 0
	protocolTalgo = 0

	account0 = app.Address
	account1 = createAuxiliaryAccount()
	account2 = createAuxiliaryAccount()
	account3 = createAuxiliaryAccount()
	account4 = createAuxiliaryAccount()
	Log(initEvent + Encode(created{Asset: token, Accounts: [5]address{account0, account1, account2, account3, account4}}))
}

// createAuxiliaryAccount returns the account of an application that is gone.
// The account belongs to this application.
func createAuxiliaryAccount() address {
	itxn.Submit(itxn.ApplicationCall{OnCompletion: tx.ActionDeleteApplication, ApprovalProgram: auxProgram, ClearStateProgram: auxClear, Fee: 0})
	aux := AsAddress(Hash(sha512_256, "appID"+Itob(InnerField(0, CreatedApplicationID))))
	itxn.Submit(itxn.Payment{Receiver: aux, Amount: 100_000, Fee: 0})
	return aux
}

func mintTalgo(algo uint64) {
	before := txn.GroupIndex - 1
	Assert(Group(before).Amount == algo, ErrAmount)
	Assert(Group(before).Receiver == app.Address, ErrReceiver)
	// The stake manager keeps the other accounts below the limit.
	Assert(Balance(account0.GetOr(txn.Sender)) <= maxAccountBalance.GetOr(0), ErrFull)
	updateRewardsAndRate(algo, 0)
	Emit(rate_update{Rate: rate})
	talgo := calcTalgo(algo)
	mintedTalgo += talgo
	algoBalance += algo
	transferTalgo(txn.Sender, talgo)
	Emit(mint{User: txn.Sender, AlgoAmount: algo, TalgoAmount: talgo})
}

func burnTalgo(talgo uint64) {
	before := txn.GroupIndex - 1
	Assert(Group(before).AssetAmount == talgo, ErrAmount)
	Assert(Group(before).AssetReceiver == app.Address, ErrReceiver)
	Assert(Group(before).XferAsset == talgoAssetID.GetOr(0), ErrAsset)
	updateRewardsAndRate(0, talgo)
	Emit(rate_update{Rate: rate})
	algo := MulDiv(talgo, rate, rateScaler)
	mintedTalgo -= talgo
	algoBalance -= algo

	itxn.Submit(itxn.Payment{Sender: richest(), Receiver: txn.Sender, Amount: algo, Fee: 0})
	Emit(burn{User: txn.Sender, TalgoAmount: talgo, AlgoAmount: algo})
}

// changeOnlineStatus lends the account to the manager of the node for the next
// transaction, which must register keys and give the account back.
func changeOnlineStatus(node uint64) {
	Assert(node < 5, ErrIndex)
	Assert(txn.Sender == GMust[address]("node_manager_"+digit(node)), ErrNode)
	from := stakeAccount(node)
	after := txn.GroupIndex + 1
	Assert(Group(after).TypeEnum == tx.KindKeyRegistration, ErrKeys)
	Assert(Group(after).Sender == from, ErrKeys)
	Assert(Group(after).RekeyTo == app.Address, ErrKeys)
	// The account pays the fee, so it must get the same amount before.
	if fee := Group(after).Fee; fee > 0 {
		before := txn.GroupIndex - 1
		Assert(Group(before).Receiver == from, ErrPaid)
		Assert(Group(before).Amount == fee, ErrPaid)
	}
	InnerBegin(pay)
	InnerSet(Sender, from)
	InnerSet(RekeyTo, txn.Sender)
	InnerFee(0)
	InnerSubmit()
	Emit(change_online_status{NodeIndex: node})
}

func moveStake(from, to, amount uint64) {
	Assert(txn.Sender == stakeManager, ErrStake)
	Assert(to < 5, ErrIndex)
	itxn.Submit(itxn.Payment{Sender: stakeAccount(from), Receiver: stakeAccount(to), Amount: amount, Fee: 0})
	Emit(move_stake{From: from, To: to, Amount: amount})
}

// stakeAccount reads an account by its number.
func stakeAccount(i uint64) address { return GMust[address]("account_" + digit(i)) }

// digit is the character of a number below ten.
func digit(i uint64) bytes {
	Assert(i < 10, ErrIndex)
	return Itob(i + 48)[7:]
}

// updateRewardsAndRate counts what the accounts have earned since the last
// call, without the amounts that this group has sent.
//
// The method sync can also create an application, and then nothing is stored.
// The original goes on with zeros and with the balance of the sender.
func updateRewardsAndRate(algoDelta, talgoDelta uint64) {
	// tALGO that somebody gives to the application counts as burned.
	held, _ := Holding(app.Address, talgoAssetID.GetOr(0), AssetBalance)
	reserved := protocolTalgo.GetOr(0)
	minted := totalSupply - (held - talgoDelta - reserved)
	if minted == 0 {
		return
	}

	balance := fullBalance() - algoDelta
	rewards := balance - algoBalance.GetOr(0)
	totalRewards = totalRewards.GetOr(0) + rewards
	algoBalance = balance

	// The part of the protocol is not for the holders. It stays as tALGO at the
	// new rate.
	protocol := rewards * protocolFee.GetOr(0) / 100
	rate = MulDiv(balance-protocol, rateScaler, minted)
	added := calcTalgo(protocol)
	protocolTalgo = reserved + added
	mintedTalgo = minted + added
}

func calcTalgo(algo uint64) uint64 {
	return MulDiv(algo, rateScaler, rate)
}

func fullBalance() uint64 {
	return Balance(account0.GetOr(txn.Sender)) + Balance(account1.GetOr(txn.Sender)) + Balance(account2.GetOr(txn.Sender)) + Balance(account3.GetOr(txn.Sender)) + Balance(account4.GetOr(txn.Sender)) - initialBalance.GetOr(0)
}

// richest is the first account with the highest balance.
func richest() address {
	from, most := account0.Must(), Balance(account0)
	if a, b := account1.Must(), Balance(account1); b > most {
		from, most = a, b
	}
	if a, b := account2.Must(), Balance(account2); b > most {
		from, most = a, b
	}
	if a, b := account3.Must(), Balance(account3); b > most {
		from, most = a, b
	}
	if a := account4.Must(); Balance(a) > most {
		from = a
	}
	return from
}

func transferTalgo(receiver address, amount uint64) {
	itxn.Submit(itxn.AssetTransfer{Receiver: receiver, Amount: amount, Asset: talgoAssetID.GetOr(0), Fee: 0})
}
