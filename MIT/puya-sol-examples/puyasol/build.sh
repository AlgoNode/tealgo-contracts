#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Usage: MIT/puya-sol-examples/puyasol/build.sh <directory>
# Build puya-sol at the pinned commit, with its solc and Puya submodules, below
# the directory. Needs git, curl, a C++23 compiler (GCC 13.3), uv and about 3 GB.
# No root. All three are GPL or AGPL test tools. Nothing of them comes into this
# repository. A second call continues an unfinished build. CMake is older than
# 3.30, which stopped to find Boost in the way that solc asks for it.
set -euo pipefail
mkdir -p "$1"
cd "$1"
root=$PWD jobs=${JOBS:-8}
pin=8285292d4197c786ec7d5c4c5635bb8f69b29cbc
export TMPDIR="$root/tmp" UV_LINK_MODE=copy
mkdir -p tmp
uv venv --quiet --allow-existing tools
uv pip install --quiet --python tools/bin/python cmake==3.28.4 ninja==1.11.1.4
export PATH="$root/tools/bin:$PATH"

if [[ ! -e boost/lib/libboost_filesystem.a ]]; then
  curl -fsSLo boost.tar.bz2 https://archives.boost.io/release/1.83.0/source/boost_1_83_0.tar.bz2
  sha256sum -c <<<'6478edfe2f3305127cffe8caf73ea0176c53769f4bf1585be237eb30798c3b8e  boost.tar.bz2'
  tar -xf boost.tar.bz2
  (cd boost_1_83_0 && ./bootstrap.sh --with-libraries=filesystem,program_options,test --prefix="$root/boost" &&
    ./b2 -j"$jobs" -d0 variant=release link=static cxxflags=-fPIC install)
  rm -rf boost.tar.bz2 boost_1_83_0
fi

if [[ ! -d puya-sol/.git ]]; then git init -q puya-sol; fi
cd puya-sol
git fetch -q --depth 1 https://github.com/algorandfoundation/puya-sol.git "$pin"
git checkout -q --detach FETCH_HEAD
git submodule update -q --init --recursive --depth 1
[[ $(git rev-parse HEAD) == "$pin" ]]
cmake -G Ninja -S . -B "$root/build" -DCMAKE_BUILD_TYPE=Release -DBOOST_ROOT="$root/boost" -DBUILD_TESTING=OFF
CMAKE_BUILD_PARALLEL_LEVEL=$jobs cmake --build "$root/build" -j"$jobs" --target puya-sol
(cd puya && uv sync --quiet --frozen --no-dev)
echo "built $root/build/puya-sol and $PWD/puya/.venv/bin/puya"
