# SPDX-License-Identifier: LicenseRef-Akita-BSL
# Quotes the Akita smart contracts, Copyright © 2025, Akita.
# License: Akita Business Source License, see the file LICENSE of this
# project. No warranty.
#
# shellcheck shell=bash
#
# Part of tests/run.sh: the builds of the ports of the Akita account, DAO and
# plugin contracts, and broken copies of them.
akita=Akita-BSL/akita/account
# broken makes one change in a file of these ports and builds a program from a
# copy of the whole directory, because the text of most of them is in packages.
broken() { # name, file, exact old text, new text, the scenario that sees it if only that one is to run
  local text changed copy=$work/broken
  text=$(<"$akita/$2")
  changed=${text/"$3"/"$4"}
  [[ "$changed" != "$text" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  mkdir -p "$copy/$akita"
  cp go.mod "$copy/"
  cp -r "$akita/." "$copy/$akita/"
  printf '%s\n' "$changed" >"$copy/$akita/$2"
  "$out/tealgo" build -o "$out/build/$1" "${values[@]}" "$copy/$akita/$port.go"
  cp "$copy/$akita/$port.go" "$out/build/$1/source.go"
  cp -r "$copy/Akita-BSL" "$out/build/$1/" # the maps name lines of these packages
  [[ -z ${5:-} ]] || printf '%s' "$5" >"$out/build/$1/scenario"
  rm -r "$copy"
  mutants+=("$1 $test 14")
}
parallel broken
for each in build older; do
  $each akita-update-1 $akita/updatedao1.go -D REVISION=1
  $each akita-update-2 $akita/updatedao1.go -D REVISION=2
  $each akita-update-3 $akita/updatedao3.go -D REVISION=3
  $each akita-update-4 $akita/updatedao4.go -D REVISION=4
  $each akita-escrow-1 $akita/escrowfactory.go -D REVISION=1
  $each akita-escrow-2 $akita/escrowfactory.go -D REVISION=2
  $each akita-validator-1 $akita/validator.go -D REVISION=1
  $each akita-validator-2 $akita/validator.go -D REVISION=2
  $each akita-factory-1 $akita/accountfactory1.go -D REVISION=1
  $each akita-factory-2 $akita/accountfactory2.go -D REVISION=2
  $each akita-revenue-1 $akita/revenuemanager1.go -D REVISION=1
  $each akita-revenue-2 $akita/revenuemanager2.go -D REVISION=2
  $each akita-subscriptions $akita/subscriptionsplugin.go
  $each akita-wallet-1 $akita/account1.go -D REVISION=1
  $each akita-wallet-2 $akita/account2.go -D REVISION=2
  $each akita-dao-1 $akita/akitadao1.go -D REVISION=1
  $each akita-dao-2 $akita/akitadao2.go -D REVISION=2
  $each akita-social-plugin-1 $akita/socialplugin1.go
  $each akita-social-plugin-2 $akita/socialplugin2.go
done

lib=lib/updatedao/updatedao.go
port=updatedao1 test=TestM1AkitaUpdateDAO1 values=(-D REVISION=1)
broken mutant-akita-update-chunk $lib 'const firstChunk = 2027' 'const firstChunk = 2026'
broken mutant-akita-update-loose $lib 'if Revision == 4 {
		return fromDAO(id)' 'if Revision != 4 {
		return fromDAO(id)'
broken mutant-akita-update-resize $lib 'BoxResize(program, size)' '_ = size'
test=TestM1AkitaUpdateDAO2 values=(-D REVISION=2)
broken mutant-akita-update-later $lib 'const chunk = 2026' 'const chunk = 2027'
broken mutant-akita-update-flag lib/arg/arg.go 'GetBit(raw, 0) != 0' 'Btoi(raw) != 0'
port=updatedao3 test=TestM1AkitaUpdateDAO3 values=(-D REVISION=3)
broken mutant-akita-update-each $lib 'const factoryChunk = 2032' 'const factoryChunk = 2031'
broken mutant-akita-update-last $lib 'back && offset+each >= size' 'back'
broken mutant-akita-update-none $lib 'offset+each >= size' 'offset+each > size'
port=updatedao4 test=TestM1AkitaUpdateDAO4 values=(-D REVISION=4)
broken mutant-akita-update-wallet $lib 'wallet.Check(id == CellUint(dao), notDAO)' ''
broken mutant-akita-update-home $lib 'check(CellBytes(spending) == AddressBytes(home), notDAO)' '_ = CellBytes(spending)'
broken mutant-akita-update-log lib/wallet/wallet.go 'Log(reason)' ''
broken mutant-akita-update-app $lib 'check(call.ApplicationID == app.ID, badOrder)' ''
broken mutant-akita-update-args $lib 'check(call.NumAppArgs == 4, badOrder)' ''
broken mutant-akita-update-action $lib 'check(call.OnCompletion == tx.ActionNoOp, badOrder)' ''
broken mutant-akita-update-selector $lib 'check(call.ApplicationArgs[0] == selector, badOrder)' ''
broken mutant-akita-update-sender $lib 'check(call.Sender == txn.Sender, badOrder)' ''
broken mutant-akita-update-back lib/wallet/wallet.go 'if !back {' 'if back {'
broken mutant-akita-update-page $lib 'if size > page {' 'if size > page+1 {'
broken mutant-akita-update-name lib/arg/arg.go 'Assert(ExtractUint16(raw, 0) == 10, "place of the name")' ''
broken mutant-akita-update-factory $lib 'ExtractUint64(CellBytes(apps), 88)' 'ExtractUint64(CellBytes(apps), 80)'
broken mutant-akita-update-order updatedao4.go 'arg.Number(1), arg.Flag(2), arg.Number(3), arg.Number(4)' 'arg.Number(1), arg.Flag(2), arg.Number(4), arg.Number(3)'

port=escrowfactory test=TestM1AkitaEscrow1 values=(-D REVISION=1)
broken mutant-akita-escrow-half $port.go 'AddressBytes(who)[:16]' 'AddressBytes(who)[16:]'
broken mutant-akita-escrow-price $port.go 'payment.Receiver == app.Address && payment.Amount == amount' 'payment.Receiver == app.Address && payment.Amount >= amount'
broken mutant-akita-escrow-payee $port.go 'payment.Receiver == app.Address && payment.Amount == amount' 'payment.Amount == amount'
broken mutant-akita-escrow-owner $port.go 'owner = app.CallerAddress' ''
broken mutant-akita-escrow-places $port.go 'count*2 + len(texts)' 'count*2 + len(places)'
broken mutant-akita-escrow-count $port.go 'Assert(count*32+2 == len(who), "count of addresses")' ''
test=TestM1AkitaEscrow2 values=(-D REVISION=2)
broken mutant-akita-escrow-apps $port.go 'common.Check(caller != 0, onlyApps)' ''
broken mutant-akita-escrow-maker $port.go 'common.Check(maker == app.Address, badApp)' '_ = maker'
broken mutant-akita-escrow-creator $port.go 'common.Check(Btoi(creator) == caller, badCreator)' ''
broken mutant-akita-escrow-again $port.go 'common.Check(!known, registered)' '_ = known'
broken mutant-akita-escrow-caller $port.go 'common.Check(app.CallerID == Btoi(creator), forbidden)' ''
broken mutant-akita-escrow-sender $port.go 'common.Check(name(receiver) == creator, forbidden)' ''
broken mutant-akita-escrow-box $port.go $'Delete()\n\t_ = BoxDelete(who)' $'Delete()'
broken mutant-akita-escrow-refund $port.go 'Receiver: receiver, Fee: 0' 'Receiver: txn.Sender, Fee: 0'
broken mutant-akita-escrow-list $port.go 'list(true)' 'list(false)'
broken mutant-akita-escrow-program $port.go 'program = escrow2' 'program = escrow1'

port=validator test=TestM1AkitaValidator1 values=(-D REVISION=1)
broken mutant-akita-validator-app $port.go 'ExtractUint64(result, 2) != 0' 'ExtractUint64(result, 2) > 1'
broken mutant-akita-validator-key $port.go 'GetBit(info, 218) != 0' 'GetBit(info, 217) != 0'
broken mutant-akita-validator-round $port.go 'now = global.Round' 'now = global.LatestTimestamp'
broken mutant-akita-validator-last $port.go 'ExtractUint64(info, 9) > now' 'ExtractUint64(info, 9) >= now'
broken mutant-akita-validator-window $port.go 'last > first' 'last >= first'
broken mutant-akita-validator-settings $port.go 'if GetBit(data, 489) != 0 {' 'if GetBit(data, 488) != 0 {'
test=TestM1AkitaValidator2 values=(-D REVISION=2)
broken mutant-akita-validator-address $port.go 'result[10:42] != AddressBytes(Zero())' 'ExtractUint64(result, 2) != 0'
broken mutant-akita-validator-some $port.go 'last, first := 0, ^uint64(0)' 'last, first := 0, 0'
broken mutant-akita-validator-step $port.go 'at = data + ExtractUint16(actions, at+3)' 'at = data + ExtractUint16(actions, at+3) + 1'
broken mutant-akita-validator-walk $port.go 'Assert(next == len(all), "length of an array")' ''
broken mutant-akita-validator-place $port.go 'Assert(ExtractUint16(all, i*2) == next, "place of a record")' '_ = i'
broken mutant-akita-validator-impact $port.go 'Btoi(value) <= 1000' 'Btoi(value) < 1000'
broken mutant-akita-validator-power $port.go 'power <= 1000' 'power <= 1001'
broken mutant-akita-validator-part $port.go 'participation > 1000' 'participation >= 1000'
broken mutant-akita-validator-approval $port.go 'approval <= 100_000' 'approval < 100_000'
broken mutant-akita-validator-field $port.go '"swap_fees", ' ''
broken mutant-akita-validator-policy $port.go 'len(value) == 36' 'len(value) >= 36'
broken mutant-akita-validator-caller $port.go 'data[:8]+AddressBytes(Zero())' 'data[:8]+AddressBytes(txn.Sender)'

lib=lib/factory/factory.go
port=accountfactory1 test=TestM1AkitaFactory1 values=(-D REVISION=1)
broken mutant-akita-factory-deposit $lib '1_118_600' '1_118_601'
broken mutant-akita-factory-reward $lib 'return 60_600' 'return 60_599'
broken mutant-akita-factory-page $lib 'if size > page {' 'if size >= page+2 {'
broken mutant-akita-factory-percent $lib 'max(MulDiv(fee, percent, divisor), 1)' 'MulDiv(fee, percent, divisor)'
broken mutant-akita-factory-nobody $lib 'if CellBytes(referrer) == AddressBytes(Zero()) {' 'if false && CellBytes(referrer) == AddressBytes(Zero()) {'
port=accountfactory2 test=TestM1AkitaFactory2 values=(-D REVISION=2)
broken mutant-akita-factory-automatic $lib 'automatic = GetBit(CellBytes(settings), 1) != 0' ''
broken mutant-akita-factory-allowed $lib 'common.Check(GetBit(CellBytes(settings), 0) != 0, noUpdates)' ''
broken mutant-akita-factory-plugin $lib 'common.Check(dao.Listed(Akita, dao.Plugins, 2) == app.CallerID, badUpgrade)' ''
broken mutant-akita-factory-maker $lib 'common.Check(txn.Sender == app.Creator, notDAO)' ''
broken mutant-akita-factory-chunk $lib 'const chunk = 2032' 'const chunk = 2031'
broken mutant-akita-factory-payee $port.go 'common.Check(Group(payment).Receiver == app.Address, badPayment)' ''
broken mutant-akita-factory-price $port.go 'Group(payment).Amount == cost+' 'Group(payment).Amount >= cost+'
broken mutant-akita-factory-box $port.go 'perByte*(20*methods+name)' 'perByte*(20*methods)'
broken mutant-akita-factory-admin $port.go 'if setup {
		owner = app.Address' 'if !setup {
		owner = app.Address'
broken mutant-akita-factory-last $port.go 'if i == joins-1 {' 'if i == 0 {'
broken mutant-akita-factory-outside $port.go 'if !outside {
		funds += joinCost' 'if outside {
		funds += joinCost'
broken mutant-akita-factory-flags $port.go 'flag(plugin, 496), flag(plugin, 497), flag(plugin, 498), flag(plugin, 499), flag(plugin, 500)' 'flag(plugin, 500), flag(plugin, 499), flag(plugin, 498), flag(plugin, 497), flag(plugin, 496)'
broken mutant-akita-factory-escrow $port.go 'common.Check(id == holder(), otherEscrow)' ''
broken mutant-akita-factory-name $port.go 'others > 0 && len(name) > 0' 'others > 0'

lib=lib/revenue/revenue.go
port=revenuemanager1 test=TestM1AkitaRevenue1 values=(-D REVISION=1)
broken mutant-akita-revenue-flat $lib '!hasFlat || hasRemainder || total == 0 || total == divisor' '!hasFlat || hasRemainder || total == 0'
broken mutant-akita-revenue-only $lib 'total == 0 && hasFlat' 'total == 0'
broken mutant-akita-revenue-marker $lib 'return name, AsAddress(who), Itob(escrow)' 'return name, AsAddress(who), who'
broken mutant-akita-revenue-ask $lib 'result := namedApp(id, name)
	if name == "" {
		return stored(id, "controlled_address")
	}' 'if name == "" {
		return stored(id, "controlled_address")
	}
	result := namedApp(id, name)'
port=revenuemanager2 test=TestM1AkitaRevenue2 values=(-D REVISION=2)
broken mutant-akita-revenue-maker $lib ' && creator(id) == dao.Home(factory)' ''
broken mutant-akita-revenue-dao $lib 'CellUint(own) == Akita' 'CellUint(own) != 0'
broken mutant-akita-revenue-name $lib 'const maxName = 43' 'const maxName = 44'
broken mutant-akita-revenue-splits $lib 'const maxSplits = 10' 'const maxSplits = 11'
broken mutant-akita-revenue-control $lib 'who := borrowed(id, true)' 'who := borrowed(id, false)'
broken mutant-akita-revenue-lent $lib 'Assert(who == AddressBytes(home), notControlled)' ''
broken mutant-akita-revenue-child $lib 'child || source == initiator' 'child && false || source == initiator'
broken mutant-akita-revenue-window $lib 'window > ExtractUint64(escrow, last)' 'window >= ExtractUint64(escrow, last)'
broken mutant-akita-revenue-dust $lib 'if common.Revision == 2 && i == count-1 {' 'if common.Revision == 1 && i == count-1 {'
broken mutant-akita-revenue-empty $lib 'if amount == 0 {' 'if amount == 1 {'
broken mutant-akita-revenue-listed $lib 'Assert(common.Exists(managedBox(id, name, coin)), notRegistered)' ''
broken mutant-akita-revenue-twice $lib 'Assert(!common.Exists(mark), allocated)' ''
broken mutant-akita-revenue-done $lib 'if done == total {' 'if done+1 == total {'
broken mutant-akita-revenue-idle $lib 'if open == count {' 'if open >= count {'
broken mutant-akita-revenue-history $lib 'made <= now && ExtractUint64(escrow, last) <= now' 'made <= now'
broken mutant-akita-revenue-count $lib 'Assert(ExtractUint64(escrow, optins) == count, badCount)' ''
broken mutant-akita-revenue-both $lib 'Assert(ExtractUint16(list, 0) == 0, splitsOrRef)' ''
broken mutant-akita-revenue-again $lib 'func checkNew(key bytes) { Assert(!common.Exists(escrows+key), isManaged) }' 'func checkNew(key bytes) { _ = key }'

port=subscriptionsplugin test=TestM1AkitaSubscriptions values=()
broken mutant-akita-subscriptions-size $port.go 'maxDescription = 3151' 'maxDescription = 3152'
broken mutant-akita-subscriptions-chunk $port.go 'chunk          = 2017' 'chunk          = 2016'
broken mutant-akita-subscriptions-order $port.go 'Assert(call.Sender == txn.Sender, badOrder)' ''
broken mutant-akita-subscriptions-place $port.go 'Assert(txn.GroupIndex > 2, badOrder)' ''
broken mutant-akita-subscriptions-loaded $port.go 'Selector("loadDescription(uint64,uint64,byte[])void"), badOrder)' 'Selector("initDescription(uint64,uint64)void"), badOrder)'
broken mutant-akita-subscriptions-first $port.go 'GetServiceList(who), 1)' 'GetServiceList(who), 0)'
broken mutant-akita-subscriptions-block $port.go '15_700' '15_800'
broken mutant-akita-subscriptions-due $port.go 'ExtractUint64(known, lastPayment) < window' 'ExtractUint64(known, lastPayment) <= window'
broken mutant-akita-subscriptions-missing $port.go 'missing = ExtractUint64(known, price) - ExtractUint64(known, escrowed)' 'missing = ExtractUint64(known, price)'
broken mutant-akita-subscriptions-origin $port.go 'if home := dao.WalletOf(akita, subscriber); home != 0 {' 'if home := dao.WalletOf(akita, subscriber); home == 1 {'
broken mutant-akita-subscriptions-gate $port.go 'dao.Listed(akita, dao.Apps, 5)' 'dao.Listed(akita, dao.Apps, 6)'
broken mutant-akita-subscriptions-text $port.go 'Assert(text == next, "place of the description")' ''
broken mutant-akita-subscriptions-texts lib/arg/arg.go 'Assert(next == len(all), "length of the list")' ''
broken mutant-akita-subscriptions-referrer $port.go ' + CellBytes(referrer)' ' + CellBytes(referrer)[:0]'
values=()

lib=lib/state/state.go more=lib/state/methods.go
port=account1 test=TestM1AkitaWallet1 values=(-D REVISION=1)
broken mutant-akita-wallet-1-kind $lib 'return
	} else if kind == window' 'panic("unknown kind")
	} else if kind == window' allowances-false
broken mutant-akita-wallet-1-drip $lib 'if common.Revision == 1 || called != 0 {' 'if called != 0 {' allowances-true
broken mutant-akita-wallet-1-call $lib 'called >= time && time-called >= pause' 'time-called >= pause' pauses
broken mutant-akita-wallet-1-overwrite $lib 'if common.Revision == 1 && named {' 'if common.Revision == 3 && named {' plugins
broken mutant-akita-wallet-1-empty $lib 'name != "" || common.Revision == 1 && hasName' 'name != ""' plugins
broken mutant-akita-wallet-1-deposit $lib 'return 18_900' 'return 20_500' plugins
broken mutant-akita-wallet-1-keys $more 'if common.Revision == 1 { // looks at nothing but the places' 'if common.Revision == 3 {' forms
# Only the cost of a call differs, which a group with calls to spare can pay.
broken mutant-akita-wallet-1-dear $lib $'\tused := 0\n' $'\tfor range 20 {\n\t\tAssert(Itob(time) != "", "never")\n\t}\n\tused := 0\n' allowances-true
port=account2 test=TestM1AkitaWallet2 values=(-D REVISION=2)
broken mutant-akita-wallet-admin $lib '	if txn.Sender == Admin {
		return true
	}' '	if txn.Sender != Admin {
		return true
	}' settings
broken mutant-akita-wallet-passkey $lib 'return common.Read(box) == Domain' 'return true' settings
broken mutant-akita-wallet-remover $lib 'common.Check(ByAdmin() || ByRevocation(), notRemover)' 'common.Check(ByAdmin(), notRemover)' plugins
broken mutant-akita-wallet-caller $lib 'txn.Sender == caller || caller == Zero()' 'txn.Sender == caller' escrows
broken mutant-akita-wallet-deposit $lib 'pluginCost    = 38_900' 'pluginCost    = 38_800' plugins
broken mutant-akita-wallet-method $lib 'if Extract(plugin, Methods+2+i*methodSize, 4) == method {' 'if Extract(plugin, Methods+2+0*i, 4) == method {' pauses
broken mutant-akita-wallet-cooling $lib 'time-called >= pause, reason)
	}
}' 'time-called > pause, reason)
	}
}' pauses
broken mutant-akita-wallet-back $lib 'Group(i).NumAppArgs == 1 && Group(i).OnCompletion == tx.ActionNoOp' 'Group(i).OnCompletion == tx.ActionNoOp' lend-false
broken mutant-akita-wallet-rekey $lib 'Group(i).Sender == Controlled && Group(i).RekeyTo == app.Address' 'Group(i).RekeyTo == app.Address' absent
broken mutant-akita-wallet-group $lib 'common.Check(found, noGroup)' '_ = found' keys
broken mutant-akita-wallet-early $lib 'common.Check(Number(box, FirstValid) <= global.Round, notReady)' '' keys
broken mutant-akita-wallet-late $lib 'Number(box, LastValid) >= global.Round' 'Number(box, LastValid) > global.Round' keys
broken mutant-akita-wallet-once $lib '	_ = BoxDelete(Executions + lease)
' '' keys
broken mutant-akita-wallet-other $lib 'common.Check(Group(i).ApplicationID == ExtractUint64(key, 0), otherApp)' '' lend-false
broken mutant-akita-wallet-first $lib 'common.Check(Btoi(Group(i).ApplicationArgs[1]) == app.ID, otherWallet)' '' lend-false
broken mutant-akita-wallet-action $lib 'common.Check(Group(i).OnCompletion == tx.ActionNoOp, badAction)' '' lend-false
broken mutant-akita-wallet-noted $lib 'BoxReplace(box, at+12, Itob(time))' '' lend-false
broken mutant-akita-wallet-valid $lib 'time <= ExtractUint64(header, lastValid)' 'time < ExtractUint64(header, lastValid)' pauses
broken mutant-akita-wallet-window $lib 'time-(time-since)%each > called' 'time-(time-since)%each >= called' allowances-false
broken mutant-akita-wallet-most $lib 'left := min((time-since)/each*limit+before, ExtractUint64(allowance, most))' 'left := (time-since)/each*limit + before' allowances-false
broken mutant-akita-wallet-spent $lib 'after = before + value' 'after = value' allowances-false
broken mutant-akita-wallet-fees $lib '272*global.MinTxnFee' '271*global.MinTxnFee' poor
broken mutant-akita-wallet-delegation $lib 'common.Check(acts != "\x01" || caller != Zero(), noDelegation)' '' plugins
broken mutant-akita-wallet-default $lib 'Assert(!isDefault || id != 0, "the escrow has an application")' '' plugins
broken mutant-akita-wallet-reclaims $lib 'Number1(reclaims && escrow != "")' 'Number1(reclaims)' plugins
broken mutant-akita-wallet-changer $more 'common.Check(HasFlag(box, IsAdmin), notAdminPlugin)' '' lend-false
broken mutant-akita-wallet-control $more 'common.Check(auth == plugin, notInControl)' '_ = auth' lend-false
broken mutant-akita-wallet-verify $more 'common.Check(auth == own, otherAuth)' '_ = auth == own' lend-true
broken mutant-akita-wallet-flash $more 'if flash {' 'if !flash {' settings
broken mutant-akita-wallet-refund $more 'Refund(NamedCost(name) + PluginCost(key[44:], count))' 'Refund(NamedCost(name) + 0*count)' plugins
broken mutant-akita-wallet-locked $more '!IsLocked(name))
}

