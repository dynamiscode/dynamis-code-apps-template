// Package catalog owns the workspace catalog.
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var ErrInvalidInput = errors.New("invalid catalog entry")
var decimalAmount = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

type PriceID int64

func (v PriceID) String() string               { return id.EncodeKey(id.TypeCatalogPrice, int64(v)) }
func (v PriceID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParsePriceID(s string) PriceID            { v, _ := id.DecodeKey(id.TypeCatalogPrice, s); return PriceID(v) }

type PriceOption struct {
	ID          PriceID `json:"id"`
	Revision    int64   `json:"-"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility"`
}

var ErrNotFound = errors.New("catalog entry not found")
var ErrInUse = errors.New("catalog entry is in use; archive it instead")
var ErrLastPrice = errors.New("catalog entry must have at least one price")
var ErrConflict = errors.New("catalog entry changed")

type EntryID int64

func (v EntryID) String() string               { return id.EncodeKey(id.TypeCatalogEntry, int64(v)) }
func (v EntryID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseEntryID(s string) EntryID            { v, _ := id.DecodeKey(id.TypeCatalogEntry, s); return EntryID(v) }

type Entry struct {
	ID              EntryID       `json:"id"`
	Name            string        `json:"name"`
	DurationMinutes *int          `json:"durationMinutes"`
	Revision        int64         `json:"revision"`
	Archived        bool          `json:"archived"`
	Prices          []PriceOption `json:"prices"`
}

type Service struct {
	db    *sql.DB
	auth  *identity.Service
	inUse func(context.Context, *sql.Tx, identity.WorkspaceID, EntryID) (bool, error)
}

// A nil inUse checker is valid only while no sale integration exists.
func NewService(db *sql.DB, auth *identity.Service, inUse func(context.Context, *sql.Tx, identity.WorkspaceID, EntryID) (bool, error)) *Service {
	return &Service{db: db, auth: auth, inUse: inUse}
}

func (s *Service) List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, includeArchived bool) ([]Entry, error) {
	principal, err := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, "catalog_entries:read")
	if err != nil {
		return nil, err
	}
	query := `SELECT e.id, e.name, e.duration_minutes, e.revision, e.archived_at, p.id, p.mode, p.amount, p.currency, p.variant, p.eligibility, r.revision FROM catalog_entries e LEFT JOIN catalog_prices p ON p.entry_id = e.id LEFT JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE e.workspace_id = $1`
	if !includeArchived {
		query += ` AND e.archived_at IS NULL`
	}
	query += ` ORDER BY e.id, p.id`
	rows, err := s.db.QueryContext(ctx, query, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []Entry{}
	var last int64
	for rows.Next() {
		var key int64
		var name string
		var duration *int
		var revision int64
		var priceID, priceRevision sql.NullInt64
		var archived, mode, amount, currency, variant, eligibility sql.NullString
		if err := rows.Scan(&key, &name, &duration, &revision, &archived, &priceID, &mode, &amount, &currency, &variant, &eligibility, &priceRevision); err != nil {
			return nil, err
		}
		if key != last {
			entries = append(entries, Entry{ID: EntryID(key), Name: name, DurationMinutes: duration, Revision: revision, Archived: archived.Valid, Prices: []PriceOption{}})
			last = key
		}
		if mode.Valid && principal.Permissions["prices:read"] && principal.Permissions["currencies:read"] {
			p := PriceOption{ID: PriceID(priceID.Int64), Revision: priceRevision.Int64, Mode: mode.String, Currency: currency.String, Variant: variant.String, Eligibility: eligibility.String}
			if amount.Valid {
				p.Amount = &amount.String
			}
			entries[len(entries)-1].Prices = append(entries[len(entries)-1].Prices, p)
		}
	}
	return entries, rows.Err()
}

func (s *Service) Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, name string, duration *int, prices []PriceOption) (Entry, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "catalog_entries:create")
	if err != nil {
		return Entry{}, err
	}
	if !principal.Permissions["prices:create"] || !principal.Permissions["currencies:read"] {
		return Entry{}, identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "catalog")
	if err != nil {
		return Entry{}, err
	}
	if !available {
		return Entry{}, identity.ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" || (duration != nil && *duration <= 0) || len(prices) == 0 {
		return Entry{}, ErrInvalidInput
	}
	prices = append([]PriceOption(nil), prices...)
	for i := range prices {
		if err := validatePrice(&prices[i]); err != nil {
			return Entry{}, err
		}
		if err := validateCurrency(ctx, tx, workspaceID, prices[i]); err != nil {
			return Entry{}, err
		}
	}
	var entryID EntryID
	err = tx.QueryRowContext(ctx, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES ($1, $2, $3) RETURNING id`, workspaceID, name, duration).Scan(&entryID)
	if err != nil {
		return Entry{}, err
	}
	var revision int64
	err = tx.QueryRowContext(ctx, `INSERT INTO catalog_entry_revision_seeds (entry_id, revision) VALUES ($1, 1) ON CONFLICT (entry_id) DO UPDATE SET revision = catalog_entry_revision_seeds.revision + 1 RETURNING revision`, entryID).Scan(&revision)
	if err != nil {
		return Entry{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE catalog_entries SET revision = $1 WHERE workspace_id = $2 AND id = $3`, revision, workspaceID, entryID); err != nil {
		return Entry{}, err
	}
	for i := range prices {
		p := &prices[i]
		if err := tx.QueryRowContext(ctx, `INSERT INTO catalog_prices (entry_id, mode, amount, currency, variant, eligibility) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, entryID, p.Mode, p.Amount, p.Currency, p.Variant, p.Eligibility).Scan(&p.ID); err != nil {
			return Entry{}, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT revision FROM catalog_price_revision_seeds WHERE price_id = $1`, p.ID).Scan(&p.Revision); err != nil {
			return Entry{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	if !principal.Permissions["catalog_entries:read"] {
		return Entry{}, nil
	}
	if !principal.Permissions["prices:read"] || !principal.Permissions["currencies:read"] {
		prices = nil
	}
	return Entry{ID: entryID, Name: name, DurationMinutes: duration, Revision: revision, Prices: prices}, nil
}

func validatePrice(option *PriceOption) error {
	option.Currency = strings.TrimSpace(option.Currency)
	option.Variant = strings.TrimSpace(option.Variant)
	option.Eligibility = strings.TrimSpace(option.Eligibility)
	if option.Currency == "" || option.Variant == "" || (option.Mode != "fixed" && option.Mode != "manual") || (option.Mode == "fixed" && (option.Amount == nil || !decimalAmount.MatchString(*option.Amount))) || (option.Mode == "manual" && option.Amount != nil) {
		return ErrInvalidInput
	}
	return nil
}

func (s *Service) Update(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, name string, duration *int, revision int64) error {
	return s.updateRevision(ctx, actor, workspaceID, entryID, func(tx *sql.Tx) (sql.Result, error) {
		name = strings.TrimSpace(name)
		if name == "" || (duration != nil && *duration <= 0) {
			return nil, ErrInvalidInput
		}
		return tx.ExecContext(ctx, `UPDATE catalog_entries SET name = $1, duration_minutes = $2, revision = revision + 1 WHERE workspace_id = $3 AND id = $4 AND revision = $5`, name, duration, workspaceID, entryID, revision)
	})
}

func (s *Service) UpdateField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, field, value string, revision int64) error {
	return s.updateRevision(ctx, actor, workspaceID, entryID, func(tx *sql.Tx) (sql.Result, error) {
		var query string
		var argument any
		switch field {
		case "name":
			value = strings.TrimSpace(value)
			if value == "" {
				return nil, ErrInvalidInput
			}
			query = `UPDATE catalog_entries SET name = $1, revision = revision + 1 WHERE workspace_id = $2 AND id = $3 AND revision = $4`
			argument = value
		case "duration_minutes":
			if value != "" {
				n, err := strconv.Atoi(value)
				if err != nil || n <= 0 {
					return nil, ErrInvalidInput
				}
				argument = n
			}
			query = `UPDATE catalog_entries SET duration_minutes = $1, revision = revision + 1 WHERE workspace_id = $2 AND id = $3 AND revision = $4`
		default:
			return nil, ErrInvalidInput
		}
		return tx.ExecContext(ctx, query, argument, workspaceID, entryID, revision)
	})
}

func (s *Service) updateRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, operation func(*sql.Tx) (sql.Result, error)) error {
	return retrySerialization(ctx, func() error {
		return s.updateRevisionOnce(ctx, actor, workspaceID, entryID, operation)
	})
}

