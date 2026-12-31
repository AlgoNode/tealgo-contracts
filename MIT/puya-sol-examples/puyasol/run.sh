#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Usage: MIT/puya-sol-examples/puyasol/run.sh <pinned go-algorand root with libsodium built> [directory of build.sh]
# Give the same groups to the ten examples and to the programs that puya-sol
# makes of the originals, then to broken copies of the examples. Without the
# directory the comparison is skipped. PUYASOL_PROGRAMS names finished programs
# of compile.sh instead. PUYASOL_JOBS sets how many copies run at a time, 2 by
# default. PUYASOL_UPDATE=1 records new figures.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
export GOAVM_ROOT="$(cd "$(dirname "$0")/../../.." && pwd)" GOWORK=off
vm=$(cd "${1:?pass the pinned go-algorand root with libsodium built}" && pwd)
if [[ -z "${2:-}${PUYASOL_PROGRAMS:-}" ]]; then
  echo 'SKIPPED: the comparison with puya-sol. It needs the build of MIT/puya-sol-examples/puyasol/build.sh'
  exit 0
fi
here="$GOAVM_ROOT/MIT/puya-sol-examples/puyasol"
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/puyasol.XXXXXXXX")
trap 'rm -rf -- "$out"' EXIT
if [[ -n "${2:-}" ]]; then
  "$here/compile.sh" "$2" "$out/programs" >"$out/compile.log" || { cat "$out/compile.log" >&2; exit 1; }
  PUYASOL_PROGRAMS="$out/programs"
fi
(cd "$PUYASOL_PROGRAMS" && sha256sum --quiet -c "$here/programs.sha256")
export PUYASOL_PROGRAMS out
cd "$GOAVM_ROOT"
mkdir "$out/tests"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp MIT/puya-sol-examples/tests/ledger_test.go.txt "$out/tests/examples_test.go"
cp "$here/ledger_test.go.txt" "$out/tests/puyasol_test.go"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
lazy=$(command -v eatmydata || true)
export lazy

build() { # source directory, output directory, AVM, contracts
  local from=$1 to=$2 v=$3 name
  shift 3
  mkdir -p "$to/runs"
  for name in "$@"; do
    "$out/tealgo" build -o "$to/$name" -avm "$v" "$from/$name.go" || return
    cp "$from/$name.go" "$to/$name/source.go"
  done
}
check() { # build directory, AVM, test
  (cd "$out" && M1_AVM=$2 M1_BUILD="$1" M0_OUT="$1/runs" $lazy ./check -test.v -test.run "$3" 2>&1)
}
export -f build check

for v in 13 14; do
  build MIT/puya-sol-examples "$out/$v" "$v" counter admin issuer bitmath staged wire tally lowfee hashlock callone
  check "$out/$v" "$v" '^TestPuyaSol' | tee "$out/log$v"
  [[ ${PIPESTATUS[0]} == 0 ]]
  sed -nE "s/^ *[a-z_]*\.go:[0-9]+: (FIGURES|EVALUATIONS|UNREACHED) /AVM $v \1 /p" "$out/log$v" >>"$out/figures.txt"
done
if [[ -n "${PUYASOL_UPDATE:-}" ]]; then cp "$out/figures.txt" "$here/figures.txt"; fi
diff "$here/figures.txt" "$out/figures.txt"
# shellcheck source=MIT/puya-sol-examples/puyasol/faults.sh
source "$here/faults.sh"
