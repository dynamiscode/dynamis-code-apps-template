CREATE TABLE intake_offerings (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    entry_id BIGINT NOT NULL REFERENCES catalog_entries(id) ON DELETE CASCADE,
    price_id BIGINT NOT NULL REFERENCES catalog_prices(id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, entry_id, price_id)
);

CREATE TABLE intake_offering_requests (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    engagement_id BIGINT PRIMARY KEY REFERENCES engagements(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    entry_id BIGINT NOT NULL REFERENCES catalog_entries(id),
    price_id BIGINT NOT NULL REFERENCES catalog_prices(id),
    offering_name TEXT NOT NULL,
    price_mode TEXT NOT NULL,
    price_amount TEXT,
    price_currency TEXT NOT NULL,
    price_variant TEXT NOT NULL,
    price_eligibility TEXT NOT NULL,
    recorded_at TEXT NOT NULL,
    request_key TEXT NOT NULL,
    request_digest TEXT NOT NULL,
    UNIQUE (workspace_id, request_key)
);
