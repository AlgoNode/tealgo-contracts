// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"
)

// Derive the entire opening inventory from transaction requests before
// executing any root. No receipts, predicted movements or return amounts.
type grant struct {
	Token, Owner, Spender, Limit []byte
}
type draw struct {
	grant
	Balance, Allowance, Remaining []byte
}

func (e *engine) demands(r *root, scaled bool) []grant {
	var out []grant
	add := func(token, owner, spender address, raw []byte, alreadyScaled bool) {
		n := bytes.Clone(raw)
		if token == weth && !e.rawWei && !alreadyScaled {
			scale(n, nativeScale)
		}
		if owner == zero || owner == router || e.Pairs[owner].Pair != zero || len(n) != 32 {
			panic("unexpected external account")
		}
		// Some expired orders name tokens outside the deployment inventory.
		if !slices.Contains(e.Tokens, token) {
			return
		}
		out = append(out, grant{token[:], owner[:], spender[:], n})
	}
	for _, xs := range [][]transfer{r.Before, r.During, r.After} {
		for _, x := range xs {
			if x.From != r.Root.From {
				panic("different transfer initiator")
			}
			owner, spender := x.From, zero
			switch {
			case bytes.HasPrefix(x.Input, selector("transferFrom(address,address,uint256)")):
				owner, spender = common.BytesToAddress(x.Input[4:36]), x.From
			case bytes.HasPrefix(x.Input, selector("transfer(address,uint256)")):
			default:
				panic("unhandled token method")
			}
			add(x.To, owner, spender, x.Input[len(x.Input)-32:], scaled)
		}
	}
	d := r.Root.Input
	arg := func(i int) []byte { return d[4+32*i : 36+32*i] }
	routerInput := func(tokenIndex, amountIndex int) {
		add(common.BytesToAddress(arg(tokenIndex)), r.Root.From, router, arg(amountIndex), false)
	}
	switch strings.TrimPrefix(r.Kind, "Router01.") {
	case "addLiquidity":
		routerInput(0, 2)
		routerInput(1, 3)
	case "addLiquidityETH":
		routerInput(0, 1)
	case "swapExactTokensForTokens", "swapExactTokensForETH":
		routerInput(6, 0)
	case "swapTokensForExactTokens", "swapTokensForExactETH":
		routerInput(6, 1)
	}
	return out
}

func (e *engine) openInventory(out, lane string) {
	e.external = true
	code := common.FromHex(contract(out, "asset", "Asset.sol", "FiniteAsset").EVM.DeployedBytecode.Object)
	if len(code) == 0 {
		panic("missing finite token")
	}
	db := e.cfg.State
	for _, token := range e.Tokens {
		if token != weth && !(token == shuf && e.lottery) {
			db.SetCode(token, code, 0)
		}
	}
	grants := map[string]grant{}
	var order []string
	e.replay(func(r *root) {
		if lane == "exact" && !exactPoolInput(r) {
			return
		}
		for _, g := range e.demands(r, false) {
			k := string(join(g.Token, g.Owner, g.Spender))
			if prev, ok := grants[k]; ok {
				n := new(big.Int).Add(new(big.Int).SetBytes(prev.Limit), new(big.Int).SetBytes(g.Limit))
				n.FillBytes(g.Limit)
			} else {
				order = append(order, k)
			}
			grants[k] = g
		}
	})
	f, err := os.Create(filepath.Join(out, lane+".grants"))
	check(err)
	defer f.Close()
	enc := json.NewEncoder(f)
	slices.Sort(order)
	for _, key := range order {
		g := grants[key]
		t, o, s := common.BytesToAddress(g.Token), common.BytesToAddress(g.Owner), common.BytesToAddress(g.Spender)
		n := new(big.Int).SetBytes(g.Limit)
		if n.Sign() == 0 {
			continue
		}
		if bytes.Equal(g.Limit, bytes.Repeat([]byte{0xff}, 32)) {
			panic(fmt.Sprintf("unbounded token request %x", key))
		}
		plus := func(v []byte) common.Hash {
			x := new(big.Int).Add(new(big.Int).SetBytes(v), n)
			if x.BitLen() > 256 {
				panic("inventory overflow")
			}
			return common.BigToHash(x)
		}
		bal, allow := uint64(1), uint64(2)
		if t == shuf && e.lottery {
			if s != zero {
				db.SetState(t, common.BytesToHash(hash(pad(s), hash(pad(o), word(allow)))), common.BigToHash(n))
				check(enc.Encode(g))
			}
			continue
		}
		if t == weth {
			bal, allow = 3, 4
			db.SetBalance(t, uint256.MustFromBig(plus(e.slot(t, 0)).Big()), 0)
		} else {
			db.SetState(t, common.Hash{}, plus(e.slot(t, 0)))
		}
		db.SetState(t, common.BytesToHash(hash(pad(o), word(bal))), plus(e.slot(t, 1, o)))
		if s != zero {
			db.SetState(t, common.BytesToHash(hash(pad(s), hash(pad(o), word(allow)))), common.BigToHash(n))
		}
		check(enc.Encode(g))
	}
	db.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
}

func (e *engine) beforeDraws(r *root, row *record) {
	for _, g := range e.demands(r, true) {
		t, o, s := common.BytesToAddress(g.Token), common.BytesToAddress(g.Owner), common.BytesToAddress(g.Spender)
		row.Draws = append(row.Draws, draw{grant: g, Balance: e.slot(t, 1, o), Allowance: e.slot(t, 2, o, s)})
	}
}
func (e *engine) afterDraws(row *record) {
	for i, d := range row.Draws {
		t, o, s := common.BytesToAddress(d.Token), common.BytesToAddress(d.Owner), common.BytesToAddress(d.Spender)
		left := e.slot(t, 2, o, s)
		row.Draws[i].Remaining = left
		if s != zero {
			spent := new(big.Int).Sub(new(big.Int).SetBytes(d.Allowance), new(big.Int).SetBytes(left))
			if spent.Sign() < 0 || spent.Cmp(new(big.Int).SetBytes(d.Limit)) > 0 || !row.OK && spent.Sign() != 0 {
				panic("invalid allowance transition")
			}
			if row.OK {
				e.allowance(row, t, o, s)
			}
		}
	}
}
