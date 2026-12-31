// SPDX-License-Identifier: MIT
// Derived from the Algorand Foundation USDC stand-in, Copyright (c) 2026 Algorand Foundation.
// License: MIT, see LICENSE.stub.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/cd_cctp_minter/deps/argdep_a0b86991/prepared.sol.
// Adapted for local CCTP transfers with restricted mint and real burn, 2026-12-27 and 2026-12-28.

//tealgo:app global=1,2
package token

// A separate mint/burn token for local integrations. The depositor gives the
// messenger an allowance, and only the configured minter can issue or burn.
// The initial balance is global so deployment needs no prefunded boxes.
var supply = Global[bytes]("supply")
var initial = Global[bytes]("initial")
var issuer = Global[uint64]("issuer")
var balances = BoxMap[address, uint256]("b")
var allowances = BoxMap[[32]byte, uint256]("a")

type Transfer struct {
	From  address
	To    address
	Value uint256
}
type Approval struct {
	Owner   address
	Spender address
	Value   uint256
}

//tealgo:bare call NoOp
func Quota() {}

//tealgo:clear
func Clear() bool { return true }

//tealgo:create
func Create(amount uint256) {
	supply = Encode(amount)
	initial = Encode(amount)
	Emit(Transfer{From: Zero(), To: txn.Sender, Value: amount})
}

//tealgo:method
func SetMinter(id uint64) { Assert(txn.Sender == app.Creator, "only creator"); issuer = id }

//tealgo:readonly
func Name() string { return AsString("USDC") }

//tealgo:readonly
func Symbol() string { return AsString("USDC") }

//tealgo:readonly
func Decimals() uint8 { return 6 }

//tealgo:readonly
func TotalSupply() uint256 { return Decode[uint256](supply) }

func balance(who address) uint256 {
	if who == app.Creator {
		return Decode[uint256](initial)
	}
	return balances.GetOr(who, 0)
}

func store(who address, amount uint256) {
	if who == app.Creator {
		initial = Encode(amount)
	} else {
		balances[who] = amount
	}
}

//tealgo:readonly
func BalanceOf(who address) uint256 { return balance(who) }

func key(from, spender address) [32]byte {
	return Decode[[32]byte](Hash(sha256, AddressBytes(from)+AddressBytes(spender)))
}

//tealgo:readonly
func Allowance(from, spender address) uint256 { return allowances.GetOr(key(from, spender), 0) }

//tealgo:method
func Approve(spender address, amount uint256) bool {
	allowances[key(txn.Sender, spender)] = amount
	Emit(Approval{Owner: txn.Sender, Spender: spender, Value: amount})
	return true
}

func move(from, to address, amount uint256) bool {
	store(from, Narrow[uint256](Big(balance(from))-Big(amount)))
	store(to, Narrow[uint256](Big(balance(to))+Big(amount)))
	Emit(Transfer{From: from, To: to, Value: amount})
	return true
}

//tealgo:method call NoOp name=transfer
func DoTransfer(to address, amount uint256) bool { return move(txn.Sender, to, amount) }

//tealgo:method
func TransferFrom(from, to address, amount uint256) bool {
	k := key(from, txn.Sender)
	if allowed := allowances.GetOr(k, 0); Encode(allowed) != BytesNot(ZeroBytes(32)) {
		allowances[k] = Narrow[uint256](Big(allowed) - Big(amount))
	}
	return move(from, to, amount)
}

func onlyMinter() { Assert(app.CallerID != 0 && app.CallerID == issuer, "only minter") }

//tealgo:method
func Mint(to address, amount uint256) bool {
	onlyMinter()
	store(to, Narrow[uint256](Big(balance(to))+Big(amount)))
	supply = Encode(Narrow[uint256](BigBytes(supply) + Big(amount)))
	Emit(Transfer{From: Zero(), To: to, Value: amount})
	return true
}

//tealgo:method
func Burn(amount uint256) {
	onlyMinter()
	from := txn.Sender
	store(from, Narrow[uint256](Big(balance(from))-Big(amount)))
	supply = Encode(Narrow[uint256](BigBytes(supply) - Big(amount)))
	Emit(Transfer{From: from, To: Zero(), Value: amount})
}
