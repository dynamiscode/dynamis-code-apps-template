import { useSyncExternalStore } from 'react'

// Density (X1/§2.16): client-only pref in localStorage ('dyco-density'),
// never sent to the server. Cell padding reads --row-pad (default 0.75rem
// = comfortable, the old p-3); the density class sets the var on the
// table element so it overrides the base padding with no specificity
// fight. SSR/no-JS always render comfortable; the hook swaps to compact
// after hydration when the stored pref says so.
export const DENSITY_STORAGE_KEY = 'dyco-density'
export const DENSITY_CHANGE_EVENT = 'dyco-density-change'
export type TableDensity = 'comfortable' | 'compact'
export const densityComfortableClass = '[--row-pad:0.75rem]'
export const densityCompactClass = '[--row-pad:0.5rem]'
export function tableDensityClass(density: TableDensity): string {
  return density === 'compact' ? densityCompactClass : densityComfortableClass
}
export function readStoredTableDensity(): TableDensity {
  try {
    return window.localStorage.getItem(DENSITY_STORAGE_KEY) === 'compact' ? 'compact' : 'comfortable'
  } catch {
    return 'comfortable'
  }
}
export function storeTableDensity(density: TableDensity): void {
  try {
    window.localStorage.setItem(DENSITY_STORAGE_KEY, density)
  } catch {
    // Storage unavailable (private mode): pref just does not persist.
  }
  window.dispatchEvent(new Event(DENSITY_CHANGE_EVENT))
}
function subscribeTableDensity(onChange: () => void): () => void {
  window.addEventListener(DENSITY_CHANGE_EVENT, onChange)
  window.addEventListener('storage', onChange)
  return () => {
    window.removeEventListener(DENSITY_CHANGE_EVENT, onChange)
    window.removeEventListener('storage', onChange)
  }
}
export function useTableDensity(): TableDensity {
  return useSyncExternalStore(
    subscribeTableDensity,
    readStoredTableDensity,
    () => 'comfortable' as TableDensity,
  )
}

// Sticky thead (T6/§2.11): header cells pin under the 56px topbar
// (--topbar-h token, §2.17) while the page scrolls. bg needed so rows
// passing underneath stay hidden; z-10 sits above body rows.
export const stickyTableHeadClass =
  '[&_thead_th]:sticky [&_thead_th]:top-(--topbar-h) [&_thead_th]:z-10 [&_thead_th]:bg-background'
export const tableClassName =
  `w-full text-left text-sm tabular-nums [&_th]:p-[var(--row-pad,0.75rem)] [&_td]:p-[var(--row-pad,0.75rem)] [&_thead_th]:text-xs [&_thead_th]:font-semibold [&_thead_th]:uppercase [&_thead_th]:tracking-wide [&_thead_th]:text-muted-foreground [&_tbody_tr]:transition-colors [&_tbody_tr:hover]:bg-accent/50 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass}`
export const tableScrollWrapperClass = 'max-w-full overflow-x-auto'
// Bulk-selection bar (T6/§2.11): floating bottom-center pill, shown only
// while selection > 0 (callers condition render). Border carries the edge
// in dark mode where shadow-pop is invisible (§2.4).
export const bulkBarPillClass =
  'fixed bottom-4 left-1/2 z-30 flex w-[calc(100%-2rem)] max-w-3xl -translate-x-1/2 flex-wrap items-end gap-3 rounded-full border border-border bg-surface-raised px-5 py-3 shadow-pop'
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
export const toolbarRowClass = 'flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center'
export const formFieldClass = 'flex flex-col gap-1.5 [&_.field-hint]:-mt-0.5'
// Field anatomy (§2.10): label 14 semibold above the control; hint and
// error sit 4px below it (field-hint marker pulls the 6px gap to 4px).
export const formLabelClass = 'text-sm font-semibold'
export const formHintClass = 'field-hint text-xs text-muted-foreground'
export const formErrorClass = 'field-hint text-xs text-destructive'
