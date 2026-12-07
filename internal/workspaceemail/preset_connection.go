package workspaceemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type presetConnection struct {
	WorkspaceID                                         identity.WorkspaceID
	Provider, SenderAddress, SenderName, Host, Username string
	Port                                                int
	Ciphertext                                          string
	KeyVersion                                          int
	AccountCiphertext                                   string
	AccountKeyVersion                                   int
	UpdatedAt                                           time.Time
}

func (s *Service) CapturePresetConnection(ctx context.Context, tx *sql.Tx, actor identity.Principal) ([]byte, error) {
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, actor.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil || (current.Role != identity.Owner && current.Role != identity.Admin) {
		return nil, identity.ErrForbidden
	}
	row, found, err := s.loadFrom(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, appmail.ErrNotConfigured
	}
	if _, err := s.validatePresetConnection(ctx, row); err != nil {
		return nil, err
	}
	return json.Marshal(presetConnection{
		WorkspaceID: actor.WorkspaceID, Provider: row.Provider, SenderAddress: row.SenderAddress,
		SenderName: row.SenderName, Host: row.Host, Port: row.Port, Username: row.Username,
		Ciphertext: row.ciphertext, KeyVersion: row.keyVersion, AccountCiphertext: row.accountCiphertext,
		AccountKeyVersion: row.accountKeyVersion, UpdatedAt: row.updatedAt,
	})
}

func (s *Service) DescribePresetConnection(snapshot []byte) (identity.PresetConnectionSummary, error) {
	var captured presetConnection
	if err := json.Unmarshal(snapshot, &captured); err != nil || captured.WorkspaceID == 0 || captured.UpdatedAt.IsZero() {
		return identity.PresetConnectionSummary{}, ErrInvalidInput
	}
	input := SaveInput{Provider: captured.Provider, SenderAddress: captured.SenderAddress, SenderName: captured.SenderName, Host: captured.Host, Port: captured.Port, Username: captured.Username}
	normalized, err := normalize(input)
	if err != nil || normalized != input || captured.Provider == "" {
		return identity.PresetConnectionSummary{}, ErrInvalidInput
	}
	return identity.PresetConnectionSummary{Provider: captured.Provider, SenderAddress: captured.SenderAddress, SenderName: captured.SenderName}, nil
}

func (s *Service) validatePresetConnection(ctx context.Context, row stored) (string, error) {
	input, err := normalize(row.SaveInput)
	if err != nil || input != row.SaveInput || row.Provider == "" ||
		(row.ciphertext == "" && (row.Provider != ProviderSMTP || row.Username != "")) ||
		(row.Provider == ProviderSMTP && row.Username == "" && row.ciphertext != "") ||
		(row.Provider == ProviderPostmark && row.accountCiphertext == "") ||
		(row.Provider != ProviderPostmark && row.accountCiphertext != "") {
		return "", ErrInvalidInput
	}
	return s.validateSnapshot(ctx, row)
}

func (s *Service) ApplyPresetConnection(ctx context.Context, tx *sql.Tx, actor identity.Principal, target identity.WorkspaceID, snapshot []byte, audit identity.AuditContext) error {
	if err := s.auth.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, identity.ManagementConnections); err != nil {
		return err
	}
	var captured presetConnection
	if err := json.Unmarshal(snapshot, &captured); err != nil || captured.WorkspaceID != actor.WorkspaceID || captured.UpdatedAt.IsZero() {
		return ErrInvalidInput
	}
	row := stored{SaveInput: SaveInput{Provider: captured.Provider, SenderAddress: captured.SenderAddress, SenderName: captured.SenderName, Host: captured.Host, Port: captured.Port, Username: captured.Username}, ciphertext: captured.Ciphertext, keyVersion: captured.KeyVersion, accountCiphertext: captured.AccountCiphertext, accountKeyVersion: captured.AccountKeyVersion, updatedAt: captured.UpdatedAt}
	status, err := s.validatePresetConnection(ctx, row)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = s.exec(ctx, tx, `INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id, managing_workspace_id) DO UPDATE SET provider = excluded.provider, sender_address = excluded.sender_address, sender_name = excluded.sender_name, host = excluded.host, port = excluded.port, username = excluded.username, encrypted_password = excluded.encrypted_password, secret_key_version = excluded.secret_key_version, encrypted_account_token = excluded.encrypted_account_token, account_secret_key_version = excluded.account_secret_key_version, sender_domain_status = excluded.sender_domain_status, source_updated_at = excluded.source_updated_at, updated_at = excluded.updated_at, delivery_failed = 0`, target, actor.WorkspaceID, row.Provider, row.SenderAddress, row.SenderName, row.Host, row.Port, row.Username, row.ciphertext, row.keyVersion, row.accountCiphertext, row.accountKeyVersion, status, stamp(row.updatedAt), stamp(now))
	if err != nil {
		return err
	}
	return s.managedAudit(ctx, tx, actor, target, "applied", audit, now)
}

func (s *Service) ResetPresetConnection(ctx context.Context, tx *sql.Tx, actor identity.Principal, target identity.WorkspaceID, audit identity.AuditContext) error {
	if err := s.auth.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, identity.ManagementConnections); err != nil {
		return err
	}
	_, _, managed, err := s.managedRows(ctx, tx, target, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if !managed {
		_, found, err := s.loadFrom(ctx, tx, target)
		if err != nil {
			return err
		}
		if !found && s.fallback == nil {
			return appmail.ErrNotConfigured
		}
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, target, actor.WorkspaceID); err != nil {
		return err
	}
	return s.managedAudit(ctx, tx, actor, target, "removed", audit, time.Now().UTC())
}
