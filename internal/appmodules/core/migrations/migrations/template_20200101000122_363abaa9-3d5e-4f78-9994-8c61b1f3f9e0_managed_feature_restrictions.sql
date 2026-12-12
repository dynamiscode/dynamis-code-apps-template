CREATE TABLE managed_feature_restrictions (
    workspace_id BIGINT NOT NULL REFERENCES managed_workspace_relationships(workspace_id) ON DELETE CASCADE,
    feature TEXT NOT NULL,
    PRIMARY KEY (workspace_id, feature)
);
