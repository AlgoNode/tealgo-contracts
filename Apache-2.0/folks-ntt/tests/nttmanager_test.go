//go:build goavm_m0

// SPDX-License-Identifier: MIT

package logic

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/algorand/go-algorand/data/basics"
	tx "github.com/algorand/go-algorand/data/transactions"
	"github.com/algorand/go-algorand/protocol"
	"golang.org/x/crypto/sha3"
)

const (
	nttManagerDigest = "62f733024100a73e355d4b4e334948af3213c4729f2073ce40ed1cd74ada425f"

	nttInstructions = "(uint64,byte[])[]"
	nttSent         = "(byte[32],byte[32],byte[32],uint16,byte[32],byte[])"
	nttReceived     = "(byte[32],byte[32],uint16,byte[32],byte[32],byte[])"

	nttCreate       = "create(uint64,uint16,uint64,uint64)void"
	nttBegin        = "initialise(address,uint64)void"
	nttPause        = "pause()void"
	nttUnpause      = "unpause()void"
	nttTransceivers = "set_transceiver_manager(address,uint64)void"
	nttThreshold    = "set_threshold(uint64)void"
	nttSetPeer      = "set_ntt_manager_peer(uint16,byte[32],uint8)void"
	nttTransfer     = "transfer(pay,axfer,uint64,uint16,byte[32])byte[32]"
	nttTransferFull = "transfer_full(pay,axfer,uint64,uint16,byte[32],bool," + nttInstructions + ")byte[32]"
	nttCompleteOut  = "complete_outbound_queued_transfer(pay,byte[32])byte[32]"
	nttCancelOut    = "cancel_outbound_queued_transfer(byte[32])void"
	nttCompleteIn   = "complete_inbound_queued_transfer(byte[32])void"
	nttAdminRole    = "ntt_manager_admin_role()byte[16]"
	nttPauserRole   = "pauser_role()byte[16]"
	nttUnpauserRole = "unpauser_role()byte[16]"
	nttPeer         = "get_ntt_manager_peer(uint16)(byte[32],uint8)"
	nttExecute      = "execute_message(" + nttReceived + ")void"
	nttApproved     = "is_message_approved(byte[32])bool"
	nttExecuted     = "is_message_executed(byte[32])bool"
	nttOutLimit     = "set_outbound_rate_limit(uint256)void"
	nttOutTime      = "set_outbound_rate_duration(uint64)void"
	nttInLimit      = "set_inbound_rate_limit(uint16,uint256)void"
	nttInTime       = "set_inbound_rate_duration(uint16,uint64)void"
	nttOutCapacity  = "get_current_outbound_capacity()uint256"
	nttOutQueued    = "get_outbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,byte[32],address," + nttInstructions + "))"
	nttInCapacity   = "get_current_inbound_capacity(uint16)uint256"
	nttInQueued     = "get_inbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,address))"
	nttInBucket     = "inbound_bucket_id(uint16)byte[32]"
	nttOutBucket    = "outbound_bucket_id()byte[32]"
	nttLimitsRole   = "rate_limiter_manager_role()byte[16]"
	nttCapacity     = "get_current_capacity(byte[32])uint256"
	nttHasCapacity  = "has_capacity(byte[32],uint256)bool"
	nttLimit        = "get_rate_limit(byte[32])uint256"
	nttTime         = "get_rate_duration(byte[32])uint64"

	// What the manager of the transceivers answers.
	nttAdd    = "add_message_handler(address)bool"
	nttQuote  = "quote_delivery_prices(uint64," + nttSent + "," + nttInstructions + ")uint64"
	nttSend   = "send_message_to_transceivers(pay," + nttSent + "," + nttInstructions + ")void"
	nttSeen   = "message_attestations(byte[32])uint64"
	nttDigest = "calculate_message_digest(" + nttReceived + ")byte[32]"
)

const (
	nttHere  = 8 // the number of this chain
	nttFar   = 2
	nttOther = 10
	nttUser  = folksHelper
)

func keccak(parts ...[]byte) []byte {
	h := sha3.NewLegacyKeccak256()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func nttRole(name string) []byte { return keccak([]byte(name))[:16] }

func pad32(n uint64) []byte { return new(big.Int).SetUint64(n).FillBytes(make([]byte, 32)) }

func nttIn(chain uint64) []byte { return keccak([]byte("INBOUND_"), short(chain)) }

var nttOut = keccak([]byte("OUTBOUND"))

// nttID is the message of the n-th transfer.
func nttID(n uint64) []byte { return keccak(word(n)) }

func nttContract(chain uint64) []byte { return keccak([]byte("contract"), short(chain)) }

// managers has the NTT manager, the deployed program of the token with an asset
// of its own, and a program that stands for the manager of the transceivers.
type managers struct {
	*folks
	stands *xgovWorld
	token  basics.AppIndex
	tm     basics.AppIndex
	asset  basics.AssetIndex
}

func newManagers(w *world, decimals uint32) *managers {
	x := &managers{stands: &xgovWorld{world: w}, folks: &folks{world: w}}
	for _, name := range []string{"NTT_MANAGER_ADMIN", "PAUSER", "UNPAUSER", "RATE_LIMITER_MANAGER"} {
		x.roles = append(x.roles, nttRole(name))
	}
	x.roles = append([][]byte{folksZeros, folksUpgrade}, x.roles...)
	w.id = 1 // the first application created is not the tested one
	x.tm = x.stands.stand(w.addrs[folksCreator])
	x.answer(nttAdd, append([]byte(ok4), 0x80))
	x.answer(nttQuote, append([]byte(ok4), word(3000)...))
	x.answer(nttSend, nil)
	x.answer(nttSeen, append([]byte(ok4), word(2)...))
	x.answer(nttDigest, append([]byte(ok4), make([]byte, 32)...))

	a := tx.Transaction{Type: protocol.AssetConfigTx}
	a.Sender, a.Fee.Raw = w.addrs[folksStranger], 1000
	who := w.addrs[folksStranger]
	a.AssetParams = basics.AssetParams{Total: math.MaxUint64, Decimals: decimals, Manager: who, Freeze: who, Clawback: who}
	x.asset = x.must("setup.issue", a).Txns[0].Txn.ApplyData.ConfigAsset

	a = w.app(folksCreator, method(tokenCreate), word(0))
	a.ApplicationID, a.ExtraProgramPages = 0, 1
	a.ApprovalProgram, a.ClearStateProgram = audit(w.t, nttTokenDigest), audit(w.t, nttClearDigest)
	a.GlobalStateSchema = basics.StateSchema{NumUint: 3, NumByteSlice: 2}
	x.token = x.must("setup.token", a).Txns[0].Txn.ApplyData.ApplicationID
	w.addrs = append(w.addrs, x.token.Address())
	pay := w.pay(folksCreator, 10_000_000)
	pay.Receiver = x.token.Address()
	x.must("setup.fund", pay)
	boss := w.addrs[folksBoss]
	a = w.app(folksCreator, method(tokenBegin), boss[:], word(uint64(x.asset)))
	a.ApplicationID, a.Fee.Raw, a.ForeignAssets = x.token, 2000, []basics.AssetIndex{x.asset}
	a.Boxes = []tx.BoxRef{{Name: []byte(folksHolder(folksZeros, boss))}, {Name: []byte(folksHolder(folksUpgrade, boss))}}
	x.must("setup.initialise", a)
	for _, i := range []int{folksBoss, nttUser} {
		x.must("setup.join", x.transfer(i, w.addrs[i], x.asset, 0))
		x.must("setup.tokens", x.transfer(folksStranger, w.addrs[i], x.asset, 1<<62))
	}
	x.must("setup.supply", x.transfer(folksStranger, x.token.Address(), x.asset, 1<<62))
	w.id = 0

	x.folks.first = func(delay uint64) tx.Transaction { return x.creates(2, delay) }
	x.call = x.calls
	x.begin = func(from, admin int) tx.Transaction {
		a := x.calls(from, nttBegin, x.addrs[admin][:], word(uint64(x.tm)))
		a.Boxes = []tx.BoxRef{{Name: []byte("rate_limit_buckets_" + string(nttOut))}}
		for _, role := range [][]byte{folksZeros, folksUpgrade, x.roles[2], x.roles[5]} {
			a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(folksHolder(role, x.addrs[admin]))})
		}
		return a
	}
	x.pads()
	return x
}

func (x *managers) answer(signature string, with []byte) { x.stands.answers(x.tm, signature, with) }

func (x *managers) creates(least, delay uint64) tx.Transaction {
	a := x.create(8, 3, 0, 0, method(nttCreate), word(uint64(x.token)), short(nttHere), word(least), word(delay))
	a.ExtraProgramPages, a.Fee.Raw, a.ForeignApps = 3, 2000, []basics.AppIndex{x.token}
	return a
}

// pads are calls behind each group that bring budget and references.
func (x *managers) pads() {
	x.after = nil
	bucket := func(id []byte) []byte { return []byte("rate_limit_buckets_" + string(id)) }
	peer := func(chain uint64) []byte { return append([]byte("ntt_manager_peer_"), short(chain)...) }
	for i := range 6 {
		a := x.app(4, "")
		a.ApplicationID = x.tm
		switch i {
		case 0:
			a.ForeignApps = []basics.AppIndex{x.id}
			for _, name := range [][]byte{bucket(nttOut), bucket(nttIn(nttFar)), bucket(nttIn(nttOther)), peer(nttFar), peer(nttOther), peer(99)} {
				a.Boxes = append(a.Boxes, tx.BoxRef{Index: 1, Name: name})
			}
		case 1:
			a.ForeignApps = []basics.AppIndex{x.token}
			a.Boxes = []tx.BoxRef{{Index: 1, Name: []byte(folksHolder(tokenMinterRole, x.id.Address()))}}
		}
		x.after = append(x.after, a)
	}
}

