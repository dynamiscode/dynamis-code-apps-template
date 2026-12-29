package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var errInvitationExpired = errors.New("invitation expired")
var errInvitationAuthority = fmt.Errorf("%w: invitation authority changed", ErrInvalidInvitation)

const invitationReturnLifetime = 24 * time.Hour

// InvitationStatus represents the lifecycle state of a workspace invitation.
type InvitationStatus string

const (
	InvitationPending  InvitationStatus = "pending"
	InvitationAccepted InvitationStatus = "accepted"
	InvitationRevoked  InvitationStatus = "revoked"
	InvitationExpired  InvitationStatus = "expired"
)

// Status computes the current invitation lifecycle status based on AcceptedAt,
// RevokedAt, ExpiredAt, and ExpiresAt evaluated against now.
func (inv Invitation) Status(now time.Time) InvitationStatus {
	if inv.AcceptedAt != nil {
		return InvitationAccepted
	}
	if inv.RevokedAt != nil {
		return InvitationRevoked
	}
	if inv.ExpiredAt != nil || !now.Before(inv.ExpiresAt) {
		return InvitationExpired
	}
	return InvitationPending
}

// ValidateInvitationTransition enforces valid lifecycle flows:
// Accepted, Revoked, and Expired are only allowed from Pending.
// Resend (transition to Pending) is only allowed from Pending or Expired.
func ValidateInvitationTransition(current, target InvitationStatus) error {
	switch {
	case current == InvitationPending && (target == InvitationAccepted || target == InvitationRevoked || target == InvitationExpired || target == InvitationPending):
		return nil
	case current == InvitationExpired && target == InvitationPending:
		return nil
	default:
		return fmt.Errorf("%w: cannot transition invitation from %s to %s", ErrInvalidInvitation, current, target)
	}
}

func (s *Service) InvitationForSecret(
	ctx context.Context,
	secret string,
) (Invitation, error) {
	if secret == "" {
		return Invitation{}, ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Invitation{}, err
	}
	defer tx.Rollback()
	invitation, err := s.findInvitation(ctx, tx, secret)
	if err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if err := tx.Commit(); err != nil {
		return Invitation{}, err
	}
	return invitation, nil
}

