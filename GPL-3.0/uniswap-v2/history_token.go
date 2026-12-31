// SPDX-License-Identifier: MIT AND GPL-3.0-or-later
// Derived from StandInERC20 by Algorand Foundation and Uniswap V2 by Uniswap.
// Copyright (C) 2026 Algorand Foundation.
// License: MIT, see LICENSE.MIT. ERC-20 helpers GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/standins/StandInERC20.sol.
// Historical fixture token only. It mints shortfalls and ignores allowances.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=0,1
package standin

import "github.com/AlgoNode/tealgo-contracts/GPL-3.0/uniswap-v2/erc20"

//tealgo:create
func Create() {}

//tealgo:clear
func Clear() bool { return true }

//tealgo:readonly
func Decimals() uint8 { return 18 }

func move(from, to address, value uint256) bool {
	if held := erc20.Balance(from); held < Big(value) {
		erc20.Mint(from, Big(value)-held)
	}
	return erc20.Move(from, to, value)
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
func Transfer(to address, value uint256) bool { return move(txn.Sender, to, value) }

//tealgo:method
func TransferFrom(from, to address, value uint256) bool { return move(from, to, value) }
