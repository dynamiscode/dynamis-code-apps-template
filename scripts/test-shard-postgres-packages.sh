#!/bin/sh
set -eu

script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/shard-postgres-packages.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
prefix=example.com/dynamis-code/apps-template
cat > "$tmp/packages" <<EOF
$prefix/internal/uiapi 4 0
$prefix/internal/scaffold 4 0
$prefix/internal/platform/database 20 1
$prefix/a 9 0
$prefix/b 8 0
$prefix/c 3 0
$prefix/d 2 0
EOF
sh "$script" "$tmp/packages" "$tmp/shards"
printf '%s\n' "$prefix/internal/platform/database" "$prefix/a" "$prefix/b" "$prefix/c" "$prefix/d" | sort > "$tmp/expected"
cat "$tmp/shards/0" "$tmp/shards/1" "$tmp/shards/2" | sort > "$tmp/actual"
diff -u "$tmp/expected" "$tmp/actual"
for shard in 0 1 2; do
	test -s "$tmp/shards/$shard"
done
cp "$tmp/packages" "$tmp/invalid"
printf '%s/internal/platform/database 1 0\n' "$prefix" >> "$tmp/invalid"
if sh "$script" "$tmp/invalid" "$tmp/shards" >/dev/null 2>&1; then
	echo 'expected duplicate package to fail' >&2
	exit 1
fi
grep -v '/internal/platform/database ' "$tmp/packages" > "$tmp/invalid"
if sh "$script" "$tmp/invalid" "$tmp/shards" >/dev/null 2>&1; then
	echo 'expected missing database package to fail' >&2
	exit 1
fi
grep -v '/internal/uiapi ' "$tmp/packages" > "$tmp/invalid"
if sh "$script" "$tmp/invalid" "$tmp/shards" >/dev/null 2>&1; then
	echo 'expected missing excluded package to fail' >&2
	exit 1
fi
grep -v '/internal/scaffold ' "$tmp/packages" > "$tmp/invalid"
if sh "$script" "$tmp/invalid" "$tmp/shards" >/dev/null 2>&1; then
	echo 'expected missing scaffold package to fail' >&2
	exit 1
fi
echo 'PostgreSQL package shard checks passed'
