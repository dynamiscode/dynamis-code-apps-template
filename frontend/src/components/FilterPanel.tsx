import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { ListFilter } from 'lucide-react'
import { badgeVariants } from './ui/badge'
import { buttonVariants } from './ui/button'
import { Collapsible } from './ui/collapsible'

type FilterPanelProps = {
  count: number
  labels: { filters: string }
  children: ReactNode
  className?: string
  open?: boolean
  onOpenChange?: (open: boolean) => void
}

export function FilterPanel({ count, labels, children, className, open: controlledOpen, onOpenChange }: FilterPanelProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [internalOpen, setInternalOpen] = useState(false)
  const [placement, setPlacement] = useState({ offset: 0, above: false })
  const open = controlledOpen ?? internalOpen
  const setOpen = onOpenChange ?? setInternalOpen

  useEffect(() => {
    if (!open) return
    const position = () => {
      const rect = rootRef.current?.getBoundingClientRect()
      if (!rect) return
      const width = Math.min(672, window.innerWidth - 32)
      const left = Math.max(16, Math.min(rect.left, window.innerWidth - width - 16))
      setPlacement({ offset: left - rect.left, above: window.innerHeight - rect.bottom < 250 && rect.top > 250 })
    }
    position()
    window.addEventListener('resize', position)
    window.addEventListener('scroll', position, true)
    return () => {
      window.removeEventListener('resize', position)
      window.removeEventListener('scroll', position, true)
    }
  }, [open])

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
    <div ref={rootRef} className={`relative w-fit max-w-full${className ? ` ${className}` : ''}`} style={{ '--filter-offset': `${placement.offset}px` } as CSSProperties}>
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
        panelClassName={`filter-panel-enter fixed inset-x-3 bottom-3 z-50 max-h-(--max-height-filter) overflow-auto rounded-xl border border-input bg-background shadow-pop sm:absolute sm:inset-x-auto sm:left-0 sm:z-50 sm:w-(--width-filter-panel) sm:translate-x-(--filter-offset) ${placement.above ? 'sm:bottom-full sm:mb-2' : 'sm:bottom-auto sm:top-full sm:mt-2'}`}
      >
        <h2 className="px-4 pt-4 text-lg font-semibold">{labels.filters}</h2>
        {children}
      </Collapsible>
    </div>
  )
}
