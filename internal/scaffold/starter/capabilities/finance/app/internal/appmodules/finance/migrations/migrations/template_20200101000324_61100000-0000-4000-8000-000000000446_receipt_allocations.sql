CREATE TABLE finance_receipt_allocations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    receivable_id BIGINT NOT NULL,
    direct_id BIGINT NOT NULL REFERENCES finance_direct_movements(id),
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    effective_on TEXT NOT NULL,
    correction_of BIGINT REFERENCES finance_receipt_allocations(id),
    reason TEXT NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, receivable_id) REFERENCES finance_receivables(workspace_id, id),
    UNIQUE (workspace_id, direct_id),
    UNIQUE (workspace_id, correction_of)
);
CREATE INDEX finance_receipt_allocations_receivable_idx ON finance_receipt_allocations(workspace_id, receivable_id, effective_on);
