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

type Debt struct {
	ID               int64           `json:"id"`
	Counterparty     string          `json:"counterparty"`
	CounterpartyName string          `json:"counterpartyName"`
	ClientID         *int64          `json:"clientId,omitempty"`
	SupplierID       *SupplierID     `json:"supplierId,omitempty"`
	Direction        string          `json:"direction"`
	PrincipalMinor   int64           `json:"principalMinor,string"`
	OutstandingMinor int64           `json:"outstandingMinor,string"`
	Currency         string          `json:"currency"`
	StartOn          string          `json:"startOn"`
	MovementID       *MovementID     `json:"movementId,omitempty"`
	Revision         int64           `json:"revision"`
	CreatedBy        identity.UserID `json:"createdBy"`
	CreatedAt        string          `json:"createdAt"`
}
type DebtInput struct {
	Counterparty                                                          string
	ClientID                                                              *int64
	SupplierID                                                            *SupplierID
	Direction, Principal, Currency, Locale, StartOn, Reason, OperationKey string
	MovementID                                                            *MovementID
}
type DebtRepayment struct {
	ID                int64                  `json:"id"`
	MovementID        MovementID             `json:"movementId"`
	AmountMinor       int64                  `json:"amountMinor,string"`
	EffectiveOn       string                 `json:"effectiveOn"`
	Reversed          bool                   `json:"reversed"`
	CreatedBy         identity.UserID        `json:"createdBy"`
	CreatedAt         string                 `json:"createdAt"`
	AllocationHistory []DebtAllocationChange `json:"allocationHistory"`
}
type DebtRepaymentInput struct {
	MovementID                   MovementID
	Amount, Locale, OperationKey string
	ExpectedRevision             int64
	Allocations                  []DebtAllocationInput
}

const debtFields = `d.id,d.counterparty,d.client_id,d.supplier_id,d.direction,d.principal_minor,d.currency,d.start_on,d.loan_movement_id,d.revision,d.created_by,d.created_at`

