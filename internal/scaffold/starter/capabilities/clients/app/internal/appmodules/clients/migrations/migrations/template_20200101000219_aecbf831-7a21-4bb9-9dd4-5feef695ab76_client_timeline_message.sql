ALTER TABLE client_timeline_entries ADD COLUMN direction TEXT NOT NULL DEFAULT '';
ALTER TABLE client_timeline_entries ADD COLUMN request_key TEXT;
CREATE UNIQUE INDEX client_timeline_message_request_idx
    ON client_timeline_entries (workspace_id, client_id, request_key)
    WHERE request_key IS NOT NULL;
