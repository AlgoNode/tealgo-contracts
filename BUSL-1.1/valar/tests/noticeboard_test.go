//go:build goavm_m0

// SPDX-License-Identifier: BUSL-1.1
// Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
// Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
// the file ../LICENSE. Non-production use only. On 2029-01-15 at
// the latest it changes to the GNU General Public License v2.0 or later.
// Source: projects/valar-smart-contracts/smart_contracts/noticeboard, github.com/ValarStaking/valar
// at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.

package logic

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/config"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	boardDeploy   = "noticeboard_deploy(uint64)uint64"
	boardSuspend  = "noticeboard_suspend()void"
	boardMigrate  = "noticeboard_migrate(uint64)void"
	boardSet      = "noticeboard_set(account,account,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64),(uint64,uint64,uint64))void"
	boardKeys     = "noticeboard_key_reg((uint64,uint64,uint64,byte[32],byte[32],byte[64],address),pay)void"
	boardJoin     = "noticeboard_optin_asa(asset,pay)void"
	boardToken    = "noticeboard_config_asset(uint64,(bool,uint64,uint64,uint64),pay)void"
	boardIncome   = "noticeboard_income(uint64)void"
	boardInit     = "template_load_init(byte,uint64)void"
	boardLoad     = "template_load_data(byte,uint64,byte[])void"
	boardPartner  = "partner_config(address,(uint64,uint64),bool,pay)void"
	boardGas      = "gas()void"
	boardJoinUser = "user_create(byte[4],pay)void"
	boardDropUser = "user_delete()void"
	boardCreate   = "ad_create(uint64,pay)uint64"
	boardConfig   = "ad_config(application,uint64,address,bool,uint64)void"
	boardDelete   = "ad_delete(application,uint64)void"
	boardReady    = "ad_ready(address,application,uint64,bool)void"
	boardDisclose = "ad_self_disclose(application,uint64,(byte[30],byte[60],byte[2],uint64,byte[20]))void"
	boardTerms    = "ad_terms(application,uint64,byte[32],(uint64,uint64,uint64,uint64,uint64),(uint64,uint64,uint64,uint64,uint64),(uint64,uint64),((uint64,uint64)[2]),(uint64,uint64),uint64,pay)void"
	boardEarned   = "ad_income(application,uint64,uint64)uint64"
	boardClose    = "ad_asa_close(application,uint64,uint64)void"
	boardContract = "contract_create(address,uint64,uint64,address,application,uint64,uint64,byte[32],address,pay,txn)uint64"
	boardConfirm  = "keys_confirm(application,uint64,address,application,uint64)void"
	boardNoYes    = "keys_not_confirmed(address,application,uint64,address,application,uint64)void"
	boardNoKeys   = "keys_not_submitted(address,application,uint64,address,application,uint64)void"
	boardSubmit   = "keys_submit(address,application,uint64,address,application,uint64,(uint64,uint64,uint64,byte[32],byte[32],byte[64],address))void"
	boardLimits   = "breach_limits(address,application,uint64,address,application,uint64)void"
	boardNoPay    = "breach_pay(address,application,uint64,address,application,uint64)void"
	boardSuspends = "breach_suspended(address,application,uint64,address,application,uint64)void"
	boardClaim    = "contract_claim(address,application,uint64,address,application,uint64)(uint64,uint64,uint64)"
	boardExpired  = "contract_expired(address,application,uint64,address,application,uint64)void"
	boardLeave    = "contract_withdraw(application,uint64,address,application,uint64)void"
	boardRemove   = "contract_delete(application,uint64,address,application,uint64)(uint64,uint64)"
	boardSoon     = "contract_report_expiry_soon(address,application,uint64,address,application,uint64)void"
	boardAsset    = "get_noticeboard_asset(uint64)(bool,uint64,uint64,uint64)"
	boardUser     = "get_noticeboard_user(address)(byte[4],byte[8],address,address,uint64[110],uint64)"
)

// The managers of the platform.
const valarLeader, valarTreasurer = valarPartner, valarStaker

// ofAd is the method of the ad behind each method of the noticeboard.
var ofAd = map[string]string{boardCreate: adCreate, boardConfig: adConfig, boardDelete: adDelete, boardReady: adReady, boardDisclose: adDisclose, boardTerms: adTerms,
	boardEarned: adIncome, boardClose: adClose, boardContract: adContract, boardConfirm: adConfirm, boardNoYes: adNoYes, boardNoKeys: adNoKeys, boardSubmit: adSubmit,
	boardLimits: adLimits, boardNoPay: adNoPay, boardSuspends: adSuspend, boardClaim: adClaim, boardExpired: adExpired, boardLeave: adLeave, boardRemove: adRemove, boardSoon: adSoon}

// adAnswers are what an ad returns when all is well.
func (x *valarWorld) adAnswers() map[string]string {
	note := string(x.addrs[valarStaker][:]) + strings.Repeat("n", 100)
	paid := string(words(90, 10, uint64(x.fees)))
	return map[string]string{"": setGlobal("state", "byte 0x05") + setGlobal("tc_sha256", tealBytes(bytes.Repeat([]byte{9}, 32))),
		"join": "+", adCreate: "@", adConfig: "", adDelete: "", adReady: "", adDisclose: "", adTerms: "", adInit: "", adLoad: "", adEnd: "", adIncome: ok4 + string(word(77)), adClose: "",
		adContract: ok4 + string(word(4242)), adConfirm: "", adNoYes: ok4 + note, adNoKeys: ok4 + note, adSubmit: ok4 + note, adLimits: ok4 + "\x00" + paid + note,
		adNoPay: ok4 + note, adSuspend: ok4 + paid + note, adClaim: ok4 + paid, adExpired: ok4 + note, adLeave: "", adRemove: ok4 + string(words(5, 0)), adSoon: ok4 + note}
}

// The places of the ad and the contract in the lists of their users.
const adPlace, contractPlace = 3, 5

func member(role string, before, after []byte, apps map[int]basics.AppIndex) []byte {
	b := slices.Concat([]byte(role+"dll__"+role[:3]), before, after, make([]byte, 888))
	for at, id := range apps {
		b = spliced(b, 76+8*at, uint64(id))
	}
	return spliced(b, 956, uint64(len(apps)))
}

// platform is a stored noticeboard that the method accepts in the next call.
// Its ad and its contract are applications with fixed answers.
func (x *valarWorld) platform(signature string, token basics.AssetIndex, answers map[string]string) map[string]any {
	x.renew()
	a := x.addrs
	ad, contract, none := x.child(answers), x.board, make([]byte, 32)
	state := map[string]any{
		"pla_manager": a[valarLeader][:], "asset_config_manager": a[valarTreasurer][:], "tc_sha256": bytes.Repeat([]byte{9}, 32), "noticeboard_fees": words(50_000, 1000, 2000, 3000, 4000),
		"noticeboard_terms_timing": words(10, 5000, 40, 10), "noticeboard_terms_node": words(1<<60, 1000, 12), "state": []byte{2}, "app_id_old": 0, "app_id_new": 0,
		"dll__val": slices.Concat(word(2), a[valarValidator][:], a[valarPoor][:]), "dll__del": slices.Concat(word(1), a[valarManager][:], a[valarManager][:]),
	}
	x.stored = map[string][]byte{
		"v": valarFake(x, 11, answers), "d": bytes.Repeat([]byte("contract"), 300),
		"asset_" + string(word(0)):              append([]byte{0x80}, words(1000, 10, 100)...),
		"asset_" + string(word(uint64(x.fees))): append([]byte{0x80}, words(1000, 10, 100)...),
		"partner_" + string(a[valarPartner][:]): words(20_000, 30_000),
		string(a[valarValidator][:]):            member("val_", none, a[valarPoor][:], map[int]basics.AppIndex{adPlace: ad, 9: 5}),
		string(a[valarPoor][:]):                 member("val_", a[valarValidator][:], none, nil),
		string(a[valarManager][:]):              member("del_", none, none, map[int]basics.AppIndex{contractPlace: contract, 7: 6}),
	}
	switch signature {
	case boardMigrate:
		state["state"] = []byte{3}
	case boardInit, boardLoad:
		state["state"] = []byte{1}
		if signature == boardInit {
			delete(x.stored, "v")
		}
	case boardToken:
		if token != 0 {
			delete(x.stored, "asset_"+string(word(uint64(token))))
		}
	case boardPartner:
		delete(x.stored, "partner_"+string(a[valarPartner][:]))
	case boardContract:
		x.stored[string(a[valarManager][:])] = member("del_", none, none, map[int]basics.AppIndex{7: 6})
	case boardCreate:
		x.stored[string(a[valarValidator][:])] = member("val_", none, a[valarPoor][:], map[int]basics.AppIndex{9: 5})
	case boardDropUser:
		x.stored[string(a[valarValidator][:])] = member("val_", none, a[valarPoor][:], nil)
	}
	return state
}

