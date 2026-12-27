import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { X } from 'lucide-react'
import {
  Dialog as SdkDialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogTitle,
} from '@ui-sdk/react/dialog'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// SDK Dialog wrapper (SDK-002): @ui-sdk/react/dialog owns the focus trap,
// Esc/outside-press dismissal and focus restore. Controlled `open` stays
// the single source of truth — every close request lands in onClose, and
// preventClose cancels the proposed change. The `ui-dialog` class is kept
// on the content (styles.css keys the panel/backdrop animations off it and
// the SDK's data-slot); sizes sm/md/form are unchanged. DialogViewport
// (beta.25, experimental) is not used: the content scrolls itself
// (max-h + overflow-y-auto), as the native panel did. Evaluated in
// SDK-108 (dev-gallery spike): parity holds, no named gain — deferred
// until the part is @stable and a caller needs whole-dialog scroll.
const dialogVariants = cva(
  'ui-dialog fixed inset-0 z-50 max-h-dvh w-full overflow-y-auto border border-border bg-surface-raised p-0 text-foreground shadow-pop',
  {
    variants: {
      surface: {
        dialog: 'm-auto h-fit rounded-b-lg rounded-t-lg max-sm:inset-x-0 max-sm:bottom-0 max-sm:top-auto max-sm:m-0 max-sm:max-h-(--max-height-overlay) max-sm:w-full max-sm:rounded-b-none max-sm:rounded-t-lg',
        panel: 'ml-auto h-dvh rounded-none max-sm:max-w-full',
      },
      size: {
        sm: 'max-w-md',
        md: 'max-w-lg',
        form: 'max-w-2xl',
      },
    },
    defaultVariants: { surface: 'dialog', size: 'md' },
  },
)

export type DialogProps = Omit<React.ComponentProps<'div'>, 'onCancel'> &
  VariantProps<typeof dialogVariants> & {
    /** Controlled visibility; true opens the dialog, false closes it. */
    open: boolean
    /** Consumer callback for every close request (×, Esc, backdrop, form). */
    onClose: () => void
    /** Visible heading; rendered as h2. Omit when children own the title. */
    title?: React.ReactNode
    titleId?: string
    /** aria-label for the × button (consumer locale string, no default). */
    closeLabel: string
    /** 'dialog' wraps × in <form method="dialog"> so it closes via form submit. */
    closeMethod?: 'button' | 'dialog'
    /** Block every close path (× disabled, Esc/outside-press refused). */
    preventClose?: boolean
    /** Element focused on open; otherwise the SDK picks the first focusable. */
    initialFocusRef?: React.RefObject<HTMLElement | null>
    /** Backdrop dismissal defaults to off for task panels and on for dialogs. */
    closeOnBackdropClick?: boolean
  }

function Dialog({
  open, onClose, title, titleId, closeLabel,
  closeMethod = 'button', preventClose = false, initialFocusRef,
  surface = 'dialog', closeOnBackdropClick = surface !== 'panel', size, className, children, ...props
}: DialogProps) {
  const closeButton = (
    <DialogClose
      type={closeMethod === 'dialog' ? 'submit' : 'button'}
      aria-label={closeLabel}
      className={buttonVariants({ variant: 'ghost', size: 'icon' })}
      disabled={preventClose}
    >
      <X size={16} aria-hidden="true" />
    </DialogClose>
  )

  return (
    <SdkDialog
      open={open}
      dismissible={!preventClose}
      closeOnOutsidePress={closeOnBackdropClick}
      onOpenChange={(next, details) => {
        if (next) return
        if (preventClose) { details.cancel(); return }
        onClose()
      }}
    >
      <DialogBackdrop className="fixed inset-0 z-40" />
      <DialogContent
        {...props}
        className={cn(dialogVariants({ surface, size, className }))}
        initialFocus={initialFocusRef ? () => initialFocusRef.current : undefined}
      >
        {surface !== 'panel' && <span aria-hidden="true" className="mx-auto mt-2 hidden h-1 w-9 rounded-full bg-muted-foreground/40 max-sm:block" />}
        <div className="flex flex-col gap-4 p-6">
          {title ? (
            <div className="flex items-start justify-between gap-2">
              <DialogTitle id={titleId} className="text-base font-semibold">{title}</DialogTitle>
              {closeMethod === 'dialog' ? (
                <form method="dialog">{closeButton}</form>
              ) : closeButton}
            </div>
          ) : (
            <div className="flex justify-end">
              {closeMethod === 'dialog' ? (
                <form method="dialog">{closeButton}</form>
              ) : closeButton}
            </div>
          )}
          {children}
        </div>
      </DialogContent>
    </SdkDialog>
  )
}

export { Dialog, dialogVariants }
