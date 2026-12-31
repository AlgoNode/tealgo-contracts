// SPDX-License-Identifier: MIT
// Derived from Réti, Copyright (c) 2024 Algorand Foundation.
// License: MIT, see the file LICENSE beside this one.
// Source: contracts/contracts/validatorRegistry.algo.ts,
// github.com/algorandfoundation/reti at 4caca165.
// Changed on 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package retiregistry is the ValidatorRegistry of the Réti open pooling
// protocol, mainnet application 2714516089. It keeps the settings of each
// validator, creates its pools from a stored program and passes stake on to
// them. The pools report every change. The manual router keeps the order of
// checks of the original.
//
//tealgo:app global=3,1 extra=3
package retiregistry

import "tealgo/tx"

// clearProgram is the clear program of each pool. The AVM wants the same
// version in both programs of an application.
const clearProgram = Template[bytes]("CLEAR")

const nfdRegistry uint64 = 760_937_186

const result bytes = "\x15\x1f\x7c\x75"

const poolProgram bytes = "poolTemplateApprovalBytes"

// A validator has a box of 1,092 bytes under its number. The settings come
// first, then the totals, the pools, the token shares and the nodes. These are
// positions in it.
const (
	validators   bytes  = "v"
	boxSize      uint64 = 1092
	settingsSize uint64 = 242
)

const (
	owner        uint64 = 8
	boss         uint64 = 40 // the manager
	nfd          uint64 = 72
	gate         uint64 = 80  // uint8, one of the kinds below
	gateCreator  uint64 = 81  // address
	gateAssets   uint64 = 113 // four numbers, the first can be an NFD
	gateMinimum  uint64 = 145 // of the asset
	rewardToken  uint64 = 153
	rewardAmount uint64 = 161
	epochRounds  uint64 = 169 // uint32
	percent      uint64 = 173 // uint32, in millionths
	payee        uint64 = 177
	minimumEntry uint64 = 209
	mostInPool   uint64 = 217 // zero for the limit of the network
	poolsPerNode uint64 = 225
	sunset       uint64 = 226 // time from which nobody can join
	sunsetTo     uint64 = 234
)

const (
	poolCount   uint64 = 242 // uint16
	stakerCount uint64 = 244 // of this validator
	stakeTotal  uint64 = 252
	heldBack    uint64 = 260 // tokens promised to stakers
)

// A pool has its application, the number of its stakers and their stake.
const (
	pools         uint64 = 268
	poolSize      uint64 = 18
	mostPools     uint64 = 24
	inPoolStakers uint64 = 8 // uint16
	inPoolStake   uint64 = 10
)

// The share of each pool in the tokens of an epoch, in millionths, and the
// round of the last calculation.
const (
	shares      uint64 = 700
	sharesSize  uint64 = 200
	sharesRound uint64 = 892
)

const (
	nodes     uint64 = 900 // three applications for each of eight nodes
	nodesSize uint64 = 192
	nodeSize  uint64 = 24
)

// What somebody must hold to stake with a validator.
const (
	byCreator uint64 = 1 // an asset of one account
	byAsset   uint64 = 2 // one of up to four assets
	byLinked  uint64 = 3 // an asset of an account that an NFD lists
	bySegment uint64 = 4 // an NFD below another one
)

// A staker has a box with six keys of 24 bytes: validator, pool number from 1
// and application of the pool. A free place is zero.
const (
	stakers bytes  = "sps"
	keySize uint64 = 24
	places  uint64 = 6
)

// Reserves for the ways from a check of the budget to the next one, to the first
// inner transaction or to the answer. A call for more budget is in them.
const (
	forScan   uint64 = 80
	forAnswer uint64 = 54
	forKey    uint64 = 172
)

// Deposits. A box costs 2,500 and 400 for each byte of its name and content. A
// pool costs its creator four pages with 11 numbers and 3 byte slices, and later
// itself a box of 12,807 bytes.
const (
	forValidator uint64 = 442_900
	forPool      uint64 = 963_500
	forPoolBox   uint64 = 5_225_300
	forStaker    uint64 = 74_100
)

// Events, each by the start of the hash of its signature.

// retiOP_addedValidator(uint64,address,address)
const eventValidator bytes = "\xa8\xdd\x21\xcb"

// retiOP_validatorAddedPool(uint64,uint16,uint64)
const eventPool bytes = "\xfb\xcc\x0f\x6b"

// retiOP_stakeAdded(uint64,uint16,uint64,address,uint64)
const eventStake bytes = "\x96\x2b\x41\x43"

