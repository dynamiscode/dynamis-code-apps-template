CREATE TABLE ai_provider_privacy_reviews (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    connection_id BIGINT NOT NULL DEFAULT 0,
    endpoint TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT '',
    features TEXT NOT NULL DEFAULT '',
    evidence_reference TEXT NOT NULL,
    account TEXT NOT NULL,
    exceptions TEXT NOT NULL DEFAULT '',
    reviewer_user_id BIGINT NOT NULL,
    reviewed_at TEXT NOT NULL,
    snapshot TEXT NOT NULL,
    last_dispatch_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (workspace_id, provider, model)
);
CREATE INDEX ai_provider_privacy_reviews_provider_idx ON ai_provider_privacy_reviews(workspace_id, provider, connection_id);
