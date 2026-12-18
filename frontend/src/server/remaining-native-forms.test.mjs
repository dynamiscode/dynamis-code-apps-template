import { beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
const state = {
  workspaceCreateStatus: 201,
  allowanceReview: false,
  attestStatus: 201,
  deletionStatus: 200,
  deletionCode: '',
  stageStatus: 201,
  stageCode: '',
  labelStatus: 200,
  terminologyStatus: 200,
  clientStatus: 200,
  clientCode: '',
  clientFields: undefined,
  reorderMode: 'ok',
  archiveStatus: 200,
}

const problem = (status, code, extra = {}) => Response.json({ code, detail: 'Problem', ...extra }, { status })

process.env.PUBLIC_ORIGIN = 'https://example.test'

mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: (handler) => handler,
  createMiddleware: () => ({ server: () => ({}) }),
  createServerFn: () => {
    const chain = {
      middleware: () => chain,
      validator: () => chain,
      handler: (fn) => fn,
    }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => cookies,
  getRequestHeader: () => undefined,
  setResponseHeader: () => undefined,
}))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./private-ui', () => {
  const mocked = {
  publicOrigin: 'https://example.test',
  secureCookies: true,
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  setupCsrfCookieName: '__Host-setup-csrf',
  mfaChallengeCookieName: '__Host-mfa-challenge',
  mfaCsrfCookieName: '__Host-mfa-csrf',
  invitationHandoffCookieName: '__Host-invitation-handoff',
  invitationHandoffBindingCookieName: '__Host-invitation-handoff-binding',
  managedInvitationHandoffCookieName: '__Host-managed_invitation_handoff',
  managedInvitationBindingCookieName: '__Host-managed_invitation_binding',
  oidcFlowCookieName: 'oidc_flow',
  oidcBrowserCookieName: 'oidc_browser',
  oidcStateCookieName: 'oidc_state',
  oidcVerifierCookieName: 'oidc_verifier',
  oidcNonceCookieName: 'oidc_nonce',
  oidcReturnCookieName: 'oidc_return',
  ownershipReauthCookieName: 'ownership_reauth',
  oidcFlowCookieNames: ['oidc_flow', 'oidc_browser', 'oidc_state', 'oidc_verifier', 'oidc_nonce', 'oidc_return'],
  readProblem: async (response) => response.clone().json().catch(() => undefined),
  clearSessionOn401: (response, clear) => { if (response?.status !== 401) return false; clear(); return true },
  loadPrivateGet: async (fetchResponse, options) => {
    const response = await fetchResponse()
    if (response.status === 401) {
      options.onUnauthorized()
      return { status: 'signed-out' }
    }
    if (options.deniedStatuses?.includes(response.status)) return { status: 'denied' }
    if (options.mapNotFound && response.status === 404) return { status: 'not-found' }
    if (!response.ok) {
      const problem = response.headers.get('content-type')?.split(';', 1)[0] === 'application/problem+json' ? await response.clone().json().catch(() => undefined) : undefined
      throw new Error(problem?.detail ?? options.errorMessage)
    }
    return { status: 'ok', data: await response.json() }
  },
  privateMutation: async (fetchResponse, options) => {
    const response = await fetchResponse()
    if (response.status === 401) options.onUnauthorized()
    if (!response.ok) {
      const problem = response.headers.get('content-type')?.split(';', 1)[0] === 'application/problem+json' ? await response.clone().json().catch(() => undefined) : undefined
      return { status: response.status, result: null, problem: problem ?? null }
    }
    return { status: response.status, result: await response.json(), problem: null }
  },
  peekAvailable: async (fetchResponse, onUnauthorized) => {
    try {
      const response = await fetchResponse()
      if (response.status === 401) onUnauthorized?.()
      if (!response.ok) return { available: true }
      const result = await response.json().catch(() => null)
      return { available: result?.available !== false }
    } catch {
      return { available: true }
    }
  },
  privateUIFetch: async (request) => {
    calls.push(request)
    const { path, method } = request
    if (path === '/_internal/ui/v1/workspaces' && method === 'POST') {
      return state.workspaceCreateStatus === 201 ? Response.json({ workspaceId: 42 }, { status: 201 }) : problem(state.workspaceCreateStatus, 'workspace-create-denied')
    }
    if (path.startsWith('/_internal/ui/v1/admin/workspace-allowances/attest')) {
      return state.attestStatus === 201 ? Response.json({}, { status: 201 }) : problem(state.attestStatus, 'creator-evidence-invalid')
    }
    if (path.startsWith('/_internal/ui/v1/admin/workspace-allowances/') && method === 'PUT') {
      if (state.allowanceReview) return Response.json({ status: 'review-required', account: { userId: 7, email: 'a@example.test', limit: 5, count: 9 }, incomplete: true }, { status: 200 })
      return Response.json({ status: 'saved', account: { userId: 7, email: 'a@example.test', limit: 2, count: 1 }, incomplete: false }, { status: 200 })
    }
    if (path.includes('/settings/deletion/delete') || path.includes('/settings/deletion/schedule') || path.includes('/settings/deletion/cancel')) {
      return state.deletionStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.deletionStatus, state.deletionCode)
    }
    if (path.endsWith('/settings/deletion') && method === 'GET') {
      return Response.json({ workspaceId: 1, workspaceName: 'Workspace One', managerId: 1, managerName: 'Manager', directChildren: [], recoveryDeadline: '2027-01-01T00:00:00Z', scheduledAt: null, consequenceToken: 'fresh-token', affectedControls: [], controlDetails: [] })
    }
     if (path.endsWith('/settings/engagement-stages/label')) {
       return state.labelStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.labelStatus, 'stage-label-invalid')
     }
     if (path.endsWith('/settings/general/terminology') && method === 'PATCH') {
       if (state.terminologyStatus !== 200) return problem(state.terminologyStatus, 'work-item-label-invalid')
       const body = JSON.parse(request.body ?? '{}')
       return Response.json({ workspaceId: 1, workspaceName: 'Workspace One', role: 'owner', locale: 'en', canRead: true, canManage: true, catalogEnabled: false, notificationPreferences: [], workItemLabelsAvailable: true, workItemLabelSingular: body.singularLabel ?? '', workItemLabelPlural: body.pluralLabel ?? '' })
     }
     if (path.startsWith('/_internal/ui/v1/shell-context')) return Response.json({ user: { locale: 'en', theme: 'brand' }, currentWorkspace: { name: 'Workspace One' } })
    if (path.endsWith('/settings/engagement-stages/reorder') && method === 'POST') {
      if (state.reorderMode === 'confirm') return Response.json({ confirmationRequired: true, count: 3 }, { status: 200 })
      if (state.reorderMode === 'stale') return problem(409, 'engagement-stages-stale')
      return Response.json({}, { status: 200 })
    }
    if (path.includes('/settings/engagement-stages/') && path.endsWith('/archive') && method === 'POST') {
      return state.archiveStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.archiveStatus, 'archive-confirmation-required')
    }
    if (path.endsWith('/settings/engagement-stages') && method === 'POST') {
      return state.stageStatus === 201 ? Response.json({}, { status: 201 }) : problem(state.stageStatus, state.stageCode)
    }
    if (path.endsWith('/settings/engagement-stages') && method === 'GET') {
      return Response.json({ workspaceId: 1, label: '', canCreate: true, canUpdate: true, canArchive: true, canManageLabel: true, stages: [{ id: 's1', name: 'Discovery', kind: 'open', archived: false }, { id: 's2', name: 'Proposal', kind: 'open', archived: false }], snapshot: 'snap-fresh' })
    }
    if (path.includes('/clients/') && path.endsWith('/detail') && method === 'GET') {
      return Response.json({
        workspaceId: 1, locale: 'en',
        client: { id: 'c1', displayName: 'Ada', email: 'ada@example.test', phone: '123', notes: 'note', possibleDuplicate: false, version: state.clientVersion, createdAt: '', updatedAt: '' },
        canUpdate: true, canArchive: true, canRestore: true, canManageFields: false, customValuesVisible: true,
        customValues: [{ fieldId: 'f1', label: 'Tier', type: 'single_choice', value: 'basic', displayValue: 'Basic', choices: [{ value: 'basic', label: 'Basic' }, { value: 'pro', label: 'Pro' }] }],
        timeline: [{ id: 't1', type: 'note', channel: '', text: 'first', authorEmail: 'a@example.test', createdAt: '2026-01-01T00:00:00Z' }],
        timelinePage: 1, timelineHasMore: false, engagementsEnabled: false, engagements: [], hasOpenStage: false, canCreateEngagement: false, canReadStages: false,
      })
    }
    if (path.includes('/clients/') && method === 'POST') {
      if (path.endsWith('/timeline')) return state.timelineStatus === 201 ? Response.json({}, { status: 201 }) : problem(state.timelineStatus, 'timeline-invalid', { fields: state.clientFields })
      if (path.endsWith('/archive') || path.endsWith('/unarchive')) return state.archiveStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.archiveStatus, 'client-failure')
      return state.clientStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.clientStatus, state.clientCode, { fields: state.clientFields })
    }
    if (path === '/_internal/ui/v1/intake/check') return Response.json({ available: true, consentText: 'I agree', offerings: state.intakeOfferings ?? [] })
    if (path === '/_internal/ui/v1/intake/submit') {
      return state.intakeSubmitStatus === 200 ? Response.json({}, { status: 200 }) : Response.json({ detail: 'Check the fields', fields: { name: 'Name is required' } }, { status: 422 })
    }
    return Response.json({}, { status: 404 })
  },
  }
  mocked.loadTokenPeek = async (input) => {
    const response = await mocked.privateUIFetch({
      path: input.path,
      method: 'POST',
      unauthenticated: true,
      optionalSession: input.optionalSession,
      origin: input.origin ?? mocked.publicOrigin,
      requestId: input.requestId,
      body: JSON.stringify({ token: input.token }),
    })
    if (!response.ok) {
      const problem = await mocked.readProblem(response)
      throw new Error(problem?.detail ?? input.errorMessage)
    }
    return response.json()
  }
  mocked.fetchAuthed = (context, input) => mocked.privateUIFetch({ path: input.path, method: input.method, session: context?.session, origin: context?.origin, requestId: context?.requestId, csrf: input.csrf, signal: input.signal, body: input.body === undefined || typeof input.body === 'string' ? input.body : JSON.stringify(input.body) })
  mocked.loadAuthedGet = (context, input, options) => mocked.loadPrivateGet(() => mocked.fetchAuthed(context, { path: input.path, method: 'GET' }), { onUnauthorized: options.onUnauthorized, deniedStatuses: input.deniedStatuses, mapNotFound: input.mapNotFound, errorMessage: input.errorMessage })
  mocked.mutateAuthed = (context, input, options) => mocked.privateMutation(() => mocked.fetchAuthed(context, { path: input.path, method: input.method ?? 'POST', csrf: input.csrf, body: input.body }), options)
  return mocked
})

