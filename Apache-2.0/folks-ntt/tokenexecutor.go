// SPDX-License-Identifier: Apache-2.0
// Derived from the executor contracts of Folks Finance, Copyright 2025 Folks
// Finance Private Foundation.
// License: Apache-2.0, see the files LICENSE and LICENSE.apache beside this one.
// Source: executor_contracts/avm/executor/request/NttManagerWithTokenPaymentExecutor.py,
// interfaces/INttManagerWithTokenPaymentExecutor.py,
// libraries/ExecutorMessages.py and libraries/MathsUtils.py,
// github.com/Folks-Finance/executor-contracts at
// 224286a87141072e7ade51c67d8b213e814adcb8.
// Changed on 2026-12-28: rewritten in TealGo.

// Package tokenexecutor is NttManagerWithTokenPaymentExecutor, mainnet
// application 3278916723. It does the same as the contract in executor.go, but
// pays the executor with an asset. The manual router keeps the order of checks
// of the original.
//
//tealgo:app
package tokenexecutor

import "tealgo/tx"

const transfers = "transfer(axfer,appl,axfer,axfer,uint64,(address,byte[],byte[]),(uint16,address))void"

var (
	errAction          = errors.New("action")
	errCreate          = errors.New("create.selector")
	errMethod          = errors.New("method")
	errKind            = errors.New("transaction type")
	errCompletion      = errors.New("Incorrect app on completion")
	errTransfer        = errors.New("Incorrect method")
	errResult          = errors.New("no result")
	errPayer           = errors.New("Pay executor txn must be from same sender")
	errPayReceiver     = errors.New("Unknown pay executor receiver")
	errReferrerAsset   = errors.New("Unknown pay referrer asset")
	errReferrerPayer   = errors.New("Pay referrer txn must be from same sender")
	errReferrer        = errors.New("Unknown pay referrer receiver")
	errReferrerAmount  = errors.New("Incorrect pay referrer amount")
	errTransferAmount  = errors.New("Incorrect ntt transfer amount")
	errExecutorAddress = errors.New("Executor address unknown")
)

var version = Global[bytes]("executor_version")
var ourChain = Global[bytes]("our_chain")
var executorApp = Global[uint64]("executor")

// executorArgs go to the executor as they are.
type executorArgs struct {
	RefundAddress     address
	SignedQuoteBytes  bytes
	RelayInstructions bytes
}

// feeArgs name the referrer and its part in tenths of a basis point.
type feeArgs struct {
	Dbps  uint16
	Payee address
}

type peer struct {
	Contract [32]byte
	Decimals uint8
}

type manager interface {
	Get_ntt_manager_peer(chain uint16) peer
}

type executor interface {
	Request_execution_with_token_payment(fee axfer, chain uint16, contract [32]byte, refund address, quote, request, relay bytes)
}

//tealgo:router
//tealgo:wire create NoOp create(uint16,uint64)void
//tealgo:wire call NoOp whitelist_token_for_payment(uint64)void
//tealgo:wire call NoOp transfer(axfer,appl,axfer,axfer,uint64,(address,byte[],byte[]),(uint16,address))void
func Approve() bool {
	if txn.ApplicationID == 0 {
		version = "NttManagerWithTokenPaymentExecutor-0.0.1"
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint16,uint64)void"), errCreate)
		chain := Decode[[2]byte](txn.ApplicationArgs[1])
		id := Decode[uint64](txn.ApplicationArgs[2])
		ourChain = Encode(chain)
		executorApp = id
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("whitelist_token_for_payment(uint64)void"):
		// The account needs the minimum balance.
		itxn.Submit(itxn.AssetTransfer{Asset: Decode[uint64](txn.ApplicationArgs[1]), Receiver: app.Address, Amount: 0, Fee: 0})
	case Selector(transfers):
		sent := member(4, tx.KindAssetTransfer)
		call := member(3, tx.KindApplicationCall)
		payment := member(2, tx.KindAssetTransfer)
		referral := member(1, tx.KindAssetTransfer)
		amount := Decode[uint64](txn.ApplicationArgs[1])
		args := Decode[executorArgs](txn.ApplicationArgs[2])
		transfer(sent, call, payment, referral, amount, args, Decode[feeArgs](txn.ApplicationArgs[3]))
	default:
		panic(errMethod)
	}
	return true
}

// member is the index of the transaction so many places before the call.
func member(before, kind uint64) uint64 {
	at := txn.GroupIndex - before
	Assert(Group(at).TypeEnum == kind, errKind)
	return at
}

// transfer relies on the NTT manager for the checks of the tokens sent.
func transfer(sent, call, payment, referral, amount uint64, args executorArgs, fees feeArgs) {
	Assert(Group(call).OnCompletion == tx.ActionNoOp, errCompletion)
	switch Group(call).ApplicationArgs[0] {
	case Selector("transfer(pay,axfer,uint64,uint16,byte[32])byte[32]"), Selector("transfer_full(pay,axfer,uint64,uint16,byte[32],bool,(uint64,byte[])[])byte[32]"):
	default:
		panic(errTransfer)
	}
	log := Group(call).LastLog
	Assert(log[:4] == "\x15\x1f\x7c\x75", errResult)
	message := log[4:]
	chain := Narrow[uint16](Btoi(Group(call).ApplicationArgs[2]))

	Assert(Group(payment).Sender == txn.Sender, errPayer)
	Assert(Group(payment).AssetReceiver == app.Address, errPayReceiver)

	Assert(Group(referral).XferAsset == Group(sent).XferAsset, errReferrerAsset)
	Assert(Group(referral).Sender == Group(sent).Sender, errReferrerPayer)
	Assert(Group(referral).AssetReceiver == fees.Payee, errReferrer)
	fee := MulDiv(amount, uint64(fees.Dbps), 100_000)
	Assert(Group(referral).AssetAmount == fee, errReferrerAmount)
	Assert(Btoi(Group(call).ApplicationArgs[1]) == amount-fee, errTransferAmount)

	id := executorApp
	where, ok := AppParam(id, AppAddress)
	Assert(ok, errExecutorAddress)
	source := Group(call).ApplicationID
	to := manager{ApplicationID: source, Fee: 0}.Get_ntt_manager_peer(chain)
	executor{ApplicationID: id, Fee: 0}.Request_execution_with_token_payment(itxn.AssetTransfer{Asset: Group(payment).XferAsset, Receiver: where, Amount: Group(payment).AssetAmount, Fee: 0},
		chain, to.Contract, args.RefundAddress, args.SignedQuoteBytes, "ERN1"+ourChain+Encode(Narrow[uint256](source))+message, args.RelayInstructions)
}

//tealgo:clear
func Clear() bool { return true }
