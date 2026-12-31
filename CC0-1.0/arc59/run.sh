# SPDX-License-Identifier: CC0-1.0
# Quotes ARC-59 by Kadir Can Çetin, Yigit Guler, Joe Polny, Kevin Wellenzohn and
# Brian Whippo.
# License: CC0 1.0 Universal, see the file LICENSE.
#
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: the builds of the ports of this directory and broken copies
# of them.

each CC0-1.0/arc59/arc59.go
port=CC0-1.0/arc59/arc59 test=TestM1ARC59 values=()
mutant mutant-arc59-deposit 'deposit += global.MinBalance' 'deposit += 0'
mutant mutant-arc59-enough 'Balance(inbox) < MinBalance(inbox)+deposit' 'Balance(inbox) <= MinBalance(inbox)+deposit'
mutant mutant-arc59-lacks 'if free < part(info, infoToClaim)' 'if free <= part(info, infoToClaim)'
mutant mutant-arc59-used '(part(info, infoCalls)+4)*fee' '(part(info, infoCalls)+3)*fee'
mutant mutant-arc59-scratch $'ScratchPut(255, info)\n\treturn ExtractUint64' $'_ = info\n\treturn ExtractUint64'
mutant mutant-arc59-moment $'\t\t_ = BoxDelete(to)\n' ''
mutant mutant-arc59-fee 'Amount: spare(inbox), Fee: 0' 'Amount: spare(inbox), Fee: itxn.DefaultFee()'
mutant mutant-arc59-creator 'AssetCloseTo: creator(token)' 'AssetCloseTo: txn.Sender'
mutant mutant-arc59-receiver 'Assert(Group(at).AssetReceiver == app.Address, "transfer receiver")' ''
mutant mutant-arc59-extra 'if extra != 0 {' 'if extra > 1 {'
mutant mutant-arc59-nothing 'Assert(spare(inbox) != 0, "nothing to claim")' ''
# Only the argument that is refused first differs.
mutant mutant-arc59-order \
  $'token := number(2)\n\t\tLog(result + sendAssetInfo(person(), token))' \
  $'to := person()\n\t\tLog(result + sendAssetInfo(to, number(2)))'
