CREATE TABLE ai_provider_connections (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    config_encrypted TEXT NOT NULL DEFAULT '',
    secret_key_version INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'unconfigured',
    status_detail TEXT NOT NULL DEFAULT '',
    validated_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, provider, name)
);

CREATE TABLE ai_catalog_snapshots (
    id {{integer_pk}},
    version TEXT NOT NULL,
    sources TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'ready',
    error TEXT NOT NULL DEFAULT '',
    model_count INTEGER NOT NULL DEFAULT 0,
    fetched_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX ai_catalog_snapshots_created_idx ON ai_catalog_snapshots(created_at, id);

CREATE TABLE ai_catalog_models (
    snapshot_id BIGINT NOT NULL REFERENCES ai_catalog_snapshots(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    lifecycle TEXT NOT NULL DEFAULT 'active',
    context_limit BIGINT NOT NULL DEFAULT 0,
    max_output_tokens BIGINT NOT NULL DEFAULT 0,
    tools INTEGER NOT NULL DEFAULT 0,
    vision INTEGER NOT NULL DEFAULT 0,
    streaming INTEGER NOT NULL DEFAULT 0,
    structured_output INTEGER NOT NULL DEFAULT 0,
    reasoning_levels TEXT NOT NULL DEFAULT '[]',
    input_price_micros_per_million BIGINT NOT NULL DEFAULT 0,
    cached_input_price_micros_per_million BIGINT NOT NULL DEFAULT 0,
    cache_write_price_micros_per_million BIGINT NOT NULL DEFAULT 0,
    output_price_micros_per_million BIGINT NOT NULL DEFAULT 0,
    price_tiers TEXT NOT NULL DEFAULT '[]',
    benchmarks TEXT NOT NULL DEFAULT '{}',
    metadata TEXT NOT NULL DEFAULT '{}',
    provenance TEXT NOT NULL DEFAULT '{}',
    checked_at TEXT NOT NULL,
    PRIMARY KEY (snapshot_id, provider, model)
);
CREATE INDEX ai_catalog_models_provider_idx ON ai_catalog_models(snapshot_id, provider, model);
CREATE INDEX ai_catalog_models_display_idx ON ai_catalog_models(snapshot_id, display_name);

CREATE TABLE ai_catalog_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    current_snapshot_id BIGINT REFERENCES ai_catalog_snapshots(id),
    pinned_snapshot_id BIGINT REFERENCES ai_catalog_snapshots(id),
    last_synced_at TEXT,
    last_attempt_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    sources TEXT NOT NULL DEFAULT '{}',
    lease_owner TEXT NOT NULL DEFAULT '',
    lease_until TEXT,
    updated_at TEXT NOT NULL
);

ALTER TABLE ai_workspace_models ADD COLUMN provider TEXT NOT NULL DEFAULT 'openai';
ALTER TABLE ai_workspace_models ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_workspace_models ADD COLUMN tools INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN vision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN streaming INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN structured_output INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE ai_workspace_models ADD COLUMN verified INTEGER NOT NULL DEFAULT 1;
ALTER TABLE ai_workspace_models ADD COLUMN source TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE ai_workspace_models ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';
