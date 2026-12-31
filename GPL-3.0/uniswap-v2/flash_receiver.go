// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/
// UniswapV2Factory/contracts/interfaces/IUniswapV2Callee.sol.
// A one-pair flash borrower. Its owner commits to a payload and repayment
// when deploying it. A different caller cannot spend its tokens.
// Changed on 2026-12-27: rewritten in TealGo.

//tealgo:app global=2,2
package receiver

import "github.com/AlgoNode/tealgo-contracts/GPL-3.0/uniswap-v2/erc20"

//tealgo:create
func Create(pair, token uint64, n uint256, data bytes) {
	GPut("pair", pair)
	GPut("token", token)
	GPut("n", Encode(n))
	GPut("data", Hash(sha256, data))
}

//tealgo:clear
func Clear() bool { return true }

//tealgo:method
func UniswapV2Call(sender address, amount0, amount1 uint256, data bytes) {
	Assert(app.CallerID == GMust[uint64]("pair") && sender == app.Creator, "invalid initiator")
	Assert(Hash(sha256, data) == GMust[bytes]("data"), "wrong callback")
	Assert(Big(amount0) != Big(0) || Big(amount1) != Big(0))
	erc20.Send(GMust[uint64]("token"), txn.Sender, BigBytes(GMust[bytes]("n")))
}
