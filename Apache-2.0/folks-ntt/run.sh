# SPDX-License-Identifier: Apache-2.0
# Quotes the NTT and executor contracts of Folks Finance, Copyright 2025 Folks
# Finance Private Foundation.
# License: Apache-2.0, see the files LICENSE and LICENSE.apache. The packages
# folks, limits, roles and upgrade are under the MIT License, see LICENSE.library.
#
# shellcheck shell=bash disable=SC2154
# Part of tests/run.sh: the builds of the ports of the NTT contracts and broken
# copies of them. They share packages, so a copy is a module of its own.
build ntttoken Apache-2.0/folks-ntt/token.go
older ntttoken Apache-2.0/folks-ntt/token.go

broken() { # name, file, exact old text, new text, the scenario that sees it if only that one is to run
  local tree=$work/ntt here=Apache-2.0/folks-ntt source changed arm part
  mkdir -p "$tree/Apache-2.0"
  cp go.mod "$tree/"
  cp -r "$here" "$tree/Apache-2.0/"
  source=$(<"$here/$2")
  changed=${source/"$3"/"$4"}
  [[ "$changed" != "$source" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  printf '%s\n' "$changed" >"$tree/$here/$2"
  build "$1" "$tree/$here/$port.go"
  for arm in build plain; do
    for part in folks limits roles upgrade; do
      mkdir -p "$out/$arm/$1/$here/$part"
      cp "$tree/$here/$part/"*.go "$out/$arm/$1/$here/$part/"
    done
  done
  [[ -z ${5:-} ]] || printf '%s' "$5" >"$out/build/$1/scenario"
  mutants+=("$1 $test 14")
  rm -r "$tree"
}
parallel broken

port=token test=TestM1NttToken
broken mutant-ntt-minter token.go $'\tfolks.Only(minterRole())\n' ''
broken mutant-ntt-action token.go $'\tAssert(txn.OnCompletion == tx.ActionNoOp, errAction)\n' $'\t_ = tx.ActionNoOp\n'
broken mutant-ntt-setter token.go 'folks.GrantBySender(minterRole(), who)' 'folks.Grant(minterRole(), who)'
broken mutant-ntt-started token.go $'who := folks.Person(1)\n\t\tupgrade.OnlyInitialised()' 'who := folks.Person(1)'
broken mutant-ntt-order token.go $'receiver := folks.Person(1)\n\t\tmint(receiver, folks.Number(2))' $'amount := folks.Number(2)\n\t\tmint(folks.Person(1), amount)'
broken mutant-ntt-fee token.go 'Amount: amount, Fee: 0' 'Amount: amount, Fee: itxn.DefaultFee()'
broken mutant-ntt-most upgrade/upgrade.go $'func Create(least uint64) {\n\tAssert(least <= twoWeeks, errLongDelay)' 'func Create(least uint64) {'
broken mutant-ntt-creator upgrade/upgrade.go $'\tAssert(txn.Sender == app.Creator, errCreator)\n' ''
broken mutant-ntt-again upgrade/upgrade.go $'\tAssert(initialised == 0, errAgain)\n' ''
broken mutant-ntt-active upgrade/upgrade.go $'\tif global.LatestTimestamp >= d.From {\n\t\treturn d.After' $'\tif global.LatestTimestamp > d.From {\n\t\treturn d.After'
broken mutant-ntt-soon upgrade/upgrade.go 'time >= global.LatestTimestamp+activeDelay()' 'time > global.LatestTimestamp+activeDelay()'
broken mutant-ntt-early upgrade/upgrade.go 'global.LatestTimestamp >= plan.Time' 'global.LatestTimestamp > plan.Time'
broken mutant-ntt-digest upgrade/upgrade.go $'\tAssert(Encode(plan.Program) == Hash(sha256, program), errProgram)\n' $'\t_ = program\n'
broken mutant-ntt-delay upgrade/upgrade.go $'\t\t\td.Before = d.After\n' ''
broken mutant-ntt-version upgrade/upgrade.go $'\tversion++\n\tinitialised = 0\n' $'\tversion++\n'
broken mutant-ntt-granted folks/access.go $'\tif !Has(what, who) {\n' $'\tif true {\n'
broken mutant-ntt-revoke upgrade/upgrade.go $'\t\tfolks.Only(folks.AdminOf(what))\n' ''
broken mutant-ntt-admin folks/access.go 'Only(AdminOf(what))' 'Only(Admin())'
build nttmanager Apache-2.0/folks-ntt/manager.go
older nttmanager Apache-2.0/folks-ntt/manager.go
port=manager test=TestM1NttManager
broken mutant-ntt-dust manager.go $'\tAssert(scale(small, least, from) == amount, errDust)\n' ''
broken mutant-ntt-decimals manager.go 'min(mostDecimals, from, to)' 'min(mostDecimals, from)'
broken mutant-ntt-peer manager.go $'\tAssert(Encode(message.Source) == Encode(peerOf(message.Chain).Contract), errPeerAddress)\n' ''
broken mutant-ntt-replay manager.go $'\tAssert(!executed.GetOr(digest, false), errExecuted)\n' ''
broken mutant-ntt-approval manager.go 'n >= threshold' 'n > threshold'
broken mutant-ntt-target manager.go $'\tAssert(raw[77:79] == chainID, errTarget)\n' ''
broken mutant-ntt-canceller manager.go $'\tAssert(txn.Sender == t.Sender, errCanceller)\n' ''
broken mutant-ntt-price manager.go $'\tAssert(paid >= price, errFeeAmount)\n' ''
broken mutant-ntt-vault manager.go $'\tAssert(Group(sent).AssetReceiver == vault, errAssetReceiver)\n' $'\t_ = vault\n'
broken mutant-ntt-queue manager.go 'global.LatestTimestamp-t.Time >= limits.Duration(outboundBucket())' 'global.LatestTimestamp-t.Time > limits.Duration(outboundBucket())'
broken mutant-ntt-back manager.go $'\t\tlimits.Fill(inboundBucket(chain), whole)\n' ''
broken mutant-ntt-paused manager.go $'\tonlyRunning()\n\tAssert(Encode(message.Source)' $'\tAssert(Encode(message.Source)'
broken mutant-ntt-flag manager.go 'folks.Wide(4, 1) != "\x00"' 'folks.Wide(4, 1) == "\x80"'
broken mutant-ntt-handler folks/wire.go $'\tAssert(Encode(word) == Encode(Padded(n)), errUnsafe)\n' ''
broken mutant-ntt-full limits/limits.go 'if full > Big(b.Limit) {' 'if false {'
broken mutant-ntt-start limits/limits.go $'\t\tbuckets.Part(id).Current = b.Limit\n' ''
broken mutant-ntt-less limits/limits.go 'if current > less {' 'if current >= Big(limit) {'
broken mutant-ntt-time limits/limits.go $'\t\tbuckets.Part(id).Updated = now\n' ''

for port in executor tokenexecutor; do
  build "ntt$port" "Apache-2.0/folks-ntt/$port.go"
  older "ntt$port" "Apache-2.0/folks-ntt/$port.go"
done
port=executor test=TestM1NttExecutor
broken mutant-ntt-exec-kind executor.go $'\tAssert(Group(at).TypeEnum == kind, errKind)\n' $'\t_ = kind\n'
broken mutant-ntt-exec-completion executor.go $'\tAssert(Group(call).OnCompletion == tx.ActionNoOp, errCompletion)\n' ''
broken mutant-ntt-exec-selector executor.go $'\tdefault:\n\t\tpanic(errTransfer)\n' ''
broken mutant-ntt-exec-result executor.go $'\tAssert(log[:4] == "\\x15\\x1f\\x7c\\x75", errResult)\n' ''
broken mutant-ntt-exec-chain executor.go 'Narrow[uint16](Btoi(Group(call).ApplicationArgs[2]))' 'Decode[uint16](Itob(Btoi(Group(call).ApplicationArgs[2]))[6:])'
broken mutant-ntt-exec-payer executor.go $'\tAssert(Group(payment).Sender == txn.Sender, errPayer)\n' ''
broken mutant-ntt-exec-receiver executor.go $'\tAssert(Group(payment).Receiver == app.Address, errPayReceiver)\n' ''
broken mutant-ntt-exec-asset executor.go $'\tAssert(Group(referral).XferAsset == Group(sent).XferAsset, errReferrerAsset)\n' ''
broken mutant-ntt-exec-from executor.go $'\tAssert(Group(referral).Sender == Group(sent).Sender, errReferrerPayer)\n' ''
broken mutant-ntt-exec-referrer executor.go $'\tAssert(Group(referral).AssetReceiver == fees.Payee, errReferrer)\n' ''
broken mutant-ntt-exec-round executor.go 'MulDiv(amount, uint64(fees.Dbps), 100_000)' 'amount / 100_000 * uint64(fees.Dbps)'
broken mutant-ntt-exec-amount executor.go $'\tAssert(Btoi(Group(call).ApplicationArgs[1]) == amount-fee, errTransferAmount)\n' ''
broken mutant-ntt-exec-fee executor.go 'executor{ApplicationID: id, Fee: 0}' 'executor{ApplicationID: id, Fee: itxn.DefaultFee()}' references
broken mutant-ntt-exec-request executor.go '"ERN1"+ourChain' '"ERN1"+Encode(chain)'
port=tokenexecutor test=TestM1NttTokenExecutor
broken mutant-ntt-coin-kind tokenexecutor.go 'payment := member(2, tx.KindAssetTransfer)' 'payment := txn.GroupIndex - 2'
broken mutant-ntt-coin-receiver tokenexecutor.go $'\tAssert(Group(payment).AssetReceiver == app.Address, errPayReceiver)\n' ''
broken mutant-ntt-coin-payer tokenexecutor.go $'\tAssert(Group(payment).Sender == txn.Sender, errPayer)\n' ''
broken mutant-ntt-coin-asset tokenexecutor.go 'Asset: Group(payment).XferAsset' 'Asset: Group(sent).XferAsset'
broken mutant-ntt-coin-join tokenexecutor.go 'Receiver: app.Address, Amount: 0, Fee: 0' 'Receiver: app.Address, Amount: 0, Fee: itxn.DefaultFee()'
broken mutant-ntt-coin-round tokenexecutor.go 'MulDiv(amount, uint64(fees.Dbps), 100_000)' 'amount / 100_000 * uint64(fees.Dbps)'
build ntttransceivers Apache-2.0/folks-ntt/transceivers.go
older ntttransceivers Apache-2.0/folks-ntt/transceivers.go
port=transceivers test=TestM1NttTransceivers
broken mutant-ntt-carr-most transceivers.go $'\t\tAssert(len(list) < most, errMost)\n' ''
# Only the cost of a call differs, which a group with calls to spare can pay.
broken mutant-ntt-carr-dear transceivers.go $'\tdelete(chosen, handler)\n' $'\tfor range 40 {\n\t\tAssert(Itob(handler) != "", "never")\n\t}\n\tdelete(chosen, handler)\n'
broken mutant-ntt-carr-twice transceivers.go $'\t\tAssert(find(list, id) == len(list), errAdded)\n' ''
broken mutant-ntt-carr-pauser transceivers.go 'folks.Only(role("PAUSER_", handler))' 'folks.Only(role("UNPAUSER_", handler))'
broken mutant-ntt-carr-again transceivers.go $'\t\trunning(handler)\n\t\tpaused[handler] = true' $'\t\tpaused[handler] = true'
broken mutant-ntt-carr-sending transceivers.go $'\t\tknown(handler)\n\t\trunning(handler)\n' $'\t\tknown(handler)\n'
broken mutant-ntt-carr-source transceivers.go $'\t\tAssert(Encode(message.Source) == Encode(folks.Padded(handler)), errSource)\n' ''
broken mutant-ntt-carr-receiver transceivers.go $'\t\tAssert(Group(fee).Receiver == app.Address, errReceiver)\n' ''
broken mutant-ntt-carr-price transceivers.go 'Group(fee).Amount == price' 'Group(fee).Amount >= price'
broken mutant-ntt-carr-total transceivers.go 'total += price' 'total = price'
broken mutant-ntt-carr-order transceivers.go $'\tAssert(next == count, errInstructions)\n' ''
broken mutant-ntt-carr-none transceivers.go $'\tAssert(len(list) != 0, errNone)\n' ''
broken mutant-ntt-carr-fee transceivers.go 'transceiver{ApplicationID: id, Fee: 0}.Quote_delivery_price' 'transceiver{ApplicationID: id, Fee: itxn.DefaultFee()}.Quote_delivery_price'
broken mutant-ntt-carr-last transceivers.go $'\tif at < len(rest) {\n\t\trest[at] = last\n\t}\n' $'\t_ = last\n'
broken mutant-ntt-carr-digest transceivers.go 'Encode(message)[132:]' 'Encode(message)[130:]'
broken mutant-ntt-carr-replay transceivers.go $'\tAssert(!attested.GetOr(key, false), errAttested)\n' ''
broken mutant-ntt-carr-stranger transceivers.go 'Assert(configured(handler, id), errConfigured)' 'known(handler)'
broken mutant-ntt-carr-arriving transceivers.go $'\trunning(handler)\n\tdigest' $'\tdigest'
broken mutant-ntt-carr-number folks/wire.go $'\tAssert(Encode(word) == Encode(Padded(n)), errUnsafe)\n' ''
broken mutant-ntt-carr-admin transceivers.go $'\troles.SetAdmin(role("UNPAUSER_", handler), admin)\n' ''
broken mutant-ntt-carr-revoke roles/roles.go $'\t\tfolks.Only(folks.AdminOf(what))\n' ''
broken mutant-ntt-carr-before roles/roles.go 'Before: before, After: admin' 'Before: admin, After: before'
