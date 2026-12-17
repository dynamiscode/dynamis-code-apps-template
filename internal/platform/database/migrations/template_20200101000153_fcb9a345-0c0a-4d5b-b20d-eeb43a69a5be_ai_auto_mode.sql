CREATE TABLE ai_auto_role_grants (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    granted INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, role)
);

CREATE TABLE ai_auto_member_grants (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
);

ALTER TABLE ai_conversations ADD COLUMN mode_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_runs ADD COLUMN mode TEXT NOT NULL DEFAULT 'require_approval';
ALTER TABLE ai_approvals ADD COLUMN mode TEXT NOT NULL DEFAULT 'require_approval';
ALTER TABLE ai_approvals ADD COLUMN risk_class TEXT NOT NULL DEFAULT 'unclassified';
ALTER TABLE ai_approvals ADD COLUMN risk_category TEXT NOT NULL DEFAULT '';
