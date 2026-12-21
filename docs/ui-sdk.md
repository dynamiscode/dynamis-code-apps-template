# Vercel UI SDK (`@ui-sdk/react`) — wrapper contract and adoption record

Durable record for the UI SDK adoption (tracker: `ui-sdk-components.tmp.md`,
closed and deleted by terminal row SDK-112, 2026-12-13). This file is the long-lived
summary: wrapper contract, catalog verdicts, form rules, verification, and
upgrade discipline. It does not replace the installed package docs — see
"Sources" below.

## Sources and version pin

- `@ui-sdk/react` and `@ui-sdk/core` are pinned to the **same exact beta**
  (`0.1.0-beta.25` at adoption) in both `frontend/package.json` and
  `internal/scaffold/starter/base/frontend/package.json`. Never float, never
  skew the two trees.
- Before using the SDK, follow the `ui-sdk` skill if installed and read
  `frontend/node_modules/@ui-sdk/react/docs/llms.txt`. To build a component,
  search `frontend/node_modules/@ui-sdk/react/docs/core.md` by heading and
  read `rendering.md` next to it. The installed `dist/*.d.ts` is
  authoritative when docs and types disagree.
- Local wrappers live in `frontend/src/components/ui/` with starter twins in
  `internal/scaffold/starter/base/frontend/src/components/ui/` (see sync
  rule below). Showcase/verification route: `frontend/src/routes/dev-gallery.tsx`.

## Wrapper contract (summary)

One file per primitive, in both trees. SDK parts are imported from
`@ui-sdk/react/<module>` **inside** the wrapper only; exported names are the
names callers already use (shadcn-style: `Select`, `Checkbox`, …), never SDK
part names (`SelectTrigger`, `CheckboxIndicator`, … stay internal).

1. **Props**: native element props + variants —
   `ComponentProps<'button'> & VariantProps<typeof buttonVariants>` (starter:
   `ComponentProps<…>`). Destructure `className`, variant props, and `error`
   (where present); spread the rest (`{...props}`) onto the root element
   last, so `id`, `name`, `value`, `checked`, `disabled`, `required`,
   `aria-*`, `ref` (React 19 ref-as-prop), `data-*`, and handlers land on
   the root untouched. If an SDK primitive cannot accept a DOM prop the
   wrapper promises, solve it once at wrapper level (form bridge below),
   never per call site.
2. **Class merging**: `cn(base, variantClasses, conditionalClasses, className)`
   with caller `className` last (`cn` = `twMerge(clsx(...))` in
   `lib/utils.ts`, both trees) — caller wins Tailwind conflicts. Do not copy
   starter `toggle.tsx`'s template-string merge (no `cn`) into new wrappers.
3. **`data-slot`**: `data-slot="<kebab-wrapper-name>"` on every wrapper root
   (`button`, `input`, `checkbox`, `textarea`, `select`,
   `alert`, `badge`, `panel`, `radio`, `card`, …). Exceptions are recorded
   per wrapper (e.g. `Dialog`). SDK state is styled via internal
   `data-[state]:` Tailwind variants, never exported.
4. **Variant helpers stay exported**: `buttonVariants`, `alertVariants`,
   `badgeVariants`, `panelVariants`, `dialogVariants` are public — callers
   apply them to `<Link>`, `<a>`, `<summary>`, nav, etc. Drop/rename one only
   after grepping every importer and migrating them in the same commit.
   Frontend `ui/class-names.ts` (`controlClass`, `focusRingClass`,
   `disabledClass`, `errorClass`, `successVariantClass`,
   `warningVariantClass`, `infoVariantClass`) is likewise public; the
   starter has no such file and inlines the same literals — translate
   classes to the target tree's tokens, copy behavior/props.
5. **Three error layers — never conflate**:
   - *Primitive*: `error?: boolean` (frontend `Input`/
     `Textarea`/`Select`) → `aria-invalid={error || undefined}` +
     `errorClass`. Caller `aria-invalid` in `{...props}` still wins.
     Starter primitives have no `error` prop; they style via
     `aria-invalid:border-destructive` only.
   - *Field*: `error?: string | null` on `FieldChromeProps`
     (`frontend/src/lib/app-form.tsx`) → message `<p id="${id}-error">`,
     forces `aria-invalid=true`, merges into `aria-describedby`.
   - *Starter atoms*: `aria-invalid` passthrough → `atom-control--invalid`
     (`atoms.tsx` `Input`/`Select` only).
   Every new form-control wrapper declares which layer(s) it implements.
   A string to a primitive `error` or boolean to a field `error` is a type
   error by design.
