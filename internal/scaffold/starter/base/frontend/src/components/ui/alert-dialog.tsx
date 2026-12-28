import type { ReactNode } from 'react'
import {
  AlertDialog as AlertDialogPrimitive,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@ui-sdk/react/alert-dialog'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// SDK alert-dialog wrapper: an outside press never closes it (alert
// semantics), Escape closes, and initial focus lands on the first Close
// part (Cancel). Confirm runs via that part's `action`, so a returned
// Promise keeps the dialog open until it settles. Controlled `open` is
// the single source of truth; prop contract mirrors the frontend twin.
// SDK parts stay internal — callers use this API.
export type AlertDialogProps = {
  open: boolean
  title: ReactNode
  description?: ReactNode
  confirmLabel: string
  cancelLabel?: string
  confirmVariant?: 'default' | 'destructive'
  onConfirm: () => void | Promise<void>
  onOpenChange: (open: boolean) => void
  className?: string
  // SDK-069: extra body content (e.g. a required-confirmation Checkbox)
  // rendered between description and the button row. Default: none.
  children?: ReactNode
  // SDK-069: gate the confirm action (e.g. until a confirmation checkbox
  // is checked). Default: enabled, unchanged for existing callers.
  confirmDisabled?: boolean
}

const actionClass = 'h-auto min-h-11 max-w-full whitespace-normal'

export function AlertDialog({
  open, title, description, confirmLabel, cancelLabel = 'Cancel',
  confirmVariant = 'default', onConfirm, onOpenChange, className, children, confirmDisabled,
}: AlertDialogProps) {
  return (
    <AlertDialogPrimitive open={open} onOpenChange={onOpenChange}>
      <AlertDialogBackdrop className="fixed inset-0 z-40 bg-black/45" />
      <AlertDialogContent
        className={cn(
          'composed-dialog__box fixed left-1/2 top-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-md border border-border bg-surface p-6 text-foreground shadow-lg',
          'max-h-dvh overflow-y-auto scroll-p-1 [overflow-wrap:anywhere]',
          className,
        )}
      >
        <AlertDialogTitle className="text-base font-semibold">{title}</AlertDialogTitle>
        {description ? (
          <AlertDialogDescription className="mt-2 text-sm text-muted-foreground">{description}</AlertDialogDescription>
        ) : null}
        {children}
        <div
          className="mt-6 flex flex-wrap justify-end gap-3"
          onFocus={event => event.target.scrollIntoView({ block: 'nearest' })}
        >
          <AlertDialogClose className={cn(buttonVariants({ variant: 'outline' }), actionClass)}>{cancelLabel}</AlertDialogClose>
          <AlertDialogClose value="confirm" action={() => onConfirm()} disabled={confirmDisabled} className={cn(buttonVariants({ variant: confirmVariant }), actionClass)}>
            {confirmLabel}
          </AlertDialogClose>
        </div>
      </AlertDialogContent>
    </AlertDialogPrimitive>
  )
}
