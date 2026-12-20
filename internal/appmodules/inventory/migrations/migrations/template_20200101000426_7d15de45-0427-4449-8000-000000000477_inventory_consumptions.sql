CREATE TABLE inventory_consumptions (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    correction_of BIGINT,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    effective_on TEXT NOT NULL,
    reason TEXT NOT NULL,
    category_id BIGINT NOT NULL,
    classification TEXT NOT NULL CHECK (classification IN ('fixed', 'variable')),
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_json TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, entry_id, id),
    UNIQUE (workspace_id, movement_id),
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, correction_of),
    FOREIGN KEY (workspace_id, entry_id, movement_id) REFERENCES inventory_movements(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, entry_id, correction_of) REFERENCES inventory_consumptions(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, category_id) REFERENCES transactions_expense_categories(workspace_id, id)
);
CREATE TABLE inventory_consumption_amounts (
    workspace_id BIGINT NOT NULL,
    consumption_id BIGINT NOT NULL,
    currency TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    PRIMARY KEY (workspace_id, consumption_id, currency),
    FOREIGN KEY (workspace_id, consumption_id) REFERENCES inventory_consumptions(workspace_id, id)
);
CREATE INDEX inventory_consumptions_entry_date_idx ON inventory_consumptions(workspace_id, entry_id, effective_on, id);
