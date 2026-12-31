import { useSyncExternalStore } from 'react'

// Density (X1/§2.16): client-only pref in localStorage ('dyco-density'),
// never sent to the server. Cell padding reads --row-pad (default 0.75rem
// = comfortable, the old p-3); the density class sets the var on the
// table element so it overrides the base padding with no specificity
// fight. SSR always renders comfortable; the hook swaps to compact
// after hydration when the stored pref says so.
export const DENSITY_STORAGE_KEY = 'dyco-density'
export const DENSITY_CHANGE_EVENT = 'dyco-density-change'
export type TableDensity = 'comfortable' | 'compact'
export const densityComfortableClass = '[--row-pad:0.75rem]'
export const densityCompactClass = '[--row-pad:0.5rem]'
let temporaryDensity: TableDensity | null = null
export function tableDensityClass(density: TableDensity): string {
  return density === 'compact' ? densityCompactClass : densityComfortableClass
}
export function readStoredTableDensity(): TableDensity {
  if (temporaryDensity !== null) return temporaryDensity
  try {
    return window.localStorage.getItem(DENSITY_STORAGE_KEY) === 'compact' ? 'compact' : 'comfortable'
  } catch {
    return 'comfortable'
  }
}
export function storeTableDensity(density: TableDensity): void {
  try {
    window.localStorage.setItem(DENSITY_STORAGE_KEY, density)
    temporaryDensity = null
  } catch {
    temporaryDensity = density
  }
  window.dispatchEvent(new Event(DENSITY_CHANGE_EVENT))
}
function subscribeTableDensity(onChange: () => void): () => void {
  const onStorage = (event: StorageEvent) => {
    if (event.key !== null && event.key !== DENSITY_STORAGE_KEY) return
    temporaryDensity = null
    onChange()
  }
  window.addEventListener(DENSITY_CHANGE_EVENT, onChange)
  window.addEventListener('storage', onStorage)
  return () => {
    window.removeEventListener(DENSITY_CHANGE_EVENT, onChange)
    window.removeEventListener('storage', onStorage)
  }
}
export function useTableDensity(): TableDensity {
  return useSyncExternalStore(
    subscribeTableDensity,
    readStoredTableDensity,
    () => 'comfortable' as TableDensity,
  )
}

export const stackedTableClass =
  'wrap-anywhere [&_td]:align-top @max-3xl:block @max-3xl:[&_tbody]:block @max-3xl:[&_tbody_tr]:py-3'
export const stackedLabelClass = 'hidden @max-3xl:inline text-muted-foreground'
export const invitationTableClass =
  `${stackedTableClass} table-fixed [&_tbody_th]:align-top @max-3xl:[&_thead]:sr-only @max-3xl:[&_tbody_tr]:block @max-3xl:[&_tbody_th]:block @max-3xl:[&_td]:block @max-3xl:[&_tbody_:is(td,th)]:p-1!`
export const memberTableClass =
  `${stackedTableClass} @3xl:[&_thead_a]:whitespace-nowrap @max-3xl:[&_thead]:block @max-3xl:[&_thead_tr]:flex @max-3xl:[&_thead_tr]:flex-wrap @max-3xl:[&_thead_th]:p-1! @max-3xl:[&_tbody_tr]:block @max-3xl:[&_td]:block @max-3xl:[&_td]:py-1!`

// The horizontal scroll container is the sticky containing block.
export const stickyTableHeadClass =
  '[&_thead_th]:sticky [&_thead_th]:top-0 [&_thead_th]:z-10 [&_thead_th]:bg-muted'
export const tableClassName =
  `w-full text-left text-sm tabular-nums [&_th]:px-4 [&_th]:py-3 [&_td]:px-4 [&_td]:py-[var(--row-pad,0.75rem)] [&_td]:[overflow-wrap:anywhere] [&_thead_th]:font-semibold [&_thead_th]:text-muted-foreground [&_tbody_tr]:transition-colors [&_tbody_tr:hover]:bg-accent/50 [&_tbody_tr:focus-within]:bg-accent/50 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass}`
export const tableScrollWrapperClass = 'max-w-full overflow-x-auto'
// Bulk-selection bar is in flow so it cannot cover pagination or table controls.
export const bulkBarPillClass =
  'flex w-full flex-wrap items-end gap-3 rounded-lg border border-border bg-surface-raised px-5 py-3 shadow-pop'
// Skeleton table rows (T6/§2.14): row = pulsing surface-muted strip,
// cell = a bar inside a <td>. Consumers optional until a list page
// renders pending rows inside its table.
export const tableSkeletonRowClass = 'animate-pulse bg-muted/60'
export const tableSkeletonCellClass = 'block h-4 rounded-md bg-muted'
export const headingPageClass = 'text-[1.75rem] leading-tight font-semibold tracking-tight'
export const headingSectionClass = 'text-base font-semibold tracking-tight'
export const eyebrowClass = 'text-xs font-semibold tracking-wide uppercase text-muted-foreground'
export const textLinkClass = 'cursor-pointer underline'
export const MUTED_TEXT = 'text-sm text-muted-foreground'
// Shared nav rhythm (sidebar, settings/account subnavs, menus): list items
// get space-y-1 air; sections sit mt-5 apart (first none) with a divider;
// menu links are real min-h-11 targets, not bare text lines.
export const navListClass = 'space-y-1'
export const navSectionClass = 'mt-5 first:mt-0'
export const navHeadingClass = 'mb-1 px-3 text-xs font-extrabold uppercase tracking-[0.06em] text-muted-foreground'
export const navDividerClass = 'border-t border-border pt-4 first:border-t-0 first:pt-0'
export const navMenuLinkClass =
  'flex min-h-11 items-center rounded-md px-3 hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'
// Layout rhythm (§2.3/§2.10): page sections stack 24px apart, the list
// toolbar row wraps below sm, and a form field keeps a 6px label-to-control
// gap (hint/error spans, marked .field-hint, sit 4px below the control).
export const pageStackClass = 'flex flex-col gap-6'
export const toolbarRowClass = 'flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end'
export const toolbarSearchClass =
  'flex w-full min-w-0 items-end gap-2 sm:w-auto [&>div:first-child]:min-w-0 [&>div:first-child]:flex-1'
export const formFieldClass = 'flex flex-col gap-1.5 [&_.field-hint]:-mt-0.5'
// Field anatomy (§2.10): label 14 semibold above the control; hint and
// error sit 4px below it (field-hint marker pulls the 6px gap to 4px).
export const formLabelClass = 'text-sm font-semibold'
export const formHintClass = 'field-hint text-xs text-muted-foreground'
export const formErrorClass = 'field-hint text-xs text-destructive'
