CREATE TABLE finance_cards (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    currency TEXT NOT NULL,
    opening_amount_minor BIGINT NOT NULL CHECK (opening_amount_minor >= 0),
    opening_on TEXT NOT NULL,
    opening_reference TEXT NOT NULL,
    opening_reason TEXT NOT NULL,
    evidence_file_id BIGINT,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE TABLE finance_card_corrections (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    card_id BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    effective_on TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TEXT NOT NULL,
    operation_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    FOREIGN KEY (workspace_id, card_id) REFERENCES finance_cards(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, operation_key)
);
CREATE INDEX finance_card_corrections_card_idx ON finance_card_corrections(workspace_id, card_id, effective_on, id);
