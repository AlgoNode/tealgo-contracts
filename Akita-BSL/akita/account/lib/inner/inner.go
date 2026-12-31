// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts, github.com/akita-protocol/akita-sc
// at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package inner asks other applications in the way of the compiler of the
// original contracts, which checks the kind and the lengths of an answer.
//
//tealgo:package
package inner

// Ask calls a method with one argument and returns its result.
func Ask(id uint64, method bytes, arg bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, ApplicationArgs: []bytes{method, arg}, Fee: 0})
	return Answer(InnerField(0, LastLog))
}

// Answer is the result in a log.
func Answer(logged bytes) bytes {
	result := logged[4:]
	Assert(logged[:4] == "\x15\x1f\x7c\x75", "result of a call")
	return result
}

// One is a string[] with this string.
func One(name bytes) bytes { return "\x00\x01\x00\x02" + Itob(len(name))[6:] + name }
