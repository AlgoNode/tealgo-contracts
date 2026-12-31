# SPDX-License-Identifier: BUSL-1.1
# Derived from the Tinyman Order Protocol Contracts, (c) 2025 TM Distributed
# Development Ltd.
# Licensor: TM Distributed Development Ltd. License: Business Source License
# 1.1, see the file LICENSE beside this one. Non-production use only. On
# 2027-06-01 it changes to the GNU General Public License v2.0 or later.
# Source: contracts, github.com/tinymanorg/tinyman-order-protocol at
# 0963647486bb05b77f371decddf6397a823e74e7.
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the ports of the Tinyman order protocol and
# broken copies of them.
for name in registry order; do
  build "tinyman$name" "BUSL-1.1/tinyman-order/$name.go"
  older "tinyman$name" "BUSL-1.1/tinyman-order/$name.go"
done

port=BUSL-1.1/tinyman-order/registry test=TestM1TinymanRegistry values=()
mutant mutant-tinyregistry-deposit 'before.Amount >= 100_000' 'before.Amount > 100_000'
mutant mutant-tinyregistry-past 'version >= latestVersion.GetOr(0)' 'version > latestVersion.GetOr(0)'
mutant mutant-tinyregistry-old 'version >= 4' 'version >= 5'
mutant mutant-tinyregistry-again 'Assert(isEndorsed.GetOr(user, 0) == 0, ErrEndorsed)' ''
mutant mutant-tinyregistry-sender 'Assert(creation.Sender == user, ErrSender)' ''
mutant mutant-tinyregistry-proposed $'\tproposedManager = ""\n' ''
mutant mutant-tinyregistry-pages 'range Group(at).NumApprovalProgramPages' 'range 1'
mutant mutant-tinyregistry-rest 'Balance(app.Address) - MinBalance(app.Address)' 'Balance(app.Address) - 100_000'
mutant mutant-tinyregistry-post 'Assert(next.ApplicationArgs[0] == "post_update", ErrPostUpdate)' ''
mutant mutant-tinyregistry-event '"\x8f\x78\x7e\x17"' '"\x8f\x78\x7e\x18"'
mutant mutant-tinyregistry-order \
  $'user := who(1)\n\t\tonlyManager()\n\t\tAssert(isEndorsed.GetOr(user, 0) != 0, ErrNotEndorsed)' \
  $'user := who(1)\n\t\tAssert(isEndorsed.GetOr(user, 0) != 0, ErrNotEndorsed)\n\t\tonlyManager()'

port=BUSL-1.1/tinyman-order/order test=TestM1TinymanOrder
mutant mutant-tinyorder-expired 'global.LatestTimestamp <= order.ExpirationTimestamp' 'global.LatestTimestamp < order.ExpirationTimestamp'
mutant mutant-tinyorder-early 'global.LatestTimestamp >= order.LastFillTimestamp+order.Interval' 'global.LatestTimestamp > order.LastFillTimestamp+order.Interval'
mutant mutant-tinyorder-least 'received >= order.MinTargetAmount' 'received > order.MinTargetAmount'
mutant mutant-tinyorder-most 'received <= order.MaxTargetAmount' 'received < order.MaxTargetAmount'
mutant mutant-tinyorder-round 'rate := Big(targetAmount) * Big(maxUint64) / Big(amount)
	return Narrow[uint64](Big(fill) * rate / Big(maxUint64))' 'return Narrow[uint64](Big(fill) * Big(targetAmount) / Big(amount))'
mutant mutant-tinyorder-fee 'Assert(fee != 0, ErrFee)' ''
mutant mutant-tinyorder-power 'power > registered' 'power >= registered'
mutant mutant-tinyorder-mutex $'\texecuteTriggerMutex = 0\n' ''
mutant mutant-tinyorder-nested 'Assert(executeTriggerMutex.GetOr(0) == 0, ErrMutex)' ''
mutant mutant-tinyorder-distance 'Assert(distance >= 2, ErrDistance)' ''
mutant mutant-tinyorder-pair 'Assert(Group(at).ApplicationArgs[2] == Itob(fill), ErrPair)' ''
mutant mutant-tinyorder-sender 'Assert(Group(at).Sender == txn.Sender, ErrPair)' ''
mutant mutant-tinyorder-whole 'Assert(fill == left, ErrWhole)' 'Assert(fill <= left, ErrWhole)'
mutant mutant-tinyorder-collect $'if order.RemainingRecurrences == 0 {\n\t\t\tdelete(recurrings, id)\n\t\t}' ''
mutant mutant-tinyorder-kind 'return // the original' 'panic(ErrMethod) // the original'
mutant mutant-tinyorder-waits 'order.RemainingRecurrences == 0 && canReceive' 'order.RemainingRecurrences == 0 && (canReceive || true)'
mutant mutant-tinyorder-caller 'Assert(app.CallerID == 0, ErrCaller)' ''
mutant mutant-tinyorder-first 'Assert(txn.GroupIndex == 0, ErrFirst)' ''
mutant mutant-tinyorder-minute 'Assert(interval%ledger.Minute == 0, ErrInterval)' ''
mutant mutant-tinyorder-route 'Assert(part(route, 0) == order.AssetID, ErrRoute)' ''
mutant mutant-tinyorder-version 'thisVersion > version, ErrVersion' 'thisVersion >= version, ErrVersion'
mutant mutant-tinyorder-writes $'triggers.Part(id).AssetID = token\n\ttriggers.Part(id).Amount = amount' $'triggers.Part(id).Amount = amount\n\ttriggers.Part(id).AssetID = token'
mutant mutant-tinyorder-order $'Assert(token != target, ErrSame)\n\tAssert(times > 0, ErrTimes)' $'Assert(times > 0, ErrTimes)\n\tAssert(token != target, ErrSame)'
