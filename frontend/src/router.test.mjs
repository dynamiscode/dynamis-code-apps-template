import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createMemoryHistory } from '@tanstack/react-router'
import { getRouter } from './router.tsx'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Route as rootRoute } from './routes/__root.tsx'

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

test('getRouter returns a fresh router (and history) per call', () => {
  const a = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })
  const b = getRouter({ history: createMemoryHistory({ initialEntries: ['/login'] }) })
  assert.notEqual(a, b)
  assert.notEqual(a.history, b.history)
  assert.notEqual(a.options.context.queryClient, b.options.context.queryClient)
})
