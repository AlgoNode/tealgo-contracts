//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/crypto"
	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
	"github.com/algorand/go-algorand/protocol"
)

const (
	accPluginRow = "(uint64,uint8,uint64,uint64,(byte[4],uint64,uint64)[],bool,bool,bool,bool,bool,uint64,uint64)"

	accUpdate      = "update(string)void"
	accRegister    = "register(string)void"
	accDomain      = "setDomain(string)void"
	accRevocation  = "setRevocationApp(uint64)void"
	accDAO         = "setAkitaDAO(uint64)void"
	accNickname    = "setNickname(string)void"
	accAvatar      = "setAvatar(uint64)void"
	accBanner      = "setBanner(uint64)void"
	accBio         = "setBio(string)void"
	accSettings    = "setFactoryUpdateSettings(bool,bool)void"
	accAdmin       = "arc58_changeAdmin(address)void"
	accPluginAdmin = "arc58_pluginChangeAdmin(address)void"
	accVerify      = "arc58_verifyAuthAddress()void"
	accRekey       = "arc58_rekeyTo(address,bool)void"
	accAdd         = "arc58_addPlugin(uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"
	accAddNamed    = "arc58_addNamedPlugin(string,uint64,address,string,bool,uint8,uint64,uint64,(byte[4],uint64)[],bool,bool,bool,bool,bool)void"
	accAssign      = "assignDomain(address,string)void"
	accRemove      = "arc58_removePlugin(uint64,address,string)void"
	accRemoveNamed = "arc58_removeNamedPlugin(string)void"
	accReclaim     = "arc58_reclaim(string,(uint64,uint64,bool)[])void"
	accPlugReclaim = "arc58_pluginReclaim(uint64,address,string,(uint64,uint64,bool)[])void"
	accOptIn       = "arc58_optInEscrow(string,uint64[])void"
	accPlugOptIn   = "arc58_pluginOptInEscrow(uint64,address,string,uint64[],pay)void"
	accAllow       = "arc58_addAllowances(string,(uint64,uint8,uint64,uint64,uint64,bool)[])void"
	accForbid      = "arc58_removeAllowances(string,uint64[])void"
	accKey         = "arc58_addExecutionKey(byte[32],byte[32][],uint64,uint64)void"
	accNoKey       = "arc58_removeExecutionKey(byte[32])void"
	accGetAdmin    = "arc58_getAdmin()address"
	accGetPlugins  = "arc58_getPlugins((uint64,address,string)[])" + accPluginRow + "[]"
	accGetNamed    = "arc58_getNamedPlugins(string[])" + accPluginRow + "[]"
	accGetAllow    = "arc58_getAllowances(string,uint64[])(uint8,uint64,uint64,uint64,uint64,uint64,uint64,bool)[]"
	accGetKeys     = "arc58_getExecutions(byte[32][])(byte[32][],uint64,uint64)[]"
	accGetDomains  = "arc58_getDomainKeys(address[])string[]"
	accCosts       = "mbr(string,uint64,string,uint64)(uint64,uint64,uint64,uint64,uint64,uint64,bool,uint64)"
	accBalance     = "balance(uint64[])uint64[]"
)

// These methods differ between the revisions.
var accSignatures = map[string][3]string{
	"create":    {1: "create(string,uint64,address,address,string,uint64,uint64,string,address)void", 2: "create(string,uint64,address,address,string,uint64,uint64,string,address,byte[32])void"},
	"canCall":   {1: "arc58_canCall(uint64,bool,address,string,byte[4])bool", 2: "arc58_canCall(uint64,uint64,address,string,byte[4])bool"},
	"lend":      {1: "arc58_rekeyToPlugin(uint64,bool,string,uint64[],(uint64,uint64)[])void", 2: "arc58_rekeyToPlugin(uint64,uint64,string,uint64[],(uint64,uint64)[])void"},
	"lendNamed": {1: "arc58_rekeyToNamedPlugin(string,bool,string,uint64[],(uint64,uint64)[])void", 2: "arc58_rekeyToNamedPlugin(string,uint64,string,uint64[],(uint64,uint64)[])void"},
	"escrow":    {1: "arc58_newEscrow(string)uint64", 2: "arc58_newEscrow(string,address)uint64"},
	"lock":      {1: "arc58_toggleEscrowLock(string)(uint64,bool)", 2: "arc58_toggleEscrowLock(string)(uint64,address,bool)"},
	"escrows":   {1: "arc58_getEscrows(string[])(uint64,bool)[]", 2: "arc58_getEscrows(string[])(uint64,address,bool)[]"},
}

// accPlugin is a plugin. Its second argument is the wallet. With more of them
// it calls the wallet with the rest. With two accounts it gives the first one
// back to the second one.
const accPlugin = `txn ApplicationID
bz done
txn NumAppArgs
int 3
<
bnz back
itxn_begin
int appl
itxn_field TypeEnum
int 0
itxn_field Fee
txna ApplicationArgs 1
btoi
itxn_field ApplicationID
int 2
more:
dup
txn NumAppArgs
<
bz sent
dup
txnas ApplicationArgs
itxn_field ApplicationArgs
int 1
+
b more
sent:
pop
itxn_submit
back:
txn NumAccounts
int 2
<
bnz done
txna Accounts 1 // only an account that is lent to this application
acct_params_get AcctAuthAddr
pop
global CurrentApplicationAddress
==
bz done
itxn_begin
int pay
itxn_field TypeEnum
int 0
itxn_field Fee
txna Accounts 1
dup
itxn_field Sender
itxn_field Receiver
txna Accounts 2
itxn_field RekeyTo
itxn_submit
done:
int 1`

// accMaker creates the program that the first member of the group brings.
const accMaker = `txn ApplicationID
bz done
txn NumAppArgs
bz done
itxn_begin
int appl
itxn_field TypeEnum
int 0
itxn_field Fee
gtxn 0 ApprovalProgramPages 0
itxn_field ApprovalProgramPages
gtxn 0 ApprovalProgramPages 1
itxn_field ApprovalProgramPages
gtxn 0 ClearStateProgram
itxn_field ClearStateProgram
int 3
itxn_field ExtraProgramPages
txn NumAssets // the schema, if there is one: the integers times 256, and the bytes
bz full
txna Assets 0
b room
full:
int 3102
room:
dup
int 256
/
itxn_field GlobalNumUint
int 256
%
itxn_field GlobalNumByteSlice
int 0
more:
dup
txn NumAppArgs
<
bz sent
dup
txnas ApplicationArgs
itxn_field ApplicationArgs
int 1
+
b more
sent:
pop
itxn_submit
done:
int 1`

// wallets has a smart wallet and what it needs. The account that it controls
// is its own or that of guest. The accounts of purse and spare are escrows.
type wallets struct {
	*akitaWorld
	revision            int
	escrows, staking    basics.AppIndex
	maker, carrier      basics.AppIndex
	guest, purse, spare basics.AppIndex
	plugs               [2]basics.AppIndex
	coins               []basics.AssetIndex
	home                basics.Address // that the wallet controls
	names               []string       // of the boxes for the next group
	key                 [32]byte
	alone               bool // the next wallets sign for no other account
}

func newWallets(w *world, revision int) *wallets {
	x := &wallets{akitaWorld: newAkita(w), revision: revision, key: [32]byte{1, 2, 3}}
	w.id = 1
	x.escrows, x.staking, x.carrier, x.maker = x.stands(), x.stands(), x.stands(), x.standOf(accMaker)
	x.plugs = [2]basics.AppIndex{x.standOf(accPlugin), x.standOf(accPlugin)}
	x.owns(x.wallet)
	x.coins = []basics.AssetIndex{x.asset(), x.asset()}
	w.id = 0
	x.set(x.dao, "aal", words(uint64(x.staking), 2, 3))
	x.answers(x.staking, "getEscrowInfo(address,uint64)(uint64,uint64)", slices.Concat([]byte(ok4), words(7, 9)))
	x.answers(x.escrows, "register(pay,uint64)void", nil)
	return x
}

func (x *wallets) sig(name string) string { return accSignatures[name][x.revision] }

// kind is the kind of a plugin call, in the first revision only a bool.
func (x *wallets) kind(k uint64) []byte {
	if x.revision == 1 {
		return flag(k == 1)
	}
	return word(k)
}

// filled is a stand whose account has both assets.
func (x *wallets) filled() basics.AppIndex {
	x.t.Helper()
	defer x.aside()()
	id := x.stands()
	x.owns(id)
	for _, coin := range x.coins {
		x.joins(id.Address(), coin)
		x.gives(id.Address(), coin, 1_000_000)
	}
	return id
}

// give lets the wallet sign for an account.
func (x *wallets) give(who basics.Address) {
	x.t.Helper()
	a := x.pay(akitaOwner, 0)
	a.Sender, a.Receiver, a.RekeyTo = who, who, x.id.Address()
	x.must("setup.give", a)
}

// start stores a wallet.
func (x *wallets) start(outside bool, change map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	x.purses(outside)
	x.stores(outside, change, boxes)
}

// purses are the accounts that the next wallet signs for.
func (x *wallets) purses(outside bool) {
	x.t.Helper()
	x.purse, x.spare = x.filled(), x.filled()
	x.answers(x.escrows, "new(pay)uint64", slices.Concat([]byte(ok4), word(uint64(x.purse))))
	if outside {
		x.guest = x.filled()
		x.home = x.guest.Address()
	}
}

func (x *wallets) stores(outside bool, change map[string]any, boxes map[string][]byte) {
	x.t.Helper()
	x.names = nil
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	state := map[string]any{
		"version": []byte("1.0"), "akita_dao": uint64(x.dao), "admin": user[:], "domain": []byte("https://a"), "controlled_address": x.home[:],
		"nickname": []byte("nick"), "escrow_factory": uint64(x.escrows), "factory_app": uint64(x.wallet), "revocation": uint64(x.wallet), "referrer": other[:],
		"spending_address": make([]byte, 32), "rekey_index": uint64(0), "last_user_interaction": uint64(5), "last_change": uint64(6),
	}
	if x.revision == 2 {
		state["update_settings"], state["salt"] = []byte{0xc0}, make([]byte, 32)
	}
	if !outside {
		state["controlled_address"] = "global CurrentApplicationAddress"
	}
	x.seed(basics.StateSchema{NumUint: 12, NumByteSlice: 30}, changed(state, change), 50_000_000, boxes)
	if !outside {
		x.home = x.id.Address()
	}
	x.addrs = append(x.addrs, x.id.Address())
	if x.alone {
		return
	}
	x.give(x.purse.Address())
	x.give(x.spare.Address())
	if outside {
		x.give(x.home)
	}
	x.rekeyed[x.home] = akitaSigner // after the wallet has lent it to that key
}

// accRow is the box of a plugin, accMethod one of its methods.
type accMethod struct {
	name          string
	pause, called uint64
}

type accRow struct {
	escrow                                 uint64
	acts                                   byte
	valid, pause                           uint64
	methods                                []accMethod
	admin, rounds, byKey, covers, reclaims bool
	called, start                          uint64
}

func (r accRow) bytes(x *wallets) []byte {
	methods := []any{}
	for _, m := range r.methods {
		methods = append(methods, []any{[]byte(m.name), m.pause, m.called})
	}
	return encode(x.t, accPluginRow, []any{r.escrow, r.acts, cmp.Or(r.valid, ^uint64(0)), r.pause, methods, r.admin, r.rounds, r.byKey, r.covers, r.reclaims, r.called, r.start})
}

func (x *wallets) purseBox(id basics.AppIndex, home basics.Address, locked bool) []byte {
	if x.revision == 1 {
		return append(word(uint64(id)), flag(locked)...)
	}
	return slices.Concat(word(uint64(id)), home[:], flag(locked))
}

type accAllowance struct {
	coin                                       uint64
	kind                                       byte
	most, amount, spent, interval, last, start uint64
	rounds                                     bool
}

func (a accAllowance) bytes() []byte {
	return slices.Concat([]byte{a.kind}, words(a.most, a.amount, a.spent, a.interval, a.last, a.start), flag(a.rounds))
}