// found places a noticeboard.
func (x *valarWorld) found(state map[string]any) {
	x.t.Helper()
	x.place(state, x.fees)
	x.boxes = x.names()
}

func (x *valarWorld) names() []string {
	a := x.addrs
	return []string{"v", "d", "asset_" + string(word(0)), "asset_" + string(word(uint64(x.fees))), "partner_" + string(a[valarPartner][:]), string(a[valarValidator][:]),
		string(a[valarPoor][:]), string(a[valarManager][:]), string(a[valarIdle][:]), "asset_" + string(word(uint64(x.gate)))}
}

// opened puts two calls in front that name the boxes.
func (x *valarWorld) opened(group ...tx.Transaction) []tx.Transaction {
	first, second := x.app(valarOwner, method(boardGas)), x.app(valarOwner, method(boardGas))
	for _, name := range x.names() {
		if len(first.Boxes) < 8 {
			first.Boxes = append(first.Boxes, tx.BoxRef{Name: []byte(name)})
		} else {
			second.Boxes = append(second.Boxes, tx.BoxRef{Name: []byte(name)})
		}
	}
	for len(second.Boxes) < 8 {
		second.Boxes = append(second.Boxes, tx.BoxRef{})
	}
	return append([]tx.Transaction{first, second}, group...)
}

// on is a call of the noticeboard with all that the method can use.
func (x *valarWorld) on(sender int, signature string, ad, contract basics.AppIndex, args ...[]byte) tx.Transaction {
	a := x.app(sender, method(signature), args...)
	a.Accounts = []basics.Address{x.addrs[valarStaker], x.addrs[valarPartner], x.addrs[valarManager]}
	a.ForeignApps = []basics.AppIndex{ad, contract}
	a.ForeignAssets = []basics.AssetIndex{x.fees, x.gate, x.gold}
	a.Fee.Raw = 30_000
	return a
}

// notice is the call of a method of the noticeboard after its payments.
func (x *valarWorld) notice(signature string, token basics.AssetIndex, answers map[string]string) []tx.Transaction {
	a, one, two := x.addrs, []byte{1}, []byte{2}
	ad, contract := x.child(answers), x.board
	hash := bytes.Repeat([]byte{9}, 32)
	owner, who := a[valarValidator][:], a[valarManager][:]
	call := func(sender int, args ...[]byte) []tx.Transaction {
		return x.opened(x.on(sender, signature, ad, contract, args...))
	}
	paying := func(from int, amount uint64, sender int, args ...[]byte) []tx.Transaction {
		return x.opened(x.pay(from, amount), x.on(sender, signature, ad, contract, args...))
	}
	at, place := word(adPlace), word(contractPlace)
	switch signature {
	case boardSuspend, boardGas:
		return call(valarLeader)
	case boardMigrate:
		return call(valarLeader, word(99))
	case boardSet:
		return call(valarLeader, one, two, bytes.Repeat([]byte{8}, 32), words(1, 2, 3, 4, 5), words(6, 7, 8, 9), words(10, 11, 12))
	case boardKeys:
		return paying(valarLeader, 1000, valarLeader, slices.Concat(words(1, 1000, 77), bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 64), make([]byte, 32)))
	case boardJoin:
		return paying(valarLeader, 100_000, valarTreasurer, one)
	case boardToken:
		amount := uint64(0)
		if token != 0 {
			amount = 2500 + 400*39
		}
		return paying(valarLeader, amount, valarTreasurer, word(uint64(token)), append([]byte{0x80}, words(5, 6, 7)...))
	case boardIncome:
		return call(valarLeader, word(uint64(token)))
	case boardInit:
		return call(valarLeader, []byte("v"), word(1500))
	case boardLoad:
		return call(valarLeader, []byte("d"), word(100), append([]byte{0, 200}, bytes.Repeat([]byte{5}, 200)...))
	case boardPartner:
		return paying(valarLeader, 2500+400*56, valarLeader, a[valarPartner][:], words(1, 2), []byte{0})
	case boardJoinUser:
		role, fee := "val_", uint64(1000)
		if token != 0 {
			role, fee = "del_", 2000
		}
		return paying(valarOwner, 2500+400*996+fee, valarIdle, []byte(role))
	case boardDropUser:
		return call(valarValidator)
	case boardCreate:
		return paying(valarOwner, 3000+921_000+100_000, valarValidator, at)
	case boardConfig:
		return call(valarValidator, one, at, a[valarOperator][:], []byte{0x80}, word(12))
	case boardDelete:
		return call(valarValidator, one, at)
	case boardReady:
		return call(valarOperator, owner, one, at, []byte{0x80})
	case boardDisclose:
		return call(valarValidator, one, at, bytes.Repeat([]byte{7}, 120))
	case boardTerms:
		return paying(valarOwner, 500_000, valarValidator, one, at, hash, words(5, 6, 12, 90, 4000), words(60_000, 2000, 30, 400, uint64(token)), words(5000, 1), words(1, 2, 3, 4), words(5, 6), word(200_000))
	case boardEarned, boardClose:
		return call(valarValidator, one, at, word(uint64(token)))
	case boardContract:
		fees := x.pay(valarOwner, 5605)
		if token != 0 {
			fees = x.transfer(valarManager, x.id.Address(), token, 5605)
		}
		return x.opened(x.pay(valarOwner, 1_296_000), fees, x.on(valarManager, signature, ad, contract, a[valarStaker][:], word(50), word(1<<59), owner, one, at, place, hash, a[valarPartner][:]))
	case boardConfirm, boardLeave, boardRemove:
		return call(valarManager, two, place, owner, one, at)
	case boardSubmit:
		return call(valarOperator, who, two, place, owner, one, at, bytes.Repeat([]byte{4}, 184))
	case boardAsset:
		return call(valarIdle, word(uint64(token)))
	case boardUser:
		return call(valarIdle, who)
	}
	return call(valarIdle, who, two, place, owner, one, at)
}

func boardBorn(x *valarWorld, uints, slices uint64) tx.Transaction {
	a := x.create(uints, slices, 0, 0, method(boardDeploy), word(7))
	a.ExtraProgramPages = 3
	return a
}

// The two methods that store an argument as it came take anything that fits
// into a value, the original too. A call pays a surcharge for more than 2,048
// bytes, and the bounds of the manifest have to cover what it writes.
func TestM1ValarLongArguments(t *testing.T) {
	both(t, "valar-long", pair{audit(t, valarBoard), audit(t, valarClear)}, built(t, "noticeboard"), func(w *world) {
		x := newValar(w)
		answers := x.adAnswers()
		for _, c := range [][2]string{{boardToken, "asset_" + string(word(0))}, {boardPartner, "partner_" + string(x.addrs[valarPartner][:])}} {
			signature, box := c[0], c[1]
			for _, size := range []int{3000, 4096, 4097} {
				state := x.platform(signature, 0, answers)
				delete(x.stored, box)
				x.found(state)
				group := x.notice(signature, 0, answers)
				group[2].Amount.Raw = uint64(2500 + 400*(len(box)+size))
				group[3].ApplicationArgs[2] = bytes.Repeat([]byte{7}, size)
				if x.step(group...) != (size <= 4096) || size <= 4096 && len(x.box(box)) != size {
					t.Errorf("%s with %d bytes: the box has %d", signature, size, len(x.box(box)))
				}
			}
		}
	}, func(record) string { return "" }) // the node refuses 4,097 bytes before a program runs
}

var boardMethods = []string{boardSuspend, boardMigrate, boardSet, boardKeys, boardJoin, boardToken, boardIncome, boardInit, boardLoad, boardPartner, boardGas, boardJoinUser, boardDropUser, boardCreate,
	boardConfig, boardDelete, boardReady, boardDisclose, boardTerms, boardEarned, boardClose, boardContract, boardConfirm, boardNoYes, boardNoKeys, boardSubmit, boardLimits, boardNoPay, boardSuspends,
	boardClaim, boardExpired, boardLeave, boardRemove, boardSoon, boardAsset, boardUser}

