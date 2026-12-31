#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Replay the frozen EVM comparison on signed AVM 14 ledgers.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
GOAVM_ROOT=$(cd "$here/../.." && pwd)
vm=$(cd "${1:?pass the pinned go-algorand root with libsodium built}" && pwd)
history=$(cd "${2:?pass the pinned puya-sol root}/tests/chainwide-historical-diff" && pwd)
export GOAVM_ROOT GOWORK=off M1_AVM=14 CTF_CASE="$history/cases/cd_pm_ctf"
(cd "$history" && sha256sum -c "$here/inputs.sha256")
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/ctf.XXXXXXXX")
trap 'rm -rf -- "$out"' EXIT
export M1_BUILD="$out/build" M0_OUT="$out/runs"
cd "$GOAVM_ROOT"
mkdir "$out/tests" "$M1_BUILD" "$M0_OUT"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp "$here/tests/ledger_test.go.txt" "$out/tests/conditional_test.go"
cp "$here/../../tests/solidity/metrics_test.go.txt" "$out/tests/metrics_test.go"
go run github.com/AlgoNode/tealgo/cmd/tealgo build -o "$M1_BUILD/conditional" -avm 14 "$here/conditional.go"
cp "$here/conditional.go" "$M1_BUILD/conditional/source.go"
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
(cd "$out" && ./check -test.v -test.run '^TestConditional(Replay|History)$')