const { handleWorkspaceCreateNative } = await import('./workspace-selection')
const { handleWorkspaceAllowanceNative } = await import('./workspace-allowances')
const { handleWorkspaceDeletionNative } = await import('./workspace-deletion')
 const { handleEngagementStagesNative } = await import('./engagement-stages')
const { submitWorkspaceGeneralForm } = await import('./workspace-general-form')
const { handleClientDetailNative } = await import('./client-detail')
const { handlePublicIntakeNative } = await import('./intake')

const request = (path, fields, origin = 'https://example.test') => new Request(`https://example.test${path}`, {
  method: 'POST',
  headers: { origin, 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams({ csrf: 'token', locale: 'en', ...fields }),
})

beforeEach(() => {
  calls.length = 0
  cookies['__Host-session'] = 'session'
  cookies['__Host-csrf'] = 'token'
  state.workspaceCreateStatus = 201
  state.allowanceReview = false
  state.attestStatus = 201
  state.deletionStatus = 200
  state.deletionCode = ''
  state.stageStatus = 201
  state.stageCode = ''
   state.labelStatus = 200
  state.terminologyStatus = 200
  state.clientStatus = 200
  state.clientCode = ''
  state.clientFields = undefined
  state.timelineStatus = 201
  state.intakeSubmitStatus = 200
  state.intakeOfferings = []
  state.clientVersion = 3
  state.reorderMode = 'ok'
  state.archiveStatus = 200
})

const guards = [
  ['workspace-create', (req) => handleWorkspaceCreateNative(req)],
  ['allowances', (req) => handleWorkspaceAllowanceNative(req)],
  ['deletion', (req) => handleWorkspaceDeletionNative(req, '1')],
  ['stages', (req) => handleEngagementStagesNative(req, '1')],
  ['client', (req) => handleClientDetailNative(req, '1', 'c1')],
]

describe('remaining native forms guard', () => {
  test('all handlers reject bad CSRF, missing session, and cross-origin without calling Go', async () => {
    for (const [, handle] of guards) {
      calls.length = 0
      expect((await handle(request('/', { csrf: 'wrong' }))).status).toBe(403)
      expect((await handle(request('/', {}, 'https://evil.test'))).status).toBe(403)
      cookies['__Host-session'] = ''
      expect((await handle(request('/', {}))).status).toBe(303)
      cookies['__Host-session'] = 'session'
      expect(calls).toHaveLength(0)
    }
  })
})

describe('workspace-create native', () => {
  test('creates and redirects, preserves draft on validation failure', async () => {
    const ok = await handleWorkspaceCreateNative(request('/', { name: 'Studio' }))
    expect(ok.status).toBe(303)
    expect(ok.headers.get('location')).toBe('/workspaces/42')
    expect(JSON.parse(calls.at(-1).body)).toEqual({ name: 'Studio', locale: 'en' })

    calls.length = 0
    const invalid = await handleWorkspaceCreateNative(request('/', { name: '   ' }))
    expect(invalid.status).toBe(422)
    expect(calls).toHaveLength(0)

    state.workspaceCreateStatus = 403
    const denied = await handleWorkspaceCreateNative(request('/', { name: 'Studio' }))
    expect(denied.status).toBe(403)
    expect(await denied.text()).not.toContain('<form')
  })
})

describe('workspace allowances native', () => {
  test('saves, requires review confirmation, then saves confirmed', async () => {
    state.allowanceReview = true
    const review = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'allowance', userId: '7', limit: '1' }))
    expect(review.status).toBe(200)
    const reviewHtml = await review.text()
    expect(reviewHtml).toContain('name="reviewCount" value="9"')
    expect(reviewHtml).toContain('name="limit" value="1"')

    state.allowanceReview = false
    const confirmed = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'allowance-confirm', userId: '7', limit: '1', reviewCount: '9', reviewIncomplete: 'true', confirm: 'yes' }))
    expect(confirmed.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ limit: 1, confirm: true, reviewCount: 9, reviewIncomplete: true })

    const unconfirmed = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'allowance-confirm', userId: '7', limit: '1', reviewCount: '9', reviewIncomplete: 'true' }))
    expect(unconfirmed.status).toBe(422)
  })

  test('invalid limit preserves draft; attest validates and records', async () => {
    const invalid = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'allowance', userId: '7', limit: 'Draft-9' }))
    expect(invalid.status).toBe(422)
    expect(await invalid.text()).toContain('Draft-9')

    const badAttest = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'attest', workspaceId: '0', userId: '7', reference: 'ref' }))
    expect(badAttest.status).toBe(422)
    expect(await badAttest.text()).toContain('ref')

    const attest = await handleWorkspaceAllowanceNative(request('/admin/workspace-allowances', { operation: 'attest', workspaceId: '5', userId: '7', reference: 'ref-1', attested: 'yes' }))
    expect(attest.status).toBe(303)
    expect(attest.headers.get('location')).toBe('/admin/workspace-allowances')
  })
})

