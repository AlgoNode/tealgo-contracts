# SPDX-License-Identifier: LicenseRef-Akita-BSL
# Quotes the Akita smart contracts, Copyright © 2025, Akita.
# License: Akita Business Source License, see the file LICENSE of this
# project. No warranty.
#
# shellcheck shell=bash
#
# Part of tests/run.sh: the builds of the ports of the Akita contracts for posts,
# subscriptions, sales and raffles, and broken copies of them.
akita() { # port, -D options
  local name=${1//\//-}
  build "akita-$name" "Akita-BSL/akita/$1.go" "${@:2}"
  older "akita-$name" "Akita-BSL/akita/$1.go" "${@:2}"
}
parallel akita
akita moderation
akita graph
akita impact
akita marketplace
akita raffle
akita subscriptions1 -D RELEASE=1
akita subscriptions2 -D RELEASE=2
akita social1 -D RELEASE=1
akita social2 -D RELEASE=2

# A broken copy lies in $out and imports the packages from there.
settle
cp go.mod "$out/"
mkdir -p "$out/Akita-BSL/akita"
cp -r Akita-BSL/akita/*/ "$out/Akita-BSL/akita/"
port=Akita-BSL/akita/moderation test=TestM1AkitaModeration
mutant mutant-akita-mod-exists 'base.Check(!banned.Exists(address_), "EBAN")' ''
mutant mutant-akita-mod-code '"NBAN"' '"EBAN"'
mutant mutant-akita-mod-late 'until > global.LatestTimestamp' 'until >= global.LatestTimestamp'
mutant mutant-akita-mod-kept $'\tif !updateFlags {\n\t\tflags = post.ModeratorFlags\n\t}\n' ''
mutant mutant-akita-mod-bit 'post.AgainstPolicy >= 0x80' 'post.AgainstPolicy != 0'
mutant mutant-akita-mod-flag 'applyModeration(ref, true, false, 0, false)' 'applyModeration(ref, true, true, 0, false)'
mutant mutant-akita-mod-dao $'\tbase.ByDAO()\n\tbase.Check(actions.Exists(actionAppID), "EACT")' $'\tbase.Check(actions.Exists(actionAppID), "EACT")\n\tbase.ByDAO()'
port=Akita-BSL/akita/graph test=TestM1AkitaGraph
mutant mutant-akita-graph-self 'base.Check(sender != who, "SFLW")' ''
mutant mutant-akita-graph-gate 'gateTxn).NumAppArgs == 4' 'gateTxn).NumAppArgs >= 4'
mutant mutant-akita-graph-side 'base.Exists(blk(who, sender))' 'base.Exists(blk(sender, who))'
mutant mutant-akita-graph-order $'\tnotBanned()\n\tbase.Check(txn.Sender != address_, "SBLK")' $'\tbase.Check(txn.Sender != address_, "SBLK")\n\tnotBanned()'
mutant mutant-akita-graph-count 'meta.FollowerIndex, meta.FollowerCount-1' 'meta.FollowerIndex-1, meta.FollowerCount-1'
mutant mutant-akita-graph-refund 'base.Refund(base.BlocksMBR)' 'base.Refund(base.FollowsMBR)'
mutant mutant-akita-graph-bit 'Automated < 0x80' 'Automated == 0'
mutant mutant-akita-graph-kept $'\tdelete(follows, key)\n' ''
port=Akita-BSL/akita/impact test=TestM1AkitaImpact
mutant mutant-akita-impact-stale 'info.LastPayment > previous' 'info.LastPayment >= previous-60'
mutant mutant-akita-impact-donation ' || info.ServiceID == 0' ''
mutant mutant-akita-impact-negative 'impact > votes' 'impact > votes+1'
mutant mutant-akita-impact-month 'age < thirtyDays' 'age <= thirtyDays'
mutant mutant-akita-impact-zero 'one != AddressBytes(Zero()) && ' ''
mutant mutant-akita-impact-flag 'Encode(inheritRoot)' 'Encode(inheritRoot >= 0x80)'
mutant mutant-akita-impact-order $'\tmodifiers[subscriptionIndex] = newModifier\n\tbase.Paid(payment, modifierMBR)' $'\tbase.Paid(payment, modifierMBR)\n\tmodifiers[subscriptionIndex] = newModifier+1'
mutant mutant-akita-impact-least $'\tif total == 0 {\n\t\treturn 1\n\t}\n' ''
mutant mutant-akita-impact-changed 'base.Check(meta.NFDTimeChanged == changedAt(meta.NFD), "CNFD")' ''
port=Akita-BSL/akita/marketplace test=TestM1AkitaMarketplace
mutant mutant-akita-market-price 'minPrice = 4' 'minPrice = 5'
mutant mutant-akita-market-escrow $' + escrowCost(sale.PaymentAsset) + global.MinBalance + joins + payouts\n\tbase.Paid(payment, total)\n\tbase.Check' $' + global.MinBalance + joins + payouts\n\tbase.Paid(payment, total)\n\tbase.Check'
mutant mutant-akita-market-seller 'base.Check(Group(assetXfer).Sender == txn.Sender, "IPAY")' ''
mutant mutant-akita-market-gate 'base.Check(gateOf(id) == 0, "HGTE")' ''
mutant mutant-akita-market-origin 'base.OriginOf(wallet)' 'base.OriginOf(0)'
mutant mutant-akita-market-order $'\tisListing(id)\n\tfunder := factory.FunderOf(id)' $'\tfunder := factory.FunderOf(id)\n\tisListing(id)'
mutant mutant-akita-market-funder 'Amount: funder.Amount, Fee' 'Amount: funder.Amount+1, Fee'
mutant mutant-akita-market-joined '!base.Joined(escrow.Account(), asset_)' 'asset_ != 0'
mutant mutant-akita-market-double $'\t\tjoins *= 2\n' ''
port=Akita-BSL/akita/raffle test=TestM1AkitaRaffleFactory
mutant mutant-akita-raffle-fee 'base.Listed("nft_fees", 11)' 'base.Listed("nft_fees", 12)'
mutant mutant-akita-raffle-payout $'\t\tif !isPrizeBox {\n\t\t\tpayouts += disbursement\n\t\t}\n' ''
mutant mutant-akita-raffle-amount 'Assert(Group(assetXfer).AssetAmount > 0, "asset amount")' ''
mutant mutant-akita-raffle-creator 'Assert(creator == app.Address, "not a raffle")' '_ = creator'
mutant mutant-akita-raffle-owner 'factory.PrizeBoxOwner(box) == AddressBytes(app.Address)' 'len(factory.PrizeBoxOwner(box)) > 0'
mutant mutant-akita-raffle-order $'\tjoin(id, prize)\n\titxn.Submit(itxn.AssetTransfer{Asset: prize' $'\titxn.Submit(itxn.AssetTransfer{Asset: prize'
mutant mutant-akita-raffle-pages 'ExtraProgramPages:      2' 'ExtraProgramPages:      3'
mutant mutant-akita-raffle-funder 'Account: Group(payment).Sender' 'Account: txn.Sender'
# shared puts a fault into a file of a package that both releases import.
shared() { # name, package/file, exact old text, new text
  local path=Akita-BSL/akita/${2/\//contract\/}.go file source changed arm
  local tree=$work # of its own, since the file is one of all these copies
  cp -r "$out/go.mod" "$out/Akita-BSL" "$tree/"
  file=$tree/$path
  source=$(<"$file")
  changed=${source/"$3"/"$4"}
  [[ "$changed" != "$source" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  printf '%s\n' "$changed" >"$file"
  mutant "$1" 'func Clear() {}' 'func Clear() { }'
  for arm in build plain; do # the tests look for the changed file there
    [[ -d "$out/$arm/$1" ]] || continue
    mkdir -p "$out/$arm/$1/${path%/*}"
    cp "$file" "$out/$arm/$1/$path"
  done
}
parallel shared
port=Akita-BSL/akita/subscriptions1 test=TestM1AkitaSubscriptions1 values=(-D RELEASE=1)
shared mutant-akita-subs1-between subscription/service 'Assert(Group(i).ApplicationArgs[0] == Selector("setServiceDescription(uint64,byte[])void"), "call order")' ''
shared mutant-akita-subs1-join subscription/service $'\t\t\t\trequired += global.AssetOptInMinBalance\n' ''
shared mutant-akita-subs1-escrow income/income 'Assert(id == stored, "wrong escrow")' '_ = stored'
port=Akita-BSL/akita/subscriptions2 test=TestM1AkitaSubscriptions2 values=(-D RELEASE=2)
mutant mutant-akita-subs2-short $'\tsubscription.IsShort(offset, data)\n' ''
shared mutant-akita-subs2-due subscription/subscribe 'sub.LastPayment >= windowStart(sub)' 'sub.LastPayment > windowStart(sub)'
shared mutant-akita-subs2-streak subscription/subscribe 'sub.LastPayment < last {' 'sub.LastPayment <= last {'
shared mutant-akita-subs2-passes subscription/subscribe 'number(service, atPasses) >= len(addresses)' 'number(service, atPasses)+1 >= len(addresses)'
shared mutant-akita-subs2-payout subscription/subscribe 'release != 1 && sub.ServiceID != 0' 'release == 1 && sub.ServiceID != 0'
shared mutant-akita-subs2-gate subscription/subscribe 'income.Check(txn.ApplicationArgs[0] == Selector(gatedTrigger), "ISEQ")' ''
shared mutant-akita-subs2-least subscription/fees 'ExtractUint64(list, 8), 2)' 'ExtractUint64(list, 8), 1)'
shared mutant-akita-subs2-order subscription/subscribe $'\tcanPay(amount, interval)\n\twithoutGate(recipient, serviceID)\n\treturn createSubscription' $'\twithoutGate(recipient, serviceID)\n\tcanPay(amount, interval)\n\treturn createSubscription'
shared mutant-akita-subs2-code subscription/service 'income.Check(statusOf(service) == statusPaused, "SNPA")' 'income.Check(statusOf(service) == statusPaused, "SNAC")'
port=Akita-BSL/akita/social1 test=TestM1AkitaSocial1 values=(-D RELEASE=1)
shared mutant-akita-social1-order social/posts $'\tif release == 1 {\n\t\tisOfKind(kind, isReply)\n\t}\n' ''
shared mutant-akita-social1-tax social/votes 'tipWith(creator, tax)' 'tipCreator(creator, tax)'
shared mutant-akita-social1-score social/users 'return points - voted' 'return points'
port=Akita-BSL/akita/social2 test=TestM1AkitaSocial2 values=(-D RELEASE=2)
shared mutant-akita-social2-late social/posts 'global.LatestTimestamp-timestamp <= ledger.Minute' 'global.LatestTimestamp-timestamp <= ledger.Minute+1'
shared mutant-akita-social2-gate social/posts 'income.Check(metas.Part(who).AddressGateID == 0, "HGTE")' ''
shared mutant-akita-social2-edit social/posts 'len(content) <= lengthOf(kind)' 'len(content) <= 100'
shared mutant-akita-social2-wall social/posts 'if id != 0 {' 'if id != 0 && terms.UsePayWall {'
shared mutant-akita-social2-day social/users 'today-ledger.Day > last' 'today-ledger.Day >= last'
shared mutant-akita-social2-tie social/votes $'\t\tcase weight == old.Count:\n\t\t\tsum = Votes{Count: 0, IsNegative: false}\n' ''
shared mutant-akita-social2-self social/votes 'income.Check(txn.Sender != creator, "SVOT")' ''
shared mutant-akita-social2-back social/votes 'updateVotes(post, !wasUp, ExtractUint64(old, 0))' ''
shared mutant-akita-social2-rank social/users 'rank > 1' 'rank > 0'
shared mutant-akita-social2-wallet income/income 'Amount: remainder,' 'Amount: remainder + 1,'
values=()
settle
rm -r "$out/go.mod" "$out/Akita-BSL"
