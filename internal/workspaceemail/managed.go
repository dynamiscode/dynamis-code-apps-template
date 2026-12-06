package workspaceemail

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

var ErrManagedReviewStale = errors.New("managed connection review is no longer current")

type ConnectionSummary struct {
	Configured                          bool
	Provider, SenderAddress, SenderName string
	ManagerID                           identity.WorkspaceID
	ManagerName                         string
	Locked, InstanceDefault             bool
}

type ManagedView struct {
	Target                                             identity.WorkspaceID
	TargetName, ReviewToken                            string
	Effective, Local, Source, AfterApply, AfterRemoval ConnectionSummary
	Applied                                            *ConnectionSummary
	AppliedOutdated                                    bool
	DeliveryFailed                                     bool
}

func (s *Service) summary(row stored, found bool) ConnectionSummary {
	if !found {
		return ConnectionSummary{Configured: s.fallback != nil, InstanceDefault: s.fallback != nil}
	}
	return ConnectionSummary{Configured: true, Provider: row.Provider, SenderAddress: row.SenderAddress, SenderName: row.SenderName}
}

// managedRows walks the hierarchy in increasing precedence, omitting the specified manager.
func (s *Service) managedRows(ctx context.Context, tx *sql.Tx, target, omit identity.WorkspaceID) (stored, ConnectionSummary, bool, error) {
	workspace := target
	seen := map[identity.WorkspaceID]bool{}
	var selected stored
	var summary ConnectionSummary
	found := false
	for {
		if seen[workspace] {
			return stored{}, ConnectionSummary{}, false, identity.ErrForbidden
		}
		seen[workspace] = true
		var parent identity.WorkspaceID
		err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return stored{}, ConnectionSummary{}, false, err
		}
		if parent != omit {
			var r stored
			var updated, name string
			err = s.queryRow(ctx, tx, `SELECT c.provider, c.sender_address, c.sender_name, c.host, c.port, c.username, c.encrypted_password, c.secret_key_version, c.encrypted_account_token, c.account_secret_key_version, c.sender_domain_status, c.updated_at, w.name FROM managed_email_connections c JOIN workspaces w ON w.id = c.managing_workspace_id WHERE c.workspace_id = ? AND c.managing_workspace_id = ?`, target, parent).Scan(&r.Provider, &r.SenderAddress, &r.SenderName, &r.Host, &r.Port, &r.Username, &r.ciphertext, &r.keyVersion, &r.accountCiphertext, &r.accountKeyVersion, &r.domainStatus, &updated, &name)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return stored{}, ConnectionSummary{}, false, err
			}
			if err == nil {
				if err := s.auth.ManagedWorkspaceAuthorityInTx(ctx, tx, parent, target, identity.ManagementConnections); err == nil {
					r.updatedAt, _ = time.Parse(time.RFC3339Nano, updated)
					selected, summary, found = r, s.summary(r, true), true
					summary.ManagerID, summary.ManagerName, summary.Locked = parent, name, true
				} else if !errors.Is(err, identity.ErrForbidden) {
					return stored{}, ConnectionSummary{}, false, err
				}
			}
		}
		workspace = parent
	}
	return selected, summary, found, nil
}

func (s *Service) Managed(ctx context.Context, actor identity.Principal, target identity.WorkspaceID) (ManagedView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ManagedView{}, err
	}
	defer tx.Rollback()
	if err := s.auth.CheckManagedWorkspaceInTx(ctx, tx, actor, target, identity.ManagementConnections); err != nil {
		return ManagedView{}, err
	}
	view, err := s.managedPreview(ctx, tx, actor, target)
	if err != nil {
		return ManagedView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagedView{}, err
	}
	return view, nil
}

