import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies } from '@tanstack/react-start/server'
import type {
  AddClientTimelineRequest,
  ClearClientValueRequest,
  ClientDetailContext,
  ClientDetailResult,
  ClientDetailValidationProblem,
  ClientTimelineResult,
  MutationOutcome,
  PostSelectView,
  SetClientValueRequest,
  UpdateClientFieldRequest,
  UpdateClientRequest,
} from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { SECURITY_HEADERS, jsonOrNull, localeFromForm } from './native-form'
import { handleCustomerGrantForm, readCustomerGrant } from './customer-grant'
import type { CustomerGrant } from './customer-grant'
import { readCourtesy } from './courtesy'
import type { CourtesyEligibility } from '../components/CourtesyStatus'
import { fetchCommunicationPreferences, type CommunicationPreferences } from './communication-preferences'
import { readClientAttendanceHistory, type ClientAttendanceHistory } from './client-attendance-history'
import { fetchOutboundMessages, type OutboundMessage } from './outbound-messages'
import type { ClientReceivableReminder } from '../components/ClientReceivableReminders'
import { fetchFollowUpContext, type FollowUpContext } from './follow-ups'

export type ClientDetailLoadResult = PostSelectView<{ context: ClientDetailContext; csrf: string | null; preferences: CommunicationPreferences | null; preferencesUnavailable: boolean; messageRequestKey: string; outboundMessages: OutboundMessage[]; messagesPage: number; messagesHasMore: boolean; messagesUnavailable: boolean; receivableReminders: ClientReceivableReminder[]; followUp: FollowUpContext | null; followUpUnavailable: boolean; customerGrant: CustomerGrant | null; courtesy: CourtesyEligibility | null; courtesyUnavailable: boolean; attendanceHistory: ClientAttendanceHistory | null; attendanceHistoryUnavailable: boolean }>

const detailPath = (workspaceId: number, clientId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/detail`

export const loadClientDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; clientId: string; timelinePage?: number; messagesPage?: number }) => input)
  .handler(async ({ data, context }): Promise<ClientDetailLoadResult> => {
    const suffix = data.timelinePage && data.timelinePage > 1 ? `?timeline_page=${data.timelinePage}` : ''
    const result = await loadAuthedGet<ClientDetailContext>(
      context,
      {
        path: `${detailPath(data.workspaceId, data.clientId)}${suffix}`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load client detail',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const preferences = await fetchCommunicationPreferences(context, data).catch(() => ({ status: 'unavailable' as const }))
    const outbound = await fetchOutboundMessages(context, { workspaceId: data.workspaceId, clientId: data.clientId, page: data.messagesPage }).catch(() => ({ status: 'unavailable' as const }))
    const receivableReminders = await loadAuthedGet<{ reminders: ClientReceivableReminder[] }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/${encodeURIComponent(data.clientId)}/receivable-reminders`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load receivable reminders',
      },
      { onUnauthorized: () => clearSessionCookies() },
    ).catch(() => null)
    const courtesy = await readCourtesy(data.workspaceId, data.clientId, context.session, context.requestId).then((value) => ({ value, unavailable: false })).catch(() => ({ value: null, unavailable: true }))
    const attendanceHistory = await readClientAttendanceHistory(data.workspaceId, data.clientId, context.session, context.requestId).then((value) => ({ value, unavailable: false })).catch(() => ({ value: null, unavailable: true }))
    const followUp = await fetchFollowUpContext(context, data).catch(() => ({ status: 'unavailable' as const }))
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
      preferences: preferences.status === 'ok' ? preferences.preferences : null,
      preferencesUnavailable: preferences.status === 'unavailable',
      messageRequestKey: crypto.randomUUID(),
      outboundMessages: outbound.status === 'ok' ? outbound.messages : [],
      messagesPage: outbound.status === 'ok' ? outbound.page : (data.messagesPage ?? 1),
      messagesHasMore: outbound.status === 'ok' ? outbound.hasMore : false,
      messagesUnavailable: outbound.status === 'unavailable',
      receivableReminders: receivableReminders?.status === 'ok' ? receivableReminders.data.reminders : [],
      followUp: followUp.status === 'ok' ? followUp.context : null,
      followUpUnavailable: followUp.status === 'unavailable',
      customerGrant: await readCustomerGrant(data.workspaceId, data.clientId, context.session, context.requestId),
      courtesy: courtesy.value,
      courtesyUnavailable: courtesy.unavailable,
      attendanceHistory: attendanceHistory.value,
      attendanceHistoryUnavailable: attendanceHistory.unavailable,
    }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Key carries workspaceId + clientId + validated timeline_page identity
