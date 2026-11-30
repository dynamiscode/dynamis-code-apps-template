package portability

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type EngagementStage struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	Position   int64      `json:"position"`
	ArchivedAt *time.Time `json:"archivedAt"`
}

type EngagementRecord struct {
	ID                string           `json:"id"`
	ClientID          string           `json:"clientId"`
	StageID           string           `json:"stageId"`
	Name              *string          `json:"name"`
	Notes             string           `json:"notes"`
	QuoteStatus       string           `json:"quoteStatus"`
	QuoteAmount       string           `json:"quoteAmount"`
	QuoteDateSent     string           `json:"quoteDateSent"`
	AssigneeID        *identity.UserID `json:"assigneeId"`
	AgreementRecorded bool             `json:"agreementRecorded"`
	AgreementFileID   *string          `json:"agreementFileId"`
}

type EngagementNextAction struct {
	EngagementID string           `json:"engagementId"`
	Text         string           `json:"text"`
	DueDate      string           `json:"dueDate"`
	OwnerID      *identity.UserID `json:"ownerId"`
	Version      int64            `json:"version"`
}

type EngagementActionHistory struct {
	EngagementID string           `json:"engagementId"`
	Text         string           `json:"text"`
	DueDate      string           `json:"dueDate"`
	OwnerID      *identity.UserID `json:"ownerId"`
	ActorUserID  *identity.UserID `json:"actorUserId"`
	Outcome      string           `json:"outcome"`
	CreatedAt    time.Time        `json:"createdAt"`
}

type EngagementStageHistory struct {
	EngagementID string          `json:"engagementId"`
	ActorUserID  identity.UserID `json:"actorUserId"`
	FromStageID  string          `json:"fromStageId"`
	ToStageID    string          `json:"toStageId"`
	CreatedAt    time.Time       `json:"createdAt"`
}

func engagementExportFilter(clients, engagements identity.ResourceAccessPlan) (string, []any) {
	predicate := func(plan identity.ResourceAccessPlan, column string, allowed identity.RoleCondition) (string, []any) {
		var alternatives []string
		var args []any
		for _, grant := range plan.Grants {
			var conditions []string
			valid := plan.UserID != 0
			for _, condition := range grant {
				if condition != allowed {
					valid = false
					break
				}
				conditions = append(conditions, column+" = ?")
			}
			if !valid {
				continue
			}
			if len(conditions) == 0 {
				return "1 = 1", nil
			}
			alternatives = append(alternatives, "("+strings.Join(conditions, " AND ")+")")
			for range conditions {
				args = append(args, plan.UserID)
			}
		}
		if len(alternatives) == 0 {
			return "1 = 0", nil
		}
		return "(" + strings.Join(alternatives, " OR ") + ")", args
	}
	clientFilter, clientArgs := predicate(clients, "c.created_by_user_id", identity.RoleConditionCreatedByCurrentMember)
	engagementFilter, engagementArgs := predicate(engagements, "e.assignee_id", identity.RoleConditionAssignedToCurrentMember)
	return `SELECT e.id FROM engagements e JOIN clients c ON c.id = e.client_id AND c.workspace_id = e.workspace_id WHERE ` + clientFilter + ` AND ` + engagementFilter, append(clientArgs, engagementArgs...)
}

