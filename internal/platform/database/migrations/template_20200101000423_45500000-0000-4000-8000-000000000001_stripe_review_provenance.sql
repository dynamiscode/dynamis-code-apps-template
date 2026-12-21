ALTER TABLE finance_stripe_events ADD COLUMN review_payment_intent_id TEXT;
ALTER TABLE finance_stripe_events ADD COLUMN review_charge_id TEXT;

CREATE TABLE finance_stripe_review_attestations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    review_id BIGINT NOT NULL,
    stripe_account_id TEXT NOT NULL,
    environment TEXT NOT NULL CHECK (environment IN ('test', 'live')),
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    payment_intent_id TEXT NOT NULL,
    collection_id BIGINT NOT NULL,
    evidence_reference TEXT NOT NULL,
    reason TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    reviewed_by BIGINT NOT NULL,
    reviewed_at TEXT NOT NULL,
    UNIQUE (workspace_id, operation_key),
    UNIQUE (workspace_id, stripe_account_id, environment, event_id),
    FOREIGN KEY (workspace_id, review_id) REFERENCES finance_stripe_object_reviews(workspace_id, id),
    FOREIGN KEY (workspace_id, stripe_account_id, environment, event_id) REFERENCES finance_stripe_events(workspace_id, stripe_account_id, environment, event_id),
    FOREIGN KEY (workspace_id, collection_id) REFERENCES finance_provider_collections(workspace_id, id)
);
