ALTER TABLE ai_conversations ADD COLUMN deletion_state TEXT NOT NULL DEFAULT 'active';
ALTER TABLE ai_conversations ADD COLUMN deletion_requested_at TEXT;
ALTER TABLE ai_conversations ADD COLUMN deleted_at TEXT;
CREATE INDEX ai_conversations_author_activity_idx ON ai_conversations(workspace_id, author_user_id, last_activity_at, id);
