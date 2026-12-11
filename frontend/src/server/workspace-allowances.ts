import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { AttestWorkspaceCreatorRequest, Problem, SetWorkspaceAllowanceRequest, WorkspaceAllowanceContext, WorkspaceAllowanceResult } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceAllowancesLoadResult =
  | { status: 'ok'; allowances: WorkspaceAllowanceContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied'; reason: 'mfa-required' | 'forbidden' }

export const loadWorkspaceAllowances = createServerFn({ method: 'GET' }).handler(async (): Promise<WorkspaceAllowancesLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const context = {
    session: cookies[sessionCookieName],
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
  }
  const result = await loadAuthedGet<
    WorkspaceAllowanceContext,
    false,
    { status: 'denied'; reason: 'mfa-required' | 'forbidden' }
  >(
    context,
    {
      path: '/_internal/ui/v1/admin/workspace-allowances',
      mapStatus: (status, problem, parseError) => {
        if (status === 403 && parseError) throw parseError
        return status === 403
          ? { status: 'denied', reason: problem?.code === 'mfa-required' ? 'mfa-required' : 'forbidden' }
          : null
      },
      errorMessage: 'Unable to load workspace allowances',
    },
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (result.status === 'signed-out') return result
  if (result.status === 'denied')
    return { status: 'denied', reason: 'reason' in result ? result.reason : 'forbidden' }
  return { status: 'ok', allowances: result.data, csrf: cookies[csrfCookieName] ?? null }
})
// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants.
export type WorkspaceAllowancesView =
  | { status: 'ok'; accounts: WorkspaceAllowanceContext['accounts']; incomplete: boolean; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied'; reason: 'mfa-required' | 'forbidden' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Loader takes no input and route has no validateSearch/filters/page,
// so resource identity alone is the complete key. Key holds no
// session/CSRF/token values.
export function workspaceAllowancesOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-allowances'] as const,
    queryFn: () => loadWorkspaceAllowances(),
    select: (result): WorkspaceAllowancesView =>
      result.status === 'ok'
        ? { status: 'ok', accounts: result.allowances.accounts, incomplete: result.allowances.incomplete, csrf: result.csrf }
        : result,
  })
}

export type SetAllowanceOutcome =
  | { status: number; result: WorkspaceAllowanceResult | null; problem: Problem | null }

