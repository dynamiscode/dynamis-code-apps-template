-- Per-workspace Resend delivery webhook configuration and verified event receipts.
ALTER TABLE workspace_email_settings ADD COLUMN resend_webhook_endpoint_token TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_email_settings ADD COLUMN encrypted_resend_webhook_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_email_settings ADD COLUMN resend_webhook_secret_key_version INTEGER NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX workspace_email_settings_resend_webhook_token_idx
    ON workspace_email_settings (resend_webhook_endpoint_token)
    WHERE resend_webhook_endpoint_token <> '';

CREATE TABLE workspace_email_webhook_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider = 'resend'),
    provider_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    provider_message_id TEXT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('accepted', 'delivered', 'failed', 'unknown')),
    received_at TEXT NOT NULL,
    UNIQUE (workspace_id, provider_event_id)
);

CREATE INDEX workspace_email_webhook_events_workspace_idx
    ON workspace_email_webhook_events (workspace_id, id);
