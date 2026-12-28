// Package transactions records immutable workspace money entries.
package transactions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var ErrInvalidInput = errors.New("invalid transactions entry")
var ErrActiveRefunds = errors.New("receipt has active refunds")

// CurrencyAvailable reports whether new entries preserve this currency's precision.
func CurrencyAvailable(item currency.Currency) bool {
	canonical, ok := currency.Canonical(item.Code)
	scale, known := CurrencyScale(item.Code)
	return ok && known && item.Decimals == canonical.Decimals && scale == canonical.Decimals
}

// RefundLimitError reports the remainder observed in the refund transaction.
type RefundLimitError struct {
	Remaining int64
	Currency  string
}

func (e *RefundLimitError) Error() string { return "refund exceeds remaining receipt amount" }
func (e *RefundLimitError) Unwrap() error { return ErrInvalidInput }

type EntryID int64

func (v EntryID) String() string               { return id.EncodeKey(id.TypeTransactionsEntry, int64(v)) }
func (v EntryID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }

func ParseEntryID(value string) (EntryID, error) {
	key, err := id.DecodeKey(id.TypeTransactionsEntry, value)
	return EntryID(key), err
}

type Entry struct {
	ID                EntryID           `json:"id"`
	Revision          int64             `json:"revision"`
	Description       string            `json:"description"`
	Direction         string            `json:"direction"`
	AmountMinor       int64             `json:"amountMinor"`
	Currency          string            `json:"currency"`
	PaymentMethod     string            `json:"paymentMethod"`
	PaymentMethodName string            `json:"paymentMethodName"`
	OccurredOn        string            `json:"occurredOn"`
	ClientID          *clients.ClientID `json:"clientId"`
	CategoryID        *CategoryID       `json:"categoryId"`
	CategoryName      string            `json:"categoryName"`
	Note              string            `json:"note"`
	CreatedBy         identity.UserID   `json:"createdBy"`
	OwnEntry          bool              `json:"-"`
	CreatedAt         time.Time         `json:"createdAt"`
	VoidedBy          identity.UserID   `json:"voidedBy,omitempty"`
	VoidedAt          string            `json:"voidedAt,omitempty"`
	VoidReason        string            `json:"voidReason,omitempty"`
	ReplacesEntryID   EntryID           `json:"replacesEntryId,omitempty"`
	RefundOfEntryID   EntryID           `json:"refundOfEntryId,omitempty"`
}

type Input struct {
	RequestID       string            `json:"-"`
	Description     string            `json:"description"`
	Direction       string            `json:"direction"`
	AmountMinor     int64             `json:"amountMinor"`
	Currency        string            `json:"currency"`
	PaymentMethod   string            `json:"paymentMethod"`
	OccurredOn      string            `json:"occurredOn"`
	ClientID        *clients.ClientID `json:"clientId"`
	CategoryID      *CategoryID       `json:"categoryId"`
	Note            string            `json:"note"`
	ReplacesEntryID EntryID           `json:"replacesEntryId,omitempty"`
	RefundOfEntryID EntryID           `json:"refundOfEntryId,omitempty"`
}

type ListFilter struct {
	Page            int
	Limit           int
	EntryID         EntryID
	ClientID        clients.ClientID
	RefundOfEntryID EntryID
	CategoryID      CategoryID
	PaymentMethod   string
	Direction       string
	From            string
	To              string
	Conditions      []ListCondition
	Match           string
	Search          string
	Sort            string
	Order           string
}

type ListCondition struct {
	Field, Op, Value string
}

type Service struct {
	db   *sql.DB
	auth *identity.Service
	now  func() time.Time
}

func NewService(db *sql.DB, auth *identity.Service) *Service {
	return NewServiceWithClock(db, auth, time.Now)
}

// NewServiceWithClock uses now for workspace-local reporting. now must not be nil.
func NewServiceWithClock(db *sql.DB, auth *identity.Service, now func() time.Time) *Service {
	return &Service{db: db, auth: auth, now: now}
}

func retrySerialization[T any](ctx context.Context, operation func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		value, err := operation()
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" || attempt == 2 {
			return value, err
		}
		if err := ctx.Err(); err != nil {
			var zero T
			return zero, err
		}
	}
}

func (s *Service) Create(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input Input) (Entry, error) {
	return retrySerialization(ctx, func() (Entry, error) {
		return s.create(ctx, actor, workspace, input)
	})
}

