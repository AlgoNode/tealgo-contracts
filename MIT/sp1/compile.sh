#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Build the same three source units and remappings as sp1_three_contracts.py.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
history=$1
solc=$2
printf '%s  %s\n' 0479d44fdf9c501c25337fdc540419f1593b884a87b47f023da4f1c700fda782 "$solc" | sha256sum -c -
(cd "$history" && sha256sum --quiet -c "$here/inputs.sha256")
gateway="$history/cases/zk_sp1_groth16_joint"
for unit in verifier gateway consumer; do
  if [[ $unit == consumer ]]; then
    name=ProofApplication
    jq -n --rawfile contents "$history/fixtures/ProofApplication.sol" \
      '{sources:{"Main.sol":{content:$contents}},settings:{}}'
  else
    dir="$gateway"
    if [[ $unit == verifier ]]; then dir="$gateway/deps/dep_b69f2584"; fi
    name=$(jq -er .name "$dir/case.json")
    jq -r '.multifile.files[]' "$dir/case.json" | while read -r path; do
      jq -n --arg name "$path" --rawfile contents "$dir/src/$path" '{($name):{content:$contents}}'
    done | jq -s --slurpfile case "$dir/case.json" \
      '{sources:add,settings:{remappings:$case[0].multifile.remappings}}'
  fi > "$unit.input"
  jq '.language="Solidity" | .settings.outputSelection={"*":{"*":["abi","evm.bytecode","storageLayout"]}}' "$unit.input" |
    "$solc" --standard-json > "$unit.json"
  jq -e 'all(.errors[]?; .severity!="error")' "$unit.json" >/dev/null || {
    jq -r '.errors[]|select(.severity=="error").formattedMessage' "$unit.json" >&2
    exit 1
  }
  jq -er --arg name "$name" '.contracts[][$name] | select(.!=null) | .evm.bytecode.object | select(test("^[0-9a-f]+$"))' "$unit.json" |
    xxd -r -p > "$unit.bin"
done