// retiOP_epochRewardUpdate(uint64,uint16,uint64,uint64,uint64,uint64,uint64)
const eventRewards bytes = "\xb3\xe4\x7c\x3d"

// retiOP_stakeRemoved(uint64,uint16,uint64,address,uint64,uint64,uint64)
const eventRemoved bytes = "\x12\xf4\xbd\x4b"

var (
	ErrReceiver = errors.New("payment receiver")
	ErrAmount   = errors.New("payment amount")
	ErrNFD      = errors.New("provided NFD must be valid")
	ErrNFDOwner = errors.New("NFD of somebody else")
	ErrGateNFD  = errors.New("provided NFD App id for gating must be valid NFD")
)

var ready = Global[bytes]("init") // the first bit
var validatorsMade = Global[uint64]("numV")
var stakersSeen = Global[uint64]("numStakers")
var staked = Global[uint64]("staked")

//tealgo:router
//tealgo:wire create NoOp createApplication()void
//tealgo:wire call NoOp initStakingContract(uint64)void
//tealgo:wire call NoOp loadStakingContractData(uint64,byte[])void
//tealgo:wire call NoOp finalizeStakingContract()void
//tealgo:wire call NoOp gas()void
//tealgo:wire call NoOp getMbrAmounts()(uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp getProtocolConstraints()(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp getNumValidators()uint64
//tealgo:wire call NoOp getValidatorConfig(uint64)(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64)
//tealgo:wire call NoOp getValidatorState(uint64)(uint16,uint64,uint64,uint64)
//tealgo:wire call NoOp getValidatorOwnerAndManager(uint64)(address,address)
//tealgo:wire call NoOp getPools(uint64)(uint64,uint16,uint64)[]
//tealgo:wire call NoOp getPoolAppId(uint64,uint64)uint64
//tealgo:wire call NoOp getPoolInfo((uint64,uint64,uint64))(uint64,uint16,uint64)
//tealgo:wire call NoOp getCurMaxStakePerPool(uint64)uint64
//tealgo:wire call NoOp doesStakerNeedToPayMBR(address)bool
//tealgo:wire call NoOp getStakedPoolsForAccount(address)(uint64,uint64,uint64)[]
//tealgo:wire call NoOp getTokenPayoutRatio(uint64)(uint64[24],uint64)
//tealgo:wire call NoOp getNodePoolAssignments(uint64)((uint64[3])[8])
//tealgo:wire call NoOp getNFDRegistryID()uint64
//tealgo:wire call NoOp addValidator(pay,string,(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64))uint64
//tealgo:wire call NoOp changeValidatorManager(uint64,address)void
//tealgo:wire call NoOp changeValidatorSunsetInfo(uint64,uint64,uint64)void
//tealgo:wire call NoOp changeValidatorNFD(uint64,uint64,string)void
//tealgo:wire call NoOp changeValidatorCommissionAddress(uint64,address)void
//tealgo:wire call NoOp changeValidatorRewardInfo(uint64,uint8,address,uint64[4],uint64,uint64)void
//tealgo:wire call NoOp addPool(pay,uint64,uint64)(uint64,uint64,uint64)
//tealgo:wire call NoOp addStake(pay,uint64,uint64)(uint64,uint64,uint64)
//tealgo:wire call NoOp setTokenPayoutRatio(uint64)(uint64[24],uint64)
//tealgo:wire call NoOp stakeUpdatedViaRewards((uint64,uint64,uint64),uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp stakeRemoved((uint64,uint64,uint64),address,uint64,uint64,bool)void
//tealgo:wire call NoOp findPoolForStaker(uint64,address,uint64)((uint64,uint64,uint64),bool,bool)
//tealgo:wire call NoOp movePoolToNode(uint64,uint64,uint64)void
//tealgo:wire call NoOp emptyTokenRewards(uint64,address)uint64
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("createApplication()void"), "create.selector")
		ready = "\x00"
		validatorsMade = 0
		stakersSeen = 0
		staked = 0
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("initStakingContract(uint64)void"):
		_ = BoxCreate(poolProgram, number(1))
	case Selector("loadStakingContractData(uint64,byte[])void"):
		data := payload(2)
		offset := number(1)
		Assert(GetBit(ready, 0) == 0, "the program is final")
		BoxReplace(poolProgram, offset, data)
	case Selector("finalizeStakingContract()void"):
		ready = "\x80"
	case Selector("gas()void"):
	case Selector("getMbrAmounts()(uint64,uint64,uint64,uint64)"):
		Log(result + Itob(forValidator) + Itob(forPool) + Itob(forPoolBox) + Itob(forStaker))
	case Selector("getProtocolConstraints()(uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64,uint64)"):
		// Epoch rounds, commission and entry come first, each from least to
		// most. The last three are nodes, pools in each and stakers in a pool.
		Log(result + Itob(1) + Itob(1_000_000) + Itob(0) + Itob(1_000_000) + Itob(1_000_000) +
			Itob(global.PayoutsMaxBalance) + Itob(mostStake()) + Itob(MulDiv(OnlineStake(), 100, 1000)) +
			Itob(8) + Itob(3) + Itob(200))
	case Selector("getNumValidators()uint64"):
		Log(result + Itob(validatorsMade))
	case Selector("getValidatorConfig(uint64)(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64)"):
		Log(result + part(number(1), 0, settingsSize))
	case Selector("getValidatorState(uint64)(uint16,uint64,uint64,uint64)"):
		Log(result + part(number(1), poolCount, pools-poolCount))
	case Selector("getValidatorOwnerAndManager(uint64)(address,address)"):
		Log(result + part(number(1), owner, 64))
	case Selector("getPools(uint64)(uint64,uint16,uint64)[]"):
		getPools()
	case Selector("getPoolAppId(uint64,uint64)uint64"):
		n := number(2)
		of := number(1)
		Assert(n != 0 && n <= mostPools, "pool id must be between 1 and number of pools for this validator")
		Log(result + Itob(value(of, pool(n))))
	case Selector("getPoolInfo((uint64,uint64,uint64))(uint64,uint16,uint64)"):
		key := poolKey()
		Log(result + part(word(key, 0), pool(word(key, 8)), poolSize))
	case Selector("getCurMaxStakePerPool(uint64)uint64"):
		Log(result + Itob(mostNow(number(1))))
	case Selector("doesStakerNeedToPayMBR(address)bool"):
		Log(result + flags(!known(person(1)), false))
	case Selector("getStakedPoolsForAccount(address)(uint64,uint64,uint64)[]"):
		getStakedPools()
	case Selector("getTokenPayoutRatio(uint64)(uint64[24],uint64)"):
		Log(result + part(number(1), shares, sharesSize))
	case Selector("getNodePoolAssignments(uint64)((uint64[3])[8])"):
		of := number(1)
		mustExist(of)
		Log(result + part(of, nodes, nodesSize))
	case Selector("getNFDRegistryID()uint64"):
		Log(result + Itob(nfdRegistry))
	case Selector("addValidator(pay,string,(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64))uint64"):
		addValidator()
	case Selector("changeValidatorManager(uint64,address)void"):
		who := person(2)
		of := number(1)
		byOwner(of)
		Assert(AsAddress(who) != Zero(), "needs to at least be valid address")
		put(of, boss, who)
	case Selector("changeValidatorSunsetInfo(uint64,uint64,uint64)void"):
		to := number(3)
		at := number(2)
		of := number(1)
		byOwner(of)
		put(of, sunset, Itob(at))
		put(of, sunsetTo, Itob(to))
	case Selector("changeValidatorNFD(uint64,uint64,string)void"):
		_ = payload(3)
		id := number(2)
		of := number(1)
		byOwner(of)
		Assert(genuine(id), ErrNFD)
		Assert(nfdOwner(id) == AddressBytes(txn.Sender), ErrNFDOwner)
		put(of, nfd, Itob(id))
	case Selector("changeValidatorCommissionAddress(uint64,address)void"):
		who := person(2)
		of := number(1)
		byOwner(of)
		Assert(AsAddress(who) != Zero(), "zero address")
		put(of, payee, who)
	case Selector("changeValidatorRewardInfo(uint64,uint8,address,uint64[4],uint64,uint64)void"):
		changeRewards()
	case Selector("addPool(pay,uint64,uint64)(uint64,uint64,uint64)"):
		addPool()
	case Selector("addStake(pay,uint64,uint64)(uint64,uint64,uint64)"):
		addStake()
	case Selector("setTokenPayoutRatio(uint64)(uint64[24],uint64)"):
		of := number(1)
		share(of)
		Log(result + part(of, shares, sharesSize))
	case Selector("stakeUpdatedViaRewards((uint64,uint64,uint64),uint64,uint64,uint64,uint64)void"):
		addRewards()
	case Selector("stakeRemoved((uint64,uint64,uint64),address,uint64,uint64,bool)void"):
		removeStake()
	case Selector("findPoolForStaker(uint64,address,uint64)((uint64,uint64,uint64),bool,bool)"):
		amount := number(3)
		staker := person(2)
		found, _ := findPool(number(1), staker, amount, forAnswer)
		Log(result + found)
	case Selector("movePoolToNode(uint64,uint64,uint64)void"):
		movePool()
	case Selector("emptyTokenRewards(uint64,address)uint64"):
		emptyRewards()
	default:
		Trap()
	}
	return true
}

