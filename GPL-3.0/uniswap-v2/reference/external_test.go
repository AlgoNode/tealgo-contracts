// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
)

// Use the same fixed inventory policy in original wei. Only the EVM can
// represent the largest payments. SQL compares emitted movements with the
// independent Ethereum log population after this run completes.
func TestExternalTransfers(t *testing.T) {
	dir := os.Getenv("M16_EXTERNAL_AUDIT")
	if dir == "" {
		t.Skip("needs the logs of the external transfers")
	}
	e := newEngine(dir, openFixture(filepath.Join(os.Getenv("UNI_HISTORY"), "fixture")))
	assets := os.Getenv("M16_ASSETS")
	e.lottery = os.Getenv("UNI_LOTTERY") == "1"
	e.configure(dir, assets)
	e.enableNative(assets)
	e.rawWei = true
	if e.lottery {
		e.startLottery(dir)
	}
	e.openInventory(dir, "raw")
	create := func(name string) *json.Encoder {
		f, err := os.Create(filepath.Join(dir, name))
		check(err)
		t.Cleanup(func() { check(f.Close()) })
		return json.NewEncoder(f)
	}
	e.encoder = create("raw.jsonl")
	e.moves = create("raw.moves")
	e.replay(func(r *root) {
		if e.count == 10 {
			testExternalDebit(t, e, r)
		}
		r.Blocked = zero
		e.root(r)
	})
	if e.lottery {
		e.checkCoverage()
	}
	if e.count != 1117 || e.success-e.discard != 984 || e.parent != nil {
		t.Fatal(e.count, e.success, e.discard)
	}
}

func TestExternalGrantInputs(t *testing.T) {
	owner, operator, dst := common.HexToAddress("01"), common.HexToAddress("02"), common.HexToAddress("03")
	e := &engine{fixture: &fixture{Tokens: []address{usdc, weth}}}
	r := &root{Kind: "pair.swap"}
	r.Root.From = operator
	r.Before = []transfer{{From: operator, To: usdc, Input: join(selector("transferFrom(address,address,uint256)"), pad(owner), pad(dst), word(90))}}
	g := e.demands(r, false)
	if len(g) != 1 || !bytes.Equal(g[0].Owner, owner[:]) || !bytes.Equal(g[0].Spender, operator[:]) || !bytes.Equal(g[0].Limit, word(90)) {
		t.Fatal("lost original authority", g)
	}
	r.Before[0].Input = join(selector("transfer(address,uint256)"), pad(dst), word(12))
	g = e.demands(r, false)
	if len(g) != 1 || !bytes.Equal(g[0].Owner, operator[:]) || !bytes.Equal(g[0].Spender, zero[:]) {
		t.Fatal("direct transfer gained a spender")
	}
	// Exact output contributes the maximum input to the finite grant.
	// A smaller fill must leave the unused allowance available.
	r = &root{Kind: "Router01.swapTokensForExactTokens"}
	r.Root.From = owner
	r.Root.Input = join(selector(exactOut), word(20), word(90*nativeScale), word(160), pad(dst), word(2000), word(2), pad(weth), pad(usdc))
	g = e.demands(r, false)
	if len(g) != 1 || !bytes.Equal(g[0].Owner, owner[:]) || !bytes.Equal(g[0].Spender, router[:]) || !bytes.Equal(g[0].Limit, word(90)) {
		t.Fatal("wrong request cap", g)
	}
}

// Exercise the independent EVM peer as well. A transfer with no allowance
// or insufficient inventory must fail without manufacturing the shortfall.
func testExternalDebit(t *testing.T, e *engine, r *root) {
	trial := *e
	trial.cfg.State = e.cfg.State.Copy()
	x := r.Before[0]
	owner, spender, to := common.BytesToAddress(x.Input[4:36]), x.From, common.BytesToAddress(x.Input[36:68])
	balance := trial.slot(x.To, 1, owner)
	cap := trial.slot(x.To, 2, owner, spender)
	if !bytes.Equal(cap, x.Input[68:]) || bytes.Compare(balance, cap) <= 0 {
		t.Fatal("expected an exhaustible allowance")
	}
	checkCall := func(sender address, input []byte, ok bool) {
		trial.cfg.Origin = sender
		out, _, err := runtime.Call(x.To, input, &trial.cfg)
		if (err == nil) != ok || ok && !bytes.Equal(out, word(1)) {
			t.Fatal("unexpected external transfer result", sender, err)
		}
		trial.cfg.State.Finalise(trial.cfg.ChainConfig.Rules(trial.cfg.BlockNumber, true, trial.cfg.Time))
	}
	inc := func(n []byte) []byte {
		return new(big.Int).Add(new(big.Int).SetBytes(n), big.NewInt(1)).FillBytes(make([]byte, 32))
	}
	checkCall(router, x.Input, false)
	checkCall(spender, join(x.Input[:68], inc(cap)), false)
	checkCall(owner, join(selector("transfer(address,uint256)"), pad(to), inc(balance)), false)
	if !bytes.Equal(trial.slot(x.To, 1, owner), balance) || !bytes.Equal(trial.slot(x.To, 2, owner, spender), cap) {
		t.Fatal("failed transfer changed token state")
	}
	checkCall(spender, x.Input, true)
	checkCall(spender, x.Input, false)
	if !bytes.Equal(trial.slot(x.To, 2, owner, spender), word(0)) {
		t.Fatal("grant replenished")
	}
}