// only; the query input holds no session/CSRF/token values (those stay
// server-side in the fn).
export type ClientDetailQuery = {
  workspaceId: number
  clientId: string
  timelinePage?: number
  messagesPage?: number
}

export function clientDetailOptions(query: ClientDetailQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'client-detail',
      {
        workspaceId: query.workspaceId,
        clientId: query.clientId,
        timelinePage: query.timelinePage,
        messagesPage: query.messagesPage,
      },
    ] as const,
    queryFn: () => loadClientDetail({ data: query }),
  })
}

export type ClientDetailOutcome<T> = MutationOutcome<T, ClientDetailValidationProblem>

async function mutate<T>(
  context: PrivateUIContext,
  workspaceId: number,
  clientId: string,
  suffix: string,
  body: unknown,
  csrf: string,
): Promise<ClientDetailOutcome<T>> {
  const outcome = await mutateAuthed<T>(
    context,
    {
      path: `${detailPath(workspaceId, clientId)}${suffix}`,
      csrf,
      body: typeof body === 'string' ? JSON.stringify(body) : ((body ?? {}) as object),
    },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return {
    status: outcome.status,
    result: outcome.result,
    problem: outcome.problem as ClientDetailValidationProblem | null,
  }
}

type Base = { workspaceId: number; clientId: string; csrf: string }

export const updateClientDetail = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: UpdateClientRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '', data.body, data.csrf),
  )

export const updateClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: UpdateClientFieldRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/field', data.body, data.csrf),
  )

export const setClientValue = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { fieldId: string; body: SetClientValueRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}`, data.body, data.csrf),
  )

export const clearClientValue = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { fieldId: string; body: ClearClientValueRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}/clear`, data.body, data.csrf),
  )

export const addClientTimelineEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: AddClientTimelineRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientTimelineResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/timeline', data.body, data.csrf),
  )

export const archiveClient = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/archive', {}, data.csrf),
  )

export const unarchiveClient = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/unarchive', {}, data.csrf),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

const TIMELINE_TYPES = ['note', 'call', 'visit', 'document', 'update', 'change', 'delay', 'message']
const TIMELINE_CHANNELS = ['', 'phone', 'whatsapp', 'email', 'in_person', 'other']

