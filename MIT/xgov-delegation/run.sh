# SPDX-License-Identifier: MIT
# Quotes the xGov delegation contracts, Copyright (c) 2026 Valar Solutions GmbH.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash
#
# Part of tests/run.sh: the builds of the Voter of the xGov delegation and broken
# copies of them.
build voter MIT/xgov-delegation/voter.go
older voter MIT/xgov-delegation/voter.go

port=MIT/xgov-delegation/voter test=TestM1Voter
mutant mutant-voter-caller 'Assert(app.CallerID != 0, "created by an application")' ''
mutant mutant-voter-schema 'Assert(txn.LocalNumUint == 8, "local numbers")' ''
mutant mutant-voter-owner 'txn.Sender == xgov || txn.Sender == manager' 'txn.Sender == xgov'
mutant mutant-voter-related 'Assert(creatorOf(id) == app.Creator, "unrelated application")' '_ = creatorOf(id)'
mutant mutant-voter-proposal 'return by == who' 'return by == who || by != who'
mutant mutant-voter-spent 'votesLeft = left - 1' 'votesLeft = left'
mutant mutant-voter-soon 'global.LatestTimestamp > end-window' 'global.LatestTimestamp >= end-window'
mutant mutant-voter-paused 'Assert(GetBit(shares, 128) != 0, "representative has no vote")' ''
mutant mutant-voter-width 'Assert(len(rest) == size, "answer width")' 'Assert(len(rest) >= size, "answer width")'
mutant mutant-voter-prefix 'Assert(Extract(data, 0, 4) == result, "no answer")' ''
mutant mutant-voter-shares 'votes * ExtractUint64(shares, 8) / whole' 'votes - approvals'
mutant mutant-voter-swapped 'vote(proposal, Itob(approvals), Itob(rejections))' 'vote(proposal, Itob(rejections), Itob(approvals))'
mutant mutant-voter-yield 'owner() || txn.Sender == app.Creator' 'owner()'
mutant mutant-voter-order $'who := person(1)\n\t\tby := person(2)' $'by := person(2)\n\t\twho := person(1)'
