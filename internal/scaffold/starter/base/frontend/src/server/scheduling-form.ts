import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { escapeHTML, hiddenField, localeFromHeader, retryPage } from './native-form'
import type { WorkspaceSchedulingContext } from './private-ui-types'
import { clearSessionCookies } from './session'
import { formatDateTimeMedium } from '../lib/locale'

const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')

export const handleSchedulingCreate = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = Number(workspace)
  const base = `/workspaces/${encodeURIComponent(workspace)}/scheduling`
  const savedParams = new URLSearchParams()
  const requestParams = new URL(request.url).searchParams
  for (const key of ['client', 'list', 'period', 'page', 'booking']) {
    const value = requestParams.get(key)
    if (value) savedParams.set(key, value)
  }
  savedParams.set('saved', '1')
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'Referrer-Policy': 'same-origin' }
  const fail = (status: number, message: string) => new Response(escape(message), { status, headers })
  const redirect = (location: string) => new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  if (!session) return redirect(`/login?return_to=${encodeURIComponent(base)}`)
  if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(403, 'Request denied.')
  let form: FormData
  try { form = await request.formData() } catch { return fail(400, 'Invalid request.') }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(403, 'Request denied.')
  const path = `/_internal/ui/v1/workspaces/${workspaceId}/scheduling`
  const requestId = request.headers.get('x-request-id') ?? undefined
  let context: WorkspaceSchedulingContext
  try {
    const response = await privateUIFetch({ path: `${path}/context`, method: 'GET', session, requestId })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (!response.ok) return fail(response.status, 'Scheduling is unavailable.')
    context = await response.json() as WorkspaceSchedulingContext
  } catch { return fail(502, 'Scheduling is unavailable. Try again.') }
  const intent = value('intent')
  if (intent) {
    const resourceId = value('resource_id').trim()
    const bookingId = value('booking_id').trim()
    const resource = encodeURIComponent(resourceId)
    const booking = encodeURIComponent(bookingId)
    const linked = (name: string) => value(name) || null
    const strings = (name: string) => form.getAll(name).map((entry) => typeof entry === 'string' ? entry : '')
    const days = strings('weekday')
    const starts = strings('start')
    const ends = strings('end')
    let target: string
    let body: Record<string, unknown>
    const groupOperation = intent.replace('group-review-', 'group-')
    const isGroupReservation = ['group-reserve', 'group-cancel', 'group-move'].includes(groupOperation)
    if (intent === 'group-check-in-resolve' || intent === 'group-check-in-confirm') {
      const spanish = localeFromHeader(request) === 'es'
      const t = (en: string, es: string) => spanish ? es : en
      const back = `${base}?groupSession=${encodeURIComponent(bookingId)}`
      const page = (status: number, message: string, content = '') => retryPage({ lang: spanish ? 'es' : 'en', title: t('Check-in', 'Registro de asistencia'), message: escapeHTML(message), content, backLink: { href: escapeHTML(back), label: t('Back to session roster', 'Volver a la lista de la sesión') }, status, headers })
      if (!context.schedulingEnabled || !context.canReadBookings || !context.canUpdateBooking) return page(403, t('You do not have permission to record attendance.', 'No tienes permiso para registrar asistencia.'))
      const sourceResource = context.resources.find((item) => item.id === resourceId && item.bookings.some((entry) => entry.id === bookingId && entry.status === 'group'))
      const source = sourceResource?.bookings.find((entry) => entry.id === bookingId)
      if (!sourceResource || !source || !value('code') || value('code').length > 4096) return page(404, t('This code is unavailable. Ask for a new code or use the roster.', 'Este código no está disponible. Pide un código nuevo o usa la lista.'))
      try {
        const operation = intent === 'group-check-in-resolve' ? 'resolve' : 'confirm'
        const response = await privateUIFetch({ path: `${path}/group-sessions/${booking}/check-in/${operation}`, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined, requestId, body: JSON.stringify({ code: value('code') }) })
        if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
        if (!response.ok) return page(response.status, t('This code is unavailable. Ask for a new code or use the roster.', 'Este código no está disponible. Pide un código nuevo o usa la lista.'))
        if (operation === 'confirm') return redirect(`${back}&saved=1`)
        const result = await response.json() as { reservationId?: unknown }
        if (typeof result.reservationId !== 'string') return page(502, t('The reservation could not be selected.', 'No se pudo seleccionar la reserva.'))
        const rosterResponse = await privateUIFetch({ path: `${path}/group-sessions/${booking}/roster`, method: 'GET', session, requestId })
        if (rosterResponse.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
        if (!rosterResponse.ok) return page(rosterResponse.status, t('The roster is unavailable.', 'La lista no está disponible.'))
        const roster = await rosterResponse.json() as { canAttend: boolean; reservations: { id: string; clientName: string; status: string; attendance: string }[] }
        const reservation = roster.reservations.find((item) => item.id === result.reservationId && item.status === 'confirmed' && !item.attendance)
        if (!roster.canAttend || !reservation) return page(404, t('This code is unavailable. Ask for a new code or use the roster.', 'Este código no está disponible. Pide un código nuevo o usa la lista.'))
        const fields = { csrf, intent: 'group-check-in-confirm', booking_id: bookingId, resource_id: resourceId, code: value('code') }
        const hidden = Object.entries(fields).map(([name, current]) => hiddenField(name, current)).join('')
        const rows = roster.reservations.map((item) => `<li>${item.id === reservation.id ? `<strong>${escapeHTML(t('Selected', 'Seleccionada'))}: ${escapeHTML(item.clientName)}</strong>` : escapeHTML(item.clientName)}</li>`).join('')
        const content = `<p>${escapeHTML(t('Session', 'Sesión'))}: ${escapeHTML(source.entryName)} · ${escapeHTML(sourceResource.name)} · ${escapeHTML(source.startLabel)}–${escapeHTML(source.endLabel)} · ${escapeHTML(context.timeZone)}</p><h2>${escapeHTML(t('Session roster', 'Lista de la sesión'))}</h2><ul>${rows}</ul><p>${escapeHTML(t('Verify the person before confirming attendance. Scanning did not record attendance.', 'Verifica a la persona antes de confirmar la asistencia. El escaneo no registró asistencia.'))}</p><form method="post" action="${escapeHTML(base)}">${hidden}<button type="submit">${escapeHTML(t('Confirm attendance', 'Confirmar asistencia'))}</button></form>`
        return page(200, '', content)
      } catch {
        return page(502, t('Check-in is unavailable. Try again or use the roster.', 'El registro no está disponible. Inténtalo de nuevo o usa la lista.'))
      }
    }
    const reviewGroup = async (status = 200, message = ''): Promise<Response> => {
      const spanish = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
      const t = (en: string, es: string) => spanish ? es : en
      const sourceResource = context.resources.find((item) => item.bookings.some((itemBooking) => itemBooking.id === bookingId && itemBooking.status === 'group'))
      const source = sourceResource?.bookings.find((item) => item.id === bookingId)
      const destinationResource = context.resources.find((item) => item.bookings.some((itemBooking) => itemBooking.id === value('target_booking_id') && itemBooking.status === 'group'))
      const destination = destinationResource?.bookings.find((item) => item.id === value('target_booking_id'))
      if (!sourceResource || !source || (groupOperation === 'group-move' && (!destination || !destinationResource || destination.id === source.id))) return fail(404, 'Session unavailable.')
      let clientId = value('client_id')
      let clientName = ''
      try {
        const clientPath = groupOperation === 'group-reserve' ? `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/detail` : `${path}/group-sessions/${booking}/roster`
        const response = await privateUIFetch({ path: clientPath, method: 'GET', session, requestId })
        if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
        if (!response.ok) return fail(response.status, 'Reservation unavailable.')
        if (groupOperation === 'group-reserve') {
          const detail = await response.json() as { client: { id: string; displayName: string } }
          clientId = detail.client.id
          clientName = detail.client.displayName
        } else {
          const roster = await response.json() as { reservations: { id: string; clientId: string; clientName: string; status: string }[] }
          const reservation = roster.reservations.find((item) => item.id === value('reservation_id') && (item.status === 'confirmed' || Boolean(message)))
          if (!reservation) return fail(404, 'Reservation unavailable.')
          clientId = reservation.clientId
          clientName = reservation.clientName
        }
      } catch { return fail(502, 'Unable to review the reservation. Try again.') }
      const sessionSummary = (itemResource: typeof sourceResource, item: typeof source) => `<p><a href="${escape(`${base}?groupSession=${encodeURIComponent(item.id)}`)}">${escape(item.entryName)}</a> · ${escape(itemResource.name)} · ${escape(item.startLabel)}–${escape(item.endLabel)} · ${escape(context.timeZone)} · ${escape(t('Confirmed', 'Confirmadas'))}: ${item.confirmed ?? 0} / ${item.capacity ?? 0} · ${escape(t('Remaining places', 'Plazas disponibles'))}: ${(item.capacity ?? 0) - (item.confirmed ?? 0)}</p>`
      const title = groupOperation === 'group-reserve' ? t('Review reservation', 'Revisar reserva') : groupOperation === 'group-cancel' ? t('Review cancellation', 'Revisar cancelación') : t('Review move', 'Revisar cambio')
      const fields = { csrf, intent: groupOperation, booking_id: bookingId, resource_id: sourceResource.id, reservation_id: value('reservation_id'), client_id: clientId, target_booking_id: value('target_booking_id'), courtesy: value('courtesy'), request_key: value('request_key') || crypto.randomUUID(), return_session: bookingId }
      const hidden = Object.entries(fields).map(([name, current]) => `<input type="hidden" name="${escape(name)}" value="${escape(current)}">`).join('')
      const clientLink = `${base.slice(0, -'/scheduling'.length)}/clients/${encodeURIComponent(clientId)}`
      const summary = `<p>${escape(t('Client', 'Cliente'))}: <a href="${escape(clientLink)}">${escape(clientName)}</a></p><h2>${escape(groupOperation === 'group-move' ? t('Original session', 'Sesión original') : t('Session', 'Sesión'))}</h2>${sessionSummary(sourceResource, source)}${destination && destinationResource && groupOperation === 'group-move' ? `<h2>${escape(t('Target session', 'Sesión de destino'))}</h2>${sessionSummary(destinationResource, destination)}` : ''}${groupOperation === 'group-reserve' ? `<p>${escape(t('Complimentary session', 'Sesión de cortesía'))}: ${escape(value('courtesy') === '1' ? t('Yes', 'Sí') : t('No', 'No'))}</p>` : ''}`
      return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(title)}</title></head><body><main><h1 tabindex="-1" autofocus>${escape(title)}</h1>${message ? `<p role="alert">${escape(message)}</p>` : ''}${summary}<form method="post" action="${escape(base)}">${hidden}<button type="submit">${escape(t('Confirm', 'Confirmar'))}</button></form><p><a href="${escape(`${base}?groupSession=${encodeURIComponent(bookingId)}`)}">${escape(t('Back to session', 'Volver a la sesión'))}</a></p></main></body></html>`, { status, headers })
    }
    if (isGroupReservation) {
      if (!context.schedulingEnabled || !context.canReadBookings || (groupOperation === 'group-reserve' ? !context.canReserveGroup : !context.canUpdateBooking)) return fail(403, 'Request denied.')
      if (intent.startsWith('group-review-')) return reviewGroup()
    }
    const reviewAttendance = async (status = 200, message = ''): Promise<Response> => {
      const spanish = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
      const t = (en: string, es: string) => spanish ? es : en
      const correction = intent.includes('correction')
      const desired = correction ? value('status') : intent === 'group-attendance' ? value('status') || 'attended' : 'absent'
      if (!context.schedulingEnabled || !context.canReadBookings || !context.canUpdateBooking) return fail(403, 'Request denied.')
      if (!['attended', 'absent'].includes(desired) || (correction && (!value('reason').trim() || value('reason').length > 1000))) return fail(400, 'Invalid request.')
      const sourceResource = context.resources.find((item) => item.id === resourceId && item.bookings.some((entry) => entry.id === bookingId && entry.status === 'group'))
      const source = sourceResource?.bookings.find((entry) => entry.id === bookingId)
      if (!sourceResource || !source) return fail(404, 'Session unavailable.')
      try {
        const response = await privateUIFetch({ path: `${path}/group-sessions/${booking}/roster`, method: 'GET', session, requestId })
        if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
        if (!response.ok) return fail(response.status, 'Reservation unavailable.')
        const roster = await response.json() as { canAttend: boolean; canCorrect: boolean; reservations: { id: string; clientName: string; status: string; attendance: string; courtesyState: string; attendanceEvents: { id: string; actorUserId?: string; createdAt: string }[] }[] }
        if (correction ? !roster.canCorrect : !roster.canAttend) return fail(403, 'Request denied.')
        const reservation = roster.reservations.find((item) => item.id === value('reservation_id'))
        if (!reservation) return fail(404, 'Reservation unavailable.')
        const current = reservation.attendance === 'attended' ? t('Attended', 'Asistió') : reservation.attendance === 'absent' ? t('Absent', 'No asistió') : t('Not recorded', 'Sin registrar')
        const next = desired === 'attended' ? t('Attended', 'Asistió') : t('Absent', 'No asistió')
        const changed = reservation.status !== 'confirmed' || (correction ? !reservation.attendance || reservation.attendance === desired : Boolean(reservation.attendance))
        const title = correction ? t('Review attendance correction', 'Revisar corrección de asistencia') : t('Confirm absence', 'Confirmar ausencia')
        const explanation = reservation.courtesyState === 'none' ? t('No complimentary session is affected.', 'No se afecta ninguna sesión de cortesía.') : desired === 'attended' ? t('The complimentary session will be marked used. A conflicting reservation or use may prevent this correction.', 'La sesión de cortesía se marcará como utilizada. Una reserva o uso en conflicto puede impedir esta corrección.') : t('The complimentary session will be released.', 'La sesión de cortesía se liberará.')
        const latestEvent = reservation.attendanceEvents.at(-1)
        const fields = { csrf, intent: correction ? 'group-correction' : 'group-attendance', resource_id: resourceId, booking_id: bookingId, reservation_id: reservation.id, request_key: value('request_key') || crypto.randomUUID(), return_session: bookingId, status: desired, reason: value('reason'), expected_event_id: latestEvent?.id ?? '' }
        const hidden = Object.entries(fields).map(([name, current]) => `<input type="hidden" name="${escape(name)}" value="${escape(current)}">`).join('')
        const notice = message || (changed ? t('Attendance or reservation status changed. Return to the session to review the saved outcome.', 'La asistencia o el estado de la reserva cambiaron. Vuelve a la sesión para revisar el resultado guardado.') : '')
        const summary = `<p>${escape(t('Client', 'Cliente'))}: ${escape(reservation.clientName)}</p><p>${escape(t('Session', 'Sesión'))}: ${escape(source.entryName)} · ${escape(sourceResource.name)} · ${escape(source.startLabel)}–${escape(source.endLabel)} · ${escape(context.timeZone)}</p><p>${escape(t('Current attendance', 'Asistencia actual'))}: ${escape(current)}</p>${latestEvent ? `<p>${escape(t('Recorded at', 'Registrado a las'))}: <time datetime="${escape(latestEvent.createdAt)}">${escape(formatDateTimeMedium(spanish ? 'es' : 'en', latestEvent.createdAt, context.timeZone))}</time> (${escape(context.timeZone)})${latestEvent.actorUserId ? ` · ${escape(t('Recorded by user ID', 'Registrado por ID de usuario'))}: ${escape(latestEvent.actorUserId)}` : ''}</p>` : ''}<p>${escape(t('New attendance', 'Nueva asistencia'))}: ${escape(next)}</p>${correction ? `<p>${escape(t('Reason', 'Motivo'))}: ${escape(value('reason'))}</p>` : ''}<p>${escape(explanation)}</p>`
        const confirm = !notice ? `<form method="post" action="${escape(base)}">${hidden}<button type="submit">${escape(t('Confirm', 'Confirmar'))}</button></form>` : ''
        return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(title)}</title></head><body><main><h1 tabindex="-1" autofocus>${escape(title)}</h1>${notice ? `<p role="alert">${escape(notice)}</p>` : ''}${summary}${confirm}<p><a href="${escape(`${base}?groupSession=${encodeURIComponent(bookingId)}`)}">${escape(t('Back to session', 'Volver a la sesión'))}</a></p></main></body></html>`, { status: changed && status === 200 ? 409 : status, headers })
      } catch { return fail(502, 'Unable to review attendance. Try again.') }
    }
    if (intent === 'group-review-absence' || intent === 'group-review-correction') return reviewAttendance()
    switch (intent) {
      case 'zone':
        if (!context.schedulingEnabled || !context.canUpdateTimeZone) return fail(403, 'Request denied.')
        target = `${path}/time-zone`
        body = { timeZone: value('time_zone') }
        break
      case 'edit':
        if (!context.schedulingEnabled || !context.canUpdateResource) return fail(403, 'Request denied.')
        target = `${path}/${resource}/edit`
        body = { name: value('name'), userId: linked('user_id') }
        break
      case 'hours':
        if (!context.schedulingEnabled || !context.canUpdateHours) return fail(403, 'Request denied.')
        if (days.length !== starts.length || days.length !== ends.length) return fail(400, 'Invalid request.')
        target = `${path}/${resource}/working-hours`
        body = { hours: days.map((weekday, index) => ({ weekday: Number(weekday), start: starts[index], end: ends[index] })) }
        break
      case 'book':
        if (!context.schedulingEnabled || !context.canCreateBooking) return fail(403, 'Request denied.')
        target = `${path}/${resource}/bookings`
        body = { entryId: value('entry_id'), start: value('start'), engagementId: linked('engagement_id') }
        break
      case 'group-create':
        if (!context.schedulingEnabled || !context.canCreateGroup) return fail(403, 'Request denied.')
        target = `${path}/${resource}/group-sessions`
        body = { entryId: value('entry_id'), start: value('start'), offset: value('offset'), capacity: Number(value('capacity')) }
        break
      case 'group-reserve':
        target = `${path}/group-sessions/${booking}/reservations`
        body = { clientId: value('client_id'), courtesy: value('courtesy') === '1', idempotencyKey: value('request_key') }
        break
      case 'group-cancel':
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/cancel`
        body = { idempotencyKey: value('request_key') }
        break
      case 'group-move':
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/move`
        body = { targetBookingId: value('target_booking_id'), idempotencyKey: value('request_key') }
        break
      case 'group-capacity':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        target = `${path}/group-sessions/${booking}/capacity`
        body = { capacity: Number(value('capacity')) }
        break
      case 'group-attendance':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        if (!['', 'attended', 'absent'].includes(value('status'))) return fail(400, 'Invalid request.')
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/attendance`
        body = { status: value('status') || 'attended', idempotencyKey: `${value('request_key')}:${value('status') || 'attended'}` }
        break
      case 'group-correction':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        if (!['attended', 'absent'].includes(value('status')) || !value('reason').trim()) return fail(400, 'Invalid request.')
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/attendance/corrections`
        body = { status: value('status'), reason: value('reason'), expectedEventId: value('expected_event_id'), idempotencyKey: value('request_key') }
        break
      case 'move':
        if (!context.schedulingEnabled || !context.canMoveBooking) return fail(403, 'Request denied.')
        target = `${path}/${resource}/bookings/${booking}/move`
        body = { start: value('start') }
        break
      case 'status':
        if (!context.schedulingEnabled || !context.canSetBookingStatus) return fail(403, 'Request denied.')
        target = `${path}/${resource}/bookings/${booking}/status`
        body = { status: value('status') }
        break
      case 'engagement':
        if (!context.schedulingEnabled || !context.canUpdateBooking || !context.canChangeEngagement) return fail(403, 'Request denied.')
        target = `${path}/bookings/${booking}/engagement`
        body = { engagementId: linked('engagement_id') }
        break
      default:
        return fail(400, 'Invalid request.')
    }
    const spanish = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
    const t = (en: string, es: string) => spanish ? es : en
    const input = (name: string, label: string, type = 'text', current = value(name)) =>
      `<label>${escape(label)} <input type="${type}" name="${name}" value="${escape(current)}"></label><br>`
    const select = (name: string, label: string, options: { id: string; label: string }[], blank = false) => {
      const current = value(name)
      const choices = (blank ? `<option value="">${escape(t('None', 'Ninguno'))}</option>` : '') +
        (current && !options.some((option) => option.id === current) ? `<option value="${escape(current)}" selected>${escape(current)}</option>` : '') +
        options.map((option) => `<option value="${escape(option.id)}"${option.id === current ? ' selected' : ''}>${escape(option.label)}</option>`).join('')
      return `<label>${escape(label)} <select name="${name}">${choices}</select></label><br>`
    }
    const retry = (status: number, message: string) => {
      const hidden = ['intent', ...(intent === 'edit' ? [] : ['resource_id']), 'booking_id', 'reservation_id', 'status', 'reason', 'request_key', 'return_session'].map((name) => `<input type="hidden" name="${name}" value="${escape(value(name))}">`).join('')
      let fields = ''
      if (intent === 'zone') fields = input('time_zone', t('Time zone', 'Zona horaria'))
      if (intent === 'edit') fields = input('resource_id', t('Resource ID', 'ID del recurso')) + input('name', t('Resource name', 'Nombre del recurso')) + select('user_id', t('Linked member', 'Miembro vinculado'), (context.members ?? []).map((member) => ({ id: member.id, label: member.email })), true)
      if (intent === 'hours') fields = days.map((day, index) => input('weekday', t('Weekday (0–6)', 'Día de la semana (0–6)'), 'number', day) + input('start', t('Start', 'Inicio'), 'time', starts[index]) + input('end', t('End', 'Fin'), 'time', ends[index])).join('')
      if (intent === 'book') fields = select('entry_id', t('Entry', 'Servicio'), (context.entries ?? []).map((entry) => ({ id: entry.id, label: entry.name })) ) + select('engagement_id', t('Engagement', 'Vinculación'), (context.engagements ?? []).map((entry) => ({ id: entry.id, label: entry.label })), true) + input('start', t('Start', 'Inicio'), 'datetime-local')
      if (intent === 'group-create') fields = select('entry_id', t('Service', 'Servicio'), (context.entries ?? []).map((entry) => ({ id: entry.id, label: entry.name }))) + input('start', `${t('Start', 'Inicio')} (${context.timeZone})`, 'datetime-local') + input('offset', t('UTC offset if ambiguous (for example -04:00)', 'Desfase UTC si es ambiguo (por ejemplo -04:00)')) + input('capacity', t('Capacity', 'Capacidad'), 'number')
      if (intent === 'group-capacity') {
        const current = context.resources.flatMap((item) => item.bookings).find((item) => item.id === bookingId)?.capacity
        fields = (current === undefined ? '' : `<p>${escape(t('Current capacity', 'Capacidad actual'))}: ${current}</p>`) + input('capacity', t('Attempted capacity', 'Capacidad intentada'), 'number')
      }
      if (intent === 'group-attendance') fields = input('status', t('Attendance', 'Asistencia')) + input('reservation_id', t('Reservation', 'Reserva')) + input('request_key', t('Request key', 'Clave de solicitud'))
      if (intent === 'group-correction') fields = input('status', t('Corrected attendance', 'Asistencia corregida')) + input('reason', t('Reason', 'Motivo')) + input('reservation_id', t('Reservation', 'Reserva')) + input('request_key', t('Request key', 'Clave de solicitud'))
      if (intent === 'move') fields = input('start', t('Start', 'Inicio'), 'datetime-local')
      if (intent === 'engagement') fields = select('engagement_id', t('Engagement', 'Vinculación'), (context.engagements ?? []).map((entry) => ({ id: entry.id, label: entry.label })), true)
      return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(t('Scheduling', 'Agenda'))}</title></head><body><main><h1>${escape(t('Scheduling', 'Agenda'))}</h1><p role="alert">${escape(message)}</p><form method="post" action="${escape(base)}"><input type="hidden" name="csrf" value="${escape(csrf)}">${hidden}${fields}<button type="submit">${escape(t('Try again', 'Intentar de nuevo'))}</button></form><p><a href="${escape(base)}">${escape(t('Back to scheduling', 'Volver a la agenda'))}</a></p></main></body></html>`, { status, headers })
    }
    try {
      const response = await privateUIFetch({ path: target, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined, requestId, body: JSON.stringify(body) })
      if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
      if (response.ok) {
        const returnSession = intent === 'group-move' ? value('target_booking_id') : value('return_session')
        if (returnSession) savedParams.set('groupSession', returnSession)
        return redirect(`${base}?${savedParams}`)
      }
      const problem = await readProblem(response)
      const messages: Record<string, string> = {
        'booking-overlap': t('The booking overlaps another booking.', 'La reserva coincide con otra reserva.'),
        'booking-outside-hours': t('The booking is outside working hours.', 'La reserva está fuera del horario laboral.'),
        'booking-no-duration': t('This entry has no duration.', 'Este servicio no tiene duración.'),
        'group-invalid-time': t('Enter a valid local time. For a repeated time, enter its UTC offset.', 'Introduce una hora local válida. Si se repite, indica su desfase UTC.'),
        'group-invalid': t('Enter a capacity from 1 to 10,000 and a valid service.', 'Introduce una capacidad de 1 a 10.000 y un servicio válido.'),
        'group-occupied': t('Capacity cannot be below confirmed reservations.', 'La capacidad no puede ser menor que las reservas confirmadas.'),
        'group-session-full': t('This session is full.', 'Esta sesión está completa.'),
        'idempotency-conflict': t('This request key was already used for a different change. Start again from the session.', 'Esta clave de solicitud ya se utilizó para otro cambio. Vuelve a empezar desde la sesión.'),
        'group-already-reserved': t('The client already has an active reservation for this session.', 'El cliente ya tiene una reserva activa para esta sesión.'),
        'courtesy-held': t('The client already holds a complimentary session reservation.', 'El cliente ya tiene una reserva de sesión de cortesía.'),
        'courtesy-used': t('The client already used the complimentary session.', 'El cliente ya utilizó la sesión de cortesía.'),
        'courtesy-conflict': t('This correction conflicts with another active complimentary reservation or use and needs review.', 'Esta corrección entra en conflicto con otra reserva de cortesía activa o uso y requiere revisión.'),
        'attendance-recorded': t('Your update was not applied because attendance is already recorded. An owner or administrator can correct it with a reason.', 'Tu actualización no se aplicó porque la asistencia ya está registrada. Un propietario o administrador puede corregirla con un motivo.'),
        'attendance-changed': t('Attendance changed since your review. The saved outcome remains unchanged. Return to the session to review it.', 'La asistencia cambió desde la revisión. El resultado guardado permanece sin cambios. Vuelve a la sesión para revisarlo.'),
        'attendance-missing': t('Record attendance before making a correction.', 'Registra la asistencia antes de corregirla.'),
        'attendance-invalid': t('Choose attended or absent.', 'Elige asistió o no asistió.'),
        'correction-reason': t('Enter a reason for the correction.', 'Introduce un motivo para la corrección.'),
        'cancel-too-late': t('This reservation can no longer be cancelled.', 'Esta reserva ya no se puede cancelar.'),
        'group-session-started': t('This session has already started.', 'Esta sesión ya comenzó.'),
        'booking-invalid-transition': t('This booking can no longer be changed that way.', 'Esta reserva ya no se puede cambiar de esa manera.'),
        'scheduling-invalid-hours': t('Enter valid, non-overlapping ranges.', 'Introduce intervalos válidos que no se superpongan.'),
        'scheduling-invalid-zone': t('Enter a valid time zone.', 'Introduce una zona horaria válida.'),
      }
      const message = messages[problem?.code ?? ''] ?? t('Check the entered values and try again.', 'Comprueba los datos e inténtalo de nuevo.')
      if (intent === 'group-attendance' || intent === 'group-correction') return reviewAttendance(response.status, message)
      return isGroupReservation ? reviewGroup(response.status, message) : retry(response.status, message)
    } catch {
      const message = t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.')
      if (intent === 'group-attendance' || intent === 'group-correction') return reviewAttendance(502, message)
      return isGroupReservation ? reviewGroup(502, message) : retry(502, message)
    }
  }
  if (!context.schedulingEnabled || !context.canCreateResource) return fail(403, 'You do not have permission to create a resource.')
  const name = value('name')
  const userId = value('user_id')
  const spanish = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
  const t = (en: string, es: string) => spanish ? es : en
  const retry = (status: number, message: string) => {
    const members = context.members ?? []
    const options = `<option value="">${escape(t('No linked member', 'Sin miembro vinculado'))}</option>` +
      (userId && !members.some((member) => member.id === userId) ? `<option value="${escape(userId)}" selected>${escape(userId)}</option>` : '') +
      members.map((member) => `<option value="${escape(member.id)}"${member.id === userId ? ' selected' : ''}>${escape(member.email)}</option>`).join('')
    return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(t('Create resource', 'Crear recurso'))}</title></head><body><main><h1>${escape(t('Create resource', 'Crear recurso'))}</h1><p role="alert">${escape(message)}</p><form method="post" action="${escape(base)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><label>${escape(t('Resource name', 'Nombre del recurso'))} <input name="name" value="${escape(name)}" required></label><br><label>${escape(t('Linked workspace member (optional)', 'Miembro vinculado (opcional)'))} <select name="user_id">${options}</select></label><br><button type="submit">${escape(t('Create', 'Crear'))}</button></form><p><a href="${escape(base)}">${escape(t('Back to scheduling', 'Volver a la agenda'))}</a></p></main></body></html>`, { status, headers })
  }
  try {
    const response = await privateUIFetch({ path, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined, requestId, body: JSON.stringify({ name, userId: userId || null }) })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (response.ok) return redirect(`${base}?${savedParams}`)
    const problem = await readProblem(response)
    const message = problem?.code === 'scheduling-invalid' ? t('Check the resource name and linked member and try again.', 'Comprueba el nombre y el miembro vinculado e inténtalo de nuevo.') : t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.')
    return retry(response.status, message)
  } catch { return retry(502, t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.')) }
})
