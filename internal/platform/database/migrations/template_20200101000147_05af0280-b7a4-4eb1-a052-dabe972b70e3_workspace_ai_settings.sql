CREATE TABLE workspace_ai_settings (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    provider TEXT NOT NULL DEFAULT 'openai',
    model TEXT NOT NULL DEFAULT '',
    encrypted_api_key TEXT NOT NULL DEFAULT '',
    secret_key_version INTEGER NOT NULL DEFAULT 0,
    workspace_monthly_budget_cents BIGINT NOT NULL DEFAULT 0,
    user_monthly_budget_cents BIGINT NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 0,
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