6. **Naming/choice order**: existing local wrapper → SDK primitive → native
   element → hand-rolled pattern
   (last resort, with a reason recorded). Never hand-roll focus traps,
   arrow-key roving, outside-press dismissal, or listbox keyboard behavior.
7. **Invariants wrappers must not break** (root `AGENTS.md`, ADR 0021):
   workspace scope passed explicitly; deny-by-default stays in shared
   policy; SSR-safe rendering (server-rendered markup hydrates without
   mismatch; plain links and form posts where they are the existing
   transport); EN+ES copy meaning unchanged; WCAG 2.2
   AA. AI work follows the scoped architecture and safeguards in
   [ADR 0029](decisions/0029-ai-integration-amendment-proposed.md); Vercel
   **AI** SDK is not adopted.
   Browser evidence in a real browser blocks `done`; automated checks alone
   do not establish usability.

### `app-form.tsx` field seam

Fields (`TextField`, `SelectField`, `TextareaField`, `CheckboxField`,
`TimeField` (registered in `useAppForm`, SDK-109), plus newer fields;
`SelectField`/`NumberField`/`PasswordField` are exported but deliberately
unregistered — callers render them inside `AppField`, and registering them
would break hand-written field-component types such as catalog
`PriceForm`) follow one pattern: `FieldChromeProps` minus
inapplicable keys, control props as
`Omit<ComponentProps<'…'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>`
(checkbox also omits `checked`/`type`), chrome delegated to the internal
`FieldChrome`, and registration in `useAppForm` when a field becomes a
`form.<X>Field` callable. Do not invent parallel `label`/`error`/`help`
props. `FieldChrome` semantics to reproduce or migrate all callers same
commit: `id`/`name` default to `field.name`; external `error` wins over
field meta errors (string as-is, `{message}` unwrapped, else `String(meta)`);
`aria-describedby` = `[helpId, errorId, …caller]` deduped; `aria-invalid`
forced when a message exists; checkbox keeps its array-membership
`value`/`checked` logic (do not normalize silently).

### Starter-twin sync (SDK-030 gate)

Any change under `frontend/src/components/ui/` (or a new wrapper) must be
mirrored in `internal/scaffold/starter/base/frontend/` in the same commit:
grep the twin for every changed literal (variant/size names, `data-slot`,
class strings, `error` prop, exported names, `*Variants`/`*Class` helpers);
exports and prop exclusions identical where both exist; prop-spread order,
`data-slot`, and `cn(…, className)` last-position match in both files;
`@ui-sdk/*` pin identical. Known intentional divergences are preserved, not
synced away: starter button `asChild` + no `link`/`touch`; frontend `error`
prop + `class-names.ts` (starter inlines); different token systems
(frontend `rounded-md`/`border-border-strong`/`focusRingClass` vs starter
`rounded-sm`/`border-input`/outline ring). Record asymmetries (frontend-only:
`dialog.tsx`, `panel.tsx`, `class-names.ts`, `app-form.tsx`; starter-only:
`card.tsx`, `table.tsx`, `atoms.tsx`, `composed.tsx`, `radio.tsx`,
`switch.tsx`, `toggle.tsx` until ported) instead of creating speculative
files. Watch `atoms.tsx` shadowing: same component name, different import
path (`Switch`/`Checkbox`/`Select`) — grep the path, not the name.

### New-wrapper checklist

Before/with the code, state: file + SDK subpath and exact parts used;
exported names (and non-component callers for any `*Variants` helper); props
type (existing native props + `VariantProps`, sizes copied from the closest
existing wrapper — never a new scale); root `data-slot`; form bridge per
below (or "no field layer" for dialog/menu/tooltip-class wrappers); starter
twin or recorded asymmetry; `dev-gallery.tsx` entry (disabled/checked/error/
open states); first caller(s) migrated same commit or named follow-up — a
wrapper with no caller is dead code; create only with a first caller.

## Catalog verdicts (`@ui-sdk/react@0.1.0-beta.25`, 68 subpaths)

Verdict key: **Create/Transform** = wrapper created or local implementation
replaced behind the same local API; **Keep local** = no SDK equivalent or a
deliberate keep; **Defer** = no current use case / gated; **Support** =
foundation module consumed via another wrapper. Landed wrappers are listed
in `frontend/src/components/ui/` (spot-check there for the current set);
this table records the adoption decision per subpath.

