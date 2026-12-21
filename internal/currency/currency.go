package currency

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	cldr "golang.org/x/text/currency"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrInvalidInput = errors.New("invalid currency configuration")
var ErrInUse = errors.New("currency is in use")
var ErrConflict = errors.New("currency configuration changed")

type Currency struct {
	Code     string
	Decimals int
	Default  bool
}

// availableCodes is the supported ISO 4217 selection. The pinned x/text CLDR
// tables supply standard precision; newer ISO codes are explicit.
const availableCodes = "AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BRL BSD BTN BWP BYN BZD CAD CDF CHF CLP CNY COP CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES KGS KHR KMF KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MYR MZN NAD NGN NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD TZS UAH UGX USD UYU UZS VED VES VND VUV WST XAF XCD XOF XPF YER ZAR ZMW ZWG"

func Available() []Currency {
	codes := strings.Fields(availableCodes)
	out := make([]Currency, 0, len(codes))
	for _, code := range codes {
		c, _ := Canonical(code)
		out = append(out, c)
	}
	return out
}

// Canonical returns immutable standard precision for supported ISO codes.
func Canonical(code string) (Currency, bool) {
	if len(code) != 3 || !strings.Contains(availableCodes, code) {
		return Currency{}, false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return Currency{}, false
		}
	}
	decimals := 2
	switch code {
	case "MRU", "SLE", "VED", "VES", "ZWG":
	default:
		if unit, err := cldr.ParseISO(code); err == nil {
			decimals, _ = cldr.Standard.Rounding(unit)
		}
	}
	return Currency{Code: code, Decimals: decimals}, true
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// List reads workspace configuration, including the implicit USD for new workspaces.
func List(ctx context.Context, db querier, workspaceID identity.WorkspaceID) ([]Currency, error) {
	rows, err := db.QueryContext(ctx, `SELECT code, decimals, is_default FROM workspace_currencies WHERE workspace_id = $1 ORDER BY is_default DESC, code`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Currency
	for rows.Next() {
		var c Currency
		if err := rows.Scan(&c.Code, &c.Decimals, &c.Default); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return []Currency{{Code: "USD", Decimals: 2, Default: true}}, nil
	}
	return result, nil
}

type Service struct {
	db   *sql.DB
	auth *identity.Service
}

func NewService(db *sql.DB, auth *identity.Service) *Service { return &Service{db: db, auth: auth} }

func (s *Service) ListCurrencies(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]Currency, error) {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, "currencies:read"); err != nil {
		return nil, err
	}
	return List(ctx, s.db, workspaceID)
}

