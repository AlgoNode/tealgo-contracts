#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Called by run.sh in a new private scratch directory.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
history=$1
circle=$2
solc=$3
stubc=$4
printf '%s  %s\n' bd69ea85427bf2f4da74cb426ad951dd78db9dfdd01d791208eccc2d4958a6bb "$solc" \
 b8b0642d46838575d3177628b685564b52f51f2aee546cb4dce781951d23c666 "$stubc" | sha256sum --quiet -c -
(cd "$history" && sha256sum --quiet -c "$here/inputs.sha256")
(cd "$circle" && sha256sum --quiet -c "$here/circle.sha256")
while read -r _ path; do
  mkdir -p "$(dirname "$path")"
  cp "$circle/$path" "$path"
done < "$here/circle.sha256"
for file in src/v2/{MessageTransmitterV2,TokenMessengerV2}.sol; do
  [[ $(grep -c '_disableInitializers();' "$file") == 1 ]]
  sed -i 's/_disableInitializers();//' "$file"
done
compile() {
  local name=$1
  shift
  local libs=()
  case $name in
    transmitter) libs=(--libraries Message:0x0000000000000000000000000000000000001001) ;;
    messenger) libs=(--libraries Message:0x0000000000000000000000000000000000001002) ;;
  esac
  "$solc" "${libs[@]}" --allow-paths . --optimize --evm-version istanbul --combined-json bin,abi "$@" > "$name.json" 2>"$name.err" || {
    cat "$name.err" >&2
    exit 1
  }
}
compile v2 @memview-sol/=lib/memview-sol/ @openzeppelin/=lib/openzeppelin-contracts/ src/v2/{MessageTransmitterV2,TokenMessengerV2,TokenMinterV2}.sol
for role in transmitter messenger minter; do
  cp "$history/cases/cd_cctp_$role/source.sol" "$role.sol"
  compile "$role" "$role.sol"
done
cp "$history/cases/cd_cctp_minter/deps/argdep_a0b86991/prepared.sol" stub.sol
"$stubc" --no-import-callback --optimize --evm-version istanbul --combined-json bin,abi stub.sol > stub.json
for name in MessageTransmitter TokenMessenger TokenMinter MessageTransmitterV2 TokenMessengerV2 TokenMinterV2 StubERC20; do
  case $name in
    MessageTransmitter) unit=transmitter ;;
    TokenMessenger) unit=messenger ;;
    TokenMinter) unit=minter ;;
    StubERC20) unit=stub ;;
    *) unit=v2 ;;
  esac
  jq -er --arg name ":$name" '.contracts | to_entries[] | select(.key|endswith($name)) | .value.abi' "$unit.json" > "$name.abi"
  jq -er --arg name ":$name" '.contracts | to_entries[] | select(.key|endswith($name)) | .value.bin | select(test("^[0-9a-f]+$"))' "$unit.json" | xxd -r -p > "$name.bin"
done
for unit in transmitter messenger; do
  jq -er --arg key "$unit.sol:Message" '.contracts[$key].bin' "$unit.json" | xxd -r -p > "$unit-Message.bin"
done
