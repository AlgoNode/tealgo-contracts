#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Derived from algorandfoundation/xgov-beta-sc, tags v1.0.0, v2.0.0, v3.0.0 and
# council-v1.1.2-mainnet. Copyright Algorand Foundation, the author that its
# pyproject.toml names. License: GNU Affero General Public License version 3
# (AGPL-3.0), see the file LICENSE. Changed on 2026-12-27: new script to build the originals.
#
# Usage: AGPL-3.0/xgov/originals.sh <new directory>
# Builds the contracts of each release and the deployed Council with the
# compiler of the release. Checks the Proposals and the deployed Council against
# the deployed programs. PuyaPy comes from the cache of uv. Set UV_OFFLINE=0 to
# download it the first time.
set -euo pipefail
root=$(cd "$(dirname "$0")" && pwd)
mkdir -- "${1:?pass a new directory}"
out=$(cd "$1" && pwd)
export UV_OFFLINE="${UV_OFFLINE:-1}"
clear=d17be8c9ad6dedb5b4394a8fdc00273a4deb4725415ff8ce151a12544b4a280a
build() { # release, digest, PuyaPy, networkx, contract if it is only one
  local with=() values name
  local deployed="${5:-proposal}" names=("${5:-proposal}")
  [[ $deployed == council ]] || names=(proposal council xgov_registry)
  [[ -z "${4:-}" ]] || with=(--with "networkx==$4") # as in the lock file of the release
  cd "$root/original/$1"
  for name in "${names[@]}"; do
    [[ -d "smart_contracts/$name" ]] || continue
    # The Registry has a template variable. Any value serves the tests.
    values=()
    [[ $name != xgov_registry ]] || values=(--template-var entropy=0x01)
    PYTHONDONTWRITEBYTECODE=1 uvx --python 3.13 --from "puyapy==$3" "${with[@]}" puyapy "smart_contracts/$name/contract.py" \
      --out-dir "$out/$1/$name" --target-avm-version=10 --output-bytecode --log-level error "${values[@]}"
  done
  sha256sum --check --quiet - <<<"$2  $out/$1/$deployed/${deployed^}.approval.bin
$clear  $out/$1/$deployed/${deployed^}.clear.bin"
  echo "$1: the original ${deployed^} has the bytes of the deployed programs"
}
build v1.0.0 c1327a5a6b87d4d9400e911eb741fcf5c755032b22ffb06adde5e880cd8f656c 4.10.0
build v2.0.0 b6e6e4c7cf43a54f4f3141b42b1a55f26fdbf2e926080567128d8c574ef7ad96 5.3.2 3.5
build v3.0.0 6eec1b5f1b926d77b618cc06f61ab44860b8ed8434ff2d44b40c77acf8ac64a6 5.7.1 3.6
build council-v1.1.2-mainnet c462556732cbbe43eeb068dc4ce9f19a976541ddc174ca555172e3fa344c6b95 5.3.2 3.5 council
