package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type ReceivableID int64

func (v ReceivableID) String() string               { return strconv.FormatInt(int64(v), 10) }
func (v ReceivableID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseReceivableID(value string) (ReceivableID, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0, ErrInvalidInput
	}
	return ReceivableID(n), nil
}

type Receivable struct {
	ID                     ReceivableID    `json:"id"`
	ClientID               int64           `json:"clientId"`
	ClientName             string          `json:"-"`
	EngagementID           *int64          `json:"engagementId,omitempty"`
	AmountMinor            int64           `json:"amountMinor,string"`
	AppliedMinor           int64           `json:"appliedMinor,string"`
	OutstandingMinor       int64           `json:"outstandingMinor,string"`
	Currency               string          `json:"currency"`
	IssueOn                string          `json:"issueOn"`
	DueOn                  string          `json:"dueOn"`
	Status                 string          `json:"status"`
	AsOf                   string          `json:"asOf"`
	Revision               int64           `json:"revision"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
	ReconciliationRequired bool            `json:"reconciliationRequired"`
}

func (r Receivable) MarshalJSON() ([]byte, error) {
	type receivableJSON Receivable
	var applied, outstanding *int64
	if !r.ReconciliationRequired {
		applied, outstanding = &r.AppliedMinor, &r.OutstandingMinor
	}
	return json.Marshal(struct {
		receivableJSON
		AppliedMinor     *int64 `json:"appliedMinor,string,omitempty"`
		OutstandingMinor *int64 `json:"outstandingMinor,string,omitempty"`
	}{receivableJSON: receivableJSON(r), AppliedMinor: applied, OutstandingMinor: outstanding})
}

type ReceivableRevision struct {
	CorrectionOn *string         `json:"correctionOn"`
	Revision     int64           `json:"revision"`
	AmountMinor  int64           `json:"amountMinor,string"`
	Currency     string          `json:"currency"`
	IssueOn      string          `json:"issueOn"`
	DueOn        string          `json:"dueOn"`
	Reason       string          `json:"reason"`
	Canceled     bool            `json:"canceled"`
	CreatedBy    identity.UserID `json:"createdBy"`
	CreatedAt    string          `json:"createdAt"`
}
type ReceivableInput struct {
	ClientID                                                       int64
	EngagementID                                                   *int64
	Amount, Currency, Locale, IssueOn, DueOn, Reason, OperationKey string
}
type ReceivableCorrection struct {
	Amount, Currency, Locale, IssueOn, DueOn, CorrectionOn, Reason, OperationKey string
	Cancel                                                                       bool
	ExpectedRevision                                                             int64
}

func validReceivableDate(value string) bool {
	t, err := time.Parse("2006-01-02", value)
	return err == nil && t.Format("2006-01-02") == value
}
func validateReceivable(amount, code, locale, issue, due, key string) (int64, error) {
	if !validReceivableDate(issue) || (due != "" && (!validReceivableDate(due) || due < issue)) || key == "" || !validText(key, 200) {
		return 0, ErrInvalidInput
	}
	n, err := transactions.ParseAmount(amount, code, locale)
	if err != nil || n <= 0 {
		return 0, ErrInvalidInput
	}
	return n, nil
}
func (s *Service) receivableAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) error {
	if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
		return err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "currencies:read")
	if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	return nil
}

// receivableScope binds workspace, actor and the applicable related-resource grants.
func (s *Service) receivableScope(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) ([]any, error) {
	plans := make([]identity.ResourceAccessPlan, 2)
	for i, permission := range []identity.Permission{"clients:read", "engagements:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return nil, err
		}
		plans[i] = plan
	}
	return []any{workspace, actor.UserID,
		plans[0].Allows(identity.ResourceAttributes{}),
		plans[0].Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}),
		plans[1].Allows(identity.ResourceAttributes{}),
		plans[1].Allows(identity.ResourceAttributes{AssignedTo: actor.UserID})}, nil
}

const receivableVisible = `EXISTS (SELECT 1 FROM clients c WHERE c.workspace_id=r.workspace_id AND c.id=r.client_id AND ($3 OR ($4 AND c.created_by_user_id=$2)))
	AND (r.engagement_id IS NULL OR EXISTS (SELECT 1 FROM engagements e WHERE e.workspace_id=r.workspace_id AND e.id=r.engagement_id AND e.client_id=r.client_id AND ($5 OR ($6 AND e.assignee_id=$2))))`

func receivableRelatedVisible(ctx context.Context, tx *sql.Tx, scope []any, client int64, engagement *int64) (bool, error) {
	args := append(scope, client, engagement)
	var visible bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT CAST($1 AS BIGINT) AS workspace_id, CAST($7 AS BIGINT) AS client_id, CAST($8 AS BIGINT) AS engagement_id) r WHERE `+receivableVisible+`)`, args...).Scan(&visible)
	return visible, err
}
func (s *Service) receivableCorrectionAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	for _, p := range []identity.Permission{"finance_accounts:read", "finance_accounts:update"} {
		if err := s.receivableAccess(ctx, tx, actor, workspace, p); err != nil {
			return err
		}
	}
	var role identity.Role
	if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrForbidden
	} else if err != nil {
		return err
	}
	if role != identity.Owner && role != identity.Admin {
		return identity.ErrForbidden
	}
	return nil
}
func (s *Service) CanCorrectReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err := s.receivableCorrectionAccess(ctx, tx, actor, workspace); errors.Is(err, identity.ErrForbidden) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
func receivableScan(row interface{ Scan(...any) error }, asOf string, extra ...any) (Receivable, error) {
	var r Receivable
	var engagement sql.NullInt64
	var canceled bool
	err := row.Scan(append([]any{&r.ID, &r.ClientID, &engagement, &r.AmountMinor, &r.Currency, &r.IssueOn, &r.DueOn, &canceled, &r.Revision, &r.CreatedBy, &r.CreatedAt}, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return r, identity.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if engagement.Valid {
		r.EngagementID = &engagement.Int64
	}
	r.AsOf = asOf
	receivableBalanceStatus(&r, canceled)
	return r, nil
}

func receivableBalanceStatus(r *Receivable, canceled bool) {
	r.OutstandingMinor = r.AmountMinor - r.AppliedMinor
	r.Status = "open"
	if canceled {
		r.Status = "canceled"
		r.OutstandingMinor = 0
	} else if r.OutstandingMinor == 0 {
		r.Status = "paid"
	} else if r.AppliedMinor > 0 {
		r.Status = "partial"
	} else if r.DueOn != "" && r.DueOn == r.AsOf {
		r.Status = "due"
	} else if r.DueOn != "" && r.DueOn < r.AsOf {
		r.Status = "overdue"
	}
}

func (s *Service) receivableTransactionScope(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (bool, bool, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return false, false, err
	}
	return plan.Allows(identity.ResourceAttributes{}), plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}), nil
}

