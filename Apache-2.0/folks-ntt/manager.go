// SPDX-License-Identifier: Apache-2.0
// Derived from the NTT contracts of Folks Finance, Copyright 2025 Folks Finance
// Private Foundation.
// License: Apache-2.0, see the files LICENSE and LICENSE.apache beside this one.
// Source: ntt_contracts/ntt_manager/NttManager.py and NttRateLimiter.py,
// transceiver/MessageHandler.py and library/TrimmedAmountLib.py,
// github.com/Folks-Finance/algorand-ntt-contracts at
// 57d784c69ec7e5b54e2409bb2b05af84a7378450.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package manager is NttManager, mainnet application 3426926497. It sends
// tokens to other chains and pays out what arrives from them. Transceivers
// carry the messages. Transfers above the limit of a chain wait in a queue. The
// manual router keeps the order of checks of the original.
//
//tealgo:app global=8,3 extra=3
package manager

import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/folks"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/limits"
import "github.com/AlgoNode/tealgo-contracts/Apache-2.0/folks-ntt/upgrade"
import "tealgo/tx"

// Roles, the first 16 bytes of the keccak256 of their names.
const (
	managerAdmin  bytes = "\x6a\x67\x38\x05\xba\xa5\xdd\x95\x92\xea\xc3\x8e\xc3\x99\xb8\x28" // NTT_MANAGER_ADMIN
	pauser        bytes = "\x53\x94\x40\x82\x00\x30\xc4\x99\x4d\xb4\xe3\x1b\x6b\x80\x0d\xea" // PAUSER
	unpauser      bytes = "\x82\xb3\x2d\x9a\xb5\x10\x0d\xb0\x8a\xeb\x9a\x0e\x08\xb4\x22\xd1" // UNPAUSER
	limitsManager bytes = "\xba\xfc\x6c\xe9\x2d\x46\x43\x3f\xc5\xb8\x2a\x97\x37\x19\xe9\x86" // RATE_LIMITER_MANAGER
)

// The keccak256 of OUTBOUND names the bucket of all that leaves.
const outbound bytes = "\xd4\x6e\xc3\xb8\xbd\x54\x4f\xbd\xd2\xa1\xaa\xb0\xdd\xe7\xf3\x07\x8a\x66\x68\x8f\x38\x52\xed\x05\x0b\xdd\x79\xad\x6b\xad\x63\x9b"

const payloadPrefix bytes = "\x99\x4e\x54\x54"

// Amounts travel with at most this many decimals.
const mostDecimals = 8

var (
	errAction          = errors.New("action")
	errCreate          = errors.New("create.selector")
	errMethod          = errors.New("method")
	errPaused          = errors.New("Contract is paused")
	errNotPaused       = errors.New("Contract is not paused")
	errItself          = errors.New("Cannot set itself as peer chain")
	errPeer            = errors.New("Unknown peer chain")
	errPeerAddress     = errors.New("Unknown peer address")
	errFeeReceiver     = errors.New("Unknown fee payment receiver")
	errFeeAmount       = errors.New("Insufficient fee payment amount")
	errPrefix          = errors.New("Incorrect prefix")
	errAsset           = errors.New("Unknown asset")
	errAssetReceiver   = errors.New("Unknown asset receiver")
	errAssetAmount     = errors.New("Incorrect asset amount")
	errDecimals        = errors.New("Invalid peer decimals")
	errTarget          = errors.New("Invalid target chain")
	errDust            = errors.New("Transfer amount has dust")
	errZeroAmount      = errors.New("Cannot transfer zero amount")
	errZeroThreshold   = errors.New("Cannot set zero threshold")
	errRecipient       = errors.New("Invalid recipient address")
	errHandler         = errors.New("Message handler address mismatch")
	errNotApproved     = errors.New("Message not approved")
	errExecuted        = errors.New("Message already executed")
	errOutboundQueued  = errors.New("Outbound queued transfer is still queued")
	errOutboundFull    = errors.New("Insufficient capacity for outbound queued transfer")
	errOutboundUnknown = errors.New("Unknown outbound queued transfer")
	errCanceller       = errors.New("Canceller is not original sender")
	errInboundUnknown  = errors.New("Unknown inbound queued transfer")
	errInboundQueued   = errors.New("Inbound queued transfer is still queued")
	errTokenAddress    = errors.New("NttToken address unknown")
	errManagerAddress  = errors.New("TransceiverManager address unknown")
	errKind            = errors.New("transaction type")
)

