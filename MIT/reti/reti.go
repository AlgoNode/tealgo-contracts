// SPDX-License-Identifier: MIT
// Derived from Réti, Copyright (c) 2024 Algorand Foundation.
// License: MIT, see the file LICENSE.
// Source: contracts/contracts/stakingPool.algo.ts, github.com/algorandfoundation/reti at 4caca165.
// Changed on 2026-12-26, 2026-12-27 and 2026-12-28: rewritten in TealGo.

// Package reti is the StakingPool of the Réti open pooling protocol, ported
// from contracts/contracts/stakingPool.algo.ts of
// github.com/algorandfoundation/reti at 4caca165. A registry application
// creates one pool for each node account of a validator and answers its
// questions. The manual router keeps the order of checks of the original.
//
//tealgo:app extra=3
package reti

import "tealgo/send"
import "tealgo/tx"

const nfdRegistry uint64 = 760_937_186

const (
	seats    uint64 = 200
	rowSize  uint64 = 64
	ticket   uint64 = 1_000_000 // the least stake that a pool may ask for
	usualDay uint64 = 30_857    // rounds of 2.8 seconds
)

const result bytes = "\x15\x1f\x7c\x75"

// Some answers of the registry are read at fixed positions. Nothing else about
// their length or contents is checked.
const (
	configManager         uint64 = 40
	configToken           uint64 = 153
	configTokensPerPayout uint64 = 161
	configEpochRounds     uint64 = 169 // uint32
	configCommission      uint64 = 173 // uint32, in millionths
	configPayee           uint64 = 177
	stateStaked           uint64 = 10
	stateHeldBack         uint64 = 18
)

var (
	ErrReceiver = errors.New("payment receiver")
	ErrAmount   = errors.New("payment amount")
)

// Staker is one row of the box. A free row has the zero address.
type Staker struct {
	Account  address
	Balance  uint64
	Rewarded uint64
	Tokens   uint64 // of the validator, not paid out yet
	Since    uint64 // round from which the stake counts
}

// PoolKey names a pool towards the registry.
type PoolKey struct {
	Validator uint64
	Pool      uint64
	App       uint64
}

// Application that created this pool.
var registry = Global[uint64]("creatorApp")
var validator = Global[uint64]("validatorId")

// Number of this pool, from 1. Pool 1 holds the reward tokens.
var pool = Global[uint64]("poolId")
var stakers = Global[uint64]("numStakers")
var staked = Global[uint64]("staked")
var minimum = Global[uint64]("minEntryStake")
var lastPayout = Global[uint64]("lastPayout")
var epoch = Global[uint64]("epochNumber")
var nodeVersion = Global[bytes]("algodVer")

// A bin is about one day. Two sums collect what happens in it and turn into a
// moving average of the yearly return at its end. The 128-bit numbers take 16
// bytes each.
var day = Global[uint64]("roundsPerDay")
var binStart = Global[uint64]("binRoundStart")
var stakeRounds = Global[bytes]("stakeAccumulator")
var rewards = Global[uint64]("rewardAccumulator")
var average = Global[bytes]("ewma")

