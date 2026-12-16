ALTER TABLE workspace_ai_settings ADD COLUMN user_requests_per_minute BIGINT NOT NULL DEFAULT 20;
ALTER TABLE workspace_ai_settings ADD COLUMN workspace_requests_per_minute BIGINT NOT NULL DEFAULT 100;
ALTER TABLE workspace_ai_settings ADD COLUMN max_output_tokens BIGINT NOT NULL DEFAULT 4096;

ALTER TABLE ai_workspace_models ADD COLUMN max_input_tokens BIGINT NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN input_price_micros_per_million BIGINT NOT NULL DEFAULT 0;
ALTER TABLE ai_workspace_models ADD COLUMN output_price_micros_per_million BIGINT NOT NULL DEFAULT 0;

CREATE TABLE ai_budget_reservations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL,
    request_key TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    period_start TEXT NOT NULL,
    model TEXT NOT NULL,
    max_input_tokens BIGINT NOT NULL,
    max_output_tokens BIGINT NOT NULL,
    input_price_micros_per_million BIGINT NOT NULL,
    output_price_micros_per_million BIGINT NOT NULL,
    reserved_cents BIGINT NOT NULL,
    held_cents BIGINT NOT NULL,
    estimated_cents BIGINT NOT NULL DEFAULT 0,
    actual_cents BIGINT NOT NULL DEFAULT 0,
    billed_known INTEGER NOT NULL DEFAULT 0,
    released_cents BIGINT NOT NULL DEFAULT 0,
    overage_cents BIGINT NOT NULL DEFAULT 0,
    overage_resolved_at TEXT,
    status TEXT NOT NULL DEFAULT 'held',
    outcome TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    settled_at TEXT,
    UNIQUE (workspace_id, request_key)
);
CREATE INDEX ai_budget_reservations_workspace_idx ON ai_budget_reservations(workspace_id, period_start, status);
CREATE INDEX ai_budget_reservations_user_idx ON ai_budget_reservations(workspace_id, user_id, period_start, status);
CREATE INDEX ai_budget_reservations_run_idx ON ai_budget_reservations(run_id, id);

CREATE TABLE ai_usage_ledger (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL,
    reservation_id BIGINT NOT NULL REFERENCES ai_budget_reservations(id) ON DELETE CASCADE,
    period_start TEXT NOT NULL,
    entry_type TEXT NOT NULL,
    amount_cents BIGINT NOT NULL DEFAULT 0,
    actual_cents BIGINT NOT NULL DEFAULT 0,
    estimated_cents BIGINT NOT NULL DEFAULT 0,
    released_cents BIGINT NOT NULL DEFAULT 0,
    overage_cents BIGINT NOT NULL DEFAULT 0,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX ai_usage_ledger_workspace_idx ON ai_usage_ledger(workspace_id, period_start, created_at);
CREATE INDEX ai_usage_ledger_user_idx ON ai_usage_ledger(workspace_id, user_id, period_start, created_at);
