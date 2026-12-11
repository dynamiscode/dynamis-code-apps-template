import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateNewEngagementRequest,
  CreateNewEngagementResult,
  NewEngagementContext,
  NewEngagementValidationProblem,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type NewEngagementLoadResult =
  | { status: 'ok'; context: NewEngagementContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type NewEngagementQuery = { workspaceId: number; client?: string; q?: string; page?: number }

const newEngagementPath = (workspaceId: number, query?: NewEngagementQuery) => {
  const params = new URLSearchParams()
  if (query?.client) params.set('client', query.client)
  if (query?.q) params.set('q', query.q)
  if (query?.page) params.set('page', String(query.page))
  const suffix = params.toString()
  return `/_internal/ui/v1/workspaces/${workspaceId}/engagements/new${suffix ? `?${suffix}` : ''}`
}

export const loadNewEngagement = createServerFn({ method: 'GET' })
  .validator((input: NewEngagementQuery) => input)
  .handler(async ({ data }): Promise<NewEngagementLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: newEngagementPath(data.workspaceId, data),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load new engagement')
    }
    return {
      status: 'ok',
      context: (await response.json()) as NewEngagementContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query(), the
// loader-data suspense read, and the picker useQuery alike), so server
// and client render the same view. signed-out/denied stay bare
// discriminants: no NewEngagementContext exists for them, so none is
// fabricated.
export type NewEngagementView =
  | {
      status: 'ok'
      context: NewEngagementContext
      csrf: string | null
      workspaceId: number
      clients: NewEngagementContext['clients']
      total: number
      page: number
      search: string
      stages: NewEngagementContext['stages']
      selectedClient: NewEngagementContext['selectedClient']
      invalidClient: boolean
      canManageFields: boolean
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component reads.
// Key/input carry workspaceId + validated client/q/page identity only;
// the csrf returned by the fn is response data, never key/input material.
export function newEngagementOptions(query: NewEngagementQuery) {
  return queryOptions({
    // staleTime 0: never serve the router-wide cache across navigations.
    staleTime: 0,
    queryKey: [
      'new-engagement',
      {
        workspaceId: query.workspaceId,
        client: query.client,
        q: query.q,
        page: query.page,
      },
    ] as const,
    queryFn: () => loadNewEngagement({ data: query }),
    select: (result): NewEngagementView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.context,
            csrf: result.csrf,
            workspaceId: result.context.workspaceId,
            clients: result.context.clients,
            total: result.context.total,
            page: result.context.page,
            search: result.context.search,
            stages: result.context.stages,
            selectedClient: result.context.selectedClient,
            invalidClient: result.context.invalidClient,
            canManageFields: result.context.canManageFields,
          }
        : result,
  })
}

export type NewEngagementOutcome =
  | { status: number; result: CreateNewEngagementResult | null; problem: NewEngagementValidationProblem | null }

export const createNewEngagement = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateNewEngagementRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<NewEngagementOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: newEngagementPath(data.workspaceId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return {
        status: response.status,
        result: null,
        problem: ((await readProblem(response)) ?? null) as NewEngagementValidationProblem | null,
      }
    return {
      status: response.status,
      result: (await response.json()) as CreateNewEngagementResult,
      problem: null,
    }
  })

export const handleNewEngagementPost = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8' }
  const workspaceId = Number(workspace)
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin || !Number.isSafeInteger(workspaceId) || workspaceId < 1) {
    return new Response('Request not permitted.', { status: 403, headers })
  }
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { 'Cache-Control': 'private, no-store', Location: new URL(`/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}/engagements/new`)}`, publicOrigin).href } })
  if (!cookies[sessionCookieName]) return login()
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const csrf = field('csrf')
  if (!csrf) return new Response('Request not permitted.', { status: 403, headers })
  const draft = { name: field('name'), clientId: field('client'), stageId: field('stage'), notes: field('notes') }
  const intent = field('intent')
  const isPicker = intent === 'search' || intent === 'previous' || intent === 'next'
  const inputPage = Number(field('page'))
  const page = isPicker && intent !== 'search' && Number.isSafeInteger(inputPage) && inputPage > 0
    ? Math.max(1, inputPage + (intent === 'next' ? 1 : -1)) : 1
  let status = 200
  let problem: NewEngagementValidationProblem | null = null
  if (!isPicker) {
    try {
      const response = await privateUIFetch({
        path: newEngagementPath(workspaceId), method: 'POST', session: cookies[sessionCookieName], csrf,
        origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined,
        body: JSON.stringify(draft),
      })
      if (response.status === 401) { clearSessionCookies(); return login() }
      if (response.ok) {
        const result: CreateNewEngagementResult = await response.json()
        const destination = result.engagement.id ? `/workspaces/${workspaceId}/engagements/${encodeURIComponent(result.engagement.id)}` : `/workspaces/${workspaceId}`
        return new Response(null, { status: 303, headers: { 'Cache-Control': 'private, no-store', Location: new URL(destination, publicOrigin).href } })
      }
      status = response.status
      problem = (await readProblem(response)) as NewEngagementValidationProblem | null
    } catch {
      status = 502
    }
  }
  let context: NewEngagementContext | null = null
  try {
    const response = await privateUIFetch({
      path: newEngagementPath(workspaceId, { workspaceId, client: draft.clientId, q: field('q'), page }),
      method: 'GET', session: cookies[sessionCookieName],
    })
    if (response.status === 401) { clearSessionCookies(); return login() }
    if (response.ok) context = await response.json()
  } catch {
    if (status === 200) status = 502
  }
  const es = field('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
  const options = (items: { id: string; name: string }[], selected: string) => items.map((item) => `<option value="${escape(item.id)}"${item.id === selected ? ' selected' : ''}>${escape(item.name)}</option>`).join('')
  const clients = context?.clients ?? []
  const selectedClient = context?.selectedClient
  const clientOptions = selectedClient && !clients.some((client) => client.id === selectedClient.id) ? [selectedClient, ...clients] : clients
  const errors = problem?.fields ?? {}
  const error = (key: string, en: string, spanish: string) => errors[key] ? `<p role="alert">${t(en, spanish)}</p>` : ''
  const title = t('Create engagement', 'Crear gestión')
  const message = status === 403 ? t('You do not have permission to make this change.', 'No tienes permiso para realizar este cambio.') : t('The engagement could not be saved. Review your draft and try again.', 'No se pudo guardar la gestión. Revisa el borrador e inténtalo de nuevo.')
  const body = `<!doctype html><html lang="${es ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${title}</title><style>body{font:1rem system-ui;margin:0}main{max-width:42rem;margin:auto;padding:1rem}label{display:block;margin-top:1rem}input,select,textarea,button{font:inherit;max-width:100%;box-sizing:border-box}input,select,textarea{display:block;width:100%;padding:.6rem}button{padding:.65rem;margin:.5rem .5rem 0 0}textarea{min-height:8rem}a:focus-visible,button:focus-visible,input:focus-visible,select:focus-visible,textarea:focus-visible{outline:3px solid}</style></head><body><main><a href="/workspaces/${workspaceId}/engagements">${t('Back to engagements', 'Volver a gestiones')}</a><h1>${title}</h1>${status !== 200 ? `<p role="alert">${message}</p>` : ''}<form method="post" action="/workspaces/${workspaceId}/engagements/new"><input type="hidden" name="csrf" value="${escape(csrf)}"><input type="hidden" name="locale" value="${es ? 'es' : 'en'}"><input type="hidden" name="page" value="${context?.page ?? page}"><label for="name">${t('Name', 'Nombre')}</label><input id="name" name="name" maxlength="200" value="${escape(draft.name)}" required>${error('name', 'Enter a valid name of up to 200 characters.', 'Introduce un nombre válido de hasta 200 caracteres.')}<label for="client">${t('Client', 'Cliente')}</label><select id="client" name="client" required><option value="">${t('Choose a client', 'Selecciona un cliente')}</option>${options(clientOptions.map((client) => ({ id: client.id, name: client.displayName })), draft.clientId)}</select>${error('client', 'Select an available client in this workspace.', 'Selecciona un cliente disponible en este espacio de trabajo.')}<label for="q">${t('Search clients', 'Buscar clientes')}</label><input id="q" name="q" type="search" maxlength="200" value="${escape(field('q'))}"><button type="submit" formnovalidate name="intent" value="search">${t('Search', 'Buscar')}</button>${context && context.page > 1 ? `<button type="submit" formnovalidate name="intent" value="previous">${t('Previous page', 'Página anterior')}</button>` : ''}${context && context.page * 25 < context.total ? `<button type="submit" formnovalidate name="intent" value="next">${t('Next page', 'Página siguiente')}</button>` : ''}<label for="stage">${t('Stage', 'Etapa')}</label><select id="stage" name="stage" required><option value="">${t('Select an open stage', 'Selecciona una etapa abierta')}</option>${options(context?.stages ?? [], draft.stageId)}</select>${error('stage', 'Select a valid open stage.', 'Selecciona una etapa abierta válida.')}<label for="notes">${t('Notes (optional)', 'Notas (opcional)')}</label><textarea id="notes" name="notes" maxlength="5000">${escape(draft.notes)}</textarea>${error('notes', 'Notes must be valid text of at most 5,000 characters.', 'Las notas deben contener texto válido de hasta 5000 caracteres.')}<button type="submit">${title}</button></form></main></body></html>`
  return new Response(body, { status, headers })
})