//tealgo:router
//tealgo:wire create NoOp createApplication(uint64,uint64,uint64,uint64)void
//tealgo:wire call NoOp gas()void
//tealgo:wire call NoOp initStorage(pay)void
//tealgo:wire call NoOp addStake(pay,address)uint64
//tealgo:wire call NoOp removeStake(address,uint64)void
//tealgo:wire call NoOp claimTokens()void
//tealgo:wire call NoOp getStakerInfo(address)(address,uint64,uint64,uint64,uint64)
//tealgo:wire call NoOp payTokenReward(address,uint64,uint64)void
//tealgo:wire call NoOp updateAlgodVer(string)void
//tealgo:wire call NoOp epochBalanceUpdate()void
//tealgo:wire call NoOp goOnline(pay,byte[],byte[],byte[],uint64,uint64,uint64)void
//tealgo:wire call NoOp goOffline()void
//tealgo:wire call NoOp linkToNFD(uint64,string)void
//tealgo:wire call NoOp proxiedSetTokenPayoutRatio((uint64,uint64,uint64))(uint64[24],uint64)
func Approve() bool {
	Assert(txn.OnCompletion == tx.ActionNoOp, "action")
	if txn.ApplicationID == 0 {
		Assert(txn.ApplicationArgs[0] == Selector("createApplication(uint64,uint64,uint64,uint64)void"), "create.selector")
		create()
		return true
	}
	switch txn.ApplicationArgs[0] {
	case Selector("gas()void"):
	case Selector("initStorage(pay)void"):
		initStorage()
	case Selector("addStake(pay,address)uint64"):
		Log(result + Itob(addStake()))
	case Selector("removeStake(address,uint64)void"):
		removeStake()
	case Selector("claimTokens()void"):
		claimTokens()
	case Selector("getStakerInfo(address)(address,uint64,uint64,uint64,uint64)"):
		Log(result + Encode(seat(find(person(), 200))))
	case Selector("payTokenReward(address,uint64,uint64)void"):
		payTokenReward()
	case Selector("updateAlgodVer(string)void"):
		text := payload(1)
		ownerOrManager()
		nodeVersion = text
	case Selector("epochBalanceUpdate()void"):
		epochBalanceUpdate()
	case Selector("goOnline(pay,byte[],byte[],byte[],uint64,uint64,uint64)void"):
		goOnline()
	case Selector("goOffline()void"):
		goOffline()
	case Selector("linkToNFD(uint64,string)void"):
		linkToNFD()
	case Selector("proxiedSetTokenPayoutRatio((uint64,uint64,uint64))(uint64[24],uint64)"):
		Log(result + proxiedSetTokenPayoutRatio())
	default:
		Trap()
	}
	return true
}

// Arguments. A number may be short, and the count in front of a text is not
// compared with its length.

func number(i uint64) uint64 { return Btoi(txn.ApplicationArgs[i]) }

func payload(i uint64) bytes { return txn.ApplicationArgs[i][2:] }

func person() address { return Decode[address](txn.ApplicationArgs[1]) }

// payment returns the position of the payment right before this call.
func payment() uint64 {
	at := txn.GroupIndex - 1
	Assert(Group(at).TypeEnum == tx.KindPayment, "payment")
	return at
}

// The registry.

// ask calls a method that takes the number of the validator.
func ask(method bytes) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: registry,
		ApplicationArgs: []bytes{method, Itob(validator)}, Fee: 0})
	return InnerField(0, LastLog)[4:]
}

func askConfig() bytes {
	return ask(Selector("getValidatorConfig(uint64)(uint64,address,address,uint64,uint8,address,uint64[4],uint64,uint64,uint64,uint32,uint32,address,uint64,uint64,uint8,uint64,uint64)"))
}

func askPoolApp(of, n uint64) uint64 {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: registry,
		ApplicationArgs: []bytes{Selector("getPoolAppId(uint64,uint64)uint64"), Itob(of), Itob(n)}, Fee: 0})
	return Btoi(InnerField(0, LastLog)[4:])
}

func ownerOrManager() {
	both := ask(Selector("getValidatorOwnerAndManager(uint64)(address,address)"))
	sender := AddressBytes(txn.Sender)
	Assert(sender == Extract(both, 0, 32) || sender == Extract(both, 32, 32), "owner or manager only")
}

func calledBy(id uint64) bool {
	who, _ := AppParamRaw(id, AppAddress)
	return AddressBytes(txn.Sender) == CellBytes(who)
}

func word(answer bytes, at uint64) uint64 { return ExtractUint64(answer, at) }

func half(answer bytes, at uint64) uint64 { return ExtractUint32(answer, at) }

func key() bytes {
	return Encode(PoolKey{Validator: validator, Pool: pool, App: app.ID})
}

