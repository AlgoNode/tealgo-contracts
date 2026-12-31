// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/utils/functions.ts, utils/base-contracts/base.ts and social/base.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

// Package income is what the Akita contracts with an income do with it: a
// referrer gets a part of each fee, and the escrow of the DAO the rest. The
// template RELEASE is 1 or 2.
//
//tealgo:package
package income

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "tealgo/ledger"

// Release is the release that the program is built for.
const Release = Template[uint64]("RELEASE")

// Check fails, in the second release with a code in the log.
func Check(ok bool, code bytes) {
	if Release == 1 {
		Assert(ok, "not allowed")
	} else {
		base.Check(ok, code)
	}
}

// Escrow is the account that the fees go to. The second release also stores the
// name of the escrow.
func Escrow() address {
	if Release == 1 {
		id, found := OtherGlobal[uint64](app.ID, "akita_escrow")
		Assert(found, "no escrow")
		return base.AddressOf(id)
	}
	config, found := OtherGlobal[bytes](app.ID, "akita_escrow")
	Assert(found, "no escrow")
	return base.AddressOf(ExtractUint64(config, 2))
}

// What a payment to a referrer costs, and the time to claim it.
const (
	disbursementMBR = 60_600 + 6_400*(Release-1)
)

// Percent is a part of an amount in 1/1000 of a percent.
func Percent(amount, percentage uint64) uint64 {
	Assert(percentage <= 100_000, "IPCT")
	return MulDiv(amount, percentage, 100_000)
}

// referrerOf is who brought the owner of a wallet, or the zero address.
func referrerOf(wallet uint64) bytes {
	if wallet == 0 {
		return AddressBytes(Zero())
	}
	who, _ := OtherGlobal[bytes](wallet, "referrer")
	return who
}

// isReferred fails for a wallet that does not say, as the comparison of the
// original does.
func isReferred(wallet uint64, referrer bytes) bool {
	if wallet != 0 {
		_, found := OtherGlobal[bytes](wallet, "referrer")
		Assert(found, "no referrer")
	}
	return referrer != AddressBytes(Zero())
}

// ReferralFee is the deposit that a payment to the referrer of the sender takes.
func ReferralFee(asset_ uint64) uint64 {
	wallet := base.WalletOf(txn.Sender)
	if !isReferred(wallet, referrerOf(wallet)) {
		return 0
	}
	rewards := base.Listed("aal", 1)
	if asset_ != 0 && !base.Joined(base.AddressOf(rewards), asset_) {
		return disbursementMBR + global.AssetOptInMinBalance
	}
	return disbursementMBR
}

// SendReferralPayment gives the referrer of the sender a part of a fee, through
// the rewards contract. It returns the rest of the fee and the deposit that the
// payment took.
func SendReferralPayment(asset_, amount uint64) (leftover, mbr uint64) {
	wallet := base.WalletOf(txn.Sender)
	referrer := referrerOf(wallet)
	if amount == 0 || !isReferred(wallet, referrer) {
		return amount, 0
	}
	shares, _ := OtherGlobal[bytes](base.DAO.Must(), "wallet_fees")
	reward := Percent(amount, ExtractUint64(shares, 8))
	if reward == 0 {
		reward = 1
	}
	rewards := base.Listed("aal", 1)
	mbr = disbursementMBR
	paid := disbursementMBR
	if asset_ == 0 {
		paid += reward
	} else if !base.Joined(base.AddressOf(rewards), asset_) {
		mbr += global.AssetOptInMinBalance
		itxn.Submit(
			itxn.Payment{Receiver: base.AddressOf(rewards), Amount: global.AssetOptInMinBalance, Fee: 0},
			itxn.ApplicationCall{ApplicationID: rewards, ApplicationArgs: []bytes{Selector("optIn(pay,uint64)void"), Itob(asset_)}, Fee: 0},
		)
	}
	shared := "\x00\x01" + referrer + Itob(reward)
	var log bytes
	if asset_ == 0 {
		itxn.Submit(
			itxn.Payment{Receiver: base.AddressOf(rewards), Amount: paid, Fee: 0},
			itxn.ApplicationCall{ApplicationID: rewards,
				ApplicationArgs: []bytes{Selector("createInstantDisbursement(pay,uint64,uint64,(address,uint64)[])uint64"),
					Itob(global.LatestTimestamp), Itob(global.LatestTimestamp + ledger.Week), shared}, Fee: 0},
		)
		log = InnerField(1, LastLog)
	} else {
		itxn.Submit(
			itxn.Payment{Receiver: base.AddressOf(rewards), Amount: paid, Fee: 0},
			itxn.AssetTransfer{Asset: asset_, Receiver: base.AddressOf(rewards), Amount: reward, Fee: 0},
			itxn.ApplicationCall{ApplicationID: rewards,
				ApplicationArgs: []bytes{Selector("createInstantAsaDisbursement(pay,axfer,uint64,uint64,(address,uint64)[])uint64"),
					Itob(global.LatestTimestamp), Itob(global.LatestTimestamp + ledger.Week), shared}, Fee: 0},
		)
		log = InnerField(2, LastLog)
	}
	Assert(len(base.Answer(log)) == 8, "disbursement")
	return amount - reward, mbr
}

