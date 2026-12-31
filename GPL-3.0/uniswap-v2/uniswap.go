// SPDX-License-Identifier: GPL-3.0-or-later
// Derived from Uniswap V2 by Uniswap, with replay stand-ins by Algorand Foundation.
// Stand-ins Copyright (C) 2026 Algorand Foundation.
// License: GPL-3.0, see LICENSE. Stand-in terms in LICENSE.MIT.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/protocols/uniswap-v2/src-port/UniswapV2Factory/contracts/
// UniswapV2Factory.sol, UniswapV2Pair.sol, UniswapV2ERC20.sol and libraries,
// UniswapV2Router01/UniswapV2Router01.sol and standins/StandInERC20.sol, ReplayRouter.sol.
// Translated the historical replay scope to a single TealGo application, 2026-12-27 and 2026-12-28.

//tealgo:app extra=1
package uniswap

// The creator supplies a historical caller and block time. This application
// is for isolated replays only. No account here owns real tokens.
const (
	factory  = FromHex("5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f")
	router   = FromHex("f164fc0ec4e93095b804a4795bbe1e041497b92a")
	initHash = FromHex("96e8ac4277198ff8b6f785478aa9a39f403cb768dd02cbee326c3e7da348845f")
)

var (
	ErrNoPair  = errors.New("missing pair")
	ErrAmountA = errors.New("UniswapV2Router: INSUFFICIENT_A_AMOUNT")
	ErrAmountB = errors.New("UniswapV2Router: INSUFFICIENT_B_AMOUNT")
)

//tealgo:bare create NoOp
//tealgo:bare call NoOp
func Quota() {}

//tealgo:clear
func Clear() bool { return true }

func get(key bytes) bytes              { value, _ := BoxGet(key); return value }
func num(key bytes) biguint            { return BigBytes(get(key)) }
func word(n biguint) bytes             { return Encode(Narrow[uint256](n)) }
func padded(a bytes) bytes             { return ZeroBytes(12) + a }
func checked(n biguint) biguint        { Assert(BitLen(Magnitude(n)) <= 256, "uint256 overflow"); return n }
func sub(a, b biguint) biguint         { Assert(a >= b, "ds-math-sub-underflow"); return a - b }
func mul(a, b biguint) biguint         { return checked(a * b) }
func arg(d bytes, i uint64) bytes      { return Extract(d, i*32, 32) }
func amount(d bytes, i uint64) biguint { return BigBytes(arg(d, i)) }
func addr(d bytes, i uint64) bytes     { return Extract(d, i*32+12, 20) }
func event(data bytes)                 { Log(Hash(keccak256, data)) }

// Factory registry. Use the Ethereum CREATE2 identity as the persistent
// pair key. The prepared EVM source uses CREATE and is normalized by tokens.
func ordered(a, b bytes) (bytes, bytes) {
	if BigBytes(a) < BigBytes(b) {
		return a, b
	}
	return b, a
}
func lookup(a, b bytes) bytes {
	x, y := ordered(a, b)
	p := get("f" + x + y)
	if len(p) == 0 {
		return ZeroBytes(20)
	}
	return p
}
func create(a, b bytes) bytes {
	x, y := ordered(a, b)
	Assert(x != y && x != ZeroBytes(20), "invalid tokens")
	key := "f" + x + y
	Assert(BoxCreate(key, 20), "pair exists")
	p := Hash(keccak256, "\xff"+factory+Hash(keccak256, x+y)+initHash)[12:]
	BoxPut(key, p)
	BoxPut("p"+p, x+y+ZeroBytes(160))
	n := word(num("n") + Big(1))
	BoxPut("n", n)
	event("C" + factory + x + y + p + n)
	return p
}

// LP tokens and the stand-in ERC20s share the same 256-bit storage.
func balance(token, who bytes) biguint { return num("b" + token + who) }
func credit(token, who bytes, n biguint) {
	BoxPut("b"+token+who, word(balance(token, who)+n))
}
func issue(token, to bytes, n biguint) {
	BoxPut("s"+token, word(num("s"+token)+n))
	credit(token, to, n)
	event("T" + token + ZeroBytes(20) + to + word(n))
}
func move(token, from, to bytes, n biguint, standin bool) {
	held := balance(token, from)
	if standin && held < n {
		issue(token, from, n-held)
		held = n
	}
	BoxPut("b"+token+from, word(sub(held, n)))
	credit(token, to, n)
	event("T" + token + from + to + word(n))
}
func spend(p, owner, spender, to bytes, n biguint) {
	key := "a" + p + owner + spender
	if a := num(key); word(a) != BytesNot(ZeroBytes(32)) {
		BoxPut(key, word(sub(a, n)))
	}
	move(p, owner, to, n, false)
}

