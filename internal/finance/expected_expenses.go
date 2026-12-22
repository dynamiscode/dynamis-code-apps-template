package finance

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
	sqlite3 "modernc.org/sqlite/lib"
)

type ExpectedExpense struct {
	ID          int64
	SupplierID  SupplierID
	Concept     string
	AmountMinor int64
	Currency    string
	DueOn       string
	PayableID   *int64
	Status      string
	CreatedAt   string
}

type ExpectedExpenseInput struct {
	SupplierID                                             SupplierID
	Concept, Amount, Currency, Locale, DueOn, OperationKey string
}

type ExpectedExpenseConversion struct {
	Amount, Currency, Locale, EffectiveOn, DueOn, DocumentNumber, CategoryID, Classification, Reason, OperationKey, ReviewToken string
}

func expectedExpenseRead(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id int64) (ExpectedExpense, error) {
	var e ExpectedExpense
	var payable sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT id,supplier_id,concept,amount_minor,currency,due_on,payable_id,created_at FROM finance_expected_expenses WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&e.ID, &e.SupplierID, &e.Concept, &e.AmountMinor, &e.Currency, &e.DueOn, &payable, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return e, identity.ErrNotFound
	}
	if err != nil {
		return e, err
	}
	e.Status = "expected"
	if payable.Valid {
		e.PayableID = &payable.Int64
		e.Status = "converted"
	}
	return e, nil
}

func (s *Service) expectedExpenseRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, e ExpectedExpense) error {
	if e.PayableID != nil {
		return s.payableRelatedAccess(ctx, tx, actor, workspace, *e.PayableID)
	}
	return nil
}

func (s *Service) ListExpectedExpenses(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]ExpectedExpense, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_expected_expenses WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []ExpectedExpense{}
	for _, id := range ids {
		e, err := expectedExpenseRead(ctx, tx, workspace, id)
		if err != nil {
			return nil, err
		}
		if err = s.expectedExpenseRelatedAccess(ctx, tx, actor, workspace, e); errors.Is(err, identity.ErrForbidden) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, tx.Commit()
}

func (s *Service) GetExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (ExpectedExpense, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ExpectedExpense{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return ExpectedExpense{}, err
	}
	e, err := expectedExpenseRead(ctx, tx, workspace, id)
	if err != nil {
		return e, err
	}
	if err = s.expectedExpenseRelatedAccess(ctx, tx, actor, workspace, e); err != nil {
		return ExpectedExpense{}, err
	}
	return e, tx.Commit()
}

