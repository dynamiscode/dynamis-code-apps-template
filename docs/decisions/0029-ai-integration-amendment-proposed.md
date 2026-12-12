# 0029: TanStack AI is not adopted; amendment to ADR 0021 drafted, gate unmet

- Status: accepted (2026-12-11)
- Date: 2026-12-11
- Owners: product and application maintainers
- Acceptance scope: policy framework only; the R403 product-requirement gate remains unmet — no AI implementation is authorized by this acceptance.

## Context

MISC-02/03/04 (TanStack AI core `chat()`, `@tanstack/ai-react`
`useChat`, and the agent harness) are rejected on an architectural
counterexample: this product is workspace CRUD across 91 routes with
0 AI routes and 0 `@tanstack/ai*` dependencies, the Go private UI API
has no chat or media endpoints, and its contract is frozen except
under ADR 0022's additive-only rule. ADR 0021 currently records the
prohibition twice — "Do not use Vercel AI SDK or add AI integration"
and "No AI integration is included" — and the root contract repeats
it ("Do not add AI integration").

UNBLOCK-R403 is the gate: a signed-off product requirement naming at
least one AI feature and route, the data classes sent to a provider,
retention, workspace authorization, a cost/rate cap, and a success
metric. No such requirement exists as of 2026-12-11 (recorded in the
`TanStack AI` row of `docs/capabilities.md`). UNBLOCK-R404 then amends
ADR 0021 to remove or replace the no-AI lines.

This record is that R404 draft, written now so the decision surface
is settled before any spike. It approves nothing. **Explicit gate: no
AI implementation — no dependency, route, endpoint, or prototype
against a real provider — until R403 is signed off.** A throwaway
spike against a fake provider is the only thing this draft even
contemplates before the gate, and only to answer the placement
question below; it ships nothing.

## Decision (proposed, conditional on the R403 gate)

If — and only if — R403 is met, ADR 0021's no-AI lines are amended to
permit exactly one named AI surface under these terms. Each term is a
condition of the amendment, not a guideline.

1. **Server-side key custody, always.** Provider API keys live only
   in server environment/secrets management (BFF server process or
   Go service, per term 2), are read server-side per request or at
   process start, never enter the client bundle, never use a
   `VITE_*`-style public variable, and never appear in logs, URLs,
   or error bodies. No bring-your-own-key in the browser unless R403
   names it and a separate custody decision is recorded; the default
   is one operator-managed key per environment, rotatable without a
   deploy of frontend code.
2. **Placement decision required — BFF `chat()` route vs Go SSE
   endpoint — before implementation.** Two candidates, neither chosen
   by this draft:
   - *BFF route*: a TanStack Start server route calls `chat()` with a
     server-side provider adapter; the key stays in the Node server.
     Authorization, workspace scope, and tool execution still have
     to reach Go — the BFF forwards the session cookie and Go answers
     as today. Cheapest to build; but streaming, quota, and audit
     logic then live in the BFF, split from the Go policy layer.
   - *Go SSE endpoint*: a workspace-scoped Go endpoint streams model
     output (SSE, matching the existing one-way realtime transport)
     and owns the key, quotas, and audit. One policy layer, one
     audit trail; but Go grows a provider client and a streaming
     response type the private UI API does not have today (additive
     endpoint under ADR 0022, same-release deploy).
   The R403 sign-off must pick one and record why; building both, or
   picking by spike convenience, is not permitted.
3. **Tool boundary is Go use cases only.** Any model tool call
   (`toolDefinition(...).server()` or equivalent) executes a named,
   workspace-scoped Go use case through the existing private UI API
   path or the Go MCP surface — with the same session, CSRF/origin,
   deny-by-default authorization, masking, and audit as a human
   request in that workspace. Tools never access SQL directly, never
   execute shell commands, never hold database credentials, and
   never widen what the calling user could already do (repo
   invariants, restated for the model as caller). Write tools, if
   R403 names any, require the same confirmations as the equivalent
   native form; read-only is the default posture.
4. **Cost caps are part of the decision, not tuning.** R403 must
   state numeric caps before implementation: per-workspace and
   per-user token/request budgets, a maximum response size, a rate
   limit enforced server-side (the Go service is the authority;
   client-side limiting is decoration), and a kill switch that
   disables the feature without a deploy. Usage is metered
   server-side with metadata-only audit records (workspace, user,
   model, token counts, outcome) — prompt and completion bodies are
   never logged.
5. **SSR and no-JS invariants unchanged.** Chat is a JS enhancement
   on the one route R403 names; with JS off, that route renders its
   current server-rendered content and the AI affordance is absent
   or inert. No AI surface replaces URL-addressable pagination or
   native form submission anywhere, and no client state about a
   conversation is persisted to browser storage (ADR 0023's
   default-deny posture) unless R403 names retention explicitly.

## Consequences

Benefits of recording the draft now: when R403 arrives, the custody,
placement, tool-boundary, and cost questions are already framed as
conditions, so a spike cannot quietly settle them by accident (a key
in the client bundle, a tool that queries SQL, an uncapped stream).

Costs: none while the gate holds — no dependency, no endpoint, no
provider account. If the gate fires, the amendment's price is the
placement build (BFF route or Go SSE endpoint), server-side metering
and audit, and per-tool authorization parity tests.

Rejected alternatives:

- Adopt TanStack AI now without a named feature (MISC-02 as
  written): 0 consumers; every term above would be speculative
  policy for a surface that may never exist.
- Provider key in the browser / client-side `chat()` with embedded
  credentials: credential exposure by construction; violates term 1
  absolutely.
- Tools calling the database or shell directly for "agent"
  convenience: bypasses workspace authorization, masking, and audit
  — the exact counterexample DB-09 records for sync engines.
- Uncapped or client-enforced cost limits: a runaway or abusive
  session spends real provider money; caps must be server-side and
  numeric before launch (term 4).

## Revisit when

- UNBLOCK-R403 is signed off: a named feature and route, data
  classes to the provider, retention, workspace authorization,
  numeric cost/rate caps, and a success metric. Only then does this
  draft become executable, and the term-2 placement choice must be
  recorded in this file (amendment to ADR 0021, accepted status)
  before any implementation begins.
- A placement spike (fake provider, disposable branch) answers a
  term-2 question with evidence — streaming behavior under Start
  SSR, or Go SSE backpressure — and is cited here by date and
  result; spike code never ships.
- The provider/data-class facts change (e.g. a data class R403
  forbids becomes necessary): the requirement, not this draft alone,
  must be re-signed.
