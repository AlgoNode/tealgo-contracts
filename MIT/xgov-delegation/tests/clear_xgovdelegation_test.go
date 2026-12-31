//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "voter", pair{audit(t, voterDigest), audit(t, delegationClear)}, 0, false)
	})
}
