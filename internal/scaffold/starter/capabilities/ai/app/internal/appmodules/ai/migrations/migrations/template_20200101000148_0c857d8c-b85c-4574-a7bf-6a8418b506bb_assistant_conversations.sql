CREATE TABLE ai_conversations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    author_user_id BIGINT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    mode TEXT NOT NULL DEFAULT 'require_approval',
    model TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    last_activity_at TEXT NOT NULL
);
CREATE INDEX ai_conversations_author_idx ON ai_conversations(workspace_id, author_user_id, updated_at);

CREATE TABLE ai_messages (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL REFERENCES ai_conversations(id) ON DELETE CASCADE,
    author_user_id BIGINT NOT NULL,
    role TEXT NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'complete',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX ai_messages_conversation_idx ON ai_messages(conversation_id, id);

CREATE TABLE ai_runs (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL REFERENCES ai_conversations(id) ON DELETE CASCADE,
    author_user_id BIGINT NOT NULL,
    session_id TEXT NOT NULL,
    user_message_id BIGINT NOT NULL,
    assistant_message_id BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'connecting',
    dispatch_state TEXT NOT NULL DEFAULT 'pending',
    start_intent_id TEXT NOT NULL UNIQUE,
    idempotency_key TEXT,
    client_request_id TEXT,
    provider_model TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL DEFAULT '',
    outcome_state TEXT NOT NULL DEFAULT 'known',
    budget_state TEXT NOT NULL DEFAULT 'none',
    reserved_budget_cents BIGINT NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    finished_at TEXT
);
CREATE INDEX ai_runs_conversation_idx ON ai_runs(conversation_id, id);
CREATE UNIQUE INDEX ai_runs_client_request_idx ON ai_runs(workspace_id, author_user_id, client_request_id);

CREATE TABLE ai_run_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL REFERENCES ai_runs(id) ON DELETE CASCADE,
    seq BIGINT NOT NULL,
    event_type TEXT NOT NULL,
    payload TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL,
    UNIQUE (run_id, seq)
);
CREATE INDEX ai_run_events_conversation_idx ON ai_run_events(conversation_id, id);

CREATE TABLE ai_run_delegations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL REFERENCES ai_runs(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    session_id TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    allowed_operations TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX ai_run_delegations_run_idx ON ai_run_delegations(run_id, id);

CREATE TABLE ai_operations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    run_id BIGINT NOT NULL,
    operation_id TEXT NOT NULL,
    operation TEXT NOT NULL,
    args_hash TEXT NOT NULL,
    state TEXT NOT NULL,
    outcome TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, operation_id)
);
