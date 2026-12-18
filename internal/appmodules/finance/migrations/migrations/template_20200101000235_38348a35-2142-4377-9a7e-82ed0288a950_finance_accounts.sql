CREATE TABLE finance_accounts (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    currency TEXT NOT NULL,
    opening_amount_minor BIGINT NOT NULL CHECK (opening_amount_minor >= 0),
    opening_on TEXT NOT NULL,
    opening_reference TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    operation_key TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);

CREATE TABLE finance_account_movements (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL,
    effective_on TEXT NOT NULL,
    source_type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, operation_key),
    CHECK ((source_type = 'opening' AND amount_minor >= 0) OR (source_type <> 'opening' AND amount_minor <> 0))
);

CREATE UNIQUE INDEX finance_one_opening_per_account_idx ON finance_account_movements (workspace_id, account_id) WHERE source_type = 'opening';

CREATE TABLE finance_account_revisions (
    workspace_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    name TEXT NOT NULL,
    archived BOOLEAN NOT NULL,
    operation_key TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, account_id, revision),
    UNIQUE (workspace_id, operation_key)
);

CREATE INDEX finance_accounts_workspace_archive_idx ON finance_accounts (workspace_id, archived, id);
CREATE INDEX finance_movements_account_date_idx ON finance_account_movements (workspace_id, account_id, effective_on, id);
