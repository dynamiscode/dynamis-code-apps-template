import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ListFilter } from 'lucide-react'
import { badgeVariants } from './ui/badge'
import { buttonVariants } from './ui/button'
import { Collapsible } from './ui/collapsible'

type FilterPanelProps = {
  count: number
  labels: { filters: string }
  children: ReactNode
  className?: string
}

export function FilterPanel({ count, labels, children, className }: FilterPanelProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)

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
      if (event.target instanceof Node && rootRef.current && !rootRef.current.contains(event.target)) {
        setOpen(false)
      }
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerdown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerdown', onPointerDown)
    }
  }, [open])

  return (
    <div ref={rootRef} className={`relative self-end${className ? ` ${className}` : ''}`}>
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
        panelClassName="filter-panel-enter fixed inset-x-3 bottom-3 z-50 max-h-[70vh] overflow-auto rounded-lg border border-input bg-background shadow-lg sm:absolute sm:inset-x-auto sm:bottom-auto sm:right-0 sm:top-full sm:z-50 sm:mt-2 sm:w-[28rem]"
      >
        {children}
      </Collapsible>
    </div>
  )
}
