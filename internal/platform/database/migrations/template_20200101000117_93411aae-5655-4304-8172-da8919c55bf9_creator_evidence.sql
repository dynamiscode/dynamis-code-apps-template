CREATE TABLE workspace_creator_evidence (
    id {{integer_pk}},
    workspace_id BIGINT NOT NULL,
    creator_user_id BIGINT NOT NULL,
    previous_creator_user_id BIGINT,
    attested_by_user_id BIGINT NOT NULL,
    reference TEXT NOT NULL,
    created_at TEXT NOT NULL
);
