//go:build goavm_m0

// SPDX-License-Identifier: MIT

// Made by tools/contracts from the ledger tests of the compiler. Do not edit.

package logic

import (
	"math/big"
)

func power(n int) []byte {
	b := make([]byte, 32)
	if n >= 0 {
		new(big.Int).Lsh(big.NewInt(1), uint(n)).FillBytes(b)
	}
	return b
}

// Independent integer model of the successful public route. Keep flooring
// at each division, including the two separate scale divisions.
func referenceD(a [][]byte) string {
	var v [6]*big.Int
	for i, b := range a {
		v[i] = new(big.Int).SetBytes(b)
	}
	x, y, lo, hi, l, h := v[0], v[1], v[2], v[3], v[4], v[5]
	scale := big.NewInt(1000000000)
	mul := func(xs ...*big.Int) *big.Int {
		n := big.NewInt(1)
		for _, x := range xs {
			n.Mul(n, x)
		}
		return n
	}
	d := mul(x, x, lo)
	d.Quo(d, scale).Quo(d, scale)
	d.Add(d, new(big.Int).Quo(mul(y, y), hi))
	cross := func(k int64) *big.Int { n := mul(big.NewInt(k), x, y, l); return n.Quo(n, h).Quo(n, scale) }
	d.Add(d, cross(2))
	d.Add(d, new(big.Int).Quo(mul(big.NewInt(4), x, y), scale))
	d.Sub(d, cross(4))
	d.Mul(d, scale)
	d.Sqrt(d)
	return string(append(unhex("151f7c75"), d.FillBytes(make([]byte, 32))...))
}
