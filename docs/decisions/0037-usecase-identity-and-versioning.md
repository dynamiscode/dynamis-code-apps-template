# 0037: Use-case identity and versioning

- Status: accepted
- Date: 2026-12-23
- Owners: template maintainers

## Context
Use-case IDs embedded their contract version as a `_vN` suffix (`clients_archive_v1`). Every surface reused that string, so MCP tool names and assistant tool names carried a version suffix even though MCP has no version negotiation and clients rediscover tools at runtime. Versioning tool names diverged from other vendor-hosted MCP servers and forced permission rules and prompts to change on every contract bump.

## Decision
A use case has a stable unversioned `ID` and an explicit required `Version` matching `vN`; the registry keys descriptors by `(ID, Version)`. One stable ID may register multiple versions.

Each surface places the version where its clients expect it:

- Public API routes mount under `/api/vN/...` and keep every registered version live for coexistence.
- Private UI routes mount under `/_internal/ui/vN/...` and serve latest only.
- MCP and assistant expose unversioned tool names equal to the stable ID and serve the highest registered version only.
- Exposure config keys use the stable ID and apply to every version. Audit records keep the stable ID plus the existing `useCaseVersion` field; historical rows are not rewritten.

Breaking contract changes bump `Version`; bad input fails through ordinary validation. No CI contract-diff gate is added.

## Consequences
MCP and assistant permission rules and prompts stay stable across contract changes, matching the rest of the hosted MCP ecosystem. REST callers can pin old versions while others move forward. The registry, adapters, contract generator, and batch ID derivation must be version-aware; IDs with a `_vN` suffix are rejected at registration so the split cannot regress.

## Revisit when
A breaking change must be served to MCP callers without changing the tool schema seen by existing sessions, or a surface needs a version-negotiation mechanism that MCP does not provide.
