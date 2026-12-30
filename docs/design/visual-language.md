---
name: Dynamis Code Apps Template
description: An accessible, task-focused foundation for generated web applications.
colors:
  ink: "#172033"
  muted: "#536174"
  surface: "#fff"
  canvas: "#f3f6fa"
  sidebar-surface: "#edf1f7"
  accent: "#154ea3"
  accent-hover: "#103d80"
  accent-surface: "#e8effa"
  on-accent: "#fff"
  danger: "#a51d2d"
  danger-surface: "#fff0f1"
  warning: "#8a5a00"
  warning-surface: "#fff8db"
  warning-border: "#d6b656"
  success: "#176b3a"
  success-surface: "#edf8f0"
  border: "#ccd3dd"
  border-strong: "#657287"
  border-muted: "#aeb7c5"
  disabled-surface: "#e2e6ec"
  focus-outline: "#fff"
  focus-halo: "#111827"
  dark-ink: "#e6ebf2"
  dark-muted: "#a4afbf"
  dark-surface: "#1a2231"
  dark-canvas: "#111826"
  dark-sidebar-surface: "#151d2a"
  dark-accent: "#8ab4f8"
  dark-accent-hover: "#aecbfa"
  dark-accent-surface: "#1f2d47"
  dark-on-accent: "#0b1220"
  dark-danger: "#ff8a8a"
  dark-danger-surface: "#3a1a1f"
  dark-warning: "#f0c36b"
  dark-warning-surface: "#3a2f10"
  dark-warning-border: "#7a6226"
  dark-success: "#7fd69a"
  dark-success-surface: "#15301f"
  dark-border: "#34405a"
  dark-border-strong: "#7d8aa0"
  dark-border-muted: "#4a5670"
  dark-disabled-surface: "#2a3344"
  dark-focus-outline: "#e6ebf2"
  dark-focus-halo: "#0b1220"
typography:
  body:
    fontFamily: "system-ui, sans-serif"
    fontSize: "100%"
    lineHeight: 1.5
  page-heading:
    fontFamily: "system-ui, sans-serif"
    fontSize: "2rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  section-heading:
    fontFamily: "system-ui, sans-serif"
    fontSize: "1.375rem"
    fontWeight: 700
    lineHeight: 1.3
  navigation-label:
    fontFamily: "system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 800
    letterSpacing: "0.06em"
  supporting-text:
    fontFamily: "system-ui, sans-serif"
    fontSize: "0.875rem"
    color: "{colors.muted}"
rounded:
  control: "0.25rem"
  card: "0.4rem"
spacing:
  half: "0.5rem"
  compact: "0.75rem"
  standard: "1rem"
  section: "1.5rem"
  wide: "2rem"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
    padding: "0.45rem 0.65rem"
  button-link-hover:
    backgroundColor: "{colors.accent-hover}"
    textColor: "{colors.on-accent}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.accent}"
    rounded: "{rounded.control}"
    padding: "0.45rem 0.65rem"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0.45rem 0.65rem"
  card:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.card}"
    padding: "1rem"
---

# Design System: Dynamis Code Apps Template

This document describes the retired Go-rendered interface. The current
TanStack frontend defines its styles in `frontend/src/styles.css`.

## Overview

**Creative North Star: "Clear workspace"**

The system is calm and task-first: cool slate surfaces frame deep blue actions,
while compact controls and clear selected states keep workspace work prominent.
Borders carry structure; cards stay flat, with elevation shadows reserved for
floating menus and toasts. The template stays visually neutral so generated
applications can establish their own identity.

**Key Characteristics:**

- System fonts and a compact, readable text hierarchy.
- Light and dark themes with semantic colors.
- Explicitly bordered controls and cards; elevation shadows on floaters, plus a separate keyboard-focus halo.
- Responsive navigation, ordinary forms, and visible keyboard focus.

The token and asset names below refer to the retired Go interface.

## Colors

The light palette pairs deep blue actions with cool slate text and pale
backgrounds; dark mode reassigns the same semantic roles with darker surfaces
and lighter text and accents.

### Primary

- **Deep blue:** `accent` colors links and primary controls; `accent-hover`
  marks hover, while `accent-surface` identifies selected navigation.
