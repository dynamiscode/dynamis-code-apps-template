CREATE TABLE scheduling_reservation_moves (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    reservation_id BIGINT NOT NULL REFERENCES scheduling_group_reservations(id) ON DELETE CASCADE,
    from_booking_id BIGINT NOT NULL REFERENCES scheduling_group_sessions(booking_id) ON DELETE CASCADE,
    to_booking_id BIGINT NOT NULL REFERENCES scheduling_group_sessions(booking_id) ON DELETE CASCADE,
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    request_key TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX scheduling_reservation_moves_reservation_idx ON scheduling_reservation_moves (workspace_id, reservation_id, id);
CREATE UNIQUE INDEX scheduling_reservation_moves_request_idx ON scheduling_reservation_moves (workspace_id, request_key) WHERE request_key <> '';