// The names of boxes.
func accKeyOf(plugin uint64, caller basics.Address, escrow string) []byte {
	return slices.Concat(word(plugin), caller[:], []byte{0, 42}, dynamic([]byte(escrow)))
}

func pluginName(id basics.AppIndex, caller basics.Address, escrow string) string {
	return "p" + string(accKeyOf(uint64(id), caller, escrow))
}

func allowName(escrow string, coin uint64) string {
	return "a" + string(slices.Concat([]byte{0, 10}, word(coin), dynamic([]byte(escrow))))
}

// needs notes boxes for the next group.
func (x *wallets) needs(names ...string) { x.names = append(x.names, names...) }

// with puts calls of another application before the group that name everything.
func (x *wallets) with(group ...tx.Transaction) []tx.Transaction {
	first := x.app(akitaStranger, "")
	first.ApplicationID, first.ApplicationArgs = x.carrier, nil
	second := first
	first.ForeignApps = []basics.AppIndex{x.id, x.escrows, x.staking, x.wallet, x.dao, x.plugs[0], x.plugs[1]}
	second.Accounts = []basics.Address{x.home, x.purse.Address(), x.spare.Address(), x.addrs[akitaSigner]}
	second.ForeignAssets = x.coins
	second.ForeignApps = []basics.AppIndex{x.purse, x.spare}
	all := []tx.Transaction{first, second}
	names := x.names
	for _, who := range []basics.Address{x.addrs[akitaUser], x.addrs[akitaOther], x.addrs[akitaStranger], x.wallet.Address(), x.plugs[0].Address()} { // the passkeys
		names = append(names, "d"+string(who[:]))
	}
	slices.Sort(names)
	for part := range slices.Chunk(slices.Compact(names), 7) {
		a := x.app(akitaStranger, "")
		a.ApplicationID, a.ApplicationArgs, a.ForeignApps = x.carrier, nil, []basics.AppIndex{x.id}
		for _, name := range part {
			a.Boxes = append(a.Boxes, tx.BoxRef{Index: 1, Name: []byte(name)})
		}
		all = append(all, a)
	}
	x.names = nil
	return append(all, group...)
}

func (x *wallets) tries(group ...tx.Transaction) bool { return x.step(x.with(group...)...) }

func (x *wallets) yes(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	return x.good(x.with(group...)...)
}

func (x *wallets) no(group ...tx.Transaction) {
	x.t.Helper()
	x.bad(x.with(group...)...)
}

// each sends a call from everybody who could have a right.
func (x *wallets) each(a tx.Transaction) {
	names := x.names
	for _, who := range []int{akitaUser, akitaOther, akitaStranger} {
		x.names, a.Sender = names, x.addrs[who]
		x.tries(a)
	}
	x.names = names
	x.tries(x.byDAO(a))
}

func (x *wallets) call(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 40_000
	return a
}

func (x *wallets) verify() tx.Transaction { return x.call(akitaStranger, accVerify) }

// acts is a call of a plugin, which gives an account back unless there is none.
func (x *wallets) acts(id basics.AppIndex, name string, back basics.Address, args ...[]byte) tx.Transaction {
	a := x.call(akitaUser, "", args...)
	a.ApplicationID = id
	a.ApplicationArgs = append([][]byte{[]byte(name), word(uint64(x.id))}, args...)
	if !back.IsZero() {
		a.Accounts = []basics.Address{back, x.id.Address()}
	}
	return a
}

type accFund struct{ coin, amount uint64 }

// lends asks for a plugin.
func (x *wallets) lends(from int, id basics.AppIndex, kind uint64, escrow string, offsets []uint64, funds ...accFund) tx.Transaction {
	caller := map[uint64]basics.Address{1: {}, 2: x.id.Address()}
	who, known := caller[kind]
	if !known || x.revision == 1 && kind != 1 {
		who = x.addrs[from]
	}
	x.needs(pluginName(id, who, escrow), "e"+escrow)
	for _, f := range funds {
		x.needs(allowName(escrow, f.coin))
	}
	return x.call(from, x.sig("lend"), word(uint64(id)), x.kind(kind), dynamic([]byte(escrow)), encode(x.t, "uint64[]", offsets), accFunds(x, funds))
}

func accFunds(x *wallets, funds []accFund) []byte {
	list := []any{}
	for _, f := range funds {
		list = append(list, []any{f.coin, f.amount})
	}
	return encode(x.t, "(uint64,uint64)[]", list)
}

// groupID is the identity of a group that is sent after some others.
func (x *wallets) groupID(ahead int, group []tx.Transaction) []byte {
	var ids tx.TxGroup
	for i, a := range group {
		a.GenesisHash = gh
		a.FirstValid = x.l.Latest() + 1 + basics.Round(ahead)
		a.LastValid = a.FirstValid + 100
		a.Note = []byte(fmt.Sprintf("M0/%d/%d", len(x.records)+ahead, i))
		ids.TxGroupHashes = append(ids.TxGroupHashes, crypto.Digest(a.ID()))
	}
	id := crypto.HashObj(ids)
	return id[:]
}

func (x *wallets) round() uint64 { return uint64(x.l.Latest()) + 1 }

// adds asks for a new plugin. The name is for named ones.
type accNew struct {
	named                                             bool
	name                                              string
	id                                                basics.AppIndex
	caller                                            basics.Address
	escrow                                            string
	acts                                              byte
	pause                                             uint64
	methods                                           int
	admin, rounds, byKey, covers, reclaims, isDefault bool
}

func (x *wallets) adds(from int, n accNew) tx.Transaction {
	methods := []any{}
	for i := range n.methods {
		methods = append(methods, []any{[]byte{'m', 'e', 't', '0' + byte(i)}, uint64(i * 100)})
	}
	args := [][]byte{word(uint64(n.id)), n.caller[:], dynamic([]byte(n.escrow)), flag(n.admin), {n.acts}, word(1 << 50), word(n.pause), encode(x.t, "(byte[4],uint64)[]", methods),
		flag(n.rounds), flag(n.byKey), flag(n.covers), flag(n.reclaims), flag(n.isDefault)}
	x.needs(pluginName(n.id, n.caller, n.escrow), pluginName(n.id, n.caller, ""), "e"+n.escrow)
	if n.named {
		x.needs("n" + n.name)
		return x.call(from, accAddNamed, append([][]byte{dynamic([]byte(n.name))}, args...)...)
	}
	return x.call(from, accAdd, args...)
}

func (x *wallets) makes(from int, name string, home basics.Address) tx.Transaction {
	x.needs("e" + name)
	args := [][]byte{dynamic([]byte(name))}
	if x.revision == 2 {
		args = append(args, home[:])
	}
	return x.call(from, x.sig("escrow"), args...)
}

type accClaim struct {
	coin, amount uint64
	closes       bool
}

func (x *wallets) claims(list ...accClaim) []byte {
	all := []any{}
	for _, c := range list {
		all = append(all, []any{c.coin, c.amount, c.closes})
	}
	return encode(x.t, "(uint64,uint64,bool)[]", all)
}

func (x *wallets) allows(from int, escrow string, list ...accAllowance) tx.Transaction {
	x.needs("e" + escrow)
	all := []any{}
	for _, a := range list {
		all = append(all, []any{a.coin, a.kind, a.amount, a.most, a.interval, a.rounds})
		x.needs(allowName(escrow, a.coin))
	}
	return x.call(from, accAllow, dynamic([]byte(escrow)), encode(x.t, "(uint64,uint8,uint64,uint64,uint64,bool)[]", all))
}

func (x *wallets) texts(list ...string) []byte {
	all := []any{}
	for _, s := range list {
		all = append(all, s)
	}
	return encode(x.t, "string[]", all)
}

func accList(size int, items ...[]byte) []byte {
	return append([]byte{byte(len(items) >> 8), byte(len(items))}, slices.Concat(items...)...)
}

// born creates a wallet through the maker. The program comes with an update of
// an application that is new each time.
func (x *wallets) born(args ...[]byte) []tx.Transaction {
	x.t.Helper()
	defer x.aside()()
	vessel := x.stands()
	if args == nil {
		args = x.birth()
	}
	a := x.app(akitaOwner, "")
	a.ApplicationID, a.ApplicationArgs = vessel, nil
	a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	b := x.app(akitaUser, method(x.sig("create")), args...)
	b.ApplicationID, b.Fee.Raw = x.maker, 5000
	return []tx.Transaction{a, b}
}

// births runs a group that born has made. The application with the program in
// the first call and the wallet, one of the next in the ledger, have the program
// under test.
func (x *wallets) births(group ...tx.Transaction) simulation.TxnGroupResult {
	x.t.Helper()
	vessel := group[0].ApplicationID
	if x.mixed == nil {
		x.mixed = map[basics.AppIndex][]pair{}
	}
	for next := range basics.AppIndex(10) {
		x.mixed[vessel+next] = []pair{x.code}
	}
	return x.within(x.runAt(vessel, fmt.Sprintf("%04d", len(x.records)), group...))
}

func (x *wallets) birth() [][]byte {
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	args := [][]byte{dynamic([]byte("1.0")), word(uint64(x.dao)), make([]byte, 32), user[:], dynamic([]byte("https://a")), word(uint64(x.escrows)), word(uint64(x.wallet)), dynamic([]byte("nick")), other[:]}
	if x.revision == 2 {
		args = append(args, bytes.Repeat([]byte{9}, 32))
	}
	return args
}

const (
	akitaWallet1 = "b90c118f4833de1c119f0009fe4d416a1938e6fc0ccecbf98a40d9d7cc505217"
	akitaWallet2 = "f59520de0e4596224012fd202429308051c1ec57c2a3d7c009f8acfe81bba834"
)

func akitaWalletTest(t *testing.T, revision int, digest string) {
	family := fmt.Sprint("akita-wallet-", revision)
	p := newPilotIn(t, akitaTable, family, family, akitaPair(t, digest))
	run := func(name string, body func(x *wallets)) {
		p.run(name, func(w *world) {
			x := newWallets(w, revision)
			if slices.Contains([]string{"life", "settings", "plugins", "escrows", "keys", "lend-true"}, name) {
				x.lacked = map[string]bool{}
			}
			body(x)
		}, calm)
	}
	both := []bool{false, true}
	p.parallel(func() {
		run("life", accLife)
		run("create", accCreate)
		run("forms", accForms)
		run("poor", accPoor)
		run("absent", accAbsent)
		run("settings", accSet)
		run("plugins", accPluginsTest)
		run("escrows", accEscrowsTest)
		run("keys", accKeysTest)
		run("getters", accGetters)
		run("pauses", accPauses)
		for _, outside := range both {
			run(fmt.Sprint("lend-", outside), func(x *wallets) { accLend(x, outside) })
			run(fmt.Sprint("allowances-", outside), func(x *wallets) { accAllowances(x, outside) })
		}
		for seed := range uint64(4) {
			run(fmt.Sprint("random-", seed), func(x *wallets) { accRandom(x, rand.New(rand.NewPCG(seed, 9))) })
		}
	})
	// The wallet looks for the box of a plugin only after it has found it,
	// so it never answers for a missing one.
	p.done(map[int][]int{1: {6139, 6142, 6144, 6146, 6148}, 2: {5995, 5998, 6000, 6002, 6004}}[revision]...)
}

