CREATE TABLE scheduling_checkin_codes (
    code_id TEXT PRIMARY KEY,
    public_key TEXT NOT NULL,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    booking_id BIGINT NOT NULL REFERENCES scheduling_bookings(id) ON DELETE CASCADE,
    reservation_id BIGINT NOT NULL REFERENCES scheduling_group_reservations(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    grant_hash TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    consumed_at TEXT
);
CREATE INDEX scheduling_checkin_codes_expiry_idx ON scheduling_checkin_codes (expires_at);
