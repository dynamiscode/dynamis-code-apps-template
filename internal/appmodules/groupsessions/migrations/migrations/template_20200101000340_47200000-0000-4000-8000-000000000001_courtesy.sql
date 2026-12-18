ALTER TABLE scheduling_group_reservations ADD COLUMN courtesy_state TEXT NOT NULL DEFAULT 'none' CHECK (courtesy_state IN ('none', 'held', 'released', 'used'));
ALTER TABLE scheduling_group_reservations ADD COLUMN attendance TEXT NOT NULL DEFAULT '' CHECK (attendance IN ('', 'attended', 'absent'));
ALTER TABLE scheduling_group_reservations ADD COLUMN request_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX scheduling_courtesy_active_client_idx
    ON scheduling_group_reservations (workspace_id, client_id)
    WHERE courtesy_state IN ('held', 'used');

CREATE UNIQUE INDEX scheduling_group_reservation_request_idx
    ON scheduling_group_reservations (workspace_id, request_key)
    WHERE request_key <> '';

CREATE TABLE scheduling_attendance_events (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    reservation_id BIGINT NOT NULL REFERENCES scheduling_group_reservations(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('attended', 'absent')),
    reason TEXT NOT NULL DEFAULT '',
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    request_key TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX scheduling_attendance_events_reservation_idx ON scheduling_attendance_events (workspace_id, reservation_id, id);
CREATE UNIQUE INDEX scheduling_attendance_events_request_idx ON scheduling_attendance_events (workspace_id, request_key) WHERE request_key <> '';
