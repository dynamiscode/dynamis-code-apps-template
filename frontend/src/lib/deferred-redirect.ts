import { isRedirect } from '@tanstack/react-router'

// Deferred loader promises are serialized during SSR. A redirect Response
// cannot cross that boundary, so represent it as a plain value the client
// detects after Await resolves it.
export type DeferredRedirectMarker = { __deferredRedirect: true; href: string }

export function isDeferredRedirectMarker(value: unknown): value is DeferredRedirectMarker {
  if (typeof value !== 'object' || value === null) return false
  const marker = value as { __deferredRedirect?: unknown; href?: unknown }
  return marker.__deferredRedirect === true && typeof marker.href === 'string' && marker.href.length > 0
}

function redirectHref(error: unknown): string | null {
  if (!isRedirect(error)) return null
  const href = error.options.href ?? error.headers.get('Location')
  return typeof href === 'string' && href.length > 0 ? href : null
}

/** Converts a redirect rejection into a serializable marker; ordinary errors still reject. */
export function normalizeDeferredRedirect<T>(promise: Promise<T>): Promise<T> {
  return promise.catch((error: unknown) => {
    const href = redirectHref(error)
    if (href === null) throw error
    return { __deferredRedirect: true, href } as unknown as T
  })
}
