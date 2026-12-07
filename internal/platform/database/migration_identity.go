package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

const migrationUUID = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

var identifiedName = regexp.MustCompile(`^(template|company)_([0-9]{14})_(` + migrationUUID + `)_([a-z0-9_]+)\.sql$`)
var migrationID = regexp.MustCompile(`^` + migrationUUID + `$`)
var migrationHash = regexp.MustCompile(`^[0-9a-f]{64}$`)
var legacyName = regexp.MustCompile(`^[0-9]+_`)

type identifiedMigration struct {
	stream, id, timestamp, name, sql, checksum string
	position                                   int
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
	seen := make(map[string]bool)
	migrations := make([]identifiedMigration, 0, len(names))
	for _, name := range names {
		base := path.Base(name)
		if legacyName.MatchString(base) {
			continue
		}
		match := identifiedName.FindStringSubmatch(base)
		if match == nil {
			return nil, fmt.Errorf("migration %q must use <template|company>_<UTC timestamp>_<uuid>_<description>.sql", name)
		}
		if _, err := time.Parse("20060102150405", match[2]); err != nil || strings.HasPrefix(match[2], "0000") {
			return nil, fmt.Errorf("migration %q has invalid UTC timestamp", name)
		}
		if seen[match[3]] {
			return nil, fmt.Errorf("duplicate migration ID %s", match[3])
		}
		seen[match[3]] = true
		contents, err := fs.ReadFile(source, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", name, err)
		}
		sum := sha256.Sum256(contents)
		migrations = append(migrations, identifiedMigration{
			stream: match[1], timestamp: match[2], id: match[3], name: name,
			sql: string(contents), checksum: fmt.Sprintf("%x", sum),
		})
	}
	slices.SortFunc(migrations, func(a, b identifiedMigration) int {
		if a.stream != b.stream {
			if a.stream == "template" {
				return -1
			}
			return 1
		}
		if n := strings.Compare(a.timestamp, b.timestamp); n != 0 {
			return n
		}
		return strings.Compare(a.id, b.id)
	})
	positions := map[string]int{}
	for i := range migrations {
		positions[migrations[i].stream]++
		migrations[i].position = positions[migrations[i].stream]
	}
	return migrations, nil
}

type migrationReview struct {
	templateID, templateHash, companyID, companyHash string
}

func reviewObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("expected object")
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("expected field name")
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate field %q", key)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data")
	}
	return fields, nil
}

func loadMigrationReviews(source fs.FS, migrations []identifiedMigration) (map[migrationReview]bool, error) {
	data, err := fs.ReadFile(source, "migration_reviews.json")
	if err != nil {
		return nil, fmt.Errorf("read migration reviews: %w", err)
	}
	fields, err := reviewObject(data)
	if err != nil {
		return nil, fmt.Errorf("invalid migration reviews: %w", err)
	}
	raw, ok := fields["reviews"]
	if !ok || len(fields) != 1 || len(raw) == 0 || raw[0] != '[' {
		return nil, fmt.Errorf("invalid migration reviews: expected only a reviews array")
	}
	var records []json.RawMessage
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("invalid migration reviews: %w", err)
	}
	byID := make(map[string]identifiedMigration, len(migrations))
	for _, migration := range migrations {
		byID[migration.id] = migration
	}
	reviews := make(map[migrationReview]bool, len(records))
	for _, record := range records {
		fields, err := reviewObject(record)
		if err != nil {
			return nil, fmt.Errorf("invalid migration review: %w", err)
		}
		var review migrationReview
		targets := map[string]*string{
			"template_id": &review.templateID, "template_sha256": &review.templateHash,
			"company_head_id": &review.companyID, "company_head_sha256": &review.companyHash,
		}
		if len(fields) != len(targets) {
			return nil, fmt.Errorf("invalid migration review: expected four fields")
		}
		for key, target := range targets {
			value, ok := fields[key]
			if !ok || json.Unmarshal(value, target) != nil || *target == "" {
				return nil, fmt.Errorf("invalid migration review field %q", key)
			}
		}
		if !migrationID.MatchString(review.templateID) || !migrationID.MatchString(review.companyID) ||
			!migrationHash.MatchString(review.templateHash) || !migrationHash.MatchString(review.companyHash) {
			return nil, fmt.Errorf("invalid migration review identifiers or checksums")
		}
		template, templateOK := byID[review.templateID]
		company, companyOK := byID[review.companyID]
		if !templateOK || template.stream != "template" || template.checksum != review.templateHash ||
			!companyOK || company.stream != "company" || company.checksum != review.companyHash {
			return nil, fmt.Errorf("migration review references missing, wrong-stream, or changed migrations %s and %s", review.templateID, review.companyID)
		}
		if reviews[review] {
			return nil, fmt.Errorf("duplicate migration review for %s and %s", review.templateID, review.companyID)
		}
		reviews[review] = true
	}
	return reviews, nil
}