const receivableTransactionsVisible = `NOT EXISTS (
	SELECT 1 FROM finance_receipt_allocations a
	LEFT JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id
	LEFT JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id
	WHERE a.workspace_id=r.workspace_id AND a.receivable_id=r.id
	AND (e.id IS NULL OR NOT ($12 OR ($13 AND e.created_by=$2)))
) AND NOT EXISTS (
	SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=r.workspace_id AND c.receivable_id=r.id
	AND NOT ($12 OR ($13 AND c.created_by=$2))
) AND NOT EXISTS (
	SELECT 1 FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
	WHERE c.workspace_id=r.workspace_id AND c.receivable_id=r.id AND NOT ($12 OR ($13 AND f.created_by=$2))
)`

func (s *Service) receivableAccountSources(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT d.account_id FROM finance_receipt_allocations a JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id WHERE a.workspace_id=$1 AND ($2=0 OR a.receivable_id=$2)
		UNION SELECT s.account_id FROM finance_provider_collections c JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE c.workspace_id=$1 AND ($2=0 OR c.receivable_id=$2)
		UNION SELECT f.account_id FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE f.workspace_id=$1 AND f.account_id IS NOT NULL AND ($2=0 OR c.receivable_id=$2)`, workspace, id)
	if err != nil {
		return err
	}
	var accounts []int64
	for rows.Next() {
		var account int64
		if err := rows.Scan(&account); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, account := range accounts {
		if err := s.requireKnownSources(ctx, tx, actor, workspace, account); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) receivableApplyBalance(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, r *Receivable) error {
	all, own, err := s.receivableTransactionScope(ctx, tx, actor, workspace)
	if err != nil {
		return err
	}
	var visible bool
	err = tx.QueryRowContext(ctx, `SELECT NOT EXISTS (
		SELECT 1 FROM finance_receipt_allocations a
		LEFT JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id
		LEFT JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id
		WHERE a.workspace_id=$1 AND a.receivable_id=$2
		AND (e.id IS NULL OR NOT ($3 OR ($4 AND e.created_by=$5)))
	) AND NOT EXISTS (
		SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=$1 AND c.receivable_id=$2
		AND NOT ($3 OR ($4 AND c.created_by=$5))
	) AND NOT EXISTS (
		SELECT 1 FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
		WHERE c.workspace_id=$1 AND c.receivable_id=$2 AND NOT ($3 OR ($4 AND f.created_by=$5))
	)`, workspace, r.ID, all, own, actor.UserID).Scan(&visible)
	if err != nil {
		return err
	}
	if !visible {
		return identity.ErrNotFound
	}
	if err := s.receivableAccountSources(ctx, tx, actor, workspace, r.ID); err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM (
		SELECT amount_minor, effective_on FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2
		UNION ALL SELECT amount_minor, collected_on FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2
		UNION ALL SELECT -f.amount_minor, f.effective_on FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2
	) allocations WHERE effective_on<=$3`, workspace, r.ID, r.AsOf).Scan(&r.AppliedMinor)
	if err != nil {
		return err
	}
	receivableBalanceStatus(r, r.Status == "canceled")
	return nil
}

