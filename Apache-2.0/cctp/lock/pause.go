// SPDX-License-Identifier: Apache-2.0
// Derived from Circle CCTP, Copyright (c) 2022, 2024 Circle Internet Financial Limited
// and Copyright 2024 Circle Internet Group, Inc. All rights reserved. See ../NOTICES.
// License: Apache-2.0, see ../LICENSE. Dependency terms in ../LICENSE.MIT,
// ../LICENSE.OZ and ../LICENSE.stub for the Algorand Foundation USDC stand-in.
// Source: github.com/algorandfoundation/puya-sol at 8285292d4197c786ec7d5c4c5635bb8f69b29cbc,
// tests/chainwide-historical-diff/cases/cd_cctp_{transmitter,messenger,minter}/source.sol
// and cd_cctp_minter/deps/argdep_a0b86991/prepared.sol. V2 from github.com/circlefin/
// evm-cctp-contracts at 6e7513cdb2bee6bb0cddf331fe972600fc5017c9, src/v2.
// Ported to separate ARC-4 applications with native ledger authorization, 2026-12-27 and 2026-12-28.

//tealgo:package
package lock

var Pauser = Global[address]("pauser")
var Paused = Global[uint64]("paused")

var ErrPauser = errors.New("only pauser")

type PauserChanged struct{ NewAddress address }

func Update(to address) {
	Assert(to != Zero(), "zero pauser")
	Pauser = to
	Emit(PauserChanged{NewAddress: to})
}
func Active() { Assert(Paused.GetOr(0) == 0, "paused") }