// accLife follows a wallet from its creation, with expected values.
func accLife(x *wallets) {
	x.purse, x.spare = x.filled(), x.filled()
	r := x.births(x.born()...)
	if r.FailureMessage != "" {
		x.t.Fatal(x.arm, r.FailureMessage)
	}
	x.id = r.Txns[1].Txn.EvalDelta.InnerTxns[0].ApplicationID
	x.home = x.id.Address()
	x.addrs = append(x.addrs, x.home)
	fund := x.pay(akitaOwner, 50_000_000)
	x.must("setup.fund", fund)
	x.give(x.purse.Address())
	x.give(x.spare.Address())
	x.rekeyed[x.home] = akitaSigner
	x.answers(x.escrows, "new(pay)uint64", slices.Concat([]byte(ok4), word(uint64(x.purse))))
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	x.says(x.yes(x.call(akitaStranger, accGetAdmin)), user[:])

	// The account opts in while a key has it for the rest of the group.
	joins := func(coin basics.AssetIndex) tx.Transaction {
		a := tx.Transaction{Type: protocol.AssetTransferTx}
		a.Sender, a.AssetReceiver, a.XferAsset, a.Fee.Raw, a.RekeyTo = x.home, x.home, coin, 1000, x.home
		return a
	}
	key := x.addrs[akitaSigner]
	x.yes(x.call(akitaUser, accRekey, key[:], flag(true)), joins(x.coins[0]))
	x.no(x.call(akitaStranger, accRekey, key[:], flag(true)), joins(x.coins[1]))
	x.yes(x.call(akitaUser, accRekey, key[:], flag(true)), joins(x.coins[1]))
	for _, coin := range x.coins {
		x.gives(x.home, coin, 1_000_000)
	}

	// Escrows, allowances and a plugin that spends from one of them.
	x.says(x.yes(x.makes(akitaUser, "rent", basics.Address{})), word(uint64(x.purse)))
	coin := uint64(x.coins[0])
	x.yes(x.allows(akitaUser, "rent", accAllowance{coin: coin, kind: 1, amount: 50, most: 0}))
	x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], caller: other, escrow: "rent", reclaims: true, methods: 2}))
	held := func(who basics.Address) uint64 { return x.account(who).Assets[x.coins[0]].Amount }
	was := held(x.purse.Address())
	lent := []tx.Transaction{x.lends(akitaOther, x.plugs[0], 3, "rent", []uint64{1}, accFund{coin, 30}), x.acts(x.plugs[0], "met1", x.purse.Address()), x.verify()}
	names := x.names
	x.yes(lent...)
	if got := held(x.purse.Address()) - was; got != 30 {
		x.t.Fatal(x.arm, "the escrow got", got)
	}
	x.names = names
	x.no(lent...) // the method cools down, and 20 are left
	x.needs(pluginName(x.plugs[0], other, "rent"), "erent")
	x.yes(x.call(akitaOther, accPlugReclaim, word(uint64(x.plugs[0])), other[:], dynamic([]byte("rent")), x.claims(accClaim{coin, 5, false})))
	if got := held(x.purse.Address()) - was; got != 25 {
		x.t.Fatal(x.arm, "the escrow has", got)
	}

	// A plugin with the right to do so changes the administrator.
	x.yes(x.adds(akitaUser, accNew{named: true, name: "boss", id: x.plugs[1], admin: true, acts: 0, caller: user}))
	x.needs(pluginName(x.plugs[1], user, ""))
	x.yes(x.lends(akitaUser, x.plugs[1], 3, "", nil), x.acts(x.plugs[1], "make", x.home, unhex(method(accPluginAdmin)), other[:]), x.verify())
	x.says(x.yes(x.call(akitaStranger, accGetAdmin)), other[:])
	x.no(x.call(akitaUser, accNickname, dynamic([]byte("mine"))))
	x.yes(x.call(akitaOther, accNickname, dynamic([]byte("mine"))))
	x.needs("nboss", pluginName(x.plugs[1], user, ""))
	x.yes(x.call(akitaOther, accRemoveNamed, dynamic([]byte("boss"))))
	if x.box(pluginName(x.plugs[1], user, "")) != nil {
		x.t.Fatal(x.arm, "the plugin is still there")
	}
}

func accCreate(x *wallets) {
	x.purse, x.spare = x.purseOnly(), x.purseOnly()
	x.id = 1
	pay := x.pay(akitaOwner, 1_000_000_000) // each wallet locks some of it
	pay.Receiver = x.maker.Address()
	x.must("setup.more", pay)
	args := x.birth()
	other := x.app(4, "deadbeef")
	direct := x.create(12, 30, 0, 0, method(x.sig("create")), args...)
	direct.ExtraProgramPages = 3
	x.runAt(0, "direct.create", direct)
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
		a := direct
		a.OnCompletion = oc
		x.runAt(0, "action.create", a, other)
	}
	for _, selector := range []string{"", "deadbeef", method(accUpdate), method(accVerify)} {
		a := direct
		a.ApplicationArgs = slices.Clone(direct.ApplicationArgs)
		a.ApplicationArgs[0] = unhex(selector)
		x.runAt(0, "method.create", a, other)
		a.ApplicationArgs = nil
		x.runAt(0, "none.create", a, other)
	}
	none := x.born()
	none[1].ApplicationArgs = none[1].ApplicationArgs[:1]
	x.births(append(none, other)...)
	for i := range args {
		for _, bad := range [][]byte{nil, args[i][:1], args[i][:len(args[i])-1], append(slices.Clone(args[i]), 0)} {
			changed := slices.Clone(args)
			changed[i] = bad
			x.births(append(x.born(changed...), other)...)
		}
		if i > 0 {
			x.births(append(x.born(args[:i]...), other)...)
		}
	}
	for n := range 42 { // too little room for the state
		group := x.born()
		room := 12*256 + n - 12
		if n < 12 {
			room = n*256 + 30
		}
		group[1].ForeignAssets = []basics.AssetIndex{basics.AssetIndex(room)}
		x.births(append(group, other)...)
	}
	user := x.addrs[akitaUser]
	for _, who := range [][]byte{make([]byte, 32), user[:], x.addrs[akitaOther][:]} {
		for _, admin := range [][]byte{make([]byte, 32), user[:]} {
			changed := slices.Clone(args)
			changed[2], changed[3] = who, admin
			x.births(append(x.born(changed...), other)...)
		}
	}
	x.id = 0
	r := x.births(x.born()...)
	if r.FailureMessage != "" {
		x.t.Fatal(x.arm, r.FailureMessage)
	}
	if x.revision == 1 { // nobody has paid it anything
		inner := r.Txns[1].Txn.EvalDelta.InnerTxns
		x.id = inner[len(inner)-1].ApplicationID
		x.tries(x.call(akitaUser, accBalance, encode(x.t, "uint64[]", []uint64{0})))
	}
}

// purseOnly is a stand, for tests that do not need assets.
func (x *wallets) purseOnly() basics.AppIndex {
	defer x.aside()()
	id := x.stands()
	return id
}

// ready is a wallet with something of everything.
func (x *wallets) ready(outside bool, change map[string]any) {
	x.t.Helper()
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	x.start(outside, change, nil)
	// The boxes name the wallet and the escrow, so they come from the wallet.
	x.yes(x.call(akitaUser, accAssign, other[:], dynamic([]byte("https://a"))))
	x.yes(x.makes(akitaUser, "rent", basics.Address{}))
	x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], escrow: "rent", reclaims: true, acts: 0, methods: 3}))
	x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], caller: user, acts: 1, admin: true}))
	x.yes(x.adds(akitaUser, accNew{named: true, name: "boss", id: x.plugs[1], caller: x.id.Address(), acts: 1, pause: 100}))
	x.yes(x.allows(akitaUser, "rent", accAllowance{coin: 0, kind: 1, amount: 1_000_000}, accAllowance{coin: uint64(x.coins[0]), kind: 2, amount: 100, interval: 10}))
	if x.revision == 2 {
		x.yes(x.makes(akitaUser, "mine", x.spare.Address()))
	}
	x.needs("x" + string(x.key[:]))
	x.yes(x.call(akitaUser, accKey, x.key[:], accList(32, bytes.Repeat([]byte{5}, 32)), word(1), word(1_000_000)))
}

// calls has a good call of each method. The boxes are noted.
func (x *wallets) calls() []func() []tx.Transaction {
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	coin := uint64(x.coins[0])
	rent, id := dynamic([]byte("rent")), word(uint64(x.plugs[0]))
	one := func(signature string, args ...[]byte) func() []tx.Transaction {
		return func() []tx.Transaction { return []tx.Transaction{x.call(akitaUser, signature, args...)} }
	}
	boxed := func(names []string, signature string, args ...[]byte) func() []tx.Transaction {
		return func() []tx.Transaction {
			x.needs(names...)
			return []tx.Transaction{x.call(akitaUser, signature, args...)}
		}
	}
	key := "x" + string(x.key[:])
	list := []func() []tx.Transaction{
		one(accRegister, dynamic(nil)), boxed([]string{"erent"}, accRegister, rent),
		one(accDomain, dynamic([]byte("https://a"))), one(accRevocation, word(uint64(x.wallet))), one(accDAO, word(uint64(x.dao))),
		one(accNickname, dynamic([]byte("me"))), one(accAvatar, word(coin)), one(accBanner, word(0)), one(accBio, dynamic([]byte("bio"))),
		one(accAdmin, user[:]), one(accPluginAdmin, user[:]), one(accVerify), one(accRekey, x.home[:], flag(false)),
		one(accAssign, other[:], dynamic([]byte("https://a"))), one(accGetAdmin),
		func() []tx.Transaction { return []tx.Transaction{x.makes(akitaUser, "new", basics.Address{})} },
		boxed([]string{"erent"}, x.sig("lock"), rent), boxed([]string{"erent"}, x.sig("lock"), rent),
		boxed([]string{"erent"}, accReclaim, rent, x.claims(accClaim{coin, 1, false}, accClaim{0, 1, false})),
		boxed([]string{"erent", pluginName(x.plugs[0], basics.Address{}, "rent")}, accPlugReclaim, id, make([]byte, 32), rent, x.claims(accClaim{coin, 1, false})),
		boxed([]string{"erent"}, accOptIn, rent, encode(x.t, "uint64[]", []uint64{coin})),
		func() []tx.Transaction {
			x.needs("erent", pluginName(x.plugs[0], basics.Address{}, "rent"))
			paid := x.pay(akitaUser, 100_000)
			paid.Receiver = x.home
			return []tx.Transaction{paid, x.call(akitaUser, accPlugOptIn, id, make([]byte, 32), rent, encode(x.t, "uint64[]", []uint64{coin}))}
		},
		boxed([]string{"erent", allowName("rent", coin)}, accGetAllow, rent, encode(x.t, "uint64[]", []uint64{coin, 0})),
		boxed([]string{"erent", allowName("rent", coin)}, accForbid, rent, encode(x.t, "uint64[]", []uint64{coin})),
		func() []tx.Transaction {
			return []tx.Transaction{x.allows(akitaUser, "rent", accAllowance{coin: coin, kind: 3, amount: 100, most: 100, interval: 10, rounds: true})}
		},
		boxed([]string{pluginName(x.plugs[0], basics.Address{}, "rent")}, x.sig("canCall"), id, x.kind(1), user[:], rent, []byte("met0")),
		func() []tx.Transaction {
			return []tx.Transaction{x.acts(x.plugs[1], "make", basics.Address{}), x.lends(akitaUser, x.plugs[0], 1, "rent", nil)}
		},
		boxed([]string{pluginName(x.plugs[0], basics.Address{}, "rent"), "nboss"}, accGetPlugins, encode(x.t, "(uint64,address,string)[]", []any{[]any{uint64(x.plugs[0]), make([]byte, 32), "rent"}})),
		boxed([]string{pluginName(x.plugs[1], x.id.Address(), ""), "nboss"}, accGetNamed, x.texts("boss", "none")),
		boxed([]string{"erent", "enone"}, x.sig("escrows"), x.texts("rent", "none")),
		boxed([]string{key}, accGetKeys, accList(32, x.key[:], make([]byte, 32))),
		one(accGetDomains, accList(32, user[:], other[:])),
		boxed([]string{key}, accKey, x.key[:], accList(32, make([]byte, 32)), word(1), word(1_000_000)),
		boxed([]string{key}, accNoKey, x.key[:]),
		func() []tx.Transaction {
			return []tx.Transaction{x.adds(akitaUser, accNew{id: x.plugs[1], methods: 1})}
		},
		boxed([]string{pluginName(x.plugs[1], basics.Address{}, "")}, accRemove, word(uint64(x.plugs[1])), make([]byte, 32), dynamic(nil)),
		func() []tx.Transaction {
			return []tx.Transaction{x.adds(akitaUser, accNew{named: true, name: "two", id: x.plugs[1], methods: 1})}
		},
		func() []tx.Transaction {
			x.needs("ntwo", pluginName(x.plugs[1], basics.Address{}, ""))
			a := x.lends(akitaUser, x.plugs[1], 1, "", []uint64{0})
			a.ApplicationArgs = append([][]byte{unhex(method(x.sig("lendNamed"))), dynamic([]byte("two"))}, a.ApplicationArgs[2:]...)
			return []tx.Transaction{a, x.acts(x.plugs[1], "met0", x.home), x.verify()}
		},
		boxed([]string{"ntwo", pluginName(x.plugs[1], basics.Address{}, "")}, accRemoveNamed, dynamic([]byte("two"))),
	}
	if x.revision == 2 {
		return append(list, one(accSettings, flag(true), flag(false)), boxed([]string{"emine"}, accRegister, dynamic([]byte("mine"))))
	}
	return append(list, one(accCosts, rent, word(3), dynamic([]byte("name")), word(2)), one(accBalance, encode(x.t, "uint64[]", []uint64{coin, 0})))
}

