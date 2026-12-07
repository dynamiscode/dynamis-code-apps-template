package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

const migrationUUID = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

var identifiedName = regexp.MustCompile(`^(` + migrationUUID + `)_.+\.sql$`)
var migrationID = regexp.MustCompile(`^` + migrationUUID + `$`)

type identifiedMigration struct {
	id, parent, name, sql, checksum string
	position                        int
}

func knownLegacyVersion(version int64) bool {
	return version >= 1 && version <= 99 && (version <= 71 || version >= 75 && version <= 80 || version >= 82)
}

func identifiedFilename(name string) bool {
	return identifiedName.MatchString(name)
}

func loadIdentifiedMigrations(source fs.FS) ([]identifiedMigration, error) {
	names, err := fs.Glob(source, "migrations/*.sql")
	if err != nil {
		return nil, fmt.Errorf("list identified migrations: %w", err)
	}
	byID := make(map[string]identifiedMigration)
	children := make(map[string]string)
	for _, name := range names {
		match := identifiedName.FindStringSubmatch(path.Base(name))
		if match == nil {
			continue
		}
		contents, err := fs.ReadFile(source, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", name, err)
		}
		lines := strings.SplitN(string(contents), "\n", 3)
		if len(lines) != 3 || lines[0] != "-- migration: "+match[1] || !strings.HasPrefix(lines[1], "-- parent: ") {
			return nil, fmt.Errorf("migration %q requires -- migration: <filename UUID> and -- parent: <UUID|legacy> headers", name)
		}
		parent := strings.TrimPrefix(lines[1], "-- parent: ")
		if parent != "legacy" && !migrationID.MatchString(parent) {
			return nil, fmt.Errorf("migration %q has invalid parent %q", name, parent)
		}
		id := match[1]
		if _, ok := byID[id]; ok {
			return nil, fmt.Errorf("duplicate migration ID %s", id)
		}
		if sibling, ok := children[parent]; ok {
			return nil, fmt.Errorf("divergent migrations %s and %s share parent %s; manual reconciliation required", sibling, id, parent)
		}
		sum := sha256.Sum256(contents)
		byID[id] = identifiedMigration{id: id, parent: parent, name: name, sql: string(contents), checksum: fmt.Sprintf("%x", sum)}
		children[parent] = id
	}
	for _, m := range byID {
		if m.parent != "legacy" {
			if _, ok := byID[m.parent]; !ok {
				return nil, fmt.Errorf("migration %s requires missing parent %s", m.id, m.parent)
			}
		}
	}
	ordered := make([]identifiedMigration, 0, len(byID))
	for id := children["legacy"]; id != ""; id = children[id] {
		m := byID[id]
		m.position = len(ordered) + 1
		ordered = append(ordered, m)
	}
	if len(ordered) != len(byID) {
		return nil, fmt.Errorf("identified migrations contain a cycle or disconnected history")
	}
	return ordered, nil
}

func preflightIdentifiedMigrations(ctx context.Context, tx *sql.Tx, migrations []identifiedMigration) ([]identifiedMigration, bool, error) {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations_identified (
		migration_id TEXT PRIMARY KEY,
		checksum TEXT NOT NULL,
		position BIGINT NOT NULL UNIQUE,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return nil, false, fmt.Errorf("create identified migration history: %w", err)
	}
	rows, err := tx.QueryContext(ctx, "SELECT migration_id, checksum, position FROM schema_migrations_identified ORDER BY position")
	if err != nil {
		return nil, false, fmt.Errorf("read identified migration history: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id, checksum string
		var position int
		if err := rows.Scan(&id, &checksum, &position); err != nil {
			return nil, false, fmt.Errorf("scan identified migration history: %w", err)
		}
		if count >= len(migrations) || migrations[count].id != id || position != count+1 {
			return nil, false, fmt.Errorf("divergent or unknown applied migration %s at position %d: manual reconciliation required", id, position)
		}
		if migrations[count].checksum != checksum {
			return nil, false, fmt.Errorf("applied migration %s checksum changed: manual reconciliation required", id)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate identified migration history: %w", err)
	}
	return migrations[count:], count > 0, nil
}
