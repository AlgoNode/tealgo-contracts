//go:build goavm_m0

// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file ../LICENSE. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/delegator_contract, github.com/ValarStaking/valar
// at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.

package logic

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	delCreate  = "contract_create(address,address,uint64)uint64"
	delSetup   = "contract_setup(byte[32],(uint64,uint64,uint64,uint64,address,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,(uint64,uint64)[2]),uint64)void"
	delPay     = "contract_pay(txn)void"
	delConfirm = "keys_confirm(address)void"
	delNoYes   = "keys_not_confirmed()(address,byte[100])"
	delNoKeys  = "keys_not_submitted()(address,byte[100])"
	delSubmit  = "keys_submit((uint64,uint64,uint64,byte[32],byte[32],byte[64],address))((uint64,uint64,uint64),address,byte[100])"
	delLimits  = "breach_limits()(bool,(uint64,uint64,uint64),address,byte[100])"
	delNoPay   = "breach_pay()(address,byte[100])"
	delSuspend = "breach_suspended()((uint64,uint64,uint64),address,byte[100])"
	delClaim   = "contract_claim()(uint64,uint64,uint64)"
	delExpired = "contract_expired()((uint64,uint64,uint64),address,byte[100])"
	delLeave   = "contract_withdraw(address)(uint64,uint64,uint64)"
	delDelete  = "contract_delete(address)(uint64,uint64)"
	delSoon    = "contract_report_expiry_soon(uint64,uint64)(address,byte[100])"
)

const (
	delSetupKind   = "(uint64,uint64,uint64,uint64,address,uint64,uint64,uint64,uint64)"
	delBalanceKind = "(uint64,uint64,uint64,(uint64,uint64)[2])"
	delKeysKind    = "(uint64,uint64,uint64,byte[32],byte[32],byte[64],address)"
)

// general has a commission of ten percent, 2 a round and 5000 for the setup.
func (x *valarWorld) general(token basics.AssetIndex, partner []byte) []byte {
	return slices.Concat(words(100_000, 2000, 5000, uint64(token)), partner, words(500, 700, 15, 10))
}

// balances allows any stake and wants some of two assets.
func (x *valarWorld) balances() []byte {
	return words(1<<62, 2, 5, uint64(x.gate), 100, uint64(x.gold), 7)
}

// delegation is a stored contract that the method accepts in the next call.
func (x *valarWorld) delegation(signature string, token basics.AssetIndex) map[string]any {
	x.renew()
	now := uint64(x.l.Latest()) + 3 // two groups place it
	x.round = now
	state := map[string]any{
		"noticeboard_app_id": uint64(x.board), "validator_ad_app_id": uint64(x.ad), "G": x.general(token, x.addrs[valarPartner][:]),
		"fee_operational": 100, "fee_operational_partner": 25, "B": x.balances(), "del_manager": x.addrs[valarManager][:], "del_beneficiary": x.addrs[valarStaker][:],
		"round_start": now - 20, "round_end": now + 30, "round_ended": 0, "vote_key_dilution": 0, "sel_key": make([]byte, 32), "vote_key": make([]byte, 32),
		"state_proof_key": make([]byte, 64), "state": []byte{5}, "tc_sha256": make([]byte, 32), "cnt_breach_del": 0, "round_breach_last": now - 12,
		"round_claim_last": now - 10, "round_expiry_soon_last": 0,
	}
	switch signature {
	case delSetup:
		state["state"] = []byte{1}
	case delPay:
		state["state"] = []byte{2}
	case delSubmit:
		state["state"], state["round_start"] = []byte{3}, now-3
	case delNoKeys:
		state["state"] = []byte{3}
	case delConfirm:
		state["state"] = []byte{4}
	case delNoYes:
		state["state"], state["round_start"] = []byte{4}, now-30
	case delLimits:
		state["B"] = spliced(x.balances(), 0, 1)
	case delSuspend:
		state["del_beneficiary"] = x.addrs[valarIdle][:]
	case delExpired:
		state["round_end"] = now
	case delDelete:
		state["state"] = []byte{0x13}
	}
	return state
}

