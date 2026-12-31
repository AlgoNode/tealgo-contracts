#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Execute the three-contract fixture entirely in local ledgers.
set -euo pipefail
export TEALGO_FALLBACK=refuse
umask 077
here=$(cd "$(dirname "$0")" && pwd)
vm=$(cd "${1:?pass pinned go-algorand with libsodium built}" && pwd)
history=$(cd "${2:?pass pinned puya-sol}/tests/chainwide-historical-diff" && pwd)
solc=$(realpath "${3:?pass Linux amd64 solc 0.8.20}")
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/sp1.XXXXXXXX")
trap 'rm -r -- "$out"' EXIT
GOAVM_ROOT=$(cd "$here/../.." && pwd)
export GOAVM_ROOT GOWORK=off M1_AVM=14 M1_BUILD="$out/build" M0_OUT="$out/runs" SP1="$out"
export SP1_VERIFIER_SRC="$history/cases/zk_sp1_groth16_joint/deps/dep_b69f2584/src/src/v6.1.0"
cd "$out"
"$here/compile.sh" "$history" "$solc"
grep 'bin$' "$here/reference.sha256" | sha256sum -c -
(cd "$here/reference" && go test -mod=readonly . && go build -mod=readonly -o "$out/reference" .)
./reference "$history/cases/zk_sp1_groth16_joint/case.json" inherited.json > campaign.json
sha256sum -c "$here/reference.sha256"
sha256sum -c "$here/inherited.sha256"
cd "$GOAVM_ROOT"
mkdir "$out/tests" "$M1_BUILD" "$M0_OUT"
cp tests/base/*_test.go tests/*_test.go "$out/tests/"
cp "$here/tests/ledger_test.go.txt" "$out/tests/sp1_test.go"
cp "$here/../../tests/solidity/metrics_test.go.txt" "$out/tests/metrics_test.go"
go build -o "$out/tealgo" github.com/AlgoNode/tealgo/cmd/tealgo
for name in verifier gateway consumer; do
  "$out/tealgo" build -o "$M1_BUILD/$name" -avm 14 "$here/$name.go"
  cp "$here/$name.go" "$M1_BUILD/$name/source.go"
done
(cd "$vm" && go test -mod=readonly -tags goavm_m0 -c -o "$out/check" "$out"/tests/*_test.go)
(cd "$out" && ./check -test.v -test.run '^TestSP1$')
