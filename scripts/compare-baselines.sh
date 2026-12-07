#!/usr/bin/env bash
set -u

# Usage: compare-baselines.sh command [args ...] -- command [args ...]
first=()
while [ "$#" -gt 0 ] && [ "$1" != -- ]; do
	first+=("$1")
	shift
done
if [ "${#first[@]}" -eq 0 ] || [ "$#" -eq 0 ]; then
	echo 'usage: compare-baselines.sh command [args ...] -- command [args ...]' >&2
	exit 2
fi
shift
if [ "$#" -eq 0 ]; then
	echo 'usage: compare-baselines.sh command [args ...] -- command [args ...]' >&2
	exit 2
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/compare-baselines.XXXXXXXX") || exit 1
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

first_status=0
second_status=0
"${first[@]}" > "$work/first" 2>/dev/null || first_status=$?
"$@" > "$work/second" 2>/dev/null || second_status=$?
if [ "$first_status" -ne 0 ] || [ "$second_status" -ne 0 ]; then
	echo 'baseline snapshot command failed' >&2
	exit 1
fi
if [ ! -s "$work/first" ] || [ ! -s "$work/second" ]; then
	echo 'baseline snapshot output is empty' >&2
	exit 1
fi
if ! cmp -s "$work/first" "$work/second"; then
	echo 'baseline snapshots differ' >&2
	exit 1
fi
