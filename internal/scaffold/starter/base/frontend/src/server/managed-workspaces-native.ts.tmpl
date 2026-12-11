import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin } from './private-ui'

export const handleManagedWorkspaceForm = createServerOnlyFn(async (request: Request, workspaceId: number, targetId: number, kind: 'features' | 'connections'): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const base = `/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/${kind}`
  if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !Number.isSafeInteger(targetId) || targetId <= 0) return new Response('Invalid workspace', { status: 400, headers })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  const cookies = getCookies()
  if (!cookies['__Host-session']) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(base)}` } })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (name: string) => { const item = form.get(name); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies['__Host-csrf']) return new Response('Forbidden', { status: 403, headers })
  const action = value('action')
  let body: object
  let suffix = ''
  if (kind === 'features') {
    const revision = value('revision')
    if (!value('feature') || !/^(0|[1-9]\d*)$/.test(revision) || !Number.isSafeInteger(Number(revision)) || !['true', 'false'].includes(value('restricted'))) return new Response('Invalid form', { status: 400, headers })
    body = { feature: value('feature'), restricted: value('restricted') === 'true', revision: Number(revision) }
  } else {
    if (!['apply', 'remove'].includes(action) || !value('reviewToken')) return new Response('Invalid form', { status: 400, headers })
    suffix = `/${action}`
    body = { reviewToken: value('reviewToken') }
  }
  const response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/${kind}${suffix}`, method: 'POST', session: cookies['__Host-session'], csrf, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify(body) })
  if (response.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(base)}` } })
  if (response.ok) return new Response(null, { status: 303, headers: { ...headers, Location: `${base}?saved=1` } })
  const es = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
  const text = es
    ? { title: 'No se pudo guardar el cambio', failed: 'Revisa la selección e inténtalo de nuevo.', stale: 'La configuración cambió. Vuelve para revisar la información actual antes de intentarlo de nuevo.', feature: 'Función', restriction: 'Restricción', restrict: 'Restringir', allow: 'Permitir', apply: 'Aplicar conexión', remove: 'Quitar conexión', retry: 'Intentar de nuevo', back: 'Volver a revisar' }
    : { title: 'The change could not be saved', failed: 'Review your selection and try again.', stale: 'The settings changed. Return to review the current information before trying again.', feature: 'Feature', restriction: 'Restriction', restrict: 'Restrict', allow: 'Allow', apply: 'Apply connection', remove: 'Remove connection', retry: 'Try again', back: 'Return to review' }
  const escape = (input: string) => input.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)
  const hidden = (name: string) => `<input type="hidden" name="${name}" value="${escape(value(name))}">`
  const selection = kind === 'features'
    ? `<p>${text.feature}: ${escape(value('feature'))}</p><label>${text.restriction} <select name="restricted"><option value="true"${value('restricted') === 'true' ? ' selected' : ''}>${text.restrict}</option><option value="false"${value('restricted') === 'false' ? ' selected' : ''}>${text.allow}</option></select></label>${hidden('feature')}${hidden('revision')}`
    : `<p>${action === 'apply' ? text.apply : text.remove}</p>${hidden('action')}${hidden('reviewToken')}`
  const retry = response.status === 409 ? '' : `<form method="post" action="${base}">${hidden('csrf')}${selection}<p><button type="submit">${text.retry}</button></p></form>`
  const reviewed = response.status === 409 ? `<p>${kind === 'features' ? `${text.feature}: ${escape(value('feature'))} — ${value('restricted') === 'true' ? text.restrict : text.allow}` : action === 'apply' ? text.apply : text.remove}</p>` : ''
  const html = `<!doctype html><html lang="${es ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.title}</title></head><body><main><h1>${text.title}</h1><p role="alert">${response.status === 409 ? text.stale : text.failed}</p>${reviewed}${retry}<p><a href="${base}">${text.back}</a></p></main></body></html>`
  return new Response(html, { status: response.status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
})