// accAbsent has values of the state that are missing or name nothing.
func accAbsent(x *wallets) {
	nobody := basics.Address{0xee}
	odd := map[string][]any{"akita_dao": {uint64(0), uint64(noSuchApp)}, "escrow_factory": {uint64(0), uint64(noSuchApp)}, "factory_app": {uint64(0), uint64(noSuchApp)}, "revocation": {uint64(0), uint64(noSuchApp)}, "controlled_address": {nobody[:]}, "spending_address": {nobody[:]}, "current_plugin": {accKeyOf(uint64(noSuchApp), basics.Address{}, "")}}
	for _, key := range []string{"version", "akita_dao", "admin", "domain", "controlled_address", "nickname", "escrow_factory", "factory_app", "revocation", "referrer", "spending_address", "rekey_index", "last_user_interaction", "last_change", "update_settings", "salt", "current_plugin"} {
		for _, value := range append([]any{nil}, odd[key]...) {
			other, none := x.addrs[akitaOther], basics.Address{}
			x.purses(true)
			x.stores(true, map[string]any{key: value}, map[string][]byte{
				"erent": x.purseBox(x.purse, x.purse.Address(), false), "d" + string(other[:]): []byte("https://a"), "nboss": accKeyOf(uint64(x.plugs[0]), none, "rent"),
				pluginName(x.plugs[0], none, "rent"):  accRow{escrow: uint64(x.purse), reclaims: true, methods: []accMethod{{name: "met0"}}}.bytes(x),
				allowName("rent", uint64(x.coins[0])): accAllowance{kind: 1, amount: 100}.bytes(),
				"x" + string(x.key[:]):                encode(x.t, "(byte[32][],uint64,uint64)", []any{[]any{make([]byte, 32)}, uint64(1), uint64(1_000_000)}),
				pluginName(noSuchApp, none, "rent"):   accRow{escrow: uint64(x.purse), reclaims: true}.bytes(x), pluginName(noSuchApp, none, ""): accRow{covers: true}.bytes(x), pluginName(noSuchApp, none, "gone"): accRow{escrow: uint64(noSuchApp)}.bytes(x),
			})
			update := x.call(akitaUser, accUpdate, dynamic([]byte("2.0")))
			update.OnCompletion, update.ApprovalProgram, update.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
			stranger := update // whom only the factory lets update
			stranger.Sender = x.addrs[akitaStranger]
			// These need the state as it is, which some of the calls change.
			for _, group := range [][]tx.Transaction{
				{stranger}, {x.makes(akitaUser, "own", basics.Address{})},
				{x.lends(akitaUser, noSuchApp, 1, "rent", nil), x.acts(noSuchApp, "any!", x.purse.Address()), x.verify()}, {x.lends(akitaUser, noSuchApp, 1, "", nil), x.acts(noSuchApp, "any!", x.home), x.verify()},
				{x.lends(akitaUser, noSuchApp, 1, "gone", nil), x.acts(noSuchApp, "any!", x.home), x.verify()}, {x.call(akitaUser, accPlugReclaim, word(uint64(noSuchApp)), make([]byte, 32), dynamic([]byte("rent")), x.claims())},
				{x.pay(akitaUser, 0), x.call(akitaUser, accPlugOptIn, word(uint64(noSuchApp)), make([]byte, 32), dynamic([]byte("rent")), encode(x.t, "uint64[]", []uint64{}))},
				{x.call(akitaStranger, accNoKey, x.key[:])}, {x.call(akitaStranger, accRemove, word(uint64(x.plugs[0])), make([]byte, 32), dynamic([]byte("rent")))}, {x.call(akitaStranger, accForbid, dynamic([]byte("rent")), encode(x.t, "uint64[]", []uint64{uint64(x.coins[0])}))},
			} {
				x.needs("x"+string(x.key[:]), "erent", "egone", "eown", allowName("rent", uint64(x.coins[0])), pluginName(x.plugs[0], none, "rent"), pluginName(noSuchApp, none, "rent"), pluginName(noSuchApp, none, ""), pluginName(noSuchApp, none, "gone"))
				if group[0].Type == protocol.PaymentTx {
					group[0].Receiver = x.home
				}
				x.missing(group...)
			}
			for _, call := range append(x.calls(), func() []tx.Transaction { return []tx.Transaction{update} }) {
				x.missing(call()...)
			}
		}
	}
	// The plugin does not exist, and the group does not name it.
	for _, covers := range []bool{false, true} {
		x.start(true, nil, map[string][]byte{pluginName(noSuchApp, basics.Address{}, ""): accRow{covers: covers}.bytes(x)})
		x.needs(pluginName(noSuchApp, basics.Address{}, ""))
		x.tries(x.lends(akitaUser, noSuchApp, 1, "", nil), x.verify())
	}
	x.start(true, map[string]any{"factory_app": uint64(noSuchApp)}, nil) // nor does the factory
	update := x.call(akitaStranger, accUpdate, dynamic([]byte("2.0")))
	update.OnCompletion, update.ApprovalProgram, update.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
	x.tries(update)
	if x.revision == 2 { // nor the account of an escrow
		x.ready(true, nil)
		x.tries(x.makes(akitaUser, "far", basics.Address{0xee}))
	}
}

// missing runs a group that can name an application and an account that do not
// exist.
func (x *wallets) missing(group ...tx.Transaction) {
	first := x.app(akitaStranger, "")
	first.ApplicationID, first.ApplicationArgs, first.ForeignApps, first.Accounts = x.carrier, nil, []basics.AppIndex{noSuchApp}, []basics.Address{{0xee}, noSuchApp.Address()}
	x.step(append([]tx.Transaction{first}, x.with(group...)...)...)
}

// scant is poor for a group with calls of plugins, which can lack a fee too.
func (x *wallets) scant(group ...tx.Transaction) {
	x.t.Helper()
	for i := range group {
		group[i].Fee.Raw = 1000
	}
	for fee := uint64(1000); fee <= 30_000; fee += 1000 {
		group[len(group)-1].Fee.Raw = fee
		r := x.peek(group...)
		if r.FailureMessage != "" && len(r.FailedAt) > 0 && group[r.FailedAt[0]].ApplicationID != x.id {
			continue
		}
		if x.step(group...) {
			return
		}
	}
}

// accPoor pays more and more for every call, until it is enough for each of the
// calls that the wallet makes.
func accPoor(x *wallets) {
	for _, outside := range []bool{false, true} {
		x.ready(outside, nil)
		for _, call := range x.calls() {
			x.scant(x.with(call()...)...)
		}
		x.ready(outside, nil)
		two := accNew{named: true, name: "two", id: x.plugs[1], methods: 1}
		x.yes(x.adds(akitaUser, two))
		x.needs("ntwo", pluginName(x.plugs[1], basics.Address{}, ""))
		x.scant(x.with(x.call(akitaUser, accRemoveNamed, dynamic([]byte("two"))))...)
		x.yes(x.adds(akitaUser, accNew{id: x.plugs[1], covers: true}))
		coin := uint64(x.coins[0])
		x.scant(x.with(x.lends(akitaUser, x.plugs[1], 1, "", nil), x.acts(x.plugs[1], "any!", x.home), x.verify())...)
		x.scant(x.with(x.lends(akitaUser, x.plugs[0], 1, "rent", []uint64{0}, accFund{0, 3}, accFund{coin, 3}), x.acts(x.plugs[0], "met0", x.purse.Address()), x.verify())...)
		x.needs("erent")
		x.scant(x.with(x.call(akitaUser, accReclaim, dynamic([]byte("rent")), x.claims(accClaim{0, 1 << 60, false})))...)
		// An escrow whose box the group does not name.
		x.purses(outside)
		x.stores(outside, nil, map[string][]byte{"erent": x.purseBox(x.purse, x.purse.Address(), false), pluginName(x.plugs[0], basics.Address{}, "rent"): accRow{}.bytes(x)})
		for _, named := range []bool{false, true} {
			a := x.lends(akitaUser, x.plugs[0], 1, "rent", nil)
			if !named {
				x.names = slices.DeleteFunc(x.names, func(s string) bool { return s == "erent" })
			}
			x.tries(a, x.acts(x.plugs[0], "any!", x.purse.Address()), x.verify())
		}
	}
}

// accForms sends every method in all malformed forms, before the good call.
func accForms(x *wallets) {
	create := x.create(0, 0, 0, 0, "")
	for _, outside := range []bool{false, true} {
		x.ready(outside, nil)
		for _, call := range x.calls() {
			group := call()
			group = x.with(group...)
			at := slices.IndexFunc(group, func(a tx.Transaction) bool { return a.ApplicationID == x.id })
			if outside || at < 0 {
				x.step(group...)
				continue
			}
			for i := len(group) - 1; i >= 0; i-- { // the call that is changed is the last one
				if group[i].ApplicationID == x.id && len(group[i].ApplicationArgs[0]) == 4 && string(group[i].ApplicationArgs[0]) != string(unhex(method(accVerify))) {
					x.variants(create, group[:i+1]...)
					break
				}
			}
			x.step(group...)
		}
		update := func(a tx.Transaction) tx.Transaction {
			a.OnCompletion, a.ApprovalProgram, a.ClearStateProgram = tx.UpdateApplicationOC, x.code.approval, x.code.clear
			return a
		}
		if !outside {
			x.variants(create, x.with(update(x.call(akitaUser, accUpdate, dynamic([]byte("2.0")))))...)
			x.variants(create, x.with(x.verify())...)
		}
		x.each(update(x.call(akitaUser, accUpdate, dynamic([]byte("3.0")))))
		if x.revision == 2 {
			for _, set := range [][2]bool{{false, true}, {true, false}, {false, false}} {
				x.yes(x.call(akitaUser, accSettings, flag(set[0]), flag(set[1])))
				x.each(update(x.call(akitaUser, accUpdate, dynamic([]byte("4.0")))))
			}
		}
		x.tries(x.call(akitaUser, "unknown()void"))
		x.tries(x.app(akitaUser, ""))
	}
}

