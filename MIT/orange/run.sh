# SPDX-License-Identifier: MIT
# Quotes OrangeCoin and OrangeMiner, Copyright (c) 2023 Grzegorz Raczek.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash disable=SC2154
# Part of tests/run.sh: the builds of the ports of OrangeCoin and OrangeMiner and
# broken copies of them.
build orangecoin MIT/orange/coin.go
older orangecoin MIT/orange/coin.go
build orangeminer MIT/orange/miner.go
older orangeminer MIT/orange/miner.go

port=MIT/orange/coin test=TestM1OrangeCoin values=()
mutant mutant-coin-turn 'global.Round / turn * turn' '(global.Round + 1) / turn * turn'
mutant mutant-coin-reward 'reward := min(rate, left)' 'reward := rate'
mutant mutant-coin-receiver 'Receiver: last, Amount: reward' 'Receiver: currentMiner, Amount: reward'
mutant mutant-coin-log 'Itob(lastMinerEffort)' 'Itob(currentMinerEffort)'
mutant mutant-coin-halving 'if left == reward {' 'if left <= rate/2 {'
mutant mutant-coin-last 'count < lastHalving' 'count <= lastHalving'
mutant mutant-coin-half 'minerReward = rate / 2' 'minerReward = reward / 2'
mutant mutant-coin-spent 'effort - min(effort, lastMinerEffort)' 'effort * 0'
mutant mutant-coin-left 'if OptedIn(last, app.ID) {' 'if true {'
mutant mutant-coin-next $'\tcurrentMinerEffort = 0\n}' '}'
mutant mutant-coin-early 'global.LatestTimestamp >= startTimestamp' 'global.LatestTimestamp > startTimestamp'
mutant mutant-coin-over 'Assert(halving <= lastHalving, errOver)' 'Assert(halving < lastHalving, errOver)'
mutant mutant-coin-fee 'fee <= 20_000' 'fee < 20_000'
mutant mutant-coin-winner 'if effort > currentMinerEffort {' 'if effort >= currentMinerEffort {'
mutant mutant-coin-self $'\tif lastMiner == to {\n\t\teffort -= min(effort, lastMinerEffort)\n\t}\n' ''
mutant mutant-coin-writes $'\t\t\t\thalvingSupply = (supply - mined) / 2\n\t\t\t\tminerReward = rate / 2' $'\t\t\t\tminerReward = rate / 2\n\t\t\t\thalvingSupply = (supply - mined) / 2'
# Only the place of the first failure differs here.
mutant mutant-coin-order $'\tAssert(halving <= lastHalving, errOver)\n\tfee := txn.Fee\n\tAssert(fee <= 20_000, errFee)' $'\tfee := txn.Fee\n\tAssert(fee <= 20_000, errFee)\n\tAssert(halving <= lastHalving, errOver)'

port=MIT/orange/miner test=TestM1OrangeMiner values=()
mutant mutant-miner-scale 'perUnit bytes = "\x01\x00\x00\x00\x00\x00\x00\x00\x00"' 'perUnit bytes = "\xff\xff\xff\xff\xff\xff\xff\xff"'
mutant mutant-miner-config 'least >= 50_000' 'least > 50_000'
mutant mutant-miner-rate 'marketRateBps = rate' 'marketRateBps = fee'
mutant mutant-miner-join $'\t\tjoin(miningToken)\n\t\titxn.Submit(itxn.ApplicationCall{ApplicationID: miningApplication, OnCompletion: tx.ActionOptIn, Fee: 0})\n\t\tjoin(poolToken)' $'\t\tjoin(miningToken)\n\t\tjoin(poolToken)\n\t\titxn.Submit(itxn.ApplicationCall{ApplicationID: miningApplication, OnCompletion: tx.ActionOptIn, Fee: 0})'
mutant mutant-miner-kind 'Assert(before.TypeEnum == tx.KindPayment, errPayment)' ''
mutant mutant-miner-receiver 'before.Receiver == app.Address' 'before.Receiver != txn.Sender'
mutant mutant-miner-earned 'held + totalWithdrawn' 'held + 0*totalWithdrawn'
mutant mutant-miner-shared $'\tlastRewards = rewards\n' ''
mutant mutant-miner-box 'boxCost   = 2500 + 72*400' 'boxCost   = 2500 + 71*400'
mutant mutant-miner-time 'global.LatestTimestamp' 'global.Round'
mutant mutant-miner-total $'\tb.TotalSpent += spent\n' ''
mutant mutant-miner-dust 'if amount > 1 {' 'if amount > 0 {'
mutant mutant-miner-back 'Amount: amount - 1' 'Amount: amount'
mutant mutant-miner-paid $'\t\tbalances.Part(from).TotalWithdrawn += amount\n' ''
mutant mutant-miner-bound 'rewardsBps <= points' 'rewardsBps < points'
mutant mutant-miner-enough 'spent+minDeposit > deposited' 'spent+minDeposit >= deposited'
mutant mutant-miner-kept 'points-deposited*points/spent' '(spent-deposited)*points/spent'
mutant mutant-miner-pause 'rounds > 10' 'rounds > 9'
mutant mutant-miner-lowest 'insert+Extract(old, 0, 144)' 'insert+Extract(old, 16, 144)'
mutant mutant-miner-highest 'at < 160 &&' 'at < 144 &&'
mutant mutant-miner-round $'\tlastPriceRound = global.Round\n' ''
mutant mutant-miner-turn 'newTurn || app.Address != current' 'app.Address != current'
mutant mutant-miner-calls $'\t\tcalls++\n\t}\n\tdig(fee)' $'\t}\n\tdig(fee)'
mutant mutant-miner-median 'BoxExtract(history, 64, 16)' 'BoxExtract(history, 80, 16)'
mutant mutant-miner-best 'if median <= price {' 'if median > price {'
mutant mutant-miner-low 'Big(95)*median' 'Big(94)*median'
mutant mutant-miner-high 'Big(105)*median' 'Big(106)*median'
mutant mutant-miner-own 'effort -= lastEffort' 'effort -= min(effort, lastEffort)'
mutant mutant-miner-worth 'left = worth - effort' 'left = worth'
mutant mutant-miner-most 'mostInner = 256' 'mostInner = 255'
mutant mutant-miner-small $'\t\tif calls != mostInner && fee != left && left < global.MinTxnFee+fee {\n\t\t\tfee -= global.MinTxnFee\n\t\t}\n' ''
mutant mutant-miner-final 'calls != mostInner && fee != left' 'fee != left'
mutant mutant-miner-refund $'\tpendingCost += global.MinTxnFee\n\tif near' $'\tif near'
mutant mutant-miner-spent $'\tpendingCost = 0\n}\n\n// mine' $'}\n\n// mine'
# Only the place of the first failure differs in these two.
mutant mutant-miner-arguments $'\t\trate := Btoi(txn.ApplicationArgs[3])\n\t\tfee := Btoi(txn.ApplicationArgs[2])' $'\t\tfee := Btoi(txn.ApplicationArgs[2])\n\t\trate := Btoi(txn.ApplicationArgs[3])'
mutant mutant-miner-order $'\tAssert(rewardsBps <= points, errRewards)\n\tAssert(depositBps <= points, errDeposit)' $'\tAssert(depositBps <= points, errDeposit)\n\tAssert(rewardsBps <= points, errRewards)'
