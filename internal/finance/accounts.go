package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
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
	OpeningAmountMinor int64           `json:"openingAmountMinor,string"`
	OpeningOn          string          `json:"openingOn"`
	OpeningReference   string          `json:"openingReference"`
	CreatedBy          identity.UserID `json:"createdBy"`
	CreatedAt          string          `json:"createdAt"`
	Archived           bool            `json:"archived"`
	Revision           int64           `json:"revision"`
	BalanceMinor       int64           `json:"balanceMinor,string"`
}

type Movement struct {
	ID                    MovementID               `json:"id"`
	AccountID             AccountID                `json:"accountId"`
	AmountMinor           int64                    `json:"amountMinor,string"`
	EffectiveOn           string                   `json:"effectiveOn"`
	SourceType            string                   `json:"sourceType"`
	SourceID              string                   `json:"sourceId"`
	CreatedBy             identity.UserID          `json:"createdBy"`
	CreatedAt             string                   `json:"createdAt"`
	TransactionID         transactions.EntryID     `json:"transactionId,omitempty"`
	Description           string                   `json:"description,omitempty"`
	Counterparty          string                   `json:"counterparty,omitempty"`
	Reference             string                   `json:"reference,omitempty"`
	CategoryID            *transactions.CategoryID `json:"categoryId,omitempty"`
	Category              string                   `json:"category,omitempty"`
	Corrected             bool                     `json:"corrected"`
	Reason                string                   `json:"reason,omitempty"`
	OriginalMovementID    MovementID               `json:"originalMovementId,omitempty"`
	TransferID            MovementID               `json:"transferId,omitempty"`
	SettlementID          *int64                   `json:"settlementId,string,omitempty"`
	CounterpartAccountID  AccountID                `json:"counterpartAccountId,omitempty"`
	CounterpartMovementID MovementID               `json:"counterpartMovementId,omitempty"`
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
	db              *sql.DB
	auth            *identity.Service
	reminderQueue   *jobs.Queue
	reminderClients *clients.Service
	clock           func() time.Time
}

func NewService(db *sql.DB, auth *identity.Service) *Service { return &Service{db: db, auth: auth} }

type readFeatureAccessKey struct{}

// withReadFeatureAccess marks a read-only operation so feature admission does
// not take the write lock shared with mutation transactions.
func withReadFeatureAccess(ctx context.Context) context.Context {
	return context.WithValue(ctx, readFeatureAccessKey{}, true)
}

func (s *Service) authorize(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) error {
	if readOnly, _ := ctx.Value(readFeatureAccessKey{}).(bool); readOnly {
		return s.authorizeWithFeatureCheck(ctx, tx, actor, workspace, permission, s.auth.FeatureAvailableReadTx)
	}
	return s.authorizeWithFeatureCheck(ctx, tx, actor, workspace, permission, s.auth.FeatureAvailableInTx)
}

func (s *Service) authorizeWithFeatureCheck(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission, featureAvailable func(context.Context, *sql.Tx, identity.WorkspaceID, string) (bool, error)) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	for _, feature := range []string{"transactions", "finance"} {
		available, err := featureAvailable(ctx, tx, workspace, feature)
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
	ctx = withReadFeatureAccess(ctx)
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
			if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(existing.ID)); err != nil {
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
	return workspaceDate(ctx, tx, workspace, time.Now())
}

func workspaceDate(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, now time.Time) (string, error) {
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return "", err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return "", err
	}
	return now.In(location).Format("2006-01-02"), nil
}

type accountSourceVisitKey struct{}
type accountSourceVisit struct {
	tx        *sql.Tx
	workspace identity.WorkspaceID
	accountID int64
}

