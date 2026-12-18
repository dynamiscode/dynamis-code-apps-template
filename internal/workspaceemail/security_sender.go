package workspaceemail

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

// SecuritySenderFor resolves only an explicit workspace Resend configuration.
// It never falls back to the instance sender or another workspace provider.
func (s *Service) SecuritySenderFor(ctx context.Context, workspaceID identity.WorkspaceID) (appmail.Sender, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row, control, found, err := s.managedRows(ctx, tx, workspaceID, 0)
	if err != nil {
		return nil, err
	}
	if !found {
		row, found, err = s.loadFrom(ctx, tx, workspaceID)
		if err != nil {
			return nil, err
		}
	}
	if !found || row.Provider != ProviderResend {
		return nil, appmail.ErrNotConfigured
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	secret, err := s.secrets.Open(row.keyVersion, row.ciphertext)
	if err != nil {
		return nil, s.managedResolutionError(ctx, workspaceID, control.ManagerID, row.updatedAt, ErrUnreadable)
	}
	sender, err := appmail.NewResend(s.resendBase, secret, row.SenderAddress, row.SenderName)
	if err != nil {
		return nil, s.managedResolutionError(ctx, workspaceID, control.ManagerID, row.updatedAt, ErrInvalidInput)
	}
	return s.wrapManagedSender(sender, workspaceID, control.ManagerID, row.updatedAt), nil
}
