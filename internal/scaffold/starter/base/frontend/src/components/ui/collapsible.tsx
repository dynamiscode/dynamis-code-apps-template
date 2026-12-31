import {
  Collapsible as CollapsiblePrimitive,
  CollapsiblePanel,
  CollapsibleTrigger,
} from '@ui-sdk/react/collapsible'
import type { ReactNode } from 'react'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/collapsible.tsx with starter tokens: no
// class-names.ts in starter (focusRingClass inlined as the outline trio,
// replacing the frontend outline-none + ring pair), rounded-sm trigger,
// chevron as inline SVG (starter has no lucide dep).
type CollapsibleProps = Omit<
  Parameters<typeof CollapsiblePrimitive>[0],
  'className' | 'children'
> & {
  className?: string
  trigger: ReactNode
  triggerClassName?: string
  panelClassName?: string
  keepMounted?: boolean
  children: ReactNode
}

function Collapsible({
  className,
  trigger,
  triggerClassName,
  panelClassName,
  keepMounted,
  children,
  ...props
}: CollapsibleProps) {
  return (
    <CollapsiblePrimitive className={className} {...props}>
      <CollapsibleTrigger
        className={cn(
          `group flex min-h-11 w-full items-center justify-between gap-2 rounded-sm px-3 py-2 text-left font-medium hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-disabled:cursor-not-allowed aria-disabled:opacity-50`,
          triggerClassName,
        )}
      >
        <span className="flex min-w-0 items-center gap-2">{trigger}</span>
        <svg
          aria-hidden="true"
          className="size-4 shrink-0 transition-transform group-data-open:rotate-180"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="m6 9 6 6 6-6" />
        </svg>
      </CollapsibleTrigger>
      <CollapsiblePanel className={panelClassName} keepMounted={keepMounted}>
        {children}
      </CollapsiblePanel>
    </CollapsiblePrimitive>
  )
}

export { Collapsible }
export type { CollapsibleProps }
