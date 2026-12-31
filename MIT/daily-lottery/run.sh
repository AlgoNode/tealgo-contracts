# SPDX-License-Identifier: MIT
# Quotes the Algorand Daily Lottery, Copyright (c) 2026 Algorand Daily Lottery.
# License: MIT, see the file LICENSE.
#
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the ports of the Algorand Daily Lottery and
# its Spin & Win, and broken copies of them.
for name in lottery spinwin; do
  build "daily$name" "MIT/daily-lottery/$name.go"
  older "daily$name" "MIT/daily-lottery/$name.go"
done

port=MIT/daily-lottery/lottery test=TestM1DailyLottery values=()
mutant mutant-dailylottery-seconds 'global.LatestTimestamp < cycleEnd' 'global.LatestTimestamp <= cycleEnd'
mutant mutant-dailylottery-offset 'commitmentOffset = 8' 'commitmentOffset = 9'
mutant mutant-dailylottery-wait 'global.Round >= round+revealWait' 'global.Round > round+revealWait'
mutant mutant-dailylottery-sender 'Assert(paid.Sender == txn.Sender, ErrSender)' ''
mutant mutant-dailylottery-multiple 'Assert(paid.Amount == count*entryPrice, ErrAmount)' ''
mutant mutant-dailylottery-cycle \
  $'if lastCycle.GetOr(txn.Sender, 0) == cycle {\n\t\tcurrent, first = entriesCurrent+count, entryStart\n\t}' \
  $'current, first = entriesCurrent+count, entryStart'
mutant mutant-dailylottery-last 'Itob(start+count-1)' 'Itob(start+count)'
mutant mutant-dailylottery-rollover 'rolloverPool = share(shareRollover)' 'rolloverPool = pot'
mutant mutant-dailylottery-prefix 'InnerField(0, LastLog)[6:]' 'DecodeLog[bytes](InnerField(0, LastLog))'
mutant mutant-dailylottery-seed 'Assert(len(seed) == 32, ErrSeed)' ''
mutant mutant-dailylottery-bit 'bit := index ^ 7' 'bit := index'
mutant mutant-dailylottery-claimed 'Assert(GetBit(claims, bit) == 0, ErrClaimed)' ''
mutant mutant-dailylottery-registered 'Assert(!exists, ErrRegistered)' '_ = exists'
mutant mutant-dailylottery-order \
  $'Assert(totalEntries > 0, ErrNoEntries)\n\tAssert(isPaused == 0, ErrPaused)' \
  $'Assert(isPaused == 0, ErrPaused)\n\tAssert(totalEntries > 0, ErrNoEntries)'

port=MIT/daily-lottery/spinwin test=TestM1DailySpinWin
mutant mutant-dailyspinwin-black 'segment < gold' 'segment <= gold'
mutant mutant-dailyspinwin-green 'return Black' 'return Green'
mutant mutant-dailyspinwin-segments 'segments   = 38' 'segments   = 37'
mutant mutant-dailyspinwin-wait 'global.Round >= round+revealWait' 'global.Round > round+revealWait'
mutant mutant-dailyspinwin-expired 'global.Round > spinRound+expireRounds' 'global.Round >= spinRound+expireRounds'
mutant mutant-dailyspinwin-steps ' / 1000 * 1000' ''
mutant mutant-dailyspinwin-spinner \
  $'release()\n\tLog("SPIN_REVEALED:spinner=" + AddressBytes(spinner)' \
  $'who := spinner\n\trelease()\n\tLog("SPIN_REVEALED:spinner=" + AddressBytes(who)'
mutant mutant-dailyspinwin-wallets 'send(lottDistWallet, holders)' 'send(engineeringWallet, holders)'
mutant mutant-dailyspinwin-jackpot $'\tif color == Gold {\n\t\ttotalJackpots++\n\t}' $'\ttotalJackpots++'
mutant mutant-dailyspinwin-idle $'ErrStake)\n\tonlyIdle()' 'ErrStake)'
mutant mutant-dailyspinwin-excess 'pot+1_000_000, ErrBalance' 'pot+100_000, ErrBalance'
mutant mutant-dailyspinwin-tier $'\tcase 2:\n\t\treturn "t2"\n' ''
mutant mutant-dailyspinwin-colored 'colored < segments' 'colored <= segments'
mutant mutant-dailyspinwin-order $'\tonlyIdle()\n\ttier := tierNumber()' $'\ttier := tierNumber()\n\tonlyIdle()'