export const setWorkspaceAllowance = createServerFn({ method: 'POST' })
  .validator((input: { userId: number; body: SetWorkspaceAllowanceRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<SetAllowanceOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    return mutateAuthed<WorkspaceAllowanceResult>(
      context,
      {
        path: `/_internal/ui/v1/admin/workspace-allowances/${encodeURIComponent(data.userId)}`,
        method: 'PUT',
        csrf: data.csrf,
        body: data.body,
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

export type AttestCreatorOutcome =
  | { status: number; recorded: boolean; problem: Problem | null }

export const attestWorkspaceCreator = createServerFn({ method: 'POST' })
  .validator((input: { body: AttestWorkspaceCreatorRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<AttestCreatorOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/admin/workspace-allowances/attest',
      method: 'POST',
      csrf: data.csrf,
      body: data.body,
    })
    clearSessionOn401(response, clearSessionCookies)
    if (!response.ok) return { status: response.status, recorded: false, problem: (await readProblem(response)) ?? null }
    return { status: response.status, recorded: true, problem: null }
  })

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

const ALLOWANCE_PAGE = '/admin/workspace-allowances'

// Ordinary POST (not a serverFn) so allowance saves, the review confirmation,
// and attestations work with JavaScript disabled; failures re-render the
// affected form with the draft preserved, and a review-required result
// re-renders the confirmation form with the reviewed count.
export const handleWorkspaceAllowanceNative = createServerOnlyFn(async (request: Request): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(ALLOWANCE_PAGE)}` } })
  if (!cookies[sessionCookieName]) return login()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = text('locale') === 'es'
  const labels = spanish
    ? { title: 'Límites de espacios de trabajo', allowanceInvalid: 'Ingresa un número entero no negativo o deja el límite en blanco para ilimitado.', save: 'Guardar', allowance: 'Límite', userId: 'ID de usuario', reviewBody: 'Este límite está por debajo del conteo actual o la atribución está incompleta. Confirma solo tras revisar el conteo actual.', reviewConfirm: 'Revisé el conteo actual y el estado de atribución.', reviewButton: 'Confirmar y guardar', currentCount: 'Conteo actual', unable: 'No se pudo guardar este límite. Inténtalo de nuevo.', forbidden: 'Se requiere acceso de administrador de la instancia para ver los límites de espacios.', workspaceId: 'ID del espacio', reference: 'Referencia de evidencia', attested: 'Verifiqué esta evidencia del creador.', attestInvalid: 'Revisa el ID del espacio, el usuario, la referencia y la atestación.', attestButton: 'Registrar atestación', attestUnable: 'No se pudo registrar esta atestación. Inténtalo de nuevo.', back: 'Volver a los límites' }
    : { title: 'Workspace allowances', allowanceInvalid: 'Enter a non-negative whole number or leave the allowance blank for unlimited.', save: 'Save', allowance: 'Allowance', userId: 'User ID', reviewBody: 'This allowance is below the current count, or creator attribution is incomplete. Confirm only after reviewing the current count.', reviewConfirm: 'I reviewed the current count and attribution status.', reviewButton: 'Confirm and save', currentCount: 'Current count', unable: 'Unable to save this allowance. Please try again.', forbidden: 'Instance administrator access is required to view workspace allowances.', workspaceId: 'Workspace ID', reference: 'Evidence reference', attested: 'I verified this creator evidence.', attestInvalid: 'Check the workspace ID, user, reference and attestation.', attestButton: 'Record attestation', attestUnable: 'Unable to record this attestation. Please try again.', back: 'Back to workspace allowances' }
  const page = (body: string, status: number) => new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1>${body}<p><a href="${ALLOWANCE_PAGE}">${labels.back}</a></p></main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  const hidden = (name: string, value: string) => `<input type="hidden" name="${name}" value="${escapeHTML(value)}">`
  const base = hidden('csrf', csrf) + hidden('locale', spanish ? 'es' : 'en')
  const operation = text('operation')
  const requestId = request.headers.get('x-request-id') ?? undefined
  const origin = request.headers.get('origin') ?? undefined
  const session = cookies[sessionCookieName]
  const context = { session, origin, requestId }
  if (operation === 'attest') {
    const workspaceId = Number(text('workspaceId').trim())
    const userId = Number(text('userId').trim())
    const reference = text('reference').trim()
    const attested = text('attested') === 'yes'
    const valid = Number.isSafeInteger(workspaceId) && workspaceId > 0 && Number.isSafeInteger(userId) && userId > 0 && reference !== '' && attested
    let message = labels.attestInvalid
    let status = 422
    if (valid) {
      message = labels.attestUnable
      status = 503
      const response = await fetchAuthed(context, { path: '/_internal/ui/v1/admin/workspace-allowances/attest', method: 'POST', csrf, body: { workspaceId, userId, reference, attested: true } }).catch(() => undefined)
      if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: ALLOWANCE_PAGE } })
      if (clearSessionOn401(response, clearSessionCookies)) return login()
      const problem = response ? await readProblem(response).catch(() => undefined) : undefined
      if (response?.status === 403) return page(`<p role="alert">${labels.forbidden}</p>`, 403)
      if (problem?.code === 'creator-evidence-invalid') message = labels.attestInvalid
      else if (problem?.detail) message = problem.detail
      if (response) status = response.status
    }
    return page(`<p role="alert">${escapeHTML(message)}</p><form method="post" action="${ALLOWANCE_PAGE}">${base}${hidden('operation', 'attest')}<p><label>${labels.workspaceId} <input name="workspaceId" inputmode="numeric" value="${escapeHTML(text('workspaceId'))}" required></label></p><p><label>${labels.userId} <input name="userId" inputmode="numeric" value="${escapeHTML(text('userId'))}" required></label></p><p><label>${labels.reference} <input name="reference" value="${escapeHTML(text('reference'))}" required></label></p><p><label><input type="checkbox" name="attested" value="yes"${attested ? ' checked' : ''}> ${labels.attested}</label></p><p><button type="submit">${labels.attestButton}</button></p></form>`, status)
  }
  if (operation !== 'allowance' && operation !== 'allowance-confirm') return new Response('Invalid form', { status: 400, headers })
  const userId = Number(text('userId'))
  if (!Number.isSafeInteger(userId) || userId <= 0) return new Response('Invalid form', { status: 400, headers })
  const limitText = text('limit').trim()
  const limit = limitText === '' ? null : /^\d+$/.test(limitText) ? Number(limitText) : undefined
  const confirm = operation === 'allowance-confirm'
  const reviewCount = Number(text('reviewCount'))
  const reviewIncomplete = text('reviewIncomplete') === 'true'
  const allowanceForm = (message: string, status: number) => page(`<p role="alert">${escapeHTML(message)}</p><form method="post" action="${ALLOWANCE_PAGE}">${base}${hidden('operation', 'allowance')}${hidden('userId', String(userId))}<p><label>${labels.allowance} <input name="limit" inputmode="numeric" value="${escapeHTML(text('limit'))}"></label></p><p><button type="submit">${labels.save}</button></p></form>`, status)
  const reviewForm = (message: string, status: number, account: WorkspaceAllowanceResult['account'], incomplete: boolean) => page(`<p role="alert">${escapeHTML(message)}</p><p>${labels.reviewBody}</p><p>${labels.currentCount}: ${account.count} · ${labels.allowance}: ${account.limit === null ? '' : account.limit}</p><form method="post" action="${ALLOWANCE_PAGE}">${base}${hidden('operation', 'allowance-confirm')}${hidden('userId', String(userId))}${hidden('limit', limitText)}${hidden('reviewCount', String(account.count))}${hidden('reviewIncomplete', incomplete ? 'true' : 'false')}<p><label><input type="checkbox" name="confirm" value="yes" required> ${labels.reviewConfirm}</label></p><p><button type="submit">${labels.reviewButton}</button></p></form>`, status)
  if (limit === undefined || !Number.isSafeInteger(userId)) return allowanceForm(labels.allowanceInvalid, 422)
  if (confirm && text('confirm') !== 'yes') return page(`<p role="alert">${labels.reviewConfirm}</p><form method="post" action="${ALLOWANCE_PAGE}">${base}${hidden('operation', 'allowance-confirm')}${hidden('userId', String(userId))}${hidden('limit', limitText)}${hidden('reviewCount', String(reviewCount))}${hidden('reviewIncomplete', reviewIncomplete ? 'true' : 'false')}<p><label><input type="checkbox" name="confirm" value="yes" required> ${labels.reviewConfirm}</label></p><p><button type="submit">${labels.reviewButton}</button></p></form>`, 422)
  const body: SetWorkspaceAllowanceRequest = confirm ? { limit, confirm: true, reviewCount, reviewIncomplete } : { limit }
  const response = await fetchAuthed(context, { path: `/_internal/ui/v1/admin/workspace-allowances/${encodeURIComponent(userId)}`, method: 'PUT', csrf, body }).catch(() => undefined)
  if (response?.ok) {
    const result = (await response.json().catch(() => null)) as WorkspaceAllowanceResult | null
    if (result?.status === 'review-required') return reviewForm(labels.reviewBody, 200, result.account, result.incomplete)
    return new Response(null, { status: 303, headers: { ...headers, Location: ALLOWANCE_PAGE } })
  }
  if (clearSessionOn401(response, clearSessionCookies)) return login()
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  if (response?.status === 403) return page(`<p role="alert">${labels.forbidden}</p>`, 403)
  if (problem?.code === 'allowance-invalid') return allowanceForm(labels.allowanceInvalid, response?.status ?? 422)
  return allowanceForm(problem?.detail ?? labels.unable, response?.status ?? 503)
})
