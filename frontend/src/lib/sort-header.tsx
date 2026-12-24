import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-react'
import type { ReactNode } from 'react'
import { tableCellHitClass } from './table-classes'

// Sortable table header cell. Callers own the toggle href (built via
// buildHref with their per-route serializer); this renders the `<th>` with
// aria-sort and, for sortable columns, the sort link with its 12px lucide
// sort glyph (T6/§2.11): ArrowUp/ArrowDown when active,
// muted ChevronsUpDown when inactive.
// `sortable={false}` renders plain children with no aria-sort.
export function SortHeaderCell({
  active,
  descending = false,
  sortable = true,
  href,
  ariaLabel,
  className,
  linkClassName,
  children,
}: {
  active?: boolean
  descending?: boolean
  sortable?: boolean
  href?: string
  ariaLabel?: string
  className?: string
  linkClassName?: string
  children: ReactNode
}) {
  const SortGlyphIcon =
    !sortable ? null : active ? (descending ? ArrowDown : ArrowUp) : ChevronsUpDown
  return (
    <th scope="col" className={`relative${className ? ` ${className}` : ''}`} aria-sort={sortable && active ? (descending ? 'descending' : 'ascending') : undefined}>
      {href !== undefined ? (
        <a href={href} aria-label={ariaLabel} className={`inline-flex min-h-8 items-center rounded-sm hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${tableCellHitClass} ${active ? 'text-foreground' : ''} ${linkClassName ?? ''}`}>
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