func (s *Service) create(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input Input) (Entry, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	entry, err := s.createInTx(ctx, tx, actor, workspace, input)
	if err == nil && entry.ID == 0 && input.RequestID != "" {
		return Entry{}, identity.ErrForbidden
	}
	if err != nil || entry.ID == 0 {
		return Entry{}, err
	}
	readPlan, readErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	readable := readErr == nil && readPlan.Allows(identity.ResourceAttributes{CreatedBy: entry.CreatedBy})
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	if !readable {
		return Entry{}, nil
	}
	if input.RequestID != "" {
		// Re-read current values and visibility even when recovering an older creation.
		entries, err := s.List(ctx, actor, workspace, ListFilter{Page: 1, Limit: 1, EntryID: entry.ID})
		if errors.Is(err, identity.ErrForbidden) {
			return Entry{}, nil
		}
		if err != nil || len(entries) == 0 {
			return Entry{}, err
		}
		return entries[0], nil
	}
	return s.visibleEntry(ctx, actor, workspace, readPlan, entry)
}

// CreateInTx records an entry in the caller's transaction. The caller must commit or roll it back.
func (s *Service) CreateInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, input Input) (Entry, error) {
	readPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil || !readPlan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
		return Entry{}, identity.ErrForbidden
	}
	return s.createInTx(ctx, tx, actor, workspace, input)
}