// accSet calls the setters as everybody.
func accSet(x *wallets) {
	for _, outside := range []bool{false, true} {
		x.ready(outside, map[string]any{"factory_app": uint64(x.staking)})
		user, other := x.addrs[akitaUser], x.addrs[akitaOther]
		coin := uint64(x.coins[1])
		for round := range 2 {
			list := []tx.Transaction{
				x.call(0, accDomain, dynamic([]byte([]string{"https://a", "https://c"}[round]))), x.call(0, accRevocation, word(uint64(x.wallet))), x.call(0, accDAO, word(uint64(x.dao))), x.call(0, accNickname, dynamic([]byte("abc"))),
				x.call(0, accBio, dynamic(bytes.Repeat([]byte("z"), 100))), x.call(0, accBio, dynamic(bytes.Repeat([]byte("z"), 130))), x.call(0, accAvatar, word(coin)), x.call(0, accBanner, word(coin)),
				x.call(0, accAvatar, word(0)), x.call(0, accAvatar, word(12345)), x.call(0, accBanner, word(12345)), x.call(0, accRegister, dynamic(nil)), x.call(0, accRegister, dynamic([]byte("none"))),
				x.call(0, accAssign, other[:], dynamic([]byte("https://a"))), x.call(0, accAssign, user[:], dynamic([]byte("https://b"))), x.call(0, accAdmin, user[:]),
				x.call(0, accRekey, user[:], flag(true)), x.call(0, accPluginAdmin, user[:]), x.call(0, accUpdate, dynamic([]byte("x"))),
			}
			if x.revision == 1 {
				list = append(list, x.call(0, accBalance, encode(x.t, "uint64[]", []uint64{0, coin, 12345})), x.call(0, accCosts, dynamic([]byte("rent")), word(0), dynamic(nil), word(0)))
			}
			for _, a := range list {
				x.needs("erent", "enone")
				x.each(a)
			}
			if round == 0 { // the domain changes, so that the passkey is no longer one
				x.yes(x.call(akitaUser, accDomain, dynamic([]byte("https://c"))))
			}
		}
		// What the account gives away for the rest of a group.
		key := x.addrs[akitaSigner]
		back := x.pay(akitaOwner, 0)
		back.Sender, back.Receiver, back.RekeyTo = x.home, x.home, x.id.Address()
		stays := back
		stays.RekeyTo = basics.Address{}
		for _, last := range []tx.Transaction{back, stays, x.verify(), x.pay(akitaUser, 1)} {
			x.tries(x.call(akitaUser, accRekey, key[:], flag(true)), last)
			x.tries(last, x.call(akitaUser, accRekey, key[:], flag(true)))
			x.tries(x.call(akitaUser, accRekey, x.home[:], flag(true)), x.pay(akitaUser, 1), last)
		}
		x.yes(x.call(akitaUser, accRekey, key[:], flag(false)))
		x.tries(x.verify())
		x.tries(x.call(akitaUser, accRekey, key[:], flag(false)))
		x.tries(x.call(akitaUser, accRegister, dynamic(nil)))
	}
}

func accPluginsTest(x *wallets) {
	for _, outside := range []bool{false, true} {
		x.start(outside, nil, nil)
		x.yes(x.call(akitaUser, accAssign, x.addrs[akitaOther][:], dynamic([]byte("https://a"))))
		user, own := x.addrs[akitaUser], x.id.Address()
		plugin := x.plugs[0]
		remove := func(from int, n accNew) tx.Transaction {
			escrow := n.escrow
			if n.isDefault {
				escrow = ""
			}
			x.needs(pluginName(n.id, n.caller, escrow), "n"+n.name)
			if n.named {
				return x.call(from, accRemoveNamed, dynamic([]byte(n.name)))
			}
			return x.call(from, accRemove, word(uint64(n.id)), n.caller[:], dynamic([]byte(escrow)))
		}
		for i, n := range []accNew{
			{id: plugin}, {id: plugin, methods: 3, admin: true}, {id: plugin, caller: user, acts: 1, rounds: true, covers: true}, {id: plugin, acts: 1}, {id: plugin, acts: 2}, {id: plugin, byKey: true},
			{id: plugin, caller: user, byKey: true}, {id: plugin, caller: own, pause: 5, methods: 1}, {id: plugin, isDefault: true}, {id: plugin, escrow: "rent", reclaims: true}, {id: plugin, reclaims: true},
			{id: plugin, escrow: "rent", isDefault: true, reclaims: true}, {id: 0}, {id: plugin, escrow: "rent", methods: 11, admin: true, rounds: true, covers: true, byKey: true, reclaims: true},
		} {
			for _, named := range []bool{false, true} {
				n.named, n.name = named, "name"
				a := x.adds(akitaStranger, n)
				names := x.names
				x.tries(a)
				for _, from := range []int{akitaUser, akitaOther} {
					x.names = names
					x.tries(x.adds(from, n)) // the second one is there already
				}
				if named && i%2 == 0 { // the plugin is there with another name
					m := n
					m.name = "more"
					x.tries(x.adds(akitaUser, m))
				}
				x.tries(remove(akitaStranger, n))
				switch i % 3 {
				case 0:
					x.tries(x.byDAO(remove(0, n)))
				case 1:
					x.tries(remove(akitaOther, n))
				}
				x.tries(remove(akitaUser, n))
				x.tries(remove(akitaUser, n))
			}
		}
		// A name without its plugin, and a name that is empty.
		n := accNew{named: true, name: "lost", id: x.plugs[1]}
		x.yes(x.adds(akitaUser, n))
		n.named = false
		x.yes(remove(akitaUser, n))
		n.named = true
		x.no(remove(akitaUser, n))
		x.tries(x.adds(akitaUser, n))
		n.name = ""
		x.tries(x.adds(akitaUser, n))
		x.tries(remove(akitaUser, n))
		// The new escrow of a plugin: the factory does not answer as expected.
		for _, answer := range [][]byte{nil, []byte(ok4), slices.Concat([]byte(ok4), word(uint64(x.spare))[1:]), slices.Concat([]byte("none"), word(uint64(x.spare))), slices.Concat([]byte(ok4), word(0)), slices.Concat([]byte(ok4), word(uint64(x.spare)))} {
			x.answers(x.escrows, "new(pay)uint64", answer)
			x.tries(x.adds(akitaUser, accNew{id: x.plugs[1], escrow: "bad"}))
			x.tries(x.adds(akitaUser, accNew{id: x.plugs[1], escrow: "bad", isDefault: true}))
			x.tries(x.makes(akitaUser, "worse", basics.Address{}))
		}
	}
	// An account without money for the deposits.
	x.start(true, map[string]any{"controlled_address": x.addrs[akitaPoor][:]}, nil)
	x.tries(x.adds(akitaUser, accNew{id: x.plugs[0]}))
	if x.revision == 2 { // an escrow that is an account without an application
		x.start(true, nil, map[string][]byte{"eold": x.purseBox(0, x.addrs[akitaUser], false)})
		x.no(x.adds(akitaUser, accNew{id: x.plugs[0], escrow: "old", isDefault: true}))
		x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], escrow: "old"}))
	}
}

func accEscrowsTest(x *wallets) {
	for _, outside := range []bool{false, true} {
		x.start(outside, nil, nil)
		user, other := x.addrs[akitaUser], x.addrs[akitaOther]
		x.yes(x.call(akitaUser, accAssign, other[:], dynamic([]byte("https://a"))))
		if !outside { // the account has the assets too
			x.yes(x.call(akitaUser, accRekey, x.addrs[akitaSigner][:], flag(false)))
			for _, coin := range x.coins {
				x.joins(x.home, coin)
			}
			x.give(x.home)
		}
		for _, name := range []string{"rent", "", "none"} {
			for _, home := range []basics.Address{{}, x.spare.Address(), x.home, user} {
				a := x.makes(akitaUser, name, home)
				names := x.names
				if name == "none" && home.IsZero() {
					continue
				}
				a.Sender = x.addrs[akitaStranger]
				x.tries(a)
				a.Sender = user
				x.names = names
				a.Accounts = []basics.Address{user}
				x.tries(a)
			}
		}
		for i, home := range []basics.Address{x.spare.Address(), x.home, user, {0xee}} { // each with a name of its own
			x.missing(x.makes(akitaUser, fmt.Sprint("home", i), home))
		}
		for i, id := range []uint64{uint64(noSuchApp), 0, uint64(x.spare)} { // what the factory answers
			x.answers(x.escrows, "new(pay)uint64", slices.Concat([]byte(ok4), word(id)))
			x.missing(x.makes(akitaUser, fmt.Sprint("new", i), basics.Address{}))
		}
		x.answers(x.escrows, "new(pay)uint64", slices.Concat([]byte(ok4), word(uint64(x.purse))))
		x.yes(x.makes(akitaUser, "save", basics.Address{}))
		rent := dynamic([]byte("rent"))
		one, two := uint64(x.coins[0]), uint64(x.coins[1])
		plugin := accNew{id: x.plugs[0], escrow: "rent", reclaims: true}
		x.yes(x.adds(akitaUser, plugin))
		plugin.caller = other
		x.yes(x.adds(akitaUser, plugin))
		plugin.caller, plugin.reclaims = user, false
		x.yes(x.adds(akitaUser, plugin))
		nobody, own := basics.Address{}, x.id.Address()
		callers := []basics.Address{nobody, other, user, own}
		// from the plugin itself: a call that it makes
		through := func(a tx.Transaction) []tx.Transaction {
			b := x.acts(x.plugs[0], "make", nobody, a.ApplicationArgs...)
			return []tx.Transaction{b}
		}
		sums := [][]accClaim{{}, {{one, 5, false}}, {{0, 7, true}}, {{one, 5, false}, {two, 6, false}, {0, 1, false}}, {{one, 1 << 40, false}}, {{99, 1, false}}, {{two, 5, true}}, {{two, 1, false}}}
		for range 2 { // open, then locked
			for _, list := range sums {
				for _, caller := range callers {
					x.needs("erent", pluginName(x.plugs[0], caller, "rent"))
					a := x.call(akitaUser, accPlugReclaim, word(uint64(x.plugs[0])), caller[:], rent, x.claims(list...))
					names := x.names
					x.each(a)
					x.names = names
					x.tries(through(a)...)
				}
			}
			for _, assets := range [][]uint64{nil, {one}, {one, two}, {99}} {
				raw := encode(x.t, "uint64[]", assets)
				for _, caller := range callers {
					for off := range 3 {
						paid := x.pay(akitaUser, 100_000*uint64(len(assets)))
						paid.Receiver = x.home
						if off == 1 {
							paid.Amount.Raw++
						} else if off == 2 {
							paid.Receiver = user
						}
						from := map[int]int{0: akitaUser, 1: akitaOther, 2: akitaOther}[off]
						x.needs("erent", pluginName(x.plugs[0], caller, "rent"))
						x.tries(paid, x.call(from, accPlugOptIn, word(uint64(x.plugs[0])), caller[:], rent, raw))
						if off == 0 {
							x.needs("erent", pluginName(x.plugs[0], caller, "rent"))
							a := x.call(akitaUser, accPlugOptIn, word(uint64(x.plugs[0])), caller[:], rent, raw)
							x.tries(paid, through(a)[0])
							x.needs("erent", pluginName(x.plugs[0], caller, "rent"))
							x.tries(x.acts(x.plugs[0], "make", nobody), a) // no payment
						}
					}
				}
				x.needs("erent")
				x.each(x.call(akitaUser, accOptIn, rent, raw))
				x.needs("enone")
				x.each(x.call(akitaUser, accOptIn, dynamic([]byte("none")), raw))
			}
			x.needs("erent")
			x.each(x.call(akitaUser, accReclaim, rent, x.claims(accClaim{one, 3, false}, accClaim{0, 3, true})))
			x.needs("enone")
			x.each(x.call(akitaUser, accReclaim, dynamic([]byte("none")), x.claims(accClaim{one, 3, false})))
			x.needs("enone")
			x.each(x.call(akitaUser, x.sig("lock"), dynamic([]byte("none"))))
			x.needs("erent")
			x.tries(x.call(akitaStranger, x.sig("lock"), rent))
			x.needs("erent")
			x.yes(x.call(akitaUser, x.sig("lock"), rent))
			coins := []accAllowance{{coin: one, kind: 1, amount: 5}}
			x.tries(x.allows(akitaUser, "rent", coins...))
			x.needs("erent", allowName("rent", one))
			x.tries(x.call(akitaUser, accForbid, rent, encode(x.t, "uint64[]", []uint64{one})))
			// The plugin asks for an escrow that is not there.
			x.needs("enone", pluginName(x.plugs[0], nobody, "none"))
			x.tries(x.call(akitaUser, accPlugReclaim, word(uint64(x.plugs[0])), nobody[:], dynamic([]byte("none")), x.claims()))
		}
		x.needs("erent")
		x.yes(x.call(akitaUser, x.sig("lock"), rent))
		x.needs("erent")
		x.tries(x.call(akitaUser, accReclaim, rent, x.claims(accClaim{two, 5, true})))
		x.needs("erent")
		x.tries(x.call(akitaUser, accReclaim, rent, x.claims(accClaim{two, 5, true})))
		x.needs("erent")
		x.tries(x.call(akitaUser, accRegister, rent))
	}
	// Boxes that no method writes: a plugin with an escrow that is not there.
	who := basics.Address{}
	x.start(true, nil, map[string][]byte{pluginName(x.plugs[0], who, "rent"): accRow{reclaims: true, escrow: 5}.bytes(x)})
	x.needs("erent", pluginName(x.plugs[0], who, "rent"))
	x.tries(x.call(akitaUser, accPlugReclaim, word(uint64(x.plugs[0])), who[:], dynamic([]byte("rent")), x.claims()))
	paid := x.pay(akitaUser, 0)
	paid.Receiver = x.home
	x.needs("erent", pluginName(x.plugs[0], who, "rent"))
	x.tries(paid, x.call(akitaUser, accPlugOptIn, word(uint64(x.plugs[0])), who[:], dynamic([]byte("rent")), encode(x.t, "uint64[]", []uint64{})))
}

