// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

// Both VMs receive the same transformed calldata. Use the Ethereum ABI
// library to check the dynamic offset, path and value conversion separately.
func TestETHSwap(t *testing.T) {
	pack := func(types []string, args ...any) []byte {
		var schema abi.Arguments
		for _, name := range types {
			kind, err := abi.NewType(name, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			schema = append(schema, abi.Argument{Type: kind})
		}
		out, err := schema.Pack(args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	path := []address{weth, common.HexToAddress("0x1111"), common.HexToAddress("0x2222")}
	to := common.HexToAddress("0x3333")
	n, limit, deadline := big.NewInt(71), big.NewInt(19), big.NewInt(123456)
	for _, tc := range []struct {
		name, sig string
		a, b      *big.Int
	}{
		{"swapExactETHForTokens", exactIn, n, limit},
		{"swapETHForExactTokens", exactOut, limit, n},
	} {
		r := &root{Kind: "Router01." + tc.name}
		r.Root.To = router
		r.Root.Value = "0x47"
		r.Root.Input = join(selector(tc.name+"(uint256,address[],address,uint256)"), pack([]string{"uint256", "address[]", "address", "uint256"}, limit, path, to, deadline))
		got, approval := new(fixture).adapt(r)
		want := join(selector(tc.sig), pack([]string{"uint256", "uint256", "address[]", "address", "uint256"}, tc.a, tc.b, path, to, deadline))
		if !bytes.Equal(got, want) || approval != nil {
			t.Errorf("%s: wrong normalized calldata", tc.name)
		}
	}
}

func TestTransferTree(t *testing.T) {
	actor := common.HexToAddress("0x101")
	f := fixture{Tokens: []address{weth}}
	rootCall := &root{Who: "contract"}
	rootCall.Root.From = actor
	rootCall.Root.TraceAddress = []int{3}
	x := func(from address, path ...int) transfer { return transfer{From: from, To: weth, TA: path} }
	f.attach([]*root{rootCall}, tree{Err: [][]int{{1}}, Xfers: []transfer{
		x(actor, 1, 1),              // reverted
		x(actor, 2), x(actor, 2, 1), // proxy and its delegate
		x(router, 3, 0),   // produced by the system itself
		x(actor, 3, 1, 2), // repayment
	}})
	if len(rootCall.Before) != 1 || len(rootCall.Before[0].TA) != 1 || len(rootCall.During) != 1 || len(rootCall.After) != 0 {
		t.Fatal("transfer attribution changed")
	}
}

func TestSpeculativeFrame(t *testing.T) {
	f := fixture{Tokens: []address{weth}, trace: true}
	actor := common.HexToAddress("0x101")
	call := func(path ...int) *root {
		r := &root{Who: "contract"}
		r.Root.From = actor
		r.Root.TraceAddress = path
		return r
	}
	a, b, c := call(2, 3), call(2, 4), call(3)
	pay := func(path ...int) transfer { return transfer{From: actor, To: weth, TA: path} }
	f.attach([]*root{a, b, c}, tree{Err: [][]int{{2}, {2, 1}}, Xfers: []transfer{
		pay(2, 1, 0), // failed sibling
		pay(2, 2),    // visible until [2] returns
		pay(2, 5),    // cannot escape [2]
	}})
	if !a.Hold || !a.Frame || b.Hold || !b.Frame || c.Frame || len(a.Before) != 1 || a.Before[0].TA[1] != 2 || len(b.Before)+len(c.Before) != 0 {
		t.Fatalf("incorrect rollback boundaries %+v %+v %+v", a, b, c)
	}
}

func TestOutputTransferFault(t *testing.T) {
	pair := common.HexToAddress("0x1234")
	f := fixture{Pairs: map[address]pairInfo{pair: {pair, usdc, weth}}}
	for _, tc := range []struct {
		path []int
		want address
	}{
		{[]int{2}, zero}, // the root failing is insufficient evidence
		{[]int{2, 1}, zero},
		{[]int{2, 0}, usdc},
	} {
		r := &root{Kind: "pair.swap"}
		r.Root.To = pair
		r.Root.Input = join(selector("swap(uint256,uint256,address,bytes)"), word(1), word(0))
		r.Root.TraceAddress = []int{2}
		f.frames([]*root{r}, tree{Err: [][]int{tc.path}})
		if r.Blocked != tc.want {
			t.Fatal(tc.path, r.Blocked)
		}
	}
}
