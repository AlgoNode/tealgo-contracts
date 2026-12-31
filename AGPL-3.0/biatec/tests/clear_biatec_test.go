//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1BiatecClear"] = append(clears["TestM1BiatecClear"], func(t *testing.T) {
		clearing(t, "biatec", pair{audit(t, poolDigest), []byte{10}}, 3, true)
		clearing(t, "biatec0604", pair{audit(t, earlyDigest), []byte{10}}, 3, true)
	})
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "biatecprovider", pair{audit(t, deskDigest), []byte{10}}, 3, true)
	})
}
