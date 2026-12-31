// SPDX-License-Identifier: Apache-2.0
// Quotes Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial
// Limited and Copyright 2024 Circle Internet Group, Inc. See NOTICES.
// License: Apache-2.0, see LICENSE.

package main

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

func TestCalldata(t *testing.T) {
	iface, err := abi.JSON(strings.NewReader(`[{"type":"function","name":"removeRemoteTokenMessenger","inputs":[{"type":"uint32"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	input := call("removeRemoteTokenMessenger(uint32)", num(1))
	if err := validateCalldata(&iface, input); err != nil {
		t.Fatal(err)
	}
	oversized := call("removeRemoteTokenMessenger(uint32)", num(1))
	oversized[4] = 1
	for _, bad := range [][]byte{nil, input[:4], call("other(uint32)", num(1)), append(input, 0), oversized} {
		if validateCalldata(&iface, bad) == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}
