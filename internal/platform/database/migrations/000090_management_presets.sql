CREATE TABLE management_presets (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    controls TEXT NOT NULL,
    UNIQUE (workspace_id, name)
);
