CREATE TABLE public_rate_limit_windows (
    key_hash TEXT PRIMARY KEY,
    window_start BIGINT NOT NULL,
    count INTEGER NOT NULL CHECK (count >= 0),
    expires_at BIGINT NOT NULL
);
CREATE INDEX public_rate_limit_windows_expires_idx ON public_rate_limit_windows (expires_at);
