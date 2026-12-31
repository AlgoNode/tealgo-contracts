#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
history=$1
solc=$2
out=$3
printf '%s  %s\n' b8b0642d46838575d3177628b685564b52f51f2aee546cb4dce781951d23c666 "$solc" | sha256sum -c -
(cd "$history" && sha256sum --quiet -c "$here/inputs.sha256")
# Include only pinned sources. Disable solc's filesystem import callback.
for unit in UniswapV2Factory UniswapV2Router01 standins; do
  dir=protocols/uniswap-v2/src-port/$unit/
  runs=999999
  if [[ $unit == standins ]]; then dir=protocols/uniswap-v2/standins/; runs=200; fi
  while read -r _ path; do
    if [[ $path == "$dir"*.sol ]]; then
      jq -n --arg name "${path#"$dir"}" --rawfile contents "$history/$path" '{($name):{content:$contents}}'
    fi
  done < "$here/inputs.sha256" |
    jq -s --argjson runs "$runs" '{language:"Solidity", sources:add,settings:{
      optimizer:{enabled:true,runs:$runs},evmVersion:"istanbul",
      outputSelection:{"*":{"*":["abi","evm.bytecode.object","evm.deployedBytecode.object"]}}}}' |
    "$solc" --standard-json --no-import-callback > "$out/$unit.json"
  jq -e 'all(.errors[]?; .severity!="error")' "$out/$unit.json" >/dev/null || {
    jq -r '.errors[]|select(.severity=="error").formattedMessage' "$out/$unit.json" >&2
    exit 1
  }
done
for name in UniswapV2Factory UniswapV2Pair UniswapV2Router01 ReplayRouter StandInERC20; do
  case $name in
    UniswapV2Factory|UniswapV2Pair) unit=UniswapV2Factory ;;
    UniswapV2Router01) unit=UniswapV2Router01 ;;
    *) unit=standins ;;
  esac
  jq -er --arg name "$name" '.contracts[][$name] | select(.!=null) | .evm.bytecode.object' "$out/$unit.json" |
    xxd -r -p > "$out/$name.bin"
done
(cd "$out" && grep 'bin$' "$here/reference.sha256" | sha256sum -c -)
(cd "$here/reference" && go test -mod=readonly . && go build -mod=readonly -o "$out/reference" .)
for name in fixture fixture_flash; do
  "$out/reference" "$out" "$history/univ2/$name" > "$out/$name.jsonl"
done
(cd "$out" && grep 'jsonl$' "$here/reference.sha256" | sha256sum -c -)
