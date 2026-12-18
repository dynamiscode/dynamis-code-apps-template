CREATE TABLE transactions_entry_links (
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    entry_id BIGINT NOT NULL REFERENCES transactions_entries(id) ON DELETE CASCADE,
    source_type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    PRIMARY KEY (workspace_id, entry_id),
    UNIQUE (workspace_id, source_type, source_id)
);

CREATE TABLE transactions_entry_corrections (
    workspace_id BIGINT NOT NULL,
    entry_id BIGINT NOT NULL,
    effective_on TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, entry_id),
    FOREIGN KEY (workspace_id, entry_id) REFERENCES transactions_entry_links(workspace_id, entry_id) ON DELETE CASCADE
);
