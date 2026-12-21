import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { z } from 'zod'
import { csrfCookieName, fetchAuthed, loadAuthedGet, publicOrigin, sessionCookieName, type PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { SECURITY_HEADERS } from './native-form'

const eventSchema = z.object({ version: z.number().int(), purpose: z.string(), channel: z.string(), decision: z.string(), source: z.string(), policyVersion: z.string(), wording: z.string(), address: z.string(), createdAt: z.string(), actorId: z.string().nullable() })
const contextSchema = z.object({ client: z.object({ id: z.string(), displayName: z.string(), email: z.string() }), current: z.record(z.string(), eventSchema), canRecord: z.boolean(), history: z.array(eventSchema), page: z.number(), hasMore: z.boolean() })
export type CommunicationPreferences = z.infer<typeof contextSchema>
const dispatchSchema = z.object({
  id: z.string(), clientId: z.string(), purpose: z.string(), channel: z.string(), template: z.string(),
  sourceType: z.string(), sourceId: z.number(), sourceVersion: z.string(), recipientAddress: z.string(),
  grantVersion: z.number(), status: z.string(), attemptCount: z.number(), lastError: z.string(),
  providerMessageId: z.string(), createdAt: z.string(), updatedAt: z.string(),
  firstAttemptAt: z.string().nullable(), lastAttemptAt: z.string().nullable(), completedAt: z.string().nullable(),
})
export type EmailDispatch = z.infer<typeof dispatchSchema>
const dispatchListSchema = z.object({ dispatches: z.array(dispatchSchema), page: z.number(), hasMore: z.boolean() })

const apiPath = (workspaceId: number, clientId: string) => `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/communication-preferences`
const dispatchPath = (workspaceId: number, clientId: string) => `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/communication-dispatches`
export const fetchCommunicationPreferences = createServerOnlyFn(async (context: PrivateUIContext, data: { workspaceId: number; clientId: string; page?: number; dispatchPage?: number }) => {
  const [result, dispatchResult] = await Promise.all([
    loadAuthedGet<unknown>(context, { path: `${apiPath(data.workspaceId, data.clientId)}?page=${data.page ?? 1}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load communication preferences' }, { onUnauthorized: () => clearSessionCookies() }),
    loadAuthedGet<unknown>(context, { path: `${dispatchPath(data.workspaceId, data.clientId)}?page=${data.dispatchPage ?? 1}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load email delivery history' }, { onUnauthorized: () => clearSessionCookies() }),
  ])
  if (result.status !== 'ok') return result
  if (dispatchResult.status !== 'ok') {
    return { status: 'ok' as const, preferences: contextSchema.parse(result.data), dispatches: [] as EmailDispatch[], dispatchPage: data.dispatchPage ?? 1, dispatchesHasMore: false, dispatchesUnavailable: true }
  }
  const parsedDispatches = dispatchListSchema.parse(dispatchResult.data)
  return { status: 'ok' as const, preferences: contextSchema.parse(result.data), dispatches: parsedDispatches.dispatches, dispatchPage: parsedDispatches.page, dispatchesHasMore: parsedDispatches.hasMore, dispatchesUnavailable: false }
})
export const loadCommunicationPreferences = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string; page?: number; dispatchPage?: number }) => data)
  .handler(async ({ data, context }) => {
    const result = await fetchCommunicationPreferences(context, data)
    return result.status === 'ok' ? { ...result, csrf: context.csrfCookie } : result
  })

