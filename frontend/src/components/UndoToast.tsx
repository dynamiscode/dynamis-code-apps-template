import { useEffect, useRef } from 'react'
import { Undo2, X } from 'lucide-react'
import { Button } from './ui/button'

const UNDO_TIMEOUT_MS = 5_000

// Client-only 5s undo pill (bottom-left). Mounting starts the timer;
// unmount (parent state) unmounts it, so no-JS render never shows it.
export function UndoToast(props: {
  message: string
  undoLabel: string
  dismissLabel: string
  onUndo: () => void | Promise<void>
  onDismiss: () => void
}) {
  const dismissRef = useRef(props.onDismiss)
  useEffect(() => {
    dismissRef.current = props.onDismiss
  })
  useEffect(() => {
    const id = setTimeout(() => dismissRef.current(), UNDO_TIMEOUT_MS)
    return () => clearTimeout(id)
  }, [])

  return (
    <div
      role="status"
      className="fixed bottom-4 left-4 z-40 flex max-w-[calc(100%-2rem)] items-center gap-3 rounded-full border border-border bg-surface-raised py-2 pl-4 pr-2 text-sm shadow-pop"
    >
      <span className="min-w-0">{props.message}</span>
      <Button
        type="button"
        variant="secondary"
        size="sm"
        onClick={() => {
          void props.onUndo()
        }}
      >
        <Undo2 size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
        {props.undoLabel}
      </Button>
      <Button type="button" variant="ghost" size="icon" aria-label={props.dismissLabel} onClick={props.onDismiss}>
        <X size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
      </Button>
    </div>
  )
}
