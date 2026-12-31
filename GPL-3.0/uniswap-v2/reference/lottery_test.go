// SPDX-License-Identifier: GPL-3.0-or-later
// Quotes Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/params"
)

// Replay deployed code. Only transfer participants and the gross debit enter
// the call. The winner and all other emitted fields are independent checks.
type shufLog struct {
	Address                                 address
	TransactionHash                         common.Hash
	Topics                                  []common.Hash
	Data                                    hexutil.Bytes
	BlockNumber, TransactionIndex, LogIndex hexutil.Uint64
}
type shufTrace struct {
	TraceAddress                     []int
	TransactionHash                  common.Hash
	TransactionPosition, BlockNumber int
	Error                            string
	Action                           struct {
		From, To address
		Input    hexutil.Bytes
		Gas      hexutil.Uint64
	}
	Result struct {
		GasUsed hexutil.Uint64
		Output  hexutil.Bytes
	}
}

var (
	heapAddr   = common.HexToAddress("30963d485dc4cd0d23c2c7ece5701f307e97a107")
	shufOwner  = common.HexToAddress("d4d221ad5b753a6fcbb58a6c7b6b92605ca5325f")
	transferID = common.BytesToHash(hash([]byte("Transfer(address,address,uint256)")))
	winnerID   = common.BytesToHash(hash([]byte("Winner(address,uint256)")))
	fromID     = common.BytesToHash(hash([]byte("WhitelistFrom(address,bool)")))
	toID       = common.BytesToHash(hash([]byte("WhitelistTo(address,bool)")))
)

type lottery struct {
	cfg         runtime.Config
	calls, wins int
}

func newLottery(dir string) *lottery {
	code, err := os.ReadFile(filepath.Join(dir, "shuf.code"))
	check(err)
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	check(err)
	db.SetCode(shuf, code, 0)
	db.SetNonce(shuf, 1, 0)
	db.SetState(shuf, common.Hash{}, common.BytesToHash(pad(shufOwner)))
	return &lottery{cfg: runtime.Config{State: db, ChainConfig: params.MainnetChainConfig, BlockNumber: big.NewInt(10091553), Time: 1589825873, Difficulty: new(big.Int), GasPrice: big.NewInt(21900000000), GasLimit: 5000000}}
}
func (l *lottery) call(sender address, data []byte) []*types.Log {
	l.calls++
	id := common.BytesToHash(word(uint64(l.calls)))
	l.cfg.Origin = sender
	db := l.cfg.State
	db.SetTxContext(id, l.calls, 0)
	out, _, err := runtime.Call(shuf, data, &l.cfg)
	if err != nil {
		panic(fmt.Sprintf("SHUF %d sender %s input %x: %v %x", l.calls, sender, data, err, out))
	}
	db.Finalise(l.cfg.ChainConfig.Rules(l.cfg.BlockNumber, false, l.cfg.Time))
	var logs []*types.Log
	for _, x := range db.GetLogs(id, 0, common.Hash{}, l.cfg.Time) {
		if x.Address == shuf {
			logs = append(logs, x)
		}
	}
	return logs
}

