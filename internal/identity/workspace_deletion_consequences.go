package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// WorkspaceDeletionControl describes a control without feature data or credentials.
type WorkspaceDeletionControl struct {
	WorkspaceName string `json:"workspaceName"`
	Kind          string `json:"kind"`
	Resource      string `json:"resource"`
	Value         string `json:"value"`
	Source        string `json:"source"`
	Effect        string `json:"effect"`
}

type deletionControlState struct {
	WorkspaceDeletionControl
	Target  WorkspaceID
	Owner   WorkspaceID
	Visible bool
}
type deletionControlRevision struct {
	Workspace WorkspaceID
	Revision  sql.NullInt64
}

type deletionConnectionState struct {
	Target, Manager                         WorkspaceID
	Provider, Sender, Source, Updated       string
	Host, Username, Password, AccountToken  string
	SenderName, DomainStatus, SourceUpdated string
	Port, PasswordVersion, AccountVersion   int64
	Removed                                 bool
}

func deletionRight(right ManagementRight) string {
	if right.Exercise && right.Delegate {
		return "exercise, delegate"
	}
	if right.Exercise {
		return "exercise"
	}
	return "none"
}

func (s *Service) deletionConsequences(ctx context.Context, tx *sql.Tx, actor Principal, snapshot *deletionSnapshot) error {
	targets := []deletionChild{{WorkspaceSummary: WorkspaceSummary{ID: snapshot.WorkspaceID, Name: snapshot.WorkspaceName}}}
	targets = append(targets, snapshot.Children...)
	for _, target := range targets {
		if target.ID == actor.WorkspaceID {
			grants, err := decodeManagementGrants(snapshot.Grants)
			if err != nil {
				return err
			}
			allowed, err := s.managementDelegation(ctx, tx, snapshot.ManagerID)
			if err != nil {
				return err
			}
			for _, category := range []ManagementCategory{ManagementLimits, ManagementFeatures, ManagementConnections} {
				right, _ := grants.intersect(allowed).category(category)
				snapshot.Controls = append(snapshot.Controls, deletionControlState{WorkspaceDeletionControl: WorkspaceDeletionControl{WorkspaceName: target.Name, Kind: "authority", Resource: string(category), Value: deletionRight(right), Source: snapshot.ManagerName, Effect: "unavailable"}, Target: target.ID, Owner: snapshot.ManagerID, Visible: true})
			}
		}
		visible := map[ManagementCategory]bool{}
		for _, category := range []ManagementCategory{ManagementLimits, ManagementFeatures, ManagementConnections} {
			if target.ID == actor.WorkspaceID {
				visible[category] = true
			} else if !target.Deleted {
				err := s.authorizeManagedWorkspace(ctx, tx, actor, target.ID, category)
				if err != nil && !errors.Is(err, ErrForbidden) {
					return err
				}
				visible[category] = err == nil
			}
		}
		if target.ID != actor.WorkspaceID {
			grants, err := decodeManagementGrants(target.Grants)
			if err != nil {
				return err
			}
			for _, category := range []ManagementCategory{ManagementLimits, ManagementFeatures, ManagementConnections} {
				// Only the resulting authority is shown; the original grants remain in the snapshot.
				next, _ := grants.intersect(snapshot.Allowed).category(category)
				snapshot.Controls = append(snapshot.Controls, deletionControlState{WorkspaceDeletionControl: WorkspaceDeletionControl{WorkspaceName: target.Name, Kind: "authority", Resource: string(category), Value: deletionRight(next), Source: snapshot.ManagerName, Effect: "transferred"}, Target: target.ID, Owner: snapshot.ManagerID, Visible: visible[category]})
			}
		}
		seen := map[WorkspaceID]bool{}
		for current := target.ID; current != 0; {
			if seen[current] {
				return ErrForbidden
			}
			seen[current] = true
			var revision deletionControlRevision
			revision.Workspace = current
			if err := s.queryRow(ctx, tx, `SELECT MAX(id) FROM audit_events WHERE target_type = 'workspace' AND target_key = ? AND event_type IN ('managed_workspace.limits_updated', 'managed_workspace.feature_restriction', 'managed_email.applied', 'managed_email.removed')`, current).Scan(&revision.Revision); err != nil {
				return err
			}
			snapshot.ControlRevisions = append(snapshot.ControlRevisions, revision)
			var name string
			var descendants, memberships, clients, retained sql.NullInt64
			if err := s.queryRow(ctx, tx, `SELECT w.name, l.descendant_workspace_limit, l.membership_limit, l.client_limit, l.retained_file_bytes_limit FROM workspaces w LEFT JOIN managed_workspace_limits l ON l.workspace_id = w.id WHERE w.id = ?`, current).Scan(&name, &descendants, &memberships, &clients, &retained); err != nil {
				return err
			}
			effect := "retained"
			if target.ID == actor.WorkspaceID {
				effect = "unavailable"
			} else if current == actor.WorkspaceID {
				effect = "removed"
			}
			for _, limit := range []struct {
				name  string
				value sql.NullInt64
			}{{"descendants", descendants}, {"memberships", memberships}, {"clients", clients}, {"retained_bytes", retained}} {
				if limit.value.Valid {
					snapshot.Controls = append(snapshot.Controls, deletionControlState{WorkspaceDeletionControl: WorkspaceDeletionControl{WorkspaceName: target.Name, Kind: "limits", Resource: limit.name, Value: fmt.Sprint(limit.value.Int64), Source: name, Effect: effect}, Target: target.ID, Owner: current, Visible: visible[ManagementLimits]})
				}
			}
			var parent WorkspaceID
			var parentName string
			err := s.queryRow(ctx, tx, `SELECT r.managing_workspace_id, w.name FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.managing_workspace_id WHERE r.workspace_id = ?`, current).Scan(&parent, &parentName)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return err
			}
			rows, err := tx.QueryContext(ctx, s.bind(`SELECT feature FROM managed_feature_restrictions WHERE workspace_id = ? ORDER BY feature`), current)
			if err != nil {
				return err
			}
			for rows.Next() {
				var feature string
				if err := rows.Scan(&feature); err != nil {
					rows.Close()
					return err
				}
				featureEffect := "retained"
				if target.ID == actor.WorkspaceID {
					featureEffect = "unavailable"
				} else if current == actor.WorkspaceID {
					featureEffect = "removed"
				} else if current == target.ID {
					featureEffect = "transferred"
				}
				snapshot.Controls = append(snapshot.Controls, deletionControlState{WorkspaceDeletionControl: WorkspaceDeletionControl{WorkspaceName: target.Name, Kind: "features", Resource: feature, Source: parentName, Effect: featureEffect}, Target: target.ID, Owner: current, Visible: visible[ManagementFeatures]})
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			if err := rows.Close(); err != nil {
				return err
			}
			current = parent
		}
	}
	rows, err := tx.QueryContext(ctx, s.bind(`WITH RECURSIVE descendants(id) AS (SELECT CAST(? AS BIGINT) UNION ALL SELECT r.workspace_id FROM managed_workspace_relationships r JOIN descendants d ON r.managing_workspace_id = d.id) SELECT c.workspace_id, c.managing_workspace_id, c.provider, c.sender_address, w.name, c.updated_at, c.host, c.username, c.encrypted_password, c.encrypted_account_token, c.port, c.secret_key_version, c.account_secret_key_version, c.sender_name, c.sender_domain_status, c.source_updated_at FROM managed_email_connections c JOIN descendants d ON d.id = c.workspace_id JOIN workspaces w ON w.id = c.managing_workspace_id ORDER BY c.workspace_id, c.managing_workspace_id`), actor.WorkspaceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var connection deletionConnectionState
		if err := rows.Scan(&connection.Target, &connection.Manager, &connection.Provider, &connection.Sender, &connection.Source, &connection.Updated, &connection.Host, &connection.Username, &connection.Password, &connection.AccountToken, &connection.Port, &connection.PasswordVersion, &connection.AccountVersion, &connection.SenderName, &connection.DomainStatus, &connection.SourceUpdated); err != nil {
			return err
		}
		snapshot.Connections = append(snapshot.Connections, connection)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, s.bind(`WITH RECURSIVE descendants(id) AS (SELECT CAST(? AS BIGINT) UNION ALL SELECT r.workspace_id FROM managed_workspace_relationships r JOIN descendants d ON r.managing_workspace_id = d.id) SELECT e.workspace_id, w.name, e.provider, e.sender_address, e.updated_at, e.host, e.username, e.encrypted_password, e.encrypted_account_token, e.port, e.secret_key_version, e.account_secret_key_version, e.sender_name, e.sender_domain_status FROM workspace_email_settings e JOIN descendants d ON d.id = e.workspace_id JOIN workspaces w ON w.id = e.workspace_id WHERE e.workspace_id = ? OR EXISTS (SELECT 1 FROM managed_email_connections c WHERE c.workspace_id = e.workspace_id) ORDER BY e.workspace_id`), actor.WorkspaceID, actor.WorkspaceID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var local deletionConnectionState
		if err := rows.Scan(&local.Target, &local.Source, &local.Provider, &local.Sender, &local.Updated, &local.Host, &local.Username, &local.Password, &local.AccountToken, &local.Port, &local.PasswordVersion, &local.AccountVersion, &local.SenderName, &local.DomainStatus); err != nil {
			rows.Close()
			return err
		}
		snapshot.Connections = append(snapshot.Connections, local)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT deletion_consequence_review`); err != nil {
		return err
	}
	now := timestamp(s.now().UTC())
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?, ?)`, actor.WorkspaceID, snapshot.ManagerID, snapshot.Grants, now, now); err != nil {
		return err
	}
	for _, child := range snapshot.Children {
		grants, err := decodeManagementGrants(child.Grants)
		if err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET managing_workspace_id = ?, grants = ? WHERE workspace_id = ?`, snapshot.ManagerID, encodeManagementGrants(grants.intersect(snapshot.Allowed)), child.ID); err != nil {
			return err
		}
	}
	for i := range snapshot.Connections {
		connection := &snapshot.Connections[i]
		if connection.Target == actor.WorkspaceID || connection.Manager == 0 {
			continue
		}
		err := s.managedWorkspaceAuthority(ctx, tx, connection.Manager, connection.Target, ManagementConnections)
		if err != nil && !errors.Is(err, ErrForbidden) {
			return err
		}
		connection.Removed = errors.Is(err, ErrForbidden)
	}
	affected := make(map[WorkspaceID]bool)
	for _, connection := range snapshot.Connections {
		if connection.Removed {
			affected[connection.Target] = true
		}
	}
	for _, child := range snapshot.Children {
		if child.Deleted || !affected[child.ID] {
			continue
		}
		visible := false
		for _, control := range snapshot.Controls {
			if control.Target == child.ID && control.Kind == "authority" && control.Resource == "connections" {
				visible = control.Visible
				break
			}
		}
		var selected *deletionConnectionState
		for current := child.ID; ; {
			var parent WorkspaceID
			err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, current).Scan(&parent)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return err
			}
			for i := range snapshot.Connections {
				connection := &snapshot.Connections[i]
				if connection.Target == child.ID && connection.Manager == parent && !connection.Removed {
					selected = connection
				}
			}
			current = parent
		}
		if selected == nil {
			for i := range snapshot.Connections {
				connection := &snapshot.Connections[i]
				if connection.Target == child.ID && connection.Manager == 0 {
					selected = connection
					break
				}
			}
		}
		detail := WorkspaceDeletionControl{WorkspaceName: child.Name, Kind: "connections", Resource: "instance_default", Effect: "fallback"}
		if selected != nil {
			detail.Resource, detail.Value, detail.Source, detail.Effect = selected.Provider, selected.Sender, selected.Source, "retained"
		}
		snapshot.Controls = append(snapshot.Controls, deletionControlState{WorkspaceDeletionControl: detail, Target: child.ID, Visible: visible})
	}
	kept := snapshot.Connections[:0]
	for _, connection := range snapshot.Connections {
		if connection.Target != actor.WorkspaceID && !affected[connection.Target] {
			continue
		}
		kept = append(kept, connection)
	}
	snapshot.Connections = kept
	sources := make(map[WorkspaceID]bool)
	for _, connection := range snapshot.Connections {
		if connection.Manager == 0 || sources[connection.Manager] {
			continue
		}
		sources[connection.Manager] = true
		var source deletionConnectionState
		source.Target = connection.Manager
		err := s.queryRow(ctx, tx, `SELECT provider, sender_address, updated_at, host, username, encrypted_password, encrypted_account_token, port, secret_key_version, account_secret_key_version, sender_name, sender_domain_status FROM workspace_email_settings WHERE workspace_id = ?`, connection.Manager).Scan(&source.Provider, &source.Sender, &source.Updated, &source.Host, &source.Username, &source.Password, &source.AccountToken, &source.Port, &source.PasswordVersion, &source.AccountVersion, &source.SenderName, &source.DomainStatus)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			snapshot.SourceSettings = append(snapshot.SourceSettings, source)
		}
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT deletion_consequence_review`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `RELEASE SAVEPOINT deletion_consequence_review`)
	return err
}

func visibleDeletionControls(snapshot deletionSnapshot) []WorkspaceDeletionControl {
	var result []WorkspaceDeletionControl
	for _, control := range snapshot.Controls {
		if control.Visible {
			result = append(result, control.WorkspaceDeletionControl)
		}
	}
	for _, connection := range snapshot.Connections {
		if connection.Target == snapshot.WorkspaceID {
			result = append(result, WorkspaceDeletionControl{WorkspaceName: snapshot.WorkspaceName, Kind: "connections", Resource: connection.Provider, Value: connection.Sender, Source: connection.Source, Effect: "unavailable"})
			continue
		}
		for _, child := range snapshot.Children {
			if child.ID != connection.Target || child.Deleted || !connection.Removed {
				continue
			}
			for _, control := range snapshot.Controls {
				if control.Target == child.ID && control.Kind == "authority" && control.Resource == "connections" && control.Visible {
					result = append(result, WorkspaceDeletionControl{WorkspaceName: child.Name, Kind: "connections", Resource: connection.Provider, Value: connection.Sender, Source: connection.Source, Effect: "removed"})
				}
			}
		}
	}
	return result
}
