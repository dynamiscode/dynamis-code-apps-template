CREATE TABLE managed_workspace_grant_reviews (
    secret_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES managed_workspace_relationships(workspace_id) ON DELETE CASCADE,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    actor_member_id BIGINT NOT NULL,
    actor_role_revision BIGINT NOT NULL,
    grants_revision BIGINT NOT NULL,
    proposed_grants TEXT NOT NULL,
    authority_snapshot TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX managed_workspace_grant_reviews_expiry_idx ON managed_workspace_grant_reviews (expires_at);
