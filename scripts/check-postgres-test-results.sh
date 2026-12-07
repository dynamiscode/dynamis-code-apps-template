#!/bin/sh
set -eu

if [ "$#" -eq 2 ]; then
  jq -n -e --rawfile packages "$2" '
    ($packages | split("\n") | map(select(length > 0))) as $expected |
    reduce inputs as $event ({};
      if ($event.Test == null) and ($event.Action | IN("pass", "fail", "skip"))
      then .[$event.Package] += [$event.Action] else . end
    ) |
    . as $results |
    if ($expected | length) == 0 or ($expected | unique | length) != ($expected | length)
       or ([$results | keys[]] - $expected | length) != 0
       or ([$expected[] | select($results[.] != ["pass"] and $results[.] != ["skip"])] | length) != 0
    then "missing, duplicate, unexpected, or failed package result" | halt_error(1)
    else true end
  ' "$1"
  if ! grep -Fxq 'example.com/dynamis-code/apps-template/internal/platform/database' "$2"; then
    exit 0
  fi
fi


jq -n -e '
  ["TestEngagementActionCompletionUpgrade/postgres",
   "TestPostgresEngagementNameUpgrade",
   "TestPostgresWorkspaceCurrenciesUpgrade",
   "TestPostgresRemoveItemsUpgrade",
   "TestPostgresIdentifiedMigrationsApplyInOrderAndResume",
   "TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged",
   "TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged/template",
   "TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged/company",
   "TestPostgresIdentifiedMigrationFailureRollsBack",
   "TestPostgresIdentifiedMigrationDraftHistory",
   "TestPostgresIdentifiedMigrationDraftHistory/populated=false",
   "TestPostgresIdentifiedMigrationDraftHistory/populated=true",
   "TestPostgresIdentifiedMigrationReviewedCompanyFirst",
   "TestPostgresIdentifiedMigrationCompatibleInstallOrders",
   "TestPostgresIdentifiedMigrationCompatibleInstallOrders/fresh",
   "TestPostgresIdentifiedMigrationCompatibleInstallOrders/template-first",
   "TestPostgresIdentifiedMigrationCompatibleInstallOrders/company-first",
   "TestPostgresIdentifiedMigrationReviewedFailureRollsBack",
   "TestPostgresIdentifiedMigrationAdvisoryLock"] as $required |
  reduce inputs as $event ({};
    if $event.Package == "example.com/dynamis-code/apps-template/internal/platform/database"
       and ($event.Test | IN($required[]))
       and ($event.Action | IN("pass", "fail", "skip"))
    then .[$event.Test] += [$event.Action] else . end
  ) |
  [. as $results | $required[] | select($results[.] != ["pass"]) | "\(.): \($results[.] // "missing")"] |
  if length == 0 then true else .[] | halt_error(1) end
' "$1"