func (s *Service) updateRevisionOnce(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, operation func(*sql.Tx) (sql.Result, error)) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "catalog_entries:update")
	if err != nil {
		return err
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "catalog")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	result, err := operation(tx)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		if !principal.Permissions["catalog_entries:read"] {
			return ErrNotFound
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM catalog_entries WHERE workspace_id = $1 AND id = $2)`, workspaceID, entryID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_entry_revision_seeds (entry_id, revision) SELECT id, revision FROM catalog_entries WHERE workspace_id = $1 AND id = $2 ON CONFLICT (entry_id) DO UPDATE SET revision = excluded.revision`, workspaceID, entryID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) UpdatePrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, priceID PriceID, option PriceOption) error {
	return s.updatePrice(ctx, actor, workspaceID, entryID, priceID, option, 0)
}

func (s *Service) UpdatePriceAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, priceID PriceID, option PriceOption, revision int64) error {
	if revision <= 0 {
		return ErrInvalidInput
	}
	return s.updatePrice(ctx, actor, workspaceID, entryID, priceID, option, revision)
}

func (s *Service) updatePrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, priceID PriceID, option PriceOption, revision int64) error {
	return retrySerialization(ctx, func() error {
		return s.mutate(ctx, actor, workspaceID, entryID, "prices:update", func(tx *sql.Tx) (sql.Result, error) {
			if err := validatePrice(&option); err != nil {
				return nil, err
			}
			var existingCurrency string
			var existingAmount sql.NullString
			var existingRevision int64
			err := tx.QueryRowContext(ctx, `SELECT p.currency, p.amount, r.revision FROM catalog_prices p JOIN catalog_entries e ON e.id = p.entry_id JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE p.id = $1 AND e.id = $2 AND e.workspace_id = $3`, priceID, entryID, workspaceID).Scan(&existingCurrency, &existingAmount, &existingRevision)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrNotFound
			}
			if err != nil {
				return nil, err
			}
			if revision > 0 && revision != existingRevision {
				return nil, ErrConflict
			}
			unchanged := existingCurrency == option.Currency && ((!existingAmount.Valid && option.Amount == nil) || (existingAmount.Valid && option.Amount != nil && existingAmount.String == *option.Amount))
			if !unchanged {
				if err := validateCurrency(ctx, tx, workspaceID, option); err != nil {
					return nil, err
				}
			}
			return tx.ExecContext(ctx, `UPDATE catalog_prices SET mode = $1, amount = $2, currency = $3, variant = $4, eligibility = $5 WHERE id = $6 AND entry_id = $7 AND EXISTS (SELECT 1 FROM catalog_entries WHERE id = $7 AND workspace_id = $8) AND ($9 = 0 OR EXISTS (SELECT 1 FROM catalog_price_revision_seeds WHERE price_id = $6 AND revision = $9))`, option.Mode, option.Amount, option.Currency, option.Variant, option.Eligibility, priceID, entryID, workspaceID, revision)
		})
	})
}

