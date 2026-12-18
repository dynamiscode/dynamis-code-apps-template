import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies } from '@tanstack/react-start/server'
import type {
  EngagementDetailContext,
  EngagementDetailResult,
  EngagementDetailValidationProblem,
  MoveEngagementDetailRequest,
  PostSelectView,
  SetEngagementAgreementRequest,
  SetEngagementAssigneeRequest,
  SetEngagementNameRequest,
  SetEngagementNextActionRequest,
  SetEngagementNotesRequest,
  SetEngagementQuoteRequest,
} from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed, publicOrigin, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { applyWorkspaceTerms } from '../lib/workspace-terms'
import type { components } from './private-ui-schema'

export type IntakeOfferingRequest = components['schemas']['IntakeOfferingRequest']

type Context = EngagementDetailContext
type Problem = EngagementDetailValidationProblem
type Result = EngagementDetailResult
type Mutation =
  | { kind: 'name'; body: SetEngagementNameRequest }
  | { kind: 'notes'; body: SetEngagementNotesRequest }
  | { kind: 'stage'; body: MoveEngagementDetailRequest }
  | { kind: 'next-action'; body: SetEngagementNextActionRequest }
  | { kind: 'quote'; body: SetEngagementQuoteRequest }
  | { kind: 'agreement'; body: SetEngagementAgreementRequest }
  | { kind: 'assignee'; body: SetEngagementAssigneeRequest }

const path = (workspaceId: number, engagementId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/${encodeURIComponent(engagementId)}/detail`

export const loadEngagementDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; engagementId: string; activityPage: number; agreementPage: number }) => input)
  .handler(async ({ data, context }): Promise<{ status: 'ok'; context: Context; csrf: string | null; offering: IntakeOfferingRequest | null } | { status: 'signed-out' } | { status: 'denied' }> => {
    const result = await loadAuthedGet<Context>(
      context,
      {
        path: `${path(data.workspaceId, data.engagementId)}?activity_page=${data.activityPage}&agreement_page=${data.agreementPage}`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load the engagement',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const offeringResponse = await fetchAuthed(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/engagements/${encodeURIComponent(data.engagementId)}/intake-offering`,
      method: 'GET',
    })
    if (clearSessionOn401(offeringResponse, clearSessionCookies)) return { status: 'signed-out' }
    if (!offeringResponse.ok && offeringResponse.status !== 404 && offeringResponse.status !== 403) throw new Error('Unable to load the offering request')
    const offering = offeringResponse.ok ? (await offeringResponse.json()) as IntakeOfferingRequest : null
    return { status: 'ok', context: result.data, csrf: context.csrfCookie, offering }
  })

export type EngagementDetailQuery = {
  workspaceId: number
  engagementId: string
  activityPage: number
  agreementPage: number
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no EngagementDetailContext
// exists for them, so none is fabricated (the loader maps them to
// redirect/notFound before this component renders).
export type EngagementDetailView = PostSelectView<{ context: Context; csrf: string | null; offering: IntakeOfferingRequest | null }>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + engagementId + validated page identity only; the
// query input holds no session/CSRF/token values (those stay server-side).
export function engagementDetailOptions(query: EngagementDetailQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'engagement-detail',
      {
        workspaceId: query.workspaceId,
        engagementId: query.engagementId,
        activityPage: query.activityPage,
        agreementPage: query.agreementPage,
      },
    ] as const,
    queryFn: () => loadEngagementDetail({ data: query }),
    select: (result): EngagementDetailView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf, offering: result.offering }
        : result,
  })
}

