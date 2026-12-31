import { beforeEach, expect, mock, test } from 'bun:test'
import { PassThrough } from 'node:stream'
import { createElement, forwardRef } from 'react'
import { renderToPipeableStream, renderToStaticMarkup } from 'react-dom/server'
import * as routerActual from '@tanstack/react-router'

mock.module('../../../lib/locale', () => ({
  withCommonLabels: (en, es = {}) => ({
    en: {
      denied: 'Workspace not available',
      deniedBody: 'This workspace is not available with your current permissions.',
      home: 'Home',
      ...en,
    },
    es: {
      denied: 'Espacio de trabajo no disponible',
      deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
      home: 'Inicio',
      ...en,
      ...es,
    },
  }),
  useLabels: (labels) => labels.en,
  useLocale: () => 'en',
}))

mock.module('../../../server/workspace-home', () => ({
  workspaceHomeOptions: (query) => ({ queryKey: ['workspace-home', { workspaceId: query.workspaceId }] }),
  loadWorkspaceHomeExtras: async ({ data }) => {
    extraCalls.push(data.workspaceId)
    return extrasHandler(data.workspaceId)
  },
}))

let rootData = { shell: { user: { displayName: 'Ada Lovelace' } } }
function resolveHref(to, params) {
  if (typeof to !== 'string') return undefined
  return to.replace(/\$([A-Za-z0-9_]+)/g, (_, key) => encodeURIComponent(String(params?.[key] ?? `$${key}`)))
}

mock.module('@tanstack/react-router', () => ({
  ...routerActual,
  getRouteApi: () => ({ useLoaderData: () => rootData }),
  Link: forwardRef(function Link({ to, params, search, hash, children, ...rest }, ref) {
    const href = resolveHref(to, params) + (search ? routerActual.defaultStringifySearch(search) : '') + (hash ? '#' + hash : '')
    return createElement('a', { ...rest, href, ref }, children)
  }),
}))

const { Route, WorkspaceHomeContent, WorkspaceHomePending } = await import('./index.tsx')

let extraCalls = []
let extrasHandler = async () => ({ status: 'denied' })
let queryCalls = []
let coreHandler = async () => ({ status: 'denied' })

function gate() {
  let resolve
  let reject
  const promise = new Promise((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

function coreHome(overrides = {}) {
  return {
    actionsAvailable: true,
    activity: [{
      clientId: 'client-1',
      clientName: 'Acme Clinic',
      createdAt: '2026-12-20T10:00:00Z',
      engagementId: 'eng-1',
      engagementName: 'Retainer',
      fromStageName: 'Discovery',
      kind: 'client_timeline',
      text: 'Client check-in call',
      toStageName: 'Discovery',
      type: 'note',
    }],
    activityAvailable: true,
    dueActions: [{
      clientId: 'client-1',
      clientName: 'Acme Clinic',
      dueDate: '2026-12-20',
      engagementId: 'eng-1',
      engagementName: 'Retainer',
      overdue: true,
      text: 'Send proposal',
    }],
    overdueCount: 1,
    permissions: ['clients:read', 'engagements:read'],
    stages: [{ id: 'stage-1', name: 'Discovery', count: 2 }],
    stagesAvailable: true,
    todayCount: 0,
    workspaceId: 7,
    workspaceName: 'Alpha Studio',
    ...overrides,
  }
}

function loaderContext() {
  return {
    queryClient: {
      query: (options) => {
        queryCalls.push(options)
        return coreHandler(options)
      },
    },
  }
}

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
    out.on('end', () => resolve({ html, errors }))
    out.on('error', reject)
  })
  const stream = renderToPipeableStream(element, {
    onShellReady() { stream.pipe(out) },
    onError(error) { errors.push(String(error)) },
    onShellError(error) { out.destroy(error) },
  })
  return { done, getHtml: () => html, errors }
}

async function waitFor(check, message) {
  for (let i = 0; i < 200; i += 1) {
    if (check()) return
    await new Promise((resolve) => setTimeout(resolve, 5))
  }
  throw new Error(message)
}

beforeEach(() => {
  extraCalls = []
  queryCalls = []
  extrasHandler = async () => ({ status: 'denied' })
  coreHandler = async () => ({ status: 'denied' })
})