const receivableFields = `id, client_id, engagement_id, amount_minor, currency, issue_on, due_on, canceled, revision, created_by, created_at`

func receivableAsOf(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, asOf string) (string, error) {
	if asOf == "" {
		return workspaceToday(ctx, tx, workspace)
	}
	if !validReceivableDate(asOf) {
		return "", ErrInvalidInput
	}
	return asOf, nil
}
func enabledReceivableCurrency(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, code string) error {
	items, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Code == code && transactions.CurrencyAvailable(item) {
			return nil
		}
	}
	return ErrInvalidInput
}
func sameNullable(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func receivableSnapshot(r Receivable, revision int64, amount int64, code, issue, due string, canceled bool) Receivable {
	r.Revision = revision
	r.AmountMinor = amount
	r.Currency = code
	r.IssueOn = issue
	r.DueOn = due
	receivableBalanceStatus(&r, canceled)
	return r
}
func markReceivableReconciliation(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, r *Receivable) error {
	err := requireStripeCollectionEvidence(ctx, tx, workspace, r.ID)
	if errors.Is(err, ErrConflict) {
		r.ReconciliationRequired = true
		r.Status = "unknown"
		r.AppliedMinor = 0
		r.OutstandingMinor = 0
		return nil
	}
	return err
}

func retryReceivable(ctx context.Context, f func() (Receivable, error)) (Receivable, error) {
	for attempt := 0; ; attempt++ {
		r, err := f()
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return r, err
		}
		if err := ctx.Err(); err != nil {
			return Receivable{}, err
		}
	}
}
func (s *Service) CreateReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceivableInput) (Receivable, error) {
	return retryReceivable(ctx, func() (Receivable, error) { return s.createReceivable(ctx, actor, workspace, input) })
}
func (s *Service) createReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceivableInput) (Receivable, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	amount, err := validateReceivable(input.Amount, input.Currency, input.Locale, input.IssueOn, input.DueOn, input.OperationKey)
	if err != nil || input.ClientID <= 0 || input.EngagementID != nil && *input.EngagementID <= 0 || !validText(input.Reason, 1000) {
		return Receivable{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Receivable{}, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:create"); err != nil {
		return Receivable{}, err
	}
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Receivable{}, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return Receivable{}, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, input.ClientID, input.EngagementID)
	if err != nil {
		return Receivable{}, err
	}
	if !visible {
		return Receivable{}, ErrInvalidInput
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Receivable{}, err
	}
	var existingID ReceivableID
	var rev int64
	var oldAmount int64
	var oldCurrency, oldIssue, oldDue, oldReason string
	var by identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT receivable_id, revision, amount_minor, currency, issue_on, due_on, reason, created_by FROM finance_receivable_revisions WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingID, &rev, &oldAmount, &oldCurrency, &oldIssue, &oldDue, &oldReason, &by)
	if err == nil {
		r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, existingID), today)
		if err != nil {
			return Receivable{}, err
		}
		visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
		if err != nil {
			return Receivable{}, err
		}
		if !visible {
			return Receivable{}, identity.ErrNotFound
		}
		if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
			return Receivable{}, err
		}
		if rev != 1 || by != actor.UserID || r.ClientID != input.ClientID || !sameNullable(r.EngagementID, input.EngagementID) || oldAmount != amount || oldCurrency != input.Currency || oldIssue != input.IssueOn || oldDue != input.DueOn || oldReason != input.Reason {
			return Receivable{}, ErrConflict
		}
		r = receivableSnapshot(r, 1, oldAmount, oldCurrency, oldIssue, oldDue, false)
		if err := markReceivableReconciliation(ctx, tx, workspace, &r); err != nil {
			return Receivable{}, err
		}
		if err := tx.Commit(); err != nil {
			return Receivable{}, err
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receivable{}, err
	}
	if input.IssueOn < today && input.Reason == "" {
		return Receivable{}, ErrInvalidInput
	}
	if err := enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Receivable{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var id ReceivableID
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_receivables(workspace_id,client_id,engagement_id,amount_minor,currency,issue_on,due_on,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, input.ClientID, input.EngagementID, amount, input.Currency, input.IssueOn, input.DueOn, actor.UserID, created).Scan(&id)
	if err != nil {
		return Receivable{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at) VALUES($1,$2,1,$3,$4,$5,$6,FALSE,$7,$8,$9,$10)`, workspace, id, amount, input.Currency, input.IssueOn, input.DueOn, input.Reason, input.OperationKey, actor.UserID, created)
	if err != nil {
		return Receivable{}, err
	}
	if err := s.syncReceivableReminderTx(ctx, tx, workspace, id); err != nil {
		return Receivable{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receivable.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(id), Action: "finance.receivable.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Receivable{}, err
	}
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), today)
	if err != nil {
		return Receivable{}, err
	}
	if err := tx.Commit(); err != nil {
		return Receivable{}, err
	}
	return r, nil
}
func (s *Service) ListReceivables(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, asOf string, page int) ([]Receivable, error) {
	ctx = withReadFeatureAccess(ctx)
	return s.ListReceivablesFiltered(ctx, actor, workspace, asOf, page, 0, 0, "")
}
func (s *Service) ListReceivablesFiltered(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, asOf string, page int, clientID, engagementID int64, status string) ([]Receivable, error) {
	return s.ListReceivablesByAge(ctx, actor, workspace, asOf, page, clientID, engagementID, status, "")
}

func (s *Service) ListReceivablesByAge(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, asOf string, page int, clientID, engagementID int64, status, age string) ([]Receivable, error) {
	ctx = withReadFeatureAccess(ctx)
	if page < 1 || page > 10000 || clientID < 0 || engagementID < 0 || (status != "" && status != "open" && status != "due" && status != "overdue" && status != "canceled" && status != "partial" && status != "paid" && status != "unknown") {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	asOf, err = receivableAsOf(ctx, tx, workspace, asOf)
	if err != nil {
		return nil, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, err
	}
	all, own, err := s.receivableTransactionScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, err
	}
	issuedBy := asOf
	if age != "" {
		if age != "30" && age != "60" && age != "90" {
			return nil, ErrInvalidInput
		}
		days, _ := strconv.Atoi(age)
		date, err := time.Parse(time.DateOnly, asOf)
		if err != nil {
			return nil, ErrInvalidInput
		}
		issuedBy = date.AddDate(0, 0, -days).Format(time.DateOnly)
	}
	args := append(scope, clientID, engagementID, status, asOf, (page-1)*50, all, own, issuedBy)
	preflightScope := strings.NewReplacer("$12", "$9", "$13", "$10").Replace(receivableTransactionsVisible)
	preflightArgs := append(scope, clientID, engagementID, all, own)
	heldRows, err := tx.QueryContext(ctx, `SELECT DISTINCT r.id FROM finance_receivables r JOIN finance_provider_collections c ON c.workspace_id=r.workspace_id AND c.receivable_id=r.id WHERE r.workspace_id=$1 AND `+receivableVisible+` AND `+preflightScope+` AND ($7=0 OR r.client_id=$7) AND ($8=0 OR r.engagement_id=$8)`, preflightArgs...)
	if err != nil {
		return nil, err
	}
	var heldIDs []ReceivableID
	for heldRows.Next() {
		var id ReceivableID
		if err := heldRows.Scan(&id); err != nil {
			heldRows.Close()
			return nil, err
		}
		heldIDs = append(heldIDs, id)
	}
	if err := heldRows.Err(); err != nil {
		heldRows.Close()
		return nil, err
	}
	if err := heldRows.Close(); err != nil {
		return nil, err
	}
	held := make(map[ReceivableID]bool)
	var heldLiterals []string
	for _, id := range heldIDs {
		err := requireStripeCollectionEvidence(ctx, tx, workspace, id)
		if err != nil && !errors.Is(err, ErrConflict) {
			return nil, err
		}
		if errors.Is(err, ErrConflict) {
			held[id] = true
			heldLiterals = append(heldLiterals, strconv.FormatInt(int64(id), 10))
		}
	}
	heldCondition := "1=0"
	if len(heldLiterals) > 0 {
		heldCondition = "r.id IN (" + strings.Join(heldLiterals, ",") + ")"
	}
	preflight, err := tx.QueryContext(ctx, `SELECT DISTINCT d.account_id FROM finance_receivables r JOIN finance_receipt_allocations a ON a.workspace_id=r.workspace_id AND a.receivable_id=r.id JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id WHERE r.workspace_id=$1 AND `+receivableVisible+` AND `+preflightScope+` AND ($7=0 OR r.client_id=$7) AND ($8=0 OR r.engagement_id=$8)
		UNION SELECT s.account_id FROM finance_receivables r JOIN finance_provider_collections c ON c.workspace_id=r.workspace_id AND c.receivable_id=r.id JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE r.workspace_id=$1 AND `+receivableVisible+` AND `+preflightScope+` AND ($7=0 OR r.client_id=$7) AND ($8=0 OR r.engagement_id=$8)
		UNION SELECT f.account_id FROM finance_receivables r JOIN finance_provider_collections c ON c.workspace_id=r.workspace_id AND c.receivable_id=r.id JOIN finance_provider_refunds f ON f.workspace_id=c.workspace_id AND f.collection_id=c.id WHERE r.workspace_id=$1 AND f.account_id IS NOT NULL AND `+receivableVisible+` AND `+preflightScope+` AND ($7=0 OR r.client_id=$7) AND ($8=0 OR r.engagement_id=$8)`, preflightArgs...)
	if err != nil {
		return nil, err
	}
	var accountIDs []int64
	for preflight.Next() {
		var id int64
		if err := preflight.Scan(&id); err != nil {
			preflight.Close()
			return nil, err
		}
		accountIDs = append(accountIDs, id)
	}
	if err := preflight.Err(); err != nil {
		preflight.Close()
		return nil, err
	}
	if err := preflight.Close(); err != nil {
		return nil, err
	}
	for _, id := range accountIDs {
		if err := s.requireKnownSources(ctx, tx, actor, workspace, id); err != nil {
			return nil, err
		}
	}
	applied := `COALESCE((SELECT SUM(a.amount_minor) FROM finance_receipt_allocations a WHERE a.workspace_id=r.workspace_id AND a.receivable_id=r.id AND a.effective_on<=$10),0)+COALESCE((SELECT SUM(c.amount_minor) FROM finance_provider_collections c WHERE c.workspace_id=r.workspace_id AND c.receivable_id=r.id AND c.collected_on<=$10),0)-COALESCE((SELECT SUM(f.amount_minor) FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=r.workspace_id AND c.receivable_id=r.id AND f.effective_on<=$10),0)`
	rows, err := tx.QueryContext(ctx, `SELECT `+receivableFields+`, (SELECT c.display_name FROM clients c WHERE c.workspace_id=r.workspace_id AND c.id=r.client_id) FROM finance_receivables r WHERE r.workspace_id=$1 AND r.issue_on<=$14 AND `+receivableVisible+` AND `+receivableTransactionsVisible+` AND ($7=0 OR client_id=$7) AND ($8=0 OR engagement_id=$8) AND ($9='' OR $9=CASE WHEN `+heldCondition+` THEN 'unknown' WHEN canceled THEN 'canceled' WHEN `+applied+`>=r.amount_minor THEN 'paid' WHEN `+applied+`>0 THEN 'partial' WHEN due_on<>'' AND due_on=$10 THEN 'due' WHEN due_on<>'' AND due_on<$10 THEN 'overdue' ELSE 'open' END) ORDER BY id DESC LIMIT 51 OFFSET $11`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Receivable{}
	for rows.Next() {
		var clientName string
		r, err := receivableScan(rows, asOf, &clientName)
		r.ClientName = clientName
		if err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range result {
		if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &result[i]); err != nil {
			return nil, err
		}
		if held[result[i].ID] {
			result[i].ReconciliationRequired = true
			result[i].Status = "unknown"
			result[i].AppliedMinor = 0
			result[i].OutstandingMinor = 0
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Service) GetReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, asOf string) (Receivable, []ReceivableRevision, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Receivable{}, nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Receivable{}, nil, err
	}
	asOf, err = receivableAsOf(ctx, tx, workspace, asOf)
	if err != nil {
		return Receivable{}, nil, err
	}
	var clientName string
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+`, (SELECT c.display_name FROM clients c WHERE c.workspace_id=r.workspace_id AND c.id=r.client_id) FROM finance_receivables r WHERE r.workspace_id=$1 AND r.id=$2`, workspace, id), asOf, &clientName)
	if err != nil {
		return Receivable{}, nil, err
	}
	r.ClientName = clientName
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return Receivable{}, nil, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return Receivable{}, nil, err
	}
	if !visible {
		return Receivable{}, nil, identity.ErrNotFound
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return Receivable{}, nil, err
	}
	if err := markReceivableReconciliation(ctx, tx, workspace, &r); err != nil {
		return Receivable{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision,amount_minor,currency,issue_on,due_on,reason,canceled,created_by,created_at,correction_on FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 ORDER BY revision`, workspace, id)
	if err != nil {
		return Receivable{}, nil, err
	}
	defer rows.Close()
	history := []ReceivableRevision{}
	for rows.Next() {
		var v ReceivableRevision
		if err := rows.Scan(&v.Revision, &v.AmountMinor, &v.Currency, &v.IssueOn, &v.DueOn, &v.Reason, &v.Canceled, &v.CreatedBy, &v.CreatedAt, &v.CorrectionOn); err != nil {
			return Receivable{}, nil, err
		}
		history = append(history, v)
	}
	if err := rows.Err(); err != nil {
		return Receivable{}, nil, err
	}
	if err := rows.Close(); err != nil {
		return Receivable{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Receivable{}, nil, err
	}
	return r, history, nil
}

// ResolveReceivableCorrectionDate records an explicitly verified date for a legacy revision.
func (s *Service) ResolveReceivableCorrectionDate(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, revision int64, date, reason string) error {
	reason = strings.TrimSpace(reason)
	if id <= 0 || revision <= 1 || !validReceivableDate(date) || reason == "" || !validText(reason, 1000) {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return err
	}
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), today)
	if err != nil {
		return err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return err
	}
	if !visible {
		return identity.ErrNotFound
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return err
	}
	var issue, originalIssue string
	var amount int64
	var canceled bool
	var existing sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT issue_on,amount_minor,canceled,correction_on FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision=$3`, workspace, id, revision).Scan(&issue, &amount, &canceled, &existing)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.Valid {
		if existing.String == date {
			return tx.Commit()
		}
		return ErrConflict
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&locked); err != nil {
		return err
	}
	if err := requireStripeCollectionEvidence(ctx, tx, workspace, id); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT issue_on FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision=1`, workspace, id).Scan(&originalIssue); err != nil {
		return err
	}
	var previous, next sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT MAX(CASE WHEN revision<$3 THEN correction_on END), MIN(CASE WHEN revision>$3 THEN correction_on END) FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1`, workspace, id, revision).Scan(&previous, &next); err != nil {
		return err
	}
	if date < issue || date < originalIssue || date > today || previous.Valid && date < previous.String || next.Valid && date > next.String {
		return ErrInvalidInput
	}
	var allocated int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(running),0) FROM (SELECT effective_on, SUM(amount) OVER (ORDER BY effective_on) AS running FROM (SELECT effective_on, SUM(amount_minor) AS amount FROM (SELECT effective_on, amount_minor FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT collected_on, amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT f.effective_on, -f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2) allocations GROUP BY effective_on UNION ALL SELECT $3, 0) dates) balances WHERE effective_on >= $3 AND ($4='' OR effective_on<$4)`, workspace, id, date, next.String).Scan(&allocated); err != nil {
		return err
	}
	if amount < allocated || canceled && allocated != 0 {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE finance_receivable_revisions SET correction_on=$1 WHERE workspace_id=$2 AND receivable_id=$3 AND revision=$4 AND correction_on IS NULL`, date, workspace, id, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	metadata, err := json.Marshal(map[string]any{"revision": revision, "correctionOn": date, "reason": reason})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receivable.correction_date_resolved", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(id), Action: "finance.receivable.resolve_correction_date", Outcome: "success", Metadata: string(metadata), CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) CorrectReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, input ReceivableCorrection) (Receivable, error) {
	return retryReceivable(ctx, func() (Receivable, error) { return s.correctReceivable(ctx, actor, workspace, id, input) })
}
func (s *Service) correctReceivable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, input ReceivableCorrection) (Receivable, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	amount, err := validateReceivable(input.Amount, input.Currency, input.Locale, input.IssueOn, input.DueOn, input.OperationKey)
	if err != nil || id <= 0 || input.ExpectedRevision <= 0 || !validReceivableDate(input.CorrectionOn) || input.CorrectionOn < input.IssueOn || input.Reason == "" || !validText(input.Reason, 1000) {
		return Receivable{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Receivable{}, err
	}
	defer tx.Rollback()
	if err := s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return Receivable{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Receivable{}, err
	}
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), today)
	if err != nil {
		return Receivable{}, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return Receivable{}, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return Receivable{}, err
	}
	if !visible {
		return Receivable{}, identity.ErrNotFound
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return Receivable{}, err
	}
	var prevID ReceivableID
	var rev, prevAmount int64
	var code, issue, due, reason string
	var correctionOn sql.NullString
	var canceled bool
	var by identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,created_by,correction_on FROM finance_receivable_revisions WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&prevID, &rev, &prevAmount, &code, &issue, &due, &canceled, &reason, &by, &correctionOn)
	if err == nil {
		if prevID != id || rev != input.ExpectedRevision+1 || prevAmount != amount || code != input.Currency || issue != input.IssueOn || due != input.DueOn || canceled != input.Cancel || reason != input.Reason || by != actor.UserID || !correctionOn.Valid || correctionOn.String != input.CorrectionOn {
			return Receivable{}, ErrConflict
		}
		r = receivableSnapshot(r, rev, prevAmount, code, issue, due, canceled)
		if err := markReceivableReconciliation(ctx, tx, workspace, &r); err != nil {
			return Receivable{}, err
		}
		if err := tx.Commit(); err != nil {
			return Receivable{}, err
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receivable{}, err
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&locked); err != nil {
		return Receivable{}, err
	}
	if err := requireStripeCollectionEvidence(ctx, tx, workspace, id); err != nil {
		return Receivable{}, err
	}
	if r.Revision != input.ExpectedRevision || r.Status == "canceled" {
		return Receivable{}, ErrConflict
	}
	var originalIssue string
	var lastDate sql.NullString
	var unresolved bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, id).Scan(&unresolved); err != nil {
		return Receivable{}, err
	}
	if unresolved {
		return Receivable{}, ErrConflict
	}
	if err := tx.QueryRowContext(ctx, `SELECT issue_on FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision=1`, workspace, id).Scan(&originalIssue); err != nil {
		return Receivable{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT MAX(correction_on) FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1`, workspace, id).Scan(&lastDate); err != nil {
		return Receivable{}, err
	}
	if input.CorrectionOn < originalIssue || input.CorrectionOn > today || lastDate.Valid && input.CorrectionOn < lastDate.String {
		return Receivable{}, ErrInvalidInput
	}
	var allocated int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(running),0) FROM (SELECT effective_on, SUM(amount) OVER (ORDER BY effective_on) AS running FROM (SELECT effective_on, SUM(amount_minor) AS amount FROM (SELECT effective_on, amount_minor FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT collected_on, amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT f.effective_on, -f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2) allocations GROUP BY effective_on UNION ALL SELECT $3, 0) dates) balances WHERE effective_on >= $3`, workspace, id, input.CorrectionOn).Scan(&allocated); err != nil {
		return Receivable{}, err
	}
	var hasAllocations bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2) OR EXISTS(SELECT 1 FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2)`, workspace, id).Scan(&hasAllocations); err != nil {
		return Receivable{}, err
	}
	if (hasAllocations && (input.Currency != r.Currency || input.IssueOn != r.IssueOn)) || amount < allocated || (input.Cancel && allocated != 0) {
		return Receivable{}, ErrConflict
	}
	if err := enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Receivable{}, err
	}
	var latestExpected sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT expected_on FROM finance_receivable_collection_history WHERE workspace_id=$1 AND receivable_id=$2 ORDER BY revision DESC LIMIT 1`, workspace, id).Scan(&latestExpected)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Receivable{}, err
	}
	if latestExpected.Valid && input.IssueOn > latestExpected.String {
		return Receivable{}, ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE finance_receivables SET amount_minor=$1,currency=$2,issue_on=$3,due_on=$4,canceled=$5,revision=revision+1 WHERE workspace_id=$6 AND id=$7 AND revision=$8 AND canceled=FALSE`, amount, input.Currency, input.IssueOn, input.DueOn, input.Cancel, workspace, id, input.ExpectedRevision)
	if err != nil {
		return Receivable{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return Receivable{}, err
	}
	if n != 1 {
		return Receivable{}, ErrConflict
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at,correction_on) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, workspace, id, input.ExpectedRevision+1, amount, input.Currency, input.IssueOn, input.DueOn, input.Cancel, input.Reason, input.OperationKey, actor.UserID, now.Format(time.RFC3339Nano), input.CorrectionOn)
	if err != nil {
		return Receivable{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_receivable_adjustments(workspace_id,receivable_id,revision,line,amount_minor,currency) VALUES($1,$2,$3,1,$4,$5)`, workspace, id, input.ExpectedRevision+1, -r.AmountMinor, r.Currency)
	if err != nil {
		return Receivable{}, err
	}
	if !input.Cancel {
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_receivable_adjustments(workspace_id,receivable_id,revision,line,amount_minor,currency) VALUES($1,$2,$3,2,$4,$5)`, workspace, id, input.ExpectedRevision+1, amount, input.Currency)
		if err != nil {
			return Receivable{}, err
		}
	}
	if err := s.syncReceivableReminderTx(ctx, tx, workspace, id); err != nil {
		return Receivable{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receivable.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(id), Action: "finance.receivable.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Receivable{}, err
	}
	r, err = receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), today)
	if err != nil {
		return Receivable{}, err
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return Receivable{}, err
	}
	if err := tx.Commit(); err != nil {
		return Receivable{}, err
	}
	return r, nil
}
