// SPDX-License-Identifier: LicenseRef-Akita-BSL
// Derived from the Akita smart contracts, Copyright © 2025, Akita.
// License: Akita Business Source License, see the file
// ../../../LICENSE. The code comes without any warranty.
// Source: projects/akita-sc/smart_contracts/arc58/dao/contract.algo.ts,
// github.com/akita-protocol/akita-sc at
// 286af4f9241f382839bdb7ff4dd44d283da36882 (REVISION=1) and
// a3de927c4df612a94b9e46af3a3f645398b3f87d (REVISION=2).
// Changed on 2026-12-28: rewritten in TealGo.

//tealgo:package
package council

import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/arg"
import "github.com/AlgoNode/tealgo-contracts/Akita-BSL/akita/account/lib/inner"

// inspect asks the wallet itself whether the actions could run. The second
// revision has a contract for that.
func inspect(all bytes) {
	count := ExtractUint16(all, 0)
	Assert(count != 0, "actions")
	body := all[2:]
	at := ExtractUint16(body, 0)
	last := count * 2
	for next := 2; next < last+2; next += 2 { // where the place of the next one stands
		end := len(body)
		if next != last {
			end = ExtractUint16(body, next)
		}
		inspectOne(uint64(body[at]), body[at:end])
		at = end
	}
}

func inspectOne(kind uint64, action bytes) {
	if kind == newWallet {
		return
	}
	d := dataOf(action)
	switch kind {
	case upgrade:
		Assert(ExtractUint16(d, ExtractUint16(d, 40)) != 0, "groups")
		first := ExtractUint64(d, 42)
		Assert(first != 0 && first < ExtractUint64(d, 50), "rounds")
	case add:
		if GetBit(d, 489) != 0 {
			checkRules(d[62:102])
		}
		Assert(!hasPlugin(d[:40], d[ExtractUint16(d, 40):ExtractUint16(d, 59)][2:]), "no such plugin")
	case addNamed:
		Assert(!hasNamed(d[ExtractUint16(d, 0):ExtractUint16(d, 42)][2:]), "no such name")
	case execute:
		inspectRun(pluginInfo(d[:8]+AddressBytes(Zero()), d[ExtractUint16(d, 8):ExtractUint16(d, 42)][2:]))
	case unlease:
		found := ask(Selector("arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]"), "\x00\x01"+d[:32])
		one := answerOne(found)
		Assert(ExtractUint16(one[ExtractUint16(one, 0):], 0) != 0, "an execution key")
	case remove:
		Assert(hasPlugin(d[:40], d[ExtractUint16(d, 40):][2:]), "a plugin")
	case unname:
		Assert(hasNamed(d[ExtractUint16(d, 0):ExtractUint16(d, 42)][2:]), "a name")
	case allow:
		some := d[ExtractUint16(d, 2):]
		Assert(ExtractUint16(some, 0) != 0, "allowances")
		coins := some[:2]
		for i := range ExtractUint16(some, 0) {
			coins += Extract(some, 2+i*34, 34)[:8]
		}
		Assert(!hasAllowance(d[ExtractUint16(d, 0):ExtractUint16(d, 2)][2:], coins, false), "no such allowance")
	case forbid:
		coins := d[ExtractUint16(d, 2):]
		Assert(ExtractUint16(coins, 0) != 0, "assets")
		Assert(hasAllowance(d[ExtractUint16(d, 0):ExtractUint16(d, 2)][2:], coins, true), "the allowances")
	case newEscrow:
		Assert(!hasEscrow(d[ExtractUint16(d, 0):][2:]), "no such escrow")
	case toggleLock:
		Assert(hasEscrow(d[ExtractUint16(d, 0):][2:]), "an escrow")
	case fields:
		inspectField(d[ExtractUint16(d, 0):ExtractUint16(d, 2)][2:], d[ExtractUint16(d, 2):][2:])
	default:
		panic("unknown action")
	}
}

// inspectRun wants a plugin with an execution key that has not expired.
func inspectRun(info bytes) {
	Assert(ExtractUint64(info, 36) != 0, "a plugin")
	Assert(GetBit(info, 218) != 0, "needs an execution key")
	now := global.LatestTimestamp
	if GetBit(info, 217) != 0 {
		now = global.Round
	}
	Assert(now < ExtractUint64(info, 9), "not expired")
}

func inspectField(name bytes, value bytes) {
	switch name {
	case "content_policy":
		Assert(len(value) == 36, "length of the policy")
	case "proposal_action_limit":
		Assert(len(value) == 8 && Btoi(value) != 0, "a number")
	case "min_rewards_impact":
		Assert(len(value) == 8, "a number")
		Assert(Btoi(value) != 0 && Btoi(value) <= 1000, "an impact")
	case "aal", "sal", "pal", "oal", "wallet_fees", "social_fees", "staking_fees", "subscription_fees", "nft_fees", "swap_fees", "akita_assets", "revenue_splits":
	case "upgrade_app_ps", "add_plugin_ps", "remove_plugin_ps", "add_allowance_ps", "remove_allowance_ps", "new_escrow_ps", "update_fields_ps":
		checkRules(value)
	default:
		panic("unknown field")
	}
}

// checkRules takes the five numbers of rules, see ruleOf. The first can have
// any value.
func checkRules(rule bytes) {
	Assert(ExtractUint64(rule, 32) > 1000 && ExtractUint64(rule, 32) <= whole, "acceptance")
	Assert(ExtractUint64(rule, 24) > 1000 && ExtractUint64(rule, 24) <= whole, "quorum")
	Assert(ExtractUint64(rule, 16) != 0, "duration")
	Assert(ExtractUint64(rule, 8) != 0 && ExtractUint64(rule, 8) <= 1000, "power")
}

// answerOne is the first element of an answer.
func answerOne(all bytes) bytes {
	Assert(ExtractUint16(all, 0) != 0, "an answer")
	return part(all, 0)
}

func ask(method bytes, first bytes) bytes { return inner.Ask(Wallet, method, first) }

// pluginInfo is what the wallet has about a plugin.
func pluginInfo(who bytes, escrow bytes) bytes {
	key := who + "\x00\x2a" + arg.Counted(escrow)
	return answerOne(ask(Selector("arc58_getPlugins((uint64,address,string)[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"), "\x00\x01\x00\x02"+key))
}

func hasPlugin(who bytes, escrow bytes) bool { return ExtractUint64(pluginInfo(who, escrow), 36) != 0 }

func hasNamed(name bytes) bool {
	found := ask(Selector("arc58_getNamedPlugins(string[])(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)[]"), inner.One(name))
	return ExtractUint64(answerOne(found), 36) != 0
}

func hasEscrow(name bytes) bool {
	found := ask(Selector("arc58_getEscrows(string[])(uint64,bool)[]"), inner.One(name))
	Assert(len(found) == ExtractUint16(found, 0)*9+2, "length of the result")
	return ExtractUint64(found, 2) != 0
}

// hasAllowance says whether an escrow has one of the allowances, or all.
func hasAllowance(escrow bytes, coins bytes, all bool) bool {
	found := askTwo(Wallet, Selector("arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]"), arg.Counted(escrow), coins)
	Assert(len(found) == ExtractUint16(found, 0)*50+2, "length of the result")
	for i := range ExtractUint16(found, 0) {
		if (ExtractUint64(found, 2+i*50+41) != 0) != all {
			return !all
		}
	}
	return all
}
