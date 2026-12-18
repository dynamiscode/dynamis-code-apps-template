import { afterAll, beforeAll, expect, mock, test } from 'bun:test'
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { launch, signIn } from './browser-smoke.mjs'

let requestCookies = {}
let origin
let fixture
let child
let browser
let page
let resolveReferences

// Execute the real middleware and server function without starting a second
// TanStack server. The request context alone is supplied by the test.
mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: (handler) => handler,
  createMiddleware: () => ({ server: (handler) => handler }),
  createServerFn: () => {
    let middleware = []
    const chain = {
      middleware: (items) => { middleware = items; return chain },
      validator: () => chain,
      handler: (handler) => async ({ data }) => {
        let context = {}
        for (const run of middleware) await run({ next: async (result) => { context = { ...context, ...result.context } } })
        return handler({ data, context })
      },
    }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => requestCookies,
  getRequestHeader: (name) => name === 'origin' ? origin : undefined,
  setResponseHeader: () => {},
  deleteCookie: (name) => { delete requestCookies[name] },
}))
mock.module('@tanstack/react-query', () => ({ queryOptions: (options) => options }))

beforeAll(async () => {
  const script = fileURLToPath(new URL('../scripts/table-browser-fixture.mjs', import.meta.url))
  child = spawn('node', [script], { stdio: ['ignore', 'ignore', 'pipe', 'ipc'] })
  let errors = ''
  child.stderr.on('data', (chunk) => { errors += chunk })
  fixture = await new Promise((resolve, reject) => {
    child.once('message', resolve)
    child.once('error', reject)
    child.once('exit', (code) => reject(new Error(`Fixture exited (${code}): ${errors}`)))
  })
  origin = fixture.origin
  process.env.PRIVATE_UI_API_URL = fixture.backend
  process.env.PRIVATE_UI_SERVICE_CREDENTIAL = fixture.credential
  process.env.PUBLIC_ORIGIN = origin
  ;({ resolveAssistantReferences: resolveReferences } = await import('./src/server/assistant.ts'))
  const launched = await launch()
  browser = launched.browser
  page = launched.page
  await page.goto(`${origin}/login`)
  await signIn(page, 'owner@table.invalid', 'table-fixture-password')
  await page.waitForURL((url) => url.pathname !== '/login')
  requestCookies = Object.fromEntries((await page.context().cookies()).map(({ name, value }) => [name, value]))
}, 120000)

afterAll(async () => {
  await browser?.close()
  if (child?.pid && child.exitCode === null && child.signalCode === null) {
    const exited = new Promise((resolve) => child.once('exit', resolve))
    child.kill('SIGTERM')
    await exited
  }
}, 30000)

test('assistant references cross real session, CSRF and private API boundaries', async () => {
  const validCookies = { ...requestCookies }
  const input = { workspaceId: fixture.workspaceId, csrf: validCookies.csrf, references: [] }
  const valid = await resolveReferences({ data: input })
  expect(valid.status).toBe(200)
  expect(valid.references).toEqual([])

  const invalidCsrf = await resolveReferences({ data: { ...input, csrf: 'invalid-csrf' } })
  expect(invalidCsrf.status).toBe(403)
  expect(invalidCsrf.references).toBeNull()

  requestCookies = { ...validCookies, session: 'invalid-session' }
  const invalidSession = await resolveReferences({ data: input })
  expect(invalidSession.status).toBe(401)
  expect(invalidSession.references).toBeNull()
  requestCookies = validCookies

  const unauthorized = await fetch(`${fixture.backend}/_internal/ui/v1/workspaces/${fixture.workspaceId}/assistant/references/resolve`, {
    method: 'POST',
    headers: { Authorization: 'Bearer invalid-credential', Cookie: `session=${validCookies.session}`, Origin: origin, 'X-CSRF-Token': input.csrf, 'Content-Type': 'application/json' },
    body: JSON.stringify({ references: [] }),
  })
  expect(unauthorized.status).toBe(401)
})

test('engagement notes survive edit, save and reopen with formatting', async () => {
  await page.goto(`${origin}/workspaces/${fixture.workspaceId}/engagements`)
  const actions = page.getByRole('button', { name: /^More actions: Fixture engagement \d+$/ }).first()
  await actions.waitFor()
  await page.waitForFunction(() => {
    const button = document.querySelector('button[aria-label^="More actions: Fixture engagement "]')
    const key = button && Object.keys(button).find((name) => name.startsWith('__reactProps$'))
    return Boolean(key && typeof button[key].onClick === 'function')
  })
  await actions.click()
  await page.getByRole('menuitem', { name: 'Open', exact: true }).click()
  await page.getByRole('button', { name: 'Edit notes', exact: true }).click()
  const editor = page.locator('textarea[aria-label="Notes"]:visible')
  const notes = '# Meeting\n\nDiscuss **important** terms with [Acme](https://example.com).\n\n- [x] Signed\n- [ ] Follow up'
  await editor.fill(notes)
  await page.getByRole('button', { name: 'Save notes', exact: true }).click()
  await page.getByText('Engagement saved.', { exact: true }).waitFor()
  await page.reload()
  const section = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Notes', exact: true }) })
  await section.getByRole('heading', { name: 'Meeting', exact: true }).waitFor()
  expect(await section.locator('strong').innerText()).toBe('important')
  expect(await section.getByRole('link', { name: 'Acme' }).getAttribute('href')).toBe('https://example.com')
  expect(await section.locator('input[type="checkbox"]:checked').count()).toBe(1)
  const editNotes = section.getByRole('button', { name: 'Edit notes', exact: true })
  await page.waitForFunction((button) => {
    const key = Object.keys(button).find((name) => name.startsWith('__reactProps$'))
    return Boolean(key && typeof button[key].onClick === 'function')
  }, await editNotes.elementHandle())
  await editNotes.click()
  expect(await page.locator('textarea[aria-label="Notes"]:visible').inputValue()).toBe(notes)
}, 30000)
