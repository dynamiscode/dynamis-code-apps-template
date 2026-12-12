# File upload

In the TanStack app, upload a disposable file as an authorized workspace member and verify the downloaded bytes. Exercise denial for a role without upload permission and any changed failure or retry state. Record the role, actions, and resulting state.

Use the `verify-file-upload` skill for storage and lifecycle invariants, and focused `internal/transfer` and `internal/uiapi` tests for the affected protocol. Backend tests do not establish browser progress or recovery behavior.