// Inner transactions cost nothing here. The caller pays all fees.

func sendAlgo(to address, amount uint64, note bytes) {
	itxn.Submit(itxn.Payment{Amount: amount, Receiver: to, Note: note, Fee: 0})
}

// moreBudget creates an application that ends at once and deletes itself. The
// call adds 700 units for one more minimum fee. How often a scan needs it
// depends on the cost of this code, so the fee differs from the original.
func moreBudget() {
	itxn.Submit(itxn.ApplicationCall{Fee: 0, ApprovalProgram: "\x0a\x81\x01",
		ClearStateProgram: "\x0a\x81\x01", OnCompletion: tx.ActionDeleteApplication})
}

// The box of stakers.

func seat(i uint64) Staker { return Decode[Staker](BoxExtract("stakers", i*rowSize, rowSize)) }

func setSeat(i uint64, row Staker) { BoxReplace("stakers", i*rowSize, Encode(row)) }

// find returns the row of an account and keeps a reserve of units on the way.
func find(who address, reserve uint64) uint64 {
	for i := range seats {
		if global.OpcodeBudget < reserve {
			moreBudget()
		}
		if BoxExtract("stakers", i*rowSize, 32) == AddressBytes(who) {
			return i
		}
	}
	Trap()
}

// The bin.

func wide(n biguint) bytes { return Encode(Narrow[uint128](n)) }

// timesRest multiplies an amount by the rounds that are left in the bin.
func timesRest(amount uint64) biguint {
	return Big(amount) * Big(binStart+day-global.Round)
}

func startBin() { binStart = global.Round - global.Round%day }

// measureDay estimates the rounds of a day from the last ten blocks.
func measureDay() {
	first := txn.FirstValid
	rounds := usualDay
	if first >= 12 {
		if tenths := Block(first-1, BlkTimestamp) - Block(first-11, BlkTimestamp); tenths != 0 {
			rounds = 864_000 / tenths
		}
	}
	day = rounds
}

func closeBin() {
	rounds := day
	if global.Round < binStart+rounds {
		return
	}
	if global.OpcodeBudget < 300 {
		moreBudget()
	}
	if stake := BigBytes(stakeRounds) / Big(rounds); stake != Big(0) {
		// The return is in hundredths of a percent. Large pools follow it faster.
		apr := Big(rewards) * Big(1_000_000) / stake * Big(365) / Big(100)
		weight := 10
		if stake > Big(300_000_000_000) {
			weight = 90
		}
		if before := BigBytes(average); before != Big(0) {
			apr = before*Big(100-weight)/Big(100) + apr*Big(weight)/Big(100)
		}
		average = wide(apr)
	}
	measureDay()
	stakeRounds = wide(Big(staked) * Big(day))
	rewards = 0
	startBin()
}

// Methods.

func create() {
	least := number(4)
	n := number(3)
	of := number(2)
	by := number(1)
	if by == 0 { // the template that the registry copies
		Assert(of == 0, "validator of a template")
		Assert(n == 0, "pool of a template")
	} else {
		Assert(of != 0, "no validator")
		Assert(n != 0, "no pool")
	}
	Assert(least >= ticket, "staking pool must have minimum entry of 1 algo")
	registry = by
	validator = of
	pool = n
	stakers = 0
	staked = 0
	minimum = least
	lastPayout = global.Round
	epoch = 0
	measureDay()
	startBin()
	stakeRounds = ZeroBytes(16)
	rewards = 0
	average = ZeroBytes(16)
}

func initStorage() {
	at := payment()
	_, found := BoxLen("stakers")
	Assert(!found, "staking pool already initialized")
	token := word(askConfig(), configToken)
	holds := token != 0 && pool == 1
	// An account, the box with its name, and maybe an asset.
	cost := 100_000 + 2_500 + 400*(7+seats*rowSize)
	if holds {
		cost += 100_000
	}
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	Assert(Group(at).Amount == cost, ErrAmount)
	_ = BoxCreate("stakers", seats*rowSize)
	if holds {
		send.Asset(token, app.Address, 0, 0)
	}
}

