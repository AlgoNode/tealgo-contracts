//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"testing"
)

func init() {
	clears["TestM1Clear"] = append(clears["TestM1Clear"], func(t *testing.T) {
		clearing(t, "reti", pair{audit(t, "a1a45e1c67c03ee4bcf3c6fe614b4020d70e40516002fb7378d71e4271000f37"), audit(t, "e7cf46a078fed4fafd0b5e3aff144802b853f8ae459a4f0c14add3314b7cc3a6")}, 3, true)
		clearing(t, "retiregistry", pair{audit(t, registryDigest), audit(t, bookClearDigest)}, 3, true)
	})
}