// calls has the references that belong to the arguments.
func (x *managers) calls(from int, signature string, args ...[]byte) tx.Transaction {
	a := x.app(from, method(signature), args...)
	a.Fee.Raw = 8000
	who, role := x.addrs[from], []byte(nil)
	names := []string{}
	switch signature {
	case nttTransceivers, nttThreshold, nttSetPeer:
		role = x.roles[2]
	case nttPause:
		role = x.roles[3]
	case nttUnpause:
		role = x.roles[4]
	case nttOutLimit, nttOutTime, nttInLimit, nttInTime:
		role = x.roles[5]
	case nttOutQueued, nttCompleteOut, nttCancelOut:
		names = []string{"outbound_queued_transfers_" + string(args[0])}
	case nttInQueued, nttCompleteIn:
		names = []string{"inbound_queued_transfers_" + string(args[0])}
	case nttExecuted:
		names = []string{"messages_executed_" + string(args[0])}
	case nttTransfer, nttTransferFull:
		n := x.account(x.addrs[0]).AppParams[x.id].GlobalState["message_sequence"].Uint
		names = []string{"outbound_queued_transfers_" + string(nttID(n+1))}
	case nttCapacity, nttHasCapacity, nttLimit, nttTime:
		names = []string{"rate_limit_buckets_" + string(args[0])}
	case nttExecute, nttBegin, nttApproved, nttPeer, nttInCapacity, nttOutCapacity, nttInBucket, nttOutBucket, nttAdminRole, nttPauserRole, nttUnpauserRole, nttLimitsRole:
	default: // a method of the library
		a.Boxes = x.folksRefs(from, args...)
		return a
	}
	if role != nil {
		names = []string{folksHolder(role, who)}
	}
	for _, n := range names {
		a.Boxes = append(a.Boxes, tx.BoxRef{Name: []byte(n)})
	}
	a.ForeignApps, a.ForeignAssets = []basics.AppIndex{x.tm, x.token}, []basics.AssetIndex{x.asset}
	return a
}

// open creates and initialises a manager that is a minter and knows two chains.
func (x *managers) open(decimals byte) {
	x.t.Helper()
	x.runAt(0, "create", x.creates(2, 0))
	x.opened(decimals)
}

func (x *managers) opened(decimals byte) {
	x.t.Helper()
	x.pads()
	x.good(x.pay(folksCreator, 20_000_000))
	x.good(x.begin(folksCreator, folksBoss))
	x.watchRoles()
	x.minter()
	for _, i := range []int{3, 4} { // the boss pauses and goes on
		x.good(x.call(folksBoss, folksGrant, x.roles[i], x.addrs[folksBoss][:]))
	}
	for _, chain := range []uint64{nttFar, nttOther} {
		x.good(x.calls(folksBoss, nttSetPeer, short(chain), nttContract(chain), []byte{decimals}))
	}
	x.watch()
}

func (x *managers) watch() {
	x.boxes = append(x.boxes, "rate_limit_buckets_"+string(nttOut))
	for _, chain := range []uint64{nttFar, nttOther} {
		x.boxes = append(x.boxes, "rate_limit_buckets_"+string(nttIn(chain)), "ntt_manager_peer_"+string(short(chain)))
	}
	for n := range uint64(8) {
		x.boxes = append(x.boxes, "outbound_queued_transfers_"+string(nttID(n+1)))
	}
}

func (x *managers) minter() {
	x.t.Helper()
	who, boss := x.id.Address(), x.addrs[folksBoss]
	a := x.app(folksBoss, method(tokenMinter), who[:])
	a.ApplicationID = x.token
	a.Boxes = []tx.BoxRef{{Name: append([]byte("role_"), tokenMinterRole...)}, {Name: []byte(folksHolder(folksZeros, boss))}, {Name: []byte(folksHolder(tokenMinterRole, who))}}
	x.must("setup.minter", a)
}

// sends is a transfer with its payments in front.
func (x *managers) sends(from int, amount, chain uint64, fee uint64, queue bool, instructions []byte) []tx.Transaction {
	call := x.calls(from, nttTransfer, word(amount), short(chain), nttContract(77))
	if queue || instructions != nil {
		if instructions == nil {
			instructions = []byte{0, 0}
		}
		call = x.calls(from, nttTransferFull, word(amount), short(chain), nttContract(77), flag(queue), instructions)
	}
	return []tx.Transaction{x.pay(from, fee), x.transfer(from, x.token.Address(), x.asset, amount), call}
}

func (x *managers) completes(from int, id []byte, fee uint64) []tx.Transaction {
	return []tx.Transaction{x.pay(from, fee), x.calls(from, nttCompleteOut, id)}
}

func nttPayload(decimals byte, amount uint64, to []byte, chain uint64) []byte {
	return slices.Concat(unhex("994e5454"), []byte{decimals}, word(amount), pad32(5), to, short(chain))
}

func (x *managers) message(id, chain uint64, payload []byte) []byte {
	return slices.Concat(pad32(id), nttContract(5), short(chain), nttContract(chain), pad32(uint64(x.id)), short(132), text(string(payload)))
}

// receives executes a message. Its digest is the real one.
func (x *managers) receives(from int, message []byte) tx.Transaction {
	x.answer(nttDigest, append([]byte(ok4), keccak(message)...))
	return x.executes(from, message)
}

func (x *managers) executes(from int, message []byte) tx.Transaction {
	a := x.calls(from, nttExecute, message)
	digest := string(keccak(message))
	a.Boxes = []tx.BoxRef{{Name: []byte("messages_executed_" + digest)}, {Name: []byte("inbound_queued_transfers_" + digest)}}
	if len(message) >= 134+77 {
		a.Accounts = []basics.Address{basics.Address(message[134+45 : 134+77])}
	}
	return a
}

func (x *managers) has(who int) uint64 { return x.account(x.addrs[who]).Assets[x.asset].Amount }

func nttRandomInstructions(r *rand.Rand) []byte {
	var heads, tails []byte
	n := r.IntN(4)
	for range n {
		heads = append(heads, short(uint64(2*n+len(tails)))...)
		tails = append(append(append(tails, word(r.Uint64N(9))...), 0, 10), text(string(make([]byte, r.IntN(20))))...)
	}
	return slices.Concat(short(uint64(n)), heads, tails)
}