// Longer boxes than the programs write do not make a port need more budget than
// its call and the calls that it makes bring. Each group has another call with
// quota for the boxes, but its budget does not count here.
func TestM1ValarBudget(t *testing.T) {
	if strings.HasSuffix(os.Getenv("M1_BUILD"), "plain") {
		t.Skip("the build without the optimizer is not meant for one call")
	}
	var brings func(a tx.SignedTxnWithAD) int
	brings = func(a tx.SignedTxnWithAD) (n int) {
		if a.Txn.Type == protocol.ApplicationCallTx {
			n = int(config.Consensus[protocol.ConsensusFuture].MaxAppProgramCost)
		}
		for _, inner := range a.EvalDelta.InnerTxns {
			n += brings(inner)
		}
		return n
	}
	parent := func(name string, methods []string, group func(x *valarWorld, signature string, token basics.AssetIndex, fill func()) []tx.Transaction) {
		w := open(t, "TealGo", built(t, name).pair)
		defer func() { w.l.Close() }()
		x := newValar(w)
		for _, signature := range methods {
			for _, token := range []basics.AssetIndex{0, x.fees} {
				x.children = nil // a call may have deleted one
				g := group(x, signature, token, func() {
					if signature == boardUser || signature == adAsset {
						return // their answer is the box, and a log has room for 1,024 bytes
					}
					for box, data := range x.stored {
						if len(box) == 32 || strings.HasPrefix(box, "asa_") { // users and totals, which get written in place
							x.stored[box] = append(slices.Clone(data), make([]byte, max(0, 4096-len(data)))...)
						}
					}
				})
				r := x.good(g...)
				if last := r.Txns[len(r.Txns)-1]; last.AppBudgetConsumed > brings(last.Txn) {
					t.Errorf("%s with token %d costs %d and brings %d", signature, token, last.AppBudgetConsumed, brings(last.Txn))
				}
			}
		}
	}
	parent("noticeboard", boardMethods, func(x *valarWorld, signature string, token basics.AssetIndex, fill func()) []tx.Transaction {
		answers := x.adAnswers()
		state := x.platform(signature, token, answers)
		fill()
		x.found(state)
		return x.notice(signature, token, answers)
	})
	parent("validatorad", adMethods, func(x *valarWorld, signature string, token basics.AssetIndex, fill func()) []tx.Transaction {
		answers := x.answers(token)
		state := x.offer(signature, token, answers)
		fill()
		x.show(signature, state)
		return x.visit(signature, state, answers)
	})
}

