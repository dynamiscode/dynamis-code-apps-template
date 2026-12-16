CREATE TABLE ai_unrestricted_exception_settings (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL
);

CREATE TABLE ai_unrestricted_action_enablements (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    action_name TEXT NOT NULL,
    catalog_version TEXT NOT NULL,
    enabled_by_user_id BIGINT NOT NULL,
    enabled_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, action_name)
);

CREATE TABLE ai_unrestricted_action_grants (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    action_name TEXT NOT NULL,
    catalog_version TEXT NOT NULL,
    grant_version TEXT NOT NULL,
    granted_by_user_id BIGINT NOT NULL,
    granted_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id, action_name)
);
CREATE INDEX ai_unrestricted_action_grants_action_idx ON ai_unrestricted_action_grants(workspace_id, action_name);

ALTER TABLE ai_approvals ADD COLUMN exception_used INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_approvals ADD COLUMN exception_catalog_version TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_approvals ADD COLUMN exception_grant_version TEXT NOT NULL DEFAULT '';
