import { expect, mock, test } from 'bun:test'
import { mkdtempSync, rmSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'

mock.module('@tanstack/react-router', () => ({
  createFileRoute: () => (options) => options,
  getRouteApi: () => ({}),
  useNavigate: () => () => {},
  useHydrated: () => true,
  Link: () => null,
  redirect: (options) => options,
}))
mock.module('../server/shell', () => ({ loadShellContext: async () => ({ shell: null, locale: 'en' }) }))
mock.module('../server/sign-in', () => ({
  loadSignInContext: async () => ({ oidcProviders: [], setupAvailable: false, returnTo: '/' }),
  signIn: async () => ({ outcome: 'signed_in', returnTo: '/' }),
}))

const { completeSignIn } = await import('./login.tsx')

function recordHandlers() {
  const calls = []
  const errors = []
  return {
    calls,
    errors,
    handlers: {
      navigate: (href) => calls.push(['navigate', href]),
      clearQueryCache: () => calls.push(['clear']),
      setError: (message) => errors.push(message),
      invalidCredentials: 'invalid',
      unavailable: 'unavailable',
    },
  }
}

test('completeSignIn clears the cache then client-navigates to the safe return target', async () => {
  const { handlers, calls, errors } = recordHandlers()
  const handedOff = await completeSignIn(
    async () => ({ outcome: 'signed_in', returnTo: '/workspaces/7/clients?tab=1' }),
    handlers,
  )

  expect(handedOff).toBe(true)
  expect(calls).toEqual([['clear'], ['navigate', '/workspaces/7/clients?tab=1']])
  expect(errors).toEqual([])
})

test('completeSignIn rejects off-site return targets before navigating', async () => {
  const { handlers, calls } = recordHandlers()
  await completeSignIn(async () => ({ outcome: 'signed_in', returnTo: 'https://example.com/takeover' }), handlers)
  expect(calls).toEqual([['clear'], ['navigate', '/']])
})

test('completeSignIn client-navigates to mfa with the encoded return target', async () => {
  const { handlers, calls } = recordHandlers()
  const handedOff = await completeSignIn(
    async () => ({ outcome: 'mfa_required', returnTo: '/workspaces/7?x=1' }),
    handlers,
  )

  expect(handedOff).toBe(true)
  expect(calls).toEqual([['navigate', '/mfa?return_to=%2Fworkspaces%2F7%3Fx%3D1']])
})

test('completeSignIn times out with the unavailable message and ignores a late response', async () => {
  const { handlers, calls, errors } = recordHandlers()
  let resolveRequest
  const request = new Promise((resolve) => { resolveRequest = resolve })

  const handedOff = await completeSignIn(() => request, handlers, 10)

  expect(handedOff).toBe(false)
  expect(errors).toEqual(['unavailable'])
  expect(calls).toEqual([])

  resolveRequest({ outcome: 'signed_in', returnTo: '/late' })
  await new Promise((resolve) => setTimeout(resolve, 0))

  expect(calls).toEqual([])
  expect(errors).toEqual(['unavailable'])
})

test('completeSignIn reports network failures as unavailable', async () => {
  const { handlers, calls, errors } = recordHandlers()
  const handedOff = await completeSignIn(async () => { throw new Error('network') }, handlers)

  expect(handedOff).toBe(false)
  expect(errors).toEqual(['unavailable'])
  expect(calls).toEqual([])
})

const routerMock = `
import React from 'react'
export function createFileRoute() {
  return (options) => ({ ...options, useLoaderData: () => window.__loginData })
}
export const useHydrated = () => true
export function useNavigate() {
  return (options) => {
    window.__navigateCalls = window.__navigateCalls || []
    window.__navigateCalls.push(options)
  }
}
export function Link({ children, to, ...props }) {
  return React.createElement('a', { ...props, href: typeof to === 'string' ? to : undefined }, children)
}
export function redirect(options) { return options }
export function getRouteApi() { return {} }
`

const queryMock = `
export function useQueryClient() {
  return { clear: () => { window.__queryClears = (window.__queryClears || 0) + 1 } }
}
`

const signInMock = `
export async function loadSignInContext() { return { oidcProviders: [], setupAvailable: false, returnTo: '/' } }
export async function signIn(input) {
  window.__signInCalls = window.__signInCalls || []
  window.__signInCalls.push(input.data)
  const index = window.__signInCalls.length - 1
  const script = window.__fixture.script
  const step = script[Math.min(index, script.length - 1)]
  if (step.type === 'resolve') return step.result
  window.__pendingSignIn = window.__pendingSignIn || []
  return new Promise((resolve) => { window.__pendingSignIn.push(resolve) })
}
`

const passwordInputMock = `
import React from 'react'
export function PasswordInput({ toggleLabel, ...props }) {
  return React.createElement('input', { ...props, type: 'password' })
}
`

const browserTest = async () => {
  const frontend = fileURLToPath(new URL('../../', import.meta.url))
  const component = fileURLToPath(new URL('./login.tsx', import.meta.url))
  const cacheDir = mkdtempSync(path.join(os.tmpdir(), 'login-route-vite-'))
  const server = await createServer({
    configFile: false,
    root: frontend,
    cacheDir,
    optimizeDeps: { include: ['react', 'react-dom/client', '@tanstack/react-form', 'zod', 'class-variance-authority', 'clsx', 'tailwind-merge', 'lucide-react'] },
    server: { host: '127.0.0.1', port: 0, fs: { allow: [frontend] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'login-route-fixture',
      enforce: 'pre',
      resolveId(id, importer) {
        if (id === '@tanstack/react-router') return '\0mock-router'
        if (id === '@tanstack/react-query') return '\0mock-query'
        if (importer === component && id === '../server/sign-in') return '\0mock-sign-in'
        if (importer === component && id === '../server/shell') return '\0mock-shell'
        if (importer === component && id === '../components/ui/password-input') return '\0mock-password-input'
        if (id === '/login-route-entry.jsx') return '\0login-route-entry.jsx'
        return null
      },
      load(id) {
        switch (id) {
          case '\0mock-router': return routerMock
          case '\0mock-query': return queryMock
          case '\0mock-sign-in': return signInMock
          case '\0mock-shell': return 'export async function loadShellContext() { return { shell: null, locale: "en" } }'
          case '\0mock-password-input': return passwordInputMock
          case '\0login-route-entry.jsx': return `import React from 'react'
import { createRoot } from 'react-dom/client'
import { Route } from ${JSON.stringify(`/@fs${component}`)}
createRoot(document.getElementById('root')).render(React.createElement(Route.component))`
          default: return null
        }
      },
      configureServer(vite) {
        vite.middlewares.use('/login-route-fixture', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/login-route-entry.jsx"></script>`)
        })
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const base = `http://127.0.0.1:${server.httpServer.address().port}/login-route-fixture`

    const open = async (fixture) => {
      const page = await browser.newPage({ viewport: VIEWPORT })
      await page.addInitScript((data) => {
        window.__fixture = data
        window.__loginData = {
          oidcProviders: [],
          returnTo: '/workspaces/1',
          mfaEnded: false,
          oidcFailed: false,
          signInError: undefined,
          locale: 'en',
        }
      }, fixture)
      await page.goto(base)
      await page.locator('#email').waitFor({ state: 'visible', timeout: 5000 })
      await page.locator('#email').fill('person@example.com')
      await page.locator('#password').fill('secret')
      return page
    }
    const submit = async (page) => {
      await page.locator('button[type="submit"]').click()
    }

    const signedIn = await open({
      script: [{ type: 'resolve', result: { outcome: 'signed_in', returnTo: '/workspaces/7/clients?tab=1' } }],
    })
    await signedIn.evaluate(() => {
      window.__marker = 'alive'
      // Autofill can replace typed values without dispatching change events.
      document.querySelector('#email').value = 'autofill@example.com'
      document.querySelector('#password').value = 'autofilled'
    })
    await submit(signedIn)
    await signedIn.waitForFunction(() => window.__navigateCalls?.length === 1, null, { timeout: 5000 })
    expect(await signedIn.evaluate(() => window.__navigateCalls)).toEqual([{ href: '/workspaces/7/clients?tab=1' }])
    expect(await signedIn.evaluate(() => window.__queryClears)).toBe(1)
    expect(await signedIn.evaluate(() => window.__marker)).toBe('alive')
    expect(await signedIn.evaluate(() => window.location.pathname)).toBe('/login-route-fixture')
    expect(await signedIn.evaluate(() => {
      const [data] = window.__signInCalls
      return window.__signInCalls.length === 1 && data.email === 'autofill@example.com' &&
        data.password === 'autofilled' && data.returnTo === '/workspaces/1'
    })).toBe(true)
    await signedIn.close()

    const mfa = await open({
      script: [{ type: 'resolve', result: { outcome: 'mfa_required', returnTo: '/workspaces/7?x=1' } }],
    })
    await submit(mfa)
    await mfa.waitForFunction(() => window.__navigateCalls?.length === 1, null, { timeout: 5000 })
    expect(await mfa.evaluate(() => window.__navigateCalls)).toEqual([
      { href: '/mfa?return_to=%2Fworkspaces%2F7%3Fx%3D1' },
    ])
    expect(await mfa.evaluate(() => window.location.pathname)).toBe('/login-route-fixture')
    await mfa.close()

    const duplicate = await open({ script: [{ type: 'deferred' }] })
    await submit(duplicate)
    await duplicate.waitForFunction(() => window.__signInCalls?.length === 1, null, { timeout: 5000 })
    expect(await duplicate.locator('button[type="submit"]').isDisabled()).toBe(true)
    await duplicate.evaluate(() => {
      const form = document.querySelector('form')
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })
    await duplicate.waitForTimeout(100)
    expect(await duplicate.evaluate(() => window.__signInCalls.length)).toBe(1)
    await duplicate.evaluate(() => window.__pendingSignIn[0]({ outcome: 'signed_in', returnTo: '/workspaces/3' }))
    await duplicate.waitForFunction(() => window.__navigateCalls?.length === 1, null, { timeout: 5000 })
    expect(await duplicate.evaluate(() => window.__navigateCalls)).toEqual([{ href: '/workspaces/3' }])
    await duplicate.close()

    const timeout = await open({
      script: [
        { type: 'deferred' },
        { type: 'resolve', result: { outcome: 'signed_in', returnTo: '/workspaces/9' } },
      ],
    })
    await timeout.evaluate(() => { window.__marker = 'alive' })
    await submit(timeout)
    await timeout.getByRole('alert').waitFor({ state: 'visible', timeout: 15000 })
    expect(await timeout.getByRole('alert').innerText()).toContain('Unable to sign in. Please try again.')
    expect(await timeout.evaluate(() => window.__signInCalls.length)).toBe(1)
    await timeout.waitForFunction(() => !document.querySelector('button[type="submit"]').disabled, null, { timeout: 5000 })
    await timeout.evaluate(() => window.__pendingSignIn[0]({ outcome: 'signed_in', returnTo: '/late' }))
    await timeout.waitForTimeout(100)
    expect(await timeout.evaluate(() => window.__navigateCalls ?? [])).toEqual([])
    expect(await timeout.evaluate(() => window.__queryClears ?? 0)).toBe(0)
    expect(await timeout.evaluate(() => window.__marker)).toBe('alive')
    expect(await timeout.getByRole('alert').innerText()).toContain('Unable to sign in. Please try again.')
    await submit(timeout)
    await timeout.waitForFunction(() => window.__navigateCalls?.length === 1, null, { timeout: 5000 })
    expect(await timeout.evaluate(() => window.__navigateCalls)).toEqual([{ href: '/workspaces/9' }])
    expect(await timeout.evaluate(() => window.__signInCalls.length)).toBe(2)
    await timeout.close()
  } finally {
    await browser?.close()
    await server.close()
    rmSync(cacheDir, { recursive: true, force: true })
  }
}

test('login route navigates client-side, guards duplicate submits, and recovers from timeout', browserTest, 30000)
