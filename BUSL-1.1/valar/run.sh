# SPDX-License-Identifier: BUSL-1.1
# Derived from the Valar Smart Contracts, (c) 2025 Valar Solutions GmbH.
# Licensor: Valar Solutions GmbH. License: Business Source License 1.1, see
# the file LICENSE beside this one. Non-production use only. On 2029-01-15 at
# the latest it changes to the GNU General Public License v2.0 or later.
# Source: projects/valar-smart-contracts/smart_contracts, github.com/ValarStaking/valar
# at a5331f52a0d7029f13f5c83abb9c32f1bb08f720.
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the Valar ports and broken copies of them.
# The parents need the clear program of their child. The original one compares
# them with the deployed programs, that of the port builds the whole chain.
original=0x0b810143
build delegator BUSL-1.1/valar/delegator.go
older delegator BUSL-1.1/valar/delegator.go
for name in validatorad noticeboard; do
  build "$name" "BUSL-1.1/valar/$name.go" -D CLEAR=$original
  older "$name" "BUSL-1.1/valar/$name.go" -D CLEAR=$original
  build "$name-chain" "BUSL-1.1/valar/$name.go" -D CLEAR=0x0e810143
  older "$name-chain" "BUSL-1.1/valar/$name.go" -D CLEAR=0x0d810143
done

port=BUSL-1.1/valar/delegator test=TestM1ValarDelegator values=()
mutant mutant-valar-rate 'return each * (until - since) / 1000' 'return each * ((until - since) / 1000)'
mutant mutant-valar-late 'Assert(global.Round <= roundStart+term(roundsSetup), "submitted too late")' 'Assert(global.Round < roundStart+term(roundsSetup), "submitted too late")'
mutant mutant-valar-refund 'held >= amount {' 'held > 0 {'
mutant mutant-valar-frozen $'\treturn !frozen' $'\t_ = frozen\n\treturn joined'
mutant mutant-valar-breaches 'if limit(breachesMax) <= count {' 'if limit(breachesMax) < count {'
mutant mutant-valar-split 'validator := amount - platform' 'validator := amount - amount*term(commission)/1_000_000'
mutant mutant-valar-order \
  $'"first round")\n\tAssert(ExtractUint64(info, 8) == roundEnd, "last round")' \
  $'"last round")\n\tAssert(ExtractUint64(info, 8) == roundEnd, "first round")'
mutant mutant-valar-schema $'\tlastReport = 0\n' ''
port=BUSL-1.1/valar/validatorad test=TestM1ValarAd values=(-D "CLEAR=$original")
mutant mutant-valar-least 'each := max(' 'each := min('
mutant mutant-valar-stake 'stake/1_000_000' '(stake+999_999)/1_000_000'
mutant mutant-valar-seat 'for i := range seats {' 'for i := range seats - 1 {'
mutant mutant-valar-ends 'number(times, roundLast) >= global.Round+rounds' 'number(times, roundLast) > global.Round+rounds'
mutant mutant-valar-partner 'number(commissions, 0), first' 'number(commissions, 8), first'
mutant mutant-valar-limit 'if GetBit(got, 0) == 1 {' 'if Extract(got, 0, 1) != "\x00" {'
mutant mutant-valar-seats 'active <= mostActive' 'active < mostActive'
mutant mutant-valar-total $'earned += number(paidOut, 0)\n' $'earned += number(paidOut, 0) + number(paidOut, 8)\n'
port=BUSL-1.1/valar/noticeboard test=TestM1ValarNoticeboard
mutant mutant-valar-count 'setUser(who, userCount, Itob(number(box(who), userCount)-1))' ''
mutant mutant-valar-list $'\t\tsetUser(last, userAfter, next)\n\t\tsetUser(next, userBefore, last)' $'\t\tsetUser(last, userAfter, next)'
mutant mutant-valar-taken 'Assert(Btoi(entry(who, at)) == 0, "place taken")' ''
mutant mutant-valar-piece 'length := min(size-i*1024, 1024)' 'length := min(size, 1024)'
mutant mutant-valar-note 'if Balance(who) >= global.MinBalance {' 'if Balance(who) >= 0 {'
mutant mutant-valar-stranger 'Assert(entry(who, at) == Itob(id), "application of another user")' ''
mutant mutant-valar-commission 'number(prices, commissionLeast) <= commission' 'number(prices, commissionLeast) < commission'
mutant mutant-valar-role 'belongs(owner, ad, place, validator)' 'belongs(owner, ad, place, Extract(box(owner), 0, 4))'
values=()
# These tests need the most memory, so the runner keeps them apart.
large='^TestM1Valar'