func (s *Service) engagementStageHistory(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, filter string, args []any) ([]EngagementStageHistory, error) {
	queryArgs := append(append([]any{workspaceID}, args...), s.maxRecords+1)
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT engagement_id, actor_user_id, from_stage_id, to_stage_id, created_at FROM engagement_stage_history WHERE workspace_id = ? AND engagement_id IN (`+filter+`) ORDER BY id LIMIT ?`), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EngagementStageHistory{}
	for rows.Next() {
		var value EngagementStageHistory
		var engagement, from, to int64
		var created string
		if err := rows.Scan(&engagement, &value.ActorUserID, &from, &to, &created); err != nil {
			return nil, err
		}
		value.EngagementID = id.EncodeKey(id.TypeEngagement, engagement)
		value.FromStageID = id.EncodeKey(id.TypeEngagementStage, from)
		value.ToStageID = id.EncodeKey(id.TypeEngagementStage, to)
		value.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) engagementNextActions(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, filter string, args []any) ([]EngagementNextAction, error) {
	queryArgs := append(append([]any{workspaceID}, args...), s.maxRecords+1)
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT engagement_id, action_text, due_date, owner_id, version FROM engagement_next_actions WHERE workspace_id = ? AND engagement_id IN (`+filter+`) ORDER BY engagement_id LIMIT ?`), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EngagementNextAction{}
	for rows.Next() {
		var value EngagementNextAction
		var key int64
		var owner sql.NullInt64
		if err := rows.Scan(&key, &value.Text, &value.DueDate, &owner, &value.Version); err != nil {
			return nil, err
		}
		value.EngagementID = id.EncodeKey(id.TypeEngagement, key)
		if owner.Valid {
			user := identity.UserID(owner.Int64)
			value.OwnerID = &user
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) engagementActionHistory(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, filter string, args []any) ([]EngagementActionHistory, error) {
	queryArgs := append(append([]any{workspaceID}, args...), s.maxRecords+1)
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT engagement_id, action_text, due_date, owner_id, actor_user_id, outcome, created_at FROM engagement_action_history WHERE workspace_id = ? AND engagement_id IN (`+filter+`) ORDER BY id LIMIT ?`), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EngagementActionHistory{}
	for rows.Next() {
		var value EngagementActionHistory
		var key int64
		var owner, actor sql.NullInt64
		var created string
		if err := rows.Scan(&key, &value.Text, &value.DueDate, &owner, &actor, &value.Outcome, &created); err != nil {
			return nil, err
		}
		value.EngagementID = id.EncodeKey(id.TypeEngagement, key)
		if owner.Valid {
			user := identity.UserID(owner.Int64)
			value.OwnerID = &user
		}
		if actor.Valid {
			user := identity.UserID(actor.Int64)
			value.ActorUserID = &user
		}
		value.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) engagementStages(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) ([]EngagementStage, error) {
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id, name, kind, position, archived_at FROM engagement_stages WHERE workspace_id = ? ORDER BY position, id LIMIT ?`), workspaceID, s.maxRecords+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EngagementStage{}
	for rows.Next() {
		var stage EngagementStage
		var key int64
		var archived sql.NullString
		if err := rows.Scan(&key, &stage.Name, &stage.Kind, &stage.Position, &archived); err != nil {
			return nil, err
		}
		stage.ID = id.EncodeKey(id.TypeEngagementStage, key)
		if archived.Valid {
			value, err := parseTime(archived.String)
			if err != nil {
				return nil, err
			}
			stage.ArchivedAt = &value
		}
		result = append(result, stage)
	}
	return result, rows.Err()
}

func (s *Service) engagements(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, filter string, args []any) ([]EngagementRecord, error) {
	queryArgs := append(append([]any{workspaceID}, args...), s.maxRecords+1)
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id, client_id, stage_id, name, notes, quote_status, quote_amount, quote_date_sent, assignee_id, agreement_recorded, agreement_file_id FROM engagements WHERE workspace_id = ? AND id IN (`+filter+`) ORDER BY id LIMIT ?`), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EngagementRecord{}
	for rows.Next() {
		var value EngagementRecord
		var key, client, stage int64
		var name sql.NullString
		var assignee, file sql.NullInt64
		if err := rows.Scan(&key, &client, &stage, &name, &value.Notes, &value.QuoteStatus, &value.QuoteAmount, &value.QuoteDateSent, &assignee, &value.AgreementRecorded, &file); err != nil {
			return nil, err
		}
		value.ID = id.EncodeKey(id.TypeEngagement, key)
		value.ClientID = id.EncodeKey(id.TypeClient, client)
		value.StageID = id.EncodeKey(id.TypeEngagementStage, stage)
		if name.Valid {
			value.Name = &name.String
		}
		if assignee.Valid {
			user := identity.UserID(assignee.Int64)
			value.AssigneeID = &user
		}
		if file.Valid {
			fileID := id.EncodeKey(id.TypeFile, file.Int64)
			value.AgreementFileID = &fileID
		}
		result = append(result, value)
	}
	return result, rows.Err()
}
