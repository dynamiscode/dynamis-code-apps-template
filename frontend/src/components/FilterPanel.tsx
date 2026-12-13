import { useEffect, useRef, useState, type ReactNode } from 'react'
import { badgeVariants } from './ui/badge'
import { buttonVariants } from './ui/button'

type FilterPanelProps = {
  count: number
  labels: { filters: string }
  children: ReactNode
  className?: string
}

export function FilterPanel({ count, labels, children, className }: FilterPanelProps) {
  const detailsRef = useRef<HTMLDetailsElement>(null)
  const summaryRef = useRef<HTMLElement>(null)
  const [draftVersion, setDraftVersion] = useState(0)

  useEffect(() => {
    if (typeof document === 'undefined') return
    const onKeyDown = (event: KeyboardEvent) => {
      const details = detailsRef.current
      if (event.key === 'Escape' && details?.open) {
        details.open = false
        summaryRef.current?.focus()
      }
    }
    const onPointerDown = (event: PointerEvent) => {
      const details = detailsRef.current
      if (details?.open && event.target instanceof Node && !details.contains(event.target)) {
        details.open = false
      }
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerdown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerdown', onPointerDown)
    }
  }, [])

  return (
    <details
      ref={detailsRef}
      onToggle={(event) => {
        if (!event.currentTarget.open) setDraftVersion((version) => version + 1)
      }}
      className={`relative self-end${className ? ` ${className}` : ''}`}
    >
      <summary
        ref={summaryRef}
        className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full cursor-pointer list-none sm:w-auto [&::-webkit-details-marker]:hidden' })}
      >
        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4">
          <path d="M3 5h18l-7 8v5l-4 2v-7L3 5z" />
        </svg>
        {labels.filters}
        {count > 0 ? <span className={badgeVariants({ variant: 'outline' })}>{count}</span> : null}
      </summary>
      <div key={draftVersion} className="filter-panel-enter fixed inset-x-3 bottom-3 z-50 max-h-[70vh] overflow-auto rounded-lg border border-input bg-background shadow-lg sm:absolute sm:inset-x-auto sm:bottom-auto sm:right-0 sm:top-full sm:z-50 sm:mt-2 sm:w-[28rem]">
        {children}
      </div>
    </details>
  )
}
