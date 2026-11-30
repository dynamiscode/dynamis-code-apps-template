package webhooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func (s *Service) authorityStatus(ctx context.Context, workspace identity.WorkspaceID, webhookID WebhookID) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var user identity.UserID
	var token identity.APITokenID
	var scopes string
	var revoked, expires sql.NullString
	err = s.queryRow(ctx, tx, `
		SELECT a.user_id, a.token_id, a.scopes, t.revoked_at, t.expires_at
		FROM webhook_authority a JOIN api_tokens t ON t.id = a.token_id
		WHERE a.webhook_id = ? AND t.user_id = a.user_id AND t.workspace_id = ?
	`, webhookID, workspace).Scan(&user, &token, &scopes, &revoked, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "missing", nil
	}
	if err != nil {
		return "", err
	}
	if revoked.Valid {
		return "revoked", nil
	}
	expiry, err := optionalTime(expires)
	if err != nil {
		return "", err
	}
	if expiry != nil && !expiry.After(time.Now()) {
		return "expired", nil
	}
	actor, err := s.auth.BackgroundPrincipalWithCeilingInTx(ctx, tx, workspace, user, token, scopes)
	if err == nil {
		_, err = s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	}
	if errors.Is(err, identity.ErrForbidden) {
		return "forbidden", nil
	}
	if err != nil {
		return "", err
	}
	return "active", nil
}

type deletedClientAuthority struct {
	ClientID  int64 `json:"clientId"`
	CreatorID int64 `json:"creatorId"`
}

// authorizedPayload rechecks the designated credential and the event's current visibility.
func (s *Service) authorizedPayload(ctx context.Context, workspace identity.WorkspaceID, webhookID int64, payload string) (string, error) {
	var envelope struct {
		Type          string                  `json:"type"`
		Data          json.RawMessage         `json:"data"`
		DeletedClient *deletedClientAuthority `json:"_deletedClient"`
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
	if envelope.Type == "client.deleted" {
		if envelope.DeletedClient == nil || envelope.DeletedClient.ClientID != clientID {
			return "", identity.ErrForbidden
		}
		creator = identity.UserID(envelope.DeletedClient.CreatorID)
	} else {
		err = s.queryRow(ctx, tx, `SELECT COALESCE(created_by_user_id, 0) FROM clients WHERE workspace_id = ? AND id = ?`, workspace, clientID).Scan(&creator)
	}
	if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		return "", identity.ErrForbidden
	}
	_, fieldsErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "client_fields:read")
	if fieldsErr != nil || envelope.DeletedClient != nil {
		if fieldsErr != nil {
			delete(data, "customValues")
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			return "", err
		}
		delete(fields, "_deletedClient")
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
