import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { createRouter, type RouterHistory } from '@tanstack/react-router'
import { setupRouterSsrQueryIntegration } from '@tanstack/react-router-ssr-query'
import { RoutePending, TableRouteError } from './lib/route-boundaries'
import { routeTree } from './routeTree.gen'

// Observational only: stamp the error onto the entry's own meta. Writes go
// straight to `options.meta` (the getter has no setter; `setOptions` would
// re-apply `initialData` and could dispatch success over the error state).
// Name/count/time only — never `error.message`, since cache meta is
// dehydrated into the SSR payload. Swallow everything: a throwing cache
// onError masks the original error (queries) or becomes an unhandled
// rejection (mutations).
function recordCacheError(owner: { options: { meta?: Record<string, unknown> } }, error: unknown) {
  try {
    const prev = owner.options.meta
    owner.options.meta = {
      ...prev,
      errorCount: typeof prev?.errorCount === 'number' ? prev.errorCount + 1 : 1,
      lastErrorAt: Date.now(),
      lastErrorName: error instanceof Error ? error.name : 'UnknownError',
    }
  } catch {
    // Recording must never change settlement behavior.
  }
}

export function getRouter(opts?: { history?: RouterHistory }) {
  // Per-request (never module-scope): Start calls getRouter() per SSR request,
  // so a fresh client here cannot leak cached data across requests/users.
  const ssrHydratedQueries = new WeakSet<object>()
  const queryClient = new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => recordCacheError(query, error),
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _onMutateResult, mutation) => recordCacheError(mutation, error),
    }),
    defaultOptions: {
      queries: {
        staleTime: 60_000,
        gcTime: 5 * 60_000,
        retry: 2,
        // Queries restored by hydrate from SSR state skip refetchOnMount so
        // hydrated staleTime 0 data is not immediately fetched again. Client-
        // created queries (including suspense) keep refetchOnMount; loader
        // navigation, invalidation, focus and SSE refetches stay unchanged.
        refetchOnMount: (query) => !ssrHydratedQueries.has(query),
      },
      mutations: {
        retry: 0,
      },
    },
  })
  // hydrate() builds each restored cache entry through queryCache.build with a
  // state snapshot; client-created queries call build without state. Track only
  // the hydrated entries for the refetchOnMount predicate above.
  const queryCache = queryClient.getQueryCache()
  const buildQuery = queryCache.build.bind(queryCache)
  queryCache.build = (client, options, state) => {
    const query = buildQuery(client, options, state)
    if (state !== undefined) ssrHydratedQueries.add(query)
    return query
  }
  let firstRender = true
  const router = createRouter({
    routeTree,
    // Injectable for memory-history test/preview harnesses only. Must stay
    // unset on the SSR server path: Start calls getRouter() with no args per
    // request, and omitting `history` keeps createRouter's default (browser
    // history on the client, none on the server) unchanged by construction.
    ...(opts?.history ? { history: opts.history } : {}),
    context: { queryClient },
    // Router-wide fallback for routes without their own pending/error UI. The
    // root route keeps its own shell-less pending/error components. These
    // render at the child match inside the root Outlet, so AppShell stays
    // mounted; RoutePending's locale read comes from the committed root match.
    defaultPendingComponent: RoutePending,
    defaultErrorComponent: TableRouteError,
    defaultPendingMs: 250,
    defaultPendingMinMs: 300,
    // Intent preload (hover/touch on <Link>): preload-lane only, never commits
    // a navigation; a redirecting beforeLoad/loader (auth) settles as
    // REDIRECTED without caching loader data, and beforeLoad reruns on the
    // real navigation. Verified vs @tanstack/router-core 1.172.0 (load-client).
    defaultPreload: 'intent',
    scrollRestoration: ({ location }) => {
      if (typeof window === 'undefined' || !firstRender) return true
      firstRender = false
      // The SSR script already restored the page. Keep any scroll made while scripts loaded.
      return Boolean(location.hash) || (window.scrollY === 0 && window.scrollX === 0)
    },
  })
  setupRouterSsrQueryIntegration({ router, queryClient })
  return router
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
