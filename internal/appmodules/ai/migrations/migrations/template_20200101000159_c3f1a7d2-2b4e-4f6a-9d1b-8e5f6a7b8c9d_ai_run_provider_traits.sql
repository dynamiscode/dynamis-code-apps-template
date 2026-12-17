ALTER TABLE ai_runs ADD COLUMN catalog_snapshot_id BIGINT;
CREATE INDEX ai_runs_catalog_snapshot_idx ON ai_runs(catalog_snapshot_id);
