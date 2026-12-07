CREATE TABLE workspace_deletion_reviews (
    secret_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    state_hash TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX workspace_deletion_reviews_expiry_idx ON workspace_deletion_reviews (expires_at);
