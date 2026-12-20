import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, getShellOrNull, hiddenField, parseWorkspaceParam, requireSessionRedirect } from './native-form'

export type ProviderCollection = { id: string; receivableId: string; amount: string; amountMinor: string; currency: string; collectedOn: string; provider: string; providerReference: string; providerAccount: string; providerEnvironment: string; providerObjectType: string; reason: string; settlementId: string | null; createdAt: string }
export type ProviderCollections = { collections: ProviderCollection[]; canIdentify: boolean; canSettle: boolean; nextCursor: string }
export const providerPath = (workspace: number, id?: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/${id ? `receivables/${encodeURIComponent(id)}/` : ''}provider-collections`

export const handleProviderCollectionForm = createServerOnlyFn(async (request: Request, workspace: string, id: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true })
 const pathname = `/workspaces/${encodeURIComponent(workspace)}/finance/receivables/${encodeURIComponent(id)}`
 const search = new URL(request.url).searchParams
 const context = new URLSearchParams()
 for (const key of ['asOf','clientId','engagementId','status','page','positionAsOf','collectionAfter']) { const v = search.get(key); if (v) context.set(key,v) }
 const path = `${pathname}${context.size ? `?${context}` : ''}`
 const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]
 const signedOut = requireSessionRedirect({ session, returnTo:path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', {status:403,headers})
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.',{status:400,headers}) }
 const rawValue = (key: string) => { const v = form.get(key); return typeof v === 'string' ? v : '' }
 const value = (key: string) => {
  if (key !== 'lines') return rawValue(key)
  const lines = [rawValue('lines')]
  if (rawValue('feeAmount') || rawValue('feeCategory') || rawValue('feeClassification') || rawValue('feeReference')) lines.push(`fee | ${rawValue('feeAmount')} | ${rawValue('feeCategory')} | ${rawValue('feeClassification')} | ${rawValue('feeReference')}`)
  if (rawValue('adjustmentAmount') || rawValue('adjustmentCategory') || rawValue('adjustmentReference')) lines.push(`adjustment | ${rawValue('adjustmentAmount')} | ${rawValue('adjustmentCategory')} | | ${rawValue('adjustmentReference')}`)
  return lines.filter(Boolean).join('\n')
 }
 const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.',{status:403,headers})
 const es = value('locale') === 'es'; const t = (en:string, spanish:string) => es ? spanish : en
 const action = value('providerAction'); if (action !== 'identify' && action !== 'settle') return new Response('Invalid request.',{status:400,headers})
 const ids = form.getAll('collectionIds').filter((v): v is string => typeof v === 'string')
 const keys = action === 'identify' ? ['amount','currency','collectedOn','provider','providerReference','providerAccount','providerEnvironment','providerObjectType','reason'] : ['accountId','settledOn','lines','amount','currency','reference','reason']
 const labels: Record<string,string> = {amount:t('Amount','Importe'),currency:t('Currency','Moneda'),collectedOn:t('Collection date','Fecha de cobro'),provider:t('Source','Origen'),providerReference:t('Source reference','Referencia de origen'),providerAccount:t('Provider account','Cuenta del proveedor'),providerEnvironment:t('Provider environment','Entorno del proveedor'),providerObjectType:t('Provider object type','Tipo de objeto del proveedor'),accountId:t('Bank account ID','ID de cuenta bancaria'),settledOn:t('Settlement date','Fecha de liquidación'),lines:t('Fee and adjustment lines','Líneas de comisiones y ajustes'),reference:t('Bank reference','Referencia bancaria'),reason:t('Reason for past date','Motivo de fecha pasada')}
 const common = ['csrf','locale','operationKey','providerAction','expectedRevision'].map(k=>hiddenField(k,value(k))).join('') + ids.map(v=>hiddenField('collectionIds',v)).join('')
 const details = keys.filter(k=>k!=='accountId').map(k=>`<dt class="font-medium">${escapeHTML(labels[k])}</dt><dd class="mb-3 whitespace-pre-wrap break-words">${escapeHTML(value(k) || '—')}</dd>`).join('')
 const auth = {session,origin:request.headers.get('origin') ?? undefined,requestId:request.headers.get('x-request-id') ?? undefined}
 const page = async (title:string, content:string, status:number, backLabel:string, focusError=false) => {
  const shell = await getShellOrNull(auth, workspaceId)
  const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
  const stylesheet = `/workspaces/${workspaceId}/engagements/actions/recovery-style`
  const html = `<!doctype html><html lang="${es?'es':'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="${stylesheet}"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4"><h1 class="text-2xl font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2"${focusError?' tabindex="-1" autofocus aria-describedby="provider-error"':''}>${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(path)}">${escapeHTML(backLabel)}</a></p></main></body></html>`
  return new Response(html,{status,headers:{...headers,'Content-Security-Policy':"default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"}})
 }
 const selectedRows = async () => {
  if (!ids.length) return []
  try {
   const query = new URLSearchParams(); for (const collectionId of ids) query.append('id',collectionId)
   const response = await fetchAuthed(auth,{path:`${providerPath(workspaceId)}?${query}`,method:'GET'})
   if (!response.ok) return []
   const data:ProviderCollections = await response.json()
   return data.collections.filter(c=>ids.includes(c.id))
  } catch { return [] }
 }
 const accountName = async () => {
  if (action !== 'settle' || !value('accountId')) return ''
  try {
   const response = await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(value('accountId'))}`,method:'GET'})
   if (!response.ok) return ''
   const data:{account:{name:string}} = await response.json()
   return data.account.name
  } catch { return '' }
 }
 const collectionText = (c:ProviderCollection) => `${escapeHTML(c.amount)} · ${escapeHTML(c.collectedOn)} · ${escapeHTML(c.provider)} · ${escapeHTML(c.providerReference)} · ${t('Receivable','Cuenta por cobrar')} ${escapeHTML(c.receivableId)}`
 const accountSummary = (name:string) => `<p>${t('Bank account','Cuenta bancaria')}: ${escapeHTML(name || t('Unavailable','No disponible'))}</p>`
 const editFields = () => keys.map(k=>k==='accountId'?hiddenField(k,value(k)):k==='lines' ? `<label class="block space-y-1">${escapeHTML(labels[k])}<textarea class="min-h-24 w-full rounded border border-input bg-background p-2" name="lines">${escapeHTML(value(k))}</textarea></label><p>${t('One line per item: kind | amount | category or category ID | classification | reference. Use fixed or variable for fees; leave classification empty for adjustments.','Una línea por concepto: tipo | importe | categoría o ID de categoría | clasificación | referencia. Usa fixed o variable para comisiones; deja vacía la clasificación para ajustes.')}</p>` : `<label class="block space-y-1">${escapeHTML(labels[k])}<input class="min-h-10 w-full rounded border border-input bg-background p-2" name="${k}" value="${escapeHTML(value(k))}" ${k.endsWith('On') ? 'type="date"' : ''}></label>`).join('')
 const retry = async (status:number,message:string,uncertain=false) => {
  const [rows,name]: [ProviderCollection[], string] = action === 'settle' ? await Promise.all([selectedRows(),accountName()]) : [[], '']
  const selection = action === 'settle' ? `<h2 class="text-lg font-semibold">${t('Selected collections','Cobros seleccionados')}</h2>${rows.length ? `<ul class="list-disc space-y-2 pl-5">${rows.map(c=>`<li class="break-words">${collectionText(c)}</li>`).join('')}</ul>` : ''}${rows.length !== ids.length ? `<p>${t('Some selected collections are unavailable. Check the receivable history.','Algunos cobros seleccionados no están disponibles. Revisa el historial de la cuenta por cobrar.')}</p>` : ''}${accountSummary(name)}` : ''
  if (uncertain) {
   const summary = keys.filter(k=>['amount','currency','collectedOn','provider','providerReference','providerEnvironment','providerObjectType','settledOn','reference'].includes(k)).map(k=>`<dt class="font-medium">${escapeHTML(labels[k])}</dt><dd class="mb-3 whitespace-pre-wrap break-words">${escapeHTML(value(k) || '—')}</dd>`).join('')
   return page(t('Result unknown','Resultado desconocido'),`<p id="provider-error" role="alert">${escapeHTML(message)}</p><p>${t('Do not submit this confirmation again. Return to the receivable and check the collection and settlement history available to you to reconcile the result.','No vuelvas a enviar esta confirmación. Vuelve a la cuenta por cobrar y consulta el historial de cobros y liquidaciones disponible para ti para conciliar el resultado.')}</p><h2 class="text-lg font-semibold">${t('Submitted details','Datos enviados')}</h2><dl>${summary}</dl>${selection}`,status,t('Return to receivable history','Volver al historial de la cuenta por cobrar'),true)
  }
  return page(action==='settle'?t('Settlement not saved','Liquidación no guardada'):t('Collection not saved','Cobro no guardado'),`<p id="provider-error" role="alert">${escapeHTML(message)}</p>${selection}<form class="space-y-4" method="post" action="${escapeHTML(path)}">${common}${editFields()}${hiddenField('providerReview','1')}<button class="min-h-10 rounded bg-primary px-4 py-2 text-primary-foreground" type="submit">${t('Review again','Revisar de nuevo')}</button></form>`,status,t('Return to receivable','Volver a la cuenta por cobrar'),true)
 }
 if (action === 'settle' && value('providerPage')) {
  try {
   const response=await fetchAuthed(auth,{path:`${providerPath(workspaceId)}?${new URLSearchParams({after:value('providerPage')})}`,method:'GET'})
   if(!response.ok)return retry(response.status,t('Could not load the next collections.','No se pudieron cargar los siguientes cobros.'))
   const data:ProviderCollections=await response.json()
   if (!data.canSettle) return retry(403,t('You cannot settle these collections.','No tienes permiso para liquidar estos cobros.'))
   const [selectedData,name] = await Promise.all([selectedRows(),accountName()])
   const selected=ids.map(v=>{ const c=selectedData.find(row=>row.id===v); return `<label class="block break-words"><input type="checkbox" name="collectionIds" value="${escapeHTML(v)}" checked> ${c?collectionText(c):t('Unavailable collection (uncheck to remove)','Cobro no disponible (desmarca para quitar)')}</label>` }).join('')
   const rows=data.collections.filter(c=>c.currency===value('currency')&&c.settlementId===null&&!ids.includes(c.id)).map(c=>`<label class="block break-words"><input type="checkbox" name="collectionIds" value="${escapeHTML(c.id)}"> ${collectionText(c)}</label>`).join('')
   const controls=['csrf','locale','operationKey','providerAction'].map(k=>hiddenField(k,value(k))).join('')
   return page(t('Select collections','Seleccionar cobros'),`<form class="space-y-4" method="post" action="${escapeHTML(path)}">${controls}${accountSummary(name)}<fieldset class="space-y-2"><legend class="font-semibold">${t('Selected collections','Cobros seleccionados')}</legend>${selected || `<p>${t('No collections selected.','No hay cobros seleccionados.')}</p>`}</fieldset><fieldset class="space-y-2"><legend class="font-semibold">${t('More collections','Más cobros')}</legend>${rows || `<p>${t('No eligible collections on this page.','No hay cobros elegibles en esta página.')}</p>`}</fieldset>${editFields()}${data.nextCursor?`<button class="min-h-10 rounded border border-input px-4 py-2" type="submit" name="providerPage" value="${escapeHTML(data.nextCursor)}">${t('More collections','Más cobros')}</button>`:''}<button class="min-h-10 rounded bg-primary px-4 py-2 text-primary-foreground" type="submit" name="providerReview" value="1">${t('Review settlement','Revisar liquidación')}</button></form>`,200,t('Cancel','Cancelar'))
  } catch { return retry(502,t('Could not load the next collections.','No se pudieron cargar los siguientes cobros.')) }
 }
 if (value('providerReview') === '1') {
  let selected = ''
  let reconciliation = ''
  if (action === 'settle') {
   const query=new URLSearchParams(); for(const collectionId of ids)query.append('id',collectionId)
   let response:Response; try { response = await fetchAuthed(auth,{path:`${providerPath(workspaceId)}?${query}`,method:'GET'}) } catch { return retry(502,t('Could not load current collections. Try again.','No se pudieron cargar los cobros actuales. Inténtalo de nuevo.')) }
   if (!response.ok) return retry(response.status,t('Could not load current collections.','No se pudieron cargar los cobros actuales.'))
   const data:ProviderCollections = await response.json(); const rows = data.collections.filter(c=>ids.includes(c.id))
   if (!data.canSettle || !ids.length || rows.length !== ids.length || rows.some(c=>c.settlementId !== null || c.currency !== value('currency'))) return retry(409,t('The selected collections changed or are unavailable. Return and select them again.','Los cobros seleccionados cambiaron o no están disponibles. Vuelve a seleccionarlos.'))
   selected = `<h2 class="text-lg font-semibold">${t('Collections','Cobros')}</h2><ul class="list-disc space-y-2 pl-5">${rows.map(c=>`<li class="break-words">${collectionText(c)}</li>`).join('')}</ul>`
   const lines=value('lines').split(/\r?\n/).filter(line=>line.trim()).map(line=>line.split('|').map(part=>part.trim()))
   if(lines.some(parts=>parts.length!==5 || !parts[0] || !parts[1] || !parts[2] || !parts[4] || (parts[0]==='fee' && !parts[3]))) return retry(422,t('Check each fee or adjustment line and its category, classification and reference.','Revisa la categoría, clasificación y referencia de cada línea de comisión o ajuste.'))
   let preview:Response
   try { preview=await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/provider-settlements/preview`,method:'POST',csrf,body:JSON.stringify({collectionIds:ids,amount:value('amount'),currency:value('currency'),lines:lines.map(([kind,amount,category,classification,reference])=>({kind,amount,category:kind==='adjustment'?category:'',categoryId:kind==='fee'?category:'',classification,reference}))})}) } catch { return retry(502,t('Could not calculate the settlement. Try again.','No se pudo calcular la liquidación. Inténtalo de nuevo.')) }
   if(!preview.ok)return retry(preview.status,preview.status===422?t('The deposit must equal collections minus fees plus adjustments. Check the amounts and try again.','El depósito debe ser igual a los cobros menos las comisiones más los ajustes. Revisa los importes e inténtalo de nuevo.'):t('The settlement could not be reviewed. Check your selection and permissions.','No se pudo revisar la liquidación. Revisa la selección y tus permisos.'))
   const totals:{gross:string;fee:string;adjustment:string;net:string;currency:string}=await preview.json()
   reconciliation=`<h2 class="text-lg font-semibold">${t('Reconciled settlement','Liquidación conciliada')}</h2><dl><dt>${t('Gross collections','Cobros brutos')}</dt><dd>${escapeHTML(totals.gross)}</dd><dt>${t('Fees','Comisiones')}</dt><dd>${escapeHTML(totals.fee)}</dd><dt>${t('Adjustments','Ajustes')}</dt><dd>${escapeHTML(totals.adjustment)}</dd><dt>${t('Net bank deposit','Depósito bancario neto')}</dt><dd>${escapeHTML(totals.net)}</dd></dl>`
  }
  let expectedRevision = ''
  let accountDetail = ''
  if(action==='settle') {
   let response:Response
   try { response=await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(value('accountId'))}`,method:'GET'}) } catch { return retry(502,t('Could not load the account.','No se pudo cargar la cuenta.')) }
   if(!response.ok)return retry(response.status,t('The bank account is unavailable.','La cuenta bancaria no está disponible.'))
   const data:{account:{name:string;currency:string;balance:string;movementVersion:string;archived:boolean}}=await response.json()
   if(data.account.archived||data.account.currency!==value('currency'))return retry(409,t('Choose an active account in the same currency.','Elige una cuenta activa en la misma moneda.'))
   expectedRevision=data.account.movementVersion
   accountDetail=`<dt>${t('Account','Cuenta')}</dt><dd>${escapeHTML(data.account.name)}</dd><dt>${t('Current balance','Saldo actual')}</dt><dd>${escapeHTML(data.account.balance)}</dd>`
  }
  const hidden = ['csrf','locale','operationKey','providerAction'].map(k=>hiddenField(k,value(k))).join('') + ids.map(v=>hiddenField('collectionIds',v)).join('') + keys.map(k=>hiddenField(k,value(k))).join('') + hiddenField('expectedRevision',expectedRevision)
  return page(action==='identify'?t('Review collection','Revisar cobro'):t('Review bank settlement','Revisar liquidación bancaria'),`<dl>${details}${accountDetail}</dl>${selected}${reconciliation}<p>${action==='identify'?t('This identifies a collection; it does not initiate a charge or create a bank movement.','Esto identifica un cobro; no inicia un cargo ni crea un movimiento bancario.'):t('This records one bank movement for the selected collections.','Esto registra un movimiento bancario para los cobros seleccionados.')}</p><form method="post" action="${escapeHTML(path)}">${hidden}<button class="min-h-10 rounded bg-primary px-4 py-2 text-primary-foreground" type="submit">${t('Confirm','Confirmar')}</button></form>`,200,t('Cancel','Cancelar'))
 }
 const body = Object.fromEntries(keys.map(k=>[k,value(k)])); body.operationKey = value('operationKey'); if(action==='settle')body.expectedRevision=value('expectedRevision')
 const lines = value('lines').split(/\r?\n/).filter(line=>line.trim()).map(line=>line.split('|').map(part=>part.trim()))
 if (action === 'settle' && lines.some(parts=>parts.length!==5 || !parts[0] || !parts[1] || !parts[2] || !parts[4] || (parts[0]==='fee' && !parts[3]))) return retry(422,t('Check each fee or adjustment line and its category, classification and reference.','Revisa la categoría, clasificación y referencia de cada línea de comisión o ajuste.'))
 const payload = action === 'settle' ? {...body,collectionIds:ids,lines:lines.map(([kind,amount,category,classification,reference])=>({kind,amount,category:kind==='adjustment'?category:'',categoryId:kind==='fee'?category:'',classification,reference}))} : body
 try {
  const response = await fetchAuthed(auth,{path:action==='identify'?providerPath(workspaceId,id):`/_internal/ui/v1/workspaces/${workspaceId}/finance/provider-settlements`,method:'POST',csrf,body:JSON.stringify(payload)})
  if (!response.ok) return retry(response.status,response.status>=500?t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.'):response.status===409 && action==='identify' && value('provider')==='stripe'?t('No matching reviewed payment could be identified, or this source is already in use. Check the details and review status.','No se pudo identificar un pago revisado coincidente o este origen ya está en uso. Revisa los datos y el estado de revisión.'):response.status===409 && action==='settle'?t('The account or collections changed, or the settlement date precedes a selected collection. Review the current details and dates.','La cuenta o los cobros cambiaron, o la fecha de liquidación precede un cobro seleccionado. Revisa los datos y las fechas actuales.'):response.status===409?t('The collection, source or settlement changed or is already in use. Review the current details.','El cobro, origen o liquidación cambió o ya está en uso. Revisa los datos actuales.'):response.status===422 && action==='identify'?t('Check the details and dates. The collection date cannot precede the receivable issue date or be in the future. A past date requires a reason.','Revisa los datos y las fechas. La fecha de cobro no puede preceder la fecha de emisión de la cuenta por cobrar ni estar en el futuro. Una fecha pasada requiere un motivo.'):response.status===422?t('Check the details and dates. The settlement date cannot precede the selected collections or the account opening date, or be in the future. A past date requires a reason.','Revisa los datos y las fechas. La fecha de liquidación no puede preceder los cobros seleccionados ni la apertura de la cuenta, ni estar en el futuro. Una fecha pasada requiere un motivo.'):t('Check the details, source evidence and permissions.','Revisa los datos, la evidencia de origen y los permisos.'),response.status>=500)
  context.set('saved',action==='identify'?'provider-collection':'provider-settlement')
  return new Response(null,{status:303,headers:{...headers,Location:`${pathname}?${context}`}})
 } catch { return retry(502,t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.'),true) }
})
