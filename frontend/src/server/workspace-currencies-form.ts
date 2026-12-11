import { getCookies } from '@tanstack/react-start/server'
import type { CurrencySettingsContext, ShellContext } from './private-ui-types'
import { fetchAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] ?? c)

export async function submitWorkspaceCurrenciesForm(request: Request, workspaceId: string): Promise<Response> {
  const id = Number(workspaceId)
  const origin = request.headers.get('origin')
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const authContext = { session, origin: origin ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const headers = { 'Cache-Control': 'private, no-store' }
  if (!Number.isInteger(id) || id < 1 || origin !== publicOrigin) return new Response('Request not permitted.', { status: 403, headers })
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  let parsed: unknown
  try { parsed = JSON.parse(field('current')) } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const revision = Number(field('revision'))
  if (!field('csrf') || !field('revision') || !Number.isSafeInteger(revision) || revision < 0 || !Array.isArray(parsed)) return new Response('Invalid request.', { status: 400, headers })
  const current: { code: string; decimals: number; default: boolean }[] = []
  for (const row of parsed) {
    if (!row || typeof row !== 'object' || typeof row.code !== 'string' || typeof row.decimals !== 'number' || typeof row.default !== 'boolean') return new Response('Invalid request.', { status: 400, headers })
    current.push({ code: row.code, decimals: row.decimals, default: row.default })
  }
  const removeCodes = form.getAll('remove').filter((value): value is string => typeof value === 'string')
  const path = `/_internal/ui/v1/workspaces/${id}/settings/currencies`
  const page = `/workspaces/${id}/settings/currencies`
  const csrfChanged = !!session && !!cookies[csrfCookieName] && cookies[csrfCookieName] !== field('csrf')
  let response: Response
  if (!session) {
    response = new Response(null, { status: 401 })
  } else if (csrfChanged) {
    response = new Response(null, { status: 403 })
  } else {
    try {
      response = await fetchAuthed(authContext, { path, method: 'POST', csrf: field('csrf'), body: { revision, current, defaultCode: field('default'), removeCodes, newCode: field('new_code') } })
    } catch {
      response = new Response(null, { status: 503 })
    }
  }
  if (response.ok) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  const problem = await readProblem(response)
  let locale: 'en' | 'es' = 'en'
  try {
    const shellResponse = await fetchAuthed(authContext, { path: `/_internal/ui/v1/shell-context?workspaceId=${id}`, method: 'GET' })
    if (shellResponse.ok) {
      const shell: ShellContext = await shellResponse.json()
      if (shell.user.locale === 'es') locale = 'es'
    }
  } catch {
    // The form remains usable when the shell is unavailable.
  }
  const text = locale === 'es'
    ? { title: 'Monedas', default: 'Moneda predeterminada', remove: 'Desactivar esta moneda', add: 'Añadir una moneda', none: 'Ninguna moneda seleccionada', makeDefault: 'Usar la moneda elegida como predeterminada', retry: 'Reintentar', back: 'Volver a configuración', stale: 'La configuración de monedas cambió. Revisa la configuración actual antes de reintentar.', invalid: 'Elige una moneda de la lista y una sola moneda predeterminada habilitada.', inUse: 'No se puede desactivar una moneda utilizada por registros existentes.', denied: 'Esta acción no está disponible con tus permisos actuales.', failure: 'No se pudieron guardar los ajustes de monedas. Inténtalo de nuevo.', submittedDefault: 'Moneda predeterminada enviada', submittedAdd: 'Moneda a añadir', submittedRemove: 'Monedas a desactivar' }
    : { title: 'Currencies', default: 'Default currency', remove: 'Disable this currency', add: 'Add a currency', none: 'No currency selected', makeDefault: 'Make the selected currency the default', retry: 'Retry', back: 'Back to settings', stale: 'Currency settings changed. Review the current settings before retrying.', invalid: 'Choose a listed currency and exactly one enabled default.', inUse: 'A currency used by existing records cannot be disabled.', denied: 'This action is not available with your current permissions.', failure: 'Unable to save currencies. Please try again.', submittedDefault: 'Submitted default', submittedAdd: 'Currency to add', submittedRemove: 'Currencies to remove' }
  let context: CurrencySettingsContext | null = null
  try {
    const latest = await fetchAuthed(authContext, { path, method: 'GET' })
    if (latest.ok) context = await latest.json()
  } catch {
    // Keep the submitted choices available when the service is unreachable.
  }
  let retry = ''
  if (context?.canWrite || (!context && (response.status === 503 || response.status === 401))) {
    const rows = response.status === 409 && context ? context.currencies : current
    const snapshot = rows.map(({ code, decimals, default: isDefault }) => ({ code, decimals, default: isDefault }))
    const enabled = new Set(rows.map((row) => row.code))
    const hidden = (name: string, value: string) => `<input type="hidden" name="${name}" value="${escapeHTML(name === 'csrf' && session && cookies[csrfCookieName] ? cookies[csrfCookieName] : value)}">`
    const available = context?.available ?? (field('new_code') ? [{ code: field('new_code') }] : [])
    retry = `<form method="post" action="${page}">${hidden('csrf', field('csrf'))}${hidden('revision', String(response.status === 409 && context ? context.revision : revision))}${hidden('current', JSON.stringify(snapshot))}${rows.map((row) => `<fieldset><legend>${escapeHTML(row.code)}</legend><label><input type="radio" name="default" value="${escapeHTML(row.code)}"${field('default') === row.code ? ' checked' : ''}> ${text.default}</label><label><input type="checkbox" name="remove" value="${escapeHTML(row.code)}"${removeCodes.includes(row.code) ? ' checked' : ''}> ${text.remove}</label></fieldset>`).join('')}<label>${text.add} <select name="new_code"><option value="">${text.none}</option>${available.filter((choice) => !enabled.has(choice.code)).map((choice) => `<option value="${escapeHTML(choice.code)}"${field('new_code') === choice.code ? ' selected' : ''}>${escapeHTML(choice.code)}</option>`).join('')}</select></label><label><input type="radio" name="default" value="__new"${field('default') === '__new' ? ' checked' : ''}> ${text.makeDefault}</label><button type="submit">${text.retry}</button></form>`
  }
  const message = response.status === 401
    ? (locale === 'es' ? 'Inicia sesión en otra pestaña y vuelve aquí para reintentar.' : 'Sign in in another tab, then return here to retry.')
    : csrfChanged
      ? (locale === 'es' ? 'La sesión cambió. Revisa los datos y vuelve a intentarlo.' : 'Your session changed. Review the details and retry.')
      : response.status === 409 ? text.stale : problem?.code === 'currency-invalid' ? text.invalid : problem?.code === 'currency-in-use' ? text.inUse : response.status === 403 ? text.denied : text.failure
  const login = response.status === 401 ? `<p><a href="/login?return_to=${encodeURIComponent(page)}" target="_blank" rel="noopener noreferrer">${locale === 'es' ? 'Iniciar sesión' : 'Sign in'}</a></p>` : ''
  const submitted = response.status === 409 ? `<p>${text.submittedDefault}: ${escapeHTML(field('default') || '—')}; ${text.submittedAdd}: ${escapeHTML(field('new_code') || '—')}; ${text.submittedRemove}: ${escapeHTML(removeCodes.join(', ') || '—')}</p>` : ''
  const html = `<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.title}</title></head><body><main><h1>${text.title}</h1><p role="alert">${message}</p>${login}${submitted}${retry}<p><a href="${page}">${text.back}</a></p></main></body></html>`
  return new Response(html, { status: response.status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
}
