#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# With the optional source and compiler arguments compare the same signed
# scenario with a fresh deployment of the original Solidity contracts.
set -euo pipefail
umask 077
here=$(cd "$(dirname "$0")" && pwd)
vm=$(realpath "${1:?pass pinned go-algorand with libsodium built}")
fixtures="$here/fixtures"
unset CTF_COMPARE
if (( $# > 1 )); then
  history=$(realpath "$2/tests/chainwide-historical-diff")
  solc=$(realpath "${3:?pass solc 0.5.10}")
  echo "3c9b2e8eb98d4294fc45326dafcbccb46a70993c346c7d3b55aa0292b3ca0334  $solc" | sha256sum -c -
  (cd "$history" && grep '  cases/cd_pm_ctf/source.sol$' "$here/inputs.sha256" | sha256sum -c -)
  out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/ct-compare.XXXXXXXX")
  trap 'rm -r -- "$out"' EXIT
  export CTF_COMPARE="$out/trades.json"
  "$solc" --optimize --bin --abi "$history/cases/cd_pm_ctf/source.sol" "$fixtures/Peers.sol" -o "$out"
  # Use the same pinned geth module as the CCTP reference.
  (cd "$here/../../Apache-2.0/cctp/reference" && GOWORK=off go build -mod=readonly -o "$out/compare" "$fixtures/compare.go")
fi
"$here/../../tests/solidity/full.sh" "$vm" "$here" "$here/conditional.go" "$fixtures/receiver.go"
if (( $# > 1 )); then
  (cd "$out" && ./compare < "$CTF_COMPARE")
fi
