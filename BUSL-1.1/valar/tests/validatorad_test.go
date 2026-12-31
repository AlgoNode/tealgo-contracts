//go:build goavm_m0

// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file ../LICENSE. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/validator_ad, github.com/ValarStaking/valar
// at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.

package logic

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
)

const (
	adCreate   = "ad_create(address)uint64"
	adConfig   = "ad_config(address,address,bool,uint64)void"
	adDelete   = "ad_delete(address)void"
	adReady    = "ad_ready(address,bool)void"
	adDisclose = "ad_self_disclose(address,(byte[30],byte[60],byte[2],uint64,byte[20]))void"
	adTerms    = "ad_terms(address,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),pay)void"
	adIncome   = "ad_income(address,uint64)uint64"
	adClose    = "ad_asa_close(address,uint64)void"
	adInit     = "template_load_init(address,uint64,pay)void"
	adLoad     = "template_load_data(address,uint64,byte[])void"
	adEnd      = "template_load_end(address)void"
	adContract = "contract_create(address,address,uint64,uint64,address,(uint64,uint64),pay,txn)uint64"
	adConfirm  = "keys_confirm(address,application)void"
	adNoYes    = "keys_not_confirmed(application)(address,byte[100])"
	adNoKeys   = "keys_not_submitted(application)(address,byte[100])"
	adSubmit   = "keys_submit(address,application,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))(address,byte[100])"
	adLimits   = "breach_limits(application)(bool,(uint64,uint64,uint64),address,byte[100])"
	adNoPay    = "breach_pay(application)(address,byte[100])"
	adSuspend  = "breach_suspended(application)((uint64,uint64,uint64),address,byte[100])"
	adClaim    = "contract_claim(application)(uint64,uint64,uint64)"
	adExpired  = "contract_expired(application)(address,byte[100])"
	adLeave    = "contract_withdraw(address,application)void"
	adRemove   = "contract_delete(address,application)(uint64,uint64)"
	adSoon     = "contract_report_expiry_soon(uint64,uint64,application)(address,byte[100])"
	adGas      = "gas()void"
	adAsset    = "get_validator_asa(uint64)(uint64,uint64)"
)

// The accounts of a validator.
const valarValidator, valarOperator = valarStranger, valarIdle

// ofChild is the method of the contract behind each method of the ad.
var ofChild = map[string]string{adConfirm: delConfirm, adNoYes: delNoYes, adNoKeys: delNoKeys, adSubmit: delSubmit, adLimits: delLimits, adNoPay: delNoPay,
	adSuspend: delSuspend, adClaim: delClaim, adExpired: delExpired, adLeave: delLeave, adRemove: delDelete, adSoon: delSoon}

func (x *valarWorld) asaBox(id basics.AssetIndex) string { return "asa_" + string(word(uint64(id))) }

// child creates an application that stands for a contract, once for the same
// answers.
func (x *valarWorld) child(answers map[string]string) basics.AppIndex {
	key := fmt.Sprintf("%q", answers)
	if id, ok := x.children[key]; ok {
		return id
	}
	a, keep := x.app(valarOwner, ""), x.id
	a.ApplicationID, a.ApprovalProgram, a.ClearStateProgram = 0, valarFake(x, 11, answers), unhex("0b810143")
	a.ExtraProgramPages = 1
	n := uint64(strings.Count(answers[""], "app_global_put"))
	a.GlobalStateSchema = basics.StateSchema{NumUint: n, NumByteSlice: n}
	r := x.must("setup.child", a)
	id := r.Txns[0].Txn.ApplyData.ApplicationID
	x.id = keep
	if answers["join"] != "" {
		pay, join := x.pay(valarOwner, 1_000_000), x.app(valarOwner, method("join"))
		pay.Receiver, join.ApplicationID = id.Address(), id
		join.ForeignAssets, join.Fee.Raw = []basics.AssetIndex{x.fees}, 2000
		x.must("setup.child", pay, join)
	}
	if x.children == nil {
		x.children = map[string]basics.AppIndex{}
	}
	x.children[key] = id
	return id
}

// answers are what a contract returns when all is well.
func (x *valarWorld) answers(token basics.AssetIndex) map[string]string {
	paid, note := string(words(90, 10, uint64(token))), string(x.addrs[valarManager][:])+strings.Repeat("m", 100)
	setup := ""
	if token != 0 {
		setup = "+"
	}
	return map[string]string{delCreate: "@", delSetup: setup, delPay: "", delConfirm: "", delNoYes: ok4 + note, delNoKeys: ok4 + note, delSubmit: ok4 + paid + note,
		delLimits: ok4 + "\x00" + paid + note, delNoPay: ok4 + note, delSuspend: ok4 + paid + note, delClaim: ok4 + paid, delExpired: ok4 + paid + note,
		delLeave: ok4 + paid, delDelete: ok4 + string(words(5, uint64(token))), delSoon: ok4 + note}
}

