package transactions

import (
	"context"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// TransactionSettingsView mirrors the legacy transaction-settings overview:
// any one of the payment-method or expense-category permissions opens it, and
// feature state is reported as a fact rather than inferred from permissions.
type TransactionSettingsView struct {
	WorkspaceID         int64  `json:"workspaceId"`
	WorkspaceName       string `json:"workspaceName"`
	TransactionsEnabled bool   `json:"transactionsEnabled"`
	CanReadMethods      bool   `json:"canReadMethods"`
	CanCreateMethod     bool   `json:"canCreateMethod"`
	CanUpdateMethod     bool   `json:"canUpdateMethod"`
	CanReadCategories   bool   `json:"canReadCategories"`
	CanCreateCategory   bool   `json:"canCreateCategory"`
	CanUpdateCategory   bool   `json:"canUpdateCategory"`
	CanArchiveCategory  bool   `json:"canArchiveCategory"`
}

// TransactionSettings reports the transaction feature state and the actor's
// applicable permissions for the settings overview.
func (s *Service) TransactionSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (TransactionSettingsView, error) {
	out := TransactionSettingsView{WorkspaceID: int64(workspace)}
	grants := []struct {
		permission identity.Permission
		target     *bool
	}{
		{"payment_methods:read", &out.CanReadMethods},
		{"payment_methods:create", &out.CanCreateMethod},
		{"payment_methods:update", &out.CanUpdateMethod},
		{"expense_categories:read", &out.CanReadCategories},
		{"expense_categories:create", &out.CanCreateCategory},
		{"expense_categories:update", &out.CanUpdateCategory},
		{"expense_categories:archive", &out.CanArchiveCategory},
	}
	if plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read"); err != nil || len(plan.Grants) == 0 {
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return TransactionSettingsView{}, err
		}
		return TransactionSettingsView{}, identity.ErrForbidden
	}
	for _, grant := range grants {
		plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, grant.permission)
		if err == nil {
			if len(plan.Grants) > 0 {
				*grant.target = true
			}
			continue
		}
		if !errors.Is(err, identity.ErrForbidden) {
			return TransactionSettingsView{}, err
		}
	}
	enabled, err := s.auth.FeatureAvailable(ctx, workspace, "transactions")
	if err != nil {
		return TransactionSettingsView{}, err
	}
	out.TransactionsEnabled = enabled
	if workspaces, listErr := s.auth.ListWorkspaces(ctx, actor.UserID); listErr == nil {
		for _, candidate := range workspaces {
			if candidate.ID == workspace {
				out.WorkspaceName = candidate.Name
			}
		}
	}
	return out, nil
}
