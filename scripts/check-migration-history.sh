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
	# These branch-only AI migrations were revised on the branch before
	# reaching main. They are absent from the base and were applied only
	# to disposable databases.
	if [ "$commit" = 01370a85626dbbca807a7557f9d61e9632385f97 ] &&
		[ "$changed" = "$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql
$path/template_20200101000155_e6a7b8c9-d0e1-4f2a-9b3c-4d5e6f7a8b9c_ai_budgets_usage.sql
$path/template_20200101000158_b7e8f901-5c21-4a47-92d6-31e0e2f8a6b4_ai_provider_catalog.sql
$path/template_20200101000159_c3f1a7d2-2b4e-4f6a-9d1b-8e5f6a7b8c9d_ai_run_provider_traits.sql" ] &&
		! git cat-file -e "$base:$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql" 2>/dev/null &&
		! git cat-file -e "$base:$path/template_20200101000155_e6a7b8c9-d0e1-4f2a-9b3c-4d5e6f7a8b9c_ai_budgets_usage.sql" 2>/dev/null &&
		! git cat-file -e "$base:$path/template_20200101000158_b7e8f901-5c21-4a47-92d6-31e0e2f8a6b4_ai_provider_catalog.sql" 2>/dev/null &&
		! git cat-file -e "$base:$path/template_20200101000159_c3f1a7d2-2b4e-4f6a-9d1b-8e5f6a7b8c9d_ai_run_provider_traits.sql" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql")" = dffb4fb42bf2dee7c864d11807db6694eac82e80 ] &&
		[ "$(git rev-parse "$commit:$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql")" = d54d9183d31f1fc4c34cab6f9136f337791055a2 ] &&
		[ "$(git rev-parse "$commit^:$path/template_20200101000155_e6a7b8c9-d0e1-4f2a-9b3c-4d5e6f7a8b9c_ai_budgets_usage.sql")" = 692cab3f1418b16f14bfa3e49af76f5f9c91e0b2 ] &&
		[ "$(git rev-parse "$commit:$path/template_20200101000155_e6a7b8c9-d0e1-4f2a-9b3c-4d5e6f7a8b9c_ai_budgets_usage.sql")" = 35265b618c9252232e58f8f309688dcf0f7b8f6a ] &&
		[ "$(git rev-parse "$commit^:$path/template_20200101000158_b7e8f901-5c21-4a47-92d6-31e0e2f8a6b4_ai_provider_catalog.sql")" = 1cd8a02cbceeb7a2cf460ce153ff036cbe888df8 ] &&
		[ "$(git rev-parse "$commit:$path/template_20200101000158_b7e8f901-5c21-4a47-92d6-31e0e2f8a6b4_ai_provider_catalog.sql")" = 7a7f329317d1e0244ee4428b4c5b1b323317b209 ] &&
		[ "$(git rev-parse "$commit^:$path/template_20200101000159_c3f1a7d2-2b4e-4f6a-9d1b-8e5f6a7b8c9d_ai_run_provider_traits.sql")" = 61a2243ded259e618793bdd45d580860ed0d9dff ] &&
		[ "$(git rev-parse "$commit:$path/template_20200101000159_c3f1a7d2-2b4e-4f6a-9d1b-8e5f6a7b8c9d_ai_run_provider_traits.sql")" = f37a17d45ffa059b0e4463af5e2ab293332ba146 ]; then
		changed=
	fi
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