func (s *Service) authorizeCreate(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, featureAvailable func(context.Context, *sql.Tx, identity.WorkspaceID, string) (bool, error)) error {
	createPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:create")
	if err != nil || !createPlan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
		return identity.ErrForbidden
	}
	available, err := featureAvailable(ctx, tx, workspace, "transactions")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) createInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, input Input) (Entry, error) {
	principal := actor
	err := s.authorizeCreate(ctx, tx, actor, workspace, s.auth.FeatureAvailableInTx)
	if err != nil {
		return Entry{}, err
	}
	if input.RefundOfEntryID != 0 {
		if err := s.requireAllRefundsReadable(ctx, tx, actor, workspace); err != nil {
			return Entry{}, err
		}
	}
	if input.ReplacesEntryID != 0 {
		if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:void"); err != nil {
			return Entry{}, identity.ErrForbidden
		}
	}

	input.Description = strings.TrimSpace(input.Description)
	input.Direction = strings.TrimSpace(input.Direction)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.PaymentMethod = strings.TrimSpace(input.PaymentMethod)
	input.OccurredOn = strings.TrimSpace(input.OccurredOn)
	input.Note = strings.TrimSpace(input.Note)
	if input.Description == "" || !utf8.ValidString(input.Description) || utf8.RuneCountInString(input.Description) > 200 {
		return Entry{}, ErrInvalidInput
	}
	if (input.Direction != "in" && input.Direction != "out") || input.AmountMinor <= 0 || len(input.Currency) != 3 || input.Currency[0] < 'A' || input.Currency[0] > 'Z' || input.Currency[1] < 'A' || input.Currency[1] > 'Z' || input.Currency[2] < 'A' || input.Currency[2] > 'Z' || input.PaymentMethod == "" || utf8.RuneCountInString(input.PaymentMethod) > 64 || utf8.RuneCountInString(input.Note) > 1000 || !utf8.ValidString(input.Note) || !utf8.ValidString(input.PaymentMethod) {
		return Entry{}, ErrInvalidInput
	}
	for _, permission := range []identity.Permission{"currencies:read", "payment_methods:read"} {
		if err := s.requireRelatedRead(ctx, tx, actor, workspace, permission); err != nil {
			return Entry{}, err
		}
	}
	if input.CategoryID != nil {
		if err := s.requireRelatedRead(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return Entry{}, err
		}
	}
	var replacementRead identity.ResourceAccessPlan
	if input.ReplacesEntryID != 0 {
		replacementRead, err = s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
		if err != nil {
			return Entry{}, identity.ErrForbidden
		}
		voidPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:void")
		if err != nil {
			return Entry{}, identity.ErrForbidden
		}
		var creator identity.UserID
		err = tx.QueryRowContext(ctx, `SELECT created_by FROM transactions_entries WHERE workspace_id = $1 AND id = $2 AND (($3 = 0 AND refund_of_entry_id IS NULL) OR ($3 <> 0 AND refund_of_entry_id = $3))`, workspace, input.ReplacesEntryID, input.RefundOfEntryID).Scan(&creator)
		if errors.Is(err, sql.ErrNoRows) {
			if !replacementRead.Allows(identity.ResourceAttributes{}) {
				return Entry{}, nil
			}
			return Entry{}, ErrInvalidInput
		}
		if err != nil {
			return Entry{}, err
		}
		attrs := identity.ResourceAttributes{CreatedBy: creator}
		if !replacementRead.Allows(attrs) {
			return Entry{}, nil
		}
		if !voidPlan.Allows(attrs) {
			return Entry{}, identity.ErrForbidden
		}
		linked, err := linkedEntry(ctx, tx, workspace, input.ReplacesEntryID)
		if err != nil {
			return Entry{}, err
		}
		if linked {
			return Entry{}, ErrInvalidInput
		}
	}
	if input.RefundOfEntryID != 0 {
		if err := s.requireEntryAccess(ctx, tx, actor, workspace, input.RefundOfEntryID, "transactions:read"); err != nil {
			return Entry{}, err
		}
		linked, err := linkedEntry(ctx, tx, workspace, input.RefundOfEntryID)
		if err != nil {
			return Entry{}, err
		}
		if linked {
			return Entry{}, ErrInvalidInput
		}
	}
	if input.ClientID != nil {
		if err := s.requireClientRead(ctx, tx, actor, workspace, *input.ClientID); err != nil {
			return Entry{}, err
		}
	}
	if input.RequestID != "" {
		id, err := claimCreate(ctx, tx, workspace, actor.UserID, input)
		if err != nil || id != 0 {
			return Entry{ID: id, CreatedBy: actor.UserID}, err
		}
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return Entry{}, err
	}
	enabled := false
	for _, item := range currencies {
		if item.Code == input.Currency && CurrencyAvailable(item) {
			enabled = true
			break
		}
	}
	if !enabled {
		return Entry{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	if input.OccurredOn == "" {
		input.OccurredOn, err = today(ctx, tx, workspace, now)
		if err != nil {
			return Entry{}, err
		}
	} else if _, err := time.Parse("2006-01-02", input.OccurredOn); err != nil {
		return Entry{}, ErrInvalidInput
	}
	if err := seedMethods(ctx, tx, workspace); err != nil {
		return Entry{}, err
	}
	var methodName string
	if err := tx.QueryRowContext(ctx, `SELECT display_name FROM transactions_payment_methods WHERE workspace_id = $1 AND name = $2 AND enabled = TRUE`, workspace, input.PaymentMethod).Scan(&methodName); errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrInvalidInput
	} else if err != nil {
		return Entry{}, err
	}
	var categoryName string
	if input.CategoryID != nil {
		if input.Direction != "out" {
			return Entry{}, ErrInvalidInput
		}
		err := tx.QueryRowContext(ctx, `UPDATE transactions_expense_categories SET name = name WHERE workspace_id = $1 AND id = $2 AND archived = FALSE RETURNING name`, workspace, *input.CategoryID).Scan(&categoryName)
		if errors.Is(err, sql.ErrNoRows) {
			return Entry{}, ErrInvalidInput
		}
		if err != nil {
			return Entry{}, err
		}
	}
	if input.ReplacesEntryID < 0 || input.RefundOfEntryID < 0 {
		return Entry{}, ErrInvalidInput
	}
	if input.ReplacesEntryID != 0 {
		var refundOf EntryID
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(refund_of_entry_id, 0) FROM transactions_entries WHERE workspace_id = $1 AND id = $2 AND voided_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_entries replacement WHERE replacement.workspace_id = $1 AND replacement.replaces_entry_id = $2)`, workspace, input.ReplacesEntryID).Scan(&refundOf)
		if errors.Is(err, sql.ErrNoRows) {
			if !replacementRead.Allows(identity.ResourceAttributes{}) {
				return Entry{}, nil
			}
			return Entry{}, ErrInvalidInput
		}
		if err != nil {
			return Entry{}, err
		}
		if refundOf != 0 && refundOf != input.RefundOfEntryID {
			return Entry{}, ErrInvalidInput
		}
	}
	if input.RefundOfEntryID != 0 {
		if input.Direction != "out" {
			return Entry{}, ErrInvalidInput
		}
		// Lock the receipt before reading the remainder; serializable transactions
		// that observed an older snapshot fail rather than overspend the receipt.
		result, err := tx.ExecContext(ctx, `UPDATE transactions_entries SET amount_minor = amount_minor WHERE workspace_id = $1 AND id = $2 AND direction = 'in' AND currency = $3 AND voided_at IS NULL`, workspace, input.RefundOfEntryID, input.Currency)
		if err != nil {
			return Entry{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return Entry{}, err
		}
		if count != 1 {
			return Entry{}, ErrInvalidInput
		}
		var remaining int64
		if err := tx.QueryRowContext(ctx, `SELECT amount_minor - COALESCE((SELECT SUM(amount_minor) FROM transactions_entries refunds WHERE refunds.workspace_id = $1 AND refunds.refund_of_entry_id = $2 AND refunds.voided_at IS NULL), 0) FROM transactions_entries WHERE workspace_id = $1 AND id = $2`, workspace, input.RefundOfEntryID).Scan(&remaining); err != nil {
			return Entry{}, err
		}
		if input.AmountMinor > remaining {
			return Entry{}, &RefundLimitError{Remaining: remaining, Currency: input.Currency}
		}
	}
	entry := Entry{Revision: 1, Description: input.Description, Direction: input.Direction, AmountMinor: input.AmountMinor, Currency: input.Currency, PaymentMethod: input.PaymentMethod, PaymentMethodName: methodName, OccurredOn: input.OccurredOn, ClientID: input.ClientID, CategoryID: input.CategoryID, CategoryName: categoryName, Note: input.Note, CreatedBy: principal.UserID, CreatedAt: now, ReplacesEntryID: input.ReplacesEntryID, RefundOfEntryID: input.RefundOfEntryID}
	err = tx.QueryRowContext(ctx, `INSERT INTO transactions_entries (workspace_id, direction, amount_minor, currency, payment_method, occurred_on, client_id, note, created_by, created_at, replaces_entry_id, refund_of_entry_id, category_id, description) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,0),NULLIF($12,0),$13,$14) RETURNING id`, workspace, entry.Direction, entry.AmountMinor, entry.Currency, entry.PaymentMethod, entry.OccurredOn, entry.ClientID, entry.Note, entry.CreatedBy, now.Format(time.RFC3339Nano), entry.ReplacesEntryID, entry.RefundOfEntryID, entry.CategoryID, entry.Description).Scan(&entry.ID)
	if err != nil {
		return Entry{}, err
	}
	if input.RequestID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE transactions_create_receipts SET entry_id = $4 WHERE workspace_id = $1 AND user_id = $2 AND request_id = $3`, workspace, actor.UserID, input.RequestID, entry.ID); err != nil {
			return Entry{}, err
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "transactions.entry.created", ActorUserID: principal.UserID, AuthMethod: principal.AuthMethod, WorkspaceID: workspace, TargetType: "transactions_entry", TargetKey: int64(entry.ID), Action: "transactions.entry.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Void preserves the original entry and records the authorized correction.
func (s *Service) Void(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entryID EntryID, reason, kind string) (output Entry, resultErr error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	reason = strings.TrimSpace(reason)
	if entryID <= 0 || !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > 1000 || (kind != "refund" && kind != "non_refund") {
		return Entry{}, ErrInvalidInput
	}
	principal := actor
	voidPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:void")
	if err != nil {
		return Entry{}, identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "transactions")
	if err != nil {
		return Entry{}, err
	}
	if !available {
		return Entry{}, identity.ErrForbidden
	}
	if kind == "refund" {
		if err := s.requireAllRefundsReadable(ctx, tx, actor, workspace); err != nil {
			return Entry{}, err
		}
	}
	readPlan, readErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT created_by FROM transactions_entries WHERE workspace_id = $1 AND id = $2 AND (($3 = 'refund' AND refund_of_entry_id IS NOT NULL) OR ($3 = 'non_refund' AND refund_of_entry_id IS NULL))`, workspace, entryID, kind).Scan(&creator)
	if errors.Is(err, sql.ErrNoRows) {
		if readErr != nil || !readPlan.Allows(identity.ResourceAttributes{}) {
			return Entry{}, nil
		}
		return Entry{}, errors.Join(identity.ErrNotFound, ErrInvalidInput)
	}
	if err != nil {
		return Entry{}, err
	}
	readable := readErr == nil && readPlan.Allows(identity.ResourceAttributes{CreatedBy: creator})
	defer func() {
		if !readable && (errors.Is(resultErr, ErrInvalidInput) || errors.Is(resultErr, identity.ErrForbidden)) {
			resultErr = nil
		}
	}()
	if !voidPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		if readable {
			return Entry{}, identity.ErrForbidden
		}
		return Entry{}, nil
	}
	linked, err := linkedEntry(ctx, tx, workspace, entryID)
	if err != nil {
		return Entry{}, err
	}
	if linked {
		return Entry{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	var entry Entry
	var client, category sql.NullInt64
	var created string
	entry.VoidedBy, entry.VoidedAt, entry.VoidReason = principal.UserID, now.Format(time.RFC3339Nano), reason
	err = tx.QueryRowContext(ctx, `UPDATE transactions_entries SET voided_by = $1, voided_at = $2, void_reason = $3 WHERE workspace_id = $4 AND id = $5 AND voided_at IS NULL RETURNING id, direction, amount_minor, currency, payment_method, occurred_on, client_id, note, created_by, created_at, COALESCE(replaces_entry_id, 0), COALESCE(refund_of_entry_id, 0), category_id, description, revision`, principal.UserID, entry.VoidedAt, reason, workspace, entryID).Scan(&entry.ID, &entry.Direction, &entry.AmountMinor, &entry.Currency, &entry.PaymentMethod, &entry.OccurredOn, &client, &entry.Note, &entry.CreatedBy, &created, &entry.ReplacesEntryID, &entry.RefundOfEntryID, &category, &entry.Description, &entry.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrInvalidInput
	}
	if err != nil {
		return Entry{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT display_name FROM transactions_payment_methods WHERE workspace_id = $1 AND name = $2`, workspace, entry.PaymentMethod).Scan(&entry.PaymentMethodName); err != nil {
		return Entry{}, err
	}
	if category.Valid {
		value := CategoryID(category.Int64)
		entry.CategoryID = &value
		if err := tx.QueryRowContext(ctx, `SELECT name FROM transactions_expense_categories WHERE workspace_id = $1 AND id = $2`, workspace, value).Scan(&entry.CategoryName); err != nil {
			return Entry{}, err
		}
	}
	if entry.Direction == "in" {
		if err := s.requireAllRefundsReadable(ctx, tx, actor, workspace); err != nil {
			return Entry{}, err
		}
		var hasRefunds bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM transactions_entries WHERE workspace_id = $1 AND refund_of_entry_id = $2 AND voided_at IS NULL)`, workspace, entryID).Scan(&hasRefunds); err != nil {
			return Entry{}, err
		}
		if hasRefunds {
			return Entry{}, errors.Join(ErrInvalidInput, ErrActiveRefunds)
		}
	}
	if client.Valid {
		value := clients.ClientID(client.Int64)
		entry.ClientID = &value
	}
	entry.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return Entry{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "transactions.entry.voided", ActorUserID: principal.UserID, AuthMethod: principal.AuthMethod, WorkspaceID: workspace, TargetType: "transactions_entry", TargetKey: int64(entry.ID), Action: "transactions.entry.void", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	if !readable {
		return Entry{}, nil
	}
	return s.visibleEntry(ctx, actor, workspace, readPlan, entry)
}

// List returns one page of at most 100 entries, ordered by creation by default.
func (s *Service) List(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter ListFilter) ([]Entry, error) {
	return s.list(ctx, actor, workspace, filter, nil)
}

// ListPage returns the page and the number of entries matching the same filters.
func (s *Service) ListPage(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter ListFilter) ([]Entry, int, error) {
	var total int
	entries, err := s.list(ctx, actor, workspace, filter, &total)
	return entries, total, err
}

func (s *Service) list(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter ListFilter, total *int) ([]Entry, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, err
	}
	access := s.outputAccess(ctx, actor, workspace, plan)
	limit := filter.Limit
	if limit == 0 {
		limit = 100
	}
	if filter.Page < 1 || filter.Page > 1000000 || limit < 1 || limit > 100 || filter.EntryID < 0 || filter.ClientID < 0 || filter.CategoryID < 0 || filter.RefundOfEntryID < 0 ||
		(filter.Direction != "" && filter.Direction != "in" && filter.Direction != "out") ||
		len(filter.PaymentMethod) > 128 || len(filter.Search) > 200 || len(filter.Conditions) > 20 ||
		(filter.Match != "" && filter.Match != "all" && filter.Match != "any") ||
		(filter.Order != "" && filter.Order != "asc" && filter.Order != "desc") ||
		(filter.From != "" && filter.To != "" && filter.From > filter.To) {
		return nil, ErrInvalidInput
	}
	for _, date := range []string{filter.From, filter.To} {
		if date != "" {
			parsed, err := time.Parse("2006-01-02", date)
			if err != nil || parsed.Format("2006-01-02") != date {
				return nil, ErrInvalidInput
			}
		}
	}
	query, args, clientVisible, err := listFilteredQuery(workspace, (filter.Page-1)*limit, filter, plan, access)
	if err != nil {
		return nil, err
	}
	methodSort, categorySort, currencySort := "m.display_name", "c.name", "e.currency"
	if !access.methods {
		methodSort = "NULL"
	}
	if !access.categories {
		categorySort = "NULL"
	}
	if !access.currency {
		currencySort = "NULL"
	}
	sortColumn := map[string]string{"": "e.id", "date": "e.occurred_on", "direction": "e.direction", "amount": currencySort, "method": methodSort, "category": categorySort, "client": "(SELECT lc.display_name FROM clients lc WHERE lc.workspace_id = e.workspace_id AND lc.id = e.client_id AND " + clientVisible + ")", "note": "e.note", "status": "e.voided_at"}[filter.Sort]
	if sortColumn == "" {
		return nil, ErrInvalidInput
	}
	if total != nil {
		countQuery := "SELECT COUNT(*)" + query[strings.Index(query, " FROM "):] + " AND CAST($2 AS BIGINT) >= 0"
		if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(total); err != nil {
			return nil, err
		}
	}
	order := " DESC"
	if filter.Order == "asc" {
		order = " ASC"
	}
	query += " ORDER BY " + sortColumn + order
	if filter.Sort == "amount" {
		query += ", e.amount_minor" + order
	}
	args = append(args, limit)
	query += ", e.id DESC LIMIT $" + strconv.Itoa(len(args)) + " OFFSET $2"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := s.maskEntries(ctx, workspace, access, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// listFilteredQuery builds the WHERE clause shared by ListPage and Summary:
// explicit filters, search, conditions, masked column expressions, and the
// transactions:read creator predicate. Callers append their own tail
// (ORDER/LIMIT for list, GROUP BY for summary). $2 is the page-offset slot,
// unused here; callers keep it consumed (count query) or pass 0 (summary).
func listFilteredQuery(workspace identity.WorkspaceID, offset int, filter ListFilter, plan identity.ResourceAccessPlan, access outputAccess) (string, []any, string, error) {
	if filter.EntryID < 0 || filter.ClientID < 0 || filter.CategoryID < 0 || filter.RefundOfEntryID < 0 ||
		(filter.Direction != "" && filter.Direction != "in" && filter.Direction != "out") ||
		len(filter.PaymentMethod) > 128 || len(filter.Search) > 200 || len(filter.Conditions) > 20 ||
		(filter.Match != "" && filter.Match != "all" && filter.Match != "any") ||
		(filter.From != "" && filter.To != "" && filter.From > filter.To) {
		return "", nil, "", ErrInvalidInput
	}
	for _, date := range []string{filter.From, filter.To} {
		if date != "" {
			parsed, err := time.Parse("2006-01-02", date)
			if err != nil || parsed.Format("2006-01-02") != date {
				return "", nil, "", ErrInvalidInput
			}
		}
	}
	args := []any{workspace, offset, filter.ClientID, filter.CategoryID, filter.PaymentMethod, filter.Direction, filter.From, filter.To, filter.RefundOfEntryID, filter.EntryID}
	query := `SELECT e.id, e.direction, e.amount_minor, e.currency, e.payment_method, m.display_name, e.occurred_on, e.client_id, e.note, e.created_by, e.created_at, COALESCE(e.voided_by, 0), COALESCE(e.voided_at, ''), e.void_reason, COALESCE(e.replaces_entry_id, 0), COALESCE(e.refund_of_entry_id, 0), e.category_id, COALESCE(c.name, ''), e.description, e.revision FROM transactions_entries e JOIN transactions_payment_methods m ON m.workspace_id = e.workspace_id AND m.name = e.payment_method LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE e.workspace_id = $1 AND (CAST($3 AS BIGINT) = 0 OR e.client_id = $3) AND (CAST($4 AS BIGINT) = 0 OR e.category_id = $4) AND ($5 = '' OR e.payment_method = $5) AND ($6 = '' OR e.direction = $6) AND ($7 = '' OR e.occurred_on >= $7) AND ($8 = '' OR e.occurred_on <= $8) AND (CAST($9 AS BIGINT) = 0 OR e.refund_of_entry_id = $9) AND (CAST($10 AS BIGINT) = 0 OR e.id = $10)`
	addArg := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	clientVisible := creatorPredicate(access.clients, "lc.created_by_user_id", &args)
	clientExpr := "(CASE WHEN EXISTS (SELECT 1 FROM clients lc WHERE lc.workspace_id = e.workspace_id AND lc.id = e.client_id AND " + clientVisible + ") THEN e.client_id END)"
	refundVisible := entryPredicate(plan, "lr", &args)
	refundExpr := "(CASE WHEN EXISTS (SELECT 1 FROM transactions_entries lr WHERE lr.workspace_id = e.workspace_id AND lr.id = e.refund_of_entry_id AND " + refundVisible + ") THEN e.refund_of_entry_id END)"
	categoryExpr, methodExpr := "e.category_id", "e.payment_method"
	if !access.categories {
		categoryExpr = "NULL"
	}
	if !access.methods {
		methodExpr = "NULL"
	}
	query = strings.Replace(query, "e.client_id = $3", clientExpr+" = $3", 1)
	query = strings.Replace(query, "e.category_id = $4", categoryExpr+" = $4", 1)
	query = strings.Replace(query, "e.payment_method = $5", methodExpr+" = $5", 1)
	query = strings.Replace(query, "e.refund_of_entry_id = $9", refundExpr+" = $9", 1)
	query += " AND " + entryPredicate(plan, "e", &args)
	if filter.Search != "" {
		value := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(strings.TrimSpace(filter.Search)))
		p := addArg("%" + value + "%")
		query += ` AND (LOWER(e.description) LIKE ` + p + ` ESCAPE '\' OR LOWER(e.note) LIKE ` + p + ` ESCAPE '\'`
		if access.methods {
			query += ` OR LOWER(m.display_name) LIKE ` + p + ` ESCAPE '\'`
		}
		if access.categories {
			query += ` OR LOWER(COALESCE(c.name, '')) LIKE ` + p + ` ESCAPE '\'`
		}
		query += ` OR EXISTS (SELECT 1 FROM clients lc WHERE lc.workspace_id = e.workspace_id AND lc.id = e.client_id AND ` + clientVisible + ` AND LOWER(lc.display_name) LIKE ` + p + ` ESCAPE '\'))`
	}
	conditions := make([]string, 0, len(filter.Conditions))
	for _, condition := range filter.Conditions {
		column := map[string]string{"client_id": clientExpr, "entry_id": "e.id", "refund_of_entry_id": refundExpr, "category_id": categoryExpr, "payment_method": methodExpr, "direction": "e.direction", "occurred_on": "e.occurred_on"}[condition.Field]
		if column == "" {
			return "", nil, "", ErrInvalidInput
		}
		values := strings.Split(condition.Value, ",")
		if condition.Field == "occurred_on" {
			if (condition.Op == "between" && len(values) != 2) || (condition.Op != "between" && len(values) != 1) {
				return "", nil, "", ErrInvalidInput
			}
			for _, value := range values {
				parsed, err := time.Parse("2006-01-02", value)
				if err != nil || parsed.Format("2006-01-02") != value {
					return "", nil, "", ErrInvalidInput
				}
			}
			switch condition.Op {
			case "equals":
				conditions = append(conditions, column+" = "+addArg(values[0]))
			case "gte":
				conditions = append(conditions, column+" >= "+addArg(values[0]))
			case "lte":
				conditions = append(conditions, column+" <= "+addArg(values[0]))
			case "between":
				if values[0] > values[1] {
					return "", nil, "", ErrInvalidInput
				}
				conditions = append(conditions, "("+column+" >= "+addArg(values[0])+" AND "+column+" <= "+addArg(values[1])+")")
			default:
				return "", nil, "", ErrInvalidInput
			}
			continue
		}
		if condition.Op != "equals" || len(values) == 0 || len(values) > 100 {
			return "", nil, "", ErrInvalidInput
		}
		placeholders := make([]string, 0, len(values))
		for _, value := range values {
			var arg any = value
			switch condition.Field {
			case "client_id":
				id, err := clients.ParseClientID(value)
				if err != nil || id <= 0 {
					return "", nil, "", ErrInvalidInput
				}
				arg = id
			case "entry_id", "refund_of_entry_id":
				id, err := ParseEntryID(value)
				if err != nil || id <= 0 {
					return "", nil, "", ErrInvalidInput
				}
				arg = id
			case "category_id":
				id, err := ParseCategoryID(value)
				if err != nil || id <= 0 {
					return "", nil, "", ErrInvalidInput
				}
				arg = id
			case "direction":
				if value != "in" && value != "out" {
					return "", nil, "", ErrInvalidInput
				}
			case "payment_method":
				if value == "" || len(value) > 128 {
					return "", nil, "", ErrInvalidInput
				}
			}
			placeholders = append(placeholders, addArg(arg))
		}
		conditions = append(conditions, column+" IN ("+strings.Join(placeholders, ", ")+")")
	}
	if len(conditions) > 0 {
		join := " AND "
		if filter.Match == "any" {
			join = " OR "
		}
		query += " AND (" + strings.Join(conditions, join) + ")"
	}
	return query, args, clientVisible, nil
}

