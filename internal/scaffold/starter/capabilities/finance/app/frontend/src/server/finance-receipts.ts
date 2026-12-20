import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type ReceiptContext = { receipts: { id: string; accountId: string; transactionId?: string; movementId?: string; amount: string; amountMinor: string; currency: string; effectiveOn: string; paymentMethod: string; reference: string; correctionOf: string | null; reason: string; createdAt: string }[]; outstanding: string | null; outstandingMinor: string | null; reconciliationRequired: boolean; resultingOutstanding?: string; currency: string; canRecord: boolean; canCorrect: boolean; account?: { id: string; name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string; archived: boolean } }
export const receiptPath = (workspace: number, id: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/receivables/${encodeURIComponent(id)}/receipts`

export const handleReceiptForm = createServerOnlyFn(async (request: Request, workspace: string, id: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true })
 const pathname = `/workspaces/${encodeURIComponent(workspace)}/finance/receivables/${encodeURIComponent(id)}`
 const search = new URL(request.url).searchParams
 const context = new URLSearchParams()
 for (const key of ['asOf','clientId','engagementId','status','page','positionAsOf','collectionAfter']) { const entry = search.get(key); if (entry) context.set(key,entry) }
 const path = `${pathname}${context.size ? `?${context}` : ''}`
 const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]
 const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const v = form.get(key); return typeof v === 'string' ? v : '' }
 const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const correction = value('receiptAction') === 'correct'; const receiptId = value('receiptId')
 const keys = ['csrf','locale','operationKey','receiptAction','receiptId','accountId','amount','effectiveOn','paymentMethod','reference','reason','expectedOutstandingMinor','expectedBalanceMinor','expectedRevision']
 const labels: Record<string,string> = { accountId:t('Account ID','ID de cuenta'), amount:t('Amount','Importe'), effectiveOn:t('Effective date','Fecha efectiva'), paymentMethod:t('Payment method','Método de pago'), reference:t('Reference','Referencia'), reason:t('Reason','Motivo') }
 const fields = correction ? ['accountId','effectiveOn','reason'] : ['accountId','amount','effectiveOn','paymentMethod','reference','reason']
 const retry = (status: number, message: string, uncertain = false, held = false) => {
  const editable = fields.map(key => uncertain ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key])}: ${escapeHTML(value(key))}</p>` : `<label>${escapeHTML(labels[key])} <input name="${key}" value="${escapeHTML(value(key))}" aria-describedby="receipt-error" ${key === 'effectiveOn' ? 'type="date"' : ''}></label>`).join('')
  const hidden = keys.filter(key => !fields.includes(key)).map(key => hiddenField(key,value(key))).join('')
  return retryPage({lang:es?'es':'en',title:uncertain?t('Receipt result unknown','Resultado del recibo desconocido'):t('Receipt not saved','Recibo no guardado'),content:`<p id="receipt-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${hidden}${editable}${uncertain ? '' : hiddenField('receiptReview','1')}<button type="submit">${held ? t('Check reconciliation','Comprobar conciliación') : uncertain ? t('Retry confirmation','Reintentar confirmación') : t('Review receipt','Revisar recibo')}</button></form>`,backLink:{href:path,label:t('Return to receivable','Volver a la cuenta por cobrar')},status,headers})
 }
 const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 if (value('receiptReview') === '1') {
  let response: Response
  try { response = await fetchAuthed(auth,{path:`${receiptPath(workspaceId,id)}?${new URLSearchParams({accountId:value('accountId'), preview:correction?'correct':'record', amount:value('amount'), receiptId, effectiveOn:value('effectiveOn')})}`,method:'GET'}) } catch { return retry(502,t('Could not load current balances. Keep your draft and try again.','No se pudieron cargar los saldos actuales. Conserva el borrador e inténtalo de nuevo.')) }
  if (response.status === 409) {
   try {
    const current = await fetchAuthed(auth,{path:receiptPath(workspaceId,id),method:'GET'})
    if (current.ok && (await current.json() as ReceiptContext).reconciliationRequired) return retry(409,t('Reconciliation is required before recording or correcting receipts. Keep your draft until reconciliation is complete.','Se requiere conciliación antes de registrar o corregir recibos. Conserva el borrador hasta completar la conciliación.'),false,true)
   } catch {}
  }
  if (!response.ok) return retry(response.status,response.status === 422 ? correction ? t('The correction date cannot precede the original receipt.','La fecha de corrección no puede preceder el recibo original.') : t('Check the amount and effective date; the date cannot precede the receivable.','Revisa el importe y la fecha efectiva; la fecha no puede preceder la cuenta por cobrar.') : t('Could not load current balances or account. Keep your draft and try again.','No se pudieron cargar los saldos o la cuenta. Conserva el borrador e inténtalo de nuevo.'))
  const data: ReceiptContext = await response.json(); const account = data.account
  if (data.reconciliationRequired || data.outstanding === null || data.outstandingMinor === null) return retry(409,t('Reconciliation is required before recording or correcting receipts. Keep your draft until reconciliation is complete.','Se requiere conciliación antes de registrar o corregir recibos. Conserva el borrador hasta completar la conciliación.'),false,true)
  const original = data.receipts.find(item => item.id === receiptId && item.correctionOf === null && item.accountId === value('accountId'))
  if (!account || account.archived || account.currency !== data.currency || (correction && (!data.canCorrect || !original || data.receipts.some(item => String(item.correctionOf) === receiptId))) || (!correction && !data.canRecord)) return retry(409,t('This receipt or account is no longer available for this action.','Este recibo o cuenta ya no está disponible para esta acción.'))
  const hidden = keys.filter(key => !['expectedOutstandingMinor','expectedBalanceMinor','expectedRevision'].includes(key)).map(key => hiddenField(key,value(key))).join('') + hiddenField('expectedOutstandingMinor',data.outstandingMinor) + hiddenField('expectedBalanceMinor',account.balanceMinor) + hiddenField('expectedRevision',account.movementVersion)
  const details = fields.map(key => `<dt>${escapeHTML(labels[key])}</dt><dd>${escapeHTML(value(key) || '—')}</dd>`).join('')
  const originalDetail = original ? `<dt>${t('Original receipt','Recibo original')}</dt><dd>${escapeHTML(original.amount)}; ${escapeHTML(original.effectiveOn)}</dd>` : ''
  return retryPage({lang:es?'es':'en',title:correction?t('Review receipt correction','Revisar corrección del recibo'):t('Review receipt','Revisar recibo'),content:`<dl>${details}${originalDetail}<dt>${t('Account','Cuenta')}</dt><dd>${escapeHTML(account.name)}</dd><dt>${t('Current account balance','Saldo actual de la cuenta')}</dt><dd>${escapeHTML(account.balance)}</dd><dt>${t('Outstanding','Pendiente')}</dt><dd>${escapeHTML(data.outstanding)}</dd><dt>${t('Outstanding after this action as of today','Pendiente tras esta acción a fecha de hoy')}</dt><dd>${escapeHTML(data.resultingOutstanding ?? '')}</dd></dl><p>${t('This records a financial movement.','Esto registra un movimiento financiero.')}</p><form method="post" action="${escapeHTML(path)}">${hidden}<button type="submit">${correction?t('Confirm correction','Confirmar corrección'):t('Confirm receipt','Confirmar recibo')}</button></form>`,backLink:{href:path,label:t('Return to receivable','Volver a la cuenta por cobrar')},status:200,headers})
 }
 const body = Object.fromEntries(keys.filter(key => !['csrf','locale','receiptAction','receiptId'].includes(key)).map(key => [key,value(key)]))
 try {
  const response = await fetchAuthed(auth,{path:correction ? `${receiptPath(workspaceId,id)}/${encodeURIComponent(receiptId)}/corrections` : receiptPath(workspaceId,id),method:'POST',csrf,body:JSON.stringify(body)})
  if (!response.ok) return retry(response.status,response.status >= 500 ? t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.') : response.status === 409 ? t('The balance or receivable changed. Review the current values before confirming.','El saldo o la cuenta por cobrar cambió. Revisa los valores actuales antes de confirmar.') : t('The receipt could not be saved. Check the details and your permissions.','No se pudo guardar el recibo. Revisa los datos y tus permisos.'),response.status >= 500)
  context.set('saved',correction?'receipt-corrected':'receipt')
  return new Response(null,{status:303,headers:{...headers,Location:`${pathname}?${context}`}})
 } catch { return retry(502,t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.'),true) }
})
