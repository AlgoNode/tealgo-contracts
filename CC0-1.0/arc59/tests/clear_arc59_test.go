//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "arc59", pair{audit(t, arcDigest), audit(t, "01ba4719c80b6fe911b091a7c05124b64eeece964e09c058ef8f9805daca546b")}, 0, true)
	})
}
