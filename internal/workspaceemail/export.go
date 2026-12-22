package workspaceemail

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type OperationalApprovalExport struct {
	Status            string           `json:"status"`
	LawfulBasis       string           `json:"lawfulBasis"`
	PolicyVersion     string           `json:"policyVersion"`
	Categories        []string         `json:"categories"`
	Revision          int64            `json:"revision"`
	ApprovedByUserID  *identity.UserID `json:"approvedByUserId"`
	ApprovedAt        *time.Time       `json:"approvedAt"`
	WithdrawnByUserID *identity.UserID `json:"withdrawnByUserId"`
	WithdrawnAt       *time.Time       `json:"withdrawnAt"`
	UpdatedAt         *time.Time       `json:"updatedAt"`
}

// ExportSection contributes the non-secret workspace operational email
// approval record for authorized exports. Provider credentials and secrets are
// never included.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if limit <= 0 {
		return nil, 0, nil
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "workspace_email:read")
	if errors.Is(err, identity.ErrForbidden) {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "workspace_email:read")
	}
	if errors.Is(err, identity.ErrForbidden) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		return nil, 0, nil
	}
	approval, err := LoadOperationalApprovalTx(ctx, tx, s.driver, workspaceID)
	if err != nil {
		return nil, 0, err
	}
	if approval.Status == OperationalApprovalStatusNotConfigured {
		return nil, 0, nil
	}
	return map[string]any{
		"workspaceEmailOperationalApproval": OperationalApprovalExport{
			Status: approval.Status, LawfulBasis: approval.LawfulBasis, PolicyVersion: approval.PolicyVersion,
			Categories: approval.Categories, Revision: approval.Revision,
			ApprovedByUserID: approval.ApprovedByUserID, ApprovedAt: approval.ApprovedAt,
			WithdrawnByUserID: approval.WithdrawnByUserID, WithdrawnAt: approval.WithdrawnAt,
			UpdatedAt: approval.UpdatedAt,
		},
	}, 1, nil
}