// Arguments. A number may be short, and the count in front of a text is not
// compared with its length.

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func payload(i uint64) bytes { return txn.ApplicationArgs[i][2:] }

func person(i uint64) bytes { return AddressBytes(Decode[address](txn.ApplicationArgs[i])) }

func poolKey() bytes {
	raw := txn.ApplicationArgs[1]
	Assert(len(raw) == keySize, "pool key width")
	return raw
}

// payment returns the position of the payment right before this call.
func payment() uint64 {
	at := txn.GroupIndex - 1
	Assert(Group(at).TypeEnum == tx.KindPayment, "payment")
	return at
}

func word(data bytes, at uint64) uint64 { return ExtractUint64(data, at) }

func short(n uint64) bytes { return Extract(Itob(n), 6, 2) }

type Flags struct{ First, Second bool }

// flags packs two answers into the first bits of a byte.
func flags(first, second bool) bytes { return Encode(Flags{First: first, Second: second}) }

// The box of a validator.

func part(of, at, size uint64) bytes { return BoxExtract(validators+Itob(of), at, size) }

func value(of, at uint64) uint64 { return Btoi(part(of, at, 8)) }

func put(of, at uint64, data bytes) { BoxReplace(validators+Itob(of), at, data) }

func increase(of, at, by uint64) { put(of, at, Itob(value(of, at)+by)) }

