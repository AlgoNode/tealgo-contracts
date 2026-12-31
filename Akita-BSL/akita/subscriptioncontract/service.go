// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. No warranty. Production use is allowed, except
// for a commercial service for subscriptions or recurring payments that
// competes with theirs.
// Source: projects/akita-sc/smart_contracts/subscriptions/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9f241f382839bdb7ff4dd44d283da36882 and
// a3de927c4df612a94b9e46af3a3f645398b3f87d.
// Changed on 2026-12-28: rewritten in TealGo.

//tealgo:package
package subscription

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/basecontract"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/incomecontract"
import "tealgo/tx"

const (
	statusDraft    bytes = "\x0a"
	statusActive   bytes = "\x14"
	statusPaused   bytes = "\x1e"
	statusShutdown bytes = "\x28"
)

// The box of a service has the encoding of (uint8,uint64,uint64,uint64,uint64,
// uint64,address,string,string,byte[36],uint8,byte[3]): its status, interval,
// asset, amount, passes, gate, payout address, title, description, banner,
// highlight message and color. The first release has no payout address. These are
// the places of the fields that the contract reads or writes.
const (
	atStatus      = 0
	atInterval    = 1
	atAsset       = 9
	atAmount      = 17
	atPasses      = 25
	atGate        = 33
	atPayout      = 41
	payoutLength  = 32 * (release - 1)
	atTitle       = atPayout + payoutLength // of its offset
	atDescription = atTitle + 2             // of its offset
	atLook        = atDescription + 2       // banner, message and color
	lookLength    = 40
	atTexts       = atLook + lookLength
)

const servicesMBR = 49_700 + 12_800*(release-1)

func serviceBox(merchant address, id uint64) bytes { return "o" + AddressBytes(merchant) + Itob(id) }

func statusOf(service bytes) bytes { return BoxExtract(service, atStatus, 1) }

func number(service bytes, at uint64) uint64 { return Btoi(BoxExtract(service, at, 8)) }

func contents(service bytes) bytes {
	size, found := BoxLen(service)
	Assert(found, "no service")
	return BoxExtract(service, 0, size)
}

// payoutOf is who earns the payments for a service.
func payoutOf(service bytes, merchant address) address {
	if release == 1 {
		return merchant
	}
	payout := Decode[address](BoxExtract(service, atPayout, 32))
	if payout == Zero() {
		return merchant
	}
	return payout
}

// Offer is what a merchant asks for in a new service.
type Offer struct {
	Interval uint64
	Asset    uint64
	Amount   uint64
	Passes   uint64
	GateID   uint64
}

// Offered reads the first arguments of newService.
func Offered() Offer {
	return Offer{
		Interval: Decode[uint64](txn.ApplicationArgs[1]),
		Asset:    Decode[uint64](txn.ApplicationArgs[2]),
		Amount:   Decode[uint64](txn.ApplicationArgs[3]),
		Passes:   Decode[uint64](txn.ApplicationArgs[4]),
		GateID:   Decode[uint64](txn.ApplicationArgs[5]),
	}
}

// NewService creates a service as a draft. A later call in the group has to
// activate it. payout is empty in the first release. look has the banner, the
// highlight message and the color.
func NewService(payment uint64, offer Offer, payout bytes, title string, look bytes) uint64 {
	isFirst := !servicesList.Exists(txn.Sender)
	id := servicesList.GetOr(txn.Sender, 1)
	servicesList[txn.Sender] = id + 1

	income.Check(offer.Amount >= minAmount, "MAMT")
	income.Check(offer.Interval >= minInterval, "MINV")
	income.Check(offer.Passes <= maxPasses, "MXPS")
	income.Check(len(title) <= maxTitleLength, "TTLG")

	creationFee := serviceCreationFee()
	required := creationFee + servicesMBR
	if isFirst {
		required += listMBR
	}
	if offer.Asset != 0 {
		income.Check(base.Joined(app.Address, offer.Asset), "NOPT")
		joined := base.Joined(income.Escrow(), offer.Asset)
		if release == 1 {
			if !joined {
				required += global.AssetOptInMinBalance
				income.OptEscrowIn(escrowName, offer.Asset, 0)
			}
		} else {
			income.Check(joined, "NOPT")
		}
	}
	leftover, referralMBR := income.SendReferralPayment(offer.Asset, creationFee)
	income.Check(Group(payment).Receiver == app.Address, "IPAY")
	income.Check(Group(payment).Amount == required+referralMBR, "IPAY")
	send(income.Escrow(), 0, leftover)

	name := serviceBox(txn.Sender, id)
	_ = BoxDelete(name)
	BoxPut(name, statusDraft+Encode(offer)+payout+base.Short(atTexts)+base.Short(atTexts+2+len(title))+look+Encode(title)+"\x00\x00")
	if release == 1 {
		Assert(isActivated(), "not allowed")
	} else {
		base.Check(isActivated(), "SNAV")
	}
	return id
}