func (x *valarWorld) keysFor(state map[string]any) []byte {
	number := func(k string) uint64 { n, _ := state[k].(uint64); return n }
	who, _ := state["del_beneficiary"].([]byte)
	if len(who) != 32 {
		who = x.addrs[valarStaker][:]
	}
	return slices.Concat(words(number("round_start"), number("round_end"), 77), bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 64), who)
}

// order names everything a method can use and pays for its transfers.
func (x *valarWorld) order(signature string, args ...[]byte) tx.Transaction {
	a := x.app(valarOwner, method(signature), args...)
	a.Accounts = []basics.Address{x.addrs[valarManager], x.addrs[valarStaker], x.addrs[valarPartner]}
	a.ForeignApps = []basics.AppIndex{x.ad, x.board}
	a.ForeignAssets = []basics.AssetIndex{x.fees, x.gate, x.gold}
	a.Fee.Raw = 5000
	if signature == delDelete {
		a.OnCompletion = tx.DeleteApplicationOC
	}
	return a
}

// request is the call of a method for a stored contract, after the payment
// that belongs to it.
func (x *valarWorld) request(signature string, state map[string]any) []tx.Transaction {
	group := x.asked(signature, state)
	call := &group[len(group)-1]
	if who, _ := state["del_beneficiary"].([]byte); len(who) == 32 {
		call.Accounts[1] = basics.Address(who)
	}
	for i, k := range []string{"validator_ad_app_id", "noticeboard_app_id"} {
		if id, _ := state[k].(uint64); id != 0 {
			call.ForeignApps[i] = basics.AppIndex(id)
		}
	}
	return group
}

func (x *valarWorld) asked(signature string, state map[string]any) []tx.Transaction {
	who, _ := state["del_manager"].([]byte)
	switch signature {
	case delSetup:
		g, _ := state["G"].([]byte)
		b, _ := state["B"].([]byte)
		return []tx.Transaction{x.order(signature, bytes.Repeat([]byte{9}, 32), g, b, word(50))}
	case delPay:
		return []tx.Transaction{x.paying(state, 5825), x.order(signature)}
	case delSubmit:
		return []tx.Transaction{x.order(signature, x.keysFor(state))}
	case delConfirm, delLeave, delDelete:
		return []tx.Transaction{x.order(signature, who)}
	case delSoon:
		return []tx.Transaction{x.order(signature, word(40), word(10))}
	}
	return []tx.Transaction{x.order(signature)}
}

func (x *valarWorld) paying(state map[string]any, amount uint64) tx.Transaction {
	if g, _ := state["G"].([]byte); len(g) >= 32 && !bytes.Equal(g[24:32], make([]byte, 8)) {
		return x.transfer(valarManager, x.id.Address(), x.fees, amount)
	}
	return x.pay(valarManager, amount)
}

func (x *valarWorld) lay(state map[string]any) {
	x.t.Helper()
	x.place(state, x.fees)
}

func delBorn(x *valarWorld, uints, slices uint64) tx.Transaction {
	a := x.create(uints, slices, 0, 0, method(delCreate), x.addrs[valarManager][:], x.addrs[valarStaker][:], word(uint64(x.board)))
	a.ExtraProgramPages = 3
	return a
}

