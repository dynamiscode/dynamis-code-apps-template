import { expect, test } from 'bun:test'
import { mkdtempSync, rmSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { PassThrough } from 'node:stream'
import { fileURLToPath } from 'node:url'
import { createElement } from 'react'
import { renderToPipeableStream } from 'react-dom/server'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { defer } from '@tanstack/react-router'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'
import { DeferredSection } from './DeferredSection.tsx'

function streamComponent(element) {
  const chunks = []
  let html = ''
  const errors = []
  const out = new PassThrough()
  out.on('data', (chunk) => {
    const text = chunk.toString()
    chunks.push(text)
    html += text
  })
  const done = new Promise((resolve, reject) => {
    out.on('end', () => resolve({ html, chunks, errors }))
    out.on('error', reject)
  })
  const stream = renderToPipeableStream(element, {
    onShellReady() { stream.pipe(out) },
    onError(error) { errors.push(String(error)) },
    onShellError(error) { out.destroy(error) },
  })
  return { done, getHtml: () => html, errors }
}

test('rejects with the original error when the shell cannot render', async () => {
  const error = new Error('shell render failed')
  function BrokenShell() { throw error }
  await expect(streamComponent(createElement(BrokenShell)).done).rejects.toBe(error)
})

async function waitFor(check, message) {
  for (let i = 0; i < 200; i += 1) {
    if (check()) return
    await new Promise((resolve) => setTimeout(resolve, 5))
  }
  throw new Error(message)
}

test('streams critical content and accessible fallback before deferred data resolves', async () => {
  let resolveBookings
  const bookings = defer(new Promise((resolve) => { resolveBookings = resolve }))
  const { done, getHtml } = streamComponent(createElement('div', null,
    createElement('h1', null, 'Critical client detail'),
    createElement(DeferredSection, {
      promise: bookings,
      loadingLabel: 'Loading bookings',
      errorMessage: 'Bookings could not be loaded.',
      retryLabel: 'Try again',
      retry: () => Promise.resolve({ status: 'ok', data: { bookings: [], hasNext: false } }),
    }, (result) => createElement('p', null, `Bookings ready: ${result.data.bookings.length}`)),
  ))

  await waitFor(() => getHtml().includes('Loading bookings'), 'fallback was not streamed with the shell')
  const shell = getHtml()
  expect(shell).toContain('Critical client detail')
  expect(shell).toContain('role="status"')
  expect(shell).toContain('aria-busy="true"')
  expect(shell).not.toContain('Bookings ready')

  resolveBookings({ status: 'ok', data: { bookings: [1, 2], hasNext: false } })
  const result = await done
  expect(result.html).toContain('Bookings ready: 2')
})

test('deferred rejection keeps the shell and fallback streamed for local client recovery', async () => {
  let rejectBookings
  const bookings = defer(new Promise((_, reject) => { rejectBookings = reject }))
  const { done, getHtml, errors } = streamComponent(createElement('div', null,
    createElement('h1', null, 'Critical client detail'),
    createElement(DeferredSection, {
      promise: bookings,
      loadingLabel: 'Loading bookings',
      errorMessage: 'Bookings could not be loaded.',
      retryLabel: 'Try again',
      retry: () => Promise.resolve({ status: 'ok', data: { bookings: [], hasNext: false } }),
    }, () => createElement('p', null, 'Bookings ready')),
  ))

  await waitFor(() => getHtml().includes('Loading bookings'), 'fallback was not streamed with the shell')
  rejectBookings(new Error('bookings failed'))
  const result = await done
  expect(result.html).toContain('Critical client detail')
  expect(result.html).toContain('Loading bookings')
  expect(errors).toContain('Error: bookings failed')
})

test('renders resolved deferred data without a pending fallback', async () => {
  const bookings = defer(Promise.resolve({ status: 'ok', data: { bookings: ['one'], hasNext: false } }))
  await bookings
  const { done } = streamComponent(createElement(DeferredSection, {
    promise: bookings,
    loadingLabel: 'Loading bookings',
    errorMessage: 'Bookings could not be loaded.',
    retryLabel: 'Try again',
  }, (result) => createElement('p', null, `Bookings ready: ${result.data.bookings.length}`)))
  const result = await done
  expect(result.html).toContain('Bookings ready: 1')
  expect(result.html).not.toContain('Loading bookings')
})

test('redirects reach login and section and table retries preserve unrelated work', async () => {
  const frontend = fileURLToPath(new URL('../../', import.meta.url))
  const component = fileURLToPath(new URL('./DeferredSection.tsx', import.meta.url))
  const cacheDir = mkdtempSync(path.join(os.tmpdir(), 'deferred-section-vite-'))
  const server = await createServer({
    configFile: false,
    root: frontend,
    cacheDir,
    optimizeDeps: {
    include: ['react', 'react-dom/client', '@tanstack/react-router', '@tanstack/react-query', 'class-variance-authority', 'clsx', 'tailwind-merge'],
    },
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'deferred-section-fixture',
      enforce: 'pre',
      resolveId(id) {
        if (id === '/deferred-section-entry.jsx') return '\0deferred-section-entry.jsx'
        return null
      },
      load(id) {
        if (id !== '\0deferred-section-entry.jsx') return
        return `import React from 'react'
import { createRoot } from 'react-dom/client'
import { createMemoryHistory, createRootRoute, createRoute, createRouter, defer, Outlet, redirect, RouterProvider } from '@tanstack/react-router'
import { DeferredSection } from ${JSON.stringify(`/@fs${component}`)}
import { TableRouteError } from '/src/lib/route-boundaries.tsx'
function RedirectPage() {
  const [promise] = React.useState(() => defer(new Promise((_, reject) => {
    setTimeout(() => reject(redirect({ href: '/login?return_to=%2Fworkspaces%2F1' })), 20)
  })))
  return React.createElement(DeferredSection, {
    promise,
    loadingLabel: 'Loading redirect',
    errorMessage: 'Redirect section failed.',
    retryLabel: 'Try again',
  }, () => React.createElement('p', null, 'redirect data'))
}
function MarkerRedirectPage() {
  const [promise] = React.useState(() => defer(new Promise((resolve) => {
    setTimeout(() => resolve({ __deferredRedirect: true, href: '/login?return_to=%2Fworkspaces%2F9' }), 20)
  })))
  return React.createElement(DeferredSection, {
    promise,
    loadingLabel: 'Loading marker redirect',
    errorMessage: 'Marker redirect failed.',
    retryLabel: 'Try again',
  }, () => React.createElement('p', null, 'marker redirect data'))
}
function ErrorPage() {
  const [promise] = React.useState(() => defer(new Promise((_, reject) => {
    setTimeout(() => reject(new Error('boom')), 20)
  })))
  return React.createElement('div', null, React.createElement('input', { 'aria-label': 'Draft' }), React.createElement(DeferredSection, {
    promise,
    retry: () => Promise.resolve({ label: 'recovered' }),
    loadingLabel: 'Loading error',
    errorMessage: 'Section could not be loaded.',
    retryLabel: 'Try again',
  }, (data) => React.createElement('p', null, data.label)))
}
window.reads = { root: 0, child: 0 }
const rootRoute = createRootRoute({ component: () => React.createElement(Outlet), staleTime: Infinity, loader: () => { window.reads.root++ } })
const routeTree = rootRoute.addChildren([
  createRoute({ getParentRoute: () => rootRoute, path: '/table', errorComponent: TableRouteError,
    loader: () => { if (++window.reads.child === 1) throw new Error('table unavailable') },
    component: () => React.createElement('p', null, 'Table ready') }),
  createRoute({ getParentRoute: () => rootRoute, path: '/redirect', component: RedirectPage }),
  createRoute({ getParentRoute: () => rootRoute, path: '/marker', component: MarkerRedirectPage }),
  createRoute({ getParentRoute: () => rootRoute, path: '/error', component: ErrorPage }),
  createRoute({ getParentRoute: () => rootRoute, path: '/login', component: () => React.createElement('p', { id: 'login-screen' }, 'Login screen') }),
])
const caseName = new URLSearchParams(location.search).get('case')
const initial = caseName === 'table' ? '/table' : caseName === 'error' ? '/error' : caseName === 'marker' ? '/marker' : '/redirect'
const router = createRouter({ routeTree, history: createMemoryHistory({ initialEntries: [initial] }), defaultPreload: false })
window.__router = router
createRoot(document.getElementById('root')).render(React.createElement(RouterProvider, { router }))`
      },
      configureServer(vite) {
        vite.middlewares.use('/deferred-section-fixture', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/deferred-section-entry.jsx"></script>`)
        })
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const page = await browser.newPage({ viewport: VIEWPORT })
    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/deferred-section-fixture`)
    await page.locator('#login-screen').waitFor({ state: 'visible', timeout: 5000 })
    expect(await page.evaluate(() => window.__router.state.location.pathname)).toBe('/login')
    expect(await page.evaluate(() => window.__router.state.location.searchStr)).toContain('return_to=%2Fworkspaces%2F1')
    expect(await page.locator('[role="alert"]').count()).toBe(0)

    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/deferred-section-fixture?case=marker`)
    await page.locator('#login-screen').waitFor({ state: 'visible', timeout: 5000 })
    expect(await page.evaluate(() => window.__router.state.location.pathname)).toBe('/login')
    expect(await page.evaluate(() => window.__router.state.location.searchStr)).toContain('return_to=%2Fworkspaces%2F9')
    expect(await page.locator('[role="alert"]').count()).toBe(0)

    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/deferred-section-fixture?case=error`)
    await page.getByRole('alert').waitFor({ state: 'visible', timeout: 5000 })
    expect(await page.getByRole('alert').innerText()).toContain('Section could not be loaded.')
    expect(await page.getByText('recovered').count()).toBe(0)
    await page.getByLabel('Draft').fill('unsaved')
    await page.getByRole('button', { name: 'Try again' }).click()
    await page.getByText('recovered').waitFor({ state: 'visible', timeout: 5000 })
    expect(await page.getByLabel('Draft').inputValue()).toBe('unsaved')
    expect(await page.getByRole('status').allTextContents()).toEqual(['Section loaded.'])
    expect(await page.locator('[role="alert"]').count()).toBe(0)
    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/deferred-section-fixture?case=table`)
    await page.getByRole('button', { name: 'Try again' }).click({ timeout: 3000 })
    await page.getByText('Table ready').waitFor({ timeout: 3000 })
    expect(await page.evaluate(() => window.reads)).toEqual({ root: 1, child: 2 })
    await page.close()
  } finally {
    await browser?.close()
    await server.close()
    rmSync(cacheDir, { recursive: true, force: true })
  }
}, 20000)

for (const [status, message, role] of [
  ['empty', 'No records yet.', 'status'],
  ['noMatches', 'No matches.', 'status'],
  ['denied', 'do not have access', 'alert'],
  [404, 'no longer available', 'alert'],
  ['not-found', 'no longer available', 'alert'],
  ['failed', 'Failed read', 'alert'],
]) {
  test(`deferred ${status} replaces stale data and announces once`, async () => {
    const promise = defer(Promise.resolve({ status, label: 'private data' }))
    await promise
    const { html } = await streamComponent(createElement(DeferredSection, {
      promise, retry: () => promise, errorMessage: 'Failed read', retryLabel: 'Retry',
      readState: (result) => ['empty', 'noMatches', 'failed'].includes(result.status) ? result.status : undefined,
    }, result => result.label)).done
    expect(html).toContain(message)
    expect(html).not.toContain('private data')
    expect(html.match(/role="(alert|status)"/g)).toEqual([`role="${role}"`])
    expect(html.includes('Retry')).toBe(status === 'failed')
  })
}