func (s *Service) managedPreview(ctx context.Context, tx *sql.Tx, actor identity.Principal, target identity.WorkspaceID) (ManagedView, error) {
	local, found, err := s.loadFrom(ctx, tx, target)
	if err != nil {
		return ManagedView{}, err
	}
	view := ManagedView{Target: target, Local: s.summary(local, found)}
	if err := s.queryRow(ctx, tx, `SELECT name FROM workspaces WHERE id = ?`, target).Scan(&view.TargetName); err != nil {
		return ManagedView{}, err
	}
	source, sourceFound, err := s.loadFrom(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagedView{}, err
	}
	if sourceFound {
		view.Source = s.summary(source, true)
		view.Source.ManagerID, view.Source.Locked = actor.WorkspaceID, true
		if err := s.queryRow(ctx, tx, `SELECT name FROM workspaces WHERE id = ?`, actor.WorkspaceID).Scan(&view.Source.ManagerName); err != nil {
			return ManagedView{}, err
		}
	}
	_, effective, managed, err := s.managedRows(ctx, tx, target, 0)
	if err != nil {
		return ManagedView{}, err
	}
	view.Effective = view.Local
	if managed {
		view.Effective = effective
	}
	_, after, managed, err := s.managedRows(ctx, tx, target, actor.WorkspaceID)
	if err != nil {
		return ManagedView{}, err
	}
	view.AfterRemoval = view.Local
	if managed {
		view.AfterRemoval = after
	}
	view.AfterApply = view.Source
	for workspace := actor.WorkspaceID; workspace != 0; {
		if workspace != actor.WorkspaceID && workspace == view.Effective.ManagerID {
			view.AfterApply = view.Effective
		}
		var parent identity.WorkspaceID
		err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return ManagedView{}, err
		}
		workspace = parent
	}
	var applied ConnectionSummary
	var sourceUpdated string
	var deliveryFailed int
	err = s.queryRow(ctx, tx, `SELECT provider, sender_address, sender_name, source_updated_at, delivery_failed FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, target, actor.WorkspaceID).Scan(&applied.Provider, &applied.SenderAddress, &applied.SenderName, &sourceUpdated, &deliveryFailed)
	if err == nil {
		applied.Configured, applied.ManagerID, applied.Locked = true, actor.WorkspaceID, true
		view.Applied, view.AppliedOutdated = &applied, !sourceFound || sourceUpdated != stamp(source.updatedAt)
		view.DeliveryFailed = deliveryFailed != 0
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ManagedView{}, err
	}
	view.ReviewToken, err = s.reviewToken(ctx, tx, actor, target, view, source, local)
	return view, err
}

func (s *Service) reviewToken(ctx context.Context, tx *sql.Tx, actor identity.Principal, target identity.WorkspaceID, view ManagedView, source, local stored) (string, error) {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	if err := encoder.Encode([]any{actor.UserID, actor.WorkspaceID, target, view.TargetName, view.Effective, view.AfterApply, view.AfterRemoval, view.Applied, source.updatedAt, source.ciphertext, source.accountCiphertext, local.updatedAt, local.ciphertext, local.accountCiphertext}); err != nil {
		return "", err
	}
	var revision int64
	if err := s.queryRow(ctx, tx, `SELECT management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&revision); err != nil {
		return "", err
	}
	if err := encoder.Encode(revision); err != nil {
		return "", err
	}
	seen := map[identity.WorkspaceID]bool{}
	for workspace := target; ; {
		if seen[workspace] {
			return "", identity.ErrForbidden
		}
		seen[workspace] = true
		var parent identity.WorkspaceID
		var grants string
		var revision int64
		err := s.queryRow(ctx, tx, `SELECT managing_workspace_id, grants, grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent, &grants, &revision)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return "", err
		}
		var changed, ciphertext, account string
		err = s.queryRow(ctx, tx, `SELECT updated_at, encrypted_password, encrypted_account_token FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, target, parent).Scan(&changed, &ciphertext, &account)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if err := encoder.Encode([]string{changed, ciphertext, account}); err != nil {
			return "", err
		}
		if err := encoder.Encode([]any{workspace, parent, grants, revision}); err != nil {
			return "", err
		}
		workspace = parent
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Service) validateSnapshot(ctx context.Context, row stored) (string, error) {
	secret := ""
	var err error
	if row.ciphertext != "" {
		secret, err = s.secrets.Open(row.keyVersion, row.ciphertext)
		if err != nil {
			return "", ErrUnreadable
		}
	}
	status := ""
	switch row.Provider {
	case ProviderResend:
		var domains []appmail.ResendDomain
		domains, err = appmail.ResendDomains(ctx, s.resendBase, secret)
		if err == nil {
			status = senderDomainStatus(domains, row.SenderAddress)
		}
	case ProviderPostmark:
		err = appmail.PostmarkServerCheck(ctx, s.postmarkBase, secret)
		if err == nil {
			var account string
			account, err = s.secrets.Open(row.accountKeyVersion, row.accountCiphertext)
			if err != nil {
				return "", ErrUnreadable
			}
			var domains []appmail.PostmarkDomain
			domains, err = appmail.PostmarkDomains(ctx, s.postmarkBase, account)
			if err == nil {
				status = postmarkDomainStatus(domains, row.SenderAddress)
			}
		}
	default:
		err = s.login(ctx, smtpConfig(row.SaveInput, secret), row.SenderName)
	}
	if err != nil {
		return "", &LoginError{Reason: "Check the provider settings and credentials, then try again."}
	}
	return status, nil
}