| Subpath | Verdict |
|---|---|
| accordion, autocomplete, avatar, calendar, collapsible, drawer, hover-card, scroll-area, separator, tabs, timeline | Create wrapper (create-ready; create only with a named first caller — no speculative wrappers) |
| alert-dialog | Create wrapper; starter `ConfirmationDialog` transformed onto it |
| async-options | Create-ready with combobox |
| agent | Defer — not adopted; scoped AI approval in [ADR 0029](decisions/0029-ai-integration-amendment-proposed.md) does not adopt this module |
| button, primitive | **Keep local `cva` button** (SDK-015 decision); SDK `Button`/`primitive` not adopted. Starter `asChild` now uses a minimal local Slot in `ui/button.tsx` (cloneElement; className/style merge, child-first handler composition, merged ref) — **SDK-032 done: no `@radix-ui/react-slot` dependency or import** |
| calendar (with date-picker) | Create wrapper, composed by `date-picker` |
| carousel, color-picker, image-cropper, rating, resizable, slider, menubar, toolbar, token-input, waterfall (evaluate vs `charts.tsx`; custom SVG likely stays) | Defer — no current use case; revisit only when a real workflow names them (record as non-goals, SDK-028) |
| checkbox, radio, switch, toggle | Transform/create wrappers behind the native-input API; starter `switch`/`toggle` are the reference implementations |
| color, date, gesture, history, image, number, observe, text-match | Support/foundation — defer standalone; consumed via `date-picker`, `combobox`/`command`, `number-input`, `avatar`, `drawer`/`carousel` internals |
| combobox, listbox | Create wrapper(s); apply to searchable selects only with a server-search contract |
| command | Transform `CommandPalette` (inside SDK `Dialog`); keep static destination list |
| date-input, time-input | Create wrappers (with `date-picker`) |
| dialog | Transform frontend native `<dialog>` wrapper behind its preserved API (`open`, `onClose`, `closeLabel`, sizes, `initialFocusRef`); `DialogViewport` **deferred (SDK-108, 2026-12-13)** — spike in `dev-gallery.tsx` (long current dialog vs SDK `DialogViewport` variant, same root) proved focus-trap/Tab/Esc/outside-press/apply-close parity in the harness at desktop + 390px, but no named gain over the current `max-h + overflow-y-auto` panel (whole-dialog scroll, natural content height/`data-viewport` styling are the only deltas; no caller needs them) and the part is still `@experimental` in beta.25 `dist/*.d.ts` (siblings `@stable`). Revisit when it loses `@experimental` **and** a caller names a need the panel scroll cannot meet (e.g. sticky actions inside a scrolling viewport); adopt then behind the same wrapper API |
| field, label, password-input | Transform `app-form.tsx` fields / labels / `password-fields.tsx` behind preserved field API (above) |
| file-input, number-input | Create wrappers; preserve existing upload progress/error UX and locale formatting (`number` foundation) |
| input, textarea | Update local wrappers (`InputGroup`/`InputClear` for search fields); keep the frontend `error` API |
| menu, trigger-menu, popover | Transform `<details>` menus (pick `menu` vs `trigger-menu`/`popover` per site); preserve POST hidden-field submission where a menu submits a form |
| meter, progress | Transform starter `atoms.Progress`; keep custom SVG charts unless SDK fits measured shapes |
| navigation-menu | Create-ready; `HubTabs` stays router-link navigation (not tab panels) — create `tabs` only for a real tab-panel surface |
| otp-input | Evaluate for token forms (`verify-token-form`); default keep native single input unless measured gain (paste/autofill, EN+ES labels) |
| overlays (`OverlayHost`) | Required host, mounted once with the toast system |
| pagination | Transform `PaginationFooter` + starter `Pagination` behind each tree's own API (frontend anchor `href`/`hasMore` vs starter button `page`/`pageCount`) — do not unify |
| preferences, shortcuts | Adopt `usePreference`/`useShortcut(s)`; must stay SSR-safe (no wrong-theme flash) |
| segmented-control | Transform `ListViewSwitcher` selection controls; single enhanced (`mutateWorkspaceListView`) transport since SDK-099 — native POST route deleted |
| select | Create styled wrapper; pagination rows-per-page, list filters, and scheduling fields converted in SDK-096 (2026-12-13). **Deleted (SDK-102, 2026-12-13)**: `native-select` wrapper + `NativeSelectField` removed after migrating all remaining callers to `Select`/`SelectField` + `items`; hours `type=time` to new `TimeField` (app-form, `NumberField` precedent) in SDK-096 |
| toast (`ToastRegion`/`createToaster`) | Create system; transform `UndoToast` (5s + action semantics preserved) + starter `Toast` (`message`/`onDismiss`) |
| tree | **Deleted (SDK-115, 2026-12-13)** — re-grep found no consumer (gallery demo only); wrapper, starter twin, and gallery entry removed. Re-create only with a named first caller |
| tooltip | Create wrapper (`label` text only; interactive content belongs in `popover`; disabled trigger cannot show one — use `aria-disabled` explanation) |
| (no module) breadcrumb, table, card, badge, alert, skeleton, avatar-group | **Keep local** — no SDK equivalent; do not force-fit `waterfall`/`timeline` to fake them. `alert` ≠ `alert-dialog` |

