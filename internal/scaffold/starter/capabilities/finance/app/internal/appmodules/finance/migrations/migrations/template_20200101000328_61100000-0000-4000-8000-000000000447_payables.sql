CREATE TABLE finance_payables (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    supplier_id BIGINT NOT NULL,
    category_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    due_on TEXT NOT NULL,
    canceled BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id),
    FOREIGN KEY (workspace_id, category_id) REFERENCES transactions_expense_categories(workspace_id, id),
    UNIQUE (workspace_id, id)
);
CREATE INDEX finance_payables_supplier_idx ON finance_payables(workspace_id, supplier_id);
CREATE TABLE finance_payable_operations (
    workspace_id BIGINT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    payable_id BIGINT NOT NULL,
    result_json TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, operation_key)
);
CREATE TABLE finance_payable_revisions (
    workspace_id BIGINT NOT NULL,
    payable_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    category_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    due_on TEXT NOT NULL,
    canceled BOOLEAN NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, payable_id, revision),
    FOREIGN KEY (workspace_id, category_id) REFERENCES transactions_expense_categories(workspace_id, id),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id) ON DELETE CASCADE
);
CREATE TABLE finance_payable_payments (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    payable_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    transaction_id BIGINT NOT NULL REFERENCES transactions_entries(id),
    movement_id BIGINT REFERENCES finance_account_movements(id),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    effective_on TEXT NOT NULL,
    correction_of BIGINT,
    reason TEXT NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, correction_of),
    UNIQUE (workspace_id, movement_id),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id),
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id),
    FOREIGN KEY (workspace_id, correction_of) REFERENCES finance_payable_payments(workspace_id, id)
);
CREATE UNIQUE INDEX finance_payable_payment_transaction_idx ON finance_payable_payments(workspace_id, transaction_id) WHERE correction_of IS NULL;