export const mutateEngagementDetail = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; engagementId: string; csrf: string; mutation: Mutation }) => {
    if (!['name', 'notes', 'stage', 'next-action', 'quote', 'agreement', 'assignee'].includes(input.mutation?.kind)) {
      throw new Error('Invalid engagement action')
    }
    return input
  })
  .handler(async ({ data, context }): Promise<{ status: number; result: Result | null; problem: Problem | null }> => {
    const outcome = await mutateAuthed<Result>(
      context,
      {
        path: `${path(data.workspaceId, data.engagementId)}/${data.mutation.kind}`,
        csrf: data.csrf,
        body: data.mutation.body,
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      result: outcome.result,
      problem: outcome.problem as Problem | null,
    }
  })

// Native form submissions use the same private API and explicit CSRF token as
// hydrated mutations. A rejected draft stays in the response, never in a URL.
export const handleEngagementDetailPost = createServerOnlyFn(async (request: Request, workspace: string, engagementId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8' }
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) {
    return new Response('Request origin is not allowed.', { status: 403, headers })
  }
  const workspaceId = Number(workspace)
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !engagementId) {
    return new Response('Invalid engagement.', { status: 400, headers })
  }
  const cookies = getCookies()
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { Location: new URL('/login', publicOrigin).href, 'Cache-Control': 'private, no-store' } })
  const form = await request.formData()
  const value = (name: string) => String(form.get(name) ?? '')
  let submitted: unknown
  try { submitted = JSON.parse(value('_context')) } catch { return new Response('Invalid request.', { status: 400, headers }) }
  if (typeof submitted !== 'object' || submitted === null ||
      !('csrf' in submitted) || typeof submitted.csrf !== 'string' || !submitted.csrf ||
      !('revision' in submitted) || typeof submitted.revision !== 'string' ||
      !('version' in submitted) || typeof submitted.version !== 'number' ||
      !('stage' in submitted) || typeof submitted.stage !== 'string') {
    return new Response('Invalid request.', { status: 400, headers })
  }
  const es = 'locale' in submitted && submitted.locale === 'es'
  let workItemLabels = { singular: '', plural: '' }
  const t = (en: string, spanish: string) => applyWorkspaceTerms({ value: es ? spanish : en }, es ? 'es' : 'en', workItemLabels.singular, workItemLabels.plural).value
  let mutation: Mutation
  if (form.has('name')) mutation = { kind: 'name', body: { name: value('name') } }
  else if (form.has('notes')) mutation = { kind: 'notes', body: { notes: value('notes'), revision: submitted.revision } }
  else if (form.has('stageId')) mutation = { kind: 'stage', body: { stageId: value('stageId'), expectedStageId: submitted.stage } }
  else if (form.has('text')) mutation = { kind: 'next-action', body: { text: value('text'), dueDate: value('dueDate'), ownerId: Number(value('ownerId')), version: submitted.version, clear: false } }
  else if (form.has('status')) mutation = { kind: 'quote', body: { status: value('status'), amount: value('amount'), dateSent: value('dateSent') } }
  else if (form.has('fileId')) mutation = { kind: 'agreement', body: { recorded: form.has('recorded'), fileId: value('selectedFile') || value('fileId') } }
  else if (form.has('assigneeId')) mutation = { kind: 'assignee', body: { assigneeId: Number(value('assigneeId')) } }
  else mutation = { kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: submitted.version, clear: true } }
  // fetchAuthed (not mutateAuthed): native retry page needs the raw Response
  // (status/problem/body are re-rendered below, OK body is never parsed).
  const auth = {
    session: cookies[sessionCookieName],
    origin: request.headers.get('origin') ?? undefined,
    requestId: request.headers.get('x-request-id') ?? undefined,
  }
  const response = await fetchAuthed(auth, {
    path: `${path(workspaceId, engagementId)}/${mutation.kind}`, method: 'POST',
    csrf: submitted.csrf, body: mutation.body,
  })
  if (clearSessionOn401(response, clearSessionCookies)) return new Response(null, { status: 303, headers: { Location: new URL('/login', publicOrigin).href, 'Cache-Control': 'private, no-store' } })
  if (response.ok) {
    const url = new URL(request.url)
    const location = new URL(`/workspaces/${encodeURIComponent(workspace)}/engagements/${encodeURIComponent(engagementId)}${url.search}`, publicOrigin)
    return new Response(null, { status: 303, headers: { Location: location.href, 'Cache-Control': 'private, no-store' } })
  }
  const problem = await readProblem(response) as Problem | undefined
  let snapshot: Context | null = null
  try {
    const read = await fetchAuthed(auth, { path: path(workspaceId, engagementId), method: 'GET' })
    if (read.ok) snapshot = await read.json()
  } catch {
    snapshot = null
  }
  if (snapshot) workItemLabels = { singular: snapshot.workItemLabelSingular ?? '', plural: snapshot.workItemLabelPlural ?? '' }
  const escape = (v: string) => v.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
  const labels: Record<string, [string, string]> = {
    name: ['Name', 'Nombre'], notes: ['Notes', 'Notas'], stageId: ['Stage', 'Etapa'],
    text: ['Action', 'Acción'], dueDate: ['Due date', 'Fecha límite'], ownerId: ['Owner', 'Responsable'],
    status: ['Status', 'Estado'], amount: ['Amount', 'Importe'], dateSent: ['Date sent', 'Fecha de envío'],
    fileId: ['File ID', 'ID del archivo'], selectedFile: ['Selected file', 'Archivo seleccionado'], assigneeId: ['Assignee', 'Asignado a'],
  }
  const fields = [...form.entries()].filter(([key]) => key !== '_context')
  const controls = fields.map(([key, entry]) => {
    const names = labels[key] ?? [key, key]
    const label = escape(t(names[0], names[1]))
    const contents = escape(String(entry))
    return key === 'recorded'
      ? `<label><input type="checkbox" name="recorded" checked> ${t('Signed agreement recorded', 'Acuerdo firmado registrado')}</label>`
      : `<label>${label}<textarea name="${escape(key)}">${contents}</textarea></label>`
  }).join('') + (mutation.kind === 'agreement' && !form.has('recorded') ? `<label><input type="checkbox" name="recorded"> ${t('Signed agreement recorded', 'Acuerdo firmado registrado')}</label>` : '')
  const fieldHints: Record<string, string> = {
    name: 'Introduce un nombre válido de hasta 200 caracteres.', notes: 'Las notas deben contener texto válido de hasta 5000 caracteres.',
    stageId: 'Selecciona una etapa disponible.', text: 'Introduce una acción de hasta 5000 caracteres cuando haya responsable o fecha límite.',
    dueDate: 'Introduce una fecha válida con formato AAAA-MM-DD.', ownerId: 'Selecciona un miembro válido como responsable.',
    status: 'Selecciona un estado válido.', amount: 'Introduce un importe válido.', dateSent: 'Introduce una fecha de envío válida.',
    fileId: 'Selecciona un archivo disponible.', assigneeId: 'Selecciona un miembro válido.',
  }
  const errors = Object.entries(problem?.fields ?? {}).map(([key, message]) => {
    const names = labels[key] ?? [key, key]
    return `<li>${escape(t(names[0], names[1]))}: ${escape(es ? (fieldHints[key] ?? 'Revisa este campo.') : message)}</li>`
  }).join('')
  let current = ''
  let retryContext = value('_context')
  let retryLabel = t('Retry', 'Volver a intentar')
  if (response.status === 409) {
    if (snapshot) {
      const item = snapshot.engagement
      const entries: [string, string][] = mutation.kind === 'notes' ? [[t('Notes', 'Notas'), item.notes]] :
        mutation.kind === 'stage' ? [[t('Stage', 'Etapa'), snapshot.stages.find((stage) => stage.id === item.stageId)?.name ?? item.stageId]] :
        [[t('Action', 'Acción'), item.nextAction.text], [t('Due date', 'Fecha límite'), item.nextAction.dueDate], [t('Owner', 'Responsable'), snapshot.members.find((member) => member.id === item.nextAction.ownerId)?.email ?? String(item.nextAction.ownerId)]]
      current = `<h2>${t('Current values', 'Valores actuales')}</h2><dl>${entries.map(([label, currentValue]) => `<dt>${escape(label)}</dt><dd><pre>${escape(currentValue)}</pre></dd>`).join('')}</dl>`
      retryContext = JSON.stringify({ csrf: submitted.csrf, revision: item.notesRevision, version: item.actionVersion, stage: item.stageId, locale: snapshot.locale })
      retryLabel = t('Retry using these current values', 'Volver a intentar con estos valores actuales')
    }
  }
  const draft = controls || `<p>${t('Clear next action', 'Borrar próxima acción')}</p>`
  const title = t('Engagement not saved', 'No se guardó la gestión')
  const message = es ? (response.status === 409 ? 'Este registro cambió. Revisa los valores actuales y tu borrador antes de volver a intentarlo.' : response.status === 422 ? 'Revisa los campos indicados y vuelve a intentarlo.' : 'No se pudo guardar la gestión.') : (problem?.detail ?? 'Unable to save the engagement.')
  return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${title}</title><main><h1>${title}</h1><div role="alert"><p>${escape(message)}</p>${errors ? `<ul>${errors}</ul>` : ''}</div>${current}<h2>${t('Your draft', 'Tu borrador')}</h2><form method="post">${draft}<button type="submit" name="_context" value="${escape(retryContext)}">${retryLabel}</button></form><p><a href="${escape(new URL(request.url).pathname)}">${t('Return to the current engagement', 'Volver a la gestión actual')}</a></p></main></html>`, { status: response.status, headers })
})
