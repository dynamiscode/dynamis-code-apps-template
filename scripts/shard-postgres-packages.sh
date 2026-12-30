#!/bin/sh
set -eu

# Input: go list import path and test-file counts. Assign the largest packages first.
# Weights accept module-relative or full import paths. Unmeasured packages use test-file counts.
input=$1
output=$2
weights=${3:-}
mkdir -p "$output"
awk 'NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ { exit 1 }' "$input"
if [ -n "$weights" ]; then
  test -r "$weights"
  awk -F '\t' '
    /^#/ || NF == 0 { next }
    NF != 2 || $1 == "" || $2 !~ /^[0-9]+$/ { print "invalid shard weight: " $0 > "/dev/stderr"; exit 1 }
  ' "$weights"
fi
awk -v weights="$weights" '
  BEGIN {
    if (weights != "") {
      while ((getline line < weights) > 0) {
        if (line ~ /^#/ || line == "") continue
        split(line, parts, "\t")
        path = parts[1]
        if (index(path, "example.com/dynamis-code/apps-template/") != 1)
          path = "example.com/dynamis-code/apps-template/" path
        weight[path] = parts[2]
      }
      close(weights)
    }
  }
  NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ { exit 1 }
  {
    w = ($1 in weight) ? weight[$1] : ($2 + $3 + 1)
    print $1, w
  }
' "$input" | LC_ALL=C sort -k2,2nr -k1,1 | awk -v output="$output" '
  BEGIN {
    uiapi = "example.com/dynamis-code/apps-template/internal/uiapi"
    scaffold = "example.com/dynamis-code/apps-template/internal/scaffold"
    database = "example.com/dynamis-code/apps-template/internal/platform/database"
    for (i = 0; i < 3; i++) {
      file[i] = output "/" i
      printf "%s", "" > file[i]
      close(file[i])
    }
  }
  NF != 2 || $2 !~ /^[0-9]+$/ { print "invalid package weight: " $0 > "/dev/stderr"; exit 1 }
  seen[$1]++ { print "duplicate package: " $1 > "/dev/stderr"; exit 1 }
  $1 == uiapi || $1 == scaffold { next }
  {
    shard = 0
    for (i = 1; i < 3; i++) if (load[i] < load[shard]) shard = i
    print $1 >> file[shard]
    count[shard]++
    load[shard] += $2
  }
  END {
    if (!seen[uiapi] || !seen[scaffold] || !seen[database]) {
      print "required package missing" > "/dev/stderr"; exit 1
    }
    for (i = 0; i < 3; i++) if (!count[i]) {
      print "empty shard: " i > "/dev/stderr"; exit 1
    }
  }
'
