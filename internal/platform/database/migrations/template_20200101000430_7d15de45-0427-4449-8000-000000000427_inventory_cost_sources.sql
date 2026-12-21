ALTER TABLE inventory_cost_allocations ADD COLUMN source_type TEXT;
ALTER TABLE inventory_cost_allocations ADD COLUMN source_id BIGINT;
ALTER TABLE inventory_cost_returns ADD COLUMN source_type TEXT;
ALTER TABLE inventory_cost_returns ADD COLUMN source_id BIGINT;
