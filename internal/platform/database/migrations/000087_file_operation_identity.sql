ALTER TABLE files ADD COLUMN operation_key_hash TEXT;
ALTER TABLE files ADD COLUMN operation_request_hash TEXT;
CREATE UNIQUE INDEX files_operation_key_idx ON files (operation_key_hash) WHERE operation_key_hash IS NOT NULL;
