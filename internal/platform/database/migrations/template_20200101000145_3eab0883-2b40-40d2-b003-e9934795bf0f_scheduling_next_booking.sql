CREATE INDEX scheduling_bookings_next_idx ON scheduling_bookings (workspace_id, status, starts_at, resource_id, id);