func TestM1ValarNoticeboard(t *testing.T) {
	p := newPilotIn(t, valarTable, "valar-noticeboard", "noticeboard", pair{audit(t, valarBoard), audit(t, valarClear)})
	ofAdProgram, ofContract := audit(t, valarAd), audit(t, valarDelegator)
	name := func(signature string) string { return signature[:strings.Index(signature, "(")] }
	run := func(what string, body func(x *valarWorld)) {
		p.run(what, func(w *world) { body(newValar(w)) })
	}
	// again sends a method that is good, with one change each time.
	again := func(x *valarWorld, signature string, token basics.AssetIndex, change func(state map[string]any, group []tx.Transaction)) bool {
		x.t.Helper()
		answers := x.adAnswers()
		state := x.platform(signature, token, answers)
		group := x.notice(signature, token, answers)
		change(state, group)
		old := x.id.Address()
		x.found(state)
		for i := range group { // the group was made before the application
			if group[i].Type == protocol.ApplicationCallTx {
				group[i].ApplicationID = x.id
			} else if group[i].Receiver == old {
				group[i].Receiver = x.id.Address()
			} else if group[i].AssetReceiver == old {
				group[i].AssetReceiver = x.id.Address()
			}
		}
		done := x.step(group...)
		if signature == boardDelete || signature == boardCreate {
			x.children = nil
		}
		return done
	}
	argument := func(i int, v []byte) func(map[string]any, []tx.Transaction) {
		return func(_ map[string]any, g []tx.Transaction) { g[len(g)-1].ApplicationArgs[i] = v }
	}

	p.parallel(func() {
		for _, token := range []bool{false, true} {
			var original map[string]int
			run(fmt.Sprint("life-", token), func(x *valarWorld) {
				x.costs = map[string]int{}
				valarLife(x, ofAdProgram, ofContract, token)
				if x.arm == "R2" {
					original = x.costs
					return
				}
				for _, signature := range boardMethods { // one line for each method
					if selector := string(unhex(method(signature))); x.costs[selector] > 0 {
						x.t.Logf("cost of %s: %d vs %d", name(signature), original[selector], x.costs[selector])
					}
				}
			})
		}

		run("schema", func(x *valarWorld) {
			for n := range uint64(2) {
				x.runAt(0, "uints", boardBorn(x, n, 9))
			}
			for n := range uint64(9) {
				x.runAt(0, "slices", boardBorn(x, 2, n))
			}
			long := boardBorn(x, 2, 9)
			long.ApplicationArgs[1] = make([]byte, 9)
			x.runAt(0, "long", long)
			for _, sel := range []string{"", "deadbeef", method(boardDeploy)} {
				for _, oc := range []tx.OnCompletion{tx.NoOpOC, tx.DeleteApplicationOC} {
					a := x.create(2, 9, 0, 0, sel)
					a.ExtraProgramPages, a.OnCompletion = 3, oc
					x.runAt(0, "none", a)
				}
			}
		})

		for _, signature := range boardMethods {
			run("forms-"+name(signature), func(x *valarWorld) {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					answers := x.adAnswers()
					fresh := func() []tx.Transaction {
						if signature == boardDelete || signature == boardCreate {
							answers = x.adAnswers()
							x.children = nil
						}
						x.found(x.platform(signature, token, answers))
						return x.notice(signature, token, answers)
					}
					x.good(fresh()...)
					x.mangle(fresh)
					x.wide(fresh)
					call := fresh()
					last := len(call) - 1
					x.bad(x.app(valarOwner, method(boardDeploy), word(1)))
					x.tries(boardBorn(x, 2, 9), call[last])
					for i := range 2 {
						for n := range call[i].Boxes {
							call := fresh()
							call[i].Boxes = slices.Delete(slices.Clone(call[i].Boxes), n, n+1)
							x.step(call...)
						}
					}
					x.without(fresh)
					for fee := range uint64(8) {
						call := fresh()
						call[last].Fee.Raw = 1000 * (fee + 1)
						x.step(call...)
					}
					for from := range valarPoor + 1 {
						if call := fresh(); x.addrs[from] != call[last].Sender {
							call[last].Sender = x.addrs[from]
							x.step(call...)
						}
					}
					for i := 2; i < last; i++ { // payments to others, too small or of another type
						for _, change := range []func(a *tx.Transaction){
							func(a *tx.Transaction) { paysTo(a, x.addrs[0]) },
							func(a *tx.Transaction) { pays(a, oneMore) },
							func(a *tx.Transaction) { pays(a, oneLess) },
							func(a *tx.Transaction) { pays(a, nothing) },
							func(a *tx.Transaction) { *a = x.transfer(valarManager, x.id.Address(), x.fees, 5605) },
							func(a *tx.Transaction) { *a = x.pay(valarOwner, 5605) },
							func(a *tx.Transaction) { *a = x.app(valarOwner, method(boardGas)) },
						} {
							call := fresh()
							change(&call[i])
							x.step(call...)
						}
					}
					call = fresh()
					x.step(call[last])
					call = fresh()
					x.step(call[0], call[last])
					for _, now := range []byte{0, 1, 2, 3, 4, 5} {
						state := changed(x.platform(signature, token, answers), map[string]any{"state": []byte{now}})
						x.found(state)
						x.step(x.notice(signature, token, answers)...)
						if signature == boardDelete || signature == boardCreate {
							x.children = nil
						}
					}
				}
			})
			run("stored-"+name(signature), func(x *valarWorld) {
				tokens := []basics.AssetIndex{x.fees}
				if slices.Contains([]string{boardToken, boardIncome, boardJoinUser, boardTerms, boardContract, boardEarned, boardClose, boardAsset}, signature) {
					tokens = append(tokens, 0)
				}
				for _, token := range tokens {
					base := x.platform(signature, token, x.adAnswers())
					for _, k := range slices.Sorted(maps.Keys(base)) {
						again(x, signature, token, func(state map[string]any, _ []tx.Transaction) { delete(state, k) })
						if b, ok := base[k].([]byte); ok {
							for _, v := range [][]byte{{}, b[:len(b)-1], b[:min(len(b), 8)], append(slices.Clone(b), 1), make([]byte, len(b)), bytes.Repeat([]byte{0xff}, len(b))} {
								again(x, signature, token, func(state map[string]any, _ []tx.Transaction) { state[k] = v })
							}
						}
					}
					for _, k := range slices.Sorted(maps.Keys(x.stored)) {
						b := x.stored[k]
						again(x, signature, token, func(map[string]any, []tx.Transaction) { delete(x.stored, k) })
						sizes := []int{0, 1, len(b) - 1, len(b) + 1}
						if len(k) == 32 {
							sizes = append(sizes, 3, 11, 43, 75, 955, 963)
						}
						if strings.HasPrefix(k, "asset_") {
							sizes = append(sizes, 8, 16)
						}
						for _, size := range sizes {
							again(x, signature, token, func(map[string]any, []tx.Transaction) { x.stored[k] = append(slices.Clone(b), 0)[:min(size, len(b)+1)] })
						}
						again(x, signature, token, func(map[string]any, []tx.Transaction) { x.stored[k] = make([]byte, len(b)) })
						again(x, signature, token, func(map[string]any, []tx.Transaction) { x.stored[k] = bytes.Repeat([]byte{0xff}, len(b)) })
					}
				}
			})
		}

		// What an ad answers, and notes to accounts with too little.
		for _, signature := range slices.Sorted(maps.Keys(ofAd)) {
			run("answers-"+name(signature), func(x *valarWorld) {
				inner := ofAd[signature]
				usual := x.adAnswers()[inner]
				var list []string
				for size := range len(usual) + 1 {
					if size < 14 || size%8 == 4 || size%8 == 5 || size > len(usual)-3 {
						list = append(list, usual[:size])
					}
				}
				list = append(list, "!", "none", usual+"more", "\x15\x1f\x7c\x76"+usual[min(4, len(usual)):], usual+strings.Repeat("x", 1024-len(usual)))
				for _, who := range []basics.Address{{}, x.addrs[valarManager], {1, 2, 3}, x.board.Address()} {
					list = append(list, strings.ReplaceAll(usual, string(x.addrs[valarStaker][:]), string(who[:])))
				}
				for _, v := range list {
					answers := x.adAnswers()
					if answers[inner] = v; v == "none" {
						answers[inner] = ""
					}
					x.children = nil
					x.found(x.platform(signature, x.fees, answers))
					x.step(x.notice(signature, x.fees, answers)...)
				}
				// The same accounts in reach of the call, one of them empty.
				for _, who := range []basics.Address{{}, {1, 2, 3}, x.addrs[valarManager]} {
					answers := x.adAnswers()
					answers[inner] = strings.ReplaceAll(usual, string(x.addrs[valarStaker][:]), string(who[:]))
					x.children = nil
					x.found(x.platform(signature, 0, answers))
					call := x.notice(signature, 0, answers)
					if signature != boardContract { // it needs its partner
						call[len(call)-1].Accounts[1] = who
					}
					x.good(call...)
				}
			})
		}

		run("values", func(x *valarWorld) {
			for _, n := range []uint64{0, 1, 2, 3, 4, 200} {
				for i := range 2 {
					again(x, boardSet, 0, argument(i+1, []byte{byte(n)}))
				}
				again(x, boardJoin, 0, argument(1, []byte{byte(n)}))
			}
			for _, n := range []uint64{0, 999_999, 1_000_000, 1_000_001, ^uint64(0)} {
				again(x, boardSet, 0, argument(4, words(n, 2, 3, 4, 5)))
			}
			for _, n := range []uint64{0, 1, 14, 15, ^uint64(0)} {
				again(x, boardSet, 0, argument(6, words(10, 11, n)))
			}
			for i := 3; i <= 6; i++ {
				for _, size := range []int{0, 7, 8, 16, 23, 24, 31, 33, 40, 41, 104, 105, 108, 109, 112, 113, 116, 117, 200} {
					again(x, boardSet, 0, func(_ map[string]any, g []tx.Transaction) {
						a := g[2].ApplicationArgs
						a[i] = append(slices.Clone(a[i]), make([]byte, 200)...)[:size]
					})
				}
			}
			for _, size := range []int{0, 7, 8, 15, 16, 23, 24, 55, 56, 87, 88, 151, 152, 400} {
				again(x, boardKeys, 0, func(_ map[string]any, g []tx.Transaction) {
					g[3].ApplicationArgs[1] = append(slices.Clone(g[3].ApplicationArgs[1]), make([]byte, 300)...)[:size]
				})
			}
			for _, times := range [][]uint64{{0, 0, 0}, {5, 4, 1}, {1, 1 << 40, 1}, {1, 1000, 0}} { // the ledger refuses some
				again(x, boardKeys, 0, func(_ map[string]any, g []tx.Transaction) {
					copy(g[3].ApplicationArgs[1], words(times...))
				})
			}
			for _, fee := range []uint64{0, 999, 1000, 5_000_000, 60_000_000} {
				again(x, boardKeys, 0, func(_ map[string]any, g []tx.Transaction) { g[2].Amount.Raw = fee })
				again(x, boardKeys, 0, func(_ map[string]any, g []tx.Transaction) { g[2].Amount.Raw, g[3].Fee.Raw = fee, 1000 })
			}
			for _, id := range []uint64{0, uint64(x.gate), uint64(x.gold), 1, 1 << 40} {
				again(x, boardToken, x.fees, argument(1, word(id)))
				again(x, boardIncome, 0, argument(1, word(id)))
				again(x, boardAsset, 0, argument(1, word(id)))
				again(x, boardTerms, 0, argument(5, words(60_000, 2000, 30, 400, id)))
			}
			for _, flag := range []byte{0, 1, 0x7f, 0x80, 0xff} {
				again(x, boardPartner, 0, argument(3, []byte{flag}))
				again(x, boardPartner, 0, func(_ map[string]any, g []tx.Transaction) {
					x.stored["partner_"+string(x.addrs[valarPartner][:])] = words(1, 2)
					g[3].ApplicationArgs[3], g[2].Amount.Raw = []byte{flag}, 0
				})
				again(x, boardTerms, 0, func(map[string]any, []tx.Transaction) { x.stored["asset_"+string(word(0))][0] = flag })
			}
			for _, who := range [][]byte{{}, make([]byte, 31), make([]byte, 56), make([]byte, 57), x.addrs[valarManager][:]} {
				again(x, boardPartner, 0, argument(1, who))
				again(x, boardUser, 0, argument(1, who))
				for _, signature := range []string{boardNoYes, boardSubmit, boardReady} {
					again(x, signature, 0, argument(1, who))
				}
				again(x, boardContract, 0, argument(4, who))
				again(x, boardContract, 0, argument(9, who))
			}
			x.held = 0 // an opted in account without any
			again(x, boardIncome, x.fees, func(map[string]any, []tx.Transaction) {})
		})

		run("users", func(x *valarWorld) {
			for _, role := range []string{"val_", "del_", "", "val", "val_x", "none"} {
				for _, paid := range []uint64{400_900, 401_900, 402_900} {
					for _, free := range []bool{false, true} {
						again(x, boardJoinUser, 0, func(state map[string]any, g []tx.Transaction) {
							g[3].ApplicationArgs[1], g[2].Amount.Raw = []byte(role), paid
							if free {
								state["dll__val"], state["dll__del"] = make([]byte, 72), make([]byte, 72)
							}
						})
					}
				}
			}
			for _, count := range []uint64{0, 1, ^uint64(0)} {
				for _, signature := range []string{boardJoinUser, boardDropUser} {
					again(x, signature, 0, func(state map[string]any, _ []tx.Transaction) {
						state["dll__val"] = spliced(state["dll__val"].([]byte), 0, count)
					})
				}
			}
			// A user who is alone, first, last or in the middle.
			a, none := x.addrs, make([]byte, 32)
			for _, before := range [][]byte{none, a[valarPoor][:], a[valarManager][:], a[valarIdle][:]} {
				for _, after := range [][]byte{none, a[valarPoor][:], a[valarManager][:], a[valarIdle][:]} {
					again(x, boardDropUser, 0, func(map[string]any, []tx.Transaction) {
						x.stored[string(a[valarValidator][:])] = member("val_", before, after, nil)
					})
				}
			}
			for _, size := range []int{0, 8, 39, 40, 71} { // a list that is too short, or the box of another user
				for _, before := range [][]byte{none, a[valarPoor][:]} {
					for _, after := range [][]byte{none, a[valarManager][:]} {
						again(x, boardDropUser, 0, func(state map[string]any, _ []tx.Transaction) {
							x.stored[string(a[valarValidator][:])] = member("val_", before, after, nil)
							state["dll__val"] = state["dll__val"].([]byte)[:size]
						})
						for _, other := range []int{valarPoor, valarManager} {
							again(x, boardDropUser, 0, func(map[string]any, []tx.Transaction) {
								x.stored[string(a[valarValidator][:])] = member("val_", before, after, nil)
								x.stored[string(a[other][:])] = make([]byte, size)
							})
						}
					}
				}
				again(x, boardJoinUser, 0, func(state map[string]any, _ []tx.Transaction) { state["dll__val"] = make([]byte, size) })
				again(x, boardJoinUser, 0, func(map[string]any, []tx.Transaction) { x.stored[string(a[valarPoor][:])] = make([]byte, size) })
			}
			for _, before := range [][]byte{none, a[valarPoor][:]} { // without a list or without the name of a box
				for _, after := range [][]byte{none, a[valarManager][:]} {
					again(x, boardDropUser, 0, func(state map[string]any, _ []tx.Transaction) {
						x.stored[string(a[valarValidator][:])] = member("val_", before, after, nil)
						delete(state, "dll__val")
					})
					for _, name := range []int{valarPoor, valarManager} {
						again(x, boardDropUser, 0, func(_ map[string]any, g []tx.Transaction) {
							x.stored[string(a[valarValidator][:])] = member("val_", before, after, nil)
							for i := range 2 {
								g[i].Boxes = slices.DeleteFunc(g[i].Boxes, func(b tx.BoxRef) bool { return string(b.Name) == string(a[name][:]) })
							}
						})
					}
				}
			}
			for _, name := range []string{"dll__del", "dll__xyz", "state\x00\x00\x00"} { // a list that is not there
				again(x, boardDropUser, 0, func(map[string]any, []tx.Transaction) {
					copy(x.stored[string(a[valarValidator][:])][4:], name)
				})
			}
		})

		run("places", func(x *valarWorld) {
			for _, at := range []uint64{0, 1, 2, 3, 5, 7, 9, 108, 109, 110, 111, 1 << 60, 1 << 61, ^uint64(0)} {
				again(x, boardCreate, 0, argument(1, word(at)))
				again(x, boardConfig, 0, argument(2, word(at)))
				again(x, boardDelete, 0, argument(2, word(at)))
				again(x, boardContract, 0, argument(6, word(at)))
				again(x, boardContract, 0, argument(7, word(at)))
				again(x, boardClaim, 0, argument(3, word(at)))
				again(x, boardClaim, 0, argument(6, word(at)))
				again(x, boardRemove, 0, argument(2, word(at)))
			}
			for _, at := range []byte{0, 1, 2, 3, 200} {
				for _, signature := range []string{boardConfig, boardDelete, boardDisclose, boardTerms, boardEarned, boardClose, boardConfirm, boardLeave, boardRemove} {
					again(x, signature, 0, argument(1, []byte{at}))
				}
				for _, signature := range []string{boardReady, boardNoYes, boardNoKeys, boardSubmit, boardLimits, boardNoPay, boardSuspends, boardClaim, boardExpired, boardSoon} {
					again(x, signature, 0, argument(2, []byte{at}))
				}
				for _, signature := range []string{boardConfirm, boardLeave, boardRemove} {
					again(x, signature, 0, argument(4, []byte{at}))
				}
				for _, signature := range []string{boardContract, boardNoYes, boardNoKeys, boardSubmit, boardLimits, boardNoPay, boardSuspends, boardClaim, boardExpired, boardSoon} {
					again(x, signature, 0, argument(5, []byte{at}))
				}
			}
			// The place says so, but there is no such application.
			for _, signature := range []string{boardTerms, boardContract, boardConfig} {
				again(x, signature, 0, func(_ map[string]any, g []tx.Transaction) {
					last := &g[len(g)-1]
					last.ForeignApps = []basics.AppIndex{1 << 40, x.board}
					owner := string(x.addrs[valarValidator][:])
					x.stored[owner] = spliced(x.stored[owner], 76+8*adPlace, 1<<40)
				})
			}
			for _, signature := range []string{boardContract, boardCreate, boardDelete, boardRemove} {
				for _, n := range []uint64{0, 1, ^uint64(0)} {
					again(x, signature, 0, func(map[string]any, []tx.Transaction) {
						who := string(x.addrs[valarValidator][:])
						if signature == boardContract || signature == boardRemove {
							who = string(x.addrs[valarManager][:])
						}
						x.stored[who] = spliced(x.stored[who], 956, n)
					})
				}
			}
		})

		run("terms", func(x *valarWorld) {
			for i, list := range [][]uint64{{0, 9, 10, 11, ^uint64(0)}, {0, 4999, 5000, 5001, ^uint64(0)}} {
				for _, n := range list {
					again(x, boardTerms, 0, argument(4, spliced(words(5, 6, 12, 90, 4000), 16+8*i, n)))
				}
			}
			for i, list := range [][]uint64{{0, 49_999, 50_000, 1_000_000, 1_000_001, ^uint64(0)}, {0, 999, 1000}, {0, 9, 10}, {0, 99, 100}} {
				for _, n := range list {
					again(x, boardTerms, 0, argument(5, spliced(words(60_000, 2000, 30, 400, 0), 8*i, n)))
				}
			}
			for _, n := range []uint64{0, 999, 1000, 1 << 60, 1<<60 + 1, ^uint64(0)} {
				again(x, boardTerms, 0, argument(6, words(n, 1)))
			}
			for _, n := range []uint64{0, 12, 13, ^uint64(0)} {
				again(x, boardConfig, 0, argument(5, word(n)))
			}
			for i := 3; i <= 8; i++ {
				for _, size := range []int{0, 7, 8, 16, 23, 24, 32, 39, 40, 41, 300, 1500} {
					again(x, boardTerms, 0, func(_ map[string]any, g []tx.Transaction) {
						a := g[3].ApplicationArgs
						a[i] = append(slices.Clone(a[i]), make([]byte, 1500)...)[:size]
					})
				}
			}
			for _, now := range []string{"byte 0x00", "byte 0x01", "byte 0x0101", "byte 0x02", "byte 0x05", "int 1", ""} { // the state of the ad
				for _, size := range []int{-1, 0, 1, 1023, 1024, 1025, 2047, 2048, 2049, 2400, 7000} {
					answers := x.adAnswers()
					if answers[""] = ""; now != "" {
						answers[""] = setGlobal("state", now)
					}
					if now != "byte 0x01" && size != 1024 {
						continue
					}
					for _, storage := range []uint64{0, 200_000, 500_000, 500_001} {
						state := x.platform(boardTerms, 0, answers)
						delete(x.stored, "d")
						if size >= 0 {
							x.stored["d"] = bytes.Repeat([]byte("template"), 1000)[:size]
						}
						x.found(state)
						call := x.notice(boardTerms, 0, answers)
						call[3].ApplicationArgs[9] = word(storage)
						if size > 5000 { // more to read
							call[1].Boxes = append(call[1].Boxes[:2], make([]tx.BoxRef, 6)...)
						}
						x.step(call...)
					}
				}
			}
			answers := x.adAnswers() // without the name of the box
			answers[""] = setGlobal("state", "byte 0x01")
			x.found(x.platform(boardTerms, 0, answers))
			call := x.notice(boardTerms, 0, answers)
			call[0].Boxes = slices.DeleteFunc(call[0].Boxes, func(b tx.BoxRef) bool { return string(b.Name) == "d" })
			x.step(call...)
			for _, at := range []string{adInit, adLoad, adEnd, adTerms} {
				answers := x.adAnswers()
				answers[""], answers[at] = setGlobal("state", "byte 0x01"), "!"
				x.found(x.platform(boardTerms, 0, answers))
				x.step(x.notice(boardTerms, 0, answers)...)
			}
			for fee := range uint64(14) { // too little for each inner call in turn
				answers := x.adAnswers()
				answers[""] = setGlobal("state", "byte 0x01")
				x.found(x.platform(boardTerms, 0, answers))
				call := x.notice(boardTerms, 0, answers)
				call[3].Fee.Raw = 1000 * (fee + 1)
				x.step(call...)
			}
		})

		run("contracts", func(x *valarWorld) {
			for _, hash := range []string{tealBytes(bytes.Repeat([]byte{8}, 32)), "byte 0x", "int 1", ""} {
				answers := x.adAnswers()
				if answers[""] = ""; hash != "" {
					answers[""] = setGlobal("tc_sha256", hash)
				}
				x.found(x.platform(boardContract, 0, answers))
				x.step(x.notice(boardContract, 0, answers)...)
			}
			for _, token := range []basics.AssetIndex{0, x.fees} {
				for _, amount := range []uint64{0, 3999, 4000, 4001} {
					again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) { g[2].Amount.Raw = amount })
					again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) {
						pays(&g[3], func(n uint64) uint64 { return min(amount, n) })
					})
				}
				for i := 1; i <= 9; i++ {
					for _, size := range []int{0, 7, 8, 31, 33, 56, 57, 100} {
						again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) {
							a := g[4].ApplicationArgs
							a[i] = append(slices.Clone(a[i]), make([]byte, 100)...)[:size]
						})
					}
				}
				again(x, boardContract, token, argument(9, make([]byte, 32)))
				again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) { g[3] = x.online(valarManager, 1000) })
				if token != 0 {
					again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) { g[3].AssetSender = x.addrs[valarManager] })
				}
				again(x, boardContract, token, func(_ map[string]any, g []tx.Transaction) {
					if token != 0 {
						g[3].AssetCloseTo = x.addrs[0]
					} else {
						g[3].CloseRemainderTo = x.addrs[valarManager]
					}
				})
			}
		})

		run("payments", func(x *valarWorld) {
			paid := []string{boardKeys, boardJoin, boardToken, boardPartner, boardJoinUser, boardCreate, boardTerms, boardContract}
			for _, signature := range paid {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					for i := 2; i < 4; i++ {
						again(x, signature, token, func(_ map[string]any, g []tx.Transaction) {
							switch g[i].Type {
							case protocol.PaymentTx:
								g[i].Receiver = x.addrs[0]
							case protocol.AssetTransferTx:
								g[i].AssetReceiver = x.addrs[valarManager]
							}
						})
						again(x, signature, token, func(_ map[string]any, g []tx.Transaction) { pays(&g[i], oneMore) })
						again(x, signature, token, func(_ map[string]any, g []tx.Transaction) { pays(&g[i], oneLess) })
					}
				}
			}
			for _, signature := range append(paid, boardDropUser) { // nothing for a noticeboard without any algo
				state := x.platform(signature, 0, x.adAnswers())
				x.stored, x.fund = nil, 0
				x.place(state)
				call := x.notice(signature, 0, x.adAnswers())
				for i := 2; i < len(call)-1; i++ {
					pays(&call[i], nothing)
				}
				x.step(call...)
			}
			x.fund = 50_000_000
			for _, spare := range []uint64{821_000, 870_000, 921_000, 971_000, 1_021_000, 1_071_000} { // where the sum of the fees ends
				again(x, boardCreate, 0, func(state map[string]any, _ []tx.Transaction) {
					state["noticeboard_fees"] = words(50_000, 1000, 2000, ^uint64(0)-spare, 4000)
				})
			}
			for _, id := range []uint64{0, 1, 1 << 40} { // an ad that is not there
				for _, named := range []bool{false, true} {
					answers := x.adAnswers()
					answers[adCreate] = ok4 + string(word(id))
					x.children = nil
					x.found(x.platform(boardCreate, 0, answers))
					call := x.notice(boardCreate, 0, answers)
					if named {
						call[3].ForeignApps[1] = 1 << 40
					}
					x.step(call...)
				}
			}
			x.children = nil
		})

		run("names", func(x *valarWorld) { // too long for a box or for any value
			for _, size := range []int{56, 57, 4088, 4089} {
				again(x, boardContract, 0, func(_ map[string]any, g []tx.Transaction) {
					g[4].ApplicationArgs[9], g[4].Fee.Raw = make([]byte, size), 1_000_000
				})
				for _, remove := range []byte{0, 0x80} {
					again(x, boardPartner, 0, func(_ map[string]any, g []tx.Transaction) {
						g[3].ApplicationArgs[1], g[3].ApplicationArgs[3], g[3].Fee.Raw = make([]byte, size), []byte{remove}, 1_000_000
					})
				}
			}
		})

		run("template", func(x *valarWorld) {
			for _, name := range []string{"v", "d", "", "x", "vd"} {
				for _, size := range []uint64{0, 1, 1500, 8192, 16_384, 32_768, 32_769, 1 << 60} {
					again(x, boardInit, 0, func(_ map[string]any, g []tx.Transaction) {
						delete(x.stored, "d")
						g[2].ApplicationArgs[1], g[2].ApplicationArgs[2] = []byte(name), word(size)
					})
				}
				again(x, boardInit, 0, func(_ map[string]any, g []tx.Transaction) {
					x.stored["v"], g[2].ApplicationArgs[1] = x.stored["d"], []byte(name)
				})
				again(x, boardInit, 0, func(_ map[string]any, g []tx.Transaction) {
					x.stored["v"] = x.stored["d"]
					copy(g[2].ApplicationArgs[1:], [][]byte{[]byte(name), word(uint64(len(x.stored["d"])))})
				})
				for _, at := range []uint64{0, 1, 2199, 2200, 2201, 2300, 2400, 2401, ^uint64(0)} {
					for _, data := range [][]byte{{}, {0}, {0, 0}, {1, 2, 3}, make([]byte, 202)} {
						again(x, boardLoad, 0, func(_ map[string]any, g []tx.Transaction) {
							x.stored["v"] = x.stored["d"]
							copy(g[2].ApplicationArgs[1:], [][]byte{[]byte(name), word(at), data})
						})
					}
				}
			}
			// Other programs for an ad.
			for _, size := range []int{0, 1, 4095, 4096, 4097, 8192, 8193} {
				answers := x.adAnswers()
				state := x.platform(boardCreate, 0, answers)
				x.stored["v"] = append(slices.Clone(x.stored["v"]), make([]byte, 9000)...)[:size]
				x.found(state)
				call := x.notice(boardCreate, 0, answers)
				call[1].Boxes = append(call[1].Boxes[:2], make([]tx.BoxRef, 6)...)
				x.step(call...)
			}
		})

		run("poor", func(x *valarWorld) { // without any algo, without the asset, or with a frozen one
			answers := x.adAnswers()
			for _, signature := range boardMethods {
				if signature == boardDelete || signature == boardCreate {
					answers = x.adAnswers()
					x.children = nil
				}
				state := x.platform(signature, 0, answers)
				x.stored, x.fund = nil, 0
				x.place(state)
				x.step(x.notice(signature, 0, answers)...)
				x.fund = 50_000_000
				if signature == boardDelete {
					x.children = nil
				}
				x.place(x.platform(signature, x.fees, answers))
				x.step(x.notice(signature, x.fees, answers)...)
				if signature == boardDelete {
					x.children = nil
				}
				x.found(x.platform(signature, x.fees, answers))
				x.must("setup.frozen", x.freeze(x.id.Address(), x.fees, true))
				x.step(x.notice(signature, x.fees, answers)...)
				x.children = nil
			}
			for _, who := range [][]byte{x.addrs[valarIdle][:], x.addrs[valarPoor][:], make([]byte, 31), {}} {
				for _, token := range []basics.AssetIndex{0, x.fees} {
					state := changed(x.platform(boardIncome, token, answers), map[string]any{"pla_manager": who})
					x.found(state)
					call := x.notice(boardIncome, token, answers)
					if len(who) == 32 {
						call[2].Sender = basics.Address(who)
					}
					x.step(call...)
				}
			}
		})

		for seed := range uint64(6) {
			run(fmt.Sprint("random-", seed), func(x *valarWorld) { boardRandom(x, seed, ofAdProgram, ofContract) })
		}
	})
	p.done()
}

