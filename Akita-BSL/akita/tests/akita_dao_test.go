//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

const (
	conActions = "(uint8,byte[])[]"

	conPartial  = "partiallyInitialize()void"
	conInit     = "initialize()void"
	conSetup    = "setup(string,byte[32])uint64"
	conPropose  = "newProposal(pay,byte[36],(uint8,byte[])[])uint64"
	conEdit     = "editProposal(uint64,byte[36],(uint8,byte[])[])void"
	conEditPaid = "editProposalWithPayment(pay,uint64,byte[36],(uint8,byte[])[])void"
	conDelete   = "deleteProposal(uint64)void"
	conSubmit   = "submitProposal(uint64)void"
	conVote     = "voteProposal(pay,uint64,uint8)void"
	conFinal    = "finalizeProposal(uint64)void"
	conExecute  = "executeProposal(uint64)void"
	conDrop     = "deleteProposalVotes(uint64,address[])void"
	conSetCost  = "setupCost()uint64"
	conCost     = "proposalCost((uint8,byte[])[])(uint64,uint64,uint64,uint64,uint64,uint64,uint64)"
	conGet      = "getProposal(uint64)(uint8,byte[36],(uint64,uint64,uint64),address,uint64,uint64,uint64,(uint8,byte[])[])"
	conRun      = "mustGetExecution(byte[32])(uint64,uint64)"
	conOpUp     = "opUp()void"

	conRuleset = "(uint64,uint64,uint64,uint64,uint64)"
	conShares  = "((uint64,string),uint8,uint64)[]"

	conMake = "newAccount(pay,address,address,string,address,byte[32],string,uint64,uint64[],(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)[])uint64"
)

// The kinds of actions, by the first number, and the data of each.
var conKinds = map[byte]string{
	10: "(uint64,byte[32],byte[32][],uint64,uint64)",
	20: "(uint64,address,string,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,uint64,uint64,uint64,uint64,uint64,string,(uint64,uint8,uint64,uint64,uint64,bool)[])",
	21: "(string,uint64,address,string,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,uint64,uint64,uint64,uint64,uint64,string,(uint64,uint8,uint64,uint64,uint64,bool)[])",
	30: "(uint64,string,byte[32],byte[32][],uint64,uint64)",
	31: "(byte[32])",
	40: "(uint64,address,string)",
	41: "(string,uint64,address,string)",
	50: "(string,(uint64,uint8,uint64,uint64,uint64,bool)[])",
	60: "(string,uint64[])",
	70: "(string,address)",
	71: "(string)",
	80: "(string,byte[])",
}

var conLists = []string{"aal", "sal", "pal", "oal", "wallet_fees", "social_fees", "staking_fees", "subscription_fees", "nft_fees", "swap_fees", "akita_assets", "revenue_splits"}

var conRules = []string{"upgrade_app_ps", "add_plugin_ps", "remove_plugin_ps", "add_allowance_ps", "remove_allowance_ps", "new_escrow_ps", "update_fields_ps"}

// conStakes is a stand that can have another answer for one asset.
var conStakes = strings.Replace(xgovStand, "int 0\ntxna ApplicationArgs 0\napp_global_get_ex\nassert\n", `txn NumAppArgs
int 3
==
bz general
int 0
txna ApplicationArgs 0
txna ApplicationArgs 2
concat
app_global_get_ex
bnz found
pop
general:
int 0
txna ApplicationArgs 0
app_global_get_ex
assert
found:
`, 1)

// councils has the DAO and what it calls. The wallet stands for all methods of
// a smart wallet.
type councils struct {
	*akitaWorld
	revision                          int
	home, staking, validator, factory basics.AppIndex
	escrows, agent, carrier           basics.AppIndex
	first, second                     uint64 // the assets, which nobody looks at
	names                             []string
	lease                             []byte
	more                              int // calls that only bring budget
}

func newCouncils(w *world, revision int) *councils {
	x := &councils{akitaWorld: newAkita(w), revision: revision, first: 71, second: 72, lease: bytes.Repeat([]byte{7}, 32)}
	w.id = 1
	x.home = x.standOf(akitaLong)
	x.wallet = x.home
	x.validator, x.factory, x.escrows, x.carrier = x.stands(), x.stands(), x.stands(), x.stands()
	x.staking = x.standOf(conStakes)
	x.agent = x.akitaWorld.agent()
	w.id = 0
	x.signed()
	x.answers(x.validator, "validateActions(uint64,(uint8,byte[])[])void", nil)
	x.answers(x.factory, "cost()uint64", slices.Concat([]byte(ok4), word(500_000)))
	x.answers(x.factory, conMake, slices.Concat([]byte(ok4), word(uint64(x.home))))
	x.answers(x.factory, "updateWallet(uint64)void", nil)
	x.answers(x.escrows, daoGetEscrow, slices.Concat([]byte(ok4), dynamic(nil)))
	x.staked(5_000_000, 1<<33, 9_000_000)
	x.totals(100, 200)
	for _, signature := range []string{"arc58_removeExecutionKey(byte[32])void", "arc58_addExecutionKey(byte[32],byte[32][],uint64,uint64)void", accAdd, accAddNamed, accRemove, accRemoveNamed, accAllow, accForbid} {
		x.answers(x.home, signature, nil)
	}
	if revision == 1 {
		x.answers(x.home, "arc58_newEscrow(string)uint64", slices.Concat([]byte(ok4), word(5)))
		x.answers(x.home, "arc58_toggleEscrowLock(string)(uint64,bool)", append([]byte(ok4), make([]byte, 9)...))
	} else {
		x.answers(x.home, "arc58_newEscrow(string,address)uint64", slices.Concat([]byte(ok4), word(5)))
		x.answers(x.home, "arc58_toggleEscrowLock(string)(uint64,address,bool)", append([]byte(ok4), make([]byte, 41)...))
	}
	x.knows(map[string]bool{})
	return x
}

func (x *councils) infoSig() string {
	return map[int]string{1: "getInfo(address,(uint64,uint8))(uint64,uint64,uint64)", 2: "getInfo(address,(uint64,uint8))(uint64,uint64,uint64,uint64)"}[x.revision]
}

func (x *councils) totalSig() string {
	return map[int]string{1: "getTotals(uint64[])(uint64,uint64)[]", 2: "getTotals(uint64[])(uint64,uint64,uint64)[]"}[x.revision]
}

// staked is what everybody has staked of both assets, and until when.
func (x *councils) staked(amount, until, other uint64) {
	x.answers(x.staking, x.infoSig(), slices.Concat([]byte(ok4), words(amount, other, until, 4)[:16+x.revision*8]))
}

// stakes is what everybody has staked of one asset.
func (x *councils) stakes(coin, amount, until uint64) {
	x.set(x.staking, string(unhex(method(x.infoSig())))+string(word(coin))+"\x28", slices.Concat([]byte(ok4), words(amount, 0, until, 4)[:16+x.revision*8]))
}

// totals is what all have staked, in whole units.
func (x *councils) totals(first, second uint64) {
	raw := slices.Concat([]byte(ok4), []byte{0, 2}, words(first, 1, second, 2))
	if x.revision == 2 {
		raw = slices.Concat([]byte(ok4), []byte{0, 2}, words(1, 2, first*1_000_000, 3, 4, second*1_000_000))
	}
	x.answers(x.staking, x.totalSig(), raw)
}

// long stores an answer of the wallet of any length.
func (x *councils) long(signature string, raw []byte) {
	x.t.Helper()
	key, n := string(unhex(method(signature))), min(len(raw), 100)
	x.set(x.home, key, slices.Concat([]byte{}, raw[:n]))
	x.set(x.home, key+"+", nil)
	if n < len(raw) {
		x.set(x.home, key+"+", raw[n:])
	}
}

// knows sets what the wallet has: a plugin, a name, an escrow, allowances and an
// execution key. Only the first revision asks.
func (x *councils) knows(has map[string]bool) {
	x.t.Helper()
	info := func(on bool) []byte {
		row := accRow{byKey: true, valid: 1 << 40}
		if on {
			row.start = 9
		}
		raw := encode(x.t, accPluginRow, []any{uint64(0), byte(0), row.valid, uint64(0), []any{}, false, false, true, false, false, uint64(0), row.start})
		return slices.Concat([]byte(ok4), []byte{0, 1, 0, 2}, raw)
	}
	x.long(accGetPlugins, info(has["plugin"]))
	x.long(accGetNamed, info(has["name"]))
	x.long("arc58_getEscrows(string[])(uint64,bool)[]", slices.Concat([]byte(ok4), []byte{0, 1}, word(map[bool]uint64{true: 4}[has["escrow"]]), []byte{0}))
	one := func(on bool) []byte {
		return accAllowance{start: map[bool]uint64{true: 3}[on]}.bytes()
	}
	x.long(accGetAllow, slices.Concat([]byte(ok4), []byte{0, 2}, one(has["allowance"]), one(has["allowance"] || has["some"])))
	groups := []any{}
	if has["key"] {
		groups = append(groups, make([]byte, 32))
	}
	x.long(accGetKeys, slices.Concat([]byte(ok4), encode(x.t, "(byte[32][],uint64,uint64)[]", []any{[]any{groups, uint64(1), uint64(2)}})))
}