var transceivers = Global[uint64]("transceiver_manager")
var threshold = Global[uint64]("threshold")
var paused = Global[uint64]("is_paused")
var held = Global[uint64]("asset_id")
var tokenApp = Global[uint64]("ntt_token")
var sequence = Global[uint64]("message_sequence")
var chainID = Global[bytes]("chain_id")

// peer is the manager on another chain.
type peer struct {
	Contract [32]byte
	Decimals uint8
}

// trimmed is an amount in units of 10 to the power of minus Decimals.
type trimmed struct {
	Amount   uint64
	Decimals uint8
}

type instruction struct {
	Transceiver uint64
	Data        bytes
}

type outgoing struct {
	Time         uint64
	Amount       trimmed
	Chain        uint16
	Recipient    [32]byte
	Sender       address
	Instructions []instruction
}

type incoming struct {
	Time      uint64
	Amount    trimmed
	Chain     uint16
	Recipient address
}

type sentMessage struct {
	ID      [32]byte
	User    [32]byte
	Source  [32]byte
	Chain   uint16
	Handler [32]byte
	Payload bytes
}

type receivedMessage struct {
	ID      [32]byte
	User    [32]byte
	Chain   uint16
	Source  [32]byte
	Handler [32]byte
	Payload bytes
}

type payload struct {
	Prefix    [4]byte
	Decimals  uint8
	Amount    uint64
	Asset     [32]byte
	Recipient [32]byte
	Chain     uint16
}

var peers = BoxMap[uint16, peer]("ntt_manager_peer_")
var executed = BoxMap[[32]byte, bool]("messages_executed_")
var leaving = BoxMap[[32]byte, outgoing]("outbound_queued_transfers_")
var arriving = BoxMap[[32]byte, incoming]("inbound_queued_transfers_")

type token interface {
	Get_asset_id() uint64
	Mint(receiver address, amount uint64)
}

type transceiverManager interface {
	Add_message_handler(admin address) bool
	Calculate_message_digest(message receivedMessage) [32]byte
	Message_attestations(digest [32]byte) uint64
	Quote_delivery_prices(handler uint64, message sentMessage, instructions []instruction) uint64
	Send_message_to_transceivers(fee pay, message sentMessage, instructions []instruction)
}

type Paused struct{ IsPaused bool }

type TransceiverManagerUpdated struct{ Manager uint64 }

type ThresholdUpdated struct{ Threshold uint64 }

type NttManagerPeerSet struct {
	Chain    uint16
	Contract [32]byte
	Decimals uint8
	IsNew    bool
}

type TransferSent struct {
	Message   [32]byte
	Recipient [32]byte
	Chain     uint16
	Amount    uint64
	Fee       uint64
}

type OutboundTransferRateLimited struct {
	Sender   address
	Message  [32]byte
	Capacity uint256
	Amount   uint64
}

type InboundTransferRateLimited struct {
	Recipient address
	Digest    [32]byte
	Capacity  uint256
	Amount    uint64
}

type OutboundTransferDeleted struct{ Message [32]byte }

type InboundTransferDeleted struct{ Digest [32]byte }

