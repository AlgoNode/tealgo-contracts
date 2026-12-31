// SPDX-License-Identifier: Apache-2.0
// Quotes Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial
// Limited and Copyright 2024 Circle Internet Group, Inc. See NOTICES.
// License: Apache-2.0, see LICENSE.

package main

import (
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Observe Solidity's public views independently of the TealGo writes. Each
// key names a semantic field. Mapping suffixes use the exact argument bytes.
func (e *engine) observe(r *record) {
	r.Boxes = map[string][]byte{}
	probe := func(key string, to address, sig string, args ...[]byte) []byte {
		value := e.must(address{}, to, call(sig, args...))
		if len(value) != 32 {
			panic(sig)
		}
		r.Boxes[fmt.Sprintf("%x", key)] = value
		return value
	}
	for _, a := range []address{e.t, e.m, e.b} {
		suffix := string(a[:])
		probe("o"+suffix, a, "owner()")
		probe("p"+suffix, a, "pendingOwner()")
		probe("r"+suffix, a, "rescuer()")
		if a != e.m {
			probe("a"+suffix, a, "pauser()")
		}
	}
	probe("g", e.t, "attesterManager()")
	probe("h", e.t, "signatureThreshold()")
	count := probe("c", e.t, "getNumEnabledAttesters()")
	for i := range int(count[31]) {
		a := e.must(address{}, e.t, call("getEnabledAttester(uint256)", num(i)))
		probe("s"+string(a[12:]), e.t, "isEnabledAttester(address)", a)
	}
	probe("l", e.m, "localMinter()")
	probe("j", e.b, "localTokenMessenger()")
	probe("k", e.b, "tokenController()")
	probe("b", e.b, "burnLimitsPerMessage(address)", pad(e.u))
	probe("S", e.u, "totalSupply()")
	if e.version == 1 {
		probe("n", e.t, "nextAvailableNonce()")
	} else {
		probe("f", e.m, "feeRecipient()")
		probe("d", e.m, "denylister()")
		probe("N"+string(num(0)), e.t, "usedNonces(bytes32)", num(0))
	}
	remote := func(source []byte) {
		probe("m"+string(source[28:]), e.m, "remoteTokenMessengers(uint32)", source)
	}
	remote(num(1))
	remote(num(6))
	balance := func(who []byte) { probe("B"+string(who[12:]), e.u, "balanceOf(address)", who) }
	balance(pad(e.b))
	if len(r.Sender) == 0 {
		return
	}
	who := common.LeftPadBytes(r.Sender, 32)
	balance(who)
	probe("A"+string(r.Sender), e.u, "allowance(address,address)", who, pad(e.m))
	d := r.Data[4:]
	pair := func(source, token []byte) {
		probe("t"+string(source[28:])+string(token), e.b, "getLocalToken(uint32,bytes32)", source, token)
	}
	switch fmt.Sprintf("%x", r.Data[:4]) {
	case "2b2b90e1":
		pair(d[32:64], d[64:96])
	case "da87e448", "f79fd08e":
		remote(d[:32])
	case "57ecfd28":
		msg := d[96:]
		nonce := crypto.Keccak256(msg[4:8], msg[12:20])
		body := msg[116:]
		if e.version == 2 {
			nonce = msg[12:44]
			body = msg[148:]
			balance(e.must(address{}, e.m, call("feeRecipient()")))
		}
		probe("N"+string(nonce), e.t, "usedNonces(bytes32)", nonce)
		pair(common.LeftPadBytes(msg[4:8], 32), body[4:36])
		balance(pad(common.BytesToAddress(body[36:68])))
	}
}
