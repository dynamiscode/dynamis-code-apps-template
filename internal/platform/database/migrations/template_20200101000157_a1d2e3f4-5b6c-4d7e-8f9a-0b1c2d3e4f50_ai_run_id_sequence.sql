-- Assistant run IDs referenced by retained budget reservations, usage ledger
-- rows and audit entries must never be reused. SQLite reuses the highest
-- rowid after deletion; this allocator keeps a monotonic sequence.
CREATE TABLE ai_run_id_sequence (
    id {{file_id_pk}}
);
{{ai_run_id_sequence_seed}}
