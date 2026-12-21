ALTER TABLE inventory_sales ADD COLUMN support_reference TEXT NOT NULL DEFAULT '';

CREATE TABLE inventory_sale_costs (
    workspace_id BIGINT NOT NULL,
    sale_id BIGINT NOT NULL,
    currency TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    PRIMARY KEY (workspace_id, sale_id, currency),
    FOREIGN KEY (workspace_id, sale_id) REFERENCES inventory_sales(workspace_id, id)
);

CREATE TABLE inventory_sale_receipts (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    sale_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    direct_id BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    payment_method TEXT NOT NULL,
    support_reference TEXT NOT NULL DEFAULT '',
    correction_of BIGINT,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    CHECK ((correction_of IS NULL AND amount_minor > 0) OR (correction_of IS NOT NULL AND amount_minor < 0)),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, sale_id),
    UNIQUE (workspace_id, direct_id),
    UNIQUE (workspace_id, movement_id),
    UNIQUE (workspace_id, correction_of),
    FOREIGN KEY (workspace_id, sale_id) REFERENCES inventory_sales(workspace_id, id),
    FOREIGN KEY (workspace_id, account_id) REFERENCES finance_accounts(workspace_id, id),
    FOREIGN KEY (direct_id) REFERENCES finance_direct_movements(id),
    FOREIGN KEY (movement_id) REFERENCES finance_account_movements(id),
    FOREIGN KEY (workspace_id, correction_of) REFERENCES inventory_sale_receipts(workspace_id, id)
);
CREATE INDEX inventory_sale_receipts_account_idx ON inventory_sale_receipts(workspace_id, account_id, effective_on, id);

INSERT INTO inventory_sale_costs(workspace_id, sale_id, currency, amount_minor)
SELECT s.workspace_id, s.id, a.currency, SUM(a.quantity * a.unit_cost_minor)
FROM inventory_sales s
JOIN inventory_cost_allocations a ON a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id
WHERE s.correction_of IS NULL
GROUP BY s.workspace_id, s.id, a.currency
HAVING SUM(a.quantity * a.unit_cost_minor) > 0;

INSERT INTO inventory_sale_costs(workspace_id, sale_id, currency, amount_minor)
SELECT s.workspace_id, s.id, a.currency, SUM(r.quantity * r.unit_cost_minor)
FROM inventory_sales s
JOIN inventory_cost_returns r ON r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id
JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id
WHERE s.correction_of IS NOT NULL
GROUP BY s.workspace_id, s.id, a.currency
HAVING SUM(r.quantity * r.unit_cost_minor) > 0;
