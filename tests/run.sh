#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Usage: tests/run.sh <go-algorand root> <evidence directory> <new report directory> <project>...
# Compares the ports of some projects, such as MIT/reti, with their
# originals for AVM 14, and then broken copies of the ports, which must fail.
# The evidence directory has the original programs in audit/programs, each under
# the SHA-256 of its bytes. The README of a project lists them. TEALGO names a
# compiler, or else the one of go.mod is built. ALL=1 compiles all tests of this
# repository together, for a project that needs more than its own. JOBS sets how many tests run at a time.
#
# The tests extend a package of go-algorand, so they are compiled inside its
# module. That node is under the AGPL-3.0, and so is the test program that comes
# out. It stays in the report directory. Do not distribute it with other terms.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
export LC_ALL=C GOWORK=off
root=$(cd "$(dirname "$0")/.." && pwd)
vm=$(cd "${1:?pass go-algorand root}" && pwd)
M0_EVIDENCE=$(cd "${2:?pass evidence directory}" && pwd)
: "${4:?pass a project}"
mkdir -- "${3:?pass a new directory for the report}"
out=$(cd "$3" && pwd)
projects=("${@:4}")
unset M1_AVM M1_MUTANT M1_FIRST BENCH_ARM # they select other runs of the same tests
export GOAVM_ROOT="$root" M0_EVIDENCE M1_BUILD="$out/build" M0_OUT="$out/runs"
mkdir "$out"/{build,plain,v13,runs,logs,tests,work,copies}
cd "$root"
if [[ -n "${TEALGO:-}" ]]; then cp "$TEALGO" "$out/tealgo"; else go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo; fi

# The scripts of the projects belong to a larger run, which also builds without
# the optimizer and for AVM 13 and does several builds at a time. These are its
# functions for one program at a time.
# shellcheck disable=SC2034
work=$out/work mutants=() values=()
build() { # name, source, -D options
  "$out/tealgo" build -o "$out/build/$1" "${@:3}" "$2"
  cp "$2" "$out/build/$1/source.go"
  mkdir -p "$out/plain/$1"
}
older() { :; }
legacy() { :; }
settle() { :; }
parallel() { :; }
each() { # sources
  local file
  for file; do build "$(basename "$file" .go)" "$file"; done
}
mutant() { # name, exact old text, new text
  local text changed at=${tree:-$out}
  # shellcheck disable=SC2154
  text=$(<"$port.go")
  changed=${text/"$2"/"$3"}
  [[ "$changed" != "$text" ]] || { echo "mutant $1 changes nothing" >&2; exit 1; }
  printf '%s\n' "$changed" >"$at/$1.go"
  build "$1" "$at/$1.go" "${values[@]}"
  rm "$at/$1.go"
  mutants+=("$1 $test 14")
}

sources=(tests/base/*_test.go tests/*_test.go)
for project in "${projects[@]}"; do
  project=${project%/}
  [[ $project == */* && -d $project/tests ]] || { echo "$project is no project with ledger tests" >&2; exit 2; }
  # The scripts of the Solidity ports run by themselves.
  [[ ! -f $project/run.sh || $(head -n 1 "$project/run.sh") != '#!'* ]] || { echo "run $project/run.sh by itself, see its README" >&2; exit 2; }
  sources+=("$project"/tests/*_test.go)
  sed -nE 's/^func (TestM1[A-Za-z0-9_]*)\(t \*testing\.T\).*/\1/p; s/^\tclears\["(\w+)"\].*/\1/p' "$project"/tests/*_test.go >>"$out/names"
  for script in "$project"/run.sh "$project"/*/run.sh "$project"/social.sh; do
    # shellcheck source=/dev/null
    [[ ! -f $script ]] || source "$script"
  done
done
mapfile -t mutants < <(printf '%s\n' "${mutants[@]}" | grep ' 14$') # not those for AVM 13
sort -u "$out/names" -o "$out/names"
if [[ -n "${ALL:-}" ]]; then sources=(tests/base/*_test.go tests/*_test.go */*/tests/*_test.go); fi
cp "${sources[@]}" "$out/tests/"
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)

cd "$out"
status=0
# shellcheck disable=SC2016
xargs -P "${JOBS:-2}" -I{} bash -c './check -test.v -test.run "^$1\$" >"logs/$1" 2>&1' _ {} <names || true
while read -r name; do
  grep -a "^--- PASS: $name " "logs/$name" || { tail -n 40 "logs/$name" >&2; status=1; }
done <names
# shellcheck disable=SC2016
printf '%s\n' "${mutants[@]}" | xargs -P "${JOBS:-2}" -L 1 bash -c '
  mkdir "copies/$1"
  M1_MUTANT=$1 M0_OUT="$PWD/copies/$1" ./check -test.v -test.run "^$2\$" >"logs/$1" 2>&1' _ || true
for each in "${mutants[@]}"; do
  read -r name test _ <<<"$each"
  # The comparison itself must object. A crash or a missing file does not count.
  if ! grep -aq "^--- FAIL: $test " "logs/$name" ||
    sed 's/logic eval error: [a-z ]*program too long//g' "logs/$name" | grep -aE 'panic:|DEADLOCK|no such file|program too long' >/dev/null; then
    echo "the broken copy $name was not noticed" >&2
    status=1
  fi
done
grep -ahoE '[a-zA-Z0-9-]+: [0-9]+ groups, .*' logs/TestM1* | sort || true
rm -r check tests copies work plain v13
[[ $status == 0 ]] || { echo "see the logs in $out" >&2; exit 1; }
echo "$(wc -l <names) tests passed and ${#mutants[@]} broken copies failed, as they must. See $out"
