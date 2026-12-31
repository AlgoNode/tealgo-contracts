# SPDX-License-Identifier: MIT
# Quotes Réti, Copyright (c) 2024 Algorand Foundation.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash
#
# Part of tests/run.sh: the builds of the port of the Réti ValidatorRegistry and
# broken copies of it. It needs the clear program of the pools that it creates.
each MIT/reti/reti.go
settle # the refusal of the pool, which legacy removes
legacy reti MIT/reti/reti.go
file=MIT/reti/registry.go
build retiregistry $file -D CLEAR=0x0b
older retiregistry $file -D CLEAR=0x0b
# Only for AVM 14, like the port of the pool.
build retiregistry-chain $file -D CLEAR=0x0e

port=MIT/reti/registry test=TestM1ValidatorRegistry values=(-D CLEAR=0x0b)
mutant mutant-registry-final 'Assert(GetBit(ready, 0) == 0, "the program is final")' ''
mutant mutant-registry-spam 'Group(at).Fee > 10_000_000' 'Group(at).Fee >= 10_000_000'
mutant mutant-registry-epoch 'rounds >= 1 && rounds <= 1_000_000' 'rounds >= 1 && rounds < 1_000_000'
mutant mutant-registry-owner 'Assert(nfdOwner(id) == AddressBytes(txn.Sender), ErrNFDOwner)' ''
mutant mutant-registry-cap 'amount < mostStake()' 'amount <= mostStake()'
mutant mutant-registry-share 'return min(even, most)' 'return max(even, most)'
mutant mutant-registry-late "Assert(ends > global.LatestTimestamp, \"can't stake" "Assert(ends >= global.LatestTimestamp, \"can't stake"
mutant mutant-registry-deposit 'amount -= forStaker' ''
mutant mutant-registry-least 'least = 1' 'least = 0'
mutant mutant-registry-parent 'Btoi(CellBytes(parent)) == word(settings, gateAssets)' 'Btoi(CellBytes(parent)) != 0'
mutant mutant-registry-first 'first = false' '_ = first'
mutant mutant-registry-place 'if word(keys, at) == 0 {' 'if free == places*keySize && word(keys, at) == 0 {'
mutant mutant-registry-reserve 'if global.OpcodeBudget < 500 {' 'if global.OpcodeBudget < 400 {'
mutant mutant-registry-scratch 'ScratchPut(255, found)' '_ = found'
mutant mutant-registry-caller 'Assert(AddressBytes(txn.Sender) == addressOf(id), "pool caller")' ''
mutant mutant-registry-key 'Assert(id == value(of, pool(n)), "The passed in app id doesn'"'"'t match the passed in ids")' ''
mutant mutant-registry-held 'value(of, heldBack) >= reward' 'value(of, heldBack) > reward'
mutant mutant-registry-sold ' && part(of, boss, 32) != who' ''
mutant mutant-registry-epochs 'last-last%length == global.Round-global.Round%length' 'global.Round-last < length'
mutant mutant-registry-node "Assert(node-1 != i/3, \"can't move to same node\")" ''
mutant mutant-registry-spare 'token) - reserved' 'token)'
mutant mutant-registry-fee 'ApplicationID: nfdRegistry, Fee: 0' 'ApplicationID: nfdRegistry, Fee: itxn.DefaultFee()'
mutant mutant-registry-order $'_ = payload(3)\n\t\tid := number(2)' $'id := number(2)\n\t\t_ = payload(3)'
values=()

port=MIT/reti/reti test=TestM1Clear values=()
mutant mutant-clear-reti $'//tealgo:clear version-only\nfunc Clear() {}' $'//tealgo:clear\nfunc Clear() bool { return true }'

port=MIT/reti/reti test=TestM1Reti values=()
mutant mutant-reti-rest 'timesRest(added)' 'timesRest(reward)'
mutant mutant-reti-bin 'global.Round < binStart+rounds' 'global.Round <= binStart+rounds'
mutant mutant-reti-average 'stake > Big(300_000_000_000)' 'stake >= Big(300_000_000_000)'
mutant mutant-reti-return '/ stake * Big(365)' '* Big(365) / stake'
mutant mutant-reti-last 'for i := range seats {' 'for i := range 199 {'
mutant mutant-reti-fee 'Itob(validator)}, Fee: 0' 'Itob(validator)}, Fee: itxn.DefaultFee()'
mutant mutant-reti-order \
  $'Assert(Group(at).Receiver == app.Address, ErrReceiver)\n\tAssert(Group(at).Amount == cost, ErrAmount)' \
  $'Assert(Group(at).Amount == cost, ErrReceiver)\n\tAssert(Group(at).Receiver == app.Address, ErrAmount)'
mutant mutant-reti-reserve 'find(staker, 300)' 'find(staker, 200)'
mutant mutant-reti-late 'row.Since >= begin' 'row.Since > begin'
mutant mutant-reti-saturated 'total), reward-usual)' 'total), reward-usual+usual)'
