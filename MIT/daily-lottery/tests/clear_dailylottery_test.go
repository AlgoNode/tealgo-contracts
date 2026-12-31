//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "dailylottery", pair{audit(t, dailyLotteryDigest), audit(t, dailyClear)}, 1, false)
		clearing(t, "dailyspinwin", pair{audit(t, dailySpinDigest), audit(t, dailyClear)}, 1, false)
	})
}
