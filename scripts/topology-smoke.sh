#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/dynamis-topology.XXXXXX")
app="$work/ledger"
cleanup() {
  rm -rf "$work"
}
trap cleanup EXIT HUP INT TERM

cd "$root"
go run ./cmd/scaffold \
  -output "$app" -name Ledger -module example.com/acme/ledger \
  -repository https://github.com/acme/ledger \
  -security-url https://github.com/acme/ledger/security/advisories/new \
  -maintainer @acme/platform \
  -source https://github.com/dynamiscode/dynamis-code-apps-template \
  -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567 \
  -capabilities Core,Identity,Agent

cd "$app"
bash .release/smoke.sh --build 'Cue Ledger'
