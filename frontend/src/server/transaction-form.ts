import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { TransactionsContext } from './private-ui-types'
import { clearSessionCookies } from './session'

const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')

export const handleTransactionForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = Number(workspace)
  const base = `/workspaces/${encodeURIComponent(workspace)}/transactions`
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'Referrer-Policy': 'same-origin' }
  const fail = (status: number, message: string) => new Response(escape(message), { status, headers })
  const redirect = (location: string) => new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  if (!session) return redirect(`/login?return_to=${encodeURIComponent(base)}`)
  if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(403, 'Request denied.')
  let form: FormData
  try { form = await request.formData() } catch { return fail(400, 'Invalid request.') }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(403, 'Request denied.')
  const path = `/_internal/ui/v1/workspaces/${workspaceId}/transactions`
  const requestId = request.headers.get('x-request-id') ?? undefined
  const action = value('action') || 'create'
  const entryId = value('entryId')
  const searchPage = action.startsWith('search:') ? Number(action.slice(7)) : 1
  const query = new URLSearchParams()
  if (entryId) query.set('details', entryId)
  if (action.startsWith('search')) {
    query.set('client_q', value('client_q'))
    query.set('client_page', String(Number.isSafeInteger(searchPage) && searchPage > 0 ? searchPage : 1))
  }
  let context: TransactionsContext
  try {
    const response = await fetchAuthed({ session, origin: undefined, requestId }, { path: query.size ? `${path}?${query}` : path, method: 'GET' })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (!response.ok) return fail(response.status, 'Transactions are unavailable.')
    context = await response.json() as TransactionsContext
  } catch { return fail(502, 'Transactions are unavailable. Try again.') }
  const draft = {
    description: value('description'), direction: value('direction'), amount: value('amount'), amountMode: value('amountMode'),
    currency: value('currency'), paymentMethod: value('paymentMethod'), occurredOn: value('occurredOn'),
    clientId: value('clientId'), categoryId: value('categoryId'), note: value('note'),
    replacesEntryId: value('replacesEntryId'), refundOfEntryId: value('refundOfEntryId'),
  }
  const spanish = context.locale === 'es'
  const t = (en: string, es: string) => spanish ? es : en
  const entry = context.detail?.id === entryId ? context.detail : null
  if (action === 'edit' || action === 'void') {
    if (!entry || (action === 'edit' ? !entry.canUpdate : !entry.canVoid) || entry.voidedAt) return fail(403, t('You cannot change this entry.', 'No puedes cambiar este movimiento.'))
    const field = value('field')
    const version = Number(value('version'))
    if (action === 'edit' && (!['description', 'amount', 'note', 'occurred_on'].includes(field) || !Number.isSafeInteger(version) || version < 1)) return fail(400, t('Invalid request.', 'Solicitud no válida.'))
    const kind = entry.refundOfEntryId ? 'refund' : 'non_refund'
    const body = action === 'edit'
      ? { field, value: value('value'), version, locale: context.locale, kind }
      : { reason: value('reason'), confirm: value('confirm_void') === 'yes', kind }
    const retryAction = (status: number, message: string, current: typeof entry | null = null) => {
      const hidden = (name: string, content: string) => `<input type="hidden" name="${escape(name)}" value="${escape(content)}">`
      const review = current ? `<h2>${escape(t('Current entry', 'Movimiento actual'))}</h2><dl><dt>${escape(t('Description', 'Descripción'))}</dt><dd>${escape(current.description)}</dd><dt>${escape(t('Amount', 'Importe'))}</dt><dd>${escape(current.amountFormatted)}</dd><dt>${escape(t('Date', 'Fecha'))}</dt><dd>${escape(current.occurredOn)}</dd><dt>${escape(t('Note', 'Nota'))}</dt><dd>${escape(current.note)}</dd></dl><p>${escape(t('Review the current entry before saving your draft.', 'Revisa el movimiento actual antes de guardar tu borrador.'))}</p>` : ''
      const fields = action === 'edit'
        ? `${hidden('field', field)}${hidden('version', String(current?.revision ?? version))}<label>${escape(field)} <input name="value" value="${escape(value('value'))}"></label>`
        : `<label>${escape(t('Reason', 'Motivo'))} <input name="reason" value="${escape(value('reason'))}"></label><label><input type="checkbox" name="confirm_void" value="yes" required${value('confirm_void') === 'yes' ? ' checked' : ''}> ${escape(t('Confirm void', 'Confirmar anulación'))}</label>`
      return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><title>${escape(t('Edit entry', 'Editar movimiento'))}</title></head><body><main><h1>${escape(t('Edit entry', 'Editar movimiento'))}</h1><p role="alert">${escape(message)}</p>${review}<form method="post" action="${escape(base)}">${hidden('csrf', csrf)}${hidden('action', action)}${hidden('entryId', entryId)}${fields}<button type="submit">${escape(current ? t('Save draft after review', 'Guardar borrador después de revisar') : t('Try again', 'Intentar de nuevo'))}</button></form><a href="${escape(`${base}?details=${encodeURIComponent(entryId)}`)}">${escape(t('View current entry', 'Ver movimiento actual'))}</a></main></body></html>`, { status, headers })
    }
    if (action === 'void' && value('confirm_void') !== 'yes') return retryAction(400, t('Confirm the void before continuing.', 'Confirma la anulación antes de continuar.'))
    try {
      const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path: `${path}/${encodeURIComponent(entryId)}/${action === 'edit' ? 'update-field' : 'void'}`, method: 'POST', csrf, body: JSON.stringify(body) })
      if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
      if (response.ok) return redirect(`${base}?details=${encodeURIComponent(entryId)}&${action === 'void' ? 'voided' : 'saved'}=1`)
      const problem = await readProblem(response)
      if (action === 'edit' && problem?.code === 'edit-conflict') {
        const latestResponse = await fetchAuthed({ session, origin: undefined, requestId }, { path: `${path}?${query}`, method: 'GET' })
        if (latestResponse.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
        if (!latestResponse.ok) return retryAction(response.status, t('Could not load the current entry. Your draft is retained; try again.', 'No se pudo cargar el movimiento actual. Se conservó tu borrador; inténtalo de nuevo.'))
        const latest = await latestResponse.json() as TransactionsContext
        const current = latest.detail?.id === entryId && latest.detail.canUpdate && !latest.detail.voidedAt ? latest.detail : null
        if (!current) return retryAction(response.status, t('This entry is no longer available to edit. Your draft is retained.', 'Este movimiento ya no se puede editar. Se conservó tu borrador.'))
        return retryAction(response.status, t('This entry changed. Review the current entry before retrying.', 'Este movimiento cambió. Revisa el movimiento actual antes de volver a intentarlo.'), current)
      }
      return retryAction(response.status, problem?.detail || t('The entry could not be changed. Review it and try again.', 'No se pudo cambiar el movimiento. Revísalo e inténtalo de nuevo.'))
    } catch { return retryAction(502, t('The request could not be completed. Try again.', 'No se pudo completar la solicitud. Inténtalo de nuevo.')) }
  }
  if (!context.canCreate) return fail(403, t('You do not have permission to record an entry.', 'No tienes permiso para registrar un movimiento.'))
  if (action === 'refund' || action === 'replace') {
    if (!entry || (action === 'refund' ? entry.direction !== 'in' || Boolean(entry.voidedAt) : !entry.voidedAt)) return fail(403, t('This correction is unavailable.', 'Esta corrección no está disponible.'))
    Object.assign(draft, {
      description: action === 'refund' ? '' : entry.description,
      direction: action === 'refund' ? 'out' : entry.direction,
      amount: action === 'refund' ? '' : String(entry.amountMinor),
      amountMode: action === 'refund' ? 'decimal' : 'minor',
      currency: entry.currency, paymentMethod: entry.paymentMethod, occurredOn: context.today,
      clientId: entry.clientId, categoryId: action === 'refund' ? '' : entry.categoryId,
      note: action === 'refund' ? '' : entry.note,
      replacesEntryId: action === 'replace' ? entry.id : '',
      refundOfEntryId: action === 'refund' ? entry.id : entry.refundOfEntryId,
    })
  } else if (action === 'clear-correction') {
    draft.replacesEntryId = ''
    draft.refundOfEntryId = ''
  } else if (action !== 'create' && !action.startsWith('search')) return fail(400, t('Invalid request.', 'Solicitud no válida.'))
  const retry = (status: number, message: string) => {
    const input = (name: keyof typeof draft, label: string, type = 'text') => `<label>${escape(label)} <input name="${name}" type="${type}" value="${escape(draft[name])}"></label><br>`
    const select = (name: keyof typeof draft, label: string, options: { id: string; name: string }[]) => `<label>${escape(label)} <select name="${name}">${draft[name] && !options.some((option) => option.id === draft[name]) ? `<option value="${escape(draft[name])}" selected>${escape(draft[name])}</option>` : ''}${options.map((option) => `<option value="${escape(option.id)}"${option.id === draft[name] ? ' selected' : ''}>${escape(option.name)}</option>`).join('')}</select></label><br>`
    const blank = { id: '', name: t('None', 'Ninguno') }
    const body = input('description', t('Description', 'Descripción')) +
      select('direction', t('Direction', 'Dirección'), [{ id: 'in', name: t('Money in', 'Ingreso') }, { id: 'out', name: t('Money out', 'Gasto') }]) +
      input('amount', t('Amount', 'Monto')) + select('amountMode', t('Amount format', 'Formato del monto'), [{ id: 'decimal', name: 'Decimal' }, { id: 'minor', name: t('Minor units', 'Unidades menores') }]) +
      select('currency', t('Currency', 'Moneda'), context.currencies.filter((item) => item.usable).map((item) => ({ id: item.code, name: item.code }))) +
      select('paymentMethod', t('Payment method', 'Método de pago'), [blank, ...context.methods.filter((item) => item.enabled)]) +
      input('occurredOn', t('Date', 'Fecha'), 'date') + select('categoryId', t('Category', 'Categoría'), [blank, ...context.categories.filter((item) => !item.archived)]) +
      select('clientId', t('Client', 'Cliente'), [blank, ...context.clientOptions]) +
      `<label>${escape(t('Search clients', 'Buscar clientes'))} <input name="client_q" value="${escape(value('client_q'))}"></label><button name="action" value="search" formnovalidate>${escape(t('Search', 'Buscar'))}</button>` +
      (context.clientPage > 1 ? `<button name="action" value="search:${context.clientPage - 1}" formnovalidate>${escape(t('Previous', 'Anterior'))}</button>` : '') +
      (context.clientPage * 25 < context.clientTotal ? `<button name="action" value="search:${context.clientPage + 1}" formnovalidate>${escape(t('Next', 'Siguiente'))}</button>` : '') + input('note', t('Note', 'Nota')) +
      `<input type="hidden" name="replacesEntryId" value="${escape(draft.replacesEntryId)}"><input type="hidden" name="refundOfEntryId" value="${escape(draft.refundOfEntryId)}">` +
      (draft.replacesEntryId || draft.refundOfEntryId ? `<p>${escape(t('Correction of', 'Corrección de'))}: ${escape(draft.replacesEntryId || draft.refundOfEntryId)} <button name="action" value="clear-correction" formnovalidate>${escape(t('Clear correction', 'Quitar corrección'))}</button></p>` : '')
    return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(t('Record entry', 'Registrar movimiento'))}</title></head><body><main><h1>${escape(t('Record entry', 'Registrar movimiento'))}</h1><p role="alert">${escape(message)}</p><form method="post" action="${escape(base)}"><input type="hidden" name="csrf" value="${escape(csrf)}">${body}<button type="submit">${escape(t('Record entry', 'Registrar movimiento'))}</button></form><p><a href="${escape(base)}">${escape(t('Back to transactions', 'Volver a movimientos'))}</a></p></main></body></html>`, { status, headers })
  }
  if (action === 'refund' || action === 'replace' || action === 'clear-correction' || action.startsWith('search')) return retry(200, t('Review the entry before recording it.', 'Revisa el movimiento antes de registrarlo.'))
  if (!['in', 'out'].includes(draft.direction) || !['decimal', 'minor'].includes(draft.amountMode)) return retry(400, t('Review the entry and try again.', 'Revisa el movimiento e inténtalo de nuevo.'))
  try {
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path, method: 'POST', csrf, body: JSON.stringify({ ...draft, amountLocale: context.locale, clientId: draft.clientId || undefined, categoryId: draft.categoryId || undefined, replacesEntryId: draft.replacesEntryId || undefined, refundOfEntryId: draft.refundOfEntryId || undefined }) })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (response.ok) return redirect(`${base}?saved=1`)
    const problem = await readProblem(response)
    return retry(response.status, problem?.detail || t('Review the entry and try again.', 'Revisa el movimiento e inténtalo de nuevo.'))
  } catch { return retry(502, t('The request could not be completed. Try again.', 'No se pudo completar la solicitud. Inténtalo de nuevo.')) }
})
