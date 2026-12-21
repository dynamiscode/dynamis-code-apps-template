CREATE TABLE client_followup_settings (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    template_subject TEXT NOT NULL DEFAULT '',
    template_body TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE client_follow_ups (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('complimentary-attendance')),
    event_id BIGINT NOT NULL CHECK (event_id > 0),
    event_booking_id BIGINT NOT NULL CHECK (event_booking_id > 0),
    event_label TEXT NOT NULL DEFAULT '',
    event_version TEXT NOT NULL DEFAULT '',
    purpose TEXT NOT NULL CHECK (purpose = 'promotional'),
    channel TEXT NOT NULL CHECK (channel = 'email'),
    template TEXT NOT NULL,
    template_revision BIGINT NOT NULL DEFAULT 0,
    recipient_address TEXT NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    scheduled_at TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'canceled', 'suppressed')),
    suppression_reason TEXT NOT NULL DEFAULT '',
    dispatch_id BIGINT UNIQUE REFERENCES client_email_dispatches(id) ON DELETE SET NULL,
    request_key TEXT NOT NULL,
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    canceled_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    canceled_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, request_key),
    UNIQUE (workspace_id, event_type, event_id, purpose, channel),
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX client_follow_ups_client_idx ON client_follow_ups (workspace_id, client_id, id);
CREATE INDEX client_follow_ups_dispatch_idx ON client_follow_ups (workspace_id, dispatch_id);
