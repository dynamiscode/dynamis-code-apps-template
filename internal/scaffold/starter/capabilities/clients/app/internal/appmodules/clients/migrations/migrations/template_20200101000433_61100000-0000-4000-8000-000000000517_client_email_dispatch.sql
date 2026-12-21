CREATE TABLE client_email_dispatches (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('operational', 'promotional')),
    channel TEXT NOT NULL DEFAULT 'email' CHECK (channel = 'email'),
    template TEXT NOT NULL,
    source_type TEXT NOT NULL,
    source_id BIGINT NOT NULL CHECK (source_id > 0),
    source_version TEXT NOT NULL DEFAULT '',
    request_key TEXT NOT NULL,
    recipient_address TEXT NOT NULL DEFAULT '',
    grant_version BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL CHECK (status IN ('queued', 'dispatching', 'accepted', 'delivered', 'failed', 'unknown', 'suppressed', 'canceled', 'reconciliation')),
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    idempotency_key TEXT NOT NULL DEFAULT '',
    request_hash TEXT NOT NULL DEFAULT '',
    token_key_version INTEGER NOT NULL DEFAULT 0,
    provider_message_id TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    requester_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    requester_token_id BIGINT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    first_attempt_at TEXT,
    last_attempt_at TEXT,
    completed_at TEXT,
    UNIQUE (workspace_id, request_key),
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX client_email_dispatches_client_idx ON client_email_dispatches (workspace_id, client_id, id);
CREATE INDEX client_email_dispatches_status_idx ON client_email_dispatches (workspace_id, status);

CREATE TABLE client_email_dispatch_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    dispatch_id BIGINT NOT NULL REFERENCES client_email_dispatches(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('queued', 'attempt', 'outcome', 'suppressed')),
    status TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    provider_event_id TEXT,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, provider_event_id)
);

CREATE INDEX client_email_dispatch_events_dispatch_idx ON client_email_dispatch_events (dispatch_id, id);
