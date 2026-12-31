// SPDX-License-Identifier: MIT
// Derived from OrangePlace, Copyright (c) 2023 Grzegorz Raczek.
// License: MIT, see the file LICENSE.
// Source: src/OrangePlace.algo.ts, github.com/grzracz/OrangePlace at c49e4b79.
// Changed on 2026-12-27: rewritten in TealGo.

// Package orangeplace is OrangePlace, mainnet application 2478249799. It is a
// picture of nine quadrants with 90 by 90 pixels, one box for each. Whoever
// colors a pixel pays the current price in ORA, which then rises by one. The
// manual router keeps the order of checks of the original.
//
//tealgo:app
package orangeplace

import "tealgo/tx"

const side = 90

var (
	errAction   = errors.New("action")
	errCreate   = errors.New("create.selector")
	errColumn   = errors.New("no such column")
	errRow      = errors.New("no such row")
	errExists   = errors.New("quadrant exists")
	errPixelX   = errors.New("x")
	errPixelY   = errors.New("y")
	errColor    = errors.New("color")
	errQuadrant = errors.New("no quadrant")
	errFee      = errors.New("fee")
	errFirst    = errors.New("no payment")
	errTransfer = errors.New("asset transfer")
	errToken    = errors.New("transfer asset")
	errAmount   = errors.New("transfer amount")
	errReceiver = errors.New("transfer receiver")
)

var ora = Global[uint64]("ora")
var bonfire = Global[address]("bonfire")
var minPayment = Global[uint64]("cost")

//tealgo:router
//tealgo:wire create NoOp bare
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call NoOp createQuadrant(uint64,uint64)void
//tealgo:wire call NoOp updatePixel(byte[],uint64,uint64,uint64)void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	if txn.ApplicationID == 0 {
		Assert(txn.NumAppArgs == 0 || txn.ApplicationArgs[0] == Selector("createApplication()void"), errCreate)
		ora = 1_284_444_444
		// BNFIREKGRXEHCFOEQLTX3PU5SUCMRKDU7WHNBGZA4SXPW42OAHZBP7BPHY
		bonfire = AsAddress("\x0b\x4a\x88\x91\x46\x8d\xc8\x71\x15\xc4\x82\xe7\x7d\xbe\x9d\x95\x04\xc8\xa8\x74\xfd\x8e\xd0\x9b\x20\xe4\xae\xfb\x73\x4e\x01\xf2")
		minPayment = 1
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("createQuadrant(uint64,uint64)void"):
		y := number(2)
		createQuadrant(number(1), y)
	case Selector("updatePixel(byte[],uint64,uint64,uint64)void"):
		color := number(4)
		y := number(3)
		x := number(2)
		updatePixel(txn.ApplicationArgs[1][2:], x, y, color)
	default:
		Trap()
	}
	return true
}

// A number may be short.
func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

// low is the last byte of a number.
func low(n uint64) bytes { return Itob(n)[7:8] }

func held() (uint64, bool) { return Holding(app.Address, ora, AssetBalance) }

// sendOra costs nothing here. The caller pays all fees.
func sendOra(to address, amount uint64) {
	itxn.Submit(itxn.AssetTransfer{Receiver: to, Amount: amount, Asset: ora, Fee: 0})
}

// createQuadrant is open to everybody. The first call also joins ORA.
func createQuadrant(x, y uint64) {
	if _, joined := held(); !joined {
		sendOra(app.Address, 0)
	}
	Assert(x < 3, errColumn)
	Assert(y < 3, errRow)
	key := low(x) + low(y)
	_, exists := BoxLen(key)
	Assert(!exists, errExists)
	_ = BoxCreate(key, side*side)
}

// updatePixel takes the transfer in front of the call as its payment. It
// returns what is above the price, or else sends all its ORA to the bonfire.
func updatePixel(quadrant bytes, x, y, color uint64) {
	Assert(x < side, errPixelX)
	Assert(y < side, errPixelY)
	Assert(color < 256, errColor)
	_, exists := BoxLen(quadrant)
	Assert(exists, errQuadrant)
	at := txn.GroupIndex
	Assert(Group(at).Fee == 0, errFee)
	Assert(at > 0, errFirst)
	payment := Group(at - 1)
	Assert(payment.TypeEnum == tx.KindAssetTransfer, errTransfer)
	Assert(payment.XferAsset == ora, errToken)
	price := minPayment
	Assert(payment.AssetAmount >= price, errAmount)
	Assert(payment.AssetReceiver == app.Address, errReceiver)
	BoxSplice(quadrant, y*side+x, 1, low(color))
	if payment.AssetAmount > price {
		sendOra(txn.Sender, payment.AssetAmount-price)
	} else {
		all, _ := held()
		sendOra(bonfire, all)
	}
	minPayment = price + 1
}

//tealgo:clear version-only
func Clear() {}