test('loader awaits only core home and defers extras without blocking', async () => {
  const coreGate = gate()
  const extrasGate = gate()
  coreHandler = () => coreGate.promise
  extrasHandler = () => extrasGate.promise

  const loading = Route.options.loader({ params: { workspaceId: '7' }, context: loaderContext() })
  await Promise.resolve()
  await Promise.resolve()
  expect(queryCalls).toHaveLength(1)
  expect(extraCalls).toEqual([])

  coreGate.resolve({ status: 'ok', home: coreHome() })
  const outcome = await Promise.race([
    loading.then((loaded) => ({ loaded })),
    new Promise((resolve) => setTimeout(() => resolve({ pending: true }), 100)),
  ])
  expect(outcome.pending).toBeUndefined()
  const loaded = outcome.loaded
  expect(loaded.status).toBe('ok')
  expect(loaded.home.workspaceName).toBe('Alpha Studio')
  expect(extraCalls).toEqual([7])

  let extrasSettled = false
  void loaded.extras.then(() => { extrasSettled = true })
  await Promise.resolve()
  await Promise.resolve()
  expect(extrasSettled).toBe(false)

  const extras = {
    clientCount: 2,
    engagementCount: 3,
    fileCount: 4,
    moneyMonth: { netMinor: 1250, currency: 'USD', decimals: 2 },
    nextBooking: null,
  }
  extrasGate.resolve({ status: 'ok', data: extras })
  expect(await loaded.extras).toEqual({ status: 'ok', data: extras })
})

test('loader never starts extras for signed-out, denied, invalid, or failed core home', async () => {
  const signedOut = gate()
  coreHandler = () => signedOut.promise
  const signedOutLoading = Route.options.loader({ params: { workspaceId: '7' }, context: loaderContext() })
  signedOut.resolve({ status: 'signed-out' })
  const signedOutData = await signedOutLoading
  expect(signedOutData.status).toBe('signed-out')
  expect(await signedOutData.extras).toEqual({ status: 'denied' })
  expect(extraCalls).toEqual([])

  const denied = gate()
  coreHandler = () => denied.promise
  const deniedLoading = Route.options.loader({ params: { workspaceId: '7' }, context: loaderContext() })
  denied.resolve({ status: 'denied' })
  const deniedData = await deniedLoading
  expect(deniedData.status).toBe('denied')
  expect(await deniedData.extras).toEqual({ status: 'denied' })
  expect(extraCalls).toEqual([])

  queryCalls = []
  const invalid = await Route.options.loader({ params: { workspaceId: 'not-a-number' }, context: loaderContext() })
  expect(invalid.status).toBe('denied')
  expect(queryCalls).toEqual([])
  expect(extraCalls).toEqual([])

  const failed = gate()
  coreHandler = () => failed.promise
  const failedLoading = Route.options.loader({ params: { workspaceId: '7' }, context: loaderContext() })
  failed.reject(new Error('core home unavailable'))
  await expect(failedLoading).rejects.toThrow('core home unavailable')
  expect(extraCalls).toEqual([])
})

test('route pending is home-shaped inside the AppShell without shell landmarks', () => {
  expect(Route.options.pendingComponent).toBe(WorkspaceHomePending)
  const html = renderToStaticMarkup(createElement(WorkspaceHomePending))
  expect(html).toContain('role="status"')
  expect(html).toContain('aria-busy="true"')
  expect(html).toContain('Loading home')
  expect(html).toContain('animate-pulse')
  expect(html).not.toContain('<main')
  expect(html).not.toContain('<aside')
  expect(html).not.toContain('<header')
})

test('a quiet dashboard offers one create link only to engagement creators', async () => {
  for (const canCreate of [true, false]) {
    const permissions = canCreate ? ['engagements:read', 'engagements:create'] : ['engagements:read']
    const { html, errors } = await streamComponent(createElement(WorkspaceHomeContent, {
      data: { status: 'ok', home: coreHome({ permissions, dueActions: [] }) },
      extras: routerActual.defer(Promise.resolve({
        status: 'ok', data: { engagementCount: 5, clientCount: 2, fileCount: 1, nextBooking: null },
      })),
    })).done
    expect(errors).toEqual([])
    expect(html).not.toContain('Create your first engagement')
    expect(html.includes('id="home-next-up"')).toBe(canCreate)
    expect(html.match(/href="\/workspaces\/7\/engagements\/new"/g) ?? []).toHaveLength(canCreate ? 1 : 0)
  }
})