func (s *Service) requireKnownSources(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, accountID int64) error {
	visited, _ := ctx.Value(accountSourceVisitKey{}).(map[accountSourceVisit]bool)
	if visited[accountSourceVisit{tx, workspace, 0}] || visited[accountSourceVisit{tx, workspace, accountID}] {
		return nil
	}
	visit := func(ctx context.Context, id int64) context.Context {
		next := make(map[accountSourceVisit]bool, len(visited)+1)
		for key, value := range visited {
			next[key] = value
		}
		next[accountSourceVisit{tx, workspace, id}] = true
		return context.WithValue(ctx, accountSourceVisitKey{}, next)
	}
	if accountID == 0 {
		return s.requireAccountSources(visit(ctx, 0), tx, actor, workspace, 0)
	}
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE related(id) AS (
		SELECT CAST($2 AS BIGINT)
		UNION
		SELECT CASE WHEN t.source_account_id = related.id THEN t.destination_account_id ELSE t.source_account_id END
		FROM finance_transfers t JOIN related ON t.source_account_id = related.id OR t.destination_account_id = related.id
		WHERE t.workspace_id = $1
	) SELECT id FROM related`, workspace, accountID)
	if err != nil {
		return err
	}
	var accounts []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range accounts {
		if visited[accountSourceVisit{tx, workspace, id}] {
			continue
		}
		if err := s.requireAccountSources(visit(ctx, id), tx, actor, workspace, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) requireAccountSources(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, accountID int64) error {
	var unknown bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_account_movements m
		WHERE m.workspace_id = $1 AND ($2 = 0 OR m.account_id = $2) AND m.source_type <> 'opening'
		AND NOT ((m.source_type IN ('transfer', 'transfer_correction') AND EXISTS (
			SELECT 1 FROM finance_transfers t
			JOIN finance_accounts a ON a.workspace_id=t.workspace_id AND a.id=t.source_account_id
			JOIN finance_accounts b ON b.workspace_id=t.workspace_id AND b.id=t.destination_account_id
			JOIN finance_account_movements x ON x.workspace_id=t.workspace_id AND x.id=t.source_movement_id
			JOIN finance_account_movements y ON y.workspace_id=t.workspace_id AND y.id=t.destination_movement_id
			WHERE t.workspace_id=m.workspace_id AND CAST(t.id AS TEXT)=m.source_id
			AND a.currency=b.currency AND x.account_id=t.source_account_id AND y.account_id=t.destination_account_id
			AND x.source_id=m.source_id AND y.source_id=m.source_id AND x.source_type=m.source_type AND y.source_type=m.source_type
			AND x.effective_on=t.effective_on AND y.effective_on=t.effective_on
			AND ((m.id=x.id AND m.account_id=t.source_account_id) OR (m.id=y.id AND m.account_id=t.destination_account_id))
			AND ((m.source_type='transfer' AND t.correction_of IS NULL AND x.amount_minor=-t.amount_minor AND y.amount_minor=t.amount_minor)
			OR (m.source_type='transfer_correction' AND t.correction_of IS NOT NULL AND x.amount_minor=t.amount_minor AND y.amount_minor=-t.amount_minor
				AND EXISTS (SELECT 1 FROM finance_transfers o WHERE o.workspace_id=t.workspace_id AND o.id=t.correction_of AND o.correction_of IS NULL AND o.source_account_id=t.source_account_id AND o.destination_account_id=t.destination_account_id AND o.amount_minor=t.amount_minor AND t.effective_on>=o.effective_on)))
		)) OR (m.source_type IN ('payable_payment', 'payable_payment_correction') AND EXISTS (
			SELECT 1 FROM finance_payable_payments p
			JOIN finance_payables b ON b.workspace_id=p.workspace_id AND b.id=p.payable_id
			JOIN finance_accounts a ON a.workspace_id=p.workspace_id AND a.id=p.account_id
			JOIN transactions_entries e ON e.workspace_id=p.workspace_id AND e.id=p.transaction_id
			JOIN transactions_entry_links l ON l.workspace_id=e.workspace_id AND l.entry_id=e.id AND l.source_type='payable_payment'
			WHERE p.workspace_id=m.workspace_id AND p.account_id=m.account_id AND p.movement_id=m.id
			AND CAST(p.id AS TEXT)=m.source_id AND a.currency=b.currency AND e.currency=b.currency
			AND e.direction='out' AND e.amount_minor=p.amount_minor AND e.voided_at IS NULL
			AND ((m.source_type='payable_payment' AND p.correction_of IS NULL AND l.source_id=CAST(p.id AS TEXT) AND m.amount_minor=-p.amount_minor AND m.effective_on=p.effective_on AND e.occurred_on=p.effective_on)
			OR (m.source_type='payable_payment_correction' AND p.correction_of IS NOT NULL AND m.amount_minor=p.amount_minor AND EXISTS (
				SELECT 1 FROM finance_payable_payments orig JOIN transactions_entry_corrections c ON c.workspace_id=orig.workspace_id AND c.entry_id=orig.transaction_id
				WHERE orig.workspace_id=p.workspace_id AND orig.id=p.correction_of AND orig.payable_id=p.payable_id AND orig.account_id=p.account_id AND orig.transaction_id=p.transaction_id AND orig.amount_minor=p.amount_minor AND l.source_id=CAST(orig.id AS TEXT) AND c.effective_on=p.effective_on AND m.effective_on=p.effective_on AND p.effective_on>=orig.effective_on
			)))
		)) OR (m.source_type='card_payment' AND EXISTS (
			SELECT 1 FROM finance_card_payments p
			JOIN finance_cards c ON c.workspace_id=p.workspace_id AND c.id=p.card_id
			JOIN finance_accounts a ON a.workspace_id=p.workspace_id AND a.id=p.account_id
			WHERE p.workspace_id=m.workspace_id AND CAST(p.id AS TEXT)=m.source_id AND p.account_id=m.account_id
			AND p.amount_minor>0 AND m.amount_minor=-p.amount_minor AND p.currency=a.currency AND p.currency=c.currency
			AND p.effective_on=m.effective_on AND p.created_by=m.created_by AND p.created_at=m.created_at
			AND p.operation_key=m.operation_key
		)) OR (m.source_type IN ('principal', 'principal_correction') AND EXISTS (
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
		)) OR (m.source_type='provider_settlement' AND EXISTS (
			SELECT 1 FROM finance_provider_settlements s
			JOIN finance_accounts a ON a.workspace_id=s.workspace_id AND a.id=s.account_id
			WHERE s.workspace_id=m.workspace_id AND s.account_id=m.account_id AND s.movement_id=m.id
			AND CAST(s.id AS TEXT)=m.source_id AND s.net_minor=m.amount_minor AND s.net_minor>0
			AND s.currency=a.currency AND s.settled_on=m.effective_on AND s.created_by=m.created_by AND s.created_at=m.created_at
			AND s.net_minor=s.gross_minor-s.fee_minor+s.adjustment_minor
			AND s.gross_minor=(SELECT COALESCE(SUM(c.amount_minor),0) FROM finance_provider_collections c WHERE c.workspace_id=s.workspace_id AND c.settlement_id=s.id)
				-(SELECT COALESCE(SUM(f.amount_minor),0) FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=s.workspace_id AND c.settlement_id=s.id AND f.account_id IS NULL)
			AND EXISTS (SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=s.workspace_id AND c.settlement_id=s.id)
			AND NOT EXISTS (SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=s.workspace_id AND c.settlement_id=s.id AND (c.currency<>s.currency OR c.collected_on>s.settled_on))
			AND s.fee_minor=(SELECT COALESCE(SUM(l.amount_minor),0) FROM finance_provider_settlement_lines l WHERE l.workspace_id=s.workspace_id AND l.settlement_id=s.id AND l.kind='fee')
			AND s.adjustment_minor=(SELECT COALESCE(SUM(l.amount_minor),0) FROM finance_provider_settlement_lines l WHERE l.workspace_id=s.workspace_id AND l.settlement_id=s.id AND l.kind='adjustment')
			AND NOT EXISTS (SELECT 1 FROM finance_provider_settlement_lines l WHERE l.workspace_id=s.workspace_id AND l.settlement_id=s.id AND (l.kind NOT IN ('fee','adjustment') OR l.reference='' OR (l.kind='fee' AND (l.amount_minor<=0 OR l.category_id IS NULL OR l.classification NOT IN ('fixed','variable') OR NOT EXISTS (SELECT 1 FROM transactions_expense_categories ec WHERE ec.workspace_id=l.workspace_id AND ec.id=l.category_id))) OR (l.kind='adjustment' AND (l.amount_minor=0 OR l.category=''))))
		)) OR (m.source_type='provider_refund' AND EXISTS (
			SELECT 1 FROM finance_provider_refunds f
			JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
			JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id
			JOIN finance_accounts a ON a.workspace_id=f.workspace_id AND a.id=f.account_id
			WHERE f.workspace_id=m.workspace_id AND f.account_id=m.account_id AND f.movement_id=m.id
			AND CAST(f.id AS TEXT)=m.source_id AND f.amount_minor=-m.amount_minor AND f.amount_minor>0
			AND f.currency=c.currency AND f.currency=a.currency AND f.effective_on=m.effective_on
			AND f.effective_on>=s.settled_on AND f.created_by=m.created_by AND f.created_at=m.created_at
		)) OR (m.source_type IN ('direct', 'direct_correction') AND EXISTS (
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
		)))
	)`, workspace, accountID).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_payments p WHERE p.workspace_id=$1 AND ($2=0 OR p.account_id=$2) AND NOT EXISTS(SELECT 1 FROM finance_account_movements m WHERE m.workspace_id=p.workspace_id AND m.account_id=p.account_id AND m.source_type='card_payment' AND m.source_id=CAST(p.id AS TEXT) AND m.amount_minor=-p.amount_minor AND m.effective_on=p.effective_on AND m.created_by=p.created_by AND m.created_at=p.created_at AND m.operation_key=p.operation_key))`, workspace, accountID).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	cardRows, err := tx.QueryContext(ctx, `SELECT DISTINCT p.card_id FROM finance_card_payments p WHERE p.workspace_id=$1 AND ($2=0 OR p.account_id=$2)`, workspace, accountID)
	if err != nil {
		return err
	}
	var cardIDs []int64
	for cardRows.Next() {
		var id int64
		if err := cardRows.Scan(&id); err != nil {
			cardRows.Close()
			return err
		}
		cardIDs = append(cardIDs, id)
	}
	err = cardRows.Err()
	if closeErr := cardRows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if len(cardIDs) > 0 {
		if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
			return err
		}
		for _, id := range cardIDs {
			if err := s.cardPurchaseReadAccess(ctx, tx, actor, workspace, id); err != nil {
				return err
			}
			if err := s.cardPayableLiabilityAccess(ctx, tx, actor, workspace, id); err != nil {
				return err
			}
		}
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
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return err
	}
	args := append(scope, accountID)
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_account_movements m
		JOIN finance_direct_movements d ON d.workspace_id=m.workspace_id AND d.movement_id=m.id
		JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id
		WHERE m.workspace_id=$1 AND ($7=0 OR m.account_id=$7)
		AND EXISTS (SELECT 1 FROM finance_receipt_allocations linked WHERE linked.direct_id=d.id OR linked.direct_id=d.correction_of)
		AND NOT EXISTS (
			SELECT 1 FROM finance_receipt_allocations receipt
			JOIN finance_receivables r ON r.workspace_id=receipt.workspace_id AND r.id=receipt.receivable_id
			WHERE receipt.workspace_id=d.workspace_id AND receipt.direct_id=d.id
			AND NOT EXISTS (SELECT 1 FROM finance_receipt_allocations other WHERE other.direct_id=d.id AND other.workspace_id<>d.workspace_id)
			AND receipt.amount_minor=m.amount_minor AND receipt.effective_on=m.effective_on
			AND e.direction='in' AND e.client_id=r.client_id AND e.currency=r.currency
			AND `+receivableVisible+`
			AND ((d.correction_of IS NULL AND receipt.correction_of IS NULL AND receipt.amount_minor>0)
				OR (d.correction_of IS NOT NULL AND receipt.amount_minor<0 AND EXISTS (
					SELECT 1 FROM finance_receipt_allocations original
					WHERE original.workspace_id=receipt.workspace_id AND original.id=receipt.correction_of
					AND original.direct_id=d.correction_of AND original.receivable_id=receipt.receivable_id
					AND original.correction_of IS NULL AND original.amount_minor=-receipt.amount_minor
				)))
		)
	)`, args...).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_provider_settlements s
		JOIN finance_provider_collections c ON c.workspace_id=s.workspace_id AND c.settlement_id=s.id
		LEFT JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		WHERE s.workspace_id=$1 AND ($7=0 OR s.account_id=$7)
		AND (r.id IS NULL OR NOT (`+receivableVisible+`))
	)`, args...).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_provider_refunds f
		JOIN finance_provider_collections original ON original.workspace_id=f.workspace_id AND original.id=f.collection_id
		JOIN finance_provider_collections c ON c.workspace_id=original.workspace_id AND c.settlement_id=original.settlement_id
		LEFT JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		WHERE f.workspace_id=$1 AND ($7=0 OR f.account_id=$7) AND f.account_id IS NOT NULL
		AND (r.id IS NULL OR NOT (`+receivableVisible+`))
	)`, args...).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.created_by, e.category_id FROM finance_account_movements m JOIN finance_direct_movements d ON d.workspace_id = m.workspace_id AND d.movement_id = m.id JOIN transactions_entries e ON e.workspace_id = d.workspace_id AND e.id = d.transaction_id WHERE m.workspace_id = $1 AND ($2 = 0 OR m.account_id = $2) AND m.source_type IN ('direct','direct_correction')
		UNION ALL SELECT e.created_by, e.category_id FROM finance_account_movements m JOIN finance_payable_payments p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id JOIN transactions_entries e ON e.workspace_id=p.workspace_id AND e.id=p.transaction_id WHERE m.workspace_id=$1 AND ($2=0 OR m.account_id=$2) AND m.source_type IN ('payable_payment','payable_payment_correction')
		UNION ALL SELECT c.created_by, NULL FROM finance_provider_collections c JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE s.workspace_id=$1 AND ($2=0 OR s.account_id=$2)
		UNION ALL SELECT s.created_by, NULL FROM finance_provider_settlements s WHERE s.workspace_id=$1 AND ($2=0 OR s.account_id=$2)
		UNION ALL SELECT f.created_by, NULL FROM finance_provider_refunds f WHERE f.workspace_id=$1 AND ($2=0 OR f.account_id=$2) AND f.account_id IS NOT NULL
		UNION ALL SELECT c.created_by, NULL FROM finance_provider_refunds f JOIN finance_provider_collections original ON original.workspace_id=f.workspace_id AND original.id=f.collection_id JOIN finance_provider_collections c ON c.workspace_id=original.workspace_id AND c.settlement_id=original.settlement_id WHERE f.workspace_id=$1 AND ($2=0 OR f.account_id=$2) AND f.account_id IS NOT NULL
		UNION ALL SELECT s.created_by, NULL FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE f.workspace_id=$1 AND ($2=0 OR f.account_id=$2) AND f.account_id IS NOT NULL`, workspace, accountID)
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
	var payableSources bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND ($2=0 OR account_id=$2) AND source_type IN ('payable_payment','payable_payment_correction'))`, workspace, accountID).Scan(&payableSources); err != nil {
		return err
	}
	if payableSources {
		for _, permission := range []identity.Permission{"suppliers:read", "payables:read"} {
			if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
				return err
			}
		}
	}
	var providerFee bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_provider_settlement_lines l JOIN finance_provider_settlements s ON s.workspace_id=l.workspace_id AND s.id=l.settlement_id WHERE s.workspace_id=$1 AND ($2=0 OR s.account_id=$2 OR EXISTS (SELECT 1 FROM finance_provider_collections c JOIN finance_provider_refunds f ON f.workspace_id=c.workspace_id AND f.collection_id=c.id WHERE c.workspace_id=s.workspace_id AND c.settlement_id=s.id AND f.account_id=$2)) AND l.kind='fee')`, workspace, accountID).Scan(&providerFee); err != nil {
		return err
	}
	category = category || providerFee
	if category {
		if err := s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return err
		}
	}
	return nil
}

func requireAccountStripeEvidence(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, accountID int64) error {
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE source_accounts(receivable_id,account_id) AS (
		SELECT a.receivable_id,d.account_id FROM finance_receipt_allocations a
		JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id WHERE a.workspace_id=$1
		UNION SELECT c.receivable_id,s.account_id FROM finance_provider_collections c
		JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE c.workspace_id=$1
		UNION SELECT c.receivable_id,f.account_id FROM finance_provider_refunds f
		JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
		WHERE c.workspace_id=$1 AND f.account_id IS NOT NULL
	), related(id) AS (
		SELECT CAST($2 AS BIGINT)
		UNION
		SELECT CASE WHEN edges.source_id=related.id THEN edges.destination_id ELSE edges.source_id END
		FROM (
			SELECT source_account_id AS source_id,destination_account_id AS destination_id FROM finance_transfers WHERE workspace_id=$1
			UNION ALL
			SELECT a.account_id,b.account_id FROM source_accounts a
			JOIN source_accounts b ON b.receivable_id=a.receivable_id AND b.account_id<>a.account_id
		) edges JOIN related ON edges.source_id=related.id OR edges.destination_id=related.id
	) SELECT DISTINCT c.receivable_id FROM finance_provider_collections c
	WHERE c.workspace_id=$1 AND ($2=0 OR EXISTS (
		SELECT 1 FROM source_accounts a WHERE a.receivable_id=c.receivable_id AND a.account_id IN (SELECT id FROM related)
	))`, workspace, accountID)
	if err != nil {
		return err
	}
	var ids []ReceivableID
	for rows.Next() {
		var id ReceivableID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := requireStripeCollectionEvidence(ctx, tx, workspace, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, archived bool, page int) ([]Account, error) {
	ctx = withReadFeatureAccess(ctx)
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
	if err := requireAccountStripeEvidence(ctx, tx, workspace, 0); err != nil {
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
	ctx = withReadFeatureAccess(ctx)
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
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(id)); err != nil {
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
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.account_id, m.amount_minor, m.effective_on, m.source_type, m.source_id, m.created_by, m.created_at, COALESCE(e.id,0), COALESCE(e.description,''), COALESCE(d.counterparty,''), COALESCE(NULLIF(d.support_reference,''), (SELECT NULLIF(original.support_reference,'') FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of), ''), e.category_id, COALESCE(NULLIF(d.receipt_category,''), (SELECT NULLIF(original.receipt_category,'') FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of), c.name, ''), COALESCE(d.reason,p.reason,''), COALESCE((SELECT original.movement_id FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),(SELECT original.movement_id FROM finance_principal_movements original WHERE original.workspace_id=p.workspace_id AND original.id=p.correction_of),0), (EXISTS (SELECT 1 FROM finance_direct_movements correction WHERE correction.workspace_id = d.workspace_id AND correction.correction_of = d.id) OR EXISTS (SELECT 1 FROM finance_principal_movements correction WHERE correction.workspace_id=p.workspace_id AND correction.correction_of=p.id)) FROM finance_account_movements m LEFT JOIN finance_direct_movements d ON d.workspace_id = m.workspace_id AND d.movement_id = m.id LEFT JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id LEFT JOIN transactions_entries e ON e.workspace_id = d.workspace_id AND e.id = d.transaction_id LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE m.workspace_id = $1 AND m.account_id = $2 ORDER BY m.effective_on, m.id`, workspace, id)
	if err != nil {
		return Account{}, nil, err
	}
	movements := []Movement{}
	for rows.Next() {
		var m Movement
		var category sql.NullInt64
		if err := rows.Scan(&m.ID, &m.AccountID, &m.AmountMinor, &m.EffectiveOn, &m.SourceType, &m.SourceID, &m.CreatedBy, &m.CreatedAt, &m.TransactionID, &m.Description, &m.Counterparty, &m.Reference, &category, &m.Category, &m.Reason, &m.OriginalMovementID, &m.Corrected); err != nil {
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
	for i := range movements {
		m := &movements[i]
		if m.SourceType == "provider_settlement" {
			settlementID, err := strconv.ParseInt(m.SourceID, 10, 64)
			if err != nil {
				return Account{}, nil, err
			}
			m.SettlementID = &settlementID
		}
		if m.SourceType != "transfer" && m.SourceType != "transfer_correction" {
			continue
		}
		var sourceAccount AccountID
		var sourceMovement, destinationMovement MovementID
		var originalSource, originalDestination MovementID
		err := tx.QueryRowContext(ctx, `SELECT t.source_account_id,t.source_movement_id,t.destination_movement_id,CASE WHEN t.source_account_id=$3 THEN t.destination_account_id ELSE t.source_account_id END,t.reason,COALESCE(o.source_movement_id,0),COALESCE(o.destination_movement_id,0),EXISTS(SELECT 1 FROM finance_transfers c WHERE c.workspace_id=t.workspace_id AND c.correction_of=t.id) FROM finance_transfers t LEFT JOIN finance_transfers o ON o.workspace_id=t.workspace_id AND o.id=t.correction_of WHERE t.workspace_id=$1 AND CAST(t.id AS TEXT)=$2`, workspace, m.SourceID, id).Scan(&sourceAccount, &sourceMovement, &destinationMovement, &m.CounterpartAccountID, &m.Reason, &originalSource, &originalDestination, &m.Corrected)
		if err != nil {
			return Account{}, nil, err
		}
		m.TransferID = sourceMovement
		if id == sourceAccount {
			m.CounterpartMovementID = destinationMovement
			m.OriginalMovementID = originalSource
		} else {
			m.CounterpartMovementID = sourceMovement
			m.OriginalMovementID = originalDestination
		}
	}
	if err := tx.Commit(); err != nil {
		return Account{}, nil, err
	}
	return account, movements, nil
}
