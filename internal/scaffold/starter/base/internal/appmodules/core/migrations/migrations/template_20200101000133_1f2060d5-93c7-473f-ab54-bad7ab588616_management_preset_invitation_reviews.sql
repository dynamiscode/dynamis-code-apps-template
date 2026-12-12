CREATE TABLE management_preset_invitation_reviews (
    secret_hash TEXT PRIMARY KEY,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_user_id BIGINT NOT NULL REFERENCES users(id),
    actor_member_id BIGINT NOT NULL REFERENCES workspace_members(id) ON DELETE CASCADE,
    actor_role_revision BIGINT NOT NULL,
    email TEXT NOT NULL,
    controls TEXT NOT NULL,
    authority_snapshot TEXT NOT NULL,
    connection_snapshot TEXT NOT NULL DEFAULT '',
    source_updated_at TEXT NOT NULL DEFAULT '',
    expires_at TEXT NOT NULL
);
