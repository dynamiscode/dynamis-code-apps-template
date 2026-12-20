CREATE UNIQUE INDEX inventory_movements_workspace_entry_id_idx ON inventory_movements(workspace_id, entry_id, id);
CREATE UNIQUE INDEX inventory_cost_lot_order_workspace_entry_source_idx ON inventory_cost_lot_order(workspace_id, entry_id, source, source_id);
CREATE UNIQUE INDEX inventory_cost_lot_order_workspace_entry_id_idx ON inventory_cost_lot_order(workspace_id, entry_id, id);
CREATE UNIQUE INDEX inventory_cost_lots_workspace_entry_id_idx ON inventory_cost_lots(workspace_id, entry_id, id);

CREATE TABLE inventory_cost_lot_sources (
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    lot_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (workspace_id, lot_id, revision, movement_id),
    FOREIGN KEY (workspace_id, lot_id, revision) REFERENCES inventory_cost_lot_revisions(workspace_id, lot_id, revision),
    FOREIGN KEY (workspace_id, entry_id, lot_id) REFERENCES inventory_cost_lots(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, entry_id, movement_id) REFERENCES inventory_movements(workspace_id, entry_id, id)
);
CREATE INDEX inventory_cost_lot_sources_movement_idx ON inventory_cost_lot_sources(workspace_id, movement_id);

CREATE TABLE inventory_cost_allocations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    source_movement_id BIGINT NOT NULL,
    lot_source TEXT NOT NULL CHECK (lot_source IN ('purchase', 'explicit')),
    lot_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    unit_cost_minor BIGINT NOT NULL CHECK (unit_cost_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    recorded_order BIGINT NOT NULL,
    UNIQUE (workspace_id, entry_id, id),
    UNIQUE (workspace_id, entry_id, id, unit_cost_minor, currency),
    UNIQUE (workspace_id, movement_id, lot_source, lot_id, source_movement_id),
    FOREIGN KEY (workspace_id, entry_id, movement_id) REFERENCES inventory_movements(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, entry_id, source_movement_id) REFERENCES inventory_movements(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, entry_id, lot_source, lot_id) REFERENCES inventory_cost_lot_order(workspace_id, entry_id, source, source_id),
    FOREIGN KEY (workspace_id, entry_id, recorded_order) REFERENCES inventory_cost_lot_order(workspace_id, entry_id, id)
);
CREATE INDEX inventory_cost_allocations_lot_idx ON inventory_cost_allocations(workspace_id, entry_id, lot_source, lot_id);

CREATE TABLE inventory_cost_returns (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    movement_id BIGINT NOT NULL,
    allocation_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    unit_cost_minor BIGINT NOT NULL CHECK (unit_cost_minor > 0),
    currency TEXT NOT NULL,
    effective_on TEXT NOT NULL,
    UNIQUE (workspace_id, movement_id, allocation_id),
    FOREIGN KEY (workspace_id, entry_id, movement_id) REFERENCES inventory_movements(workspace_id, entry_id, id),
    FOREIGN KEY (workspace_id, entry_id, allocation_id, unit_cost_minor, currency) REFERENCES inventory_cost_allocations(workspace_id, entry_id, id, unit_cost_minor, currency)
);
CREATE INDEX inventory_cost_returns_allocation_idx ON inventory_cost_returns(workspace_id, entry_id, allocation_id);
