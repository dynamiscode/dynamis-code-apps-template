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
$prefix/B 8 1
$prefix/c 3 0
$prefix/d 2 0
EOF
LC_ALL=en_US.UTF-8 sh "$script" "$tmp/packages" "$tmp/shards"
if [ "$(head -n 1 "$tmp/shards/1")" != "$prefix/B" ]; then
	echo 'expected equal test-file counts to break ties by byte order' >&2
	exit 1
fi
awk '{ lines[NR] = $0 } END { for (i = NR; i > 0; i--) print lines[i] }' "$tmp/packages" > "$tmp/reversed"
LC_ALL=C sh "$script" "$tmp/reversed" "$tmp/reversed-shards"
diff -ru "$tmp/shards" "$tmp/reversed-shards"
printf '%s\n' "$prefix/internal/platform/database" "$prefix/a" "$prefix/B" "$prefix/c" "$prefix/d" | sort > "$tmp/expected"
cat "$tmp/shards/0" "$tmp/shards/1" "$tmp/shards/2" | sort > "$tmp/actual"
diff -u "$tmp/expected" "$tmp/actual"
for shard in 0 1 2; do
	test -s "$tmp/shards/$shard"
done
cp "$tmp/packages" "$tmp/invalid"
printf '%s/unknown 1.5 0\n' "$prefix" >> "$tmp/invalid"
if sh "$script" "$tmp/invalid" "$tmp/shards" >/dev/null 2>&1; then
	echo 'expected malformed test-file count to fail' >&2
	exit 1
fi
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

cat > "$tmp/packages" <<EOF
$prefix/a 1 0
$prefix/b 1 0
$prefix/internal/platform/database 1 0
$prefix/internal/uiapi 1 0
$prefix/internal/scaffold 1 0
EOF
cat > "$tmp/weights" <<EOF
$prefix/a	100
b	160
$prefix/internal/platform/database	30
EOF
sh "$script" "$tmp/packages" "$tmp/shards" "$tmp/weights"
test "$(cat "$tmp/shards/0")" = "$prefix/b"
for shard in 0 1 2; do
	test "$(wc -l < "$tmp/shards/$shard")" -eq 1
done
printf '%s\tbad\n' "$prefix/a" > "$tmp/weights-bad"
if sh "$script" "$tmp/packages" "$tmp/shards" "$tmp/weights-bad" >/dev/null 2>&1; then
	echo 'expected malformed shard weight to fail' >&2
	exit 1
fi
echo 'PostgreSQL weighted shard checks passed'
