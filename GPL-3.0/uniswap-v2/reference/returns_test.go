// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
)

// Open the archived responses only after both geth runs. They must never
// supply a price, reserve, authorization or other input to the replay.
type archivedReturn struct {
	Tx, Kind string
	Root     struct {
		To     address
		Input  hexutil.Bytes
		Output string
		Value  string
	}
}

func replayRows(t *testing.T, path string) *json.Decoder {
	t.Helper()
	f, err := os.Open(path)
	check(err)
	t.Cleanup(func() { check(f.Close()) })
	if strings.HasSuffix(path, ".gz") {
		z, err := gzip.NewReader(f)
		check(err)
		t.Cleanup(func() { check(z.Close()) })
		return json.NewDecoder(z)
	}
	return json.NewDecoder(f)
}

func nextReturn(t *testing.T, d *json.Decoder, index int, source archivedReturn) record {
	t.Helper()
	for {
		var r record
		check(d.Decode(&r))
		if r.Index == -1 && strings.HasPrefix(r.Kind, "setup.") {
			continue
		}
		if r.Index != index || r.Tx != source.Tx || r.Kind != source.Kind || !bytes.Equal(r.Target, source.Root.To[:]) {
			t.Fatalf("misaligned replay at %d: %s %s", index, r.Tx, r.Kind)
		}
		return r
	}
}

// Label positions using the original token order and router path, never
// the magnitude of the result. Liquidity shares are not ETH amounts.
func returnAssets(t *testing.T, f *fixture, r archivedReturn, method abi.Method) []address {
	t.Helper()
	input := map[string]any{}
	check(method.Inputs.UnpackIntoMap(input, r.Root.Input[4:]))
	if r.Root.To == router {
		if path, ok := input["path"].([]common.Address); ok {
			return path
		}
		var a, b address
		if token, ok := input["token"].(common.Address); ok {
			a, b = token, weth
		} else {
			a = input["tokenA"].(common.Address)
			b = input["tokenB"].(common.Address)
		}
		assets := []address{a, b}
		if strings.HasPrefix(method.RawName, "addLiquidity") {
			assets = append(assets, zero)
		}
		return assets
	}
	p, ok := f.Pairs[r.Root.To]
	if !ok {
		t.Fatal("unknown pool", r.Kind)
	}
	switch method.RawName {
	case "balanceOf", "totalSupply", "mint":
		return []address{zero}
	case "burn", "getReserves":
		return []address{p.Token0, p.Token1}
	default:
		t.Fatal("unexpected changed response", r.Kind)
		return nil
	}
}

func returnedAmounts(t *testing.T, method abi.Method, b []byte) []*big.Int {
	t.Helper()
	values, err := method.Outputs.Unpack(b)
	check(err)
	packed, err := method.Outputs.Pack(values...)
	check(err)
	if !bytes.Equal(packed, b) {
		t.Fatal("noncanonical output", method.RawName)
	}
	if amounts, ok := values[0].([]*big.Int); ok {
		return amounts
	}
	var amounts []*big.Int
	for _, v := range values {
		switch n := v.(type) {
		case *big.Int:
			amounts = append(amounts, n)
		case uint32:
			amounts = append(amounts, new(big.Int).SetUint64(uint64(n)))
		default:
			t.Fatalf("unexpected %T", n)
		}
	}
	return amounts
}

func returnChange(asset address, original, local *big.Int) string {
	switch asset {
	case zero:
		return "lp"
	case weth:
		projected, remainder := new(big.Int).QuoRem(original, big.NewInt(nativeScale), new(big.Int))
		if projected.Cmp(local) != 0 {
			return "weth-recomputed"
		}
		if remainder.Sign() != 0 {
			return "weth-truncated"
		}
		return "weth-exact"
	default:
		return "token"
	}
}

// Only count actual native deposits and payouts. Intermediate WETH and
// getters are uint256 and impose no per-payment uint64 constraint.
func nativeLeg(r archivedReturn, original []*big.Int) *big.Int {
	switch r.Kind {
	case "Router01.addLiquidityETH", "Router01.swapExactETHForTokens", "Router01.swapETHForExactTokens":
		return hexutil.MustDecodeBig(r.Root.Value)
	case "Router01.removeLiquidityETHWithPermit", "Router01.swapTokensForExactETH", "Router01.swapExactTokensForETH":
		return original[len(original)-1]
	default:
		return nil
	}
}

// A change can reach a pool that has no WETH side. In the archived path
// HEX -> WETH -> DAI -> USDC, the DAI amount entering the final pool
// changes. Check the first differing reserve and both later operations.
type stablePoolAudit struct {
	updates, first int
	indirect       []int
}

// "p" followed by the DAI/USDC pair address, in engine.pool's key format.
const stablePoolKey = "70ae461ca67b15dc8dc81ce7615e0320da1a9ab8d5"

