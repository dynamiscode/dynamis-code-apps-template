CREATE TABLE managed_feature_revisions (
    workspace_id BIGINT NOT NULL,
    feature TEXT NOT NULL,
    revision BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, feature)
);

{{managed_feature_revision_triggers}}
