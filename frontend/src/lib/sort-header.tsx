import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-react'
import type { ReactNode } from 'react'

// Sortable table header cell. Callers own the toggle href (built via
// buildHref with their per-route serializer); this renders the `<th>` with
// aria-sort and, for sortable columns, the sort link with its 12px lucide
// sort glyph (T6/§2.11): ArrowUp/ArrowDown when active,
// muted ChevronsUpDown when inactive.
// `sortable={false}` renders plain children with no aria-sort (files: the
// id/mime columns). Catalog passes showIndicator={false} (no glyph at all)
// while keeping aria-sort, matching its original markup byte-for-byte.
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
  const SortGlyphIcon =
    !sortable || !showIndicator ? null : active ? (descending ? ArrowDown : ArrowUp) : ChevronsUpDown
  return (
    <th aria-sort={sortable && active ? (descending ? 'descending' : 'ascending') : undefined}>
      {href !== undefined ? (
        <a href={href} aria-label={ariaLabel} className={linkClassName}>
          <span className="inline-flex items-center gap-1">
            {children}
            {SortGlyphIcon ? (
              <SortGlyphIcon
                size={12}
                aria-hidden="true"
                className={active ? undefined : 'text-muted-foreground'}
              />
            ) : null}
          </span>
        </a>
      ) : (
        children
      )}
    </th>
  )
}
