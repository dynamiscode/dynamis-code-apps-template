CREATE TABLE managed_workspace_deletions (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id),
    original_manager_id BIGINT REFERENCES workspaces(id),
    original_grants TEXT,
    deleted_at TEXT NOT NULL,
    recovery_deadline TEXT NOT NULL,
    cleanup_started_at TEXT,
    expiry_warned_at TEXT
);

CREATE TABLE managed_workspace_deletion_owners (
    workspace_id BIGINT NOT NULL REFERENCES managed_workspace_deletions(workspace_id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id),
    PRIMARY KEY (workspace_id, user_id)
);

CREATE TABLE managed_workspace_deletion_schedules (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    requested_by_user_id BIGINT NOT NULL REFERENCES users(id),
    scheduled_at TEXT NOT NULL
);