func expectedExpenseOperation(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, key, hash string) (int64, sql.NullInt64, bool, error) {
	var old string
	var by identity.UserID
	var id int64
	var payable sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT request_hash,expected_expense_id,payable_id,created_by FROM finance_expected_expense_operations WHERE workspace_id=$1 AND operation_key=$2`, workspace, key).Scan(&old, &id, &payable, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, payable, false, nil
	}
	if err != nil {
		return 0, payable, false, err
	}
	if old != hash || by != actor.UserID {
		return 0, payable, false, ErrConflict
	}
	return id, payable, true, nil
}

func expectedExpenseAudit(ctx context.Context, s *Service, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64, action string, now time.Time) error {
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.expected_expense." + action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_expected_expense", TargetKey: id, Action: "finance.expected_expense." + action, Outcome: "success", Metadata: "{}", CreatedAt: now})
}

func expectedExpenseRetry(ctx context.Context, f func() (Payable, error)) (Payable, error) {
	for attempt := 0; ; attempt++ {
		p, err := payableRetry(ctx, f)
		var sqliteError interface{ Code() int }
		if attempt == 2 || !errors.As(err, &sqliteError) || (sqliteError.Code()&0xff != sqlite3.SQLITE_BUSY && sqliteError.Code()&0xff != sqlite3.SQLITE_LOCKED) {
			return p, err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return Payable{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) CreateExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ExpectedExpenseInput) (ExpectedExpense, error) {
	var result ExpectedExpense
	_, err := expectedExpenseRetry(ctx, func() (Payable, error) {
		var e error
		result, e = s.createExpectedExpense(ctx, actor, workspace, input)
		return Payable{}, e
	})
	return result, err
}

func (s *Service) createExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ExpectedExpenseInput) (ExpectedExpense, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Concept = strings.TrimSpace(input.Concept)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if err != nil || amount <= 0 || input.SupplierID <= 0 || input.Concept == "" || !validText(input.Concept, 1000) || !validReceivableDate(input.DueOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return ExpectedExpense{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	hash := payableHash(struct {
		Kind  string
		Input ExpectedExpenseInput
	}{"expected_create", input})
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ExpectedExpense{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return ExpectedExpense{}, err
	}
	id, _, found, err := expectedExpenseOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
	if err != nil {
		return ExpectedExpense{}, err
	}
	if found {
		e, err := expectedExpenseRead(ctx, tx, workspace, id)
		if err != nil {
			return e, err
		}
		if err = s.expectedExpenseRelatedAccess(ctx, tx, actor, workspace, e); err != nil {
			return ExpectedExpense{}, err
		}
		return e, tx.Commit()
	}
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT archived FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, input.SupplierID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ExpectedExpense{}, identity.ErrNotFound
	}
	if err != nil {
		return ExpectedExpense{}, err
	}
	if archived {
		return ExpectedExpense{}, ErrConflict
	}
	if err = enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return ExpectedExpense{}, err
	}
	now := time.Now().UTC()
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_expected_expenses(workspace_id,supplier_id,concept,amount_minor,currency,due_on,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, workspace, input.SupplierID, input.Concept, amount, input.Currency, input.DueOn, actor.UserID, now.Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		return ExpectedExpense{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_expected_expense_operations(workspace_id,operation_key,request_hash,expected_expense_id,created_by) VALUES($1,$2,$3,$4,$5)`, workspace, input.OperationKey, hash, id, actor.UserID)
	if err != nil {
		return ExpectedExpense{}, err
	}
	if err = expectedExpenseAudit(ctx, s, tx, actor, workspace, id, "created", now); err != nil {
		return ExpectedExpense{}, err
	}
	e, err := expectedExpenseRead(ctx, tx, workspace, id)
	if err != nil {
		return e, err
	}
	return e, tx.Commit()
}

const expectedReviewTimeFormat = "2006-01-02T15:04:05.000000000Z"

