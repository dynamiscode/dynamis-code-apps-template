package clients

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// Archived selects which clients a list shows. The zero value means active only.
const (
	ArchivedActive = "active"
	ArchivedOnly   = "archived"
	ArchivedAll    = "all"
)

// maxBulkClients bounds one bulk request, so a single transaction stays small.
const maxBulkClients = 100

// Finance links live in capability migrations, so presence is checked before querying.
const (
	financeReceivablesMigrationID = "61100000-0000-4000-8000-000000000445"
	financeDebtsMigrationID       = "61100000-0000-4000-8000-000000000448"
)

// Archive sets archived_at. Archiving an archived client changes nothing.
func (s *Service) Archive(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
) (Client, error) {
	return s.setArchived(ctx, actor, workspaceID, clientID, audit, true)
}

// Unarchive clears archived_at. Unarchiving an active client changes nothing.
func (s *Service) Unarchive(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
) (Client, error) {
	return s.setArchived(ctx, actor, workspaceID, clientID, audit, false)
}

// BulkArchive archives or restores authorized clients in one transaction. Missing and unauthorized IDs are skipped.
func (s *Service) BulkArchive(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientIDs []ClientID,
	audit identity.AuditContext,
	archive bool,
) error {
	if len(clientIDs) > maxBulkClients {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	permission := clientRestore
	if archive {
		permission = clientArchive
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission); err != nil {
		return identity.ErrForbidden
	}
	for _, clientID := range uniqueClientIDs(clientIDs) {
		if _, err := s.setArchivedInTx(ctx, tx, actor, workspaceID, clientID, audit, archive); err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, identity.ErrForbidden) {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) setArchived(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
	archive bool,
) (Client, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Client{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return Client{}, err
	}
	permission := clientRestore
	if archive {
		permission = clientArchive
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission); err != nil {
		return Client{}, identity.ErrForbidden
	}
	client, err := s.setArchivedInTx(ctx, tx, actor, workspaceID, clientID, audit, archive)
	if err != nil {
		return Client{}, err
	}
	readable := s.readableClient(ctx, tx, actor, workspaceID, client)
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	if !readable {
		return Client{}, nil
	}
	return maskClient(client, actor, readMembers, readAll), nil
}

// setArchivedInTx changes one client inside a transaction whose caller has already authorized the actor and
// will commit it.
func (s *Service) setArchivedInTx(
	ctx context.Context,
	tx *sql.Tx,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
	archive bool,
) (Client, error) {
	permission := clientRestore
	if archive {
		permission = clientArchive
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil {
		return Client{}, identity.ErrForbidden
	}
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return Client{}, err
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return Client{}, identity.ErrForbidden
		}
		return Client{}, ErrNotFound
	}
	if (client.ArchivedAt != nil) == archive {
		return client, nil
	}
	now := s.now().UTC()
	var archivedAt any
	action, eventType, auditAction := "unarchived", "client.unarchived", "client.unarchive"
	// Unarchive is an update to the client; archive is its own webhook event.
	webhookType := "client.updated"
	client.ArchivedAt = nil
	if archive {
		archivedAt = formatTime(now)
		action, eventType, auditAction = "archived", "client.archived", "client.archive"
		webhookType = "client.archived"
		client.ArchivedAt = &now
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return Client{}, identity.ErrForbidden
		}
		return Client{}, ErrNotFound
	}
	client.Version++
	client.UpdatedAt = now
	if _, err := s.exec(ctx, tx, `
		UPDATE clients SET archived_at = ?, version = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`, archivedAt, client.Version, formatTime(now), workspaceID, clientID); err != nil {
		return Client{}, err
	}
	if _, err := s.recordChange(ctx, tx, workspaceID, client.ID, action, client.Version, now); err != nil {
		return Client{}, err
	}
	if err := s.publishEvent(ctx, tx, workspaceID, webhookType, client, now, 0); err != nil {
		return Client{}, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: eventType, action: auditAction, targetType: "client",
		targetKey: int64(client.ID), metadata: "{}", at: now,
	}); err != nil {
		return Client{}, err
	}
	return client, nil
}

// Delete permanently removes a client and its custom values, which live in the same row.
func (s *Service) Delete(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "clients")
	if err != nil {
		return err
	}
	plan, err := s.deleteAccess(ctx, tx, actor, workspaceID, clientDelete, available)
	if err != nil {
		return identity.ErrForbidden
	}
	if err := s.authorizeEngagementCascade(ctx, tx, actor, workspaceID, available); err != nil {
		return err
	}
	if err := s.deleteInTx(ctx, tx, actor, workspaceID, clientID, audit, plan); err != nil {
		return err
	}
	return tx.Commit()
}

