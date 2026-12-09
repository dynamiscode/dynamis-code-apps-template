#!/bin/sh
set -eu
script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/profile-preflight.sh
work=$(mktemp -d)
stage=setup
trap 'status=$?; if [ "$status" -ne 0 ]; then echo "profile preflight self-check failed: $stage" >&2; if [ -f "$work/output" ]; then cat "$work/output" >&2; fi; fi; rm -rf "$work"' EXIT
repo=$work/repo
mkdir -p "$repo/internal/web" "$repo/docs" "$work/bin"
git -C "$repo" init -q
git -C "$repo" config user.name Test
git -C "$repo" config user.email test@example.invalid
printf 'base\n' > "$repo/internal/web/handler.go"
printf 'base\n' > "$repo/docs/guide.md"
git -C "$repo" add .
git -C "$repo" commit -qm base
base=$(git -C "$repo" rev-parse HEAD)
cat > "$work/bin/go" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$GO_CALLS"
cat >> "$work_stdin"
exit "${GO_EXIT:-0}"
EOF
chmod +x "$work/bin/go"
export GO_CALLS="$work/calls" PATH="$work/bin:$PATH" work_stdin="$work/go-stdin"

run() { (cd "$repo" && sh "$script" "$@"); }
contains() {
	if ! grep -q -- "$1" "$2"; then
		echo "Expected $2 to contain: $1" >&2
		return 1
	fi
}
stage='unrelated changes skip affected and quick checks'
printf 'unrelated\n' >> "$repo/docs/guide.md"
run affected "$base" > "$work/output"
contains 'skipped' "$work/output"
run quick "$base" > "$work/output"
contains 'skipped' "$work/output"
if [ -e "$GO_CALLS" ]; then
	echo 'unrelated changes unexpectedly ran Go tests' >&2; exit 1
fi

stage='unstaged shared code runs all template tests'
printf 'changed\n' >> "$repo/internal/web/handler.go"
run affected "$base" > "$work/output"
contains 'testing all profiles' "$work/output"
contains '^test -count=1 -timeout 30m ./cmd/template-init$' "$GO_CALLS"
stage='quick checks do not run generated builds'
: > "$GO_CALLS"
run quick "$base" > "$work/output"
contains 'TestCatalogProfileRequiresIdentity' "$GO_CALLS"
contains 'TestParseProfilesClientsRequiresIdentityAndAgent' "$GO_CALLS"
contains 'TestParseProfilesTransactionsRequiresIdentityAndClients' "$GO_CALLS"
contains 'run ./scripts/check-numeric-history' "$GO_CALLS"
contains 'TestMigrationCrossPackageSmoke' "$GO_CALLS"
if grep -q 'TestGenerate' "$GO_CALLS"; then
	echo 'quick checks unexpectedly ran generated builds' >&2; exit 1
fi
stage='preflight reruns affected checks'
: > "$GO_CALLS"
run affected "$base" > "$work/output"
run affected "$base" > "$work/output"
if [ "$(wc -l < "$GO_CALLS" | tr -d ' ')" != 2 ]; then
	echo 'expected two Go test invocations' >&2; exit 1
fi
stage='matrix failure propagates'
if (GO_EXIT=1; export GO_EXIT; run affected "$base") > "$work/output" 2>&1; then
	echo 'failed profile test unexpectedly passed' >&2; exit 1
fi
stage='staged code change runs the matrix'
git -C "$repo" add internal/web/handler.go
run affected "$base" > "$work/output"
contains 'testing all profiles' "$work/output"
git -C "$repo" commit -qm change
stage='committed code change runs the matrix'
run affected "$base" > "$work/output"
contains 'testing all profiles' "$work/output"
stage='deleted code runs the matrix'
rm "$repo/internal/web/handler.go"
run affected HEAD > "$work/output"
contains 'testing all profiles' "$work/output"
printf 'base\nchanged\n' > "$repo/internal/web/handler.go"
stage='untracked code runs the matrix'
printf 'new\n' > "$repo/internal/web/new.go"
run affected HEAD > "$work/output"
contains 'testing all profiles' "$work/output"
stage='missing base is rejected'
if run affected missing-base > "$work/output" 2>&1; then
	echo 'missing base unexpectedly passed' >&2; exit 1
