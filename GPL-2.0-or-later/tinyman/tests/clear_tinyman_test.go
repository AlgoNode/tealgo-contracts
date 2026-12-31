//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "tinymanvault", pair{audit(t, tinyVault), audit(t, tinyClear9)}, 2, false)
		clearing(t, "tinymanvoting", pair{audit(t, tinyVoting), audit(t, tinyClear9)}, 1, false)
		clearing(t, "tinymanrewards", pair{audit(t, tinyRewards), audit(t, tinyClear9)}, 1, false)
		clearing(t, "talgo", pair{audit(t, talgoProgram), audit(t, talgoClear)}, 1, false)
		clearing(t, "talgostaking", pair{audit(t, stakingProgram), audit(t, talgoClear)}, 1, false)
		clearing(t, "tinymanamm", pair{audit(t, tinyAMM), audit(t, tinyClear7)}, 3, false)
		clearing(t, "tinymanrouter", pair{audit(t, tinyRouter), audit(t, tinyClear7)}, 0, false)
	})
}
