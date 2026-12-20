ALTER TABLE inventory_purchase_lots ADD COLUMN consumed_quantity BIGINT NOT NULL DEFAULT 0 CHECK (consumed_quantity >= 0 AND consumed_quantity <= quantity);

CREATE TABLE inventory_cost_lot_order (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('purchase', 'explicit')),
    source_id BIGINT NOT NULL,
    UNIQUE (workspace_id, source, source_id),
    FOREIGN KEY (workspace_id, entry_id) REFERENCES inventory_stock(workspace_id, entry_id)
);
INSERT INTO inventory_cost_lot_order(workspace_id,entry_id,source,source_id)
SELECT workspace_id,entry_id,'purchase',id FROM inventory_purchases ORDER BY created_at,id;
CREATE INDEX inventory_cost_lot_order_entry_idx ON inventory_cost_lot_order(workspace_id,entry_id,id);

CREATE TABLE inventory_cost_lots (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    unit_cost_minor BIGINT NOT NULL CHECK (unit_cost_minor > 0),
    currency TEXT NOT NULL,
    acquired_on TEXT NOT NULL,
    consumed_quantity BIGINT NOT NULL DEFAULT 0 CHECK (consumed_quantity >= 0 AND consumed_quantity <= quantity),
    created_at TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, entry_id) REFERENCES inventory_stock(workspace_id, entry_id)
);
CREATE INDEX inventory_cost_lots_fifo_idx ON inventory_cost_lots(workspace_id, entry_id, acquired_on, created_at, id);

CREATE TABLE inventory_cost_lot_revisions (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    lot_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    unit_cost_minor BIGINT NOT NULL CHECK (unit_cost_minor > 0),
    currency TEXT NOT NULL,
    acquired_on TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    reference TEXT NOT NULL,
    reason TEXT NOT NULL,
    evidence_file_id BIGINT,
    attested BOOLEAN NOT NULL,
    created_at TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_json TEXT NOT NULL,
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, lot_id, revision),
    FOREIGN KEY (workspace_id, lot_id) REFERENCES inventory_cost_lots(workspace_id, id)
);