func TestM1ValarDelegator(t *testing.T) {
	p := newPilotIn(t, valarTable, "valar-delegator", "delegator", pair{audit(t, valarDelegator), audit(t, valarClear)})
	methods := []string{delSetup, delPay, delConfirm, delNoYes, delNoKeys, delSubmit, delLimits, delNoPay, delSuspend, delClaim, delExpired, delLeave, delDelete, delSoon}
	name := func(signature string) string { return signature[:strings.Index(signature, "(")] }
	run := func(what string, body func(x *valarWorld)) {
		p.run(what, func(w *world) { body(newValar(w)) })
	}
	zero := make([]byte, 32)

	p.parallel(func() {
		// A whole life with expected values, in algo and in an asset. The
		// contract has no parent here, so its own account takes the part of the ad.
		for _, token := range []bool{false, true} {
			run(fmt.Sprint("life-", token), func(x *valarWorld) {
				a, id := x.addrs, basics.AssetIndex(0)
				if token {
					id = x.fees
				}
				x.runAt(0, "create", delBorn(x, 12, 9))
				x.keeps(map[string]any{"state": []byte{1}, "del_manager": a[valarManager][:], "del_beneficiary": a[valarStaker][:], "noticeboard_app_id": uint64(x.board), "validator_ad_app_id": 0, "G": make([]byte, 96)})
				if token {
					x.good(x.pay(valarOwner, 200_000))
				} else {
					x.good(x.pay(valarOwner, 100_000))
				}
				general := slices.Concat(words(100_000, 2000, 5000, uint64(id)), a[valarPartner][:], words(500, 700, 3, 3))
				start := uint64(x.l.Latest()) + 1
				x.good(x.order(delSetup, bytes.Repeat([]byte{9}, 32), general, x.balances(), word(30)))
				x.keeps(map[string]any{"state": []byte{2}, "round_start": start, "round_end": start + 30, "round_claim_last": start, "fee_operational": 60, "fee_operational_partner": 15, "tc_sha256": bytes.Repeat([]byte{9}, 32)})
				state := map[string]any{"G": general, "round_start": start, "round_end": start + 30, "del_beneficiary": a[valarStaker][:]}
				x.bad(x.paying(state, 5774), x.order(delPay))
				x.good(x.paying(state, 5775), x.order(delPay))
				x.keeps(map[string]any{"state": []byte{3}})
				held := func(who int) uint64 {
					if token {
						return x.asa(a[who], x.fees)
					}
					return x.account(a[who]).MicroAlgos.Raw
				}
				partner := held(valarPartner)
				r := x.good(x.order(delSubmit, x.keysFor(state)))
				x.says(r, words(4500, 500, uint64(id)), a[valarManager][:], valarMessage("Node has been prepared for you to stake."))
				x.keeps(map[string]any{"state": []byte{4}, "vote_key_dilution": 77, "vote_key": bytes.Repeat([]byte{1}, 32), "sel_key": bytes.Repeat([]byte{2}, 32), "state_proof_key": bytes.Repeat([]byte{3}, 64)})
				if held(valarPartner) != partner+700 {
					t.Fatal("partner")
				}
				now := uint64(x.l.Latest()) + 1
				x.good(x.order(delConfirm, a[valarManager][:]))
				x.keeps(map[string]any{"state": []byte{5}, "round_breach_last": now, "cnt_breach_del": 0})
				now = uint64(x.l.Latest()) + 1
				r = x.good(x.order(delClaim))
				fee := (now - start) * 2
				x.says(r, words(fee-fee/10, fee/10, uint64(id)))
				x.keeps(map[string]any{"round_claim_last": now})
				x.bad(x.order(delLimits)) // still eligible
				x.good(x.transfer(valarStaker, a[valarOwner], x.gate, 1))
				for i := range 2 {
					last, claimed := x.state()["round_breach_last"].Uint, x.state()["round_claim_last"].Uint
					x.until(last + 5)
					x.bad(x.order(delLimits))
					x.until(last + 6)
					now = uint64(x.l.Latest()) + 1
					fee = (now - claimed) * 2
					flag, text := []byte{0}, "Your balance is outside the limits agreed with the node runner. Correct it!"
					if i == 1 {
						flag, text = []byte{0x80}, "Your contract has ended because you breached the terms too many times."
					}
					// The budget of one call is enough, but not without the
					// optimizer. An ad always brings that of its own call too.
					ad := x.app(valarOwner, hexOf("opt"))
					ad.ApplicationID, ad.ForeignAssets, ad.Fee.Raw = x.ad, []basics.AssetIndex{x.fees}, 2000
					x.says(x.good(ad, x.order(delLimits)), flag, words(fee-fee/10, fee/10, uint64(id)), a[valarManager][:], valarMessage(text))
				}
				x.keeps(map[string]any{"state": []byte{0x12}, "round_ended": now, "cnt_breach_del": 2})
				x.bad(x.order(delClaim))
				x.bad(x.order(delDelete, a[valarStaker][:]))
				left := x.asa(x.id.Address(), x.fees)
				if !token {
					left = x.account(x.id.Address()).MicroAlgos.Raw - 100_000
				}
				before := held(valarManager)
				x.says(x.good(x.order(delDelete, a[valarManager][:])), words(left, uint64(id)))
				if !token {
					left += 100_000
				}
				if held(valarManager) != before+left || len(x.account(x.id.Address()).Assets) != 0 {
					t.Fatal("left")
				}
			})
		}

		// The other ends of a contract, with their messages.
		for _, end := range []struct {
			signature, text string
			state           byte
		}{{delNoKeys, "Node runner has unfortunately not prepared a node for you.", 0x10}, {delNoYes, "You have not confirmed the node that was prepared for you.", 0x11},
			{delExpired, "Your contract to stake with a node runner has ended.", 0x14}, {delSuspend, "The network has suspended your account from staking. You don't stake anymore.", 0x15},
			{delSoon, "Your contract to stake with a node runner is expiring. Consider extending it!", 5}} {
			run("end-"+name(end.signature), func(x *valarWorld) {
				state := x.delegation(end.signature, 0)
				x.lay(state)
				log := slices.Concat(x.addrs[valarManager][:], valarMessage(end.text))
				if end.signature == delExpired || end.signature == delSuspend {
					log = slices.Concat(words(18, 2, 0), log)
				}
				before := x.account(x.addrs[valarManager]).MicroAlgos.Raw
				x.says(x.good(x.request(end.signature, state)...), log)
				x.keeps(map[string]any{"state": []byte{end.state}})
				back := map[string]uint64{delNoKeys: 5825, delNoYes: 125}[end.signature]
				if x.account(x.addrs[valarManager]).MicroAlgos.Raw != before+back {
					t.Fatal("refund")
				}
				if end.state != 5 {
					x.keeps(map[string]any{"round_ended": x.round})
				}
			})
		}

		// The first writes of a creation, in a schema with too few entries.
		run("schema", func(x *valarWorld) {
			for n := range uint64(12) {
				x.runAt(0, "uints", delBorn(x, n, 9))
			}
			for n := range uint64(9) {
				x.runAt(0, "slices", delBorn(x, 12, n))
			}
			for _, size := range []int{0, 31, 33, 100, 117, 118, 113, 114, 400} {
				a := delBorn(x, 12, 9)
				a.ApplicationArgs[1] = make([]byte, size)
				b := delBorn(x, 12, 9)
				b.ApplicationArgs[2] = make([]byte, size)
				for _, each := range []tx.Transaction{a, b} { // no such application stays
					x.runAt(0, "account", each, x.send(valarOwner, valarOwner, 1<<62))
				}
			}
			for _, sel := range []string{"", "deadbeef"} {
				a := x.create(12, 9, 0, 0, sel)
				a.ExtraProgramPages = 3
				x.runAt(0, "none", a)
				a.OnCompletion = tx.OptInOC
				x.runAt(0, "none", a)
			}
			a := x.create(12, 9, 0, 0, method(delDelete), x.addrs[valarManager][:])
			a.ExtraProgramPages, a.OnCompletion = 3, tx.DeleteApplicationOC
			x.runAt(0, "none", a)
			x.mangle(func() []tx.Transaction {
				if x.id != 0 {
					x.earlier, x.id = append(x.earlier, x.id), 0
				}
				return []tx.Transaction{delBorn(x, 12, 9)}
			})
		})

		for _, signature := range methods {
			run("forms-"+name(signature), func(x *valarWorld) {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					state := x.delegation(signature, token)
					x.lay(state)
					call := x.request(signature, state)
					last := call[len(call)-1]
					x.bad(x.order(delCreate, zero, zero, word(1)))
					x.tries(delBorn(x, 12, 9), last)
					fresh := func() []tx.Transaction {
						state := x.delegation(signature, token)
						x.lay(state)
						return x.request(signature, state)
					}
					x.mangle(fresh)
					state = x.delegation(signature, token)
					x.lay(state)
					call = x.request(signature, state)
					x.without(fresh)
					for fee := range uint64(6) { // short fees stop at each transfer
						call := fresh()
						call[len(call)-1].Fee.Raw = 1000 * (fee + 1)
						x.step(call...)
					}
					// Every caller and every state.
					state = x.delegation(signature, token)
					x.lay(state)
					call = x.request(signature, state)
					for from := range valarPoor + 1 {
						if from != valarOwner {
							call[len(call)-1].Sender = x.addrs[from]
							x.bad(call...)
						}
					}
					for _, now := range []byte{0, 1, 2, 3, 4, 5, 6, 0x10, 0x11, 0x16, 0x1f, 0x20, 0xff} {
						state := changed(x.delegation(signature, token), map[string]any{"state": []byte{now}})
						x.lay(state)
						x.step(x.request(signature, state)...)
					}
				}
			})
		}

		// Every stored value absent, too long, too short or extreme.
		for _, signature := range methods {
			for _, token := range []bool{false, true} {
				run(fmt.Sprintf("stored-%s-%t", name(signature), token), func(x *valarWorld) {
					id := basics.AssetIndex(0)
					if token {
						id = x.fees
					}
					try := func(change map[string]any) {
						state := changed(x.delegation(signature, id), change)
						x.lay(state)
						x.step(x.request(signature, state)...)
					}
					base := x.delegation(signature, id)
					keys := []string{}
					for k := range base {
						keys = append(keys, k)
					}
					slices.Sort(keys)
					for _, k := range keys {
						try(map[string]any{k: nil})
						if b, ok := base[k].([]byte); ok {
							for _, v := range [][]byte{{}, b[:len(b)-1], append(slices.Clone(b), 1), make([]byte, len(b))} {
								try(map[string]any{k: v})
							}
							continue
						}
						for _, n := range []uint64{0, 1, x.round + 2, x.round + 3, x.round + 4, 1 << 63, ^uint64(0) - 1, ^uint64(0)} {
							try(map[string]any{k: n})
						}
					}
					general, balances := base["G"].([]byte), base["B"].([]byte)
					for _, at := range []int{0, 8, 16, 24, 64, 72, 80, 88} {
						for _, n := range []uint64{0, 1, 1_000_000, 1_000_001, uint64(x.gold), 1 << 60, 1 << 63, ^uint64(0)} {
							try(map[string]any{"G": spliced(general, at, n)})
						}
					}
					for size := 0; size < 96; size += 8 { // terms that end early
						try(map[string]any{"G": general[:size]})
					}
					for at := 0; at < 56; at += 8 {
						for _, n := range []uint64{0, 1, 3, uint64(x.fees), 1 << 63, ^uint64(0)} {
							try(map[string]any{"B": spliced(balances, at, n)})
						}
						try(map[string]any{"B": balances[:at]})
					}
					// Two sums too large at once.
					try(map[string]any{"G": spliced(spliced(general, 16, 1<<63), 72, 1<<63)})
					try(map[string]any{"fee_operational": uint64(1 << 63), "fee_operational_partner": uint64(1 << 63)})
					try(map[string]any{"G": spliced(spliced(general, 0, 1_000_001), 16, 1<<62), "state": base["state"]})
					// Accounts of other kinds.
					for _, who := range [][]byte{zero, bytes.Repeat([]byte{7}, 32), x.addrs[valarPoor][:], x.addrs[valarStaker][:], x.addrs[valarManager][:]} {
						try(map[string]any{"del_manager": who})
						try(map[string]any{"del_beneficiary": who})
						try(map[string]any{"G": x.general(id, who)})
					}
				})
			}
		}

		// Whoever cannot take the asset, and a contract with too little of it.
		for _, signature := range []string{delSubmit, delClaim, delNoKeys, delNoYes, delNoPay, delDelete, delPay} {
			run("transfers-"+name(signature), func(x *valarWorld) {
				x.most = 1000 // what is frozen or gone stays so
				ad, board, partner, manager := x.ad.Address(), x.board.Address(), x.addrs[valarPartner], x.addrs[valarManager]
				try := func(state map[string]any, before ...tx.Transaction) {
					x.lay(state)
					if len(before) > 0 {
						x.must("setup.before", before...)
					}
					x.step(x.request(signature, state)...)
				}
				state := func() map[string]any { return x.delegation(signature, x.fees) }
				for _, who := range []basics.Address{ad, board, partner, manager} {
					x.must("setup.freeze", x.freeze(who, x.fees, true))
					try(state())
					x.must("setup.thaw", x.freeze(who, x.fees, false))
				}
				for _, id := range []basics.AppIndex{0, 1, 1 << 40, x.board, x.ad} { // the wrong application
					for _, k := range []string{"validator_ad_app_id", "noticeboard_app_id"} {
						try(changed(state(), map[string]any{k: uint64(id)}))
						try(changed(x.delegation(signature, 0), map[string]any{k: uint64(id)}))
					}
				}
				// Neither the ad nor the noticeboard has this asset.
				other := changed(state(), map[string]any{"G": spliced(state()["G"].([]byte), 24, uint64(x.gold))})
				x.place(other, x.gold)
				x.step(x.request(signature, other)...)
				x.place(other)
				x.step(x.request(signature, other)...)
				x.lay(state())
				x.must("setup.self", x.freeze(x.id.Address(), x.fees, true))
				x.step(x.request(signature, state())...)
				for _, left := range []uint64{0, 1, 19, 20, 24, 25, 26, 124, 125, 126, 5699, 5700, 5701, 5824, 5825, 5826} {
					x.held = left
					try(state())
					x.held = 50_000_000
					x.fund = 200_000 + left
					try(x.delegation(signature, 0))
					x.fund = 50_000_000
				}
				x.fund, x.held = 0, 0
				x.place(x.delegation(signature, 0))
				x.step(x.request(signature, x.delegation(signature, 0))...)
				x.fund, x.held = 50_000_000, 50_000_000
				// The manager has less than the refund.
				x.must("setup.take", x.take(manager, x.fees, x.asa(manager, x.fees)))
				for _, n := range []uint64{0, 124, 1, 5699, 1} {
					if n > 0 {
						x.must("setup.give", x.transfer(valarOwner, manager, x.fees, n))
					}
					try(state())
				}
			})
		}

		run("payments", func(x *valarWorld) {
			for _, token := range []basics.AssetIndex{0, x.fees} {
				state := x.delegation(delPay, token)
				x.lay(state)
				call := x.order(delPay)
				for _, n := range []uint64{0, 5824, 5826} {
					x.bad(x.pay(valarManager, n), call)
					x.bad(x.transfer(valarManager, x.id.Address(), x.fees, n), call)
				}
				x.bad(x.transfer(valarStaker, x.id.Address(), x.fees, 5825), x.pay(valarOwner, 5825), x.freeze(x.addrs[valarPartner], x.fees, false), call)
				x.bad(x.send(valarManager, valarOwner, 5825), call)
				x.bad(x.transfer(valarManager, x.addrs[valarManager], x.fees, 5825), call)
				x.bad(x.online(valarManager, 1000), call)
				x.bad(x.order(delClaim), call)
				if token == 0 {
					x.bad(x.transfer(valarManager, x.id.Address(), x.fees, 5825), call)
				} else {
					x.bad(x.pay(valarManager, 5825), call)
				}
				x.bad(call)
				x.bad(call, x.paying(state, 5825))
				x.good(x.send(valarOwner, valarOwner, 1), x.paying(state, 5825), call)
			}
			// The exact limits of the beneficiary.
			stake := x.account(x.addrs[valarStaker]).MicroAlgos.Raw
			for _, at := range []uint64{stake - 1, stake, stake + 1} {
				for _, need := range []uint64{99, 100, 101} {
					for _, gold := range []uint64{0, uint64(x.gold), uint64(x.fees) + 1000} {
						state := changed(x.delegation(delPay, 0), map[string]any{"B": words(at, 2, 5, uint64(x.gate), need, gold, 7)})
						x.lay(state)
						x.step(x.request(delPay, state)...)
					}
				}
			}
		})

		// Large fees, and funds for the fees of each state.
		run("funds", func(x *valarWorld) {
			most := ^uint64(0)
			for _, token := range []basics.AssetIndex{0, x.fees} {
				for _, signature := range []string{delSubmit, delClaim, delPay, delNoKeys, delNoYes} {
					for _, rate := range []uint64{0, 1e9, 1 << 40, most} {
						for _, share := range []uint64{0, 1_000_000, 1 << 50, most} {
							state := x.delegation(signature, token)
							state["G"] = spliced(spliced(spliced(state["G"].([]byte), 0, share), 8, rate), 16, rate)
							x.lay(state)
							x.step(x.request(signature, state)...)
						}
					}
				}
			}
			for _, now := range []byte{3, 4, 5} {
				try := func(change map[string]any) {
					state := changed(changed(x.delegation(delNoPay, x.fees), map[string]any{"state": []byte{now}}), change)
					x.lay(state)
					x.step(x.request(delNoPay, state)...)
				}
				for _, k := range []string{"fee_operational", "fee_operational_partner"} {
					for _, v := range []any{nil, 0, uint64(1 << 63), most} {
						try(map[string]any{k: v})
					}
				}
				try(map[string]any{"fee_operational": uint64(1 << 63), "fee_operational_partner": uint64(1 << 63)})
				general := x.general(x.fees, x.addrs[valarPartner][:])
				for _, at := range []int{16, 72} {
					for _, v := range []uint64{0, most - 100, most} {
						try(map[string]any{"G": spliced(general, at, v)})
					}
				}
				x.held = 1
				for _, k := range []string{"state", "del_manager", "round_ended", "fee_operational"} {
					try(map[string]any{k: nil})
				}
				x.held = 50_000_000
			}
		})

		run("keys", func(x *valarWorld) {
			state := x.delegation(delSubmit, 0)
			x.lay(state)
			info := x.keysFor(state)
			for at := 0; at < len(info); at += 8 {
				state := x.delegation(delSubmit, 0)
				x.lay(state)
				info := x.keysFor(state)
				info[at] ^= 1
				x.step(x.order(delSubmit, info))
			}
			for _, size := range []int{0, 8, 16, 24, 56, 88, 152, 183} {
				state := x.delegation(delSubmit, 0)
				x.lay(state)
				x.step(x.order(delSubmit, x.keysFor(state)[:size]))
			}
		})

		// The rounds around every limit.
		for _, signature := range methods {
			run("rounds-"+name(signature), func(x *valarWorld) {
				for _, k := range []string{"round_start", "round_end", "round_breach_last", "round_claim_last", "round_expiry_soon_last"} {
					for _, back := range []uint64{0, 1, 2, 4, 5, 6, 9, 10, 11, 14, 15, 16, 24, 25, 26} {
						state := x.delegation(signature, 0)
						state[k] = x.round - back
						x.lay(state)
						x.step(x.request(signature, state)...)
					}
				}
				for _, ahead := range []uint64{1, 2, 39, 40, 41} {
					state := x.delegation(signature, 0)
					state["round_end"] = x.round + ahead
					x.lay(state)
					x.step(x.request(signature, state)...)
				}
			})
		}
		run("soon", func(x *valarWorld) {
			for _, before := range []uint64{0, 29, 30, 31, 1 << 63, ^uint64(0)} {
				for _, period := range []uint64{0, 1 << 63, ^uint64(0)} {
					state := x.delegation(delSoon, 0)
					state["round_expiry_soon_last"] = x.round - 5
					x.lay(state)
					x.step(x.order(delSoon, word(before), word(period)))
				}
			}
		})

		run("setup", func(x *valarWorld) {
			g, b, h := x.general(0, zero), x.balances(), zero
			try := func(args ...[]byte) {
				x.lay(x.delegation(delSetup, 0))
				x.step(x.order(delSetup, args...))
			}
			for _, rounds := range []uint64{0, 1, 999, 1 << 40, 1 << 62, 1 << 63, ^uint64(0)} {
				for _, rate := range []uint64{0, 1, 999, 1000, ^uint64(0)} {
					try(h, spliced(g, 8, rate), b, word(rounds))
					try(h, spliced(g, 64, rate), b, word(rounds))
				}
			}
			for _, size := range []int{0, 1, 15, 16, 31, 32, 71, 72, 95, 97, 126, 127, 128, 300} {
				long := append(slices.Clone(g), make([]byte, 300)...)[:size]
				try(h, long, b, word(9))
				try(h, g, append(slices.Clone(b), make([]byte, 300)...)[:size], word(9))
				try(make([]byte, size), g, b, word(9))
			}
			for _, id := range []basics.AssetIndex{x.fees, x.gold, 1, 1 << 40} {
				try(h, x.general(id, zero), b, word(9))
				x.place(x.delegation(delSetup, 0))
				call := x.order(delSetup, h, x.general(id, zero), b, word(9))
				x.step(call)
				x.without(func() []tx.Transaction {
					x.place(x.delegation(delSetup, 0))
					return []tx.Transaction{x.order(delSetup, h, x.general(id, zero), b, word(9))}
				})
			}
			x.fund = 0
			x.place(x.delegation(delSetup, 0))
			x.step(x.order(delSetup, h, x.general(x.fees, zero), b, word(9)))
		})

		for seed := range uint64(12) {
			run(fmt.Sprint("random-", seed), func(x *valarWorld) { delRandom(x, seed, methods) })
		}
	})
	p.done()
}

