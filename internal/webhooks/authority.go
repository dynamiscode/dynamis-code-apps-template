package webhooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// authorizedPayload rechecks the designated credential and the event's current visibility.
func (s *Service) authorizedPayload(ctx context.Context, workspace identity.WorkspaceID, webhookID int64, payload string) (string, error) {
	var envelope struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	var data map[string]json.RawMessage
	if json.Unmarshal([]byte(payload), &envelope) != nil || json.Unmarshal(envelope.Data, &data) != nil {
		return "", identity.ErrForbidden
	}
	var shortID string
	if json.Unmarshal(data["id"], &shortID) != nil {
		return "", identity.ErrForbidden
	}
	clientID, err := id.DecodeKey(id.TypeClient, shortID)
	if err != nil || clientID <= 0 {
		return "", identity.ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var user identity.UserID
	var token identity.APITokenID
	var scopes string
	if err := s.queryRow(ctx, tx, `SELECT user_id, token_id, scopes FROM webhook_authority WHERE webhook_id = ?`, webhookID).Scan(&user, &token, &scopes); err != nil {
		return "", identity.ErrForbidden
	}
	actor, err := s.auth.BackgroundPrincipalWithCeilingInTx(ctx, tx, workspace, user, token, scopes)
	if err != nil {
		return "", err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return "", err
	}
	var creator identity.UserID
	err = s.queryRow(ctx, tx, `SELECT COALESCE(created_by_user_id, 0) FROM clients WHERE workspace_id = ? AND id = ?`, workspace, clientID).Scan(&creator)
	if err != nil && !(err == sql.ErrNoRows && envelope.Type == "client.deleted" && plan.Allows(identity.ResourceAttributes{})) {
		return "", identity.ErrForbidden
	}
	if err == nil && !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		return "", identity.ErrForbidden
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "client_fields:read"); err != nil {
		delete(data, "customValues")
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			return "", err
		}
		fields["data"], err = json.Marshal(data)
		if err != nil {
			return "", err
		}
		filtered, err := json.Marshal(fields)
		if err != nil {
			return "", err
		}
		payload = string(filtered)
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return payload, nil
}

func (s *Service) auditDelivery(ctx context.Context, workspace identity.WorkspaceID, webhookID int64, outcome string) error {
	var user identity.UserID
	var token identity.APITokenID
	if err := s.queryRow(ctx, s.db, `SELECT user_id, token_id FROM webhook_authority WHERE webhook_id = ?`, webhookID).Scan(&user, &token); err != nil {
		return err
	}
	return s.auth.RecordAudit(ctx, identity.AuditEvent{
		EventType: "webhook.delivery", ActorUserID: user, AuthMethod: "api_token",
		WorkspaceID: workspace, TargetType: "webhook", TargetKey: webhookID,
		Action: "webhook.deliver", Outcome: outcome,
		Metadata: metadata(map[string]any{"credentialId": token.String()}), CreatedAt: time.Now().UTC(),
	})
}

func (s *Service) authorizeDeliveryRead(ctx context.Context, workspace identity.WorkspaceID, webhookID, deliveryID int64) (string, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var user identity.UserID
	var token identity.APITokenID
	var scopes string
	if err := s.queryRow(ctx, tx, `SELECT user_id, token_id, scopes FROM webhook_authority WHERE webhook_id = ?`, webhookID).Scan(&user, &token, &scopes); err != nil {
		return "", err
	}
	actor, err := s.auth.BackgroundPrincipalWithCeilingInTx(ctx, tx, workspace, user, token, scopes)
	if err != nil {
		return "", err
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read"); err != nil {
		return "", err
	}
	var payload string
	if err := s.queryRow(ctx, tx, `SELECT payload FROM webhook_deliveries WHERE id = ? AND webhook_id = ? AND status = 'pending'`, deliveryID, webhookID).Scan(&payload); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return payload, nil
}
