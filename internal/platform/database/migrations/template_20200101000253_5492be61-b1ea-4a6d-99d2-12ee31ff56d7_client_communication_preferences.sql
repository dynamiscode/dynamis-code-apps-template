CREATE TABLE client_communication_preference_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    actor_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('operational', 'promotional')),
    channel TEXT NOT NULL CHECK (channel = 'email'),
    decision TEXT NOT NULL CHECK (decision IN ('granted', 'withdrawn')),
    source TEXT NOT NULL,
    policy_version TEXT NOT NULL,
    wording TEXT NOT NULL,
    address TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX client_communication_preference_events_lookup_idx
    ON client_communication_preference_events (workspace_id, client_id, purpose, channel, id);
