ALTER TABLE files ADD COLUMN terminal_error TEXT CHECK (terminal_error IN ('object_limit', 'invalid'));
ALTER TABLE files ADD COLUMN accounting_uncertain INTEGER NOT NULL DEFAULT 0 CHECK (accounting_uncertain IN (0, 1));
UPDATE files SET accounting_uncertain = 1
WHERE status = 'ready' OR (status IN ('pending', 'failed') AND cleaned_at IS NULL AND (size < 0 OR tracked_staging = 0));