//tealgo:router
//tealgo:wire create NoOp create(uint64,uint16,uint64,uint64)void
//tealgo:wire call UpdateApplication complete_contract_upgrade()void
//tealgo:wire call NoOp initialise(address,uint64)void
//tealgo:wire call NoOp pause()void
//tealgo:wire call NoOp unpause()void
//tealgo:wire call NoOp set_transceiver_manager(address,uint64)void
//tealgo:wire call NoOp set_threshold(uint64)void
//tealgo:wire call NoOp set_ntt_manager_peer(uint16,byte[32],uint8)void
//tealgo:wire call NoOp transfer(pay,axfer,uint64,uint16,byte[32])byte[32]
//tealgo:wire call NoOp transfer_full(pay,axfer,uint64,uint16,byte[32],bool,(uint64,byte[])[])byte[32]
//tealgo:wire call NoOp complete_outbound_queued_transfer(pay,byte[32])byte[32]
//tealgo:wire call NoOp cancel_outbound_queued_transfer(byte[32])void
//tealgo:wire call NoOp complete_inbound_queued_transfer(byte[32])void
//tealgo:wire call NoOp ntt_manager_admin_role()byte[16]
//tealgo:wire call NoOp pauser_role()byte[16]
//tealgo:wire call NoOp unpauser_role()byte[16]
//tealgo:wire call NoOp get_ntt_manager_peer(uint16)(byte[32],uint8)
//tealgo:wire call NoOp execute_message((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))void
//tealgo:wire call NoOp is_message_approved(byte[32])bool
//tealgo:wire call NoOp is_message_executed(byte[32])bool
//tealgo:wire call NoOp set_outbound_rate_limit(uint256)void
//tealgo:wire call NoOp set_outbound_rate_duration(uint64)void
//tealgo:wire call NoOp set_inbound_rate_limit(uint16,uint256)void
//tealgo:wire call NoOp set_inbound_rate_duration(uint16,uint64)void
//tealgo:wire call NoOp get_current_outbound_capacity()uint256
//tealgo:wire call NoOp get_outbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,byte[32],address,(uint64,byte[])[]))
//tealgo:wire call NoOp get_current_inbound_capacity(uint16)uint256
//tealgo:wire call NoOp get_inbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,address))
//tealgo:wire call NoOp inbound_bucket_id(uint16)byte[32]
//tealgo:wire call NoOp outbound_bucket_id()byte[32]
//tealgo:wire call NoOp rate_limiter_manager_role()byte[16]
//tealgo:wire call NoOp get_current_capacity(byte[32])uint256
//tealgo:wire call NoOp has_capacity(byte[32],uint256)bool
//tealgo:wire call NoOp get_rate_limit(byte[32])uint256
//tealgo:wire call NoOp get_rate_duration(byte[32])uint64
//tealgo:wire call NoOp update_min_upgrade_delay(uint64,uint64)void
//tealgo:wire call NoOp schedule_contract_upgrade(byte[32],uint64)void
//tealgo:wire call NoOp cancel_contract_upgrade()void
//tealgo:wire call NoOp upgradable_admin_role()byte[16]
//tealgo:wire call NoOp max_for_min_upgrade_delay()uint64
//tealgo:wire call NoOp get_active_min_upgrade_delay()uint64
//tealgo:wire call NoOp grant_role(byte[16],address)void
//tealgo:wire call NoOp revoke_role(byte[16],address)void
//tealgo:wire call NoOp renounce_role(byte[16])void
//tealgo:wire call NoOp default_admin_role()byte[16]
//tealgo:wire call NoOp has_role(byte[16],address)bool
//tealgo:wire call NoOp get_role_admin(byte[16])byte[16]
func Approve() bool {
	if txn.ApplicationID == 0 {
		upgrade.Fresh()
		upgrade.Fresh()
		upgrade.First()
		paused = 0
		sequence = 0
	}
	if txn.ApplicationArgs[0] == Selector("complete_contract_upgrade()void") {
		upgrade.Complete()
		return true
	}
	Assert(txn.OnCompletion == tx.ActionNoOp, errAction)
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("create(uint64,uint16,uint64,uint64)void"), errCreate)
		id := folks.Number(1)
		chain := folks.Wide(2, 2)
		least := folks.Number(3)
		create(id, chain, least, folks.Number(4))
		return true
	}
	Assert(call() || bucketCall() || limits.LimitCall() || upgrade.Call(), errMethod)
	return true
}

