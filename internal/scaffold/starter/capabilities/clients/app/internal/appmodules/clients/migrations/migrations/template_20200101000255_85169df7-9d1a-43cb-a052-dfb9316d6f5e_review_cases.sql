CREATE TABLE review_cases (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    assignee_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    source_timeline_entry_id BIGINT REFERENCES client_timeline_entries(id) ON DELETE SET NULL,
    reason TEXT NOT NULL,
    next_action TEXT NOT NULL,
    request_key TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, request_key)
);

CREATE INDEX review_cases_client_idx ON review_cases (workspace_id, client_id, id);
CREATE INDEX review_cases_assignee_idx ON review_cases (workspace_id, assignee_id, id);

CREATE TABLE review_case_resolutions (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    case_id BIGINT NOT NULL UNIQUE REFERENCES review_cases(id) ON DELETE CASCADE,
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    note TEXT NOT NULL,
    request_key TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (workspace_id, request_key)
);
