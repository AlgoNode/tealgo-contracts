// SPDX-License-Identifier: MIT

// The upstream replay recipe is data. Read the ordered roots and adapt only
// the shapes in these two pinned fixtures, rejecting new shapes.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

type address = common.Address

var factory = common.HexToAddress("0x5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f")
var router = common.HexToAddress("0xf164fc0ec4e93095b804a4795bbe1e041497b92a")
var weth = common.HexToAddress("0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2")
var zero address

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func load(path string, v any) {
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	check(json.NewDecoder(f).Decode(v))
}
func hash(parts ...[]byte) []byte { return crypto.Keccak256(parts...) }
func selector(sig string) []byte  { return hash([]byte(sig))[:4] }
func word(n uint64) []byte        { return new(big.Int).SetUint64(n).FillBytes(make([]byte, 32)) }
func pad(a address) []byte        { return common.LeftPadBytes(a[:], 32) }
func join(b ...[]byte) []byte {
	var out []byte
	for _, p := range b {
		out = append(out, p...)
	}
	return out
}

type transfer struct {
	TA       []int
	From, To address
	Input    hexutil.Bytes
}
type tree struct {
	Tx    string
	Err   [][]int
	Xfers []transfer
}
type root struct {
	Frame, Hold   bool
	Blocked       address
	Tx, Kind, Who string
	Block         int
	TxPos         int
	Root          struct {
		From, To     address
		Input        hexutil.Bytes
		Value        string
		TraceAddress []int
		Error        string
	}
	Actions               []json.RawMessage
	Before, During, After []transfer
}
type pairInfo struct{ Pair, Token0, Token1 address }
type fixture struct {
	trace    bool
	changes  []exemption
	nonces   map[[2]address]uint64
	dir      string
	Tokens   []address
	Pairs    map[address]pairInfo
	ByTokens map[[2]address]address
	Times    map[int]uint64
}

func tokens(a, b address) [2]address {
	if a.Cmp(b) > 0 {
		a, b = b, a
	}
	return [2]address{a, b}
}
func openFixture(dir string) *fixture {
	f := &fixture{dir: dir, Pairs: map[address]pairInfo{}, ByTokens: map[[2]address]address{}}
	var summary struct{ Tokens []address }
	load(filepath.Join(dir, "summary.json"), &summary)
	f.Tokens = summary.Tokens
	load(filepath.Join(dir, "block_ts.json"), &f.Times)
	var pairs []pairInfo
	load(filepath.Join(dir, "pairs.json"), &pairs)
	for _, p := range pairs {
		f.Pairs[p.Pair] = p
		f.ByTokens[tokens(p.Token0, p.Token1)] = p.Pair
	}
	return f
}
func under(p, q []int) bool { return len(p) >= len(q) && slices.Equal(p[:len(q)], q) }
func failed(p []int, t tree) bool {
	for _, q := range t.Err {
		if under(p, q) {
			return true
		}
	}
	return false
}