func decrease(of, at, by uint64) { put(of, at, Itob(value(of, at)-by)) }

// pool returns the position of a pool with a number from 1.
func pool(n uint64) uint64 { return pools + (n-1)*poolSize }

func countPools(of uint64) uint64 { return Btoi(part(of, poolCount, 2)) }

func mustExist(of uint64) {
	_, found := BoxLen(validators + Itob(of))
	Assert(found, "the specified validator id doesn't exist")
}

func byOwner(of uint64) {
	Assert(AddressBytes(txn.Sender) == part(of, owner, 32), "can only be called by validator owner")
}

func byOwnerOrManager(of uint64) {
	sender := AddressBytes(txn.Sender)
	Assert(sender == part(of, owner, 32) || sender == part(of, boss, 32), "can only be called by owner or manager of validator")
}

// The box of a staker.

func known(staker bytes) bool {
	_, found := BoxLen(stakers + staker)
	return found
}

func keysOf(staker bytes) bytes {
	keys, found := BoxGet(stakers + staker)
	Assert(found, "staker without a pool")
	return keys
}

// Limits.

// mostStake is what a validator can have, 15 % of all online stake.
func mostStake() uint64 { return MulDiv(OnlineStake(), 150, 1000) }

// mostNow is what one pool can have. Many pools share the most of a validator.
func mostNow(of uint64) uint64 {
	even := mostStake() / countPools(of)
	most := value(of, mostInPool)
	if most == 0 {
		most = global.PayoutsMaxBalance
	}
	return min(even, most)
}

// Other applications. The caller pays all fees.

// addressOf fails for an application that is gone.
func addressOf(id uint64) bytes {
	who, _ := AppParamRaw(id, AppAddress)
	return CellBytes(who)
}

func stateOf(id uint64, key bytes) uint64 {
	n, found := OtherGlobalRaw(id, key)
	Assert(found, "no such state")
	return CellUint(n)
}

func nfdOwner(id uint64) bytes {
	who, found := OtherGlobalRaw(id, "i.owner.a")
	Assert(found, "NFD without an owner")
	return CellBytes(who)
}

// genuine asks the registry of names whether it created an application.
func genuine(id uint64) bool {
	name, found := OtherGlobalRaw(id, "i.name")
	Assert(found, "NFD without a name")
	text := CellBytes(name)
	itxn.Submit(itxn.ApplicationCall{ApplicationID: nfdRegistry, Fee: 0,
		ApplicationArgs: []bytes{Selector("isValidNfdAppId(string,uint64)bool"), short(len(text)) + text, Itob(id)}})
	return GetBit(InnerField(0, LastLog)[4:], 0) != 0
}

// lists tells whether an NFD names an account among its verified ones.
func lists(id uint64, who bytes) bool {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: id,
		ApplicationArgs: []bytes{"read_property", "v.caAlgo.0.as"}, Fee: 0})
	list := InnerField(0, LastLog)
	for at := 0; at < len(list); at += 32 {
		one := Extract(list, at, 32)
		if AsAddress(one) != Zero() && one == who {
			return true
		}
	}
	return false
}

