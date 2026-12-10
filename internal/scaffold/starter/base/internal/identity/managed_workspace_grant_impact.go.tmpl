package identity

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// managedGrantImpact records only descendants the manager can currently reach.
func (s *Service) managedGrantImpact(ctx context.Context, q rowQueryer, target WorkspaceID, before, after, allowed ManagementGrants) (ManagementGrants, string, error) {
	before = before.intersect(allowed)
	after = after.intersect(allowed)
	loses := func(old, next ManagementRight) bool {
		return old.Exercise && old.Delegate && !(next.Exercise && next.Delegate)
	}
	var lost uint8
	if loses(before.Limits, after.Limits) {
		lost |= 1
	}
	if loses(before.Features, after.Features) {
		lost |= 2
	}
	if loses(before.Connections, after.Connections) {
		lost |= 4
	}
	if lost == 0 {
		return ManagementGrants{}, "", nil
	}
	rows, err := q.QueryContext(ctx, s.bind(`WITH RECURSIVE descendants(id, parent, grants, depth) AS (
		SELECT workspace_id, managing_workspace_id, grants, 1 FROM managed_workspace_relationships WHERE managing_workspace_id = ?
		UNION ALL SELECT r.workspace_id, r.managing_workspace_id, r.grants, d.depth + 1 FROM managed_workspace_relationships r JOIN descendants d ON r.managing_workspace_id = d.id
	) SELECT id, parent, grants FROM descendants ORDER BY depth, id`), target)
	if err != nil {
		return ManagementGrants{}, "", err
	}
	defer rows.Close()
	reachable := map[WorkspaceID]uint8{target: lost}
	var affected uint8
	var snapshot strings.Builder
	for rows.Next() {
		var child, parent WorkspaceID
		var encoded string
		if err := rows.Scan(&child, &parent, &encoded); err != nil {
			return ManagementGrants{}, "", err
		}
		if reachable[parent] == 0 {
			continue
		}
		grant, err := decodeManagementGrants(encoded)
		if err != nil {
			return ManagementGrants{}, "", err
		}
		var exercise, delegate uint8
		if grant.Limits.Exercise {
			exercise |= 1
		}
		if grant.Features.Exercise {
			exercise |= 2
		}
		if grant.Connections.Exercise {
			exercise |= 4
		}
		if grant.Limits.Delegate {
			delegate |= 1
		}
		if grant.Features.Delegate {
			delegate |= 2
		}
		if grant.Connections.Delegate {
			delegate |= 4
		}
		current := reachable[parent] & exercise
		if current != 0 {
			fmt.Fprintf(&snapshot, "%d:%d;", child, current)
			affected |= current
			reachable[child] = current & delegate
		}
	}
	if err := rows.Err(); err != nil {
		return ManagementGrants{}, "", err
	}
	return ManagementGrants{
		Limits:      ManagementRight{Exercise: affected&1 != 0},
		Features:    ManagementRight{Exercise: affected&2 != 0},
		Connections: ManagementRight{Exercise: affected&4 != 0},
	}, snapshot.String(), nil
}

type ManagedGrantPreview struct {
	Impact ManagementGrants
	Token  string
}

// PreviewManagedWorkspaceGrants returns only the affected categories, never descendant identities or data.
func (s *Service) PreviewManagedWorkspaceGrants(ctx context.Context, actor Principal, target WorkspaceID, revision int64, proposed ManagementGrants) (ManagedGrantPreview, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return ManagedGrantPreview{}, err
	}
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:read"); err != nil {
		return ManagedGrantPreview{}, err
	}
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate); err != nil {
		return ManagedGrantPreview{}, err
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return ManagedGrantPreview{}, err
	}
	view, err := s.managedGrantView(ctx, tx, target)
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	if view.ManagingWorkspaceID != actor.WorkspaceID {
		return ManagedGrantPreview{}, ErrForbidden
	}
	if view.Revision != revision {
		return ManagedGrantPreview{}, ErrManagedGrantStale
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	if !proposed.within(view.Direct.union(allowed)) {
		return ManagedGrantPreview{}, ErrForbidden
	}
	impact, descendants, err := s.managedGrantImpact(ctx, tx, target, view.Direct, proposed, allowed)
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	authority, err := s.managementAuthoritySnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	var memberID MemberID
	var roleRevision int64
	if err := s.queryRow(ctx, tx, `SELECT id, management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&memberID, &roleRevision); err != nil {
		return ManagedGrantPreview{}, err
	}
	secret, err := newSecret()
	if err != nil {
		return ManagedGrantPreview{}, err
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_grant_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return ManagedGrantPreview{}, err
	}
	snapshot := encodeManagementRequestSnapshot(authority, impact, descendants)
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_grant_reviews (secret_hash, workspace_id, managing_workspace_id, actor_user_id, actor_member_id, actor_role_revision, grants_revision, proposed_grants, authority_snapshot, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, hashSecret(secret), target, actor.WorkspaceID, actor.UserID, memberID, roleRevision, revision, encodeManagementGrants(proposed), snapshot, timestamp(now.Add(15*time.Minute))); err != nil {
		return ManagedGrantPreview{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagedGrantPreview{}, err
	}
	return ManagedGrantPreview{Impact: impact, Token: secret}, nil
}
