import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { z } from 'zod'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { QRCodeSVG } from 'qrcode.react'
import { SECURITY_HEADERS, escapeHTML, localeFromHeader, retryPage } from './native-form'
import { csrfCookieName, privateUIFetch, publicOrigin, sessionCookieName } from './private-ui'

const workspaceSchema = z.object({ id: z.string(), name: z.string() })
const bookingsSchema = z.object({
  timeZone: z.string(),
  sessions: z.array(z.object({ id: z.string(), resourceId: z.string(), resourceName: z.string(), entryName: z.string(), start: z.string(), end: z.string(), capacity: z.number(), confirmed: z.number() })),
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
    return { status: 'ok' as const, workspaces: workspaces.data.workspaces, workspace, bookings: bookings.data, courtesy: courtesy.data, csrf: cookies[csrfCookieName] ?? '', idempotencyKey: crypto.randomUUID(), now: Date.now() }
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
  const targetBookingId = text('targetBookingId')
  const operation = text('operation')
  const idempotencyKey = text('idempotencyKey')
  if (operation === 'check-in-code') {
    if (!csrf || csrf !== cookies[csrfCookieName] || !workspace || !booking || !reservation) return new Response('Invalid request', { status: 400, headers })
    const es = localeFromHeader(request) === 'es'
    const title = es ? 'Código de asistencia' : 'Check-in code'
    const back = `/my-bookings?workspace=${encodeURIComponent(workspace)}`
    try {
      const path = `/_internal/ui/v1/workspaces/${encodeURIComponent(workspace)}/customer/bookings/${encodeURIComponent(booking)}/reservations/${encodeURIComponent(reservation)}/check-in-code`
      const response = await privateUIFetch({ path, method: 'POST', session: cookies[sessionCookieName], csrf, origin: publicOrigin, requestId: getRequestHeader('x-request-id'), body: '{}' })
      if (response.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2Fmy-bookings' } })
      const result = z.object({ code: z.string().min(1), expiresAt: z.string() }).safeParse(await response.json().catch(() => null))
      if (response.ok && result.success) {
        const qr = renderToStaticMarkup(createElement(QRCodeSVG, { value: result.data.code, size: 256, marginSize: 4, title }))
        const content = `<p>${es ? 'Muestra este código al personal. Caduca a las' : 'Show this code to staff. It expires at'} <time datetime="${escapeHTML(result.data.expiresAt)}">${escapeHTML(result.data.expiresAt)}</time>.</p>${qr}<p><label for="check-in-code">${es ? 'Código para introducir manualmente' : 'Code for manual entry'}</label></p><textarea id="check-in-code" rows="4" cols="24" readonly>${escapeHTML(result.data.code)}</textarea>`
        return retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(back), label: es ? 'Volver a mis reservas' : 'Back to my bookings' }, status: 200, headers: SECURITY_HEADERS })
      }
    } catch { /* Show a generic failure without exposing reservation details. */ }
    return retryPage({ lang: es ? 'es' : 'en', title, message: es ? 'No se pudo obtener el código. Vuelve a intentarlo.' : 'The code could not be created. Try again.', backLink: { href: escapeHTML(back), label: es ? 'Volver a mis reservas' : 'Back to my bookings' }, status: 404, headers: SECURITY_HEADERS })
  }
  if (!csrf || csrf !== cookies[csrfCookieName] || !workspace || !booking || !idempotencyKey || (operation !== 'reserve' && operation !== 'cancel' && operation !== 'move') || (operation !== 'reserve' && !reservation) || (operation === 'move' && !targetBookingId)) return new Response('Invalid request', { status: 400, headers })
  const base = `/_internal/ui/v1/workspaces/${encodeURIComponent(workspace)}/customer/bookings/${encodeURIComponent(booking)}/reservations`
  const path = operation === 'reserve' ? base : `${base}/${encodeURIComponent(reservation)}/${operation === 'move' ? 'move' : 'cancel'}`
  const draft = new URLSearchParams({ workspace, booking, operation, idempotencyKey })
  if (reservation) draft.set('reservation', reservation)
  if (targetBookingId) draft.set('targetBookingId', targetBookingId)
  if (text('courtesy') === 'yes') draft.set('courtesy', 'yes')
  let response: Response
  try {
    response = await privateUIFetch({ path, method: 'POST', session: cookies[sessionCookieName], csrf, origin: publicOrigin, requestId: getRequestHeader('x-request-id'), body: JSON.stringify(operation === 'move' ? { targetBookingId, idempotencyKey } : operation === 'cancel' ? { idempotencyKey } : { courtesy: text('courtesy') === 'yes', idempotencyKey }) })
  } catch {
    draft.set('error', 'unknown')
    return new Response(null, { status: 303, headers: { ...headers, Location: `/my-bookings?${draft}` } })
  }
  if (response.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2Fmy-bookings' } })
  if (response.ok) {
    const result = z.object({ id: z.string() }).safeParse(await response.json().catch(() => null))
    const saved = new URLSearchParams({ workspace, saved: operation })
    if (result.success) saved.set('reservation', result.data.id)
    return new Response(null, { status: 303, headers: { ...headers, Location: `/my-bookings?${saved}` } })
  }
  const problem = await response.json().catch(() => null)
  const code = z.object({ code: z.string() }).safeParse(problem)
  draft.set('error', code.success ? code.data.code : 'failed')
  return new Response(null, { status: 303, headers: { ...headers, Location: `/my-bookings?${draft}` } })
})
