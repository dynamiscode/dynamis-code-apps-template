CREATE TABLE ai_workspace_models (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    reasoning_levels TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, model)
);

CREATE TABLE ai_role_grants (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    granted INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, role)
);

CREATE TABLE ai_member_grants (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
);

CREATE TABLE ai_user_preferences (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    default_model TEXT NOT NULL DEFAULT '',
    reasoning_level TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
);

ALTER TABLE ai_conversations ADD COLUMN reasoning_level TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_runs ADD COLUMN provider_reasoning TEXT NOT NULL DEFAULT '';

CREATE TABLE ai_action_approvals (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL REFERENCES ai_runs(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    operation TEXT NOT NULL,
    args_hash TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending',
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    decided_at TEXT
);
CREATE INDEX ai_action_approvals_pending_idx ON ai_action_approvals(workspace_id, user_id, state);

INSERT INTO ai_workspace_models (workspace_id, model, reasoning_levels, created_at)
SELECT workspace_id, model, '[]', updated_at
FROM workspace_ai_settings
WHERE TRIM(model) <> '';
