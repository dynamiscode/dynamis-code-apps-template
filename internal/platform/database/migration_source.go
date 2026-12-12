package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

// MigrationSource contains the selected SQL migrations and their migration hooks.
type MigrationSource struct {
	FS    fs.FS
	Hooks []MigrationHook
}

// MigrationHook runs in the migration transaction after its migration SQL.
type MigrationHook struct {
	ID    string
	Apply func(context.Context, *sql.Tx, config.DatabaseDriver) error
}

// EngagementNamesMigrationHook backfills the display names introduced by Clients.
func EngagementNamesMigrationHook() MigrationHook {
	return MigrationHook{ID: "fe3aa7cf-8c2e-4c3a-a717-71ca34327861", Apply: func(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver) error {
		if err := backfillEngagementNames(ctx, tx, driver); err != nil {
			return fmt.Errorf("backfill engagement names: %w", err)
		}
		return nil
	}}
}

// WorkspaceCurrenciesMigrationHook backfills Core currency defaults after the migration.
func WorkspaceCurrenciesMigrationHook() MigrationHook {
	return MigrationHook{ID: "2a1c66a9-5f36-442c-8849-387cf5ca964b", Apply: func(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver) error {
		hasCatalogCurrencies, err := migrationTableExists(ctx, tx, driver, "catalog_currencies")
		if err != nil {
			return fmt.Errorf("check catalog currencies: %w", err)
		}
		if err := backfillWorkspaceCurrencies(ctx, tx, hasCatalogCurrencies); err != nil {
			return fmt.Errorf("backfill workspace currencies: %w", err)
		}
		return nil
	}}
}

// PresetExpiryMigrationHook backfills expiry dates for Identity presets.
func PresetExpiryMigrationHook() MigrationHook {
	return MigrationHook{ID: "c3589860-2255-4320-95c4-2b5e55435596", Apply: func(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver) error {
		if err := backfillPresetProposalExpiry(ctx, tx, driver); err != nil {
			return fmt.Errorf("backfill preset proposal expiry: %w", err)
		}
		return nil
	}}
}

// CombineMigrationSources merges selected migration assets and hooks.
func CombineMigrationSources(sources ...MigrationSource) (MigrationSource, error) {
	if len(sources) == 0 {
		return MigrationSource{}, fmt.Errorf("no migration sources selected")
	}
	if len(sources) == 1 {
		if err := validateMigrationSource(sources[0]); err != nil {
			return MigrationSource{}, err
		}
		return sources[0], nil
	}

	files := fstest.MapFS{}
	reviewRecords := make([]json.RawMessage, 0)
	var hooks []MigrationHook
	seenHooks := make(map[string]bool)
	for _, source := range sources {
		if source.FS == nil {
			return MigrationSource{}, fmt.Errorf("migration source has no filesystem")
		}
		foundReviews := false
		for _, hook := range source.Hooks {
			if hook.ID == "" || hook.Apply == nil {
				return MigrationSource{}, fmt.Errorf("migration hook must have an ID and apply function")
			}
			if seenHooks[hook.ID] {
				return MigrationSource{}, fmt.Errorf("duplicate migration hook owner %s", hook.ID)
			}
			seenHooks[hook.ID] = true
			hooks = append(hooks, hook)
		}
		if err := fs.WalkDir(source.FS, ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || name == "." {
				return nil
			}
			data, err := fs.ReadFile(source.FS, name)
			if err != nil {
				return fmt.Errorf("read migration source file %q: %w", name, err)
			}
			if name == "migration_reviews.json" {
				foundReviews = true
				records, err := migrationReviewRecords(data)
				if err != nil {
					return fmt.Errorf("read migration reviews: %w", err)
				}
				reviewRecords = append(reviewRecords, records...)
				return nil
			}
			if _, exists := files[name]; exists {
				return fmt.Errorf("duplicate migration path %q", name)
			}
			files[name] = &fstest.MapFile{Data: data}
			return nil
		}); err != nil {
			return MigrationSource{}, err
		}
		if !foundReviews {
			return MigrationSource{}, fmt.Errorf("migration source has no migration_reviews.json")
		}
	}
	reviews, err := json.Marshal(struct {
		Reviews []json.RawMessage `json:"reviews"`
	}{Reviews: reviewRecords})
	if err != nil {
		return MigrationSource{}, fmt.Errorf("combine migration reviews: %w", err)
	}
	files["migration_reviews.json"] = &fstest.MapFile{Data: reviews}
	combined := MigrationSource{FS: files, Hooks: hooks}
	if err := validateMigrationSource(combined); err != nil {
		return MigrationSource{}, err
	}
	return combined, nil
}

func migrationReviewRecords(data []byte) ([]json.RawMessage, error) {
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
	return records, nil
}

func validateMigrationSource(source MigrationSource) error {
	if source.FS == nil {
		return fmt.Errorf("migration source has no filesystem")
	}
	migrations, err := loadIdentifiedMigrations(source.FS)
	if err != nil {
		return err
	}
	if _, err := loadMigrationReviews(source.FS, migrations); err != nil {
		return err
	}
	migrationIDs := make(map[string]bool, len(migrations))
	for _, migration := range migrations {
		migrationIDs[migration.id] = true
	}
	seenHooks := make(map[string]bool, len(source.Hooks))
	for _, hook := range source.Hooks {
		if hook.ID == "" || hook.Apply == nil {
			return fmt.Errorf("migration hook must have an ID and apply function")
		}
		if seenHooks[hook.ID] {
			return fmt.Errorf("duplicate migration hook owner %s", hook.ID)
		}
		if !migrationIDs[hook.ID] {
			return fmt.Errorf("migration hook references missing migration %s", hook.ID)
		}
		seenHooks[hook.ID] = true
	}
	return nil
}
