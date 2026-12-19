CREATE TABLE finance_payable_credits (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    payable_id BIGINT NOT NULL,
    supplier_id BIGINT NOT NULL,
    reference TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('applied', 'pending_review')),
    correction_of BIGINT,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, correction_of),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id),
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id),
    FOREIGN KEY (workspace_id, correction_of) REFERENCES finance_payable_credits(workspace_id, id)
);
CREATE UNIQUE INDEX finance_payable_credit_reference_idx ON finance_payable_credits(workspace_id, supplier_id, reference) WHERE correction_of IS NULL;