// A pair packs token0, token1, two reserves, time and two price accumulators.
// Keep the field widths of the ABI so getReserves is one slice.
func pool(p bytes) bytes {
	r := get("p" + p)
	Assert(len(r) == 200, ErrNoPair)
	return r
}
func reserves(r bytes) (biguint, biguint)    { return BigBytes(r[40:72]), BigBytes(r[72:104]) }
func balances(p, r bytes) (biguint, biguint) { return balance(r[:20], p), balance(r[20:40], p) }
func cumulative(old bytes, n, d biguint, elapsed uint64) bytes {
	price := (n * BigBytes("\x01"+ZeroBytes(14))) / d
	// Price integrals intentionally wrap modulo 2^256.
	wide := ZeroBytes(32) + Magnitude(BigBytes(old)+price*Big(elapsed))
	return wide[len(wide)-32:]
}
func update(p, r bytes, b0, b1 biguint, time uint64) {
	Assert(BitLen(Magnitude(b0)) <= 112 && BitLen(Magnitude(b1)) <= 112, "reserve overflow")
	stamp := time & 0xffffffff
	elapsed := SubWrap(stamp, ExtractUint64(r, 128)) & 0xffffffff
	a, b := reserves(r)
	prices := r[136:]
	if elapsed != 0 && a != Big(0) && b != Big(0) {
		prices = cumulative(r[136:168], b, a, elapsed) + cumulative(r[168:], a, b, elapsed)
	}
	values := word(b0) + word(b1)
	BoxPut("p"+p, r[:40]+values+word(Big(stamp))+prices)
	event("S" + p + values)
}

// feeTo is zero for this entire campaign.
func mint(p, caller, to bytes, time uint64) biguint {
	r := pool(p)
	a, b := reserves(r)
	x, y := balances(p, r)
	dx := sub(x, a)
	dy := sub(y, b)
	supply := num("s" + p)
	var n biguint
	if supply == Big(0) {
		n = sub(BigSqrt(mul(dx, dy)), Big(1000))
		issue(p, ZeroBytes(20), Big(1000))
	} else {
		n = min(mul(dx, supply)/a, mul(dy, supply)/b)
	}
	Assert(n > Big(0), "UniswapV2: INSUFFICIENT_LIQUIDITY_MINTED")
	issue(p, to, n)
	update(p, r, x, y, time)
	event("M" + p + caller + word(dx) + word(dy))
	return n
}
func burn(p, caller, to bytes, time uint64) (biguint, biguint) {
	r := pool(p)
	x, y := balances(p, r)
	n := balance(p, p)
	supply := num("s" + p)
	a := mul(n, x) / supply
	b := mul(n, y) / supply
	Assert(a > Big(0) && b > Big(0), "insufficient burn")
	BoxPut("b"+p+p, ZeroBytes(32))
	BoxPut("s"+p, word(sub(supply, n)))
	event("T" + p + p + ZeroBytes(20) + word(n))
	move(r[:20], p, to, a, true)
	move(r[20:40], p, to, b, true)
	x, y = balances(p, r)
	update(p, r, x, y, time)
	event("B" + p + caller + to + word(a) + word(b))
	return a, b
}

// All attached transfers in these fixtures are single ERC20 moves.
// During a flash swap this runs after payment and before checking K.
func attached(payment bytes) {
	if len(payment) != 0 {
		Assert(len(payment) == 92, "transfer width")
		move(payment[:20], payment[20:40], payment[40:60], BigBytes(payment[60:]), true)
	}
}
func excess(x, y biguint) biguint          { return max(x, y) - y }
func adjusted(x, incoming biguint) biguint { return sub(mul(x, Big(1000)), mul(incoming, Big(3))) }
func swap(p, caller, to bytes, out0, out1 biguint, time uint64, callback bytes) {
	r := pool(p)
	a, b := reserves(r)
	Assert(out0 > Big(0) || out1 > Big(0), "empty swap")
	Assert(out0 < a && out1 < b, "UniswapV2: INSUFFICIENT_LIQUIDITY")
	Assert(to != r[:20] && to != r[20:40], "invalid recipient")
	if out0 > Big(0) {
		move(r[:20], p, to, out0, true)
	}
	if out1 > Big(0) {
		move(r[20:40], p, to, out1, true)
	}
	attached(callback)
	x, y := balances(p, r)
	i := excess(x, a-out0)
	j := excess(y, b-out1)
	Assert(i > Big(0) || j > Big(0), "UniswapV2: INSUFFICIENT_INPUT_AMOUNT")
	Assert(mul(adjusted(x, i), adjusted(y, j)) >= a*b*Big(1000000), "UniswapV2: K")
	update(p, r, x, y, time)
	event("W" + p + caller + to + word(i) + word(j) + word(out0) + word(out1))
}

