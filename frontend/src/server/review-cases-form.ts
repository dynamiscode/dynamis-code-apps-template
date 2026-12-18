import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, sessionCookieName } from './private-ui'
import { checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, retryPage, SECURITY_HEADERS } from './native-form'

export async function submitReviewCaseForm(request: Request, workspaceId: string): Promise<Response> {
  const workspace = parseWorkspaceParam(workspaceId)
  const cookies = getCookies()
  if (!checkOrigin(request) || workspace === null || !cookies[sessionCookieName]) return new Response('Request not permitted.', { status: 403, headers: SECURITY_HEADERS })
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const lang = field('locale') === 'es' ? 'es' : 'en'
  const text = lang === 'es'
    ? { currentReason: 'Motivo actual', currentState: 'Estado actual', resolved: 'Resuelto', open: 'Abierto', currentResolution: 'Resolución actual', none: 'Ninguna', assignee: 'Responsable', reason: 'Motivo', nextAction: 'Próxima acción', resolution: 'Resolución', alreadyResolved: 'Este caso ya está resuelto. Tu borrador aparece a continuación.', submitted: 'Resolución enviada', retry: 'Volver a intentar', title: 'No se guardó el caso', conflict: 'El caso cambió. Revisa su estado actual.', invalid: 'Revisa los datos y vuelve a intentarlo.', back: 'Volver' }
    : { currentReason: 'Current reason', currentState: 'Current state', resolved: 'Resolved', open: 'Open', currentResolution: 'Current resolution', none: 'None', assignee: 'Assignee', reason: 'Reason', nextAction: 'Next action', resolution: 'Resolution', alreadyResolved: 'This case is already resolved. Your draft is shown below.', submitted: 'Submitted resolution', retry: 'Retry', title: 'Case not saved', conflict: 'The case changed. Review its current state.', invalid: 'Check your details and try again.', back: 'Back' }
  const operation = field('operation')
  const caseId = field('caseId')
  if (!field('csrf') || !field('requestKey') || (operation !== 'create' && operation !== 'resolve')) return new Response('Invalid request.', { status: 400, headers: SECURITY_HEADERS })
  const base = `/_internal/ui/v1/workspaces/${workspace}/review-cases`
  const target = operation === 'create' ? base : `${base}/${encodeURIComponent(caseId)}/resolve`
  const body = operation === 'create'
    ? { clientId: field('clientId'), assigneeId: field('assigneeId'), sourceId: field('sourceId'), reason: field('reason'), nextAction: field('nextAction'), requestKey: field('requestKey') }
    : { note: field('note'), requestKey: field('requestKey') }
  const response = await fetchAuthed({ session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: undefined }, { path: target, method: 'POST', csrf: field('csrf'), body: JSON.stringify(body) })
  const workspacePath = `/workspaces/${encodeURIComponent(workspaceId)}`
  const context = new URLSearchParams(field('returnQuery'))
  const returnQuery = new URLSearchParams()
  for (const key of ['status', 'assigneeId', 'clientId', 'page']) {
    const value = context.get(key)
    if (value) returnQuery.set(key, value)
  }
  const returnTo = operation === 'create' ? `${workspacePath}/clients/${encodeURIComponent(field('clientId'))}` : `${workspacePath}/review-cases/${encodeURIComponent(caseId)}${returnQuery.size ? `?${returnQuery}` : ''}`
  if (response.ok) return new Response(null, { status: 303, headers: { Location: returnTo, 'Cache-Control': 'private, no-store' } })
  let current = ''
  let alreadyResolved = false
  if (operation === 'resolve') {
    const latest = await fetchAuthed({ session: cookies[sessionCookieName], origin: undefined, requestId: undefined }, { path: `${base}/${encodeURIComponent(caseId)}`, method: 'GET' })
    if (latest.ok) {
      const detail: { case: { reason: string; resolution: string; resolvedAt: string } } = await latest.json()
      alreadyResolved = Boolean(detail.case.resolvedAt)
      current = `<p>${text.currentReason}: ${escapeHTML(detail.case.reason)}</p><p>${text.currentState}: ${alreadyResolved ? text.resolved : text.open}</p><p>${text.currentResolution}: ${escapeHTML(detail.case.resolution || text.none)}</p>`
    }
  }
  const hidden = ['csrf', 'locale', 'requestKey', 'operation', 'caseId', 'clientId', 'sourceId', 'returnQuery'].map((name) => hiddenField(name, field(name))).join('')
  const inputs = operation === 'create'
    ? `<label>${text.assignee} <input name="assigneeId" value="${escapeHTML(field('assigneeId'))}" required></label><label>${text.reason} <textarea name="reason" required>${escapeHTML(field('reason'))}</textarea></label><label>${text.nextAction} <textarea name="nextAction" required>${escapeHTML(field('nextAction'))}</textarea></label>`
    : `<label>${text.resolution} <textarea name="note" required>${escapeHTML(field('note'))}</textarea></label>`
  const content = alreadyResolved
    ? `${current}<p>${text.alreadyResolved}</p><label>${text.submitted}<textarea name="note" readonly>${escapeHTML(field('note'))}</textarea></label>`
    : `${current}<form method="post" action="${escapeHTML(workspacePath)}/review-cases">${hidden}${inputs}<button type="submit">${text.retry}</button></form>`
  return retryPage({ lang, title: text.title, message: response.status === 409 ? text.conflict : text.invalid, content, backLink: { href: escapeHTML(returnTo), label: text.back }, status: response.status, headers: SECURITY_HEADERS })
}
