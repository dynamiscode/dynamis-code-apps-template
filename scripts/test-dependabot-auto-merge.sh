#!/bin/sh
set -eu

root="$(cd "$(dirname "$0")/.." && pwd)"
workflow="$root/.github/workflows/dependabot-auto-merge.yml"
publisher="$root/.github/workflows/publish-release.yml"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin"
sha="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

fail() {
	echo "dependabot auto-merge check failed: $*" >&2
	exit 1
}

grep -q '^  workflow_run:$' "$workflow" || fail "must trigger on workflow_run"
grep -q '^    workflows: \[CI\]$' "$workflow" || fail "must follow the CI workflow"
grep -q '^    types: \[completed\]$' "$workflow" || fail "must wait for CI completion"
grep -q "github.event.workflow_run.event == 'pull_request'" "$workflow" || fail "must only consider pull requests"
grep -q "github.event.workflow_run.conclusion == 'success'" "$workflow" || fail "must require a successful CI run"
grep -q 'select(.name == "fast") | .conclusion' "$workflow" || fail "must inspect the fast job"
if grep -Eiq 'gh[[:space:]]+(release|workflow)|publish-release|propose-release|release\.yml|(postgres|playwright|npm ci|make fast-check|go test)' "$workflow"; then
	fail "must not publish, release, or run slow checks"
fi
awk '
	/^        run: \|$/ && !capturing { capturing = 1; next }
	capturing {
		if ($0 ~ /^      [^ ]/) exit
		sub(/^          /, "")
		print
	}
' "$workflow" > "$tmp/run.sh"
grep -q '^set -euo pipefail$' "$tmp/run.sh" || fail "missing workflow shell script"
fast_line="$(grep -n 'select(.name == "fast")' "$tmp/run.sh" | cut -d: -f1)"
merge_line="$(grep -n '^gh pr merge ' "$tmp/run.sh" | cut -d: -f1)"
[ -n "$fast_line" ] && [ -n "$merge_line" ] && [ "$fast_line" -lt "$merge_line" ] || fail "fast check must precede merge"
grep -q '^    paths:$' "$publisher" && grep -q '^      - VERSION$' "$publisher" && grep -q '^      - CHANGELOG.md$' "$publisher" || fail "publisher must only trigger from release version files"

write_gh() {
	cat > "$tmp/bin/gh" <<'EOF'
#!/bin/sh
set -eu
case "$1" in
	run)
		[ "$2" = view ] || { echo "unexpected run command: $*" >&2; exit 2; }
		jq -r '.jobs[] | select(.name == "fast") | .conclusion' "$FIXTURE_JOBS"
		;;
	api)
		[ "$2" = "repos/test/repo/pulls/42" ] || { echo "unexpected api: $*" >&2; exit 2; }
		cat "$FIXTURE_PR"
		;;
	pr)
		[ "$2" = merge ] || { echo "unexpected pr command: $*" >&2; exit 2; }
		printf '%s\n' "$*" >> "$GH_CALLS"
		;;
	*)
		echo "unexpected gh command: $*" >&2
		exit 2
		;;
esac
EOF
	chmod +x "$tmp/bin/gh"
}

write_pr() {
	jq -n --arg sha "$1" --arg author "$2" --arg ref "$3" --argjson draft "$4" --argjson auto_merge "$5" '
		{
			state: "open", draft: $draft, auto_merge: $auto_merge,
			user: {login: $author, type: "Bot"},
			base: {ref: "main", repo: {full_name: "test/repo"}},
			head: {ref: $ref, sha: $sha, repo: {full_name: "test/repo"}}
		}
	' > "$tmp/pull.json"
}

write_jobs() {
	jq -n --arg conclusion "$1" '{jobs: [{name: "fast", conclusion: $conclusion}, {name: "go", conclusion: "skipped"}]}' > "$tmp/jobs.json"
}

run_script() {
	: > "$tmp/calls"
	PATH="$tmp/bin:$PATH" REPO=test/repo RUN_ID=99 HEAD_SHA="$sha" PR_NUMBER=42 \
		FIXTURE_JOBS="$tmp/jobs.json" FIXTURE_PR="$tmp/pull.json" GH_CALLS="$tmp/calls" \
		bash "$tmp/run.sh" > "$tmp/output"
}

expect_merge() {
	run_script
	grep -qx "pr merge 42 --repo test/repo --auto --squash --match-head-commit $sha" "$tmp/calls" || fail "$1: expected merge call"
	if grep -Eiq 'release|publish|workflow|tag' "$tmp/calls"; then
		fail "$1: merge triggered release or publish"
	fi
}

expect_skip() {
	run_script
	[ ! -s "$tmp/calls" ] || fail "$1: must leave PR open without merge"
}

write_gh

write_jobs success
write_pr "$sha" "dependabot[bot]" "dependabot/go_modules/example" false null
expect_merge "fast pass"

write_jobs failure
expect_skip "fast failure"
write_jobs skipped
expect_skip "fast skipped"

write_jobs success
write_pr "$sha" "renovate[bot]" "dependabot/go_modules/example" false null
expect_skip "other author"
write_pr "$sha" "dependabot[bot]" "release/next" false null
expect_skip "release branch"
write_pr "$sha" "dependabot[bot]" "dependabot/go_modules/example" true null
expect_skip "draft pull request"
write_pr "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" "dependabot[bot]" "dependabot/go_modules/example" false null
expect_skip "stale head"
write_pr "$sha" "dependabot[bot]" "dependabot/go_modules/example" false '{"merge_method":"squash"}'
expect_skip "auto-merge already enabled"

echo "dependabot auto-merge workflow check: passed"
