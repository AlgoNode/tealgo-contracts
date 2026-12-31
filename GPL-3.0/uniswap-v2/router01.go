// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/
// UniswapV2Router01/UniswapV2Router01.sol, including UniswapV2Library.
// The ETH entry points use microAlgos and an ALGO-backed WETH application.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

//tealgo:app global=2,0 extra=1
package router01

import "github.com/AlgoNode/tealgo-contracts/GPL-3.0/uniswap-v2/erc20"

type Factory interface {
	GetPair(uint64, uint64) uint64
	CreatePair(uint64, uint64) uint64
}
type Pair interface {
	GetReserves() (uint128, uint128, uint32)
	Mint(address) uint256
	Burn(address) (uint256, uint256)
	Permit(address, address, uint256, uint256, uint8, [32]byte, [32]byte)
	PermitNative(address, address, uint256, uint256, [32]byte, [32]byte)
	Swap(uint256, uint256, address, bytes)
}
type Wrapped interface {
	Deposit(pay)
	Withdraw(uint256)
	Transfer(address, uint256) bool
}

var (
	ErrNoPair    = errors.New("PAIR_NOT_FOUND")
	ErrLiquidity = errors.New("INSUFFICIENT_LIQUIDITY")
	ErrAmountA   = errors.New("INSUFFICIENT_A_AMOUNT")
	ErrAmountB   = errors.New("INSUFFICIENT_B_AMOUNT")
	ErrAmountOut = errors.New("INSUFFICIENT_OUTPUT_AMOUNT")
	ErrPath      = errors.New("INVALID_PATH")
)

var fac = Global[uint64]("factory")
var wrapped = Global[uint64]("WETH")

//tealgo:create
func Create(factoryID, wethID uint64) { fac = factoryID; wrapped = wethID }

//tealgo:clear
func Clear() bool { return true }

//tealgo:method call NoOp name=factory readonly
func DoFactory() uint64 { return fac }

//tealgo:method call NoOp name=WETH readonly
func WETH() uint64 { return wrapped }

func accountOf(id uint64) address { return AsAddress(Hash(sha512_256, "appID"+Itob(id))) }
func ensure(deadline uint256)     { Assert(Big(deadline) >= Big(global.LatestTimestamp), "EXPIRED") }

func payment(sender, receiver, close, rekey address, n uint64) uint256 {
	Assert(sender == txn.Sender && receiver == app.Address && close == Zero() && rekey == Zero(), "INVALID_PAYMENT")
	return Narrow[uint256](n)
}

func wrap(to address, n uint256) {
	w := wrapped
	Wrapped{ApplicationID: w, Fee: 0}.Deposit(itxn.Payment{Receiver: accountOf(w), Amount: Narrow[uint64](n), Fee: 0})
	Assert(Wrapped{ApplicationID: w, Fee: 0}.Transfer(to, n), "WETH_TRANSFER_FAILED")
}
func refund(value, used uint256) {
	if value > used {
		itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: Narrow[uint64](Big(value) - Big(used)), Fee: 0})
	}
}
func unwrap(to address, n uint256) {
	Wrapped{ApplicationID: wrapped, Fee: 0}.Withdraw(n)
	itxn.Submit(itxn.Payment{Receiver: to, Amount: Narrow[uint64](n), Fee: 0})
}

func pairFor(a, b uint64) uint64 {
	Assert(a != b, "IDENTICAL_ADDRESSES")
	Assert(a != 0 && b != 0, "ZERO_ADDRESS")
	return Factory{ApplicationID: fac, Fee: 0}.GetPair(a, b)
}

func reserves(id, a, b uint64) (biguint, biguint) {
	Assert(id != 0, ErrNoPair)
	x, y, _ := Pair{ApplicationID: id, Fee: 0}.GetReserves()
	if a < b {
		return Big(x), Big(y)
	}
	return Big(y), Big(x)
}

func uint(n biguint) uint256   { return Narrow[uint256](n) }
func mul(a, b biguint) biguint { return Big(uint(a * b)) }
func ratio(n, x, y biguint) uint256 {
	Assert(n > Big(0), "INSUFFICIENT_AMOUNT")
	Assert(x > Big(0) && y > Big(0), ErrLiquidity)
	return uint(mul(n, y) / x)
}

func optimal(a, b uint64, desiredA, desiredB, minA, minB uint256) (uint64, uint256, uint256) {
	id := pairFor(a, b)
	if id == 0 {
		id = Factory{ApplicationID: fac, Fee: 0}.CreatePair(a, b)
	}
	x, y := reserves(id, a, b)
	if x == Big(0) && y == Big(0) {
		return id, desiredA, desiredB
	}
	optB := ratio(Big(desiredA), x, y)
	if optB <= desiredB {
		Assert(optB >= minB, ErrAmountB)
		return id, desiredA, optB
	}
	optA := ratio(Big(desiredB), y, x)
	Assert(optA <= desiredA)
	Assert(optA >= minA, ErrAmountA)
	return id, optA, desiredB
}

