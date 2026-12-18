ALTER TABLE engagements ADD COLUMN agreement_revision BIGINT NOT NULL DEFAULT 0;

CREATE TABLE client_onboarding_records (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, client_id)
);

CREATE TABLE client_onboarding_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    actor_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    event_type TEXT NOT NULL,
    evidence_type TEXT NOT NULL DEFAULT '',
    evidence_reference TEXT NOT NULL DEFAULT '',
    engagement_id BIGINT,
    agreement_revision BIGINT,
    created_at TEXT NOT NULL
);
CREATE INDEX client_onboarding_events_order_idx ON client_onboarding_events (workspace_id, client_id, id);
