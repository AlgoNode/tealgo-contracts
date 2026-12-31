//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "orangecoin", pair{audit(t, orangeCoinDigest), audit(t, orangeCoinClear)}, 0, true)
		clearing(t, "orangeminer", pair{audit(t, orangeMinerDigest), audit(t, orangeMinerClear)}, 1, true)
	})
}
