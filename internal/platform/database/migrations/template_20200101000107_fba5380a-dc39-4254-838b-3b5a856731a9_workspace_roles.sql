CREATE TABLE workspace_roles (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    version BIGINT NOT NULL,
    name TEXT NOT NULL,
    parents TEXT NOT NULL,
    grants TEXT NOT NULL,
    PRIMARY KEY (workspace_id, id)
);

CREATE UNIQUE INDEX workspace_roles_name_idx ON workspace_roles (workspace_id, lower(name));

CREATE UNIQUE INDEX workspace_members_workspace_id_id_idx ON workspace_members (workspace_id, id);

CREATE TABLE workspace_role_assignments (
    workspace_id BIGINT NOT NULL,
    member_id BIGINT NOT NULL REFERENCES workspace_members(id) ON DELETE CASCADE,
    role_id TEXT NOT NULL,
    PRIMARY KEY (workspace_id, member_id, role_id),
    FOREIGN KEY (workspace_id, role_id) REFERENCES workspace_roles(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, member_id) REFERENCES workspace_members(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX workspace_role_assignments_role_idx ON workspace_role_assignments (workspace_id, role_id);

CREATE TABLE workspace_role_revisions (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL
);

CREATE TABLE workspace_role_previews (
    token_hash TEXT PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    change_hash TEXT NOT NULL,
    state_hash TEXT NOT NULL,
    revision BIGINT NOT NULL,
    expires_at TEXT NOT NULL
);
