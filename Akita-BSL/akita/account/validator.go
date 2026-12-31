// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/dao/validator.algo.ts,
// github.com/akita-protocol/akita-sc at 7fbaa0b85e3475020b673734dadb73bd542ff14a
// (REVISION=1) and a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-27: rewritten in TealGo.

// Package validator is the AkitaDAOProposalValidator in both deployed
// revisions, chosen with -D REVISION=1 or 2. The Akita DAO asks it whether the
// actions of a proposal are well formed and fit the state of its wallet. It
// keeps no state. The second revision knows an escrow by its address instead of
// its application. The manual router keeps the order of checks of the original
// program.
//
//tealgo:app
package validator

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"
import "tealgo/tx"

const Revision = Template[uint64]("REVISION")

// The kinds of actions.
const (
	upgradeApp          = 10
	addPlugin           = 20
	addNamedPlugin      = 21
	executePlugin       = 30
	removeExecutePlugin = 31
	removePlugin        = 40
	removeNamedPlugin   = 41
	addAllowances       = 50
	removeAllowances    = 60
	newEscrow           = 70
	toggleEscrowLock    = 71
	updateFields        = 80
	updateWallet        = 90
)

var (
	noActions       = errors.Logged("NACT", "no actions")
	badAction       = errors.Logged("IACT", "unknown action")
	noGroups        = errors.Logged("NGRP", "no groups")
	badFirstValid   = errors.Logged("IFV", "wrong first round")
	badLastValid    = errors.Logged("ILV", "wrong last round")
	pluginExists    = errors.Logged("EPLG", "plugin is there already")
	noPlugin        = errors.Logged("NPLG", "no such plugin")
	notExecutable   = errors.Logged("NEXE", "plugin is not for execution")
	pluginExpired   = errors.Logged("PEXP", "plugin is no longer valid")
	noExecution     = errors.Logged("NEXK", "no such execution key")
	noAllowances    = errors.Logged("LEMP", "no allowances")
	allowanceExists = errors.Logged("EALW", "allowance is there already")
	noAllowance     = errors.Logged("NALW", "no such allowance")
	escrowExists    = errors.Logged("EESC", "escrow is there already")
	noEscrow        = errors.Logged("NESC", "no such escrow")
	unknownField    = errors.Logged("UFLD", "unknown field")
	badPolicy       = errors.Logged("ICID", "length of the policy")
	badActionLimit  = errors.Logged("IPAL", "limit is not a number")
	noActionLimit   = errors.Logged("ALZ0", "limit is zero")
	badImpact       = errors.Logged("IMRI", "impact is not a number")
	noImpact        = errors.Logged("MRI0", "impact is zero")
	highImpact      = errors.Logged("MRI1K", "impact is over 1000")
	lowApproval     = errors.Logged("IMNA", "approval is too low")
	highApproval    = errors.Logged("IMXA", "approval is too high")
	lowPart         = errors.Logged("IMNP", "participation is too low")
	highPart        = errors.Logged("IMXP", "participation is too high")
	noDuration      = errors.Logged("IDUR", "duration is zero")
	noPower         = errors.Logged("IMNW", "power is zero")
	highPower       = errors.Logged("IMXW", "power is over 1000")
)

//tealgo:router
//tealgo:wire create NoOp create()void
//tealgo:wire call NoOp validateActions(uint64,(uint8,byte[])[])void
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create()void"), "unknown method")
		return true
	}
	Assert(txn.ApplicationArgs[0] == Selector("validateActions(uint64,(uint8,byte[])[])void"), "unknown method")
	id := arg.Number(1)
	actions := txn.ApplicationArgs[2]
	walk(actions, 1, 3, 1)
	count := ExtractUint16(actions, 0)
	Assert(count > 0, noActions)
	at := 2 + count*2
	for at < len(actions) {
		data := at + 5
		kind := uint64(actions[at])
		at = data + ExtractUint16(actions, at+3)
		validate(id, kind, actions[data:at])
	}
	return true
}

