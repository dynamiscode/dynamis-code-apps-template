package clients

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type emailVerificationExport struct {
	ClientID    string           `json:"clientId"`
	Email       string           `json:"email"`
	Method      string           `json:"method"`
	ActorUserID *identity.UserID `json:"actorUserId,omitempty"`
	Evidence    string           `json:"evidence,omitempty"`
	CreatedAt   time.Time        `json:"createdAt"`
}

// ExportSection contributes authorized verification history without challenge codes or hashes.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	values := make([]emailVerificationExport, 0)
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, clientRead)
	if err != nil {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, clientRead)
	}
	if err != nil {
		return map[string]any{"clientEmailVerificationHistory": values}, 0, nil
	}
	predicate, args := clientPredicate(plan)
	args = append([]any{workspace}, args...)
	args = append(args, limit)
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspace)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT h.client_id, h.email, h.method, h.actor_user_id, h.evidence, h.created_at FROM client_email_verification_history h JOIN clients c ON c.workspace_id = h.workspace_id AND c.id = h.client_id WHERE h.workspace_id = ? AND `+predicate+` ORDER BY h.id LIMIT ?`), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var value emailVerificationExport
		var client ClientID
		var user sql.NullInt64
		var created string
		if err := rows.Scan(&client, &value.Email, &value.Method, &user, &value.Evidence, &created); err != nil {
			return nil, 0, err
		}
		value.ClientID = client.String()
		value.CreatedAt, err = time.Parse(emailVerificationTimeLayout, created)
		if err != nil {
			return nil, 0, err
		}
		if user.Valid && (readMembers || identity.UserID(user.Int64) == actor.UserID) {
			id := identity.UserID(user.Int64)
			value.ActorUserID = &id
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"clientEmailVerificationHistory": values}, len(values), nil
}
