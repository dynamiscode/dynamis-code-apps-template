---
version: 1
slug: "workspace-home"
primary_target: "/workspaces/$workspaceId"
related_targets: []
---

# Workspace home surface brief

- Target: planned TanStack Start route `/workspaces/$workspaceId`; scaffold route-file location remains open under DCS-324/326.
- Status: planning only. No application UI implementation started.
- Direction: user selected the assigned `Cue Ledger` direction. Use its cue-sheet grammar, not theater labels or props.

## Product job

Help a workspace member resume work quickly: surface due and overdue actions, show open engagement stages, provide shortcuts to daily work, and show recent relevant activity. This is a workspace resume dashboard, not a client-count or revenue dashboard.

## Users and access

Workspace members see only data and actions permitted by Go's current authorization. Go remains the sole authority for business rules, session validation, and per-request authorization. Management/settings navigation stays secondary and role-filtered in the shared shell.

## First viewport

1. Workspace identity and concise context.
2. Due/overdue actions first, with the related engagement and client context.
3. Open engagement-stage counts and direct shortcuts to daily work.
4. A compact recent-activity section with at most five newest readable client/engagement timeline events, each linking to its record.

Desktop keeps these priorities visible without a metric-card wall. Narrow screens stack them in the same priority order. Empty and loading states retain the next useful action.

## Activity-data boundary

The activity section needs a new permission-aware Go query. Include only client or engagement timeline events the viewer may read. Exclude audit, account, security, and transaction events. Existing client timelines and the audit feed cannot be reused as-is.

## Direction contract — Cue Ledger

- **World:** stage-manager prompt books and cue sheets. Borrow the cue sheet's clear priority marks and compact working rhythm; keep every product label literal.
- **Palette:** deep blue shell `#18304B`, cool pale canvas `#F0F4F5`, amber priority `#F2B544`, and coral overdue signal `#CC5B52`. Pair all state colors with text or shape; meet WCAG 2.2 AA contrast.
- **Type and density:** humanist UI sans with tabular numerals; compact enough to scan several actions, with clear separation between work groups. No theatrical display type, texture, or all-caps control labels.
- **Signature:** one narrow cue mark identifies the current highest-priority action and follows it when ordering changes. Derive it from existing due/overdue state; do not add an acknowledgement workflow in this planning scope.
- **Visitor path:** workspace selection or direct workspace entry → resume dashboard → action queue or linked engagement/client → back to the dashboard. Settings remain secondary.
- **Cross-surface reach:** the cue mark and flat state colors may recur in the action queue and engagement lists. Keep the same semantics in the shared shell; do not turn auth, administration, or record pages into theatrical artifacts.
- **Honest risk:** the metaphor can become costume. Do not use stage terminology, poster rails, map layouts, or decorative paper effects.

## Raised disciplines

- **Course Map:** preserve stable engagement context under a narrow priority marker; do not make navigation geographic.
- **Expanding Catalog Wall:** reveal secondary detail only through familiar accessible controls; do not use poster tiles.
- **Garden Guide Map:** use flat, meaningful colors only; no gradients or decorative terrain.
- **Exposure Record:** communicate status and conflicts through text and shape as well as color.

## Required states and constraints

- Due today, overdue, no due actions, and actions linked to readable records.
- Open-stage counts, no open engagements, and an empty workspace.
- Recent activity, no readable activity, and a permission-safe data failure state.
- Loading, signed-out, expired/revoked session, and permission-denied responses follow the shared BFF contract; authenticated responses are private and non-cacheable.
- Preserve localization, keyboard access, visible focus, responsive reflow, reduced motion, and existing Go authorization behavior.
- Reuse no old Go-rendered UI components. Use shadcn/ui for styled components and Vercel UI SDK primitives where appropriate; do not use Vercel AI SDK.

## Verification scope

Keep existing Go behavior checks. Add focused checks only for critical session/CSRF, SSR isolation, one representative BFF mutation, and activity authorization. No per-page automated E2E suite; review page families in a real browser during implementation.
