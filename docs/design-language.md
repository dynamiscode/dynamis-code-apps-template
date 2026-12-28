# Dynamis Code design language

Living design record · 2026-12-26 · Pilot module **Dinero**

Design feedback applies across the application. For each decision, record the
user need, the reusable pattern, and the cases where it changes. A pilot
validates a direction. Track implementation and validation separately.
Follow the [UX standard](ux.md) and [accessibility requirements](accessibility.md).

## Selected patterns

### Money navigation

Show Overview, Pending and Transactions as stable destinations when permitted.
Keep Reports on Overview. Place actions beside the relevant balance, document
or period. A directory can retain its URL and search entry without appearing
in navigation. Keep a visible entry for people with partial access. Reserve
the Record dialog for starting work. Never move the route inventory into it.

For Money, use `moneyLinks` for navigation, search and contextual destinations.
Keep settlement choices separate from new movements. Check both owner and
restricted access with the [populated fixture](development.md).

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

Keep one global sidebar. Use [interaction rules](interaction-design.md) for
each outcome. Prefer panels for contextual tasks and guided steps for
dependent decisions. Keep frequent actions close to their object.

The user must be able to identify the current module and activity after
navigation, scrolling, reloading, or using Back. Secondary destinations
must remain discoverable by name, including on touch screens.

### Navigation patterns

Apply the [navigation contract](interaction-design.md#navigation-contract-for-fixes-and-new-features)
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
