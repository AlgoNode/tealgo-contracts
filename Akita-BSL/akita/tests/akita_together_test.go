//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/ledger/simulation"
)

// The deployed programs of the second account factory's surroundings.
const (
	akitaAccount2   = "f59520de0e4596224012fd202429308051c1ec57c2a3d7c009f8acfe81bba834"
	akitaEscrows2   = "17e08cb99341b19ce37a1c6422521bbf0c5c5db9c1609011bc5cdbb08feb0554"
	akitaValidator2 = "aa41f1b74d7d6444bf9a1fc7cb7afcf470f8cd03a57406f24ad9ae9049b2242e"
)

// akitaReal is the deployed program of a contract of Akita, or its port.
func akitaReal(t *testing.T, digest, port string, ports bool) pair {
	if ports {
		return built(t, port).pair
	}
	return akitaPair(t, digest)
}

// real creates a contract of Akita.
func (x *factories) real(programs pair, signature string, args ...[]byte) basics.AppIndex {
	x.t.Helper()
	a := x.app(akitaOwner, "", args...)
	if a.ApplicationArgs = nil; signature != "" {
		a.ApplicationArgs = append([][]byte{unhex(method(signature))}, args...)
	}
	a.ApplicationID, a.ExtraProgramPages = 0, 3
	a.ApprovalProgram, a.ClearStateProgram = programs.approval, programs.clear
	id := x.must("setup.real", a).Txns[0].Txn.ApplyData.ApplicationID
	pay := x.pay(akitaOwner, 1_000_000)
	pay.Receiver = id.Address()
	x.must("setup.fund", pay)
	x.addrs = append(x.addrs, id.Address())
	return id
}

// akitaTogether runs the factory with an escrow factory, the deployed program of
// the wallets, and a validator that asks the new wallet. The escrow factory and
// the validator are the deployed programs, or the ports, so the original of the
// factory and its port both work with either. The factory gives each wallet a
// clear program of AVM 11, so it cannot create one from the port of the wallet.
func akitaTogether(x *factories, ports bool) {
	w := x.world
	w.id = 1
	x.escrows = x.real(akitaReal(x.t, akitaEscrows2, "akita-escrow-2", ports), "")
	validator := x.real(akitaReal(x.t, akitaValidator2, "akita-validator-2", ports), "create()void")
	w.id = 0
	x.lists(1_000_000, 20_000)
	x.ready("rev", -1, map[string]any{"escrow_factory": uint64(x.escrows)})
	code := audit(x.t, akitaAccount2)
	load := []tx.Transaction{x.call(akitaOwner, baseInit, dynamic([]byte("2.0")), word(uint64(len(code))))}
	for i, part := range slices.Collect(slices.Chunk(code, 2032)) {
		load = append(load, x.call(akitaOwner, baseLoad, word(uint64(i*2032)), dynamic(part)))
	}
	x.good(x.with(load...)...)

	token := x.asset()
	r := x.good(x.boxed(x.orders(wish{nickname: "nick", bio: "about me", extra: 3_000_000, assets: []basics.AssetIndex{token}, plugins: []akitaPlugin{{"", 2, 0}, {"rent", 0, 0}}}))...)
	log := x.lastLog(r)
	id := basics.AppIndex(binary.BigEndian.Uint64([]byte(log[4:])))
	home := id.Address()
	x.addrs = append(x.addrs, home)
	if len(x.account(home).Assets) != 1 {
		x.t.Fatal(x.arm, "the wallet has not the asset")
	}

	// with names the wallet, what it asks and its boxes.
	with := func(boxes []string, group ...tx.Transaction) []tx.Transaction {
		refs := x.app(akitaStranger, method(facOpUp))
		refs.ApplicationID = x.id
		refs.ForeignApps = []basics.AppIndex{id}
		user, own := x.addrs[akitaUser], x.id.Address()
		for _, name := range append(boxes, "d"+string(user[:]), "d"+string(own[:])) {
			refs.Boxes = append(refs.Boxes, tx.BoxRef{Index: 1, Name: []byte(name)})
		}
		return append(x.with(), append([]tx.Transaction{refs}, group...)...)
	}
	ask := func(to basics.AppIndex, signature string, args ...[]byte) tx.Transaction {
		a := x.call(akitaUser, signature, args...)
		a.ApplicationID = to
		return a
	}
	savings := dynamic([]byte("savings"))
	r = x.good(x.boxed(with([]string{"esavings", "erent"}, ask(id, "arc58_newEscrow(string,address)uint64", savings, make([]byte, 32))))...)
	escrow := made(r)
	x.addrs = append(x.addrs, escrow.Address())
	register := ask(id, "register(string)void", savings)
	x.good(x.boxed(with([]string{"esavings"}, x.naming(register, escrow, home)))...)
	x.good(x.boxed(with([]string{"e"}, x.naming(ask(id, "register(string)void", dynamic(nil)), escrow, home)))...)
	to := escrow.Address()
	for _, who := range [][]byte{to[:], home[:]} {
		r = x.good(x.boxed(with(nil, x.naming(ask(x.escrows, escGet, who), escrow, home)))...)
		if got := x.lastLog(r); !strings.Contains(got, string(word(uint64(id)))) {
			x.t.Fatalf("%s: the escrow factory knows %x of %x", x.arm, got, who)
		}
	}

	// The validator finds the new escrow, and the plugin of the factory.
	caller := x.addrs[akitaUser]
	actions := func(kind byte, data []byte) []byte {
		return encode(x.t, "(uint8,byte[])[]", []any{[]any{kind, data}})
	}
	plugin := func(app uint64) []byte {
		return encode(x.t, "(uint64,address,string)", []any{app, caller[:], ""})
	}
	pluginBox := func(app uint64) string { return "p" + string(plugin(app)) }
	asks := validator.Address()
	boxes := []string{"esavings", pluginBox(50), pluginBox(99), "d" + string(asks[:])}
	validate := func(kind byte, data []byte) []tx.Transaction {
		return with(boxes, x.naming(ask(validator, "validateActions(uint64,(uint8,byte[])[])void", word(uint64(id)), actions(kind, data)), escrow, home))
	}
	x.good(validate(71, encode(x.t, "(string)", []any{"savings"}))...)
	x.refuses(validate(70, encode(x.t, "(string)", []any{"savings"}))...)
	x.good(validate(40, plugin(50))...)
	x.refuses(validate(40, plugin(99))...)
	x.good(with(boxes, ask(id, "arc58_removePlugin(uint64,address,string)void", word(50), caller[:], dynamic(nil)))...)
	x.refuses(validate(40, plugin(50))...)

	// A new version for the wallet.
	x.good(with(nil, x.call(akitaUser, facWallet, word(uint64(id))))...)
	x.good(with(nil, ask(id, "setFactoryUpdateSettings(bool,bool)void", flag(false), flag(false)))...)
	x.bad(with(nil, x.call(akitaUser, facWallet, word(uint64(id))))...)
}

