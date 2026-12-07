ALTER TABLE scim_tokens ADD COLUMN scopes TEXT NOT NULL DEFAULT '';

CREATE TABLE scim_workspace_settings (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    default_role_id TEXT NOT NULL
);