// offer is a stored ad that the method accepts in the next call. Its only
// contract is an application with fixed answers.
func (x *valarWorld) offer(signature string, token basics.AssetIndex, answers map[string]string) map[string]any {
	x.renew()
	if signature == adRemove { // the contract goes with the call
		x.children = nil
	}
	now := uint64(x.l.Latest()) + 3
	x.round = now
	x.stored = map[string][]byte{"d": valarFake(x, 11, answers), x.asaBox(x.fees): words(1000, 100)}
	contracts := slices.Concat(words(77, 0, uint64(x.child(answers)), 88), make([]byte, 80))
	state := map[string]any{
		"noticeboard_app_id": uint64(x.board), "tc_sha256": bytes.Repeat([]byte{9}, 32), "T": words(15, 10, 30, 1000, now+2000),
		"P": words(100_000, 2000, 1000, 5000, uint64(token)), "S": words(1e12, 10_000), "G": x.balances()[24:], "W": words(2, 5),
		"val_owner": x.addrs[valarValidator][:], "val_manager": x.addrs[valarOperator][:], "V": bytes.Repeat([]byte{8}, 120), "state": []byte{5},
		"cnt_del": 3, "cnt_del_max": 14, "del_app_list": contracts, "total_algo_earned": 500, "total_algo_fees_generated": 50, "cnt_asa": 1,
	}
	switch signature {
	case adDelete:
		state["cnt_del"], state["cnt_asa"] = 0, 0
		delete(x.stored, x.asaBox(x.fees))
	case adClose:
		state["cnt_del"] = 0
	case adInit:
		state["state"] = []byte{1}
		delete(x.stored, "d")
	case adLoad, adEnd:
		state["state"] = []byte{2}
	case adTerms:
		state["state"] = []byte{3}
	}
	return state
}

// show places the ad. One that is to be deleted has nothing to spare.
func (x *valarWorld) show(signature string, state map[string]any) {
	x.t.Helper()
	x.fund = 50_000_000
	if signature == adDelete {
		x.fund = 100_000 + 2_500 + 400*uint64(1+len(x.stored["d"]))
		x.place(state)
	} else {
		x.place(state, x.fees)
	}
	x.boxes = []string{"d", x.asaBox(x.fees), x.asaBox(x.gate), x.asaBox(x.gold)}
}

// helped puts a call in front that names the boxes.
func (x *valarWorld) helped(group ...tx.Transaction) []tx.Transaction {
	gas := x.app(valarOwner, method(adGas))
	gas.Boxes = []tx.BoxRef{{Name: []byte("d")}, {}, {}, {Name: []byte(x.asaBox(x.fees))}, {Name: []byte(x.asaBox(x.gate))}, {}, {}, {}}
	return append([]tx.Transaction{gas}, group...)
}

// receiver names the validator where it gets money.
func (x *valarWorld) receiver(signature string, a *tx.Transaction) {
	if signature == adIncome || signature == adClose || signature == adDelete {
		a.Accounts[0] = x.addrs[valarValidator]
	}
}

// visit is the call of a method of an ad after the payments that belong to it.
func (x *valarWorld) visit(signature string, state map[string]any, answers map[string]string) []tx.Transaction {
	stored := func(k string) []byte { b, _ := state[k].([]byte); return b }
	owner, operator, delegator := stored("val_owner"), stored("val_manager"), x.addrs[valarManager][:]
	var args [][]byte
	var before []tx.Transaction
	one := []byte{1}
	switch signature {
	case adConfig:
		args = [][]byte{owner, x.addrs[valarPoor][:], {0x80}, word(10)}
	case adDelete, adEnd:
		args = [][]byte{owner}
	case adReady:
		args = [][]byte{operator, {0x80}}
	case adDisclose:
		args = [][]byte{owner, bytes.Repeat([]byte{7}, 120)}
	case adTerms:
		args = [][]byte{owner, bytes.Repeat([]byte{6}, 32), words(5, 6, 12, 90, x.round+500), words(1, 2, 3, 4, uint64(x.gate)), words(5, 1_000_000), words(1, 2, 3, 4), words(5, 6)}
		before = []tx.Transaction{x.pay(valarValidator, 113_700)}
	case adIncome:
		args = [][]byte{owner, word(0)}
		if p := stored("P"); len(p) == 40 {
			args[1] = p[32:]
		}
	case adClose:
		args = [][]byte{owner, word(uint64(x.fees))}
	case adInit:
		args = [][]byte{owner, word(3000)}
		before = []tx.Transaction{x.pay(valarValidator, 2_500+400*3001)}
	case adLoad:
		args = [][]byte{owner, word(100), append([]byte{0, 200}, bytes.Repeat([]byte{5}, 200)...)}
	case adContract:
		args = [][]byte{delegator, x.addrs[valarStaker][:], word(50), word(1e9), x.addrs[valarPartner][:], words(100_000, 50_000)}
		before = []tx.Transaction{x.pay(valarManager, 1_192_000), x.pay(valarManager, 5605)}
		if p := stored("P"); len(p) == 40 && !bytes.Equal(p[32:], make([]byte, 8)) {
			before[1] = x.transfer(valarManager, x.id.Address(), x.fees, 5605)
		}
	case adConfirm, adLeave, adRemove:
		args = [][]byte{delegator, one}
	case adSubmit:
		args = [][]byte{operator, one, bytes.Repeat([]byte{4}, 184)}
	case adSoon:
		args = [][]byte{word(40), word(10), one}
	case adGas:
	case adAsset:
		args = [][]byte{word(uint64(x.fees))}
	default:
		args = [][]byte{one}
	}
	a := x.app(valarOwner, method(signature), args...)
	a.Accounts = []basics.Address{x.addrs[valarManager], x.addrs[valarStaker], x.addrs[valarPartner]}
	x.receiver(signature, &a)
	a.ForeignApps = []basics.AppIndex{x.child(answers), x.board}
	a.ForeignAssets = []basics.AssetIndex{x.fees, x.gate, x.gold}
	a.Fee.Raw = 20_000
	if signature == adDelete {
		a.OnCompletion = tx.DeleteApplicationOC
	}
	return x.helped(append(before, a)...)
}

