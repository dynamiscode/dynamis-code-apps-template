import { afterAll, beforeEach, expect, mock, test } from 'bun:test'

process.env.PRIVATE_UI_API_URL = 'http://127.0.0.1:8080'
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'test-service-credential'
process.env.PUBLIC_ORIGIN = 'http://127.0.0.1:5173'

const context = { session: 'session', origin: undefined, requestId: 'request-1' }
let cleared = 0
let requests = []
let fetchHandler

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => {
    const chain = {
      middleware: () => chain,
      validator: () => chain,
      handler: (fn) => (input) => fn({ context, ...input }),
    }
    return chain
  },
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => { cleared += 1 } }))

const originalFetch = globalThis.fetch
globalThis.fetch = async (url, init) => {
  const parsed = new URL(url)
  requests.push({ path: parsed.pathname, method: init?.method })
  return fetchHandler(parsed, init)
}

const { loadWorkspaceHome, loadWorkspaceHomeExtras, workspaceHomeOptions } = await import('./workspace-home.ts')

function gate() {
  let resolve
  let reject
  const promise = new Promise((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

const home = {
  actionsAvailable: true,
  activity: [],
  activityAvailable: true,
  dueActions: [],
  overdueCount: 0,
  permissions: ['clients:read'],
  stages: [],
  stagesAvailable: true,
  todayCount: 0,
  workspaceId: 7,
  workspaceName: 'Alpha',
}
const extras = {
  clientCount: 2,
  engagementCount: 3,
  fileCount: 4,
  moneyMonth: { netMinor: 1250, currency: 'USD', decimals: 2 },
  nextBooking: null,
}

beforeEach(() => {
  cleared = 0
  requests = []
  fetchHandler = undefined
})

test('workspaceHomeOptions fetches only the core home endpoint', async () => {
  fetchHandler = () => Response.json(home)
  const options = workspaceHomeOptions({ workspaceId: 7 })
  const result = await options.queryFn()

  expect(requests).toEqual([{ path: '/_internal/ui/v1/workspaces/7/home', method: 'GET' }])
  expect(options.select(result)).toEqual({ status: 'ok', home })
})

test('loadWorkspaceHome resolves core home without requesting extras', async () => {
  const homeGate = gate()
  fetchHandler = () => homeGate.promise
  const loading = loadWorkspaceHome({ data: { workspaceId: 7 }, context })
  let settled = false
  void loading.then(() => { settled = true })
  await Promise.resolve()
  await Promise.resolve()

  expect(settled).toBe(false)
  expect(requests).toEqual([{ path: '/_internal/ui/v1/workspaces/7/home', method: 'GET' }])

  homeGate.resolve(Response.json(home))
  expect(await loading).toEqual({ status: 'ok', home })
  expect(requests).toEqual([{ path: '/_internal/ui/v1/workspaces/7/home', method: 'GET' }])
  expect(cleared).toBe(0)
})

test('loadWorkspaceHome preserves signed-out and denied results', async () => {
  fetchHandler = () => new Response(null, { status: 401 })
  expect(await loadWorkspaceHome({ data: { workspaceId: 7 }, context })).toEqual({ status: 'signed-out' })
  expect(cleared).toBe(1)

  cleared = 0
  fetchHandler = () => new Response(null, { status: 403 })
  expect(await loadWorkspaceHome({ data: { workspaceId: 7 }, context })).toEqual({ status: 'denied' })
  expect(cleared).toBe(0)
})

test('loadWorkspaceHome propagates unexpected core failures', async () => {
  fetchHandler = () => new Response(null, { status: 500 })
  await expect(loadWorkspaceHome({ data: { workspaceId: 7 }, context })).rejects.toThrow('Unable to load workspace home')
})

test('loadWorkspaceHomeExtras calls the bounded extras endpoint', async () => {
  fetchHandler = () => Response.json(extras)
  expect(await loadWorkspaceHomeExtras({ data: { workspaceId: 7 }, context })).toEqual({ status: 'ok', data: extras })
  expect(requests).toEqual([{ path: '/_internal/ui/v1/workspaces/7/home/extras', method: 'GET' }])
  expect(cleared).toBe(0)
})

test('loadWorkspaceHomeExtras preserves signed-out and denied results', async () => {
  fetchHandler = () => new Response(null, { status: 401 })
  expect(await loadWorkspaceHomeExtras({ data: { workspaceId: 7 }, context })).toEqual({ status: 'signed-out' })
  expect(cleared).toBe(1)

  cleared = 0
  for (const status of [403, 404]) {
    fetchHandler = () => new Response(null, { status })
    expect(await loadWorkspaceHomeExtras({ data: { workspaceId: 7 }, context })).toEqual({ status: 'denied' })
    expect(cleared).toBe(0)
  }
})

test('loadWorkspaceHomeExtras propagates unexpected failures', async () => {
  fetchHandler = () => new Response(null, { status: 500 })
  await expect(loadWorkspaceHomeExtras({ data: { workspaceId: 7 }, context })).rejects.toThrow(
    'Unable to load workspace home extras',
  )
})

afterAll(() => { globalThis.fetch = originalFetch })
