ALTER TABLE finance_payables ADD COLUMN document_number TEXT NOT NULL DEFAULT '';
ALTER TABLE finance_payables ADD COLUMN classification TEXT NOT NULL DEFAULT '';

CREATE TABLE finance_expected_expenses (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    supplier_id BIGINT NOT NULL,
    concept TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    due_on TEXT NOT NULL,
    payable_id BIGINT,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, payable_id),
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id)
);
CREATE INDEX finance_expected_expenses_supplier_idx ON finance_expected_expenses(workspace_id, supplier_id);

CREATE TABLE finance_expected_expense_reviews (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    expected_expense_id BIGINT NOT NULL,
    request_hash TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, token),
    FOREIGN KEY (workspace_id, expected_expense_id) REFERENCES finance_expected_expenses(workspace_id, id) ON DELETE CASCADE
);

CREATE TABLE finance_expected_expense_operations (
    workspace_id BIGINT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    expected_expense_id BIGINT NOT NULL,
    payable_id BIGINT,
    created_by BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, operation_key),
    FOREIGN KEY (workspace_id, expected_expense_id) REFERENCES finance_expected_expenses(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id)
);