// addStake returns the round from which the stake counts, 320 rounds from now.
func addStake() uint64 {
	staker := person()
	at := payment()
	_, found := BoxLen("stakers")
	Assert(found, "staking pool must be initialized first")
	Assert(calledBy(registry), "stake can only be added via the validator contract")
	Assert(staker != Zero(), "zero address")
	closeBin()
	Assert(Group(at).Sender == txn.Sender, "payment sender")
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	amount := Group(at).Amount
	since := global.Round + 320
	staked += amount
	stakeRounds = wide(BigBytes(stakeRounds) + timesRest(amount))
	free := seats
	for i := range seats {
		if global.OpcodeBudget < 300 {
			moreBudget()
		}
		row := seat(i)
		if row.Account == staker {
			row.Balance += amount
			row.Since = since
			setSeat(i, row)
			return since
		}
		if free == seats && row.Account == Zero() {
			free = i
		}
	}
	Assert(free < seats, "staking pool full")
	Assert(amount >= minimum, "must stake at least the minimum for this pool")
	setSeat(free, Staker{Account: staker, Balance: amount, Since: since})
	stakers++
	return since
}

// removeStake pays back an amount, or everything for zero, and all tokens. The
// owner and the manager may do it for a staker.
func removeStake() {
	amount := number(2)
	staker := person()
	if staker != txn.Sender {
		ownerOrManager()
	}
	closeBin()
	at := find(staker, 300)
	row := seat(at)
	if amount == 0 {
		amount = row.Balance
	}
	Assert(row.Balance >= amount, "Insufficient balance")
	row.Balance -= amount
	staked -= amount
	tokens := row.Tokens
	if tokens > 0 {
		payTokens(staker, tokens)
		row.Tokens = 0
	}
	Assert(row.Balance == 0 || row.Balance >= minimum, "cannot reduce balance below minimum allowed stake unless all is removed")
	sendAlgo(staker, amount, "unstaked")
	leaves := row.Balance == 0
	if leaves { // the round stays in the row
		stakers--
		row.Account = Zero()
		row.Rewarded = 0
	}
	setSeat(at, row)
	stakeRounds = wide(BigBytes(stakeRounds) - timesRest(amount))
	reportRemoved(staker, amount, tokens, leaves)
}

func claimTokens() {
	at := find(txn.Sender, 300)
	row := seat(at)
	tokens := row.Tokens
	if tokens == 0 {
		return
	}
	payTokens(txn.Sender, tokens)
	row.Tokens = 0
	setSeat(at, row)
	reportRemoved(txn.Sender, 0, tokens, false)
}

// payTokens pays from pool 1. For any other pool the registry makes pool 1 pay
// as soon as it hears of the removal.
func payTokens(staker address, tokens uint64) {
	if pool == 1 {
		send.Asset(word(askConfig(), configToken), staker, tokens, 0)
	}
}

func reportRemoved(staker address, amount, tokens uint64, leaves bool) {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: registry,
		ApplicationArgs: []bytes{Selector("stakeRemoved((uint64,uint64,uint64),address,uint64,uint64,bool)void"), key(),
			AddressBytes(staker), Itob(amount), Itob(tokens), Encode(leaves)}, Fee: 0})
}

func payTokenReward() {
	amount := number(3)
	token := number(2)
	to := person()
	Assert(calledBy(registry), "this can only be called via the validator contract")
	Assert(pool == 1, "must be pool 1 in order to be called to pay out token rewards")
	Assert(token != 0, "can only claim token rewards from validator that has them")
	send.Asset(token, to, amount, 0)
}