func TestM1NttManager(t *testing.T) {
	p := newPilotIn(t, "Apache-2.0/folks-ntt/manager.csv", "nttmanager", "nttmanager", pair{audit(t, nttManagerDigest), audit(t, nttClearDigest)})
	runs := func(name string, decimals uint32, body func(x *managers)) {
		p.run(name, func(w *world) { body(newManagers(w, decimals)) }, calm)
	}
	run := func(name string, body func(x *managers)) { runs(name, 6, body) }
	yes, no := append([]byte(ok4), 0x80), append([]byte(ok4), 0)
	number := func(n uint64) []byte { return append([]byte(ok4), pad32(n)...) }

	p.parallel(func() {
		folksScenarios(func(name string, body func(x *folks)) { run(name, func(x *managers) { x.watching(); body(x.folks) }) })

		run("life", func(x *managers) {
			boss, user := x.addrs[folksBoss], x.addrs[nttUser]
			x.runAt(0, "create", x.creates(2, 9))
			state := map[string]basics.TealValue{"is_initialised": u(0), "version": u(1), "min_upgrade_delay": s(string(words(0, 9, 0))), "is_paused": u(0),
				"message_sequence": u(0), "threshold": u(2), "asset_id": u(uint64(x.asset)), "ntt_token": u(uint64(x.token)), "chain_id": s(string(short(nttHere)))}
			x.holds(state)
			x.pads()
			x.good(x.pay(folksCreator, 20_000_000))
			granted := func(role []byte) []byte {
				return folksEvent("RoleGranted(byte[16],address,address)", role, boss[:], x.addrs[folksCreator][:])
			}
			x.says(x.good(x.begin(folksCreator, folksBoss)), folksEvent("BucketAdded(byte[32],uint256,uint64)", nttOut, pad32(0), word(0)),
				granted(folksZeros), granted(x.roles[5]), granted(folksUpgrade), granted(x.roles[2]))
			state["is_initialised"], state["transceiver_manager"] = u(1), u(uint64(x.tm))
			x.holds(state)
			x.watchRoles()
			x.watch()
			x.minter()
			for i, signature := range []string{nttAdminRole, nttPauserRole, nttUnpauserRole, nttLimitsRole} {
				x.says(x.good(x.calls(folksStranger, signature)), append([]byte(ok4), x.roles[i+2]...))
			}
			x.says(x.good(x.calls(folksStranger, nttOutBucket)), append([]byte(ok4), nttOut...))
			x.says(x.good(x.calls(folksStranger, nttInBucket, short(nttFar))), append([]byte(ok4), nttIn(nttFar)...))
			x.bad(x.sends(nttUser, 5_000_000, nttFar, 5000, false, nil)...)
			x.bad(x.calls(folksStranger, nttPeer, short(nttFar)))
			for i, chain := range []uint64{nttFar, nttOther, nttFar} {
				isNew := flag(i < 2)
				want := [][]byte{folksEvent("NttManagerPeerSet(uint16,byte[32],uint8,bool)", short(chain), nttContract(chain), []byte{9}, isNew)}
				if i < 2 {
					want = append([][]byte{folksEvent("BucketAdded(byte[32],uint256,uint64)", nttIn(chain), pad32(0), word(0))}, want...)
				}
				x.says(x.good(x.calls(folksBoss, nttSetPeer, short(chain), nttContract(chain), []byte{9})), want...)
			}
			x.says(x.good(x.calls(folksStranger, nttPeer, short(nttFar))), slices.Concat([]byte(ok4), nttContract(nttFar), []byte{9}))

			// Without limits the message leaves at once.
			event := func(n, amount, chain uint64) []byte {
				return folksEvent("TransferSent(byte[32],byte[32],uint16,uint64,uint64)", nttID(n), nttContract(77), short(chain), word(amount), word(3000))
			}
			consumed := func(id []byte, amount uint64) []byte {
				return folksEvent("BucketConsumed(byte[32],uint256)", id, pad32(amount))
			}
			filled := func(id []byte, amount, actual uint64) []byte {
				return folksEvent("BucketFilled(byte[32],uint256,uint256)", id, pad32(amount), pad32(actual))
			}
			r := x.good(x.sends(nttUser, 5_000_000, nttFar, 5000, false, nil)...)
			x.says(r, consumed(nttOut, 5_000_000), filled(nttIn(nttFar), 5_000_000, 0), event(1, 5_000_000, nttFar), append([]byte(ok4), nttID(1)...))
			inner := r.Txns[2].Txn.EvalDelta.InnerTxns
			message := slices.Concat(nttID(1), user[:], pad32(uint64(x.id)), short(nttFar), nttContract(nttFar), short(132),
				text(string(slices.Concat(unhex("994e5454"), []byte{6}, word(5_000_000), pad32(uint64(x.asset)), nttContract(77), short(nttFar)))))
			none := []byte{0, 0}
			if len(inner) != 4 || !slices.EqualFunc(inner[0].Txn.ApplicationArgs, [][]byte{unhex(method(nttQuote)), word(uint64(x.id)), message, none}, bytes.Equal) ||
				inner[1].Txn.Amount.Raw != 3000 || inner[1].Txn.Receiver != x.tm.Address() ||
				!slices.EqualFunc(inner[2].Txn.ApplicationArgs, [][]byte{unhex(method(nttSend)), message, none}, bytes.Equal) ||
				inner[3].Txn.Amount.Raw != 2000 || inner[3].Txn.Receiver != user {
				x.t.Fatalf("%s: inner transactions %+v", x.arm, inner)
			}
			if x.has(nttUser) != 1<<62-5_000_000 {
				x.t.Fatal("tokens")
			}

			// Ten tokens in a hundred seconds. The bucket starts full.
			limit := func(id []byte, n uint64) []byte {
				return folksEvent("BucketRateLimitUpdated(byte[32],uint256)", id, pad32(n))
			}
			x.says(x.good(x.calls(folksBoss, nttOutLimit, pad32(10_000_000))), limit(nttOut, 10_000_000))
			x.says(x.good(x.calls(folksBoss, nttOutTime, word(100))), folksEvent("BucketRateDurationUpdated(byte[32],uint64)", nttOut, word(100)))
			x.says(x.good(x.calls(folksBoss, nttInLimit, short(nttFar), pad32(4_000_000))), limit(nttIn(nttFar), 4_000_000))
			x.good(x.calls(folksBoss, nttInTime, short(nttFar), word(1_000_000)))
			x.says(x.good(x.calls(folksStranger, nttOutCapacity)), number(10_000_000))
			x.says(x.good(x.calls(folksStranger, nttLimit, nttOut)), number(10_000_000))
			x.says(x.good(x.calls(folksStranger, nttTime, nttOut)), append([]byte(ok4), word(100)...))
			x.good(x.sends(nttUser, 9_000_000, nttFar, 3000, false, nil)...)
			sent := x.now() - 25
			x.bad(x.sends(nttUser, 9_000_000, nttFar, 3000, false, nil)...)
			x.until(sent + 5)
			x.says(x.good(x.calls(folksStranger, nttHasCapacity, nttOut, pad32(1_500_000))), yes)
			x.until(sent + 7)
			x.says(x.good(x.calls(folksStranger, nttHasCapacity, nttOut, pad32(1_700_001))), no)
			x.until(sent + 8)
			some := slices.Concat(short(1), short(2), word(7), short(10), text("abc"))
			x.says(x.good(x.sends(nttUser, 9_000_000, nttFar, 4444, true, some)...),
				folksEvent("OutboundTransferRateLimited(address,byte[32],uint256,uint64)", user[:], nttID(3), pad32(1_800_000), word(9_000_000)), append([]byte(ok4), nttID(3)...))
			queued := slices.Concat(word(sent+8), word(9_000_000), []byte{6}, short(nttFar), nttContract(77), user[:], short(85), some)
			if got := x.box("outbound_queued_transfers_" + string(nttID(3))); !bytes.Equal(got, queued) {
				x.t.Fatalf("%s: queued %x", x.arm, got)
			}
			x.says(x.good(x.calls(folksStranger, nttOutQueued, nttID(3))), slices.Concat([]byte(ok4), []byte{0, 0, 3}, queued))
			x.until(sent + 107)
			x.bad(x.completes(folksStranger, nttID(3), 3000)...)
			x.until(sent + 108)
			x.bad(x.completes(folksStranger, nttID(3), 2999)...)
			x.until(sent + 108)
			x.says(x.good(x.completes(folksStranger, nttID(3), 3000)...), folksEvent("OutboundTransferDeleted(byte[32])", nttID(3)), event(3, 9_000_000, nttFar), append([]byte(ok4), nttID(3)...))
			if a := x.account(x.id.Address()); a.MicroAlgos.Raw != leastOf(x.world, x.id.Address()) {
				x.t.Fatal("algo left", a.MicroAlgos)
			}
			// The sender of a queued transfer can take it back.
			x.good(x.pay(0, 1_000_000))
			x.good(x.calls(folksBoss, nttOutLimit, pad32(3)))
			x.good(x.sends(nttUser, 7_000_000, nttOther, 0, true, nil)...)
			x.bad(x.calls(folksBoss, nttCancelOut, nttID(4)))
			before := x.has(nttUser)
			x.says(x.good(x.calls(nttUser, nttCancelOut, nttID(4))), folksEvent("OutboundTransferDeleted(byte[32])", nttID(4)))
			if x.has(nttUser) != before+7_000_000 {
				x.t.Fatal("tokens did not return")
			}
			x.bad(x.calls(nttUser, nttCancelOut, nttID(4)))

			// Messages of the other chain, the second one above its limit.
			x.good(x.pay(0, 1_000_000))
			m := x.message(1, nttFar, nttPayload(8, 300_000_000, user[:], nttHere))
			before = x.has(nttUser)
			x.says(x.good(x.receives(folksStranger, m)), consumed(nttIn(nttFar), 3_000_000), filled(nttOut, 3_000_000, 0))
			if x.has(nttUser) != before+3_000_000 {
				x.t.Fatal("tokens did not arrive")
			}
			executed := x.calls(folksStranger, nttExecuted, keccak(m))
			x.says(x.good(executed), yes)
			x.says(x.good(x.calls(folksStranger, nttExecuted, nttID(9))), no)
			x.bad(x.executes(folksStranger, m))
			m = x.message(2, nttFar, nttPayload(6, 2_000_000, user[:], nttHere))
			now := x.now() + 25 // the answer needs a block
			digest := keccak(m)
			r = x.good(x.receives(folksStranger, m))
			queued = slices.Concat(word(now), word(2_000_000), []byte{6}, short(nttFar), user[:])
			x.boxes = append(x.boxes, "inbound_queued_transfers_"+string(digest))
			if got := x.box("inbound_queued_transfers_" + string(digest)); !bytes.Equal(got, queued) {
				x.t.Fatalf("%s: queued %x, want %x", x.arm, got, queued)
			}
			x.says(x.good(x.calls(folksStranger, nttInQueued, digest)), slices.Concat([]byte(ok4), []byte{0}, queued))
			finish := x.calls(folksStranger, nttCompleteIn, digest)
			finish.Accounts = []basics.Address{user}
			x.bad(finish)
			x.until(now + 1_000_000)
			x.says(x.good(x.calls(folksStranger, nttInCapacity, short(nttFar))), number(4_000_000))
			x.says(x.good(finish), folksEvent("InboundTransferDeleted(byte[32])", digest))
			x.bad(finish)

			// Attestations.
			x.answer(nttSeen, append([]byte(ok4), word(1)...))
			x.says(x.good(x.calls(folksStranger, nttApproved, digest)), no)
			x.bad(x.receives(folksStranger, x.message(3, nttFar, nttPayload(6, 1, user[:], nttHere))))
			x.says(x.good(x.calls(folksBoss, nttThreshold, word(1))), folksEvent("ThresholdUpdated(uint64)", word(1)))
			x.says(x.good(x.calls(folksStranger, nttApproved, digest)), yes)
			x.bad(x.calls(folksBoss, nttThreshold, word(0)))

			// Pauses.
			x.good(x.pay(0, 1_000_000))
			x.bad(x.calls(folksBoss, nttPause))
			x.good(x.call(folksBoss, folksGrant, x.roles[3], boss[:]))
			x.good(x.call(folksBoss, folksGrant, x.roles[4], user[:]))
			x.bad(x.calls(nttUser, nttUnpause))
			x.says(x.good(x.calls(folksBoss, nttPause)), folksEvent("Paused(bool)", []byte{0x80}))
			x.bad(x.calls(folksBoss, nttPause))
			x.bad(x.calls(folksBoss, nttUnpause))
			x.good(x.pay(0, 1_000_000))
			x.bad(x.sends(nttUser, 1_000_000, nttOther, 5000, true, nil)...)
			x.bad(x.receives(folksStranger, x.message(3, nttFar, nttPayload(6, 1, user[:], nttHere))))
			x.says(x.good(x.calls(nttUser, nttUnpause)), folksEvent("Paused(bool)", []byte{0}))
			x.good(x.receives(folksStranger, x.message(3, nttFar, nttPayload(6, 1, user[:], nttHere))))

			// Another manager of the transceivers.
			tm := x.calls(folksBoss, nttTransceivers, boss[:], word(uint64(x.token)))
			x.bad(tm) // no such method
			x.says(x.good(x.calls(folksBoss, nttTransceivers, boss[:], word(uint64(x.tm)))), folksEvent("TransceiverManagerUpdated(uint64)", word(uint64(x.tm))))
		})

		nttScenarios(runs)
	})
	p.done(nttUnreached...)
}

