#!/bin/sh
set -eu

script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/check-migration-history.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
git -C "$repo" init -q
git -C "$repo" config user.name Test
git -C "$repo" config user.email test@example.invalid
mkdir -p "$repo/internal/platform/database/migrations"
dir=$repo/internal/platform/database/migrations
printf 'first\n' > "$dir/000001_first.sql"
uuid=12345678-1234-4234-8234-123456789abc
existing="template_20260101000000_${uuid}_existing.sql"
second=company_20260101000000_abcdefab-cdef-4abc-8def-abcdefabcdef_second.sql
renamed=company_20260101000000_abcdefab-cdef-4abc-8def-abcdefabcdef_renamed.sql
printf 'identity\n' > "$dir/$existing"
company_existing=company_20260101000000_23456789-1234-4234-8234-123456789abc_existing.sql
printf 'company\n' > "$dir/$company_existing"
printf '{"reviews":[]}\n' > "$repo/internal/platform/database/migration_reviews.json"
git -C "$repo" config diff.renames true
git -C "$repo" add .
git -C "$repo" commit -qm base
base=$(git -C "$repo" rev-parse HEAD)
printf 'second\n' > "$dir/$second"
git -C "$repo" add .
git -C "$repo" commit -qm add
(cd "$repo" && sh "$script" "$base" HEAD)
git -C "$repo" mv "internal/platform/database/migrations/$second" "internal/platform/database/migrations/$renamed"
git -C "$repo" commit -qm rename
git -C "$repo" mv "internal/platform/database/migrations/$renamed" "internal/platform/database/migrations/$second"
git -C "$repo" commit -qm restore
if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
	echo 'expected restored migration rename to fail' >&2
	exit 1
fi
git -C "$repo" checkout -q "$base" --detach
printf 'changed\n' > "$dir/000001_first.sql"
git -C "$repo" add .
git -C "$repo" commit -qm modify
if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
	echo 'expected modified existing migration to fail' >&2
	exit 1
fi

for version in 000001 000081 000099 000100 000000100 999999999999999999999999; do
	git -C "$repo" checkout -q "$base" --detach
	printf 'new\n' > "$dir/${version}_too_late.sql"
	git -C "$repo" add .
	git -C "$repo" commit -qm 'numeric migration beyond cutoff'
	if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
		echo "expected new numeric migration $version to fail" >&2
		exit 1
	fi
done

git -C "$repo" checkout -q "$base" --detach
printf 'historical\n' > "$dir/000099_historical.sql"
git -C "$repo" add .
git -C "$repo" commit -qm 'target historical migration'
target=$(git -C "$repo" rev-parse HEAD)
git -C "$repo" checkout -q "$base" --detach
printf 'historical\n' > "$dir/000099_historical.sql"
git -C "$repo" add .
git -C "$repo" commit -qm 'branch historical migration'
(cd "$repo" && sh "$script" "$target" HEAD)

git -C "$repo" checkout -q "$base" --detach
printf 'different\n' > "$dir/000099_historical.sql"
git -C "$repo" add .
git -C "$repo" commit -qm 'divergent historical migration'
if (cd "$repo" && sh "$script" "$target" HEAD >/dev/null 2>&1); then
	echo 'expected divergent numeric migration to fail' >&2
	exit 1
fi

git -C "$repo" checkout -q "$base" --detach
printf '{"reviews":[{"template_id":"reviewed"}]}\n' > "$repo/internal/platform/database/migration_reviews.json"
git -C "$repo" add .
git -C "$repo" commit -qm 'update review manifest'
(cd "$repo" && sh "$script" "$base" HEAD)

