CREATE UNIQUE INDEX catalog_entries_workspace_id_id_inventory_idx ON catalog_entries(workspace_id, id);
CREATE TABLE inventory_stock (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    entry_id BIGINT NOT NULL,
    unit TEXT NOT NULL,
    threshold BIGINT CHECK (threshold >= 0),
    opening_on TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (workspace_id, entry_id),
    FOREIGN KEY (workspace_id, entry_id) REFERENCES catalog_entries(workspace_id, id)
);
CREATE TABLE inventory_movements (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL,
    effective_on TEXT NOT NULL,
    reason TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('opening', 'adjustment')),
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    expected_revision BIGINT NOT NULL,
    result_quantity BIGINT NOT NULL,
    result_revision BIGINT NOT NULL,
    FOREIGN KEY (workspace_id, entry_id) REFERENCES inventory_stock(workspace_id, entry_id) ON DELETE CASCADE,
    UNIQUE (workspace_id, operation_key),
    CHECK ((kind = 'opening' AND quantity >= 0) OR (kind = 'adjustment' AND quantity <> 0))
);
CREATE INDEX inventory_movements_date_idx ON inventory_movements(workspace_id, entry_id, effective_on, id);