func preflightIdentifiedMigrations(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver, migrations []identifiedMigration, reviews map[migrationReview]bool) ([]identifiedMigration, bool, error) {
	existsQuery := `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations_identified')`
	if driver == config.Postgres {
		existsQuery = `SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE oid = to_regclass('schema_migrations_identified') AND relkind IN ('r', 'p'))`
	}
	var oldExists bool
	if err := tx.QueryRowContext(ctx, existsQuery).Scan(&oldExists); err != nil {
		return nil, false, fmt.Errorf("check draft migration history: %w", err)
	}
	if oldExists {
		var hasRows bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_identified)`).Scan(&hasRows); err != nil {
			return nil, false, fmt.Errorf("read draft migration history: %w", err)
		}
		if hasRows {
			return nil, false, fmt.Errorf("draft schema_migrations_identified contains history: reviewed deployment-specific conversion required")
		}
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations_streamed (
		stream TEXT NOT NULL,
		migration_id TEXT NOT NULL,
		checksum TEXT NOT NULL,
		position BIGINT NOT NULL,
		applied_at TEXT NOT NULL,
		PRIMARY KEY (stream, migration_id),
		UNIQUE (stream, position),
		UNIQUE (migration_id)
	)`); err != nil {
		return nil, false, fmt.Errorf("create streamed migration history: %w", err)
	}
	rows, err := tx.QueryContext(ctx, "SELECT stream, migration_id, checksum, position FROM schema_migrations_streamed ORDER BY stream, position")
	if err != nil {
		return nil, false, fmt.Errorf("read streamed migration history: %w", err)
	}
	defer rows.Close()
	byStream := map[string][]identifiedMigration{"template": nil, "company": nil}
	for _, m := range migrations {
		byStream[m.stream] = append(byStream[m.stream], m)
	}
	counts := map[string]int{}
	hasHistory := false
	for rows.Next() {
		var stream, id, checksum string
		var position int
		if err := rows.Scan(&stream, &id, &checksum, &position); err != nil {
			return nil, false, fmt.Errorf("scan streamed migration history: %w", err)
		}
		count := counts[stream]
		source, ok := byStream[stream]
		if !ok || count >= len(source) || source[count].id != id || position != count+1 {
			return nil, false, fmt.Errorf("divergent or unknown applied %s migration %s at position %d: reviewed deployment-specific conversion required", stream, id, position)
		}
		if source[count].checksum != checksum {
			return nil, false, fmt.Errorf("applied migration %s checksum changed: reviewed deployment-specific conversion required", id)
		}
		counts[stream]++
		hasHistory = true
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate streamed migration history: %w", err)
	}
	var pending []identifiedMigration
	for _, m := range migrations {
		if m.stream == "template" && m.position > counts[m.stream] && counts["company"] > 0 {
			head := byStream["company"][counts["company"]-1]
			if !reviews[migrationReview{m.id, m.checksum, head.id, head.checksum}] {
				return nil, false, fmt.Errorf("template migration %s requires review against applied company head %s", m.id, head.id)
			}
		}
		if m.position > counts[m.stream] {
			pending = append(pending, m)
		}
	}
	return pending, hasHistory, nil
}
