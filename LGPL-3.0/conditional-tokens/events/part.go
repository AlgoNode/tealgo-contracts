// SPDX-License-Identifier: MIT

// Stateless log transport for data beyond a single AVM log budget.
//
//tealgo:app
package part

//tealgo:method create DeleteApplication
func Fragment(data bytes) { Log(data) }

//tealgo:clear
func Clear() bool { return true }
