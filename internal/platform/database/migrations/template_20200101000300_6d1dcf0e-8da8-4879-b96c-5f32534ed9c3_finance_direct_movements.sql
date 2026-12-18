CREATE TABLE finance_direct_movements (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    transaction_id BIGINT NOT NULL REFERENCES transactions_entries(id) ON DELETE CASCADE,
    movement_id BIGINT REFERENCES finance_account_movements(id) ON DELETE CASCADE,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    counterparty TEXT NOT NULL,
    receipt_category TEXT NOT NULL DEFAULT '',
    support_reference TEXT NOT NULL,
    correction_of BIGINT REFERENCES finance_direct_movements(id) ON DELETE CASCADE,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, movement_id),
    UNIQUE (workspace_id, correction_of)
);

CREATE UNIQUE INDEX finance_direct_transaction_idx ON finance_direct_movements (workspace_id, transaction_id) WHERE correction_of IS NULL;
CREATE UNIQUE INDEX finance_direct_support_reference_idx ON finance_direct_movements (workspace_id, support_reference) WHERE support_reference <> '';
