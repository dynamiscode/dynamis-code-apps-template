CREATE TABLE transactions_create_receipts (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    entry_id BIGINT REFERENCES transactions_entries(id),
    PRIMARY KEY (workspace_id, user_id, request_id)
);
