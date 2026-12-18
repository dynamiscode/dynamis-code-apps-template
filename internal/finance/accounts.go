package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

var (
	ErrInvalidInput = errors.New("invalid finance account")
	ErrConflict     = errors.New("finance account conflict")
)

type AccountID int64

func (v AccountID) String() string               { return id.EncodeKey(id.TypeFinanceAccount, int64(v)) }
func (v AccountID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseAccountID(value string) (AccountID, error) {
	key, err := id.DecodeKey(id.TypeFinanceAccount, value)
	return AccountID(key), err
}

type MovementID int64

func (v MovementID) String() string               { return id.EncodeKey(id.TypeFinanceMovement, int64(v)) }
func (v MovementID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseMovementID(value string) (MovementID, error) {
	key, err := id.DecodeKey(id.TypeFinanceMovement, value)
	return MovementID(key), err
}

type Account struct {
	ID                 AccountID       `json:"id"`
	Name               string          `json:"name"`
	Currency           string          `json:"currency"`
	OpeningAmountMinor int64           `json:"openingAmountMinor"`
	OpeningOn          string          `json:"openingOn"`
	OpeningReference   string          `json:"openingReference"`
	CreatedBy          identity.UserID `json:"createdBy"`
	CreatedAt          string          `json:"createdAt"`
	Archived           bool            `json:"archived"`
	Revision           int64           `json:"revision"`
	BalanceMinor       int64           `json:"balanceMinor"`
}

type Movement struct {
	ID                 MovementID               `json:"id"`
	AccountID          AccountID                `json:"accountId"`
	AmountMinor        int64                    `json:"amountMinor"`
	EffectiveOn        string                   `json:"effectiveOn"`
	SourceType         string                   `json:"sourceType"`
	SourceID           string                   `json:"sourceId"`
	CreatedBy          identity.UserID          `json:"createdBy"`
	CreatedAt          string                   `json:"createdAt"`
	TransactionID      transactions.EntryID     `json:"transactionId,omitempty"`
	Description        string                   `json:"description,omitempty"`
	CategoryID         *transactions.CategoryID `json:"categoryId,omitempty"`
	Category           string                   `json:"category,omitempty"`
	Corrected          bool                     `json:"corrected"`
	Reason             string                   `json:"reason,omitempty"`
	OriginalMovementID MovementID               `json:"originalMovementId,omitempty"`
}

func (v Movement) MarshalJSON() ([]byte, error) {
	type movement Movement
	if v.SourceType == "principal" || v.SourceType == "principal_correction" {
		return json.Marshal(struct {
			movement
			AmountMinor int64 `json:"amountMinor,string"`
		}{movement(v), v.AmountMinor})
	}
	return json.Marshal(movement(v))
}

type CreateInput struct {
	Name             string
	Currency         string
	OpeningAmount    string
	Locale           string
	OpeningOn        string
	OpeningReference string
	OperationKey     string
}

type Service struct {
	db   *sql.DB
	auth *identity.Service
}

func NewService(db *sql.DB, auth *identity.Service) *Service { return &Service{db: db, auth: auth} }

func (s *Service) authorize(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	for _, feature := range []string{"transactions", "finance"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return err
		}
		if !available {
			return identity.ErrForbidden
		}
	}
	return nil
}

func validText(value string, limit int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit
}

func (s *Service) Currencies(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]currency.Currency, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:create"); err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, tx, actor, workspace, "currencies:read"); err != nil {
		return nil, err
	}
	items, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	result := make([]currency.Currency, 0, len(items))
	for _, item := range items {
		if transactions.CurrencyAvailable(item) {
			result = append(result, item)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) Create(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CreateInput) (Account, error) {
	for attempt := 0; ; attempt++ {
		account, err := s.create(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return account, err
		}
		if err := ctx.Err(); err != nil {
			return Account{}, err
		}
	}
}

func (s *Service) create(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CreateInput) (Account, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OpeningReference = strings.TrimSpace(input.OpeningReference)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.Name == "" || !validText(input.Name, 200) || input.OpeningReference == "" || !validText(input.OpeningReference, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return Account{}, ErrInvalidInput
	}
	if _, err := time.Parse("2006-01-02", input.OpeningOn); err != nil {
		return Account{}, ErrInvalidInput
	}
	amount, err := transactions.ParseAmount(input.OpeningAmount, input.Currency, input.Locale)
	if err != nil || amount < 0 {
		return Account{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:create"); err != nil {
		return Account{}, err
	}
	if err := s.authorize(ctx, tx, actor, workspace, "currencies:read"); err != nil {
		return Account{}, err
	}
	readPlan, readErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	readable := readErr == nil && readPlan.Allows(identity.ResourceAttributes{})
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Account{}, err
	}
	var existing Account
	var originalName string
	err = tx.QueryRowContext(ctx, `SELECT a.id, a.name, a.currency, a.opening_amount_minor, a.opening_on, a.opening_reference, a.created_by, a.created_at, a.archived, a.revision, r.name FROM finance_accounts a JOIN finance_account_revisions r ON r.workspace_id = a.workspace_id AND r.account_id = a.id AND r.revision = 1 WHERE a.workspace_id = $1 AND a.operation_key = $2`, workspace, input.OperationKey).Scan(&existing.ID, &existing.Name, &existing.Currency, &existing.OpeningAmountMinor, &existing.OpeningOn, &existing.OpeningReference, &existing.CreatedBy, &existing.CreatedAt, &existing.Archived, &existing.Revision, &originalName)
	if err == nil {
		if originalName != input.Name || existing.Currency != input.Currency || existing.OpeningAmountMinor != amount || existing.OpeningOn != input.OpeningOn || existing.OpeningReference != input.OpeningReference || existing.CreatedBy != actor.UserID {
			return Account{}, ErrConflict
		}
		if readable {
			if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(existing.ID)); err != nil {
				return Account{}, err
			}
			existing, err = scanAccount(tx.QueryRowContext(ctx, `SELECT `+accountFields+` FROM finance_accounts a WHERE a.workspace_id = $1 AND a.id = $2`, workspace, existing.ID, today))
			if err != nil {
				return Account{}, err
			}
		}
		if err := tx.Commit(); err != nil {
			return Account{}, err
		}
		if !readable {
			return Account{}, nil
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Account{}, err
	}
	items, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return Account{}, err
	}
	enabled := false
	for _, item := range items {
		if item.Code == input.Currency && transactions.CurrencyAvailable(item) {
			enabled = true
			break
		}
	}
	if !enabled {
		return Account{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	account := Account{Name: input.Name, Currency: input.Currency, OpeningAmountMinor: amount, OpeningOn: input.OpeningOn, OpeningReference: input.OpeningReference, CreatedBy: actor.UserID, CreatedAt: now.Format(time.RFC3339Nano), Revision: 1}
	if account.OpeningOn <= today {
		account.BalanceMinor = amount
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_accounts (workspace_id, name, currency, opening_amount_minor, opening_on, opening_reference, created_by, created_at, operation_key) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, account.Name, account.Currency, amount, account.OpeningOn, account.OpeningReference, account.CreatedBy, account.CreatedAt, input.OperationKey).Scan(&account.ID)
	if err != nil {
		return Account{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_account_movements (workspace_id, account_id, amount_minor, effective_on, source_type, source_id, created_by, created_at, operation_key) VALUES ($1,$2,$3,$4,'opening','',$5,$6,$7)`, workspace, account.ID, amount, account.OpeningOn, actor.UserID, account.CreatedAt, input.OperationKey)
	if err != nil {
		return Account{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_account_revisions (workspace_id, account_id, revision, name, archived, operation_key, created_by, created_at) VALUES ($1,$2,1,$3,FALSE,$4,$5,$6)`, workspace, account.ID, account.Name, input.OperationKey, actor.UserID, account.CreatedAt)
	if err != nil {
		return Account{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.account.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(account.ID), Action: "finance.account.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Account{}, err
	}
	if err := tx.Commit(); err != nil {
		return Account{}, err
	}
	if !readable {
		return Account{}, nil
	}
	return account, nil
}

func (s *Service) Update(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id AccountID, expectedRevision int64, name string, archived bool, operationKey string) error {
	for attempt := 0; ; attempt++ {
		err := s.update(ctx, actor, workspace, id, expectedRevision, name, archived, operationKey)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) update(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id AccountID, expectedRevision int64, name string, archived bool, operationKey string) error {
	name = strings.TrimSpace(name)
	operationKey = strings.TrimSpace(operationKey)
	if id <= 0 || expectedRevision <= 0 || name == "" || !validText(name, 200) || operationKey == "" || !validText(operationKey, 200) {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:update"); err != nil {
		return err
	}
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return err
	}
	var previousID AccountID
	var previousRevision int64
	var previousName string
	var previousArchived bool
	var previousActor identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT account_id, revision, name, archived, created_by FROM finance_account_revisions WHERE workspace_id = $1 AND operation_key = $2`, workspace, operationKey).Scan(&previousID, &previousRevision, &previousName, &previousArchived, &previousActor)
	if err == nil {
		if previousID != id || previousRevision != expectedRevision+1 || previousName != name || previousArchived != archived || previousActor != actor.UserID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE finance_accounts SET name = $1, archived = $2, revision = revision + 1 WHERE workspace_id = $3 AND id = $4 AND revision = $5`, name, archived, workspace, id, expectedRevision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrConflict
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_account_revisions (workspace_id, account_id, revision, name, archived, operation_key, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, workspace, id, expectedRevision+1, name, archived, operationKey, actor.UserID, now.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.account.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(id), Action: "finance.account.update", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var account Account
	err := row.Scan(&account.ID, &account.Name, &account.Currency, &account.OpeningAmountMinor, &account.OpeningOn, &account.OpeningReference, &account.CreatedBy, &account.CreatedAt, &account.Archived, &account.Revision, &account.BalanceMinor)
	return account, err
}

const accountFields = `a.id, a.name, a.currency, a.opening_amount_minor, a.opening_on, a.opening_reference, a.created_by, a.created_at, a.archived, a.revision, COALESCE((SELECT SUM(m.amount_minor) FROM finance_account_movements m WHERE m.workspace_id = a.workspace_id AND m.account_id = a.id AND m.effective_on <= $3),0)`

func workspaceToday(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (string, error) {
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return "", err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return "", err
	}
	return time.Now().In(location).Format("2006-01-02"), nil
}

func (s *Service) requireKnownSources(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, accountID int64) error {
	var unknown bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_account_movements m
		WHERE m.workspace_id = $1 AND ($2 = 0 OR m.account_id = $2) AND m.source_type <> 'opening'
		AND NOT (m.source_type IN ('principal','principal_correction') AND EXISTS (
			SELECT 1 FROM finance_principal_movements p
			JOIN finance_accounts a ON a.workspace_id=p.workspace_id AND a.id=p.account_id
			WHERE p.workspace_id=m.workspace_id AND p.account_id=m.account_id AND p.movement_id=m.id
			AND CAST(p.id AS TEXT)=m.source_id AND p.amount_minor=m.amount_minor AND p.effective_on=m.effective_on
			AND p.currency=a.currency AND p.created_by=m.created_by AND p.created_at=m.created_at
			AND ((m.source_type='principal' AND p.correction_of IS NULL) OR
				(m.source_type='principal_correction' AND p.correction_of IS NOT NULL AND EXISTS (
					SELECT 1 FROM finance_principal_movements original
					WHERE original.workspace_id=p.workspace_id AND original.id=p.correction_of
					AND original.account_id=p.account_id AND original.correction_of IS NULL
					AND original.amount_minor=-p.amount_minor AND p.effective_on>=original.effective_on
				)))
		))
		AND (m.source_type NOT IN ('direct', 'direct_correction') OR NOT EXISTS (
			SELECT 1 FROM finance_direct_movements d
			JOIN transactions_entries e ON e.workspace_id = d.workspace_id AND e.id = d.transaction_id
			JOIN finance_accounts a ON a.workspace_id = d.workspace_id AND a.id = d.account_id
			JOIN transactions_entry_links l ON l.workspace_id = d.workspace_id AND l.entry_id = e.id AND l.source_type = 'direct'
			WHERE d.workspace_id = m.workspace_id AND d.account_id = m.account_id
			AND d.movement_id = m.id AND CAST(d.id AS TEXT) = m.source_id AND e.currency = a.currency
			AND e.voided_at IS NULL AND e.refund_of_entry_id IS NULL AND e.replaces_entry_id IS NULL
			AND ((m.source_type = 'direct' AND d.correction_of IS NULL AND l.source_id = CAST(d.id AS TEXT) AND e.occurred_on = m.effective_on
				AND ((e.direction = 'in' AND e.amount_minor = m.amount_minor) OR (e.direction = 'out' AND -e.amount_minor = m.amount_minor)))
			OR (m.source_type = 'direct_correction' AND d.correction_of IS NOT NULL AND EXISTS (
				SELECT 1 FROM finance_direct_movements original
				JOIN finance_account_movements original_m ON original_m.workspace_id = original.workspace_id AND original_m.id = original.movement_id
				JOIN transactions_entry_corrections c ON c.workspace_id = original.workspace_id AND c.entry_id = original.transaction_id AND c.effective_on = m.effective_on
				WHERE original.workspace_id = d.workspace_id AND original.id = d.correction_of AND original.account_id = d.account_id
				AND original.transaction_id = d.transaction_id AND l.source_id = CAST(original.id AS TEXT)
				AND original_m.source_type = 'direct' AND original_m.amount_minor = -m.amount_minor AND m.effective_on >= original_m.effective_on
			)))
		))
	)`, workspace, accountID).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	linkedRows, err := tx.QueryContext(ctx, `SELECT m.id FROM finance_account_movements m WHERE m.workspace_id=$1 AND ($2=0 OR m.account_id=$2) AND (EXISTS (SELECT 1 FROM finance_debts d WHERE d.workspace_id=m.workspace_id AND d.loan_movement_id=m.id) OR EXISTS (SELECT 1 FROM finance_debt_repayments r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id)) ORDER BY m.id`, workspace, accountID)
	if err != nil {
		return err
	}
	var linked []MovementID
	for linkedRows.Next() {
		var movement MovementID
		if err := linkedRows.Scan(&movement); err != nil {
			linkedRows.Close()
			return err
		}
		linked = append(linked, movement)
	}
	if err := linkedRows.Err(); err != nil {
		linkedRows.Close()
		return err
	}
	if err := linkedRows.Close(); err != nil {
		return err
	}
	for _, movement := range linked {
		if err := s.authorizeMovementDebts(ctx, tx, actor, workspace, movement); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.created_by, e.category_id FROM finance_account_movements m JOIN finance_direct_movements d ON d.workspace_id = m.workspace_id AND d.movement_id = m.id JOIN transactions_entries e ON e.workspace_id = d.workspace_id AND e.id = d.transaction_id WHERE m.workspace_id = $1 AND ($2 = 0 OR m.account_id = $2) AND m.source_type IN ('direct','direct_correction')`, workspace, accountID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var creators []identity.UserID
	category := false
	for rows.Next() {
		var creator identity.UserID
		var categoryID sql.NullInt64
		if err := rows.Scan(&creator, &categoryID); err != nil {
			return err
		}
		creators = append(creators, creator)
		category = category || categoryID.Valid
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(creators) != 0 {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
		if err != nil {
			return identity.ErrForbidden
		}
		for _, creator := range creators {
			if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
				return identity.ErrForbidden
			}
		}
		for _, permission := range []identity.Permission{"currencies:read", "payment_methods:read"} {
			if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
				return err
			}
		}
	}
	if category {
		if err := s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, archived bool, page int) ([]Account, error) {
	if page < 1 || page > 10000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return nil, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+accountFields+` FROM finance_accounts a WHERE a.workspace_id = $1 AND a.archived = $2 ORDER BY a.name, a.id LIMIT 51 OFFSET $4`, workspace, archived, today, (page-1)*50)
	if err != nil {
		return nil, err
	}
	accounts := []Account{}
	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return accounts, nil
}

func (s *Service) Get(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id AccountID) (Account, []Movement, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Account{}, nil, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Account{}, nil, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(id)); err != nil {
		return Account{}, nil, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Account{}, nil, err
	}
	account, err := scanAccount(tx.QueryRowContext(ctx, `SELECT `+accountFields+` FROM finance_accounts a WHERE a.workspace_id = $1 AND a.id = $2`, workspace, id, today))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, nil, identity.ErrNotFound
	}
	if err != nil {
		return Account{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.account_id, m.amount_minor, m.effective_on, m.source_type, m.source_id, m.created_by, m.created_at, COALESCE(e.id,0), COALESCE(e.description,''), e.category_id, COALESCE(NULLIF(d.receipt_category,''), (SELECT NULLIF(original.receipt_category,'') FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of), c.name, ''), COALESCE(d.reason,p.reason,''), COALESCE((SELECT original.movement_id FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),(SELECT original.movement_id FROM finance_principal_movements original WHERE original.workspace_id=p.workspace_id AND original.id=p.correction_of),0), (EXISTS (SELECT 1 FROM finance_direct_movements correction WHERE correction.workspace_id = d.workspace_id AND correction.correction_of = d.id) OR EXISTS (SELECT 1 FROM finance_principal_movements correction WHERE correction.workspace_id=p.workspace_id AND correction.correction_of=p.id)) FROM finance_account_movements m LEFT JOIN finance_direct_movements d ON d.workspace_id = m.workspace_id AND d.movement_id = m.id LEFT JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id LEFT JOIN transactions_entries e ON e.workspace_id = d.workspace_id AND e.id = d.transaction_id LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE m.workspace_id = $1 AND m.account_id = $2 ORDER BY m.effective_on, m.id`, workspace, id)
	if err != nil {
		return Account{}, nil, err
	}
	movements := []Movement{}
	for rows.Next() {
		var m Movement
		var category sql.NullInt64
		if err := rows.Scan(&m.ID, &m.AccountID, &m.AmountMinor, &m.EffectiveOn, &m.SourceType, &m.SourceID, &m.CreatedBy, &m.CreatedAt, &m.TransactionID, &m.Description, &category, &m.Category, &m.Reason, &m.OriginalMovementID, &m.Corrected); err != nil {
			rows.Close()
			return Account{}, nil, err
		}
		if category.Valid {
			value := transactions.CategoryID(category.Int64)
			m.CategoryID = &value
		}
		movements = append(movements, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Account{}, nil, err
	}
	if err := rows.Close(); err != nil {
		return Account{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Account{}, nil, err
	}
	return account, movements, nil
}
