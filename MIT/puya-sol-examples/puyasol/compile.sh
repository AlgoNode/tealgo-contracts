#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Usage: MIT/puya-sol-examples/puyasol/compile.sh <directory of build.sh> <output directory>
# Compile the originals of the ten examples with puya-sol. Counter is a file of
# its examples. The others are cut out of its documentation at the same commit.
# programs.sha256 holds the digests of the sources and of the programs.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$1" && pwd)
mkdir -p "$2"
out=$(cd "$2" && pwd)
sol="$root/puya-sol" docs="$root/puya-sol/docs/src/content/docs"
compiler="${PUYASOL_COMPILER:-$root/build/puya-sol}" puya="${PUYASOL_BACKEND:-$root/puya-sol/puya/.venv/bin/puya}"
cd "$out"
mkdir -p src

# The Solidity block of a page that declares the named contract.
snippet() { # page, contract
  awk -v name="$2" '
    /^```/ { if (hit) { printf "%s", text; exit }; on = ($0 == "```solidity"); text = ""; next }
    on { text = text $0 "\n"; if ($0 ~ "^(contract|library) " name " ") hit = 1 }' "$docs/$1.md"
}
cp "$sol/examples/counter/Counter.sol" src/
for name in Admin Issuer BitMath Staged Wire; do snippet reference/avm-library "$name" >"src/$name.sol"; done
for name in LowFeeOnly HashLock CallOneApp; do snippet reference/logic-signatures "$name" >"src/$name.sol"; done
snippet getting-started/calling-and-testing Tally >src/Tally.sol
# BitMath is a library of internal functions. This contract of ours calls them.
cp "$here/BitMathCaller.sol" src/

for name in Counter Admin Issuer BitMathCaller Staged Wire Tally LowFeeOnly HashLock CallOneApp; do
  "$compiler" --source "src/$name.sol" --output-dir "$name" --puya-path "$puya" >"$name.log" 2>&1 || { cat "$name.log" >&2; exit 1; }
done
if [[ -n "${UPDATE:-}" ]]; then sha256sum src/*.sol */*.bin >"$here/programs.sha256"; fi
sha256sum --quiet -c "$here/programs.sha256"
wc -c ./*/*.bin
