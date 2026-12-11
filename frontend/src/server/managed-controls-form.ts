import { fetchAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { ManagedGrantsContext, ManagedGrantsPreviewResult, ManagedLimitsContext, ManagementGrants, ShellContext } from './private-ui-types'

type Kind = 'limits' | 'grants'
type Locale = 'en' | 'es'
const categories = ['limits', 'features', 'connections'] as const
const limitNames = ['descendants', 'memberships', 'clients', 'retainedBytes'] as const
const text = {
  en: { limits: 'Workspace limits', grants: 'Management grants', descendants: 'Managed workspaces', memberships: 'Memberships', clients: 'Clients', retainedBytes: 'Retained bytes', features: 'Features', connections: 'Connections', exercise: 'Exercise', delegate: 'Delegate', review: 'Review', edit: 'Edit', confirm: 'Confirm', unlimited: 'Unlimited', current: 'Current values', proposed: 'Proposed values', impact: 'Downstream impact', warning: 'Review these changes carefully before confirming.', expansion: 'Expanded grants require approval; reductions take effect immediately.', stale: 'The current settings changed. Review the current values and your draft again.', failed: 'Unable to complete the request. Your draft is preserved below.', invalid: 'Check the values and try again.', denied: 'You are not authorized to make this change.', signedOut: 'Your session has ended. Sign in again.', back: 'Back to settings', saved: 'Changes saved.', requested: 'Approval requested.' },
  es: { limits: 'Límites del espacio', grants: 'Derechos de gestión', descendants: 'Espacios gestionados', memberships: 'Membresías', clients: 'Clientes', retainedBytes: 'Bytes retenidos', features: 'Funciones', connections: 'Conexiones', exercise: 'Ejercer', delegate: 'Delegar', review: 'Revisar', edit: 'Editar', confirm: 'Confirmar', unlimited: 'Sin límite', current: 'Valores actuales', proposed: 'Valores propuestos', impact: 'Impacto posterior', warning: 'Revisa estos cambios antes de confirmar.', expansion: 'Ampliar derechos requiere aprobación; reducirlos tiene efecto inmediato.', stale: 'La configuración cambió. Revisa los valores actuales y tu borrador de nuevo.', failed: 'No se pudo completar la solicitud. Tu borrador se conserva abajo.', invalid: 'Comprueba los valores e inténtalo de nuevo.', denied: 'No tienes autorización para realizar este cambio.', signedOut: 'Tu sesión terminó. Inicia sesión de nuevo.', back: 'Volver a configuración', saved: 'Cambios guardados.', requested: 'Aprobación solicitada.' },
}
const escape = (value: string | number) => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
const hidden = (name: string, value: string | number) => `<input type="hidden" name="${escape(name)}" value="${escape(value)}">`

export async function handleManagedControlsForm(request: Request, workspaceParam: string, targetParam: string, kind: Kind): Promise<Response> {
  const workspaceId = Number(workspaceParam)
  const targetId = Number(targetParam)
  let locale: Locale = 'en'
  const page = (body: string, status = 200) => new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${escape(text[locale][kind])}</title></head><body><main><h1>${escape(text[locale][kind])}</h1>${body}</main></body></html>`, { status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" } })
  const fail = (message: string, status: number) => page(`<p role="alert">${escape(message)}</p>`, status)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1 || !Number.isSafeInteger(targetId) || targetId < 1) return fail(text.en.invalid, 400)
  const cookies: Record<string, string> = {}
  for (const part of (request.headers.get('cookie') ?? '').split(';')) {
    const separator = part.indexOf('=')
    if (separator < 0) continue
    const name = part.slice(0, separator).trim()
    if ((name !== sessionCookieName && name !== csrfCookieName) || name in cookies) continue
    const raw = part.slice(separator + 1).trim()
    try { cookies[name] = decodeURIComponent(raw.startsWith('"') && raw.endsWith('"') ? raw.slice(1, -1) : raw) } catch { continue }
  }
  const session = cookies[sessionCookieName]
  if (!session) return fail(text.en.signedOut, 401)
  if (request.method !== 'POST' || !publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(text.en.denied, 403)
  let form: FormData
  try { form = await request.formData() } catch { return fail(text.en.invalid, 400) }
  const value = (name: string) => { const item = form.get(name); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(text.en.denied, 403)
  const revisionText = value('revision')
  const revision = Number(revisionText)
  const command = value('action') || 'review'
  if (!/^\d+$/.test(revisionText) || !Number.isSafeInteger(revision) || !['review', 'edit', 'apply'].includes(command)) return fail(text.en.invalid, 400)
  const action = `/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/${kind}`
  const path = `/_internal/ui/v1${action}`
  const requestId = request.headers.get('x-request-id') ?? undefined
  const authContext = { session, origin: request.headers.get('origin') ?? undefined, requestId }
  const get = (url: string) => fetchAuthed(authContext, { path: url, method: 'GET' })
  const [response, shellResponse] = await Promise.all([get(path), get(`/_internal/ui/v1/shell-context?workspaceId=${workspaceId}`)])
  if (shellResponse.ok && ((await shellResponse.json()) as ShellContext).user.locale === 'es') locale = 'es'
  const t = text[locale]
  if (!response.ok) return fail(response.status === 401 ? t.signedOut : response.status === 403 ? t.denied : t.failed, response.status)
  const context = await response.json() as ManagedLimitsContext | ManagedGrantsContext
  if (kind === 'limits' ? !('editable' in context && context.editable) : !('manager' in context && context.manager)) return fail(t.denied, 403)
  const names = limitNames.filter((name) => kind === 'limits' && 'editable' in context && (name !== 'clients' || context.clientsEnabled) && (name !== 'retainedBytes' || context.filesEnabled))
  const grants: ManagementGrants = {
    limits: { exercise: value('limits.exercise') === 'on', delegate: value('limits.delegate') === 'on' },
    features: { exercise: value('features.exercise') === 'on', delegate: value('features.delegate') === 'on' },
    connections: { exercise: value('connections.exercise') === 'on', delegate: value('connections.delegate') === 'on' },
  }
  const fields = hidden('csrf', csrf) + hidden('revision', revision)
  const draftFields = kind === 'limits' ? names.map((name) => hidden(name, value(name))).join('') : categories.flatMap((category) => (['exercise', 'delegate'] as const).filter((right) => grants[category][right]).map((right) => hidden(`${category}.${right}`, 'on'))).join('')
  const grantSummary = (items: ManagementGrants) => `<ul>${categories.map((category) => `<li>${escape(t[category])}: ${(['exercise', 'delegate'] as const).filter((right) => items[category][right]).map((right) => escape(t[right])).join(', ') || '—'}</li>`).join('')}</ul>`
  const currentValues = (source: ManagedLimitsContext | ManagedGrantsContext) => 'editable' in source ? `<ul>${names.map((name) => `<li>${escape(t[name])}: ${escape(source.direct[name] ?? t.unlimited)}</li>`).join('')}</ul>` : grantSummary(source.direct)
  const current = currentValues(context)
  const editor = (message = '', status = 200, freshRevision = revision, currentHTML = current) => {
    const inputs = kind === 'limits' ? names.map((name) => `<p><label>${escape(t[name])} <input name="${name}" inputmode="numeric" value="${escape(value(name))}"></label></p>`).join('') : categories.map((category) => `<fieldset><legend>${escape(t[category])}</legend>${(['exercise', 'delegate'] as const).map((right) => `<label><input type="checkbox" name="${category}.${right}"${grants[category][right] ? ' checked' : ''}> ${escape(t[right])}</label>`).join(' ')}</fieldset>`).join('')
    return page(`${message ? `<p role="alert">${escape(message)}</p>` : ''}<h2>${escape(t.current)}</h2>${currentHTML}<form method="post" action="${escape(action)}">${hidden('csrf', csrf)}${hidden('revision', freshRevision)}<h2>${escape(t.proposed)}</h2>${inputs}<button name="action" value="review">${escape(t.review)}</button></form><p><a href="${escape(action)}">${escape(t.back)}</a></p>`, status)
  }
  if (command === 'edit') return editor()
  if (revision !== context.revision) return editor(t.stale, 409, context.revision)
  if (kind === 'limits' && names.some((name) => value(name).trim() !== '' && !/^\d+$/.test(value(name).trim()))) return editor(t.invalid, 422)
  if (command === 'review' && kind === 'limits') return page(`<h2>${escape(t.current)}</h2>${current}<h2>${escape(t.proposed)}</h2><ul>${names.map((name) => `<li>${escape(t[name])}: ${escape(value(name).trim() || t.unlimited)}</li>`).join('')}</ul><p>${escape(t.warning)}</p><form method="post" action="${escape(action)}">${fields}${draftFields}<button name="action" value="edit">${escape(t.edit)}</button><button name="action" value="apply">${escape(t.confirm)}</button></form>`)
  const token = value('reviewToken')
  if (kind === 'grants' && command === 'apply' && !token) return editor(t.invalid, 400)
  const body = kind === 'limits' ? { revision, ...Object.fromEntries(names.map((name) => [name, value(name)])) } : { revision, grants, ...(command === 'apply' ? { reviewToken: token } : {}) }
  const result = await fetchAuthed(authContext, { path: kind === 'limits' ? path : `${path}/${command === 'apply' ? 'apply' : 'preview'}`, method: 'POST', csrf, body })
  if (!result.ok) {
    const problem = await readProblem(result)
    if (result.status === 401) return fail(t.signedOut, 401)
    if (result.status === 409) {
      const fresh = await get(path)
      if (fresh.ok) {
        const latest = await fresh.json() as ManagedLimitsContext | ManagedGrantsContext
        if (kind === 'limits' ? !('editable' in latest && latest.editable) : !('manager' in latest && latest.manager)) return fail(t.denied, 403)
        return editor(t.stale, 409, latest.revision, currentValues(latest))
      }
    }
    return editor(result.status === 403 ? t.denied : result.status === 422 ? (problem?.detail || t.invalid) : t.failed, result.status)
  }
  if (kind === 'grants' && command === 'review') {
    const review = await result.json() as ManagedGrantsPreviewResult
    return page(`<h2>${escape(t.current)}</h2>${current}<h2>${escape(t.proposed)}</h2>${grantSummary(grants)}<p>${escape(t.expansion)}</p><h2>${escape(t.impact)}</h2>${grantSummary(review.impact)}<p>${escape(t.warning)}</p><form method="post" action="${escape(action)}">${fields}${draftFields}${hidden('reviewToken', review.reviewToken)}<button name="action" value="edit">${escape(t.edit)}</button><button name="action" value="apply">${escape(t.confirm)}</button></form>`)
  }
  const outcome = kind === 'grants' ? await result.json() as { status: string } : null
  return page(`<p role="status">${escape(outcome?.status === 'pending-approval' ? t.requested : t.saved)}</p><p><a href="${escape(action)}">${escape(t.back)}</a></p>`)
}