func (l *lottery) checkGas(t *testing.T, index int, trace []shufTrace) {
	t.Helper()
	if len(trace) != 15 {
		t.Fatal("SHUF frame count", index, len(trace))
	}
	root, transfer, fail := trace[0], trace[1], trace[len(trace)-1]
	reason, err := abi.UnpackRevert(root.Result.Output)
	if err != nil || reason != "UniswapV2: TRANSFER_FAILED" ||
		root.Error != "Reverted" || transfer.Error != "Reverted" ||
		root.BlockNumber != 10091553 || root.TransactionPosition != map[int]int{647: 118, 650: 120}[index] ||
		len(transfer.Action.Input) != 68 || len(fail.Action.Input) != 68 ||
		!bytes.Equal(transfer.Action.Input[:4], selector("transfer(address,uint256)")) ||
		!bytes.Equal(transfer.Action.Input[4:36], fail.Action.Input[4:36]) {
		t.Fatal("unexpected swap or recipient", index, reason, err)
	}
	if !slices.Equal(root.TraceAddress, []int{2, 3}) ||
		!slices.Equal(transfer.TraceAddress, []int{2, 3, 0}) ||
		!slices.Equal(fail.TraceAddress, []int{2, 3, 0, 12}) ||
		fail.Error != "Out of gas" || fail.Action.To != heapAddr || fail.Action.From != shuf ||
		transfer.Action.To != shuf || transfer.Action.From != root.Action.To ||
		!bytes.Equal(fail.Action.Input[:4], selector("update(address,uint256)")) {
		t.Fatal("unexpected failed call", index)
	}
	rules := l.cfg.ChainConfig.Rules(l.cfg.BlockNumber, false, l.cfg.Time)
	before := l.cfg.State.Copy().IntermediateRoot(rules)
	for _, extra := range []uint64{0, 500000} {
		cfg := l.cfg
		cfg.Origin = transfer.Action.From
		cfg.GasLimit = uint64(transfer.Action.Gas) + extra
		cfg.State = l.cfg.State.Copy()
		txID := transfer.TransactionHash
		cfg.State.SetTxContext(txID, index, 0)
		n := 1
		var winner address
		var received, required uint64
		cfg.EVMConfig.Tracer = &tracing.Hooks{
			OnEnter: func(depth int, typ byte, from, to address, input []byte, gas uint64, value *big.Int) {
				if depth != 1 {
					return
				}
				n++
				if n >= len(trace) {
					t.Fatal("additional SHUF child", index)
				}
				x := trace[n]
				if n == len(trace)-1 {
					received = gas
				}
				if (x.Action.To != zero && (x.Action.To != to || !bytes.Equal(input, x.Action.Input))) || extra == 0 && gas != uint64(x.Action.Gas) {
					t.Fatalf("%d child %d %s %x gas %d expected %d", index, n-2, to, input[:4], gas, x.Action.Gas)
				}
			},
			OnExit: func(depth int, output []byte, gasUsed uint64, err error, reverted bool) {
				if depth != 1 {
					return
				}
				if n == 8 {
					if !bytes.Equal(trace[n].Action.Input, join(selector("addressAt(uint256)"), word(345))) {
						t.Fatal("heap index", index)
					}
					winner = common.BytesToAddress(output)
				}
				if n == len(trace)-1 {
					required = gasUsed
					if extra == 0 && !errors.Is(err, vm.ErrOutOfGas) {
						t.Fatalf("expected heap OOG, got %v", err)
					}
				} else if err != nil || !bytes.Equal(trace[n].Result.Output, output) && trace[n].Action.To != zero {
					t.Fatal("child result", index, n-2, err)
				}
			},
		}
		out, left, err := runtime.Call(shuf, transfer.Action.Input, &cfg)
		if n != len(trace)-1 || winner != common.HexToAddress("c01cf201f4474c541d5a78ea6361c887e5ecd4ba") {
			t.Fatal("incomplete trace", n)
		}
		if extra == 0 {
			if cfg.State.IntermediateRoot(rules) != before || len(cfg.State.GetLogs(txID, 0, common.Hash{}, cfg.Time)) != 0 {
				t.Fatal("failed transfer retained writes", index)
			}
			if err != vm.ErrExecutionReverted || cfg.GasLimit-left != uint64(transfer.Result.GasUsed) || !bytes.Equal(out, transfer.Result.Output) {
				t.Fatalf("%d failed gas %d/%d %v %x", index, cfg.GasLimit-left, transfer.Result.GasUsed, err, out)
			}
		} else if err != nil || cfg.State.IntermediateRoot(rules) == before || !bytes.Equal(out, word(1)) || required <= uint64(fail.Action.Gas) {
			t.Fatal("higher gas control", index, err, required)
		}
		t.Logf("%d winner %s transfer gas %d consumed %d heap received %d used %d", index, winner, cfg.GasLimit, cfg.GasLimit-left, received, required)
	}
}

type archiveCall struct {
	TransactionHash common.Hash
	From            address
	Input, Output   hexutil.Bytes
}