func accKeysTest(x *wallets) {
	key := "x" + string(x.key[:])
	add := func(from int, first, last uint64, groups ...[]byte) tx.Transaction {
		x.needs(key)
		return x.call(from, accKey, x.key[:], accList(32, groups...), word(first), word(last))
	}
	remove := func(from int) tx.Transaction { x.needs(key); return x.call(from, accNoKey, x.key[:]) }
	g := func(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }
	for _, outside := range []bool{false, true} {
		x.start(outside, nil, nil)
		x.yes(x.call(akitaUser, accAssign, x.addrs[akitaOther][:], dynamic([]byte("https://a"))))
		x.tries(remove(akitaUser))
		x.tries(add(akitaStranger, 1, 1000, g(1)))
		x.yes(add(akitaUser, 1, 1000, g(1)))
		x.tries(add(akitaStranger, 1, 1000, g(2)))
		x.yes(add(akitaOther, 1, 1000, g(2), g(3)))
		x.no(add(akitaUser, 2, 1000, g(4)))
		x.no(add(akitaUser, 1, 1001, g(4)))
		x.yes(add(akitaUser, 1, 1000))
		x.no(remove(akitaStranger))
		x.yes(remove(akitaOther))
		x.yes(add(akitaUser, 1, 2))
		x.yes(remove(akitaStranger))
		x.yes(add(akitaUser, 1, x.round()+1))
		x.tries(remove(akitaStranger))
		x.tries(remove(akitaStranger))

		// More and more groups, until the list is full.
		x.tries(remove(akitaUser))
		many := make([][]byte, 60)
		for i := range many {
			many[i] = g(byte(i))
		}
		for round := range 18 {
			for i := range 34 { // each name allows for some more bytes
				x.needs(fmt.Sprint("room", i))
			}
			if !x.tries(add(akitaUser, 1, 1<<40, many...)) && round < 1 {
				x.t.Fatal(x.arm, "no room for groups")
			}
		}
		for i := range 34 {
			x.needs(fmt.Sprint("room", i))
		}
		x.yes(remove(akitaUser))

		// A plugin that needs the key, and groups that have it.
		x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], byKey: true}))
		group := func(from int, lease bool) []tx.Transaction {
			x.needs(key)
			a := x.lends(from, x.plugs[0], 1, "", nil)
			if lease {
				a.Lease = x.key
			}
			return x.with(a, x.acts(x.plugs[0], "any!", x.home), x.verify())
		}
		x.step(group(akitaUser, false)...)
		x.step(group(akitaOther, false)...)
		x.step(group(akitaStranger, true)...)
		x.needs("x" + string(make([]byte, 32)))
		x.step(group(akitaStranger, false)...)
		for _, c := range []struct {
			first, last int
			count, at   int
			lease       bool
		}{{-1, 50, 1, 0, true}, {1, 50, 1, 0, true}, {2, 50, 1, 0, true}, {-3, 1, 1, 0, true}, {-3, 0, 1, 0, true}, {3, 50, 1, 0, true}, {4, 50, 1, 0, true}, {9, 50, 1, 0, true}, {-3, 2, 1, 0, true}, {-3, 3, 1, 0, true}, {-1, 50, 3, 2, true}, {-1, 50, 3, 0, true}, {-1, 50, 2, 5, true}, {-1, 50, 0, 5, true}, {-1, 50, 1, 0, false}} {
			x.key[2]++ // a lease works once
			key = "x" + string(x.key[:])
			next := group(akitaStranger, c.lease)
			list := [][]byte{}
			for i := range c.count {
				list = append(list, g(byte(i)))
			}
			if c.at < len(list) {
				list[c.at] = x.groupID(1, next)
			}
			now := int(x.round())
			x.tries(add(akitaUser, uint64(now+c.first), uint64(now+c.last), list...))
			x.step(next...)
			x.step(next...)
			x.tries(remove(akitaUser))
		}
	}
}

// accPauses asks whether a plugin may be called at each point of its pause and
// of that of a method. Each new wallet takes the same time.
func accPauses(x *wallets) {
	none, user := basics.Address{}, x.addrs[akitaUser]
	x.purses(true)
	x.alone = true
	renew := func(row accRow) { x.stores(true, nil, map[string][]byte{pluginName(5, none, ""): row.bytes(x)}) }
	ask := func(name string) {
		x.needs(pluginName(5, none, ""))
		x.tries(x.call(akitaStranger, x.sig("canCall"), word(5), x.kind(1), user[:], dynamic(nil), []byte(name)))
	}
	seconds, blocks := int(x.now()), int(x.round())
	renew(accRow{})
	seconds, blocks = int(x.now())-seconds, int(x.round())-blocks
	at := func(rounds bool, called int) uint64 {
		if rounds {
			return uint64(max(int(x.round())+blocks+called, 0))
		}
		return uint64(max(int(x.now())+seconds+called, 0))
	}
	for _, rounds := range []bool{false, true} {
		for _, called := range []int{-20, -5, -1, 0, 1, 2, 3, 4, 5, 30} {
			for _, pause := range []uint64{0, 1, 2, 10, 1 << 63} {
				renew(accRow{rounds: rounds, called: at(rounds, called), pause: pause, byKey: pause == 2 && called == 30, methods: []accMethod{{"abcd", 0, 0}, {"efgh", 1, 1}}[:called&1*2]})
				for _, name := range []string{"abcd", "efgh", "zzzz"} {
					ask(name)
				}
			}
		}
		for called := -7; called < 4; called++ {
			for _, pause := range []uint64{0, 1, 5} {
				renew(accRow{rounds: rounds, methods: []accMethod{{"abcd", pause, at(rounds, called)}}})
				ask("abcd")
			}
		}
	}
	// The same points for a call of the plugin, and the last moment of one.
	x.alone = false
	id := x.plugs[0]
	seconds, blocks = int(x.now()), int(x.round())
	x.start(true, nil, nil)
	seconds, blocks = int(x.now())-seconds, int(x.round())-blocks
	lend := func(row accRow, offsets ...uint64) {
		x.start(true, nil, map[string][]byte{pluginName(id, none, ""): row.bytes(x)})
		x.tries(x.lends(akitaUser, id, 1, "", offsets), x.acts(id, "met0", x.home), x.verify())
	}
	for _, rounds := range []bool{false, true} {
		for off := -8; off < 5; off++ {
			if off < -2 {
				lend(accRow{rounds: rounds, pause: 5, called: at(rounds, off)})
				lend(accRow{rounds: rounds, methods: []accMethod{{"met0", 5, at(rounds, off)}}}, 0)
			} else {
				lend(accRow{rounds: rounds, valid: at(rounds, off)})
			}
		}
	}
}

func accGetters(x *wallets) {
	x.ready(true, nil)
	user, other := x.addrs[akitaUser], x.addrs[akitaOther]
	x.key[0]++
	x.needs("x" + string(x.key[:]))
	x.yes(x.call(akitaUser, accKey, x.key[:], accList(32), word(1), word(5)))
	x.key[0]--
	second := x.key
	second[0]++
	coin := uint64(x.coins[0])
	keys := []any{[]any{uint64(x.plugs[0]), make([]byte, 32), "rent"}, []any{uint64(1), user[:], "a name"}, []any{uint64(x.plugs[0]), user[:], ""}}
	refs := func() {
		x.needs("x"+string(user[:]), "nboss", "nnone", "erent", "enone", "x"+string(x.key[:]), "x"+string(second[:]), pluginName(x.plugs[0], basics.Address{}, "rent"), pluginName(1, user, "a name"),
			pluginName(x.plugs[0], user, ""), pluginName(x.plugs[1], x.id.Address(), ""), allowName("rent", 0), allowName("rent", coin), allowName("rent", 5))
	}
	ask := func(signature string, args ...[]byte) bool {
		refs()
		return x.tries(x.call(akitaStranger, signature, args...))
	}
	lists := map[string][][]byte{
		accGetPlugins:    {encode(x.t, "(uint64,address,string)[]", []any{}), encode(x.t, "(uint64,address,string)[]", keys[:1]), encode(x.t, "(uint64,address,string)[]", keys), encode(x.t, "(uint64,address,string)[]", append(keys, keys...))},
		accGetNamed:      {x.texts(), x.texts("boss"), x.texts("none", "boss", "boss")},
		x.sig("escrows"): {x.texts(), x.texts("rent"), x.texts("none", "rent", "none", "rent")},
		accGetKeys:       {accList(32), accList(32, x.key[:]), accList(32, second[:], user[:], x.key[:])},
		accGetDomains:    {accList(32), accList(32, other[:]), accList(32, user[:], other[:], other[:])},
	}
	for _, signature := range slices.Sorted(func(yield func(string) bool) {
		for k := range lists {
			if !yield(k) {
				return
			}
		}
	}) {
		for _, raw := range lists[signature] {
			if !ask(signature, raw) {
				x.t.Fatal(x.arm, "no answer from", signature)
			}
		}
		raw := lists[signature][min(2, len(lists[signature])-1)]
		for i := range raw {
			if i%8 > 1 && i > 60 {
				continue
			}
			ask(signature, flipped(raw, i, 1))
			ask(signature, flipped(raw, i, 0x80))
			ask(signature, raw[:i])
		}
		ask(signature, append(slices.Clone(raw), 0))
	}
	own := x.id.Address()
	refs() // the name stays when its plugin goes
	x.tries(x.call(akitaUser, accRemove, word(uint64(x.plugs[1])), own[:], dynamic(nil)))
	ask(accGetNamed, x.texts("boss", "none"))
	if x.revision == 1 {
		for _, answer := range []string{"", ok4[:2], ok4, ok4 + strings.Repeat("\x01", 15), ok4 + strings.Repeat("\x01", 17), "oops" + strings.Repeat("\x01", 16), ok4 + strings.Repeat("\xff", 16), ok4 + strings.Repeat("\x00", 8) + strings.Repeat("\xff", 8), ok4 + strings.Repeat("\xff", 8) + strings.Repeat("\x00", 8), ok4 + strings.Repeat("\x01", 16)} {
			x.answers(x.staking, "getEscrowInfo(address,uint64)(uint64,uint64)", []byte(answer))
			ask(accBalance, encode(x.t, "uint64[]", []uint64{coin, 0}))
			ask(accBalance, encode(x.t, "uint64[]", []uint64{0}))
		}
		for _, list := range []any{nil, []byte("short"), uint64(5), words(uint64(x.staking), 2, 3)} {
			x.set(x.dao, "aal", list)
			ask(accBalance, encode(x.t, "uint64[]", []uint64{coin}))
			ask(accBalance, encode(x.t, "uint64[]", []uint64{0}))
		}
	}
	for _, assets := range [][]uint64{{}, {0}, {5, coin, 0}} {
		ask(accGetAllow, dynamic([]byte("rent")), encode(x.t, "uint64[]", assets))
		ask(accGetAllow, dynamic(nil), encode(x.t, "uint64[]", assets))
	}
	none := basics.Address{}
	for _, id := range []basics.AppIndex{x.plugs[0], x.plugs[1], 1} {
		for kind := range uint64(5) {
			for _, who := range []basics.Address{none, user, x.id.Address()} {
				for _, escrow := range []string{"", "rent", "a name of more than twenty bytes"} {
					for _, name := range []string{"met0", "met2", "met9"} {
						at := map[uint64]basics.Address{1: none, 2: x.id.Address()}
						caller, known := at[kind]
						if !known || x.revision == 1 && kind != 1 {
							caller = who
						}
						if name := pluginName(id, caller, escrow); len(name) <= 64 {
							x.needs(name)
						}
						x.tries(x.call(akitaStranger, x.sig("canCall"), word(uint64(id)), x.kind(kind), who[:], dynamic([]byte(escrow)), []byte(name)))
					}
				}
			}
		}
	}
	if x.revision == 1 { // the wallet has the asset itself
		x.start(false, nil, nil)
		x.rekeyed[x.id.Address()] = akitaSigner
		joins := tx.Transaction{Type: protocol.AssetTransferTx}
		joins.Sender, joins.AssetReceiver, joins.XferAsset, joins.Fee.Raw, joins.RekeyTo = x.id.Address(), x.id.Address(), x.coins[0], 1000, x.id.Address()
		x.yes(x.call(akitaUser, accRekey, x.addrs[akitaSigner][:], flag(true)), joins)
		gift := tx.Transaction{Type: protocol.AssetTransferTx}
		gift.Sender, gift.AssetReceiver, gift.XferAsset, gift.AssetAmount, gift.Fee.Raw = x.addrs[akitaOwner], x.id.Address(), x.coins[0], 7, 1000
		x.must("setup.gift", gift)
		x.answers(x.staking, "getEscrowInfo(address,uint64)(uint64,uint64)", []byte(ok4+strings.Repeat("\x01", 16)))
		x.yes(x.call(akitaStranger, accBalance, encode(x.t, "uint64[]", []uint64{coin})))
	}
}

