import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { Receivable } from './finance-receivables'
import { receiptPath, type ReceiptContext } from './finance-receipts'

export type StripeSettings = {
  connection: { connected: boolean; accountId: string; environment: string }
  reviews: { id: number; objectType: string; objectId: string; amountMinor: number | null; currency: string; providerStatus: string; reconciliationStatus: string; reviewNote: string; eventCreated: string; stripeAccountId: string; environment: string; latestEventId: string; alreadyLinked: boolean; reconciliationRequired: boolean; linkedReceivableId: string | null }[]
  canManage: boolean
  canRead: boolean
  canReconcile: boolean
  unresolvedProviderRecords: boolean
  page: number
  hasNext: boolean
}

const base = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/stripe`

export const loadStripeSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; page: number; reviewId: number; receivablePage: number }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<StripeSettings>(context, { path: `${base(data.workspaceId)}?page=${data.page}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load Stripe settings' }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    const selected = result.data.reviews.find(review => review.id === data.reviewId)
    const receivables = selected && result.data.canReconcile
      ? await loadAuthedGet<{ receivables: Receivable[]; canRead: boolean; page: number; hasNext: boolean }>(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/receivables?${new URLSearchParams({ asOf: '', page: String(data.receivablePage) })}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load receivables' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
      : null
    if (receivables?.status === 'signed-out') return receivables
    return { ...result, csrf: context.csrfCookie, receivables: receivables?.status === 'ok' && receivables.data.canRead ? receivables.data : null, operationKey: crypto.randomUUID() }
  })

