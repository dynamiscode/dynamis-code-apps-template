CREATE TABLE finance_card_payable_credits (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    purchase_id BIGINT NOT NULL,
    payable_id BIGINT NOT NULL,
    supplier_id BIGINT NOT NULL,
    reference TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('applied', 'pending_review')),
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_json TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id),
    FOREIGN KEY (workspace_id, purchase_id) REFERENCES finance_card_payable_purchases(workspace_id, id),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id),
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE UNIQUE INDEX finance_card_payable_credit_reference_idx ON finance_card_payable_credits(workspace_id, supplier_id, reference);
CREATE INDEX finance_card_payable_credit_purchase_idx ON finance_card_payable_credits(workspace_id, purchase_id, effective_on);
CREATE INDEX finance_card_payable_credit_card_idx ON finance_card_payable_credits(workspace_id, card_id, effective_on);
