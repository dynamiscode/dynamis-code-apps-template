#!/bin/sh
set -eu
script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/compare-baselines.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/tmp"
export TMPDIR="$work/tmp" CALLS="$work/calls"

cat > "$work/snapshot" <<'EOF'
#!/bin/sh
printf '%s\n' "$1" >> "$CALLS"
case "$2" in
	ok) printf 'snapshot\n' ;;
	different) printf 'snapshot' ;;
	empty) : ;;
	fail) printf 'snapshot\n'; echo 'secret-token' >&2; exit 1 ;;
esac
EOF
chmod +x "$work/snapshot"

check() {
	expected=$1 first=$2 second=$3
	: > "$CALLS"
	status=0
	bash "$script" "$work/snapshot" first "$first" -- "$work/snapshot" second "$second" > "$work/output" 2>&1 || status=$?
	if [ "$expected" = pass ] && [ "$status" -ne 0 ]; then
		echo "matching snapshots failed: $first $second" >&2; exit 1
	fi
	if [ "$expected" = fail ] && [ "$status" -eq 0 ]; then
		echo "invalid comparison passed: $first $second" >&2; exit 1
	fi
	if [ "$(cat "$CALLS")" != "$(printf 'first\nsecond')" ]; then
		echo 'both snapshot commands must run' >&2; exit 1
	fi
	if [ -n "$(ls -A "$TMPDIR")" ]; then
		echo 'temporary files were not removed' >&2; exit 1
	fi
	if grep -q 'secret-token' "$work/output"; then
		echo 'snapshot stderr leaked' >&2; exit 1
	fi
}

check pass ok ok
check fail ok different
check fail empty empty
check fail empty ok
check fail ok empty
check fail fail ok
check fail ok fail
check fail fail fail

if bash "$script" "$work/snapshot" secret-token > "$work/output" 2>&1; then
	echo 'missing separator unexpectedly passed' >&2; exit 1
fi
if grep -q 'secret-token' "$work/output"; then
	echo 'command arguments leaked' >&2; exit 1
fi
if bash "$script" "$work/snapshot" -- > "$work/output" 2>&1; then
	echo 'missing second command unexpectedly passed' >&2; exit 1
fi
if grep -q 'secret-token' "$work/output"; then
	echo 'command arguments leaked' >&2; exit 1
fi
echo 'baseline comparison checks passed'
