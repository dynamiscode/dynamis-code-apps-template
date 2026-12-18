CREATE TABLE finance_debts (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT,
    supplier_id BIGINT,
    counterparty TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('owe', 'owed')),
    principal_minor BIGINT NOT NULL CHECK (principal_minor > 0),
    currency TEXT NOT NULL,
    start_on TEXT NOT NULL,
    loan_movement_id BIGINT,
    revision BIGINT NOT NULL DEFAULT 1,
    operation_key TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients(workspace_id, id),
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, loan_movement_id),
    CHECK ((CASE WHEN client_id IS NULL THEN 0 ELSE 1 END) + (CASE WHEN supplier_id IS NULL THEN 0 ELSE 1 END) + (CASE WHEN counterparty = '' THEN 0 ELSE 1 END) = 1)
);
CREATE TABLE finance_debt_repayments (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    debt_id BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    effective_on TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_revision BIGINT NOT NULL,
    result_outstanding_minor BIGINT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, debt_id) REFERENCES finance_debts(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE TABLE finance_debt_repayment_reversals (
    workspace_id BIGINT NOT NULL,
    repayment_id BIGINT NOT NULL,
    correction_movement_id BIGINT NOT NULL,
    effective_on TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, repayment_id) REFERENCES finance_debt_repayments(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, repayment_id)
);
CREATE INDEX finance_debt_repayments_debt_idx ON finance_debt_repayments(workspace_id, debt_id);
CREATE INDEX finance_debt_repayments_movement_idx ON finance_debt_repayments(workspace_id, movement_id);