func call() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("initialise(address,uint64)void"):
		admin := folks.Person(1)
		initialise(admin, folks.Number(2))
	case Selector("pause()void"):
		upgrade.OnlyInitialised()
		folks.Only(role(pauser))
		running()
		paused = 1
		Emit(Paused{IsPaused: true})
	case Selector("unpause()void"):
		upgrade.OnlyInitialised()
		folks.Only(role(unpauser))
		Assert(paused != 0, errNotPaused)
		paused = 0
		Emit(Paused{})
	case Selector("set_transceiver_manager(address,uint64)void"):
		admin := folks.Person(1)
		id := folks.Number(2)
		onlyAdmin()
		connect(admin, id)
		Emit(TransceiverManagerUpdated{Manager: id})
	case Selector("set_threshold(uint64)void"):
		least := folks.Number(1)
		onlyAdmin()
		setThreshold(least)
	case Selector("set_ntt_manager_peer(uint16,byte[32],uint8)void"):
		chain := chainArg()
		contract := folks.Word(2)
		setPeer(chain, contract, Decode[uint8](folks.Wide(3, 1)))
	case Selector("transfer(pay,axfer,uint64,uint16,byte[32])byte[32]"):
		fee := member(2, tx.KindPayment)
		sent := member(1, tx.KindAssetTransfer)
		amount := folks.Number(1)
		chain := Decode[uint16](folks.Wide(2, 2))
		folks.Return(Encode(transfer(fee, sent, amount, chain, folks.Word(3), false, []instruction{})))
	case Selector("transfer_full(pay,axfer,uint64,uint16,byte[32],bool,(uint64,byte[])[])byte[32]"):
		fee := member(2, tx.KindPayment)
		sent := member(1, tx.KindAssetTransfer)
		amount := folks.Number(1)
		chain := Decode[uint16](folks.Wide(2, 2))
		recipient := folks.Word(3)
		queue := folks.Wide(4, 1) != "\x00"
		folks.Return(Encode(transfer(fee, sent, amount, chain, recipient, queue, Decode[[]instruction](txn.ApplicationArgs[5]))))
	case Selector("complete_outbound_queued_transfer(pay,byte[32])byte[32]"):
		fee := member(1, tx.KindPayment)
		folks.Return(Encode(completeOutbound(fee, folks.Word(1))))
	case Selector("cancel_outbound_queued_transfer(byte[32])void"):
		cancelOutbound(folks.Word(1))
	case Selector("complete_inbound_queued_transfer(byte[32])void"):
		completeInbound(folks.Word(1))
	case Selector("ntt_manager_admin_role()byte[16]"):
		folks.Return(managerAdmin)
	case Selector("pauser_role()byte[16]"):
		folks.Return(pauser)
	case Selector("unpauser_role()byte[16]"):
		folks.Return(unpauser)
	case Selector("get_ntt_manager_peer(uint16)(byte[32],uint8)"):
		folks.Return(Encode(peerOf(chainArg())))
	case Selector("execute_message((byte[32],byte[32],uint16,byte[32],byte[32],byte[]))void"):
		execute(Decode[receivedMessage](txn.ApplicationArgs[1]))
	case Selector("is_message_approved(byte[32])bool"):
		folks.Return(Encode(approved(folks.Word(1))))
	case Selector("is_message_executed(byte[32])bool"):
		folks.Return(Encode(executed.GetOr(folks.Word(1), false)))
	default:
		return false
	}
	return true
}