func payTokens(one uint64, to bytes, token, amount uint64) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: one, Fee: 0,
		ApplicationArgs: []bytes{Selector("payTokenReward(address,uint64,uint64)void"), to, Itob(token), Itob(amount)}})
}

// moreBudget creates an application that ends at once and deletes itself. The
// call adds 700 units for one more minimum fee. Whether it is needed depends
// on the cost of this code, so the fee differs from the original.
func moreBudget() {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApprovalProgram: "\x0a\x81\x01",
		ClearStateProgram: "\x0a\x81\x01", OnCompletion: tx.ActionDeleteApplication})
}

// Answers.

func getPools() {
	list := part(number(1), pools, mostPools*poolSize)
	size := 0
	for i := range mostPools {
		if word(list, i*poolSize) == 0 {
			break
		}
		size += poolSize
	}
	Log(result + short(size/poolSize) + Extract(list, 0, size))
}

func getStakedPools() {
	who := person(1)
	list := ""
	if known(who) {
		keys := keysOf(who)
		for i := range places {
			if word(keys, i*keySize) != 0 {
				list += Extract(keys, i*keySize, keySize)
			}
		}
	}
	Log(result + short(len(list)/keySize) + list)
}

// Validators.

func half(data bytes, at uint64) uint64 { return ExtractUint32(data, at) }

func addValidator() {
	settings := txn.ApplicationArgs[2]
	Assert(len(settings) == settingsSize, "settings width")
	_ = payload(1) // the name of the NFD
	at := payment()
	first := Extract(settings, owner, 32)
	Assert(AsAddress(first) != Zero(), "no owner")
	Assert(AsAddress(Extract(settings, boss, 32)) != Zero(), "no manager")
	Assert(AddressBytes(txn.Sender) == first, "sender must be owner to add new validator")
	kind := ByteAt(settings, gate)
	Assert(kind <= bySegment, "gating type not valid")
	rounds := half(settings, epochRounds)
	Assert(rounds >= 1 && rounds <= 1_000_000, "epoch length not in allowable range")
	commission := half(settings, percent)
	Assert(commission <= 1_000_000, "commission percentage not valid")
	if commission != 0 {
		Assert(AsAddress(Extract(settings, payee, 32)) != Zero(), "validatorCommissionAddress must be set if percent to validator is not 0")
	}
	Assert(word(settings, minimumEntry) >= 1_000_000, "staking pool must have minimum entry of 1 algo")
	each := ByteAt(settings, poolsPerNode)
	Assert(each > 0 && each <= 3, "number of pools per node must be be between 1 and the maximum allowed number")
	ends := word(settings, sunset)
	if ends != 0 {
		Assert(ends > global.LatestTimestamp, "sunsettingOn must be later than now if set")
	}

	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	Assert(Group(at).Amount == forValidator, ErrAmount)
	Assert(Group(at).Fee > 10_000_000, "fee must be 10 ALGO or more to prevent spamming of validators")
	of := validatorsMade + 1
	validatorsMade = of
	_ = BoxCreate(validators+Itob(of), boxSize)
	put(of, 0, settings)
	put(of, 0, Itob(of))
	if id := word(settings, nfd); id != 0 {
		Assert(genuine(id), ErrNFD)
		Assert(nfdOwner(id) == AddressBytes(txn.Sender), ErrNFDOwner)
	}
	if kind == byLinked || kind == bySegment {
		Assert(genuine(word(settings, gateAssets)), ErrGateNFD)
	}
	Log(eventValidator + Itob(of) + Extract(settings, owner, 64))
	Log(result + Itob(of))
}

func changeRewards() {
	amount := number(6)
	least := number(5)
	assets := person(4) // four numbers have the same width
	creator := person(3)
	raw := txn.ApplicationArgs[2]
	Assert(len(raw) == 1, "uint8 width")
	kind := Btoi(raw)
	of := number(1)
	byOwner(of)
	Assert(kind < 4, "invalid Entry gating type")
	if kind == byCreator {
		Assert(AsAddress(creator) != Zero(), "no creator")
	}
	if kind == byLinked {
		Assert(genuine(word(assets, 0)), ErrGateNFD)
	}
	put(of, gate, raw)
	put(of, gateCreator, creator)
	put(of, gateAssets, assets)
	put(of, gateMinimum, Itob(least))
	put(of, rewardAmount, Itob(amount))
}

// Pools.