// BulkDelete removes authorized clients in one transaction. Missing and unauthorized IDs are skipped.
func (s *Service) BulkDelete(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientIDs []ClientID,
	audit identity.AuditContext,
) error {
	if len(clientIDs) > maxBulkClients {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "clients")
	if err != nil {
		return err
	}
	plan, err := s.deleteAccess(ctx, tx, actor, workspaceID, clientDelete, available)
	if err != nil {
		return identity.ErrForbidden
	}
	if err := s.authorizeEngagementCascade(ctx, tx, actor, workspaceID, available); err != nil {
		return err
	}
	for _, clientID := range uniqueClientIDs(clientIDs) {
		if err := s.deleteInTx(ctx, tx, actor, workspaceID, clientID, audit, plan); err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, identity.ErrForbidden) {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) deleteAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission, available bool) (identity.ResourceAccessPlan, error) {
	if !available {
		return s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, permission)
	}
	return s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
}

func (s *Service) authorizeEngagementCascade(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, available bool) error {
	plan, err := s.deleteAccess(ctx, tx, actor, workspaceID, "engagements:delete", available)
	if err != nil {
		return identity.ErrForbidden
	}
	for _, grant := range plan.Grants {
		if len(grant) == 0 {
			return nil
		}
	}
	return identity.ErrForbidden
}

// deleteInTx removes one client inside a transaction whose caller has already authorized the actor and will commit.
func (s *Service) deleteInTx(
	ctx context.Context,
	tx *sql.Tx,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	audit identity.AuditContext,
	plan identity.ResourceAccessPlan,
) error {
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return err
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return identity.ErrForbidden
		}
		return ErrNotFound
	}
	linked, err := s.hasLinkedFinancialRecords(ctx, tx, workspaceID, clientID)
	if err != nil {
		return err
	}
	if linked {
		return ErrHasFinancialRecords
	}
	now := s.now().UTC()
	changeID, err := s.recordChange(ctx, tx, workspaceID, client.ID, "deleted", client.Version, now)
	if err != nil {
		return err
	}
	// The payload reads the client's values, so it is written before the row goes.
	if err := s.publishEvent(ctx, tx, workspaceID, "client.deleted", client, now, changeID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM engagements WHERE workspace_id = ? AND client_id = ?`, workspaceID, clientID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `
		DELETE FROM clients WHERE workspace_id = ? AND id = ?
	`, workspaceID, clientID); err != nil {
		return err
	}
	return s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: "client.deleted", action: "client.delete", targetType: "client",
		targetKey: int64(client.ID), metadata: "{}", at: now,
	})
}

// hasLinkedFinancialRecords reports whether workspace-lifetime records reference the client.
func (s *Service) hasLinkedFinancialRecords(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
) (bool, error) {
	checks := []struct{ migrationID, table string }{
		{database.MigrationTransactionsID, "transactions_entries"},
		{financeReceivablesMigrationID, "finance_receivables"},
		{financeDebtsMigrationID, "finance_debts"},
	}
	for _, check := range checks {
		var installed bool
		if err := tx.QueryRowContext(ctx, database.Rebind(s.driver,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = ?)`,
		), check.migrationID).Scan(&installed); err != nil {
			return false, err
		}
		if !installed {
			continue
		}
		var linked bool
		if err := tx.QueryRowContext(ctx, database.Rebind(s.driver,
			`SELECT EXISTS (SELECT 1 FROM `+check.table+` WHERE workspace_id = ? AND client_id = ?)`,
		), workspaceID, int64(clientID)).Scan(&linked); err != nil {
			return false, err
		}
		if linked {
			return true, nil
		}
	}
	return false, nil
}

// uniqueClientIDs keeps the first occurrence of each ID, so a repeated ID in a bulk request is not an error.
func uniqueClientIDs(ids []ClientID) []ClientID {
	seen := make(map[ClientID]bool, len(ids))
	unique := make([]ClientID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

// DeleteAtVersion permanently removes a client only when it is still at the
// version the caller proposed. It applies the same cascade authorization and
// audit as Delete inside one serializable transaction.
func (s *Service) DeleteAtVersion(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	expectedVersion int64,
	audit identity.AuditContext,
) error {
	if expectedVersion < 1 {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "clients")
	if err != nil {
		return err
	}
	plan, err := s.deleteAccess(ctx, tx, actor, workspaceID, clientDelete, available)
	if err != nil {
		return identity.ErrForbidden
	}
	if err := s.authorizeEngagementCascade(ctx, tx, actor, workspaceID, available); err != nil {
		return err
	}
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return err
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return identity.ErrForbidden
		}
		return ErrNotFound
	}
	if client.Version != expectedVersion {
		return ErrPreconditionFailed
	}
	if err := s.deleteInTx(ctx, tx, actor, workspaceID, clientID, audit, plan); err != nil {
		return err
	}
	return tx.Commit()
}
