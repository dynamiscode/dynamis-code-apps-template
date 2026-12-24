package engagement

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// WorkspaceHome is the permission-aware resume-dashboard read. Each section
// degrades independently: a section is available only when the actor holds
// every read that section surfaces, and row-level resource predicates still
// apply within an available section. Only client timeline entries and
// engagement stage moves are activity sources — never audit, account, or
// transaction rows.
type WorkspaceHome struct {
	WorkspaceName     string
	Permissions       []string
	OverdueCount      int
	TodayCount        int
	ActionsAvailable  bool
	DueActions        []HomeAction
	StagesAvailable   bool
	Stages            []HomeStage
	ActivityAvailable bool
	Activity          []HomeActivity
}

type HomeAction struct {
	ClientID       clients.ClientID
	ClientName     string
	EngagementID   ID
	EngagementName string
	Text           string
	DueDate        string
	Overdue        bool
}

type HomeStage struct {
	Stage Stage
	Count *int
}

type HomeActivity struct {
	Kind           string
	ClientID       *clients.ClientID
	ClientName     string
	EngagementID   *ID
	EngagementName string
	Type           string
	Text           string
	FromStageName  string
	ToStageName    string
	CreatedAt      string
}

func (s *Service) WorkspaceHome(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (WorkspaceHome, error) {
	today := time.Now().UTC().Format("2006-01-02")
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return WorkspaceHome{}, err
	}
	defer tx.Rollback()

	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return WorkspaceHome{}, err
	}
	var workspaceName string
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT name FROM workspaces WHERE id = ?`), workspaceID).Scan(&workspaceName); err != nil {
		return WorkspaceHome{}, err
	}
	permissions := make([]string, 0, len(current.Permissions))
	for permission, allowed := range current.Permissions {
		if allowed {
			permissions = append(permissions, string(permission))
		}
	}
	sort.Strings(permissions)
	plans, err := s.auth.PlanResourceAccessesInTx(ctx, tx, current, workspaceID, []identity.Permission{"engagements:read", "clients:read", "engagement_stages:read"})
	if err != nil {
		return WorkspaceHome{}, err
	}
	engPlan, engAllowed := plans["engagements:read"]
	clientPlan, clientAllowed := plans["clients:read"]
	_, stageAllowed := plans["engagement_stages:read"]
	actionsAvailable := engAllowed && clientAllowed
	ep, ea := engagementPredicate(engPlan, "e")
	cp, ca := clientPredicate(clientPlan, "c")
	if !engAllowed {
		ep, ea = "1 = 0", nil
	}
	if !clientAllowed {
		cp, ca = "1 = 0", nil
	}

	result := WorkspaceHome{
		WorkspaceName:     workspaceName,
		Permissions:       permissions,
		ActionsAvailable:  actionsAvailable,
		StagesAvailable:   stageAllowed,
		ActivityAvailable: clientAllowed,
		DueActions:        []HomeAction{},
		Stages:            []HomeStage{},
		Activity:          []HomeActivity{},
	}

	if actionsAvailable {
		query := `SELECT COALESCE(SUM(CASE WHEN a.due_date <> '' AND a.due_date < ? THEN 1 ELSE 0 END), 0), COALESCE(SUM(CASE WHEN a.due_date = ? THEN 1 ELSE 0 END), 0) FROM engagement_next_actions a JOIN engagements e ON e.workspace_id = a.workspace_id AND e.id = a.engagement_id JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id JOIN engagement_stages s ON s.workspace_id = e.workspace_id AND s.id = e.stage_id WHERE a.workspace_id = ? AND s.kind = 'open' AND ` + ep + ` AND ` + cp
		args := append([]any{today, today, workspaceID}, ea...)
		args = append(args, ca...)
		if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, query), args...).Scan(&result.OverdueCount, &result.TodayCount); err != nil {
			return WorkspaceHome{}, err
		}
		for _, preview := range []struct {
			operator string
			overdue  bool
		}{{"<", true}, {"=", false}} {
			if len(result.DueActions) >= 5 {
				break
			}
			query := `SELECT c.id, c.display_name, e.id, e.name, a.action_text, a.due_date FROM engagement_next_actions a JOIN engagements e ON e.workspace_id = a.workspace_id AND e.id = a.engagement_id JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id JOIN engagement_stages s ON s.workspace_id = e.workspace_id AND s.id = e.stage_id WHERE a.workspace_id = ? AND s.kind = 'open' AND a.due_date <> '' AND a.due_date ` + preview.operator + ` ? AND ` + ep + ` AND ` + cp + ` ORDER BY a.due_date, e.id LIMIT ?`
			args := append([]any{workspaceID, today}, ea...)
			args = append(args, ca...)
			args = append(args, 5-len(result.DueActions))
			rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
			if err != nil {
				return WorkspaceHome{}, err
			}
			for rows.Next() {
				var entry HomeAction
				entry.Overdue = preview.overdue
				if err := rows.Scan(&entry.ClientID, &entry.ClientName, &entry.EngagementID, &entry.EngagementName, &entry.Text, &entry.DueDate); err != nil {
					rows.Close()
					return WorkspaceHome{}, err
				}
				result.DueActions = append(result.DueActions, entry)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return WorkspaceHome{}, err
			}
			if err := rows.Close(); err != nil {
				return WorkspaceHome{}, err
			}
		}
	}

	if result.StagesAvailable {
		var query string
		var args []any
		if actionsAvailable {
			// Counts follow Dashboard semantics: only engagements whose
			// client the actor may read are counted.
			query = `SELECT s.id, s.name, s.kind, s.archived_at IS NOT NULL, COUNT(e.id) FROM engagement_stages s LEFT JOIN (engagements e JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id AND ` + cp + `) ON e.workspace_id = s.workspace_id AND e.stage_id = s.id AND ` + ep + ` WHERE s.workspace_id = ? AND s.kind = 'open' GROUP BY s.id, s.name, s.kind, s.archived_at, s.position ORDER BY s.position, s.id`
			args = append(args, ca...)
			args = append(args, ea...)
			args = append(args, workspaceID)
		} else {
			query = `SELECT s.id, s.name, s.kind, s.archived_at IS NOT NULL, NULL FROM engagement_stages s WHERE s.workspace_id = ? AND s.kind = 'open' ORDER BY s.position, s.id`
			args = []any{workspaceID}
		}
		rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
		if err != nil {
			return WorkspaceHome{}, err
		}
		for rows.Next() {
			var entry HomeStage
			var count sql.NullInt64
			if err := rows.Scan(&entry.Stage.ID, &entry.Stage.Name, &entry.Stage.Kind, &entry.Stage.Archived, &count); err != nil {
				rows.Close()
				return WorkspaceHome{}, err
			}
			if count.Valid {
				value := int(count.Int64)
				entry.Count = &value
			}
			result.Stages = append(result.Stages, entry)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return WorkspaceHome{}, err
		}
		if err := rows.Close(); err != nil {
			return WorkspaceHome{}, err
		}
	}

	var activity []HomeActivity
	if clientAllowed {
		query := `SELECT t.client_id, c.display_name, t.entry_type, t.text, t.created_at FROM client_timeline_entries t JOIN clients c ON c.workspace_id = t.workspace_id AND c.id = t.client_id WHERE t.workspace_id = ? AND ` + cp + ` ORDER BY t.created_at DESC, t.id DESC LIMIT 5`
		args := append([]any{workspaceID}, ca...)
		rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
		if err != nil {
			return WorkspaceHome{}, err
		}
		for rows.Next() {
			var entry HomeActivity
			var clientID clients.ClientID
			if err := rows.Scan(&clientID, &entry.ClientName, &entry.Type, &entry.Text, &entry.CreatedAt); err != nil {
				rows.Close()
				return WorkspaceHome{}, err
			}
			entry.Kind = "client_timeline"
			entry.ClientID = &clientID
			activity = append(activity, entry)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return WorkspaceHome{}, err
		}
		if err := rows.Close(); err != nil {
			return WorkspaceHome{}, err
		}
	}
	if actionsAvailable {
		query := `SELECT h.engagement_id, e.name, c.id, c.display_name, h.created_at, fs.name, ts.name FROM engagement_stage_history h JOIN engagements e ON e.workspace_id = h.workspace_id AND e.id = h.engagement_id JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id JOIN engagement_stages fs ON fs.workspace_id = h.workspace_id AND fs.id = h.from_stage_id JOIN engagement_stages ts ON ts.workspace_id = h.workspace_id AND ts.id = h.to_stage_id WHERE h.workspace_id = ? AND ` + ep + ` AND ` + cp + ` ORDER BY h.created_at DESC, h.id DESC LIMIT 5`
		args := append([]any{workspaceID}, ea...)
		args = append(args, ca...)
		rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
		if err != nil {
			return WorkspaceHome{}, err
		}
		for rows.Next() {
			var entry HomeActivity
			var engagementID ID
			var clientID clients.ClientID
			if err := rows.Scan(&engagementID, &entry.EngagementName, &clientID, &entry.ClientName, &entry.CreatedAt, &entry.FromStageName, &entry.ToStageName); err != nil {
				rows.Close()
				return WorkspaceHome{}, err
			}
			entry.Kind = "engagement_move"
			entry.Type = "stage_move"
			entry.EngagementID = &engagementID
			entry.ClientID = &clientID
			activity = append(activity, entry)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return WorkspaceHome{}, err
		}
		if err := rows.Close(); err != nil {
			return WorkspaceHome{}, err
		}
	}
	sort.SliceStable(activity, func(i, j int) bool { return activity[i].CreatedAt > activity[j].CreatedAt })
	if len(activity) > 5 {
		activity = activity[:5]
	}
	if activity != nil {
		result.Activity = activity
	}
	if err := tx.Commit(); err != nil {
		return WorkspaceHome{}, err
	}
	return result, nil
}
