CREATE TABLE finance_card_payments (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    reference TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_json TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id),
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE INDEX finance_card_payments_card_idx ON finance_card_payments(workspace_id, card_id, effective_on, id);

CREATE TABLE finance_card_statements (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    statement_on TEXT NOT NULL,
    calculated_balance_minor BIGINT NOT NULL CHECK (calculated_balance_minor >= 0),
    issuer_balance_minor BIGINT NOT NULL CHECK (issuer_balance_minor >= 0),
    difference_minor BIGINT NOT NULL,
    available_credit_minor BIGINT NOT NULL CHECK (available_credit_minor >= 0),
    annual_rate TEXT NOT NULL,
    minimum_payment_minor BIGINT,
    due_on TEXT NOT NULL,
    reference TEXT NOT NULL,
    adjustment_type TEXT NOT NULL,
    category_id BIGINT,
    classification TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id),
    FOREIGN KEY (workspace_id, category_id) REFERENCES transactions_expense_categories(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key),
    CHECK (minimum_payment_minor IS NULL OR minimum_payment_minor >= 0),
    CHECK ((adjustment_type IN ('interest','fee') AND difference_minor > 0 AND category_id IS NOT NULL AND classification IN ('fixed','variable')) OR (adjustment_type='charge_correction' AND difference_minor <> 0 AND category_id IS NULL AND classification='') OR (adjustment_type='' AND difference_minor=0 AND category_id IS NULL AND classification=''))
);
CREATE INDEX finance_card_statements_card_idx ON finance_card_statements(workspace_id, card_id, statement_on, id);

CREATE TABLE finance_card_statement_adjustments (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    statement_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    effective_on TEXT NOT NULL,
    adjustment_type TEXT NOT NULL,
    category_id BIGINT,
    classification TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id),
    FOREIGN KEY (workspace_id, statement_id) REFERENCES finance_card_statements(workspace_id, id),
    FOREIGN KEY (workspace_id, category_id) REFERENCES transactions_expense_categories(workspace_id, id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, statement_id),
    CHECK ((adjustment_type IN ('interest','fee') AND amount_minor > 0 AND category_id IS NOT NULL AND classification IN ('fixed','variable')) OR (adjustment_type='charge_correction' AND category_id IS NULL AND classification=''))
);
CREATE INDEX finance_card_statement_adjustments_card_idx ON finance_card_statement_adjustments(workspace_id, card_id, effective_on, id);
