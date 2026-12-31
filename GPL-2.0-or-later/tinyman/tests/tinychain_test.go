//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"fmt"
	"math/rand/v2"
	"testing"

	tx "github.com/algorand/go-algorand/data/transactions"
)

// TestM1TinymanChain runs the ports of the Vault, of Proposal Voting and of
// Rewards together. Everything but their programs must be as with the three
// originals.
func TestM1TinymanChain(t *testing.T) {
	clear := audit(t, tinyClear9)
	originals, ports := map[string]pair{}, map[string]pair{}
	for name, digest := range map[string]string{"vault": tinyVault, "voting": tinyVoting, "rewards": tinyRewards} {
		originals[name], ports[name] = pair{audit(t, digest), clear}, built(t, "tinyman"+name).pair
	}
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			programs := []map[string]pair{originals, ports}
			sameTogether(t, [2]pair{originals["voting"], ports["voting"]}, func(w *world, arm int) map[string]int {
				return tinyChain(w, programs[arm], seed)
			}, lockNew, lockMore, lockExtend, lockWithdraw, votePropose, voteApprove, voteCast, voteExecute, rewardPeriod, rewardClaim)
		})
	}
}

// tinyChain mixes the calls of the three contracts and counts those that pass.
func tinyChain(w *world, programs map[string]pair, seed uint64) map[string]int {
	rng := rand.New(rand.NewPCG(seed, 110))
	locks := programs["vault"]
	x := newRewards(w, &locks)
	vault, votes := x.vault, x.voteWorld
	uints, slices := x.uints, x.slices
	x.uints, x.slices = 8, 2
	x.jump(150 * tinyWeek) // the first locks end during the test
	x.catchUp()
	votes.begin()
	x.good(x.tell(tinyOwner, voteThreshold, 10*tinyUnit))
	x.good(x.tell(tinyOwner, voteQuorum, 10*tinyUnit))
	voting := x.id
	x.id, x.code, x.uints, x.slices = 0, programs["rewards"], uints, slices
	x.begin()
	rewards := x.id
	x.good(x.starts(tinyOwner, 1000*tinyUnit))
	x.must("setup.tokens", x.transfer(tinyManager, x.id.Address(), x.tiny, 1<<50))
	passed := map[string]int{}
	try := func(group ...tx.Transaction) bool { return x.counted(passed, group...) }
	n := 0
	for range 150 {
		who := tinyAlice + rng.IntN(3)
		x.id = vault
		switch rng.IntN(12) {
		case 0, 1:
			x.jump([]uint64{rng.Uint64N(tinyWeek), rng.Uint64N(20 * tinyWeek)}[rng.IntN(2)])
			x.catchUp()
		case 2:
			try(x.withdraws(who))
			try(x.locks(who, (10+rng.Uint64N(1000))*tinyUnit, x.week(5+rng.Uint64N(100)))...)
		case 3:
			try(x.adds(who, (10+rng.Uint64N(1000))*tinyUnit)...)
		case 4:
			end := x.lock(who)[1]
			try(x.extends(who, end-end%tinyWeek+rng.Uint64N(20)*tinyWeek))
		case 5, 6, 7, 8: // a proposal from its first to its last call
			x.id = voting
			created := x.now()
			if !try(votes.proposes(who, n+1, tinyBob)) || !try(votes.asks(voteApprove, n+1)) {
				continue
			}
			n++
			start, end := votes.times(n)
			x.at(start)
			for who := tinyAlice; who <= tinyCarol; who++ {
				vote := votes.votes(who, n, []uint64{0, 1, 1, 2}[rng.IntN(4)])
				vote.ApplicationArgs[3] = word(x.powerAt(who, created))
				try(vote)
				x.id = vault
				if rng.IntN(3) == 0 {
					try(x.adds(who, (10+rng.Uint64N(1000))*tinyUnit)...)
				}
				x.id = voting
			}
			x.at(end)
			try(votes.asks(voteExecute, n)) // a moment too early
			x.jump(1)
			try(votes.asks(voteExecute, n))
			try(votes.asks(voteProposal, n))
			x.catchUp()
		case 9, 10:
			x.id = rewards
			for x.periodStart(x.holds("reward_period_count")+1) <= x.now() {
				entry := x.holds("reward_history_count") - 1 // the last one that began in time
				for ; entry > 0 && !try(x.closes(entry)); entry-- {
				}
				if entry == 0 {
					try(x.closes(0))
				}
			}
			try(x.pays(tinyOwner, rng.Uint64N(1<<40)))
		default:
			x.id = rewards
			try(x.claims(who, rng.Uint64N(x.holds("reward_period_count")+1), 1+rng.Uint64N(3)))
		}
	}
	return passed
}
