CREATE TABLE managed_limits_revision (
    workspace_id BIGINT PRIMARY KEY,
    revision BIGINT NOT NULL
);

{{managed_limits_revision_triggers}}
