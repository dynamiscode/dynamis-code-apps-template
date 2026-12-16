#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: $0 BASE HEAD" >&2
	exit 2
fi

base=$(git merge-base "$1" "$2")
head=$2
path=internal/platform/database/migrations

# The tree IDs pin every original filename and blob, and every mapped filename
# and unchanged blob. The conversion must happen in one commit.
original_tree=2f1f2cc0be0d44576b02b3ad31eed3e65044799e
converted_tree=81b81a1346ff732ad2e3051a71bea4e793762e57
converted=0

# Inspect each retained commit, including changes later reverted.
for commit in $(git rev-list --reverse "$base..$head"); do
	before=$(git rev-parse "$commit^:$path" 2>/dev/null || :)
	after=$(git rev-parse "$commit:$path" 2>/dev/null || :)
	if [ "$before" = "$original_tree" ] && [ "$after" = "$converted_tree" ]; then
		converted=1
		continue
	fi
	deleted=$(git diff-tree --no-renames --no-commit-id --diff-filter=D --name-only -r "$commit^" "$commit" -- "$path")
	# This branch-only migration was renumbered during the main merge after
	# its number collided. It was applied only to disposable databases.
	if [ "$commit" = 4c58ed48f3318aa378dfd43362fcd3044c8f42ea ] &&
		[ "$deleted" = "$path/000051_public_intake_encrypted_token.sql" ] &&
		! git cat-file -e "$base:$deleted" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$deleted")" = 180440452d6560b7a80f6ba318f243c633b0d973 ] &&
		[ "$(git rev-parse "$commit:$path/000055_public_intake_encrypted_token.sql")" = 180440452d6560b7a80f6ba318f243c633b0d973 ]; then
		deleted=
	fi
	# This branch-only migration was renumbered during the AI integration merge
	# after its number collided. It was applied only to disposable databases.
	if [ "$commit" = ef74b05135b7dc9faaa0eeb4380a52e5f0798622 ] &&
		[ "$deleted" = "$path/template_20200101000149_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql" ] &&
		! git cat-file -e "$base:$deleted" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$deleted")" = dffb4fb42bf2dee7c864d11807db6694eac82e80 ] &&
		[ "$(git rev-parse "$commit:$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql")" = dffb4fb42bf2dee7c864d11807db6694eac82e80 ]; then
		deleted=
	fi
	if [ -n "$deleted" ]; then
		printf 'Migration removed or renamed in commit %s:\n%s\n' "$commit" "$deleted" >&2
		exit 1
	fi
	changed=$(git diff-tree --no-renames --no-commit-id --diff-filter=M --name-only -r "$commit^" "$commit" -- "$path")
	if [ -n "$changed" ]; then
		printf 'Existing migrations changed in commit %s:\n%s\n' "$commit" "$changed" >&2
		exit 1
	fi
	added=$(git diff-tree --no-renames --no-commit-id --diff-filter=A --name-only -r "$commit^" "$commit" -- "$path")
	while IFS= read -r file; do
		name=${file##*/}
		case "$name" in
			*_*.sql)
				version=${name%%_*}
				case "$version" in
					''|*[!0-9]*) continue ;;
				esac
				if [ "$commit" = 4c58ed48f3318aa378dfd43362fcd3044c8f42ea ] &&
					[ "$file" = "$path/000055_public_intake_encrypted_token.sql" ] &&
					[ "$(git rev-parse "$commit:$file")" = 180440452d6560b7a80f6ba318f243c633b0d973 ]; then
					continue
				fi
				if [ "$converted" -eq 0 ] && git cat-file -e "$1:$file" 2>/dev/null &&
					[ "$(git rev-parse "$1:$file")" = "$(git rev-parse "$commit:$file")" ]; then
					continue
				fi
				printf 'New numeric migration in commit %s: %s\n' "$commit" "$file" >&2
				exit 1
				;;
		esac
	done <<EOF
$added
EOF
done