func scanEntry(rows *sql.Rows) (Entry, error) {
	var entry Entry
	var client, category sql.NullInt64
	var created string
	if err := rows.Scan(&entry.ID, &entry.Direction, &entry.AmountMinor, &entry.Currency, &entry.PaymentMethod, &entry.PaymentMethodName, &entry.OccurredOn, &client, &entry.Note, &entry.CreatedBy, &created, &entry.VoidedBy, &entry.VoidedAt, &entry.VoidReason, &entry.ReplacesEntryID, &entry.RefundOfEntryID, &category, &entry.CategoryName, &entry.Description, &entry.Revision); err != nil {
		return Entry{}, err
	}
	if client.Valid {
		value := clients.ClientID(client.Int64)
		entry.ClientID = &value
	}
	if category.Valid {
		value := CategoryID(category.Int64)
		entry.CategoryID = &value
	}
	var err error
	entry.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	return entry, err
}

// EntriesByID returns entries from one workspace for at most 100 IDs.
func (s *Service) EntriesByID(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, ids []EntryID) (map[EntryID]Entry, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, err
	}
	access := s.outputAccess(ctx, actor, workspace, plan)
	if len(ids) > 100 {
		return nil, ErrInvalidInput
	}
	entries := make(map[EntryID]Entry, len(ids))
	if len(ids) == 0 {
		return entries, nil
	}
	args := make([]any, 1, len(ids)+1)
	args[0] = workspace
	placeholders := make([]string, 0, len(ids))
	for _, entryID := range ids {
		if entryID <= 0 {
			return nil, ErrInvalidInput
		}
		args = append(args, entryID)
		placeholders = append(placeholders, "$"+strconv.Itoa(len(args)))
	}
	predicate := entryPredicate(plan, "e", &args)
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.direction, e.amount_minor, e.currency, e.payment_method, m.display_name, e.occurred_on, e.client_id, e.note, e.created_by, e.created_at, COALESCE(e.voided_by, 0), COALESCE(e.voided_at, ''), e.void_reason, COALESCE(e.replaces_entry_id, 0), COALESCE(e.refund_of_entry_id, 0), e.category_id, COALESCE(c.name, ''), e.description, e.revision FROM transactions_entries e JOIN transactions_payment_methods m ON m.workspace_id = e.workspace_id AND m.name = e.payment_method LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE e.workspace_id = $1 AND e.id IN (`+strings.Join(placeholders, ",")+`) AND `+predicate, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []Entry
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := s.maskEntries(ctx, workspace, access, results); err != nil {
		return nil, err
	}
	for _, entry := range results {
		entries[entry.ID] = entry
	}
	return entries, nil
}

// RefundCounts returns counts including voided refunds for up to one page of receipts.
func (s *Service) RefundCounts(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, receipts []EntryID) (map[EntryID]int, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, err
	}
	if len(receipts) > 100 {
		return nil, ErrInvalidInput
	}
	counts := make(map[EntryID]int)
	if len(receipts) == 0 {
		return counts, nil
	}
	args := make([]any, 1, len(receipts)+1)
	args[0] = workspace
	placeholders := make([]string, 0, len(receipts))
	for _, receipt := range receipts {
		if receipt <= 0 {
			return nil, ErrInvalidInput
		}
		args = append(args, receipt)
		placeholders = append(placeholders, "$"+strconv.Itoa(len(args)))
	}
	refundPredicate := entryPredicate(plan, "r", &args)
	receiptPredicate := entryPredicate(plan, "receipt", &args)
	rows, err := s.db.QueryContext(ctx, `SELECT r.refund_of_entry_id, COUNT(*) FROM transactions_entries r WHERE r.workspace_id = $1 AND r.refund_of_entry_id IN (`+strings.Join(placeholders, ",")+`) AND `+refundPredicate+` AND EXISTS (SELECT 1 FROM transactions_entries receipt WHERE receipt.workspace_id = r.workspace_id AND receipt.id = r.refund_of_entry_id AND `+receiptPredicate+`) GROUP BY r.refund_of_entry_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var receipt EntryID
		var count int
		if err := rows.Scan(&receipt, &count); err != nil {
			return nil, err
		}
		counts[receipt] = count
	}
	return counts, rows.Err()
}

func (s *Service) Methods(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "payment_methods:read")
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return nil, identity.ErrForbidden
	}
	if err := seedMethods(ctx, tx, workspace); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT name FROM transactions_payment_methods WHERE workspace_id = $1 AND enabled = TRUE ORDER BY name`, workspace)
	if err != nil {
		return nil, err
	}
	methods := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		methods = append(methods, name)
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
	return methods, nil
}

func seedMethods(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
	for _, method := range []string{"check", "transfer", "cash", "card"} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO transactions_payment_methods (workspace_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT (workspace_id, name) DO NOTHING`, workspace, method); err != nil {
			return err
		}
	}
	return nil
}

// Today returns the current date in the workspace time zone.
func (s *Service) Today(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (string, error) {
	allowed := false
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create", "transaction_totals:read"} {
		plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, permission)
		if err == nil && (permission == "transactions:read" || plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID})) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", identity.ErrForbidden
	}
	return today(ctx, s.db, workspace, time.Now())
}

func today(ctx context.Context, query interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspace identity.WorkspaceID, now time.Time) (string, error) {
	var zone string
	if err := query.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return "", err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return "", err
	}
	return now.In(location).Format("2006-01-02"), nil
}