func (s *Service) ListCurrenciesSnapshot(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]Currency, int64, error) {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, "currencies:read"); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT w.currency_revision, c.code, c.decimals, c.is_default
		FROM workspaces w LEFT JOIN workspace_currencies c ON c.workspace_id = w.id
		WHERE w.id = $1 ORDER BY c.is_default DESC, c.code`, workspaceID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []Currency
	var revision int64
	for rows.Next() {
		var code sql.NullString
		var decimals sql.NullInt64
		var defaultCurrency sql.NullBool
		if err := rows.Scan(&revision, &code, &decimals, &defaultCurrency); err != nil {
			return nil, 0, err
		}
		if code.Valid {
			result = append(result, Currency{Code: code.String, Decimals: int(decimals.Int64), Default: defaultCurrency.Bool})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(result) == 0 {
		result = []Currency{{Code: "USD", Decimals: 2, Default: true}}
	}
	return result, revision, nil
}

func (s *Service) Revision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (int64, error) {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, "currencies:update"); err != nil {
		return 0, err
	}
	var revision int64
	if err := s.db.QueryRowContext(ctx, `SELECT currency_revision FROM workspaces WHERE id = $1`, workspaceID).Scan(&revision); err != nil {
		return 0, err
	}
	return revision, nil
}

func (s *Service) SetCurrencies(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, currencies []Currency) error {
	return s.setCurrencies(ctx, actor, workspaceID, currencies, nil, nil, nil)
}

func (s *Service) SetCurrenciesAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, currencies, expected []Currency, revision int64) error {
	err := s.setCurrencies(ctx, actor, workspaceID, currencies, nil, &expected, &revision)
	return currencyConflict(err)
}

func currencyConflict(err error) error {
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01") {
		return ErrConflict
	}
	var sqliteError interface{ Code() int }
	if errors.As(err, &sqliteError) && (sqliteError.Code()&0xff == sqlite3.SQLITE_BUSY || sqliteError.Code()&0xff == sqlite3.SQLITE_LOCKED) {
		return ErrConflict
	}
	return err
}

func (s *Service) AddCurrencyAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, code string, makeDefault bool, revision int64) error {
	c, ok := Canonical(code)
	if !ok {
		return ErrInvalidInput
	}
	c.Default = makeDefault
	return currencyConflict(s.setCurrencies(ctx, actor, workspaceID, nil, &c, nil, &revision))
}

func (s *Service) setCurrencies(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, currencies []Currency, additional *Currency, expected *[]Currency, revision *int64) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "currencies:update")
	if err != nil {
		return err
	}
	if expected != nil {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "currencies:read"); err != nil {
			return err
		}
	}
	// Lock the workspace before reading the current configuration.
	if _, err := tx.ExecContext(ctx, `UPDATE workspaces SET locale = locale WHERE id = $1`, workspaceID); err != nil {
		return err
	}
	if revision != nil {
		var current int64
		if err := tx.QueryRowContext(ctx, `SELECT currency_revision FROM workspaces WHERE id = $1`, workspaceID).Scan(&current); err != nil {
			return err
		}
		if current != *revision {
			return ErrConflict
		}
	}
	previous, err := List(ctx, tx, workspaceID)
	if err != nil {
		return err
	}
	if expected != nil {
		if len(*expected) != len(previous) {
			return ErrConflict
		}
		for i, c := range previous {
			if (*expected)[i] != c {
				return ErrConflict
			}
		}
	}
	if additional != nil {
		currencies = previous
		found := false
		for i := range currencies {
			if additional.Default {
				currencies[i].Default = currencies[i].Code == additional.Code
			}
			found = found || currencies[i].Code == additional.Code
		}
		if !found {
			currencies = append(currencies, *additional)
		}
	}
	old := make(map[string]Currency, len(previous))
	for _, c := range previous {
		old[c.Code] = c
	}
	allowed := make(map[string]int)
	for _, c := range Available() {
		allowed[c.Code] = c.Decimals
	}
	seen := make(map[string]bool, len(currencies))
	defaults := 0
	for _, c := range currencies {
		if c.Code != strings.TrimSpace(c.Code) || seen[c.Code] || c.Decimals < 0 || c.Decimals > 18 {
			return ErrInvalidInput
		}
		if existing, ok := old[c.Code]; ok {
			if c.Decimals != existing.Decimals {
				return ErrInvalidInput
			}
		} else if decimals, ok := allowed[c.Code]; !ok || c.Decimals != decimals {
			return ErrInvalidInput
		}
		seen[c.Code] = true
		if c.Default {
			if canonical, ok := Canonical(c.Code); (!ok || canonical.Decimals != c.Decimals) && !old[c.Code].Default {
				return ErrInvalidInput
			}
			defaults++
		}
	}
	if defaults != 1 {
		return ErrInvalidInput
	}
	var hasCatalog bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = $1)`, database.MigrationCatalogCurrenciesID).Scan(&hasCatalog); err != nil {
		return err
	}
	if hasCatalog {
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT p.currency FROM catalog_prices p JOIN catalog_entries e ON e.id = p.entry_id WHERE e.workspace_id = $1`, workspaceID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				rows.Close()
				return err
			}
			if !seen[code] {
				rows.Close()
				if !principal.Permissions["prices:read"] || !principal.Permissions["catalog_entries:read"] {
					return ErrInvalidInput
				}
				return ErrInUse
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	removed := false
	for code := range old {
		if !seen[code] {
			removed = true
			break
		}
	}
	if removed {
		var hasFinance bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = $1)`, database.MigrationFinanceID).Scan(&hasFinance); err != nil {
			return err
		}
		if hasFinance {
			plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "finance_accounts:read")
			if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
				return identity.ErrForbidden
			}
			query := `SELECT currency, FALSE, FALSE FROM finance_accounts WHERE workspace_id = $1`
			var hasReceivables bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = $1)`, "61100000-0000-4000-8000-000000000445").Scan(&hasReceivables); err != nil {
				return err
			}
			if hasReceivables {
				query += ` UNION SELECT currency, TRUE, FALSE FROM finance_receivables WHERE workspace_id = $1 UNION SELECT currency, TRUE, FALSE FROM finance_receivable_revisions WHERE workspace_id = $1`
			}
			var hasPayables bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = $1)`, "61100000-0000-4000-8000-000000000447").Scan(&hasPayables); err != nil {
				return err
			}
			if hasPayables {
				query += ` UNION SELECT currency, FALSE, TRUE FROM finance_payables WHERE workspace_id = $1 UNION SELECT currency, FALSE, TRUE FROM finance_payable_revisions WHERE workspace_id = $1`
			}
			rows, err := tx.QueryContext(ctx, query, workspaceID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var code string
				var receivable, payable bool
				if err := rows.Scan(&code, &receivable, &payable); err != nil {
					rows.Close()
					return err
				}
				if !seen[code] {
					rows.Close()
					if receivable {
						for _, permission := range []identity.Permission{"clients:read", "engagements:read"} {
							access, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
							if err != nil {
								return ErrInvalidInput
							}
							unrestricted := false
							for _, grant := range access.Grants {
								if len(grant) == 0 {
									unrestricted = true
									break
								}
							}
							if !unrestricted {
								return ErrInvalidInput
							}
						}
					}
					if payable {
						for _, permission := range []identity.Permission{"suppliers:read", "payables:read"} {
							access, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
							if err != nil || !access.Allows(identity.ResourceAttributes{}) {
								return ErrInvalidInput
							}
						}
					}
					return ErrInUse
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			if err := rows.Close(); err != nil {
				return err
			}
			if err := s.checkDebtCurrencies(ctx, tx, actor, workspaceID, seen); err != nil {
				return err
			}
			if err := s.checkCardCurrencies(ctx, tx, actor, workspaceID, seen); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workspace_currencies WHERE workspace_id = $1`, workspaceID); err != nil {
		return err
	}
	for _, c := range currencies {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, $2, $3, $4)`, workspaceID, c.Code, c.Decimals, c.Default); err != nil {
			return err
		}
	}
	return tx.Commit()
}
