CREATE TABLE client_email_challenges (
    token_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    email TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    consumed_at TEXT,
    invalidated_at TEXT,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX client_email_challenges_rate_idx ON client_email_challenges (workspace_id, client_id, created_at);

CREATE TABLE client_email_verification_history (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    email TEXT NOT NULL,
    method TEXT NOT NULL CHECK (method IN ('challenge', 'attestation', 'address_changed')),
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    evidence TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX client_email_verification_history_client_idx ON client_email_verification_history (workspace_id, client_id, id);
