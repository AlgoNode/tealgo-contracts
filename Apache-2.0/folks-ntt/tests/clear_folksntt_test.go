//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "ntttoken", pair{audit(t, nttTokenDigest), audit(t, nttClearDigest)}, 1, false)
		clearing(t, "nttmanager", pair{audit(t, nttManagerDigest), audit(t, nttClearDigest)}, 3, false)
		clearing(t, "nttexecutor", pair{audit(t, nttExecutorDigest), audit(t, nttEmptyClear)}, 0, false)
		clearing(t, "ntttokenexecutor", pair{audit(t, nttTokenExecutorDigest), audit(t, nttEmptyClear)}, 0, false)
		clearing(t, "ntttransceivers", pair{audit(t, nttCarrierDigest), audit(t, nttEmptyClear)}, 1, false)
	})
}
