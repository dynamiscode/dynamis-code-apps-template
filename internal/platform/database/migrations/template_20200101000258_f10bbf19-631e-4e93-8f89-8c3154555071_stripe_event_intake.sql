CREATE TABLE finance_stripe_connections (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stripe_account_id TEXT NOT NULL,
    environment TEXT NOT NULL CHECK (environment IN ('test', 'live')),
    active BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    endpoint_token_hash TEXT NOT NULL UNIQUE,
    encrypted_api_key TEXT,
    api_key_version INTEGER,
    encrypted_webhook_secret TEXT,
    webhook_secret_key_version INTEGER,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK ((encrypted_api_key IS NULL AND api_key_version IS NULL) OR (encrypted_api_key IS NOT NULL AND api_key_version IS NOT NULL)),
    CHECK ((encrypted_webhook_secret IS NULL AND webhook_secret_key_version IS NULL) OR (encrypted_webhook_secret IS NOT NULL AND webhook_secret_key_version IS NOT NULL))
);

CREATE UNIQUE INDEX finance_stripe_active_workspace_idx ON finance_stripe_connections (workspace_id) WHERE active = TRUE;
CREATE UNIQUE INDEX finance_stripe_active_account_idx ON finance_stripe_connections (stripe_account_id) WHERE active = TRUE;

CREATE TABLE finance_stripe_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stripe_account_id TEXT NOT NULL,
    environment TEXT NOT NULL CHECK (environment IN ('test', 'live')),
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    object_type TEXT,
    object_id TEXT,
    event_created TEXT NOT NULL,
    received_at TEXT NOT NULL,
    UNIQUE (stripe_account_id, environment, event_id),
    UNIQUE (workspace_id, stripe_account_id, environment, event_id)
);

CREATE TABLE finance_stripe_object_reviews (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stripe_account_id TEXT NOT NULL,
    environment TEXT NOT NULL CHECK (environment IN ('test', 'live')),
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    amount_minor BIGINT,
    currency TEXT,
    payment_intent_id TEXT,
    charge_id TEXT,
    provider_status TEXT NOT NULL DEFAULT 'unknown',
    reconciliation_status TEXT NOT NULL DEFAULT 'unknown',
    original_event_id TEXT NOT NULL,
    latest_event_id TEXT NOT NULL,
    reviewed_by BIGINT,
    reviewed_at TEXT,
    review_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, stripe_account_id, environment, object_type, object_id),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, stripe_account_id, environment, original_event_id) REFERENCES finance_stripe_events(workspace_id, stripe_account_id, environment, event_id),
    FOREIGN KEY (workspace_id, stripe_account_id, environment, latest_event_id) REFERENCES finance_stripe_events(workspace_id, stripe_account_id, environment, event_id)
);

CREATE TABLE finance_stripe_review_history (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    review_id BIGINT NOT NULL,
    reconciliation_status TEXT NOT NULL,
    note TEXT NOT NULL,
    reviewed_by BIGINT NOT NULL,
    reviewed_at TEXT NOT NULL,
    FOREIGN KEY (workspace_id, review_id) REFERENCES finance_stripe_object_reviews(workspace_id, id)
);
