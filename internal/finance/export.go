package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type accountRevision struct {
	AccountID AccountID       `json:"accountId"`
	Revision  int64           `json:"revision"`
	Name      string          `json:"name"`
	Archived  bool            `json:"archived"`
	CreatedBy identity.UserID `json:"createdBy"`
	CreatedAt string          `json:"createdAt"`
}

type directExport struct {
	ID              int64                `json:"id"`
	AccountID       AccountID            `json:"accountId"`
	TransactionID   transactions.EntryID `json:"transactionId"`
	MovementID      MovementID           `json:"movementId"`
	Counterparty    string               `json:"counterparty"`
	ReceiptCategory string               `json:"receiptCategory"`
	Reference       string               `json:"reference"`
	CorrectionOf    *int64               `json:"correctionOf,omitempty"`
	Reason          string               `json:"reason"`
	CreatedBy       identity.UserID      `json:"createdBy"`
	CreatedAt       string               `json:"createdAt"`
}

func (s *Service) exportAccounts(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); errors.Is(err, identity.ErrForbidden) {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	for _, permission := range []identity.Permission{"currencies:read", "members:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return nil, 0, err
		}
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return nil, 0, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, 0, err
	}
	type exportedAccount struct {
		Account
		BalanceMinor           *int64 `json:"balanceMinor,string,omitempty"`
		ReconciliationRequired bool   `json:"reconciliationRequired"`
	}
	type movementFields Movement
	type exportedMovement struct {
		movementFields
		AmountMinor            *int64 `json:"amountMinor,string,omitempty"`
		ReconciliationRequired bool   `json:"reconciliationRequired"`
	}
	accounts := []exportedAccount{}
	movements := []exportedMovement{}
	revisions := []accountRevision{}
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.name, a.currency, a.opening_amount_minor, a.opening_on, a.opening_reference, a.created_by, a.created_at, a.archived, a.revision FROM finance_accounts a WHERE a.workspace_id = $1 ORDER BY a.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value Account
		if err := rows.Scan(&value.ID, &value.Name, &value.Currency, &value.OpeningAmountMinor, &value.OpeningOn, &value.OpeningReference, &value.CreatedBy, &value.CreatedAt, &value.Archived, &value.Revision); err != nil {
			rows.Close()
			return nil, 0, err
		}
		accounts = append(accounts, exportedAccount{Account: value})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for i := range accounts {
		err := requireAccountStripeEvidence(ctx, tx, workspace, int64(accounts[i].ID))
		if err != nil && !errors.Is(err, ErrConflict) {
			return nil, 0, err
		}
		accounts[i].ReconciliationRequired = errors.Is(err, ErrConflict)
		if !accounts[i].ReconciliationRequired {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id = $1 AND account_id = $2 AND effective_on <= $3`, workspace, accounts[i].ID, today).Scan(&accounts[i].Account.BalanceMinor); err != nil {
				return nil, 0, err
			}
			accounts[i].BalanceMinor = &accounts[i].Account.BalanceMinor
		}
	}
	if len(accounts) >= limit {
		return nil, len(accounts), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, account_id, amount_minor, effective_on, source_type, source_id, created_by, created_at FROM finance_account_movements WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit-len(accounts))
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value Movement
		if err := rows.Scan(&value.ID, &value.AccountID, &value.AmountMinor, &value.EffectiveOn, &value.SourceType, &value.SourceID, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		movements = append(movements, exportedMovement{movementFields: movementFields(value)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for i := range movements {
		movement := &movements[i]
		if movement.SourceType == "provider_settlement" {
			rows, err := tx.QueryContext(ctx, `SELECT DISTINCT c.receivable_id FROM finance_provider_collections c JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE s.workspace_id=$1 AND s.movement_id=$2`, workspace, movement.ID)
			if err != nil {
				return nil, 0, err
			}
			var receivableIDs []ReceivableID
			for rows.Next() {
				var id ReceivableID
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return nil, 0, err
				}
				receivableIDs = append(receivableIDs, id)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if err := rows.Close(); err != nil {
				return nil, 0, err
			}
			for _, id := range receivableIDs {
				err := requireStripeCollectionEvidence(ctx, tx, workspace, id)
				if err != nil && !errors.Is(err, ErrConflict) {
					return nil, 0, err
				}
				movement.ReconciliationRequired = movement.ReconciliationRequired || errors.Is(err, ErrConflict)
			}
		}
		if movement.SourceType == "provider_refund" {
			var receivableID ReceivableID
			var settlementAccountID int64
			err := tx.QueryRowContext(ctx, `SELECT c.receivable_id,s.account_id FROM finance_provider_refunds f
				JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
				JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id
				WHERE f.workspace_id=$1 AND CAST(f.id AS TEXT)=$2 AND f.movement_id=$3 AND f.account_id=$4`,
				workspace, movement.SourceID, movement.ID, movement.AccountID).Scan(&receivableID, &settlementAccountID)
			if err != nil {
				return nil, 0, err
			}
			if _, err := s.providerReceivable(ctx, tx, actor, workspace, receivableID); err != nil {
				return nil, 0, err
			}
			if err := s.requireKnownSources(ctx, tx, actor, workspace, settlementAccountID); err != nil {
				return nil, 0, err
			}
			for _, err := range []error{
				requireStripeCollectionEvidence(ctx, tx, workspace, receivableID),
				requireAccountStripeEvidence(ctx, tx, workspace, settlementAccountID),
				requireAccountStripeEvidence(ctx, tx, workspace, int64(movement.AccountID)),
			} {
				if err != nil && !errors.Is(err, ErrConflict) {
					return nil, 0, err
				}
				movement.ReconciliationRequired = movement.ReconciliationRequired || errors.Is(err, ErrConflict)
			}
		}
		if !movement.ReconciliationRequired {
			movement.AmountMinor = &movement.movementFields.AmountMinor
		}
	}
	if len(accounts)+len(movements) >= limit {
		return nil, len(accounts) + len(movements), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT account_id, revision, name, archived, created_by, created_at FROM finance_account_revisions WHERE workspace_id = $1 ORDER BY account_id, revision LIMIT $2`, workspace, limit-len(accounts)-len(movements))
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value accountRevision
		if err := rows.Scan(&value.AccountID, &value.Revision, &value.Name, &value.Archived, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		revisions = append(revisions, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total := len(accounts) + len(movements) + len(revisions)
	if total >= limit {
		return nil, total, nil
	}
	var hasReceivables bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivables WHERE workspace_id = $1)`, workspace).Scan(&hasReceivables); err != nil {
		return nil, 0, err
	}
	receivables := []Receivable{}
	type exportedReceivableRevision struct {
		ReceivableID ReceivableID `json:"receivableId"`
		ReceivableRevision
	}
	history := []exportedReceivableRevision{}
	type collectionRevision struct {
		ReceivableID ReceivableID    `json:"receivableId"`
		Revision     int64           `json:"revision"`
		ExpectedOn   string          `json:"expectedOn"`
		CreatedBy    identity.UserID `json:"createdBy"`
		CreatedAt    string          `json:"createdAt"`
	}
	collections := []collectionRevision{}
	type receivableAdjustment struct {
		ReceivableID ReceivableID `json:"receivableId"`
		Revision     int64        `json:"revision"`
		Line         int          `json:"line"`
		AmountMinor  int64        `json:"amountMinor,string"`
		Currency     string       `json:"currency"`
	}
	adjustments := []receivableAdjustment{}
	reminderExportResult := map[string]any{}
	if hasReceivables {
		if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
			return nil, 0, err
		}
		scope, err := s.receivableScope(ctx, tx, actor, workspace)
		if err != nil {
			return nil, 0, err
		}
		rows, err = tx.QueryContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables r WHERE r.workspace_id = $1 AND `+receivableVisible+` ORDER BY id LIMIT $7`, append(scope, limit-total)...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			value, scanErr := receivableScan(rows, today)
			if scanErr != nil {
				rows.Close()
				return nil, 0, scanErr
			}
			receivables = append(receivables, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		for i := range receivables {
			if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &receivables[i]); err != nil {
				return nil, 0, err
			}
			if err := markReceivableReconciliation(ctx, tx, workspace, &receivables[i]); err != nil {
				return nil, 0, err
			}
		}
		total += len(receivables)
		if total >= limit {
			return nil, total, nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT receivable_id, revision, amount_minor, currency, issue_on, due_on, reason, canceled, created_by, created_at FROM finance_receivable_revisions h WHERE h.workspace_id = $1 AND EXISTS (SELECT 1 FROM finance_receivables r WHERE r.workspace_id=h.workspace_id AND r.id=h.receivable_id AND `+receivableVisible+`) ORDER BY receivable_id, revision LIMIT $7`, append(scope, limit-total)...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var value exportedReceivableRevision
			if err := rows.Scan(&value.ReceivableID, &value.Revision, &value.AmountMinor, &value.Currency, &value.IssueOn, &value.DueOn, &value.Reason, &value.Canceled, &value.CreatedBy, &value.CreatedAt); err != nil {
				rows.Close()
				return nil, 0, err
			}
			history = append(history, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		total += len(history)
		if total >= limit {
			return nil, total, nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT receivable_id, revision, expected_on, created_by, created_at FROM finance_receivable_collection_history h WHERE h.workspace_id = $1 AND EXISTS (SELECT 1 FROM finance_receivables r WHERE r.workspace_id=h.workspace_id AND r.id=h.receivable_id AND `+receivableVisible+`) ORDER BY receivable_id, revision LIMIT $7`, append(scope, limit-total)...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var value collectionRevision
			if err := rows.Scan(&value.ReceivableID, &value.Revision, &value.ExpectedOn, &value.CreatedBy, &value.CreatedAt); err != nil {
				rows.Close()
				return nil, 0, err
			}
			collections = append(collections, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		total += len(collections)
		if total >= limit {
			return nil, total, nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT receivable_id, revision, line, amount_minor, currency FROM finance_receivable_adjustments a WHERE a.workspace_id = $1 AND EXISTS (SELECT 1 FROM finance_receivables r WHERE r.workspace_id=a.workspace_id AND r.id=a.receivable_id AND `+receivableVisible+`) ORDER BY receivable_id, revision, line LIMIT $7`, append(scope, limit-total)...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var value receivableAdjustment
			if err := rows.Scan(&value.ReceivableID, &value.Revision, &value.Line, &value.AmountMinor, &value.Currency); err != nil {
				rows.Close()
				return nil, 0, err
			}
			adjustments = append(adjustments, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		total += len(adjustments)
		if total >= limit {
			return nil, total, nil
		}
		type reminderExport struct {
			ReceivableID       ReceivableID `json:"receivableId"`
			ClientID           int64        `json:"clientId"`
			DueOn              string       `json:"dueOn"`
			ScheduledFor       string       `json:"scheduledFor"`
			Status             string       `json:"status"`
			Reason             string       `json:"reason"`
			AttemptCount       int          `json:"attemptCount"`
			LastAttemptAt      *string      `json:"lastAttemptAt,omitempty"`
			CompletedAt        *string      `json:"completedAt,omitempty"`
			ReconciledAt       *string      `json:"reconciledAt,omitempty"`
			ReconciliationNote string       `json:"reconciliationNote,omitempty"`
			CreatedAt          string       `json:"createdAt"`
			UpdatedAt          string       `json:"updatedAt"`
		}
		reminders := []reminderExport{}
		rows, err = tx.QueryContext(ctx, `SELECT m.receivable_id,m.client_id,m.due_on,m.scheduled_for,m.status,m.reason,m.attempt_count,m.last_attempt_at,m.completed_at,m.reconciled_at,m.reconciliation_note,m.created_at,m.updated_at
			FROM finance_receivable_reminders m JOIN finance_receivables r ON r.workspace_id=m.workspace_id AND r.id=m.receivable_id
			WHERE m.workspace_id=$1 AND `+receivableVisible+` ORDER BY m.id LIMIT $7`, append(scope, limit-total)...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var value reminderExport
			var lastAttempt, completed, reconciled sql.NullString
			if err := rows.Scan(&value.ReceivableID, &value.ClientID, &value.DueOn, &value.ScheduledFor, &value.Status, &value.Reason, &value.AttemptCount, &lastAttempt, &completed, &reconciled, &value.ReconciliationNote, &value.CreatedAt, &value.UpdatedAt); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if lastAttempt.Valid {
				text := lastAttempt.String
				value.LastAttemptAt = &text
			}
			if completed.Valid {
				text := completed.String
				value.CompletedAt = &text
			}
			if reconciled.Valid {
				text := reconciled.String
				value.ReconciledAt = &text
			}
			reminders = append(reminders, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		total += len(reminders)
		if total >= limit {
			return nil, total, nil
		}
		type reminderSettingsExport struct {
			Status           string           `json:"status"`
			Subject          string           `json:"subject"`
			Body             string           `json:"body"`
			LawfulBasis      string           `json:"lawfulBasis"`
			Revision         int64            `json:"revision"`
			ApprovedByUserID *identity.UserID `json:"approvedByUserId,omitempty"`
			ApprovedAt       string           `json:"approvedAt,omitempty"`
			UpdatedAt        string           `json:"updatedAt"`
		}
		settingsExport := []reminderSettingsExport{}
		var settingStatus, settingSubject, settingBody, settingBasis, settingUpdated string
		var settingRevision int64
		var settingApprovedBy sql.NullInt64
		var settingApprovedAt sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT status,subject,body,lawful_basis,revision,approved_by_user_id,approved_at,updated_at FROM finance_receivable_reminder_settings WHERE workspace_id=$1`, workspace).Scan(&settingStatus, &settingSubject, &settingBody, &settingBasis, &settingRevision, &settingApprovedBy, &settingApprovedAt, &settingUpdated)
		if err == nil {
			item := reminderSettingsExport{Status: settingStatus, Subject: settingSubject, Body: settingBody, LawfulBasis: settingBasis, Revision: settingRevision, UpdatedAt: settingUpdated}
			if settingApprovedBy.Valid {
				id := identity.UserID(settingApprovedBy.Int64)
				item.ApprovedByUserID = &id
			}
			if settingApprovedAt.Valid {
				item.ApprovedAt = settingApprovedAt.String
			}
			settingsExport = append(settingsExport, item)
			total++
			if total >= limit {
				return nil, total, nil
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, 0, err
		}
		reminderExportResult = map[string]any{"financeReceivableReminders": reminders, "financeReceivableReminderSettings": settingsExport}
	}
	if total >= limit {
		return nil, total, nil
	}
	direct := []directExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id, account_id, transaction_id, movement_id, counterparty, receipt_category, support_reference, correction_of, reason, created_by, created_at FROM finance_direct_movements WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit-total)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value directExport
		var correction sql.NullInt64
		if err := rows.Scan(&value.ID, &value.AccountID, &value.TransactionID, &value.MovementID, &value.Counterparty, &value.ReceiptCategory, &value.Reference, &correction, &value.Reason, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if correction.Valid {
			value.CorrectionOf = &correction.Int64
		}
		direct = append(direct, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(direct)
	if total >= limit {
		return nil, total, nil
	}
	receipts := []Receipt{}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, 0, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT `+receiptFields+receiptJoins+` JOIN finance_receivables r ON r.workspace_id=a.workspace_id AND r.id=a.receivable_id WHERE a.workspace_id=$1 AND `+receivableVisible+` ORDER BY a.id LIMIT $7`, append(scope, limit-total)...)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		receipt, err := scanReceipt(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		receipts = append(receipts, receipt)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(receipts)
	if total >= limit {
		return nil, total, nil
	}
	type transferExport struct {
		ID                    int64           `json:"id"`
		SourceAccountID       AccountID       `json:"sourceAccountId"`
		DestinationAccountID  AccountID       `json:"destinationAccountId"`
		SourceMovementID      MovementID      `json:"sourceMovementId"`
		DestinationMovementID MovementID      `json:"destinationMovementId"`
		AmountMinor           int64           `json:"amountMinor,string"`
		EffectiveOn           string          `json:"effectiveOn"`
		CorrectionOf          *int64          `json:"correctionOf,omitempty"`
		Reason                string          `json:"reason"`
		CreatedBy             identity.UserID `json:"createdBy"`
		CreatedAt             string          `json:"createdAt"`
	}
	transfers := []transferExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,source_account_id,destination_account_id,source_movement_id,destination_movement_id,amount_minor,effective_on,correction_of,reason,created_by,created_at FROM finance_transfers WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-total)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value transferExport
		var correction sql.NullInt64
		if err := rows.Scan(&value.ID, &value.SourceAccountID, &value.DestinationAccountID, &value.SourceMovementID, &value.DestinationMovementID, &value.AmountMinor, &value.EffectiveOn, &correction, &value.Reason, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if correction.Valid {
			value.CorrectionOf = &correction.Int64
		}
		transfers = append(transfers, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(transfers)
	if total >= limit {
		return nil, total, nil
	}
	provider, count, err := s.exportProviderSettlements(ctx, tx, actor, workspace, limit-total)
	if err != nil {
		return nil, 0, err
	}
	total += count
	if total >= limit {
		return nil, total, nil
	}
	result := map[string]any{"financeAccounts": accounts, "financeAccountMovements": movements, "financeAccountRevisions": revisions, "financeReceivables": receivables, "financeReceivableRevisions": history, "financeReceivableCollectionHistory": collections, "financeReceivableAdjustments": adjustments, "financeDirectMovements": direct, "financeReceiptAllocations": receipts, "financeTransfers": transfers}
	for key, value := range reminderExportResult {
		result[key] = value
	}
	for key, value := range provider {
		result[key] = value
	}
	return result, total, nil
}
