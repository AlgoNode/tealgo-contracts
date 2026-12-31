#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Build the cooperating apps into private scratch space and run only signed
# ledger integration tests. No replay adapters or historical rows are loaded.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
vm=$(cd "${1:?pass pinned go-algorand with libsodium built}" && pwd)
family=$(cd "$2" && pwd)
shift 2
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/apps.XXXXXXXX")
trap 'rm -r -- "$out"' EXIT
GOAVM_ROOT=$(cd "$here/../.." && pwd)
export GOAVM_ROOT GOWORK=off M1_AVM=14 M1_BUILD="$out/build" M0_OUT="$out/runs"
cd "$GOAVM_ROOT"
mkdir "$out/tests" "$M1_BUILD" "$M0_OUT"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp "$here/apps_test.go.txt" "$out/tests/apps_test.go"
cp "$family/tests/full_test.go.txt" "$out/tests/full_test.go"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
for source in "$here/../../Apache-2.0/cctp/Token.go" "$@"; do
  name=$(basename "$source" .go)
  "$out/tealgo" build -o "$M1_BUILD/$name" -avm 14 "$source"
  cp "$source" "$M1_BUILD/$name/source.go"
done
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
(cd "$out" && ./check -test.v -test.run '^TestFull')
