import { useListPanel } from './use-list-panel'
import { useEffect, useState, type ReactNode } from 'react'
import { ListFilter } from 'lucide-react'
import { badgeVariants } from './ui/badge'
import { buttonVariants } from './ui/button'
import { Collapsible } from './ui/collapsible'

type FilterLink = string | ((props: { className: string; 'aria-label'?: string; children: ReactNode }) => ReactNode)

function filterLink(target: FilterLink, className: string, children: ReactNode, label?: string) {
  const props = { 'aria-label': label, className, children }
  return typeof target === 'string' ? <a href={target} {...props} /> : target(props)
}

export function AppliedFilterSummary({ items, labels, clearHref, matchLabel }: {
  items: readonly { field: string; operator: string; value: string; href: FilterLink }[]
  labels: { filters: string; removeFilter: string; clearFilters: string }
  clearHref: FilterLink
  matchLabel?: string
}) {
  if (!items.length) return null
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      {matchLabel ? <span>{matchLabel}</span> : null}
      <ul className="flex max-w-full flex-wrap gap-2" aria-label={labels.filters}>
        {items.map(({ field, operator, value, href }, index) => (
          <li key={index} className={badgeVariants({ variant: 'outline', className: 'max-w-full pl-3 pr-0' })}>
            <span className="min-w-0 wrap-anywhere">
              <strong>{field}</strong> <span className="text-muted-foreground">{operator}</span> <strong>{value}</strong>
            </span>
            {filterLink(href, 'grid size-11 shrink-0 place-items-center rounded-full text-lg hover:bg-muted', '×',
              `${labels.removeFilter}: ${field} ${operator} ${value}`.trim())}
          </li>
        ))}
      </ul>
      {filterLink(clearHref, 'min-h-11 content-center text-primary underline underline-offset-4', labels.clearFilters)}
    </div>
  )
}

type FilterPanelProps = {
  count: number
  labels: { filters: string }
  children: ReactNode
  className?: string
  open?: boolean
  onOpenChange?: (open: boolean) => void
}

export function FilterPanel({ count, labels, children, className, open: controlledOpen, onOpenChange }: FilterPanelProps) {
  const [internalOpen, setInternalOpen] = useState(false)
  const open = controlledOpen ?? internalOpen
  const setOpen = onOpenChange ?? setInternalOpen
  const rootRef = useListPanel(open)

  // SDK Collapsible has no Esc/outside dismissal (disclosure, not a menu);
  // keep those two listeners here, driving the controlled open state.
  // Focus restore on close-from-inside is the SDK's; Esc restores explicitly.
  useEffect(() => {
    if (!open || typeof document === 'undefined') return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
        rootRef.current?.querySelector<HTMLElement>('[data-slot="collapsible-trigger"]')?.focus()
      }
    }
    const onPointerDown = (event: PointerEvent) => {
      const root = rootRef.current
      if (!(event.target instanceof Node) || !root || root.contains(event.target)) return
      const ownedPopup = Array.from(root.querySelectorAll('[aria-controls]')).some((control) =>
        (control.getAttribute('aria-controls') ?? '').split(/\s+/).some((id) =>
          id && document.getElementById(id)?.contains(event.target as Node)))
      if (!ownedPopup) setOpen(false)
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerdown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerdown', onPointerDown)
    }
  }, [open, setOpen])

  return (
    <div ref={rootRef} className={`relative w-fit max-w-full${className ? ` ${className}` : ''}`}>
      <Collapsible
        open={open}
        onOpenChange={setOpen}
        trigger={(
          <>
            <ListFilter aria-hidden="true" className="h-4 w-4" />
            {labels.filters}
            {count > 0 ? <span className={badgeVariants({ variant: 'outline' })}>{count}</span> : null}
          </>
        )}
        // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
        triggerClassName={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full cursor-pointer sm:w-auto [&>svg:last-child]:hidden' })}
        panelClassName="list-popover filter-panel-enter fixed inset-x-3 bottom-3 z-50 max-h-(--max-height-filter) overflow-auto rounded-xl border border-input bg-background shadow-pop sm:absolute sm:inset-x-auto sm:left-0 sm:z-50 sm:w-(--width-filter-panel)"
      >
        <h2 className="px-4 pt-4 text-lg font-semibold">{labels.filters}</h2>
        {children}
      </Collapsible>
    </div>
  )
}