// OptEscrowIn lets the escrow join an asset, and what it pays too, and then
// sends an amount to it. The wallet of the DAO lends its account to the plugin
// that manages the revenue. name is that of the escrow, with its length. Only the
// first release does this here.
func OptEscrowIn(name bytes, asset_, amount uint64) {
	wallet := base.Wallet()
	plugin := base.Listed("pal", 1)
	list := base.Ask(wallet, Selector("arc58_getEscrows(string[])(uint64,bool)[]"), "\x00\x01\x00\x02"+name)
	Assert(2+9*ExtractUint16(list, 0) == len(list), "escrow list")
	id := ExtractUint64(list, 2)
	Assert(id != 0, "escrow does not exist")
	stored, found := OtherGlobal[uint64](app.ID, "akita_escrow")
	Assert(found, "no escrow")
	Assert(id == stored, "wrong escrow")
	escrow := base.AddressOf(id)
	InnerBegin(appl)
	InnerSet(ApplicationID, wallet)
	InnerAppend(ApplicationArgs, Selector("arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void"))
	InnerAppend(ApplicationArgs, Itob(plugin))
	InnerAppend(ApplicationArgs, "\x80") // any caller
	InnerAppend(ApplicationArgs, name)
	InnerAppend(ApplicationArgs, "\x00\x01"+Itob(0)) // only the method for joining
	InnerAppend(ApplicationArgs, "\x00\x00")         // no loans
	InnerFee(0)
	InnerNext(pay)
	InnerSet(Receiver, escrow)
	InnerSet(Amount, global.AssetOptInMinBalance*base.SplitOptInCount(base.DAO.Must(), escrow, asset_))
	InnerFee(0)
	InnerNext(appl)
	InnerSet(ApplicationID, plugin)
	InnerAppend(ApplicationArgs, Selector("optIn(uint64,bool,uint64[],pay)void"))
	InnerAppend(ApplicationArgs, Itob(wallet))
	InnerAppend(ApplicationArgs, "\x80") // give the account back
	InnerAppend(ApplicationArgs, "\x00\x01"+Itob(asset_))
	InnerFee(0)
	InnerNext(appl)
	InnerSet(ApplicationID, wallet)
	InnerAppend(ApplicationArgs, Selector("arc58_verifyAuthAddress()void"))
	InnerFee(0)
	if amount != 0 {
		InnerNext(axfer)
		InnerSet(XferAsset, asset_)
		InnerSet(AssetReceiver, escrow)
		InnerSet(AssetAmount, amount)
		InnerFee(0)
	}
	InnerSubmit()
}

// The way of a wallet to say that any caller may use a plugin.
func anyCaller() bytes {
	if Release == 1 {
		return "\x80"
	}
	return Itob(1)
}

// TipRequirements asks the wallet of a user in the way of its release.
func TipRequirements(akitaDAO uint64, creator address, wallet uint64) base.Tip {
	method := Selector("arc58_canCall(uint64,uint64,address,string,byte[4])bool")
	if Release == 1 {
		method = Selector("arc58_canCall(uint64,bool,address,string,byte[4])bool")
	}
	return base.TipRequirements(akitaDAO, creator, wallet, method, anyCaller())
}

// SendThroughWallet lets the account behind a wallet join an asset, and then pays
// the escrow and this account.
func SendThroughWallet(wallet, asset_ uint64, escrow address, tax, remainder uint64) {
	origin, _ := OtherGlobal[bytes](wallet, "controlled_address")
	plugin := base.Listed("pal", 0)
	base.OwnerOf(wallet)
	method := Selector("arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void")
	if Release == 1 {
		method = Selector("arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void")
	}
	// The plugin works without an escrow, with all its methods and no loans, and
	// gives the account back.
	itxn.Submit(
		itxn.ApplicationCall{ApplicationID: wallet, Fee: 0,
			ApplicationArgs: []bytes{method, Itob(plugin), anyCaller(), "\x00\x00", "\x00\x00", "\x00\x00"}},
		itxn.Payment{Receiver: Decode[address](origin), Amount: global.AssetOptInMinBalance, Fee: 0},
		itxn.ApplicationCall{ApplicationID: plugin, Fee: 0,
			ApplicationArgs: []bytes{Selector("optIn(uint64,bool,uint64[],pay)void"), Itob(wallet), "\x80", "\x00\x01" + Itob(asset_)}},
		itxn.ApplicationCall{ApplicationID: wallet, ApplicationArgs: []bytes{Selector("arc58_verifyAuthAddress()void")}, Fee: 0},
		itxn.AssetTransfer{Asset: asset_, Receiver: escrow, Amount: tax, Fee: 0},
		itxn.AssetTransfer{Asset: asset_, Receiver: Decode[address](origin), Amount: remainder, Fee: 0},
	)
}
