CREATE TABLE managed_email_connections (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    sender_address TEXT NOT NULL,
    sender_name TEXT NOT NULL,
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    username TEXT NOT NULL,
    encrypted_password TEXT NOT NULL,
    secret_key_version INTEGER NOT NULL,
    encrypted_account_token TEXT NOT NULL,
    account_secret_key_version INTEGER NOT NULL,
    sender_domain_status TEXT NOT NULL,
    source_updated_at TEXT NOT NULL,
    delivery_failed INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, managing_workspace_id)
);