func proxiedSetTokenPayoutRatio() bytes {
	raw := txn.ApplicationArgs[1]
	Assert(len(raw) == 24, "pool key width")
	from := Decode[PoolKey](raw)
	Assert(validator == from.Validator, "caller must be part of same validator set!")
	Assert(pool == 1, "callee must be pool 1")
	Assert(from.Pool != 1, "caller must NOT be pool 1")
	Assert(askPoolApp(from.Validator, from.Pool) == from.App, "pool application")
	Assert(calledBy(from.App), "pool caller")
	return ask(Selector("setTokenPayoutRatio(uint64)(uint64[24],uint64)"))
}

func goOnline() {
	dilution := number(6)
	last := number(5)
	first := number(4)
	proof := payload(3)
	selection := payload(2)
	vote := payload(1)
	at := payment()
	ownerOrManager()
	// Only the first registration makes the account eligible for payouts.
	fee := 0
	if eligible, _ := AccountParam(app.Address, AcctIncentiveEligible); !eligible {
		fee = global.PayoutsGoOnlineFee
	}
	Assert(Group(at).Receiver == app.Address, ErrReceiver)
	Assert(Group(at).Amount == fee, ErrAmount)
	itxn.Submit(itxn.KeyRegistration{VotePK: vote, SelectionPK: selection, StateProofPK: proof, VoteFirst: first,
		VoteLast: last, VoteKeyDilution: dilution, Fee: fee})
}

// goOffline is also open to the registry, which moves pools between nodes.
func goOffline() {
	if !calledBy(registry) {
		ownerOrManager()
	}
	itxn.Submit(itxn.KeyRegistration{Fee: 0})
}

func linkToNFD() {
	name := payload(2)
	id := number(1)
	ownerOrManager()
	itxn.Submit(itxn.ApplicationCall{ApplicationID: nfdRegistry,
		ApplicationArgs: []bytes{"verify_nfd_addr", name, Itob(id), AddressBytes(app.Address)},
		Applications:    []uint64{id}, Fee: 0})
}

// epochBalanceUpdate splits what the account has earned since the last epoch.
// Anyone may call it once in each epoch.
func epochBalanceUpdate() {
	config := askConfig()
	length := half(config, configEpochRounds)
	begin := global.Round - global.Round%length
	last := lastPayout
	Assert(last-last%length != begin, "can't call epochBalanceUpdate in same epoch as prior call")
	closeBin()
	lastPayout = global.Round
	epoch++

	token := word(config, configToken)
	holder := app.Address
	ratio := ""
	if token != 0 {
		if pool == 1 {
			ratio = ask(Selector("setTokenPayoutRatio(uint64)(uint64[24],uint64)"))
		} else {
			one := askPoolApp(validator, 1)
			holder, _ = AppParam(one, AppAddress)
			ratio = askRatio(one)
		}
	}
	state := ask(Selector("getValidatorState(uint64)(uint16,uint64,uint64,uint64)"))
	heldBack := word(state, stateHeldBack)
	reward := Balance(app.Address) - staked - MinBalance(app.Address)
	limit := MulDiv(OnlineStake(), 100, 1000)

	tokens := 0
	if token != 0 {
		held, _ := Holding(holder, token, AssetBalance)
		free := held - heldBack
		if payout := word(config, configTokensPerPayout); free >= payout {
			tokens = MulDiv(payout, ExtractUint64(ratio, (pool-1)*8), 1_000_000)
		}
	}
	if tokens == 0 && reward < 1_000_000 {
		Log("!token&&!noalgo to pay")
		return
	}

	commission := 0
	excess := 0
	total := word(state, stateStaked)
	if total > limit {
		// A validator above the limit earns nothing. Its stakers get less, and
		// never more than below the limit. The fee sink takes the rest.
		usual := MulDiv(reward, half(config, configCommission), 1_000_000)
		less := min(MulDiv(reward, limit, total), reward-usual)
		excess = reward - less
		sendAlgo(Block(txn.FirstValid-1, BlkFeeSink), excess, "pool saturated, excess to fee sink")
		reward = less
	} else {
		commission = MulDiv(reward, half(config, configCommission), 1_000_000)
		reward -= commission
		if commission > 0 {
			payValidator(config, commission)
		}
	}

	added := 0
	reserved := 0
	if reward != 0 || tokens != 0 {
		added, reserved = distribute(reward, tokens, begin, length)
	}
	staked += added
	stakeRounds = wide(BigBytes(stakeRounds) + timesRest(added))
	rewards += added

	itxn.Submit(itxn.ApplicationCall{ApplicationID: registry,
		ApplicationArgs: []bytes{Selector("stakeUpdatedViaRewards((uint64,uint64,uint64),uint64,uint64,uint64,uint64)void"),
			key(), Itob(added), Itob(reserved), Itob(commission), Itob(excess)}, Fee: 0})
}

