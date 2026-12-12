ALTER TABLE managed_workspace_invitations ADD COLUMN delivery_status TEXT
    CHECK (delivery_status IS NULL OR delivery_status IN ('unknown', 'submitted', 'failed'));