// Router01. The fixture normalizes ETH to WETH and permits to approvals.
func oriented(p, a bytes) (biguint, biguint) {
	r := pool(p)
	x, y := reserves(r)
	if a == r[:20] {
		return x, y
	}
	return y, x
}
func quote(n, a, b biguint) biguint {
	Assert(n > Big(0) && a > Big(0) && b > Big(0), "invalid quote")
	return mul(n, b) / a
}
func deadline(d bytes, i, time uint64) {
	Assert(amount(d, i) >= Big(time), "UniswapV2Router: EXPIRED")
}
func addLiquidity(who, d bytes, time uint64) bytes {
	deadline(d, 7, time)
	a, b := addr(d, 0), addr(d, 1)
	p := lookup(a, b)
	if p == ZeroBytes(20) {
		p = create(a, b)
	}
	x, y := oriented(p, a)
	m, n := amount(d, 2), amount(d, 3)
	if x != Big(0) || y != Big(0) {
		if optimal := quote(m, x, y); optimal <= n {
			Assert(optimal >= amount(d, 5), ErrAmountB)
			n = optimal
		} else {
			m = quote(n, y, x)
			Assert(m <= amount(d, 2))
			Assert(m >= amount(d, 4), ErrAmountA)
		}
	}
	move(a, who, p, m, true)
	move(b, who, p, n, true)
	liquidity := mint(p, router, addr(d, 6), time)
	return word(m) + word(n) + word(liquidity)
}
func removeLiquidity(who, d bytes, time uint64) bytes {
	deadline(d, 6, time)
	a, b := addr(d, 0), addr(d, 1)
	p := lookup(a, b)
	Assert(p != ZeroBytes(20), ErrNoPair)
	spend(p, who, router, p, amount(d, 2))
	m, n := burn(p, router, addr(d, 5), time)
	if BigBytes(a) > BigBytes(b) {
		m, n = n, m
	}
	Assert(m >= amount(d, 3), ErrAmountA)
	Assert(n >= amount(d, 4), ErrAmountB)
	return word(m) + word(n)
}

func quoteSwap(a, b bytes, n biguint, forward bool) biguint {
	x, y := oriented(lookup(a, b), a)
	Assert(n > Big(0), "UniswapV2Library: INSUFFICIENT_INPUT_AMOUNT")
	Assert(x > Big(0) && y > Big(0), "no liquidity")
	if forward {
		feeAdjusted := mul(n, Big(997))
		return mul(feeAdjusted, y) / checked(x*Big(1000)+feeAdjusted)
	}
	return checked(mul(mul(x, n), Big(1000))/(sub(y, n)*Big(997)) + Big(1))
}

// Build every quote before transferring the input. Exact-output routes
// traverse the path backwards, rounding up separately for each pair.
func amounts(d bytes, count uint64, forward bool) bytes {
	n := amount(d, 0)
	values := word(n)
	for i := range 3 {
		if i+1 >= count {
			break
		}
		at := i + 6
		if !forward {
			at = count + 4 - i
		}
		n = quoteSwap(addr(d, at), addr(d, at+1), n, forward)
		if forward {
			values += word(n)
		} else {
			values = word(n) + values
		}
	}
	if forward {
		Assert(n >= amount(d, 1), "UniswapV2Router: INSUFFICIENT_OUTPUT_AMOUNT")
	} else {
		Assert(n <= amount(d, 1), "UniswapV2Router: EXCESSIVE_INPUT_AMOUNT")
	}
	return values
}
func route(who, d bytes, time uint64, forward bool) bytes {
	deadline(d, 4, time)
	Assert(amount(d, 2) == Big(160), "path offset")
	count := Narrow[uint64](amount(d, 5))
	Assert(count >= 2 && count <= 4 && len(d) == 192+32*count, "path length")
	values := amounts(d, count, forward)
	first := addr(d, 6)
	move(first, who, lookup(first, addr(d, 7)), amount(values, 0), true)
	for i := range 3 {
		if i+1 >= count {
			break
		}
		a, b := addr(d, 6+i), addr(d, 7+i)
		to := addr(d, 3)
		if i+2 < count {
			to = lookup(b, addr(d, 8+i))
		}
		x, y := Big(0), amount(values, i+1)
		if BigBytes(a) > BigBytes(b) {
			x, y = y, x
		}
		swap(lookup(a, b), router, to, x, y, time, "")
	}
	return word(Big(32)) + word(Big(count)) + values
}