// market is an open noticeboard with real programs behind it.
type market struct {
	*valarWorld
	token        basics.AssetIndex
	ad, contract basics.AppIndex
	program      []byte // of contracts
}

const contractDeposit = 1_192_000

// openMarket takes a noticeboard from its creation up to its first users.
func openMarket(x *valarWorld, ad, contract []byte, token bool) *market {
	x.t.Helper()
	m := &market{valarWorld: x, program: contract}
	if token {
		m.token = x.fees
	}
	a, id := x.addrs, m.token
	x.runAt(0, "create", boardBorn(x, 2, 9))
	x.boxes = x.names()
	x.keeps(map[string]any{"state": []byte{1}, "app_id_old": 7, "pla_manager": a[valarOwner][:], "asset_config_manager": a[valarOwner][:], "dll__val": make([]byte, 72)})
	x.good(x.pay(valarOwner, 100_000+2*2500+400*uint64(2+len(ad)+len(contract))))
	m.load("v", ad)
	m.load("d", contract)
	x.good(m.ask(valarOwner, boardSet, []byte{2}, []byte{1}, bytes.Repeat([]byte{9}, 32), words(50_000, 1000, 2000, 3000, 4000), words(10, 5000, 50, 1), words(1<<60, 1000, 14))...)
	x.keeps(map[string]any{"state": []byte{2}, "pla_manager": a[valarLeader][:], "asset_config_manager": a[valarTreasurer][:]})
	x.bad(m.ask(valarOwner, boardLoad, []byte("v"), word(0), []byte{0, 0})...)
	x.good(m.paid(5000, valarLeader, boardKeys, slices.Concat(words(1, 1000, 77), bytes.Repeat([]byte{1}, 128), make([]byte, 32)))...)
	if key := x.account(x.id.Address()).VoteKeyDilution; key != 77 {
		x.t.Fatal("not online", key)
	}
	if token {
		x.good(m.paid(100_000, valarTreasurer, boardJoin, []byte{0})...)
	}
	info := append([]byte{0x80}, words(1000, 0, 100)...)
	x.good(m.paid(18_100, valarTreasurer, boardToken, word(uint64(id)), info)...)
	x.good(m.paid(0, valarLeader, boardToken, word(uint64(id)), info)...)
	x.says(x.good(m.ask(valarPoor, boardAsset, word(uint64(id)))...), info)
	x.good(m.paid(24_900, valarLeader, boardPartner, a[valarPoor][:], words(1, 2), []byte{0})...)
	x.good(m.paid(24_900, valarLeader, boardPartner, a[valarPartner][:], words(100_000, 50_000), []byte{0})...)
	x.good(m.paid(0, valarLeader, boardPartner, a[valarPartner][:], words(100_000, 50_000), []byte{0x80})...)
	x.good(m.paid(24_900, valarLeader, boardPartner, a[valarPartner][:], words(100_000, 50_000), []byte{0})...)
	return m
}

