# SPDX-License-Identifier: BUSL-1.1
# Derived from dualSTAKE Farms, (c) 2025 Myth Finance.
# Licensor: Myth Finance. License: Business Source License 1.1, see the file
# LICENSE beside this one. Non-production use only, apart from the uses listed at
# Algorand mainnet application 2921310717. On 2028-01-01 at the latest it changes
# to the GNU General Public License v2.0 or later.
# Source: projects/dualstakefarm-contracts/smart_contracts,
# github.com/MythFinance/dualSTAKE-farm at 039e9cd4e1b2f6d368e902c49cad4e88beef0fde.
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the port and broken copies of it.
build farm BUSL-1.1/dualstake/farm.go
older farm BUSL-1.1/dualstake/farm.go

port=BUSL-1.1/dualstake/farm test=TestM1DualstakeFarm values=()
mutant mutant-farm-exists $'\tensure(!farms.Exists(id), farmExists)\n' ''
mutant mutant-farm-paid 'payment.Amount == due' 'payment.Amount >= due'
mutant mutant-farm-payee $'\tensure(payment.Receiver == app.Address, payReceiver)\n' ''
mutant mutant-farm-token $'\tensure(deposit.XferAsset == held, depositAsset)\n' ''
mutant mutant-farm-deposit 'deposit.AssetAmount >= amount' 'deposit.AssetAmount == amount'
mutant mutant-farm-duration 'lasts(id, f.Remaining)' 'lasts(id, blocks)'
mutant mutant-farm-asset $'\tensure(own == held, otherAsset)\n' $'\t_ = own\n'
mutant mutant-farm-past 'round > f.Last' 'round >= f.Last'
mutant mutant-farm-proposer $'\tensure(Block(round, BlkProposer) == accountOf(id), notProposer)\n' ''
mutant mutant-farm-end $'\tf.Remaining--\n\tif f.Remaining == 0 {' $'\tf.Remaining--\n\tif false {'
mutant mutant-farm-fuel 'fuel -= 3*fee + reporterFee()' 'fuel -= 2*fee + reporterFee()'
mutant mutant-farm-over 'locked+amount <= Balance' 'locked+amount < Balance'
mutant mutant-farm-locked 'least + blocksLeft*spent()' 'least + fuel'
mutant mutant-farm-swap 'txn.ApplicationArgs[3] != "\x00"' 'txn.ApplicationArgs[3] == "\x80"'
mutant mutant-farm-price 'amount - amount*poolFeePoints/basisPoints' 'amount * (basisPoints - poolFeePoints) / basisPoints'
mutant mutant-farm-side 'if CellUint(first) != 0 {' 'if CellUint(first) == 0 {'
mutant mutant-farm-sample 'rounds >= leastSample' 'rounds > leastSample'
mutant mutant-farm-window 'if call.LastValid > 1001 {' 'if call.LastValid > 1101 {'
mutant mutant-farm-least 'OnlineStake()), leastBlocks)' 'OnlineStake()), 1)'
mutant mutant-farm-text 'Log(Itob(most))' ''
mutant mutant-farm-close 'AssetCloseTo: manager, ' ''
values=()