for stream in template company; do
	git -C "$repo" checkout -q "$base" --detach
	file="${stream}_20260101000001_abcdefab-cdef-4abc-8def-abcdefabcdef_new.sql"
	printf 'new\n' > "$dir/$file"
	git -C "$repo" add .
	git -C "$repo" commit -qm "add $stream migration"
	(cd "$repo" && sh "$script" "$base" HEAD)
	git -C "$repo" rm -q "internal/platform/database/migrations/$file"
	git -C "$repo" commit -qm "delete $stream migration"
	if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
		echo "expected deleted $stream migration to fail" >&2
		exit 1
	fi

	for file in \
		"${stream}_20251231235959_abcdefab-cdef-4abc-8def-abcdefabcdef_too_early.sql" \
		"${stream}_20260101000000_00000000-0000-4000-8000-000000000000_earlier_uuid.sql"; do
		git -C "$repo" checkout -q "$base" --detach
		printf 'backfilled\n' > "$dir/$file"
		git -C "$repo" add .
		git -C "$repo" commit -qm "backfill $stream migration"
		if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
			echo "expected backfilled $stream migration $file to fail" >&2
			exit 1
		fi
	done
done

git -C "$repo" checkout -q "$base" --detach
git -C "$repo" mv "internal/platform/database/migrations/$existing" "internal/platform/database/migrations/template_20260101000000_${uuid}_renamed.sql"
git -C "$repo" commit -qm 'rename template migration'
git -C "$repo" mv "internal/platform/database/migrations/template_20260101000000_${uuid}_renamed.sql" "internal/platform/database/migrations/$existing"
git -C "$repo" commit -qm 'restore template migration'
if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
	echo 'expected restored template migration rename to fail' >&2
	exit 1
fi

for file in "$existing" "$company_existing"; do
	git -C "$repo" checkout -q "$base" --detach
	printf 'changed\n' > "$dir/$file"
	git -C "$repo" add .
	git -C "$repo" commit -qm 'modify stream migration'
	if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
		echo "expected modified migration $file to fail" >&2
		exit 1
	fi
done

for stream in template company; do
	git -C "$repo" reset -q --hard "$base"
	git -C "$repo" clean -fdq
	future="${stream}_20260101000001_abcdefab-cdef-4abc-8def-abcdefabcdef_future.sql"
	printf 'future\n' > "$dir/$future"
	git -C "$repo" add "$dir/$future"
	(cd "$repo" && sh "$script" --staged)

	for file in \
		"${stream}_20251231235959_abcdefab-cdef-4abc-8def-abcdefabcdef_too_early.sql" \
		"${stream}_20260101000000_00000000-0000-4000-8000-000000000000_earlier_uuid.sql"; do
		git -C "$repo" reset -q --hard "$base"
		git -C "$repo" clean -fdq
		printf 'backfilled\n' > "$dir/$file"
		git -C "$repo" add "$dir/$file"
		if (cd "$repo" && sh "$script" --staged >/dev/null 2>&1); then
			echo "expected staged $stream migration $file to fail" >&2
			exit 1
		fi
	done
done

git -C "$repo" reset -q --hard "$base"
git -C "$repo" clean -fdq
module_dir="$repo/internal/appmodules/ai/migrations/migrations"
mkdir -p "$module_dir"
module_backfill="template_20251231235959_abcdefab-cdef-4abc-8def-abcdefabcdef_module_backfill.sql"
printf 'backfilled\n' > "$module_dir/$module_backfill"
git -C "$repo" add "$module_dir/$module_backfill"
if (cd "$repo" && sh "$script" --staged >/dev/null 2>&1); then
	echo 'expected staged appmodule migration backfill to fail' >&2
	exit 1
fi

git -C "$repo" reset -q --hard "$base"
git -C "$repo" clean -fdq

git -C "$repo" checkout -q "$base" --detach
printf 'new\n' > "$dir/$second"
git -C "$repo" add .
git -C "$repo" commit -qm 'add stream migration'
printf 'tampered\n' > "$dir/$second"
git -C "$repo" add .
git -C "$repo" commit -qm 'tamper with new migration'
printf 'new\n' > "$dir/$second"
git -C "$repo" add .
git -C "$repo" commit -qm 'restore new migration'
if (cd "$repo" && sh "$script" "$base" HEAD >/dev/null 2>&1); then
	echo 'expected restored modification of new migration to fail' >&2
	exit 1
fi