func pairCall(p, who bytes, time uint64, sel, d, callback bytes) bytes {
	r := pool(p)
	switch sel {
	case FromHex("0902f1ac"):
		return r[40:136]
	case FromHex("0dfe1681"):
		return padded(r[:20])
	case FromHex("d21220a7"):
		return padded(r[20:40])
	case FromHex("c45a0155"):
		return padded(factory)
	case FromHex("313ce567"):
		return word(Big(18))
	case FromHex("18160ddd"):
		return word(num("s" + p))
	case FromHex("70a08231"):
		return word(balance(p, addr(d, 0)))
	case FromHex("dd62ed3e"):
		return word(num("a" + p + addr(d, 0) + addr(d, 1)))
	case FromHex("095ea7b3"):
		BoxPut("a"+p+who+addr(d, 0), arg(d, 1))
		event("A" + p + who + addr(d, 0) + arg(d, 1))
		return word(Big(1))
	case FromHex("a9059cbb"):
		move(p, who, addr(d, 0), amount(d, 1), false)
		return word(Big(1))
	case FromHex("23b872dd"):
		spend(p, addr(d, 0), who, addr(d, 1), amount(d, 2))
		return word(Big(1))
	case FromHex("6a627842"):
		return word(mint(p, who, addr(d, 0), time))
	case FromHex("89afcb44"):
		x, y := burn(p, who, addr(d, 0), time)
		return word(x) + word(y)
	case FromHex("022c0d9f"):
		off := Narrow[uint64](amount(d, 3))
		size := Narrow[uint64](BigBytes(Extract(d, off, 32)))
		Assert(off+32+size <= len(d))
		if size != 0 {
			Assert(len(callback) != 0 && callback[20:40] == addr(d, 2), "missing callback")
		} else {
			Assert(len(callback) == 0)
		}
		swap(p, who, addr(d, 2), amount(d, 0), amount(d, 1), time, callback)
		return ""
	}
	x, y := balances(p, r)
	if sel == FromHex("fff6cae9") {
		update(p, r, x, y, time)
		return ""
	}
	Assert(sel == FromHex("bc25cf77"), "unknown pair call")
	a, b := reserves(r)
	move(r[:20], p, addr(d, 0), sub(x, a), true)
	move(r[20:40], p, addr(d, 0), sub(y, b), true)
	return ""
}

func dispatch(who, target bytes, time uint64, data, callback bytes) bytes {
	Assert(len(data) >= 4, "empty calldata")
	sel := data[:4]
	d := data[4:]
	if target == factory {
		a, b := addr(d, 0), addr(d, 1)
		if sel == FromHex("c9c65396") {
			return padded(create(a, b))
		}
		Assert(sel == FromHex("e6a43905"), "unknown factory call")
		return padded(lookup(a, b))
	}
	if target == router {
		if sel == FromHex("e8e33700") {
			return addLiquidity(who, d, time)
		}
		if sel == FromHex("baa2abde") {
			return removeLiquidity(who, d, time)
		}
		Assert(sel == FromHex("38ed1739") || sel == FromHex("8803dbee"), "unknown router call")
		return route(who, d, time, sel == FromHex("38ed1739"))
	}
	return pairCall(target, who, time, sel, d, callback)
}

//tealgo:method
func Replay(who, target [20]byte, time uint64, data, before, callback bytes) bytes {
	Assert(txn.Sender == app.Creator, "only replay operator")
	attached(before)
	return dispatch(who[:], target[:], time, data, callback)
}