// Recover the operator and the transfer request of transactions outside
// Uniswap. A sweep reads the seller's balance and leaves one unit of dust.
func (op *actionSHUF) match(calls []archiveCall) bool {
	owner := common.BytesToAddress(op.From)
	to := common.BytesToAddress(op.To)
	direct := join(selector("transfer(address,uint256)"), pad(to), op.Amount)
	pull := join(selector("transferFrom(address,address,uint256)"), pad(owner), pad(to), op.Amount)
	balance := join(selector("balanceOf(address)"), pad(owner))
	var observed []byte
	for _, c := range calls {
		switch {
		case bytes.Equal(c.Input, balance) && c.From == owner:
			observed = c.Output
		case bytes.Equal(c.Input, join(selector("transferWithFee(address,uint256)"), direct[4:])) && c.From == owner:
			op.ForceFee = true
			return bytes.Equal(c.Output, word(1))
		case bytes.Equal(c.Input, direct) && c.From == owner:
			return bytes.Equal(c.Output, word(1))
		case bytes.Equal(c.Input, pull):
			op.Operator = c.From.Bytes()
			if op.After && new(big.Int).Sub(new(big.Int).SetBytes(observed), new(big.Int).SetBytes(op.Amount)).Cmp(big.NewInt(1)) == 0 {
				op.Remainder = word(1)
			}
			return bytes.Equal(c.Output, word(1))
		}
	}
	return false
}

