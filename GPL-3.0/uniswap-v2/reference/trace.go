// SPDX-License-Identifier: GPL-3.0-or-later
// Quotes Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.

package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

var shuf = common.HexToAddress("3a9fff453d50d4ac52a6890647b823379ba36b9e")
var dyt = common.HexToAddress("740623d2c797b7d8d1ecb98e9b4afcf99ec31e14")
var usdc = common.HexToAddress("a0b86991c6218b36c1d19d4a2e9eb0ce3606eb48")

type exemption struct {
	Block, Position hexutil.Uint64
	Topic           common.Hash
	Data            hexutil.Bytes
}
type update struct {
	Account       []byte
	From, Enabled bool
}

func (e *engine) configure(dir, inputs string) {
	e.trace = true
	e.inputs = inputs
	e.gas = map[string]*types.Transaction{}
	files, err := filepath.Glob(filepath.Join(inputs, "0x*.json"))
	check(err)
	for _, file := range files {
		var tx types.Transaction
		load(file, &tx)
		e.gas[tx.Hash().Hex()] = &tx
	}
	if len(e.gas) != 11 {
		panic("incomplete signed gas inputs")
	}
	if !e.lottery {
		load(filepath.Join(inputs, "winners.json"), &e.winners)
	}
	e.nonces = map[[2]address]uint64{}
	if !e.lottery {
		load(filepath.Join(inputs, "exempt.json"), &e.changes)
	}
	code := common.FromHex(contract(dir, "asset", "Asset.sol", "Asset").EVM.DeployedBytecode.Object)
	for i, a := range []address{usdc, shuf, dyt} {
		if e.lottery && a == shuf {
			continue
		}
		e.cfg.State.SetCode(a, code, 0)
		e.cfg.State.SetState(a, common.BytesToHash(word(3)), common.BytesToHash(word(uint64(i))))
	}
}

func (e *engine) advance(r *root, row *record) {
	// Winner selection belongs to the external SHUF contract. No event survives a reverted frame.
	winner := e.winners[r.Tx]
	if winner == zero {
		winner = common.HexToAddress("dead")
	}
	e.cfg.State.SetState(shuf, common.BytesToHash(word(7)), common.BytesToHash(pad(e.mapped(winner))))
	for len(e.changes) > 0 {
		x := e.changes[0]
		if int(x.Block) > r.Block || int(x.Block) == r.Block && int(x.Position) >= r.TxPos {
			break
		}
		e.changes = e.changes[1:]
		slot := uint64(4)
		switch x.Topic {
		case common.BytesToHash(hash([]byte("WhitelistFrom(address,bool)"))):
		case common.BytesToHash(hash([]byte("WhitelistTo(address,bool)"))):
			slot = 5
		default:
			panic("unknown exemption")
		}
		a := common.BytesToAddress(x.Data[:32])
		if _, ok := e.Pairs[a]; ok && e.alias[a] == zero {
			panic("unmapped exemption")
		}
		row.Changes = append(row.Changes, update{a[:], slot == 4, x.Data[63] != 0})
		e.cfg.State.SetState(shuf, common.BytesToHash(hash(pad(e.mapped(a)), word(slot))), common.BytesToHash(x.Data[32:]))
	}
	if r.Blocked != zero {
		row.Blocked = r.Blocked[:]
		e.cfg.State.SetState(r.Blocked, common.BytesToHash(word(6)), common.BytesToHash(word(1)))
	}
}

// A frame can consume its own earlier writes even when its parent ultimately
// reverts. A failed transfer or a failed sibling has no visible writes.
func visible(path, next []int, t tree) bool {
	for _, q := range t.Err {
		if under(path, q) && (!under(next, q) || len(q) == len(path)) {
			return false
		}
	}
	return true
}
func (f *fixture) frames(rs []*root, t tree) {
	for i, r := range rs {
		path := r.Root.TraceAddress
		for _, q := range t.Err {
			if len(q) < len(path) && under(path, q) {
				r.Frame = true
				if i+1 < len(rs) && under(rs[i+1].Root.TraceAddress, q) {
					r.Hold = true
				}
			}
			// Pair.swap's first child is the output-token transfer. Replay an
			// independently observed failure at that boundary, never at the root.
			if r.Kind == "pair.swap" && slices.Equal(q, append(slices.Clone(path), 0)) {
				p := f.Pairs[r.Root.To]
				r.Blocked = p.Token0
				if bytes.Equal(r.Root.Input[4:36], word(0)) {
					r.Blocked = p.Token1
				}
				if r.Blocked != shuf && r.Blocked != usdc {
					panic("unexpected failed output token")
				}
			}
		}
	}
}

const permitSig = "removeLiquidityWithPermit(address,address,uint256,uint256,uint256,address,uint256,bool,uint8,bytes32,bytes32)"

// Verify against the original EIP-712 domain before adapting the application
// addresses. The mapped pair and router cannot reuse the mainnet signature.
func (f *fixture) validPermit(pair, owner address, amount, x []byte) bool {
	key := [2]address{pair, owner}
	domain := hash(hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)")), hash([]byte("Uniswap V2")), hash([]byte("1")), word(1), pad(pair))
	permit := hash(hash([]byte("Permit(address owner,address spender,uint256 value,uint256 nonce,uint256 deadline)")), pad(owner), pad(router), amount, word(f.nonces[key]), x[192:224])
	pub, err := crypto.SigToPub(hash([]byte{25, 1}, domain, permit), join(x[288:352], []byte{x[287] - 27}))
	return err == nil && crypto.PubkeyToAddress(*pub) == owner
}

// Sorted (transaction, pair, reserves) triples from the independent Sync
// log query. The digest is an assertion, never an input to pool execution.
func (e *engine) checkCoverage() {
	if !e.lottery && len(e.gas) != 0 || len(e.actions) != 0 {
		panic("unused historical inputs")
	}
	slices.Sort(e.syncs)
	digest := sha256.Sum256([]byte(strings.Join(e.syncs, "")))
	if len(e.syncs) != 520 || fmt.Sprintf("%x", digest) != "6dd47bd24fc2353db5e083949cd65a3a4dd491db10c13edfca8a8d9f3dfccfcd" || len(e.changes) != 0 || e.parent != nil {
		panic("trace coverage")
	}
}
