import {
  Collapsible as CollapsiblePrimitive,
  CollapsiblePanel,
  CollapsibleTrigger,
} from '@ui-sdk/react/collapsible'
import { ChevronDown } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

type CollapsibleProps = Omit<
  Parameters<typeof CollapsiblePrimitive>[0],
  'className' | 'children'
> & {
  className?: string
  trigger: ReactNode
  triggerClassName?: string
  panelClassName?: string
  children: ReactNode
}

function Collapsible({
  className,
  trigger,
  triggerClassName,
  panelClassName,
  children,
  ...props
}: CollapsibleProps) {
  return (
    <CollapsiblePrimitive className={className} {...props}>
      <CollapsibleTrigger
        className={cn(
          `group flex min-h-11 w-full items-center justify-between gap-2 rounded-md px-3 py-2 text-left font-medium hover:bg-accent focus-visible:outline-none aria-disabled:cursor-not-allowed aria-disabled:opacity-50 ${focusRingClass}`,
          triggerClassName,
        )}
      >
        <span className="flex min-w-0 items-center gap-2">{trigger}</span>
        <ChevronDown
          aria-hidden="true"
          className="size-4 shrink-0 transition-transform group-data-open:rotate-180"
        />
      </CollapsibleTrigger>
      <CollapsiblePanel className={panelClassName}>
        {children}
      </CollapsiblePanel>
    </CollapsiblePrimitive>
  )
}

export { Collapsible }
export type { CollapsibleProps }