// refuses tries a group that another program than the factory stops.
func (x *factories) refuses(group ...tx.Transaction) {
	x.t.Helper()
	if r := x.peek(group...); r.FailureMessage == "" || strings.Contains(r.FailureMessage, "unavailable") {
		x.t.Fatal(x.arm, "want a refusal:", r.FailureMessage)
	}
}

// naming adds what a call needs besides.
func (x *factories) naming(a tx.Transaction, id basics.AppIndex, who basics.Address) tx.Transaction {
	a.ForeignApps = append(slices.Clone(a.ForeignApps), id)
	a.Accounts = append(slices.Clone(a.Accounts), who)
	return a
}

// boxed adds a call that names the boxes of the escrow factory which a group
// asks for. Their names have the accounts of applications that the group
// creates, so trials of the group tell them.
func (x *factories) boxed(group []tx.Transaction) []tx.Transaction {
	x.t.Helper()
	refs := x.app(akitaStranger, method(facOpUp))
	refs.ForeignApps, refs.Note = []basics.AppIndex{x.escrows}, []byte("boxes")
	for range 7 {
		all := append([]tx.Transaction{refs}, group...)
		_, name, missing := strings.Cut(x.peek(all...).FailureMessage, "invalid Box reference 0x")
		if !missing {
			return all
		}
		refs.Boxes = append(slices.Clone(refs.Boxes), tx.BoxRef{Index: 1, Name: unhex(name[:strings.IndexByte(name, '.')])})
	}
	x.t.Fatal(x.arm, "too many boxes")
	return nil
}

// lastLog is what the last transaction of a group has logged last.
func (x *factories) lastLog(r simulation.TxnGroupResult) string {
	logs := r.Txns[len(r.Txns)-1].Txn.EvalDelta.Logs
	return logs[len(logs)-1]
}
