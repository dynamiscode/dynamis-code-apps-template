import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createMemoryHistory, createRootRoute, createRouter, RouterContextProvider } from '@tanstack/react-router'
import { isAppShellPath, RootPending } from './AppShellSkeleton.tsx'
import { Route as rootRoute } from '../routes/__root.tsx'

const render = (pathname) => renderToStaticMarkup(createElement(RootPending, { pathname }))

function renderRootPending(pathname) {
  const router = createRouter({
    routeTree: createRootRoute(),
    history: createMemoryHistory({ initialEntries: [pathname] }),
  })
  return renderToStaticMarkup(
    createElement(
      RouterContextProvider,
      { router },
      createElement(rootRoute.options.pendingComponent),
    ),
  )
}

function countMatches(html, pattern) {
  return (html.match(pattern) ?? []).length
}

function expectLoadingStatus(html) {
  expect(html).toMatch(/role="status"/)
  expect(html).toMatch(/class="sr-only"/)
  expect(html).toContain('<span lang="en">Loading…</span>')
  expect(html).toContain('<span lang="es">Cargando…</span>')
}

test('app paths render the header, sidebar, and main shell skeleton', () => {
  for (const pathname of ['/', '/workspaces/1', '/workspaces/1/clients', '/account', '/account/security']) {
    expect(isAppShellPath(pathname)).toBe(true)
    const html = render(pathname)
    expect(countMatches(html, /<header\b/g)).toBe(1)
    expect(countMatches(html, /<aside\b/g)).toBe(1)
    expect(countMatches(html, /<main\b/g)).toBe(1)
    expect(html).toContain('id="app-sidebar"')
    expect(html).toContain('aria-label="Sidebar / Barra lateral"')
    expect(html).toContain('id="main-content"')
    expect(html).toMatch(/aria-busy="true"/)
    expectLoadingStatus(html)
  }
})

test('public and login paths keep the shell-less pending without sidebar landmarks', () => {
  for (const pathname of ['/login', '/setup', '/mfa', '/invitations/token', '/workspaces-other']) {
    expect(isAppShellPath(pathname)).toBe(false)
    const html = render(pathname)
    expect(countMatches(html, /<aside\b/g)).toBe(0)
    expect(countMatches(html, /<header\b/g)).toBe(0)
    expect(countMatches(html, /id="app-sidebar"/g)).toBe(0)
    expect(countMatches(html, /<main\b/g)).toBe(1)
    expect(html).toContain('id="main-content"')
    expect(html).toMatch(/aria-busy="true"/)
    expectLoadingStatus(html)
  }
})

test('root pending selects by router pathname and renders deterministically on the server', () => {
  const appHtml = renderRootPending('/workspaces/1/clients')
  expect(countMatches(appHtml, /<aside\b/g)).toBe(1)
  expect(countMatches(appHtml, /<main\b/g)).toBe(1)
  expect(appHtml).toContain('id="app-sidebar"')
  expect(appHtml).toContain('id="main-content"')
  expectLoadingStatus(appHtml)

  const publicHtml = renderRootPending('/login')
  expect(countMatches(publicHtml, /<aside\b/g)).toBe(0)
  expect(countMatches(publicHtml, /<header\b/g)).toBe(0)
  expect(countMatches(publicHtml, /<main\b/g)).toBe(1)
  expect(publicHtml).toContain('id="main-content"')
  expectLoadingStatus(publicHtml)

  expect(renderRootPending('/workspaces/1/clients')).toBe(appHtml)
})