// delRandom makes mostly sensible calls in a random order.
func delRandom(x *valarWorld, seed uint64, methods []string) {
	r := rand.New(rand.NewPCG(seed, 85))
	pick := func(n ...uint64) uint64 { return n[r.IntN(len(n))] }
	ended := map[string]int{}
	for range 25 {
		x.runAt(0, "create", delBorn(x, 12, 9))
		token := basics.AssetIndex(0)
		if r.IntN(2) == 0 {
			token = x.fees
		}
		partner := slices.Clone(x.addrs[pick(valarPartner, valarPoor, valarStaker)][:])
		if r.IntN(4) == 0 {
			partner = make([]byte, 32)
		}
		general := slices.Concat(words(pick(0, 1, 100_000, 999_999, 1_000_000), pick(0, 1, 777, 2000, 1_000_000), pick(0, 1, 5000), uint64(token)),
			partner, words(pick(0, 333, 5000), pick(0, 9), pick(1, 3, 6), pick(1, 3, 6)))
		balances := words(pick(1<<62, 1<<62, 1), pick(0, 1, 2), pick(0, 2, 4), pick(0, uint64(x.gate)), pick(1, 100, 100), pick(0, uint64(x.gold), uint64(x.fees)), pick(0, 7))
		length := pick(0, 5, 20, 40)
		x.step(x.pay(valarOwner, 200_000+pick(0, 0, 1000, 5_000_000)))
		state := map[string]any{"G": general, "B": balances, "del_manager": x.addrs[valarManager][:], "del_beneficiary": x.addrs[valarStaker][:]}
		for range 25 {
			stored := x.state()
			for _, k := range []string{"round_start", "round_end"} {
				state[k] = stored[k].Uint
			}
			signature := methods[r.IntN(len(methods))]
			if r.IntN(3) > 0 { // the usual next step
				switch now := stored["state"].Bytes; now {
				case "\x01":
					signature = delSetup
				case "\x02":
					signature = delPay
				case "\x03":
					signature = []string{delSubmit, delSubmit, delNoKeys, delNoPay}[r.IntN(4)]
				case "\x04":
					signature = []string{delConfirm, delConfirm, delNoYes, delNoPay}[r.IntN(4)]
				case "\x05":
					signature = []string{delClaim, delLimits, delExpired, delLeave, delSoon, delSuspend, delNoPay}[r.IntN(7)]
				default:
					signature = delDelete
				}
			}
			call := x.request(signature, state)
			last := &call[len(call)-1]
			switch signature {
			case delSetup:
				last.ApplicationArgs[4] = word(length)
			case delPay:
				due := stored["fee_operational"].Uint + stored["fee_operational_partner"].Uint + uint64(general[23]) + uint64(general[22])<<8 + uint64(general[79])
				call[0] = x.paying(state, due+pick(0, 0, 0, 0, 1))
			case delSoon:
				last.ApplicationArgs = append(last.ApplicationArgs[:1], word(pick(0, 3, 50)), word(pick(0, 1, 5)))
			}
			switch r.IntN(20) {
			case 0:
				last.Fee.Raw = pick(1000, 2000, 3000)
			case 1:
				x.step(x.freeze([]basics.Address{x.ad.Address(), x.id.Address(), x.addrs[valarPartner], x.addrs[valarManager]}[r.IntN(4)], x.fees, r.IntN(2) == 0))
			case 2:
				x.step(x.transfer(valarStaker, x.addrs[valarOwner], x.gate, pick(0, 1)))
			case 3:
				x.step(x.transfer(valarOwner, x.addrs[valarStaker], x.gate, pick(1, 5)))
			case 4:
				x.step(x.take(x.id.Address(), x.fees, pick(1, 100)))
			}
			if x.step(call...) {
				ended[signature]++
				if signature == delDelete {
					break
				}
			}
		}
		x.earlier = append(x.earlier, x.id)
		x.id = 0
	}
	if len(ended) < 7 {
		x.t.Fatal("too few methods", ended)
	}
}
