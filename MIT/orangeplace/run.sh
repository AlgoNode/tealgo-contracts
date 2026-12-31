# SPDX-License-Identifier: MIT
# Quotes OrangePlace, Copyright (c) 2023 Grzegorz Raczek.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the ports of this directory and broken copies
# of them.

each MIT/orangeplace/orangeplace.go
port=MIT/orangeplace/orangeplace test=TestM1OrangePlace values=()
mutant mutant-orange-column 'Assert(x < 3, errColumn)' 'Assert(x <= 3, errColumn)'
mutant mutant-orange-color 'Assert(color < 256, errColor)' ''
mutant mutant-orange-exists 'Assert(!exists, errExists)' '_ = exists'
mutant mutant-orange-fee 'Assert(Group(at).Fee == 0, errFee)' ''
mutant mutant-orange-token 'Assert(payment.XferAsset == ora, errToken)' ''
mutant mutant-orange-amount 'payment.AssetAmount >= price' 'payment.AssetAmount > price'
mutant mutant-orange-receiver 'Assert(payment.AssetReceiver == app.Address, errReceiver)' ''
mutant mutant-orange-place 'y*side+x' 'x*side+y'
mutant mutant-orange-change 'sendOra(txn.Sender, payment.AssetAmount-price)' 'sendOra(payment.Sender, payment.AssetAmount-price)'
mutant mutant-orange-rest 'sendOra(bonfire, all)' $'_ = all\n\t\tsendOra(bonfire, price)'
mutant mutant-orange-price 'minPayment = price + 1' 'minPayment = payment.AssetAmount + 1'
mutant mutant-orange-inner 'Asset: ora, Fee: 0' 'Asset: ora, Fee: itxn.DefaultFee()'
# Only the argument that is refused first differs.
mutant mutant-orange-order $'color := number(4)\n\t\ty := number(3)\n\t\tx := number(2)' $'x := number(2)\n\t\ty := number(3)\n\t\tcolor := number(4)'
