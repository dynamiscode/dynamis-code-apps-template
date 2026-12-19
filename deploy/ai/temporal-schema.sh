#!/bin/sh
set -eu

setup_database() {
    temporal-sql-tool --db "$1" create --defaultdb postgres
    temporal-sql-tool --db "$1" setup-schema -v 0.0
    temporal-sql-tool --db "$1" update-schema --schema-name "$2"
}

setup_database temporal postgresql/v12/temporal
setup_database temporal_visibility postgresql/v12/visibility
