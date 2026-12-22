package finance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type DebtInstallment struct {
	ID             int64  `json:"id"`
	DebtID         int64  `json:"debtId"`
	DueOn          string `json:"dueOn"`
	PrincipalMinor int64  `json:"principalMinor,string"`
	PaidMinor      int64  `json:"paidMinor,string"`
	Status         string `json:"status"`
	Revision       int64  `json:"revision"`
}

type DebtInstallmentInput struct {
	DueOn, Principal, Locale, OperationKey string
	ExpectedRevision                       int64
}

type DebtAllocationInput struct {
	InstallmentID int64  `json:"installmentId"`
	Amount        string `json:"amount"`
}

type DebtAllocation struct {
	InstallmentID int64 `json:"installmentId"`
	AmountMinor   int64 `json:"amountMinor,string"`
}

type DebtAllocationChange struct {
	ID          int64            `json:"id"`
	Reason      string           `json:"reason"`
	CreatedBy   identity.UserID  `json:"createdBy"`
	CreatedAt   string           `json:"createdAt"`
	Allocations []DebtAllocation `json:"allocations"`
}

type DebtAllocationCorrectionInput struct {
	Allocations                  []DebtAllocationInput
	Locale, Reason, OperationKey string
	ExpectedRevision             int64
}

func debtOperationHash(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func maxInstallmentPaid(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, installment, excludeRepayment int64, effective string, amount int64) (int64, error) {
	var maximum int64
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(running),0) FROM (SELECT effective_on,SUM(delta) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM (SELECT effective_on,SUM(delta) AS delta FROM (SELECT r.effective_on,a.amount_minor AS delta FROM finance_debt_installment_allocations a JOIN finance_debt_allocation_changes c ON c.workspace_id=a.workspace_id AND c.id=a.change_id JOIN finance_debt_repayments r ON r.workspace_id=c.workspace_id AND r.id=c.repayment_id WHERE a.workspace_id=$1 AND a.installment_id=$2 AND r.id<>$3 AND c.id=(SELECT MAX(c2.id) FROM finance_debt_allocation_changes c2 WHERE c2.workspace_id=c.workspace_id AND c2.repayment_id=c.repayment_id) UNION ALL SELECT x.effective_on,-a.amount_minor FROM finance_debt_installment_allocations a JOIN finance_debt_allocation_changes c ON c.workspace_id=a.workspace_id AND c.id=a.change_id JOIN finance_debt_repayments r ON r.workspace_id=c.workspace_id AND r.id=c.repayment_id JOIN finance_debt_repayment_reversals x ON x.workspace_id=r.workspace_id AND x.repayment_id=r.id WHERE a.workspace_id=$1 AND a.installment_id=$2 AND r.id<>$3 AND c.id=(SELECT MAX(c2.id) FROM finance_debt_allocation_changes c2 WHERE c2.workspace_id=c.workspace_id AND c2.repayment_id=c.repayment_id) UNION ALL SELECT $4,$5) changes GROUP BY effective_on) daily) balances WHERE effective_on >= $4`, workspace, installment, excludeRepayment, effective, amount).Scan(&maximum)
	return maximum, err
}

func activeInstallmentPaid(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, installment int64, asOf string, excludeRepayment int64) (int64, error) {
	var paid int64
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(a.amount_minor),0) FROM finance_debt_installment_allocations a JOIN finance_debt_allocation_changes c ON c.workspace_id=a.workspace_id AND c.id=a.change_id JOIN finance_debt_repayments r ON r.workspace_id=c.workspace_id AND r.id=c.repayment_id WHERE a.workspace_id=$1 AND a.installment_id=$2 AND r.id<>$3 AND r.effective_on<=$4 AND c.id=(SELECT MAX(c2.id) FROM finance_debt_allocation_changes c2 WHERE c2.workspace_id=c.workspace_id AND c2.repayment_id=c.repayment_id) AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id AND x.effective_on<=$4)`, workspace, installment, excludeRepayment, asOf).Scan(&paid)
	return paid, err
}

func installmentStatus(item *DebtInstallment, today string) {
	switch {
	case item.PaidMinor >= item.PrincipalMinor:
		item.Status = "paid"
	case item.DueOn < today:
		item.Status = "overdue"
	case item.PaidMinor > 0:
		item.Status = "partial"
	default:
		item.Status = "planned"
	}
}

