#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Rebuild the EVM comparison and the independent signed TealGo replay.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
GOAVM_ROOT=$(cd "$here/../.." && pwd)
vm=$(cd "${1:?pass the pinned go-algorand root with libsodium built}" && pwd)
history=$(cd "${2:?pass the pinned puya-sol root}/tests/chainwide-historical-diff" && pwd)
solc=$(realpath "${3:?pass the Linux amd64 solc 0.8.39 binary}")
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/uniswap.XXXXXXXX")
trap 'rm -rf -- "$out"' EXIT
export GOAVM_ROOT GOWORK=off M1_AVM=14 M1_BUILD="$out/build" M0_OUT="$out/runs" UNI="$out"

bash "$here/reference.sh" "$history" "$solc" "$out"
cd "$GOAVM_ROOT"
mkdir "$out/tests" "$M1_BUILD" "$M0_OUT"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp "$here/tests/ledger_test.go.txt" "$out/tests/uniswap_test.go"
cp "$here/tests/contracts_test.go.txt" "$out/tests/contracts_test.go"
cp "$here/tests/history_test.go.txt" "$out/tests/history_test.go"
export UNI_HISTORY="$history/univ2"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
for app in pair factory router01 weth flash_receiver history_token uniswap; do
  "$out/tealgo" build -o "$M1_BUILD/$app" -avm 14 "$here/$app.go"
  cp "$here/$app.go" "$M1_BUILD/$app/source.go"
done
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
echo 'Native contracts and signed multi-application history'
(cd "$out" && ./check -test.v -test.run '^TestUniswap(Contracts|History)$')
echo 'Legacy single-application adapter regression only'
(cd "$out" && ./check -test.v -test.run '^TestUniswap$')
