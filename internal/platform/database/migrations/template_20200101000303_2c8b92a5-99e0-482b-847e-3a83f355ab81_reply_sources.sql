CREATE TABLE reply_sources (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('answer', 'catalog_entry', 'catalog_price')),
    question TEXT NOT NULL DEFAULT '',
    answer TEXT NOT NULL DEFAULT '',
    catalog_entry_id BIGINT,
    catalog_price_id BIGINT,
    revision BIGINT NOT NULL DEFAULT 1,
    archived_at TEXT,
    CHECK ((kind = 'answer' AND catalog_entry_id IS NULL AND catalog_price_id IS NULL)
        OR (kind = 'catalog_entry' AND catalog_entry_id IS NOT NULL AND catalog_price_id IS NULL)
        OR (kind = 'catalog_price' AND catalog_entry_id IS NOT NULL AND catalog_price_id IS NOT NULL))
);
CREATE INDEX reply_sources_workspace_idx ON reply_sources(workspace_id, id);

CREATE TABLE reply_source_approvals (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source_id BIGINT NOT NULL REFERENCES reply_sources(id) ON DELETE CASCADE,
    source_revision BIGINT NOT NULL,
    catalog_entry_revision BIGINT,
    catalog_price_revision BIGINT,
    content TEXT NOT NULL,
    actor_user_id BIGINT,
    approved_at TEXT NOT NULL
);
CREATE INDEX reply_source_approvals_source_idx ON reply_source_approvals(workspace_id, source_id, id);
