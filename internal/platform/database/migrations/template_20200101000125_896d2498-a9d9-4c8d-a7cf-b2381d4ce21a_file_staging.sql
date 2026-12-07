ALTER TABLE files ADD COLUMN tracked_staging INTEGER NOT NULL DEFAULT 0;
ALTER TABLE managed_workspace_limits ADD COLUMN retained_file_bytes_limit BIGINT CHECK (retained_file_bytes_limit >= 0);
ALTER TABLE files ADD COLUMN writer_started INTEGER NOT NULL DEFAULT 0 CHECK (writer_started IN (0, 1));
