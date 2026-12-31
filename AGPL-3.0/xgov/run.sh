#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Derived from algorandfoundation/xgov-beta-sc, tags v1.0.0, v2.0.0, v3.0.0 and
# council-v1.1.2-mainnet. Copyright Algorand Foundation, the author that its
# pyproject.toml names. License: GNU Affero General Public License version 3
# (AGPL-3.0), see the file LICENSE. Changed on 2026-12-28: new script to test the ports.
#
# Usage: AGPL-3.0/xgov/run.sh <go-algorand root> <new report directory>
# Builds the originals and the ports, runs both programs on the ledger of the
# node, and compares the results with baseline.txt. ORIGINALS can name a
# directory that originals.sh has made. It needs about 5 GB of memory.
set -euo pipefail
umask 077
export LC_ALL=C GOWORK=off TEALGO_FALLBACK=refuse
export GOMAXPROCS="${GOMAXPROCS:-6}"
here=AGPL-3.0/xgov
root=$(cd "$(dirname "$0")/../.." && pwd)
node=$(cd "${1:?pass go-algorand root}" && pwd)
[[ -z "${ORIGINALS:-}" ]] || ORIGINALS=$(cd "$ORIGINALS" && pwd)
mkdir -- "${2:?pass a new report directory}"
out=$(cd "$2" && pwd)
cd "$root"
mkdir "$out"/{build,plain,v13,runs,runs/plain,runs/v13,logs,mutants,tests}

[[ -n "${ORIGINALS:-}" ]] || { "$here/originals.sh" "$out/originals"; ORIGINALS=$out/originals; }
export M1_BUILD="$out/build" XGOV_ORIGINALS="$ORIGINALS" GOAVM_ROOT="$root" M0_EVIDENCE="$out" M0_OUT="$out/runs"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo

# Each port with and without the optimizer for AVM 14, and for AVM 13. The
# ports import packages. A changed copy of one needs the module around it.
releases=(v1 v2 v3 council)
declare -A original=([council]=council-v1.1.2-mainnet/council/Council)
for v in v1 v2 v3; do original[$v]="$v.0.0/proposal/Proposal"; done
declare -A packages=([v1]="proposal/proposal.go" [v2]="proposal/proposal.go later/later.go" [council]="")
packages[v3]=${packages[v2]}
copy() { # a new tree for changes
  rm -rf "$out/tree"
  mkdir -p "$out/tree/$here"
  cp go.mod "$out/tree/"
  cp -r "$here"/{*.go,later,proposal} "$out/tree/$here/"
}
build() { # name, source
  "$out/tealgo" build -o "$out/build/$1" "$2"
  cp "$2" "$out/build/$1/source.go"
}
for v in "${releases[@]}"; do
  build "$v" "$here/$v.go"
  "$out/tealgo" build -o "$out/v13/$v" -avm 13 "$here/$v.go"
  cp "$here/$v.go" "$out/v13/$v/source.go"
  # Without the optimizer a Proposal needs one page more.
  copy
  sed -i '/^\/\/tealgo:app /s/extra=2/extra=3/' "$out/tree/$here/$v.go"
  "$out/tealgo" build -o "$out/plain/$v" -O 0 "$out/tree/$here/$v.go"
  cp "$out/tree/$here/$v.go" "$out/plain/$v/source.go"
done