var adMethods = []string{adConfig, adDelete, adReady, adDisclose, adTerms, adIncome, adClose, adInit, adLoad, adEnd, adContract, adConfirm, adNoYes, adNoKeys, adSubmit,
	adLimits, adNoPay, adSuspend, adClaim, adExpired, adLeave, adRemove, adSoon, adGas, adAsset}

func TestM1ValarAd(t *testing.T) {
	p := newPilotIn(t, valarTable, "valar-ad", "validatorad", pair{audit(t, valarAd), audit(t, valarClear)})
	template := audit(t, valarDelegator)
	name := func(signature string) string { return signature[:strings.Index(signature, "(")] }
	run := func(what string, body func(x *valarWorld)) {
		p.run(what, func(w *world) { body(newValar(w)) })
	}
	born := func(x *valarWorld, uints, slices uint64) tx.Transaction {
		a := x.create(uints, slices, 0, 0, method(adCreate), x.addrs[valarValidator][:])
		a.ExtraProgramPages = 3
		return a
	}

	p.parallel(func() {
		for _, token := range []bool{false, true} {
			run(fmt.Sprint("life-", token), func(x *valarWorld) {
				ad := newOpenAd(x, template, token)
				a, id := x.addrs, ad.token
				who := a[valarManager][:]
				fund := uint64(1_192_000)
				contract := ad.contract(5605)
				x.keeps(map[string]any{"cnt_del": 1, "del_app_list": append(word(uint64(contract)), make([]byte, 104)...)})
				start := uint64(x.l.Latest())
				keys := slices.Concat(words(start, start+50, 77), bytes.Repeat([]byte{1}, 128), a[valarStaker][:])
				x.says(x.good(ad.ask(contract, adSubmit, a[valarOperator][:], []byte{1}, keys)...), who, valarMessage("Node has been prepared for you to stake."))
				x.keeps(map[string]any{"cnt_del": 1})
				x.good(ad.ask(contract, adConfirm, who, []byte{1})...)
				x.until(start + 10)
				x.says(x.good(ad.ask(contract, adClaim, []byte{1})...), words(18, 2, uint64(id)))
				if id == 0 {
					x.keeps(map[string]any{"total_algo_earned": 4518, "total_algo_fees_generated": 502})
				} else if !bytes.Equal(x.box(x.asaBox(id)), words(4518, 502)) {
					t.Fatal("asset record")
				}
				x.bad(ad.ask(contract, adExpired, []byte{1})...)
				x.good(ad.ask(contract, adSoon, word(50), word(1), []byte{1})...)
				x.until(start + 51)
				x.bad(ad.ask(contract, adLeave, who, []byte{1})...)
				x.says(x.good(ad.ask(contract, adExpired, []byte{1})...), who, valarMessage("Your contract to stake with a node runner has ended."))
				x.keeps(map[string]any{"cnt_del": 0, "del_app_list": make([]byte, 112)})
				x.bad(ad.ask(contract, adClaim, []byte{1})...)
				x.good(ad.ask(contract, adRemove, who, []byte{1})...)
				before := x.account(a[valarValidator]).MicroAlgos.Raw
				if id != 0 {
					x.says(x.good(ad.ask(contract, adIncome, a[valarValidator][:], word(uint64(id)))...), word(4590))
					x.good(ad.ask(contract, adClose, a[valarValidator][:], word(uint64(id)))...)
				}
				r := x.good(ad.ask(contract, adIncome, a[valarValidator][:], word(0))...)
				if len(r.Txns) == 0 || x.account(a[valarValidator]).MicroAlgos.Raw <= before {
					t.Fatal("income", fund)
				}
				end := ad.ask(contract, adDelete, a[valarValidator][:])
				end[len(end)-1].OnCompletion = tx.DeleteApplicationOC
				x.good(end...)
				if account := x.account(x.id.Address()); account.MicroAlgos.Raw != 0 || account.TotalBoxes != 0 {
					t.Fatal("left")
				}
			})
		}

		run("schema", func(x *valarWorld) {
			for n := range uint64(6) {
				x.runAt(0, "uints", born(x, n, 11))
			}
			for n := range uint64(11) {
				x.runAt(0, "slices", born(x, 6, n))
			}
			for _, size := range []int{0, 31, 33, 118, 119, 120, 400} {
				a := born(x, 6, 11)
				a.ApplicationArgs[1] = make([]byte, size)
				x.runAt(0, "owner", a, x.send(valarOwner, valarOwner, 1<<62))
			}
			for _, sel := range []string{"", "deadbeef", method(adCreate), method(adDelete)} {
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.DeleteApplicationOC} {
					a := x.create(6, 11, 0, 0, sel)
					a.ExtraProgramPages, a.OnCompletion = 3, oc
					x.runAt(0, "none", a)
				}
			}
		})

		for _, signature := range adMethods {
			run("forms-"+name(signature), func(x *valarWorld) {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					answers := x.answers(token)
					fresh := func() []tx.Transaction {
						state := x.offer(signature, token, answers)
						x.show(signature, state)
						return x.visit(signature, state, answers)
					}
					x.good(fresh()...)
					x.mangle(fresh)
					x.wide(fresh)
					call := fresh()
					x.bad(x.app(valarOwner, method(adCreate), x.addrs[0][:]))
					x.tries(born(x, 6, 11), call[len(call)-1])
					for n := range call[0].Boxes {
						call := fresh()
						call[0].Boxes = slices.Delete(slices.Clone(call[0].Boxes), n, n+1)
						x.step(call...)
					}
					x.without(fresh)
					for fee := range uint64(8) {
						call := fresh()
						call[len(call)-1].Fee.Raw = 1000 * (fee + 1)
						x.step(call...)
					}
					for from := range valarPoor + 1 {
						call := fresh()
						if from != valarOwner {
							call[len(call)-1].Sender = x.addrs[from]
							x.step(call...)
						}
					}
					for _, now := range []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 0xff} {
						state := changed(x.offer(signature, token, answers), map[string]any{"state": []byte{now}})
						x.show(signature, state)
						x.step(x.visit(signature, state, answers)...)
					}
					// The program of another contract and none at all.
					for i := range call[len(call)-1].ForeignApps {
						call := fresh()
						last := &call[len(call)-1]
						for at := range last.ApplicationArgs {
							if len(last.ApplicationArgs[at]) == 1 && last.ApplicationArgs[at][0] == 1 {
								last.ApplicationArgs = slices.Clone(last.ApplicationArgs)
								last.ApplicationArgs[at] = []byte{byte(2 * i)}
							}
						}
						x.step(call...)
					}
				}
			})
			run("stored-"+name(signature), func(x *valarWorld) {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					answers := x.answers(token)
					try := func(change map[string]any) {
						state := changed(x.offer(signature, token, answers), change)
						x.show(signature, state)
						x.step(x.visit(signature, state, answers)...)
					}
					base := x.offer(signature, token, answers)
					for _, k := range slices.Sorted(maps.Keys(base)) {
						try(map[string]any{k: nil})
						if b, ok := base[k].([]byte); ok {
							for _, v := range [][]byte{{}, b[:len(b)-1], append(slices.Clone(b), 1), make([]byte, len(b))} {
								try(map[string]any{k: v})
							}
							continue
						}
						for _, n := range []uint64{0, 1, 2, 3, 4, 14, 15, ^uint64(0)} {
							try(map[string]any{k: n})
						}
					}
				}
			})
		}

		// What a contract answers, with other lengths, numbers and assets.
		for _, signature := range slices.Sorted(maps.Keys(ofChild)) {
			run("answers-"+name(signature), func(x *valarWorld) {
				usual := x.answers(x.fees)[ofChild[signature]]
				var list []string
				for size := range len(usual) + 1 {
					if size < 6 || size%8 == 4 || size%8 == 5 || size > len(usual)-3 {
						list = append(list, usual[:size])
					}
				}
				list = append(list, "!", "none", usual+"more", "\x15\x1f\x7c\x76"+usual[min(4, len(usual)):], usual+strings.Repeat("x", 1024-len(usual)))
				if len(usual) > 28 {
					at := 4
					if signature == adLimits {
						at = 5
					}
					for _, paid := range [][]byte{words(1, 2, 0), words(^uint64(0), 0, 0), words(0, ^uint64(0), 0), words(1, 2, uint64(x.gold)), words(1, 2, uint64(x.gate)), words(^uint64(0), 0, uint64(x.fees)),
						words(0, ^uint64(0), uint64(x.fees)), words(^uint64(0), ^uint64(0), uint64(x.fees)), words(^uint64(0)-1000, ^uint64(0)-100, uint64(x.fees)), words(^uint64(0)-500, ^uint64(0)-50, 0)} {
						list = append(list, usual[:at]+string(paid)+usual[at+24:])
					}
				}
				if signature == adLimits {
					for _, flag := range []string{"\x80", "\x7f", "\x40", "\xff", "\x01"} {
						list = append(list, ok4+flag+usual[5:])
					}
				}
				for _, v := range list {
					answers := x.answers(x.fees)
					if answers[ofChild[signature]] = v; v == "none" {
						answers[ofChild[signature]] = ""
					}
					state := x.offer(signature, x.fees, answers)
					x.show(signature, state)
					x.step(x.visit(signature, state, answers)...)
				}
			})
		}

		run("config", func(x *valarWorld) {
			answers := x.answers(0)
			for _, live := range [][]byte{{0}, {0x7f}, {0x80}, {0xff}, {0x80, 1}} {
				for _, most := range []uint64{0, 1, 14, 15, ^uint64(0)} {
					state := x.offer(adConfig, 0, answers)
					x.show(adConfig, state)
					call := x.visit(adConfig, state, answers)
					last := &call[1]
					last.ApplicationArgs[3], last.ApplicationArgs[4] = live, word(most)
					x.step(call...)
					call = x.visit(adReady, state, answers)
					call[1].ApplicationArgs[1], call[1].ApplicationArgs[2] = x.addrs[valarPoor][:], live
					x.step(call...)
				}
			}
			for _, size := range []int{31, 116, 117, 118, 127, 128, 300} { // names have one to 11 bytes
				state := x.offer(adConfig, 0, answers)
				x.show(adConfig, state)
				call := x.visit(adConfig, state, answers)
				call[1].ApplicationArgs[2] = make([]byte, size)
				x.step(call...)
				call = x.visit(adDisclose, state, answers)
				call[1].ApplicationArgs[2] = make([]byte, size)
				x.step(call...)
			}
		})

		run("terms", func(x *valarWorld) {
			answers := x.answers(0)
			try := func(change func(a *tx.Transaction), amount uint64) {
				state := x.offer(adTerms, 0, answers)
				x.show(adTerms, state)
				call := x.visit(adTerms, state, answers)
				change(&call[2])
				call[1].Amount.Raw = amount
				x.step(call...)
			}
			const all = 113_700
			for i := 2; i <= 7; i++ {
				for _, size := range []int{0, 8, 15, 16, 23, 24, 32, 39, 40, 41, 100, 118, 119, 120, 126, 127, 128, 200} {
					try(func(a *tx.Transaction) {
						a.ApplicationArgs[i] = append(slices.Clone(a.ApplicationArgs[i]), make([]byte, 200)...)[:size]
					}, all)
				}
			}
			for _, times := range [][]uint64{{0, 0, 0, 0}, {0, 0, 1, 1}, {0, 0, 1, 0}, {5, 6, 11, 90}, {5, 6, 12, 12}, {5, 6, 12, 11}, {1 << 63, 1 << 63, 5, 90}, {^uint64(0), 0, ^uint64(0), ^uint64(0)}, {^uint64(0) - 1, 0, ^uint64(0), ^uint64(0)}} {
				try(func(a *tx.Transaction) { a.ApplicationArgs[3] = words(append(slices.Clone(times), 1<<40)...) }, all)
			}
			for _, last := range []uint64{0, 1, 2, 3, 4} {
				try(func(a *tx.Transaction) { a.ApplicationArgs[3] = words(5, 6, 12, 90, x.round-2+last) }, all)
			}
			for _, gratis := range []uint64{0, 999_999, 1_000_000, 1_000_001, ^uint64(0)} {
				try(func(a *tx.Transaction) { a.ApplicationArgs[5] = words(5, gratis) }, all)
			}
			for _, amount := range []uint64{0, all - 1, all + 1} {
				try(func(a *tx.Transaction) {}, amount)
			}
			for _, id := range []uint64{0, uint64(x.fees), uint64(x.gold), 1, 1 << 40} { // 1 is no asset
				for _, amount := range []uint64{0, all} {
					try(func(a *tx.Transaction) { a.ApplicationArgs[4] = words(1, 2, 3, 4, id) }, amount)
				}
			}
			for _, change := range []func(a *tx.Transaction){func(a *tx.Transaction) { a.Receiver = x.addrs[0] }, func(a *tx.Transaction) { *a = x.transfer(valarManager, x.id.Address(), x.fees, 0) }} {
				state := x.offer(adTerms, 0, answers)
				x.show(adTerms, state)
				call := x.visit(adTerms, state, answers)
				change(&call[1])
				x.step(call...)
			}
			for _, signature := range []string{adTerms, adInit, adContract} { // no payment at all
				state := x.offer(signature, 0, answers)
				x.show(signature, state)
				call := x.visit(signature, state, answers)
				x.bad(call[len(call)-1])
				x.bad(call[0], call[len(call)-1])
			}
		})

		run("template", func(x *valarWorld) {
			answers := x.answers(0)
			for _, size := range []uint64{0, 1, 2999, 3000, 3001, 8192, 10_000, 32_768, 32_769, 1 << 60} {
				for _, stored := range []bool{false, true} {
					state := x.offer(adInit, 0, answers)
					if stored {
						x.stored["d"] = make([]byte, 3000)
					}
					x.show(adInit, state)
					call := x.visit(adInit, state, answers)
					call[2].ApplicationArgs[2] = word(size)
					call[1].Amount.Raw = 2_500 + 400*min(size+1, 40_000)
					x.step(call...)
					state = x.offer(adInit, 0, answers)
					x.show(adInit, state)
					call = x.visit(adInit, state, answers)
					call[1].Amount.Raw--
					x.step(call...)
				}
			}
			state := x.offer(adInit, 0, answers)
			x.show(adInit, state)
			call := x.visit(adInit, state, answers)
			call[1].Receiver = x.addrs[0]
			x.step(call...)
			for _, at := range []uint64{0, 1, 100, 199, 200, 201, 300, ^uint64(0)} {
				for _, data := range [][]byte{{}, {0}, {0, 0}, {1, 2, 3}, make([]byte, 102), make([]byte, 302)} {
					state := x.offer(adLoad, 0, answers)
					x.stored["d"] = make([]byte, 300)
					x.show(adLoad, state)
					call := x.visit(adLoad, state, answers)
					call[1].ApplicationArgs[2], call[1].ApplicationArgs[3] = word(at), data
					x.step(call...)
				}
			}
		})

		// Terms of a new contract, with an original contract behind the ad.
		run("contracts", func(x *valarWorld) {
			good := x.answers(0)
			try := func(state map[string]any, change func(group []tx.Transaction)) {
				x.show(adContract, state)
				call := x.visit(adContract, state, good)
				change(call)
				x.step(call...)
			}
			arg := func(i int, v []byte) func([]tx.Transaction) {
				return func(g []tx.Transaction) { g[3].ApplicationArgs[i] = v }
			}
			state := func() map[string]any { return x.offer(adContract, 0, good) }
			for _, n := range []uint64{0, 29, 30, 999, 1000, 1001, ^uint64(0)} {
				try(state(), arg(3, word(n)))
			}
			for _, last := range []uint64{49, 50, 51} {
				try(changed(state(), map[string]any{"T": words(15, 10, 30, 1000, x.round+last)}), func([]tx.Transaction) {})
			}
			try(changed(state(), map[string]any{"T": words(15, 10, 30, ^uint64(0), ^uint64(0))}), arg(3, word(^uint64(0))))
			for _, n := range []uint64{0, 999_999, 1e6, 990_099_009_900, 990_099_009_901, 1e12 - 1, 1e12, 1e12 + 1, ^uint64(0)} {
				try(state(), arg(4, word(n)))
				try(changed(state(), map[string]any{"S": words(^uint64(0), 0)}), arg(4, word(n)))
				try(changed(state(), map[string]any{"S": words(^uint64(0), 1_000_000)}), arg(4, word(n)))
				try(changed(state(), map[string]any{"S": words(^uint64(0), 2_000_000)}), arg(4, word(n)))
				try(changed(state(), map[string]any{"P": words(1, 5, ^uint64(0), 7, 0)}), arg(4, word(n)))
				try(changed(state(), map[string]any{"P": words(1, 5, ^uint64(0), 7, 0), "S": words(^uint64(0), 0)}), arg(4, word(n)))
			}
			for _, part := range []uint64{0, 1, 999_999, 1_000_000, 1_000_001, ^uint64(0)} {
				for _, fee := range []uint64{0, 1, 1 << 63, ^uint64(0)} {
					prices := map[string]any{"P": words(1, fee, 0, fee, 0)}
					try(changed(state(), prices), arg(6, words(part, 0)))
					try(changed(state(), prices), arg(6, words(0, part)))
				}
			}
			for _, partner := range [][]byte{make([]byte, 32), {}, make([]byte, 31), make([]byte, 100), make([]byte, 1960)} {
				for _, short := range []int{0, 7, 8, 15, 16} {
					try(state(), func(g []tx.Transaction) {
						g[3].ApplicationArgs[5], g[3].ApplicationArgs[6] = partner, make([]byte, short)
					})
				}
			}
			for _, size := range []int{4032, 4040, 4048, 4056, 4064, 4072} { // too long together with the other terms
				try(state(), func(g []tx.Transaction) { g[3].ApplicationArgs[5], g[3].Fee.Raw = make([]byte, size), 2_000_000 })
			}
			for size := 0; size <= 40; size += 8 {
				for _, k := range []string{"T", "P", "S", "G", "W"} {
					if b := state()[k].([]byte); size <= len(b) {
						try(changed(state(), map[string]any{k: b[:size]}), func([]tx.Transaction) {})
					}
				}
			}
			for _, amount := range []uint64{0, 1_191_999, 1_192_001} {
				try(state(), func(g []tx.Transaction) { g[1].Amount.Raw = amount })
				try(state(), func(g []tx.Transaction) { g[2].Amount.Raw = amount })
			}
			try(state(), func(g []tx.Transaction) { g[1].Receiver = x.addrs[0] })
			try(state(), func(g []tx.Transaction) { g[2].Receiver = x.addrs[0] })
			try(state(), func(g []tx.Transaction) { g[1] = x.transfer(valarManager, x.id.Address(), x.fees, 1) })
			try(state(), func(g []tx.Transaction) { g[2] = x.transfer(valarManager, x.id.Address(), x.fees, 1) })
			try(state(), func(g []tx.Transaction) { g[2] = x.transfer(valarManager, x.addrs[valarManager], x.fees, 1) })
			try(state(), func(g []tx.Transaction) { g[2] = x.online(valarManager, 1000) })
			try(state(), func(g []tx.Transaction) { g[2] = x.app(valarOwner, method(adGas)) })
			try(state(), func(g []tx.Transaction) { g[2].CloseRemainderTo = x.addrs[0] })
			for _, full := range [][]byte{bytes.Repeat(word(5), 14), bytes.Repeat(word(5), 13), append(bytes.Repeat(word(5), 13), make([]byte, 8)...), make([]byte, 112), {}} {
				for _, n := range []uint64{0, 13, 14} {
					try(changed(state(), map[string]any{"del_app_list": full, "cnt_del": n, "cnt_del_max": 13}), func([]tx.Transaction) {})
				}
			}
			// Other programs in the box.
			for _, size := range []int{0, 1, 4096, 4097, 8192, 8193, 9000} {
				s := state()
				x.stored["d"] = append(slices.Clone(x.stored["d"]), make([]byte, 9000)...)[:size]
				try(s, func([]tx.Transaction) {})
			}
			for _, answer := range []string{"", "no", ok4, ok4 + "\x05", ok4 + string(word(0)), ok4 + string(word(uint64(x.board))), ok4 + string(word(1<<40)), ok4 + "123456789", "abcd12345678", "!"} {
				for _, at := range []string{delCreate, delSetup, delPay} {
					answers := x.answers(0)
					answers[at] = answer
					s := x.offer(adContract, 0, answers)
					try(s, func([]tx.Transaction) {})
				}
			}
			answers := x.answers(0) // an ID without an application
			answers[delCreate] = ok4 + string(word(1<<40))
			try(x.offer(adContract, 0, answers), func(g []tx.Transaction) { g[3].ForeignApps[1] = 1 << 40 })
			s := state()
			delete(x.stored, "d")
			try(s, func([]tx.Transaction) {})
			x.fund = 0
		})

		run("poor", func(x *valarWorld) { // without any algo, or without the asset
			answers := x.answers(0)
			for _, signature := range adMethods {
				state := x.offer(signature, 0, answers)
				x.stored, x.fund = nil, 0
				x.place(state)
				x.step(x.visit(signature, state, answers)...)
				state = x.offer(signature, x.fees, x.answers(x.fees))
				x.fund = 50_000_000
				x.place(state)
				x.step(x.visit(signature, state, x.answers(x.fees))...)
				x.show("", x.offer(signature, 0, answers))
				x.must("setup.frozen", x.freeze(x.id.Address(), x.fees, true))
				x.step(x.visit(signature, state, x.answers(x.fees))...)
			}
			for _, signature := range []string{adTerms, adInit, adContract} { // payments of nothing
				state := x.offer(signature, 0, answers)
				x.stored, x.fund = nil, 0
				x.place(state)
				call := x.visit(signature, state, answers)
				for i := 1; i < len(call)-1; i++ {
					call[i].Amount.Raw = 0
				}
				x.step(call...)
			}
			state := x.offer(adDelete, 0, answers)
			delete(x.stored, "d")
			x.fund = 100_000
			x.place(state)
			x.step(x.visit(adDelete, state, answers)...)
			for _, spare := range []uint64{1, 100_000} { // ad_delete wants nothing to be left
				state := x.offer(adDelete, 0, answers)
				x.show(adDelete, state)
				x.must("setup.spare", x.pay(valarOwner, spare))
				x.step(x.visit(adDelete, state, answers)...)
			}
			for _, who := range [][]byte{x.addrs[valarPoor][:], make([]byte, 31), {}} {
				for _, signature := range []string{adIncome, adClose, adDelete} {
					for _, token := range []basics.AssetIndex{0, x.fees} {
						state := changed(x.offer(signature, token, answers), map[string]any{"val_owner": who})
						x.show(signature, state)
						x.step(x.visit(signature, state, answers)...)
					}
				}
			}
			for _, id := range []uint64{0, uint64(x.gold), 1, 1 << 40} {
				for _, signature := range []string{adIncome, adClose, adAsset} {
					state := x.offer(signature, 0, answers)
					if signature == adClose {
						x.stored["asa_"+string(word(id))] = words(1, 2)
					}
					x.show(signature, state)
					call := x.visit(signature, state, answers)
					last := &call[len(call)-1]
					last.ApplicationArgs = slices.Clone(last.ApplicationArgs)
					last.ApplicationArgs[len(last.ApplicationArgs)-1] = word(id)
					call[0].Boxes[4].Name = []byte("asa_" + string(word(id)))
					x.step(call...)
				}
			}
		})

		for seed := range uint64(8) {
			run(fmt.Sprint("random-", seed), func(x *valarWorld) { adRandom(x, seed, template) })
		}
	})
	p.done()
}

