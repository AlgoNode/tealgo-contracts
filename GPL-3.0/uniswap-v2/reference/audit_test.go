// SPDX-License-Identifier: GPL-3.0-or-later
// Quotes Uniswap V2 by Uniswap.
// License: GPL-3.0, see LICENSE.

package main

import (
	"bytes"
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
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// The comparison uses the unmodified Ethereum entry points on isolated copies
// of the adapted pre-call state. Neither the controls nor their costs feed
// back into the reference, the AVM ledgers or the published fee search.
type boundaryAudit struct {
	code                                 map[string][]byte
	nonces                               map[[2]address]uint64
	lastPermit                           map[[2]address][]byte
	controls, permits, committed, eth    int
	refunds, payouts, overflows          int
	delegated, thirdParty, plain, faults int
}

// Copy the exemption cursor as well as storage. Apply the same external
// settings at this block and transaction without advancing the main replay.
func isolatedCall(e *engine, r *root) *engine {
	clone, f := *e, *e.fixture
	clone.fixture = &f
	clone.cfg.State = e.cfg.State.Copy()
	clone.cfg.Time = e.Times[r.Block]
	if clone.trace {
		clone.advance(r, &record{})
	}
	return &clone
}

// Only the ETH and permit Router01 methods in these pinned fixtures.
func boundaryPath(r *root) ([]address, address) {
	input := r.Root.Input
	arg := func(i int) []byte { return input[4+32*i : 36+32*i] }
	addr := func(i int) address { return common.BytesToAddress(arg(i)) }
	isPermit := strings.Contains(r.Kind, "WithPermit")
	isETH := strings.Contains(r.Kind, "ETH")
	var path []address
	var to address
	switch {
	case isPermit:
		b := weth
		if !isETH {
			b = addr(1)
			to = addr(5)
		} else {
			to = addr(4)
		}
		path = []address{addr(0), b}
	case r.Kind == "Router01.addLiquidityETH":
		path = []address{addr(0), weth}
		to = addr(4)
	default:
		i := 2
		if hexutil.MustDecodeBig(r.Root.Value).Sign() != 0 {
			i = 1
		}
		to = addr(i + 1)
		offset := int(new(big.Int).SetBytes(arg(i)).Uint64() / 32)
		for j := 0; j < int(new(big.Int).SetBytes(arg(offset)).Uint64()); j++ {
			path = append(path, addr(offset+j+1))
		}
	}
	return path, to
}

// Copy mapped pool state to the addresses used by the deployed router.
// Permit removals always have a single pair.
func (a *boundaryAudit) installPools(e *engine, owner, to address, path []address) address {
	db := e.cfg.State
	set := func(id address, k, v []byte) { db.SetState(id, common.BytesToHash(k), common.BytesToHash(v)) }
	var pair address
	for i := 1; i < len(path); i++ {
		p := e.ByTokens[tokens(path[i-1], path[i])]
		// A missing pair must be created by the deployed factory.
		if e.alias[p] == zero {
			continue
		}
		pair = p
		// Pair layout: supply, factory, tokens, packed reserves, prices, kLast and lock.
		db.SetCode(p, a.code["b4e1"], 0)
		for _, slot := range []uint64{0, 5, 6, 7, 8, 9, 10, 11, 12} {
			set(p, word(slot), e.slot(p, slot))
		}
		for _, account := range []address{owner, p, to} {
			set(p, hash(pad(account), word(1)), e.slot(p, 1, account))
		}
		for _, token := range path[i-1 : i+1] {
			other := path[i-1]
			if token == other {
				other = path[i]
			}
			set(factory, hash(pad(other), hash(pad(token), word(2))), pad(p))
			slot := uint64(1)
			if token == weth {
				slot = 3
			}
			set(token, hash(pad(p), word(slot)), e.slot(token, 1, p))
		}
		for _, slot := range []uint64{4, 5} {
			set(shuf, hash(pad(p), word(slot)), e.slot(shuf, slot, p))
		}
	}
	return pair
}

func (a *boundaryAudit) run(t *testing.T, e *engine, r *root, lane string) {
	t.Helper()
	a.controls++
	n := e.count
	input := r.Root.Input
	owner := r.Root.From
	value := hexutil.MustDecodeBig(r.Root.Value)
	control := isolatedCall(e, r)
	db := control.cfg.State
	cfg := runtime.Config{
		Origin: owner, ChainConfig: params.MainnetChainConfig,
		BlockNumber: big.NewInt(int64(r.Block)), Time: e.Times[r.Block],
		State: db, Value: value, GasLimit: 10_000_000,
	}
	db.SetCode(router, a.code["f164"], 0)
	db.SetCode(factory, a.code["5c69"], 0)
	db.SetCode(weth, a.code["c02a"], 0)
	// The integrator code is outside this experiment. Model accepting recipients.
	db.SetCode(owner, nil, 0)
	db.SetBalance(owner, uint256.MustFromBig(value), 0)
	backing := new(uint256.Int).Lsh(uint256.NewInt(1), 192)
	db.SetBalance(weth, backing, 0)
	set := func(id address, k, v []byte) { db.SetState(id, common.BytesToHash(k), common.BytesToHash(v)) }
	isPermit := strings.Contains(r.Kind, "WithPermit")
	isETH := strings.Contains(r.Kind, "ETH")
	path, to := boundaryPath(r)
	db.SetCode(to, nil, 0)
	if to != owner {
		db.SetBalance(to, uint256.NewInt(0), 0)
	}
	pair := a.installPools(control, owner, to, path)
	var nonceKey, allowKey common.Hash
	id := [2]address{pair, owner}
	before := a.nonces[id]
	if isPermit {
		domain := hash(hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)")), hash([]byte("Uniswap V2")), hash([]byte("1")), word(1), pad(pair))
		set(pair, word(3), domain)
		nonceKey = common.BytesToHash(hash(pad(owner), word(4)))
		allowKey = common.BytesToHash(hash(pad(router), hash(pad(owner), word(2))))
		set(pair, nonceKey[:], word(before))
		set(pair, allowKey[:], e.slot(pair, 2, owner, router))
	}
	db.Finalise(cfg.ChainConfig.Rules(cfg.BlockNumber, false, cfg.Time))
	prior := db.Copy()
	out, _, err := runtime.Call(router, input, &cfg)
	reason, _ := abi.UnpackRevert(out)
	if err != nil && reason == "" {
		reason = err.Error()
	}
	var stream bytes.Buffer
	e.encoder = json.NewEncoder(&stream)
	e.root(r)
	dec := json.NewDecoder(&stream)
	var row record
	for dec.More() {
		check(dec.Decode(&row))
	}
	if row.Index != n || row.OK != (err == nil) || row.Reason != reason || row.OK && !bytes.Equal(out, row.Return) {
		t.Errorf("%s %d %s: deployed result %v %q vs adapted %v %q", lane, n, r.Kind, err, reason, row.OK, row.Reason)
	}
	if isPermit {
		after := db.GetState(pair, nonceKey).Big().Uint64()
		want := before
		if err == nil {
			want++
		}
		if after != want {
			t.Fatalf("permit %d nonce %d -> %d", n, before, after)
		}
		if row.Commit {
			a.nonces[id] = after
			a.committed++
		}
		a.permits++
		if (before > 0) != (n == 839) || (n == 790 && reason != "UniswapV2Router: INSUFFICIENT_A_AMOUNT") {
			t.Fatalf("unexpected permit outcome at %d: nonce %d, reason %q", n, before, reason)
		}
		if before > 0 {
			if !bytes.Equal(a.lastPermit[id], input) || reason != "UniswapV2: INVALID_SIGNATURE" {
				t.Fatalf("expected a repeated permit at %d", n)
			}
		}
		a.lastPermit[id] = input
		// Last four words are approveMax, v, r and s.
		maxApproval := input[len(input)-3*32-1] != 0
		allowance := db.GetState(pair, allowKey)
		if maxApproval || allowance != (common.Hash{}) || !bytes.Equal(e.slot(pair, 4, owner), word(0)) {
			t.Fatalf("%d: permit allowance or adapted nonce changed", n)
		}
		fmt.Printf("PERMIT\t%s\t%d\t%t\t%d\t%d\t%x\t%t\n", lane, n, maxApproval, before, after, allowance[:], row.Commit)
	}
	if !isETH {
		return
	}
	refund, paid := new(big.Int), new(big.Int)
	if err == nil {
		if value.Sign() != 0 {
			refund = db.GetBalance(owner).ToBig()
		} else {
			paid = db.GetBalance(to).ToBig()
		}
		delta := new(big.Int).Sub(db.GetBalance(weth).ToBig(), backing.ToBig())
		expected := new(big.Int).Sub(value, refund)
		expected.Sub(expected, paid)
		if delta.Cmp(expected) != 0 || !db.GetBalance(router).IsZero() {
			t.Fatalf("%d native settlement", n)
		}
	}
	a.eth++
	if row.Commit {
		if refund.Sign() > 0 || paid.Sign() > 0 {
			// A recipient that declines native currency exercises a failure path
			// that paying in ERC20 balances cannot test. This is a sensitivity
			// experiment, not a claim about the original recipient code.
			recipient := to
			if refund.Sign() > 0 {
				recipient = owner
			}
			prior.SetCode(recipient, common.FromHex("60006000fd"), 0) // REVERT(0,0)
			cfg.State = prior
			rejected, _, failure := runtime.Call(router, input, &cfg)
			why, _ := abi.UnpackRevert(rejected)
			if failure == nil || why != "TransferHelper: ETH_TRANSFER_FAILED" {
				t.Fatalf("%s %d: unexpected result for rejecting receiver %v %q", lane, n, failure, why)
			}
			if isPermit && prior.GetState(pair, nonceKey).Big().Uint64() != before {
				t.Fatal("failed settlement consumed permit")
			}
		}
		if value.BitLen() > 64 {
			a.overflows++
		}
		if refund.Sign() > 0 {
			a.refunds++
		}
		if paid.Sign() > 0 {
			a.payouts++
		}
	}
	fmt.Printf("NATIVE\t%s\t%d\t%s\t%t\t%s\t%s\t%s\n", lane, n, r.Kind, row.Commit, value, refund, paid)
}

func TestHistoricalBoundaries(t *testing.T) {
	base := os.Getenv("M16_AUDIT")
	if base == "" {
		t.Skip("needs the traces of the historical calls")
	}
	inputs := os.Getenv("M16_ASSETS")
	a := boundaryAudit{code: map[string][]byte{}, lastPermit: map[[2]address][]byte{}}
	for _, k := range []string{"f164", "5c69", "c02a", "b4e1"} {
		code, err := os.ReadFile(filepath.Join(inputs, k+".code"))
		check(err)
		a.code[k] = code
	}
	for _, lane := range []string{"fixture", "fixture_flash"} {
		a.nonces = map[[2]address]uint64{}
		e := newEngine(base, openFixture(filepath.Join(os.Getenv("M16_ROOTS"), lane)))
		if lane == "fixture" {
			e.configure(base, inputs)
		}
		e.replay(func(r *root) {
			for _, x := range r.Before {
				delegated := bytes.HasPrefix(x.Input, selector("transferFrom(address,address,uint256)"))
				if x.From != r.Root.From {
					t.Fatal("unmodeled integrator sender")
				}
				thirdParty := delegated && common.BytesToAddress(x.Input[4:36]) != x.From
				if delegated {
					a.delegated++
				} else {
					a.plain++
				}
				if thirdParty {
					a.thirdParty++
				}
				fmt.Printf("PRE\t%s\t%d\t%t\t%t\n", lane, e.count, delegated, thirdParty)
			}
			if r.Blocked != zero {
				// Same input and balances with just the observed token fault removed.
				unblocked := *r
				unblocked.Blocked = zero
				clone := isolatedCall(e, &unblocked)
				to, data := clone.calls(&unblocked, &record{Data: r.Root.Input})
				out, _, err := runtime.Call(to, data, &clone.cfg)
				reason, _ := abi.UnpackRevert(out)
				if err != nil {
					t.Fatalf("unblocked swap %d failed: %v %s", e.count, err, reason)
				}
				fmt.Printf("UNBLOCKED\t%d\t%v\t%s\n", e.count, err, reason)
				a.faults++
			}
			if r.Root.To == router && (strings.Contains(r.Kind, "ETH") || strings.Contains(r.Kind, "WithPermit")) {
				a.run(t, e, r, lane)
			} else {
				e.encoder = json.NewEncoder(io.Discard)
				e.root(r)
			}
		})
		if e.trace {
			e.checkCoverage()
		}
	}

	got := []int{a.controls, a.permits, a.committed, a.eth, a.refunds, a.payouts, a.overflows, a.delegated, a.thirdParty, a.plain, a.faults}
	if !slices.Equal(got, []int{335, 15, 13, 331, 56, 49, 12, 30, 30, 92, 3}) {
		t.Fatalf("boundary coverage changed %v", got)
	}
	t.Logf("controls, permits, commits, ETH calls, refunds, payouts, wide inputs, delegated transfers, third-party debits, direct transfers, faults %v", got)
}
