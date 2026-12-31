#!/usr/bin/env bash
# Usage: ./check.sh [programs] [scripts] [node]
# Runs the named checks. Without a name it runs programs, which needs only Go: it
# builds all contracts and compares them with the digests in the READMEs. The
# compiler comes as a Go module, in the version that go.mod names. scripts looks
# for mistakes in the shell scripts. node gets go-algorand into out/node for the
# comparisons with the originals, see "Run the tests" in README.md.
set -euo pipefail
export GOWORK=off TEALGO_FALLBACK=refuse # a program without the proof of the optimizer fails
cd "$(dirname "$0")"

programs() {
  local unformatted
  unformatted=$(gofmt -l .)
  [[ -z "$unformatted" ]] || { echo "run gofmt -w on: $unformatted" >&2; return 1; }
  go vet ./...
  go test -count=1 -v . | grep -E '^(--- |    --- |ok|FAIL|panic)|: ' # one line for each project
}
scripts() {
  local all
  mapfile -t all < <(grep -rl --include='*.sh' '^#!' . | grep -v '^./out/')
  shellcheck -x -S warning -e SC2155 "${all[@]}"
}
node() {
  bash "$(go list -m -f '{{.Dir}}' github.com/AlgoNode/tealgo)/m1/fetch.sh" out/node
}

[[ $# -gt 0 ]] || set -- programs
for name; do
  case $name in
  programs | scripts | node) ;;
  *) sed -n '2s/^# //p' "$0" >&2 && exit 2 ;;
  esac
done
for name; do
  echo "== $name"
  "$name"
done
