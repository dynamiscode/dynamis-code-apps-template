import { beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
let context
let postStatus
let problemCode
let roster

mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => cookies }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./private-ui', () => { const mocked = {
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
  readProblem: async (response) => response.json(),
  clearSessionOn401: (response, clear) => { if (response?.status !== 401) return false; clear(); return true },
  privateUIFetch: async (request) => {
    calls.push(request)
    if (request.method === 'GET' && request.path.endsWith('/roster')) return Response.json(roster)
    if (request.method === 'GET') return Response.json(context)
    return postStatus === 200
      ? Response.json(request.path.endsWith('/check-in/resolve') ? { reservationId: 'reservation-1' } : { ok: true })
      : Response.json({ code: problemCode }, { status: postStatus })
  },
  }
  mocked.fetchAuthed = (context, input) => mocked.privateUIFetch({ path: input.path, method: input.method, session: context?.session, origin: context?.origin, requestId: context?.requestId, csrf: input.csrf, signal: input.signal, body: input.body === undefined || typeof input.body === 'string' ? input.body : JSON.stringify(input.body) })
  return mocked })

const { handleSchedulingCreate } = await import('./scheduling-form')
const request = (fields) => new Request('https://example.test/workspaces/1/scheduling', {
  method: 'POST',
  headers: { origin: 'https://example.test', 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams([['csrf', 'token'], ...fields]),
})
const submit = (fields) => handleSchedulingCreate(request(Object.entries(fields)), '1')
const posts = () => calls.filter((call) => call.method === 'POST')

beforeEach(() => {
  calls.length = 0
  cookies['__Host-session'] = 'session'
  cookies['__Host-csrf'] = 'token'
  postStatus = 200
  problemCode = ''
  roster = { canAttend: true, canCorrect: true, reservations: [{ id: 'reservation-1', clientId: 'client-1', clientName: 'Alex', status: 'confirmed', attendance: '', courtesyState: 'held', attendanceEvents: [] }] }
  context = {
    schedulingEnabled: true,
    canCreateResource: true,
    canUpdateResource: true,
    canUpdateHours: true,
    canCreateBooking: true,
    canUpdateBooking: true,
    canChangeEngagement: true,
    members: [{ id: 'member-1', email: 'member@example.test' }],
    entries: [{ id: 'entry-1', name: 'Consultation' }],
    engagements: [{ id: 'engagement-1', label: 'Client' }],
  }
})

describe('native scheduling mutations', () => {
  test('scanning selects a reservation but only confirmation records attendance', async () => {
    context.canReadBookings = true
    context.timeZone = 'UTC'
    context.resources = [{ id: 'room', name: 'Room', bookings: [{ id: 'session', status: 'group', entryName: 'Class', startLabel: '10:00', endLabel: '11:00' }] }]
    const fields = { booking_id: 'session', resource_id: 'room', code: 'opaque-code' }
    const review = await submit({ ...fields, intent: 'group-check-in-resolve' })
    const page = await review.text()
    expect(review.status).toBe(200)
    expect(page).toContain('Alex')
    expect(page).toContain('Confirm attendance')
    expect(posts().map((call) => call.path)).toEqual(['/_internal/ui/v1/workspaces/1/scheduling/group-sessions/session/check-in/resolve'])
    const confirmation = await submit({ ...fields, intent: 'group-check-in-confirm' })
    expect(confirmation.status).toBe(303)
    expect(posts()[1].path).toEndWith('/check-in/confirm')
    postStatus = 404
    const rejected = await submit({ ...fields, intent: 'group-check-in-resolve' })
    expect(rejected.status).toBe(404)
    expect(await rejected.text()).not.toContain('Alex')
  })
  test('reviews absence and corrections before saving, and recovers stale conflicts', async () => {
    context.canReadBookings = true
    context.timeZone = 'America/New_York'
    context.resources = [{ id: 'room', name: 'Room', bookings: [{ id: 'session', status: 'group', entryName: 'Class', startLabel: '10:00', endLabel: '11:00' }] }]
    const fields = { booking_id: 'session', resource_id: 'room', reservation_id: 'reservation-1', request_key: 'key' }
    const absence = await submit({ ...fields, intent: 'group-review-absence' })
    const absencePage = await absence.text()
    expect(absence.status).toBe(200)
    expect(absencePage).toContain('complimentary session will be released')
    expect(absencePage).toContain('name="status" value="absent"')
    expect(posts()).toHaveLength(0)

    roster.reservations[0].attendance = 'absent'
    roster.reservations[0].courtesyState = 'released'
    roster.reservations[0].attendanceEvents = [{ id: 'event-1', actorUserId: 'user-1', createdAt: '2026-01-01T10:00:00Z' }]
    const correction = await submit({ ...fields, intent: 'group-review-correction', status: 'attended', reason: 'Arrived late' })
    const correctionPage = await correction.text()
    expect(correctionPage).toContain('Current attendance: Absent')
    expect(correctionPage).toContain('name="expected_event_id" value="event-1"')
    expect(correctionPage).toContain('complimentary session will be marked used')
    expect(posts()).toHaveLength(0)

    postStatus = 409
    problemCode = 'attendance-changed'
    roster.reservations[0].attendance = 'attended'
    roster.reservations[0].attendanceEvents.push({ id: 'event-2', actorUserId: 'user-2', createdAt: '2026-01-01T11:00:00Z' })
    const conflict = await submit({ ...fields, intent: 'group-correction', status: 'attended', reason: 'Arrived late', expected_event_id: 'event-1' })
    expect(JSON.parse(posts()[0].body).expectedEventId).toBe('event-1')
    const conflictPage = await conflict.text()
    expect(conflict.status).toBe(409)
    expect(conflictPage).toContain('Current attendance: Attended')
    expect(conflictPage).toContain('Recorded by user ID: user-2')
    expect(conflictPage).toContain('6:00 AM</time> (America/New_York)')
    expect(conflictPage).not.toContain('<form')

    roster.canCorrect = false
    const denied = await submit({ ...fields, intent: 'group-review-correction', status: 'attended', reason: 'Arrived late' })
    expect(denied.status).toBe(403)
  })
  test('keeps retries stable while distinguishing conflicting attendance choices', async () => {
    const fields = { intent: 'group-attendance', booking_id: 'session', resource_id: 'room', reservation_id: 'reservation-1', request_key: 'same-row' }
    await submit({ ...fields, status: 'attended' })
    await submit({ ...fields, status: 'attended' })
    await submit({ ...fields, status: 'absent' })
    const keys = posts().map((post) => JSON.parse(post.body).idempotencyKey)
    expect(keys[0]).toBe(keys[1])
    expect(keys[2]).not.toBe(keys[0])
  })
  test('denies each mutation without its permission and never sends a write', async () => {
    const cases = [
      ['', 'canCreateResource'],
      ['edit', 'canUpdateResource'],
      ['zone', 'canUpdateHours'],
      ['hours', 'canUpdateHours'],
      ['book', 'canCreateBooking'],
      ['move', 'canUpdateBooking'],
      ['status', 'canUpdateBooking'],
      ['engagement', 'canUpdateBooking'],
      ['engagement', 'canChangeEngagement'],
    ]
    for (const [intent, permission] of cases) {
      context[permission] = false
      const response = await submit({ intent, resource_id: 'resource-1', booking_id: 'booking-1' })
      expect(response.status).toBe(403)
      expect(posts()).toHaveLength(0)
      context[permission] = true
    }
    context.schedulingEnabled = false
    expect((await submit({ intent: 'book', resource_id: 'resource-1' })).status).toBe(403)
    expect(posts()).toHaveLength(0)
  })

  test('booking validation returns the rejected draft and permits a successful retry', async () => {
    const fields = { intent: 'book', resource_id: 'room/1', entry_id: 'entry-1', engagement_id: 'engagement-1', start: '2026-12-10T10:30' }
    postStatus = 422
    problemCode = 'booking-overlap'
    const rejected = await submit(fields)
    expect(rejected.status).toBe(422)
    const html = await rejected.text()
    expect(html).toContain('overlaps another booking')
    expect(html).toContain('name="resource_id" value="room/1"')
    expect(html).toContain('value="entry-1" selected')
    expect(html).toContain('value="engagement-1" selected')
    expect(html).toContain('name="start" value="2026-12-10T10:30"')
    expect(posts()[0].path).toBe('/_internal/ui/v1/workspaces/1/scheduling/room%2F1/bookings')
    expect(JSON.parse(posts()[0].body)).toEqual({ entryId: 'entry-1', start: '2026-12-10T10:30', engagementId: 'engagement-1' })

    postStatus = 200
    const saved = await submit(fields)
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/scheduling?saved=1')
  })

  test('working hours retain all ranges on validation failure and submit them on retry', async () => {
    const fields = [['intent', 'hours'], ['resource_id', 'resource-1'], ['weekday', '1'], ['start', '09:00'], ['end', '12:00'], ['weekday', '2'], ['start', '13:00'], ['end', '17:00']]
    postStatus = 422
    problemCode = 'scheduling-invalid-hours'
    const rejected = await handleSchedulingCreate(request(fields), '1')
    expect(rejected.status).toBe(422)
    const html = await rejected.text()
    expect(html).toContain('non-overlapping ranges')
    for (const value of ['09:00', '12:00', '13:00', '17:00']) expect(html).toContain(`value="${value}"`)
    expect(posts()[0].path).toBe('/_internal/ui/v1/workspaces/1/scheduling/resource-1/working-hours')
    expect(JSON.parse(posts()[0].body)).toEqual({ hours: [{ weekday: 1, start: '09:00', end: '12:00' }, { weekday: 2, start: '13:00', end: '17:00' }] })

    postStatus = 200
    const saved = await handleSchedulingCreate(request(fields), '1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/scheduling?saved=1')
  })

  test('rejects incomplete working-hour rows without sending a write', async () => {
    const response = await handleSchedulingCreate(request([['intent', 'hours'], ['resource_id', 'resource-1'], ['weekday', '1'], ['start', '09:00']]), '1')
    expect(response.status).toBe(400)
    expect(posts()).toHaveLength(0)
  })

  test('reviews a session move and retains the original and target when full', async () => {
    context.canReadBookings = true
    context.timeZone = 'UTC'
    context.resources = [{ id: 'room-1', name: 'Room', bookings: [
      { id: 'source', status: 'group', entryName: 'Original', startLabel: '09:00', endLabel: '10:00', capacity: 2, confirmed: 1 },
      { id: 'target', status: 'group', entryName: 'Target', startLabel: '11:00', endLabel: '12:00', capacity: 1, confirmed: 1 },
    ] }]
    const fields = { intent: 'group-review-move', booking_id: 'source', resource_id: 'room-1', reservation_id: 'reservation-1', target_booking_id: 'target', request_key: 'move-1' }
    const review = await submit(fields)
    expect(review.status).toBe(200)
    const reviewHTML = await review.text()
    expect(reviewHTML).toContain('Original')
    expect(reviewHTML).toContain('Target')
    expect(reviewHTML).toContain('Alex')
    expect(posts()).toHaveLength(0)

    postStatus = 409
    problemCode = 'group-session-full'
    const rejected = await submit({ ...fields, intent: 'group-move' })
    expect(rejected.status).toBe(409)
    const rejectedHTML = await rejected.text()
    expect(rejectedHTML).toContain('This session is full.')
    expect(rejectedHTML).toContain('Original')
    expect(rejectedHTML).toContain('Target')
    expect(rejectedHTML).toContain('name="target_booking_id" value="target"')
    expect(JSON.parse(posts()[0].body)).toEqual({ targetBookingId: 'target', idempotencyKey: 'move-1' })
    postStatus = 200
    const saved = await submit({ ...fields, intent: 'group-move' })
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/scheduling?saved=1&groupSession=target')
  })

  test('edits a resource and sends the selected member', async () => {
    const response = await submit({ intent: 'edit', resource_id: 'resource-1', name: 'Consulting room', user_id: 'member-1' })
    expect(response.status).toBe(303)
    expect(response.headers.get('location')).toBe('/workspaces/1/scheduling?saved=1')
    expect(posts()[0].path).toBe('/_internal/ui/v1/workspaces/1/scheduling/resource-1/edit')
    expect(JSON.parse(posts()[0].body)).toEqual({ name: 'Consulting room', userId: 'member-1' })
  })
})