Local keeps with no SDK equivalent also include: app-specific compositions
(`rich-notes-editor`, brand/page/empty-state/route-boundary helpers),
`class-names.ts` tokens, and — for server-posted forms — native
`<select>`/`<input>`/`<details>` in `frontend/src/server/` (SDK-101
per-site keep table under Form-compatibility rules below).

### Landed frontend wrappers (enumerated, SDK-079 audit)

Every file in `frontend/src/components/ui/` as of this audit, with its
gallery coverage in `frontend/src/routes/dev-gallery.tsx` (all mount
standalone; `data-verify` hooks named per demo):
`accordion`, `alert`, `alert-dialog`, `autocomplete`, `avatar`, `badge`,
`button` (keep-local cva), `calendar`, `checkbox`, `collapsible`,
`combobox`, `date-input`, `date-picker`, `dialog`, `drawer`,
`file-input`, `hover-card`, `input`, `label`, `menu`, `number-input`, `panel`, `password-input`, `progress`,
`radio`, `scroll-area`, `segmented-control`, `select`, `separator`,
`switch`, `tabs`, `textarea`, `time-input`, `timeline`, `toast`
(`ToastHost` mounted once in `routes/__root.tsx`; gallery fires the
shared `toaster`), `toggle`, `tooltip`. Non-component:
`class-names.ts` (tokens, no gallery entry by design).

Keep-native / blocked decisions recorded above and still in force:
all route/component sites converted (SDK-095…SDK-110, SDK-113…118, SDK-124);
the only native keeps left are the recorded exceptions — SDK-101 server
pages (per-site table below), preview-iframe `title`, info-only
`<noscript>` ×3 (catalog style-hide, clients configure-help, engagements
bulk-JS info), `datetime-local` ×3 routes (no wrapper), transactions GET
`date` ×2 + clients-index dynamic GET filter (native GET filter-builder),
starter `files/index` `type=file` (SDK-083), starter `ui/atoms.tsx`
internals, and `clients/$clientId` `type={props.inputType}` (callers pass
only text/email/tel); SDK `Button`/`primitive` not adopted
(SDK-015); SDK-032 Slot removal done via the local Slot in starter
`ui/button.tsx` (no Radix dep); `agent` remains unadopted under the scoped
[ADR 0029](decisions/0029-ai-integration-amendment-proposed.md) decision;
`DialogViewport` evaluated SDK-108 → defer until `@stable` + named caller need (spike kept in `dev-gallery.tsx` only; no production use).

## Form-compatibility rules (SDK-034 verdicts)

> **Decision note (2026-12-13, user-directed): the no-JS restriction is
> lifted.** Controls no longer need to stay native merely because they must
> be changeable without JavaScript; SDK primitives may replace native
> controls at any site. Existing native sites are current state, not a
> standing rule. Conversions of the sites catalogued in tracker §8 are
> done (SDK-095…SDK-101; tracker closed by SDK-112); this section's
> carrier facts below remain true and now describe converted sites, not
> keep-native mandates.

Verified against `@ui-sdk/react@0.1.0-beta.25` (SSR render + headless Chrome
no-hydration `FormData`): Checkbox, Switch, and RadioGroup render a
visually-hidden **real native carrier** beside the button part (checkbox/
radio `<input>`; `name`+`required` on the group for radio). Select's single
carrier is a visually-hidden `<textarea name>`; multiple mode emits one
`<input type=hidden>` per selected value (carrier textarea unnamed).

| Primitive | Hydrated / native POST+GET | SSR default restore | `required` | Changeable pre-hydration | TanStack Form |
|---|---|---|---|---|---|
| Checkbox | ✅ native carrier | ✅ | ✅ blocks | ❌ inert pre-hydration | adapter (`onCheckedChange`) |
| Switch | ✅ same carrier | ✅ | ✅ blocks | ❌ inert pre-hydration | adapter (`onCheckedChange`) |
| RadioGroup | ✅ carrier per option | ✅ | ✅ blocks | ❌ inert pre-hydration | adapter (`onValueChange`, `null→''`) |
| Select | ✅ textarea/hidden carriers | ✅ value; ⚠️ label needs `items` | ✅ blocks | ❌ inert pre-hydration | adapter (`onValueChange`, `null→''`) |

Rules that follow:

- **No hidden-input bridge is needed** — the SDK carriers already submit
  natively (name/value/required/validation/reset all behave natively;
  disabled+checked submits nothing, correctly). TanStack submits from state,
  so carriers matter only for native validation/reset paths.
- **Converted native sites** (SDK-095…SDK-110, SDK-124): required
  radio/checkbox sites, selects, `<details>` disclosures, `<noscript>`
  duplicate forms, and raw typed inputs now use SDK wrappers in both
  trees. Remaining native typed inputs are only the recorded exceptions
  listed under Landed wrappers above (SDK-101 server, transactions GET
  dates, clients-index dynamic GET filter, `datetime-local`, starter
  `files/index` file input) plus info-only `<noscript>`. The SSR default
  still submits via the carrier, but the user cannot change it before
  hydration — accepted at converted sites.
- **Select gotchas**: (1) without `items` (ListData) on the root, the
  trigger label renders empty on the server even with `defaultValue` — the
  wrapper must pass `items` so labels exist pre-open; (2) single Select
  always submits its carrier — an empty selection submits `name=` (not
  absent), unlike native `<select>`; server parsers must tolerate `''`.
  Values containing newlines pass through the textarea verbatim.
- **TanStack adapter is callback mapping only**: SDK parts do not accept DOM
  `onChange(event)`. Map `checked`/`defaultChecked` + `onCheckedChange(next,
  details)`, `value`/`defaultValue` + `onValueChange(value, details)` →
  `field.handleChange(...)`, `onBlur={field.handleBlur}`. Checkbox/Switch
  treat `"indeterminate"` as false for boolean fields (array-membership
  checkbox fields map from `next === true`; group use belongs on
  `CheckboxGroup`). Single Radio/Select clear yields `null` → map to `''`
  and keep the field type `string`. Drive controlled props from
  `field.state.value` so TanStack defaults equal first-render defaults.
  Preserve the local native-event `onChange` shape at the wrapper boundary
  where callers already use it (see `ui/checkbox.tsx`).
- Not verified by the spike (needs the harness below in the real app):
  hydration click-toggle updating the carrier, required-invalid bubble
  anchoring/focus on visually-hidden carriers, `CheckboxGroup` carrier
  shape, Select `form="id"` association.

### `app-form` per-field carrier audit (SDK-109, 2026-12-13)

Audit of every `frontend/src/lib/app-form.tsx` field for workarounds that
exist solely so a TanStack-form control stays changeable/submittable
without JS. Verdict for all current fields: **no such workaround remains**
— each field is already a JS callback adapter (`onChange`/`onCheckedChange`/
`onValueChange` → `field.handleChange`, `field.state.value` driven), and no
field accepts `defaultValue` (every props type omits it). The `name`/`id`
wiring and wrapper-internal SDK carriers stay: `FieldChrome` API is
unchanged (`id`/`name` default to `field.name`), and carriers are
wrapper-internal, not app-form bridges. Native posting without JS happens
only on the SDK-101 server retry pages, not through these fields.

| Field | Adapter in `app-form.tsx` | Carrier-workaround verdict |
|---|---|---|
| `TextField` | native `Input`; `value ?? ''`, `onChange(e) → handleChange(e.target.value)` | Keep as-is. `?? ''` is the controlled-value guard for an unset field, not a carrier bridge |
| `TextareaField` | same shape onto `Textarea` | Keep as-is (same `?? ''` guard) |
| `PasswordField` | SDK `PasswordInput` (wrapper synthesizes native `onChange`); `value ?? ''`, `required`/`autoComplete` defaults | Keep as-is, unregistered (see seam note above). Toggle/required defaults are site semantics, not carriers |
| `CheckboxField` | SDK `Checkbox`; `onCheckedChange → handleChange` (bool, or array membership for `value` fields) | Keep as-is. `name`/`value` pass through to the wrapper's own native carrier submit; no app-form bridge |
| `SelectField` | SDK `Select` + `items`; `onValueChange → handleChange`, clear `null → ''` | Keep `null → ''`: SDK-034 type mapping keeps the field `string`-typed, not a carrier need. Unregistered (above) |
| `NumberField` | SDK `NumberInput`; string field, `'' ↔ null`, `String(next)` | Keep `'' ↔ null` type mapping (SDK-034 precedent). Unregistered (above) |
| `TimeField` | SDK `TimeInput`; string field (`HH:MM`), `'' ↔ null`, `next ?? ''` | Keep mapping; **registered in `useAppForm` (SDK-109)** — scheduling hours form migrated to `field.TimeField` same commit; catalog `PriceForm` hand type carries it |
| `NativeSelectField` | — | Deleted with `native-select` in SDK-102; `SelectField` is the only select field |
| `DateField` | SDK `DateInput` (group root: `aria-labelledby` via `FieldChrome` group-label mode, REVIEW3 fix); `onValueChange`, cleared `null → ''` | Keep mapping (SDK-034 precedent). Exported but unregistered (see seam note); first converted callers landed SDK-107, mirroring `TimeField` |

