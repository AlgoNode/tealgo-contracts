// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/
// UniswapV2Router01/UniswapV2Router01.sol (IWETH interface) and
// UniswapV2Factory/contracts/UniswapV2ERC20.sol. Native microAlgo wrapper.
// Changed on 2026-12-27: rewritten in TealGo.

//tealgo:app global=0,1
package weth

import "github.com/AlgoNode/tealgo-contracts/GPL-3.0/uniswap-v2/erc20"

//tealgo:create
func Create() {}

//tealgo:clear
func Clear() bool { return true }

//tealgo:method
func Deposit(p pay) {
	Assert(p.Sender == txn.Sender && p.Receiver == app.Address && p.CloseRemainderTo == Zero() && p.RekeyTo == Zero(), "INVALID_PAYMENT")
	erc20.Mint(txn.Sender, Big(p.Amount))
}

//tealgo:method
func Withdraw(n uint256) {
	erc20.Burn(txn.Sender, Big(n))
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: Narrow[uint64](n), Fee: 0})
}

//tealgo:readonly
func TotalSupply() uint256 { return erc20.Uint(erc20.Supply()) }

//tealgo:readonly
func BalanceOf(owner address) uint256 { return erc20.Uint(erc20.Balance(owner)) }

//tealgo:readonly
func Allowance(owner, spender address) uint256 { return erc20.Uint(erc20.Allowance(owner, spender)) }

//tealgo:method
func Approve(spender address, value uint256) bool {
	erc20.Approve(txn.Sender, spender, value)
	return true
}

//tealgo:method
func Transfer(to address, value uint256) bool { return erc20.Move(txn.Sender, to, value) }

//tealgo:method
func TransferFrom(from, to address, value uint256) bool { return erc20.Spend(from, to, value) }
