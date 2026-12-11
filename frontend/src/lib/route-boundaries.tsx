import { buttonVariants } from '../components/ui/button'
import { cn } from './utils'

// DC-R1/R2/S1/A1/X9: shared route boundaries (extraction only; route files
// adopt in a later batch). Variant note: routes/__root.tsx renders this same
// skeleton as <main id="main-content"> (root landmark, no outlet <div>), so
// the root keeps its inline copy — this component is the dominant outlet
// <div> form. DC-A6 StatePage (oauth/authorize.tsx) is a distinct terminal
// screen (autoFocus heading + home Link), not a RouteError; not folded here.

export function RoutePending({ className }: { className?: string }) {
  return (
    <div aria-busy="true" className={cn('mx-auto max-w-xl p-6', className)}>
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export function RouteError({ title, message, onReset }: { title: string; message: string; onReset?: () => void }) {
  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">{title}</h1>
      <p className="mt-2">{message}</p>
      {onReset ? (
        <button type="button" className={`mt-4 ${buttonVariants()}`} onClick={onReset}>
          Try again
        </button>
      ) : null}
    </div>
  )
}
