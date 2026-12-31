// SPDX-License-Identifier: MIT
// Derived from OrangeCoin, Copyright (c) 2023 Grzegorz Raczek.
// License: MIT, see the file LICENSE beside this one.
// Source: src/OrangeCoin.algo.ts, github.com/grzracz/Orange at bf90cae6.
// Changed on 2026-12-28: rewritten in TealGo.

// Package orangecoin is OrangeCoin, mainnet application 1284326447. It issues
// the token ORA to those who pay high transaction fees. Fees count as effort.
// Every five rounds the miner with the most effort gets a reward, which halves
// each time that half of the remaining supply is out.
//
//tealgo:app
package orangecoin

import "tealgo/tx"

const (
	supply      = 4_000_000_00000000
	firstReward = 1_04857600
	turn        = 5 // rounds
	lastHalving = 16
	start       = 1_704_067_200 // 2024-01-01

	note = "John Alan Woods 01/Dec/2023 You know, I can pull metrics out of the air too, whatever, 8 million transactions over the last week, I don't know, my mom has four oranges."
	url  = "ipfs://QmUitxJuPJJrcuAdAiVdEEpuzGmsELGgAvhLd5FiXRShEu#arc3"
	hash = FromHex("d3fd51be2ee8c2b17a7ae826d349c0df20feab8a4d680303401c741560c32436")
)

var (
	errAction  = errors.New("action")
	errCreate  = errors.New("create.selector")
	errMethod  = errors.New("no such method")
	errOptIn   = errors.New("opt-in with arguments")
	errAddress = errors.New("address")
	errJoined  = errors.New("miner has not joined")
	errEarly   = errors.New("not started")
	errOver    = errors.New("halving")
	errFee     = errors.New("fee")
)

var (
	token = Global[uint64]("token")
	block = Global[uint64]("block")

	totalEffort       = Global[uint64]("total_effort")
	totalTransactions = Global[uint64]("total_transactions")

	halving       = Global[uint64]("halving")
	halvingSupply = Global[uint64]("halving_supply")
	minedSupply   = Global[uint64]("mined_supply")
	minerReward   = Global[uint64]("miner_reward")

	lastMiner       = Global[address]("last_miner")
	lastMinerEffort = Global[uint64]("last_miner_effort")

	currentMiner       = Global[address]("current_miner")
	currentMinerEffort = Global[uint64]("current_miner_effort")

	startTimestamp = Global[uint64]("start_timestamp")

	efforts = Local[uint64]("effort")
)

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call OptIn bare
//tealgo:wire call NoOp mine(address)void
func Approve() bool {
	switch txn.OnCompletion {
	case tx.ActionNoOp:
		if txn.ApplicationID == 0 {
			Assert(txn.NumAppArgs == 0 || txn.ApplicationArgs[0] == Selector("createApplication()void"), errCreate)
			createApplication()
		} else {
			Assert(txn.ApplicationArgs[0] == Selector("mine(address)void"), errMethod)
			to := txn.ApplicationArgs[1]
			Assert(len(to) == 32, errAddress)
			mine(AsAddress(to))
		}
	case tx.ActionOptIn:
		Assert(txn.ApplicationID != 0, errAction)
		Assert(txn.NumAppArgs == 0, errOptIn)
		useLocalState()
	default:
		panic(errAction)
	}
	return true
}

func createApplication() {
	token = 0
	block = 0
	totalEffort = 0
	totalTransactions = 0
	halving = 0
	halvingSupply = supply / 2
	minedSupply = 0
	minerReward = firstReward
	lastMiner = Zero()
	lastMinerEffort = 0
	currentMiner = Zero()
	currentMinerEffort = 0
	startTimestamp = start
}

// useLocalState also issues the token when the first miner joins.
func useLocalState() {
	if token == 0 {
		itxn.Submit(itxn.AssetConfig{
			Total: supply, Decimals: 8, UnitName: "ORA", Name: "Orange", URL: url, MetadataHash: hash,
			Manager: app.Address, Reserve: app.Address, Note: note, Fee: 0,
		})
		token = InnerField(0, CreatedAssetID)
	}
	efforts = 0
}

// checkBlock pays the winner of the turn before the last call and begins the
// next turn. A winner who has not joined ORA gets nothing.
func checkBlock() {
	now := global.Round / turn * turn
	if block == now {
		return
	}
	last, coin := lastMiner, token
	if _, joined := Holding(last, coin, AssetBalance); joined {
		rate, left := minerReward, halvingSupply
		reward := min(rate, left)
		itxn.Submit(itxn.AssetTransfer{Asset: coin, Receiver: last, Amount: reward, Fee: 0})
		Log(Encode(last) + Itob(lastMinerEffort))
		mined := minedSupply + reward
		minedSupply = mined
		halvingSupply = left - reward
		if left == reward {
			count := halving + 1
			halving = count
			if count < lastHalving {
				halvingSupply = (supply - mined) / 2
				minerReward = rate / 2
			} else {
				halvingSupply = supply - mined
			}
		}
	}
	if OptedIn(last, app.ID) {
		effort := efforts[last]
		efforts[last] = effort - min(effort, lastMinerEffort)
	}
	block = now
	lastMiner = currentMiner
	lastMinerEffort = currentMinerEffort
	currentMinerEffort = 0
}

func mine(to address) {
	Assert(efforts.Exists(to), errJoined)
	Assert(global.LatestTimestamp >= startTimestamp, errEarly)
	Assert(halving <= lastHalving, errOver)
	fee := txn.Fee
	Assert(fee <= 20_000, errFee)
	checkBlock()
	totalEffort += fee
	totalTransactions++
	effort := efforts[to] + fee
	efforts[to] = effort
	if lastMiner == to {
		effort -= min(effort, lastMinerEffort)
	}
	if effort > currentMinerEffort {
		currentMiner = to
		currentMinerEffort = effort
	}
}

//tealgo:clear version-only
func Clear() {}