// Ordinary POST (not a serverFn) so the inline client field/value editors and
// the timeline form work with JavaScript disabled (the page renders noscript
// editor forms). Failures re-render with the draft preserved; a version
// conflict re-renders with the current values and a fresh version. Go
// rechecks permissions on every mutation.
export const handleClientDetailNative = createServerOnlyFn(async (request: Request, rawWorkspaceId: string, clientId: string): Promise<Response> => {
  const submittedOperation = await request.clone().formData().then((form) => form.get('operation')).catch(() => null)
  if (typeof submittedOperation === 'string' && submittedOperation.startsWith('customer-grant-')) return handleCustomerGrantForm(request, rawWorkspaceId, clientId)
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1 || !clientId) return new Response('Invalid client', { status: 400, headers })
  const list = new URL(request.url).searchParams.get('list')
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/clients/${encodeURIComponent(clientId)}${list ? `?${new URLSearchParams({ list })}` : ''}`
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!cookies[sessionCookieName]) return login()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = localeFromForm(form) === 'es'
  const labels = spanish
    ? { title: 'Cliente', back: 'Volver al cliente', save: 'Guardar valor', clear: 'Borrar valor', changed: 'Este cliente cambió. Revisa los valores actuales e inténtalo de nuevo.', current: 'Valor actual', forbidden: 'No tienes permiso para hacer este cambio.', failure: 'Algo salió mal. Vuelve a intentarlo.', invalid: 'Los valores del cliente no son válidos.', nameRequired: 'El nombre para mostrar es obligatorio.', emailInvalid: 'La dirección de correo electrónico no es válida.', valueInvalid: 'El valor no es válido. Para quitar un valor, usa Borrar.', valueOption: 'Elija una de las opciones de este campo.', timelineText: 'Texto', timelineType: 'Tipo', timelineChannel: 'Canal', timelineAdd: 'Agregar entrada', timelineRequired: 'El texto es obligatorio.', timelineLong: 'El texto debe tener 2.000 caracteres o menos.', timelineInvalid: 'La entrada no es válida.', fields: { display_name: 'Nombre para mostrar', email: 'Correo electrónico', phone: 'Teléfono', notes: 'Notas' } as Record<string, string> }
    : { title: 'Client', back: 'Back to client', save: 'Save value', clear: 'Clear value', changed: 'This client changed. Review the current values and try again.', current: 'Current value', forbidden: 'You do not have permission to make this change.', failure: 'Something went wrong. Try again.', invalid: 'The client values are invalid.', nameRequired: 'The display name is required.', emailInvalid: 'The email address is invalid.', valueInvalid: 'The value is invalid. To remove a value, use Clear.', valueOption: "Choose one of this field's options.", timelineText: 'Text', timelineType: 'Type', timelineChannel: 'Channel', timelineAdd: 'Add entry', timelineRequired: 'Text is required.', timelineLong: 'Text must be 2,000 characters or fewer.', timelineInvalid: 'The entry is invalid.', fields: { display_name: 'Display name', email: 'Email', phone: 'Phone', notes: 'Notes' } as Record<string, string> }
  const archiveLabels = spanish
    ? { archiveClient: 'Archivar', archiveConfirm: '¿Archivar este cliente? Se ocultará de los clientes activos y podrá restaurarse.', unarchive: 'Desarchivar' }
    : { archiveClient: 'Archive', archiveConfirm: 'Archive this client? It will be hidden from the active clients and can be restored.', unarchive: 'Unarchive' }
  const operation = text('operation')
  if (!['field', 'value', 'clear-value', 'timeline', 'archive', 'unarchive', 'onboarding', 'verify-send', 'verify-attest'].includes(operation)) return new Response('Invalid form', { status: 400, headers })
  const session = cookies[sessionCookieName]
  const origin = request.headers.get('origin') ?? undefined
  const requestId = request.headers.get('x-request-id') ?? undefined
  const authContext: PrivateUIContext = { session, origin, requestId }
  if (operation === 'verify-send' || operation === 'verify-attest') {
    const action = operation === 'verify-send' ? 'send' : 'attest'
    const response = await fetchAuthed(authContext, { path: `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/email-verification/${action}`, method: 'POST', csrf, body: { evidence: text('evidence') } }).catch(() => undefined)
    if (clearSessionOn401(response, clearSessionCookies)) return login()
    if (response?.ok && action === 'attest') return new Response(null, { status: 303, headers: { ...headers, Location: page } })
    const denied = response?.status === 403 || response?.status === 404
    const message = response?.ok ? (spanish ? 'Se envió un código de verificación.' : 'A verification code was sent.') : denied ? labels.forbidden : (spanish ? 'No se pudo completar la verificación. Inténtalo de nuevo.' : 'Verification could not be completed. Try again.')
    return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1><p role="${response?.ok ? 'status' : 'alert'}">${message}</p><a href="${escapeHTML(page)}">${labels.back}</a></main></body></html>`, { status: response?.ok ? 200 : denied ? 403 : 422, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  }
  const base = detailPath(workspaceId, clientId)
  const version = Number(text('version'))
  const field = text('field')
  const fieldId = text('fieldId')
  const value = text('value')
  const timelineType = text('type') || 'note'
  const timelineChannel = text('channel')
  const timelineText = text('text')
  const direction = text('direction')
  const requestKey = text('requestKey')
  const correctsId = text('correctsId')
  const step = text('step')
  const evidenceType = text('evidenceType')
  const evidenceReference = text('evidenceReference')
  const engagementId = text('engagementId')
  const validVersion = Number.isSafeInteger(version) && version > 0
  const valid = operation === 'onboarding'
    ? ['agreement', 'payment', 'revoke_agreement', 'revoke_payment', 'activate', 'orientation', 'welcome'].includes(step) && (step !== 'activate' || text('confirm') === 'yes')
    : operation === 'timeline'
    ? timelineText.trim() !== '' && timelineText.length <= 2000 && TIMELINE_TYPES.includes(timelineType) && TIMELINE_CHANNELS.includes(timelineChannel) && (timelineType !== 'message' || (timelineChannel !== '' && ['incoming', 'outgoing'].includes(direction) && requestKey.length > 0 && requestKey.length <= 128))
    : operation === 'unarchive' ? true
    : operation === 'archive' ? text('confirm') === 'yes'
    : validVersion && (operation !== 'field' || ['display_name', 'email', 'phone', 'notes'].includes(field)) && (operation === 'clear-value' || operation === 'field' || fieldId !== '')
  let response: Response | undefined
  if (valid) {
    const suffix = operation === 'onboarding' ? '/onboarding' : operation === 'field' ? '/field' : operation === 'value' ? `/values/${encodeURIComponent(fieldId)}` : operation === 'clear-value' ? `/values/${encodeURIComponent(fieldId)}/clear` : operation === 'archive' ? '/archive' : operation === 'unarchive' ? '/unarchive' : '/timeline'
    const body = operation === 'onboarding' ? { action: step, evidenceType, evidenceReference, engagementId, confirm: text('confirm') === 'yes' } : operation === 'field' ? { field, value, version } : operation === 'value' ? { value, version } : operation === 'clear-value' ? { version } : operation === 'archive' || operation === 'unarchive' ? {} : { type: timelineType, channel: timelineChannel, ...(timelineType === 'message' ? { direction, requestKey } : {}), text: timelineText, correctsId: correctsId || null }
    response = await fetchAuthed(authContext, { path: `${base}${suffix}`, method: 'POST', csrf, body }).catch(() => undefined)
    if (clearSessionOn401(response, clearSessionCookies)) return login()
    if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: operation === 'timeline' ? `${page}#client-timeline-heading` : page } })
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const shell = (body: string, status: number) => new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1>${body}<p><a href="${escapeHTML(page)}">${labels.back}</a></p></main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  if (response?.status === 403 || response?.status === 404) return shell(`<p role="alert">${labels.forbidden}</p>`, response.status)
  const conflict = response?.status === 412 || problem?.code === 'client-changed'
  const fields = ((problem as { fields?: Record<string, string> } | undefined)?.fields ?? {}) as Record<string, string>
  const message = conflict ? labels.changed
    : operation === 'timeline' ? (!timelineText.trim() ? labels.timelineRequired : timelineText.length > 2000 ? labels.timelineLong : fields.text?.includes('2000') ? labels.timelineLong : labels.timelineInvalid)
    : fields.displayName ? labels.nameRequired : fields.email ? labels.emailInvalid : fields.value?.includes('options') || fields.value?.includes('opciones') ? labels.valueOption : fields.value ? (operation === 'value' ? labels.valueInvalid : labels.invalid) : conflict ? labels.changed : labels.invalid
  const status = response?.status ?? (valid ? 503 : 422)
  const contextResponse = await fetchAuthed(authContext, { path: base, method: 'GET' }).catch(() => undefined)
  if (contextResponse?.status === 403 || contextResponse?.status === 404) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
  const context = await jsonOrNull<ClientDetailContext>(contextResponse)
  const permitted = operation === 'onboarding' ? context?.canUpdateOnboarding : operation === 'archive' ? context?.canArchive : operation === 'unarchive' ? context?.canRestore : context?.canUpdate
  if (!context || !permitted) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
  const hidden = (name: string, val: string) => `<input type="hidden" name="${name}" value="${escapeHTML(val)}">`
  const head = hidden('csrf', csrf) + hidden('locale', spanish ? 'es' : 'en') + hidden('operation', operation) + hidden('version', String(context.client.version))
  const alert = `<p role="alert">${escapeHTML(message)}</p>`
  if (operation === 'onboarding') {
    const description = spanish ? 'No se pudo guardar. Revisa los requisitos y la evidencia e inténtalo de nuevo.' : 'Could not save. Review the prerequisites and evidence, then try again.'
    const referenceLabel = spanish ? 'Referencia de evidencia' : 'Evidence reference'
    const confirmLabel = spanish ? 'Confirmo la activación.' : 'I confirm activation.'
    const draft = hidden('step', step) + hidden('evidenceType', evidenceType) + hidden('engagementId', engagementId)
    const reference = evidenceType === 'external' || evidenceType === 'transaction' ? `<label>${referenceLabel} <input name="evidenceReference" value="${escapeHTML(evidenceReference)}" required maxlength="500"></label>` : hidden('evidenceReference', evidenceReference)
    const confirmation = step === 'activate' ? `<label><input type="checkbox" name="confirm" value="yes" required> ${confirmLabel}</label>` : ''
    return shell(`<p role="alert">${escapeHTML(description)}</p><form method="post" action="${escapeHTML(page)}">${head}${draft}${reference}${confirmation}<button type="submit">${escapeHTML(labels.save)}</button></form>`, status)
  }
  if (operation === 'archive' || operation === 'unarchive') {
    const archiveAlert = `<p role="alert">${escapeHTML(conflict ? labels.changed : labels.failure)}</p>`
    if (operation === 'archive') {
      return shell(`${archiveAlert}<p>${archiveLabels.archiveConfirm}</p><p>${escapeHTML(context.client.displayName)}</p><form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('operation', 'archive')}<p><label><input type="checkbox" name="confirm" value="yes" required> ${archiveLabels.archiveConfirm}</label></p><p><button type="submit">${archiveLabels.archiveClient}</button></p></form>`, status)
    }
    return shell(`${archiveAlert}<form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('operation', 'unarchive')}<p><button type="submit">${archiveLabels.unarchive}</button></p></form>`, status)
  }
  if (operation === 'field') {
    const current = field === 'notes' ? context.client.notes : field === 'email' ? context.client.email : field === 'phone' ? context.client.phone : context.client.displayName
    const input = field === 'notes' ? `<textarea name="value" maxlength="5000">${escapeHTML(value)}</textarea>` : `<input name="value" type="${field === 'email' ? 'email' : field === 'phone' ? 'tel' : 'text'}" maxlength="${field === 'display_name' ? 200 : field === 'email' ? 254 : 50}" value="${escapeHTML(value)}"${field === 'display_name' ? ' required' : ''}>`
    return shell(`${alert}<p>${labels.current}: ${escapeHTML(current)}</p><form method="post" action="${escapeHTML(page)}">${head}${hidden('field', field)}<p><label>${escapeHTML(labels.fields[field] ?? field)} ${input}</label></p><p><button type="submit">${labels.save}</button></p></form>`, status)
  }
  if (operation === 'timeline' && timelineType === 'message') {
    const error = !timelineText.trim() ? labels.timelineRequired : !['incoming', 'outgoing'].includes(direction) ? (spanish ? 'Elige una dirección.' : 'Choose a direction.') : !timelineChannel ? (spanish ? 'Elige un canal.' : 'Choose a channel.') : message
    const directions = ['', 'incoming', 'outgoing'].map((item) => `<option value="${item}"${item === direction ? ' selected' : ''}>${item ? (item === 'incoming' ? (spanish ? 'Entrante' : 'Incoming') : (spanish ? 'Saliente' : 'Outgoing')) : (spanish ? 'Elige una dirección' : 'Choose a direction')}</option>`).join('')
    const channels = TIMELINE_CHANNELS.map((item) => `<option value="${item}"${item === timelineChannel ? ' selected' : ''}>${item || (spanish ? 'Elige un canal' : 'Choose a channel')}</option>`).join('')
    const retainedCorrection = correctsId && !context.timeline.some((entry) => entry.id === correctsId) ? `<option value="${escapeHTML(correctsId)}" selected>${escapeHTML(correctsId)}</option>` : ''
    const corrections = `<option value="">${spanish ? 'Ninguna' : 'None'}</option>` + retainedCorrection + context.timeline.map((entry) => `<option value="${escapeHTML(entry.id)}"${entry.id === correctsId ? ' selected' : ''}>${escapeHTML(entry.id)} — ${escapeHTML(entry.text)}</option>`).join('')
    return shell(`<p role="alert">${escapeHTML(error)}</p><form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('operation', 'timeline')}${hidden('type', 'message')}${hidden('requestKey', requestKey)}<p><label>${spanish ? 'Dirección' : 'Direction'} <select name="direction" required>${directions}</select></label></p><p><label>${labels.timelineChannel} <select name="channel" required>${channels}</select></label></p><p><label>${labels.timelineText} <textarea name="text" maxlength="2000" required>${escapeHTML(timelineText)}</textarea></label></p><p><label>${spanish ? 'Corrige la entrada (opcional)' : 'Corrects entry (optional)'} <select name="correctsId">${corrections}</select></label></p><p><button type="submit">${spanish ? 'Registrar mensaje' : 'Record message'}</button></p></form>`, status)
  }
  if (operation === 'timeline') {
    const typeOptions = TIMELINE_TYPES.map((item) => `<option value="${item}"${item === timelineType ? ' selected' : ''}>${item}</option>`).join('')
    const channelOptions = TIMELINE_CHANNELS.map((item) => `<option value="${item}"${item === timelineChannel ? ' selected' : ''}>${item}</option>`).join('')
    const correctionOptions = `<option value="">None</option>` + context.timeline.map((entry) => `<option value="${escapeHTML(entry.id)}"${entry.id === correctsId ? ' selected' : ''}>${escapeHTML(entry.id)} — ${escapeHTML(entry.text)}</option>`).join('')
    return shell(`${alert}<form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('operation', 'timeline')}<p><label>${labels.timelineText} <textarea name="text" maxlength="2000" required>${escapeHTML(timelineText)}</textarea></label></p><p><label>${labels.timelineType} <select name="type">${typeOptions}</select></label></p><p><label>${labels.timelineChannel} <select name="channel">${channelOptions}</select></label></p><p><label><select name="correctsId">${correctionOptions}</select></label></p><p><button type="submit">${labels.timelineAdd}</button></p></form>`, status)
  }
  const row = context.customValues.find((item) => item.fieldId === fieldId)
  if (!row) return shell(`<p role="alert">${labels.failure}</p>`, status)
  if (operation === 'clear-value') {
    return shell(`${alert}<p>${labels.current}: ${escapeHTML(row.displayValue || row.value || '')}</p><p>${escapeHTML(row.label)}</p><form method="post" action="${escapeHTML(page)}">${head}${hidden('fieldId', fieldId)}<p><button type="submit">${labels.clear}</button></p></form>`, status)
  }
  const choices = row.type === 'yes_no'
    ? `<option value="" disabled>Choose</option><option value="true"${value === 'true' ? ' selected' : ''}>${spanish ? 'Sí' : 'Yes'}</option><option value="false"${value === 'false' ? ' selected' : ''}>${spanish ? 'No' : 'No'}</option>`
    : row.choices.map((choice) => `<option value="${escapeHTML(choice.value)}"${choice.value === value ? ' selected' : ''}>${escapeHTML(choice.label)}</option>`).join('')
  const control = row.type === 'yes_no' || row.type === 'single_choice'
    ? `<select name="value" required>${choices}</select>`
    : `<input name="value" type="${row.type === 'date' ? 'date' : row.type === 'number' ? 'number' : 'text'}" value="${escapeHTML(value)}">`
  return shell(`${alert}<p>${labels.current}: ${escapeHTML(row.displayValue || row.value || '')}</p><form method="post" action="${escapeHTML(page)}">${head}${hidden('fieldId', fieldId)}<p><label>${escapeHTML(row.label)} ${control}</label></p><p><button type="submit">${labels.save}</button></p></form>`, status)
})