- **On accent:** `on-accent` supplies text for primary controls.

### Feedback

Danger, warning, and success each have a foreground and a pale background;
warning also has a separate border color. These semantic colors identify
feedback, not interchangeable decoration.

**The Semantic-State Rule.** Pair state color with text or a distinct border;
never use color alone to convey error, warning, success, or selection.

### Neutral

`ink` and `muted` distinguish primary and supporting text. `canvas` surrounds
the `surface`; `sidebar-surface` separates navigation from workspace content.
Borders distinguish cards, form controls, and disabled controls. The frontmatter
records each role's light and dark values. Shadow color also changes with the theme.

The account preference selects light, dark, or system appearance. System
appearance follows `prefers-color-scheme`; see [Theme](../contracts/web.md#theme).

## Typography

The base uses the system UI font stack at the browser's default size with a
`1.5` line height. Labels and controls use bold weight. Navigation group labels
use uppercase text, a `0.75rem` size, `800` weight, and `0.06em` letter
spacing. Workspace switcher metadata uses muted supporting text at `0.875rem`.
Page headings use a fixed scale: `2rem` / `1.2` for `h1` and `1.375rem` / `1.3`
for visible `h2` headings.

## Layout

The top bar and authenticated workspace shell align to an `80rem` maximum.
The desktop shell pairs a `15rem` sidebar with flexible content. Main content
is capped at `64rem`; narrow pages such as sign-in use `32rem`. Main horizontal
padding uses `clamp(1rem, 3vw, 2rem)`.

At `38rem` and below, rows and actions stack, and list screens switch from
tables to cards. On wider screens, list results scroll within the available
viewport while the toolbar and footer remain in place. Other tables can scroll
horizontally. Preserve reflow at a `320px` CSS viewport.

## Elevation & Depth

Cards and controls stay flat, separated by borders and background color.
Workspace and account menus use `0 .5rem 1.5rem var(--shadow)`; toasts use
`0 .25rem 1rem var(--shadow)`. The keyboard-focus halo is a separate
interaction indicator, not surface elevation.

**The Float-Only Elevation Rule.** Reserve elevation shadows for floating menus
and toasts; keep the focus halo for keyboard focus, not surface depth.

## Shapes

Controls and navigation links use compact `0.25rem` corners. Cards and floating
menu panels use `0.4rem` corners. Buttons and fields use `2px` borders; cards
use `1px` borders. Status messages use `1px` semantic borders and matching
backgrounds.

## Components

### Buttons

Primary buttons use the accent; button-styled links darken on hover. Secondary
buttons use the surface and accent. Destructive actions use the danger color.
Buttons have a `2.75rem` minimum height and `.45rem .65rem` padding. Disabled
buttons use muted text, a muted border, and a disabled surface.

### Inputs / Fields

Fields fill their container, use the surface background and strong border, and
share the `2.75rem` minimum height and `.45rem .65rem` padding. Invalid fields
switch to the danger border. Labels are bold and remain visible.

### Cards / Containers

Workspace links use a surface background, `1px` border, `0.4rem` radius, and
`1rem` padding. Item records group edit and share controls in one bordered
surface. Narrow pages use a bordered surface panel.

### Feedback

Errors, warnings, and success messages pair semantic color with text and a
`1px` border and matching background. Toasts use a floating bordered surface
and shadow.

### Navigation

The top bar contains brand, workspace context, and account controls. Workspace
and account menus use native disclosure elements. The sidebar marks the current
link with bold text and the accent surface. Navigation links retain a `2.75rem`
minimum height. At the narrow breakpoint, workspace and settings navigation
use two columns above the content. The workspace switcher panel stays within
the viewport.

### Focus

Keyboard focus uses a `.2rem` outline plus a `.4rem` outer halo. Preserve both
layers in light and dark themes. The stylesheet removes animation and
transitions when reduced motion is requested.

### Browser surfaces

Links use `.15em` underline offset and `.08em` thickness. Text selection,
carets, and scrollbars use semantic theme colors; table numerals are tabular.

## Do's and Don'ts

### Do:

- **Do** use semantic theme colors in both light and dark appearances.
- **Do** preserve visible keyboard focus, persistent labels, and ordinary form
  fallback.
- **Do** check narrow-screen reflow and reduced-motion behavior.

### Don't:

- **Don't** convey error, warning, success, or selection with color alone.
- **Don't** add decorative elevation to static cards or controls.
- **Don't** treat template branding as mandatory for generated applications.

## Application patterns

Living design record · 2026-12-26 · Pilot module **Dinero**

Design feedback applies across the application. For each decision, record the
user need, the reusable pattern, and the cases where it changes. A pilot
validates a direction. Track implementation and validation separately.
Follow the [UX standard](interaction.md#design-for-the-task) and [accessibility requirements](accessibility.md).

## Selected patterns

### Money navigation

Show Overview, Pending and Transactions as stable destinations when permitted.
Keep Reports on Overview. Place actions beside the relevant balance, document
or period. A directory can retain its URL and search entry without appearing
in navigation. Keep a visible entry for people with partial access. Reserve
the Record dialog for starting work. Never move the route inventory into it.

For Money, use `moneyLinks` for navigation, search and contextual destinations.
Keep settlement choices separate from new movements. Check both owner and
restricted access with the [populated fixture](../development/development.md).

### Reading records — D, combining B and C

People need to connect a name with the right value, even when two values
match. Give each record one uninterrupted horizontal band. Alternate subtle
backgrounds across adjacent rows within each list. Keep focus, selection and
hover distinguishable from the bands.

Put the identifying name first, with date and context directly below it.
Align the comparable value at the end. Use tabular numerals and keep the
sign, currency and amount together. Preserve context when names wrap.
Never rely on color alone for direction or status.

In Dinero, show Ingresos and Gastos side by side with separate subtotals.
At narrow widths, switch between the flows with labeled controls. Preserve
the selected flow and its information. Keep currencies separate. Only show
totals for complete authorized data.

### Navigation by task

Keep one global sidebar. Use [interaction rules](interaction.md) for
each outcome. Prefer panels for contextual tasks and guided steps for
dependent decisions. Keep frequent actions close to their object.

The user must be able to identify the current module and activity after
navigation, scrolling, reloading, or using Back. Secondary destinations
must remain discoverable by name, including on touch screens.

### Navigation patterns

Apply the [navigation contract](interaction.md#navigation-contract-for-fixes-and-new-features)
to existing journeys and new work. Choose the pattern by how people switch tasks.

- **Frequent switches.** Keep peers visible together, like List, Board and
  Actions in Engagements. Preserve compatible filters when the view changes.
- **Many destinations.** Group occasional tasks by purpose. Show the active
  destination on the closed control, as Money does for secondary views.
- **Long labels.** When peer links stop fitting, use a grouped disclosure
  with full labels, as in Settings and Account. Check the longest translation
  before choosing the width at which the layout changes.
- **Known destinations.** Include permitted views and settings in search.
  Check that a first-time user can also reach them without knowing their names.

## Still being evaluated

- Keep location visible without adding a permanent row of tabs. When a
  destination moves into a menu, keep its name visible after selection.
- IBM Plex Sans, custom module icons and gold accents are visual trials.
  Keep familiar action icons recognizable and pair unfamiliar icons with text.
- Aim to reach frequent actions within two clicks from their module and
  occasional actions within three. Count discovery separately from entering
  data and confirming consequential actions.

## Applying the language beyond Dinero

Use the [screen inventory and task proposals in Spanish](design-map.es.md)
to review specific routes and the pilot scenarios before rollout.

Share visual cues and interaction rules across modules. Choose each layout
from the user's task, the fields they compare and the action they take next.
Before choosing a layout, name the cost of a wrong choice (a missed time
conflict, an overlooked price, or an incomplete export). Test with realistic
data, then compare how readily a first-time user finds the action.

### Visible actions and scope

Keep important actions beside the information they affect, with a verb and
an explicit object. Preserve the label on mobile. An icon, hover state or
overflow menu alone is insufficient for a frequent action.

The Dinero pilot places **Exportar a Excel** beside the summary, with the
period and included records visible before download. The prototype uses a
fixed sample workbook. A live export must honor permissions, filters, date
range and currencies, cover all matching pages, and distinguish unavailable
data from zero. Retain existing CSV reports. Never label a CSV as XLSX.

### Local rollout · 2026-12-26

The live workspace uses the shared shell, typography, lighter panels and
alternating rows. Money uses one sidebar entry and a sticky activity bar.
The overview previews five recent entries per flow. Its Excel download
includes all authorized transaction pages up to 10,000 rows. Larger exports
stop with an explanation. Voids appear in the detail sheet and are excluded
from totals. Balances appear when the financial position is available.

Clients, engagements, catalog and scheduling put creation beside the title.
Scheduling keeps the current time zone visible while editing stays collapsed.
Settings search matches authorized destinations even without accents.
The screen inventory remains a review checklist. Individual route proposals
and usability with nontechnical participants still need validation.

See the [route and scenario QA report](design-qa.es.md) for evidence and open checks. Preserve the active task and return path when changing views. Preserve query state on return. Use compact mobile rows with access to the full table, searchable catalog variants, explicit file names and a permission group jump control in long role forms.

### Layout hypotheses by task

| Surface | What the user needs to identify | Adaptation to test |
| --- | --- | --- |
| Clientes | Whose record am I opening? | Name first, contact below, next action or status at the end. |
| Archivos | Which version belongs to this file? | Filename, then author and date, with version aligned at the end. |
| Dinero | What came in and went out? | Compare signed flows and totals. Show Exportar a Excel directly on the summary. |
| Catálogo | Which offering fits and what does it cost? | Search by name or code. Compare price and availability in rows. Test a gallery when appearance drives selection. Keep Añadir producto or Añadir servicio visible as appropriate. |
| Programación de tareas | Who owns the next deadline? | Sort by due date and owner. Offer a board for status changes and a visible Nueva tarea action. |
| Programación de contenidos | What publishes when and where? | Show channel, publication state and time in a calendar. Offer a chronological agenda on mobile and Programar contenido by the date controls. |
| Programación de citas | Which slots are free? | Compare availability by time and resource, expose conflicts and allow booking from an open slot. |
| Configuración | Where do I change this? | Task labels and short descriptions with direct links to the controls. |
| Forms and dialogs | What must I provide now? | Keep required fields visible. Reveal optional detail in context and retain drafts. |
| Reports | Which figures can I compare? | Align columns, keep units and periods visible, retain sorting, filtering and export. |

Use separate flows only when users actually compare distinct groups. Prefer
spacing, typography and subtle dividers over nested cards. Reserve prominent
surfaces for a meaningful boundary such as a confirmation or an overlay.

## Review loop

1. Inventory destinations, permissions, actions and data before changing a surface.
2. Describe the user's question in everyday language. Compare isolated
   prototypes with identical data and change one decision at a time.
3. Test desktop, narrow screens, keyboard, touch, zoom, long labels, repeated
   values, empty data, loading, errors and restricted access. Check that
   fixed controls leave useful working space and do not obscure focus.
4. Revisit the 20 pilot scenarios across balances, recording, lookup,
   obligations, setup, access and mobile use. Record first click, wrong turns,
   task completion and lost information. A width check alone measures layout.
5. Record the user's selection, date, affected components, exceptions and
   evidence here. Keep proposals separate until selected. Roll out in stages
   and compare capability coverage before and after each stage.

## 2026-12-27 · Recording money

Keep Overview, Pending and Transactions as the three destinations. Record
opens a task chooser. Separate existing balances from new transactions so a
customer receipt starts with the outstanding document. Keep occasional setup
and planning actions in expandable groups. Use the same permitted destinations
for search and the dialog. Selecting a shortcut never posts a payment.

On narrow screens use the shared dialog sheet. Keep each action reachable
by keyboard and give adjacent links independent tap targets.

## Selection and filters in record lists

Keep selection within the current workspace and list query. Changing page,
sort or applied filters clears the selection. Opening detail alone should
preserve it. Files may restore visible selections on an explicit history
return for the same user and workspace. Keep eligibility and confirmation
rules in the owning module.

Anchor filters, column choices and saved views on the side with more vertical
space and scroll long panels internally. Keep the mobile filter sheet.
Check the last action at short
viewport heights and verify Escape restores focus to the filter trigger.