func (m *market) load(name string, program []byte) {
	m.t.Helper()
	x := m.valarWorld
	x.good(m.ask(valarOwner, boardInit, []byte(name), word(uint64(len(program))))...)
	for at := 0; at < len(program); at += 1800 {
		x.good(m.ask(valarOwner, boardLoad, []byte(name), word(uint64(at)), text(string(program[at:min(at+1800, len(program))])))...)
	}
	if !bytes.Equal(x.box(name), program) {
		x.t.Fatal("template", name)
	}
}

// ask names the boxes of the noticeboard and of the ad.
func (m *market) ask(sender int, signature string, args ...[]byte) []tx.Transaction {
	x := m.valarWorld
	group := x.opened()
	group[1].Boxes[7].Name = []byte("partner_" + string(x.addrs[valarPoor][:]))
	call := x.on(sender, signature, m.ad, m.contract, args...)
	if m.ad == 0 {
		call.ForeignApps = nil
	} else {
		if m.contract == 0 {
			call.ForeignApps = call.ForeignApps[:1]
		}
		gas := x.app(valarOwner, method(boardGas))
		gas.ForeignApps = []basics.AppIndex{m.ad}
		gas.Boxes = []tx.BoxRef{{Index: 1, Name: []byte("d")}, {Index: 1, Name: []byte(x.asaBox(x.fees))}, {}, {}, {}, {}, {}}
		group = append(group, gas)
	}
	return append(group, call)
}

