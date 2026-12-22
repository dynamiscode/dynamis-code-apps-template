import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createMemoryHistory } from '@tanstack/react-router'
import { getRouter } from './router.tsx'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Route as rootRoute } from './routes/__root.tsx'
import { RoutePending, TableRouteError } from './lib/route-boundaries.tsx'

// UNBLOCK-R3: getRouter({history}) is harness-only; prod calls getRouter()
// with no args (SSR per-request), so the default history is unchanged.
// Full mount/navigate to a settled route is infeasible headless here:
// routeTree's root loader calls a createServerFn (`loadShellContext`),
// which throws "No Start context found in AsyncLocalStorage" outside a
// Start request, and `router.navigate()` no-ops until RouterProvider
// mounts the router in a React tree. What IS provable without a DOM:
// the injected memory history is the router's history, drives matching
// via load(), and a push + load re-matches the next route.
test('getRouter uses the injected memory history and re-matches on push', async () => {
  const history = createMemoryHistory({ initialEntries: ['/login'] })
  const router = getRouter({ history })
  assert.equal(router.history, history)
  assert.equal(router.state.location.pathname, '/login')

  await router.load()
  assert.deepEqual(
    router.state.matches.map((m) => m.routeId),
    ['__root__', '/login'],
  )
  // Root loader reached a server fn and failed only for lack of Start
  // request context (AsyncLocalStorage), not routing.
  const root = router.state.matches.find((m) => m.routeId === '__root__')
  assert.match(String(root.error?.message ?? root.error), /No Start context/)

  history.push('/setup')
  await router.load()
  assert.equal(router.state.location.pathname, '/setup')
  assert.deepEqual(
    router.state.matches.map((m) => m.routeId),
    ['__root__', '/setup'],
  )
})

test('root error offers a native retry in English and Spanish', () => {
  const html = renderToStaticMarkup(createElement(rootRoute.options.errorComponent))
  assert.match(html, /lang="en"/)
  assert.match(html, /lang="es"/)
  assert.match(html, /<a [^>]*href=""/)
  assert.match(html, /Try again/)
  assert.match(html, /Volver a intentar/)
})

test('router defaults provide shell-safe pending and error boundaries for routes without their own', () => {
  const router = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })

  assert.equal(router.options.defaultPendingComponent, RoutePending)
  assert.equal(router.options.defaultErrorComponent, TableRouteError)
  assert.ok(Number.isFinite(router.options.defaultPendingMs))
  assert.ok(router.options.defaultPendingMs > 0 && router.options.defaultPendingMs <= 1000)
  assert.ok(Number.isFinite(router.options.defaultPendingMinMs))
  assert.ok(router.options.defaultPendingMinMs >= 0 && router.options.defaultPendingMinMs <= 1000)
})

test('routes without own pending/error components, including suspense routes, resolve to router defaults', () => {
  const router = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })
  const routes = Object.values(router.routesById).filter((route) => route.id !== '__root__')

  const withoutPending = routes.filter((route) => !route.options.pendingComponent)
  const withoutError = routes.filter((route) => !route.options.errorComponent)
  assert.ok(withoutPending.length > 0)
  assert.ok(withoutError.length > 0)
  for (const route of routes) {
    assert.ok(route.options.pendingComponent ?? router.options.defaultPendingComponent, `missing pending boundary for ${route.id}`)
    assert.ok(route.options.errorComponent ?? router.options.defaultErrorComponent, `missing error boundary for ${route.id}`)
  }
  for (const route of withoutPending) {
    assert.equal(route.options.pendingComponent ?? router.options.defaultPendingComponent, RoutePending)
  }
  for (const route of withoutError) {
    assert.equal(route.options.errorComponent ?? router.options.defaultErrorComponent, TableRouteError)
  }

  // Cold useSuspenseQuery cache misses suspend inside the root Outlet; the
  // outlet Suspense fallback uses defaultPendingComponent when no route
  // pendingComponent is defined.
  for (const routeId of [
    '/workspaces/$workspaceId/finance/debts/$debtId',
    '/workspaces/$workspaceId/review-cases/$caseId',
    '/workspaces/$workspaceId/review-cases/$caseId_/resolve',
    '/workspaces/$workspaceId/review-cases/',
    '/workspaces/$workspaceId/review-cases/new',
  ]) {
    const route = router.routesById[routeId]
    assert.ok(route, `missing route ${routeId}`)
    assert.equal(route.options.pendingComponent ?? router.options.defaultPendingComponent, RoutePending)
    assert.equal(route.options.errorComponent ?? router.options.defaultErrorComponent, TableRouteError)
  }
})

test('root pending renders before root loader data with en/es status and aria', () => {
  const html = renderToStaticMarkup(createElement(rootRoute.options.pendingComponent))
  assert.match(html, /id="main-content"/)
  assert.match(html, /aria-busy="true"/)
  assert.match(html, /role="status"/)
  assert.match(html, /lang="en">Loading…/)
  assert.match(html, /lang="es">Cargando…/)
})

test('getRouter returns a fresh router (and history) per call', () => {
  const a = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })
  const b = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })
  assert.notEqual(a, b)
  assert.notEqual(a.history, b.history)
  assert.notEqual(a.options.context.queryClient, b.options.context.queryClient)
})
