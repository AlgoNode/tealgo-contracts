// SPDX-License-Identifier: MIT

// Package nonpayable refuses money that comes with a call. A Solidity function
// that is not payable does so. On Algorand msg.value is a payment to the
// application right before the call, by the convention of puya-sol.
//
//tealgo:package
package nonpayable

func Check() {
	if i := txn.GroupIndex; i != 0 && Group(i-1).Receiver == app.Address {
		Assert(Group(i-1).Amount == 0)
	}
}
