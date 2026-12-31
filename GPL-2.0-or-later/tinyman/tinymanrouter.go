// SPDX-License-Identifier: GPL-2.0-or-later
// Derived from the Tinyman Periphery Contracts V2, (c) 2023 TM Distributed
// Development Ltd.
// License: Business Source License 1.1, see LICENSE-periphery.
// On its change date, 2024-10-01, it became the GNU General Public License v2.0
// or later, see LICENSE-GPL-2.0.
// Source: contracts/swap_router/swap_router_approval.tl and
// swap_router_clear_state.tl, github.com/tinymanorg/tinyman-periphery-contracts-v2
// at 384c13d7ece16ab8d0b3c6983688614183fed125.
// Changed on 2026-12-27: rewritten in TealGo.

// Package tinymanrouter swaps an asset for another one through two pools of
// Tinyman AMM V2, by way of an asset that both have. The amount to swap comes
// in the transaction before the call. The original is a program of AVM 7, so
// this port is a comparison and not a certified replacement: a later version
// accepts groups that AVM 7 refuses.
//
//tealgo:app global=1,2
package tinymanrouter

import "tealgo/tx"
import "tealgo/ledger"

const (
	fixedInput  = "fixed-input"
	fixedOutput = "fixed-output"
)

var (
	ErrMethod      = errors.New("no such method")
	ErrMode        = errors.New("no such mode")
	ErrManager     = errors.New("only the manager")
	ErrFirst       = errors.New("must be first in the group")
	ErrAMM         = errors.New("not the application of the pools")
	ErrOptIn       = errors.New("router has not opted in")
	ErrAlone       = errors.New("no transaction before the call")
	ErrSender      = errors.New("sent by somebody else")
	ErrReceiver    = errors.New("sent to somebody else")
	ErrInput       = errors.New("other asset sent")
	ErrType        = errors.New("neither a payment nor an asset transfer")
	ErrNothing     = errors.New("amount is zero")
	ErrMinimum     = errors.New("output below the minimum")
	ErrOutput      = errors.New("other output than calculated")
	ErrChange      = errors.New("pool gave change")
	ErrPool        = errors.New("not a pool")
	ErrOtherAssets = errors.New("pool has other assets")
)

var tinymanAppID = Global[uint64]("tinyman_app_id")
var manager = Global[address]("manager")
var extraCollector = Global[address]("extra_collector")

// swap is the event swap(uint64,uint64,uint64,uint64) in the original.
type swap struct {
	InputAsset   uint64
	OutputAsset  uint64
	InputAmount  uint64
	OutputAmount uint64
}

//tealgo:router
func Approve() bool {
	if txn.ApplicationID == 0 {
		tinymanAppID = txn.Applications[1]
		manager = txn.Sender
		extraCollector = txn.Sender
		return true
	}
	if txn.OnCompletion != tx.ActionNoOp {
		return false
	}
	switch txn.ApplicationArgs[0] {
	case "swap":
		swapTwice()
	case "asset_opt_in":
		for i := range txn.NumAssets {
			optInIfNeeded(txn.Assets[i])
		}
	case "set_manager":
		Assert(txn.Sender == manager, ErrManager)
		manager = txn.Accounts[1]
	case "set_extra_collector":
		Assert(txn.Sender == manager, ErrManager)
		extraCollector = txn.Accounts[1]
	case "claim_extra":
		claimExtra()
	default:
		panic(ErrMethod)
	}
	return true
}

//tealgo:clear
func Clear() bool { return true }

func optInIfNeeded(token uint64) {
	if token == 0 {
		return
	}
	if !ledger.HoldsAsset(app.Address, token) {
		transfer(token, 0, app.Address)
	}
}

// claimExtra gives what the application holds to the collector. It must be the
// first call, so that nobody loses the input of a swap.
func claimExtra() {
	Assert(txn.GroupIndex == 0, ErrFirst)
	for i := range txn.NumAssets {
		token := txn.Assets[i]
		if amount := balance(token); amount != 0 {
			transfer(token, amount, extraCollector)
		}
	}
}