// Attach integrator transfers by trace order, suppressing proxy duplicates
// and transfers already made by system contracts. The historical benchmark
// additionally tracks visibility within each reverted ancestor.
func (f *fixture) attach(rs []*root, t tree) {
	if f.trace {
		f.frames(rs, t)
	}
	var xs []transfer
	for _, x := range t.Xfers {
		if x.From == factory || x.From == router || f.Pairs[x.From].Pair != zero || (!f.trace && failed(x.TA, t)) || f.Pairs[x.To].Pair != zero {
			continue
		}
		if !slices.Contains(f.Tokens, x.To) {
			continue
		}
		xs = append(xs, x)
	}
	slices.SortFunc(xs, func(a, b transfer) int { return slices.Compare(a.TA, b.TA) })
	order := slices.Clone(rs)
	slices.SortFunc(order, func(a, b *root) int { return slices.Compare(a.Root.TraceAddress, b.Root.TraceAddress) })
	for i, x := range xs {
		if slices.ContainsFunc(xs[:i], func(y transfer) bool { return len(y.TA) < len(x.TA) && under(x.TA, y.TA) }) {
			continue
		}
		attached := false
		for _, r := range order {
			if under(x.TA, r.Root.TraceAddress) {
				if x.From == r.Root.From {
					r.During = append(r.During, x)
				}
				attached = true
				break
			}
			if slices.Compare(r.Root.TraceAddress, x.TA) > 0 {
				if !f.trace || visible(x.TA, r.Root.TraceAddress, t) {
					r.Before = append(r.Before, x)
				}
				attached = true
				break
			}
		}
		if !attached && (!f.trace || !failed(x.TA, t)) {
			last := order[len(order)-1]
			last.After = append(last.After, x)
		}
	}
	for _, r := range rs {
		if r.Who == "contract" && failed(r.Root.TraceAddress, t) {
			r.Root.Error = "rolled back"
		}
	}
}
func (f *fixture) replay(emit func(*root)) {
	trees := map[string]tree{}
	file, e := os.Open(filepath.Join(f.dir, "trees.jsonl"))
	check(e)
	defer file.Close()
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		var t tree
		check(json.Unmarshal(sc.Bytes(), &t))
		trees[t.Tx] = t
	}
	check(sc.Err())
	z, e := os.Open(filepath.Join(f.dir, "roots.jsonl.gz"))
	check(e)
	defer z.Close()
	reader, e := gzip.NewReader(z)
	check(e)
	defer reader.Close()
	var group []*root
	flush := func() {
		if len(group) == 0 {
			return
		}
		f.attach(group, trees[group[0].Tx])
		for _, r := range group {
			emit(r)
		}
		group = nil
	}
	sc = bufio.NewScanner(reader)
	for sc.Scan() {
		var r root
		check(json.Unmarshal(sc.Bytes(), &r))
		if len(r.Actions) != 0 || f.Times[r.Block] == 0 {
			panic("unhandled nested action or timestamp")
		}
		if len(group) > 0 && group[0].Tx != r.Tx {
			flush()
		}
		group = append(group, &r)
	}
	check(sc.Err())
	flush()
}

const addSig = "addLiquidity(address,address,uint256,uint256,uint256,uint256,address,uint256)"
const removeSig = "removeLiquidity(address,address,uint256,uint256,uint256,address,uint256)"
const exactIn = "swapExactTokensForTokens(uint256,uint256,address[],address,uint256)"
const exactOut = "swapTokensForExactTokens(uint256,uint256,address[],address,uint256)"

// ETH is the WETH stand-in on both sides. The legacy fixture substitutes
// approvals for successful removals. The trace benchmark verifies permits
// before deciding whether an owner approval is appropriate.
func (f *fixture) adapt(r *root) (data []byte, approval *root) {
	d := r.Root.Input
	if r.Root.To != router {
		return d, nil
	}
	value := hexutil.MustDecodeBig(r.Root.Value).FillBytes(make([]byte, 32))
	x := d[4:]
	switch strings.TrimPrefix(r.Kind, "Router01.") {
	case "addLiquidity", "removeLiquidity", "swapTokensForExactTokens", "swapExactTokensForTokens":
		return d, nil
	case "addLiquidityETH":
		return join(selector(addSig), x[:32], pad(weth), x[32:64], value, x[64:]), nil
	case "removeLiquidityETHWithPermit", "removeLiquidityWithPermit":
		if strings.Contains(r.Kind, "ETH") {
			x = join(x[:32], pad(weth), x[32:])
		}
		if f.trace || r.Root.Error == "" {
			a, b := common.BytesToAddress(x[:32]), common.BytesToAddress(x[32:64])
			amount := x[64:96]
			if x[255] != 0 {
				amount = common.HexToHash("0x" + strings.Repeat("ff", 32)).Bytes()
			}
			p := f.ByTokens[tokens(a, b)]
			if p == zero || r.Who != "eoa" {
				panic("unexpected permit")
			}
			if f.trace && !f.validPermit(p, r.Root.From, amount, x) {
				return join(selector(permitSig), x), nil
			}
			approval = &root{Tx: r.Tx, Kind: "setup.approve", Who: "eoa", Block: r.Block}
			approval.Root.From = r.Root.From
			approval.Root.To = p
			approval.Root.Input = join(selector("approve(address,uint256)"), pad(router), amount)
		}
		return join(selector(removeSig), x[:224]), approval
	case "swapExactETHForTokens":
		return join(selector(exactIn), value, x[:32], word(160), x[64:]), nil
	case "swapETHForExactTokens":
		return join(selector(exactOut), x[:32], value, word(160), x[64:]), nil
	case "swapExactTokensForETH":
		return join(selector(exactIn), x), nil
	case "swapTokensForExactETH":
		return join(selector(exactOut), x), nil
	default:
		panic(fmt.Sprintf("unhandled router call %s", r.Kind))
	}
}
