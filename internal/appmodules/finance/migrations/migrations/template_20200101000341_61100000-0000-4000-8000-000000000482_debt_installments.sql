CREATE TABLE finance_debt_installments (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    debt_id BIGINT NOT NULL,
    due_on TEXT NOT NULL,
    principal_minor BIGINT NOT NULL CHECK (principal_minor > 0),
    revision BIGINT NOT NULL DEFAULT 1,
    FOREIGN KEY (workspace_id, debt_id) REFERENCES finance_debts(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, id)
);
CREATE INDEX finance_debt_installments_debt_idx ON finance_debt_installments(workspace_id, debt_id, due_on, id);
CREATE TABLE finance_debt_installment_changes (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    debt_id BIGINT NOT NULL,
    installment_id BIGINT NOT NULL,
    due_on TEXT NOT NULL,
    principal_minor BIGINT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_revision BIGINT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, debt_id) REFERENCES finance_debts(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, installment_id) REFERENCES finance_debt_installments(workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE TABLE finance_debt_allocation_changes (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    debt_id BIGINT NOT NULL,
    repayment_id BIGINT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_revision BIGINT NOT NULL,
    result_outstanding_minor BIGINT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, debt_id) REFERENCES finance_debts(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, repayment_id) REFERENCES finance_debt_repayments(workspace_id, id),
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, id)
);
CREATE INDEX finance_debt_allocation_changes_repayment_idx ON finance_debt_allocation_changes(workspace_id, repayment_id, id);
CREATE TABLE finance_debt_installment_allocations (
    workspace_id BIGINT NOT NULL,
    change_id BIGINT NOT NULL,
    installment_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    FOREIGN KEY (workspace_id, change_id) REFERENCES finance_debt_allocation_changes(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, installment_id) REFERENCES finance_debt_installments(workspace_id, id),
    PRIMARY KEY (workspace_id, change_id, installment_id)
);
