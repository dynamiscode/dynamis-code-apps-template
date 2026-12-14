import { Toast as SdkToast, ToastClose, ToastRegion, ToastTitle, createToaster } from '@ui-sdk/react/toast'
import { buttonVariants } from './button'

// Single app-wide toaster (SDK-011); placed ToastRegion takes it over, so no
// OverlayHost region is mounted for it. Mount ToastHost once in __root.
export const toaster = createToaster({ duration: 5_000 })

export function ToastHost() {
  return (
    <ToastRegion toaster={toaster} side="bottom" align="end">
      {(toastData) => (
        <SdkToast data-slot="toast" className="composed-toast__alert flex items-center gap-2 rounded-sm p-3">
          <ToastTitle />
          {toastData.cancel ? (
            <ToastClose
              aria-label="Dismiss notification"
              className={buttonVariants({ variant: 'ghost', size: 'sm' })}
            >
              {toastData.cancel.label}
            </ToastClose>
          ) : null}
        </SdkToast>
      )}
    </ToastRegion>
  )
}
