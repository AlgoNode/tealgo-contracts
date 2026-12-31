// SPDX-License-Identifier: MIT

// Command compare executes the signed trading scenario against the original
// Solidity ABI in a fresh geth StateDB. Only the test peers are synthetic.
package main

import (
	"bytes"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
)

type row struct {
	Name       string
	Token, OK  bool
	Sender     []byte
	Args, Logs [][]byte
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read(path string) []byte { b, err := os.ReadFile(path); check(err); return b }
func deploy(cfg *runtime.Config, name string, id uint64) (common.Address, abi.ABI) {
	addr := common.BigToAddress(new(big.Int).SetUint64(id))
	code, err := hex.DecodeString(string(read(name + ".bin")))
	check(err)
	cfg.State.SetCode(addr, code, 0)
	program, _, err := runtime.Call(addr, nil, cfg)
	check(err)
	if len(program) == 0 {
		panic(name)
	}
	cfg.State.SetCode(addr, program, 0)
	cfg.State.SetNonce(addr, 1, 0)
	spec, err := abi.JSON(bytes.NewReader(read(name + ".abi")))
	check(err)
	return addr, spec
}

func input(kind string, b []byte) any {
	switch kind {
	case "bytes32":
		return [32]byte(b)
	case "bytes4":
		return [4]byte(b)
	case "address":
		return common.Address(b)
	case "uint256":
		return new(big.Int).SetBytes(b)
	case "bool":
		return b[0] == 128
	case "bytes":
		return b[2:]
	case "uint256[]":
		out := make([]*big.Int, binary.BigEndian.Uint16(b))
		for i := range out {
			out[i] = new(big.Int).SetBytes(b[2+32*i : 2+32*(i+1)])
		}
		return out
	case "address[]":
		out := make([]common.Address, binary.BigEndian.Uint16(b))
		for i := range out {
			out[i] = common.Address(b[2+20*i : 2+20*(i+1)])
		}
		return out
	}
	panic(kind)
}

func arc(value any) []byte {
	switch v := value.(type) {
	case common.Address:
		return v[:]
	case [32]byte:
		return v[:]
	case *big.Int:
		return v.FillBytes(make([]byte, 32))
	case bool:
		if v {
			return []byte{128}
		}
		return []byte{0}
	case []*big.Int:
		out := binary.BigEndian.AppendUint16(nil, uint16(len(v)))
		for _, n := range v {
			out = append(out, arc(n)...)
		}
		return out
	}
	panic(fmt.Sprintf("unexpected type %T", value))
}

// Recombine indexed and non-indexed fields in the Solidity declaration's
// original order. These events each have at most two dynamic arrays.
func event(spec abi.ABI, log *types.Log) []byte {
	e, err := spec.EventByID(log.Topics[0])
	check(err)
	values := map[string]any{}
	var indexed abi.Arguments
	for _, arg := range e.Inputs {
		if arg.Indexed {
			indexed = append(indexed, arg)
		}
	}
	check(abi.ParseTopicsIntoMap(values, indexed, log.Topics[1:]))
	check(e.Inputs.NonIndexed().UnpackIntoMap(values, log.Data))
	name := e.Name
	kinds := []string{}
	fields := [][]byte{}
	headSize := 0
	for _, arg := range e.Inputs {
		kind := strings.NewReplacer("address", "byte[20]", "bytes32", "byte[32]").Replace(arg.Type.String())
		b := arc(values[arg.Name])
		kinds = append(kinds, kind)
		fields = append(fields, b)
		if kind == "uint256[]" {
			headSize += 2
		} else {
			headSize += len(b)
		}
	}
	sig := sha512.Sum512_256([]byte(name + "(" + strings.Join(kinds, ",") + ")"))
	head := slices.Clone(sig[:4])
	var tail []byte
	for i, b := range fields {
		if kinds[i] == "uint256[]" {
			head = binary.BigEndian.AppendUint16(head, uint16(headSize+len(tail)))
			tail = append(tail, b...)
		} else {
			head = append(head, b...)
		}
	}
	return append(head, tail...)
}

func main() {
	var data struct {
		Token, Conditional, Receiver uint64
		Owner                        []byte
		Rows                         []row
	}
	check(json.NewDecoder(os.Stdin).Decode(&data))
	db, err := state.New(common.Hash{}, state.NewDatabaseForTesting())
	check(err)
	cfg := runtime.Config{Origin: common.Address(data.Owner), State: db, GasLimit: 30000000, BlockNumber: big.NewInt(1), Time: 1}
	c, ct := deploy(&cfg, "ConditionalTokens", data.Conditional)
	token, erc := deploy(&cfg, "Collateral", data.Token)
	deploy(&cfg, "Receiver", data.Receiver)
	events, rejections := 0, 0
	seen := map[string]bool{}
	for i, r := range data.Rows {
		addr, spec := c, ct
		if r.Token {
			addr, spec = token, erc
		}
		if r.Name == "reportPayoutChunks" {
			r.Name = "reportPayouts"
			var nums []byte
			for _, chunk := range r.Args[1:] {
				nums = append(nums, chunk[2:]...)
			}
			r.Args = [][]byte{r.Args[0], append(binary.BigEndian.AppendUint16(nil, uint16(len(nums)/32)), nums...)}
		}
		if !r.Token {
			seen[r.Name] = true
		}
		m := spec.Methods[r.Name]
		args := []any{}
		for j, b := range r.Args {
			args = append(args, input(m.Inputs[j].Type.String(), b))
		}
		call, err := spec.Pack(r.Name, args...)
		check(err)
		cfg.Origin = common.Address(r.Sender)
		hash := common.BigToHash(big.NewInt(int64(i + 1)))
		db.SetTxContext(hash, i, 0)
		ret, _, err := runtime.Call(addr, call, &cfg)
		if (err == nil) != r.OK {
			panic(fmt.Sprintf("call %d %s AVM success %v, EVM %v", i, r.Name, r.OK, err))
		}
		if !r.OK {
			rejections++
			continue
		}
		var logs [][]byte
		for _, log := range db.GetLogs(hash, 1, common.Hash{}, 1) {
			if log.Address != c {
				panic("unexpected log source")
			}
			logs = append(logs, event(ct, log))
			events++
		}
		out, err := m.Outputs.Unpack(ret)
		check(err)
		for _, v := range out {
			logs = append(logs, append([]byte{21, 31, 124, 117}, arc(v)...))
		}
		if !slices.EqualFunc(logs, r.Logs, bytes.Equal) {
			panic(fmt.Sprintf("call %d %s EVM %x AVM %x", i, r.Name, logs, r.Logs))
		}
	}
	if len(seen) != len(ct.Methods) {
		panic(fmt.Sprintf("tested %d of %d methods", len(seen), len(ct.Methods)))
	}
	fmt.Printf("Matched %d calls including %d rejections, %d ordered ConditionalTokens events, %d public methods\n", len(data.Rows), rejections, events, len(seen))
}
