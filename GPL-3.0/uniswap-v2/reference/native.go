// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/holiman/uint256"
)

// The native campaign uses eleven decimal places for ETH. Other tokens retain
// their original units. LP amounts follow each holder’s position.
const nativeScale = 10_000_000

func scale(x []byte, divisor int64) {
	v := new(big.Int).SetBytes(x)
	v.Quo(v, big.NewInt(divisor)).FillBytes(x)
}
func (e *engine) enableNative(dir string) {
	code, err := os.ReadFile(filepath.Join(dir, "c02a.code"))
	check(err)
	e.cfg.State.SetCode(weth, code, 0)
	e.native = true
}

// Translate quantities before execution. The original signed inputs have
// already been authenticated by adapt. Do not copy any reference outputs.
func (e *engine) denominate(r *root, d []byte, approval *root) []byte {
	d = bytes.Clone(d)
	arg := func(i int) []byte { return d[4+32*i : 36+32*i] }
	addr := func(i int) address { return common.BytesToAddress(arg(i)) }
	eth := func(i int) { scale(arg(i), nativeScale) }
	// Preserve the fraction of a holder's LP position being spent. Locked
	// minimum liquidity makes a constant divisor inaccurate on small pools.
	lp := func(i int, id, owner address) {
		v := new(big.Int).SetBytes(arg(i))
		if v.BitLen() == 256 {
			return
		}
		old := new(big.Int).SetBytes(e.baseline.slot(id, 1, owner))
		if old.Sign() > 0 {
			held := new(big.Int).SetBytes(e.slot(id, 1, owner))
			v.Mul(v, held).Quo(v, old).FillBytes(arg(i))
		} else if pair := e.Pairs[id]; pair.Token0 == weth || pair.Token1 == weth {
			panic("cannot rebase empty LP position")
		}
	}
	pair := e.Pairs[r.Root.To]
	switch r.Kind {
	case "Router01.addLiquidity", "Router01.addLiquidityETH":
		for i := range 2 {
			if addr(i) == weth {
				eth(2 + i)
				eth(4 + i)
			}
		}
	case "Router01.removeLiquidity", "Router01.removeLiquidityWithPermit", "Router01.removeLiquidityETHWithPermit":
		lp(2, e.ByTokens[tokens(addr(0), addr(1))], r.Root.From)
		if approval != nil {
			copy(approval.Root.Input[36:], arg(2))
		}
		for i := range 2 {
			if addr(i) == weth {
				eth(3 + i)
			}
		}
	case "pair.transfer", "pair.approve", "pair.transferFrom":
		owner := r.Root.From
		if r.Kind == "pair.transferFrom" {
			owner = addr(0)
		}
		lp((len(d)-4)/32-1, r.Root.To, owner)
	case "pair.swap":
		if len(r.Before) == 1 {
			x := r.Before[0]
			amount := new(big.Int).SetBytes(x.Input[len(x.Input)-32:])
			i := 0
			if x.To == pair.Token0 {
				i = 1
			}
			prev := e.baseline.quote(r.Root.To, i, amount)
			if x.To == weth {
				amount.Quo(amount, big.NewInt(nativeScale))
			}
			next := e.quote(r.Root.To, i, amount)
			v := new(big.Int).SetBytes(arg(i))
			v.Mul(v, next).Quo(v, prev).FillBytes(arg(i))
		} else {
			if pair.Token0 == weth {
				eth(0)
			}
			if pair.Token1 == weth {
				eth(1)
			}
		}
	default:
		if strings.HasPrefix(r.Kind, "Router01.swap") {
			first := 0
			if bytes.HasPrefix(d, selector(exactOut)) {
				first = 1
			}
			if addr(6) == weth {
				eth(first)
			}
			if common.BytesToAddress(d[len(d)-20:]) == weth {
				eth(1 - first)
			}
		}
	}
	for _, xs := range [][]transfer{r.Before, r.During, r.After} {
		for i, x := range xs {
			if x.To == weth {
				xs[i].Input = bytes.Clone(x.Input)
				scale(xs[i].Input[len(x.Input)-32:], nativeScale)
			}
		}
	}
	return d
}

// Keep the normalized fields for the ledger clients. Execute the Solidity
// native entry point itself, with msg.value and an accepting recipient.
func nativeInput(row *record, payment *big.Int) ([]byte, address) {
	d := row.Data
	arg := func(i int) []byte { return d[4+32*i : 36+32*i] }
	method := strings.TrimPrefix(row.Kind, "Router01.")
	value := func(i int) { payment.SetBytes(arg(i)) }
	switch method {
	case "addLiquidityETH":
		value(3)
		return join(selector("addLiquidityETH(address,uint256,uint256,uint256,address,uint256)"), arg(0), arg(2), d[132:]), common.BytesToAddress(row.Sender)
	case "removeLiquidityETHWithPermit":
		return join(selector("removeLiquidityETH(address,uint256,uint256,uint256,address,uint256)"), arg(0), d[68:]), common.BytesToAddress(arg(5))
	case "swapExactETHForTokens", "swapETHForExactTokens":
		i := 0
		if method == "swapETHForExactTokens" {
			i = 1
		}
		value(i)
		return join(selector(method+"(uint256,address[],address,uint256)"), arg(1-i), word(128), d[100:]), common.BytesToAddress(row.Sender)
	case "swapExactTokensForETH", "swapTokensForExactETH":
		return join(selector(method+"(uint256,uint256,address[],address,uint256)"), d[4:]), common.BytesToAddress(arg(3))
	default:
		panic(method)
	}
}