fi
contains 'base commit not found' "$work/output"

stage='explicit full command runs every template test'
: > "$GO_CALLS"
run full > "$work/output"
contains '^test -count=1 -timeout 30m ./cmd/template-init$' "$GO_CALLS"
stage='explicit profile selection'
for profile in catalog files clients agent transactions; do
	: > "$GO_CALLS"
	run profile "$profile" > "$work/output"
	contains "selected profile: $profile" "$work/output"
	case "$profile" in
		catalog) contains 'Catalog' "$GO_CALLS" ;;
		files) contains 'Files' "$GO_CALLS" ;;
		clients) contains 'Clients' "$GO_CALLS" ;;
		agent) contains 'Agent' "$GO_CALLS" ;;
		transactions) contains 'Transactions' "$GO_CALLS" ;;
	esac
done
if run profile unknown > "$work/output" 2>&1; then
	echo 'unknown profile unexpectedly passed' >&2; exit 1
fi
if (GO_EXIT=1; export GO_EXIT; run profile catalog) > "$work/output" 2>&1; then
	echo 'failed selected profile unexpectedly passed' >&2; exit 1
fi
if (GO_EXIT=1; export GO_EXIT; run full) > "$work/output" 2>&1; then
	echo 'failed full check unexpectedly passed' >&2; exit 1
fi

stage='pre-push hook setup'
template=$(CDPATH= cd -- "$(dirname "$script")/.." && pwd)
push_repo=$work/push-repo
remote=$work/remote.git
mkdir -p "$push_repo/scripts" "$push_repo/internal/web/assets" "$push_repo/docs"
cp "$template/Makefile" "$push_repo/Makefile"
cp "$script" "$push_repo/scripts/profile-preflight.sh"
cat > "$push_repo/scripts/check-js-actions.mjs" <<'EOF'
import { appendFileSync, existsSync, readFileSync } from 'node:fs';
const asset = new URL('../internal/web/assets/fixture.js', import.meta.url);
appendFileSync(process.env.CHECK_CALLS, `checked:${readFileSync(asset, 'utf8').trim()}\n`);
appendFileSync(process.env.CHECK_STDIN, readFileSync(0));
if (existsSync(process.env.CHECK_FAIL)) process.exitCode = 1;
EOF
printf '{}\n' > "$push_repo/scripts/reviewed-browser-scripts.json"
printf 'base\n' > "$push_repo/internal/web/assets/fixture.js"
export CHECK_CALLS="$work/check-calls" CHECK_FAIL="$work/check-fail" CHECK_STDIN="$work/check-stdin"
printf 'base\n' > "$push_repo/internal/web/handler.go"
printf 'base\n' > "$push_repo/docs/guide.md"
git -C "$push_repo" init -q
git -C "$push_repo" config user.name Test
git -C "$push_repo" config user.email test@example.invalid
git -C "$push_repo" add .
git -C "$push_repo" -c core.hooksPath=/dev/null commit -qm base
push_base=$(git -C "$push_repo" rev-parse HEAD)
git -C "$push_repo" update-ref refs/remotes/origin/main "$push_base"
git init -q --bare "$remote"
unset BASE
export GO_CALLS="$work/push-calls"
run_push_hook() {
	push_head=$(git -C "$push_repo" rev-parse HEAD)
	printf 'refs/heads/main %s refs/heads/main %s\n' "$push_head" "$push_base" |
		(cd "$push_repo" && sh "$template/.githooks/pre-push")
}

stage='pre-push checks the outgoing commit, not worktree assets'
printf 'worktree-only\n' > "$push_repo/internal/web/assets/fixture.js"
run_push_hook > "$work/output" 2>&1
contains 'checked:base' "$CHECK_CALLS"
if grep -q 'checked:worktree-only' "$CHECK_CALLS"; then
	echo 'pre-push checked worktree assets instead of outgoing commit' >&2; exit 1
fi
git -C "$push_repo" checkout -- internal/web/assets/fixture.js


rm -f "$GO_CALLS" "$CHECK_CALLS"

