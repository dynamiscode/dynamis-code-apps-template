CREATE TABLE scheduling_group_sessions (
    booking_id BIGINT PRIMARY KEY REFERENCES scheduling_bookings(id) ON DELETE CASCADE,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    capacity INTEGER NOT NULL CHECK (capacity BETWEEN 1 AND 10000)
);

CREATE TABLE scheduling_group_reservations (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    booking_id BIGINT NOT NULL REFERENCES scheduling_group_sessions(booking_id) ON DELETE CASCADE,
    client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('confirmed', 'cancelled'))
);

CREATE UNIQUE INDEX scheduling_group_active_client_idx
    ON scheduling_group_reservations (workspace_id, booking_id, client_id) WHERE status = 'confirmed';
