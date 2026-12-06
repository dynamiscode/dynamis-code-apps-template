package identity

import (
	"context"
	"errors"
)

// ReportManagedCapacityUncertainty reports a failed admission after its transaction rolls back.
func (s *Service) ReportManagedCapacityUncertainty(ctx context.Context, actor Principal, workspaceID WorkspaceID, audit AuditContext, cause error) error {
	actor.WorkspaceID = workspaceID
	return s.reportManagedCapacityUncertainty(ctx, actor, audit, cause)
}

func (s *Service) reportManagedCapacityUncertainty(ctx context.Context, actor Principal, audit AuditContext, cause error) error {
	if !errors.Is(cause, ErrManagedWorkspaceCapacityUncertain) && !errors.Is(cause, ErrWorkspaceCreatorUnknown) {
		return cause
	}
	s.logger.ErrorContext(ctx, "workspace capacity accounting uncertain", "workspace_id", actor.WorkspaceID.String(), "request_id", audit.RequestID)
	auditErr := s.audit(ctx, s.db, AuditEvent{
		EventType: "workspace.capacity.uncertain", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "workspace", TargetKey: int64(actor.WorkspaceID),
		Action: "workspace.capacity.admit", Outcome: "denied",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		CreatedAt: s.now().UTC(),
	})
	return errors.Join(cause, auditErr)
}
