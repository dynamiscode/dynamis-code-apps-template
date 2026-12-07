#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: $0 BASE HEAD" >&2
	exit 2
fi

base=$(git merge-base "$1" "$2")
head=$2
path=internal/platform/database/migrations

# Include each retained commit so a rename made during development
# cannot disappear from the final tree comparison.
for commit in $(git rev-list "$base..$head"); do
	deleted=$(git diff-tree --no-renames --no-commit-id --diff-filter=D --name-only -r "$commit^" "$commit" -- "$path")
	# This branch-only migration was renumbered during the main merge after
	# its number collided. It was applied only to disposable databases.
	if [ "$commit" = 4c58ed48f3318aa378dfd43362fcd3044c8f42ea ] &&
		[ "$deleted" = "$path/000051_public_intake_encrypted_token.sql" ] &&
		! git cat-file -e "$base:$deleted" 2>/dev/null &&
		[ "$(git rev-parse "$commit^:$deleted")" = 180440452d6560b7a80f6ba318f243c633b0d973 ] &&
		[ "$(git rev-parse "$commit:$path/000055_public_intake_encrypted_token.sql")" = 180440452d6560b7a80f6ba318f243c633b0d973 ]; then
		continue
	fi
	if [ -n "$deleted" ]; then
		printf 'Migration removed or renamed in commit %s:\n%s\n' "$commit" "$deleted" >&2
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
				if git cat-file -e "$1:$file" 2>/dev/null &&
					[ "$(git rev-parse "$1:$file")" = "$(git rev-parse "$commit:$file")" ]; then
					continue
				fi
				printf 'New numeric migration in commit %s (legacy history ends at 99): %s\n' "$commit" "$file" >&2
				exit 1
				;;
		esac
	done <<EOF
$added
EOF
done

changed=$(git diff --no-renames --name-only --diff-filter=M "$base" "$head" -- "$path")
if [ -n "$changed" ]; then
	printf 'Existing migrations changed:\n%s\n' "$changed" >&2
	exit 1
fi
