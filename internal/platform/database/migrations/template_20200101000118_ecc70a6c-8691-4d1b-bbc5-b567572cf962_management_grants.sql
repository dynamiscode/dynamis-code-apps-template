ALTER TABLE managed_workspace_invitations ADD COLUMN grants TEXT NOT NULL DEFAULT '{}';
ALTER TABLE managed_workspace_relationships ADD COLUMN grants TEXT NOT NULL DEFAULT '{}';
ALTER TABLE managed_workspace_relationships ADD COLUMN grants_revision BIGINT NOT NULL DEFAULT 0;
ALTER TABLE workspace_members ADD COLUMN management_role_revision BIGINT NOT NULL DEFAULT 0;

CREATE TABLE managed_workspace_grant_proposals (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES managed_workspace_relationships(workspace_id) ON DELETE CASCADE,
    managing_workspace_id BIGINT NOT NULL REFERENCES workspaces(id),
    proposed_by_user_id BIGINT NOT NULL REFERENCES users(id),
    proposer_member_id BIGINT NOT NULL,
    proposer_role_revision BIGINT NOT NULL,
    grants TEXT NOT NULL,
    grants_revision BIGINT NOT NULL,
    authority_snapshot TEXT NOT NULL,
    created_at TEXT NOT NULL,
    resolved_at TEXT,
    outcome TEXT
);

CREATE UNIQUE INDEX managed_workspace_grant_proposals_pending_idx
    ON managed_workspace_grant_proposals (workspace_id) WHERE resolved_at IS NULL;