describe('workspace deletion native', () => {
  test('delete redirects home; conflict re-renders fresh token with draft date', async () => {
    const deleted = await handleWorkspaceDeletionNative(request('/workspaces/1/settings/deletion', { operation: 'delete', confirm: 'yes', consequenceToken: 'old' }), '1')
    expect(deleted.status).toBe(303)
    expect(deleted.headers.get('location')).toBe('/')

    state.deletionStatus = 409
    state.deletionCode = 'workspace-deletion-changed'
    const conflict = await handleWorkspaceDeletionNative(request('/workspaces/1/settings/deletion', { operation: 'schedule', confirm: 'yes', consequenceToken: 'old', scheduled_at: '2027-01-02T10:30' }), '1')
    expect(conflict.status).toBe(409)
    const html = await conflict.text()
    expect(html).toContain('name="consequenceToken" value="fresh-token"')
    expect(html).toContain('2027-01-02T10:30')

    state.deletionStatus = 200
    const unconfirmed = await handleWorkspaceDeletionNative(request('/workspaces/1/settings/deletion', { operation: 'delete', consequenceToken: 'old' }), '1')
    expect(unconfirmed.status).toBe(422)
  })
})

describe('workspace general terms native', () => {
  test('saves a label pair, preserves errors, and resets both labels', async () => {
    const saved = await submitWorkspaceGeneralForm(request('/workspaces/1/settings/general', { operation: 'terminology', singular_label: 'Deal', plural_label: 'Deals' }), '1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/settings/general')
    expect(JSON.parse(calls.at(-1).body)).toEqual({ singularLabel: 'Deal', pluralLabel: 'Deals' })

    state.terminologyStatus = 422
    const invalid = await submitWorkspaceGeneralForm(request('/workspaces/1/settings/general', { operation: 'terminology', singular_label: 'Deal', plural_label: '' }), '1')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('name="singular_label"')
    expect(html).toContain('Enter both singular and plural labels')

    state.terminologyStatus = 200
    const reset = await submitWorkspaceGeneralForm(request('/workspaces/1/settings/general', { operation: 'terminology', singular_label: 'Deal', plural_label: 'Deals', action: 'reset' }), '1')
    expect(reset.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ singularLabel: '', pluralLabel: '' })
  })
})