//tealgo:method
func AddLiquidity(tokenA, tokenB uint64, amountADesired, amountBDesired, amountAMin, amountBMin uint256, to address, deadline uint256) (uint256, uint256, uint256) {
	ensure(deadline)
	id, x, y := optimal(tokenA, tokenB, amountADesired, amountBDesired, amountAMin, amountBMin)
	pool := accountOf(id)
	erc20.Pull(tokenA, txn.Sender, pool, x)
	erc20.Pull(tokenB, txn.Sender, pool, y)
	return x, y, Pair{ApplicationID: id, Fee: 0}.Mint(to)
}

//tealgo:method
func AddLiquidityETH(p pay, token uint64, amountTokenDesired, amountTokenMin, amountETHMin uint256, to address, deadline uint256) (uint256, uint256, uint256) {
	ensure(deadline)
	value := payment(p.Sender, p.Receiver, p.CloseRemainderTo, p.RekeyTo, p.Amount)
	id, x, y := optimal(token, wrapped, amountTokenDesired, value, amountTokenMin, amountETHMin)
	pool := accountOf(id)
	erc20.Pull(token, txn.Sender, pool, x)
	wrap(pool, y)
	n := Pair{ApplicationID: id, Fee: 0}.Mint(to)
	refund(value, y)
	return x, y, n
}

func remove(a, b uint64, n, minA, minB uint256, to address, deadline uint256) (uint256, uint256) {
	ensure(deadline)
	id := pairFor(a, b)
	Assert(id != 0, ErrNoPair)
	erc20.Pull(id, txn.Sender, accountOf(id), n)
	x, y := Pair{ApplicationID: id, Fee: 0}.Burn(to)
	if a > b {
		x, y = y, x
	}
	Assert(x >= minA, ErrAmountA)
	Assert(y >= minB, ErrAmountB)
	return x, y
}

func removeNative(token uint64, n, minA, minB uint256, to address, deadline uint256) (uint256, uint256) {
	x, y := remove(token, wrapped, n, minA, minB, app.Address, deadline)
	erc20.Send(token, to, Big(x))
	unwrap(to, y)
	return x, y
}

func authorize(a, b uint64, n, deadline uint256, approveMax bool, v uint8, r, s [32]byte, native bool) {
	value := n
	if approveMax {
		value = Decode[uint256](erc20.Max())
	}
	id := pairFor(a, b)
	Assert(id != 0, ErrNoPair)
	if native {
		Pair{ApplicationID: id, Fee: 0}.PermitNative(txn.Sender, app.Address, value, deadline, r, s)
	} else {
		Pair{ApplicationID: id, Fee: 0}.Permit(txn.Sender, app.Address, value, deadline, v, r, s)
	}
}

//tealgo:method
func RemoveLiquidity(tokenA, tokenB uint64, liquidity, amountAMin, amountBMin uint256, to address, deadline uint256) (uint256, uint256) {
	return remove(tokenA, tokenB, liquidity, amountAMin, amountBMin, to, deadline)
}

//tealgo:method
func RemoveLiquidityETH(token uint64, liquidity, amountTokenMin, amountETHMin uint256, to address, deadline uint256) (uint256, uint256) {
	return removeNative(token, liquidity, amountTokenMin, amountETHMin, to, deadline)
}

//tealgo:method
func RemoveLiquidityWithPermit(tokenA, tokenB uint64, liquidity, amountAMin, amountBMin uint256, to address, deadline uint256, approveMax bool, v uint8, r, s [32]byte) (uint256, uint256) {
	authorize(tokenA, tokenB, liquidity, deadline, approveMax, v, r, s, false)
	return remove(tokenA, tokenB, liquidity, amountAMin, amountBMin, to, deadline)
}

//tealgo:method
func RemoveLiquidityETHWithPermit(token uint64, liquidity, amountTokenMin, amountETHMin uint256, to address, deadline uint256, approveMax bool, v uint8, r, s [32]byte) (uint256, uint256) {
	authorize(token, wrapped, liquidity, deadline, approveMax, v, r, s, false)
	return removeNative(token, liquidity, amountTokenMin, amountETHMin, to, deadline)
}

//tealgo:method
func RemoveLiquidityWithNativePermit(tokenA, tokenB uint64, liquidity, amountAMin, amountBMin uint256, to address, deadline uint256, approveMax bool, r, s [32]byte) (uint256, uint256) {
	authorize(tokenA, tokenB, liquidity, deadline, approveMax, 0, r, s, true)
	return remove(tokenA, tokenB, liquidity, amountAMin, amountBMin, to, deadline)
}

//tealgo:method
func RemoveLiquidityETHWithNativePermit(token uint64, liquidity, amountTokenMin, amountETHMin uint256, to address, deadline uint256, approveMax bool, r, s [32]byte) (uint256, uint256) {
	authorize(token, wrapped, liquidity, deadline, approveMax, 0, r, s, true)
	return removeNative(token, liquidity, amountTokenMin, amountETHMin, to, deadline)
}

