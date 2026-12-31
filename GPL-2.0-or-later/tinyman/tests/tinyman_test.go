//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"testing"

	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	tinyTable   = "GPL-2.0-or-later/tinyman/pilots.csv"
	tinyVault   = "f22cb710fc04f5f6990805502ec75df801b39df9d3fb28a2b89cb4893f0072ec"
	tinyVoting  = "9b85841cc3bec3f395ac07333fb292347f67d6072a3cdc40b17ebcf435729209"
	tinyRewards = "7eee857a72b093f809b174ef73d308c95b48f65e69429e25309b59c50cc0dfd1"
	tinyClear9  = "025cac42d37ff988e20a79fecec0f5407f5b233940946b94501db18f99ca87d5"
)

const tinyWeek = 604_800

// returns compares the last log of the call at a place in the group.
func (x *tinyWorld) returns(r simulation.TxnGroupResult, at int, want ...[]byte) {
	x.t.Helper()
	got := r.Txns[at].Txn.EvalDelta.Logs
	if text := "\x15\x1f\x7c\x75" + string(bytes.Join(want, nil)); len(got) == 0 || got[len(got)-1] != text {
		x.t.Fatalf("%s: group %d logged %x, want %x", x.arm, len(x.records), got, text)
	}
}

func tinyPilot(t *testing.T, family, name, digest, clear string) *pilot {
	return newPilotIn(t, tinyTable, family, name, pair{audit(t, digest), audit(t, clear)})
}
