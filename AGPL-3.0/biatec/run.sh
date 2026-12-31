# SPDX-License-Identifier: AGPL-3.0-only
# Derived from Biatec CLAMM of Biatec, github.com/scholtz/BiatecCLAMM.
# License: GNU Affero General Public License version 3 (AGPL-3.0) with additional
# terms, see the notices of the ports and of the packages beside this file.
# shellcheck shell=bash disable=SC2154
#
# Part of tests/run.sh: broken copies of the three ports of Biatec. They share
# packages, so a copy is a module of its own.
each AGPL-3.0/biatec/{biatec,biatec0604,biatecprovider}.go
altered() { # name, file, exact old text, new text
  local tree=$work/biatec here=AGPL-3.0/biatec source changed arm
  mkdir -p "$tree/$here"
  cp go.mod "$tree/"
  cp -r "$here"/{common,pool,"$port.go"} "$tree/$here/"
  source=$(<"$here/$2")
  changed=${source/"$3"/"$4"}
  [[ "$changed" != "$source" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  printf '%s\n' "$changed" >"$tree/$here/$2"
  build "$1" "$tree/$here/$port.go"
  for arm in build plain; do
    [[ -d "$out/$arm/$1" ]] || continue # the pools are too large without the optimizer
    mkdir -p "$out/$arm/$1/$here"
    cp -r "$tree/$here/"{common,pool} "$out/$arm/$1/$here/"
  done
  mutants+=("$1 $test 14")
  # The pools again for AVM 13.
  if [[ "$port" != biatecprovider ]]; then
    if "$out/tealgo" build -o "$out/v13/$1" -avm 13 "$tree/$here/$port.go" 2>"$out/v13/$1.refused"; then
      rm "$out/v13/$1.refused"
      cp "$tree/$here/$port.go" "$out/v13/$1/source.go"
      mkdir -p "$out/v13/$1/$here"
      cp -r "$tree/$here/"{common,pool} "$out/v13/$1/$here/"
      mutants+=("$1 $test 13")
    elif [[ "$1" != mutant*-limit ]] || ! grep -q 'E_TARGET: an operand of bsqrt ' "$out/v13/$1.refused"; then
      cat "$out/v13/$1.refused" >&2 # only without that check can an operand be too long
      exit 1
    fi
  fi
  rm -r "$tree"
}
parallel altered

port=biatec test=TestM1Biatec
altered mutant-truncate pool/formulas.go 'low * high / One() * in / One()' 'low * high * in / One() / One()'
altered mutant-split pool/pool.go 'gain * (One() - cut) / One()' 'gain - gain*cut/One()'
altered mutant-limit pool/formulas.go 'limit(base * d)' 'base * d'
altered mutant-drop pool/pool.go 'a*b+a+b' 'a*b+a'
altered mutant-exact pool/pool.go 'sent >= least' 'sent > least'
altered mutant-topup common/common.go 'Fee: 0, ApprovalProgram' 'Fee: itxn.DefaultFee(), ApprovalProgram'
altered mutant-before biatec.go $'pool.SamePool(a, b, lp)\n\tpool.Executive(config, true)' $'pool.Executive(config, true)\n\tpool.SamePool(a, b, lp)'
altered mutant-side biatec.go 'pool.Backed(b, "b", pool.Held("bb"))' 'pool.Backed(b, "b", pool.Held("ab"))'
altered mutant-scratch pool/pool.go 'ScratchPut(255, user)' '_ = user'
port=biatec0604 test=TestM1Pool0604
altered mutant-pool0604-limit pool/formulas.go 'limit(base * d)' 'base * d'
altered mutant-pool0604-order biatec0604.go 'Assert(a < b, "asset order")' 'Assert(a > 0, "asset order")'
altered mutant-pool0604-name biatec0604.go 'return "Algo"' 'return "Voi"'
altered mutant-pool0604-part biatec0604.go 'part = y * after / pool.Held("bb")' 'part = y * after / pool.Held("ab")'
altered mutant-pool0604-fees biatec0604.go 'out+pool.Held("Lu"), added)' 'out, added)'
altered mutant-pool0604-gap biatec0604.go 'next -= gap' 'next += gap'
altered mutant-pool0604-most biatec0604.go 'next > pool.Zero() && next < added' 'next > pool.Zero()'
altered mutant-pool0604-least biatec0604.go 'amount == 0 && share > pool.Zero()' 'false'
altered mutant-pool0604-nothing biatec0604.go 'empty || sentA > 0 || sentB > 0' 'empty || sentA > 0 || sentB > sentB'
altered mutant-pool0604-side biatec0604.go $'\tpool.Backed(b, "b", pool.Held("bb"))\n' ''
altered mutant-pool0604-lists biatec0604.go $'\t\tAssert(!lists, "lists")\n' ''
altered mutant-pool0604-account biatec0604.go 'InnerAppend(Accounts, AsAddress(accounts))' '_ = accounts'
altered mutant-pool0604-scratch biatec0604.go 'ScratchPut(255, call)' '_ = call'
altered mutant-pool0604-before biatec0604.go \
  $'x := pool.Held("ab") - first\n\ty := pool.Held("bb") - second' \
  $'y := pool.Held("bb") - second\n\tx := pool.Held("ab") - first'
port=biatecprovider test=TestM1PoolProvider
altered mutant-provider-turn biatecprovider.go 'if time == 0 {' 'if turn == 0 {'
altered mutant-provider-average biatecprovider.go 'MulWide(volume, word(now, 32))' 'MulWide(all, word(now, 32))'
altered mutant-provider-carry biatecprovider.go $'\t\t\thigh++\n' $'\t\t\t_ = 1\n'
altered mutant-provider-net biatecprovider.go 'netB := amountB - feeB' 'netB := amountB - feeA'
altered mutant-provider-before biatecprovider.go 'Itob(time) + before' 'Itob(time) + Extract(now+before, 0, numbers)'
altered mutant-provider-price biatecprovider.go 'price = Btoi(BoxExtract(total, 24, 8))' '_ = BoxExtract(total, 24, 8)'
altered mutant-provider-ring biatecprovider.go 'if n > 10 {' 'if n > 9 {'
altered mutant-provider-class biatecprovider.go 'Assert(class <= 4, ErrClass)' 'Assert(class <= 5, ErrClass)'
altered mutant-provider-seed biatecprovider.go 'seed.Amount >= 5_000_000' 'seed.Amount >= 4_999_999'
altered mutant-provider-boxes biatecprovider.go 'found && offset == 0' 'found'
altered mutant-provider-twice biatecprovider.go $'\tAssert(!found, "settings are registered")\n' ''
altered mutant-provider-caller biatecprovider.go 'Assert(pool == app.CallerID, "pool only")' 'Assert(pool > 0, "pool only")'
altered mutant-provider-paused biatecprovider.go 'byUpdater(common.Number(1), false)' 'byUpdater(common.Number(1), true)'
altered mutant-provider-name biatecprovider.go 'len(name) >= 2 &&' 'len(name) > 2 &&'
altered mutant-provider-range biatecprovider.go 'Itob(low), Itob(high)' 'Itob(high), Itob(low)'
# Only the state that is read first differs here.
altered mutant-provider-order biatecprovider.go \
  $'a := common.Setting(pool, "a")\n\tb := common.Setting(pool, "b")' \
  $'b := common.Setting(pool, "b")\n\ta := common.Setting(pool, "a")'