func (m *market) paid(amount uint64, sender int, signature string, args ...[]byte) []tx.Transaction {
	group := m.ask(sender, signature, args...)
	return slices.Insert(group, len(group)-1, m.pay(valarOwner, amount))
}

// about are the arguments that name a contract and its ad.
func (m *market) about(delegator, validator, place, at int) [][]byte {
	x := m.valarWorld
	return [][]byte{x.addrs[delegator][:], {2}, word(uint64(place)), x.addrs[validator][:], {1}, word(uint64(at))}
}

// firstCreated is the first application that a group made in the last call.
func firstCreated(r simulation.TxnGroupResult) basics.AppIndex {
	var id basics.AppIndex
	var visit func(list []tx.SignedTxnWithAD)
	visit = func(list []tx.SignedTxnWithAD) {
		for _, a := range list {
			if a.ApplicationID != 0 && id == 0 {
				id = a.ApplicationID
			}
			visit(a.EvalDelta.InnerTxns)
		}
	}
	visit(r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns)
	return id
}

// offer makes an ad up to the point where it takes contracts.
func (m *market) offer(validator, at int) basics.AppIndex {
	x := m.valarWorld
	x.t.Helper()
	x.children, m.ad, m.contract = nil, 0, 0
	r := x.good(m.paid(3000+921_000+100_000, validator, boardCreate, word(uint64(at)))...)
	m.ad = firstCreated(r)
	x.says(r, word(uint64(m.ad)))
	x.addrs = append(x.addrs, m.ad.Address())
	m.terms(validator, at)
	x.good(m.ask(validator, boardConfig, []byte{1}, word(uint64(at)), x.addrs[valarOperator][:], []byte{0x80}, word(3))...)
	x.good(m.ask(valarOperator, boardReady, x.addrs[validator][:], []byte{1}, word(uint64(at)), []byte{0x80})...)
	return m.ad
}

func (m *market) terms(validator, at int) {
	x := m.valarWorld
	x.t.Helper()
	storage := 2500 + 400*uint64(1+len(m.program))
	amount := storage
	if m.token != 0 {
		amount += 113_700
	}
	x.good(m.paid(amount, validator, boardTerms, []byte{1}, word(uint64(at)), bytes.Repeat([]byte{9}, 32), words(15, 10, 30, 1000, 100_000),
		words(100_000, 2000, 0, 5000, uint64(m.token)), words(1<<60, 10_000), x.balances()[24:], words(2, 5), word(storage))...)
}

// hire is the group for a contract over 50 rounds.
func (m *market) hire(delegator, validator, at, place int, fee uint64) []tx.Transaction {
	x := m.valarWorld
	x.t.Helper()
	contract := m.contract
	m.contract = 0
	group := m.ask(delegator, boardContract, x.addrs[valarStaker][:], word(50), word(1<<59), x.addrs[validator][:], []byte{1}, word(uint64(at)), word(uint64(place)), bytes.Repeat([]byte{9}, 32), x.addrs[valarPartner][:])
	m.contract = contract
	fees := x.pay(valarOwner, fee)
	if m.token != 0 {
		fees = x.transfer(valarManager, x.id.Address(), m.token, fee)
	}
	return slices.Insert(group, len(group)-1, x.pay(valarOwner, contractDeposit+4000), fees)
}

// notes checks the message to an account in the last call.
func (m *market) notes(r simulation.TxnGroupResult, who basics.Address, message string) {
	m.t.Helper()
	list := r.Txns[len(r.Txns)-1].Txn.EvalDelta.InnerTxns
	last := list[len(list)-1].Txn
	if last.Receiver != who || last.Amount.Raw != 0 || !bytes.Equal(last.Note, valarMessage(message)) {
		m.t.Fatalf("%s: note %q to %s", m.arm, last.Note, last.Receiver)
	}
}

// userBox checks the applications of a user.
func (m *market) userBox(who int, count int, at int, id basics.AppIndex) {
	m.t.Helper()
	b := m.box(string(m.addrs[who][:]))
	if len(b) != 964 || !bytes.Equal(b[956:], word(uint64(count))) || !bytes.Equal(b[76+8*at:][:8], word(uint64(id))) {
		m.t.Fatalf("%s: user %d holds %x", m.arm, who, b)
	}
}

const userDeposit = 400_900

