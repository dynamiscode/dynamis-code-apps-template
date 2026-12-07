CREATE TABLE file_reconciliation_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    ready_after BIGINT NOT NULL DEFAULT 0,
    flagged_after BIGINT NOT NULL DEFAULT 0,
    next_phase INTEGER NOT NULL DEFAULT 0 CHECK (next_phase IN (0, 1)),
    lease_token TEXT,
    lease_until TEXT,
    next_scan_at TEXT
);
INSERT INTO file_reconciliation_state (id) VALUES (1);