func (s *Service) DeletePrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, priceID PriceID) error {
	return retrySerialization(ctx, func() error {
		return s.mutate(ctx, actor, workspaceID, entryID, "prices:delete", func(tx *sql.Tx) (sql.Result, error) {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_prices WHERE entry_id = $1 AND EXISTS (SELECT 1 FROM catalog_entries WHERE id = $1 AND workspace_id = $2)`, entryID, workspaceID).Scan(&count); err != nil {
				return nil, err
			}
			if count <= 1 {
				var exists bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM catalog_prices WHERE id = $1 AND entry_id = $2 AND EXISTS (SELECT 1 FROM catalog_entries WHERE id = $2 AND workspace_id = $3))`, priceID, entryID, workspaceID).Scan(&exists); err != nil {
					return nil, err
				}
				if exists {
					return nil, ErrLastPrice
				}
			}
			result, err := tx.ExecContext(ctx, `DELETE FROM catalog_prices WHERE id = $1 AND entry_id = $2 AND EXISTS (SELECT 1 FROM catalog_entries WHERE id = $2 AND workspace_id = $3)`, priceID, entryID, workspaceID)
			return result, deleteReferenceError(err)
		})
	})
}

func deleteReferenceError(err error) error {
	var state interface{ SQLState() string }
	var sqliteError interface{ Code() int }
	if errors.As(err, &state) && state.SQLState() == "23503" || errors.As(err, &sqliteError) && sqliteError.Code() == 787 {
		return ErrInUse
	}
	return err
}

