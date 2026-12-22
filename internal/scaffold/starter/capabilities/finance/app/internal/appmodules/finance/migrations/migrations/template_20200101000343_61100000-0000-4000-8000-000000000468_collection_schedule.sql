CREATE TABLE finance_receivable_collection_history (
    workspace_id BIGINT NOT NULL,
    receivable_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    expected_on TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, receivable_id) REFERENCES finance_receivables(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, receivable_id, revision),
    UNIQUE (workspace_id, operation_key)
);
