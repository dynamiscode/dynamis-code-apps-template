ALTER TABLE client_events ADD COLUMN created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL;