func TestLottery(t *testing.T) {
	dir := os.Getenv("SHUF_DATA")
	if dir == "" {
		t.Skip("requires pinned SHUF history")
	}
	l := newLottery(dir)
	calls := map[common.Hash][]archiveCall{}
	file, err := os.Open(filepath.Join(dir, "shuf.calls"))
	check(err)
	d := json.NewDecoder(file)
	for d.More() {
		var c archiveCall
		check(d.Decode(&c))
		calls[c.TransactionHash] = append(calls[c.TransactionHash], c)
	}
	check(file.Close())
	balances := map[address]*big.Int{}
	nonces := map[address]map[int]uint64{}
	var pools map[address]pairInfo
	var series []drawCheck
	direct := map[string]bool{}
	book := snapshotSHUF{}
	known := map[address]bool{zero: true}
	addAccount := func(a address) {
		if !known[a] && pools[a].Pair == zero {
			book.Holders = append(book.Holders, holder{Who: a[:], Amount: word(0)})
			known[a] = true
		}
	}
	var outside int
	if path := os.Getenv("UNI_HISTORY"); path != "" {
		fixture := openFixture(filepath.Join(path, "fixture"))
		pools = fixture.Pairs
		fixture.replay(func(r *root) {
			for _, x := range r.Before {
				if x.To == shuf {
					if !bytes.HasPrefix(x.Input, selector("transfer(address,uint256)")) {
						t.Fatal("unexpected delegated SHUF prelude")
					}
					direct[r.Tx] = true
				}
			}
		})
	}
	atPool := func(a address) bool { return a == router || pools[a].Pair != zero }
	var prevTx common.Hash
	after := false
	started := false
	const window = 10091420
	save := func() {
		indices := map[address]uint64{}
		v, _, err := runtime.Call(shuf, selector("heapSize()"), &l.cfg)
		check(err)
		size := new(big.Int).SetBytes(v).Uint64()
		t.Log("heap size", size)
		for i := range size {
			result, _, err := runtime.Call(shuf, join(selector("heapEntry(uint256)"), word(i)), &l.cfg)
			check(err)
			a := common.BytesToAddress(result[:32])
			if balances[a] == nil || balances[a].Cmp(new(big.Int).SetBytes(result[32:])) != 0 || indices[a] != 0 {
				t.Fatal("heap balance", a)
			}
			indices[a] = i + 1
		}
		supply := new(big.Int)
		for _, a := range slices.SortedFunc(maps.Keys(balances), func(a, b address) int { return a.Cmp(b) }) {
			if balances[a].Sign() == 0 && len(nonces[a]) == 0 {
				continue
			}
			held, _, err := runtime.Call(shuf, join(selector("balanceOf(address)"), pad(a)), &l.cfg)
			check(err)
			if balances[a].Cmp(new(big.Int).SetBytes(held)) != 0 {
				t.Fatal("holder", a)
			}
			supply.Add(supply, balances[a])
			for k, n := range nonces[a] {
				nonce, _, err := runtime.Call(shuf, join(selector("getNonce(address,uint256)"), pad(a), word(uint64(k))), &l.cfg)
				check(err)
				if !bytes.Equal(nonce, word(n)) {
					t.Fatal("nonce mismatch", a, k, n)
				}
			}
			known[a] = true
			book.Holders = append(book.Holders, holder{a[:], balances[a].FillBytes(make([]byte, 32)), indices[a], nonces[a]})
		}
		v, _, err = runtime.Call(shuf, selector("totalSupply()"), &l.cfg)
		check(err)
		if new(big.Int).SetBytes(v).Cmp(supply) != 0 || size != 511 || len(book.Holders) != 5100 || l.wins != 8132 {
			t.Fatal("invalid opening state")
		}
		t.Log("opening holders", len(book.Holders), "draws", l.wins)
	}
	traces := map[int][]shufTrace{}
	for _, i := range []int{647, 650} {
		var xs []shufTrace
		load(filepath.Join(dir, fmt.Sprintf("%d.trace", i)), &xs)
		traces[i] = xs
	}
	f, err := os.Open(filepath.Join(dir, "shuf.ndjson"))
	check(err)
	defer f.Close()
	dec := json.NewDecoder(f)
	var prev shufLog
	read := func() shufLog {
		var x shufLog
		if err := dec.Decode(&x); err == io.EOF {
			return x
		} else {
			check(err)
		}
		if x.Address != shuf || x.BlockNumber < prev.BlockNumber || x.BlockNumber == prev.BlockNumber && x.LogIndex <= prev.LogIndex {
			t.Fatal("event order", x.TransactionHash)
		}
		prev = x
		return x
	}
	for x := read(); x.Address != zero; x = read() {
		if !started && x.BlockNumber >= window {
			save()
			started = true
		}
		if x.TransactionHash != prevTx {
			prevTx = x.TransactionHash
			after = false
		}
		for _, i := range []int{647, 650} {
			if xs := traces[i]; len(xs) > 0 && (int(x.BlockNumber) > xs[0].BlockNumber || int(x.BlockNumber) == xs[0].BlockNumber && int(x.TransactionIndex) > xs[0].TransactionPosition) {
				l.checkGas(t, i, xs)
				delete(traces, i)
			}
		}
		var from address
		var input []byte
		var control drawCheck
		want := []shufLog{x}
		switch x.Topics[0] {
		case fromID, toID:
			sig := "setWhitelistedFrom(address,bool)"
			if x.Topics[0] == toID {
				sig = "setWhitelistedTo(address,bool)"
			}
			who := common.BytesToAddress(x.Data[:32])
			book.Actions = append(book.Actions, actionSHUF{Block: int(x.BlockNumber), Pos: int(x.TransactionIndex), From: who[:], Source: x.Topics[0] == fromID, Enabled: x.Data[63] != 0})
			control.Input = book.Actions[len(book.Actions)-1]
			from = shufOwner
			input = join(selector(sig), x.Data)
		case transferID:
			from = common.BytesToAddress(x.Topics[1][:])
			if from == zero {
				if l.calls != 0 {
					t.Fatal("unexpected issuance")
				}
				balances[common.BytesToAddress(x.Topics[2][:])] = new(big.Int).SetBytes(x.Data)
				l.call(shufOwner, join(selector("init(address,uint256)"), x.Topics[2][:], x.Data))
				if l.cfg.State.GetCodeSize(heapAddr) == 0 {
					t.Fatal("wrong heap")
				}
				continue
			}
			amt := new(big.Int).SetBytes(x.Data)
			to := x.Topics[2]
			if to == (common.Hash{}) && amt.Sign() > 0 {
				prize, reward, credit := read(), read(), read()
				if prize.Topics[0] != winnerID || reward.Topics[0] != transferID || credit.Topics[0] != transferID || credit.TransactionHash != x.TransactionHash {
					t.Fatal("invalid taxed transfer", x.TransactionHash)
				}
				want = append(want, prize, reward, credit)
				amt.Add(amt, new(big.Int).SetBytes(reward.Data))
				amt.Add(amt, new(big.Int).SetBytes(credit.Data))
				to = credit.Topics[2]
				l.wins++
			}
			recipient := common.BytesToAddress(to[:])
			if started {
				addAccount(from)
				addAccount(recipient)
			}
			if !started {
				if len(want) == 4 {
					if nonces[from] == nil {
						nonces[from] = map[int]uint64{}
					}
					nonces[from][len(amt.String())-1]++
				}
			} else if atPool(from) || atPool(recipient) {
				after = true
				control.Input = actionSHUF{From: from[:], To: recipient[:], Amount: amt.FillBytes(make([]byte, 32))}
				if !atPool(from) && !direct[x.TransactionHash.Hex()] {
					control.Input.Operator = router.Bytes()
				}
			} else {
				op := actionSHUF{Block: int(x.BlockNumber), Pos: int(x.TransactionIndex), From: from[:], To: recipient[:], Amount: amt.FillBytes(make([]byte, 32)), After: after}
				if pools != nil && !op.match(calls[x.TransactionHash]) {
					t.Fatal("missing SHUF transfer authority", x.TransactionHash)
				}
				control.Input = op
				outside++
				book.Actions = append(book.Actions, op)
			}
			sig := "transfer(address,uint256)"
			if len(want) == 4 {
				sig = "transferWithFee(address,uint256)"
			}
			input = join(selector(sig), to[:], amt.FillBytes(make([]byte, 32)))
		default:
			continue
		}
		got := l.call(from, input)
		if len(got) != len(want) {
			t.Fatalf("tx %s logs %d want %d", x.TransactionHash, len(got), len(want))
		}
		for i, y := range got {
			if y.Topics[0] == transferID && !started {
				a, b := common.BytesToAddress(y.Topics[1][:]), common.BytesToAddress(y.Topics[2][:])
				n := new(big.Int).SetBytes(y.Data)
				if balances[a] == nil {
					balances[a] = new(big.Int)
				}
				balances[a].Sub(balances[a], n)
				if b != zero {
					if balances[b] == nil {
						balances[b] = new(big.Int)
					}
					balances[b].Add(balances[b], n)
				}
			}
			if started {
				switch y.Topics[0] {
				case transferID:
					control.Output = append(control.Output, join(selector("Transfer(address,address,uint256)"), y.Topics[1][12:], y.Topics[2][12:], y.Data))
				case winnerID:
					control.Output = append(control.Output, join(selector("Winner(address,uint256)"), y.Topics[1][12:], y.Data))
				}
			}
			if !slices.Equal(y.Topics, want[i].Topics) || !bytes.Equal(y.Data, want[i].Data) {
				t.Fatalf("draw %d tx %s got %x want %x", l.wins, x.TransactionHash, y.Topics, want[i].Topics)
			}
		}
		if control.Input.From != nil {
			series = append(series, control)
		}
	}
	t.Log("outside", outside, "wins", l.wins)
	if out := os.Getenv("UNI"); out != "" && pools != nil {
		if outside != 52 || len(series) != 136 {
			t.Fatal("outside transfers and controls", outside, len(series))
		}
		var end [][]byte
		size, _, err := runtime.Call(shuf, selector("heapSize()"), &l.cfg)
		check(err)
		for i := range new(big.Int).SetBytes(size).Uint64() {
			entry, _, err := runtime.Call(shuf, join(selector("heapEntry(uint256)"), word(i)), &l.cfg)
			check(err)
			end = append(end, entry[12:])
		}
		file, err := os.Create(filepath.Join(out, "controls.json"))
		check(err)
		check(json.NewEncoder(file).Encode(struct {
			Series []drawCheck
			End    [][]byte
		}{series, end}))
		check(file.Close())
		f, err := os.Create(filepath.Join(out, "lottery.json"))
		check(err)
		check(json.NewEncoder(f).Encode(book))
		check(f.Close())
	}
	if len(traces) != 0 || l.wins != 8199 {
		t.Fatal("coverage", l.wins)
	}
	t.Log("SHUF calls", l.calls, "draws", l.wins)
}

