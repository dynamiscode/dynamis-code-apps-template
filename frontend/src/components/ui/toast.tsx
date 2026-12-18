import { Toast as SdkToast, ToastAction, ToastClose, ToastRegion, ToastTitle, createToaster } from '@ui-sdk/react/toast'
import { Undo2, X } from 'lucide-react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// Single app-wide toaster (SDK-011): createToaster's 5s default preserves the
// old hand-rolled UndoToast timer; per-toast `duration` still wins.
export const toaster = createToaster<string>({ duration: 5_000 })

function isUndoToast(toastData: { data?: unknown }): boolean {
  const { data } = toastData
  return typeof data === 'object' && data !== null && 'undo' in data && data.undo === true
}

// Mount once near the root (routes/__root.tsx); a placed ToastRegion takes
// over this toaster, so no OverlayHost region is mounted for it.
export function ToastHost() {
  return (
    <ToastRegion toaster={toaster} side="bottom" align="start">
      {(toastData) => (
        <SdkToast
          data-slot="toast"
          className="flex max-w-(--max-width-toast) items-center gap-3 rounded-full border border-border bg-surface-raised py-2 pl-4 pr-2 text-sm shadow-pop"
        >
          <ToastTitle className="min-w-0" />
          {toastData.action ? (
            <ToastAction className={cn(buttonVariants({ variant: 'secondary', size: 'sm' }), 'inline-flex shrink-0 items-center gap-1.5')}>
              {isUndoToast(toastData) ? (
                <Undo2 size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
              ) : null}
              {toastData.action.label}
            </ToastAction>
          ) : null}
          {toastData.cancel ? (
            <ToastClose
              aria-label={typeof toastData.cancel.label === 'string' ? toastData.cancel.label : undefined}
              className={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'shrink-0')}
            >
              <X size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
            </ToastClose>
          ) : null}
        </SdkToast>
      )}
    </ToastRegion>
  )
}