# Broken copies. The named scenario must find each of them. The old text is in
# the port or in one of its packages. The harness takes a changed package from
# the build of the copy.
mutants=() port=v3
mutant() { # name, scenario, exact old text, new text
  local file source changed=
  copy
  # shellcheck disable=SC2086
  for file in "$port.go" ${packages[$port]}; do
    source=$(<"$here/$file")
    [[ "$source" == *"$3"* ]] || continue
    [[ -z "$changed" ]] || { echo "mutant $1 fits $changed and $file" >&2; exit 1; }
    changed=$file
    printf '%s\n' "${source/"$3"/"$4"}" >"$out/tree/$here/$file"
  done
  [[ -n "$changed" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  build "$port-$1" "$out/tree/$here/$port.go"
  mkdir -p "$out/build/$port-$1/$here"
  cp -r "$out/tree/$here/"{proposal,later} "$out/build/$port-$1/$here/"
  mutants+=("$port $1 $2")
}
# shellcheck source=mutants.sh
source "$here/mutants.sh"
rm -r "$out/tree"

cp tests/base/*_test.go tests/*_test.go "$out/tests/"
for file in "$here"/tests/*_test.go.txt; do cp "$file" "$out/tests/$(basename "$file" .txt)"; done
(cd "$node" && go test -mod=readonly -p "$GOMAXPROCS" -tags goavm_m0 -c -o "$out/xgov.test" "$out"/tests/*_test.go)
cd "$out"
status=0
suite() { # tests, name of the log
  ./xgov.test -test.v -test.timeout 240m -test.run "$1" >"logs/$2" 2>&1 || status=1
  grep -a '^--- PASS: ' "logs/$2" || { grep -a '_test.go:' "logs/$2" | cut -c1-400 | head -n 40 >&2; status=1; }
}
suite '^TestXgov' normal
M1_BUILD="$out/plain" M0_OUT="$out/runs/plain" suite '^TestXgov(V|Clear|Council$)' plain
M1_AVM=13 M1_BUILD="$out/v13" M0_OUT="$out/runs/v13" suite '^TestXgov(V|Clear|Council$)' v13
for each in "${mutants[@]}"; do
  read -r v name scenario <<<"$each"
  family=TestXgov${v^}
  M1_MUTANT="$v-$name" M0_OUT="$out/mutants" ./xgov.test -test.v -test.run "^$family\$/^scenarios\$/^$scenario\$" >"logs/$v-$name" 2>&1 || true
  # The comparison itself must object. A crash or a build error does not count.
  if grep -aq "^ *--- FAIL: $family/scenarios/$scenario " "logs/$v-$name" && ! grep -aq 'panic:' "logs/$v-$name"; then
    echo "--- CAUGHT: $v $name by $scenario" | tee -a caught
  else
    echo "mutant $v $name was not caught" >&2
    status=1
  fi
done

notice() { sed -n '3,6s/new script to test the ports/results of this script/p; 3,5p' "$root/$here/run.sh"; }
report() { # name of the log, prefix
  grep -ahoE '(v[123]|council): [0-9]+ groups, .*' "logs/$1" | sort | sed "s/^/$2/"
}
{
  notice
  for v in "${releases[@]}"; do
    size() { stat -c %s "$1/approval.bin"; }
    echo "$v: the port has $(size "build/$v") bytes, $(size "plain/$v") without the optimizer, $(size "v13/$v") for AVM 13," \
      "the original $(stat -c %s "$ORIGINALS/${original[$v]}.approval.bin")"
  done
  report normal ''
  report plain 'without the optimizer: '
  report v13 'AVM 13: '
  grep -ahoE 'v[123] [a-z]+(-[0-9]+)?: [0-9]+ groups with the Registry.*' logs/normal | sort | uniq
  sort caught
  (cd build && sha256sum {v1,v2,v3,council}/approval.bin {v1,v2,v3,council}/clear.bin)
} >summary.txt
{
  sed -n 2p "$root/$here/run.sh"
  notice
  printf '# release, method, calls, average cost of the original and of the port, highest of both, most that one call costs more\n'
  cat runs/{v1,v2,v3,council}.costs
} >costs.tsv
rm -r tests mutants
if [[ "${BASELINE:-check}" == write && "$status" == 0 ]]; then
  cp summary.txt "$root/$here/baseline.txt"
  cp costs.tsv "$root/$here/costs.tsv"
fi
diff -u "$root/$here/baseline.txt" summary.txt || status=1
diff -u "$root/$here/costs.tsv" costs.tsv || status=1
[[ "$status" == 0 ]] || exit "$status"
echo "The baseline is reproduced in $out"
