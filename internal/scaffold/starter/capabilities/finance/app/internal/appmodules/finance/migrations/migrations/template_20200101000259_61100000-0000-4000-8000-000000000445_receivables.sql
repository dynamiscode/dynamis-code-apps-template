CREATE TABLE finance_receivables (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL,
    engagement_id BIGINT REFERENCES engagements(id),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    issue_on TEXT NOT NULL,
    due_on TEXT NOT NULL DEFAULT '',
    canceled BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients(workspace_id, id),
    UNIQUE (workspace_id, id)
);
CREATE INDEX finance_receivables_client_idx ON finance_receivables(workspace_id, client_id);
CREATE TABLE finance_receivable_revisions (
    workspace_id BIGINT NOT NULL,
    receivable_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    issue_on TEXT NOT NULL,
    due_on TEXT NOT NULL,
    canceled BOOLEAN NOT NULL,
    reason TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, receivable_id) REFERENCES finance_receivables(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, receivable_id, revision),
    UNIQUE (workspace_id, operation_key)
);
CREATE TABLE finance_receivable_adjustments (
    workspace_id BIGINT NOT NULL,
    receivable_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    line SMALLINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    currency TEXT NOT NULL,
    FOREIGN KEY (workspace_id, receivable_id, revision) REFERENCES finance_receivable_revisions(workspace_id, receivable_id, revision) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, receivable_id, revision, line)
);
