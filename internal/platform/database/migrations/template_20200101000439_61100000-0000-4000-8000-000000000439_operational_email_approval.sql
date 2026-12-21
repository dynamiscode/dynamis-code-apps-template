CREATE TABLE workspace_email_operational_approvals (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('approved', 'withdrawn')),
    lawful_basis TEXT NOT NULL DEFAULT '',
    policy_version TEXT NOT NULL DEFAULT '',
    categories TEXT NOT NULL DEFAULT '[]',
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    approved_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    approved_at TEXT,
    withdrawn_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    withdrawn_at TEXT,
    updated_at TEXT NOT NULL
);