func amount(n, x, y biguint, forward bool) uint256 {
	if forward {
		Assert(n > Big(0), "INSUFFICIENT_INPUT_AMOUNT")
	} else {
		Assert(n > Big(0), ErrAmountOut)
	}
	Assert(x > Big(0) && y > Big(0), ErrLiquidity)
	if forward {
		adjusted := mul(n, Big(997))
		return uint(mul(adjusted, y) / Big(uint(mul(x, Big(1000))+adjusted)))
	}
	return uint(mul(mul(x, n), Big(1000))/mul(y-n, Big(997)) + Big(1))
}

//tealgo:readonly
func Quote(amountA, reserveA, reserveB uint256) uint256 {
	return ratio(Big(amountA), Big(reserveA), Big(reserveB))
}

//tealgo:readonly
func GetAmountOut(amountIn, reserveIn, reserveOut uint256) uint256 {
	return amount(Big(amountIn), Big(reserveIn), Big(reserveOut), true)
}

// Router01's external GetAmountIn calls GetAmountOut in the pinned source.
// The internal inverse used for exact-output routes rounds up as usual.
//
//tealgo:readonly
func GetAmountIn(amountOut, reserveIn, reserveOut uint256) uint256 {
	return amount(Big(amountOut), Big(reserveIn), Big(reserveOut), true)
}

func amounts(n uint256, path []uint64, forward bool) []uint256 {
	count := len(path)
	Assert(count >= 2, ErrPath)
	value := n
	result := Encode(n)
	for step := range count - 1 {
		i := step
		if !forward {
			i = count - 2 - step
		}
		a, b := path[i], path[i+1]
		x, y := reserves(pairFor(a, b), a, b)
		value = amount(Big(value), x, y, forward)
		if forward {
			result += Encode(value)
		} else {
			result = Encode(value) + result
		}
	}
	return Decode[[]uint256](Itob(count)[6:] + result)
}

//tealgo:method
func GetAmountsOut(amountIn uint256, path []uint64) []uint256 { return amounts(amountIn, path, true) }

//tealgo:method
func GetAmountsIn(amountOut uint256, path []uint64) []uint256 { return amounts(amountOut, path, false) }

func swap(values []uint256, path []uint64, to address) {
	for i := range len(path) - 1 {
		a, b := path[i], path[i+1]
		x, y := Narrow[uint256](0), values[i+1]
		if a > b {
			x, y = y, x
		}
		recipient := to
		if i+2 < len(path) {
			recipient = accountOf(pairFor(b, path[i+2]))
		}
		id := pairFor(a, b)
		Pair{ApplicationID: id, Fee: 0}.Swap(x, y, recipient, "")
	}
}

func route(n, limit uint256, path []uint64, to address, deadline uint256, forward, nativeIn, nativeOut bool) []uint256 {
	ensure(deadline)
	last := len(path) - 1
	if nativeIn {
		Assert(path[0] == wrapped, ErrPath)
	}
	if nativeOut {
		Assert(path[last] == wrapped, ErrPath)
	}
	values := amounts(n, path, forward)
	if forward {
		Assert(values[last] >= limit, ErrAmountOut)
	} else {
		Assert(values[0] <= limit, "EXCESSIVE_INPUT_AMOUNT")
	}
	pool := accountOf(pairFor(path[0], path[1]))
	if nativeIn {
		wrap(pool, values[0])
	} else {
		erc20.Pull(path[0], txn.Sender, pool, values[0])
	}
	if nativeOut {
		swap(values, path, app.Address)
		unwrap(to, values[last])
	} else {
		swap(values, path, to)
	}
	if nativeIn && !forward {
		refund(limit, values[0])
	}
	return values
}

//tealgo:method
func SwapExactTokensForTokens(amountIn, amountOutMin uint256, path []uint64, to address, deadline uint256) []uint256 {
	return route(amountIn, amountOutMin, path, to, deadline, true, false, false)
}

//tealgo:method
func SwapTokensForExactTokens(amountOut, amountInMax uint256, path []uint64, to address, deadline uint256) []uint256 {
	return route(amountOut, amountInMax, path, to, deadline, false, false, false)
}

//tealgo:method
func SwapExactETHForTokens(p pay, amountOutMin uint256, path []uint64, to address, deadline uint256) []uint256 {
	value := payment(p.Sender, p.Receiver, p.CloseRemainderTo, p.RekeyTo, p.Amount)
	return route(value, amountOutMin, path, to, deadline, true, true, false)
}

//tealgo:method
func SwapETHForExactTokens(p pay, amountOut uint256, path []uint64, to address, deadline uint256) []uint256 {
	value := payment(p.Sender, p.Receiver, p.CloseRemainderTo, p.RekeyTo, p.Amount)
	return route(amountOut, value, path, to, deadline, false, true, false)
}

//tealgo:method
func SwapExactTokensForETH(amountIn, amountOutMin uint256, path []uint64, to address, deadline uint256) []uint256 {
	return route(amountIn, amountOutMin, path, to, deadline, true, false, true)
}

//tealgo:method
func SwapTokensForExactETH(amountOut, amountInMax uint256, path []uint64, to address, deadline uint256) []uint256 {
	return route(amountOut, amountInMax, path, to, deadline, false, false, true)
}