### Starter `Radio` API break — intentional (SDK-006)

The starter `ui/radio.tsx` was transformed from a native `<input type="radio">`
wrapper to the SDK `Radio`/`RadioGroup` transform. This is an **intentional
breaking change**, not a drop-in replacement: callers compiled against the old
native-input props no longer type-check and must migrate in the same commit
(migrated callers: starter `account/language` and `settings/currencies`).

| | Old (native input) | New (SDK transform) |
|---|---|---|
| Grouping | each `<input name>` standalone | `<RadioGroup name required value/defaultValue onValueChange>` wraps all options; `name`/`required`/`disabled` live on the group |
| Option | `<input type="radio" checked defaultChecked onChange value>` | `<Radio value>` (`value` required); selection via group `value`/`defaultValue` + `onValueChange(next \| null, details)` |
| Children | arbitrary label content inside `<label>` | rejected — indicator is hardcoded; put copy in a sibling `<label>`/`<span>` |
| Ref | `HTMLInputElement` | `HTMLButtonElement` (button part) |

Migration sketch:

```tsx
// before
<input type="radio" name="speed" value="express" checked={v === 'express'} onChange={() => setV('express')} />
// after
<RadioGroup name="speed" value={v} onValueChange={(next) => setV(next ?? '')}>
  <label><Radio value="express" /> Express</label>
</RadioGroup>
```

Form bridge is unchanged in effect: the SDK renders a real native radio
carrier per option, so `name=value` still submits natively (see table above).
Known limitation: these groups are inert before hydration (the button part
does not respond, only the SSR default submits via the carrier). Under the
2026-12-13 decision note above this no longer bars conversion; native
radio sites converted under SDK-095/SDK-104 in both trees (SDK-111 gate,
SDK-124 starter port).

### Server-rendered raw HTML — per-site keep verdicts (SDK-101, 2026-12-13)

> **Historical note (2026-12-20):** [ADR 0036](decisions/0036-javascript-first-interactions.md) removes
> mandatory no-JavaScript behavior. The raw server-only form handlers and retry pages
> catalogued in this section were removed or scheduled for removal; the table below is
> retained as the SDK-101 adoption record, not an active implementation rule.

Every `frontend/src/server/**/*.ts` site that emits raw
`<form>`/`<input>`/`<select>`/`<textarea>`/`<details>` markup was swept.
Verdict for **every** site: **(c) recorded keep — native controls stay.**
No site converted to SSR SDK controls (a) and none deleted for its
TanStack route (b), for one shared mechanical reason plus per-site notes:

- These handlers are TanStack Start `server.handlers` returning
  `new Response(html)` documents with **zero `<script>` tags** — they never
  hydrate. An SSR-rendered SDK control there would be permanently inert:
  per the carrier table above it submits only its SSR default and the user
  can never change it. That defeats the page's purpose: these are
  error/retry pages that **re-populate the submitted draft** so the user can
  correct and resubmit without JavaScript (see the DC-V9/V10 pilot note in
  `server/native-form.ts` and e.g. "Preserve the submitted draft below" in
  `expense-categories-form.ts`). Rendering SDK markup server-side via
  `react-dom/server` would add server React solely to produce controls that
  cannot be operated — strictly worse than the native control it replaces.
- Deleting a page for its TanStack route (b) would remove the no-JS POST
  retry transport itself: the handler *is* the endpoint the retry form posts
  to, and on failure it re-renders with the draft, status, and field errors
  instead of redirecting (which would lose the draft). The signed-in
  TanStack page remains the primary UI; these pages exist only as its
  no-JS error path (plus the two unauthenticated pages below, which have no
  signed-in route at all).
- Hidden inputs (`hiddenField` in `native-form.ts:85` and per-file inline
  equivalents) are carriers, not controls: no SDK equivalent exists or is
  needed. Readonly inputs that only *display* a secret/link/draft value
  (provisioning credential, invitation link, preset-invitation saved draft)
  are likewise display-only, not controls convertible to the SDK.

Per-file verdicts (starter twins in
`internal/scaffold/starter/base/frontend/src/server/`, incl. `*.ts.tmpl`,
carry the identical verdict — they inline the same helpers instead of
importing `native-form.ts`, which has no starter twin):

