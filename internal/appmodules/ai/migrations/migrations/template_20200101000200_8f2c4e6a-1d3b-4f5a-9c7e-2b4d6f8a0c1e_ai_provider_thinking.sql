ALTER TABLE ai_runs ADD COLUMN provider_state TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_runs ADD COLUMN provider_state_key_version BIGINT NOT NULL DEFAULT 0;
ALTER TABLE ai_messages ADD COLUMN source_key TEXT NOT NULL DEFAULT '';
CREATE INDEX ai_messages_source_key_idx ON ai_messages(conversation_id, source_key);
ALTER TABLE ai_budget_reservations ADD COLUMN reasoning_tokens BIGINT NOT NULL DEFAULT 0;
ALTER TABLE ai_usage_ledger ADD COLUMN reasoning_tokens BIGINT NOT NULL DEFAULT 0;