// swapTwice goes from the first asset to the second in the pool of the first
// account, and from there to the third asset in the pool of the second account.
func swapTwice() {
	amm := tinymanAppID
	Assert(amm == txn.Applications[1], ErrAMM)
	pool1, pool2 := txn.Accounts[1], txn.Accounts[2]
	input, middle, output := txn.Assets[0], txn.Assets[1], txn.Assets[2]
	mustHold(middle)
	mustHold(output)
	amount := received(input)

	switch txn.ApplicationArgs[1] {
	case fixedInput:
		least := Btoi(txn.ApplicationArgs[2])
		between, _ := swapInPool(amm, pool1, fixedInput, input, middle, amount, 1)
		Assert(between != 0, ErrNothing)
		out, _ := swapInPool(amm, pool2, fixedInput, middle, output, between, least)
		Assert(out >= least, ErrMinimum)
		transfer(output, out, txn.Sender)
		Emit(swap{InputAsset: input, OutputAsset: output, InputAmount: amount, OutputAmount: out})
	case fixedOutput:
		wanted := Btoi(txn.ApplicationArgs[2])
		in1, out1 := reserves(amm, pool1, input), reserves(amm, pool1, middle)
		in2, out2 := reserves(amm, pool2, middle), reserves(amm, pool2, output)
		between := requiredInput(amm, pool2, in2, out2, wanted)
		required := requiredInput(amm, pool1, in1, out1, between)

		// The inputs are exact, so there is no change.
		got, change := swapInPool(amm, pool1, fixedOutput, input, middle, required, between)
		Assert(got == between, ErrOutput)
		Assert(change == 0, ErrChange)
		got, change = swapInPool(amm, pool2, fixedOutput, middle, output, between, wanted)
		Assert(got == wanted, ErrOutput)
		Assert(change == 0, ErrChange)

		if amount-required != 0 {
			transfer(input, amount-required, txn.Sender)
		}
		transfer(output, wanted, txn.Sender)
		Emit(swap{InputAsset: input, OutputAsset: output, InputAmount: required, OutputAmount: got})
	default:
		panic(ErrMode)
	}
}

func mustHold(token uint64) {
	if token != 0 {
		Assert(ledger.HoldsAsset(app.Address, token), ErrOptIn)
	}
}

// received is the amount in the transaction before the call.
func received(token uint64) uint64 {
	Assert(txn.GroupIndex != 0, ErrAlone)
	before := txn.GroupIndex - 1
	Assert(Group(before).Sender == txn.Sender, ErrSender)
	var amount uint64
	switch Group(before).TypeEnum {
	case tx.KindPayment:
		Assert(Group(before).Receiver == app.Address, ErrReceiver)
		Assert(token == 0, ErrInput)
		amount = Group(before).Amount
	case tx.KindAssetTransfer:
		Assert(Group(before).AssetReceiver == app.Address, ErrReceiver)
		Assert(token == Group(before).XferAsset, ErrInput)
		amount = Group(before).AssetAmount
	default:
		panic(ErrType)
	}
	Assert(amount != 0, ErrNothing)
	return amount
}

// swapInPool pays a pool and calls it. It returns what the application has got
// of the second asset, and what came back of the first one.
func swapInPool(amm uint64, pool address, mode bytes, from, to, amount, least uint64) (uint64, uint64) {
	hadFrom, hadTo := balance(from), balance(to)
	if from != 0 {
		InnerBegin(axfer)
		InnerFee(0)
		InnerSet(AssetReceiver, pool)
		InnerSet(AssetAmount, amount)
		InnerSet(XferAsset, from)
	} else {
		InnerBegin(pay)
		InnerFee(0)
		InnerSet(Receiver, pool)
		InnerSet(Amount, amount)
	}
	InnerNext(appl)
	InnerFee(0)
	InnerSet(ApplicationID, amm)
	InnerAppend(ApplicationArgs, "swap")
	InnerAppend(ApplicationArgs, mode)
	InnerAppend(ApplicationArgs, Itob(least))
	InnerAppend(Accounts, pool)
	InnerAppend(Assets, from)
	InnerAppend(Assets, to)
	InnerSet(Note, txn.Note)
	InnerSubmit()

	hasFrom, hasTo := balance(from), balance(to)
	return hasTo - hadTo, hasFrom - (hadFrom - amount)
}

func reserves(amm uint64, pool address, token uint64) uint64 {
	second, ok := OtherLocal[uint64](amm, pool, "asset_2_id")
	Assert(ok, ErrPool)
	if token == second {
		n, _ := OtherLocal[uint64](amm, pool, "asset_2_reserves")
		return n
	}
	first, _ := OtherLocal[uint64](amm, pool, "asset_1_id")
	Assert(token == first, ErrOtherAssets)
	n, _ := OtherLocal[uint64](amm, pool, "asset_1_reserves")
	return n
}

// requiredInput is the input that gives an output, with the fee of the pool.
// The product of the two supplies stays the same, and one unit rounds up.
func requiredInput(amm uint64, pool address, in, out, wanted uint64) uint64 {
	amount := MulDiv(in, out, out-wanted) + 1 - in
	share, ok := OtherLocal[uint64](amm, pool, "total_fee_share")
	Assert(ok, ErrPool)
	return amount * 10_000 / (10_000 - share)
}

// balance is what the application can spend.
func balance(token uint64) uint64 {
	if token == 0 {
		return Balance(app.Address) - MinBalance(app.Address)
	}
	n, _ := Holding(app.Address, token, AssetBalance)
	return n
}

func transfer(token, amount uint64, receiver address) {
	if token == 0 {
		itxn.Submit(itxn.Payment{Sender: app.Address, Receiver: receiver, Amount: amount, Fee: 0})
	} else {
		itxn.Submit(itxn.AssetTransfer{Sender: app.Address, Receiver: receiver, Amount: amount, Asset: token, Fee: 0})
	}
}