func bucketCall() bool {
	switch txn.ApplicationArgs[0] {
	case Selector("set_outbound_rate_limit(uint256)void"):
		limit := Decode[uint256](folks.Wide(1, 32))
		onlyLimits()
		limits.SetLimit(outboundBucket(), limit)
	case Selector("set_outbound_rate_duration(uint64)void"):
		duration := folks.Number(1)
		onlyLimits()
		limits.SetDuration(outboundBucket(), duration)
	case Selector("set_inbound_rate_limit(uint16,uint256)void"):
		chain := chainArg()
		limit := Decode[uint256](folks.Wide(2, 32))
		onlyLimits()
		limits.SetLimit(inboundBucket(chain), limit)
	case Selector("set_inbound_rate_duration(uint16,uint64)void"):
		chain := chainArg()
		duration := folks.Number(2)
		onlyLimits()
		limits.SetDuration(inboundBucket(chain), duration)
	case Selector("get_current_outbound_capacity()uint256"):
		folks.Return(Encode(limits.Capacity(outboundBucket())))
	case Selector("get_outbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,byte[32],address,(uint64,byte[])[]))"):
		ready, t := queuedOutbound(folks.Word(1))
		folks.Return(Encode(ready) + "\x00\x03" + Encode(t))
	case Selector("get_current_inbound_capacity(uint16)uint256"):
		folks.Return(Encode(limits.Capacity(inboundBucket(chainArg()))))
	case Selector("get_inbound_queued_transfer(byte[32])(bool,(uint64,(uint64,uint8),uint16,address))"):
		ready, t := queuedInbound(folks.Word(1))
		folks.Return(Encode(ready) + Encode(t))
	case Selector("inbound_bucket_id(uint16)byte[32]"):
		folks.Return(Encode(inboundBucket(chainArg())))
	case Selector("outbound_bucket_id()byte[32]"):
		folks.Return(outbound)
	case Selector("rate_limiter_manager_role()byte[16]"):
		folks.Return(limitsManager)
	default:
		return false
	}
	return true
}

func role(name bytes) [16]byte { return Decode[[16]byte](name) }

func chainArg() uint16 { return Decode[uint16](folks.Wide(1, 2)) }

// member is the index of the transaction so many places before the call.
func member(before, kind uint64) uint64 {
	at := txn.GroupIndex - before
	Assert(Group(at).TypeEnum == kind, errKind)
	return at
}

func outboundBucket() [32]byte { return Decode[[32]byte](outbound) }

func inboundBucket(chain uint16) [32]byte {
	return Decode[[32]byte](Hash(keccak256, "INBOUND_"+Encode(chain)))
}

func running() { Assert(paused == 0, errPaused) }

func onlyAdmin() {
	upgrade.OnlyInitialised()
	folks.Only(role(managerAdmin))
}

func onlyLimits() {
	upgrade.OnlyInitialised()
	folks.Only(role(limitsManager))
}

func onlyRunning() {
	upgrade.OnlyInitialised()
	running()
}

func create(id uint64, chain bytes, least, delay uint64) {
	setThreshold(least)
	upgrade.Create(delay)
	held = token{ApplicationID: id, Fee: 0}.Get_asset_id()
	tokenApp = id
	chainID = chain
}

func initialise(admin address, manager uint64) {
	upgrade.Initialise()
	limits.AddUnlimited(outboundBucket())
	folks.Grant(folks.Admin(), admin)
	folks.Grant(role(limitsManager), admin)
	connect(admin, manager)
	folks.Grant(folks.UpgradeAdmin(), admin)
	folks.Grant(role(managerAdmin), admin)
}

func setThreshold(least uint64) {
	Assert(least != 0, errZeroThreshold)
	threshold = least
	Emit(ThresholdUpdated{Threshold: least})
}

// connect registers this contract with the manager of its transceivers.
func connect(admin address, manager uint64) {
	transceivers = manager
	_ = transceiverManager{ApplicationID: manager, Fee: 0}.Add_message_handler(admin)
}

func setPeer(chain uint16, contract [32]byte, decimals uint8) {
	onlyAdmin()
	Assert(Encode(chain) != chainID, errItself)
	Assert(decimals != 0, errDecimals)
	isNew := !peers.Exists(chain)
	if isNew {
		limits.AddUnlimited(inboundBucket(chain))
	}
	peers[chain] = peer{Contract: contract, Decimals: decimals}
	Emit(NttManagerPeerSet{Chain: chain, Contract: contract, Decimals: decimals, IsNew: isNew})
}