func addPool() {
	node := number(2)
	of := number(1)
	at := payment()
	byOwnerOrManager(of)
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	Assert(Group(at).Amount == forPool, ErrAmount)
	n := countPools(of)
	Assert(n < mostPools, "already at max pool size")
	n++
	first := BoxExtract(poolProgram, 0, 4096)
	size, _ := BoxLen(poolProgram)
	itxn.Submit(itxn.ApplicationCall{ExtraProgramPages: 3, GlobalNumUint: 11, GlobalNumByteSlice: 3, Fee: 0,
		ApprovalProgramPages: []bytes{first, BoxExtract(poolProgram, 4096, size-4096)},
		ClearStateProgram:    clearProgram,
		ApplicationArgs: []bytes{Selector("createApplication(uint64,uint64,uint64,uint64)void"),
			Itob(app.ID), Itob(of), Itob(n), part(of, minimumEntry, 8)}})
	put(of, poolCount, short(n))
	id := InnerField(0, CreatedApplicationID)
	put(of, pool(n), Itob(id))
	toNode(of, id, node)
	Log(eventPool + Itob(of) + short(n) + Itob(id))
	Log(result + Itob(of) + Itob(n) + Itob(id))
}

// toNode puts a pool on the first free place of a node.
func toNode(of, id, node uint64) {
	all := part(of, nodes, nodesSize)
	each := Btoi(part(of, poolsPerNode, 1))
	Assert(node >= 1 && node <= 8, "node number not in valid range")
	first := (node - 1) * nodeSize
	for i := range each {
		if word(all, first+i*8) == 0 {
			put(of, nodes+first+i*8, Itob(id))
			return
		}
	}
	Trap()
}

func movePool() {
	node := number(3)
	id := number(2)
	of := number(1)
	byOwnerOrManager(of)
	all := part(of, nodes, nodesSize)
	Assert(node >= 1 && node <= 8, "node number out of allowable range")
	for i := range 24 {
		if word(all, i*8) == id {
			Assert(node-1 != i/3, "can't move to same node")
			put(of, nodes+i*8, ZeroBytes(8))
			// The old node must not vote any more.
			itxn.Submit(itxn.ApplicationCall{ApplicationID: id,
				ApplicationArgs: []bytes{Selector("goOffline()void")}, Fee: 0})
			toNode(of, id, node)
			return
		}
	}
	Trap()
}

// Stake.

func addStake() {
	wanted := number(2)
	of := number(1)
	at := payment()
	mustExist(of)
	ends := value(of, sunset)
	if ends > 0 {
		Assert(ends > global.LatestTimestamp, "can't stake with a validator that is past its sunsetting time")
	}
	Assert(Group(at).Sender == txn.Sender, "payment sender")
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	checkGate(of, wanted)

	staker := AddressBytes(txn.Sender)
	amount := Group(at).Amount
	if !known(staker) { // the deposit for the box stays here
		amount -= forStaker
		_ = BoxCreate(stakers+staker, places*keySize)
	}
	Assert(value(of, stakeTotal)+amount < mostStake(), "total staked for all of a validators pools may not exceed hard cap")
	found, joined := findPool(of, staker, amount, forScan)
	ScratchPut(255, found)
	key := Extract(found, 0, keySize)
	n := word(key, 8)
	Assert(n != 0, "No pool available with free stake.  Validator needs to add another pool")
	if !joined {
		addKey(staker, key)
	}
	id := sendStake(of, n, amount, staker)
	if GetBit(found, 192) != 0 {
		increase(of, stakerCount, 1)
	}
	if GetBit(found, 193) != 0 {
		stakersSeen++
	}
	increase(of, stakeTotal, amount)
	staked += amount
	Log(eventStake + Itob(of) + short(n) + Itob(id) + staker + Itob(amount))
	Log(result + key)
}

// findPool returns the key of a pool with room and whether the staker is new to
// the validator and to the protocol. It prefers pools that the staker is in.
// The number of the pool is zero if all are full. The second result tells
// whether the staker is in the pool already.
//
// The original needs less budget after its last request, so the port can need
// another one: here and in addKey, if less is left than the way to the next
// check, or to the first inner transaction, can take.
func findPool(of uint64, staker bytes, amount, reserve uint64) (bytes, bool) {
	first := true
	new := true
	most := mostNow(of)
	if known(staker) {
		keys := keysOf(staker)
		for i := range places {
			if global.OpcodeBudget < 300 {
				moreBudget()
			}
			key := Extract(keys, i*keySize, keySize)
			if id := word(key, 0); id != 0 {
				new = false
				if id == of {
					first = false
					if value(of, pool(word(key, 8))+inPoolStake)+amount <= most {
						return key + flags(first, new), true
					}
				}
			}
		}
	}
	Assert(amount >= value(of, minimumEntry), "must stake at least the minimum for this pool")
	all := part(of, pools, mostPools*poolSize)
	end := countPools(of) * poolSize
	for at := 0; at < end; at += poolSize {
		if global.OpcodeBudget < reserve {
			moreBudget()
		}
		if word(all, at+inPoolStake)+amount <= most {
			return Itob(of) + Itob(at/poolSize+1) + Extract(all, at, 8) + flags(first, new), false
		}
	}
	return Itob(of) + ZeroBytes(16) + flags(first, new), false
}

