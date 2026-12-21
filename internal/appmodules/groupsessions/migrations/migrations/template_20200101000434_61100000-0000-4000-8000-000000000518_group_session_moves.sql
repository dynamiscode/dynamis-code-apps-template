ALTER TABLE scheduling_group_sessions ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

CREATE TABLE scheduling_group_session_moves (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    booking_id BIGINT NOT NULL REFERENCES scheduling_group_sessions(booking_id) ON DELETE CASCADE,
    old_resource_id BIGINT NOT NULL REFERENCES scheduling_resources(id),
    new_resource_id BIGINT NOT NULL REFERENCES scheduling_resources(id),
    old_start TEXT NOT NULL,
    old_end TEXT NOT NULL,
    new_start TEXT NOT NULL,
    new_end TEXT NOT NULL,
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    expected_version INTEGER NOT NULL,
    request_key TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX scheduling_group_session_moves_booking_idx ON scheduling_group_session_moves (workspace_id, booking_id, id);
CREATE UNIQUE INDEX scheduling_group_session_moves_request_idx ON scheduling_group_session_moves (workspace_id, request_key) WHERE request_key <> '';
