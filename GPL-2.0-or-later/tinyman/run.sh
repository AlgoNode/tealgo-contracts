# SPDX-License-Identifier: GPL-2.0-or-later
# Quotes contracts of Tinyman, (c) TM Distributed Development Ltd.
# License: GPL-2.0-or-later since the change dates of their Business Source
# Licenses, see LICENSE-GPL-2.0 and the notice of each port.
#
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: broken copies of the ports of the Tinyman contracts. They quote
# the ports, so the terms of those files apply.
each GPL-2.0-or-later/tinyman/{talgo,talgostaking,tinymanamm,tinymanrewards,tinymanrouter,tinymanvault,tinymanvoting}.go
port=GPL-2.0-or-later/tinyman/tinymanvault test=TestM1TinymanVault values=()
mutant mutant-tinyvault-least 'amount >= minLockAmount, ErrAmount' 'amount > minLockAmount, ErrAmount'
mutant mutant-tinyvault-soon 'lockEndTime >= now+4*ledger.Week' 'lockEndTime > now+4*ledger.Week'
mutant mutant-tinyvault-longest 'lockEndTime <= now+maxLockTime, ErrLong)

	_ =' 'lockEndTime < now+maxLockTime, ErrLong)

	_ ='
mutant mutant-tinyvault-index 'Assert(index < state.PowerCount, ErrIndex)' ''
mutant mutant-tinyvault-late 'timestamp < accountPower(user, index+1).Timestamp' 'timestamp <= accountPower(user, index+1).Timestamp'
mutant mutant-tinyvault-week 'Assert(power.Timestamp/ledger.Week == now/ledger.Week, ErrOtherWeek)' ''
mutant mutant-tinyvault-weeks 'next+9*ledger.Week' 'next+8*ledger.Week'
mutant mutant-tinyvault-expiry 'fall := biasOf(slope, time)
		if fall > bias {' 'fall := biasOf(slope, time)
		if fall >= bias {'
mutant mutant-tinyvault-triangle 'Big(twoToThe64) / (slope * Big(2))' 'Big(twoToThe64) / slope'
mutant mutant-tinyvault-rounding 'Big(oldBias) * Big(oldBias) * Big(twoToThe64) / (slope * Big(2))' 'Big(oldBias) * Big(oldBias) / Big(2) * Big(twoToThe64) / slope'
mutant mutant-tinyvault-slopes 'removeSlopeChange(current, slope)
' ''
mutant mutant-tinyvault-withdrawn 'state.LockEndTime < global.LatestTimestamp, ErrNotExpired' 'state.LockEndTime <= global.LatestTimestamp, ErrNotExpired'
mutant mutant-tinyvault-receiver 'Assert(transfer.AssetReceiver == app.Address, ErrReceiver)' ''
mutant mutant-tinyvault-kept 'state.PowerCount > deleted' 'state.PowerCount >= deleted'
mutant mutant-tinyvault-deposit '	deposit += deleteBox(AddressBytes(user))
' '	_ = deleteBox(AddressBytes(user))
'
mutant mutant-tinyvault-sender 'Assert(transfer.Sender == txn.Sender, ErrSender)' ''
# Only what is refused first differs.
mutant mutant-tinyvault-order 'Assert(lockEndTime%ledger.Week == 0, ErrWeek)
	Assert(lockEndTime >= now+4*ledger.Week, ErrShort)' 'Assert(lockEndTime >= now+4*ledger.Week, ErrShort)
	Assert(lockEndTime%ledger.Week == 0, ErrWeek)'
# Only the cost of a call differs, which a group with calls to spare can pay.
mutant mutant-tinyvault-dear '	last := totalPower(totalPowerCount - 1)
' '	last := totalPower(totalPowerCount - 1)
	for range 20 {
		Assert(Itob(last.Timestamp) != "", "never")
	}
'

port=GPL-2.0-or-later/tinyman/tinymanvoting test=TestM1TinymanVoting
mutant mutant-tinyvoting-threshold 'power >= proposalThreshold' 'power > proposalThreshold'
mutant mutant-tinyvoting-share 'Big(power)*Big(100) >= Big(total)*Big(proposalThresholdNumerator)' 'power >= total/100*proposalThresholdNumerator'
mutant mutant-tinyvoting-midnight 'global.LatestTimestamp/ledger.Day*ledger.Day + ledger.Day + votingDelay*ledger.Day' 'global.LatestTimestamp/ledger.Day*ledger.Day + votingDelay*ledger.Day'
mutant mutant-tinyvoting-approval 'if approvalRequirement == 0 {' 'if approvalRequirement <= 1 {'
mutant mutant-tinyvoting-twice 'Assert(!attendance.Part(sheet)[place], ErrVoted)' ''
mutant mutant-tinyvoting-sheet 'Box: index / votesInBox' 'Box: index / (votesInBox + 1)'
mutant mutant-tinyvoting-first 'proposal.VotingStartTimestamp <= now' 'proposal.VotingStartTimestamp < now'
mutant mutant-tinyvoting-last 'now < proposal.VotingEndTimestamp, ErrOver' 'now <= proposal.VotingEndTimestamp, ErrOver'
mutant mutant-tinyvoting-quorum 'proposal.ForVotingPower+proposal.AbstainVotingPower {' 'proposal.ForVotingPower {'
mutant mutant-tinyvoting-tie 'proposal.ForVotingPower > proposal.AgainstVotingPower' 'proposal.ForVotingPower >= proposal.AgainstVotingPower'
mutant mutant-tinyvoting-executor 'Assert(proposal.Executor == txn.Sender, ErrExecutor)' ''
mutant mutant-tinyvoting-cancel ' || proposal.VotingEndTimestamp == 0, ErrOver' ', ErrOver'
mutant mutant-tinyvoting-moment 'votingPowerAt(user, proposal.CreationTimestamp' 'votingPowerAt(user, proposal.VotingStartTimestamp'
mutant mutant-tinyvoting-state 'case p.IsQuorumReached == No, p.ForVotingPower <= p.AgainstVotingPower:' 'case p.IsQuorumReached == No:'
mutant mutant-tinyvoting-percent 'numerator <= 100' 'numerator < 100'
mutant mutant-tinyvoting-order 'next := who(1)
		onlyManager()' 'onlyManager()
		next := who(1)'

port=GPL-2.0-or-later/tinyman/tinymanrewards test=TestM1TinymanRewards
mutant mutant-tinyrewards-over 'end <= global.LatestTimestamp' 'end < global.LatestTimestamp'
mutant mutant-tinyrewards-late 'entry.Timestamp <= timestamp' 'entry.Timestamp < timestamp'
mutant mutant-tinyrewards-next 'Assert(timestamp < history' 'Assert(timestamp <= history'
mutant mutant-tinyrewards-twice 'Assert(!claims.Part(sheet)[period%claimsInBox], ErrClaimed)' ''
mutant mutant-tinyrewards-sheet 'Box: period / claimsInBox' 'Box: period / 8192'
mutant mutant-tinyrewards-share 'Big(period.TotalRewardAmount) * Big(delta) / Big(period.TotalCumulativePowerDelta)' 'Big(period.TotalRewardAmount) / Big(period.TotalCumulativePowerDelta) * Big(delta)'
mutant mutant-tinyrewards-indexes 'Extract(powerIndexes, (i+1)*8, 8))' 'Extract(powerIndexes, i*8, 8))'
mutant mutant-tinyrewards-none 'Assert(count != 0, ErrNoPeriods)' ''
mutant mutant-tinyrewards-manager 'txn.Sender == rewardsManager' 'txn.Sender == rewardsManager || txn.Sender == manager'
mutant mutant-tinyrewards-fee 'Amount: amount, Asset: tinyAssetID, Fee: 0' 'Amount: amount, Asset: tinyAssetID, Fee: itxn.DefaultFee()'
mutant mutant-tinyrewards-length 'Itob(count)[6:8] + amounts' 'Itob(count+1)[6:8] + amounts'
mutant mutant-tinyrewards-order 'delta := totalPowerDelta(start, end, powerIndex1, powerIndex2)
	amount := rewardAmount(start, rewardIndex)' 'amount := rewardAmount(start, rewardIndex)
	delta := totalPowerDelta(start, end, powerIndex1, powerIndex2)'
values=()

port=GPL-2.0-or-later/tinyman/talgo test=TestM1Talgo values=()
mutant mutant-talgo-full '<= maxAccountBalance.GetOr(0), ErrFull' '< maxAccountBalance.GetOr(0), ErrFull'
mutant mutant-talgo-rate $'\tupdateRewardsAndRate(algo, 0)' $'\tupdateRewardsAndRate(0, 0)'
mutant mutant-talgo-burned 'updateRewardsAndRate(0, talgo)' 'updateRewardsAndRate(0, 0)'
mutant mutant-talgo-asset 'Assert(Group(before).XferAsset == talgoAssetID.GetOr(0), ErrAsset)' ''
mutant mutant-talgo-reserved 'held - talgoDelta - reserved' 'held - talgoDelta'
mutant mutant-talgo-round 'MulDiv(talgo, rate, rateScaler)' '(MulDiv(talgo, rate-1, rateScaler) + 1)'
mutant mutant-talgo-part 'MulDiv(balance-protocol, rateScaler, minted)' 'MulDiv(balance, rateScaler, minted)'
mutant mutant-talgo-richest 'b := account2.Must(), Balance(account2); b > most' 'b := account2.Must(), Balance(account2); b >= most'
mutant mutant-talgo-last 'Balance(a) > most' 'false'
mutant mutant-talgo-keys 'Assert(Group(after).RekeyTo == app.Address, ErrKeys)' ''
mutant mutant-talgo-paid 'Assert(Group(before).Amount == fee, ErrPaid)' 'Assert(Group(before).Amount >= fee, ErrPaid)'
mutant mutant-talgo-node 'Assert(node < 5, ErrIndex)
		GPut' 'Assert(node < 6, ErrIndex)
		GPut'
mutant mutant-talgo-percent 'percent <= 100' 'percent < 100'
mutant mutant-talgo-left 'claim_protocol_rewards{Left: 0}' 'claim_protocol_rewards{Left: 1}'
mutant mutant-talgo-proposed $'\t\tproposedManager = ""\n' ''
mutant mutant-talgo-sender 'account3.GetOr(txn.Sender)' 'account3'
mutant mutant-talgo-order $'talgoAssetID = token\n\n\tmintedTalgo = 0' $'mintedTalgo = 0\n\ttalgoAssetID = token'

port=GPL-2.0-or-later/tinyman/talgostaking test=TestM1TalgoStaking
mutant mutant-talgostaking-end 'timestamp <= currentRewardRateEnd.GetOr(0), ErrEnded' 'timestamp < currentRewardRateEnd.GetOr(0), ErrEnded'
mutant mutant-talgostaking-change 'global.LatestTimestamp <= end' 'global.LatestTimestamp < end'
mutant mutant-talgostaking-until 'updateState(end)' 'updateState(global.LatestTimestamp)'
mutant mutant-talgostaking-future 'Assert(end > now, ErrEnd)' 'Assert(end >= now, ErrEnd)'
mutant mutant-talgostaking-highest 'perTime <= maxRate' 'perTime < maxRate'
mutant mutant-talgostaking-free 'if last := currentRewardRateEnd; now < last {' 'if last := currentRewardRateEnd; now+1 < last {'
mutant mutant-talgostaking-balance 'held >= needed' 'held > needed'
mutant mutant-talgostaking-unit 'perTime*perUnit/staked*(timestamp-last)' 'MulDiv(perTime*(timestamp-last), perUnit, staked)'
mutant mutant-talgostaking-power 'power >= tinyPowerThreshold' 'power > tinyPowerThreshold'
mutant mutant-talgostaking-first 'if staked == 0 {
		needsPower(user)' 'if staked == 0 {'
mutant mutant-talgostaking-count '		totalStakerCount -= 1
' ''
mutant mutant-talgostaking-nothing 'if amount != 0 {
		needsPower(user)' 'needsPower(user)
	if amount != 0 {'
mutant mutant-talgostaking-type 'Assert(Group(before).TypeEnum == tx.KindAssetTransfer, ErrType)' ''
mutant mutant-talgostaking-frozen 'DefaultFrozen: true, ' ''
mutant mutant-talgostaking-log '	logUser(user)
	Emit(claim_rewards' '	Emit(claim_rewards'
mutant mutant-talgostaking-order 'Assert(amount != 0, ErrAmount)
	now := global.LatestTimestamp
	Assert(end > now, ErrEnd)' 'now := global.LatestTimestamp
	Assert(end > now, ErrEnd)
	Assert(amount != 0, ErrAmount)'
port=GPL-2.0-or-later/tinyman/tinymanamm test=TestM1TinymanAMM
mutant mutant-tinyamm-order 'token1 > token2, ErrOrder' 'token1 >= token2, ErrOrder'
mutant mutant-tinyamm-total 'total >= assetMinTotal' 'total > assetMinTotal'
mutant mutant-tinyamm-rekey 'Assert(Group(this).RekeyTo == app.Address, ErrRekey)' ''
mutant mutant-tinyamm-reserved '			amount -= reservedAlgo
' '			amount -= reservedAlgo - 1
'
mutant mutant-tinyamm-fees 'balance(pool, first) - (asset1Reserves[pool] + asset1ProtocolFees[pool])' 'balance(pool, first) - asset1Reserves[pool]'
mutant mutant-tinyamm-share 'share <= 100, ErrShare' 'share < 100, ErrShare'
mutant mutant-tinyamm-ratio 'ratio >= 3, ErrRatio' 'ratio > 3, ErrRatio'
mutant mutant-tinyamm-lock '	Assert((lock[pool] != 0) == (txn.ApplicationArgs[0] == verifyFlashSwapName), ErrLocked)
' ''
mutant mutant-tinyamm-least 'out >= least, ErrMinimum)
	case "fixed-output"' 'out > least, ErrMinimum)
	case "fixed-output"'
mutant mutant-tinyamm-input 'amount >= swapped+total, ErrInput' 'amount > swapped+total, ErrInput'
mutant mutant-tinyamm-rounding 'MulDiv(supplyIn, supplyOut, supplyIn+amount) + 1)' 'MulDiv(supplyIn, supplyOut, supplyIn+amount))'
mutant mutant-tinyamm-near 'distance > 2, ErrDistance' 'distance > 1, ErrDistance'
mutant mutant-tinyamm-loan 'amount1 <= asset1Reserves[pool], ErrReserves' 'amount1 < asset1Reserves[pool], ErrReserves'
mutant mutant-tinyamm-other 'Assert(Group(other).ApplicationArgs[1] == txn.ApplicationArgs[1], ErrOtherCall)' ''
mutant mutant-tinyamm-action 'Assert(Group(other).OnCompletion == tx.ActionNoOp, ErrAction)' ''
mutant mutant-tinyamm-sender '	Assert(Group(loan).Sender == txn.Sender, ErrSender)
	amount1' '	Assert(Group(loan).Sender != txn.Sender, ErrSender)
	amount1'
mutant mutant-tinyamm-repaid 'Assert(Group(at).AssetAmount >= least, ErrInput)' 'Assert(Group(at).AssetAmount > least, ErrInput)'
mutant mutant-tinyamm-flash 'wide(new1-poolers1)*wide(new2-poolers2), ErrInvariant' 'wide(new1)*wide(new2), ErrInvariant'
mutant mutant-tinyamm-locked 'issued > lockedPoolTokens, ErrMinimum' 'issued >= lockedPoolTokens, ErrMinimum'
mutant mutant-tinyamm-larger 'swapped <= amount2-part2' 'swapped < amount2-part2'
mutant mutant-tinyamm-half 'wide(reserves) * wide(2)' 'wide(reserves)'
mutant mutant-tinyamm-last 'removed+lockedPoolTokens != had' 'removed != had'
mutant mutant-tinyamm-price 'if issuedPoolTokens[pool] != 0 && seconds != 0 {' 'if issuedPoolTokens[pool] != 0 && seconds > 1 {'
mutant mutant-tinyamm-single 'at1 = txn.GroupIndex - 2
	case "single"' 'at1 = before
	case "single"'
port=GPL-2.0-or-later/tinyman/tinymanrouter test=TestM1TinymanRouter
mutant mutant-tinyrouter-app 'Assert(amm == txn.Applications[1], ErrAMM)' ''
mutant mutant-tinyrouter-output '	mustHold(output)
' ''
mutant mutant-tinyrouter-sender 'Assert(Group(before).Sender == txn.Sender, ErrSender)' ''
mutant mutant-tinyrouter-receiver 'Assert(Group(before).AssetReceiver == app.Address, ErrReceiver)' ''
mutant mutant-tinyrouter-input 'Assert(token == Group(before).XferAsset, ErrInput)' ''
mutant mutant-tinyrouter-least 'out >= least, ErrMinimum' 'out > least, ErrMinimum'
mutant mutant-tinyrouter-one 'amount, 1)' 'amount, 0)'
mutant mutant-tinyrouter-got 'Assert(got == wanted, ErrOutput)' 'Assert(got >= wanted, ErrOutput)'
mutant mutant-tinyrouter-change 'Assert(change == 0, ErrChange)
		got' 'got'
mutant mutant-tinyrouter-rest 'transfer(input, amount-required, txn.Sender)' 'transfer(input, amount-required, app.Address)'
mutant mutant-tinyrouter-rounding 'out-wanted) + 1 - in' 'out-wanted) - in'
mutant mutant-tinyrouter-pool 'Assert(token == first, ErrOtherAssets)' '_ = first'
mutant mutant-tinyrouter-first 'Assert(txn.GroupIndex == 0, ErrFirst)' ''
mutant mutant-tinyrouter-nothing 'if amount := balance(token); amount != 0 {' 'if amount := balance(token); amount > 1 {'
mutant mutant-tinyrouter-note 'InnerSet(Note, txn.Note)' ''
mutant mutant-tinyrouter-log 'OutputAsset: output, InputAmount: required' 'OutputAsset: output, InputAmount: amount'