// walk checks an array of records that end in a list: every record starts where
// the one before it ends. The place of its list stands at place and is always
// fixed, and the list has entries of size bytes.
func walk(array bytes, place uint64, fixed uint64, size uint64) {
	count := ExtractUint16(array, 0)
	all := array[2:]
	next := count * 2
	for i := range count {
		Assert(ExtractUint16(all, i*2) == next, "place of a record")
		record := all[next:]
		Assert(ExtractUint16(record, place) == fixed, "place of a list")
		next += ExtractUint16(record, fixed)*size + fixed + 2
	}
	Assert(next == len(all), "length of an array")
}

// part is the string between two places of a record, which stand at from and
// to.
func part(data bytes, from uint64, to uint64) bytes {
	start := ExtractUint16(data, from)
	return data[start:ExtractUint16(data, to)][2:]
}

// rest is what the place at from points to, up to the end of the record.
func rest(data bytes, from uint64) bytes { return data[ExtractUint16(data, from):] }

func validate(id uint64, kind uint64, data bytes) {
	switch kind {
	case upgradeApp:
		groups := rest(data, 40)
		first, last := ExtractUint64(data, 42), ExtractUint64(data, 50)
		Assert(ExtractUint16(groups, 0) != 0, noGroups)
		Assert(first > 0, badFirstValid)
		Assert(last > first, badLastValid)
	case addPlugin:
		escrow := part(data, 40, 59)
		// fee, power, duration, participation and approval
		settings := data[62:102]
		if GetBit(data, 489) != 0 { // useExecutionKey
			validateSettings(settings)
		}
		Assert(!hasPlugin(id, data[:40], escrow), pluginExists)
	case addNamedPlugin:
		Assert(!hasNamedPlugin(id, part(data, 0, 42)), pluginExists)
	case executePlugin:
		info := plugin(id, data[:8]+AddressBytes(Zero()), part(data, 8, 42))
		Assert(started(info), noPlugin)
		Assert(GetBit(info, 218) != 0, notExecutable)
		now := global.LatestTimestamp
		if GetBit(info, 217) != 0 {
			now = global.Round
		}
		Assert(ExtractUint64(info, 9) > now, pluginExpired)
	case removeExecutePlugin:
		Assert(hasExecution(id, data[:32]), noExecution)
	case removePlugin:
		Assert(hasPlugin(id, data[:40], rest(data, 40)[2:]), noPlugin)
	case removeNamedPlugin:
		Assert(hasNamedPlugin(id, part(data, 0, 42)), noPlugin)
	case addAllowances:
		escrow, list := part(data, 0, 2), rest(data, 2)
		count := ExtractUint16(list, 0)
		Assert(count > 0, noAllowances)
		assets := list[:2]
		for i := range count {
			assets += Extract(list, 2+i*34, 34)[:8]
		}
		last, _ := allowances(id, escrow, assets)
		Assert(last == 0, allowanceExists)
	case removeAllowances:
		escrow, assets := part(data, 0, 2), rest(data, 2)
		Assert(ExtractUint16(assets, 0) != 0, noAllowances)
		_, first := allowances(id, escrow, assets)
		Assert(first != 0, noAllowance)
	case newEscrow:
		Assert(!hasEscrow(id, rest(data, 0)[2:]), escrowExists)
	case toggleEscrowLock:
		Assert(hasEscrow(id, rest(data, 0)[2:]), noEscrow)
	case updateFields:
		validateField(part(data, 0, 2), rest(data, 2)[2:])
	case updateWallet: // the factory checks it
	default:
		panic(badAction)
	}
}