// Compare the unscaled and denominated runs only after execution. The
// recipient of the withdrawal spends the same SHUF amount at 707. Its
// entire balance in the wei run is needed for the next addition at 740.
func TestLotteryPrecision(t *testing.T) {
	dir := os.Getenv("SHUF_RESULTS")
	if dir == "" {
		t.Skip("requires history.sh --lottery")
	}
	readRows := func(name string) map[int]record {
		f, err := os.Open(filepath.Join(dir, name))
		check(err)
		defer f.Close()
		d := json.NewDecoder(f)
		rows := map[int]record{}
		for d.More() {
			var row record
			check(d.Decode(&row))
			if len(row.Reward)+len(row.Blocked)+len(row.Routed)+len(row.Changes) != 0 {
				t.Fatal("external override", row.Index)
			}
			switch row.Index {
			case 689, 707, 740:
				rows[row.Index] = row
			}
		}
		if len(rows) != 3 {
			t.Fatal("missing SHUF control")
		}
		return rows
	}
	raw, scaled := readRows("raw.jsonl"), readRows("fixture.jsonl")
	owner := raw[740].Draws[0].Owner
	for _, rows := range []map[int]record{raw, scaled} {
		if !rows[689].Commit || !rows[707].Commit || !bytes.Equal(rows[689].Sender, owner) {
			t.Fatal("unexpected withdrawal")
		}
		for _, i := range []int{707, 740} {
			d := rows[i].Draws[0]
			if !bytes.Equal(d.Owner, owner) || !bytes.Equal(d.Token, shuf[:]) || !bytes.Equal(d.Limit, raw[i].Draws[0].Limit) || bytes.Compare(d.Allowance, d.Limit) < 0 {
				t.Fatal("changed authorization", i)
			}
		}
	}
	debit := raw[740].Draws[0]
	if !raw[740].Commit || scaled[740].OK || !bytes.Equal(debit.Balance, debit.Limit) || !bytes.Equal(raw[707].Return[:32], scaled[707].Return[:32]) {
		t.Fatal("unexpected SHUF debit")
	}
	delta := func(a, b []byte) {
		diff := new(big.Int).Sub(new(big.Int).SetBytes(a), new(big.Int).SetBytes(b))
		if diff.Cmp(big.NewInt(1266833091)) != 0 {
			t.Fatal("SHUF rounding", diff)
		}
	}
	delta(raw[689].Return[:32], scaled[689].Return[:32])
	for _, i := range []int{707, 740} {
		delta(raw[i].Draws[0].Balance, scaled[i].Draws[0].Balance)
	}
}

