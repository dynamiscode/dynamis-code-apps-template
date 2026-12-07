package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var ErrManagedGrantStale = errors.New("management grant request is no longer valid")
var ErrManagedGrantExpired = errors.New("management grant request expired")

type ManagedGrantProposal struct {
	ID         int64
	Grants     ManagementGrants
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Controls   *ManagementPresetControls
	Connection *PresetConnectionSummary
	Stale      bool
	Expired    bool
}

type ManagedGrantView struct {
	WorkspaceID           WorkspaceID
	ManagingWorkspaceID   WorkspaceID
	ManagingWorkspaceName string
	Direct                ManagementGrants
	Effective             ManagementGrants
	Sources               []ManagedGrantSource
	Changes               []ManagedGrantChange
	Revision              int64
	Pending               *ManagedGrantProposal
}

type ManagedGrantSource struct {
	WorkspaceID   WorkspaceID
	WorkspaceName string
	Grants        ManagementGrants
}

type ManagedGrantChange struct {
	Action            string
	Actor             UserID
	ManagingWorkspace string
	CreatedAt         time.Time
}

func (s *Service) managedGrantView(ctx context.Context, q rowQueryer, workspace WorkspaceID) (ManagedGrantView, error) {
	var view ManagedGrantView
	var encoded string
	view.WorkspaceID = workspace
	err := s.queryRow(ctx, q, `SELECT r.managing_workspace_id, w.name, r.grants, r.grants_revision FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.managing_workspace_id WHERE r.workspace_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = r.workspace_id)`, workspace).Scan(&view.ManagingWorkspaceID, &view.ManagingWorkspaceName, &encoded, &view.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ManagedGrantView{}, ErrForbidden
	}
	if err != nil {
		return ManagedGrantView{}, err
	}
	view.Direct, err = decodeManagementGrants(encoded)
	if err != nil {
		return ManagedGrantView{}, err
	}
	allowed, err := s.managementDelegation(ctx, q, view.ManagingWorkspaceID)
	if err != nil {
		return ManagedGrantView{}, err
	}
	view.Effective = view.Direct.intersect(allowed)
	ancestor := view.ManagingWorkspaceID
	for {
		var source ManagedGrantSource
		err := s.queryRow(ctx, q, `SELECT r.managing_workspace_id, w.name, r.grants FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.managing_workspace_id WHERE r.workspace_id = ?`, ancestor).Scan(&source.WorkspaceID, &source.WorkspaceName, &encoded)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return ManagedGrantView{}, err
		}
		source.Grants, err = decodeManagementGrants(encoded)
		if err != nil {
			return ManagedGrantView{}, err
		}
		view.Sources = append(view.Sources, source)
		ancestor = source.WorkspaceID
	}
	var proposal ManagedGrantProposal
	var created, snapshot string
	var proposalRevision, memberRevision int64
	var manager WorkspaceID
	var proposer UserID
	var memberID MemberID
	err = s.queryRow(ctx, q, `SELECT id, grants, created_at, managing_workspace_id, proposed_by_user_id, proposer_member_id, proposer_role_revision, grants_revision, authority_snapshot FROM managed_workspace_grant_proposals WHERE workspace_id = ? AND resolved_at IS NULL`, workspace).Scan(&proposal.ID, &encoded, &created, &manager, &proposer, &memberID, &memberRevision, &proposalRevision, &snapshot)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ManagedGrantView{}, err
	}
	if err == nil {
		proposal.Grants, err = decodeManagementGrants(encoded)
		if err != nil {
			return ManagedGrantView{}, err
		}
		var controls, presetSnapshot, connectionSnapshot, expires string
		err = s.queryRow(ctx, q, `SELECT controls, state_snapshot, connection_snapshot, expires_at FROM management_preset_proposals WHERE proposal_id = ?`, proposal.ID).Scan(&controls, &presetSnapshot, &connectionSnapshot, &expires)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return ManagedGrantView{}, err
		}
		if err == nil {
			proposal.ExpiresAt, err = parseTimestamp(expires)
			if err != nil {
				return ManagedGrantView{}, err
			}
			proposal.Expired = !s.now().UTC().Before(proposal.ExpiresAt)
			proposal.Controls = &ManagementPresetControls{}
			if err := json.Unmarshal([]byte(controls), proposal.Controls); err != nil {
				return ManagedGrantView{}, err
			}
			proposal.Connection, err = s.describePresetConnection(proposal.Controls, connectionSnapshot)
			if err != nil {
				return ManagedGrantView{}, err
			}
		}
		proposal.CreatedAt, err = parseTimestamp(created)
		if err != nil {
			return ManagedGrantView{}, err
		}
		currentSnapshot, err := s.managementRequestSnapshot(ctx, q, manager, workspace, view.Direct, proposal.Grants)
		if err != nil {
			return ManagedGrantView{}, err
		}
		var role Role
		roleErr := s.queryRow(ctx, q, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND id = ? AND management_role_revision = ?`, manager, proposer, memberID, memberRevision).Scan(&role)
		if roleErr != nil && !errors.Is(roleErr, sql.ErrNoRows) {
			return ManagedGrantView{}, roleErr
		}
		proposal.Stale = manager != view.ManagingWorkspaceID || proposalRevision != view.Revision || currentSnapshot != snapshot || roleErr != nil || (role != Owner && role != Admin) || !proposal.Grants.within(view.Direct.union(allowed))
		if proposal.Controls != nil {
			state, err := s.presetState(ctx, q, Principal{UserID: proposer, WorkspaceID: manager}, workspace, view, proposal.Grants, false)
			if err != nil {
				return ManagedGrantView{}, err
			}
			proposal.Stale = proposal.Stale || state != presetSnapshot
		}
		view.Pending = &proposal
	}
	rows, err := q.QueryContext(ctx, s.bind(`SELECT a.event_type, COALESCE(a.actor_user_id, 0), w.name, a.created_at FROM audit_events a JOIN workspaces w ON w.id = a.workspace_id WHERE a.target_type = 'workspace' AND a.target_key = ? AND a.event_type IN ('managed_workspace.grants_requested', 'managed_workspace.grants_updated', 'managed_workspace.grants_approved', 'managed_workspace.grants_rejected', 'managed_workspace.grants_expired') ORDER BY a.created_at DESC, a.id DESC LIMIT 50`), workspace)
	if err != nil {
		return ManagedGrantView{}, err
	}
	for rows.Next() {
		var change ManagedGrantChange
		var created string
		if err := rows.Scan(&change.Action, &change.Actor, &change.ManagingWorkspace, &created); err != nil {
			rows.Close()
			return ManagedGrantView{}, err
		}
		change.CreatedAt, err = parseTimestamp(created)
		if err != nil {
			rows.Close()
			return ManagedGrantView{}, err
		}
		view.Changes = append(view.Changes, change)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ManagedGrantView{}, err
	}
	if err := rows.Close(); err != nil {
		return ManagedGrantView{}, err
	}
	return view, nil
}

// ManagedWorkspaceGrants exposes only management metadata, not target workspace data.
func (s *Service) ManagedWorkspaceGrants(ctx context.Context, actor Principal, target WorkspaceID) (ManagedGrantView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagedGrantView{}, err
	}
	defer tx.Rollback()
	view, err := s.managedGrantView(ctx, tx, target)
	if err != nil {
		return ManagedGrantView{}, err
	}
	if actor.WorkspaceID == target {
		if _, err := s.authorizePrincipal(ctx, tx, actor, target, WorkspaceRead); err != nil {
			return ManagedGrantView{}, ErrForbidden
		}
	} else {
		if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
			return ManagedGrantView{}, err
		}
		if actor.WorkspaceID != view.ManagingWorkspaceID {
			authorized := false
			for _, category := range []ManagementCategory{ManagementLimits, ManagementFeatures, ManagementConnections} {
				err := s.authorizeManagedWorkspace(ctx, tx, actor, target, category)
				if err == nil {
					authorized = true
					break
				}
				if !errors.Is(err, ErrForbidden) {
					return ManagedGrantView{}, err
				}
			}
			if !authorized {
				return ManagedGrantView{}, ErrForbidden
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return ManagedGrantView{}, err
	}
	return view, nil
}

func (s *Service) UpdateManagedWorkspaceGrants(ctx context.Context, actor Principal, target WorkspaceID, expectedRevision int64, proposed ManagementGrants, audit AuditContext) (*ManagedGrantProposal, error) {
	return s.updateManagedWorkspaceGrants(ctx, actor, target, expectedRevision, proposed, nil, audit)
}

// UpdateReviewedManagedWorkspaceGrants rejects a confirmation if its downstream impact changed.
func (s *Service) UpdateReviewedManagedWorkspaceGrants(ctx context.Context, actor Principal, target WorkspaceID, expectedRevision int64, proposed ManagementGrants, preview ManagedGrantPreview, audit AuditContext) (*ManagedGrantProposal, error) {
	return s.updateManagedWorkspaceGrants(ctx, actor, target, expectedRevision, proposed, &preview, audit)
}

func (s *Service) updateManagedWorkspaceGrants(ctx context.Context, actor Principal, target WorkspaceID, expectedRevision int64, proposed ManagementGrants, preview *ManagedGrantPreview, audit AuditContext) (*ManagedGrantProposal, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	proposal, err := s.updateManagedWorkspaceGrantsInTx(ctx, tx, actor, target, expectedRevision, proposed, preview, audit)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return proposal, nil
}

func (s *Service) updateManagedWorkspaceGrantsInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, expectedRevision int64, proposed ManagementGrants, preview *ManagedGrantPreview, audit AuditContext) (*ManagedGrantProposal, error) {
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return nil, err
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return nil, err
	}
	view, err := s.managedGrantView(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	if view.ManagingWorkspaceID != actor.WorkspaceID {
		return nil, ErrForbidden
	}
	if view.Revision != expectedRevision {
		return nil, ErrManagedGrantStale
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !proposed.within(view.Direct.union(allowed)) {
		return nil, ErrForbidden
	}
	if preview != nil {
		if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:read"); err != nil {
			return nil, err
		}
		if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate); err != nil {
			return nil, err
		}
		secretHash := hashSecret(preview.Token)
		var reviewed string
		err := s.queryRow(ctx, tx, `SELECT r.authority_snapshot FROM managed_workspace_grant_reviews r JOIN workspace_members m ON m.id = r.actor_member_id AND m.workspace_id = r.managing_workspace_id AND m.user_id = r.actor_user_id AND m.management_role_revision = r.actor_role_revision WHERE r.secret_hash = ? AND r.workspace_id = ? AND r.managing_workspace_id = ? AND r.actor_user_id = ? AND r.grants_revision = ? AND r.proposed_grants = ? AND r.expires_at > ?`, secretHash, target, actor.WorkspaceID, actor.UserID, expectedRevision, encodeManagementGrants(proposed), timestamp(s.now().UTC())).Scan(&reviewed)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrManagedGrantStale
		}
		if err != nil {
			return nil, err
		}
		current, err := s.managementRequestSnapshot(ctx, tx, actor.WorkspaceID, target, view.Direct, proposed)
		if err != nil {
			return nil, err
		}
		if current != reviewed {
			return nil, ErrManagedGrantStale
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_grant_reviews WHERE secret_hash = ?`, secretHash); err != nil {
			return nil, err
		}
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_proposals WHERE proposal_id IN (SELECT id FROM managed_workspace_grant_proposals WHERE workspace_id = ? AND resolved_at IS NULL)`, target); err != nil {
		return nil, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_grant_proposals SET resolved_at = ?, outcome = 'superseded' WHERE workspace_id = ? AND resolved_at IS NULL`, timestamp(now), target); err != nil {
		return nil, err
	}
	var proposal *ManagedGrantProposal
	if !proposed.Expands(view.Direct) {
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants = ?, grants_revision = grants_revision + 1 WHERE workspace_id = ?`, encodeManagementGrants(proposed), target); err != nil {
			return nil, err
		}
		needsCheck, err := s.RemoveUnauthorizedManagedEmailInTx(ctx, tx)
		if err != nil {
			return nil, err
		}
		if needsCheck {
			s.managedEmailFallbackNoticeInTx(ctx, tx, actor.UserID, actor.WorkspaceID, true)
		}
	} else {
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants_revision = grants_revision + 1 WHERE workspace_id = ?`, target); err != nil {
			return nil, err
		}
		snapshot, err := s.managementRequestSnapshot(ctx, tx, actor.WorkspaceID, target, view.Direct, proposed)
		if err != nil {
			return nil, err
		}
		var memberID MemberID
		var memberRevision int64
		if err := s.queryRow(ctx, tx, `SELECT id, management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&memberID, &memberRevision); err != nil {
			return nil, ErrForbidden
		}
		p := ManagedGrantProposal{Grants: proposed, CreatedAt: now}
		if err := s.queryRow(ctx, tx, `INSERT INTO managed_workspace_grant_proposals (workspace_id, managing_workspace_id, proposed_by_user_id, proposer_member_id, proposer_role_revision, grants, grants_revision, authority_snapshot, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, target, actor.WorkspaceID, actor.UserID, memberID, memberRevision, encodeManagementGrants(proposed), view.Revision+1, snapshot, timestamp(now)).Scan(&p.ID); err != nil {
			return nil, err
		}
		proposal = &p
		rows, err := tx.QueryContext(ctx, s.bind(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`), target, Owner)
		if err != nil {
			return nil, err
		}
		var owners []UserID
		for rows.Next() {
			var id UserID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			owners = append(owners, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		for _, owner := range owners {
			_, err := s.CreateNotificationInTx(ctx, tx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: owner, WorkspaceID: target, NotificationType: "management_grants", Title: "Management approval requested", Body: "Review the requested management changes in workspace settings."}, audit)
			if err != nil {
				return nil, err
			}
		}
	}
	action := "managed_workspace.grants_updated"
	if proposal != nil {
		action = "managed_workspace.grants_requested"
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(target), Action: action, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"before": view.Direct, "after": proposed}), CreatedAt: now}); err != nil {
		return nil, err
	}
	return proposal, nil
}
