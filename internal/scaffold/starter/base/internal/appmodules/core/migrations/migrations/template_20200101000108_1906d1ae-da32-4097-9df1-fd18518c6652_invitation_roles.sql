ALTER TABLE invitations ADD COLUMN role_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE invitations ADD COLUMN role_snapshot TEXT NOT NULL DEFAULT '';
ALTER TABLE invitations ADD COLUMN issuer_permission TEXT NOT NULL DEFAULT 'invitations:create';

CREATE UNIQUE INDEX invitations_active_email_case_idx ON invitations (workspace_id, lower(active_email));

CREATE TABLE invitation_email_verifications (
    token_hash TEXT PRIMARY KEY,
    invitation_id BIGINT NOT NULL REFERENCES invitations(id) ON DELETE CASCADE,
    invitation_secret_hash TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    consumed_at TEXT
);
