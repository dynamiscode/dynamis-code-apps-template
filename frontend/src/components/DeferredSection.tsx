import { Await } from '@tanstack/react-router'
import { Component, Suspense, useState, type ReactNode } from 'react'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { cn } from '../lib/utils'

export type DeferredSectionProps<T> = {
  promise: Promise<T>
  /** Creates a fresh promise for local retry after a deferred rejection. */
  retry?: () => Promise<T>
  /** Accessible label announced while the deferred section is pending. */
  loadingLabel: string
  errorMessage: string
  retryLabel: string
  /** Overrides the default accessible pending fallback. */
  fallback?: ReactNode
  /** Overrides the default local error alert; null hides inline errors. */
  errorFallback?: ReactNode
  className?: string
  children: (data: T) => ReactNode
}

export function DeferredPending({ label, className }: { label: string; className?: string }) {
  return (
    <div role="status" aria-busy="true" className={cn('flex flex-col gap-2 rounded-lg border border-border p-4', className)}>
      <span className="sr-only">{label}</span>
      <span aria-hidden="true" className="block h-4 w-40 max-w-full animate-pulse rounded-md bg-muted" />
      <span aria-hidden="true" className="block h-4 w-full animate-pulse rounded-md bg-muted" />
    </div>
  )
}

type BoundaryProps = {
  promise: Promise<unknown>
  errorMessage: string
  retryLabel: string
  errorFallback?: ReactNode
  onRetry?: () => void
  children: ReactNode
}

class DeferredErrorBoundary extends Component<BoundaryProps, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidUpdate(previous: BoundaryProps) {
    if (this.state.failed && previous.promise !== this.props.promise) {
      this.setState({ failed: false })
    }
  }

  render() {
    if (!this.state.failed) return this.props.children
    if (this.props.errorFallback !== undefined) return this.props.errorFallback
    return (
      <Alert role="alert" variant="destructive" className="flex flex-wrap items-center justify-between gap-3">
        <span>{this.props.errorMessage}</span>
        {this.props.onRetry ? (
          <Button type="button" variant="secondary" size="sm" className="min-h-11" onClick={this.props.onRetry}>
            {this.props.retryLabel}
          </Button>
        ) : null}
      </Alert>
    )
  }
}

export function DeferredSection<T>({
  promise,
  retry,
  loadingLabel,
  errorMessage,
  retryLabel,
  fallback,
  errorFallback,
  className,
  children,
}: DeferredSectionProps<T>) {
  const [replacement, setReplacement] = useState<{ source: Promise<T>; promise: Promise<T>; key: number } | null>(null)
  const current = replacement && replacement.source === promise ? replacement : { promise, key: 0 }

  const retryNow = retry
    ? () => {
        let next: Promise<T>
        try {
          next = retry()
        } catch (error) {
          next = Promise.reject(error)
        }
        setReplacement((previous) => ({
          source: promise,
          promise: next,
          key: previous?.source === promise ? previous.key + 1 : 1,
        }))
      }
    : undefined

  const pending = fallback === undefined ? <DeferredPending label={loadingLabel} className={className} /> : fallback

  return (
    <DeferredErrorBoundary
      promise={current.promise}
      errorMessage={errorMessage}
      retryLabel={retryLabel}
      errorFallback={errorFallback}
      onRetry={retryNow}
    >
      <Suspense key={current.key} fallback={pending}>
        <Await promise={current.promise}>{children}</Await>
      </Suspense>
    </DeferredErrorBoundary>
  )
}