func (s *Service) ListDebtInstallments(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, debtID int64) ([]DebtInstallment, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	if _, err := s.loadDebt(ctx, tx, actor, workspace, debtID); err != nil {
		return nil, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, debtID); err != nil {
		return nil, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,debt_id,due_on,principal_minor,revision FROM finance_debt_installments WHERE workspace_id=$1 AND debt_id=$2 ORDER BY due_on,id`, workspace, debtID)
	if err != nil {
		return nil, err
	}
	items := []DebtInstallment{}
	for rows.Next() {
		var item DebtInstallment
		if err := rows.Scan(&item.ID, &item.DebtID, &item.DueOn, &item.PrincipalMinor, &item.Revision); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].PaidMinor, err = activeInstallmentPaid(ctx, tx, workspace, items[i].ID, today, 0)
		if err != nil {
			return nil, err
		}
		installmentStatus(&items[i], today)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) SaveDebtInstallment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, debtID, installmentID int64, input DebtInstallmentInput) (DebtInstallment, error) {
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if debtID <= 0 || installmentID < 0 || input.ExpectedRevision < 1 || !validReceivableDate(input.DueOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return DebtInstallment{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		item, err := s.saveDebtInstallment(ctx, actor, workspace, debtID, installmentID, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return item, err
		}
		if err := ctx.Err(); err != nil {
			return DebtInstallment{}, err
		}
	}
}

func (s *Service) saveDebtInstallment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, debtID, installmentID int64, input DebtInstallmentInput) (DebtInstallment, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return DebtInstallment{}, err
	}
	defer tx.Rollback()
	for _, p := range []identity.Permission{"finance_accounts:create", "finance_accounts:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return DebtInstallment{}, err
		}
	}
	d, err := s.loadDebt(ctx, tx, actor, workspace, debtID)
	if err != nil {
		return DebtInstallment{}, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, debtID); err != nil {
		return DebtInstallment{}, err
	}
	amount, err := transactions.ParseAmount(input.Principal, d.Currency, input.Locale)
	if err != nil || amount <= 0 || input.DueOn < d.StartOn {
		return DebtInstallment{}, ErrInvalidInput
	}
	hash, err := debtOperationHash(struct {
		Debt, Installment, Amount, Revision int64
		DueOn                               string
	}{debtID, installmentID, amount, input.ExpectedRevision, input.DueOn})
	if err != nil {
		return DebtInstallment{}, err
	}
	var existingHash string
	var creator identity.UserID
	var existingDebt, existingID, resultRevision, priorAmount int64
	var priorDue string
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by,debt_id,installment_id,result_revision,due_on,principal_minor FROM finance_debt_installment_changes WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &creator, &existingDebt, &existingID, &resultRevision, &priorDue, &priorAmount)
	if err == nil {
		if existingHash != hash || creator != actor.UserID || existingDebt != debtID {
			return DebtInstallment{}, ErrConflict
		}
		item := DebtInstallment{ID: existingID, DebtID: debtID, DueOn: priorDue, PrincipalMinor: priorAmount, Revision: resultRevision}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return DebtInstallment{}, err
		}
		item.PaidMinor, err = activeInstallmentPaid(ctx, tx, workspace, item.ID, today, 0)
		if err != nil {
			return DebtInstallment{}, err
		}
		installmentStatus(&item, today)
		if err := tx.Commit(); err != nil {
			return DebtInstallment{}, err
		}
		return item, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return DebtInstallment{}, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_debts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, debtID).Scan(&revision); err != nil {
		return DebtInstallment{}, err
	}
	if revision != input.ExpectedRevision {
		return DebtInstallment{}, ErrConflict
	}
	if installmentID != 0 {
		var old int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM finance_debt_installments WHERE workspace_id=$1 AND debt_id=$2 AND id=$3`, workspace, debtID, installmentID).Scan(&old); errors.Is(err, sql.ErrNoRows) {
			return DebtInstallment{}, identity.ErrNotFound
		} else if err != nil {
			return DebtInstallment{}, err
		}
		paid, err := maxInstallmentPaid(ctx, tx, workspace, installmentID, 0, "0001-01-01", 0)
		if err != nil {
			return DebtInstallment{}, err
		}
		if amount < paid {
			return DebtInstallment{}, ErrConflict
		}
		if _, err := tx.ExecContext(ctx, `UPDATE finance_debt_installments SET due_on=$1,principal_minor=$2,revision=$3 WHERE workspace_id=$4 AND id=$5`, input.DueOn, amount, revision+1, workspace, installmentID); err != nil {
			return DebtInstallment{}, err
		}
	} else if err := tx.QueryRowContext(ctx, `INSERT INTO finance_debt_installments(workspace_id,debt_id,due_on,principal_minor,revision) VALUES($1,$2,$3,$4,$5) RETURNING id`, workspace, debtID, input.DueOn, amount, revision+1).Scan(&installmentID); err != nil {
		return DebtInstallment{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO finance_debt_installment_changes(workspace_id,debt_id,installment_id,due_on,principal_minor,operation_key,request_hash,result_revision,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, workspace, debtID, installmentID, input.DueOn, amount, input.OperationKey, hash, revision+1, actor.UserID, now.Format(time.RFC3339Nano)); err != nil {
		return DebtInstallment{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_debts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, debtID); err != nil {
		return DebtInstallment{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.debt.installment_saved", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_debt", TargetKey: debtID, Action: "finance.debt.installment.save", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return DebtInstallment{}, err
	}
	item := DebtInstallment{ID: installmentID, DebtID: debtID, DueOn: input.DueOn, PrincipalMinor: amount, Revision: revision + 1}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return DebtInstallment{}, err
	}
	item.PaidMinor, err = activeInstallmentPaid(ctx, tx, workspace, item.ID, today, 0)
	if err != nil {
		return DebtInstallment{}, err
	}
	installmentStatus(&item, today)
	if err := tx.Commit(); err != nil {
		return DebtInstallment{}, err
	}
	return item, nil
}

func parseDebtAllocations(inputs []DebtAllocationInput, currency, locale string, maximum int64) ([]DebtAllocation, error) {
	result := make([]DebtAllocation, 0, len(inputs))
	seen := make(map[int64]bool, len(inputs))
	var total int64
	for _, input := range inputs {
		amount, err := transactions.ParseAmount(input.Amount, currency, locale)
		if err != nil || amount <= 0 || input.InstallmentID <= 0 || seen[input.InstallmentID] || amount > maximum-total {
			return nil, ErrInvalidInput
		}
		seen[input.InstallmentID] = true
		total += amount
		result = append(result, DebtAllocation{InstallmentID: input.InstallmentID, AmountMinor: amount})
	}
	return result, nil
}

func validateDebtAllocations(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, debtID, repaymentID int64, effective string, allocations []DebtAllocation) error {
	for _, allocation := range allocations {
		var principal int64
		err := tx.QueryRowContext(ctx, `SELECT principal_minor FROM finance_debt_installments WHERE workspace_id=$1 AND debt_id=$2 AND id=$3`, workspace, debtID, allocation.InstallmentID).Scan(&principal)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidInput
		}
		if err != nil {
			return err
		}
		paid, err := maxInstallmentPaid(ctx, tx, workspace, allocation.InstallmentID, repaymentID, effective, allocation.AmountMinor)
		if err != nil {
			return err
		}
		if paid > principal {
			return ErrConflict
		}
	}
	return nil
}

func insertDebtAllocations(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, debtID, repaymentID int64, operationKey, hash, reason string, revision, outstanding int64, actor identity.Principal, allocations []DebtAllocation, now time.Time) error {
	var changeID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_debt_allocation_changes(workspace_id,debt_id,repayment_id,operation_key,request_hash,result_revision,result_outstanding_minor,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, workspace, debtID, repaymentID, operationKey, hash, revision, outstanding, reason, actor.UserID, now.Format(time.RFC3339Nano)).Scan(&changeID); err != nil {
		return err
	}
	for _, allocation := range allocations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO finance_debt_installment_allocations(workspace_id,change_id,installment_id,amount_minor) VALUES($1,$2,$3,$4)`, workspace, changeID, allocation.InstallmentID, allocation.AmountMinor); err != nil {
			return err
		}
	}
	return nil
}

func debtAllocationHistory(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, repayment int64) ([]DebtAllocationChange, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,reason,created_by,created_at FROM finance_debt_allocation_changes WHERE workspace_id=$1 AND repayment_id=$2 ORDER BY id`, workspace, repayment)
	if err != nil {
		return nil, err
	}
	changes := []DebtAllocationChange{}
	for rows.Next() {
		var c DebtAllocationChange
		if err := rows.Scan(&c.ID, &c.Reason, &c.CreatedBy, &c.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		c.Allocations = []DebtAllocation{}
		changes = append(changes, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range changes {
		rows, err := tx.QueryContext(ctx, `SELECT installment_id,amount_minor FROM finance_debt_installment_allocations WHERE workspace_id=$1 AND change_id=$2 ORDER BY installment_id`, workspace, changes[i].ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a DebtAllocation
			if err := rows.Scan(&a.InstallmentID, &a.AmountMinor); err != nil {
				rows.Close()
				return nil, err
			}
			changes[i].Allocations = append(changes[i].Allocations, a)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

func (s *Service) CorrectDebtAllocations(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, debtID, repaymentID int64, input DebtAllocationCorrectionInput) (Debt, error) {
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	if debtID <= 0 || repaymentID <= 0 || input.ExpectedRevision < 1 || input.OperationKey == "" || !validText(input.OperationKey, 200) || input.Reason == "" || !validText(input.Reason, 1000) {
		return Debt{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		d, err := s.correctDebtAllocations(ctx, actor, workspace, debtID, repaymentID, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return d, err
		}
		if err := ctx.Err(); err != nil {
			return Debt{}, err
		}
	}
}

func (s *Service) correctDebtAllocations(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, debtID, repaymentID int64, input DebtAllocationCorrectionInput) (Debt, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Debt{}, err
	}
	defer tx.Rollback()
	for _, p := range []identity.Permission{"finance_accounts:create", "finance_accounts:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return Debt{}, err
		}
	}
	d, err := s.loadDebt(ctx, tx, actor, workspace, debtID)
	if err != nil {
		return Debt{}, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, debtID); err != nil {
		return Debt{}, err
	}
	var maximum int64
	var reversed bool
	var effective string
	err = tx.QueryRowContext(ctx, `SELECT r.amount_minor,EXISTS(SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id),r.effective_on FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.id=$3`, workspace, debtID, repaymentID).Scan(&maximum, &reversed, &effective)
	if errors.Is(err, sql.ErrNoRows) {
		return Debt{}, identity.ErrNotFound
	}
	if err != nil {
		return Debt{}, err
	}
	allocations, err := parseDebtAllocations(input.Allocations, d.Currency, input.Locale, maximum)
	if err != nil {
		return Debt{}, err
	}
	hash, err := debtOperationHash(struct {
		Debt, Repayment, Revision int64
		Reason                    string
		Allocations               []DebtAllocation
	}{debtID, repaymentID, input.ExpectedRevision, input.Reason, allocations})
	if err != nil {
		return Debt{}, err
	}
	var existingHash string
	var creator identity.UserID
	var existingDebt, existingRepayment, resultRevision, resultOutstanding int64
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by,debt_id,repayment_id,result_revision,result_outstanding_minor FROM finance_debt_allocation_changes WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &creator, &existingDebt, &existingRepayment, &resultRevision, &resultOutstanding)
	if err == nil {
		if existingHash != hash || creator != actor.UserID || existingDebt != debtID || existingRepayment != repaymentID {
			return Debt{}, ErrConflict
		}
		d.Revision = resultRevision
		d.OutstandingMinor = resultOutstanding
		if err := tx.Commit(); err != nil {
			return Debt{}, err
		}
		return d, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Debt{}, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_debts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, debtID).Scan(&revision); err != nil {
		return Debt{}, err
	}
	if revision != input.ExpectedRevision || reversed {
		return Debt{}, ErrConflict
	}
	if err := validateDebtAllocations(ctx, tx, workspace, debtID, repaymentID, effective, allocations); err != nil {
		return Debt{}, err
	}
	if err := debtOutstanding(ctx, tx, workspace, &d); err != nil {
		return Debt{}, err
	}
	now := time.Now().UTC()
	if err := insertDebtAllocations(ctx, tx, workspace, debtID, repaymentID, input.OperationKey, hash, input.Reason, revision+1, d.OutstandingMinor, actor, allocations, now); err != nil {
		return Debt{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_debts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, debtID); err != nil {
		return Debt{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.debt.allocations_corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_debt", TargetKey: debtID, Action: "finance.debt.allocations.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Debt{}, err
	}
	d.Revision = revision + 1
	if err := tx.Commit(); err != nil {
		return Debt{}, err
	}
	return d, nil
}
