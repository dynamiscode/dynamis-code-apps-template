ALTER TABLE files ADD COLUMN writer_token TEXT;
ALTER TABLE files ADD COLUMN storage_write_confirmed INTEGER NOT NULL DEFAULT 0 CHECK (storage_write_confirmed IN (0, 1));
ALTER TABLE files ADD COLUMN confirmed_object_key TEXT;
ALTER TABLE files ADD COLUMN confirmed_writer_token TEXT;
ALTER TABLE files ADD COLUMN confirmed_provider TEXT;
ALTER TABLE files ADD COLUMN object_write_started INTEGER NOT NULL DEFAULT 1 CHECK (object_write_started IN (0, 1));
ALTER TABLE files ADD COLUMN staging_removed INTEGER NOT NULL DEFAULT 0 CHECK (staging_removed IN (0, 1));

CREATE TABLE file_reconciliation_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    ready_after BIGINT NOT NULL DEFAULT 0,
    flagged_after BIGINT NOT NULL DEFAULT 0,
    cleanup_after BIGINT NOT NULL DEFAULT 0,
    reservation_after BIGINT NOT NULL DEFAULT 0,
    next_phase INTEGER NOT NULL DEFAULT 0 CHECK (next_phase IN (0, 1)),
    lease_token TEXT,
    lease_until TEXT,
    next_scan_at TEXT,
    s3_after BIGINT NOT NULL DEFAULT 0,
    s3_lease_token TEXT,
    s3_lease_until TEXT
);
INSERT INTO file_reconciliation_state (id) VALUES (1);

CREATE TABLE file_reconciliation_progress (
    file_id BIGINT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
    object_key TEXT NOT NULL,
    expected_digest TEXT NOT NULL,
    object_version TEXT NOT NULL,
    byte_offset BIGINT NOT NULL CHECK (byte_offset >= 0),
    hash_state TEXT NOT NULL
);

CREATE TABLE file_s3_progress (
    file_id BIGINT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
    object_key TEXT NOT NULL,
    expected_digest TEXT NOT NULL,
    writer_token TEXT NOT NULL,
    provider TEXT NOT NULL,
    object_version TEXT NOT NULL,
    object_size BIGINT NOT NULL CHECK (object_size >= 0),
    byte_offset BIGINT NOT NULL CHECK (byte_offset >= 0),
    hash_state TEXT NOT NULL
);

CREATE TABLE file_s3_verification (
    file_id BIGINT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
    object_key TEXT NOT NULL,
    expected_digest TEXT NOT NULL,
    writer_token TEXT NOT NULL,
    provider TEXT NOT NULL,
    verified_at TEXT NOT NULL
);
