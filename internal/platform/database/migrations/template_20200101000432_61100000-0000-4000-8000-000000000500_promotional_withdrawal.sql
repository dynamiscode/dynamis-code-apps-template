CREATE TABLE client_promotional_withdrawal_tokens (
    token_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    address TEXT NOT NULL,
    grant_version BIGINT NOT NULL REFERENCES client_communication_preference_events(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    consumed_at TEXT,
    invalidated_at TEXT,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX client_promotional_withdrawal_client_idx ON client_promotional_withdrawal_tokens (workspace_id, client_id);