// conRule has the numbers of a kind of proposal: the fee, the power to propose it,
// how long the vote takes, how many have to take part and to agree.
func conRule(fee, power, duration, quorum, acceptance uint64) []byte {
	return words(fee, power, duration, quorum, acceptance)
}

// start stores a DAO in one of its phases.
func (x *councils) start(phase byte, change map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	state := map[string]any{
		"version": []byte("1.0"), "initialized": []byte{phase}, "wallet": uint64(x.home), "proposal_action_limit": uint64(6), "content_policy": bytes.Repeat([]byte{1}, 36), "min_rewards_impact": uint64(100),
		"aal": words(uint64(x.staking), 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, uint64(x.factory)), "sal": words(1, 2, 3, 4), "pal": words(1, 2, uint64(x.agent)), "oal": words(1, 2, 3, uint64(x.escrows), 5, 6, uint64(x.validator)),
		"wallet_fees": words(1, 2), "akita_assets": words(x.first, x.second), "revenue_splits": []byte{0, 0}, "proposal_id": uint64(1),
		"remove_execute_plugin_ps": conRule(3, 3, 3000, 3000, 3000), "toggle_escrow_lock_ps": conRule(8, 8, 8000, 8000, 8000),
	}
	for i, name := range conRules {
		state[name] = conRule(uint64(i+1)*1000, uint64(i+1)*100, uint64(i+1)*1000, uint64(i+1)*10_000, uint64(i+1)*7_000)
	}
	x.seed(basics.StateSchema{NumUint: 5, NumByteSlice: 59}, changed(state, change), 50_000_000, boxes)
	x.names = nil
}

// action is one action. The data can be empty.
func (x *councils) action(kind byte, values ...any) []any {
	t := conKinds[kind]
	if kind == 70 && x.revision == 1 {
		t, values = "(string)", values[:1]
	}
	if t == "" {
		return []any{kind, []byte{}}
	}
	return []any{kind, encode(x.t, t, values)}
}

func (x *councils) actions(list ...[]any) []byte {
	all := []any{}
	for _, a := range list {
		all = append(all, any(a))
	}
	return encode(x.t, conActions, all)
}

// newPlugin is the data of the action that adds a plugin.
func (x *councils) newPlugin(name *string, plugin uint64, escrow string, flags byte, methods, allowances int) []any {
	who := x.addrs[akitaOther]
	list, more := []any{}, []any{}
	for i := range methods {
		list = append(list, []any{[]byte{'m', 0, 0, byte(i)}, uint64(i)})
	}
	for i := range allowances {
		more = append(more, []any{uint64(i), byte(1), uint64(2), uint64(3), uint64(4), i%2 == 1})
	}
	on := func(i int) bool { return flags>>i&1 == 1 }
	values := []any{plugin, who[:], escrow, byte(5), uint64(6), uint64(7), list, on(0), on(1), on(2), on(3), uint64(10), uint64(20), uint64(30), uint64(4000), uint64(5000), "a link", more}
	if name == nil {
		return x.action(20, values...)
	}
	return x.action(21, append([]any{*name}, values...)...)
}

// samples has actions of every kind.
func (x *councils) samples() [][]any {
	name, none := "boss", ""
	who, groups := x.addrs[akitaUser], []any{x.lease, make([]byte, 32)}
	rent := []any{[]any{uint64(1), byte(2), uint64(3), uint64(4), uint64(5), true}, []any{uint64(2), byte(1), uint64(3), uint64(4), uint64(5), false}}
	return [][]any{
		x.action(10, uint64(5), x.lease, groups, uint64(8), uint64(9)), x.newPlugin(nil, 60, "rent", 0b0010, 2, 2), x.newPlugin(nil, 61, "", 0b1101, 0, 1), x.newPlugin(&name, 62, "rent", 0b0111, 1, 0), x.newPlugin(&none, 63, "", 0, 0, 0),
		x.action(30, uint64(60), "rent", x.lease, groups, uint64(8), uint64(9)), x.action(31, x.lease), x.action(40, uint64(60), who[:], "rent"), x.action(41, name, uint64(62), who[:], "rent"), x.action(41, "", uint64(60), who[:], ""),
		x.action(50, "rent", rent), x.action(60, "rent", []any{uint64(1), uint64(2)}), x.action(70, "rent", who[:]), x.action(71, "rent"), x.action(80, "content_policy", bytes.Repeat([]byte{3}, 36)),
		x.action(80, "min_rewards_impact", word(7)), x.action(80, "nft_fees", words(3, 4)), x.action(80, "upgrade_app_ps", conRule(1, 2, 3, 4000, 5000)), x.action(90),
	}
}

// rulesBox names the box with the rules of a plugin.
func rulesBox(plugin uint64, escrow string) string {
	return "p" + string(slices.Concat(word(plugin), []byte{0, 10}, dynamic([]byte(escrow))))
}

func (x *councils) needs(names ...string) { x.names = append(x.names, names...) }

func proposalName(id uint64) string { return "l" + string(word(id)) }

func voteName(id uint64, who basics.Address) string { return "v" + string(word(id)) + string(who[:]) }

// with puts calls of another application before the group that name everything.
func (x *councils) with(group ...tx.Transaction) []tx.Transaction {
	names := append(x.names, "x"+string(x.lease), rulesBox(60, "rent"), rulesBox(61, ""), rulesBox(62, "rent"), rulesBox(63, ""), rulesBox(60, ""))
	x.names = nil
	carrier := func() tx.Transaction {
		a := x.app(akitaStranger, "")
		a.ApplicationID, a.ApplicationArgs, a.Fee.Raw = x.carrier, nil, 1000
		return a
	}
	first := carrier()
	first.ForeignApps = []basics.AppIndex{x.id, x.home, x.staking, x.validator, x.factory, x.escrows, x.agent, x.dao}
	all := []tx.Transaction{first}
	slices.Sort(names)
	for part := range slices.Chunk(slices.Compact(names), 7) {
		a := carrier()
		a.ForeignApps = []basics.AppIndex{x.id}
		for _, name := range part {
			a.Boxes = append(a.Boxes, tx.BoxRef{Index: 1, Name: []byte(name)})
		}
		all = append(all, a)
	}
	for range x.more {
		all = append(all, carrier())
	}
	return append(all, group...)
}

func (x *councils) tries(group ...tx.Transaction) bool { return x.step(x.with(group...)...) }

func (x *councils) yes(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	return x.good(x.with(group...)...)
}

func (x *councils) no(group ...tx.Transaction) {
	x.t.Helper()
	x.bad(x.with(group...)...)
}

func (x *councils) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 40_000
	return a
}

var conPolicy = bytes.Repeat([]byte{8}, 36)

// price is what these actions cost, and what stays back for boxes.
func (x *councils) price(raw []byte) uint64 {
	x.t.Helper()
	r := x.yes(x.call(akitaStranger, conCost, raw))
	logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	return binary.BigEndian.Uint64([]byte(logs[len(logs)-1][4:]))
}

// proposes makes a proposal of the user, with this payment.
func (x *councils) proposes(from int, raw []byte, paid uint64) []tx.Transaction {
	id := x.account(x.addrs[akitaOwner]).AppParams[x.id].GlobalState["proposal_id"].Uint
	x.needs(proposalName(id), proposalName(id+1))
	return []tx.Transaction{x.pay(from, paid), x.call(from, conPropose, conPolicy, raw)}
}

func (x *councils) one(from int, signature string, id uint64, args ...[]byte) tx.Transaction {
	x.needs(proposalName(id))
	return x.call(from, signature, append([][]byte{word(id)}, args...)...)
}

func (x *councils) votes(from int, id uint64, choice byte) []tx.Transaction {
	x.needs(proposalName(id), voteName(id, x.addrs[from]))
	return []tx.Transaction{x.pay(from, 22_500), x.call(from, conVote, word(id), []byte{choice})}
}

// conRow is a proposal in its box.
type conRow struct {
	state                 byte
	yes, no, abstain      uint64
	creator               basics.Address
	opened, created, paid uint64
	actions               []byte
}

func (r conRow) bytes() []byte {
	return slices.Concat([]byte{r.state}, conPolicy, words(r.yes, r.no, r.abstain), r.creator[:], words(r.opened, r.created, r.paid), []byte{0, 119}, r.actions)
}

// born creates a DAO: the first revision without a method.
func (x *councils) born(args ...[]byte) tx.Transaction {
	if x.revision == 1 {
		a := x.create(5, 59, 0, 0, "")
		a.ApplicationArgs, a.ExtraProgramPages = nil, 3
		return a
	}
	if args == nil {
		args = x.birth()
	}
	a := x.create(5, 59, 0, 0, method(x.creates()), args...)
	a.ExtraProgramPages = 3
	return a
}

func (x *councils) creates() string {
	numbers := func(n int) string { return "(uint64" + string(bytes.Repeat([]byte(",uint64"), n-1)) + ")" }
	rules := "(" + conRuleset + string(bytes.Repeat([]byte(","+conRuleset), 8)) + ")"
	return "create(string,uint64,byte[36],uint64," + numbers(26) + "," + numbers(33) + "," + rules + "," + conShares + ")void"
}

