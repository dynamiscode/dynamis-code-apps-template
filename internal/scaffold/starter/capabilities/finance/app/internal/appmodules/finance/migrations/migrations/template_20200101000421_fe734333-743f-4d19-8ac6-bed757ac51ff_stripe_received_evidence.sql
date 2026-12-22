ALTER TABLE finance_stripe_events ADD COLUMN received_amount_minor BIGINT;
ALTER TABLE finance_stripe_events ADD COLUMN received_currency TEXT;
ALTER TABLE finance_stripe_events ADD COLUMN received_status TEXT;
ALTER TABLE finance_provider_collections ADD COLUMN stripe_evidence_event_id TEXT;

CREATE TABLE finance_stripe_collection_attestations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    collection_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    evidence_reference TEXT NOT NULL,
    reason TEXT NOT NULL,
    file_id BIGINT,
    actor_id BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    evidence_event_row_id BIGINT REFERENCES finance_stripe_events(id),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key),
    FOREIGN KEY (workspace_id, collection_id) REFERENCES finance_provider_collections(workspace_id, id)
);
CREATE INDEX finance_stripe_collection_attestations_collection_idx ON finance_stripe_collection_attestations(workspace_id, collection_id, id);