# The exception pins a real commit and blob, so simulate Git's responses to
# exercise each condition without rewriting that commit in the test repository.
mkdir "$repo/bin"
cat > "$repo/bin/git" <<'EOF'
#!/bin/sh
commit=4c58ed48f3318aa378dfd43362fcd3044c8f42ea
path=internal/platform/database/migrations
blob=180440452d6560b7a80f6ba318f243c633b0d973
removed=$path/000051_public_intake_encrypted_token.sql
renamed=$path/000055_public_intake_encrypted_token.sql
case "$scenario" in
	access-*)
		commit=ef74b05135b7dc9faaa0eeb4380a52e5f0798622
		blob=dffb4fb42bf2dee7c864d11807db6694eac82e80
		removed=$path/template_20200101000149_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql
		renamed=$path/template_20200101000150_76e57e45-a0e9-42d1-b591-b1da66a82c18_ai_access_model_choices.sql
		;;
esac
original=2f1f2cc0be0d44576b02b3ad31eed3e65044799e
converted=81b81a1346ff732ad2e3051a71bea4e793762e57
case "$1" in
	merge-base) echo base ;;
	rev-list)
		case "$scenario" in
			access-other-commit) echo other ;;
			access-*) echo "$commit" ;;
			conversion-*) echo conversion ;;
			after-*) printf 'conversion\nlater\n' ;;
			other-commit) echo other ;;
			*) echo "$commit" ;;
		esac ;;
	diff-tree)
		case "$*" in
			*--diff-filter=D*)
				case "$scenario:$*" in
					after-delete:*later*) echo "$path/template_deleted.sql" ;;
					after-*:*) : ;;
					other-deletion:*|access-other-deletion:*) echo "$path/000050_other.sql" ;;
					*) echo "$removed" ;;
				esac ;;
			*--diff-filter=M*)
				case "$scenario:$*" in after-modify:*later*) echo "$path/template_changed.sql" ;; esac ;;
			*--diff-filter=A*)
				case "$scenario:$*" in after-numeric:*later*) echo "$path/000001_first.sql" ;; esac ;;
		esac ;;
	cat-file) [ "$scenario" = base-present ] || [ "$scenario" = after-numeric ] || [ "$scenario" = access-base-present ] ;;
	rev-parse)
		case "$scenario:$2" in
			conversion-wrong-original:conversion^:$path) echo changed ;;
			conversion-wrong-mapping:conversion:$path|conversion-changed-bytes:conversion:$path) echo changed ;;
			conversion-*:conversion^:$path|after-*:conversion^:$path) echo "$original" ;;
			conversion-*:conversion:$path|after-*:conversion:$path) echo "$converted" ;;
			old-hash:*^:*|new-hash:*:*/000055_*) echo changed ;;
			access-wrong-old:*^:$removed|access-wrong-new:*:$renamed) echo changed ;;
			*) echo "$blob" ;;
		esac ;;
	*) exit 2 ;;
esac
EOF
chmod +x "$repo/bin/git"
PATH="$repo/bin:$PATH" scenario=allowed sh "$script" base head
for scenario in base-present old-hash new-hash other-deletion other-commit; do
	if PATH="$repo/bin:$PATH" scenario="$scenario" sh "$script" base head >/dev/null 2>&1; then
		echo "expected migration exception to reject $scenario" >&2
		exit 1
	fi
done
PATH="$repo/bin:$PATH" scenario=access-allowed sh "$script" base head
for scenario in access-base-present access-wrong-old access-wrong-new access-other-deletion access-other-commit; do
	if PATH="$repo/bin:$PATH" scenario="$scenario" sh "$script" base head >/dev/null 2>&1; then
		echo "expected access migration exception to reject $scenario" >&2
		exit 1
	fi
done
PATH="$repo/bin:$PATH" scenario=conversion-exact sh "$script" base head
for scenario in conversion-wrong-original conversion-wrong-mapping conversion-changed-bytes after-delete after-modify after-numeric; do
	if PATH="$repo/bin:$PATH" scenario="$scenario" sh "$script" base head >/dev/null 2>&1; then
		echo "expected conversion guard to reject $scenario" >&2
		exit 1
	fi
done
echo 'migration history checks passed'