// accLend sends groups with plugins of all kinds, and with everything between
// the call that lends the account and the one that wants it back.
func accLend(x *wallets, outside bool) {
	none, user, other := basics.Address{}, x.addrs[akitaUser], x.addrs[akitaOther]
	methods := []accMethod{{"met0", 0, 0}, {"met1", 5, 0}, {"met2", 1 << 40, 1}}
	rows := []accRow{{}, {acts: 1, covers: true}, {methods: methods}, {pause: 1}, {pause: 1000, called: 1}, {pause: 3, rounds: true, methods: methods}, {valid: 1}, {valid: 1, rounds: true}, {admin: true, acts: 1}, {admin: true, covers: true}, {methods: []accMethod{{"met0", 5, 1 << 40}, {"met1", 5, 0}, {"met2", 0, 1 << 40}}}, {rounds: true, methods: []accMethod{{"met0", 5, 1 << 40}, {"met1", 5, 0}, {"met2", 0, 1 << 40}}}, {acts: 1, rounds: true, pause: 40, called: 1 << 40}, {rounds: true, methods: []accMethod{{"met0", 0, 0}, {"met1", 5, 0}, {"met2", 1, 0}}}}
	for i, row := range rows {
		for _, escrow := range []string{"", "rent"} {
			for _, caller := range []basics.Address{none, user} {
				if caller == user && i > 2 && i != 8 {
					continue
				}
				id := x.plugs[0]
				name := pluginName(id, caller, escrow)
				boxes := map[string][]byte{}
				x.purses(outside)
				var spending basics.Address
				if escrow != "" {
					spending = x.purse.Address()
					row.escrow = uint64(x.purse)
					boxes["erent"] = x.purseBox(x.purse, spending, false)
				} else {
					row.escrow = 0
				}
				boxes[name], boxes["nboss"] = row.bytes(x), accKeyOf(uint64(id), caller, escrow)
				x.stores(outside, nil, boxes)
				if escrow == "" {
					spending = x.home
				}
				kind := map[basics.Address]uint64{none: 1, user: 3}[caller]
				offsets := []uint64{0, 1, 2, 0}[:len(row.methods)+min(len(row.methods), 1)]
				group := func(calls ...tx.Transaction) []tx.Transaction {
					return append([]tx.Transaction{x.lends(akitaUser, id, kind, escrow, offsets)}, calls...)
				}
				act := func(name string, back bool) tx.Transaction {
					if back {
						return x.acts(id, name, spending)
					}
					return x.acts(id, name, none)
				}
				x.tries(group(act("met0", true), x.verify())...)
				x.tries(group(act("met0", false), act("met1", true), x.verify())...)
				x.tries(group(act("met0", false), act("met1", false), act("met2", true), x.verify())...)
				x.tries(group(act("met1", false), act("met1", true), x.verify())...)
				x.tries(group(act("met", true), x.verify())...)
				x.tries(group(act("", true), x.verify())...)
				x.tries(group(act("met0", false), x.verify())...)
				x.tries(group(act("met0", true))...)
				x.tries(group()...)
				x.tries(group(x.verify())...)
				x.tries(group(x.pay(akitaUser, 1), act("met0", true), x.pay(akitaUser, 2), x.verify())...)
				x.tries(append([]tx.Transaction{x.verify()}, group(act("met0", true), x.verify())...)...)
				change := func(change func(a *tx.Transaction)) tx.Transaction {
					a := act("met0", true)
					a.ApplicationArgs = slices.Clone(a.ApplicationArgs)
					change(&a)
					return a
				}
				for _, a := range []tx.Transaction{
					change(func(a *tx.Transaction) { a.ApplicationID = x.plugs[1] }), change(func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC }), change(func(a *tx.Transaction) { a.ApplicationArgs = a.ApplicationArgs[:1] }),
					change(func(a *tx.Transaction) { a.ApplicationArgs = nil }), change(func(a *tx.Transaction) { a.ApplicationArgs[1] = word(1) }), change(func(a *tx.Transaction) { a.ApplicationArgs[1] = make([]byte, 9) }),
				} {
					x.tries(group(a, x.verify())...)
					x.tries(group(act("met0", false), a, x.verify())...)
				}
				if i > 2 && i != 8 && i != 9 {
					continue
				}
				// Other forms of the end.
				last := x.verify()
				for _, change := range []func(a *tx.Transaction){
					func(a *tx.Transaction) { a.OnCompletion = tx.OptInOC }, func(a *tx.Transaction) { a.ApplicationArgs = append(slices.Clone(a.ApplicationArgs), nil) }, func(a *tx.Transaction) { a.ApplicationArgs = nil },
					func(a *tx.Transaction) { a.ApplicationArgs = [][]byte{unhex(method(accGetAdmin))} },
				} {
					a := last
					change(&a)
					x.tries(group(act("met0", true), a)...)
				}
				back := x.pay(akitaOwner, 0)
				back.Sender, back.Receiver, back.RekeyTo = x.home, x.home, x.id.Address()
				x.tries(group(act("met0", true), back)...)
				back.RekeyTo = none
				x.tries(group(act("met0", true), back, x.verify())...)
				// Offsets that are wrong, and other ways to ask.
				for _, bad := range [][]uint64{{}, {1}, {2}, {3}, {0, 9}, {1 << 60}} {
					offsets = bad
					x.tries(group(act("met0", true), x.verify())...)
				}
				offsets = []uint64{0, 0, 0}
				for k := range uint64(5) {
					for _, from := range []int{akitaUser, akitaStranger} {
						x.needs(name)
						x.tries(x.lends(from, id, k, escrow, offsets), act("met0", true), x.verify())
					}
				}
				named := func(name string, from int) tx.Transaction {
					a := x.lends(from, id, kind, escrow, offsets)
					a.ApplicationArgs = append([][]byte{unhex(method(x.sig("lendNamed"))), dynamic([]byte(name))}, a.ApplicationArgs[2:]...)
					x.needs("n" + name)
					return a
				}
				x.tries(named("boss", akitaUser), act("met0", true), x.verify())
				x.tries(named("none", akitaUser), act("met0", true), x.verify())
				// Fees that the wallet pays back.
				for _, fee := range []uint64{1000, 271_999, 272_000, 272_001, 1_000_000} {
					all := x.with(group(act("met0", true), x.verify())...)
					all[len(all)-3].Fee.Raw = fee
					x.step(all...)
				}
				// The plugin changes the administrator.
				change2 := func(to basics.Address) tx.Transaction {
					return x.acts(id, "met0", spending, unhex(method(accPluginAdmin)), to[:])
				}
				x.tries(group(change2(other), x.verify())...)
				x.tries(x.call(akitaOther, accAdmin, user[:]))
				x.tries(group(act("met0", true), x.acts(id, "met0", none, unhex(method(accPluginAdmin)), user[:]), x.verify())...)
				x.tries(group(x.acts(id, "met0", none, unhex(method(accPluginAdmin)), user[:]), x.acts(id, "met0", spending, unhex(method(accPluginAdmin)), user[:]), x.verify())...)
				outer := x.call(akitaUser, accPluginAdmin, user[:])
				x.tries(group(act("met0", true), x.verify(), outer)...)
				x.tries(outer)
			}
		}
	}
	// The administrator's own plugin.
	x.start(outside, nil, nil)
	x.yes(x.adds(akitaUser, accNew{id: x.plugs[0], caller: x.id.Address(), acts: 1}))
	x.yes(x.call(akitaUser, accAssign, other[:], dynamic([]byte("https://a"))))
	for _, from := range []int{akitaUser, akitaOther, akitaStranger} {
		x.needs(pluginName(x.plugs[0], x.id.Address(), ""))
		x.tries(x.lends(from, x.plugs[0], 2, "", nil), x.acts(x.plugs[0], "any!", x.home), x.verify())
	}
	// The plugin is removed while it has the account.
	x.yes(x.adds(akitaUser, accNew{id: x.plugs[1], admin: true}))
	x.needs(pluginName(x.plugs[1], none, ""))
	x.tries(x.lends(akitaUser, x.plugs[1], 1, "", nil), x.acts(x.plugs[1], "any!", x.home), x.verify())
	x.set2("current_plugin", accKeyOf(uint64(x.plugs[1]), none, ""))
}

// set2 is for a state that no method leaves behind: a plugin acts that the
// wallet no longer has.
func (x *wallets) set2(key string, value []byte) {
	x.t.Helper()
	x.names = nil
	for _, there := range []bool{false, true} {
		boxes := map[string][]byte{}
		id := x.plugs[1]
		if there {
			boxes[pluginName(id, basics.Address{}, "")] = accRow{}.bytes(x)
		}
		x.start(true, map[string]any{key: value}, boxes)
		user := x.addrs[akitaUser]
		// The account goes to the plugin by hand.
		home := id.Address()
		x.yes(x.call(akitaUser, accRekey, home[:], flag(false)))
		x.needs(pluginName(id, basics.Address{}, ""))
		x.tries(x.acts(id, "any!", basics.Address{}, unhex(method(accPluginAdmin)), user[:]))
	}
}