// The compiler has left branches behind a branch or a return.
var nttUnreached = []int{790, 796, 802, 808, 814, 820, 826, 832, 838, 844, 850, 856, 862, 868, 874, 880, 886, 892, 898, 904, 910, 916, 922, 928, 934, 940, 946, 952, 958, 964, 970, 976, 982, 988, 994, 1000, 1006, 1012, 1018, 1024, 1030, 1036, 1042, 1048, 1054, 1081, 1098}

// watching keeps the boxes of buckets in the snapshot of the library scenarios.
func (x *managers) watching() {
	x.boxes = append(x.boxes, "rate_limit_buckets_"+string(nttOut))
}

// every has all methods in a form that passes, if the state allows it.
func (x *managers) every(from int) [][]tx.Transaction {
	who := x.addrs[from][:]
	m := x.message(50, nttFar, nttPayload(6, 1_000_000, who, nttHere))
	in := x.calls(from, nttCompleteIn, keccak(m))
	in.Accounts = []basics.Address{x.addrs[from]}
	all := [][]tx.Transaction{
		{x.begin(from, from)}, {x.calls(from, nttTransceivers, who, word(uint64(x.tm)))}, {x.calls(from, nttThreshold, word(2))},
		{x.calls(from, nttSetPeer, short(nttFar), nttContract(nttFar), []byte{6})},
		x.sends(from, 1_000_000, nttFar, 3000, false, nil), x.sends(from, 1_000_000, nttFar, 3000, true, slices.Concat(short(1), short(2), word(7), short(10), text("abc"))),
		x.completes(from, nttID(1), 3000), {x.calls(from, nttCancelOut, nttID(1))}, {in}, {x.executes(from, m)},
		{x.calls(from, nttAdminRole)}, {x.calls(from, nttPauserRole)}, {x.calls(from, nttUnpauserRole)}, {x.calls(from, nttPeer, short(nttFar))},
		{x.calls(from, nttApproved, nttID(1))}, {x.calls(from, nttExecuted, nttID(1))}, {x.calls(from, nttOutLimit, pad32(5_000_000))},
		{x.calls(from, nttOutTime, word(60))}, {x.calls(from, nttInLimit, short(nttFar), pad32(5_000_000))}, {x.calls(from, nttInTime, short(nttFar), word(60))},
		{x.calls(from, nttOutCapacity)}, {x.calls(from, nttOutQueued, nttID(1))}, {x.calls(from, nttInCapacity, short(nttFar))}, {x.calls(from, nttInQueued, keccak(m))},
		{x.calls(from, nttInBucket, short(nttFar))}, {x.calls(from, nttOutBucket)}, {x.calls(from, nttLimitsRole)}, {x.calls(from, nttCapacity, nttOut)},
		{x.calls(from, nttHasCapacity, nttOut, pad32(1))}, {x.calls(from, nttLimit, nttOut)}, {x.calls(from, nttTime, nttOut)},
		{x.calls(from, nttPause)}, {x.calls(from, nttUnpause)},
	}
	for _, a := range x.folksCalls(from) {
		all = append(all, []tx.Transaction{a})
	}
	return all
}