| File | Native controls kept | Site note |
|---|---|---|
| `native-form.ts` | `hiddenField` helper; `retryPage` shell | Shared helper for all rows below; shell emits no scripts by design |
| `catalog-native.ts` | text/number inputs, currency `<select>` | Create + price create/edit retry pages |
| `client-detail.ts` | text/email/tel/notes, timeline `<select>`s, custom-field date/number/select, archive confirm checkbox | `shell()` error pages; required archive checkbox must be checkable with no JS |
| `client-fields-form.ts` | text, type `<select>` | Field/option create+batch retry |
| `engagement-detail.ts` | textareas, `recorded` checkbox | Draft-retry page; edits must work pre-submit with no JS |
| `engagement-new.ts` | text/select/textarea (full standalone document, inline CSS) | Whole-page no-JS create form on error |
| `engagement-stages.ts` | text, kind `<select>`, archive/move confirm checkboxes | Required confirms must block and be checkable with no JS |
| `engagement-actions-form.ts` | date text input | Reschedule retry inside `retryPage` content |
| `expense-categories-form.ts` | name text input | Archive confirm is copy-only (no control) |
| `file-native.ts` | hidden inputs + submit button only | Copy-operation poll/retry; no interactive control to convert |
| `intake.ts` | name/tel/email/notes, consent checkbox, hidden honeypot text input | **Unauthenticated public page**; the honeypot (`website`, `tabindex="-1" hidden`) must stay an undecorated plain input — an SDK control would defeat the trap. No signed-in route to delete for |
| `intake-settings-form.ts` | consent `<textarea>` | Enable/disable retry |
| `invitations-form.ts` | email, role `<select>`, replace-invitation `<select>`, role checkboxes, readonly link display | Create retry; selects must be changeable with no JS |
| `managed-controls-form.ts` | inputs, confirm checkbox | Review/apply retry steps |
| `managed-workspaces-native.ts` | restriction `<select>` | Feature-restriction retry/review |
| `native-invitation-proof.ts` | password input | **Unauthenticated** account-creation retry; no signed-in route to delete for |
| `payment-methods-form.ts` | checkbox | Retry page |
| `preset-apply-native.ts` | preset `<select>`, action `<select>`s, confirm checkbox | Editor + review-confirm retry |
| `preset-invitation-form.ts` | email, preset `<select>`, per-key action `<select>`s, grant checkboxes, **`<details open>` ×4** (grants/limits/features/connection groups) | The `<details>` are permanently `open` grouping, not collapsible disclosures to convert: SDK `Collapsible` would need JS state and risks hiding fields from the no-JS submit. Closes the SDK-105 note that this file's `<details>` go to SDK-101 |
| `provisioning-form.ts` | role `<select>`, revoke confirm checkbox, readonly credential display | Retry pages |
| `role-detail-form.ts` | grant/parent checkboxes, search/number inputs, review confirm checkbox | Preview/review/apply retry steps |
| `scheduling-form.ts` | text/time/number inputs, `<select>`s | Resource/booking retry pages |
| `security-form.ts` | authenticator-code input | TOTP enrollment/completion retry |
| `transaction-form.ts` | text/number/date inputs, account `<select>`, void-confirm checkbox | Create/edit/void retry; draft must stay editable with no JS |
| `webhooks-form.ts` | name/url, token `<select>`, event checkboxes | Create/edit retry |
| `workspace-allowances.ts` | numeric/text inputs, attest + review-confirm checkboxes | Attestation/review retry steps |
| `workspace-currencies-form.ts` | default radio, remove checkbox | Retry must allow changing the default with no JS; SDK radio group would be inert |
| `workspace-deletion.ts` | delete-confirm checkbox, `datetime-local` input (schedule button `formnovalidate`) | Required confirm must be checkable and `datetime-local` operable with no JS |
| `workspace-general-form.ts` | locale/notification/enabled `<select>`s | Settings retry |
| `workspace-members-form.ts` | member-id number, role `<select>`, confirm checkbox | Role/remove retry |
| `workspace-selection.ts` | workspace-name text input | Create-workspace retry |
| `workspace-token-form.ts` | name, scope checkboxes, `date` input, revoke confirm checkbox | Create/revoke retry |

Revisit trigger: a site leaves this table only when its handler's document
gains real hydration (script bundle + client entry) or the no-JS retry
transport is retired by a named decision — at which point the site converts
like the SDK-095…099 sites. Until then, re-grep of `frontend/src/server`
for raw form markup should return exactly this table (plus tests).

## Verification harness

Every wrapper needs real-browser evidence. Automated checks alone do not
suffice. `scripts/ui-sdk-verify.mjs` uses Playwright to drive `/dev-gallery`
by default at 390px and desktop widths. It checks Tab navigation, disabled
controls, and RTL, and captures screenshots. Optional JSON scenarios cover
clicks, outside clicks, keyboard actions, and visibility and focus assertions.
Install frontend dependencies and Chromium first with
`cd frontend && npx playwright install chromium`.