func optInEscrow' 'true)
}

func optInEscrow' escrows
broken mutant-akita-wallet-drip $more 'used = limit' 'used = Itob(0)' poor
broken mutant-akita-wallet-until $more 'common.Check(BoxExtract(box, LastValid, 8) == until, otherLast)' '' keys
broken mutant-akita-wallet-passed $more 'Number(box, LastValid) < global.Round' 'Number(box, LastValid) <= global.Round' keys

lib=lib/council/council.go more=lib/council/inspect.go
port=akitadao1 test=TestM1AkitaDAO1 values=(-D REVISION=1)
broken mutant-akita-dao-1-share $lib 'if common.Revision == 2 && agreed == 0 {' 'if agreed == 0 {' finals
broken mutant-akita-dao-1-origin $lib 'return CellBytes(who)
}

// stakedPower' 'return AddressBytes(txn.Sender)
}

// stakedPower' answers
broken mutant-akita-dao-1-late $lib '	if common.Revision == 2 {
		terms := cost(proposal[ExtractUint16(proposal, list):])' '	if common.Revision == 1 {
		terms := cost(proposal[ExtractUint16(proposal, list):])' votes
port=akitadao2 test=TestM1AkitaDAO2 values=(-D REVISION=2)
broken mutant-akita-dao-creator $lib '		common.Check(txn.Sender == app.Creator, forbidden)
		state = approved' '		state = approved' propose
broken mutant-akita-dao-deposit $lib '54_500' '54_400' propose
broken mutant-akita-dao-box $lib 'boxes += 33_300' 'boxes += 33_200' propose
broken mutant-akita-dao-strict $lib 'max(need, ExtractUint64(rule, 8))' 'ExtractUint64(rule, 8)' propose
broken mutant-akita-dao-place $lib 'Assert(ExtractUint16(body, i*2) == next, "place of an action")' '_ = i' lists
broken mutant-akita-dao-week $lib 'until-now < ledger.Week' 'until-now <= ledger.Week' propose
broken mutant-akita-dao-both $lib 'return min(one, stakedPower(who, second))' 'return max(one, stakedPower(who, second))' propose
broken mutant-akita-dao-validator $lib 'callTwo(ExtractUint64(Others, 48),' 'callTwo(ExtractUint64(Others, 24),' propose
broken mutant-akita-dao-paid $lib 'Group(payment).Amount == due' 'Group(payment).Amount >= due' propose
broken mutant-akita-dao-receiver $lib 'common.Check(Group(payment).Receiver == app.Address, badPayment)' '' forms
broken mutant-akita-dao-own $lib 'common.Check(BoxExtract(box, 0, 1) == draft && own, badState)' 'common.Check(BoxExtract(box, 0, 1) == draft && (own || true), badState)' propose
broken mutant-akita-dao-draft $lib 'common.Check(BoxExtract(box, 0, 1) == draft && own, badState)' 'common.Check(own, badState)' forms
broken mutant-akita-dao-limit $lib 'common.Check(count <= Limit, "ERR:MXAC")' 'common.Check(count < Limit, "ERR:MXAC")' propose
broken mutant-akita-dao-power $lib 'common.Check(powerOf(who) >= least, "ERR:LPOW")' 'common.Check(powerOf(who) > least, "ERR:LPOW")' propose
broken mutant-akita-dao-mind $lib 'ExtractUint64(proposal, at)-ExtractUint64(before, 1)' 'ExtractUint64(proposal, at)' votes
broken mutant-akita-dao-late $lib 'global.LatestTimestamp <= ExtractUint64(proposal, opened)' 'global.LatestTimestamp < ExtractUint64(proposal, opened)' votes
broken mutant-akita-dao-early $lib 'global.LatestTimestamp > ExtractUint64(proposal, opened)' 'global.LatestTimestamp >= ExtractUint64(proposal, opened)' finals
broken mutant-akita-dao-quorum $lib 'common.Check(all >= MulDiv(' 'common.Check(all > MulDiv(' finals
broken mutant-akita-dao-pass $lib 'if share >= ExtractUint64(terms, acceptance) {' 'if share > ExtractUint64(terms, acceptance) {' finals
broken mutant-akita-dao-nobody $lib 'if common.Revision == 2 && agreed == 0 {' 'if common.Revision == 1 && agreed == 0 {' finals
broken mutant-akita-dao-again $lib 'common.Check(proposal[:1] == approved, badState)' '' life
broken mutant-akita-dao-lease $lib '		BoxPut(executions+key, place)
' '' execute
broken mutant-akita-dao-flags $lib 'InnerAppend(ApplicationArgs, bit(set, 2))' 'InnerAppend(ApplicationArgs, bit(set, 1))' execute
broken mutant-akita-dao-allows $lib 'if escrow != "" && ExtractUint16(allowances, 0) != 0 {' 'if ExtractUint16(allowances, 0) != 0 {' execute
broken mutant-akita-dao-field $lib 'case "nft_fees":' 'case "nft_fee":' execute
broken mutant-akita-dao-votes $lib 'common.Check(state == approved || state == rejected || state == executed, badState)' '_ = state' random-0
broken mutant-akita-dao-plugin $lib 'common.Check(ExtractUint64(Plugins, 16) == app.CallerID, "ERR:IUPG")' '' updates
broken mutant-akita-dao-wallet $lib 'txn.Sender == dao.Home(Wallet)' 'dao.Home(Wallet) != Zero()' updates

lib=lib/social/social.go port=socialplugin2 test=TestM1AkitaSocialPlugin2 values=()
broken mutant-akita-social-plugin-post $lib '46_500 //' '46_400 //'
broken mutant-akita-social-plugin-amend $lib 'newPost+amendmentCost' 'newPost'
broken mutant-akita-social-plugin-fee $lib 'more, _ := replyCost(lent(), arg.Text(6), Btoi(txn.ApplicationArgs[7]))' 'more, _ := replyCost(lent(), arg.Text(6), aPost)'
broken mutant-akita-social-plugin-tip $lib 'dao.Listed(Akita, fees, fee)' 'dao.Listed(Akita, fees, postFee)'
broken mutant-akita-social-plugin-skip $lib 'if i+3 != skip {' 'if i+3 != skip+1 {'
broken mutant-akita-social-plugin-gate $lib 'InnerAppend(ApplicationArgs, Itob(gate))' 'InnerAppend(ApplicationArgs, Itob(0))'
broken mutant-akita-social-plugin-origin $lib 'InnerAppend(ApplicationArgs, all[32:64])' 'InnerAppend(ApplicationArgs, all[64:96])'
broken mutant-akita-social-plugin-new $lib '		cost = postCost
' ''
broken mutant-akita-social-plugin-exists $lib 'kind == aPost || says(' 'says('
broken mutant-akita-social-plugin-creator $lib 'AssetParam(ExtractUint64(ref, 0), AssetCreator)' 'AssetParam(ExtractUint64(ref, 0), AssetManager)'
broken mutant-akita-social-plugin-up $lib '	if up {' '	if !up {'
broken mutant-akita-social-plugin-size $lib '	case anAsset:
		Assert(len(ref) == 8, badLength)' '	case anAsset:'
broken mutant-akita-social-plugin-total $lib 'Assert(total != 0, noAsset)' '_ = total'
broken mutant-akita-social-plugin-kind $lib 'Hash(sha256, Itob(kind)+ref)' 'Hash(sha256, ref+Itob(kind))'
broken mutant-akita-social-plugin-flip $lib 'if GetBit(vote, 64) == 0 {' 'if GetBit(vote, 64) != 0 {'
broken mutant-akita-social-plugin-joined $lib 'if joined || home == 0 {' 'if joined && false || home == 0 {'
broken mutant-akita-social-plugin-opts $lib '	if GetBit(answer, 0) == 0 {
		return 0
	}
' ''
broken mutant-akita-social-plugin-rule $lib '[50:58]' '[41:49]'
broken mutant-akita-social-plugin-first $lib 'return reactionCost + reactedCost' 'return reactionCost'
broken mutant-akita-social-plugin-back $lib 'wallet.Back(arg.Flag(2), arg.Number(1))' 'wallet.Back(!arg.Flag(2), arg.Number(1))'
broken mutant-akita-social-plugin-wall $lib 'Assert(second+2+count*17 == len(wall), "length of the lists")' ''
broken mutant-akita-social-plugin-dao $lib 'Assert(txn.Sender == dao.Home(dao.Wallet(Akita)), notDAO)' ''
values=()