// openAd is an ad that takes contracts, with a real program for them.
type openAd struct {
	*valarWorld
	token basics.AssetIndex
}

// newOpenAd takes an ad through all steps up to its first contract.
func newOpenAd(x *valarWorld, template []byte, token bool) *openAd {
	x.t.Helper()
	ad, owner := &openAd{valarWorld: x}, x.addrs[valarValidator][:]
	if token {
		ad.token = x.fees
	}
	a := x.create(6, 11, 0, 0, method(adCreate), owner)
	a.ExtraProgramPages = 3
	x.runAt(0, "create", a)
	x.boxes = []string{"d", x.asaBox(x.fees), x.asaBox(x.gate), x.asaBox(x.gold)}
	x.good(x.pay(valarOwner, 100_000))
	x.keeps(map[string]any{"state": []byte{1}, "val_owner": owner, "noticeboard_app_id": 0, "del_app_list": make([]byte, 112), "V": make([]byte, 120)})
	x.good(x.helped(x.pay(valarValidator, 2_500+400*uint64(1+len(template))), x.app(valarOwner, method(adInit), owner, word(uint64(len(template)))))...)
	for at := 0; at < len(template); at += 1024 {
		x.good(x.helped(x.app(valarOwner, method(adLoad), owner, word(uint64(at)), text(string(template[at:min(at+1024, len(template))]))))...)
	}
	x.good(x.app(valarOwner, method(adEnd), owner))
	if !bytes.Equal(x.box("d"), template) {
		x.t.Fatal("template")
	}
	mbr := uint64(0)
	if token {
		mbr = 113_700
	}
	set := x.app(valarOwner, method(adTerms), owner, bytes.Repeat([]byte{9}, 32), words(15, 10, 30, 1000, 100_000), words(100_000, 2000, 0, 5000, uint64(ad.token)), words(1<<60, 10_000), x.balances()[24:], words(2, 5))
	set.ForeignAssets, set.Fee.Raw = []basics.AssetIndex{x.fees}, 2000
	x.good(x.helped(x.pay(valarValidator, mbr), set)...)
	x.keeps(map[string]any{"state": []byte{4}, "cnt_asa": map[bool]int{true: 1}[token]})
	x.good(x.app(valarOwner, method(adConfig), owner, x.addrs[valarOperator][:], []byte{0x80}, word(14)))
	x.good(x.app(valarOwner, method(adReady), x.addrs[valarOperator][:], []byte{0x80}))
	x.keeps(map[string]any{"state": []byte{5}, "cnt_del_max": 14})
	return ad
}