// addKey remembers a pool that the staker is not in yet.
func addKey(staker, key bytes) {
	if global.OpcodeBudget < forKey {
		moreBudget()
	}
	keys := keysOf(staker)
	at := places * keySize
	free := at
	for at > 0 { // from the end, so that the first free place is left
		at -= keySize
		if word(keys, at) == 0 {
			free = at
		}
	}
	Assert(free < places*keySize, "No empty slot available in the staker pool set")
	BoxReplace(stakers+staker, free, key)
}

// sendStake passes the payment on and copies the totals of the pool. It returns
// the application of the pool.
func sendStake(of, n, amount uint64, staker bytes) uint64 {
	id := value(of, pool(n))
	itxn.Submit(
		itxn.Payment{Amount: amount, Receiver: AsAddress(addressOf(id)), Fee: 0},
		itxn.ApplicationCall{ApplicationID: id,
			ApplicationArgs: []bytes{Selector("addStake(pay,address)uint64"), staker}, Fee: 0},
	)
	_ = Btoi(InnerField(1, LastLog)[4:])
	if global.OpcodeBudget < 500 {
		moreBudget()
	}
	count := stateOf(id, "numStakers")
	stake := stateOf(id, "staked")
	put(of, pool(n)+inPoolStakers, short(count))
	put(of, pool(n)+inPoolStake, Itob(stake))
	return id
}

// checkGate wants the staker to hold what the validator asks for. The caller
// names the asset or the NFD.
func checkGate(of, wanted uint64) {
	kind := Btoi(part(of, gate, 1))
	if kind == 0 {
		return
	}
	staker := AddressBytes(txn.Sender)
	settings := part(of, 0, settingsSize)
	if kind <= byLinked {
		Assert(wanted != 0, "no asset")
		least := word(settings, gateMinimum)
		if least == 0 {
			least = 1
		}
		held, _ := Holding(txn.Sender, wanted, AssetBalance)
		Assert(held >= least, "must have required minimum balance of validator defined token to add stake")
	}
	switch kind {
	case byCreator:
		Assert(creatorOf(wanted) == Extract(settings, gateCreator, 32), "specified asset must be created by creator that the validator defined as a requirement to stake")
	case byAsset:
		found := false
		for i := range 4 {
			if word(settings, gateAssets+i*8) == wanted {
				found = true
				break
			}
		}
		Assert(found, "specified asset must be identical to the asset id defined as a requirement to stake")
	case byLinked:
		Assert(lists(word(settings, gateAssets), creatorOf(wanted)), "specified asset must be created by creator that is one of the linked addresses in an nfd")
	case bySegment:
		Assert(genuine(wanted), ErrNFD)
		by := nfdOwner(wanted)
		linked := false
		if by != staker {
			linked = lists(wanted, staker)
		}
		Assert(linked || by == staker, "provided nfd for entry isn't owned or linked to the staker")
		parent, found := OtherGlobalRaw(wanted, "i.parentAppID")
		Assert(found, "NFD without a parent")
		Assert(Btoi(CellBytes(parent)) == word(settings, gateAssets), "specified nfd must be a segment of the nfd the validator specified as a requirement")
	}
}

func creatorOf(token uint64) bytes {
	who, _ := AssetParamRaw(token, AssetCreator)
	return CellBytes(who)
}

// Reports of the pools.

// fromPool wants the caller to be the pool that a key names. The registry and
// the pool itself must agree with the key.
func fromPool(key bytes) {
	of := word(key, 0)
	n := word(key, 8)
	id := word(key, 16)
	_, found := BoxLen(validators + Itob(of))
	Assert(found, "the specified validator id isn't valid")
	Assert(n <= mostPools, "pool id not in valid range")
	Assert(n > 0 && n <= countPools(of), "pool id outside of range of pools created for this validator")
	Assert(id == value(of, pool(n)), "The passed in app id doesn't match the passed in ids")
	Assert(AddressBytes(txn.Sender) == addressOf(id), "pool caller")
	Assert(of == stateOf(id, "validatorId"), "pool of another validator")
	Assert(n == stateOf(id, "poolId"), "pool with another number")
}

