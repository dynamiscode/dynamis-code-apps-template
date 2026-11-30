package identity

import (
	"context"
	"errors"
	"log/slog"
)

// ErrMembershipNotification means the membership change committed but notification failed.
var ErrMembershipNotification = errors.New("membership change committed but notification failed")

func (s *Service) auditMembershipDenial(ctx context.Context, actor Principal, targetType string, target int64, action string, audit AuditContext) {
	err := s.RecordAudit(ctx, AuditEvent{
		EventType: "workspace.member.denied", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: actor.WorkspaceID, TargetType: targetType, TargetKey: target, Action: action,
		Outcome: "denied", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{"token_kind": actor.TokenKind, "token_key": actor.TokenKey}), CreatedAt: s.now().UTC(),
	})
	if err != nil {
		slog.Error("workspace membership denial audit failed", "workspace_id", actor.WorkspaceID.String())
	}
}

func (s *Service) LeaveWorkspace(ctx context.Context, sessionSecret string, workspaceID WorkspaceID, audit AuditContext) error {
	actor, err := s.AuthenticateSessionForWorkspace(ctx, sessionSecret, workspaceID, "")
	if err != nil {
		return err
	}
	var memberID MemberID
	if err := s.queryRow(ctx, s.db, `SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, actor.UserID).Scan(&memberID); err != nil {
		return ErrForbidden
	}
	return s.RemoveMember(ctx, actor, memberID, audit)
}

func (s *Service) notifyMembershipRemoval(ctx context.Context, workspace WorkspaceID, owner, member UserID, voluntary bool) error {
	_, ownerErr := s.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: owner, WorkspaceID: workspace, NotificationType: "membership_change", Title: "Workspace membership changed", Body: "A member left or was removed from the workspace."}, AuditContext{})
	var memberErr error
	if !voluntary {
		_, memberErr = s.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: member, NotificationType: "membership_change", Title: "Workspace access removed", Body: "Your access to a workspace was removed."}, AuditContext{})
	}
	if ownerErr != nil || memberErr != nil {
		return errors.Join(ErrMembershipNotification, ownerErr, memberErr)
	}
	return nil
}

func (s *Service) notifyMembershipChange(ctx context.Context, workspace WorkspaceID, member UserID, title string) error {
	var owner UserID
	if err := s.queryRow(ctx, s.db, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`, workspace, Owner).Scan(&owner); err != nil {
		return errors.Join(ErrMembershipNotification, err)
	}
	_, memberErr := s.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: member, WorkspaceID: workspace, NotificationType: "membership_change", Title: title, Body: "Review your workspace access in settings."}, AuditContext{})
	var ownerErr error
	if owner != member {
		_, ownerErr = s.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: owner, WorkspaceID: workspace, NotificationType: "membership_change", Title: title, Body: "Review workspace members in settings."}, AuditContext{})
	}
	if memberErr != nil || ownerErr != nil {
		return errors.Join(ErrMembershipNotification, memberErr, ownerErr)
	}
	return nil
}