func peerOf(chain uint16) peer {
	p, ok := peers[chain]
	Assert(ok, errPeer)
	return p
}

// scale converts between decimals and rounds down.
func scale(amount uint64, from, to uint8) uint64 {
	f := Narrow[uint64](from)
	t := Narrow[uint64](to)
	if f == t {
		return amount
	}
	if f > t {
		return amount / Pow(10, f-t)
	}
	return amount * Pow(10, t-f)
}

func assetDecimals() uint8 {
	n, ok := AssetParam(held, AssetDecimals)
	Assert(ok, errAsset)
	return Narrow[uint8](n)
}

func trim(amount uint64, to uint8) trimmed {
	from := assetDecimals()
	least := min(mostDecimals, from, to)
	small := scale(amount, from, least)
	Assert(scale(small, least, from) == amount, errDust)
	return trimmed{Amount: small, Decimals: least}
}

func untrim(t trimmed) uint64 { return scale(t.Amount, t.Decimals, assetDecimals()) }

func mint(to address, amount uint64) {
	token{ApplicationID: tokenApp, Fee: 0}.Mint(to, amount)
}

// transfer takes the tokens that came with the call and sends or queues them.
func transfer(fee, sent, amount uint64, chain uint16, recipient [32]byte, queue bool, instructions []instruction) [32]byte {
	onlyRunning()
	Assert(Group(fee).Receiver == app.Address, errFeeReceiver)
	vault, ok := AppParam(tokenApp, AppAddress)
	Assert(ok, errTokenAddress)
	Assert(Group(sent).XferAsset == held, errAsset)
	Assert(Group(sent).AssetReceiver == vault, errAssetReceiver)
	Assert(Group(sent).AssetAmount == amount, errAssetAmount)
	Assert(amount != 0, errZeroAmount)
	Assert(Encode(recipient) != Encode([32]byte{}), errRecipient)
	small := trim(amount, peerOf(chain).Decimals)
	sequence++
	id := Decode[[32]byte](Hash(keccak256, Itob(sequence)))
	whole := Narrow[uint256](amount)
	enough := limits.HasCapacity(outboundBucket(), whole)
	if !queue {
		Assert(enough, errOutboundFull)
	}
	if enough {
		limits.Consume(outboundBucket(), whole)
		limits.Fill(inboundBucket(chain), whole)
		send(fee, id, small, chain, recipient, txn.Sender, instructions)
		return id
	}
	delete(leaving, id)
	leaving.Set(id, outgoing{Time: global.LatestTimestamp, Amount: small, Chain: chain, Recipient: recipient, Sender: txn.Sender, Instructions: instructions})
	Emit(OutboundTransferRateLimited{Sender: txn.Sender, Message: id, Capacity: limits.Capacity(outboundBucket()), Amount: amount})
	itxn.Submit(itxn.Payment{Receiver: Group(fee).Sender, Amount: Group(fee).Amount, Fee: 0})
	return id
}

func send(fee uint64, id [32]byte, amount trimmed, chain uint16, recipient [32]byte, sender address, instructions []instruction) {
	to := peerOf(chain)
	content := payload{Prefix: Decode[[4]byte](payloadPrefix), Decimals: amount.Decimals, Amount: amount.Amount, Asset: folks.Padded(held), Recipient: recipient, Chain: chain}
	message := sentMessage{ID: id, User: Decode[[32]byte](Encode(sender)), Source: folks.Padded(app.ID), Chain: chain, Handler: to.Contract, Payload: Encode(content)}
	price := transceiverManager{ApplicationID: transceivers, Fee: 0}.Quote_delivery_prices(app.ID, message, instructions)
	where, ok := AppParam(transceivers, AppAddress)
	Assert(ok, errManagerAddress)
	transceiverManager{ApplicationID: transceivers, Fee: 0}.Send_message_to_transceivers(itxn.Payment{Receiver: where, Amount: price, Fee: 0}, message, instructions)

	Assert(Group(fee).Receiver == app.Address, errFeeReceiver)
	paid := Group(fee).Amount
	Assert(paid >= price, errFeeAmount)
	if paid > price {
		itxn.Submit(itxn.Payment{Receiver: Group(fee).Sender, Amount: paid - price, Fee: 0})
	}
	Emit(TransferSent{Message: id, Recipient: recipient, Chain: chain, Amount: untrim(amount), Fee: price})
}