// ask names what a real contract needs and has room for its costs.
func (ad *openAd) ask(contract basics.AppIndex, signature string, args ...[]byte) []tx.Transaction {
	x := ad.valarWorld
	a := x.app(valarOwner, method(signature), args...)
	a.Accounts = []basics.Address{x.addrs[valarManager], x.addrs[valarStaker], x.addrs[valarPartner]}
	x.receiver(signature, &a)
	a.ForeignApps, a.Fee.Raw = []basics.AppIndex{contract}, 20_000
	a.ForeignAssets = []basics.AssetIndex{x.fees, x.gate, x.gold}
	return x.helped(a)
}

// offered is the group for a new contract over 50 rounds.
func (ad *openAd) offered(fee uint64) []tx.Transaction {
	x := ad.valarWorld
	call := ad.ask(x.board, adContract, x.addrs[valarManager][:], x.addrs[valarStaker][:], word(50), word(1<<59), x.addrs[valarPartner][:], words(100_000, 50_000))[1]
	fees := x.pay(valarManager, fee)
	if ad.token != 0 {
		fees = x.transfer(valarManager, x.id.Address(), ad.token, fee)
	}
	return x.helped(x.pay(valarManager, 1_192_000), fees, call)
}

// contract makes one and returns its ID.
func (ad *openAd) contract(fee uint64) basics.AppIndex {
	x := ad.valarWorld
	x.t.Helper()
	r := x.good(ad.offered(fee)...)
	created := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns[0].ApplicationID
	x.says(r, word(uint64(created)))
	x.addrs = append(x.addrs, created.Address())
	return created
}

