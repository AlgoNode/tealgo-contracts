#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Replay only local pinned inputs. fetch.sh is a separate, optional network step.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
vm=$(cd "${1:?pass pinned go-algorand with libsodium built}" && pwd)
history=$(cd "${2:?pass pinned puya-sol}/tests/chainwide-historical-diff" && pwd)
circle=$(cd "${3:?pass pinned Circle checkout with libraries}" && pwd)
solc=$(realpath "${4:?pass solc 0.7.6}")
stubc=$(realpath "${5:?pass solc 0.8.39}")
data=$(cd "${6:?pass the directory with v1.json and v2.json}" && pwd)
(cd "$data" && sha256sum -c "$here/history.sha256")
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/cctp.XXXXXXXX")
trap 'rm -r -- "$out"' EXIT
GOAVM_ROOT=$(cd "$here/../.." && pwd)
export GOAVM_ROOT GOWORK=off M1_AVM=14 M1_BUILD="$out/build" M0_OUT="$out/runs" CCTP="$out"
cd "$out"
"$here/compile.sh" "$history" "$circle" "$solc" "$stubc"
grep 'bin$' "$here/reference.sha256" | sha256sum -c -
(cd "$here/reference" && go test -mod=readonly . && go build -mod=readonly -o "$out/reference" .)
for v in 1 2; do
  for mode in history rollback domain; do
    ./reference "$out" "$history" "$data/v$v.json" "$mode" > "$v-$mode.jsonl"
  done
done
grep 'jsonl$' "$here/reference.sha256" | sha256sum -c -
cd "$GOAVM_ROOT"
mkdir "$out/tests" "$M1_BUILD" "$M0_OUT"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
case ${7:---apps} in
  --apps)
    cp "$here/../../tests/solidity/apps_test.go.txt" "$out/tests/apps_test.go"
    cp "$here/tests/full_test.go.txt" "$out/tests/full_test.go"
    cp "$here/tests/history_test.go.txt" "$out/tests/history_test.go"
    sources=(Token {MessageTransmitter,TokenMinter,TokenMessenger}{,V2})
    tests='^TestCircle(ABI|History)$'
    ;;
  --legacy)
    cp "$here/tests/ledger_test.go.txt" "$out/tests/cctp_test.go"
    cp "$here/../../tests/solidity/metrics_test.go.txt" "$out/tests/metrics_test.go"
    sources=(cctp)
    tests='^TestCCTP$'
    ;;
  *) echo 'expected --apps or --legacy' >&2; exit 1 ;;
esac
for name in "${sources[@]}"; do
  source="$here/$name.go"
  "$out/tealgo" build -o "$M1_BUILD/$name" -avm 14 "$source"
  cp "$source" "$M1_BUILD/$name/source.go"
done
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
(cd "$out" && ./check -test.v -test.run "$tests")
