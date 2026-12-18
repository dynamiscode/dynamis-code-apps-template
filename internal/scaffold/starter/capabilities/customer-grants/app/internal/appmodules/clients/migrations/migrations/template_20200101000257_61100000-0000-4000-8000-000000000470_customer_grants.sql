CREATE TABLE customer_grants (
    token_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    email TEXT NOT NULL,
    attested_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    evidence TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    accepted_at TEXT,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TEXT,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX customer_grants_client_idx ON customer_grants (workspace_id, client_id, created_at);
CREATE TABLE customer_grant_attempts (user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE, window_start TEXT NOT NULL, attempts INTEGER NOT NULL, PRIMARY KEY (user_id, window_start));
CREATE INDEX customer_grant_attempts_window_idx ON customer_grant_attempts (window_start);
