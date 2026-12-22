CREATE TABLE finance_receivable_reminder_settings (
    workspace_id BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('approved', 'disabled')),
    subject TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    lawful_basis TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    approved_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    approved_at TEXT,
    updated_at TEXT NOT NULL
);

CREATE TABLE finance_receivable_reminders (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    receivable_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    due_on TEXT NOT NULL,
    scheduled_for TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'suppressed', 'accepted', 'delivered', 'failed', 'unknown')),
    reason TEXT NOT NULL DEFAULT '',
    dispatch_id BIGINT UNIQUE REFERENCES client_email_dispatches(id) ON DELETE SET NULL,
    request_key TEXT NOT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TEXT,
    completed_at TEXT,
    reconciled_at TEXT,
    reconciled_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reconciliation_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, receivable_id),
    UNIQUE (workspace_id, request_key),
    FOREIGN KEY (workspace_id, receivable_id) REFERENCES finance_receivables(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, client_id) REFERENCES clients(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX finance_receivable_reminders_status_idx ON finance_receivable_reminders(workspace_id, status);
CREATE INDEX finance_receivable_reminders_client_idx ON finance_receivable_reminders(workspace_id, client_id, id);