func normalizeExpectedConversion(id int64, input ExpectedExpenseConversion) (ExpectedExpenseConversion, int64, transactions.CategoryID, string, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	input.DocumentNumber = strings.TrimSpace(input.DocumentNumber)
	amount, err := validateReceivable(input.Amount, input.Currency, input.Locale, input.EffectiveOn, input.DueOn, input.OperationKey)
	category, categoryErr := transactions.ParseCategoryID(input.CategoryID)
	if err != nil || categoryErr != nil || id <= 0 || input.DueOn == "" || input.DocumentNumber == "" || !validText(input.DocumentNumber, 200) || !validText(input.Reason, 1000) || (input.Classification != "fixed" && input.Classification != "variable") {
		return input, 0, category, "", ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	token := input.ReviewToken
	input.ReviewToken = ""
	hash := payableHash(struct {
		Kind  string
		ID    int64
		Input ExpectedExpenseConversion
	}{"expected_convert", id, input})
	input.ReviewToken = token
	return input, amount, category, hash, nil
}

func (s *Service) ReviewExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input ExpectedExpenseConversion) (string, error) {
	input, _, category, hash, err := normalizeExpectedConversion(id, input)
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return "", err
	}
	e, err := expectedExpenseRead(ctx, tx, workspace, id)
	if err != nil {
		return "", err
	}
	if err = s.expectedExpenseRelatedAccess(ctx, tx, actor, workspace, e); err != nil {
		return "", err
	}
	if e.PayableID != nil {
		return "", ErrConflict
	}
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT archived FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, e.SupplierID).Scan(&archived)
	if err != nil {
		return "", err
	}
	if archived {
		return "", ErrConflict
	}
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&active); err != nil {
		return "", err
	}
	if !active {
		return "", ErrInvalidInput
	}
	if err = enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return "", err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return "", err
	}
	if input.EffectiveOn < today && input.Reason == "" {
		return "", ErrInvalidInput
	}
	var random [32]byte
	if _, err = rand.Read(random[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(random[:])
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `DELETE FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND created_at <= $2`, workspace, now.Add(-15*time.Minute).Format(expectedReviewTimeFormat)); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_expected_expense_reviews(workspace_id,token,expected_expense_id,request_hash,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6)`, workspace, payableHash(token), id, hash, actor.UserID, now.Format(expectedReviewTimeFormat))
	if err != nil {
		return "", err
	}
	return token, tx.Commit()
}

func (s *Service) ConvertExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input ExpectedExpenseConversion) (Payable, error) {
	return expectedExpenseRetry(ctx, func() (Payable, error) { return s.convertExpectedExpense(ctx, actor, workspace, id, input) })
}

func (s *Service) convertExpectedExpense(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input ExpectedExpenseConversion) (Payable, error) {
	input, amount, category, hash, err := normalizeExpectedConversion(id, input)
	if err != nil {
		return Payable{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Payable{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return Payable{}, err
	}
	e, err := expectedExpenseRead(ctx, tx, workspace, id)
	if err != nil {
		return Payable{}, err
	}
	if err = s.expectedExpenseRelatedAccess(ctx, tx, actor, workspace, e); err != nil {
		return Payable{}, err
	}
	oldID, oldPayable, found, err := expectedExpenseOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
	if err != nil {
		return Payable{}, err
	}
	if found {
		if oldID != id || !oldPayable.Valid {
			return Payable{}, ErrConflict
		}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return Payable{}, err
		}
		p, err := payableRead(ctx, tx, workspace, oldPayable.Int64, today)
		if err != nil {
			return p, err
		}
		return p, tx.Commit()
	}
	if e.PayableID != nil {
		return Payable{}, ErrConflict
	}
	var reviewed bool
	cutoff := time.Now().UTC().Add(-15 * time.Minute).Format(expectedReviewTimeFormat)
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND token=$2 AND expected_expense_id=$3 AND request_hash=$4 AND created_by=$5 AND created_at > $6)`, workspace, payableHash(input.ReviewToken), id, hash, actor.UserID, cutoff).Scan(&reviewed)
	if err != nil {
		return Payable{}, err
	}
	if !reviewed {
		return Payable{}, ErrConflict
	}
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT archived FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, e.SupplierID).Scan(&archived)
	if err != nil {
		return Payable{}, err
	}
	if archived {
		return Payable{}, ErrConflict
	}
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&active); err != nil {
		return Payable{}, err
	}
	if !active {
		return Payable{}, ErrInvalidInput
	}
	if err = enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Payable{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Payable{}, err
	}
	if input.EffectiveOn < today && input.Reason == "" {
		return Payable{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var payableID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_payables(workspace_id,supplier_id,category_id,amount_minor,currency,effective_on,due_on,document_number,classification,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, e.SupplierID, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.DocumentNumber, input.Classification, actor.UserID, created).Scan(&payableID)
	if err != nil {
		return Payable{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at) VALUES($1,$2,1,$3,$4,$5,$6,$7,FALSE,$8,$9,$10)`, workspace, payableID, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.Reason, actor.UserID, created)
	if err != nil {
		return Payable{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE finance_expected_expenses SET payable_id=$1 WHERE workspace_id=$2 AND id=$3 AND payable_id IS NULL`, payableID, workspace, id)
	if err != nil {
		return Payable{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Payable{}, err
	}
	if n != 1 {
		return Payable{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_expected_expense_operations(workspace_id,operation_key,request_hash,expected_expense_id,payable_id,created_by) VALUES($1,$2,$3,$4,$5,$6)`, workspace, input.OperationKey, hash, id, payableID, actor.UserID)
	if err != nil {
		return Payable{}, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM finance_expected_expense_reviews WHERE workspace_id=$1 AND expected_expense_id=$2`, workspace, id); err != nil {
		return Payable{}, err
	}
	if err = payableAudit(ctx, s, tx, actor, workspace, payableID, "created", now); err != nil {
		return Payable{}, err
	}
	if err = expectedExpenseAudit(ctx, s, tx, actor, workspace, id, "converted", now); err != nil {
		return Payable{}, err
	}
	p, err := payableRead(ctx, tx, workspace, payableID, today)
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}