func scanDebt(row interface{ Scan(...any) error }) (Debt, error) {
	var d Debt
	var client, supplier, movement sql.NullInt64
	err := row.Scan(&d.ID, &d.Counterparty, &client, &supplier, &d.Direction, &d.PrincipalMinor, &d.Currency, &d.StartOn, &movement, &d.Revision, &d.CreatedBy, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d, identity.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	if client.Valid {
		d.ClientID = &client.Int64
	}
	if supplier.Valid {
		v := SupplierID(supplier.Int64)
		d.SupplierID = &v
	}
	if movement.Valid {
		v := MovementID(movement.Int64)
		d.MovementID = &v
	}
	return d, nil
}
func (s *Service) debtVisible(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, d Debt) (bool, error) {
	if d.ClientID != nil {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
		if errors.Is(err, identity.ErrForbidden) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		var creator sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT created_by_user_id FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, *d.ClientID).Scan(&creator)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
			return false, nil
		}
	}
	if d.SupplierID != nil {
		if err := s.authorize(ctx, tx, actor, workspace, "suppliers:read"); errors.Is(err, identity.ErrForbidden) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM suppliers WHERE workspace_id=$1 AND id=$2)`, workspace, *d.SupplierID).Scan(&exists); err != nil {
			return false, err
		}
		if !exists {
			return false, nil
		}
	}
	return true, nil
}
func debtCounterpartyName(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, d *Debt) error {
	d.CounterpartyName = d.Counterparty
	if d.ClientID != nil {
		return tx.QueryRowContext(ctx, `SELECT display_name FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, *d.ClientID).Scan(&d.CounterpartyName)
	}
	if d.SupplierID != nil {
		return tx.QueryRowContext(ctx, `SELECT name FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, *d.SupplierID).Scan(&d.CounterpartyName)
	}
	return nil
}
func (s *Service) authorizeMovementDebts(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, movement MovementID) error {
	rows, err := tx.QueryContext(ctx, `SELECT `+debtFields+` FROM finance_debts d WHERE d.workspace_id=$1 AND (d.loan_movement_id=$2 OR EXISTS (SELECT 1 FROM finance_debt_repayments r WHERE r.workspace_id=d.workspace_id AND r.debt_id=d.id AND r.movement_id=$2))`, workspace, movement)
	if err != nil {
		return err
	}
	var debts []Debt
	for rows.Next() {
		d, err := scanDebt(rows)
		if err != nil {
			rows.Close()
			return err
		}
		debts = append(debts, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, d := range debts {
		visible, err := s.debtVisible(ctx, tx, actor, workspace, d)
		if err != nil {
			return err
		}
		if !visible {
			return identity.ErrForbidden
		}
	}
	return nil
}
func (s *Service) loadDebt(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64) (Debt, error) {
	d, err := scanDebt(tx.QueryRowContext(ctx, `SELECT `+debtFields+` FROM finance_debts d WHERE d.workspace_id=$1 AND d.id=$2`, workspace, id))
	if err != nil {
		return d, err
	}
	visible, err := s.debtVisible(ctx, tx, actor, workspace, d)
	if err != nil {
		return d, err
	}
	if !visible {
		return Debt{}, identity.ErrNotFound
	}
	if err := debtCounterpartyName(ctx, tx, workspace, &d); err != nil {
		return Debt{}, err
	}
	return d, nil
}
func debtOutstanding(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, d *Debt) error {
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return err
	}
	return debtOutstandingOn(ctx, tx, workspace, d, today)
}

func debtOutstandingOn(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, d *Debt, cutoff string) error {
	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(r.amount_minor),0) FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.effective_on<=$3 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id AND x.effective_on<=$3)`, workspace, d.ID, cutoff).Scan(&paid); err != nil {
		return err
	}
	d.OutstandingMinor = d.PrincipalMinor - paid
	return nil
}
func (s *Service) CreateDebt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input DebtInput) (Debt, error) {
	input.Counterparty = strings.TrimSpace(input.Counterparty)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	amount, err := transactions.ParseAmount(input.Principal, input.Currency, input.Locale)
	choices := 0
	if input.Counterparty != "" {
		choices++
	}
	if input.ClientID != nil && *input.ClientID > 0 {
		choices++
	}
	if input.SupplierID != nil && *input.SupplierID > 0 {
		choices++
	}
	if err != nil || amount <= 0 || choices != 1 || input.ClientID != nil && *input.ClientID <= 0 || input.SupplierID != nil && *input.SupplierID <= 0 || (input.Direction != "owe" && input.Direction != "owed") || !validReceivableDate(input.StartOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Counterparty, 200) || !validText(input.Reason, 1000) || input.MovementID != nil && *input.MovementID <= 0 {
		return Debt{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		d, err := s.createDebt(ctx, actor, workspace, input, amount)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return d, err
		}
		if err := ctx.Err(); err != nil {
			return Debt{}, err
		}
	}
}
func (s *Service) createDebt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input DebtInput, amount int64) (Debt, error) {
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
	candidate := Debt{ClientID: input.ClientID, SupplierID: input.SupplierID}
	visible, err := s.debtVisible(ctx, tx, actor, workspace, candidate)
	if err != nil {
		return Debt{}, err
	}
	if !visible {
		return Debt{}, ErrInvalidInput
	}
	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM finance_debts WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingID)
	if err == nil {
		d, err := s.loadDebt(ctx, tx, actor, workspace, existingID)
		if err != nil {
			return Debt{}, err
		}
		if err := s.requireDebtMovements(ctx, tx, actor, workspace, d.ID); err != nil {
			return Debt{}, err
		}
		var reason string
		if err := tx.QueryRowContext(ctx, `SELECT reason FROM finance_debts WHERE workspace_id=$1 AND id=$2`, workspace, d.ID).Scan(&reason); err != nil {
			return Debt{}, err
		}
		if d.CreatedBy != actor.UserID || d.Counterparty != input.Counterparty || !sameNullable(d.ClientID, input.ClientID) || !sameSupplier(d.SupplierID, input.SupplierID) || d.Direction != input.Direction || d.PrincipalMinor != amount || d.Currency != input.Currency || d.StartOn != input.StartOn || !sameMovement(d.MovementID, input.MovementID) || reason != input.Reason {
			return Debt{}, ErrConflict
		}
		d.Revision = 1
		d.OutstandingMinor = d.PrincipalMinor
		if err := tx.Commit(); err != nil {
			return Debt{}, err
		}
		return d, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Debt{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Debt{}, err
	}
	if input.StartOn < today && input.Reason == "" {
		return Debt{}, ErrInvalidInput
	}
	if err := enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Debt{}, err
	}
	if input.MovementID != nil {
		if err := s.checkDebtMovement(ctx, tx, actor, workspace, *input.MovementID, input.Currency, input.StartOn, input.Direction, true, amount); err != nil {
			return Debt{}, err
		}
	}
	now := time.Now().UTC()
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_debts(workspace_id,client_id,supplier_id,counterparty,direction,principal_minor,currency,start_on,loan_movement_id,operation_key,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, workspace, input.ClientID, input.SupplierID, input.Counterparty, input.Direction, amount, input.Currency, input.StartOn, input.MovementID, input.OperationKey, input.Reason, actor.UserID, now.Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		return Debt{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.debt.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_debt", TargetKey: id, Action: "finance.debt.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Debt{}, err
	}
	d, err := s.loadDebt(ctx, tx, actor, workspace, id)
	if err != nil {
		return Debt{}, err
	}
	d.OutstandingMinor = d.PrincipalMinor
	if err := tx.Commit(); err != nil {
		return Debt{}, err
	}
	return d, nil
}
func sameSupplier(a, b *SupplierID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func sameMovement(a, b *MovementID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (s *Service) checkDebtMovement(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, movement MovementID, code, start, direction string, loan bool, amount int64) error {
	var account AccountID
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM finance_account_movements WHERE workspace_id=$1 AND id=$2`, workspace, movement).Scan(&account); errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidInput
	} else if err != nil {
		return err
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, account).Scan(&locked); err != nil {
		return err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(account)); err != nil {
		return err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(account)); err != nil {
		return err
	}
	if err := s.authorizeMovementDebts(ctx, tx, actor, workspace, movement); err != nil {
		return err
	}
	var signed int64
	var currency, date string
	var corrected bool
	err := tx.QueryRowContext(ctx, `SELECT m.amount_minor,a.currency,m.effective_on,EXISTS(SELECT 1 FROM finance_principal_movements c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id) FROM finance_account_movements m JOIN finance_accounts a ON a.workspace_id=m.workspace_id AND a.id=m.account_id JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id WHERE m.workspace_id=$1 AND m.id=$2 AND m.source_type='principal'`, workspace, movement).Scan(&signed, &currency, &date, &corrected)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidInput
	}
	if err != nil {
		return err
	}
	incoming := (direction == "owe" && loan) || (direction == "owed" && !loan)
	if corrected || currency != code || date < start || (loan && date != start) || incoming && signed <= 0 || !incoming && signed >= 0 {
		return ErrInvalidInput
	}
	if signed == -1<<63 {
		return ErrInvalidInput
	}
	if signed < 0 {
		signed = -signed
	}
	var used int64
	var loanUsed bool
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT SUM(r.amount_minor) FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.movement_id=$2 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id)),0),EXISTS(SELECT 1 FROM finance_debts WHERE workspace_id=$1 AND loan_movement_id=$2)`, workspace, movement).Scan(&used, &loanUsed); err != nil {
		return err
	}
	if loanUsed || loan && (used != 0 || amount != signed) || used > signed {
		return ErrConflict
	}
	if !loan && amount > signed-used {
		if used == 0 {
			return ErrInvalidInput
		}
		return ErrConflict
	}
	return nil
}

type AvailablePrincipal struct {
	ID          MovementID
	AccountID   AccountID
	Currency    string
	EffectiveOn string
	AmountMinor int64
}

func (s *Service) ListAvailablePrincipal(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, loan bool) ([]AvailablePrincipal, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:create"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return nil, err
		}
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return nil, err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, 0); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.account_id, a.currency, m.effective_on, m.amount_minor,
		COALESCE((SELECT SUM(r.amount_minor) FROM finance_debt_repayments r
			WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id AND NOT EXISTS
			(SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id)),0)
		FROM finance_account_movements m
		JOIN finance_accounts a ON a.workspace_id=m.workspace_id AND a.id=m.account_id
		JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id
		WHERE m.workspace_id=$1 AND m.source_type='principal'
		AND NOT EXISTS (SELECT 1 FROM finance_principal_movements c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id)
		AND NOT EXISTS (SELECT 1 FROM finance_debts d WHERE d.workspace_id=m.workspace_id AND d.loan_movement_id=m.id)
		ORDER BY m.effective_on DESC, m.id DESC`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []AvailablePrincipal
	for rows.Next() {
		var item AvailablePrincipal
		var used int64
		if err := rows.Scan(&item.ID, &item.AccountID, &item.Currency, &item.EffectiveOn, &item.AmountMinor, &used); err != nil {
			return nil, err
		}
		if loan && used != 0 || item.AmountMinor == -1<<63 || used < 0 || (item.AmountMinor >= -used && item.AmountMinor <= used) {
			continue
		}
		if item.AmountMinor < 0 {
			item.AmountMinor += used
		} else {
			item.AmountMinor -= used
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

func (s *Service) ListDebts(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]Debt, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+debtFields+` FROM finance_debts d WHERE d.workspace_id=$1 ORDER BY d.id DESC`, workspace)
	if err != nil {
		return nil, err
	}
	var all []Debt
	for rows.Next() {
		d, err := scanDebt(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	result := []Debt{}
	for _, d := range all {
		visible, err := s.debtVisible(ctx, tx, actor, workspace, d)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}
		if err := s.requireDebtMovements(ctx, tx, actor, workspace, d.ID); err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				continue
			}
			return nil, err
		}
		if err := debtOutstanding(ctx, tx, workspace, &d); err != nil {
			return nil, err
		}
		if err := debtCounterpartyName(ctx, tx, workspace, &d); err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Service) requireDebtMovements(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64) error {
	var missing bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT loan_movement_id AS movement_id FROM finance_debts WHERE workspace_id=$1 AND id=$2 AND loan_movement_id IS NOT NULL UNION ALL SELECT movement_id FROM finance_debt_repayments WHERE workspace_id=$1 AND debt_id=$2) refs WHERE NOT EXISTS (SELECT 1 FROM finance_account_movements m WHERE m.workspace_id=$1 AND m.id=refs.movement_id AND m.source_type='principal'))`, workspace, id).Scan(&missing); err != nil {
		return err
	}
	if missing {
		return identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT m.account_id FROM finance_account_movements m WHERE m.workspace_id=$1 AND (m.id=(SELECT loan_movement_id FROM finance_debts WHERE workspace_id=$1 AND id=$2) OR EXISTS(SELECT 1 FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.movement_id=m.id))`, workspace, id)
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
func (s *Service) GetDebt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (Debt, []DebtRepayment, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Debt{}, nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Debt{}, nil, err
	}
	d, err := s.loadDebt(ctx, tx, actor, workspace, id)
	if err != nil {
		return Debt{}, nil, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, id); err != nil {
		return Debt{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id,r.movement_id,r.amount_minor,r.effective_on,EXISTS(SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id),r.created_by,r.created_at FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 ORDER BY r.effective_on,r.id`, workspace, id)
	if err != nil {
		return Debt{}, nil, err
	}
	result := []DebtRepayment{}
	for rows.Next() {
		var r DebtRepayment
		if err := rows.Scan(&r.ID, &r.MovementID, &r.AmountMinor, &r.EffectiveOn, &r.Reversed, &r.CreatedBy, &r.CreatedAt); err != nil {
			rows.Close()
			return Debt{}, nil, err
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Debt{}, nil, err
	}
	if err := rows.Close(); err != nil {
		return Debt{}, nil, err
	}
	for i := range result {
		result[i].AllocationHistory, err = debtAllocationHistory(ctx, tx, workspace, result[i].ID)
		if err != nil {
			return Debt{}, nil, err
		}
	}
	if err := debtOutstanding(ctx, tx, workspace, &d); err != nil {
		return Debt{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Debt{}, nil, err
	}
	return d, result, nil
}
func (s *Service) RepayDebt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input DebtRepaymentInput) (Debt, error) {
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if id <= 0 || input.MovementID <= 0 || input.ExpectedRevision < 1 || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return Debt{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		d, err := s.repayDebt(ctx, actor, workspace, id, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return d, err
		}
		if err := ctx.Err(); err != nil {
			return Debt{}, err
		}
	}
}
func (s *Service) repayDebt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input DebtRepaymentInput) (Debt, error) {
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
	d, err := s.loadDebt(ctx, tx, actor, workspace, id)
	if err != nil {
		return Debt{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, d.Currency, input.Locale)
	if err != nil || amount <= 0 {
		return Debt{}, ErrInvalidInput
	}
	allocations, err := parseDebtAllocations(input.Allocations, d.Currency, input.Locale, amount)
	if err != nil {
		return Debt{}, err
	}
	encoded, err := json.Marshal(struct {
		Debt        int64
		Movement    MovementID
		Amount      int64
		Revision    int64
		Allocations []DebtAllocation `json:",omitempty"`
	}{id, input.MovementID, amount, input.ExpectedRevision, allocations})
	if err != nil {
		return Debt{}, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var account AccountID
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM finance_account_movements WHERE workspace_id=$1 AND id=$2`, workspace, input.MovementID).Scan(&account); errors.Is(err, sql.ErrNoRows) {
		return Debt{}, ErrInvalidInput
	} else if err != nil {
		return Debt{}, err
	}
	var accountRevision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, account).Scan(&accountRevision); err != nil {
		return Debt{}, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(account)); err != nil {
		return Debt{}, err
	}
	if err := s.authorizeMovementDebts(ctx, tx, actor, workspace, input.MovementID); err != nil {
		return Debt{}, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, id); err != nil {
		return Debt{}, err
	}
	var existingHash string
	var creator identity.UserID
	var existingDebt, resultRevision, resultOutstanding int64
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by,debt_id,result_revision,result_outstanding_minor FROM finance_debt_repayments WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &creator, &existingDebt, &resultRevision, &resultOutstanding)
	if err == nil {
		if existingHash != hash || creator != actor.UserID || existingDebt != id {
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
	if err := s.checkDebtMovement(ctx, tx, actor, workspace, input.MovementID, d.Currency, d.StartOn, d.Direction, false, amount); err != nil {
		return Debt{}, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_debts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, id).Scan(&revision); err != nil {
		return Debt{}, err
	}
	if revision != input.ExpectedRevision {
		return Debt{}, ErrConflict
	}
	var effective string
	if err := tx.QueryRowContext(ctx, `SELECT effective_on FROM finance_account_movements WHERE workspace_id=$1 AND id=$2`, workspace, input.MovementID).Scan(&effective); err != nil {
		return Debt{}, err
	}
	if err := validateDebtAllocations(ctx, tx, workspace, id, 0, effective, allocations); err != nil {
		return Debt{}, err
	}
	if err := validateDebtRepaymentTimeline(ctx, tx, workspace, d, effective, amount); err != nil {
		return Debt{}, err
	}
	now := s.currentTime()
	today, err := workspaceDate(ctx, tx, workspace, now)
	if err != nil {
		return Debt{}, err
	}
	if err := debtOutstandingOn(ctx, tx, workspace, &d, today); err != nil {
		return Debt{}, err
	}
	if effective <= today {
		d.OutstandingMinor -= amount
	}
	var repaymentID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_debt_repayments(workspace_id,debt_id,movement_id,amount_minor,effective_on,operation_key,request_hash,result_revision,result_outstanding_minor,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, id, input.MovementID, amount, effective, input.OperationKey, hash, revision+1, d.OutstandingMinor, actor.UserID, now.Format(time.RFC3339Nano)).Scan(&repaymentID)
	if err != nil {
		return Debt{}, err
	}
	if len(allocations) != 0 {
		if err := insertDebtAllocations(ctx, tx, workspace, id, repaymentID, input.OperationKey, hash, "", revision+1, d.OutstandingMinor, actor, allocations, now); err != nil {
			return Debt{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_debts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
		return Debt{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.debt.repaid", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_debt", TargetKey: id, Action: "finance.debt.repay", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Debt{}, err
	}
	d.Revision = revision + 1
	if err := tx.Commit(); err != nil {
		return Debt{}, err
	}
	return d, nil
}
