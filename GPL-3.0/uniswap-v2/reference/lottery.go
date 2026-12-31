// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"math/big"
	"path/filepath"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
)

type holder struct {
	Who, Amount []byte
	Index       uint64
	Draws       map[int]uint64
}
type actionSHUF struct {
	Block, Pos                       int
	From, To, Amount                 []byte
	Source, Enabled, After, ForceFee bool
	Left                             []byte `json:",omitempty"`
	Operator                         []byte `json:",omitempty"`
	Remainder                        []byte `json:",omitempty"`
}
type drawCheck struct {
	Input  actionSHUF
	Output [][]byte
}
type snapshotSHUF struct {
	Holders []holder
	Actions []actionSHUF
}

func (e *engine) lotteryCall(sender address, sig string, args ...[]byte) []byte {
	cfg := e.cfg
	cfg.Origin = sender
	out, _, err := runtime.Call(shuf, join(selector(sig), join(args...)), &cfg)
	if err != nil {
		panic(fmt.Sprintf("lottery %d %s %s %x %v %x", e.count, sig, sender, args, err, out))
	}
	cfg.State.Finalise(cfg.ChainConfig.Rules(cfg.BlockNumber, true, cfg.Time))
	return out
}
func (e *engine) startLottery(out string) {
	var s snapshotSHUF
	load(filepath.Join(out, "lottery.json"), &s)
	if len(s.Holders) < 512 {
		panic("incomplete lottery snapshot")
	}
	e.lottery = true
	e.actions = s.Actions
	code := common.FromHex(contract(out, "asset", "ShuffleAsset.sol", "ShuffleAsset").EVM.DeployedBytecode.Object)
	if len(code) == 0 {
		panic("missing SHUF")
	}
	e.cfg.State.SetCode(shuf, code, 0)
	for _, x := range s.Holders {
		who := pad(common.BytesToAddress(x.Who))
		e.lotteryCall(shuf, "seed(address,uint256,uint256,uint256)", who, who, x.Amount, word(x.Index))
		for k, n := range x.Draws {
			e.lotteryCall(shuf, "seedDraws(address,uint256,uint256)", who, word(uint64(k)), word(n))
		}
	}
	e.lotteryCall(shuf, "start()")
	// Only external operators have grants here. Router grants are prepared
	// separately from the ordered Uniswap requests.
	for _, op := range s.Actions {
		if len(op.Operator) == 0 {
			continue
		}
		owner, spender := common.BytesToAddress(op.From), common.BytesToAddress(op.Operator)
		key := common.BytesToHash(hash(pad(spender), hash(pad(owner), word(2))))
		v := new(big.Int).SetBytes(e.slot(shuf, 2, owner, spender))
		n := new(big.Int).SetBytes(op.Amount)
		if len(op.Remainder) > 0 {
			n.SetBytes(e.slot(shuf, 0))
		}
		e.cfg.State.SetState(shuf, key, common.BigToHash(v.Add(v, n)))
	}
	e.cfg.State.Finalise(e.cfg.ChainConfig.Rules(e.cfg.BlockNumber, true, e.cfg.Time))
}
func (e *engine) advanceLottery(r *root) {
	for len(e.actions) > 0 {
		x := e.actions[0]
		if x.Block > r.Block || x.Block == r.Block && (x.Pos > r.TxPos || x.Pos == r.TxPos && x.After) {
			break
		}
		e.actions = e.actions[1:]
		a := e.mapped(common.BytesToAddress(x.From))
		if len(x.To) == 0 {
			bit := func(b bool) []byte {
				if b {
					return word(1)
				}
				return word(0)
			}
			e.lotteryCall(shuf, "exempt(address,bool,bool)", pad(a), bit(x.Source), bit(x.Enabled))
		} else {
			if len(x.Remainder) > 0 {
				// This outside sale reads the wallet balance and leaves one base unit.
				// Apply the same rule to the amount credited by the scaled swap.
				v := new(big.Int).SetBytes(e.slot(shuf, 1, a))
				v.Sub(v, new(big.Int).SetBytes(x.Remainder))
				if v.Sign() <= 0 || e.rawWei && !bytes.Equal(x.Amount, v.FillBytes(make([]byte, 32))) {
					panic("SHUF balance sweep")
				}
				x.Amount = v.FillBytes(make([]byte, 32))
			}
			dst := pad(e.mapped(common.BytesToAddress(x.To)))
			var v []byte
			if len(x.Operator) > 0 {
				spender := common.BytesToAddress(x.Operator)
				v = e.lotteryCall(spender, "transferFrom(address,address,uint256)", pad(a), dst, x.Amount)
				x.Left = e.slot(shuf, 2, a, spender)
			} else {
				sig := "transfer(address,uint256)"
				if x.ForceFee {
					sig = "transferWithFee(address,uint256)"
				}
				v = e.lotteryCall(a, sig, dst, x.Amount)
			}
			if !bytes.Equal(v, word(1)) {
				panic("outside transfer failed")
			}
		}
		e.ambient = append(e.ambient, x)
	}
}
