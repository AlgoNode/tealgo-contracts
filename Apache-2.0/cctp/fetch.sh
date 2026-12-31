#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Fetch public Ethereum transaction data into a private directory.
set -euo pipefail
umask 077
here=$(cd "$(dirname "$0")" && pwd)
cd "${1:?pass an existing scratch directory}"
api=https://api.routescan.io/v2/network/mainnet/evm/1/etherscan/api
fetch() {
  local file=$1 addr=$2
  if [[ ! -s $file ]]; then
    curl -fsSL --retry 3 --max-time 60 "$api?module=account&action=txlist&address=$addr&startblock=0&endblock=99999999&page=1&offset=300&sort=asc&chainid=1" > "$file.part"
    jq -e '.status=="1" and (.result|length>0)' "$file.part" >/dev/null
    mv "$file.part" "$file"
    sleep 1
  fi
}
fetch 1-t 0x0a992d191deec32afe36203ad87d7d289a738f81
fetch 1-m 0xbd3fa81b58ba92a82136038b25adec7066af3155
fetch 1-b 0xc4922d64a24675e16e1586e3e3aa56c06fabe907
fetch 2-t 0x81d40f21f12a8f0e3252bccb954d722d4c464b64
fetch 2-m 0x28b5a0e9c621a5badaa536219b3a228c8168cf5d
fetch 2-b 0xfd78ee919681417d192449715b2594ab58f5d002
for v in 1 2; do
  jq -cS -s '[.[].result[] | select(.contractAddress=="")] | sort_by((.blockNumber|tonumber),(.transactionIndex|tonumber))[:300] | map(
    if .value!="0" or (.txreceipt_status!="1" and .txreceipt_status!="0") then error("receipt") else
    {block:(.blockNumber|tonumber), pos:(.transactionIndex|tonumber), ts:(.timeStamp|tonumber),
     hash,from,to,input,ok:(.txreceipt_status=="1")} end)' "$v-t" "$v-m" "$v-b" > "v$v.json"
done
sha256sum -c "$here/history.sha256"
