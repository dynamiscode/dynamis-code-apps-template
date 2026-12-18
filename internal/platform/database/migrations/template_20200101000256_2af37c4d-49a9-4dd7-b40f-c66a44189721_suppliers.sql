CREATE TABLE suppliers (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    UNIQUE (workspace_id, id)
);
CREATE INDEX suppliers_workspace_archive_idx ON suppliers (workspace_id, archived, id);
CREATE TABLE supplier_client_links (
    workspace_id BIGINT NOT NULL,
    supplier_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, supplier_id) REFERENCES suppliers(workspace_id, id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, supplier_id, client_id)
);
