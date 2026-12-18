import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { z } from 'zod'
import { csrfCookieName, privateUIFetch, publicOrigin, sessionCookieName } from './private-ui'

const workspaceSchema = z.object({ id: z.string(), name: z.string() })
const bookingsSchema = z.object({
  sessions: z.array(z.object({ id: z.string(), resourceId: z.string(), entryName: z.string(), start: z.string(), end: z.string(), capacity: z.number(), confirmed: z.number() })),
  reservations: z.array(z.object({ id: z.string(), bookingId: z.string(), status: z.string(), courtesy: z.boolean(), attendance: z.string() })),
})
const courtesySchema = z.object({ status: z.enum(['available', 'reserved', 'used']), bookingId: z.string().optional(), reservationId: z.string().optional() })

export const loadCustomerBookings = createServerFn({ method: 'GET' })
  .validator((input: { workspace: string }) => input)
  .handler(async ({ data }) => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const session = cookies[sessionCookieName]
    if (!session) return { status: 'signed-out' as const }
    const requestId = getRequestHeader('x-request-id')
    const fetchPage = (path: string) => privateUIFetch({ path, method: 'GET', session, requestId })
    const workspacesResponse = await fetchPage('/_internal/ui/v1/customer/workspaces')
    if (workspacesResponse.status === 401) return { status: 'signed-out' as const }
    if (!workspacesResponse.ok) return { status: 'unavailable' as const }
    const workspaces = z.object({ workspaces: z.array(workspaceSchema) }).safeParse(await workspacesResponse.json())
    if (!workspaces.success) return { status: 'unavailable' as const }
    const workspace = workspaces.data.workspaces.find((item) => item.id === data.workspace) ?? (!data.workspace ? workspaces.data.workspaces[0] : undefined)
    if (!workspace) return { status: 'ok' as const, workspaces: workspaces.data.workspaces, workspace: null }
    const base = `/_internal/ui/v1/workspaces/${encodeURIComponent(workspace.id)}/customer`
    const [bookingResponse, courtesyResponse] = await Promise.all([fetchPage(`${base}/bookings`), fetchPage(`${base}/courtesy`)])
    if (bookingResponse.status === 401 || courtesyResponse.status === 401) return { status: 'signed-out' as const }
    if (!bookingResponse.ok || !courtesyResponse.ok) return { status: 'unavailable' as const }
    const bookings = bookingsSchema.safeParse(await bookingResponse.json())
    const courtesy = courtesySchema.safeParse(await courtesyResponse.json())
    if (!bookings.success || !courtesy.success) return { status: 'unavailable' as const }
    return { status: 'ok' as const, workspaces: workspaces.data.workspaces, workspace, bookings: bookings.data, courtesy: courtesy.data, csrf: cookies[csrfCookieName] ?? '', idempotencyKey: crypto.randomUUID() }
  })

export const handleCustomerBooking = createServerOnlyFn(async (request: Request): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2Fmy-bookings' } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Request not permitted', { status: 403, headers })
  const form = await request.formData()
  const text = (name: string) => { const value = form.get(name); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  const workspace = text('workspace')
  const booking = text('booking')
  const reservation = text('reservation')
  const operation = text('operation')
  const idempotencyKey = text('idempotencyKey')
  if (!csrf || csrf !== cookies[csrfCookieName] || !workspace || !booking || !idempotencyKey || (operation !== 'reserve' && operation !== 'cancel') || (operation === 'cancel' && !reservation)) return new Response('Invalid request', { status: 400, headers })
  const base = `/_internal/ui/v1/workspaces/${encodeURIComponent(workspace)}/customer/bookings/${encodeURIComponent(booking)}/reservations`
  const path = operation === 'cancel' ? `${base}/${encodeURIComponent(reservation)}/cancel` : base
  let response: Response
  try {
    response = await privateUIFetch({ path, method: 'POST', session: cookies[sessionCookieName], csrf, origin: publicOrigin, requestId: getRequestHeader('x-request-id'), body: JSON.stringify(operation === 'cancel' ? { idempotencyKey } : { courtesy: text('courtesy') === 'yes', idempotencyKey }) })
  } catch {
    return new Response('The outcome could not be confirmed. Return to My bookings and check before trying again.', { status: 503, headers })
  }
  if (response.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2Fmy-bookings' } })
  const location = `/my-bookings?workspace=${encodeURIComponent(workspace)}${response.ok ? '&saved=1' : '&error=1'}`
  return new Response(null, { status: 303, headers: { ...headers, Location: location } })
})