func (x *councils) birth() [][]byte {
	count := func(from, n uint64) []byte {
		raw := []byte{}
		for i := range n {
			raw = append(raw, word(from+i)...)
		}
		return raw
	}
	shares := encode(x.t, conShares, []any{[]any{[]any{uint64(4), "rent"}, byte(20), uint64(90)}, []any{[]any{uint64(5), ""}, byte(30), uint64(1)}})
	apps := count(1000, 26)
	copy(apps[176:], word(uint64(x.factory)))
	return [][]byte{dynamic([]byte("1.0")), word(x.first), conPolicy, word(100), apps, count(2000, 33), count(3000, 45), shares}
}

const (
	akitaDAO1 = "e373e9afe868ecfcdd047722c7da6e7b0bd39b9c7e5ba59434dd81ff1a65cf21"
	akitaDAO2 = "a4a455c7f57d6834b0b9383063bd32999d4305c6064e9a16a74fb3485408c63b"
)

func akitaDAOTest(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-dao-", revision)
	p := newPilotIn(t, akitaTable, family, family, pair{audit(t, digest), audit(t, akitaEmpty)})
	run := func(name string, body func(x *councils)) {
		p.run(name, func(w *world) {
			x := newCouncils(w, revision)
			if slices.Contains([]string{"life", "propose", "execute", "updates"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	p.parallel(func() {
		run("life", conLife)
		run("create", conCreate)
		run("forms", conForms)
		run("absent", conAbsent)
		run("unnamed", conUnnamed)
		run("poor", conPoor)
		run("propose", conProposeTest)
		run("lists", conListsTest)
		run("votes", conVotesTest)
		run("finals", conFinals)
		run("execute", conExecuteTest)
		for part := range 4 {
			run(fmt.Sprint("cuts-", part), func(x *councils) { conCuts(x, part, 4) })
		}
		run("answers", conAnswers)
		run("updates", conUpdates)
		if revision == 1 {
			run("inspect", conInspect)
		}
		for seed := range uint64(3) {
			run(fmt.Sprint("random-", seed), func(x *councils) { conRandom(x, rand.New(rand.NewPCG(seed, 5))) })
		}
	})
	// The second factor of a ratio is a constant, and the version of a new DAO is
	// empty, so the original never finds something else there.
	p.done(map[int][]int{1: {672, 673}, 2: {807, 808, 1126, 1128, 1129}}[revision]...)
}

// conLife follows a DAO from its creation, with expected values.
func conLife(x *councils) {
	if x.revision == 2 {
		x.id = 0
		x.runAt(0, "create", x.born())
		x.good(x.pay(akitaOwner, 50_000_000))
		x.says(x.yes(x.call(akitaUser, conSetCost)), word(500_000))
		x.says(x.yes(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease)), word(uint64(x.home)))
		x.no(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
	} else {
		x.start(0, nil, nil)
	}
	x.no(x.call(akitaUser, conPartial))
	x.yes(x.call(akitaOwner, conPartial))
	x.no(x.call(akitaUser, conInit))
	x.yes(x.call(akitaOwner, conInit))
	x.start(2, nil, nil)
	impact := x.actions(x.action(80, "min_rewards_impact", word(7)), x.action(10, uint64(5), x.lease, []any{x.lease}, uint64(8), uint64(9)))
	price := x.price(impact)
	x.no(x.proposes(akitaUser, impact, price-1)...)
	x.says(x.yes(x.proposes(akitaUser, impact, price)...), word(1))
	x.no(x.one(akitaOther, conSubmit, 1))
	x.no(x.votes(akitaOther, 1, 10)...)
	x.yes(x.one(akitaUser, conSubmit, 1))
	x.yes(x.votes(akitaOther, 1, 20)...)
	x.yes(x.votes(akitaOther, 1, 10)...)
	x.yes(x.votes(akitaUser, 1, 10)...)
	x.no(x.one(akitaUser, conFinal, 1))
	x.jump(10_000)
	x.yes(x.one(akitaUser, conFinal, 1))
	if got := x.box(proposalName(1)); got[0] != 40 || !bytes.Equal(got[45:61], make([]byte, 16)) {
		x.t.Fatalf("%s: the proposal is %x", x.arm, got)
	}
	x.yes(x.one(akitaStranger, conExecute, 1))
	x.no(x.one(akitaStranger, conExecute, 1))
	x.says(x.yes(x.call(akitaStranger, conRun, x.lease)), words(1, 1))
	if got := x.account(x.addrs[akitaOwner]).AppParams[x.id].GlobalState["min_rewards_impact"].Uint; got != 7 {
		x.t.Fatal(x.arm, "the impact is", got)
	}
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	x.needs(voteName(1, user), voteName(1, other))
	x.yes(x.one(akitaStranger, conDrop, 1, accList(32, user[:], other[:])))
	x.yes(x.one(akitaUser, conDelete, 1))
}

func conCreate(x *councils) {
	x.id = 1
	other := x.app(4, "deadbeef")
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
		a := x.born()
		a.OnCompletion = oc
		x.runAt(0, "action.create", a, other)
	}
	for _, selector := range []string{"", "deadbeef", method(conInit), method(accUpdate), method(conOpUp)} {
		a := x.born()
		a.ApplicationArgs = append([][]byte{unhex(selector)}, a.ApplicationArgs...)
		x.runAt(0, "method.create", a, other)
		a.ApplicationArgs = nil
		x.runAt(0, "none.create", a, other)
	}
	if x.revision == 2 {
		none := x.born()
		none.ApplicationArgs = none.ApplicationArgs[:1]
		x.runAt(0, "few.create", none, other)
		args := x.birth()
		for i := range args {
			cuts := []int{0, 1, len(args[i]) - 1}
			if i == 0 || i == 7 {
				cuts = nil
				for n := range len(args[i]) {
					cuts = append(cuts, n)
				}
			}
			for _, n := range cuts {
				bad := slices.Clone(args)
				bad[i] = args[i][:n]
				x.runAt(0, "short.create", x.born(bad...), other)
				bad[i] = flipped(args[i], n, 1)
				x.runAt(0, "changed.create", x.born(bad...), other)
			}
			bad := slices.Clone(args)
			bad[i] = append(slices.Clone(args[i]), 0)
			x.runAt(0, "long.create", x.born(bad...), other)
			if i > 0 {
				x.runAt(0, "few.create", x.born(args[:i]...), other)
			}
		}
		bad := slices.Clone(args)
		bad[0] = dynamic(nil)
		x.runAt(0, "unnamed.create", x.born(bad...), other)
		bad[0], bad[7] = args[0], []byte{0, 0}
		x.runAt(0, "alone.create", x.born(bad...), other)
	}
	x.rooms(x.born(), other)
	x.id = 0
	x.runAt(0, "create", x.born())
	x.must("setup.fund", x.pay(akitaOwner, 1_000_000))
	x.tries(x.call(akitaOwner, conPartial))
	x.tries(x.call(akitaOwner, conPartial))
	x.tries(x.call(akitaOwner, conInit))
	x.tries(x.call(akitaOwner, conPartial))
	raw := x.actions(x.action(71, "a"))
	x.tries(x.call(akitaOwner, conCost, raw))
	x.tries(x.pay(akitaOwner, 0), x.call(akitaOwner, conPropose, conPolicy, raw))
	x.tries(x.call(akitaOwner, conSetCost))
	x.tries(x.app(akitaOwner, ""))
	bare := x.app(akitaOwner, "")
	bare.ApplicationArgs = nil
	x.tries(bare)
}

// conForms sends every method in all malformed forms.
// conSome has a proposal in every state, and a call of every method that fits.
func conSome(x *councils) (raw []byte, price uint64, rows map[string][]byte, all [][]tx.Transaction) {
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	raw = x.actions(x.action(71, "rent"), x.action(80, "aal", words(1, 2)))
	x.knows(map[string]bool{"escrow": true})
	rows = map[string][]byte{
		proposalName(1): conRow{state: 0, creator: user, paid: 1 << 40, actions: raw}.bytes(), proposalName(2): conRow{state: 20, creator: user, opened: x.now(), actions: raw}.bytes(),
		proposalName(3): conRow{state: 20, creator: user, actions: raw}.bytes(), proposalName(4): conRow{state: 40, creator: user, actions: raw}.bytes(), proposalName(5): conRow{state: 50, creator: user, actions: raw}.bytes(),
		proposalName(6): conRow{creator: user, actions: raw}.bytes(), proposalName(7): conRow{creator: user, actions: raw}.bytes(), voteName(4, other): append([]byte{10}, word(5)...), "x" + string(x.lease): words(1, 2),
	}
	x.start(2, map[string]any{"proposal_id": uint64(9)}, rows)
	price = x.price(raw)
	paid := func(amount uint64, a tx.Transaction) []tx.Transaction {
		return []tx.Transaction{x.pay(akitaUser, amount), a}
	}
	all = [][]tx.Transaction{
		{x.call(akitaOwner, conPartial)}, {x.call(akitaOwner, conInit)}, x.proposes(akitaUser, raw, price), {x.one(akitaUser, conEdit, 1, conPolicy, raw)}, paid(price, x.one(akitaUser, conEditPaid, 6, conPolicy, raw)),
		{x.one(akitaUser, conSubmit, 7)}, x.votes(akitaUser, 2, 10), {x.one(akitaUser, conFinal, 3)}, {x.one(akitaUser, conExecute, 4)}, {x.one(akitaUser, conDrop, 5, accList(32, other[:]))}, {x.one(akitaUser, conDelete, 1)},
		{x.call(akitaUser, conSetCost)}, {x.call(akitaUser, conCost, raw)}, {x.one(akitaUser, conGet, 5)}, {x.call(akitaUser, conRun, x.lease)}, {x.call(akitaUser, conOpUp)}, {x.byDAO(x.call(akitaUser, accUpdate, dynamic([]byte("2"))))},
		{x.call(akitaUser, "unknown()void")},
	}
	if x.revision == 2 {
		all = append(all, []tx.Transaction{x.call(akitaUser, conSetup, dynamic([]byte("n")), x.lease)})
	}
	return raw, price, rows, all
}

func conForms(x *councils) {
	create := x.create(0, 0, 0, 0, "")
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	raw, price, _, all := conSome(x)
	paid := func(amount uint64, a tx.Transaction) []tx.Transaction {
		return []tx.Transaction{x.pay(akitaUser, amount), a}
	}
	x.jump(10_000)
	for _, group := range all {
		x.needs(proposalName(1), proposalName(2), proposalName(3), proposalName(4), proposalName(5), proposalName(6), proposalName(7), proposalName(9), voteName(4, other), voteName(5, other), voteName(2, user))
		x.variants(create, x.with(group...)...)
		if len(group) == 2 { // no payment, or something else in its place
			x.step(group[1])
			x.needs(proposalName(2), proposalName(6), proposalName(9), voteName(2, user))
			x.tries(group[1])
			for _, change := range []func(a *tx.Transaction){func(a *tx.Transaction) { a.Receiver = user }, func(a *tx.Transaction) { a.Amount.Raw++ }, func(a *tx.Transaction) { a.Amount.Raw-- }} {
				a := group[0]
				change(&a)
				x.needs(proposalName(2), proposalName(6), proposalName(9), voteName(2, user))
				x.tries(a, group[1])
			}
		}
	}
	for id := range uint64(10) { // every state for every method
		for _, signature := range []string{conSubmit, conDelete, conFinal, conExecute, conGet} {
			x.tries(x.one(akitaOther, signature, id))
			x.tries(x.one(akitaUser, signature, id))
		}
		x.needs(voteName(id, other))
		x.tries(x.one(akitaUser, conDrop, id, accList(32, other[:])))
		x.tries(x.votes(akitaUser, id, 30)...)
		x.tries(x.one(akitaOther, conEdit, id, conPolicy, raw))
		x.tries(paid(price, x.one(akitaUser, conEditPaid, id, conPolicy, raw))...)
	}
	x.needs("x" + string(make([]byte, 32)))
	x.tries(x.call(akitaUser, conRun, make([]byte, 32)))
}

// conAbsent has each value of the state missing for each method and action, or an
// application that does not exist.
func conAbsent(x *councils) {
	_, _, rows, all := conSome(x)
	samples := x.samples()
	rows[rulesBox(60, "rent")] = conRule(4, 90, 3, 2000, 9000)
	for i, sample := range samples {
		rows[proposalName(uint64(100+i))] = conRow{state: 40, actions: x.actions(sample)}.bytes()
	}
	old := x.id
	x.start(2, map[string]any{"proposal_id": uint64(9)}, rows)
	first := x.id
	for i, group := range all {
		all[i] = x.moved(old, group)
	}
	// Those that change the state are the last ones.
	last := [][]tx.Transaction{all[8], all[0], all[1]}
	if x.revision == 2 {
		last = append(last, all[len(all)-1])
		all = all[:len(all)-1]
	}
	all = slices.Concat(all[2:8], all[9:])
	common := len(all)
	for _, sample := range samples {
		raw := x.actions(sample)
		all = append(all, []tx.Transaction{x.call(akitaUser, conCost, raw)}, x.proposes(akitaUser, raw, x.price(raw)))
	}
	for i := range samples {
		all = append(all, []tx.Transaction{x.one(akitaStranger, conExecute, uint64(100+i))})
	}
	all = append(all, last...)
	// Without an application the call of it creates one, for which it has no program.
	changes := []map[string]any{{"wallet": uint64(0)}, {"aal": make([]byte, 96)}, {"oal": make([]byte, 56)}, {"pal": make([]byte, 24)}, {"aal": []byte{}}}
	for _, key := range append(append([]string{"wallet", "version", "initialized", "proposal_id", "content_policy", "proposal_action_limit", "min_rewards_impact", "remove_execute_plugin_ps", "toggle_escrow_lock_ps", "akita_assets"}, conLists...), conRules...) {
		changes = append(changes, map[string]any{key: nil})
	}
	for _, change := range changes {
		if _, ok := change["proposal_id"]; !ok {
			change["proposal_id"] = uint64(9)
		}
		x.start(2, change, rows)
		x.jump(10_000)
		for i, group := range all {
			if i < common || i >= len(all)-len(last) {
				for id := range uint64(10) {
					x.needs(proposalName(id))
				}
				x.needs(voteName(4, x.addrs[akitaOther]), voteName(5, x.addrs[akitaOther]), voteName(2, x.addrs[akitaUser]))
			} else {
				if at := i - common - 2*len(samples); at >= 0 {
					x.needs(proposalName(uint64(100 + at)))
				}
				for id := range uint64(20) { // the next ones
					x.needs(proposalName(9 + id))
				}
				x.needs(proposalName(0), proposalName(1))
			}
			x.tries(x.moved(first, group)...)
		}
	}
}

// moved is a group for the DAO that has started last instead of an earlier one.
func (x *councils) moved(earlier basics.AppIndex, group []tx.Transaction) []tx.Transaction {
	group = slices.Clone(group)
	for i := range group {
		if group[i].Receiver == earlier.Address() {
			group[i].Receiver = x.id.Address()
		}
		if group[i].ApplicationID == earlier {
			group[i].ApplicationID = x.id
		}
	}
	return group
}

// conUnnamed leaves out one box after the other.
func conUnnamed(x *councils) {
	_, _, rows, all := conSome(x)
	first, user, other := x.id, x.addrs[akitaUser], x.addrs[akitaOther]
	for _, group := range all {
		begin := func() []tx.Transaction {
			x.start(2, map[string]any{"proposal_id": uint64(9)}, rows)
			x.jump(10_000)
			for id := range uint64(11) {
				x.needs(proposalName(id))
			}
			x.needs(voteName(2, user), voteName(5, other))
			return x.with(x.moved(first, group)...)
		}
		whole := begin()
		for i := range whole {
			for j := range whole[i].Boxes {
				less := slices.Clone(whole)
				less[i].Boxes = slices.Delete(slices.Clone(less[i].Boxes), j, j+1)
				if x.step(less...) {
					whole = begin()
				}
			}
		}
	}
}

// conProposeTest proposes all kinds of actions in all phases.
func conProposeTest(x *councils) {
	boxes := map[string][]byte{rulesBox(60, "rent"): conRule(4, 90, 3, 2000, 9000), rulesBox(60, ""): conRule(1<<63, 3, 3, 2000, 9000)}
	for phase := range byte(4) {
		x.start(phase, nil, boxes)
		for i, sample := range x.samples() {
			for _, has := range []map[string]bool{{}, {"plugin": true, "name": true, "escrow": true, "allowance": true, "key": true}, {"some": true}} {
				if x.revision == 2 && has["some"] {
					continue
				}
				x.knows(has)
				raw := x.actions(sample)
				for _, from := range []int{akitaOwner, akitaUser} {
					x.tries(x.call(from, conCost, raw))
					price := uint64(0)
					if r := x.world.run(fmt.Sprint(len(x.records), ".price"), x.with(x.call(from, conCost, raw))...); r.FailureMessage == "" {
						logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
						price = binary.BigEndian.Uint64([]byte(logs[len(logs)-1][4:]))
					}
					x.tries(x.proposes(from, raw, price)...)
					if i%5 == 0 {
						x.tries(x.proposes(from, raw, 0)...)
						x.tries(x.proposes(from, raw, price+1)...)
					}
				}
			}
		}
	}
	// Several actions: the strictest rules count.
	x.start(2, nil, boxes)
	x.more = 4
	x.knows(map[string]bool{"escrow": true, "name": true})
	lock, field, upgrade := x.action(71, "a"), x.action(80, "sal", []byte{}), x.action(10, uint64(5), x.lease, []any{x.lease}, uint64(8), uint64(9))
	long := x.action(80, "sal", bytes.Repeat([]byte{5}, 200))
	for _, list := range [][][]any{{}, {lock}, {lock, field}, {upgrade, lock, x.action(90)}, {field, field, field, lock, lock, upgrade}, {lock, lock, lock, lock, lock, lock, lock}, {long, long, long}, {x.action(1)}, {x.action(255), lock}} {
		raw := x.actions(list...)
		x.tries(x.call(akitaUser, conCost, raw))
		price := 400*uint64(len(raw)) + 60_000
		x.tries(x.proposes(akitaUser, raw, price)...)
		if len(list) == 0 || list[0][0] != byte(1) && list[0][0] != byte(255) {
			x.tries(x.proposes(akitaUser, raw, x.price(raw))...)
		}
	}
	// Changes of a draft, with and without another payment.
	x.start(2, nil, boxes)
	one, two := x.actions(lock), x.actions(lock, field, long)
	low, high := x.price(one), x.price(two)
	x.yes(x.proposes(akitaUser, one, low)...)
	x.yes(x.one(akitaUser, conEdit, 1, conPolicy, one))
	x.no(x.one(akitaUser, conEdit, 1, conPolicy, two))
	x.no(x.pay(akitaUser, 0), x.one(akitaUser, conEditPaid, 1, conPolicy, one))
	x.no(x.pay(akitaUser, high), x.one(akitaUser, conEditPaid, 1, conPolicy, two))
	x.yes(x.pay(akitaUser, high-low), x.one(akitaUser, conEditPaid, 1, conPolicy, two))
	x.no(x.pay(akitaUser, 0), x.one(akitaUser, conEditPaid, 1, conPolicy, one))
	x.yes(x.one(akitaUser, conEdit, 1, conPolicy, one))
	x.no(x.one(akitaOther, conEdit, 1, conPolicy, one))
	x.no(x.one(akitaUser, conEdit, 2, conPolicy, one))
	// The power to propose, by what somebody has staked and for how long.
	for _, after := range []uint64{1<<64 - 1, 0, 1, 86_400, 604_799, 604_800, 604_801, 86_400*8 - 1, 86_400 * 8, 86_400 * 365, 1 << 40, 1 << 62} {
		for _, amount := range []uint64{0, 364, 365, 1 << 30, 365_000_000, 40_000_000_000, 5_000_000_000_000, 1<<64 - 1} {
			x.staked(amount, x.now()+25+after, 0) // the call comes a block later
			x.tries(x.proposes(akitaUser, one, low)...)
		}
	}
	// The smaller power of the two assets counts.
	year := x.now() + 365*86_400
	for _, amounts := range [][2]uint64{{0, 1 << 50}, {1 << 50, 0}, {7_000_000, 1 << 50}, {1 << 50, 7_000_000}, {9_000_000, 8_500_000}, {8_500_000, 9_000_000}, {1 << 50, 1 << 51}, {1 << 51, 1 << 50}} {
		x.stakes(x.first, amounts[0], year)
		x.stakes(x.second, amounts[1], year)
		x.tries(x.proposes(akitaUser, one, low)...)
		x.start(2, map[string]any{"proposal_id": uint64(5)}, map[string][]byte{proposalName(1): conRow{state: 20, opened: x.now(), actions: one}.bytes()})
		x.tries(x.votes(akitaUser, 1, 10)...)
	}
	x.set(x.staking, string(unhex(method(x.infoSig())))+string(word(x.first))+"\x28", nil)
	x.set(x.staking, string(unhex(method(x.infoSig())))+string(word(x.second))+"\x28", nil)
	x.staked(5_000_000_000_000, x.now()+1<<30, 0)
	for _, assets := range [][]byte{words(0, 5), words(5, 0), words(0, 0), words(5, 6), word(5), nil} {
		x.start(2, map[string]any{"akita_assets": assets}, boxes)
		x.tries(x.proposes(akitaUser, one, low)...)
	}
	// Edges of the rules and the limit.
	for n := range 40 {
		x.start(2, map[string]any{"toggle_escrow_lock_ps": conRule(9, 8, 7, 6000, 5000)[:n]}, nil)
		x.tries(x.call(akitaUser, conCost, one))
	}
	for _, limit := range []uint64{0, 1, 2} {
		x.start(2, map[string]any{"proposal_action_limit": limit}, nil)
		x.tries(x.proposes(akitaUser, one, low)...)
		x.tries(x.proposes(akitaUser, x.actions(lock, lock), x.price(x.actions(lock, lock)))...)
	}
	for _, rule := range [][]byte{conRule(1<<64-1, 0, 0, 0, 0), conRule(1<<63, 1, 2, 3, 4), conRule(0, 1<<64-1, 0, 0, 0), nil, {1}, conRule(1, 2, 3, 4, 5)[:39], append(conRule(1, 0, 3, 4, 5), 9)} {
		x.start(2, map[string]any{"toggle_escrow_lock_ps": rule}, nil)
		x.tries(x.call(akitaUser, conCost, one))
		x.tries(x.call(akitaUser, conCost, x.actions(lock, lock)))
		x.tries(x.proposes(akitaUser, one, low)...)
	}
}

// conListsTest sends lists of actions with every place and count wrong.
func conListsTest(x *councils) {
	x.start(2, nil, map[string][]byte{rulesBox(60, "rent"): conRule(4, 90, 3, 2000, 9000)})
	for _, has := range []map[string]bool{{}, {"plugin": true, "name": true, "escrow": true, "allowance": true, "key": true}} {
		x.knows(has)
		for _, sample := range x.samples() {
			raw := x.actions(sample)
			body := 9 // where the data starts
			for at := range raw {
				if at >= body && at-body >= 2 && at-body < 200 && !slices.Contains([]int{8, 9, 40, 41, 42, 43, 59, 60, 61, 62, 63, 102, 103, 104, 105, 106}, at-body) {
					continue
				}
				for _, bits := range []byte{1, 0x80} {
					bad := flipped(raw, at, bits)
					x.tries(x.call(akitaUser, conCost, bad))
					x.tries(x.proposes(akitaUser, bad, 400*uint64(len(raw)-2)+54_500)...)
				}
			}
			for n := range len(raw) {
				if n < 14 || n%9 == 0 || n == len(raw)-1 {
					x.tries(x.proposes(akitaUser, raw[:n], 400*uint64(len(raw)-2)+54_500)...)
				}
			}
			x.tries(x.proposes(akitaUser, append(slices.Clone(raw), 0), 400*uint64(len(raw)-1)+54_500)...)
		}
	}
	x.knows(map[string]bool{"plugin": true, "name": true, "escrow": true, "allowance": true, "key": true})
	for _, action := range x.early() {
		raw := x.actions(action)
		r := x.world.run(fmt.Sprint(len(x.records), ".price"), x.with(x.call(akitaUser, conCost, raw))...)
		if r.FailureMessage != "" {
			continue
		}
		logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
		x.tries(x.proposes(akitaUser, raw, binary.BigEndian.Uint64([]byte(logs[len(logs)-1][4:])))...)
	}
	two := x.actions(x.action(71, "a"), x.action(80, "sal", words(1)))
	x.start(2, nil, map[string][]byte{proposalName(1): conRow{creator: x.addrs[akitaUser], actions: two}.bytes()})
	for at := range two {
		for _, bad := range [][]byte{flipped(two, at, 1), two[:at]} {
			x.tries(x.call(akitaUser, conCost, bad))
			x.tries(x.proposes(akitaUser, bad, 1<<20)...)
			x.needs(proposalName(1))
			x.tries(x.one(akitaUser, conEdit, 1, conPolicy, bad))
			x.needs(proposalName(1))
			x.tries(x.pay(akitaUser, 1<<20), x.one(akitaUser, conEditPaid, 1, conPolicy, bad))
		}
	}
}

// conEnds has proposals of which the vote ends 8,000 seconds from now, and 100
// and 200 seconds later: the second a second too early, the third too late.
func conEnds(now uint64, actions []byte) map[string][]byte {
	rows := map[string][]byte{}
	for id := range uint64(3) {
		rows[proposalName(id+1)] = conRow{state: 20, yes: 100, opened: now + id*100 + []uint64{0, 1<<64 - 1, 1}[id], actions: actions}.bytes()
	}
	return rows
}

// at lets the next group run at this time. The block before it takes 25 seconds.
func (x *councils) at(time uint64) {
	x.t.Helper()
	x.jump(time - x.now() - 25)
}

func conVotesTest(x *councils) {
	raw := x.actions(x.action(71, "rent"))
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	now := x.now()
	full := uint64(1<<64 - 1)
	rows := map[string][]byte{
		proposalName(1): conRow{state: 20, creator: user, opened: now, actions: raw}.bytes(), proposalName(2): conRow{state: 20, yes: full, no: full, abstain: full, opened: now, actions: raw}.bytes(),
		proposalName(3): conRow{state: 20, yes: 5, no: 6, abstain: 7, opened: now, actions: raw}.bytes(), proposalName(4): conRow{state: 20, opened: full, actions: raw}.bytes(),
		voteName(3, other): append([]byte{9}, word(5)...),
	}
	for i, choice := range []byte{10, 20, 30} {
		for j, power := range []uint64{5, 6, 7, 8} {
			id := uint64(10 + i*4 + j)
			rows[proposalName(id)] = conRow{state: 20, yes: 5, no: 6, abstain: 7, opened: now, actions: raw}.bytes()
			rows[voteName(id, user)] = append([]byte{choice}, word(power)...)
		}
	}
	for _, phase := range []byte{2, 1, 0} {
		x.start(phase, nil, rows)
		x.staked(365_000_000, now+1<<30, 0)
		for _, id := range []uint64{1, 2, 3, 4, 5} {
			for _, from := range []int{akitaUser, akitaOther} {
				for _, choice := range []byte{10, 20, 30, 0, 11, 255, 10} {
					x.tries(x.votes(from, id, choice)...)
				}
			}
		}
		for id := uint64(10); id < 22; id++ {
			for _, choice := range []byte{20, 10, 30, 20} {
				x.tries(x.votes(akitaUser, id, choice)...)
			}
		}
	}
	// The end of the vote, and power that is gone.
	now = x.now()
	rows = conEnds(now, raw)
	x.start(2, nil, rows)
	for id := range uint64(3) {
		x.at(now + 8000 + id*100)
		x.tries(x.votes(akitaUser, id+1, 10)...)
	}
	x.staked(0, now+1<<30, 0)
	x.tries(x.votes(akitaUser, 1, 20)...)
	x.start(2, map[string]any{"toggle_escrow_lock_ps": conRule(1, 1, full, 1, 1)}, rows)
	x.tries(x.votes(akitaUser, 1, 20)...)
}

func conFinals(x *councils) {
	raw := x.actions(x.action(71, "rent"))
	full := uint64(1<<64 - 1)
	for i, rule := range [][]byte{conRule(1, 1, 5, 50_000, 60_000), conRule(1, 1, 5, 100_000, 100_000), conRule(1, 1, 5, 100_001, 1), conRule(1, 1, full, 1, 1), conRule(1, 1, 0, 0, 0), conRule(1, 1, 5, 33_333, 66_666)} {
		for _, assets := range [][]byte{words(71, 72), words(0, 72), words(71, 0)} {
			votes := [][3]uint64{{0, 0, 0}, {50, 0, 0}, {49, 0, 0}, {60, 40, 0}, {59, 41, 0}, {0, 100, 0}, {0, 0, 100}, {100, 1, 0}, {1, 0, 99}, {66, 34, 0}, {67, 33, 0}, {full, 1, 0}, {full, 0, 1}, {0, full, 0}, {1 << 62, 1 << 61, 0}}
			rows := map[string][]byte{}
			for id, v := range votes {
				rows[proposalName(uint64(id+1))] = conRow{state: 20, yes: v[0], no: v[1], abstain: v[2], actions: raw}.bytes()
			}
			x.start(2, map[string]any{"toggle_escrow_lock_ps": rule, "akita_assets": assets}, rows)
			for id := range votes {
				if i == 0 && id%3 == 0 {
					x.totals(uint64(id*20), 100)
				} else if id%5 == 0 {
					x.totals(100, 99)
				} else {
					x.totals(300, 101)
				}
				x.tries(x.one(akitaStranger, conFinal, uint64(id+1)))
				x.tries(x.one(akitaStranger, conExecute, uint64(id+1)))
			}
		}
	}
	// The moment of the end.
	now := x.now()
	rows := conEnds(now, raw)
	rows[proposalName(4)] = conRow{state: 20, yes: 100, opened: full, actions: raw}.bytes()
	x.start(2, nil, rows)
	x.totals(100, 100)
	for id := range uint64(3) {
		x.at(now + 8000 + id*100)
		x.tries(x.one(akitaStranger, conFinal, id+1))
	}
	x.tries(x.one(akitaStranger, conFinal, 4))
}

// conExecuteTest runs actions of all kinds.
func conExecuteTest(x *councils) {
	run := func(boxes map[string][]byte, list ...[]any) bool {
		x.t.Helper()
		rows := maps.Clone(boxes)
		if rows == nil {
			rows = map[string][]byte{}
		}
		rows[proposalName(3)] = conRow{state: 40, actions: x.actions(list...)}.bytes()
		x.start(2, nil, rows)
		return x.tries(x.one(akitaStranger, conExecute, 3))
	}
	rules := map[string][]byte{rulesBox(60, "rent"): conRule(1, 2, 3, 4, 5), rulesBox(62, "rent"): conRule(1, 2, 3, 4, 5)}
	samples := x.samples()
	for _, sample := range samples {
		if !run(nil, sample) {
			x.t.Fatal(x.arm, "no execution of", sample[0])
		}
		run(rules, sample, samples[0])
	}
	run(nil)
	run(nil, samples[1], samples[5], samples[7], samples[10], samples[13], samples[14])
	name, longName := "x", "a rather long name of a plugin"
	for flags := range byte(16) {
		run(nil, x.newPlugin(nil, 60, []string{"", "rent"}[flags&1], flags, int(flags%4), int(flags%3)), x.newPlugin(&name, 61, "", flags, 1, 1))
	}
	run(nil, x.newPlugin(&longName, 60, "an escrow with a long name", 15, 9, 5))
	for _, kind := range []byte{0, 1, 72, 91, 255} {
		run(nil, []any{kind, []byte{1, 2, 3}}, x.action(80, "sal", []byte{}))
	}
	// What the wallet answers.
	escrow, lock := map[int][2]any{1: {"arc58_newEscrow(string)uint64", 8}, 2: {"arc58_newEscrow(string,address)uint64", 8}}[x.revision], map[int][2]any{1: {"arc58_toggleEscrowLock(string)(uint64,bool)", 9}, 2: {"arc58_toggleEscrowLock(string)(uint64,address,bool)", 41}}[x.revision]
	for i, method := range [][2]any{escrow, lock} {
		size := method[1].(int)
		for _, answer := range [][]byte{nil, []byte(ok4)[:3], []byte(ok4), append([]byte(ok4), make([]byte, size-1)...), append([]byte(ok4), make([]byte, size+1)...), append([]byte("oops"), make([]byte, size)...)} {
			x.answers(x.home, method[0].(string), answer)
			run(nil, samples[12+i])
		}
	}
}

// conPoor pays more and more for every call, until it is enough for each of the
// calls that the DAO makes.
func conPoor(x *councils) {
	_, _, rows, all := conSome(x)
	first := x.id
	for _, group := range all {
		x.start(2, map[string]any{"proposal_id": uint64(9)}, rows)
		x.jump(10_000)
		for id := range uint64(11) {
			x.needs(proposalName(id))
		}
		x.needs(voteName(2, x.addrs[akitaUser]), voteName(5, x.addrs[akitaOther]))
		x.poor(x.with(x.moved(first, group)...)...)
	}
	for _, sample := range x.samples() {
		raw := x.actions(sample)
		x.start(2, nil, map[string][]byte{rulesBox(60, "rent"): conRule(4, 90, 3, 2000, 9000), rulesBox(61, ""): conRule(4, 90, 3, 2000, 9000), proposalName(3): conRow{state: 40, actions: raw}.bytes()})
		x.poor(x.with(x.one(akitaStranger, conExecute, 3))...)
		for _, has := range []map[string]bool{{}, {"plugin": true, "name": true, "escrow": true, "allowance": true, "key": true}} {
			x.knows(has)
			x.poor(x.with(x.proposes(akitaUser, raw, x.price(raw))...)...)
		}
	}
}

// early has the actions with data in which all places point to its first bytes, so
// that nothing but the end of the data stops a program that reads it.
func (x *councils) early() [][]any {
	places := map[byte][]int{10: {40}, 30: {42}, 20: {40, 59, 102, 104}, 21: {0, 42, 61, 104, 106}, 40: {40}, 41: {0, 42}, 50: {0, 2}, 60: {0, 2}, 70: {0}, 71: {0}, 80: {0, 2}}
	var list [][]any
	done := map[byte]bool{}
	for _, sample := range x.samples() {
		kind, raw := sample[0].(byte), slices.Clone(sample[1].([]byte))
		if done[kind] {
			continue
		}
		done[kind] = true
		for _, at := range places[kind] { // or one place at the end and behind it
			for _, to := range []int{len(raw), len(raw) + 1, 0xffff} {
				bad := slices.Clone(raw)
				bad[at], bad[at+1] = byte(to>>8), byte(to)
				list = append(list, []any{kind, bad})
			}
		}
		for i, at := range places[kind] {
			raw[at], raw[at+1] = 0, byte(2*i)
		}
		for n := range min(len(raw), 112) {
			list = append(list, []any{kind, raw[:n]})
		}
	}
	return list
}

// conCuts runs actions with other fields and with data that is cut or changed,
// one of parts in this scenario.
func conCuts(x *councils, part, parts int) {
	var list [][]any
	for _, field := range append(append([]string{"content_policy", "proposal_action_limit", "min_rewards_impact", "remove_execute_plugin_ps", "toggle_escrow_lock_ps", "", "wallet", "aal2"}, conLists...), conRules...) {
		for _, value := range [][]byte{nil, {7}, word(9), bytes.Repeat([]byte{3}, 36), bytes.Repeat([]byte{4}, 100), bytes.Repeat([]byte{4}, 125), bytes.Repeat([]byte{4}, 128)} {
			list = append(list, x.action(80, field, value))
		}
	}
	samples := x.samples()
	// Data that is cut or has other places, as the first revision accepts it.
	for _, sample := range samples {
		raw := sample[1].([]byte)
		for n := range len(raw) {
			if n%5 == 0 || n < 12 || n > 40 && n < 64 || n > 100 && n < 110 || n > len(raw)-3 {
				list = append(list, []any{sample[0], raw[:n]})
			}
		}
		for _, at := range []int{0, 1, 2, 3, 8, 9, 40, 41, 42, 43, 44, 45, 59, 60, 61, 62, 63, 102, 103, 104, 105, 106, 107} {
			if at < len(raw) {
				list = append(list, []any{sample[0], flipped(raw, at, 1)}, []any{sample[0], flipped(raw, at, 0x40)})
			}
		}
	}
	list = append(list, x.early()...)
	// Each action has a proposal of its own. The DAO starts again after one that
	// has worked.
	mine := [][]any{}
	for i, action := range list {
		if i%parts == part {
			mine = append(mine, action)
		}
	}
	for some := range slices.Chunk(mine, 20) {
		rows := map[string][]byte{}
		for i, action := range some {
			rows[proposalName(uint64(i))] = conRow{state: 40, actions: x.actions(action)}.bytes()
		}
		fresh := false
		for i := range some {
			if !fresh {
				x.start(2, nil, rows)
			}
			fresh = !x.tries(x.one(akitaStranger, conExecute, uint64(i)))
		}
	}
}

// conAnswers has other applications that answer in wrong ways.
func conAnswers(x *councils) {
	raw := x.actions(x.action(71, "rent"))
	x.knows(map[string]bool{"escrow": true})
	user := x.addrs[akitaUser]
	rows := map[string][]byte{proposalName(1): conRow{state: 20, creator: user, opened: 0, yes: 9, actions: raw}.bytes()}
	x.start(2, nil, rows)
	price := x.price(raw)
	answers := func(n int) [][]byte {
		list := [][]byte{nil, []byte(ok4)[:2], []byte(ok4), append([]byte("oops"), make([]byte, n)...)}
		for _, size := range []int{n - 1, n + 1, n - 8, n + 8} {
			list = append(list, append([]byte(ok4), make([]byte, max(size, 0))...))
		}
		return list
	}
	for _, answer := range answers(16 + 8*x.revision) {
		x.answers(x.staking, x.infoSig(), answer)
		x.tries(x.proposes(akitaUser, raw, price)...)
	}
	size := 8 + 8*x.revision
	for _, answer := range append(answers(2+2*size), slices.Concat([]byte(ok4), []byte{0, 1}, make([]byte, size)), slices.Concat([]byte(ok4), []byte{0, 3}, make([]byte, 3*size)), []byte(ok4+"\x00\x00"), slices.Concat([]byte(ok4), []byte{0, 1}, make([]byte, 2*size))) {
		x.answers(x.staking, x.totalSig(), answer)
		x.tries(x.one(akitaUser, conFinal, 1))
	}
	x.staked(1<<40, 1<<33, 0)
	for _, answer := range answers(8) {
		x.answers(x.factory, "cost()uint64", answer)
		x.tries(x.call(akitaUser, conSetCost))
	}
	x.answers(x.factory, "cost()uint64", slices.Concat([]byte(ok4), word(500_000)))
	if x.revision == 2 {
		for _, wallet := range []any{nil, uint64(0), uint64(x.home)} {
			x.start(2, map[string]any{"wallet": wallet}, nil)
			x.tries(x.proposes(akitaUser, raw, price)...)
			for _, answer := range append(answers(8), slices.Concat([]byte(ok4), word(uint64(x.home)))) {
				x.answers(x.factory, conMake, answer)
				x.tries(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
			}
		}
		x.start(2, map[string]any{"wallet": nil}, nil)
		x.answers(x.factory, "cost()uint64", slices.Concat([]byte(ok4), word(1<<60)))
		x.tries(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
		x.answers(x.factory, "cost()uint64", nil)
		x.tries(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
	} else {
		// Who acts: the account of the sender's wallet.
		known := x.standAside()
		for _, stored := range []any{nil, user[:], x.addrs[akitaOther][:], []byte("short")} {
			x.set(known, "controlled_address", nil)
			if stored != nil {
				x.set(known, "controlled_address", stored)
			}
			for _, answer := range [][]byte{nil, []byte(ok4), []byte(ok4 + "\x00"), append([]byte(ok4), dynamic(nil)...), append([]byte(ok4), dynamic(word(0))...), append([]byte(ok4), dynamic(word(uint64(known)))...), append([]byte(ok4), dynamic([]byte{1, 2})...), append([]byte("oops"), dynamic(nil)...), append([]byte(ok4), dynamic(word(1<<40))...), append([]byte(ok4), 0, 9, 1)} {
				x.answers(x.escrows, daoGetEscrow, answer)
				for _, group := range [][]tx.Transaction{x.proposes(akitaUser, raw, price), x.votes(akitaUser, 1, 10), {x.one(akitaUser, conSubmit, 2)}, {x.one(akitaUser, conDelete, 2)}, {x.one(akitaUser, conEdit, 2, conPolicy, raw)}} {
					x.needs(proposalName(1), proposalName(2), voteName(1, user), voteName(1, x.addrs[akitaOther]))
					all := x.with(group...)
					all[0].ForeignApps[7] = known
					x.step(all...)
				}
			}
		}
	}
	for _, list := range []string{"aal", "oal"} {
		for _, n := range []int{0, 7, 24, 31, 48, 55, 88, 95, 96} {
			if x.revision == 2 {
				x.start(2, map[string]any{"wallet": nil, list: make([]byte, n)}, nil)
				x.tries(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
				if n == 0 {
					x.start(2, map[string]any{"wallet": nil, list: nil}, nil)
					x.tries(x.call(akitaUser, conSetup, dynamic([]byte("nick")), x.lease))
				}
			}
			x.start(2, map[string]any{list: make([]byte, n)}, rows)
			x.tries(x.proposes(akitaUser, raw, price)...)
			x.tries(x.one(akitaUser, conFinal, 1))
			x.tries(x.call(akitaUser, conSetCost))
		}
	}
}

// standAside is a stand that no list has.
func (x *councils) standAside() basics.AppIndex {
	x.t.Helper()
	defer x.aside()()
	id := x.stands()
	return id
}

func conUpdates(x *councils) {
	try := func(signs bool, args ...[]byte) {
		if x.updates(x.agent, signs, args...) {
			x.start(2, nil, nil)
		}
	}
	x.start(2, nil, nil)
	for _, args := range [][][]byte{{dynamic([]byte("3.0"))}, {nil}, {{0}}, {{0, 2, 1}}, {}, {dynamic(nil), nil}} {
		try(true, args...)
		try(false, args...)
	}
	for _, pal := range []any{words(1, 2, 3), words(1, 2), []byte{}, words(1, 2, uint64(x.agent), 4)} {
		x.start(2, map[string]any{"pal": pal}, nil)
		try(true, dynamic([]byte("3.0")))
	}
	for _, change := range []map[string]any{{"wallet": uint64(x.carrier)}, {"wallet": uint64(noSuchApp)}, {"wallet": uint64(0)}, {"wallet": nil}, {"pal": nil}, nil} {
		x.start(2, change, nil)
		names, selector := []basics.AppIndex{x.dao, x.wallet, noSuchApp}, unhex(method(accUpdate))
		x.updatesBy(x.agent, true, names, selector)
		x.updatesBy(x.agent, false, names, selector, dynamic([]byte("3.0")))
		x.updatesBy(x.agent, true, names, selector, dynamic([]byte("3.0")))
	}
	x.start(2, nil, nil)
	a := x.byDAO(x.call(akitaUser, accUpdate, dynamic([]byte("3"))))
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	x.tries(a)
}

// conInspect has a wallet that knows things or not, for the checks that the
// first revision makes itself.
func conInspect(x *councils) {
	x.start(2, nil, map[string][]byte{rulesBox(60, "rent"): conRule(4, 90, 3, 2000, 9000)})
	propose := func(sample []any) {
		raw := x.actions(sample)
		x.tries(x.proposes(akitaUser, raw, x.price(raw))...)
	}
	groups := []any{x.lease}
	for _, r := range [][2]uint64{{0, 5}, {5, 5}, {6, 5}, {4, 5}} {
		propose(x.action(10, uint64(5), x.lease, groups, r[0], r[1]))
	}
	propose(x.action(10, uint64(5), x.lease, []any{}, uint64(4), uint64(5)))
	for i, value := range [][]uint64{{1, 1, 1, 1001, 1001}, {0, 1000, 1, 100_000, 100_000}, {1, 0, 1, 2000, 2000}, {1, 1001, 1, 2000, 2000}, {1, 1, 0, 2000, 2000}, {1, 1, 1, 1000, 2000}, {1, 1, 1, 100_001, 2000}, {1, 1, 1, 2000, 1000}, {1, 1, 1, 2000, 100_001}} {
		propose(x.action(80, conRules[i%7], words(value...)))
		for _, flags := range []byte{0, 2} {
			who := x.addrs[akitaOther]
			propose(x.action(20, uint64(60), who[:], "rent", byte(5), uint64(6), uint64(7), []any{}, false, flags == 2, false, false, value[0], value[1], value[2], value[3], value[4], "", []any{}))
		}
	}
	for _, name := range append(append([]string{"", "wallet", "remove_execute_plugin_ps", "toggle_escrow_lock_ps", "content_policy", "proposal_action_limit", "min_rewards_impact"}, conLists...), conRules...) {
		for _, value := range [][]byte{nil, word(0), word(1), word(1000), word(1001), bytes.Repeat([]byte{1}, 36), bytes.Repeat([]byte{1}, 35), word(5)[1:], conRule(1, 1, 1, 2000, 2000), append(conRule(1, 1, 1, 2000, 2000), 1)} {
			propose(x.action(80, name, value))
		}
	}
	propose(x.action(50, "rent", []any{}))
	propose(x.action(60, "rent", []any{}))
	samples := x.samples()
	for i, sample := range samples {
		for _, has := range []map[string]bool{{"plugin": true}, {"name": true}, {"escrow": true}, {"allowance": true}, {"some": true}, {"key": true}} {
			x.knows(has)
			if i != 14 {
				propose(sample)
			}
		}
	}
	x.knows(map[string]bool{})
	// Answers of the wallet in other forms.
	info := func(change func(r *accRow)) []byte {
		row := accRow{byKey: true, valid: 1 << 40, start: 9}
		change(&row)
		return encode(x.t, accPluginRow, []any{uint64(0), byte(0), row.valid, uint64(0), []any{}, false, row.rounds, row.byKey, false, false, uint64(0), row.start})
	}
	now, round := x.now(), uint64(x.l.Latest())
	for _, change := range []func(r *accRow){func(*accRow) {}, func(r *accRow) { r.byKey = false }, func(r *accRow) { r.start = 0 }, func(r *accRow) { r.valid = now + 100 }, func(r *accRow) { r.valid = max(now, 1) - 1 }, func(r *accRow) { r.rounds, r.valid = true, round }, func(r *accRow) { r.rounds, r.valid = true, round+100 }} {
		x.long(accGetPlugins, slices.Concat([]byte(ok4), []byte{0, 1, 0, 2}, info(change)))
		propose(samples[5])
	}
	row := info(func(*accRow) {})
	keys := []byte{0, 1, 0, 2, 0, 18, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1}
	answers := map[string][]byte{accGetPlugins: append([]byte{0, 1, 0, 2}, row...), accGetNamed: append([]byte{0, 2, 0, 4, 0, 50}, append(row, row...)...), "arc58_getEscrows(string[])(uint64,bool)[]": append([]byte{0, 1}, make([]byte, 9)...), accGetAllow: append([]byte{0, 1}, make([]byte, 50)...), accGetKeys: keys}
	for i, signature := range []string{accGetPlugins, accGetNamed, "arc58_getEscrows(string[])(uint64,bool)[]", accGetAllow, accGetKeys} {
		raw := answers[signature]
		for _, answer := range [][]byte{nil, []byte(ok4)[:3], []byte(ok4), append([]byte("oops"), raw...), slices.Concat([]byte(ok4), raw, []byte{0}), append([]byte(ok4), raw...), append([]byte(ok4), raw[:len(raw)-1]...), append([]byte(ok4), 0, 0), append([]byte(ok4), raw[:3]...), append([]byte(ok4), raw[:12]...), append([]byte(ok4), flipped(raw, 1, 2)...), append([]byte(ok4), flipped(raw, 1, 1)...), append([]byte(ok4), flipped(raw, 3, 1)...), append([]byte(ok4), flipped(raw, 3, 0x40)...), append([]byte(ok4), 0, 1, 0, 2), append([]byte(ok4), 0, 1, 0, 4, 0, 0), append([]byte(ok4), 0, 1, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0)} {
			x.long(signature, answer)
			for _, at := range [][]int{{1, 5, 7}, {3, 8}, {12, 13}, {10, 11}, {6}}[i] {
				propose(samples[at])
			}
		}
	}
}

func conRandom(x *councils, rng *rand.Rand) {
	people := []int{akitaUser, akitaUser, akitaOther, akitaStranger, akitaOwner}
	x.start(byte(1+rng.IntN(2)), nil, nil)
	x.knows(map[string]bool{"escrow": true})
	samples := x.samples()
	for range 220 {
		from, id := people[rng.IntN(5)], 1+rng.Uint64N(4)
		list := [][]any{}
		for range 1 + rng.IntN(3) {
			list = append(list, samples[rng.IntN(len(samples))])
		}
		raw := x.actions(list...)
		switch rng.IntN(11) {
		case 0, 1:
			price := 400*uint64(len(raw)) + 60_000
			if r := x.world.run(fmt.Sprint(len(x.records), ".price"), x.with(x.call(from, conCost, raw))...); r.FailureMessage == "" {
				logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
				price = binary.BigEndian.Uint64([]byte(logs[len(logs)-1][4:]))
			}
			x.tries(x.proposes(from, raw, price)...)
		case 2:
			x.tries(x.one(from, conEdit, id, conPolicy, raw))
		case 3, 4:
			x.tries(x.one(from, conSubmit, id))
		case 5, 6:
			x.tries(x.votes(from, id, byte(10*(1+rng.IntN(3))))...)
		case 7:
			x.jump(rng.Uint64N(6000))
		case 8:
			x.tries(x.one(from, conFinal, id))
		case 9:
			x.tries(x.one(from, conExecute, id))
		case 10:
			who := x.addrs[from]
			x.needs(voteName(id, who))
			x.tries(x.one(from, conDrop, id, accList(32, who[:])))
			if rng.IntN(3) == 0 {
				x.tries(x.one(from, conDelete, id))
			}
			x.staked(rng.Uint64N(1<<40), x.now()+rng.Uint64N(1<<26), 0)
			x.totals(rng.Uint64N(1000), rng.Uint64N(1000))
		}
	}
}

func TestM1AkitaDAO1(t *testing.T) {
	akitaDAOTest(t, 1, akitaDAO1)
}

func TestM1AkitaDAO2(t *testing.T) {
	akitaDAOTest(t, 2, akitaDAO2)
}

// TestM1AkitaDAOLists compares what a call needs for lists of actions of every
// kind, as long as the arguments of a call can be: to ask for the price and to
// make a proposal.
func TestM1AkitaDAOLists(t *testing.T) {
	for revision, digest := range map[int]string{1: akitaDAO1, 2: akitaDAO2} {
		t.Run(fmt.Sprint("revision-", revision), func(t *testing.T) {
			family := fmt.Sprint("akita-dao-", revision)
			p := newPilotIn(t, akitaTable, family, family, pair{audit(t, digest), audit(t, akitaEmpty)})
			needs := map[string]map[string]int{"R2": {}, "TealGo": {}}
			p.run("lists", func(w *world) {
				x := newCouncils(w, revision)
				x.start(2, map[string]any{"proposal_action_limit": uint64(1000)}, map[string][]byte{rulesBox(60, "rent"): conRule(4, 90, 3, 2000, 9000), rulesBox(60, ""): conRule(5, 80, 3, 2000, 9000)})
				x.knows(map[string]bool{"plugin": true, "name": true, "escrow": true, "allowance": true, "key": true})
				kinds := x.samples()
				lists, all := map[string][]byte{"no actions": x.actions()}, x.actions(kinds...)
				for i := range len(kinds) + 1 {
					size, name := len(all)/len(kinds), "of all kinds"
					if i < len(kinds) {
						size, name = len(x.actions(kinds[i]))-2, fmt.Sprintf("of kind %d, sample %02d", kinds[i][0], i)
					}
					for n := 1; n*size <= 2000; n = max(n+1, n*5/4) {
						var list [][]any
						for at := range n {
							if i < len(kinds) {
								at = i
							}
							list = append(list, kinds[at%len(kinds)])
						}
						lists[fmt.Sprintf("%03d actions %s", n, name)] = x.actions(list...)
					}
				}
				measure := func(name string, group ...tx.Transaction) (int, error) {
					all := x.with(group...)
					n, e := x.world.needs(len(all)-1, all...)
					if e == nil {
						needs[x.arm][name] = n
					}
					return n, e
				}
				dues := map[string]uint64{}
				for _, name := range slices.Sorted(maps.Keys(lists)) {
					_, e := measure("price of "+name, x.call(akitaUser, conCost, lists[name]))
					if e != nil {
						t.Fatal(x.arm, name, e)
					}
					if needs["R2"]["price of "+name] < 12*700 { // or no group can bring this
						x.more = 13
						dues[name] = x.price(lists[name])
						x.more = 0
					}
				}
				// What an action adds must not be there yet, and what it removes must.
				for _, there := range []bool{false, true} {
					x.knows(map[string]bool{"plugin": there, "name": there, "escrow": there, "allowance": there, "key": there})
					for _, name := range slices.Sorted(maps.Keys(dues)) {
						x.needs(proposalName(1))
						_, e := measure("proposal of "+name, x.pay(akitaUser, dues[name]), x.call(akitaUser, conPropose, conPolicy, lists[name]))
						if e != nil && there && strings.HasPrefix(name, "001 of kind") && needs[x.arm]["proposal of "+name] == 0 {
							t.Error(x.arm, "no proposal of", name, e)
						}
					}
				}
			}, calm)
			sameNeeds(t, needs)
		})
	}
}