func validateField(field bytes, value bytes) {
	switch field {
	case "content_policy":
		Assert(len(value) == 36, badPolicy)
	case "proposal_action_limit":
		Assert(len(value) == 8, badActionLimit)
		Assert(Btoi(value) > 0, noActionLimit)
	case "min_rewards_impact":
		Assert(len(value) == 8, badImpact)
		Assert(Btoi(value) > 0, noImpact)
		Assert(Btoi(value) <= 1000, highImpact)
	case "aal", "sal", "pal", "oal", "wallet_fees", "social_fees", "staking_fees", "subscription_fees", "nft_fees", "swap_fees", "akita_assets", "revenue_splits":
	case "upgrade_app_ps", "add_plugin_ps", "remove_plugin_ps", "add_allowance_ps", "remove_allowance_ps", "new_escrow_ps", "update_fields_ps":
		validateSettings(value)
	default:
		panic(unknownField)
	}
}

// validateSettings checks fee, power, duration, participation and approval,
// which are five numbers. Percentages have three decimals.
func validateSettings(settings bytes) {
	approval := ExtractUint64(settings, 32)
	Assert(approval > 1000, lowApproval)
	Assert(approval <= 100_000, highApproval)
	participation := ExtractUint64(settings, 24)
	Assert(participation > 1000, lowPart)
	Assert(participation <= 100_000, highPart)
	Assert(ExtractUint64(settings, 16) > 0, noDuration)
	power := ExtractUint64(settings, 8)
	Assert(power > 0, noPower)
	Assert(power <= 1000, highPower)
}

// firstOf is the first record of a result, which has what comes after it too.
func firstOf(result bytes) bytes {
	count := ExtractUint16(result, 0)
	Assert(count > 0, "no answer")
	return result[2+count*2:]
}

// plugin returns the PluginInfo of a plugin, which is its application and
// caller, with an escrow.
func plugin(id uint64, key bytes, escrow bytes) bytes {
	return pluginInfo(inner.Ask(id, Selector("arc58_getPlugins((uint64,address,string)[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"),
		"\x00\x01\x00\x02"+key+"\x00\x2a"+arg.Counted(escrow)))
}

func pluginInfo(result bytes) bytes {
	walk(result, 25, 44, 20)
	return firstOf(result)
}

// started tells whether there is such a plugin. One that is missing has an
// info of zeros.
func started(info bytes) bool { return ExtractUint64(info, 36) != 0 }

func hasPlugin(id uint64, key bytes, escrow bytes) bool { return started(plugin(id, key, escrow)) }

func hasNamedPlugin(id uint64, name bytes) bool {
	return started(pluginInfo(inner.Ask(id, Selector("arc58_getNamedPlugins(string[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"), inner.One(name))))
}

func hasEscrow(id uint64, escrow bytes) bool {
	if Revision == 1 {
		result := inner.Ask(id, Selector("arc58_getEscrows(string[])(uint64,bool)[]"), inner.One(escrow))
		Assert(ExtractUint16(result, 0)*9+2 == len(result), "length of the result")
		return ExtractUint64(result, 2) != 0
	}
	result := inner.Ask(id, Selector("arc58_getEscrows(string[])(uint64,address,bool)[]"), inner.One(escrow))
	Assert(ExtractUint16(result, 0)*41+2 == len(result), "length of the result")
	return result[10:42] != AddressBytes(Zero())
}

func hasExecution(id uint64, lease bytes) bool {
	result := inner.Ask(id, Selector("arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]"), "\x00\x01"+lease)
	walk(result, 0, 18, 32)
	return ExtractUint16(firstOf(result), 18) != 0
}

// allowances returns the latest and the earliest start of the allowances for
// these assets in the escrow. One that does not exist has the start 0.
func allowances(id uint64, escrow bytes, assets bytes) (uint64, uint64) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id, Fee: 0,
		ApplicationArgs: []bytes{Selector("arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]"),
			arg.Counted(escrow), assets}})
	result := inner.Answer(InnerField(0, LastLog))
	count := ExtractUint16(result, 0)
	Assert(count*50+2 == len(result), "length of the result")
	last, first := 0, ^uint64(0)
	for i := range count {
		start := ExtractUint64(result, 2+i*50+41)
		last, first = max(last, start), min(first, start)
	}
	return last, first
}

//tealgo:clear
func Clear() bool { return true }
