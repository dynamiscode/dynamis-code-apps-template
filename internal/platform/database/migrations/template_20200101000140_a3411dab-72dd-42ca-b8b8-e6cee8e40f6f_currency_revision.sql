ALTER TABLE workspaces ADD COLUMN currency_revision BIGINT NOT NULL DEFAULT 0;

{{workspace_currencies_revision_triggers}}