For isolated component states and screenshots, see
[component previews](development.md#component-previews). Preview stories
use synthetic data and do not replace real-app review.

```sh
node scripts/ui-sdk-verify.mjs --checklist            # print the manual checklist
UI_SDK_VERIFY_BASE_URL=http://127.0.0.1:58090 \
A11Y_EMAIL=... A11Y_PASSWORD=... \
  node scripts/ui-sdk-verify.mjs --scenario /tmp/<wrapper>.scenario.json
# exit: 0 pass, 1 check failed, 2 server/browser/config error
# env: UI_SDK_VERIFY_ROUTE, UI_SDK_VERIFY_OUT (default /tmp/ui-sdk-verify),
#      UI_SDK_VERIFY_TABS (default 12), CHROME_PATH; A11Y_* sign-in when set
```

It complements (does not replace) `scripts/accessibility-smoke.sh`,
`scripts/a11y-audit.mjs`, and `scripts/visual-regression.mjs`. Each new
wrapper needs a `dev-gallery.tsx` entry (disabled/checked/error/open
states) and a harness run covering keyboard, focus trap/restore,
outside-press, disabled, RTL, and 390px + desktop per `docs/ux-review.md`.

## Upgrade discipline

`@ui-sdk/*` betas do not imply compatibility. Upgrade deliberately, both
trees together:

1. Check dist-tags (`npm view @ui-sdk/react dist-tags`) and the version page
   (`https://ui-sdk.dev/llms.txt` → React `llms.txt` → Rendering → component
   page); read `frontend/node_modules/@ui-sdk/react/docs/llms.txt` for the
   new version.
2. Diff the two published tarballs' `dist/*.d.ts` for **every module this
   repo imports** (not just `package.json`): subpaths added/removed, part/
   prop/type changes, peer deps (`react >=19`, `@ui-sdk/core`).
3. Bump the exact pin in `frontend/package.json` + lock **and** the starter
   twin (`internal/scaffold/starter/base/frontend/`, incl. any `.tmpl`
   version line) in the same commit.
4. Re-run install, `tsc`/build, SSR, keyboard, and accessibility checks
   (harness above, app and starter). A green build alone is not `done`.

## Done-gate per wrapper

Exports unchanged (importers compile unmodified, or migrated same commit) ·
`data-slot` on root · `cn()` merge with caller `className` last · props
spread last · correct error layer · form bridge per the matrix above ·
`FieldChrome` pattern if a field · twin mirrored or asymmetry recorded ·
`dev-gallery` states added · browser evidence via `scripts/ui-sdk-verify.mjs`
(keyboard/focus/outside-press/disabled/RTL/390px).

## SDK-086 decision — rich notes editor: Option B (2026-12-13)

**Accepted: Option B — a source textarea with markdown toolbar helpers. No
new dependency, and no capabilities trigger.** This entry is the decision
record only; it cites no code change. The editor surfaces in scope are
`frontend/src/components/rich-notes-editor.tsx` and its caller
`engagement-notes.tsx` (with `notes-source.ts`); any implementation lands
under the SDK-086…094 tickets, not here.

Rationale:

- **Radix purge.** The current WYSIWYG editor (`@mdxeditor/editor` in
  `rich-notes-editor.tsx`) reaches Radix primitives internally. Option B
  removes that path instead of carrying a second UI dependency tree for one
  notes surface, consistent with the Radix purge behind SDK-032.
- **Exact markdown round-trip.** A textarea is the source of truth: the
  stored string is the edited string, byte for byte. Toolbar helpers only
  insert or wrap markdown syntax around the current selection; they never
  parse-and-reserialize the document, so nothing is silently normalized
  away (the failure the current editor guards against with its
  `sameMarkdownStructure` check and source fallback). What the user types
  is exactly what submits and persists.
- **No new dep, no capabilities trigger.** Markdown helpers are plain string
  operations on the textarea selection; there is no editor library to adopt
  and no feature/capability detection branch to maintain — the textarea
  works identically with or without JS-driven enhancement.

Accepted loss: **WYSIWYG editing.** Users edit markdown source directly and
see formatting only as syntax (helpers make the common marks one click);
there is no live visual rendering of the note while editing.

Revisit trigger: a **named workflow** that needs visual editing — a
specific, identified editing task that a source textarea plus toolbar
helpers demonstrably cannot serve (not a general preference for WYSIWYG).
Until such a workflow is named, Option B stands and no WYSIWYG editor
dependency is reconsidered.