func TestSHUFAuthority(t *testing.T) {
	owner, venue := common.HexToAddress("01"), common.HexToAddress("02")
	action := actionSHUF{From: owner.Bytes(), To: owner.Bytes(), Amount: word(21)}
	force := archiveCall{From: venue, Input: join(selector("transferWithFee(address,uint256)"), pad(owner), word(21)), Output: word(1)}
	if action.match([]archiveCall{force}) {
		t.Fatal("unrelated caller authorized a transfer")
	}
	force.From = owner
	if !action.match([]archiveCall{force}) || !action.ForceFee || len(action.Operator) != 0 {
		t.Fatal("forced-fee self-transfer")
	}
	action = actionSHUF{From: owner.Bytes(), To: venue.Bytes(), Amount: word(21), After: true}
	query := archiveCall{From: owner, Input: join(selector("balanceOf(address)"), pad(owner)), Output: word(22)}
	pull := archiveCall{From: venue, Input: join(selector("transferFrom(address,address,uint256)"), pad(owner), pad(venue), word(21)), Output: word(1)}
	if !action.match([]archiveCall{query, pull}) || !bytes.Equal(action.Operator, venue.Bytes()) || !bytes.Equal(action.Remainder, word(1)) {
		t.Fatal("lost sweep authority")
	}
	action.Remainder = nil
	if !action.match([]archiveCall{pull, query}) || len(action.Remainder) != 0 {
		t.Fatal("unobserved sweep")
	}
}
