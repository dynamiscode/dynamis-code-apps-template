import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { WorkspaceSchedulingContext } from './private-ui-types'
import { clearSessionCookies } from './session'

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
      case 'group-capacity':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        target = `${path}/group-sessions/${booking}/capacity`
        body = { capacity: Number(value('capacity')) }
        break
      case 'group-attendance':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        if (!['attended', 'absent'].includes(value('status'))) return fail(400, 'Invalid request.')
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/attendance`
        body = { status: value('status'), idempotencyKey: value('request_key') }
        break
      case 'group-correction':
        if (!context.schedulingEnabled || !context.canUpdateBooking) return fail(403, 'Request denied.')
        if (!['attended', 'absent'].includes(value('status')) || !value('reason').trim()) return fail(400, 'Invalid request.')
        target = `${path}/group-sessions/${booking}/reservations/${encodeURIComponent(value('reservation_id'))}/attendance/corrections`
        body = { status: value('status'), reason: value('reason'), idempotencyKey: value('request_key') }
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
        const returnSession = value('return_session')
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
        'group-already-reserved': t('The client already has an active reservation for this session.', 'El cliente ya tiene una reserva activa para esta sesión.'),
        'courtesy-held': t('The client already holds a complimentary session reservation.', 'El cliente ya tiene una reserva de sesión de cortesía.'),
        'courtesy-used': t('The client already used the complimentary session.', 'El cliente ya utilizó la sesión de cortesía.'),
        'courtesy-conflict': t('This correction conflicts with another active complimentary reservation or use and needs review.', 'Esta corrección entra en conflicto con otra reserva de cortesía activa o uso y requiere revisión.'),
        'attendance-recorded': t('Attendance is already recorded. An owner or administrator can correct it with a reason.', 'La asistencia ya está registrada. Un propietario o administrador puede corregirla con un motivo.'),
        'attendance-missing': t('Record attendance before making a correction.', 'Registra la asistencia antes de corregirla.'),
        'attendance-invalid': t('Choose attended or absent.', 'Elige asistió o no asistió.'),
        'correction-reason': t('Enter a reason for the correction.', 'Introduce un motivo para la corrección.'),
        'cancel-too-late': t('This reservation can no longer be cancelled.', 'Esta reserva ya no se puede cancelar.'),
        'group-session-started': t('This session has already started.', 'Esta sesión ya comenzó.'),
        'booking-invalid-transition': t('This booking can no longer be changed that way.', 'Esta reserva ya no se puede cambiar de esa manera.'),
        'scheduling-invalid-hours': t('Enter valid, non-overlapping ranges.', 'Introduce intervalos válidos que no se superpongan.'),
        'scheduling-invalid-zone': t('Enter a valid time zone.', 'Introduce una zona horaria válida.'),
      }
      return retry(response.status, messages[problem?.code ?? ''] ?? t('Check the entered values and try again.', 'Comprueba los datos e inténtalo de nuevo.'))
    } catch {
      return retry(502, t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.'))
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
