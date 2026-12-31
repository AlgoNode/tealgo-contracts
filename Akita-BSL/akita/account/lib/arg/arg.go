// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts, github.com/akita-protocol/akita-sc
// at a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-27: rewritten in TealGo.

// Package arg reads the arguments of a call in the way of the compiler of the
// original contracts. It checks lengths and nothing else: any single byte is a
// bool, of which the first bit counts. A router names the arguments in their
// order, so they are checked in that order.
//
//tealgo:package
package arg

import "tealgo/tx"

// Number is a uint64, or an application or asset that is passed as its ID.
func Number(i uint64) uint64 { return Btoi(word(i)) }

func word(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == 8, "a uint64 has 8 bytes")
	return raw
}

// Word is a uint64 that is only passed on.
func Word(i uint64) bytes { return word(i) }

func Flag(i uint64) bool {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == 1, "a bool has 1 byte")
	return GetBit(raw, 0) != 0
}

func Address(i uint64) address {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == 32, "an address has 32 bytes")
	return AsAddress(raw)
}

// Text is a string or byte[], without its count.
func Text(i uint64) bytes { return Plain(txn.ApplicationArgs[i]) }

// Whole is a string or byte[] with its count, to be passed on.
func Whole(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(ExtractUint16(raw, 0)+2 == len(raw), "count of bytes")
	return raw
}

// Fixed is an argument of a fixed length, to be passed on.
func Fixed(i uint64, size uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(len(raw) == size, "length of an argument")
	return raw
}

// Plain checks the count in front of a string or byte[] and removes it.
func Plain(raw bytes) bytes {
	Assert(ExtractUint16(raw, 0)+2 == len(raw), "count of bytes")
	return raw[2:]
}

// Counted puts the count back.
func Counted(text bytes) bytes { return Itob(len(text))[6:] + text }

// Escrow is a (string,uint64), the name of an escrow and its application. It is
// passed on as it came.
func Escrow(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(ExtractUint16(raw, 0) == 10, "place of the name")
	Assert(ExtractUint16(raw, 10)+12 == len(raw), "count of the name")
	return raw
}

// Numbers is a uint64[] with its count.
func Numbers(i uint64) bytes { return Records(i, 8) }

// Addresses is an address[] with its count.
func Addresses(i uint64) bytes { return Records(i, 32) }

// Records is an array with its count, of entries with this many bytes.
func Records(i uint64, size uint64) bytes {
	raw := txn.ApplicationArgs[i]
	Assert(ExtractUint16(raw, 0)*size+2 == len(raw), "count of records")
	return raw
}

// TextOf is one of the texts of a string[], without its count.
func TextOf(list bytes, i uint64) bytes {
	text := list[2+ExtractUint16(list, 2+i*2):]
	return text[2:][:ExtractUint16(text, 0)]
}

// Texts is a byte[][] with its count: every one starts where the one before it
// ends.
func Texts(i uint64) bytes {
	raw := txn.ApplicationArgs[i]
	all := raw[2:]
	count := ExtractUint16(raw, 0)
	next := count * 2
	for n := range count {
		Assert(ExtractUint16(all, n*2) == next, "place of bytes")
		next += ExtractUint16(all[next:], 0) + 2
	}
	Assert(next == len(all), "length of the list")
	return raw
}

// Payment is the place of the payment that stands n transactions before this
// call.
func Payment(n uint64) uint64 {
	at := txn.GroupIndex - n
	Assert(Group(at).TypeEnum == tx.KindPayment, "transaction type is pay")
	return at
}

// Return logs the result of a method.
func Return(result bytes) { Log("\x15\x1f\x7c\x75" + result) }
