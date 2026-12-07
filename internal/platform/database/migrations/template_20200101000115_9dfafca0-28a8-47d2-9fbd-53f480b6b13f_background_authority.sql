CREATE TABLE webhook_authority (
    webhook_id BIGINT PRIMARY KEY REFERENCES webhooks(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_id BIGINT NOT NULL REFERENCES api_tokens(id) ON DELETE CASCADE,
    scopes TEXT NOT NULL
);

CREATE TABLE workspace_reminder_authority (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_id BIGINT NOT NULL REFERENCES api_tokens(id) ON DELETE CASCADE,
    scopes TEXT NOT NULL
);

CREATE TABLE workspace_intake_email_authority (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_id BIGINT NOT NULL REFERENCES api_tokens(id) ON DELETE CASCADE
);
