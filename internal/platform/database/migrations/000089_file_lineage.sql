CREATE TABLE file_version_lineage (
    file_id BIGINT PRIMARY KEY REFERENCES files(id) ON DELETE RESTRICT,
    root_id BIGINT NOT NULL REFERENCES files(id) ON DELETE RESTRICT,
    version_number BIGINT NOT NULL CHECK (version_number > 0),
    UNIQUE (root_id, version_number)
);

INSERT INTO file_version_lineage (file_id, root_id, version_number)
SELECT id, id, 1 FROM files;
CREATE TABLE browser_file_operations (
    file_id BIGINT PRIMARY KEY REFERENCES files(id) ON DELETE RESTRICT,
    acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (acknowledged IN (0, 1))
);


{{workspace_file_delete_guard}}
