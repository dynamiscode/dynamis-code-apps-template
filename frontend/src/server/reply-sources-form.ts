import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, localeFromForm, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export async function handleReplySourceForm(request: Request, workspace: string): Promise<Response> {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/reply-sources`
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: page, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request)) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  const action = text('action')
  const [entryId, priceId] = text('fact').split('|')
  const optionalNumber = (key: string) => text(key) ? Number(text(key)) : undefined
  const body = action === 'save-answer'
    ? { action: 'save', id: text('id'), revision: optionalNumber('revision'), kind: 'answer', question: text('question'), answer: text('answer') }
    : action === 'save-fact'
      ? { action: 'save', kind: priceId ? 'catalog_price' : 'catalog_entry', entryId, priceId: priceId || undefined }
      : { action, id: text('id'), revision: optionalNumber('revision'), content: text('content'), entryRevision: optionalNumber('entryRevision'), priceRevision: optionalNumber('priceRevision') }
  if (!['save-answer', 'save-fact', 'approve', 'archive'].includes(action)) return new Response('Invalid form', { status: 400, headers })
  const response = await fetchAuthed(
    { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined },
    { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/reply-sources`, method: 'POST', csrf, body: JSON.stringify(body) },
  ).catch(() => undefined)
  if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  const spanish = localeFromForm(form) === 'es'
  const message = response?.status === 403
    ? (spanish ? 'No tienes permiso para realizar este cambio.' : 'You do not have permission to make this change.')
    : response?.status === 409
      ? (spanish ? 'La fuente cambió. Copia tu borrador y vuelve para revisar la versión actual.' : 'The source changed. Copy your draft and go back to review the current version.')
      : (spanish ? 'No se guardó el cambio. Revisa la versión actual antes de volver a intentarlo.' : 'The change was not saved. Review the current version before trying again.')
  const fields = action === 'save-answer' ? `<p><label>${spanish ? 'Pregunta' : 'Question'}<textarea name="question" required maxlength="2000">${escapeHTML(text('question'))}</textarea></label></p><p><label>${spanish ? 'Respuesta' : 'Answer'}<textarea name="answer" required maxlength="10000">${escapeHTML(text('answer'))}</textarea></label></p>` : ''
  const retry = action === 'save-answer' && response?.status !== 403 && response?.status !== 409
    ? `<form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><input type="hidden" name="id" value="${escapeHTML(text('id'))}"><input type="hidden" name="revision" value="${escapeHTML(text('revision'))}">${fields}<button name="action" value="save-answer">${spanish ? 'Reintentar' : 'Retry'}</button></form>`
    : fields
  return retryPage({ lang: spanish ? 'es' : 'en', title: spanish ? 'Fuentes de respuesta' : 'Reply sources', message, content: retry, backLink: { href: page, label: spanish ? 'Volver a las fuentes' : 'Back to reply sources' }, viewport: 'width=device-width,initial-scale=1', status: response?.status ?? 503, headers })
}
