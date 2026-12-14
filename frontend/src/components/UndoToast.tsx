import { useEffect, useId, useRef } from 'react'
import { toaster } from './ui/toast'

const UNDO_TIMEOUT_MS = 5_000

// Client-only 5s undo toast (bottom-left, rendered by ToastHost in the root).
// Mounting fires the toast; unmount dismisses it, so no-JS render never
// shows it. Callback refs keep the latest handlers without re-firing.
export function UndoToast(props: {
  message: string
  undoLabel: string
  dismissLabel: string
  onUndo: () => void | Promise<void>
  onDismiss: () => void
}) {
  const undoRef = useRef(props.onUndo)
  const dismissRef = useRef(props.onDismiss)
  useEffect(() => {
    undoRef.current = props.onUndo
    dismissRef.current = props.onDismiss
  })
  const toastId = useId().replaceAll(':', '')

  useEffect(() => {
    let unmounted = false
    const id = toaster({
      id: toastId,
      title: props.message,
      duration: UNDO_TIMEOUT_MS,
      action: { label: props.undoLabel, onAction: () => undoRef.current() },
      cancel: { label: props.dismissLabel },
      data: { undo: true },
      onDismiss: ({ reason }) => {
        // 'action' already ran onUndo (which hides us); cleanup dismiss is
        // parent-initiated. Everything else (timeout/close/swipe/escape)
        // forwards to the parent exactly like the old hand-rolled timer did.
        if (!unmounted && reason !== 'action') dismissRef.current()
      },
    })
    return () => {
      unmounted = true
      toaster.dismiss(id)
    }
    // Mount-only: identity of inline callbacks must not restart the 5s timer.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [toastId])

  return null
}
