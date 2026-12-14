#!/bin/sh
set -eu

# Fails when a .tsx file uses SubmitButton (JSX tag, member, or import) without
# containing AppForm. lib/app-form.tsx defines SubmitButton, so it is excluded.
# A bare word in a comment is not a use and does not match.
root="${1:-.}"
status=0
for file in $(find "$root/frontend/src" -name '*.tsx' -not -path '*/lib/app-form.tsx' 2>/dev/null); do
	if grep -Eq '<[^>]*SubmitButton|\.SubmitButton([^A-Za-z0-9_$]|$)|import[^;]*SubmitButton' "$file" && ! grep -q 'AppForm' "$file"; then
		echo "SubmitButton used without AppForm: $file" >&2
		status=1
	fi
done
exit "$status"
