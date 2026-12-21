import { useEffect, useRef, type ComponentProps, type RefObject } from 'react'
import { Alert } from '../components/ui/alert'
import { cn } from './utils'

// DC-A11: focus-on-signal alert. `useFocusOnSignal(ref, signal)` focuses
// `ref` whenever `signal` becomes truthy/changes (callers pass the message
// or boolean that previously drove a hand-rolled effect). `FocusAlert` is
// the Alert wrapper for the common case: it owns its ref, applies
// tabIndex={-1} + outline-none by default unless the caller already
// supplies them, and forwards role/variant/className/children unchanged.
// Pass an external `ref` (and no signal) when focus is driven imperatively
// (e.g. requestAnimationFrame in a submit handler) or by several signals
// via repeated hook calls.
export function useFocusOnSignal(ref: RefObject<HTMLElement | null>, signal: unknown) {
  useEffect(() => { if (signal) ref.current?.focus() }, [ref, signal])
}

export function FocusAlert({ signal, className, tabIndex, ref: refProp, ...props }: Omit<ComponentProps<typeof Alert>, 'ref'> & { signal?: unknown; ref?: RefObject<HTMLDivElement | null> }) {
  const internalRef = useRef<HTMLDivElement>(null)
  const ref = refProp ?? internalRef
  useFocusOnSignal(ref, signal)
  return <Alert ref={ref} tabIndex={tabIndex ?? -1} className={className?.includes('outline-none') ? className : cn(className, 'outline-none')} {...props} />
}
