CREATE TABLE use_case_idempotency_records (
    key_hash TEXT NOT NULL,
    principal_kind TEXT NOT NULL CHECK (principal_kind IN ('user', 'token', 'scim_token', 'oauth_grant')),
    principal_key BIGINT NOT NULL,
    workspace_id BIGINT NOT NULL,
    operation TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    PRIMARY KEY (key_hash, principal_kind, principal_key, workspace_id, operation)
);

CREATE INDEX use_case_idempotency_records_expiry_idx
    ON use_case_idempotency_records (expires_at);