stage='pre-push skips unrelated changes'
printf 'docs\n' >> "$push_repo/docs/guide.md"
git -C "$push_repo" add docs/guide.md
git -C "$push_repo" -c core.hooksPath=/dev/null commit -qm docs
git -C "$push_repo" -c core.hooksPath="$template/.githooks" push "$remote" HEAD:refs/heads/main > "$work/output" 2>&1
contains 'skipped' "$work/output"
test -s "$CHECK_CALLS"
if [ -e "$GO_CALLS" ]; then
	echo 'unrelated push unexpectedly ran Go tests' >&2; exit 1
fi

stage='pre-push does not expose remote or stdin data'
push_head=$(git -C "$push_repo" rev-parse HEAD)
(cd "$push_repo" && printf 'refs/heads/main %s refs/heads/main %s\nsecret-token\n' "$push_head" "$push_base" | sh "$template/.githooks/pre-push" origin 'https://secret-token@example.invalid/repo') > "$work/output" 2>&1
if grep -q 'secret-token' "$work/output" || [ -s "$CHECK_STDIN" ]; then
	echo 'pre-push exposed hook data' >&2; exit 1
fi

stage='pre-push rejects quick check failure'
printf 'changed\n' >> "$push_repo/internal/web/handler.go"
git -C "$push_repo" add internal/web/handler.go
git -C "$push_repo" -c core.hooksPath=/dev/null commit -qm code
if (GO_EXIT=1; export GO_EXIT; git -C "$push_repo" -c core.hooksPath="$template/.githooks" push "$remote" HEAD:refs/heads/main) > "$work/output" 2>&1; then
	echo 'push unexpectedly passed a failed quick check' >&2; exit 1
fi
contains 'TestCatalogProfileRequiresIdentity' "$GO_CALLS"

stage='pre-push rejects missing base'
git -C "$push_repo" update-ref -d refs/remotes/origin/main
if git -C "$push_repo" -c core.hooksPath="$template/.githooks" push "$remote" HEAD:refs/heads/main > "$work/output" 2>&1; then
	echo 'push unexpectedly passed without a base' >&2; exit 1
fi
contains 'base commit not found' "$work/output"
git -C "$push_repo" update-ref refs/remotes/origin/main "$push_base"

stage='pre-push accepts passing quick checks'
git -C "$push_repo" -c core.hooksPath="$template/.githooks" push "$remote" HEAD:refs/heads/main > "$work/output" 2>&1
contains 'checking profile constraints' "$work/output"
stage='pre-push does not pass stdin to Go'
push_head=$(git -C "$push_repo" rev-parse HEAD)
(cd "$push_repo" && printf 'refs/heads/main %s refs/heads/main %s\nsecret-token\n' "$push_head" "$push_base" | sh "$template/.githooks/pre-push" origin 'https://secret-token@example.invalid/repo') > "$work/output" 2>&1
if [ -s "$work_stdin" ] || grep -q 'secret-token' "$work/output"; then
	echo 'pre-push exposed hook data to Go' >&2; exit 1
fi

stage='pre-push rejects a failed reviewed asset check'
rm "$CHECK_CALLS"
touch "$CHECK_FAIL"
calls_before=$(wc -l < "$GO_CALLS" | tr -d ' ')
if run_push_hook > "$work/output" 2>&1; then
	echo 'failed reviewed asset check unexpectedly passed' >&2; exit 1
fi
test -s "$CHECK_CALLS"
if [ "$(wc -l < "$GO_CALLS" | tr -d ' ')" != "$calls_before" ]; then
	echo 'matrix ran after failed reviewed asset check' >&2; exit 1
fi

stage='pre-push accepts a passing reviewed asset check'
rm "$CHECK_FAIL"
(run_push_hook) > "$work/output" 2>&1
if [ "$(wc -l < "$CHECK_CALLS" | tr -d ' ')" != 2 ]; then
	echo 'expected both reviewed asset checks to run' >&2; exit 1
fi

stage='pre-push rejects a missing reviewed asset checker'
git -C "$push_repo" rm -q scripts/check-js-actions.mjs
git -C "$push_repo" -c core.hooksPath=/dev/null commit -qm 'remove checker'
if git -C "$push_repo" -c core.hooksPath="$template/.githooks" push "$remote" HEAD:refs/heads/main > "$work/output" 2>&1; then
	echo 'missing reviewed asset checker unexpectedly passed' >&2; exit 1
fi
echo 'profile preflight checks passed'
