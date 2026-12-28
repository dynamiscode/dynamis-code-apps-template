import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterContextProvider } from '@tanstack/react-router'
import { AppShell } from './AppShell.tsx'

test('finance breadcrumbs localize unavailable records without showing route IDs', async () => {
  const root = createRootRoute()
  const route = path => createRoute({ getParentRoute: () => root, path, loader: () => ({ status: 'denied' }) })
  const base = '/workspaces/$workspaceId/finance'
  const router = createRouter({
    routeTree: root.addChildren([route(base), route(base + '/receivables'), route(base + '/receivables/$receivableId')]),
    history: createMemoryHistory({ initialEntries: ['/workspaces/1/finance/receivables/98765'] }),
  })
  await router.load()
  for (const [locale, nav, labels] of [
    ['en', 'Breadcrumb', ['Home', 'Money', 'Receivables', 'Receivable']],
    ['es', 'Ruta de navegación', ['Inicio', 'Dinero', 'Cuentas por cobrar', 'Cuenta por cobrar']],
  ]) {
    const shell = { user: { locale, displayName: 'Test' }, currentWorkspace: null, workspaces: [] }
    const html = renderToStaticMarkup(createElement(QueryClientProvider, { client: new QueryClient() },
      createElement(RouterContextProvider, { router }, createElement(AppShell, { shell, csrf: null }))))
    const trail = html.split(`<nav aria-label="${nav}"`)[1].split('</nav>')[0]
    expect(Array.from(trail.matchAll(/>([^<]+)<\/(?:a|span)>/g), match => match[1])).toEqual(labels)
  }
})
