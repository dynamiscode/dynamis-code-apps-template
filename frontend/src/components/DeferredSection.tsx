import { Await, isRedirect, useRouter, type AnyRedirect, type AnyRouter } from '@tanstack/react-router'
import { Component, Suspense, useEffect, useState, type ReactNode } from 'react'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { cn } from '../lib/utils'
import { isDeferredRedirectMarker, normalizeDeferredRedirect } from '../lib/deferred-redirect'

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
  onRedirect: (redirect: AnyRedirect) => void
  children: ReactNode
}

function navigateToHref(router: AnyRouter | undefined, href: string) {
  if (typeof window === 'undefined') return
  if (router) {
    void router.navigate({ href, replace: true, ignoreBlocker: true })
    return
  }
  window.location.assign(href)
}

function DeferredRedirect({ router, href }: { router: AnyRouter | undefined; href: string }) {
  useEffect(() => {
    navigateToHref(router, href)
  }, [router, href])
  return null
}

class DeferredErrorBoundary extends Component<BoundaryProps, { error: unknown }> {
  state: { error: unknown } = { error: null }

  static getDerivedStateFromError(error: unknown) {
    return { error }
  }

  componentDidUpdate(previous: BoundaryProps) {
    if (this.state.error && previous.promise !== this.props.promise) {
      this.setState({ error: null })
    }
  }

  componentDidCatch(error: unknown) {
    if (isRedirect(error)) this.props.onRedirect(error)
  }

  render() {
    if (!this.state.error) return this.props.children
    // A redirect is navigation, not a section failure; navigate without
    // flashing the local alert.
    if (isRedirect(this.state.error)) return null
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
  const router: AnyRouter | undefined = useRouter({ warn: false })
  const [replacement, setReplacement] = useState<{ source: Promise<T>; promise: Promise<T>; key: number } | null>(null)
  const current = replacement && replacement.source === promise ? replacement : { promise, key: 0 }

  const redirectNow = (redirect: AnyRedirect) => {
    if (typeof window === 'undefined') return
    const options = redirect.options
    const href = redirect.headers.get('Location') ?? options.href
    if (!href && !options.to) return
    if (router) {
      void router.navigate({ ...options, ...(href ? { href } : {}), replace: true, ignoreBlocker: true })
      return
    }
    if (href) window.location.assign(href)
  }

  const retryNow = retry
    ? () => {
        let next: Promise<T>
        try {
          next = retry()
        } catch (error) {
          next = Promise.reject(error)
        }
        next = normalizeDeferredRedirect(next)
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
      onRedirect={redirectNow}
    >
      <Suspense key={current.key} fallback={pending}>
        <Await promise={current.promise}>
          {(data) =>
            isDeferredRedirectMarker(data)
              ? <DeferredRedirect router={router} href={data.href} />
              : children(data as T)}
        </Await>
      </Suspense>
    </DeferredErrorBoundary>
  )
}
