---
name: ux-workflow
description: Design, change, or evaluate browser user journeys, navigation, layout, components, forms, interaction states, or visual hierarchy. Use for new pages and meaningful UX/UI changes; quick iteration uses fast-check, while deep rendered evidence applies to full-ci, release, or requested UX review.
---

# UX workflow

Follow [UX standard](../../../docs/ux.md), [decision guide](../../../docs/ux-decisions.md), and [browser review](../../../docs/ux-review.md). Existing code is evidence, not proof of usability. Work within the repository's architecture, accessibility, authorization, and progressive-enhancement contracts.

Use `make fast-check` and the `verify` skill's quick path during ordinary iteration and for fast PRs. Reserve the deep rendered-browser evidence below for `full-ci` pull requests, releases, and requested UX reviews; ordinary PRs do not require rendered evidence after every push or `make full-check`.

## Before implementation

1. Identify user, task, context, entry and return paths, desired outcome, roles, and constraints. Trace existing behavior and related journeys. Use realistic data, including multiple similar records.
2. Inventory screens, actions, and applicable states. Identify the main decision and next action at each step. Write observable acceptance criteria, including failure and recovery.
3. Read [journeys and structure](references/journeys.md) and [interactions and states](references/interactions.md). For lists, search, filters, or bulk work read [data workflows](references/data-workflows.md); for forms, dialogs, menus, or onboarding read [overlays and forms](references/overlays-and-forms.md). For visual or layout work read [visual design](references/visual-design.md).
4. For consequential choices, read [pattern selection](references/patterns.md) and compare at least two options against user task, complexity, accessibility, and existing architecture. Research authoritative guidance when patterns are missing, questionable, unfamiliar, or complex. Record choice, trade-offs, evidence, and uncertainty. Do not assume the existing pattern is best.
5. Select appropriate components and states. Reuse suitable existing components; repair or replace weak patterns rather than repeating them. Ask only when a consequential product decision cannot be inferred.

## Related repository skills

Use `verify` for quick focused checks during iteration and its deep browser path
to drive the TanStack app and its Go backend for a `full-ci` or release UX
review. Check the affected journey directly; automated mechanism checks
complement, not replace, review.

## Review and completion

1. Apply [evaluation](references/evaluation.md) from three perspectives: journey, interaction and visual hierarchy, and accessibility and implementation. Use the [worked review](references/review-example.md) to distinguish source findings from browser proof. When authorized, independent reviewers can own separate perspectives; otherwise record three distinct passes and state they are not independent.
2. For the deep/release path, drive each affected journey in the real application. Review desktop and narrow screens and risk-relevant roles and states. Preserve SSR with hydrated JavaScript, accessible controls, keyboard/focus behavior, validation and error recovery; no-JavaScript operation is not required (ADR 0036). Use keyboard and applicable accessibility checks. Fix findings and repeat affected journeys.
3. For the deep/release path, record revision, viewport, role, actions, outcomes, evidence, and unresolved findings as required by [browser review](../../../docs/ux-review.md). If rendered review is unavailable for that gate, report blocked; source inspection, screenshots alone, and automated tests do not establish usability. Ordinary fast PRs do not need a rendered record after every push.
