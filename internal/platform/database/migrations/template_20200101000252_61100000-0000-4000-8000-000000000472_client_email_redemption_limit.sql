CREATE TABLE client_email_redemption_limits (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    window_start TEXT NOT NULL,
    attempts INTEGER NOT NULL CHECK (attempts > 0)
);
