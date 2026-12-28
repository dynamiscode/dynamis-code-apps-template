import * as React from 'react'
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
// the single source of truth; prop contract mirrors the starter twin's
// ConfirmationDialog. SDK parts stay internal — callers use this API.
export type AlertDialogProps = {
  open: boolean
  title: React.ReactNode
  description?: React.ReactNode
  confirmLabel: string
  cancelLabel?: string
  confirmVariant?: 'default' | 'destructive'
  onConfirm: () => void | Promise<void>
  onOpenChange: (open: boolean) => void
  className?: string
  // SDK-069: extra body content (e.g. a required-confirmation Checkbox)
  // rendered between description and the button row. Default: none.
  children?: React.ReactNode
  // SDK-069: gate the confirm action (e.g. until a confirmation checkbox
  // is checked). Default: enabled, unchanged for existing callers.
  confirmDisabled?: boolean
}

const actionClass = 'h-auto min-h-11 max-w-full whitespace-normal pointer-coarse:h-auto'

function AlertDialog({
  open, title, description, confirmLabel, cancelLabel = 'Cancel',
  confirmVariant = 'default', onConfirm, onOpenChange, className, children, confirmDisabled,
}: AlertDialogProps) {
  return (
    <AlertDialogPrimitive open={open} onOpenChange={onOpenChange}>
      <AlertDialogBackdrop className="fixed inset-0 z-40 bg-black/45" />
      <AlertDialogContent
        className={cn(
          'ui-alert-dialog fixed left-1/2 top-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-surface-raised p-6 text-foreground shadow-pop',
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

export { AlertDialog }
