// SPDX-License-Identifier: MIT

package main

import (
	"encoding/hex"
	"fmt"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"slices"
)

// Compare the final values of touched storage slots directly. Offsets
// follow StandInERC20 and the inherited UniswapV2ERC20 / Pair layout.
func (e *engine) slot(token address, n uint64, keys ...address) []byte {
	if e.native && token == weth {
		if n == 0 {
			s := e.cfg.State.GetBalance(weth).Bytes32()
			return s[:]
		}
		n += 2
	}
	k := word(n)
	for _, key := range keys {
		k = hash(pad(e.mapped(key)), k)
	}
	value := e.cfg.State.GetState(e.mapped(token), common.BytesToHash(k))
	return value[:]
}
func (r *record) box(key, value []byte) { r.Boxes[hex.EncodeToString(key)] = value }
func (e *engine) allowance(r *record, token, owner, spender address) {
	r.box(join([]byte("a"), token[:], owner[:], spender[:]), e.slot(token, 2, owner, spender))
}
func (e *engine) pool(r *record, p address) {
	packed := e.slot(p, 8)
	r.box(join([]byte("p"), p[:]), join(e.slot(p, 6)[12:], e.slot(p, 7)[12:], common.LeftPadBytes(packed[18:], 32), common.LeftPadBytes(packed[4:18], 32), common.LeftPadBytes(packed[:4], 32), e.slot(p, 9), e.slot(p, 10)))
}

var events = map[common.Hash]string{}

func init() {
	for k, s := range map[string]string{
		"L": "Winner(address,uint256)", "T": "Transfer(address,address,uint256)", "A": "Approval(address,address,uint256)",
		"C": "PairCreated(address,address,address,uint256)", "S": "Sync(uint112,uint112)",
		"M": "Mint(address,uint256,uint256)", "B": "Burn(address,uint256,uint256,address)",
		"W": "Swap(address,uint256,uint256,uint256,uint256,address)",
	} {
		events[common.BytesToHash(hash([]byte(s)))] = k
	}
}
func (e *engine) event(r *record, l *types.Log) {
	if e.native && l.Address == weth {
		// WETH9 reports Deposit and Withdrawal instead of zero-address transfers.
		switch l.Topics[0] {
		case common.BytesToHash(hash([]byte("Deposit(address,uint256)"))):
			l.Topics = []common.Hash{common.BytesToHash(hash([]byte("Transfer(address,address,uint256)"))), {}, l.Topics[1]}
		case common.BytesToHash(hash([]byte("Withdrawal(address,uint256)"))):
			l.Topics = []common.Hash{common.BytesToHash(hash([]byte("Transfer(address,address,uint256)"))), l.Topics[1], {}}
		}
	}

	tag := events[l.Topics[0]]
	emitter := e.canonical(l.Address)
	payload := join([]byte(tag), emitter[:])
	var ids []address
	for _, topic := range l.Topics[1:] {
		a := e.canonical(common.BytesToAddress(topic[:]))
		ids = append(ids, a)
		payload = append(payload, a[:]...)
	}
	d := l.Data
	switch tag {
	case "C":
		p := e.ByTokens[[2]address{ids[0], ids[1]}]
		if !r.Commit {
			codeHash := common.FromHex("96e8ac4277198ff8b6f785478aa9a39f403cb768dd02cbee326c3e7da348845f")
			p = common.BytesToAddress(hash([]byte{255}, factory[:], hash(ids[0][:], ids[1][:]), codeHash))
			e.temporary = p
		}
		if p == zero || e.alias[p] != zero {
			panic("unexpected creation")
		}
		generated := common.BytesToAddress(d[:32])
		e.alias[p] = generated
		e.original[generated] = p
		if common.BytesToAddress(e.slot(factory, 2, ids[0], ids[1])) != generated || common.BytesToAddress(e.slot(factory, 2, ids[1], ids[0])) != generated {
			panic("factory mappings differ from event")
		}
		d = join(p[:], d[32:])
		r.box(join([]byte("f"), ids[0][:], ids[1][:]), p[:])
		r.box([]byte("n"), e.slot(factory, 3))
		e.pool(r, p)
	case "S":
		if e.trace && r.Commit {
			e.syncs = append(e.syncs, fmt.Sprintf("%s 0x%x 0x%x\n", r.Tx, emitter[:], l.Data))
		}
		e.pool(r, emitter)
	case "T":
		if e.trace && !e.lottery && emitter == shuf && ids[1] == zero {
			winner := e.winners[r.Tx]
			if winner == zero {
				if r.Commit {
					panic("missing SHUF beneficiary")
				}
				winner = common.HexToAddress("dead")
			}
			r.Reward = winner[:]
		}
		// Optional replay metadata. Every entry is checked against the pinned log digest.
		if e.moves != nil && slices.Contains(e.Tokens, emitter) {
			check(e.moves.Encode(struct {
				Serial, Log             int
				Token, From, To, Amount []byte
			}{e.serial - 1, len(r.Logs), emitter[:], ids[0][:], ids[1][:], d}))
		}
		r.box(join([]byte("s"), emitter[:]), e.slot(emitter, 0))
		for _, a := range ids {
			r.box(join([]byte("b"), emitter[:], a[:]), e.slot(emitter, 1, a))
		}
	case "A":
		e.allowance(r, emitter, ids[0], ids[1])
	case "M", "B", "W", "L":
	default:
		panic(fmt.Sprintf("unknown event %s", l.Topics[0]))
	}
	r.Logs = append(r.Logs, hash(payload, d))
}