func (e *engine) settle(row *record, r *root) ([]byte, error) {
	if len(r.Before)+len(r.After)+len(r.During) != 0 {
		panic("unexpected native subcalls")
	}
	payment := new(big.Int)
	input, receiver := nativeInput(row, payment)
	if payment.IsUint64() {
		row.Payment = payment.Uint64()
	} else if !e.rawWei {
		panic("payment overflow")
	}
	db := e.cfg.State
	cfg := e.cfg
	cfg.Origin = r.Root.From
	cfg.Value = payment
	db.SetBalance(cfg.Origin, uint256.MustFromBig(payment), 0)
	if receiver != cfg.Origin {
		db.SetBalance(receiver, uint256.NewInt(0), 0)
	}
	code := db.GetCode(receiver)
	db.SetCode(receiver, nil, 0)
	before := db.GetBalance(weth).ToBig()
	out, _, err := runtime.Call(router, e.rewrite(input, 4, e.mapped), &cfg)
	db.SetCode(receiver, code, 0)
	if err == nil {
		amount := db.GetBalance(receiver).ToBig()
		if !db.GetBalance(router).IsZero() || new(big.Int).Add(db.GetBalance(weth).ToBig(), amount).Cmp(new(big.Int).Add(before, cfg.Value)) != 0 {
			panic("unbalanced native settlement")
		}
		if amount.IsUint64() {
			row.Settled = amount.Uint64()
		} else if !e.rawWei {
			panic("payout overflow")
		}
	}
	return out, err
}

// Explicitly deposit any missing inventory for non-native WETH inputs.
// The signed runners perform the same deposits. Pool and router accounts
// receive no discretionary credit.
func (e *engine) provisionWETH(r *root, row *record) {
	var owner address
	var n []byte
	if b := row.Before; len(b) > 0 && common.BytesToAddress(b[:20]) == weth {
		owner = common.BytesToAddress(b[20:40])
		n = b[60:]
	} else if r.Root.To == router {
		d := row.Data
		arg := func(i int) []byte { return d[4+32*i : 36+32*i] }
		owner = r.Root.From
		switch r.Kind {
		case "Router01.addLiquidity":
			for i := range 2 {
				if common.BytesToAddress(arg(i)) == weth {
					n = arg(2 + i)
				}
			}
		case "Router01.swapExactTokensForTokens", "Router01.swapTokensForExactTokens":
			if common.BytesToAddress(arg(6)) == weth {
				n = arg(0)
				if r.Kind == "Router01.swapTokensForExactTokens" {
					n = arg(1)
				}
			}
		}
	}
	if n == nil {
		return
	}
	db := e.cfg.State
	amount := new(big.Int).SetBytes(n)
	need := new(big.Int).Sub(amount, new(big.Int).SetBytes(e.slot(weth, 1, owner)))
	if need.Sign() > 0 {
		cfg := e.cfg
		cfg.Origin = e.mapped(owner)
		cfg.Value = need
		db.SetBalance(cfg.Origin, uint256.MustFromBig(need), 0)
		_, _, err := runtime.Call(weth, selector("deposit()"), &cfg)
		check(err)
	}
	spender := e.mapped(r.Root.From)
	if r.Root.To == router {
		spender = router
	}
	if spender != e.mapped(owner) {
		db.SetState(weth, common.BytesToHash(hash(pad(spender), hash(pad(e.mapped(owner)), word(4)))), common.BytesToHash(n))
	}
}

// Pair.swap takes a caller-computed output. Preserve its ratio to the
// fee-adjusted quote at the two pre-call reserve levels.
func (e *engine) quote(pair address, out int, n *big.Int) *big.Int {
	r := e.slot(pair, 8)
	reserve := func(i int) *big.Int { return new(big.Int).SetBytes(r[18-14*i : 32-14*i]) }
	input := new(big.Int).Mul(n, big.NewInt(997))
	num := new(big.Int).Mul(input, reserve(out))
	return num.Quo(num, new(big.Int).Add(new(big.Int).Mul(reserve(1-out), big.NewInt(1000)), input))
}

// The isolated pool fits at one native unit per wei. Replay its complete
// three-call history on a fresh factory, preserving all minima and LP units.
func exactPool(out, fixtureDir, assets string) {
	e := newEngine(out, openFixture(fixtureDir))
	e.enableNative(assets)
	e.trace = true
	e.nonces = map[[2]address]uint64{}
	stream := func(ext string) *os.File {
		f, err := os.Create(filepath.Join(out, "exact."+ext))
		check(err)
		return f
	}
	rows, moves := stream("jsonl"), stream("moves")
	defer rows.Close()
	defer moves.Close()
	e.encoder = json.NewEncoder(rows)
	e.moves = json.NewEncoder(moves)
	if os.Getenv("UNI_EXTERNAL") == "1" {
		e.openInventory(out, "exact")
	}
	index := -1
	e.replay(func(r *root) {
		index++
		if !exactPoolInput(r) {
			return
		}
		e.count = index
		e.root(r)
	})
	if e.success != 3 || len(e.alias) != 1 || e.discard != 0 {
		panic("incomplete exact pool")
	}
}

func exactPoolInput(r *root) bool {
	token := common.HexToAddress("aec2e87e0a235266d9c5adc9deb4b2e29b54d009")
	return r.Root.To == router && len(r.Root.Input) >= 36 && common.BytesToAddress(r.Root.Input[4:36]) == token
}
