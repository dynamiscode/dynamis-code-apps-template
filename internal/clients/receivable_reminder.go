package clients

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// ReceivableReminderRecipientTx previews the address without queuing a delivery.
func (s *Service) ReceivableReminderRecipientTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ClientID, now time.Time) (string, string, error) {
	client, err := s.preferenceClient(ctx, tx, actor, workspace, id, "communication_preferences:read")
	if err != nil {
		return "", "", err
	}
	snapshot, reason, err := s.emailDispatchSnapshotTx(ctx, tx, workspace, id, client, EmailDispatchPurposeOperational, EmailDispatchTemplateReceivableReminder, now)
	if err != nil || reason != "" {
		return "", reason, err
	}
	if snapshot.Preference.Decision != "granted" {
		return "", "grant-unconfirmed", nil
	}
	return snapshot.Recipient, "", nil
}
