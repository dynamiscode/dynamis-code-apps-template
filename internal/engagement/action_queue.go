package engagement

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type ActionQueueFilter string

const (
	ActionQueueUrgent    ActionQueueFilter = ""
	ActionQueueOverdue   ActionQueueFilter = "overdue"
	ActionQueueToday     ActionQueueFilter = "today"
	ActionQueueUpcoming  ActionQueueFilter = "upcoming"
	ActionQueueUndated   ActionQueueFilter = "undated"
	ActionQueueCompleted ActionQueueFilter = "completed"
)

type ActionQueueOptions struct {
	Filter ActionQueueFilter
	// OwnerID nil includes all owners; a pointer to zero selects unassigned actions.
	OwnerID     *identity.UserID
	Page, Limit int
}

type ActionQueueEntry struct {
	ClientID       clients.ClientID
	ClientName     string
	EngagementID   ID
	EngagementName string
	StageID        StageID
	Action         NextAction
	OwnerEmail     string
	HistoryID      int64
	CompletedAt    string
}

type ActionQueuePage struct {
	Entries []ActionQueueEntry
	HasMore bool
}

// ListActionQueue returns a bounded workspace-scoped page using the workspace's local date.
func (s *Service) ListActionQueue(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, options ActionQueueOptions) (ActionQueuePage, error) {
	if options.Page < 1 || options.Page > 1000000 || options.Limit < 1 || options.Limit > 100 || (options.OwnerID != nil && *options.OwnerID < 0) {
		return ActionQueuePage{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ActionQueuePage{}, err
	}
	defer tx.Rollback()
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "engagements:read")
	if err != nil {
		return ActionQueuePage{}, err
	}
	var zone string
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT time_zone FROM workspaces WHERE id = ?`), workspaceID).Scan(&zone); err != nil {
		return ActionQueuePage{}, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return ActionQueuePage{}, err
	}
	today := time.Now().In(location).Format("2006-01-02")
	condition := ""
	args := []any{workspaceID}
	switch options.Filter {
	case ActionQueueUrgent:
		condition = "s.kind = 'open' AND a.due_date <> '' AND a.due_date <= ?"
		args = append(args, today)
	case ActionQueueOverdue:
		condition = "s.kind = 'open' AND a.due_date <> '' AND a.due_date < ?"
		args = append(args, today)
	case ActionQueueToday:
		condition = "s.kind = 'open' AND a.due_date = ?"
		args = append(args, today)
	case ActionQueueUpcoming:
		condition = "a.due_date > ?"
		args = append(args, today)
	case ActionQueueUndated:
		condition = "a.due_date = ''"
	case ActionQueueCompleted:
		condition = "a.outcome = 'completed'"
	default:
		return ActionQueuePage{}, ErrInvalidInput
	}
	table, extra, order := "engagement_next_actions", "a.version, 0, ''", "a.due_date, e.id"
	if options.Filter == ActionQueueCompleted {
		table, extra, order = "engagement_action_history", "e.action_version, a.id, a.created_at", "a.created_at DESC, a.id DESC"
	}
	memberPlan, memberErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, identity.MembersRead)
	readMembers := memberErr == nil && memberPlan.Allows(identity.ResourceAttributes{})
	if options.OwnerID != nil {
		switch {
		case readMembers || *options.OwnerID == actor.UserID:
			condition += " AND COALESCE(a.owner_id, 0) = ?"
			args = append(args, *options.OwnerID)
		case *options.OwnerID == 0:
			condition += " AND COALESCE(a.owner_id, 0) <> ?"
			args = append(args, actor.UserID)
		default:
			condition += " AND 1 = 0"
		}
	}
	predicate, predicateArgs := engagementPredicate(plan, "e")
	clientPlan, _ := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "clients:read")
	clientAccess, clientArgs := clientPredicate(clientPlan, "c")
	queryArgs := append([]any{}, clientArgs...)
	queryArgs = append(queryArgs, clientArgs...)
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, predicateArgs...)
	queryArgs = append(queryArgs, options.Limit+1, (options.Page-1)*options.Limit)
	args = queryArgs
	query := `SELECT CASE WHEN ` + clientAccess + ` THEN c.id ELSE 0 END, CASE WHEN ` + clientAccess + ` THEN c.display_name ELSE '' END, e.id, e.name, e.stage_id, a.action_text, a.due_date, COALESCE(a.owner_id, 0), COALESCE(u.email, ''), ` + extra + ` FROM ` + table + ` a JOIN engagements e ON e.workspace_id = a.workspace_id AND e.id = a.engagement_id JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id JOIN engagement_stages s ON s.workspace_id = e.workspace_id AND s.id = e.stage_id LEFT JOIN users u ON u.id = a.owner_id WHERE a.workspace_id = ? AND ` + condition + ` AND ` + predicate + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return ActionQueuePage{}, err
	}
	page := ActionQueuePage{Entries: []ActionQueueEntry{}}
	for rows.Next() {
		var entry ActionQueueEntry
		if err := rows.Scan(&entry.ClientID, &entry.ClientName, &entry.EngagementID, &entry.EngagementName, &entry.StageID, &entry.Action.Text, &entry.Action.DueDate, &entry.Action.OwnerID, &entry.OwnerEmail, &entry.Action.Version, &entry.HistoryID, &entry.CompletedAt); err != nil {
			rows.Close()
			return ActionQueuePage{}, err
		}
		if !readMembers && entry.Action.OwnerID != actor.UserID {
			entry.Action.OwnerID = 0
			entry.OwnerEmail = ""
		}
		page.Entries = append(page.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ActionQueuePage{}, err
	}
	if err := rows.Close(); err != nil {
		return ActionQueuePage{}, err
	}
	if len(page.Entries) > options.Limit {
		page.HasMore = true
		page.Entries = page.Entries[:options.Limit]
	}
	if err := tx.Commit(); err != nil {
		return ActionQueuePage{}, err
	}
	return page, nil
}
