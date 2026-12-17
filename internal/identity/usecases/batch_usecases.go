package identityusecases

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for workspace invitation and
// token lifecycle actions. Token-scoped invitation flows stay single-action.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"workspace_invitation_create_v1",
		"workspace_invitation_resend_v1",
		"workspace_invitation_revoke_v1",
		"workspace_member_token_create_v1",
		"workspace_member_token_update_v1",
		"workspace_member_token_revoke_v1",
		"workspace_token_create_v1",
		"workspace_token_update_v1",
		"workspace_token_revoke_v1",
		"provisioning_credential_create_v1",
		"provisioning_credential_revoke_v1",
		"scim_token_create_v1",
		"scim_token_revoke_v1",
	})
}