// adRandom runs several contracts of one ad at the same time.
func adRandom(x *valarWorld, seed uint64, template []byte) {
	r := rand.New(rand.NewPCG(seed, 850))
	pick := func(n ...uint64) uint64 { return n[r.IntN(len(n))] }
	ad := newOpenAd(x, template, seed%2 == 1)
	who, one := x.addrs[valarManager][:], []byte{1}
	var contracts []basics.AppIndex
	begun := map[basics.AppIndex]uint64{}
	passed := map[string]int{}
	for range 150 {
		if len(contracts) == 0 || r.IntN(6) == 0 {
			call := ad.offered(5605 + pick(0, 0, 0, 0, 1))
			last := &call[3]
			if r.IntN(6) == 0 {
				last.ApplicationArgs[3] = word(pick(29, 30, 1001))
			}
			g := x.run(fmt.Sprintf("%04d", len(x.records)), call...)
			if g.FailureMessage == "" {
				created := g.Txns[3].Txn.EvalDelta.InnerTxns[0].ApplicationID
				x.addrs = append(x.addrs, created.Address())
				contracts = append(contracts, created)
				begun[created] = uint64(x.l.Latest())
				passed[adContract]++
			}
			continue
		}
		contract := contracts[r.IntN(len(contracts))]
		if r.IntN(3) > 0 {
			contract = contracts[len(contracts)-1]
		}
		keys := slices.Concat(words(begun[contract], begun[contract]+50, 77), bytes.Repeat([]byte{1}, 128), x.addrs[valarStaker][:])
		signature := []string{adSubmit, adSubmit, adConfirm, adConfirm, adClaim, adLimits, adNoYes, adNoKeys, adNoPay, adSuspend, adExpired, adLeave, adRemove, adSoon, adIncome, adConfig, adReady}[r.IntN(17)]
		var args [][]byte
		switch signature {
		case adSubmit:
			args = [][]byte{x.addrs[valarOperator][:], one, keys}
		case adConfirm, adLeave, adRemove:
			args = [][]byte{who, one}
		case adSoon:
			args = [][]byte{word(pick(0, 10, 60)), word(pick(1, 10)), one}
		case adIncome:
			args = [][]byte{x.addrs[valarValidator][:], word(pick(0, uint64(ad.token)))}
		case adConfig:
			args = [][]byte{x.addrs[valarValidator][:], x.addrs[valarOperator][:], {0x80}, word(pick(3, 14))}
		case adReady:
			args = [][]byte{x.addrs[valarOperator][:], {byte(pick(0, 0x80, 0x80, 0x80))}}
		default:
			args = [][]byte{one}
		}
		switch r.IntN(12) {
		case 0:
			x.step(x.transfer(valarStaker, x.addrs[valarOwner], x.gate, pick(0, 1)))
		case 1:
			x.step(x.transfer(valarOwner, x.addrs[valarStaker], x.gate, pick(1, 5)))
		case 2:
			x.step(x.freeze([]basics.Address{x.id.Address(), contract.Address(), x.addrs[valarPartner]}[r.IntN(3)], x.fees, r.IntN(2) == 0))
		}
		if x.step(ad.ask(contract, signature, args...)...) {
			passed[signature]++
			if signature == adConfig {
				x.step(x.app(valarOwner, method(adReady), x.addrs[valarOperator][:], []byte{0x80}))
			}
			if signature == adRemove {
				contracts = slices.DeleteFunc(contracts, func(id basics.AppIndex) bool { return id == contract })
			}
		}
	}
	if len(passed) < 6 {
		x.t.Fatal("too few methods", passed)
	}
}
