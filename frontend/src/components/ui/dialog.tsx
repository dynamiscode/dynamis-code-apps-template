import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { X } from 'lucide-react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// Native <dialog> wrapper (§2.13): showModal provides the Tab trap, Esc
// (cancel event) and backdrop. No hand-rolled focus trap beyond restoring
// focus to the opener on close and focusing initialFocusRef on open.
// Static by design — open/close motion is T8.
const dialogVariants = cva(
  'ui-dialog m-auto max-h-dvh w-full overflow-y-auto rounded-b-lg rounded-t-lg border border-border bg-surface-raised p-0 text-foreground shadow-pop max-sm:inset-x-0 max-sm:bottom-0 max-sm:top-auto max-sm:m-0 max-sm:max-h-[85dvh] max-sm:w-full max-sm:rounded-b-none max-sm:rounded-t-lg',
  {
    variants: {
      size: {
        sm: 'max-w-md',
        md: 'max-w-lg',
        form: 'max-w-2xl',
      },
    },
    defaultVariants: { size: 'md' },
  },
)

export type DialogProps = Omit<React.ComponentProps<'dialog'>, 'open'> &
  VariantProps<typeof dialogVariants> & {
    /** Controlled visibility; true calls showModal(), false closes. */
    open: boolean
    /** Consumer callback for every close request (×, Esc, backdrop, form). */
    onClose: () => void
    /** Native cancel (Esc) passthrough, runs before the default close. */
    onNativeCancel?: React.ComponentProps<'dialog'>['onCancel']
    /** Native close-event passthrough, runs after the dialog closes. */
    onNativeClose?: React.ComponentProps<'dialog'>['onClose']
    /** Visible heading; rendered as h2. Omit when children own the title. */
    title?: React.ReactNode
    titleId?: string
    /** aria-label for the × button (consumer locale string, no default). */
    closeLabel: string
    /** 'dialog' wraps × in <form method="dialog"> so it closes natively. */
    closeMethod?: 'button' | 'dialog'
    /** Block every close path (× disabled, Esc prevented, backdrop inert). */
    preventClose?: boolean
    /** Element focused after showModal(); otherwise native first-focusable. */
    initialFocusRef?: React.RefObject<HTMLElement | null>
    /** Clicking the dialog backdrop (outside panel) closes. Default true. */
    closeOnBackdropClick?: boolean
  }

function Dialog({
  open, onClose, onNativeCancel, onNativeClose, title, titleId, closeLabel,
  closeMethod = 'button', preventClose = false, initialFocusRef,
  closeOnBackdropClick = true, size, className, children, onCancel, ...props
}: DialogProps) {
  const dialogRef = React.useRef<HTMLDialogElement>(null)
  const restoreRef = React.useRef<HTMLElement | null>(null)

  React.useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    if (open) {
      restoreRef.current = document.activeElement as HTMLElement | null
      if (!dialog.open) dialog.showModal()
      if (initialFocusRef?.current) initialFocusRef.current.focus()
    } else if (dialog.open) {
      dialog.close()
      restoreRef.current?.focus()
      restoreRef.current = null
    }
  }, [open, initialFocusRef])

  function requestClose() {
    if (preventClose) return
    onClose()
  }

  const closeButton = (
    <button
      type={closeMethod === 'dialog' ? 'submit' : 'button'}
      aria-label={closeLabel}
      className={buttonVariants({ variant: 'ghost', size: 'icon' })}
      disabled={preventClose}
      onClick={closeMethod === 'dialog' ? undefined : requestClose}
    >
      <X size={16} aria-hidden="true" />
    </button>
  )

  return (
    <dialog
      {...props}
      ref={dialogRef}
      aria-labelledby={title ? (titleId ?? undefined) : props['aria-labelledby']}
      className={cn(dialogVariants({ size, className }))}
      onCancel={(event) => {
        onNativeCancel?.(event)
        onCancel?.(event)
        if (event.defaultPrevented) return
        if (preventClose) { event.preventDefault(); return }
        // Keep the controlled `open` prop the single source of truth:
        // prevent the native close, let the effect close after onClose.
        event.preventDefault()
        onClose()
      }}
      onClose={(event) => {
        onNativeClose?.(event)
        restoreRef.current?.focus()
        restoreRef.current = null
      }}
      onClick={(event) => {
        if (closeOnBackdropClick && event.target === event.currentTarget) requestClose()
      }}
    >
      <span aria-hidden="true" className="mx-auto mt-2 hidden h-1 w-9 rounded-full bg-muted-foreground/40 max-sm:block" />
      <div className="flex flex-col gap-4 p-6">
        {title ? (
          <div className="flex items-start justify-between gap-2">
            <h2 id={titleId} className="text-base font-semibold">{title}</h2>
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
    </dialog>
  )
}

export { Dialog, dialogVariants }
