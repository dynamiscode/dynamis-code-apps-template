import * as React from 'react'
import { X } from 'lucide-react'
import {
  Drawer as DrawerPrimitive,
  DrawerBackdrop,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
  DrawerTrigger,
} from '@ui-sdk/react/drawer'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// SDK drawer wrapper (SDK-025): @ui-sdk/react/drawer owns the focus trap,
// Esc/outside-press/swipe dismissal and focus restore; the sheet is
// positioned by the SDK viewport, so the content only carries size,
// surface and corners per `data-side` (docs: leave positioning to the
// drawer). Root options (open/onOpenChange, side, snapPoints, modal,
// controller, dismissible, …) pass through untouched. Not exposed yet —
// add when a caller needs them: DrawerHandle (snap-point stepping),
// DrawerOutlet (page-behind keyframes), DrawerShortcut.
export type DrawerProps = Omit<
  Parameters<typeof DrawerPrimitive>[0],
  'children'
> & {
  /** Trigger label/content; rendered as an outline button that opens the drawer. Omit for controlled open. */
  trigger?: React.ReactNode
  /** Visible heading; rendered as h2. Omit when children own the title. */
  title?: React.ReactNode
  /** Supporting text under the title. */
  description?: React.ReactNode
  /** aria-label for the × button (consumer locale string). Omit to hide × (Esc/backdrop/swipe still close). */
  closeLabel?: string
  /** Sheet classes, merged last over the per-side defaults. */
  contentClassName?: string
  /** Backdrop classes, merged last over `bg-black/40`. */
  backdropClassName?: string
  children: React.ReactNode
}

function Drawer({
  trigger,
  title,
  description,
  closeLabel,
  contentClassName,
  backdropClassName,
  children,
  ...props
}: DrawerProps) {
  return (
    <DrawerPrimitive {...props}>
      {trigger ? (
        <DrawerTrigger className={buttonVariants({ variant: 'outline' })}>
          {trigger}
        </DrawerTrigger>
      ) : null}
      <DrawerBackdrop className={cn('bg-black/40', backdropClassName)} />
      <DrawerContent
        data-slot="drawer-content"
        className={cn(
          'group flex max-h-full flex-col overflow-hidden border border-border bg-surface-raised text-foreground shadow-pop',
          'data-[side=bottom]:max-h-(--max-height-overlay) data-[side=bottom]:w-full data-[side=bottom]:rounded-t-lg',
          'data-[side=top]:max-h-(--max-height-overlay) data-[side=top]:w-full data-[side=top]:rounded-b-lg',
          'data-[side=left]:h-full data-[side=left]:w-64 data-[side=left]:max-w-(--max-width-overlay) data-[side=left]:rounded-r-lg',
          'data-[side=right]:h-full data-[side=right]:w-64 data-[side=right]:max-w-(--max-width-overlay) data-[side=right]:rounded-l-lg',
          contentClassName,
        )}
      >
        <span
          aria-hidden="true"
          className="mx-auto mt-2 h-1 w-9 shrink-0 rounded-full bg-muted-foreground/40 group-data-[side=left]:hidden group-data-[side=right]:hidden"
        />
        {(title || description || closeLabel) && (
          <div className="flex items-start justify-between gap-2 px-6 pt-4">
            <div className="min-w-0">
              {title ? (
                <DrawerTitle className="text-base font-semibold">{title}</DrawerTitle>
              ) : null}
              {description ? (
                <DrawerDescription className="mt-1 text-sm text-muted-foreground">
                  {description}
                </DrawerDescription>
              ) : null}
            </div>
            {closeLabel ? (
              <DrawerClose
                aria-label={closeLabel}
                className={buttonVariants({ variant: 'ghost', size: 'icon' })}
              >
                <X size={16} aria-hidden="true" />
              </DrawerClose>
            ) : null}
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-4">{children}</div>
      </DrawerContent>
    </DrawerPrimitive>
  )
}

export { Drawer }