func (s *Service) BeginInvitationReturn(
	ctx context.Context,
	secret string,
) (InvitationReturnHandoff, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	defer tx.Rollback()
	invitation, err := s.findInvitation(ctx, tx, secret)
	if err != nil {
		if errors.Is(err, errInvitationExpired) {
			if commitErr := tx.Commit(); commitErr != nil {
				return InvitationReturnHandoff{}, commitErr
			}
		}
		return InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	token, err := newSecret()
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	binding, err := newSecret()
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	now := s.now().UTC()
	expires := now.Add(invitationReturnLifetime)
	if invitation.ExpiresAt.Before(expires) {
		expires = invitation.ExpiresAt
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO invitation_return_handoffs (
			token_hash, binding_hash, invitation_id, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?)
	`, hashSecret(token), hashSecret(binding), invitation.ID, timestamp(now), timestamp(expires)); err != nil {
		return InvitationReturnHandoff{}, err
	}
	if err := tx.Commit(); err != nil {
		return InvitationReturnHandoff{}, err
	}
	return InvitationReturnHandoff{Token: token, Binding: binding, ExpiresAt: expires}, nil
}

func (s *Service) InvitationForReturn(
	ctx context.Context,
	token, binding string,
) (Invitation, error) {
	if token == "" || binding == "" {
		return Invitation{}, ErrInvalidInvitation
	}
	var invitationID InvitationID
	var bindingHash, expiresAt string
	var consumedAt sql.NullString
	err := s.queryRow(ctx, s.db, `
		SELECT invitation_id, binding_hash, expires_at, consumed_at
		FROM invitation_return_handoffs WHERE token_hash = ?
	`, hashSecret(token)).Scan(&invitationID, &bindingHash, &expiresAt, &consumedAt)
	if err != nil || !equalSecretHash(binding, bindingHash) || consumedAt.Valid {
		return Invitation{}, ErrInvalidInvitation
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil || !s.now().UTC().Before(expires) {
		return Invitation{}, ErrInvalidInvitation
	}
	return s.invitationByID(ctx, s.db, invitationID)
}

func (s *Service) AcceptInvitationReturn(
	ctx context.Context,
	token, binding string,
	userID UserID,
	audit AuditContext,
) (WorkspaceID, error) {
	return retryMembershipAdmission(ctx, func() (WorkspaceID, error) {
		return s.acceptInvitationReturnOnce(ctx, token, binding, userID, audit)
	})
}

func (s *Service) acceptInvitationReturnOnce(ctx context.Context, token, binding string, userID UserID, audit AuditContext) (WorkspaceID, error) {
	if token == "" || binding == "" {
		return 0, ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var userEmail string
	if err := s.queryRow(ctx, tx, "SELECT email FROM users WHERE id = ?", userID).Scan(&userEmail); err != nil {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	var invitationID InvitationID
	var bindingHash, expiresAt string
	var consumedAt sql.NullString
	tokenHash := hashSecret(token)
	if err := s.queryRow(ctx, tx, `
		SELECT invitation_id, binding_hash, expires_at, consumed_at
		FROM invitation_return_handoffs WHERE token_hash = ?
	`, tokenHash).Scan(&invitationID, &bindingHash, &expiresAt, &consumedAt); err != nil {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	now := s.now().UTC()
	expires, err := parseTimestamp(expiresAt)
	if err != nil || consumedAt.Valid || !now.Before(expires) || !equalSecretHash(binding, bindingHash) {
		return 0, ErrInvalidInvitation
	}
	invitation, err := s.invitationByID(ctx, tx, invitationID)
	if err != nil {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if invitation.Email != userEmail || invitation.Status(now) != InvitationPending {
		return 0, ErrInvalidInvitation
	}
	result, err := s.exec(ctx, tx, `
		UPDATE invitation_return_handoffs SET consumed_at = ?
		WHERE token_hash = ? AND binding_hash = ? AND consumed_at IS NULL AND expires_at > ?
	`, timestamp(now), tokenHash, hashSecret(binding), timestamp(now))
	if err != nil {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	invitation, err = s.acceptLoadedInvitation(ctx, tx, invitation, userID, audit, now)
	if err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			actor := Principal{UserID: userID, WorkspaceID: invitation.WorkspaceID, AuthMethod: "invitation"}
			return 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		if errors.Is(err, ErrManagedWorkspaceCapacity) || isAdmissionSerializationFailure(err) {
			return 0, err
		}
		if errors.Is(err, errInvitationAuthority) {
			_ = tx.Rollback()
			if auditErr := s.auditRejectedInvitation(ctx, invitation, userID, audit); auditErr != nil {
				return 0, auditErr
			}
		}
		return 0, ErrInvalidInvitation
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if invitation.membershipCreated {
		if err := s.notifyMembershipChange(ctx, invitation.WorkspaceID, userID, "Workspace membership added"); err != nil {
			return invitation.WorkspaceID, err
		}
	}
	return invitation.WorkspaceID, nil
}

func (s *Service) invitationByID(ctx context.Context, queryer rowQueryer, invitationID InvitationID) (Invitation, error) {
	var invitation Invitation
	var createdAt, expiresAt, roleJSON string
	var acceptedAt, expiredAt, revokedAt sql.NullString
	err := s.queryRow(ctx, queryer, `
		SELECT i.id, i.workspace_id, w.name, w.locale, i.email, i.role, i.created_at,
			i.expires_at, i.accepted_at, i.expired_at, i.revoked_at, i.role_ids
		FROM invitations i JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.id = ?
	`, invitationID).Scan(
		&invitation.ID, &invitation.WorkspaceID, &invitation.WorkspaceName, &invitation.WorkspaceLocale,
		&invitation.Email, &invitation.Role, &createdAt, &expiresAt,
		&acceptedAt, &expiredAt, &revokedAt, &roleJSON,
	)
	if err != nil {
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if json.Unmarshal([]byte(roleJSON), &invitation.RoleIDs) != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.CreatedAt, err = parseTimestamp(createdAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.ExpiresAt, err = parseTimestamp(expiresAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.AcceptedAt, err = optionalTimestamp(acceptedAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.ExpiredAt, err = optionalTimestamp(expiredAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.RevokedAt, err = optionalTimestamp(revokedAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.Status(s.now().UTC()) != InvitationPending {
		return Invitation{}, ErrInvalidInvitation
	}
	return invitation, nil
}

// InvitationEmailAvailable is a peek, not a mutation: it reports whether
// creating an invitation for email would collide with an active one (the
// ErrActiveInvitation check in createInvitation), excluding excludeID for
// the replace flow. It writes nothing and audits nothing — in particular it
// does not expire stale rows the way createInvitation does — so a row past
// its expiry reads as available here while remaining untouched in storage.
// Denied actors get ErrForbidden with no audit row, unlike create.
func (s *Service) InvitationEmailAvailable(
	ctx context.Context,
	actor Principal,
	email string,
	excludeID InvitationID,
) (bool, error) {
	if s.require(ctx, actor, "invitations:create") != nil {
		return false, ErrForbidden
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return false, err
	}
	var active bool
	if err := s.queryRow(ctx, s.db, `
		SELECT EXISTS(SELECT 1 FROM invitations
		WHERE workspace_id = ? AND lower(active_email) = lower(?)
		AND id <> ? AND accepted_at IS NULL AND revoked_at IS NULL
		AND expired_at IS NULL AND expires_at > ?)
	`, actor.WorkspaceID, email, excludeID, timestamp(s.now().UTC())).Scan(&active); err != nil {
		return false, err
	}
	return !active, nil
}

func (s *Service) CreateInvitation(
	ctx context.Context,
	actor Principal,
	email string,
	role Role,
	lifetime time.Duration,
	audit AuditContext,
	roleIDs ...WorkspaceRoleID,
) (NewInvitation, error) {
	return s.createInvitation(ctx, actor, email, role, lifetime, audit, 0, roleIDs)
}

func (s *Service) ReplaceInvitation(ctx context.Context, actor Principal, invitationID InvitationID, email string, role Role, lifetime time.Duration, audit AuditContext, roleIDs ...WorkspaceRoleID) (NewInvitation, error) {
	if invitationID == 0 {
		return NewInvitation{}, ErrInvalidInvitation
	}
	return s.createInvitation(ctx, actor, email, role, lifetime, audit, invitationID, roleIDs)
}

func (s *Service) createInvitation(ctx context.Context, actor Principal, email string, role Role, lifetime time.Duration, audit AuditContext, replaceID InvitationID, roleIDs []WorkspaceRoleID) (NewInvitation, error) {
	if s.require(ctx, actor, "invitations:create") != nil {
		if err := s.auditInvitationDenied(ctx, actor, replaceID, "create", audit); err != nil {
			return NewInvitation{}, err
		}
		return NewInvitation{}, ErrForbidden
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return NewInvitation{}, err
	}
	if lifetime == 0 {
		lifetime = defaultInvitationLifetime
	}
	if lifetime < time.Minute || lifetime > 30*24*time.Hour {
		return NewInvitation{}, errors.New("invitation lifetime must be 1 minute to 30 days")
	}
	secret, err := newSecret()
	if err != nil {
		return NewInvitation{}, err
	}
	now := s.now().UTC()
	invitation := NewInvitation{
		Invitation: Invitation{
			WorkspaceID: actor.WorkspaceID,
			Email:       email, Role: role, RoleIDs: roleIDs, CreatedAt: now, ExpiresAt: now.Add(lifetime),
		},
		Secret: secret,
	}
	if status := invitation.Invitation.Status(now); status != InvitationPending {
		return NewInvitation{}, fmt.Errorf("%w: initial status must be pending, got %s", ErrInvalidInvitation, status)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return NewInvitation{}, err
	}
	defer tx.Rollback()
	if err := s.lockInvitationRoles(ctx, tx, actor.WorkspaceID); err != nil {
		return NewInvitation{}, err
	}
	currentActor, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:create")
	if err != nil || (role == Admin && currentActor.Role != Owner) {
		_ = tx.Rollback()
		if err := s.auditInvitationDenied(ctx, actor, replaceID, "create", audit); err != nil {
			return NewInvitation{}, err
		}
		return NewInvitation{}, ErrForbidden
	}
	if replaceID != 0 {
		if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:delete"); err != nil {
			_ = tx.Rollback()
			if auditErr := s.auditInvitationDenied(ctx, actor, replaceID, "create", audit); auditErr != nil {
				return NewInvitation{}, auditErr
			}
			return NewInvitation{}, ErrForbidden
		}
	}
	snapshot, err := s.invitationRoleAccess(ctx, tx, currentActor, role, roleIDs)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			_ = tx.Rollback()
			if auditErr := s.auditInvitationDenied(ctx, actor, replaceID, "create", audit); auditErr != nil {
				return NewInvitation{}, auditErr
			}
		}
		return NewInvitation{}, err
	}
	roleJSON, err := json.Marshal(roleIDs)
	if err != nil {
		return NewInvitation{}, err
	}
	if err := s.expireInvitations(ctx, tx, actor.WorkspaceID, email, now); err != nil {
		return NewInvitation{}, err
	}
	var existingID InvitationID
	var existingRole Role
	err = s.queryRow(ctx, tx, `
		SELECT id, role FROM invitations
		WHERE workspace_id = ? AND lower(active_email) = lower(?)
	`, actor.WorkspaceID, email).Scan(&existingID, &existingRole)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return NewInvitation{}, err
	}
	if existingID != 0 {
		if replaceID != existingID {
			return NewInvitation{}, ErrActiveInvitation
		}
		result, err := s.exec(ctx, tx, `UPDATE invitations SET revoked_at = ?, active_email = NULL WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expired_at IS NULL AND expires_at > ?`, timestamp(now), existingID, timestamp(now))
		if err != nil {
			return NewInvitation{}, err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return NewInvitation{}, ErrInvalidInvitation
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM invitation_return_handoffs WHERE invitation_id = ?`, existingID); err != nil {
			return NewInvitation{}, err
		}
		if err := s.auditInvitation(ctx, tx, actor, existingID, "revoked", existingRole, audit, now); err != nil {
			return NewInvitation{}, err
		}
	} else if replaceID != 0 {
		return NewInvitation{}, ErrInvalidInvitation
	}
	if err := s.queryRow(ctx, tx, `
		INSERT INTO invitations (
			workspace_id, invited_by_user_id, email, active_email,
			role, secret_hash, created_at, expires_at, role_ids, role_snapshot
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, invitation.WorkspaceID, actor.UserID, email, email,
		role, hashSecret(secret), timestamp(now), timestamp(invitation.ExpiresAt), string(roleJSON), snapshot,
	).Scan(&invitation.ID); err != nil {
		return NewInvitation{}, fmt.Errorf("create invitation: %w", err)
	}
	if err := s.auditInvitation(
		ctx, tx, actor, invitation.ID, "created", role, audit, now,
	); err != nil {
		return NewInvitation{}, err
	}
	if err := tx.Commit(); err != nil {
		return NewInvitation{}, err
	}
	return invitation, nil
}

func (s *Service) ResendInvitation(
	ctx context.Context,
	actor Principal,
	invitationID InvitationID,
	lifetime time.Duration,
	audit AuditContext,
) (string, error) {
	if s.require(ctx, actor, "invitations:resend") != nil {
		if err := s.auditInvitationDenied(ctx, actor, invitationID, "resend", audit); err != nil {
			return "", err
		}
		return "", ErrForbidden
	}
	if lifetime == 0 {
		lifetime = defaultInvitationLifetime
	}
	if lifetime < time.Minute || lifetime > 30*24*time.Hour {
		return "", ErrInvalidInvitation
	}
	secret, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := s.lockInvitationRoles(ctx, tx, actor.WorkspaceID); err != nil {
		return "", err
	}
	currentActor, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:resend")
	if err != nil {
		_ = tx.Rollback()
		if err := s.auditInvitationDenied(ctx, actor, invitationID, "resend", audit); err != nil {
			return "", err
		}
		return "", ErrForbidden
	}
	var email string
	var role Role
	var expiresAt string
	var acceptedAt, expiredAt, revokedAt sql.NullString
	if err := s.queryRow(ctx, tx, `
		SELECT email, role, expires_at, accepted_at, expired_at, revoked_at
		FROM invitations WHERE id = ? AND workspace_id = ?
	`, invitationID, actor.WorkspaceID).Scan(
		&email, &role, &expiresAt, &acceptedAt, &expiredAt, &revokedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	roleIDs, offeredSnapshot, _, _, err := s.invitationOffer(ctx, tx, invitationID)
	if err != nil {
		return "", err
	}
	snapshot, err := s.invitationRoleAccess(ctx, tx, currentActor, role, roleIDs)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			_ = tx.Rollback()
			if auditErr := s.auditInvitationDenied(ctx, actor, invitationID, "resend", audit); auditErr != nil {
				return "", auditErr
			}
		}
		return "", err
	}
	if snapshot != offeredSnapshot {
		return "", ErrInvalidInvitation
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return "", ErrInvalidInvitation
	}
	acc, err := optionalTimestamp(acceptedAt)
	if err != nil {
		return "", ErrInvalidInvitation
	}
	exp, err := optionalTimestamp(expiredAt)
	if err != nil {
		return "", ErrInvalidInvitation
	}
	rev, err := optionalTimestamp(revokedAt)
	if err != nil {
		return "", ErrInvalidInvitation
	}
	inv := Invitation{
		ID:          invitationID,
		WorkspaceID: actor.WorkspaceID,
		Email:       email,
		Role:        role,
		ExpiresAt:   expires,
		AcceptedAt:  acc,
		ExpiredAt:   exp,
		RevokedAt:   rev,
	}
	currentStatus := inv.Status(now)
	if err := ValidateInvitationTransition(currentStatus, InvitationPending); err != nil {
		return "", err
	}
	if !expiredAt.Valid && !now.Before(expires) {
		if err := s.markInvitationExpired(
			ctx, tx, invitationID, actor.WorkspaceID, now,
		); err != nil {
			return "", err
		}
	}
	if err := s.expireInvitations(ctx, tx, actor.WorkspaceID, email, now); err != nil {
		return "", err
	}
	var activeID InvitationID
	err = s.queryRow(ctx, tx, `SELECT id FROM invitations WHERE workspace_id = ? AND lower(active_email) = lower(?) AND id <> ?`, actor.WorkspaceID, email, invitationID).Scan(&activeID)
	if err == nil {
		return "", ErrActiveInvitation
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	result, err := s.exec(ctx, tx, `
		UPDATE invitations
		SET secret_hash = ?, active_email = ?, expires_at = ?, expired_at = NULL, invited_by_user_id = ?, issuer_permission = 'invitations:resend'
		WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL
	`, hashSecret(secret), email, timestamp(now.Add(lifetime)), actor.UserID, invitationID)
	if err != nil {
		return "", err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return "", err
	} else if changed != 1 {
		return "", ErrInvalidInvitation
	}
	if _, err := s.exec(ctx, tx, `
		DELETE FROM invitation_return_handoffs WHERE invitation_id = ?
	`, invitationID); err != nil {
		return "", err
	}
	if err := s.auditInvitation(
		ctx, tx, actor, invitationID, "resent", role, audit, now,
	); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return secret, nil
}

func (s *Service) RevokeInvitation(
	ctx context.Context,
	actor Principal,
	invitationID InvitationID,
	audit AuditContext,
) error {
	if s.require(ctx, actor, "invitations:delete") != nil {
		if err := s.auditInvitationDenied(ctx, actor, invitationID, "revoke", audit); err != nil {
			return err
		}
		return ErrForbidden
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if s.requireTx(ctx, tx, actor, "invitations:delete") != nil {
		_ = tx.Rollback()
		if err := s.auditInvitationDenied(ctx, actor, invitationID, "revoke", audit); err != nil {
			return err
		}
		return ErrForbidden
	}
	var role Role
	var expiresAt string
	var acceptedAt, expiredAt, revokedAt sql.NullString
	if err := s.queryRow(ctx, tx, `
		SELECT role, expires_at, accepted_at, expired_at, revoked_at FROM invitations
		WHERE id = ? AND workspace_id = ?
	`, invitationID, actor.WorkspaceID).Scan(&role, &expiresAt, &acceptedAt, &expiredAt, &revokedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return ErrInvalidInvitation
	}
	acc, err := optionalTimestamp(acceptedAt)
	if err != nil {
		return ErrInvalidInvitation
	}
	exp, err := optionalTimestamp(expiredAt)
	if err != nil {
		return ErrInvalidInvitation
	}
	rev, err := optionalTimestamp(revokedAt)
	if err != nil {
		return ErrInvalidInvitation
	}
	inv := Invitation{
		ID:          invitationID,
		WorkspaceID: actor.WorkspaceID,
		Role:        role,
		ExpiresAt:   expires,
		AcceptedAt:  acc,
		ExpiredAt:   exp,
		RevokedAt:   rev,
	}
	currentStatus := inv.Status(now)
	if err := ValidateInvitationTransition(currentStatus, InvitationRevoked); err != nil {
		if currentStatus == InvitationExpired && !expiredAt.Valid {
			if markErr := s.markInvitationExpired(
				ctx, tx, invitationID, actor.WorkspaceID, now,
			); markErr != nil {
				return markErr
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return commitErr
			}
		}
		return err
	}
	result, err := s.exec(ctx, tx, `
		UPDATE invitations SET revoked_at = ?, active_email = NULL
		WHERE id = ? AND accepted_at IS NULL
		AND expired_at IS NULL AND revoked_at IS NULL
	`, timestamp(now), invitationID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ErrInvalidInvitation
	}
	if _, err := s.exec(ctx, tx, `
		DELETE FROM invitation_return_handoffs WHERE invitation_id = ?
	`, invitationID); err != nil {
		return err
	}
	if err := s.auditInvitation(
		ctx, tx, actor, invitationID, "revoked", role, audit, now,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListInvitations(
	ctx context.Context,
	actor Principal,
) ([]Invitation, error) {
	if s.require(ctx, actor, "invitations:read") != nil {
		return nil, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if s.requireTx(ctx, tx, actor, "invitations:read") != nil {
		return nil, ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, workspace_id, email, role, created_at, expires_at,
			accepted_at, expired_at, revoked_at, role_ids
		FROM invitations WHERE workspace_id = ?
		ORDER BY created_at DESC, id DESC
	`), actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var invitations []Invitation
	var newlyExpired []InvitationID
	now := s.now().UTC()
	for rows.Next() {
		var invitation Invitation
		var createdAt, expiresAt, roleJSON string
		var acceptedAt, expiredAt, revokedAt sql.NullString
		if err := rows.Scan(
			&invitation.ID, &invitation.WorkspaceID, &invitation.Email,
			&invitation.Role, &createdAt, &expiresAt,
			&acceptedAt, &expiredAt, &revokedAt, &roleJSON,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(roleJSON), &invitation.RoleIDs); err != nil {
			return nil, err
		}
		invitation.CreatedAt, err = parseTimestamp(createdAt)
		if err != nil {
			return nil, err
		}
		invitation.ExpiresAt, err = parseTimestamp(expiresAt)
		if err != nil {
			return nil, err
		}
		if invitation.AcceptedAt, err = optionalTimestamp(acceptedAt); err != nil {
			return nil, err
		}
		if invitation.ExpiredAt, err = optionalTimestamp(expiredAt); err != nil {
			return nil, err
		}
		if invitation.RevokedAt, err = optionalTimestamp(revokedAt); err != nil {
			return nil, err
		}
		currentStatus := invitation.Status(now)
		if invitation.ExpiredAt == nil && currentStatus == InvitationExpired {
			if err := ValidateInvitationTransition(InvitationPending, InvitationExpired); err != nil {
				return nil, err
			}
			invitation.ExpiredAt = &now
			newlyExpired = append(newlyExpired, invitation.ID)
		}
		invitations = append(invitations, invitation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, invitationID := range newlyExpired {
		if err := s.markInvitationExpired(
			ctx, tx, invitationID, actor.WorkspaceID, now,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return invitations, nil
}

func (s *Service) AcceptInvitation(
	ctx context.Context,
	secret string,
	userID UserID,
	audit AuditContext,
) (WorkspaceID, error) {
	return retryMembershipAdmission(ctx, func() (WorkspaceID, error) {
		return s.acceptInvitationOnce(ctx, secret, userID, audit)
	})
}

func (s *Service) acceptInvitationOnce(ctx context.Context, secret string, userID UserID, audit AuditContext) (WorkspaceID, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var userEmail string
	if err := s.queryRow(ctx, tx,
		"SELECT email FROM users WHERE id = ?", userID,
	).Scan(&userEmail); err != nil {
		return 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	invitation, err := s.acceptInvitation(ctx, tx, secret, userID, userEmail, audit)
	if err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			actor := Principal{UserID: userID, WorkspaceID: invitation.WorkspaceID, AuthMethod: "invitation"}
			return 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		if errors.Is(err, errInvitationExpired) {
			if commitErr := tx.Commit(); commitErr != nil {
				return 0, commitErr
			}
			return 0, ErrInvalidInvitation
		}
		if errors.Is(err, errInvitationAuthority) {
			_ = tx.Rollback()
			if auditErr := s.auditRejectedInvitation(ctx, invitation, userID, audit); auditErr != nil {
				return 0, auditErr
			}
			return 0, ErrInvalidInvitation
		}
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if invitation.membershipCreated {
		if err := s.notifyMembershipChange(ctx, invitation.WorkspaceID, userID, "Workspace membership added"); err != nil {
			return invitation.WorkspaceID, err
		}
	}
	return invitation.WorkspaceID, nil
}

func (s *Service) CreateInvitedLocalUser(
	ctx context.Context,
	proof string,
	password string,
	audit AuditContext,
) (UserID, WorkspaceID, error) {
	if len(password) < 12 || len(password) > 1024 {
		return 0, 0, ErrInvalidInvitation
	}
	passwordHash, err := hashPassword(password, s.passwordParams)
	if err != nil {
		return 0, 0, ErrInvalidInvitation
	}
	var userID UserID
	workspace, err := retryMembershipAdmission(ctx, func() (WorkspaceID, error) {
		var workspace WorkspaceID
		var err error
		userID, workspace, err = s.createInvitedLocalUserOnce(ctx, proof, passwordHash, audit)
		return workspace, err
	})
	return userID, workspace, err
}

func (s *Service) createInvitedLocalUserOnce(ctx context.Context, proof, passwordHash string, audit AuditContext) (UserID, WorkspaceID, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	invitation, err := s.invitationForEmailVerification(ctx, tx, proof)
	if err != nil {
		return 0, 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	var existing int
	if err := s.queryRow(ctx, tx,
		"SELECT 1 FROM users WHERE email = ?", invitation.Email,
	).Scan(&existing); err == nil {
		return 0, 0, ErrInvalidInvitation
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	now := s.now().UTC()
	var userID UserID
	if err := s.queryRow(ctx, tx, `
		INSERT INTO users (email, password_hash, email_verified_at, created_at)
		VALUES (?, ?, ?, ?)
		RETURNING id
	`, invitation.Email, passwordHash, timestamp(now), timestamp(now)).Scan(&userID); err != nil {
		return 0, 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	invitation, err = s.acceptLoadedInvitation(
		ctx, tx, invitation, userID, audit, now,
	)
	if err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			actor := Principal{WorkspaceID: invitation.WorkspaceID, AuthMethod: "invitation"}
			return 0, 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		if errors.Is(err, errInvitationAuthority) {
			_ = tx.Rollback()
			if auditErr := s.auditRejectedInvitation(ctx, invitation, 0, audit); auditErr != nil {
				return 0, 0, auditErr
			}
			return 0, 0, ErrInvalidInvitation
		}
		return 0, 0, err
	}
	result, err := s.exec(ctx, tx, `UPDATE invitation_email_verifications SET consumed_at = ? WHERE token_hash = ? AND consumed_at IS NULL AND expires_at > ?`, timestamp(now), hashSecret(proof), timestamp(now))
	if err != nil {
		return 0, 0, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return 0, 0, ErrInvalidInvitation
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	if err := s.notifyMembershipChange(ctx, invitation.WorkspaceID, userID, "Workspace membership added"); err != nil {
		return userID, invitation.WorkspaceID, err
	}
	return userID, invitation.WorkspaceID, nil
}

func (s *Service) acceptInvitation(
	ctx context.Context,
	tx *sql.Tx,
	secret string,
	userID UserID,
	userEmail string,
	audit AuditContext,
) (Invitation, error) {
	invitation, err := s.findInvitation(ctx, tx, secret)
	if err != nil || invitation.Email != userEmail {
		if errors.Is(err, errInvitationExpired) {
			return Invitation{}, errInvitationExpired
		}
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	return s.acceptLoadedInvitation(
		ctx, tx, invitation, userID, audit, s.now().UTC(),
	)
}

func (s *Service) findInvitation(
	ctx context.Context,
	tx *sql.Tx,
	secret string,
) (Invitation, error) {
	var invitation Invitation
	var createdAt, expiresAt, roleJSON string
	var acceptedAt, expiredAt, revokedAt sql.NullString
	err := s.queryRow(ctx, tx, `
		SELECT i.id, i.workspace_id, w.name, w.locale, i.email, i.role, i.created_at, i.expires_at,
			accepted_at, expired_at, revoked_at, role_ids
		FROM invitations i JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.secret_hash = ?
	`, hashSecret(secret)).Scan(
		&invitation.ID, &invitation.WorkspaceID, &invitation.WorkspaceName, &invitation.WorkspaceLocale, &invitation.Email,
		&invitation.Role, &createdAt, &expiresAt,
		&acceptedAt, &expiredAt, &revokedAt, &roleJSON,
	)
	if err != nil {
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if json.Unmarshal([]byte(roleJSON), &invitation.RoleIDs) != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	invitation.CreatedAt, err = parseTimestamp(createdAt)
	if err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	invitation.ExpiresAt, err = parseTimestamp(expiresAt)
	if err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.AcceptedAt, err = optionalTimestamp(acceptedAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.ExpiredAt, err = optionalTimestamp(expiredAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	if invitation.RevokedAt, err = optionalTimestamp(revokedAt); err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	now := s.now().UTC()
	currentStatus := invitation.Status(now)
	if currentStatus == InvitationExpired && !expiredAt.Valid {
		if err := s.markInvitationExpired(
			ctx, tx, invitation.ID, invitation.WorkspaceID, now,
		); err != nil {
			return Invitation{}, err
		}
		return Invitation{}, errInvitationExpired
	}
	if err := ValidateInvitationTransition(currentStatus, InvitationAccepted); err != nil {
		return Invitation{}, err
	}
	return invitation, nil
}

func (s *Service) acceptLoadedInvitation(
	ctx context.Context,
	tx *sql.Tx,
	invitation Invitation,
	userID UserID,
	audit AuditContext,
	now time.Time,
) (Invitation, error) {
	var verified int
	if err := s.queryRow(ctx, tx, `
		SELECT 1 FROM users WHERE id = ? AND email = ? AND email_verified_at IS NOT NULL
	`, userID, invitation.Email).Scan(&verified); err != nil {
		return invitation, invitationDatabaseError(err, errInvitationAuthority)
	}
	if err := s.lockInvitationRoles(ctx, tx, invitation.WorkspaceID); err != nil {
		return Invitation{}, err
	}
	roleIDs, offeredSnapshot, inviter, issuerPermission, err := s.invitationOffer(ctx, tx, invitation.ID)
	if err != nil {
		return invitation, invitationDatabaseError(err, errInvitationAuthority)
	}
	current, err := s.authorize(ctx, tx, inviter, invitation.WorkspaceID, issuerPermission)
	if err != nil {
		return invitation, invitationDatabaseError(err, errInvitationAuthority)
	}
	snapshot, err := s.invitationRoleAccess(ctx, tx, current, invitation.Role, roleIDs)
	if err != nil || snapshot != offeredSnapshot {
		return invitation, invitationDatabaseError(err, errInvitationAuthority)
	}
	currentStatus := invitation.Status(now)
	if err := ValidateInvitationTransition(currentStatus, InvitationAccepted); err != nil {
		return Invitation{}, err
	}
	var existingMember int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, invitation.WorkspaceID, userID).Scan(&existingMember); err != nil {
		return Invitation{}, err
	}
	if existingMember == 0 {
		if err := s.admitManagedWorkspaceGrowth(ctx, tx, invitation.WorkspaceID, 0, 1); err != nil {
			return invitation, err
		}
	}
	memberResult, err := s.exec(ctx, tx, `
		INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (workspace_id, user_id) DO NOTHING
	`, invitation.WorkspaceID, userID, invitation.Role, timestamp(now))
	if err != nil {
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	added, err := memberResult.RowsAffected()
	if err != nil {
		return Invitation{}, err
	}
	if added == 1 {
		invitation.membershipCreated = true
		var memberID MemberID
		if err := s.queryRow(ctx, tx, `SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, invitation.WorkspaceID, userID).Scan(&memberID); err != nil {
			return Invitation{}, err
		}
		for _, roleID := range roleIDs {
			if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, invitation.WorkspaceID, memberID, roleID); err != nil {
				return Invitation{}, err
			}
		}
		if err := s.ensureSCIMMembership(ctx, tx, invitation.WorkspaceID, userID, invitation.Role, true, timestamp(now)); err != nil {
			return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
		}
	}
	result, err := s.exec(ctx, tx, `
		UPDATE invitations SET accepted_at = ?, active_email = NULL
		WHERE id = ? AND accepted_at IS NULL
		AND expired_at IS NULL AND revoked_at IS NULL AND expires_at > ?
	`, timestamp(now), invitation.ID, timestamp(now))
	if err != nil {
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return Invitation{}, ErrInvalidInvitation
	}
	actor := Principal{
		UserID: userID, WorkspaceID: invitation.WorkspaceID,
		AuthMethod: "invitation",
	}
	if err := s.auditInvitation(
		ctx, tx, actor, invitation.ID, "accepted", invitation.Role, audit, now,
	); err != nil {
		return Invitation{}, err
	}
	invitation.AcceptedAt = &now
	return invitation, nil
}

func (s *Service) expireInvitations(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID WorkspaceID,
	email string,
	now time.Time,
) error {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id FROM invitations
		WHERE workspace_id = ? AND active_email = ?
		AND expired_at IS NULL AND expires_at <= ?
	`), workspaceID, email, timestamp(now))
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []InvitationID
	for rows.Next() {
		var invitationID InvitationID
		if err := rows.Scan(&invitationID); err != nil {
			return err
		}
		ids = append(ids, invitationID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, invitationID := range ids {
		if err := s.markInvitationExpired(
			ctx, tx, invitationID, workspaceID, now,
		); err != nil {
			return err
		}
	}
	return nil
}

// markInvitationExpired is the single mark-expired-or-fail helper for mutation
// paths. It persists expiry for a pending invitation whose ExpiresAt has passed,
// writes the audit event, and returns ErrInvalidInvitation when no row
// transitions (already expired, accepted, revoked, or missing). Callers need no
// mark-then-check pattern of their own. InvitationForSecret reaches it through
// findInvitation and relies on rolling back, not committing, that transaction.
func (s *Service) markInvitationExpired(
	ctx context.Context,
	tx *sql.Tx,
	invitationID InvitationID,
	workspaceID WorkspaceID,
	now time.Time,
) error {
	if err := ValidateInvitationTransition(InvitationPending, InvitationExpired); err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `
		UPDATE invitations SET active_email = NULL, expired_at = ?
		WHERE id = ? AND workspace_id = ? AND accepted_at IS NULL
		AND expired_at IS NULL AND revoked_at IS NULL AND expires_at <= ?
	`, timestamp(now), invitationID, workspaceID, timestamp(now))
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return ErrInvalidInvitation
	}
	return s.audit(ctx, tx, AuditEvent{
		EventType: "invitation.expired", AuthMethod: "system",
		WorkspaceID: workspaceID, TargetType: "invitation",
		TargetKey: int64(invitationID), Action: "invitation.expire",
		Outcome: "success", Metadata: "{}", CreatedAt: now,
	})
}

func (s *Service) auditInvitation(
	ctx context.Context,
	tx *sql.Tx,
	actor Principal,
	invitationID InvitationID,
	action string,
	role Role,
	audit AuditContext,
	now time.Time,
) error {
	var raw string
	if err := s.queryRow(ctx, tx, `SELECT role_ids FROM invitations WHERE id = ? AND workspace_id = ?`, invitationID, actor.WorkspaceID).Scan(&raw); err != nil {
		return err
	}
	var roles []WorkspaceRoleID
	if err := json.Unmarshal([]byte(raw), &roles); err != nil {
		return err
	}
	return s.audit(ctx, tx, AuditEvent{
		EventType: "invitation." + action, ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "invitation", TargetKey: int64(invitationID),
		Action: "invitation." + action, Outcome: "success",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{"role": role, "roleIds": roles}), CreatedAt: now,
	})
}

func (s *Service) auditRejectedInvitation(ctx context.Context, invitation Invitation, userID UserID, audit AuditContext) error {
	return s.audit(ctx, s.db, AuditEvent{
		EventType: "invitation.accepted", ActorUserID: userID,
		AuthMethod: "invitation", WorkspaceID: invitation.WorkspaceID,
		TargetType: "invitation", TargetKey: int64(invitation.ID),
		Action: "invitation.accepted", Outcome: "denied",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		CreatedAt: s.now().UTC(),
	})
}

func (s *Service) auditInvitationDenied(ctx context.Context, actor Principal, invitationID InvitationID, action string, audit AuditContext) error {
	return s.audit(ctx, s.db, AuditEvent{
		EventType: "invitation." + action, ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "invitation", TargetKey: int64(invitationID),
		Action: "invitation." + action, Outcome: "denied",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		CreatedAt: s.now().UTC(),
	})
}

func optionalTimestamp(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := parseTimestamp(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