func (s *Service) ApplyManaged(ctx context.Context, actor identity.Principal, target identity.WorkspaceID, reviewToken string, audit identity.AuditContext) error {
	preview, err := s.Managed(ctx, actor, target)
	if err != nil {
		return err
	}
	if reviewToken == "" || preview.ReviewToken != reviewToken {
		return ErrManagedReviewStale
	}
	row, found, err := s.load(ctx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if !found {
		return appmail.ErrNotConfigured
	}
	row.domainStatus, err = s.validateSnapshot(ctx, row)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.auth.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, identity.ManagementConnections); err != nil {
		return err
	}
	view, err := s.managedPreview(ctx, tx, actor, target)
	if err != nil {
		return err
	}
	if reviewToken == "" || view.ReviewToken != reviewToken {
		return ErrManagedReviewStale
	}
	current, found, err := s.loadFrom(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if !found || !current.updatedAt.Equal(row.updatedAt) {
		return ErrManagedReviewStale
	}
	now := time.Now().UTC()
	_, err = s.exec(ctx, tx, `INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id, managing_workspace_id) DO UPDATE SET provider = excluded.provider, sender_address = excluded.sender_address, sender_name = excluded.sender_name, host = excluded.host, port = excluded.port, username = excluded.username, encrypted_password = excluded.encrypted_password, secret_key_version = excluded.secret_key_version, encrypted_account_token = excluded.encrypted_account_token, account_secret_key_version = excluded.account_secret_key_version, sender_domain_status = excluded.sender_domain_status, source_updated_at = excluded.source_updated_at, updated_at = excluded.updated_at, delivery_failed = 0`, target, actor.WorkspaceID, row.Provider, row.SenderAddress, row.SenderName, row.Host, row.Port, row.Username, row.ciphertext, row.keyVersion, row.accountCiphertext, row.accountKeyVersion, row.domainStatus, stamp(row.updatedAt), stamp(now))
	if err != nil {
		return err
	}
	if err := s.managedAudit(ctx, tx, actor, target, "applied", audit, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) RemoveManaged(ctx context.Context, actor identity.Principal, target identity.WorkspaceID, reviewToken string, audit identity.AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.auth.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, identity.ManagementConnections); err != nil {
		return err
	}
	view, err := s.managedPreview(ctx, tx, actor, target)
	if err != nil {
		return err
	}
	if reviewToken == "" || view.ReviewToken != reviewToken {
		return ErrManagedReviewStale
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
	if err := s.managedAudit(ctx, tx, actor, target, "removed", audit, time.Now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) managedAudit(ctx context.Context, tx *sql.Tx, actor identity.Principal, target identity.WorkspaceID, action string, audit identity.AuditContext, now time.Time) error {
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "managed_email." + action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(target), Action: "managed_email." + action, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, CreatedAt: now})
}
