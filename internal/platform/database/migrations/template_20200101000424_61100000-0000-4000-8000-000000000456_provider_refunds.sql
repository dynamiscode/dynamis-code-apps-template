CREATE UNIQUE INDEX finance_account_movements_workspace_id_idx ON finance_account_movements(workspace_id, id);

CREATE TABLE finance_provider_refunds (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    collection_id BIGINT NOT NULL,
    account_id BIGINT,
    movement_id BIGINT,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    reference TEXT NOT NULL,
    reason TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, reference),
    UNIQUE (workspace_id, operation_key),
    FOREIGN KEY (workspace_id, collection_id) REFERENCES finance_provider_collections(workspace_id, id),
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id),
    FOREIGN KEY (workspace_id, movement_id) REFERENCES finance_account_movements(workspace_id, id)
);
CREATE INDEX finance_provider_refunds_collection_idx ON finance_provider_refunds(workspace_id, collection_id, effective_on);
