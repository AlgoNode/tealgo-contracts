// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Check every coordinate and compression constant against solc's input, including PUB_2 whose
// coefficient (exitCode) is zero in every successful submission.
func TestVerificationKey(t *testing.T) {
	dir := os.Getenv("SP1_VERIFIER_SRC")
	if dir == "" {
		t.Skip("run via run.sh with the pinned Solidity sources")
	}
	source := read(filepath.Join(dir, "Groth16Verifier.sol"))
	port := read("../verifier.go")
	constants := map[string][]byte{}
	literal := regexp.MustCompile(`(?m)^\t(\w+) += FromHex\("([0-9a-f]{64})"\)$`)
	for _, m := range literal.FindAllSubmatch(port, -1) {
		word, err := hex.DecodeString(string(m[2]))
		if err != nil {
			t.Fatal(err)
		}
		constants[string(m[1])] = word
	}
	coord := regexp.MustCompile(`uint256 constant (R|P|FRACTION_(?:1_2|27_82|3_82)_FP|EXP_(?:INVERSE|SQRT)_FP|(?:ALPHA|BETA_NEG|GAMMA_NEG|DELTA_NEG|CONSTANT|PUB_[0-4])_[XY](?:_[01])?) = (\w+);`)
	pairs := coord.FindAllSubmatch(source, -1)
	if len(pairs) != 33 {
		t.Fatal("incomplete verification key or compression constants")
	}
	for _, m := range pairs {
		name := string(m[1])
		if name == "R" {
			name = "scalarOrder"
		}
		n, ok := new(big.Int).SetString(string(m[2]), 0)
		if !ok || !bytes.Equal(constants[name], n.FillBytes(make([]byte, 32))) {
			t.Errorf("different word %s", name)
		}
	}
}