test('core home streams immediately while extras show skeletons then fill', async () => {
  const extrasGate = gate()
  const extras = {
    clientCount: 37,
    engagementCount: 5,
    fileCount: 44,
    moneyMonth: { netMinor: 98765, currency: 'USD', decimals: 2 },
    nextBooking: {
      id: 'booking_812',
      title: 'Booking Alpha',
      startInput: '2026-12-24T09:00',
      endLabel: '10:00',
      resourceName: 'Room A',
    },
  }
  const { done, getHtml } = streamComponent(createElement(WorkspaceHomeContent, {
    data: { status: 'ok', home: coreHome() },
    extras: routerActual.defer(extrasGate.promise),
  }))

  await waitFor(() => getHtml().includes('Loading dashboard details'), 'extras skeleton was not streamed with core home')
  const shell = getHtml()
  expect(shell).toContain('Alpha Studio')
  expect(shell).toContain('Send proposal')
  expect(shell).toContain('Discovery')
  expect(shell).toContain('Client check-in call')
  expect(shell).toContain('role="status"')
  expect(shell).toContain('aria-busy="true"')
  expect(shell).not.toContain('Booking Alpha')
  expect(shell).not.toContain('987')
  expect(shell).toContain('Alpha Studio')
  expect(shell).toContain('h-4 w-24 animate-pulse')
  expect(shell).not.toContain('37 clients')

  extrasGate.resolve({ status: 'ok', data: extras })
  const result = await done
  expect(result.html).toContain('Alpha Studio')
  expect(result.html).toContain('37 clients')
  expect(result.html).toContain('37')
  expect(result.html).toContain('44')
  expect(result.html).toContain('USD')
  expect(result.html).toContain('Booking Alpha')
  expect(result.html).toContain('/scheduling?booking=booking_812#booking-booking_812')
  expect(result.html).toContain('/scheduling"')
})

test('extras rejection leaves core home rendered', async () => {
  const extrasGate = gate()
  const { done, getHtml } = streamComponent(createElement(WorkspaceHomeContent, {
    data: { status: 'ok', home: coreHome() },
    extras: routerActual.defer(extrasGate.promise),
  }))

  await waitFor(() => getHtml().includes('Loading dashboard details'), 'extras skeleton was not streamed')
  extrasGate.reject(new Error('extras unavailable'))
  const result = await done
  expect(result.html).toContain('Alpha Studio')
  expect(result.html).toContain('Send proposal')
  expect(result.html).toContain('Discovery')
  expect(result.html).toContain('Client check-in call')
  expect(result.html).toContain('Loading dashboard details')
  expect(result.html).toContain('2 open engagements')
  expect(result.html).not.toContain('clients ·')
})

test('deferred extras signed-out becomes a login redirect marker', async () => {
  coreHandler = async () => ({ status: 'ok', home: coreHome() })
  extrasHandler = async () => ({ status: 'signed-out' })
  const loaded = await Route.options.loader({ params: { workspaceId: '7' }, context: loaderContext() })
  expect(loaded.status).toBe('ok')
  expect(extraCalls).toEqual([7])
  expect(await loaded.extras).toEqual({
    __deferredRedirect: true,
    href: '/login?return_to=%2Fworkspaces%2F7',
  })
})

test('signed-out and denied core states keep their fallback screens', () => {
  const signedOut = renderToStaticMarkup(createElement(WorkspaceHomeContent, {
    data: { status: 'signed-out' },
    extras: Promise.resolve({ status: 'denied' }),
  }))
  expect(signedOut).toContain('Sign in to view this workspace.')
  expect(signedOut).not.toContain('Alpha Studio')

  const denied = renderToStaticMarkup(createElement(WorkspaceHomeContent, {
    data: { status: 'denied' },
    extras: Promise.resolve({ status: 'denied' }),
  }))
  expect(denied).toContain('Workspace not available')
})
