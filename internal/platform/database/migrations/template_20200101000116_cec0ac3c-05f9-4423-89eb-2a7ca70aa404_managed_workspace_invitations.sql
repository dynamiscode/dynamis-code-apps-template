CREATE TABLE managed_workspace_relationships (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id),
    created_at TEXT NOT NULL,
    CHECK (workspace_id <> managing_workspace_id)
);

CREATE INDEX managed_workspace_relationships_manager_idx
    ON managed_workspace_relationships (managing_workspace_id, workspace_id);

CREATE TABLE managed_workspace_limits (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    descendant_workspace_limit BIGINT CHECK (descendant_workspace_limit >= 0),
    membership_limit BIGINT CHECK (membership_limit >= 0)
);

CREATE TABLE managed_workspace_capacity_revision (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    revision BIGINT NOT NULL
);

INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0);

CREATE TABLE managed_workspace_invitations (
    id {{integer_pk}},
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id),
    invited_by_user_id BIGINT NOT NULL REFERENCES users(id),
    email TEXT NOT NULL,
    secret_hash TEXT UNIQUE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    accepted_at TEXT,
    declined_at TEXT,
    revoked_at TEXT,
    delivery_failed_at TEXT,
    accepted_workspace_id BIGINT REFERENCES workspaces(id),
    CHECK (accepted_workspace_id IS NULL OR accepted_at IS NOT NULL)
);

CREATE INDEX managed_workspace_invitations_manager_idx
    ON managed_workspace_invitations (managing_workspace_id, created_at);

CREATE TABLE managed_workspace_invitation_handoffs (
    token_hash TEXT PRIMARY KEY,
    binding_hash TEXT NOT NULL,
    invitation_id BIGINT NOT NULL REFERENCES managed_workspace_invitations(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    consumed_at TEXT
);

CREATE INDEX managed_workspace_invitation_handoffs_invitation_idx
    ON managed_workspace_invitation_handoffs (invitation_id);

CREATE TABLE managed_workspace_invitation_verifications (
    token_hash TEXT PRIMARY KEY,
    invitation_id BIGINT NOT NULL REFERENCES managed_workspace_invitations(id) ON DELETE CASCADE,
    invitation_secret_hash TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX managed_workspace_invitation_verifications_invitation_idx
    ON managed_workspace_invitation_verifications (invitation_id);

CREATE TABLE workspace_creation_allowances (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    workspace_limit BIGINT NOT NULL CHECK (workspace_limit >= 0)
);

CREATE TABLE workspace_creator_attributions (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    creator_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX workspace_creator_attributions_user_idx
    ON workspace_creator_attributions (creator_user_id);