// refund gives the sender what the box needed, and all that anybody sent.
func refund() {
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: Balance(app.Address) - MinBalance(app.Address), Fee: 0})
}

func queuedOutbound(id [32]byte) (bool, outgoing) {
	t, ok := leaving[id]
	Assert(ok, errOutboundUnknown)
	return global.LatestTimestamp-t.Time >= limits.Duration(outboundBucket()), t
}

func queuedInbound(digest [32]byte) (bool, incoming) {
	t, ok := arriving[digest]
	Assert(ok, errInboundUnknown)
	return global.LatestTimestamp-t.Time >= limits.Duration(inboundBucket(t.Chain)), t
}

func completeOutbound(fee uint64, id [32]byte) [32]byte {
	onlyRunning()
	ready, t := queuedOutbound(id)
	Assert(ready, errOutboundQueued)
	delete(leaving, id)
	Emit(OutboundTransferDeleted{Message: id})
	send(fee, id, t.Amount, t.Chain, t.Recipient, t.Sender, t.Instructions)
	refund()
	return id
}

func cancelOutbound(id [32]byte) {
	onlyRunning()
	_, t := queuedOutbound(id)
	Assert(txn.Sender == t.Sender, errCanceller)
	delete(leaving, id)
	Emit(OutboundTransferDeleted{Message: id})
	mint(txn.Sender, untrim(t.Amount))
	refund()
}

func completeInbound(digest [32]byte) {
	onlyRunning()
	ready, t := queuedInbound(digest)
	Assert(ready, errInboundQueued)
	delete(arriving, digest)
	Emit(InboundTransferDeleted{Digest: digest})
	mint(t.Recipient, untrim(t.Amount))
	refund()
}

func approved(digest [32]byte) bool {
	n := transceiverManager{ApplicationID: transceivers, Fee: 0}.Message_attestations(digest)
	return n > 0 && n >= threshold
}

// execute pays out a message that enough transceivers have seen, once.
func execute(message receivedMessage) {
	digest := transceiverManager{ApplicationID: transceivers, Fee: 0}.Calculate_message_digest(message)
	Assert(folks.Unpadded(message.Handler) == app.ID, errHandler)
	Assert(approved(digest), errNotApproved)
	Assert(!executed.GetOr(digest, false), errExecuted)
	executed[digest] = true
	onlyRunning()
	Assert(Encode(message.Source) == Encode(peerOf(message.Chain).Contract), errPeerAddress)

	// More may follow behind the payload.
	raw := message.Payload
	Assert(raw[:4] == payloadPrefix, errPrefix)
	decimals := Decode[uint8](raw[4:5])
	small := trimmed{Amount: ExtractUint64(raw, 5), Decimals: decimals}
	recipient := AsAddress(raw[45:77])
	Assert(raw[77:79] == chainID, errTarget)

	amount := untrim(small)
	whole := Narrow[uint256](amount)
	if limits.HasCapacity(inboundBucket(message.Chain), whole) {
		limits.Consume(inboundBucket(message.Chain), whole)
		limits.Fill(outboundBucket(), whole)
		mint(recipient, amount)
		return
	}
	arriving[digest] = incoming{Time: global.LatestTimestamp, Amount: small, Chain: message.Chain, Recipient: recipient}
	Emit(InboundTransferRateLimited{Recipient: recipient, Digest: digest, Capacity: limits.Capacity(inboundBucket(message.Chain)), Amount: amount})
}

//tealgo:clear
func Clear() bool { return true }
