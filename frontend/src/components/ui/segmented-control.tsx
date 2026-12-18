import type { ReactNode } from 'react'
import {
  SegmentedControl as SegmentedControlPrimitive,
  SegmentedControlIndicator,
  SegmentedControlItem as SegmentedControlItemPrimitive,
} from '@ui-sdk/react/segmented-control'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

// children narrowed to ReactNode: the primitive's render-state function form
// is not supported through this wrapper (indicator renders alongside them).
type SegmentedControlProps = Omit<Parameters<typeof SegmentedControlPrimitive>[0], 'className' | 'children'> & { className?: string; children?: ReactNode }
type SegmentedControlItemProps = Omit<Parameters<typeof SegmentedControlItemPrimitive>[0], 'className'> & { className?: string }

function SegmentedControl({ className, children, ...props }: SegmentedControlProps) {
  return (
    <SegmentedControlPrimitive data-slot="segmented-control" {...props} className={cn(`relative inline-flex max-w-full isolate flex-row gap-1 rounded-lg border border-border-strong bg-surface p-1 data-[orientation=vertical]:flex-col data-[orientation=vertical]:items-stretch`, className)}>
      <SegmentedControlIndicator className="pointer-events-none absolute -z-10 top-(--segmented-control-indicator-top) left-(--segmented-control-indicator-left) h-(--segmented-control-indicator-height) w-(--segmented-control-indicator-width) rounded-md bg-muted opacity-0 transition-indicator duration-200 data-[activation-direction=none]:transition-none data-visible:opacity-100" />
      {children}
    </SegmentedControlPrimitive>
  )
}

function SegmentedControlItem({ className, ...props }: SegmentedControlItemProps) {
  return <SegmentedControlItemPrimitive data-slot="segmented-control-item" {...props} className={cn(`inline-flex min-h-11 items-center justify-center gap-2 rounded-md px-3 py-2 text-left text-sm font-medium transition-colors ${focusRingClass} disabled:cursor-not-allowed disabled:opacity-50 data-[checked]:font-bold`, className)} />
}

export { SegmentedControl, SegmentedControlItem }
