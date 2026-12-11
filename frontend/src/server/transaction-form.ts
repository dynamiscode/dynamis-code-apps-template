import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { clearSessionOn401, fetchAuthed, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { checkOrigin, escapeHTML, hiddenField, loginRedirect, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { TransactionsContext } from './private-ui-types'
import { clearSessionCookies } from './session'

export const handleTransactionForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const base = `/workspaces/${encodeURIComponent(workspace)}/transactions`
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'Referrer-Policy': 'same-origin' }
  const fail = (status: number, message: string) => new Response(escapeHTML(message), { status, headers })
  const redirect = (location: string) => new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOutRedirect = requireSessionRedirect({ session, returnTo: base, headers: { 'Cache-Control': 'private, no-store' } })
  if (signedOutRedirect) return signedOutRedirect
  if (workspaceId === null || !checkOrigin(request)) return fail(403, 'Request denied.')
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
    if (clearSessionOn401(response, clearSessionCookies)) return loginRedirect(base, { 'Cache-Control': 'private, no-store' })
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
      const review = current ? `<h2>${escapeHTML(t('Current entry', 'Movimiento actual'))}</h2><dl><dt>${escapeHTML(t('Description', 'Descripción'))}</dt><dd>${escapeHTML(current.description)}</dd><dt>${escapeHTML(t('Amount', 'Importe'))}</dt><dd>${escapeHTML(current.amountFormatted)}</dd><dt>${escapeHTML(t('Date', 'Fecha'))}</dt><dd>${escapeHTML(current.occurredOn)}</dd><dt>${escapeHTML(t('Note', 'Nota'))}</dt><dd>${escapeHTML(current.note)}</dd></dl><p>${escapeHTML(t('Review the current entry before saving your draft.', 'Revisa el movimiento actual antes de guardar tu borrador.'))}</p>` : ''
      const fields = action === 'edit'
        ? `${hiddenField('field', field)}${hiddenField('version', String(current?.revision ?? version))}<label>${escapeHTML(field)} <input name="value" value="${escapeHTML(value('value'))}"></label>`
        : `<label>${escapeHTML(t('Reason', 'Motivo'))} <input name="reason" value="${escapeHTML(value('reason'))}"></label><label><input type="checkbox" name="confirm_void" value="yes" required${value('confirm_void') === 'yes' ? ' checked' : ''}> ${escapeHTML(t('Confirm void', 'Confirmar anulación'))}</label>`
      return retryPage({ lang: spanish ? 'es' : 'en', title: escapeHTML(t('Edit entry', 'Editar movimiento')), message: escapeHTML(message), content: `${review}<form method="post" action="${escapeHTML(base)}">${hiddenField('csrf', csrf)}${hiddenField('action', action)}${hiddenField('entryId', entryId)}${fields}<button type="submit">${escapeHTML(current ? t('Save draft after review', 'Guardar borrador después de revisar') : t('Try again', 'Intentar de nuevo'))}</button></form>`, backLink: { href: escapeHTML(`${base}?details=${encodeURIComponent(entryId)}`), label: escapeHTML(t('View current entry', 'Ver movimiento actual')) }, backLinkWrapped: false, viewport: null, status, headers })
    }
    if (action === 'void' && value('confirm_void') !== 'yes') return retryAction(400, t('Confirm the void before continuing.', 'Confirma la anulación antes de continuar.'))
    try {
      const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path: `${path}/${encodeURIComponent(entryId)}/${action === 'edit' ? 'update-field' : 'void'}`, method: 'POST', csrf, body: JSON.stringify(body) })
      if (clearSessionOn401(response, clearSessionCookies)) return loginRedirect(base, { 'Cache-Control': 'private, no-store' })
      if (response.ok) return redirect(`${base}?details=${encodeURIComponent(entryId)}&${action === 'void' ? 'voided' : 'saved'}=1`)
      const problem = await readProblem(response)
      if (action === 'edit' && problem?.code === 'edit-conflict') {
        const latestResponse = await fetchAuthed({ session, origin: undefined, requestId }, { path: `${path}?${query}`, method: 'GET' })
        if (clearSessionOn401(latestResponse, clearSessionCookies)) return loginRedirect(base, { 'Cache-Control': 'private, no-store' })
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
    const input = (name: keyof typeof draft, label: string, type = 'text') => `<label>${escapeHTML(label)} <input name="${name}" type="${type}" value="${escapeHTML(draft[name])}"></label><br>`
    const select = (name: keyof typeof draft, label: string, options: { id: string; name: string }[]) => `<label>${escapeHTML(label)} <select name="${name}">${draft[name] && !options.some((option) => option.id === draft[name]) ? `<option value="${escapeHTML(draft[name])}" selected>${escapeHTML(draft[name])}</option>` : ''}${options.map((option) => `<option value="${escapeHTML(option.id)}"${option.id === draft[name] ? ' selected' : ''}>${escapeHTML(option.name)}</option>`).join('')}</select></label><br>`
    const blank = { id: '', name: t('None', 'Ninguno') }
    const body = input('description', t('Description', 'Descripción')) +
      select('direction', t('Direction', 'Dirección'), [{ id: 'in', name: t('Money in', 'Ingreso') }, { id: 'out', name: t('Money out', 'Gasto') }]) +
      input('amount', t('Amount', 'Monto')) + select('amountMode', t('Amount format', 'Formato del monto'), [{ id: 'decimal', name: 'Decimal' }, { id: 'minor', name: t('Minor units', 'Unidades menores') }]) +
      select('currency', t('Currency', 'Moneda'), context.currencies.filter((item) => item.usable).map((item) => ({ id: item.code, name: item.code }))) +
      select('paymentMethod', t('Payment method', 'Método de pago'), [blank, ...context.methods.filter((item) => item.enabled)]) +
      input('occurredOn', t('Date', 'Fecha'), 'date') + select('categoryId', t('Category', 'Categoría'), [blank, ...context.categories.filter((item) => !item.archived)]) +
      select('clientId', t('Client', 'Cliente'), [blank, ...context.clientOptions]) +
      `<label>${escapeHTML(t('Search clients', 'Buscar clientes'))} <input name="client_q" value="${escapeHTML(value('client_q'))}"></label><button name="action" value="search" formnovalidate>${escapeHTML(t('Search', 'Buscar'))}</button>` +
      (context.clientPage > 1 ? `<button name="action" value="search:${context.clientPage - 1}" formnovalidate>${escapeHTML(t('Previous', 'Anterior'))}</button>` : '') +
      (context.clientPage * 25 < context.clientTotal ? `<button name="action" value="search:${context.clientPage + 1}" formnovalidate>${escapeHTML(t('Next', 'Siguiente'))}</button>` : '') + input('note', t('Note', 'Nota')) +
      `<input type="hidden" name="replacesEntryId" value="${escapeHTML(draft.replacesEntryId)}"><input type="hidden" name="refundOfEntryId" value="${escapeHTML(draft.refundOfEntryId)}">` +
      (draft.replacesEntryId || draft.refundOfEntryId ? `<p>${escapeHTML(t('Correction of', 'Corrección de'))}: ${escapeHTML(draft.replacesEntryId || draft.refundOfEntryId)} <button name="action" value="clear-correction" formnovalidate>${escapeHTML(t('Clear correction', 'Quitar corrección'))}</button></p>` : '')
    return retryPage({ lang: spanish ? 'es' : 'en', title: escapeHTML(t('Record entry', 'Registrar movimiento')), message: escapeHTML(message), content: `<form method="post" action="${escapeHTML(base)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}">${body}<button type="submit">${escapeHTML(t('Record entry', 'Registrar movimiento'))}</button></form>`, backLink: { href: escapeHTML(base), label: escapeHTML(t('Back to transactions', 'Volver a movimientos')) }, viewport: 'width=device-width,initial-scale=1', status, headers })
  }
  if (action === 'refund' || action === 'replace' || action === 'clear-correction' || action.startsWith('search')) return retry(200, t('Review the entry before recording it.', 'Revisa el movimiento antes de registrarlo.'))
  if (!['in', 'out'].includes(draft.direction) || !['decimal', 'minor'].includes(draft.amountMode)) return retry(400, t('Review the entry and try again.', 'Revisa el movimiento e inténtalo de nuevo.'))
  try {
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path, method: 'POST', csrf, body: JSON.stringify({ ...draft, amountLocale: context.locale, clientId: draft.clientId || undefined, categoryId: draft.categoryId || undefined, replacesEntryId: draft.replacesEntryId || undefined, refundOfEntryId: draft.refundOfEntryId || undefined }) })
    if (clearSessionOn401(response, clearSessionCookies)) return loginRedirect(base, { 'Cache-Control': 'private, no-store' })
    if (response.ok) return redirect(`${base}?saved=1`)
    const problem = await readProblem(response)
    return retry(response.status, problem?.detail || t('Review the entry and try again.', 'Revisa el movimiento e inténtalo de nuevo.'))
  } catch { return retry(502, t('The request could not be completed. Try again.', 'No se pudo completar la solicitud. Inténtalo de nuevo.')) }
})
