#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
exec "$here/../../tests/solidity/full.sh" "$1" "$here" "$here"/{MessageTransmitter,TokenMinter,TokenMessenger}{,V2}.go
