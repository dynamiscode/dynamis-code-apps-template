CREATE TABLE finance_card_payable_purchases (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    payable_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    reference TEXT NOT NULL,
    correction_of BIGINT,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id),
    FOREIGN KEY (workspace_id, payable_id) REFERENCES finance_payables(workspace_id, id),
    FOREIGN KEY (workspace_id, correction_of) REFERENCES finance_card_payable_purchases(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, correction_of)
);
CREATE UNIQUE INDEX finance_card_purchase_reference_idx ON finance_card_payable_purchases(workspace_id, reference) WHERE correction_of IS NULL;
CREATE INDEX finance_card_purchase_payable_idx ON finance_card_payable_purchases(workspace_id, payable_id, effective_on);
CREATE INDEX finance_card_purchase_card_idx ON finance_card_payable_purchases(workspace_id, card_id, effective_on);