func retrySerialization(ctx context.Context, operation func() error) error {
	for attempt := 0; ; attempt++ {
		err := operation()
		var state interface{ SQLState() string }
		var sqliteError interface{ Code() int }
		retryable := errors.As(err, &state) && state.SQLState() == "40001"
		retryable = retryable || (errors.As(err, &sqliteError) && sqliteError.Code()&255 == 5)
		if !retryable || attempt == 2 {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) SetArchived(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, archived bool) error {
	permission := identity.Permission("catalog_entries:restore")
	if archived {
		permission = "catalog_entries:archive"
	}
	return s.mutate(ctx, actor, workspaceID, entryID, permission, func(tx *sql.Tx) (sql.Result, error) {
		var at any
		if archived {
			at = time.Now().UTC().Format(time.RFC3339Nano)
		}
		result, err := tx.ExecContext(ctx, `UPDATE catalog_entries SET archived_at = $1, revision = revision + 1 WHERE workspace_id = $2 AND id = $3`, at, workspaceID, entryID)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_entry_revision_seeds (entry_id, revision) SELECT id, revision FROM catalog_entries WHERE workspace_id = $1 AND id = $2 ON CONFLICT (entry_id) DO UPDATE SET revision = excluded.revision`, workspaceID, entryID); err != nil {
			return nil, err
		}
		return result, nil
	})
}
func (s *Service) Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID) error {
	return s.mutate(ctx, actor, workspaceID, entryID, "catalog_entries:delete", func(tx *sql.Tx) (sql.Result, error) {
		var found EntryID
		if err := tx.QueryRowContext(ctx, `SELECT id FROM catalog_entries WHERE workspace_id = $1 AND id = $2`, workspaceID, entryID).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		} else if err != nil {
			return nil, err
		}
		if s.inUse != nil {
			used, err := s.inUse(ctx, tx, workspaceID, entryID)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, ErrInUse
			}
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM catalog_entries WHERE workspace_id = $1 AND id = $2`, workspaceID, entryID)
		return result, deleteReferenceError(err)
	})
}
func (s *Service) mutate(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID, permission identity.Permission, operation func(*sql.Tx) (sql.Result, error)) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil && permission == "catalog_entries:delete" {
		if _, recoveryErr := s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, permission); recoveryErr == nil {
			principal = actor
			principal.Role = identity.Owner
			err = nil
		}
	}
	if err != nil {
		return err
	}
	if (permission == "prices:update" || permission == "prices:delete") && (!principal.Permissions["catalog_entries:read"] || !principal.Permissions["currencies:read"]) {
		return identity.ErrForbidden
	}
	if permission != "catalog_entries:delete" || principal.Role != identity.Owner {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "catalog")
		if err != nil {
			return err
		}
		if !available {
			return identity.ErrForbidden
		}
	}
	result, err := operation(tx)
	if err != nil {
		if !principal.Permissions["catalog_entries:read"] && (errors.Is(err, ErrInUse) || errors.Is(err, ErrNotFound)) {
			return ErrNotFound
		}
		if errors.Is(err, ErrInUse) && !principal.Permissions["bookings:read"] {
			return identity.ErrForbidden
		}
		if (permission == "prices:update" || permission == "prices:delete") && !principal.Permissions["prices:read"] && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrLastPrice) || errors.Is(err, ErrConflict)) {
			return ErrNotFound
		}
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Service) AddPrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID string, option PriceOption) (PriceOption, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return PriceOption{}, err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "prices:create")
	if err != nil {
		return PriceOption{}, err
	}
	if !principal.Permissions["catalog_entries:read"] || !principal.Permissions["currencies:read"] {
		return PriceOption{}, identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "catalog")
	if err != nil {
		return PriceOption{}, err
	}
	if !available {
		return PriceOption{}, identity.ErrForbidden
	}
	if err := validatePrice(&option); err != nil {
		return PriceOption{}, err
	}
	if err := validateCurrency(ctx, tx, workspaceID, option); err != nil {
		return PriceOption{}, err
	}
	key, err := id.DecodeKey(id.TypeCatalogEntry, entryID)
	if err != nil {
		return PriceOption{}, ErrInvalidInput
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO catalog_prices (entry_id, mode, amount, currency, variant, eligibility) SELECT id, $1, $2, $3, $4, $5 FROM catalog_entries WHERE id = $6 AND workspace_id = $7 AND archived_at IS NULL RETURNING id`, option.Mode, option.Amount, option.Currency, option.Variant, option.Eligibility, key, workspaceID).Scan(&option.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return PriceOption{}, ErrInvalidInput
	}
	if err != nil {
		return PriceOption{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM catalog_price_revision_seeds WHERE price_id = $1`, option.ID).Scan(&option.Revision); err != nil {
		return PriceOption{}, err
	}
	if err := tx.Commit(); err != nil {
		return PriceOption{}, err
	}
	if !principal.Permissions["prices:read"] {
		return PriceOption{}, nil
	}
	return option, nil
}