// isActivated looks for the activation behind this call. Until then all calls in
// the group have to be plain calls of this application.
func isActivated() bool {
	for n := range global.GroupSize - txn.GroupIndex - 1 {
		i := txn.GroupIndex + 1 + n
		if Group(i).TypeEnum != tx.KindApplicationCall {
			continue
		}
		income.Check(Group(i).ApplicationID == app.ID, "ISEQ")
		income.Check(Group(i).OnCompletion == tx.ActionNoOp, "ISEQ")
		if Group(i).ApplicationArgs[0] == Selector("activateService()void") {
			return true
		}
		if release == 1 {
			Assert(Group(i).ApplicationArgs[0] == Selector("setServiceDescription(uint64,byte[])void"), "call order")
		}
	}
	return false
}

// Describe writes data into a description and cuts off what was behind it.
func Describe(service bytes, offset uint64, data bytes) {
	old := contents(service)
	at := ExtractUint16(old, atDescription)
	income.Check(offset <= len(old)-at-2, "BOFS")
	text := old[at+2:at+2+offset] + data
	_ = BoxDelete(service)
	BoxPut(service, old[:at]+base.Short(len(text))+text)
}

// Rename gives a service another title. The description moves behind it.
func Rename(service bytes, title string) {
	income.Check(len(title) <= maxTitleLength, "TTLG")
	old := contents(service)
	description := old[ExtractUint16(old, atDescription):]
	_ = BoxDelete(service)
	BoxPut(service, old[:atDescription]+base.Short(atTexts+2+len(title))+old[atLook:atTexts]+Encode(title)+description)
}

// IsShort checks the length of a description.
func IsShort(offset uint64, data bytes) {
	income.Check(offset+len(data) <= maxDescriptionLength, "BDLN")
}

// Own is a service of the sender that exists.
func Own(id uint64) bytes {
	service := serviceBox(txn.Sender, id)
	income.Check(base.Exists(service), "SDNE")
	return service
}

// OwnDraft is the last service of the sender, before its activation.
func OwnDraft() bytes {
	service := Own(servicesList[txn.Sender] - 1)
	income.Check(statusOf(service) == statusDraft, "SNDR")
	return service
}

func activateService() { BoxReplace(OwnDraft(), atStatus, statusActive) }

func pauseService(id uint64) {
	service := Own(id)
	income.Check(statusOf(service) == statusActive, "SNAC")
	BoxReplace(service, atStatus, statusPaused)
}

func unpauseService(id uint64) {
	service := Own(id)
	income.Check(statusOf(service) == statusPaused, "SNPA")
	BoxReplace(service, atStatus, statusActive)
}

func shutdownService(id uint64) {
	service := Own(id)
	income.Check(statusOf(service) != statusShutdown, "SSHD")
	BoxReplace(service, atStatus, statusShutdown)
}

func isShutdown(merchant address, id uint64) bool {
	service := serviceBox(merchant, id)
	return base.Exists(service) && statusOf(service) == statusShutdown
}

func newServiceCost(asset_ uint64) uint64 {
	required := serviceCreationFee() + servicesMBR
	if !servicesList.Exists(txn.Sender) {
		required += listMBR
	}
	if release == 1 && asset_ != 0 && !base.Joined(income.Escrow(), asset_) {
		required += global.AssetOptInMinBalance
	}
	return required + income.ReferralFee(asset_)
}

// Service returns the whole box of a service.
func Service(merchant address, id uint64) bytes {
	service := serviceBox(merchant, id)
	income.Check(base.Exists(service), "SDNE")
	return contents(service)
}

// Services returns the services of a merchant from a number on, up to the first
// one that does not exist, as an array.
func Services(merchant address, start, windowSize uint64) bytes {
	var count uint64
	var ends, all bytes // the end of each service in all, in two bytes
	Assert(start+windowSize >= start, "window")
	for n := range windowSize {
		service := serviceBox(merchant, start+n)
		if !base.Exists(service) {
			break
		}
		ends += base.Short(len(all))
		all += contents(service)
		count++
	}
	var offsets bytes
	for n := range count {
		offsets += base.Short(2*count + ExtractUint16(ends, 2*n))
	}
	return base.Short(count) + offsets + all
}
