#!/bin/sh
set -eu

# Input: go list import path and test-file counts. Assign the largest packages first.
input=$1
output=$2
mkdir -p "$output"
awk 'NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ { exit 1 }' "$input"
awk '{ print $1, $2 + $3 }' "$input" | LC_ALL=C sort -k2,2nr -k1,1 | awk -v output="$output" '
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
  NF != 2 || $2 !~ /^[0-9]+$/ { print "invalid package input: " $0 > "/dev/stderr"; exit 1 }
  seen[$1]++ { print "duplicate package: " $1 > "/dev/stderr"; exit 1 }
  $1 == uiapi || $1 == scaffold { next }
  {
    shard = 0
    for (i = 1; i < 3; i++) if (load[i] < load[shard]) shard = i
    print $1 >> file[shard]
    count[shard]++
    load[shard] += $2 + 1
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
