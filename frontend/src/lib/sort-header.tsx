import type { ReactNode } from 'react'

// Sortable table header cell. Callers own the toggle href (built via
// buildHref with their per-route serializer); this renders the `<th>` with
// aria-sort and, for sortable columns, the sort link with its ↑/↓ indicator.
// `sortable={false}` renders plain children with no aria-sort (files: the
// id/mime columns). Catalog passes showIndicator={false} (its links carry no
// arrow) while keeping aria-sort, matching its original markup byte-for-byte.
export function SortHeaderCell({
  active,
  descending = false,
  sortable = true,
  showIndicator = true,
  href,
  ariaLabel,
  linkClassName,
  children,
}: {
  active?: boolean
  descending?: boolean
  sortable?: boolean
  showIndicator?: boolean
  href?: string
  ariaLabel?: string
  linkClassName?: string
  children: ReactNode
}) {
  const indicator = active && showIndicator ? (descending ? ' ↓' : ' ↑') : ''
  return (
    <th aria-sort={sortable && active ? (descending ? 'descending' : 'ascending') : undefined}>
      {href !== undefined ? (
        <a href={href} aria-label={ariaLabel} className={linkClassName}>
          {children}
          {indicator}
        </a>
      ) : (
        children
      )}
    </th>
  )
}
