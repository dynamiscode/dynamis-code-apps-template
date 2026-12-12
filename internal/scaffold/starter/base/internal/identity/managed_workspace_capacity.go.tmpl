package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrManagedWorkspaceCapacity          = errors.New("managed workspace capacity reached")
	ErrManagedWorkspaceCapacityUncertain = errors.New("managed workspace capacity cannot be verified")
	ErrManagedWorkspaceCountCapacity     = fmt.Errorf("%w: workspace", ErrManagedWorkspaceCapacity)
	ErrManagedMembershipCapacity         = fmt.Errorf("%w: membership", ErrManagedWorkspaceCapacity)
	ErrManagedClientCapacity             = fmt.Errorf("%w: clients", ErrManagedWorkspaceCapacity)
	ErrManagedWorkspaceAdmissionRetry    = errors.New("membership admission conflicted; retry")
)

// AdmitManagedClientGrowthInTx serializes client admission with hierarchy and
// limit changes. The caller must commit the client in the same transaction.
func (s *Service) AdmitManagedClientGrowthInTx(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) error {
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return clientCapacityAccountingError(err)
	}
	rows, err := tx.QueryContext(ctx, s.bind(`WITH RECURSIVE ancestors(id) AS (
		SELECT CAST(? AS BIGINT) UNION SELECT r.managing_workspace_id FROM managed_workspace_relationships r JOIN ancestors a ON r.workspace_id = a.id
	), subtree(root, id) AS (
		SELECT id, id FROM ancestors UNION SELECT t.root, r.workspace_id FROM subtree t JOIN managed_workspace_relationships r ON r.managing_workspace_id = t.id
	)
	SELECT l.client_limit, (SELECT COUNT(*) FROM clients c JOIN subtree t ON t.id = c.workspace_id WHERE t.root = l.workspace_id)
	FROM managed_workspace_limits l JOIN ancestors a ON a.id = l.workspace_id WHERE l.client_limit IS NOT NULL`), workspaceID)
	if err != nil {
		return clientCapacityAccountingError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var limit, count int64
		if err := rows.Scan(&limit, &count); err != nil {
			return clientCapacityAccountingError(err)
		}
		if count >= limit {
			return ErrManagedClientCapacity
		}
	}
	return clientCapacityAccountingError(rows.Err())
}

func clientCapacityAccountingError(err error) error {
	if err == nil || errors.Is(err, ErrManagedWorkspaceCapacityUncertain) || isAdmissionSerializationFailure(err) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrManagedWorkspaceCapacityUncertain, err)
}

func (s *Service) admitManagedWorkspaceGrowth(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, workspaceDelta, membershipDelta int64) error {
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return ErrManagedWorkspaceCapacityUncertain
	}
	rows, err := tx.QueryContext(ctx, s.bind(`WITH RECURSIVE ancestors(id) AS (
		SELECT CAST(? AS BIGINT) UNION SELECT r.managing_workspace_id FROM managed_workspace_relationships r JOIN ancestors a ON r.workspace_id = a.id
	), subtree(root, id) AS (
		SELECT id, id FROM ancestors UNION SELECT t.root, r.workspace_id FROM subtree t JOIN managed_workspace_relationships r ON r.managing_workspace_id = t.id
	)
	SELECT l.descendant_workspace_limit, l.membership_limit,
		(SELECT COUNT(*) - 1 FROM subtree t WHERE t.root = l.workspace_id AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = t.id)),
		(SELECT COUNT(*) FROM workspace_members m JOIN subtree t ON t.id = m.workspace_id WHERE t.root = l.workspace_id AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id))
	FROM managed_workspace_limits l JOIN ancestors a ON a.id = l.workspace_id`), workspaceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var workspaceLimit, membershipLimit sql.NullInt64
		var workspaces, memberships int64
		if err := rows.Scan(&workspaceLimit, &membershipLimit, &workspaces, &memberships); err != nil {
			return err
		}
		if workspaceDelta > 0 && workspaceLimit.Valid && workspaces+workspaceDelta > workspaceLimit.Int64 {
			return ErrManagedWorkspaceCountCapacity
		}
		if membershipDelta > 0 && membershipLimit.Valid && memberships+membershipDelta > membershipLimit.Int64 {
			return ErrManagedMembershipCapacity
		}
	}
	return rows.Err()
}
