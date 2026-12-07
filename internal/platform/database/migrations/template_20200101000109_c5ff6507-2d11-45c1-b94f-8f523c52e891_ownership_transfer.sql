CREATE TABLE workspace_ownership_transfers (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    transfer_id TEXT NOT NULL UNIQUE,
    owner_user_id BIGINT NOT NULL REFERENCES users(id),
    target_member_id BIGINT NOT NULL,
    target_user_id BIGINT NOT NULL REFERENCES users(id),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE ownership_reauthentication_proofs (
    secret_hash TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    operation TEXT NOT NULL CHECK (operation IN ('propose', 'accept')),
    target_member_id BIGINT NOT NULL,
    transfer_id TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE ownership_oidc_requests (
    state_hash TEXT PRIMARY KEY REFERENCES oidc_transactions(state_hash) ON DELETE CASCADE,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    operation TEXT NOT NULL CHECK (operation IN ('propose', 'accept')),
    target_member_id BIGINT NOT NULL,
    transfer_id TEXT NOT NULL
);