// accAllowances spends from allowances of all kinds at all times.
func accAllowances(x *wallets, outside bool) {
	none := basics.Address{}
	id := x.plugs[0]
	x.start(outside, nil, nil)
	coin := uint64(x.coins[0])
	x.yes(x.makes(akitaUser, "rent", none))
	x.yes(x.call(akitaUser, accAssign, x.addrs[akitaOther][:], dynamic([]byte("https://a"))))
	rent := dynamic([]byte("rent"))
	good := accAllowance{coin: coin, kind: 1, amount: 5, interval: 1}
	for _, from := range []int{akitaStranger, akitaOther, akitaUser} {
		x.tries(x.allows(from, "rent", good))
	}
	x.tries(x.allows(akitaUser, "none", good))
	for _, bad := range []accAllowance{{kind: 0, interval: 1}, {kind: 4, interval: 1}, {kind: 1}, {kind: 2}, {kind: 3}, {kind: 3, most: 9, amount: 4, interval: 1, rounds: true}} {
		bad.coin = 77
		x.tries(x.allows(akitaUser, "rent", bad))
		x.needs("erent", allowName("rent", 77))
		x.tries(x.call(akitaUser, accForbid, rent, encode(x.t, "uint64[]", []uint64{77})))
	}
	x.needs("erent", allowName("rent", coin))
	a := x.call(akitaUser, accForbid, rent, encode(x.t, "uint64[]", []uint64{coin}))
	names := x.names
	a.Sender = x.addrs[akitaStranger]
	x.tries(a)
	x.names = names
	x.tries(x.byDAO(a))
	x.names = names
	x.tries(x.byDAO(a))
	x.needs("enone")
	x.tries(x.call(akitaUser, accForbid, dynamic([]byte("none")), encode(x.t, "uint64[]", []uint64{coin})))

	rng := rand.New(rand.NewPCG(7, 7))
	odd := []accAllowance{ // an interval of nothing, times that are ahead, more spent than allowed, and too much for a payment
		{kind: 2, amount: 9}, {kind: 3, amount: 9, most: 9}, {kind: 2, amount: 9, interval: 5, start: 1 << 40}, {kind: 2, amount: 9, interval: 5, last: 1 << 40}, {kind: 3, amount: 9, most: 9, interval: 5, last: 1 << 40},
		{kind: 1, amount: 5, spent: 6}, {kind: 2, amount: 5, spent: 6, interval: 1 << 40, last: 1 << 30}, {kind: 3, amount: 1 << 63, most: 9, interval: 1}, {kind: 3, amount: 1, most: 9, interval: 5, spent: 1<<64 - 1}, {kind: 1, amount: 1 << 62}, {kind: 3, amount: 1, most: 9, interval: 5, spent: 1<<64 - 1, last: 1 << 30},
		{kind: 3, amount: 1, most: 9, interval: 5, start: 1 << 30},
	}
	for i := range 60 + 4*len(odd) {
		rounds := i%2 == 1
		x.purses(outside)
		now := x.now()
		if rounds {
			now = x.round()
		}
		at := func() uint64 { return []uint64{0, 1, now / 2, now - min(now, 3), now, now + 5, now + 500}[rng.IntN(7)] }
		all := accAllowance{coin: []uint64{0, coin}[i/2%2], kind: byte(rng.IntN(5)), most: rng.Uint64N(300), amount: rng.Uint64N(200), spent: rng.Uint64N(200), interval: []uint64{0, 1, 3, 10, 1000}[rng.IntN(5)], last: at(), start: at(), rounds: rounds}
		if i%3 > 0 { // more often one that works
			all.kind, all.interval = byte(1+rng.IntN(3)), max(all.interval, 1)
			all.last, all.start, all.spent = min(all.last, now), min(all.start, now, all.last), min(all.spent, all.amount)
		}
		if i >= 60 {
			all = odd[(i-60)/4]
			all.coin, all.rounds = []uint64{0, coin}[i/2%2], rounds
			if all.last == 1<<30 {
				all.last = now
			}
			if all.start == 1<<30 {
				all.start = now
			}
		}
		row := accRow{escrow: uint64(x.purse)}
		if i%5 == 0 && x.revision == 2 {
			row.escrow = 0
		}
		boxes := map[string][]byte{pluginName(id, none, "rent"): row.bytes(x), "erent": x.purseBox(x.purse, x.purse.Address(), false), allowName("rent", all.coin): all.bytes()}
		if i%17 == 16 {
			delete(boxes, "erent")
		}
		x.stores(outside, nil, boxes)
		if !outside && all.coin != 0 { // the account of the wallet has no assets yet
			x.yes(x.call(akitaUser, accRekey, x.addrs[akitaSigner][:], flag(false)))
			x.joins(x.home, x.coins[0])
			x.give(x.home)
			x.gives(x.home, x.coins[0], 1000)
		}
		for range 6 {
			value := []uint64{0, 1, all.amount, all.amount + 1, all.amount - min(all.amount, all.spent), all.most, all.most + 1, rng.Uint64N(100)}[rng.IntN(8)]
			if i >= 60 {
				value = min(value, 1<<61)
			}
			funds := []accFund{{all.coin, value}}
			if rng.IntN(6) == 0 {
				funds = append(funds, accFund{all.coin, 1})
			} else if rng.IntN(9) == 0 {
				funds = append(funds, accFund{123, 1})
			}
			x.tries(x.lends(akitaUser, id, 1, "rent", nil, funds...), x.acts(id, "any!", x.purse.Address()), x.verify())
			if rng.IntN(3) == 0 {
				x.jump(rng.Uint64N(15))
			}
		}
	}
}

func accRandom(x *wallets, rng *rand.Rand) {
	for range 3 {
		x.ready(rng.IntN(2) == 0, nil)
		user, other := x.addrs[akitaUser], x.addrs[akitaOther]
		coin := uint64(x.coins[0])
		callers := []basics.Address{{}, user, other, x.id.Address()}
		escrows := []string{"", "rent", "rent", "save", "mine"}
		people := []int{akitaUser, akitaUser, akitaUser, akitaOther, akitaStranger}
		on := func() bool { return rng.IntN(3) == 0 }
		for range 70 {
			from, escrow, id := people[rng.IntN(5)], escrows[rng.IntN(5)], x.plugs[rng.IntN(2)]
			caller := callers[rng.IntN(4)]
			raw := dynamic([]byte(escrow))
			spending := map[string]basics.Address{"": x.home, "rent": x.purse.Address(), "save": x.purse.Address(), "mine": x.spare.Address()}[escrow]
			switch rng.IntN(12) {
			case 0:
				n := accNew{named: on(), name: "boss", id: id, caller: caller, escrow: escrow, acts: byte(rng.IntN(2)), pause: rng.Uint64N(3) * 5, methods: rng.IntN(3), admin: on(), rounds: on(), byKey: on(), covers: on(), reclaims: on(), isDefault: on()}
				x.tries(x.adds(from, n))
			case 1:
				x.needs(pluginName(id, caller, escrow))
				x.tries(x.call(from, accRemove, word(uint64(id)), caller[:], raw))
			case 2:
				x.needs("nboss", pluginName(id, caller, ""), pluginName(id, caller, escrow), pluginName(x.plugs[1], x.id.Address(), ""))
				x.tries(x.call(from, accRemoveNamed, dynamic([]byte("boss"))))
			case 3:
				x.tries(x.allows(from, escrow, accAllowance{coin: []uint64{0, coin}[rng.IntN(2)], kind: byte(1 + rng.IntN(3)), amount: rng.Uint64N(100), most: rng.Uint64N(200), interval: rng.Uint64N(5), rounds: on()}))
			case 4:
				x.needs("e"+escrow, allowName(escrow, coin))
				x.tries(x.call(from, accForbid, raw, encode(x.t, "uint64[]", []uint64{coin})))
			case 5:
				x.needs("e" + escrow)
				x.tries(x.call(from, x.sig("lock"), raw))
			case 6:
				x.needs("e" + escrow)
				x.tries(x.call(from, accReclaim, raw, x.claims(accClaim{coin, rng.Uint64N(9), false}, accClaim{0, rng.Uint64N(9), on()})))
			case 7:
				x.jump(rng.Uint64N(20))
			default:
				funds := []accFund{}
				if escrow != "" && on() {
					funds = append(funds, accFund{[]uint64{0, coin}[rng.IntN(2)], rng.Uint64N(60)})
				}
				kind := 1 + rng.Uint64N(3)
				x.needs(pluginName(id, caller, escrow))
				names := []string{"met0", "met1", "met9"}
				group := []tx.Transaction{x.lends(from, id, kind, escrow, []uint64{rng.Uint64N(2), 1}, funds...)}
				if on() {
					group = append(group, x.acts(id, names[rng.IntN(3)], basics.Address{}))
				}
				x.tries(append(group, x.acts(id, names[rng.IntN(3)], spending), x.verify())...)
			}
		}
	}
}

func TestM1AkitaWallet1(t *testing.T) {
	akitaWalletTest(t, 1, akitaWallet1)
}

func TestM1AkitaWallet2(t *testing.T) {
	akitaWalletTest(t, 2, akitaWallet2)
}

// TestM1AkitaWalletLending compares what a call needs that lends the account to a
// plugin: with up to 16 allowances of every kind, and with up to eight calls of
// the plugin, that has its own list of methods or none.
func TestM1AkitaWalletLending(t *testing.T) {
	for revision, digest := range map[int]string{1: akitaWallet1, 2: akitaWallet2} {
		t.Run(fmt.Sprint("revision-", revision), func(t *testing.T) {
			family := fmt.Sprint("akita-wallet-", revision)
			p := newPilotIn(t, akitaTable, family, family, pair{audit(t, digest), audit(t, akitaEmpty)})
			needs := map[string]map[string]int{"R2": {}, "TealGo": {}}
			p.run("lending", func(w *world) {
				x := newWallets(w, revision)
				id, none := x.plugs[0], basics.Address{}
				measure := func(name string, from tx.Transaction, calls int, method string, back basics.Address) {
					group := []tx.Transaction{from}
					for i := range calls {
						to := none
						if i == calls-1 {
							to = back
						}
						group = append(group, x.acts(id, method, to))
					}
					all := x.with(append(group, x.verify())...)
					n, e := x.world.needs(len(all)-len(group)-1, all...)
					if e != nil {
						t.Fatal(x.arm, name, e)
					}
					needs[x.arm][name] = n
				}
				for _, coin := range []uint64{0, uint64(x.coins[0])} {
					for kind := range byte(6) {
						a := accAllowance{coin: coin, kind: kind/2 + 1, most: 1 << 40, amount: 1 << 30, interval: 1000, start: 1, last: 1, rounds: kind%2 == 1}
						if a.kind == 3 {
							a.spent = 1 << 20 // what has grown
						}
						x.purses(true)
						row := accRow{escrow: uint64(x.purse)}
						x.stores(true, nil, map[string][]byte{pluginName(id, none, "rent"): row.bytes(x), "erent": x.purseBox(x.purse, x.purse.Address(), false), allowName("rent", coin): a.bytes()})
						for n := range 17 {
							name := fmt.Sprintf("%02d allowances of kind %d, rounds %t, for %s", n, a.kind, a.rounds, map[bool]string{true: "ALGO", false: "an asset"}[coin == 0])
							measure(name, x.lends(akitaUser, id, 1, "rent", nil, slices.Repeat([]accFund{{coin, 1}}, n)...), 1, "met0", x.purse.Address())
						}
					}
				}
				for i := range 32 {
					x.purses(true)
					on := func(bit int) bool { return i>>bit&1 == 1 }
					row, caller, kind, escrow, back := accRow{covers: on(3), rounds: on(4)}, none, uint64(1), "", x.home
					if on(0) {
						row.methods = []accMethod{{"met1", 0, 0}, {"met0", 0, 1}}
					}
					if on(1) {
						row.escrow, escrow, back = uint64(x.purse), "rent", x.purse.Address()
					}
					if on(2) {
						caller, kind, row.acts = x.addrs[akitaUser], 3, 1
					}
					x.stores(true, nil, map[string][]byte{pluginName(id, caller, escrow): row.bytes(x), "erent": x.purseBox(x.purse, x.purse.Address(), false)})
					for calls := range 9 {
						if calls == 0 {
							continue
						}
						offsets := slices.Repeat([]uint64{1}, calls*len(row.methods)/2)
						name := fmt.Sprintf("%02d calls, methods %t, escrow %t, own caller %t, pays fees %t, rounds %t", calls, on(0), on(1), on(2), on(3), on(4))
						measure(name, x.lends(akitaUser, id, kind, escrow, offsets), calls, "met0", back)
					}
				}
			}, calm)
			sameNeeds(t, needs)
		})
	}
}