func (s *stablePoolAudit) observe(t *testing.T, x, y record) {
	t.Helper()
	left, right := x.Boxes[stablePoolKey], y.Boxes[stablePoolKey]
	if len(left)+len(right) == 0 {
		return
	}
	// engine.pool stores two addresses followed by two uint256 reserves.
	if !x.Commit || !y.Commit || len(left) < 104 || len(right) < 104 || !bytes.Equal(left[:40], right[:40]) {
		t.Fatal("inconsistent DAI/USDC pool update", x.Index)
	}
	s.updates++
	if bytes.Equal(left[40:104], right[40:104]) {
		if s.first != 0 {
			t.Fatal("expected subsequent reserve difference", x.Index)
		}
		return
	}
	if s.first == 0 {
		s.first = x.Index
		if s.updates != 10 || s.first != 654 || x.Kind != "Router01.swapExactTokensForTokens" || !bytes.Equal(left[72:104], right[72:104]) {
			t.Fatal("unexpected initial reserve change", s.first)
		}
		delta := func(a, b []byte) *big.Int {
			return new(big.Int).Sub(new(big.Int).SetBytes(a), new(big.Int).SetBytes(b))
		}
		// The third swap amount is DAI, after the ABI offset, length and
		// two preceding amounts. Its change accounts for the entire gap.
		gap := delta(left[40:72], right[40:72])
		if len(x.Return) != 192 || len(y.Return) != 192 || gap.Cmp(big.NewInt(755273471)) != 0 || gap.Cmp(delta(x.Return[128:160], y.Return[128:160])) != 0 {
			t.Fatalf("DAI amount and reserve disagree: %s", gap)
		}
	}
}

func TestLotteryReturns(t *testing.T) {
	dir := os.Getenv("SHUF_RESULTS")
	if dir == "" {
		t.Skip("requires history.sh --lottery")
	}
	path := filepath.Join(os.Getenv("UNI_HISTORY"), "fixture")
	fixture := openFixture(path)
	archived := replayRows(t, filepath.Join(path, "roots.jsonl.gz"))
	raw := replayRows(t, filepath.Join(dir, "raw.jsonl"))
	scaled := replayRows(t, filepath.Join(dir, "fixture.jsonl"))
	routerABI, err := abi.JSON(bytes.NewReader(contract(dir, "UniswapV2Router01", "UniswapV2Router01.sol", "UniswapV2Router01").ABI))
	check(err)
	pairABI, err := abi.JSON(bytes.NewReader(contract(dir, "UniswapV2Factory", "contracts/UniswapV2Pair.sol", "UniswapV2Pair").ABI))
	check(err)
	out, err := os.Create(filepath.Join(dir, "returns.tsv"))
	check(err)
	defer func() { check(out.Close()) }()
	fmt.Fprintln(out, "case\ttx\tmethod\texposure\tnative_wei\tfield\tasset\tchange\toriginal\tlocal")
	var stable stablePoolAudit
	roots, commits, changed := 0, 0, 0
	for archived.More() {
		var a archivedReturn
		check(archived.Decode(&a))
		i := roots
		roots++
		x, y := nextReturn(t, raw, i, a), nextReturn(t, scaled, i, a)
		if x.Commit || y.Commit {
			stable.observe(t, x, y)
		}
		if !y.Commit {
			continue
		}
		commits++
		if !x.Commit || !bytes.Equal(x.Return, hexutil.MustDecode(a.Root.Output)) {
			t.Fatalf("wei replay differs at %d", i)
		}
		if bytes.Equal(y.Return, x.Return) {
			continue
		}
		changed++
		schema := &pairABI
		if a.Root.To == router {
			schema = &routerABI
		}
		method, err := schema.MethodById(a.Root.Input[:4])
		check(err)
		if !strings.HasSuffix(a.Kind, "."+method.RawName) {
			t.Fatal(i, a.Kind)
		}
		assets := returnAssets(t, fixture, a, *method)
		original, local := returnedAmounts(t, *method, x.Return), returnedAmounts(t, *method, y.Return)
		if method.RawName == "getReserves" {
			if original[2].Cmp(local[2]) != 0 {
				t.Fatal("changed reserve timestamp", i)
			}
			original, local = original[:2], local[:2]
		}
		if len(original) != len(assets) || len(local) != len(assets) {
			t.Fatal(i, "unexpected result length")
		}
		exposure, leg := "wrapped", "NA"
		if n := nativeLeg(a, original); n != nil {
			exposure = "native"
			leg = n.String()
		} else if !slices.Contains(assets, weth) {
			// A Pair mint or LP read returns only the share count.
			p := fixture.Pairs[a.Root.To]
			if p.Token0 != weth && p.Token1 != weth {
				if len(y.Boxes[stablePoolKey]) == 0 || stable.first == 0 || stable.first >= i {
					t.Fatal("unexplained non-WETH change", i)
				}
				stable.indirect = append(stable.indirect, i)
				exposure = "indirect"
			}
		}
		for j, asset := range assets {
			if original[j].Cmp(local[j]) == 0 {
				continue
			}
			name := asset.Hex()
			if asset == zero {
				name = "LP"
			}
			_, err = fmt.Fprintf(out, "history.fixture.%04d\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\n", i, a.Tx, a.Kind, exposure, leg, j, name, returnChange(asset, original[j], local[j]), original[j], local[j])
			check(err)
		}
	}
	for _, stream := range []*json.Decoder{archived, raw, scaled} {
		if err := stream.Decode(new(record)); err != io.EOF {
			t.Fatal("trailing row or stream error", err)
		}
	}
	if roots != 1117 || commits != 982 || changed != 595 {
		t.Fatal(roots, commits, changed)
	}
	if stable.updates != 20 || stable.first != 654 || !slices.Equal(stable.indirect, []int{838, 1046}) {
		t.Fatal("incomplete DAI/USDC sequence", stable)
	}
}