export const handleStripeForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/stripe`
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: page, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const pageNumber = Number(value('page'))
  const returnPage = Number.isInteger(pageNumber) && pageNumber > 1 && pageNumber <= 10000 ? `${page}?page=${pageNumber}` : page
  const action = value('action')
  if (!['connect', 'disconnect', 'reconcile', 'review-match', 'confirm-match', 'edit-match', 'previous-match', 'next-match', 'review-evidence', 'confirm-evidence', 'edit-evidence'].includes(action)) return new Response('Invalid action.', { status: 400, headers })
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const resultPage = (status: number, message: string, content = '') => retryPage({
    lang: es ? 'es' : 'en', title: 'Stripe', message: escapeHTML(message), content,
    backLink: { href: escapeHTML(returnPage), label: t('Back to Stripe settings', 'Volver a la configuración de Stripe') }, status, headers,
  })
  const reviewId = value('reviewId')
  const status = value('status')
  if (['review-evidence', 'confirm-evidence', 'edit-evidence'].includes(action)) {
    const fields: [string, string][] = [
      ['accountId', t('Stripe account ID', 'ID de cuenta de Stripe')],
      ['environment', t('Environment', 'Entorno')],
      ['objectType', t('Object type', 'Tipo de objeto')],
      ['objectId', t('Object ID', 'ID del objeto')],
      ['eventId', t('Event ID', 'ID del evento')],
      ['paymentIntentId', t('Payment intent ID', 'ID de intención de pago')],
      ['evidenceReference', t('Evidence reference', 'Referencia de evidencia')],
      ['reason', t('Reason', 'Motivo')],
    ]
    const hidden = ['csrf', 'locale', 'page', 'operationKey', ...fields.map(([name]) => name)].map(name => hiddenField(name, value(name))).join('')
    const editForm = `<form method="post" action="${escapeHTML(page)}" autocomplete="off">${['csrf', 'locale', 'page', 'operationKey'].map(name => hiddenField(name, value(name))).join('')}${fields.map(([name, label]) => `<p><label for="evidence-${name}">${escapeHTML(label)}</label> <input id="evidence-${name}" name="${name}" value="${escapeHTML(value(name))}" required></p>`).join('')}<button type="submit" name="action" value="review-evidence">${t('Review evidence', 'Revisar evidencia')}</button></form>`
    if (action === 'edit-evidence') return resultPage(200, t('Edit evidence', 'Editar evidencia'), editForm)
    if (!value('operationKey') || fields.some(([name]) => !value(name).trim())) return resultPage(422, t('Complete all evidence fields.', 'Completa todos los campos de evidencia.'), editForm)
    const review = `<dl>${fields.map(([name, label]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(value(name))}</dd>`).join('')}</dl>`
    const back = `<form method="post" action="${escapeHTML(page)}">${hidden}<button type="submit" name="action" value="edit-evidence">${t('Edit evidence', 'Editar evidencia')}</button></form>`
    const confirm = `<form method="post" action="${escapeHTML(page)}">${hidden}<p><label><input type="checkbox" name="attested" value="true" required> ${t('I attest that I independently verified this evidence.', 'Declaro que verifiqué esta evidencia de forma independiente.')}</label></p><button type="submit" name="action" value="confirm-evidence">${t('Confirm evidence', 'Confirmar evidencia')}</button></form>`
    if (action === 'review-evidence') return resultPage(200, t('Review the evidence before confirming. This does not record a financial settlement.', 'Revisa la evidencia antes de confirmar. Esto no registra una liquidación financiera.'), review + confirm + back)
    if (value('attested') !== 'true') return resultPage(422, t('Confirm that you independently verified the evidence.', 'Confirma que verificaste la evidencia de forma independiente.'), review + confirm + back)
    try {
      const body = Object.fromEntries(fields.map(([name]) => [name, value(name)]))
      const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: `${base(workspaceId)}/review-evidence`, method: 'POST', csrf, body: JSON.stringify({ ...body, operationKey: value('operationKey'), attested: true }) })
      if (!response.ok) return resultPage(response.status, response.status >= 500 ? t('Outcome unknown. Retry the same confirmation.', 'Resultado desconocido. Reintenta la misma confirmación.') : t('The evidence could not be accepted.', 'No se pudo aceptar la evidencia.'), review + confirm + back)
      return resultPage(200, t('Evidence recorded. This does not record a financial settlement.', 'Evidencia registrada. Esto no registra una liquidación financiera.'), '')
    } catch {
      return resultPage(502, t('Outcome unknown. Retry the same confirmation.', 'Resultado desconocido. Reintenta la misma confirmación.'), review + confirm + back)
    }
  }
  if (['review-match', 'confirm-match', 'edit-match', 'previous-match', 'next-match'].includes(action)) {
    const fields = ['reviewId', 'receivableId', 'amount', 'currency', 'collectedOn', 'reason', 'operationKey']
    const contextQuery = new URLSearchParams({ page: String(Number.isInteger(pageNumber) && pageNumber > 0 && pageNumber <= 10000 ? pageNumber : 1), reviewId, receivablePage: value('receivablePage') || '1' })
    const draftFields = ['csrf', 'locale', 'page', 'receivablePage', ...fields]
    const backForm = `<form method="post" action="${escapeHTML(page)}">${draftFields.map(field => hiddenField(field, value(field))).join('')}<button type="submit" name="action" value="edit-match">${t('Back to review', 'Volver a la revisión')}</button></form>`
    const matchPage = (code: number, message: string, content = '', showBack = true) => retryPage({
      lang: es ? 'es' : 'en', title: t('Review match', 'Revisar coincidencia'), message: escapeHTML(message), content: content + (showBack ? backForm : ''),
      backLink: { href: escapeHTML(returnPage), label: t('Back to Stripe settings', 'Volver a la configuración de Stripe') }, status: code, headers,
    })
    const editForm = `<p>${t('Your draft is retained. Use Back to review to edit it.', 'Se conserva tu borrador. Usa Volver a la revisión para editarlo.')}</p>`
    const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
    if (['edit-match', 'previous-match', 'next-match'].includes(action)) {
      const current = Number(value('receivablePage'))
      const currentPage = Number.isInteger(current) && current >= 1 && current <= 10000 ? current : 1
      const target = Math.max(1, Math.min(10000, currentPage + (action === 'next-match' ? 1 : action === 'previous-match' ? -1 : 0)))
      try {
        const [reviewResponse, listResponse] = await Promise.all([
          fetchAuthed(auth, { method: 'GET', path: `${base(workspaceId)}?page=${contextQuery.get('page')}` }),
          fetchAuthed(auth, { method: 'GET', path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/receivables?${new URLSearchParams({ asOf: '', page: String(target) })}` }),
        ])
        if (!reviewResponse.ok || !listResponse.ok) return matchPage(403, t('The review or receivables are unavailable.', 'La revisión o las cuentas por cobrar no están disponibles.'))
        const reviewData: StripeSettings = await reviewResponse.json()
        const list: { receivables: Receivable[]; canRead: boolean; page: number; hasNext: boolean } = await listResponse.json()
        const review = reviewData.reviews.find(item => String(item.id) === reviewId)
        if (!reviewData.canRead || !reviewData.canReconcile || !list.canRead || !review || review.alreadyLinked || review.amountMinor === null || review.objectType !== 'payment_intent' || review.providerStatus !== 'succeeded') return matchPage(403, t('This review cannot be matched.', 'Esta revisión no se puede vincular.'), '', false)
        const eligible = list.receivables.filter(item => item.currency.toUpperCase() === review.currency.toUpperCase() && ['open', 'partial', 'due', 'overdue'].includes(item.status))
        const chosen = value('receivableId')
        const retained = chosen && !eligible.some(item => item.id === chosen) ? `<option value="${escapeHTML(chosen)}" selected>${t('Selected receivable', 'Cuenta por cobrar seleccionada')}: ${escapeHTML(chosen)}</option>` : ''
        const options = eligible.map(item => `<option value="${escapeHTML(item.id)}"${item.id === chosen ? ' selected' : ''}>${t('Client', 'Cliente')} ${escapeHTML(item.clientId)} · ${escapeHTML(item.amount)} ${escapeHTML(item.currency)} · ${t('Due', 'Vencimiento')} ${escapeHTML(item.dueOn || '—')} · ${escapeHTML(item.status)}</option>`).join('')
        const navigation = `<nav aria-label="${t('Receivable pages', 'Páginas de cuentas por cobrar')}">${list.page > 1 ? `<button type="submit" name="action" value="previous-match" formnovalidate>${t('Previous', 'Anterior')}</button>` : ''} <span>${t('Page', 'Página')} ${list.page}</span> ${list.hasNext && list.page < 10000 ? `<button type="submit" name="action" value="next-match" formnovalidate>${t('Next', 'Siguiente')}</button>` : ''}</nav>`
        const controls = `<form method="post" action="${escapeHTML(page)}">${['csrf', 'locale', 'page', 'reviewId', 'operationKey'].map(field => hiddenField(field, value(field))).join('')}${hiddenField('receivablePage', list.page)}${hiddenField('currency', review.currency)}<p><label for="match-receivable">${t('Receivable', 'Cuenta por cobrar')}</label> <select id="match-receivable" name="receivableId" required><option value="">${t('Choose a receivable', 'Elige una cuenta por cobrar')}</option>${retained}${options}</select></p><p><label for="match-amount">${t('Amount', 'Importe')} (${escapeHTML(review.currency)})</label> <input id="match-amount" name="amount" inputmode="decimal" value="${escapeHTML(value('amount'))}" required></p><p><label for="match-date">${t('Collection date', 'Fecha de cobro')}</label> <input id="match-date" type="date" name="collectedOn" value="${escapeHTML(value('collectedOn'))}" required></p><p><label for="match-reason">${t('Reason', 'Motivo')}</label> <textarea id="match-reason" name="reason" maxlength="1000" required>${escapeHTML(value('reason'))}</textarea></p><button type="submit" name="action" value="review-match">${t('Review match', 'Revisar coincidencia')}</button>${navigation}</form>`
        return matchPage(200, t('Match received payment', 'Vincular pago recibido'), controls, false)
      } catch {
        return matchPage(502, t('The review or receivables could not be loaded. Your draft is retained.', 'No se pudo cargar la revisión o las cuentas por cobrar. Se conserva el borrador.'))
      }
    }
    if (!/^[1-9][0-9]*$/.test(reviewId) || fields.some(field => !value(field).trim())) return matchPage(422, t('Complete all fields before reviewing the match.', 'Completa todos los campos antes de revisar la coincidencia.'), editForm)
    const confirmForm = (eventId: string, outstanding: string) => `<form method="post" action="${escapeHTML(page)}">${['csrf', 'locale', 'page', 'receivablePage', ...fields].map(field => hiddenField(field, value(field))).join('')}${hiddenField('latestEventId', eventId)}${hiddenField('expectedOutstandingMinor', outstanding)}<button type="submit" name="action" value="confirm-match">${t('Confirm match', 'Confirmar coincidencia')}</button></form>`
    if (action === 'confirm-match') {
      if (!value('latestEventId') || !value('expectedOutstandingMinor')) return matchPage(422, t('Review the records again before confirming.', 'Revisa los registros de nuevo antes de confirmar.'))
      try {
        const body = Object.fromEntries([...fields.filter(field => field !== 'reviewId'), 'latestEventId', 'expectedOutstandingMinor'].map(field => [field, value(field)]))
        const response = await fetchAuthed(auth, { path: `${base(workspaceId)}/reviews/${encodeURIComponent(reviewId)}/match`, method: 'POST', csrf, body: JSON.stringify(body) })
        if (!response.ok) return matchPage(response.status, response.status >= 500 ? t('The outcome is unknown. Retry this same confirmation to avoid duplicates.', 'Se desconoce el resultado. Reintenta esta misma confirmación para evitar duplicados.') : t('The match was not accepted. Check the details and permissions, then review again.', 'No se aceptó la coincidencia. Comprueba los datos y permisos y vuelve a revisar.'), response.status >= 500 ? confirmForm(value('latestEventId'), value('expectedOutstandingMinor')) : editForm)
        return new Response(null, { status: 303, headers: { ...headers, Location: returnPage } })
      } catch {
        return matchPage(502, t('The outcome is unknown. Retry this same confirmation to avoid duplicates.', 'Se desconoce el resultado. Reintenta esta misma confirmación para evitar duplicados.'), confirmForm(value('latestEventId'), value('expectedOutstandingMinor')))
      }
    }
    try {
      const [reviewResponse, receivableResponse, receiptResponse] = await Promise.all([
        fetchAuthed(auth, { method: 'GET', path: `${base(workspaceId)}?page=${contextQuery.get('page')}` }),
        fetchAuthed(auth, { method: 'GET', path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/receivables/${encodeURIComponent(value('receivableId'))}?asOf=` }),
        fetchAuthed(auth, { method: 'GET', path: `${receiptPath(workspaceId, value('receivableId'))}?asOf=&accountId=` }),
      ])
      if (!reviewResponse.ok || !receivableResponse.ok || !receiptResponse.ok) return matchPage(403, t('The review or receivable is unavailable. Return to the review and try again.', 'La revisión o cuenta por cobrar no está disponible. Vuelve a la revisión e inténtalo de nuevo.'), editForm)
      const reviewData: StripeSettings = await reviewResponse.json()
      const receivableData: { receivable: Receivable } = await receivableResponse.json()
      const receiptData: ReceiptContext = await receiptResponse.json()
      const review = reviewData.reviews.find(item => String(item.id) === reviewId)
      if (!review || !reviewData.canRead || !reviewData.canReconcile || !receivableData.receivable) return matchPage(403, t('The review or receivable is unavailable.', 'La revisión o cuenta por cobrar no está disponible.'))
      const receivable = receivableData.receivable
      const summary = `<h2>${t('Received Stripe record', 'Registro recibido de Stripe')}</h2><p>${escapeHTML(review.objectType)}: ${escapeHTML(review.objectId)}</p><p>${t('Source account', 'Cuenta de origen')}: ${escapeHTML(review.stripeAccountId || '—')} · ${escapeHTML(review.environment || '—')}</p><p>${t('Event date', 'Fecha del evento')}: ${escapeHTML(review.eventCreated || '—')}</p><p>${t('Provider status', 'Estado del proveedor')}: ${escapeHTML(review.providerStatus)}</p><p>${t('Received amount in minor units', 'Importe recibido en unidades menores')}: ${escapeHTML(review.amountMinor ?? '—')} ${escapeHTML(review.currency)}</p><p>${t('Review note', 'Nota de revisión')}: ${escapeHTML(review.reviewNote || '—')}</p><h2>${t('Receivable', 'Cuenta por cobrar')}</h2><p>${t('Client', 'Cliente')}: ${escapeHTML(receivable.clientId)}</p><p>${t('Receivable amount', 'Importe por cobrar')}: ${escapeHTML(receivable.amount)} ${escapeHTML(receivable.currency)}</p><p>${t('Due date', 'Vencimiento')}: ${escapeHTML(receivable.dueOn || '—')}</p><h2>${t('Match details', 'Detalles de la coincidencia')}</h2><p>${t('Amount', 'Importe')}: ${escapeHTML(value('amount'))} ${escapeHTML(value('currency'))}</p><p>${t('Collection date', 'Fecha de cobro')}: ${escapeHTML(value('collectedOn'))}</p><p>${t('Reason', 'Motivo')}: ${escapeHTML(value('reason'))}</p>`
      if (review.alreadyLinked || !review.latestEventId || review.amountMinor === null || review.objectType !== 'payment_intent' || review.providerStatus !== 'succeeded') return matchPage(409, t('This record cannot be matched. Return to the review queue.', 'Este registro no se puede vincular. Vuelve a la cola de revisión.'))
      if (receiptData.reconciliationRequired || receiptData.outstandingMinor === null || receiptData.outstanding === null) return matchPage(409, t('The receivable needs reconciliation before it can be matched.', 'La cuenta por cobrar requiere conciliación antes de poder vincularse.'), editForm)
      return matchPage(200, t('Check both records and the amount before confirming. This records a provider collection, not a bank deposit.', 'Revisa ambos registros y el importe antes de confirmar. Esto registra un cobro del proveedor, no un depósito bancario.'), summary + `<p>${t('Outstanding now', 'Pendiente ahora')}: ${escapeHTML(receiptData.outstanding)} ${escapeHTML(receiptData.currency)}</p>` + confirmForm(review.latestEventId, receiptData.outstandingMinor))
    } catch {
      return matchPage(502, t('The records could not be loaded. Try reviewing again.', 'No se pudieron cargar los registros. Intenta revisar de nuevo.'), editForm)
    }
  }
  if ((action === 'connect' && (!value('environment') || !value('apiKey') || !value('webhookSecret'))) || (action === 'reconcile' && (!/^[1-9][0-9]*$/.test(reviewId) || !status))) {
    return resultPage(422, t('Failed: complete all required fields and try again.', 'Falló: completa todos los campos obligatorios e inténtalo de nuevo.'))
  }
  const path = action === 'connect' ? base(workspaceId) : action === 'disconnect' ? `${base(workspaceId)}/disconnect` : `${base(workspaceId)}/reviews/${encodeURIComponent(reviewId)}/reconcile`
  const body = action === 'connect' ? { environment: value('environment'), apiKey: value('apiKey'), webhookSecret: value('webhookSecret') } : action === 'reconcile' ? { status, note: value('note') } : undefined
  try {
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path, method: 'POST', csrf, ...(body ? { body: JSON.stringify(body) } : {}) })
    if (!response.ok) return resultPage(response.status, response.status >= 500
      ? t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.')
      : t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'))
    if (action === 'connect') {
      const result: { endpointToken?: unknown } = await response.json()
      if (typeof result.endpointToken !== 'string' || !result.endpointToken) return resultPage(502, t('Outcome unknown. Review the current connection before trying again.', 'Resultado desconocido. Revisa la conexión actual antes de volver a intentarlo.'))
      const webhookURL = `${request.headers.get('origin')}/webhooks/stripe/${encodeURIComponent(result.endpointToken)}`
      const events = ['payment_intent.succeeded', 'refund.created', 'refund.updated', 'refund.failed', 'charge.dispute.created', 'charge.dispute.closed']
      return resultPage(200, t('Connection confirmed. Save this webhook URL now; it is not shown again here.', 'Conexión confirmada. Guarda esta URL del webhook ahora; aquí no se volverá a mostrar.'), `<p><strong>${t('Webhook URL', 'URL del webhook')}</strong></p><p><code>${escapeHTML(webhookURL)}</code></p><p>${t('Configure this endpoint in Stripe with API version 2026-10-28.endive and these events:', 'Configura este endpoint en Stripe con la versión de API 2026-10-28.endive y estos eventos:')}</p><ul>${events.map(event => `<li><code>${event}</code></li>`).join('')}</ul>`)
    }
    return new Response(null, { status: 303, headers: { ...headers, Location: returnPage } })
  } catch {
    return resultPage(502, t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.'))
  }
})
