// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"math/big"
	"os"
	"path/filepath"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// The AVM has no Ethereum gas meter. Run a second, isolated experiment for
// the signed gas envelopes, without changing the AVM workload or its prices.
type envelope struct {
	Limit, Available, Left uint64
	Failure                string
	Output                 []byte
	Control                []byte
}

func (e *engine) gasCheck(r *root) *envelope {
	tx, ok := e.gas[r.Tx]
	if !ok {
		return nil
	}
	delete(e.gas, r.Tx)
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	check(err)
	cfg := runtime.Config{
		Origin: r.Root.From, ChainConfig: params.MainnetChainConfig,
		BlockNumber: big.NewInt(int64(r.Block)), Time: e.Times[r.Block],
		State: db, Value: hexutil.MustDecodeBig(r.Root.Value),
		GasPrice: tx.GasPrice(), Difficulty: new(big.Int),
	}
	value := uint256.MustFromBig(cfg.Value)
	db.SetBalance(cfg.Origin, value, 0)
	install := func(a address, key string) {
		b, err := os.ReadFile(filepath.Join(e.inputs, key+".code"))
		check(err)
		db.SetCode(a, b, 0)
	}
	install(router, "f164")
	install(factory, "5c69")
	install(weth, "c02a")
	set := func(a address, k, v []byte) { db.SetState(a, common.BytesToHash(k), common.BytesToHash(v)) }
	cap := tx.Gas()
	rules := cfg.ChainConfig.Rules(cfg.BlockNumber, false, cfg.Time)
	sender, err := types.Sender(types.NewEIP155Signer(big.NewInt(1)), tx)
	check(err)
	intrinsic, err := core.IntrinsicGas(tx.Data(), nil, nil, sender, tx.To(), uint256.MustFromBig(tx.Value()), rules)
	check(err)
	if cap < intrinsic {
		panic("invalid transaction gas limit")
	}
	cap -= intrinsic
	if r.Who == "eoa" {
		if sender != cfg.Origin || *tx.To() != r.Root.To || tx.Value().Cmp(cfg.Value) != 0 || !bytes.Equal(tx.Data(), r.Root.Input) {
			panic("signed transaction differs from root")
		}
	} else if *tx.To() != cfg.Origin || r.Kind != "Router01.addLiquidityETH" {
		panic("unexpected gas-limited integrator")
	}
	switch r.Kind {
	case "pair.0x":
		install(r.Root.To, "b4e1")
	case "Router01.swapExactETHForTokens":
		// Original Router01 computes the CREATE2 address itself. Re-key the
		// prior pair state and ERC20 balances at their deployed addresses.
		token := common.BytesToAddress(r.Root.Input[len(r.Root.Input)-20:])
		pair := e.ByTokens[tokens(weth, token)]
		install(token, "2b59")
		install(pair, "b4e1")
		for _, n := range []uint64{5, 6, 7, 8, 9, 10, 12} {
			set(pair, word(n), e.slot(pair, n))
		}
		set(weth, hash(pad(pair), word(3)), e.slot(weth, 1, pair))
		set(token, hash(pad(pair), word(0)), e.slot(token, 1, pair))
		// Worked out from the earlier transfers of HEX.
		set(token, hash(pad(r.Root.From), word(0)), word(57796285))
	case "Router01.addLiquidityETH":
		// Even giving the router every gas unit left after intrinsic costs
		// cannot cover CREATE2's code deposit. The external ERC20 is touched
		// only in the generous-gas control, after pair creation.
		token := common.BytesToAddress(r.Root.Input[4:36])
		db.SetCode(token, e.cfg.State.GetCode(weth), 0)
		if e.alias[e.ByTokens[tokens(token, weth)]] != zero {
			panic("pair already deployed")
		}
	default:
		panic(r.Kind)
	}
	db.Finalise(rules)
	result := &envelope{Limit: tx.Gas(), Available: cap}
	var exhausted bool
	cfg.EVMConfig.Tracer = &tracing.Hooks{OnExit: func(_ int, _ []byte, _ uint64, err error, _ bool) {
		if errors.Is(err, vm.ErrOutOfGas) || errors.Is(err, vm.ErrCodeStoreOutOfGas) {
			exhausted = true
		}
	}}
	cfg.GasLimit = cap
	cfg.State = db.Copy()
	// runtime.Call defaults zero to infinite. Call the VM directly so a
	// value-only 21,000 gas transaction really has zero execution budget.
	run := runtime.NewEnv(&cfg)
	output, remaining, err := run.Call(cfg.Origin, r.Root.To, r.Root.Input, vm.NewGasBudget(cap, 0), value)
	if !exhausted || err == nil {
		panic("gas bound did not exhaust a call")
	}
	result.Output, result.Left, result.Failure = output, remaining.ExecutionGas, err.Error()
	cfg.EVMConfig.Tracer = nil
	cfg.State = db.Copy()
	cfg.GasLimit = 5000000
	result.Control, _, err = runtime.Call(r.Root.To, r.Root.Input, &cfg)
	if r.Kind == "pair.0x" {
		if !errors.Is(err, vm.ErrExecutionReverted) {
			panic("unexpected empty-call control")
		}
	} else {
		check(err)
	}
	return result
}