describe('engagement stages native', () => {
  test('label and create save; invalid create preserves draft', async () => {
    const label = await handleEngagementStagesNative(request('/x', { operation: 'label', label: 'Work' }), '1')
    expect(label.status).toBe(303)
    const created = await handleEngagementStagesNative(request('/x', { operation: 'create', name: 'Discovery', kind: 'open' }), '1')
    expect(created.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ name: 'Discovery', kind: 'open' })

    state.stageStatus = 422
    state.stageCode = 'stage-invalid'
    const invalid = await handleEngagementStagesNative(request('/x', { operation: 'create', name: 'Draft stage', kind: 'open' }), '1')
    expect(invalid.status).toBe(422)
    expect(await invalid.text()).toContain('Draft stage')
  })

  test('reorder saves, group move requires confirmation, stale retry uses fresh snapshot', async () => {
    const reordered = await handleEngagementStagesNative(request('/x', { operation: 'reorder', stageId: 's2', kind: 'open', beforeId: 's1', snapshot: 'snap-fresh', confirmMove: 'false', count: '0' }), '1')
    expect(reordered.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toMatchObject({ stageId: 's2', kind: 'open', beforeId: 's1', confirmMove: false })

    state.reorderMode = 'confirm'
    const confirm = await handleEngagementStagesNative(request('/x', { operation: 'reorder', stageId: 's1', kind: 'won', beforeId: '', snapshot: 'snap-fresh', confirmMove: 'false', count: '0' }), '1')
    expect(confirm.status).toBe(200)
    const confirmHtml = await confirm.text()
    expect(confirmHtml).toContain('Confirm stage group change')
    expect(confirmHtml).toContain('name="count" value="3"')
    expect(confirmHtml).toContain('value="snap-fresh"')

    state.reorderMode = 'ok'
    const confirmed = await handleEngagementStagesNative(request('/x', { operation: 'reorder', stageId: 's1', kind: 'won', beforeId: '', snapshot: 'snap-fresh', confirmMove: 'true', count: '3', confirm: 'yes' }), '1')
    expect(confirmed.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toMatchObject({ confirmMove: true, count: 3 })

    state.reorderMode = 'stale'
    const stale = await handleEngagementStagesNative(request('/x', { operation: 'reorder', stageId: 's2', kind: 'open', beforeId: 's1', snapshot: 'snap-old', confirmMove: 'false', count: '0' }), '1')
    expect(stale.status).toBe(409)
    const staleHtml = await stale.text()
    expect(staleHtml).toContain('name="snapshot" value="snap-fresh"')
    expect(staleHtml).not.toContain('snap-old')
    state.reorderMode = 'ok'
  })

  test('archive requires confirmation then saves', async () => {
    const unconfirmed = await handleEngagementStagesNative(request('/x', { operation: 'archive', stageId: 's1' }), '1')
    expect(unconfirmed.status).toBe(422)
    expect(await unconfirmed.text()).toContain('Confirm the consequences before archiving this stage.')

    const archived = await handleEngagementStagesNative(request('/x', { operation: 'archive', stageId: 's1', confirm: 'yes' }), '1')
    expect(archived.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ confirm: true })
  })
})

