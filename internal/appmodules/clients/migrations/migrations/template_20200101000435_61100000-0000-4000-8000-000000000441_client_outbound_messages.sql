CREATE TABLE client_outbound_messages (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('operational', 'promotional')),
    channel TEXT NOT NULL DEFAULT 'email' CHECK (channel = 'email'),
    recipient_address TEXT NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    request_key TEXT NOT NULL,
    grant_version BIGINT NOT NULL DEFAULT 0,
    dispatch_id BIGINT UNIQUE REFERENCES client_email_dispatches(id) ON DELETE CASCADE,
    reconciled_at TEXT,
    reconciled_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reconciliation_outcome TEXT NOT NULL DEFAULT '',
    reconciliation_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, request_key),
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX client_outbound_messages_client_idx ON client_outbound_messages (workspace_id, client_id, id);
