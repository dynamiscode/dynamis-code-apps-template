CREATE TABLE ai_conversation_tombstones (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    deletion_id TEXT NOT NULL UNIQUE,
    reason TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending',
    requested_at TEXT NOT NULL,
    completed_at TEXT,
    replayed_at TEXT,
    updated_at TEXT NOT NULL,
    UNIQUE (workspace_id, conversation_id)
);
CREATE INDEX ai_conversation_tombstones_workspace_idx ON ai_conversation_tombstones(workspace_id, state);

ALTER TABLE ai_runs ADD COLUMN cancel_required INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ai_runs ADD COLUMN cancel_requested_at TEXT;
ALTER TABLE ai_runs ADD COLUMN cancel_confirmed_at TEXT;

UPDATE ai_runs SET cancel_required = 1
WHERE cancel_confirmed_at IS NULL AND status = 'stopped'
  AND error_code IN ('deleted_by_user', 'stopped_by_user', 'conversation_deleted');

INSERT INTO ai_conversation_tombstones (workspace_id, conversation_id, deletion_id, reason, state, requested_at, completed_at, updated_at)
SELECT c.workspace_id, c.id,
       'legacy:' || CAST(c.workspace_id AS TEXT) || ':' || CAST(c.id AS TEXT),
       CASE WHEN c.deletion_state = 'deleted' THEN 'legacy_deleted' ELSE 'legacy_pending' END,
       CASE WHEN c.deletion_state = 'deleted' THEN 'deleted' ELSE 'pending' END,
       COALESCE(c.deletion_requested_at, c.updated_at),
       CASE WHEN c.deletion_state = 'deleted' THEN c.deleted_at ELSE NULL END,
       COALESCE(c.deleted_at, c.updated_at)
FROM ai_conversations c
WHERE c.deletion_state <> 'active'
  AND NOT EXISTS (
      SELECT 1 FROM ai_conversation_tombstones t
      WHERE t.workspace_id = c.workspace_id AND t.conversation_id = c.id
  );

CREATE TABLE ai_recovery_proofs (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    token_hash TEXT NOT NULL,
    replayed_at TEXT NOT NULL
);