// valarLife is a delegation from the first setup to the end of the platform.
func valarLife(x *valarWorld, ad, contract []byte, token bool) {
	x.t.Helper()
	m := openMarket(x, ad, contract, token)
	a, id := x.addrs, m.token
	who, one := a[valarManager], []byte{1}
	x.bad(m.paid(userDeposit, valarValidator, boardJoinUser, []byte("val_"))...)
	x.good(m.paid(userDeposit+1000, valarValidator, boardJoinUser, []byte("val_"))...)
	x.good(m.paid(userDeposit+1000, valarPoor, boardJoinUser, []byte("val_"))...)
	x.good(m.paid(userDeposit+2000, valarManager, boardJoinUser, []byte("del_"))...)
	x.keeps(map[string]any{"dll__val": slices.Concat(word(2), a[valarValidator][:], a[valarPoor][:]), "dll__del": slices.Concat(word(1), who[:], who[:])})
	x.says(x.good(m.ask(valarIdle, boardUser, a[valarPoor][:])...), member("val_", a[valarValidator][:], make([]byte, 32), nil))

	m.offer(valarValidator, 7)
	m.userBox(valarValidator, 1, 7, m.ad)
	x.bad(m.ask(valarValidator, boardDropUser)...)
	x.good(m.ask(valarValidator, boardDisclose, one, word(7), bytes.Repeat([]byte{7}, 120))...)
	x.bad(m.ask(valarPoor, boardDisclose, one, word(7), bytes.Repeat([]byte{7}, 120))...)

	r := x.good(m.hire(valarManager, valarValidator, 7, 9, 5605)...)
	m.contract = firstCreated(r)
	x.addrs = append(x.addrs, m.contract.Address())
	x.says(r, word(uint64(m.contract)))
	m.userBox(valarManager, 1, 9, m.contract)
	start := uint64(x.l.Latest())
	do := func(sender int, signature string, more ...[]byte) simulation.TxnGroupResult {
		x.t.Helper()
		args := m.about(valarManager, valarValidator, 9, 7)
		if signature == boardConfirm || signature == boardRemove || signature == boardLeave {
			args = args[1:]
		}
		return x.good(m.ask(sender, signature, append(args, more...)...)...)
	}
	keys := slices.Concat(words(start, start+50, 77), bytes.Repeat([]byte{1}, 128), a[valarStaker][:])
	m.notes(do(valarOperator, boardSubmit, keys), who, "Node has been prepared for you to stake.")
	do(valarManager, boardConfirm)
	x.until(start + 10)
	x.says(do(valarPoor, boardClaim), words(18, 2, uint64(id)))
	m.notes(do(valarPoor, boardSoon), who, "Your contract to stake with a node runner is expiring. Consider extending it!")
	x.until(start + 51)
	m.notes(do(valarPoor, boardExpired), who, "Your contract to stake with a node runner has ended.")
	x.bad(m.ask(valarPoor, boardClaim, m.about(valarManager, valarValidator, 9, 7)...)...)
	do(valarManager, boardRemove)
	m.userBox(valarManager, 0, 9, 0)
	m.contract = 0

	if token {
		x.says(x.good(m.ask(valarValidator, boardEarned, one, word(7), word(uint64(id)))...), word(4590))
		x.good(m.ask(valarValidator, boardClose, one, word(7), word(uint64(id)))...)
	}
	x.good(m.ask(valarValidator, boardEarned, one, word(7), word(0))...)
	x.good(m.ask(valarValidator, boardDelete, one, word(7))...)
	m.userBox(valarValidator, 0, 7, 0)
	if left := x.account(m.ad.Address()); left.MicroAlgos.Raw != 0 || left.TotalBoxes != 0 {
		x.t.Fatal("the ad left something")
	}
	m.ad = 0
	for _, each := range []int{valarValidator, valarManager, valarPoor} {
		x.good(m.ask(each, boardDropUser)...)
	}
	x.keeps(map[string]any{"dll__val": make([]byte, 72), "dll__del": make([]byte, 72)})
	x.good(m.ask(valarLeader, boardIncome, word(uint64(id)))...)
	x.good(m.ask(valarLeader, boardIncome, word(0))...)
	if left := x.account(x.id.Address()); left.MicroAlgos != left.MinBalance(config.Consensus[x.proto].BalanceRequirements()) || left.Assets[x.fees].Amount != 0 {
		x.t.Fatal("income")
	}
	x.good(m.ask(valarOwner, boardSuspend)...)
	x.good(m.ask(valarOwner, boardMigrate, word(12345))...)
	x.keeps(map[string]any{"state": []byte{4}, "app_id_new": 12345})
}

// lists walks both lists of users from end to end.
func (m *market) lists(users map[int]string) {
	m.t.Helper()
	for _, role := range []string{"val", "del"} {
		list := []byte(m.state()["dll__"+role].Bytes)
		before, at := make([]byte, 32), list[8:40]
		count := 0
		for ; !bytes.Equal(at, make([]byte, 32)); count++ {
			b := m.box(string(at))
			if len(b) != 964 || string(b[:12]) != role+"_dll__"+role || !bytes.Equal(b[12:44], before) {
				m.t.Fatalf("%s: broken list %x", m.arm, b)
			}
			before, at = at, b[44:76]
		}
		for _, kind := range users {
			if kind[:3] == role {
				count--
			}
		}
		if count != 0 || !bytes.Equal(before, list[40:]) {
			m.t.Fatalf("%s: list %s is %x, %d too many", m.arm, role, list, count)
		}
	}
}

// boardRandom lets users come and go while ads and contracts of others run.
func boardRandom(x *valarWorld, seed uint64, ad, contract []byte) {
	r := rand.New(rand.NewPCG(seed, 851))
	m := openMarket(x, ad, contract, seed%2 == 1)
	type hired struct {
		id           basics.AppIndex
		place, offer int
		start        uint64
	}
	users, passed := map[int]string{}, map[string]int{}
	pick := func(n ...int) int { return n[r.IntN(len(n))] }
	join := func(who int, role string) {
		fee := map[string]uint64{"val_": 1000, "del_": 2000}[role]
		if x.step(m.paid(userDeposit+fee, who, boardJoinUser, []byte(role))...) {
			users[who] = role
			passed[boardJoinUser]++
		}
		m.lists(users)
	}
	join(valarValidator, "val_")
	join(valarManager, "del_")
	offers := []basics.AppIndex{m.offer(valarValidator, 1), m.offer(valarValidator, 2)}
	var contracts []hired
	for range 150 {
		if r.IntN(3) == 0 {
			who := pick(valarStaker, valarPartner, valarPoor, valarIdle)
			if users[who] == "" {
				join(who, []string{"val_", "del_"}[r.IntN(2)])
			} else if x.step(m.ask(who, boardDropUser)...) {
				delete(users, who)
				passed[boardDropUser]++
				m.lists(users)
			}
			continue
		}
		if len(contracts) == 0 || r.IntN(6) == 0 {
			offer, place := r.IntN(2), pick(0, 1, 2, 3, 109)
			m.ad = offers[offer]
			g := x.run(fmt.Sprintf("%04d", len(x.records)), m.hire(valarManager, valarValidator, offer+1, place, 5605)...)
			if g.FailureMessage == "" {
				id := firstCreated(g)
				x.addrs = append(x.addrs, id.Address())
				contracts = append(contracts, hired{id, place, offer, uint64(x.l.Latest())})
				passed[boardContract]++
			}
			continue
		}
		at := len(contracts) - 1
		if r.IntN(3) == 0 {
			at = r.IntN(len(contracts))
		}
		c := contracts[at]
		m.ad, m.contract = offers[c.offer], c.id
		args := m.about(valarManager, valarValidator, c.place, c.offer+1)
		if r.IntN(10) == 0 {
			args[pick(2, 5)] = word(uint64(pick(0, 1, 2, 110)))
		}
		sender := valarPoor
		signature := []string{boardSubmit, boardSubmit, boardConfirm, boardConfirm, boardClaim, boardLimits, boardNoYes, boardNoKeys, boardNoPay, boardSuspends, boardExpired, boardLeave, boardRemove, boardRemove, boardSoon, boardEarned}[r.IntN(16)]
		switch signature {
		case boardSubmit:
			sender = valarOperator
			args = append(args, slices.Concat(words(c.start, c.start+50, 77), bytes.Repeat([]byte{1}, 128), x.addrs[valarStaker][:]))
		case boardConfirm, boardLeave, boardRemove:
			sender, args = valarManager, args[1:]
		case boardEarned:
			sender, args = valarValidator, [][]byte{{1}, word(uint64(c.offer + 1)), word(uint64(pick(0, int(m.token))))}
		}
		switch r.IntN(10) {
		case 0:
			x.step(x.transfer(valarStaker, x.addrs[valarOwner], x.gate, uint64(pick(0, 1))))
		case 1:
			x.step(x.transfer(valarOwner, x.addrs[valarStaker], x.gate, uint64(pick(1, 5))))
		case 2:
			x.step(x.freeze([]basics.Address{x.id.Address(), m.ad.Address(), c.id.Address()}[r.IntN(3)], x.fees, r.IntN(2) == 0))
		}
		if x.step(m.ask(sender, signature, args...)...) {
			passed[signature]++
			if signature == boardRemove {
				contracts = slices.Delete(contracts, at, at+1)
			}
		}
		m.contract = 0
	}
	if len(passed) < 6 {
		x.t.Fatal("too few methods", passed)
	}
}
