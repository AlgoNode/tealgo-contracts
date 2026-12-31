// SPDX-License-Identifier: AGPL-3.0-only
// Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
// License: GNU Affero General Public License version 3 (AGPL-3.0) with
// additional terms. The original changed its license files between the revisions
// of the contracts, so this package has both: the files ../LICENSE and
// ../LICENSE-ADDITIONAL-TERMS.md, and the file ../LICENSE-2025. It comes without any warranty. The additional terms
// give no right to use the Biatec trademarks.
// Source: contracts/BiatecClammPool.algo.ts at 76d847ea and 4e2fd246.
// Changed on 2026-12-26 to 2026-12-28: rewritten in TealGo.

//tealgo:package
package pool

// The formulas of the pool, on 32-byte numbers in base scale.

// Constants for math on 32-byte numbers. One is 1.0 in base scale.
func Zero() legacyuint     { return LegacyBytes("") }
func Two() legacyuint      { return LegacyBytes("\x02") }
func Thousand() legacyuint { return LegacyBytes("\x03\xe8") }
func One() legacyuint      { return LegacyBytes("\x3b\x9a\xca\x00") }

// Distributed is the liquidity of all tokens outside of this application.
func Distributed(lp uint64, deposit legacyuint) legacyuint {
	return (Legacy(Supply) - (Legacy(holding(lp)) - deposit)) * Thousand()
}

func Flat(x, y, price legacyuint) legacyuint { return x*price/One() + y }

// Root is the square root of the discriminant of the equation for liquidity.
// Checking every operand would cost more than one call may spend. None of the
// inputs has more than 32 bytes, so a product of two always fits, and a part of
// a sum is never longer than all of it. The checks that are left can fail.
func Root(x, y, low, high, lowRoot, highRoot biguint) legacyuint {
	base := BigBytes("\x3b\x9a\xca\x00")
	first := limit(x*x*low) / base / base
	second := y * y / high
	third := limit(limit(BigBytes("\x02")*x*y)*lowRoot) / highRoot / base
	product := limit(BigBytes("\x04") * x * y)
	fourth := product / base
	fifth := limit(product*lowRoot) / highRoot / base
	d := limit(first+second+third+fourth) - fifth
	return LegacyBytes(Magnitude(BigSqrt(limit(base * d))))
}

func limit(n biguint) biguint {
	Assert(len(Magnitude(n)) <= 64, "operand width")
	return n
}

func Plain(n legacyuint) biguint { return BigBytes(Magnitude(n)) }

// Solve finds the liquidity from that root.
func Solve(x, y, low, high, d legacyuint) legacyuint {
	sum := x*low/One() + y*One()/high
	ratio := Two() * low * One() / high
	if Two()*One() > ratio {
		return One() * (sum + d) / (Two()*One() - ratio)
	}
	return One() * (sum - d) / (ratio - Two()*One())
}

func Spot(x, y, low, high, liquidity legacyuint) legacyuint {
	if low == high {
		return low * low / One()
	}
	p := liquidity * low / One()
	q := liquidity * One() / high
	return (y + p) * One() / (x + q)
}

// SellA is the amount of asset B for a deposit of asset A.
func SellA(in, x, y, low, high, liquidity legacyuint) legacyuint {
	if low == high {
		return in * low * low / One() / One()
	}
	p := low * high / One() * in / One() * liquidity / One()
	bd := high * in / One()
	p += bd * y / One()
	q := bd + high*x/One() + liquidity
	Assert(q > Zero(), ErrNoLiquidity)
	return p * One() / q
}

// SellB is the amount of asset A for a deposit of asset B.
func SellB(in, x, y, low, high, liquidity legacyuint) legacyuint {
	if low == high {
		return in * One() * One() / low / low
	}
	bd := high * in / One()
	p := in*liquidity/One() + bd*x/One()
	q := low*high/One()*liquidity/One() + bd + high*y/One()
	Assert(q > Zero(), ErrNoLiquidity)
	return p * One() / q
}

func Portion(share, balance, liquidity legacyuint) legacyuint {
	Assert(liquidity > Zero(), ErrNoLiquidity)
	return balance * share / liquidity
}

// Match is the deposit of one asset that goes with another.
func Match(in, other, balance, against legacyuint) legacyuint {
	if against > Zero() {
		return in * balance / against
	}
	return other
}
