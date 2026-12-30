import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { createRouter } from '@tanstack/react-router'
import { setupRouterSsrQueryIntegration } from '@tanstack/react-router-ssr-query'
import { routeTree } from './routeTree.gen'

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

export function getRouter() {
  // Per-request (never module-scope): Start calls getRouter() per SSR request,
  // so a fresh client here cannot leak cached data across requests/users.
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
      },
      mutations: {
        retry: 0,
      },
    },
  })
  const router = createRouter({
    routeTree,
    scrollRestoration: true,
    context: { queryClient },
  })
  setupRouterSsrQueryIntegration({ router, queryClient })
  return router
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
