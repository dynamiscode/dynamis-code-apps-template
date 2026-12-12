package identity

import "context"

func (s *Service) ManagedWorkspaceInvitationReturnActive(ctx context.Context, token, binding string) bool {
	if token == "" || binding == "" {
		return false
	}
	var bindingHash string
	err := s.queryRow(ctx, s.db, `SELECT h.binding_hash FROM managed_workspace_invitation_handoffs h JOIN managed_workspace_invitations i ON i.id = h.invitation_id WHERE h.token_hash = ? AND h.consumed_at IS NULL AND h.expires_at > ? AND i.expires_at > ? AND i.secret_hash IS NOT NULL AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL`, hashSecret(token), timestamp(s.now().UTC()), timestamp(s.now().UTC())).Scan(&bindingHash)
	return err == nil && equalSecretHash(binding, bindingHash)
}
