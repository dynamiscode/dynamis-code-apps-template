import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { z } from 'zod'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

const paymentPreview = z.object({ currency: z.string().min(1), effectiveOn: z.string().min(1), amount: z.string().min(1), accountBefore: z.string().min(1), accountBeforeMinor: z.string().regex(/^-?\d+$/), accountRevision: z.string().min(1), accountAfter: z.string().min(1), cardBefore: z.string().min(1), cardAfter: z.string().min(1), revision: z.number().int() })
const statementPreview = z.object({ currency: z.string().min(1), statementOn: z.string().min(1), calculatedBalance: z.string().min(1), issuerBalance: z.string().min(1), difference: z.string().min(1), mismatch: z.boolean(), availableCredit: z.string(), annualRate: z.string(), minimumPayment: z.string(), dueOn: z.string(), reference: z.string(), adjustmentType: z.string(), categoryId: z.string(), classification: z.string(), reason: z.string(), revision: z.number().int() })

export const handleCardStatementForm = createServerOnlyFn(async (request: Request, workspace: string, cardId: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const requestQuery = new URL(request.url).searchParams
  const positionAsOf = requestQuery.get('positionAsOf')
  const obligationsCutoff = requestQuery.get('obligationsCutoff')
  const contextQuery = new URLSearchParams()
  if (positionAsOf) contextQuery.set('positionAsOf', positionAsOf)
  if (obligationsCutoff) contextQuery.set('obligationsCutoff', obligationsCutoff)
  const context = contextQuery.toString()
  const detailPath = `/workspaces/${encodeURIComponent(workspace)}/finance/cards/${encodeURIComponent(cardId)}`
  const path = context ? `${detailPath}?${context}` : detailPath
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: path, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const payment = value('kind') === 'cardPayment'
  if (!payment && value('kind') !== 'cardStatement') return new Response('Invalid request.', { status: 400, headers })
  const keys = payment ? ['accountId', 'amount', 'effectiveOn', 'reference', 'reason'] : ['statementOn', 'issuerBalance', 'availableCredit', 'annualRate', 'minimumPayment', 'dueOn', 'reference', 'adjustmentType', 'categoryId', 'classification', 'reason']
  const fields = ['csrf', 'kind', 'locale', 'operationKey', 'revision', 'expectedAccountBalanceMinor', 'expectedAccountRevision', ...keys]
  const hidden = () => fields.map(key => hiddenField(key, value(key))).join('')
  const title = payment ? t('Record card payment', 'Registrar pago de tarjeta') : t('Compare statement', 'Comparar extracto')
  const page = (heading: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title: heading, content, backLink: { href: escapeHTML(path), label: t('Cancel and return to card', 'Cancelar y volver a la tarjeta') }, status, headers, focusTitle: true })
  const input = (key: string, label: string, type = 'text', required = true) => `<p><label>${escapeHTML(label)} <input name="${key}" type="${type}"${['amount', 'issuerBalance', 'availableCredit', 'annualRate', 'minimumPayment'].includes(key) ? ' inputmode="decimal"' : ''} value="${escapeHTML(value(key))}"${required ? ' required' : ''}></label></p>`
  const options = ['', 'interest', 'fee', 'charge_correction'].map(option => `<option value="${option}"${value('adjustmentType') === option ? ' selected' : ''}>${escapeHTML(option === '' ? t('None', 'Ninguno') : option === 'interest' ? t('Interest', 'Interés') : option === 'fee' ? t('Fee', 'Comisión') : t('Charge correction', 'Corrección de cargo'))}</option>`).join('')
  const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const edit = async (message = '', status = 200) => {
    let accountOptions = ''
    let selectedAvailable = false
    if (payment) {
      try {
        let pageNumber = 1
        let hasNext = true
        while (hasNext && pageNumber <= 10000) {
          const response = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts?page=${pageNumber}`, method: 'GET' })
          if (!response.ok) throw new Error('Accounts unavailable')
          const list = z.object({ accounts: z.array(z.object({ id: z.string(), name: z.string(), currency: z.string(), archived: z.boolean() })), canRead: z.boolean(), hasNext: z.boolean() }).parse(await response.json())
          if (!list.canRead) throw new Error('Accounts unavailable')
          const active = list.accounts.filter(account => !account.archived)
          selectedAvailable ||= active.some(account => account.id === value('accountId'))
          accountOptions += active.map(account => `<option value="${escapeHTML(account.id)}"${account.id === value('accountId') ? ' selected' : ''}>${escapeHTML(account.name)} · ${escapeHTML(account.currency)}</option>`).join('')
          hasNext = list.hasNext
          pageNumber++
        }
      } catch {
        message = message || t('Accounts are unavailable. Your draft is retained.', 'Las cuentas no están disponibles. Se conserva el borrador.')
      }
      if (value('accountId') && !selectedAvailable) accountOptions += `<option value="${escapeHTML(value('accountId'))}" selected>${t('Previously selected account (unavailable)', 'Cuenta seleccionada anteriormente (no disponible)')}</option>`
    }
    let categoryOptions = ''
    if (!payment) {
      try {
        const response = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`, method: 'GET' })
        if (!response.ok) throw new Error('Categories unavailable')
        const data = z.object({ categories: z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean() })) }).parse(await response.json())
        const active = data.categories.filter(category => !category.archived)
        categoryOptions = active.map(category => `<option value="${escapeHTML(category.id)}"${category.id === value('categoryId') ? ' selected' : ''}>${escapeHTML(category.name)}</option>`).join('')
        if (value('categoryId') && !active.some(category => category.id === value('categoryId'))) categoryOptions += `<option value="${escapeHTML(value('categoryId'))}" selected>${t('Previously selected category (unavailable)', 'Categoría seleccionada anteriormente (no disponible)')}</option>`
      } catch {
        message = message || t('Expense categories are unavailable. Your draft is retained.', 'Las categorías de gastos no están disponibles. Se conserva el borrador.')
        if (value('categoryId')) categoryOptions = `<option value="${escapeHTML(value('categoryId'))}" selected>${t('Previously selected category (unavailable)', 'Categoría seleccionada anteriormente (no disponible)')}</option>`
      }
    }
    const classificationOptions = ['', 'fixed', 'variable'].map(option => `<option value="${option}"${value('classification') === option ? ' selected' : ''}>${escapeHTML(option === '' ? t('None', 'Ninguna') : option === 'fixed' ? t('Fixed', 'Fijo') : t('Variable', 'Variable'))}</option>`).join('')
    const expenseFields = `<p>${t('Interest and fees require an expense category and classification. Leave both blank for a charge correction or matching balance.', 'Los intereses y comisiones requieren una categoría y clasificación de gasto. Déjalas vacías para una corrección de cargo o saldos iguales.')}</p><p><label>${t('Expense category', 'Categoría de gasto')} <select name="categoryId"><option value="">${t('None', 'Ninguna')}</option>${categoryOptions}</select></label></p><p><label>${t('Expense classification', 'Clasificación del gasto')} <select name="classification">${classificationOptions}</select></label></p>`
    const accountSelect = `<p><label>${t('Bank account', 'Cuenta bancaria')} <select name="accountId" required><option value="">${t('Select an account', 'Selecciona una cuenta')}</option>${accountOptions}</select></label></p>`
    return page(title, `${message ? `<p role="alert">${escapeHTML(message)}</p>` : ''}<form method="post" action="${escapeHTML(path)}">${fields.filter(key => !keys.includes(key)).map(key => hiddenField(key, value(key))).join('')}${payment ? accountSelect + input('amount', t('Payment amount', 'Importe del pago')) + input('effectiveOn', t('Payment date', 'Fecha del pago'), 'date') + input('reference', t('Payment reference', 'Referencia del pago')) + input('reason', t('Reason (if required)', 'Motivo (si es obligatorio)'), 'text', false) : input('statementOn', t('Statement date', 'Fecha del extracto'), 'date') + input('issuerBalance', t('Issuer balance', 'Saldo del emisor')) + input('availableCredit', t('Available credit', 'Crédito disponible')) + input('annualRate', t('Annual rate (informational)', 'Tasa anual (informativa)'), 'text', false) + input('minimumPayment', t('Issuer minimum payment (informational)', 'Pago mínimo del emisor (informativo)'), 'text', false) + input('dueOn', t('Minimum payment due date', 'Fecha de vencimiento del pago mínimo'), 'date', false) + input('reference', t('Support reference', 'Referencia de respaldo')) + `<p><label>${t('Adjustment type, if needed', 'Tipo de ajuste, si es necesario')} <select name="adjustmentType">${options}</select></label></p>` + expenseFields + input('reason', t('Mismatch reason', 'Motivo de la diferencia'), 'text', false)}<button name="step" value="review">${t('Review', 'Revisar')}</button></form>`, status)
  }
  const unknown = () => page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Retry the same request', 'Reintentar la misma solicitud')}</button></form>`, 502)
  const api = `/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(cardId)}/${payment ? 'payments' : 'statements'}`
  const body = () => payment ? { accountId: value('accountId'), amount: value('amount'), effectiveOn: value('effectiveOn'), reference: value('reference'), reason: value('reason'), operationKey: value('operationKey'), revision: Number(value('revision')), expectedAccountBalanceMinor: value('expectedAccountBalanceMinor'), expectedAccountRevision: value('expectedAccountRevision') } : { statementOn: value('statementOn'), issuerBalance: value('issuerBalance'), availableCredit: value('availableCredit'), annualRate: value('annualRate'), minimumPayment: value('minimumPayment'), dueOn: value('dueOn'), reference: value('reference'), adjustmentType: value('adjustmentType'), categoryId: value('categoryId'), classification: value('classification'), reason: value('reason'), operationKey: value('operationKey'), revision: Number(value('revision')) }
  const error = (status: number) => status === 409 ? payment ? t('The payment could not be recorded or reviewed. The card or account may have changed, the amount may exceed the card debt or bank funds, or the date or account may be unavailable. Check your retained draft and review current values again.', 'No se pudo registrar ni revisar el pago. La tarjeta o la cuenta pueden haber cambiado, el importe puede superar la deuda o los fondos, o la fecha o la cuenta pueden no estar disponibles. Revisa el borrador conservado y los valores actuales.') : t('The card, account or statement changed. Review current values and your retained draft.', 'La tarjeta, la cuenta o el extracto cambió. Revisa los valores actuales y el borrador conservado.') : status === 403 || status === 404 ? t('This action or account is unavailable. Your draft is retained.', 'Esta acción o cuenta no está disponible. Se conserva el borrador.') : status === 401 ? t('Your session ended. Keep your draft and sign in again.', 'Tu sesión terminó. Conserva el borrador e inicia sesión de nuevo.') : payment ? t('Check the amount, dates and required details. Your draft is retained.', 'Revisa el importe, las fechas y los datos obligatorios. Se conserva el borrador.') : t('Enter valid balances, available credit, dates and reference. A mismatch requires a compatible adjustment and reason; interest and fees also require a category and classification. Matching balances require none of these. Your draft is retained.', 'Introduce saldos, crédito disponible, fechas y referencia válidos. Una diferencia requiere un ajuste compatible y un motivo; intereses y comisiones también requieren categoría y clasificación. Los saldos iguales no requieren estos datos. Se conserva el borrador.')
  if (value('step') === 'start') {
    try {
      const response = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(cardId)}`, method: 'GET' })
      if (!response.ok) return page(title, `<p role="alert">${escapeHTML(error(response.status))}</p>`, response.status)
      const current = z.object({ canPay: z.boolean(), canConfirmStatement: z.boolean() }).safeParse(await response.json())
      if (!current.success || !(payment ? current.data.canPay : current.data.canConfirmStatement)) return page(title, `<p role="alert">${escapeHTML(error(403))}</p>`, 403)
      return edit()
    } catch { return page(title, `<p role="alert">${t('Card details are unavailable.', 'Los datos de la tarjeta no están disponibles.')}</p>`, 502) }
  }
  if (value('step') === 'edit') return edit()
  if (value('step') === 'confirm') {
    try {
      const response = await fetchAuthed(auth, { path: api, method: 'POST', csrf, body: JSON.stringify(body()) })
      if (response.status >= 500) return unknown()
      if (!response.ok) return edit(error(response.status), response.status)
      const destinationQuery = new URLSearchParams(contextQuery)
      destinationQuery.set('saved', payment ? 'payment' : 'statement')
      return new Response(null, { status: 303, headers: { ...headers, Location: `${detailPath}?${destinationQuery}` } })
    } catch { return unknown() }
  }
  if (value('step') !== 'review') return edit(t('Review your draft before confirming.', 'Revisa el borrador antes de confirmar.'), 400)
  try {
    const currentResponse = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(cardId)}`, method: 'GET' })
    if (!currentResponse.ok) return edit(error(currentResponse.status), currentResponse.status)
    const current = z.object({ card: z.object({ revision: z.number().int() }), canPay: z.boolean(), canConfirmStatement: z.boolean() }).safeParse(await currentResponse.json())
    if (!current.success) return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), 502)
    if (!(payment ? current.data.canPay : current.data.canConfirmStatement)) return edit(error(403), 403)
    form.set('revision', String(current.data.card.revision))
    if (payment) {
      form.set('expectedAccountBalanceMinor', '')
      form.set('expectedAccountRevision', '')
    }
    const response = await fetchAuthed(auth, { path: `${api}/preview`, method: 'POST', csrf, body: JSON.stringify(body()) })
    if (!response.ok) return edit(error(response.status), response.status)
    const data: unknown = await response.json()
    const parsed = payment ? paymentPreview.safeParse(data) : statementPreview.safeParse(data)
    if (!parsed.success) return edit(t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'), 502)
    form.set('revision', String(parsed.data.revision))
    let rows: [string, string][]
    let needsAdjustment = false
    if (payment && 'accountBefore' in parsed.data) {
      form.set('expectedAccountBalanceMinor', parsed.data.accountBeforeMinor)
      form.set('expectedAccountRevision', parsed.data.accountRevision)
      const accountResponse = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(value('accountId'))}`, method: 'GET' })
      if (!accountResponse.ok) return edit(error(accountResponse.status), accountResponse.status)
      const account = z.object({ account: z.object({ name: z.string().min(1), currency: z.string().min(1) }) }).safeParse(await accountResponse.json())
      if (!account.success || account.data.account.currency !== parsed.data.currency) return edit(t('Account details are unavailable. Your draft is retained.', 'Los datos de la cuenta no están disponibles. Se conserva el borrador.'), 502)
      rows = [[t('Bank account', 'Cuenta bancaria'), account.data.account.name], [t('Payment amount', 'Importe del pago'), parsed.data.amount], [t('Payment date', 'Fecha del pago'), parsed.data.effectiveOn], [t('Account balance before', 'Saldo anterior de la cuenta'), parsed.data.accountBefore], [t('Account balance after', 'Saldo posterior de la cuenta'), parsed.data.accountAfter], [t('Card liability before', 'Deuda anterior de la tarjeta'), parsed.data.cardBefore], [t('Card liability after', 'Deuda posterior de la tarjeta'), parsed.data.cardAfter], [t('Reference', 'Referencia'), value('reference')], [t('Reason', 'Motivo'), value('reason')]]
    } else if ('calculatedBalance' in parsed.data) {
      const p = parsed.data
      needsAdjustment = p.mismatch && (!p.adjustmentType || !p.reason.trim() || (['interest', 'fee'].includes(p.adjustmentType) && (!p.categoryId || !p.classification)))
      let categoryName = ''
      if (p.categoryId) {
        const response = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`, method: 'GET' })
        if (!response.ok) return edit(error(response.status), response.status)
        const categories = z.object({ categories: z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean() })) }).safeParse(await response.json())
        const category = categories.success ? categories.data.categories.find(item => item.id === p.categoryId && !item.archived) : undefined
        if (!category) return edit(t('The expense category is unavailable. Your draft is retained.', 'La categoría de gasto no está disponible. Se conserva el borrador.'), 409)
        categoryName = category.name
      }
      const adjustmentLabel = p.adjustmentType === 'interest' ? t('Interest', 'Interés') : p.adjustmentType === 'fee' ? t('Fee', 'Comisión') : p.adjustmentType === 'charge_correction' ? t('Charge correction', 'Corrección de cargo') : ''
      rows = [[t('Statement date', 'Fecha del extracto'), p.statementOn], [t('Calculated balance', 'Saldo calculado'), p.calculatedBalance], [t('Issuer balance', 'Saldo del emisor'), p.issuerBalance], [t('Difference', 'Diferencia'), p.difference], [t('Available credit', 'Crédito disponible'), p.availableCredit], [t('Annual rate (informational)', 'Tasa anual (informativa)'), p.annualRate], [t('Issuer minimum payment (informational)', 'Pago mínimo del emisor (informativo)'), p.minimumPayment], [t('Minimum payment due date', 'Fecha de vencimiento del pago mínimo'), p.dueOn], [t('Support reference', 'Referencia de respaldo'), p.reference], [t('Adjustment type', 'Tipo de ajuste'), adjustmentLabel], [t('Expense category', 'Categoría de gasto'), categoryName], [t('Expense classification', 'Clasificación del gasto'), p.classification === 'fixed' ? t('Fixed', 'Fijo') : p.classification === 'variable' ? t('Variable', 'Variable') : ''], [t('Mismatch reason', 'Motivo de la diferencia'), p.reason]]
    } else return edit(t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'), 502)
    const details = rows.map(([label, item]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(item || t('None', 'Ninguno'))}</dd>`).join('')
    return page(t('Review before confirming', 'Revisa antes de confirmar'), `<p>${t('Currency', 'Moneda')}: ${escapeHTML(parsed.data.currency)}</p><dl>${details}</dl><p>${payment ? t('This records a payment in the ledger. It does not send money to the issuer.', 'Esto registra un pago en el libro. No envía dinero al emisor.') : t('The annual rate and minimum payment are informational. The minimum is not the full principal. Comparing a statement does not reverse a payment.', 'La tasa anual y el pago mínimo son informativos. El mínimo no es el capital total. Comparar un extracto no revierte un pago.')}</p>${needsAdjustment ? `<p role="alert">${t('The balances differ. Edit the draft to choose a compatible adjustment and explain the difference before confirming.', 'Los saldos difieren. Edita el borrador para elegir un ajuste compatible y explicar la diferencia antes de confirmar.')}</p>` : ''}<form method="post" action="${escapeHTML(path)}">${hidden()}${needsAdjustment ? '' : `<button name="step" value="confirm">${t('Confirm', 'Confirmar')}</button> `}<button name="step" value="edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
  } catch { return edit(t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'), 502) }
})
