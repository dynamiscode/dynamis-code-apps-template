package identityusecases

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for workspace invitation and
// token lifecycle actions. Token-scoped invitation flows stay single-action.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"workspace_invitation_create",
		"workspace_invitation_resend",
		"workspace_invitation_revoke",
		"workspace_member_token_create",
		"workspace_member_token_update",
		"workspace_member_token_revoke",
		"workspace_token_create",
		"workspace_token_update",
		"workspace_token_revoke",
		"provisioning_credential_create",
		"provisioning_credential_revoke",
		"scim_token_create",
		"scim_token_revoke",
	})
}
