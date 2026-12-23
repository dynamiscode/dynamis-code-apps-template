#!/bin/sh
set -eu

migration_regex='^(template|company)_[0-9]{14}_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}_[a-z0-9_]+\.sql$'

if [ "$#" -eq 1 ] && [ "$1" = "--staged" ]; then
	added=$(git diff --cached --no-renames --name-only --diff-filter=A -- internal/platform/database/migrations internal/appmodules || :)
	[ -n "$added" ] || exit 0
	for file in $added; do
		case "$file" in
			internal/platform/database/migrations/*.sql|internal/appmodules/*/migrations/migrations/*.sql) ;;
			*) continue ;;
		esac
		name=${file##*/}
		printf '%s\n' "$name" | grep -Eq "$migration_regex" || continue
		stream=${name%%_*}
		existing=$(git ls-tree -r --name-only HEAD -- internal/platform/database/migrations internal/appmodules |
			sed 's#.*/##' |
			grep -E "$migration_regex" || :)
		if printf '%s\n' "$existing" | grep -Fxq "$name"; then
			continue
		fi
		latest=$(printf '%s\n' "$existing" | grep -E "^${stream}_" | LC_ALL=C sort | tail -n 1 || :)
		[ -n "$latest" ] || continue
		if [ "$(printf '%s\n%s\n' "$latest" "$name" | LC_ALL=C sort | head -n 1)" = "$name" ]; then
			printf 'Staged %s migration sorts before existing migration %s: %s\n' "$stream" "$latest" "$name" >&2
			exit 1
		fi
	done
	exit 0
fi

if [ "$#" -ne 2 ]; then
	echo "usage: $0 BASE HEAD | --staged" >&2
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

# Branch-only migrations may be renumbered or revised before reaching main.
# Every exception pins the commit, absent base paths, and exact blobs.
branch_renamed() {
	old=$1 new=$2 blob=$3
	[ "$deleted" = "$path/$old" ] &&
		! git cat-file -e "$base:$path/$old" 2>/dev/null &&
		! git cat-file -e "$base:$path/$new" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$path/$old")" = "$blob" ] &&
		[ "$(git rev-parse "$commit:$path/$new")" = "$blob" ]
}

branch_renamed_pair() {
	old1=$1 old2=$2 new1=$3 new2=$4 blob1=$5 blob2=$6
	[ "$deleted" = "$path/$old1
$path/$old2" ] &&
		! git cat-file -e "$base:$path/$old1" 2>/dev/null &&
		! git cat-file -e "$base:$path/$old2" 2>/dev/null &&
		! git cat-file -e "$base:$path/$new1" 2>/dev/null &&
		! git cat-file -e "$base:$path/$new2" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$path/$old1")" = "$blob1" ] &&
		[ "$(git rev-parse "$commit:$path/$new1")" = "$blob1" ] &&
		[ "$(git rev-parse "$commit^:$path/$old2")" = "$blob2" ] &&
		[ "$(git rev-parse "$commit:$path/$new2")" = "$blob2" ]
}