// tagOf is how the events show a pool.
func tagOf(key bytes) bytes { return Extract(key, 0, 8) + Extract(key, 14, 2) + Extract(key, 16, 8) }

func addRewards() {
	burned := number(5)
	commission := number(4)
	reserved := number(3)
	added := number(2)
	key := poolKey()
	fromPool(key)
	of := word(key, 0)
	increase(of, pool(word(key, 8))+inPoolStake, added)
	increase(of, stakeTotal, added)
	increase(of, heldBack, reserved)
	staked += added
	if id := value(of, nfd); id != 0 {
		who := nfdOwner(id)
		if part(of, owner, 32) != who && part(of, boss, 32) != who {
			put(of, nfd, ZeroBytes(8)) // it has been sold
		}
	}
	Log(eventRewards + tagOf(key) +
		Itob(commission) + Itob(burned) + Itob(added) + Itob(reserved))
}

func removeStake() {
	raw := txn.ApplicationArgs[5]
	Assert(len(raw) == 1, "bool width")
	leaves := GetBit(raw, 0) != 0
	reward := number(4)
	amount := number(3)
	staker := person(2)
	key := poolKey()
	if global.OpcodeBudget < 300 {
		moreBudget()
	}
	fromPool(key)
	Assert(amount > 0 || reward > 0, "should only be called if algo or reward was removed")
	of := word(key, 0)
	at := pool(word(key, 8))
	decrease(of, at+inPoolStake, amount)
	decrease(of, stakeTotal, amount)
	staked -= amount
	token := 0
	if reward > 0 {
		token = value(of, rewardToken)
		Assert(token != 0, "rewardRemoved can't be set if validator doesn't have reward token!")
		Assert(value(of, heldBack) >= reward, "reward being removed must be covered by hold back amount")
		decrease(of, heldBack, reward)
		if word(key, 8) != 1 { // pool 1 has the tokens and has paid them itself
			payTokens(value(of, pools), staker, token, reward)
		}
	}
	Log(eventRemoved + tagOf(key) + staker +
		Itob(amount) + Itob(reward) + Itob(token))
	if leaves {
		put(of, at+inPoolStakers, short(Btoi(part(of, at+inPoolStakers, 2))-1))
		gone := removeKey(staker, key)
		ScratchPut(255, gone)
		if GetBit(gone, 0) != 0 {
			decrease(of, stakerCount, 1)
		}
	}
}

// removeKey forgets a pool of a staker. The first bit of the answer says
// whether it was the last one with this validator.
func removeKey(staker, key bytes) bytes {
	keys := keysOf(staker)
	others := false
	found := false
	for i := range places {
		if word(keys, i*keySize) == word(key, 0) {
			if Extract(keys, i*keySize, keySize) == key {
				found = true
				BoxReplace(stakers+staker, i*keySize, ZeroBytes(keySize))
			} else {
				others = true
			}
		}
	}
	Assert(found, "No matching slot found when told to remove a pool from the stakers set")
	return flags(!others, false)
}

// share divides the tokens of an epoch by the stake of each pool. Only the
// first pool of a validator starts this, once in each epoch.
func share(of uint64) {
	one := value(of, pools)
	Assert(one != 0, "no pool")
	if AddressBytes(txn.Sender) != addressOf(one) {
		return
	}
	last := value(of, sharesRound)
	if last != 0 {
		if stateOf(one, "lastPayout") == last {
			return
		}
		length := Btoi(part(of, epochRounds, 4))
		if last-last%length == global.Round-global.Round%length {
			return
		}
	}
	put(of, sharesRound, Itob(global.Round))
	count := countPools(of)
	total := value(of, stakeTotal)
	for i := range count {
		put(of, shares+i*8, Itob(MulDiv(value(of, pools+i*poolSize+inPoolStake), 1_000_000, total)))
	}
}

// emptyRewards sends the tokens that nobody has earned yet.
func emptyRewards() {
	to := person(2)
	of := number(1)
	byOwner(of)
	token := value(of, rewardToken)
	reserved := value(of, heldBack)
	Assert(token != 0, "this validator doesn't have a reward token defined")
	one := value(of, pools)
	amount := tokensOf(one, token) - reserved
	payTokens(one, to, token, amount)
	Assert(tokensOf(one, token) == reserved, "balance of remaining reward tokens should match the held back amount")
	Log(result + Itob(amount))
}

func tokensOf(one, token uint64) uint64 {
	held, _ := Holding(AsAddress(addressOf(one)), token, AssetBalance)
	return held
}

//tealgo:clear version-only
func Clear() {}