describe('client detail native', () => {
  test('field save redirects; conflict shows current value with fresh version and draft', async () => {
    const saved = await handleClientDetailNative(request('/x', { operation: 'field', field: 'display_name', value: 'Ada L', version: '3' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/clients/c1')

    state.clientStatus = 412
    state.clientCode = 'client-changed'
    state.clientVersion = 4
    const conflict = await handleClientDetailNative(request('/x', { operation: 'value', fieldId: 'f1', value: 'pro', version: '3' }), '1', 'c1')
    expect(conflict.status).toBe(412)
    const html = await conflict.text()
    expect(html).toContain('name="version" value="4"')
    expect(html).toContain('value="pro" selected')
    expect(html).toContain('Basic')

    state.clientStatus = 200
    const retry = await handleClientDetailNative(request('/x', { operation: 'value', fieldId: 'f1', value: 'pro', version: '4' }), '1', 'c1')
    expect(retry.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ value: 'pro', version: 4 })
  })

  test('timeline validation preserves draft; valid timeline redirects', async () => {
    state.timelineStatus = 422
    state.clientFields = { text: 'required' }
    const invalid = await handleClientDetailNative(request('/x', { operation: 'timeline', type: 'note', channel: 'phone', text: 'Draft entry', correctsId: 't1' }), '1', 'c1')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('Draft entry')
    expect(html).toContain('value="phone" selected')

    state.timelineStatus = 201
    const saved = await handleClientDetailNative(request('/x', { operation: 'timeline', type: 'call', channel: '', text: 'Called', correctsId: '' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/clients/c1#client-timeline-heading')
    expect(JSON.parse(calls.at(-1).body)).toEqual({ type: 'call', channel: '', text: 'Called', correctsId: null })
  })

  test('record message preserves rejected draft and retries the same request', async () => {
    const draft = { operation: 'timeline', type: 'message', direction: 'incoming', channel: '', text: 'A private draft', requestKey: 'request-1' }
    const invalid = await handleClientDetailNative(request('/x', draft), '1', 'c1')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('Choose a channel.')
    expect(html).toContain('A private draft')
    expect(html).toContain('value="request-1"')
    state.timelineStatus = 201
    const saved = await handleClientDetailNative(request('/x', { ...draft, channel: 'email' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toMatchObject({ type: 'message', direction: 'incoming', channel: 'email', text: 'A private draft', requestKey: 'request-1' })
  })

  test('archive requires confirmation; unarchive saves without version', async () => {
    const unconfirmed = await handleClientDetailNative(request('/x', { operation: 'archive' }), '1', 'c1')
    expect(unconfirmed.status).toBe(422)
    expect(await unconfirmed.text()).toContain('Archive this client?')

    const archived = await handleClientDetailNative(request('/x', { operation: 'archive', confirm: 'yes' }), '1', 'c1')
    expect(archived.status).toBe(303)
    expect(archived.headers.get('location')).toBe('/workspaces/1/clients/c1')
    expect(calls.at(-1).path).toContain('/archive')
    expect(JSON.parse(calls.at(-1).body)).toEqual({})

    const restored = await handleClientDetailNative(request('/x', { operation: 'unarchive' }), '1', 'c1')
    expect(restored.status).toBe(303)
    expect(calls.at(-1).path).toContain('/unarchive')
  })
})

describe('public intake native', () => {
  const intakeRequest = (fields, origin = 'https://example.test') => new Request('https://example.test/intake/tok123', {
    method: 'POST',
    headers: { origin, 'content-type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams(fields),
  })

  test('submits without session/CSRF and keeps token out of the query', async () => {
    cookies['__Host-session'] = ''
    const submitted = await handlePublicIntakeNative(intakeRequest({ name: 'Ada', email: 'ada@example.test', notes: 'hi', consent: 'on', website: '' }), 'tok123')
    expect(submitted.status).toBe(200)
    expect(await submitted.text()).toContain('Thank you')
    const submitCall = calls.find((call) => call.path === '/_internal/ui/v1/intake/submit')
    expect(JSON.parse(submitCall.body).token).toBe('tok123')
    expect(submitCall.path).not.toContain('tok123')

    const crossOrigin = await handlePublicIntakeNative(intakeRequest({ name: 'Ada' }, 'https://evil.test'), 'tok123')
    expect(crossOrigin.status).toBe(403)
  })

  test('preserves selected offering and draft when the option is unavailable', async () => {
    const response = await handlePublicIntakeNative(intakeRequest({ name: 'Ada', email: 'ada@example.test', notes: 'Draft notes', entryId: '1', priceId: '2', entryRevision: '1', priceRevision: '1', requestKey: 'request-key-for-offering-tests-0001', offeringName: 'Consultation' }), 'tok123')
    const html = await response.text()
    expect(html).toContain('Consultation')
    expect(html).toContain('Draft notes')
    expect(html).toContain('no longer available')
    expect(calls.some((call) => call.path === '/_internal/ui/v1/intake/submit')).toBe(false)
  })

  test('submits the reviewed offering and revisions', async () => {
    state.intakeOfferings = [{ entryId: 1, priceId: 2, entryRevision: 3, priceRevision: 4, name: 'Consultation', mode: 'manual', amount: null, currency: 'USD', variant: 'Standard', eligibility: '' }]
    const response = await handlePublicIntakeNative(intakeRequest({ name: 'Ada', email: 'ada@example.test', consent: 'on', entryId: '1', priceId: '2', entryRevision: '3', priceRevision: '4', requestKey: 'request-key-for-offering-tests-0001' }), 'tok123')
    expect(response.status).toBe(200)
    const submitted = JSON.parse(calls.find((call) => call.path === '/_internal/ui/v1/intake/submit').body)
    expect(submitted).toMatchObject({ entryId: 1, priceId: 2, entryRevision: 3, priceRevision: 4, requestKey: 'request-key-for-offering-tests-0001' })
  })

  test('validation failure re-renders drafts and field errors', async () => {
    state.intakeSubmitStatus = 422
    const invalid = await handlePublicIntakeNative(intakeRequest({ name: '', phone: '555', email: 'bad', notes: 'Draft notes', website: '' }), 'tok123')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('Draft notes')
    expect(html).toContain('555')
    expect(html).toContain('Name is required')
  })
})