// askRatio lets pool 1 ask the registry, which answers no other pool.
func askRatio(one uint64) bytes {
	itxn.Submit(itxn.ApplicationCall{ApplicationID: one,
		ApplicationArgs: []bytes{Selector("proxiedSetTokenPayoutRatio((uint64,uint64,uint64))(uint64[24],uint64)"),
			key()}, Fee: 0})
	return InnerField(0, LastLog)[4:]
}

// payValidator pays the commission. The manager gets the first 2.1 algo of it
// when it runs out of money for these calls.
func payValidator(config bytes, commission uint64) {
	manager := AsAddress(Extract(config, configManager, 32))
	payee := AsAddress(Extract(config, configPayee, 32))
	refill := 0
	if manager != payee && Balance(manager)-MinBalance(manager) < 2_100_000 {
		refill = min(commission, 2_100_000)
		sendAlgo(manager, refill, "validator reward to manager for funding epoch updates")
	}
	if commission > refill {
		sendAlgo(payee, commission-refill, "validator reward")
	}
}

// partOf returns balance * reward * thousandths / (all stake * 1000).
func partOf(balance, reward, thousandths uint64) uint64 {
	high, low := MulWide(balance, reward)
	carry, least := MulWide(low, thousandths)
	top := high*thousandths + carry
	stakeHigh, stakeLow := MulWide(staked, 1000)
	over, share, _, _ := DivModWide(top, least, stakeHigh, stakeLow)
	Assert(over == 0, "share")
	return share
}

// distribute adds the rewards to the rows. Those who came during the epoch get
// a share for their time. The others divide what is left by their stake. It
// returns the added stake and the tokens given out.
func distribute(reward, tokens, begin, length uint64) (added, reserved uint64) {
	late := 0 // stake that came during the epoch
	restReward := reward
	restTokens := tokens
	for i := range seats {
		if global.OpcodeBudget < 400 {
			moreBudget()
		}
		if row := seat(i); row.Account != Zero() {
			if row.Since >= begin {
				late += row.Balance
			} else if begin-row.Since < length {
				late += row.Balance
				thousandths := (begin - row.Since) * 1000 / length
				if restTokens > 0 {
					got := partOf(row.Balance, tokens, thousandths)
					restTokens -= got
					row.Tokens += got
					reserved += got
				}
				share := partOf(row.Balance, reward, thousandths)
				restReward -= share
				row.Balance += share
				row.Rewarded += share
				added += share
				setSeat(i, row)
			}
		}
	}
	if full := staked - late; full > 0 {
		for i := range seats {
			if global.OpcodeBudget < 200 {
				moreBudget()
			}
			row := seat(i)
			if row.Account != Zero() && row.Since < begin && begin-row.Since >= length {
				if restTokens > 0 {
					got := MulDiv(row.Balance, restTokens, full)
					row.Tokens += got
					reserved += got
				}
				if restReward > 0 {
					share := MulDiv(row.Balance, restReward, full)
					row.Balance += share
					row.Rewarded += share
					added += share
				}
				setSeat(i, row)
			}
		}
	}
	return added, reserved
}

//tealgo:clear version-only
func Clear() {}