const escape = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)
export const handleCommunicationPreference = createServerOnlyFn(async (request: Request, rawWorkspaceId: string, clientId: string): Promise<Response> => {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1 || !clientId) return new Response('Invalid request', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/clients/${encodeURIComponent(clientId)}/communication-preferences`
  const clientPage = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/clients/${encodeURIComponent(clientId)}`
  const cookies = getCookies()
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const purpose = value('purpose'), decision = value('decision')
  const spanish = value('locale') === 'es'
  if (!['operational', 'promotional'].includes(purpose) || !['granted', 'withdrawn'].includes(decision)) return new Response('Invalid form', { status: 400, headers })
  const expectedVersion = Number(value('expectedVersion'))
  if (!Number.isSafeInteger(expectedVersion) || expectedVersion < 0) return new Response('Invalid form', { status: 400, headers })
  const body = { purpose, decision, source: value('source'), policyVersion: value('policyVersion'), wording: value('wording'), expectedVersion }
  const auth = { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const response = await fetchAuthed(auth, { path: apiPath(workspaceId, clientId), method: 'POST', csrf, body }).catch(() => undefined)
  if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: clientPage } })
  if (response?.status === 403 || response?.status === 404) return new Response('The requested client is not available.', { status: response.status, headers })
  const latest = await fetchAuthed(auth, { path: apiPath(workspaceId, clientId), method: 'GET' }).catch(() => undefined)
  if (latest?.status === 403 || latest?.status === 404) return new Response('The requested client is not available.', { status: latest.status, headers })
  const parsed = latest?.ok ? contextSchema.safeParse(await latest.json()) : undefined
  if (parsed?.success && !parsed.data.canRecord) return new Response('The requested client is not available.', { status: 403, headers })
  const current = parsed?.success ? parsed.data.current[purpose] : undefined
  const canRetry = parsed?.success === true
  const labels = spanish ? {
    title: 'Preferencia de comunicación', current: 'Decisión guardada', unavailable: 'No disponible; copia el borrador antes de volver al cliente.', granted: 'Permiso registrado', withdrawn: 'Retirado', unset: 'Sin registrar',
    unavailableError: 'No se pudo cargar la decisión actual. Tu borrador aparece abajo.', conflict: 'La preferencia cambió. Revisa la decisión guardada antes de reintentar.', invalid: 'No se guardó la preferencia. Revisa los campos e inténtalo de nuevo.', uncertain: 'No se pudo confirmar el guardado. Revisa la decisión guardada antes de reintentar.',
    source: 'Fuente', policy: 'Versión de la política', wording: 'Texto exacto presentado', grant: 'Registrar permiso', withdraw: 'Registrar retirada', cancel: 'Cancelar y volver al cliente',
  } : {
    title: 'Communication preference', current: 'Current saved decision', unavailable: 'Unavailable; copy your draft before returning to the client.', granted: 'Permission recorded', withdrawn: 'Withdrawn', unset: 'Not recorded',
    unavailableError: 'The current decision could not be loaded. Your draft is shown below.', conflict: 'The preference changed. Review the current saved decision before retrying.', invalid: 'The preference was not saved. Check all fields and try again.', uncertain: 'The save could not be confirmed. Review the current saved decision before retrying.',
    source: 'Source', policy: 'Policy version', wording: 'Exact wording presented', grant: 'Record permission', withdraw: 'Record withdrawal', cancel: 'Cancel and return to client',
  }
  const saved = !canRetry ? labels.unavailable : current ? `${current.decision === 'granted' ? labels.granted : labels.withdrawn} — ${current.createdAt} — ${current.source}` : labels.unset
  const message = !canRetry ? labels.unavailableError : response?.status === 412 ? labels.conflict : response?.status === 422 ? labels.invalid : labels.uncertain
  const hidden = (name: string, data: string) => `<input type="hidden" name="${name}" value="${escape(data)}">`
  const html = `<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1><p role="alert">${escape(message)}</p><p>${labels.current}: ${escape(saved)}</p><form method="post" action="${escape(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('purpose', purpose)}${hidden('decision', decision)}${hidden('expectedVersion', String(current?.version ?? 0))}<p>${escape(purpose)} email — ${decision === 'granted' ? labels.grant : labels.withdraw}</p><p><label for="source">${labels.source}</label><input id="source" name="source" required maxlength="2000" value="${escape(body.source)}"></p><p><label for="policyVersion">${labels.policy}</label><input id="policyVersion" name="policyVersion" required maxlength="2000" value="${escape(body.policyVersion)}"></p><p><label for="wording">${labels.wording}</label><textarea id="wording" name="wording" required maxlength="2000">${escape(body.wording)}</textarea></p><button type="submit" ${canRetry ? '' : 'disabled'}>${decision === 'granted' ? labels.grant : labels.withdraw}</button></form><p><a href="${escape(clientPage)}">${labels.cancel}</a></p></main></body></html>`
  return new Response(html, { status: response?.status ?? 503, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
})