branch_revised() {
	file=$1 before=$2 after=$3
	[ "$changed" = "$path/$file" ] &&
		! git cat-file -e "$base:$path/$file" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$path/$file")" = "$before" ] &&
		[ "$(git rev-parse "$commit:$path/$file")" = "$after" ]
}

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
	if [ "$commit" = 0be7abdfe46e7b18e09b5036850c913af0e11652 ] &&
		branch_renamed "template_20200101000333_61100000-0000-4000-8000-000000000448_principal_movements.sql" "template_20200101000333_61100000-0000-4000-8000-000000000548_principal_movements.sql" 295331d8ac4263481efe8e2219b28cc561f9c71b; then deleted=; fi
	if [ "$commit" = 83df90dc841a4d13fa766d0057efc2ea0d4a949c ] &&
		branch_renamed "template_20200101000223_23d12c3a-20c2-4e6e-a94a-8f9b006913ea_group_sessions.sql" "template_20200101000302_23d12c3a-20c2-4e6e-a94a-8f9b006913ea_group_sessions.sql" 1c924914a28bc4f72818086ad527a8d93879caa8; then deleted=; fi
	if [ "$commit" = 18df93d903c888df0ecae1c6523ce1347813a93d ] &&
		branch_renamed "template_20200101000300_2c8b92a5-99e0-482b-847e-3a83f355ab81_reply_sources.sql" "template_20200101000303_2c8b92a5-99e0-482b-847e-3a83f355ab81_reply_sources.sql" 501ecdb051b7688b321b87c45553d74cd426982d; then deleted=; fi
	if [ "$commit" = 3c721998d16f0ba32bb294b669b14421eb45f93c ] &&
		branch_renamed_pair "template_20200101000412_6d1dcf0e-8da8-4879-b96c-5f32534ed9c3_finance_direct_movements.sql" "template_20200101000413_680af0aa-9847-4b29-bd95-3018517cae89_transaction_source_links.sql" "template_20200101000300_6d1dcf0e-8da8-4879-b96c-5f32534ed9c3_finance_direct_movements.sql" "template_20200101000301_680af0aa-9847-4b29-bd95-3018517cae89_transaction_source_links.sql" 19ee707dc3b8c1bd5cae42ced7496cb4ecee5c68 6a7eddbd2e28143c826e312bfbd019c823f5cdd6; then deleted=; fi
	if [ "$commit" = 700f7fcb434afafb9a11a07135625d5afa635c77 ] &&
		branch_renamed "template_20200101000400_61100000-0000-4000-8000-000000000445_receivables.sql" "template_20200101000259_61100000-0000-4000-8000-000000000445_receivables.sql" ad2d02d0215582457abc0011efa6879dfb3fd607; then deleted=; fi
	if [ "$commit" = 2d5db1f69081704d30a5b9f416e10d765ba5af6b ] &&
		branch_renamed "template_20200101000404_f10bbf19-631e-4e93-8f89-8c3154555071_stripe_event_intake.sql" "template_20200101000258_f10bbf19-631e-4e93-8f89-8c3154555071_stripe_event_intake.sql" 869f48672ea920acde49bbf2f3ed6204845bb716; then deleted=; fi
	if [ "$commit" = d15fa1720d71f9d8ddaf0bb75a65ddaac5a4fec0 ] &&
		branch_renamed "template_20200101000416_61100000-0000-4000-8000-000000000470_customer_grants.sql" "template_20200101000257_61100000-0000-4000-8000-000000000470_customer_grants.sql" fc719a6e4413cbb8c3fca98000869f87a6e6eb07; then deleted=; fi
	if [ "$commit" = 18d97b9402947c1b16723f90b7108d1a2f07ea32 ] &&
		branch_renamed "template_20200101000408_2af37c4d-49a9-4dd7-b40f-c66a44189721_suppliers.sql" "template_20200101000256_2af37c4d-49a9-4dd7-b40f-c66a44189721_suppliers.sql" d284d7168c4cd65d34cad67b13f7abca0c84e2c1; then deleted=; fi
	if [ "$commit" = 099400a01386c0e2da9df4e82426f2f4190ad091 ] &&
		branch_renamed "template_20200101000231_69eb01a2-29b6-46b2-8c12-2b7f1e3b0231_onboarding.sql" "template_20200101000254_69eb01a2-29b6-46b2-8c12-2b7f1e3b0231_onboarding.sql" a872cd4ca14e67988f5f0d4ff1dedd3c6048ad82; then deleted=; fi
	if [ "$commit" = b24b8a805f026fe2454d2a4cf9577c8d0adb2856 ] &&
		branch_renamed "template_20200101000215_85169df7-9d1a-43cb-a052-dfb9316d6f5e_review_cases.sql" "template_20200101000255_85169df7-9d1a-43cb-a052-dfb9316d6f5e_review_cases.sql" 4cae2aca7a8ac2c59697148f6d249a5cb3408c62; then deleted=; fi
	if [ "$commit" = a30b6936c10e1a603b4cc3dde71b3d7f30f48437 ] &&
		branch_renamed "template_20200101000211_5492be61-b1ea-4a6d-99d2-12ee31ff56d7_client_communication_preferences.sql" "template_20200101000253_5492be61-b1ea-4a6d-99d2-12ee31ff56d7_client_communication_preferences.sql" 31ac081841fbeb82479d0afbeeba6f0c2fe03590; then deleted=; fi
	if [ "$commit" = e1077cd6db941d0e5c2e120ee889d77cf0499823 ] &&
		branch_renamed "template_20200101000434_61100000-0000-4000-8000-000000000441_client_outbound_messages.sql" "template_20200101000435_61100000-0000-4000-8000-000000000441_client_outbound_messages.sql" be1e7104efa9f0d7576cc6cdeff1b69d440f1071; then deleted=; fi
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
	if [ "$commit" = 03f592e69ff17bc3583d984c8a90b0d28a7c74d1 ] &&
		branch_revised "template_20200101000404_f10bbf19-631e-4e93-8f89-8c3154555071_stripe_event_intake.sql" 59e4b75bd27a1ee707c23f67f6c7b0a7a24a08d8 869f48672ea920acde49bbf2f3ed6204845bb716; then changed=; fi
	if [ "$commit" = a8abefcda0f227d2e2dde9a16486a686dbf0f3e4 ] &&
		branch_revised "template_20200101000416_61100000-0000-4000-8000-000000000470_customer_grants.sql" 703e4c04b87ed4a159ca60d3cdbe94bb3c296879 fc719a6e4413cbb8c3fca98000869f87a6e6eb07; then changed=; fi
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

# A branch may develop migrations before the target branch advances. Check the
# final tree against the target tip so a new migration cannot sort before a
# migration already released there.
for stream in template company; do
	latest=$(git ls-tree -r --name-only "$1" -- "$path" |
		sed 's#.*/##' |
		grep -E "^${stream}_[0-9]{14}_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}_[a-z0-9_]+\.sql$" |
		LC_ALL=C sort | tail -n 1 || :)
	[ -n "$latest" ] || continue
	for file in $(git ls-tree -r --name-only "$2" -- "$path"); do
		name=${file##*/}
		printf '%s\n' "$name" | grep -Eq "^${stream}_[0-9]{14}_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}_[a-z0-9_]+\.sql$" || continue
		git cat-file -e "$1:$file" 2>/dev/null && continue
		if [ "$(printf '%s\n%s\n' "$latest" "$name" | LC_ALL=C sort | head -n 1)" = "$name" ]; then
			printf 'New %s migration sorts before existing migration %s: %s\n' "$stream" "$latest" "$name" >&2
			exit 1
		fi
	done
done