func nttScenarios(run func(name string, decimals uint32, body func(x *managers))) {
	run("forms", 6, func(x *managers) {
		x.open(6)
		x.good(x.calls(folksBoss, nttOutTime, word(60)))
		x.good(x.sends(folksBoss, 1_000_000, nttFar, 3000, true, nil)...)
		x.good(x.calls(folksBoss, nttInTime, short(nttFar), word(60)))
		m := x.message(50, nttFar, nttPayload(6, 1_000_000, x.addrs[folksBoss][:], nttHere))
		x.good(x.receives(folksBoss, m))
		create := x.creates(2, 5)
		create.ForeignApps = []basics.AppIndex{x.token, x.tm}
		for _, group := range x.every(folksBoss) {
			front, call := group[:len(group)-1], group[len(group)-1]
			x.shapes(create, front, call)
		}
		for _, args := range [][][]byte{nil, {word(uint64(x.token))}, {word(uint64(x.token)), short(8)}, {word(uint64(x.token)), short(8), word(1)}} {
			a := x.creates(2, 5)
			a.ApplicationArgs = append(a.ApplicationArgs[:1:1], args...)
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a, x.app(4, "deadbeef"))
		}
		x.earlier, x.id = append(x.earlier, x.id), 0
		for i := range 4 {
			for _, change := range []func(b []byte) []byte{func(b []byte) []byte { return b[1:] }, func(b []byte) []byte { return append(b, 0) }} {
				a := x.creates(2, 5)
				a.ApplicationArgs[i+1] = change(slices.Clone(a.ApplicationArgs[i+1]))
				x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
			}
		}
		x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), x.creates(2, 5))
		a := x.app(folksBoss, "")
		x.step(a)
		a = x.app(folksBoss, method(nttCreate), create.ApplicationArgs[1:]...)
		x.step(a)
	})

	run("early", 6, func(x *managers) {
		x.runAt(0, "create", x.creates(2, 0))
		x.pads()
		x.good(x.pay(folksCreator, 20_000_000))
		x.watchRoles()
		x.watch()
		for _, group := range x.every(folksCreator)[1:] {
			x.step(group...)
		}
		x.bad(x.begin(folksBoss, folksBoss))
		for _, with := range [][]byte{nil, []byte(ok4), slices.Concat([]byte(ok4), []byte{1, 2}), {0x15, 0x1f, 0x7c, 0x76, 0x80}, {1, 2, 3}} {
			x.answer(nttAdd, with)
			x.step(x.begin(folksCreator, folksBoss))
		}
		x.answer(nttAdd, append([]byte(ok4), 0))
		a := x.begin(folksCreator, folksBoss)
		a.ForeignApps = nil
		x.step(a)
		for i := range 5 {
			a := x.begin(folksCreator, folksBoss)
			a.Boxes = slices.Delete(slices.Clone(a.Boxes), i, i+1)
			x.step(a)
		}
		x.step(x.begin(folksCreator, folksBoss))
		if x.state()["is_initialised"].Uint != 1 {
			x.t.Fatal("not initialised")
		}
	})

	run("creates", 6, func(x *managers) {
		creates := func(a tx.Transaction) {
			if x.id != 0 {
				x.earlier, x.id = append(x.earlier, x.id), 0
			}
			x.runAt(0, fmt.Sprintf("%04d.create", len(x.records)), a)
		}
		for _, least := range []uint64{0, 1, math.MaxUint64} {
			for _, delay := range []uint64{0, folksTwoWeeks, folksTwoWeeks + 1, math.MaxUint64} {
				creates(x.creates(least, delay))
			}
		}
		for u := range uint64(9) {
			a := x.creates(1, 1)
			a.GlobalStateSchema = basics.StateSchema{NumUint: u, NumByteSlice: min(u, 2)}
			creates(a)
		}
		for i := range 2 {
			a := x.creates(1, 1)
			if i == 0 {
				a.ForeignApps = nil
			} else {
				a.Fee.Raw = 1000
			}
			creates(a)
		}
		// Tokens that answer something else.
		real := x.token
		for _, with := range [][]byte{nil, []byte(ok4), append([]byte(ok4), word(7)...), append([]byte(ok4), 1, 2, 3), append([]byte{0x15, 0x1f, 0x7c, 0x76}, word(7)...), {1, 2}} {
			x.token = x.tm
			x.answer(tokenAsset, with)
			creates(x.creates(1, 1))
		}
		x.token = real
	})

	// Too little for one of the inner transactions, or an application that is gone.
	run("fees", 6, func(x *managers) {
		x.runAt(0, "create", x.creates(2, 0))
		x.pads()
		x.good(x.pay(folksCreator, 20_000_000))
		begin := x.begin(folksCreator, folksBoss)
		begin.Fee.Raw = 1000
		x.bad(begin)
		x.opened(6)
		x.good(x.calls(folksBoss, nttInLimit, short(nttFar), pad32(1_000_000)))
		x.good(x.calls(folksBoss, nttInTime, short(nttFar), word(60)))
		id := uint64(300)
		for fee := uint64(1000); fee <= 7000; fee += 1000 {
			with := func(group ...tx.Transaction) {
				group[len(group)-1].Fee.Raw = fee
				x.step(x.pay(0, 1_000_000))
				x.step(group...)
			}
			user := x.addrs[nttUser][:]
			with(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
			with(x.sends(nttUser, 1_000_000, nttFar, 5000, true, []byte{0, 0})...)
			x.good(x.calls(folksBoss, nttOutLimit, pad32(5)))
			x.good(x.calls(folksBoss, nttOutTime, word(60)))
			with(x.sends(nttUser, 1_000_000, nttFar, 5000, true, nil)...)
			x.good(x.pay(0, 1_000_000))
			x.good(x.sends(nttUser, 1_000_000, nttFar, 0, true, nil)...)
			with(x.calls(nttUser, nttCancelOut, nttID(x.state()["message_sequence"].Uint)))
			x.good(x.pay(0, 1_000_000))
			x.good(x.sends(nttUser, 1_000_000, nttFar, 0, true, nil)...)
			x.good(x.calls(folksBoss, nttOutTime, word(0)))
			x.until(x.now() + 100)
			with(x.completes(nttUser, nttID(x.state()["message_sequence"].Uint), 5000)...)
			with(x.calls(folksBoss, nttTransceivers, x.addrs[folksBoss][:], word(uint64(x.tm))))
			with(x.calls(nttUser, nttApproved, nttID(1)))
			for range 2 { // the second one waits
				id++
				m := x.message(id, nttFar, nttPayload(6, 1_000_000, user, nttHere))
				a := x.receives(nttUser, m)
				with(a)
				if x.box("inbound_queued_transfers_"+string(keccak(m))) != nil {
					x.until(x.now() + 100)
					in := x.calls(nttUser, nttCompleteIn, keccak(m))
					in.Accounts = []basics.Address{x.addrs[nttUser]}
					with(in)
				}
			}
		}
	})

	run("callers", 6, func(x *managers) {
		x.open(6)
		x.good(x.calls(folksBoss, nttOutLimit, pad32(5)))
		x.good(x.calls(folksBoss, nttOutTime, word(60)))
		x.good(x.sends(nttUser, 1_000_000, nttFar, 3000, true, nil)...)
		for _, from := range []int{folksStranger, folksCreator, nttUser} {
			for _, group := range x.every(from) {
				if from == nttUser && string(group[len(group)-1].ApplicationArgs[0]) == string(unhex(method(nttCancelOut))) {
					continue
				}
				x.step(group...)
			}
		}
		for i, role := range x.roles[2:] {
			x.good(x.pay(0, 2_000_000))
			x.good(x.call(folksBoss, folksGrant, role, x.addrs[nttUser][:]))
			for _, group := range x.every(nttUser)[1:] {
				x.step(group...)
			}
			if i != 1 {
				x.good(x.call(folksBoss, folksRevoke, role, x.addrs[nttUser][:]))
			}
		}
	})

	run("payments", 6, func(x *managers) {
		x.open(6)
		x.good(x.calls(folksBoss, nttOutLimit, pad32(5_000_000)))
		x.good(x.calls(folksBoss, nttOutTime, word(10_000_000)))
		other := x.must("setup.other", func() tx.Transaction {
			a := tx.Transaction{Type: protocol.AssetConfigTx}
			a.Sender, a.Fee.Raw, a.AssetParams.Total = x.addrs[nttUser], 1000, 1000
			return a
		}()).Txns[0].Txn.ApplyData.ConfigAsset
		join := x.app(folksCreator, "")
		join.ApplicationID = x.tm
		for _, queue := range []bool{false, true} {
			for i, change := range []func(g []tx.Transaction) []tx.Transaction{
				func(g []tx.Transaction) []tx.Transaction { return g },
				func(g []tx.Transaction) []tx.Transaction { return g[1:] },
				func(g []tx.Transaction) []tx.Transaction { return g[2:] },
				func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[1], g[0], g[2]} },
				func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[1], g[1], g[2]} },
				func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[0], g[0], g[2]} },
				func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[0], x.pay(4, 1), g[1], g[2]} },
				func(g []tx.Transaction) []tx.Transaction { return []tx.Transaction{g[0], g[1], x.pay(4, 1), g[2]} },
				func(g []tx.Transaction) []tx.Transaction { g[0].Receiver = x.addrs[5]; return g },
				func(g []tx.Transaction) []tx.Transaction { g[0].Sender = x.addrs[5]; return g },
				func(g []tx.Transaction) []tx.Transaction { g[0].Amount.Raw = 2999; return g },
				func(g []tx.Transaction) []tx.Transaction { g[0].Amount.Raw = 3000; return g },
				func(g []tx.Transaction) []tx.Transaction { g[0].Amount.Raw = 3001; return g },
				func(g []tx.Transaction) []tx.Transaction { g[0].Amount.Raw = 0; return g },
				func(g []tx.Transaction) []tx.Transaction { g[1].AssetAmount--; return g },
				func(g []tx.Transaction) []tx.Transaction { g[1].AssetAmount++; return g },
				func(g []tx.Transaction) []tx.Transaction { g[1].AssetReceiver = x.addrs[folksBoss]; return g },
				func(g []tx.Transaction) []tx.Transaction { g[1].Sender = x.addrs[folksBoss]; return g },
				func(g []tx.Transaction) []tx.Transaction {
					g[1].XferAsset, g[1].AssetReceiver = other, g[1].Sender
					return g
				},
				func(g []tx.Transaction) []tx.Transaction { g[2].Fee.Raw = 3000; return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ForeignApps = g[2].ForeignApps[:1]; return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ForeignApps = g[2].ForeignApps[1:]; return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ForeignAssets = nil; return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].Boxes = nil; return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ApplicationArgs[3] = make([]byte, 32); return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ApplicationArgs[2] = short(99); return g },
				func(g []tx.Transaction) []tx.Transaction { g[2].ApplicationArgs[2] = short(nttHere); return g },
				func(g []tx.Transaction) []tx.Transaction {
					g[2].ApplicationArgs[1], g[1].AssetAmount = word(0), 0
					return g
				},
			} {
				amount := uint64(1000)
				if queue {
					amount = 6_000_000
				}
				group := x.sends(nttUser, amount, nttFar, 3500, queue, nil)
				_ = i
				x.step(change(group)...)
			}
		}
		// Bytes that are no flag count as true.
		for _, b := range []byte{0, 1, 0x7f, 0x80, 0xff} {
			g := x.sends(nttUser, 6_000_000, nttFar, 3500, true, nil)
			g[2].ApplicationArgs[4] = []byte{b}
			x.step(g...)
		}
		x.good(x.pay(0, 10_000_000))
		x.until(x.now() + 10_000_000)
		// Queued transfers with another payment.
		for i, change := range []func(g []tx.Transaction) []tx.Transaction{
			func(g []tx.Transaction) []tx.Transaction { return g[1:] },
			func(g []tx.Transaction) []tx.Transaction { g[0].Receiver = x.addrs[5]; return g },
			func(g []tx.Transaction) []tx.Transaction { g[0].Amount.Raw = 2999; return g },
			func(g []tx.Transaction) []tx.Transaction { g[1].Fee.Raw = 4000; return g },
			func(g []tx.Transaction) []tx.Transaction { g[1].Boxes = nil; return g },
			func(g []tx.Transaction) []tx.Transaction { g[1].ForeignApps = nil; return g },
			func(g []tx.Transaction) []tx.Transaction { g[1].ForeignAssets = nil; return g },
			func(g []tx.Transaction) []tx.Transaction { g[1].ApplicationArgs[1] = nttID(77); return g },
			func(g []tx.Transaction) []tx.Transaction {
				return []tx.Transaction{x.transfer(nttUser, x.token.Address(), x.asset, 5), g[1]}
			},
			func(g []tx.Transaction) []tx.Transaction { return g },
		} {
			for n := range x.state()["message_sequence"].Uint {
				if x.box("outbound_queued_transfers_"+string(nttID(n+1))) != nil {
					_ = i
					x.step(change(x.completes(nttUser, nttID(n+1), 3500))...)
					break
				}
			}
		}
	})

	// What the manager of the transceivers says and what it does not.
	run("answers", 6, func(x *managers) {
		x.open(6)
		user := x.addrs[nttUser][:]
		odd := [][]byte{nil, {1}, []byte(ok4), append([]byte(ok4), make([]byte, 7)...), append([]byte(ok4), make([]byte, 9)...), append([]byte{0x15, 0x1f, 0x7c, 0x76}, make([]byte, 8)...)}
		for _, with := range odd {
			x.answer(nttQuote, with)
			x.step(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
			x.answer(nttSeen, with)
			x.step(x.calls(nttUser, nttApproved, nttID(1)))
			x.answer(nttDigest, with)
			x.step(x.executes(nttUser, x.message(1, nttFar, nttPayload(6, 5, user, nttHere))))
			x.answer(nttAdd, with)
			x.step(x.calls(folksBoss, nttTransceivers, user, word(uint64(x.tm))))
		}
		for _, price := range []uint64{0, 1, 2999, 3000, 3001, 100_000_000, math.MaxUint64} {
			x.answer(nttQuote, append([]byte(ok4), word(price)...))
			x.step(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
			x.step(x.sends(nttUser, 1_000_000, nttFar, 0, false, nil)...)
		}
		for _, n := range []uint64{0, 1, 2, 3, math.MaxUint64} {
			x.answer(nttSeen, append([]byte(ok4), word(n)...))
			x.step(x.calls(nttUser, nttApproved, nttID(1)))
			x.step(x.receives(nttUser, x.message(n, nttFar, nttPayload(6, 5, user, nttHere))))
		}
		x.stands.set(x.tm, string(unhex(method(nttSend))), nil)
		x.answer(nttQuote, append([]byte(ok4), word(0)...))
		x.step(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
		x.step(x.calls(folksBoss, nttTransceivers, user, word(0)))
		x.step(x.calls(folksBoss, nttTransceivers, user, word(uint64(x.id))))
		x.step(x.calls(folksBoss, nttTransceivers, user, word(99)))
	})

	run("instructions", 6, func(x *managers) {
		x.open(6)
		one := slices.Concat(short(1), short(2), word(7), short(10), text("abc"))
		two := slices.Concat(short(2), short(4), short(19), word(7), short(10), text("abc"), word(9), short(10), text(""))
		for _, all := range [][]byte{one, two} {
			for i := range all {
				bad := slices.Clone(all)
				bad[i]++
				x.step(x.sends(nttUser, 1000, nttFar, 3000, false, bad)...)
				x.step(x.sends(nttUser, 1000, nttFar, 3000, false, all[:i:i])...)
			}
			x.good(x.sends(nttUser, 1000, nttFar, 3000, false, all)...)
			x.step(x.sends(nttUser, 1000, nttFar, 3000, false, append(slices.Clone(all), 0))...)
		}
		for i, bad := range [][]byte{{}, {0}, {0, 0, 0}, {0, 1}, {0, 1, 0, 2}, {0xff, 0xff}, {0, 1, 0, 0}, slices.Concat(short(1), short(3), []byte{0}, word(7), short(10), text(""))} {
			g := x.sends(nttUser, 1000, nttFar, 3000, i%2 == 0, []byte{0, 0})
			g[2].ApplicationArgs[5] = bad
			x.step(g...)
		}
		r := rand.New(rand.NewPCG(1, 110))
		x.good(x.calls(folksBoss, nttOutTime, word(5)))
		for range 30 {
			all := nttRandomInstructions(r)
			n := x.state()["message_sequence"].Uint
			if x.step(x.sends(nttUser, 1000+r.Uint64N(3), nttFar, 3000, r.IntN(4) > 0, all)...) && x.box("outbound_queued_transfers_"+string(nttID(n+1))) != nil {
				x.step(x.calls(nttUser, nttOutQueued, nttID(n+1)))
				x.step(x.completes(nttUser, nttID(n+1), 3000)...)
				x.good(x.pay(0, 1_000_000))
			}
			if len(all) > 2 {
				all[r.IntN(len(all))] ^= 1 << r.IntN(8)
				x.step(x.sends(nttUser, 1000, nttFar, 3000, false, all)...)
			}
		}
	})

	run("messages", 6, func(x *managers) {
		x.open(6)
		user := x.addrs[nttUser][:]
		good := x.message(1, nttFar, nttPayload(6, 5, user, nttHere))
		body := nttPayload(6, 5, user, nttHere)
		for i := range len(good) {
			if i%7 == 0 || i > 95 && i < 140 {
				bad := slices.Clone(good)
				bad[i] ^= 1
				x.step(x.receives(nttUser, bad))
				x.step(x.receives(nttUser, good[:i]))
			}
		}
		for i := range len(body) {
			x.step(x.receives(nttUser, x.message(2, nttFar, body[:i])))
		}
		for i, m := range [][]byte{
			x.message(3, nttFar, append(slices.Clone(body), 1, 2, 3)), x.message(4, 77, body), x.message(5, nttOther, body), append(slices.Clone(good), 0),
			x.message(6, nttFar, nttPayload(6, 5, user, nttFar)), x.message(7, nttFar, nttPayload(6, 0, user, nttHere)),
			x.message(8, nttFar, nttPayload(6, 5, x.addrs[folksCreator][:], nttHere)), x.message(9, nttFar, nttPayload(6, math.MaxUint64, user, nttHere)),
		} {
			x.step(x.receives(nttUser, m))
			x.step(x.executes(nttUser, m))
			for j := range 5 {
				if i > 1 {
					break
				}
				a := x.receives(nttUser, append(slices.Clone(m[:31]), append([]byte{byte(40 + 5*i + j)}, m[32:]...)...))
				switch j {
				case 0:
					a.Boxes = a.Boxes[1:]
				case 1:
					a.ForeignApps = a.ForeignApps[:1]
				case 2:
					a.ForeignAssets = nil
				case 3:
					a.Fee.Raw = 3000
				case 4:
					a.Accounts = nil
				}
				x.step(a)
			}
		}
	})

	for i, decimals := range []uint32{0, 2, 8, 9, 19} {
		run(fmt.Sprint("decimals-", decimals), decimals, func(x *managers) {
			x.open([]byte{1, 255, 8, 6, 9}[i])
			user := x.addrs[nttUser][:]
			id := uint64(0)
			for _, d := range []byte{0, 1, 2, 6, 7, 8, 9, 10, 18, 19, 20, 27, 28, 29, 39, 255} {
				if d != 0 {
					x.good(x.calls(folksBoss, nttSetPeer, short(nttOther), nttContract(nttOther), []byte{d}))
				}
				for _, amount := range []uint64{1, 9, 10, 1000, 123_000_000_000, 1_000_000_000_000_000_000} {
					if d != 0 {
						x.step(x.sends(nttUser, amount, nttOther, 3000, false, nil)...)
					}
					id++
					x.step(x.receives(nttUser, x.message(id, nttFar, nttPayload(d, amount, user, nttHere))))
				}
			}
		})
	}

	run("references", 6, func(x *managers) {
		x.open(6)
		x.good(x.calls(folksBoss, nttOutTime, word(5)))
		x.bad(x.calls(folksBoss, nttSetPeer, short(99), nttContract(99), []byte{6})) // no bucket
		for _, drop := range []func(a *tx.Transaction){func(a *tx.Transaction) { a.Boxes = nil }, func(a *tx.Transaction) { a.ForeignApps = nil }, func(a *tx.Transaction) { a.ForeignAssets = nil }} {
			for j, group := range x.every(folksBoss) {
				if j != 1 && j != 2 {
					drop(&group[len(group)-1])
					x.step(group...)
				}
			}
		}
		x.step(x.calls(folksBoss, nttUnpause))
		x.step(x.calls(folksBoss, nttInTime, short(nttFar), word(0)))
		x.step(x.calls(folksBoss, nttOutTime, word(5)))
		x.step(x.calls(folksBoss, nttOutLimit, pad32(0)))
		pads := slices.Clone(x.after)
		who := x.addrs[folksBoss][:]
		for i := range pads[0].Boxes {
			x.good(x.pay(0, 1_000_000))
			x.good(x.sends(folksBoss, 1_000_000, nttFar, 3000, true, nil)...)
			x.until(x.now() + 5)
			x.after = slices.Clone(pads)
			x.after[0].Boxes = slices.Clone(pads[0].Boxes)
			x.after[0].Boxes[i].Name = []byte("other")
			m := x.message(uint64(60+i), nttFar, nttPayload(6, 1_000_000, who, nttHere))
			x.receives(folksBoss, m)
			for j, group := range append(x.every(folksBoss), []tx.Transaction{x.receives(folksBoss, m)}) {
				if j != 1 && j != 2 {
					x.step(group...)
				}
			}
			x.after = pads
			x.step(x.calls(folksBoss, nttUnpause))
			x.step(x.calls(folksBoss, nttInTime, short(nttFar), word(0)))
			x.step(x.calls(folksBoss, nttOutTime, word(5)))
			x.step(x.calls(folksBoss, nttOutLimit, pad32(uint64(i))))
		}
	})

	nttBuckets(run)
	nttStored(run)
	nttRandom(run)
}

// shapes is tries for a call that needs transactions in front of it.
func (x *managers) shapes(create tx.Transaction, front []tx.Transaction, call tx.Transaction) {
	if len(front) == 0 {
		x.tries(create, call)
		return
	}
	for _, oc := range []tx.OnCompletion{tx.OptInOC, tx.CloseOutOC, tx.DeleteApplicationOC} {
		a := call
		a.OnCompletion = oc
		x.step(append(slices.Clone(front), a)...)
	}
	args := call.ApplicationArgs
	for i := range args {
		for _, change := range [][][]byte{args[:i], slices.Replace(slices.Clone(args), i, i+1, nil), slices.Replace(slices.Clone(args), i, i+1, args[i][:len(args[i])-1]), slices.Replace(slices.Clone(args), i, i+1, append(slices.Clone(args[i]), 0))} {
			a := call
			a.ApplicationArgs = change
			x.step(append(slices.Clone(front), a)...)
		}
	}
	a := call
	a.ApplicationArgs = append(slices.Clone(args), []byte{1})
	x.step(append(slices.Clone(front), a)...)
}

func nttBuckets(run func(name string, decimals uint32, body func(x *managers))) {
	most := bytes.Repeat([]byte{0xff}, 32)
	near := slices.Concat([]byte{0x80}, make([]byte, 31))
	run("limits", 6, func(x *managers) {
		x.open(6)
		for _, limit := range [][]byte{pad32(0), pad32(1), most, near, pad32(1000), pad32(1000), most} {
			for _, time := range []uint64{0, 1, 7, math.MaxUint64, 0, 100} {
				x.good(x.calls(folksBoss, nttOutLimit, limit))
				x.good(x.calls(folksBoss, nttOutTime, word(time)))
				x.good(x.calls(folksStranger, nttOutCapacity))
				x.good(x.calls(folksStranger, nttHasCapacity, nttOut, most))
				x.good(x.calls(folksStranger, nttHasCapacity, nttOut, near))
			}
		}
		x.bad(x.calls(folksBoss, nttInLimit, short(99), pad32(5)))
		x.bad(x.calls(folksBoss, nttInTime, short(99), word(5)))
		for _, signature := range []string{nttCapacity, nttLimit, nttTime} {
			x.bad(x.calls(folksStranger, signature, nttID(5)))
			x.good(x.calls(folksStranger, signature, nttIn(nttOther)))
		}
		x.bad(x.calls(folksStranger, nttHasCapacity, nttID(5), pad32(1)))
	})

	// A lower limit takes away as much as it is lower, down to nothing. The
	// buckets are too slow to fill in between.
	run("lower", 6, func(x *managers) {
		x.open(6)
		x.good(x.calls(folksBoss, nttOutLimit, pad32(10_000_000)))
		x.good(x.calls(folksBoss, nttOutTime, word(1<<50)))
		x.good(x.sends(nttUser, 4_000_000, nttFar, 3000, false, nil)...)
		for _, step := range [][2]uint64{{7_000_000, 3_000_000}, {8_000_000, 4_000_000}, {4_000_000, 0}, {5_000_000, 1_000_000}, {1_000_000, 0}, {1_000_000, 0}} {
			x.good(x.calls(folksBoss, nttOutLimit, pad32(step[0])))
			x.says(x.good(x.calls(folksStranger, nttOutCapacity)), append([]byte(ok4), pad32(step[1])...))
		}
	})

	// A model of the bucket with plain numbers. The time of a group is that of
	// the block before.
	for seed := range uint64(4) {
		run(fmt.Sprint("buckets-", seed), 6, func(x *managers) {
			x.open(6)
			r := rand.New(rand.NewPCG(seed, 7))
			type bucket struct {
				limit, current *big.Int
				time, updated  uint64
			}
			ids := [][]byte{nttOut, nttIn(nttFar), nttIn(nttOther)}
			model := []*bucket{}
			for range ids {
				model = append(model, &bucket{limit: new(big.Int), current: new(big.Int)})
			}
			refill := func(b *bucket, now uint64) {
				if b.time == 0 {
					return
				}
				more := new(big.Int).Mul(b.limit, new(big.Int).SetUint64(now-b.updated))
				b.current.Add(b.current, more.Div(more, new(big.Int).SetUint64(b.time)))
				if b.current.Cmp(b.limit) > 0 {
					b.current.Set(b.limit)
				}
				b.updated = now
			}
			use := func(b *bucket, amount uint64, fill bool) {
				if b.time == 0 {
					return
				}
				n := new(big.Int).SetUint64(amount)
				if !fill {
					b.current.Sub(b.current, n)
				} else if b.current.Add(b.current, n); b.current.Cmp(b.limit) > 0 {
					b.current.Set(b.limit)
				}
			}
			for range 120 {
				if r.IntN(3) == 0 {
					x.until(x.now() + r.Uint64N(80))
				}
				i := r.IntN(3)
				b, now := model[i], x.now()
				switch r.IntN(6) {
				case 0:
					limit := new(big.Int).SetUint64(r.Uint64N(10_000_000))
					raw := limit.FillBytes(make([]byte, 32))
					if i == 0 {
						x.good(x.calls(folksBoss, nttOutLimit, raw))
					} else {
						x.good(x.calls(folksBoss, nttInLimit, short([]uint64{0, nttFar, nttOther}[i]), raw))
					}
					refill(b, now)
					b.current.Add(b.current, limit)
					if b.current.Sub(b.current, b.limit); b.current.Sign() < 0 {
						b.current.SetUint64(0)
					}
					b.limit.Set(limit)
				case 1:
					time := r.Uint64N(200) * r.Uint64N(2)
					if i == 0 {
						x.good(x.calls(folksBoss, nttOutTime, word(time)))
					} else {
						x.good(x.calls(folksBoss, nttInTime, short([]uint64{0, nttFar, nttOther}[i]), word(time)))
					}
					refill(b, now)
					if time != 0 && b.time == 0 {
						b.current.Set(b.limit)
						b.updated = now
					}
					b.time = time
				case 2, 3:
					amount, to := 1+r.Uint64N(9_000_000), 1+r.IntN(2)
					group := x.sends(nttUser, amount, []uint64{0, nttFar, nttOther}[to], 3000, false, nil)
					next := bucket{new(big.Int).Set(model[0].limit), new(big.Int).Set(model[0].current), model[0].time, model[0].updated}
					refill(&next, now)
					if next.time != 0 && next.current.Cmp(new(big.Int).SetUint64(amount)) < 0 {
						x.bad(group...)
					} else {
						x.good(group...)
						refill(model[0], now)
						refill(model[to], now)
						use(model[0], amount, false)
						use(model[to], amount, true)
					}
				default:
					x.says(x.good(x.calls(folksStranger, nttCapacity, ids[i])), append([]byte(ok4), func() []byte { refill(b, now); return b.current.FillBytes(make([]byte, 32)) }()...))
				}
			}
			for i, b := range model {
				if b.time != 0 {
					want := slices.Concat(b.limit.FillBytes(make([]byte, 32)), b.current.FillBytes(make([]byte, 32)), word(b.time), word(b.updated))
					if got := x.box("rate_limit_buckets_" + string(ids[i])); !bytes.Equal(got, want) {
						x.t.Fatalf("%s: bucket %d is %x, the model has %x", x.arm, i, got, want)
					}
				}
			}
		})
	}
}

// nttStored starts from boxes and values that no history of the contract makes.
func nttStored(run func(name string, decimals uint32, body func(x *managers))) {
	run("stored", 6, func(x *managers) {
		user := x.addrs[nttUser]
		bucket := func(limit, current []byte, time, updated uint64) string {
			return string(slices.Concat(limit, current, word(time), word(updated)))
		}
		most := bytes.Repeat([]byte{0xff}, 32)
		state := map[string]any{"is_initialised": uint64(1), "version": uint64(1), "min_upgrade_delay": words(0, 0, 0), "is_paused": uint64(0), "message_sequence": uint64(0),
			"threshold": uint64(1), "asset_id": uint64(x.asset), "ntt_token": uint64(x.token), "chain_id": short(nttHere), "transceiver_manager": uint64(x.tm)}
		start := func(change map[string]any, out, in string, more map[string]string) {
			own := maps.Clone(state)
			maps.Copy(own, change)
			boxes := map[string]string{"rate_limit_buckets_" + string(nttOut): out, "rate_limit_buckets_" + string(nttIn(nttFar)): in,
				"ntt_manager_peer_" + string(short(nttFar)): string(append(nttContract(nttFar), 6))}
			for _, i := range []int{2, 5} {
				boxes[folksHolder(x.roles[i], x.addrs[folksBoss])] = "\x80"
			}
			maps.Copy(boxes, more)
			x.after = nil
			x.seed(own, boxes)
			x.watch()
			x.pads()
			x.minter()
		}
		later := x.now() * 2
		free := bucket(pad32(0), pad32(0), 0, 0)
		for i, b := range []string{
			free,
			bucket(pad32(5), most, 100, 1_700_000_000), // fuller than its limit
			bucket(pad32(5), most, 1<<63, 1_700_000_000),
			bucket(pad32(5), most, 0, 0),
			bucket(most, most, math.MaxUint64, 0),
			bucket(most, pad32(0), 1, 0),
			bucket(pad32(5), pad32(5), 100, later), // from the future
			bucket(pad32(7_000_000), pad32(6_999_999), math.MaxUint64, 1_700_000_000),
		} {
			for _, side := range []bool{false, true} {
				out, in := free, b
				if side {
					out, in = b, free
				}
				start(nil, out, in, nil)
				x.step(x.calls(nttUser, nttOutCapacity))
				x.step(x.calls(nttUser, nttInCapacity, short(nttFar)))
				x.step(x.calls(nttUser, nttHasCapacity, nttOut, most))
				x.step(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
				x.step(x.sends(nttUser, 8_000_000, nttFar, 3000, true, nil)...)
				x.step(x.receives(nttUser, x.message(uint64(i), nttFar, nttPayload(6, 1_000_000, user[:], nttHere))))
				x.step(x.calls(folksBoss, nttOutLimit, pad32(4)))
				x.step(x.calls(folksBoss, nttOutLimit, most))
				x.step(x.calls(folksBoss, nttInLimit, short(nttFar), most))
				x.step(x.calls(folksBoss, nttOutTime, word(0)))
				x.step(x.calls(folksBoss, nttOutTime, word(3)))
			}
		}
		// Other stored numbers.
		for _, change := range []map[string]any{
			{"message_sequence": uint64(math.MaxUint64)}, {"asset_id": uint64(0)}, {"asset_id": uint64(x.token)}, {"ntt_token": uint64(77)}, {"ntt_token": uint64(x.tm)},
			{"transceiver_manager": uint64(77)}, {"threshold": uint64(0)}, {"is_paused": uint64(2)}, {"chain_id": short(nttFar)}, {"version": uint64(math.MaxUint64)},
		} {
			digest := nttID(100)
			start(change, free, free, map[string]string{
				"outbound_queued_transfers_" + string(nttID(5)):  string(slices.Concat(word(9), word(1000), []byte{6}, short(nttFar), nttContract(77), user[:], short(85), []byte{0, 0})),
				"outbound_queued_transfers_" + string(nttID(6)):  string(slices.Concat(word(later), word(1000), []byte{6}, short(nttFar), nttContract(77), user[:], short(85), []byte{0, 0})),
				"outbound_queued_transfers_" + string(nttID(7)):  string(slices.Concat(word(9), word(1000), []byte{6}, short(99), nttContract(77), user[:], short(85), []byte{0, 0})),
				"outbound_queued_transfers_" + string(nttID(8)):  string(slices.Concat(word(9), word(math.MaxUint64), []byte{2}, short(nttFar), nttContract(77), user[:], short(85), []byte{0, 0})),
				"inbound_queued_transfers_" + string(digest):     string(slices.Concat(word(9), word(1000), []byte{6}, short(nttFar), user[:])),
				"inbound_queued_transfers_" + string(nttID(101)): string(slices.Concat(word(later), word(1000), []byte{6}, short(nttFar), user[:])),
				"inbound_queued_transfers_" + string(nttID(102)): string(slices.Concat(word(9), word(1000), []byte{6}, short(99), user[:])),
				"inbound_queued_transfers_" + string(nttID(103)): string(slices.Concat(word(9), word(math.MaxUint64), []byte{2}, short(nttFar), user[:])),
				"messages_executed_" + string(keccak([]byte{1})): "\x80",
				"messages_executed_" + string(keccak([]byte{2})): "\x00",
			})
			for n := range uint64(4) {
				x.step(x.calls(nttUser, nttOutQueued, nttID(5+n)))
				x.step(x.calls(nttUser, nttInQueued, nttID(100+n)))
				in := x.calls(nttUser, nttCompleteIn, nttID(100+n))
				in.Accounts = []basics.Address{user}
				x.step(in)
				if n%2 == 0 {
					x.step(x.completes(nttUser, nttID(5+n), 3000)...)
					x.step(x.pay(0, 1_000_000))
				}
				x.step(x.calls(nttUser, nttCancelOut, nttID(5+n)))
				x.step(x.pay(0, 1_000_000))
			}
			x.step(x.calls(nttUser, nttExecuted, keccak([]byte{1})))
			x.step(x.calls(nttUser, nttExecuted, keccak([]byte{2})))
			x.step(x.calls(nttUser, nttApproved, nttID(1)))
			x.answer(nttSeen, append([]byte(ok4), word(0)...))
			x.step(x.calls(nttUser, nttApproved, nttID(1)))
			x.answer(nttSeen, append([]byte(ok4), word(2)...))
			x.step(x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)...)
			x.step(x.receives(nttUser, x.message(200, nttFar, nttPayload(6, 1_000_000, user[:], nttHere))))
			x.step(x.calls(folksBoss, nttSetPeer, short(nttHere), nttContract(3), []byte{5}))
			x.step(x.calls(folksBoss, nttSetPeer, short(nttFar), nttContract(3), []byte{0}))
			x.step(x.calls(folksBoss, nttSetPeer, short(nttFar), nttContract(3), []byte{5}))
			x.step(x.calls(folksBoss, nttSetPeer, short(nttOther), nttContract(3), []byte{5}))
		}
		// Applications that do not exist.
		for _, key := range []string{"ntt_token", "transceiver_manager"} {
			start(map[string]any{key: uint64(900_000)}, free, free, nil)
			g := x.sends(nttUser, 1_000_000, nttFar, 3000, false, nil)
			for _, apps := range [][]basics.AppIndex{{x.tm, x.token, 900_000}, {900_000}} {
				g[2].ForeignApps = apps
				x.step(g...)
			}
		}
		// A bucket of a chain that has no peer.
		start(nil, free, free, map[string]string{"rate_limit_buckets_" + string(nttIn(nttOther)): free})
		x.bad(x.calls(folksBoss, nttSetPeer, short(nttOther), nttContract(3), []byte{5}))
	})
}

func nttRandom(run func(name string, decimals uint32, body func(x *managers))) {
	for seed := range uint64(6) {
		run(fmt.Sprint("random-", seed), []uint32{6, 0, 9}[seed%3], func(x *managers) {
			x.open(8)
			r := rand.New(rand.NewPCG(seed, 11))
			chains := []uint64{nttFar, nttFar, nttFar, nttOther, nttOther, nttOther, nttHere, 99}
			chain := func() uint64 { return chains[r.IntN(len(chains))] }
			amount := func() uint64 { return r.Uint64N(40) * []uint64{1, 10, 1000, 1000}[r.IntN(4)] }
			var waiting [][]byte
			for i := range uint64(160) {
				from := []int{folksCreator, folksBoss, folksBoss, nttUser, nttUser, nttUser, folksStranger}[r.IntN(7)]
				if r.IntN(3) == 0 {
					x.until(x.now() + r.Uint64N(60))
				}
				last := x.state()["message_sequence"].Uint
				id := nttID(1 + r.Uint64N(last+1))
				if last > 5 {
					id = nttID(last - r.Uint64N(5))
				}
				switch r.IntN(14) {
				case 0:
					x.step(x.calls(folksBoss, nttOutLimit, pad32(amount())))
				case 1:
					x.step(x.calls(folksBoss, nttOutTime, word(r.Uint64N(90))))
				case 2:
					x.step(x.calls(folksBoss, nttInLimit, short(chain()), pad32(amount())))
				case 3:
					x.step(x.calls(folksBoss, nttInTime, short(chain()), word(r.Uint64N(90))))
				case 4, 5, 6:
					if x.has(from) > 0 {
						x.step(x.sends(from, amount(), chain(), 2990+r.Uint64N(20)*10, r.IntN(4) > 0, nttRandomInstructions(r))...)
					}
				case 7, 8:
					x.step(x.completes(from, id, 2990+r.Uint64N(9)*10)...)
					x.good(x.pay(0, 1_000_000))
				case 9:
					x.step(x.calls(from, nttCancelOut, id))
					x.good(x.pay(0, 1_000_000))
				case 10, 11:
					to := x.addrs[[]int{folksBoss, nttUser}[r.IntN(2)]]
					m := x.message(i, chain(), nttPayload(byte(r.IntN(12)), amount(), to[:], nttHere))
					x.step(x.receives(from, m))
					waiting = append(waiting, keccak(m))
				case 12:
					if len(waiting) > 0 {
						a := x.calls(from, nttCompleteIn, waiting[r.IntN(len(waiting))])
						a.Accounts = []basics.Address{x.addrs[folksBoss], x.addrs[nttUser]}
						x.step(a)
						x.good(x.pay(0, 1_000_000))
					}
				case 13:
					if r.IntN(3) == 0 {
						x.step(x.calls(folksBoss, []string{nttPause, nttUnpause}[r.IntN(2)]))
					}
					x.step(x.calls(folksBoss, nttUnpause))
				}
			}
		})
	}
}

// deploys leaves the deployed program of the manager behind, ready for
// transfers, for tests of the contracts that call it. It returns the calls that
// each group with the manager needs behind it.
func (x *managers) deploys() (basics.AppIndex, []tx.Transaction) { return x.deploysBy(x.tm, nil) }

// deploysBy makes those calls to another program, and adds what more returns.
func (x *managers) deploysBy(pad basics.AppIndex, more func(basics.AppIndex) []tx.Transaction) (basics.AppIndex, []tx.Transaction) {
	x.t.Helper()
	before := x.id
	x.id = 1 // not the tested one
	a := x.creates(2, 0)
	a.ApprovalProgram, a.ClearStateProgram = audit(x.t, nttManagerDigest), audit(x.t, nttClearDigest)
	x.id = x.must("setup.manager", a).Txns[0].Txn.ApplyData.ApplicationID
	x.addrs = append(x.addrs, x.id.Address())
	x.pads()
	pads := x.after
	for i := range pads {
		pads[i].ApplicationID = pad
	}
	x.after = nil
	x.must("setup.fund", x.pay(folksCreator, 20_000_000))
	all := pads
	if more != nil {
		all = append(slices.Clone(pads), more(x.id)...)
	}
	x.must("setup.initialise", append([]tx.Transaction{x.begin(folksCreator, folksBoss)}, all...)...)
	x.minter()
	for _, chain := range []uint64{nttFar, nttOther} {
		x.must("setup.peer", append([]tx.Transaction{x.calls(folksBoss, nttSetPeer, short(chain), nttContract(chain), []byte{6})}, pads...)...)
	}
	id := x.id
	x.id, x.after = before, nil
	return id, pads
}
