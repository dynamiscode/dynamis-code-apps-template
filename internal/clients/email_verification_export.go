package clients

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type customerGrantExport struct {
	ClientID   string         `json:"clientId"`
	Email      string         `json:"email"`
	Evidence   string         `json:"evidence"`
	CreatedAt  string         `json:"createdAt"`
	ExpiresAt  string         `json:"expiresAt"`
	AcceptedAt sql.NullString `json:"-"`
	RevokedAt  sql.NullString `json:"-"`
}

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
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	grants := make([]map[string]any, 0)
	grantArgs := append([]any{workspace}, args[1:len(args)-1]...)
	grantArgs = append(grantArgs, limit-len(values))
	grantRows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT g.client_id, g.email, g.evidence, g.created_at, g.expires_at, g.accepted_at, g.revoked_at, g.attested_by, g.user_id,
		EXISTS (SELECT 1 FROM workspace_members m WHERE m.workspace_id = g.workspace_id AND m.user_id = g.attested_by),
		EXISTS (SELECT 1 FROM workspace_members m WHERE m.workspace_id = g.workspace_id AND m.user_id = g.user_id)
		FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id WHERE g.workspace_id = ? AND `+predicate+` ORDER BY g.created_at, g.token_hash LIMIT ?`), grantArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer grantRows.Close()
	for grantRows.Next() {
		var client ClientID
		var value customerGrantExport
		var attestedBy, acceptedBy sql.NullInt64
		var attesterMember, accepterMember bool
		if err := grantRows.Scan(&client, &value.Email, &value.Evidence, &value.CreatedAt, &value.ExpiresAt, &value.AcceptedAt, &value.RevokedAt, &attestedBy, &acceptedBy, &attesterMember, &accepterMember); err != nil {
			return nil, 0, err
		}
		row := map[string]any{"clientId": client.String(), "email": value.Email, "evidence": value.Evidence, "createdAt": value.CreatedAt, "expiresAt": value.ExpiresAt}
		if attestedBy.Valid && (readMembers && attesterMember || identity.UserID(attestedBy.Int64) == actor.UserID) {
			row["attestedBy"] = identity.UserID(attestedBy.Int64)
		}
		if acceptedBy.Valid && (readMembers && accepterMember || identity.UserID(acceptedBy.Int64) == actor.UserID) {
			row["acceptedBy"] = identity.UserID(acceptedBy.Int64)
		}
		if value.AcceptedAt.Valid {
			row["acceptedAt"] = value.AcceptedAt.String
		}
		if value.RevokedAt.Valid {
			row["revokedAt"] = value.RevokedAt.String
		}
		grants = append(grants, row)
	}
	if err := grantRows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"clientEmailVerificationHistory": values, "customerGrants": grants}, len(values) + len(grants), nil
}
