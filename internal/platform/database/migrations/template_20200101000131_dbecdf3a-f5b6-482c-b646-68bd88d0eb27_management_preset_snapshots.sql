CREATE TABLE management_preset_reviews (
    secret_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES managed_workspace_relationships(workspace_id) ON DELETE CASCADE,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_user_id BIGINT NOT NULL REFERENCES users(id),
    actor_member_id BIGINT NOT NULL,
    actor_role_revision BIGINT NOT NULL,
    controls TEXT NOT NULL,
    state_snapshot TEXT NOT NULL,
    connection_snapshot TEXT NOT NULL DEFAULT '',
    expires_at TEXT NOT NULL
);

CREATE TABLE management_preset_proposals (
    proposal_id BIGINT PRIMARY KEY REFERENCES managed_workspace_grant_proposals(id) ON DELETE CASCADE,
    controls TEXT NOT NULL,
    state_snapshot TEXT NOT NULL,
    connection_snapshot TEXT NOT NULL DEFAULT ''
);

CREATE TABLE management_preset_invitation_offers (
    invitation_id BIGINT PRIMARY KEY REFERENCES managed_workspace_invitations(id) ON DELETE CASCADE,
    controls TEXT NOT NULL,
    connection_snapshot TEXT NOT NULL DEFAULT ''
);
