ALTER TABLE managed_workspace_limits ADD COLUMN client_limit BIGINT CHECK (client_limit >= 0);
