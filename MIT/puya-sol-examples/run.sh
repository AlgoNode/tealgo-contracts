#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Usage: MIT/puya-sol-examples/run.sh <pinned go-algorand root with libsodium built>
# Runs the ten examples on local ledgers for AVM 13 and 14 and compares them with
# values written by hand. puyasol/run.sh compares them with the originals.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
GOAVM_ROOT=$(cd "$here/../.." && pwd)
vm=$(cd "${1:?pass the pinned go-algorand root with libsodium built}" && pwd)
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/examples.XXXXXXXX")
trap 'rm -rf -- "$out"' EXIT
export GOAVM_ROOT GOWORK=off
cd "$GOAVM_ROOT"
mkdir "$out/tests"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp "$here/tests/ledger_test.go.txt" "$out/tests/examples_test.go"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
for v in 13 14; do
  export M1_AVM=$v M1_BUILD="$out/$v" M0_OUT="$out/$v/runs"
  mkdir -p "$M0_OUT/TestStdlibExamples"
  for file in "$here"/*.go; do
    name=$(basename "$file" .go)
    "$out/tealgo" build -o "$M1_BUILD/$name" -avm "$v" "$file"
    cp "$file" "$M1_BUILD/$name/source.go"
  done
  (cd "$out" && ./check -test.v -test.run '^TestStdlibExamples$')
done
