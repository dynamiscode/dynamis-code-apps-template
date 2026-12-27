import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useRouter } from '@tanstack/react-router'
import {
 identifyProviderCollection,
 loadProviderCollectionsPage,
 previewCollectionAttestation,
 previewProviderSettlement,
 submitCollectionAttestation,
 submitProviderSettlement,
 type AttestationDraft,
 type IdentifyCollectionDraft,
 type ProviderCollection,
 type ProviderCollections,
 type ProviderSettlementDraft,
 type ProviderSettlementPreview,
} from '../server/finance-provider-collections'
import {
 loadProviderRefundContext,
 reviewProviderRefund,
 submitProviderRefund,
 type ProviderRefundContextOk,
 type ProviderRefundDraft,
 type ProviderRefundField,
 type ProviderRefundFieldError,
 type ProviderRefundLoadError,
} from '../server/finance-provider-refunds'
import { Input } from './ui/input'
import { buttonVariants } from './ui/button'
import { controlClass, focusRingClass } from './ui/class-names'
import { FinanceEvidence } from './FinanceEvidence'
import { settingsPageHref } from '../settings/hrefs'

type Props = { history: ProviderCollections | null; pending: ProviderCollections | null; categories: {id:string;name:string;archived:boolean}[] | null; canReadStripe:boolean; csrf: string | null | undefined; operationKey: string; locale: string; currency: string; workspaceId: string; receivableId?: string; saved?: string; mode?: 'identify'|'settle'; account?: {id:string;name:string;currency:string;archived:boolean}; identifyHref:string; settleHref:string; returnHref:string; positionAsOf?: string }

function appendSaved(href: string, saved: string): string {
 const url = new URL(href, 'http://local.invalid')
 url.searchParams.set('saved', saved)
 return `${url.pathname}${url.search}${url.hash}`
}


export function ProviderCollectionsSection({history,pending,categories,canReadStripe,csrf,operationKey,locale,currency,workspaceId,receivableId,saved,mode,account,identifyHref,settleHref,returnHref,positionAsOf}:Props) {
 const t = (en:string,es:string) => locale === 'es' ? es : en
 const navigate = useNavigate()
 const router = useRouter()
 const workspaceIdNumber = Number(workspaceId)
 const returnContext = positionAsOf ? `?${new URLSearchParams({ positionAsOf })}` : ''
 const [activeRefund, setActiveRefund] = useState<ProviderCollection | null>(null)
 async function finish(flag: string) {
  const target = appendSaved(returnHref, flag)
  if (!mode) await router.invalidate()
  void navigate({ href: target })
 }
 const renderCollectionTrace = (c: ProviderCollections['collections'][number]) => {
  const settlement = c.settlementId ? `/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(c.settlementId)}${returnContext}` : ''
  const attestations = c.attestations ?? []
  const refunds = c.refunds ?? []
  return <div className="mt-2 space-y-2 border-t border-border pt-2">
   {refunds.length > 0 && <div><h3 className="font-semibold">{t('Reversals','Reversiones')}</h3><ul className="space-y-1">{refunds.map(refund => <li key={refund.id}>{refund.effectiveOn} · {refund.amount} {refund.currency} · {t('Reference','Referencia')}: {refund.reference}{refund.reason && ` · ${t('Reason','Motivo')}: ${refund.reason}`}{refund.accountId && <> · <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(refund.accountId)}${returnContext}${refund.movementId ? `#movement-${encodeURIComponent(refund.movementId)}` : ''}`}>{t('Account','Cuenta')} {refund.accountId}</a></>}</li>)}</ul></div>}
   {settlement && <p><a href={`${settlement}#fees`}>{t('Settlement fees and adjustments','Comisiones y ajustes de la liquidación')}</a></p>}
   {attestations.length === 0
    ? <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={c.providerReference} referenceLabel={t('Source reference (text only)','Referencia de origen (solo texto)')} heading="h3" />
    : <div className="space-y-2"><h3 className="font-semibold">{t('Supporting evidence','Respaldo documental')}</h3>{attestations.map(item => <FinanceEvidence key={item.id} workspaceId={workspaceId} locale={locale} reference={item.evidenceReference} referenceLabel={t('Evidence reference','Referencia de la evidencia')} evidenceFileId={item.fileId} evidenceAvailable={item.evidenceAvailable} file={item.file} heading="none" />)}</div>}
  </div>
 }
 const eligible = pending?.collections.filter(c=>c.currency===currency && c.settlementId===null && !c.reconciliationRequired && c.inTransitMinor!=='0') ?? []
 return <section className="space-y-4">
  {mode&&<a href={returnHref}>{t('Cancel and return to receivable','Cancelar y volver a la cuenta por cobrar')}</a>}
  <h2>{mode==='identify'?t('Identify a collection','Identificar un cobro'):mode==='settle'?t('Settle collections in a bank account','Liquidar cobros en una cuenta bancaria'):t('Provider and manual collections','Cobros de proveedor y manuales')}</h2>
  <p>{t('Identify money collected before recording its bank settlement. No charge is initiated.','Identifica el dinero cobrado antes de registrar su liquidación bancaria. No se inicia ningún cargo.')}</p>
  {saved==='provider-collection'&&<p role="status">{t('Collection identified.','Cobro identificado.')}</p>}
  {saved==='provider-settlement'&&<p role="status">{t('Bank settlement recorded.','Liquidación bancaria registrada.')}</p>}
  {saved==='provider-attestation'&&<p role="status">{t('Collection evidence reviewed.','Evidencia del cobro revisada.')}</p>}
  {saved==='provider-refund'&&<p role="status">{t('Collection refund recorded.','Reembolso del cobro registrado.')}</p>}
  {!mode&&!activeRefund&&(!history?<p role="alert">{t('Collection history is unavailable.','El historial de cobros no está disponible.')}</p>:history.collections.length===0?<p>{t('No collections identified.','No hay cobros identificados.')}</p>:<ul>{history.collections.map(c=><li key={c.id}>{c.amount} · {c.collectedOn} · {c.provider} · {c.providerReference} {c.providerAccount && `· ${c.providerAccount} · ${c.providerEnvironment} · ${c.providerObjectType}`} {c.reason && `· ${t('Reason','Motivo')}: ${c.reason}`} · {c.reconciliationRequired ? t('Reconciliation required','Requiere conciliación') : c.settlementId ? <><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(c.settlementId)}${returnContext}`}>{t('Settlement','Liquidación')} {c.settlementId}</a></> : c.inTransitMinor==='0' ? t('Fully refunded','Reembolsado por completo') : t('In transit','En tránsito')}{csrf&&<button type="button" className="ml-2 min-h-11 underline underline-offset-4" onClick={() => setActiveRefund(c)}>{t('View refunds or record a refund','Ver reembolsos o registrar un reembolso')}</button>}{renderCollectionTrace(c)}</li>)}</ul>)}
  {!mode&&activeRefund&&csrf&&<ProviderRefundPanel collection={activeRefund} workspaceId={workspaceIdNumber} receivableId={activeRefund.receivableId} csrf={csrf} locale={locale} operationKey={`${operationKey}-refund-${activeRefund.id}`} returnHref={returnHref} onClose={() => setActiveRefund(null)} onSaved={() => { setActiveRefund(null); void finish('provider-refund') }} />}
  {!mode&&!activeRefund&&history?.collections.some(c=>c.provider==='stripe'&&c.reconciliationRequired)&&<h3 className="font-semibold">{t('Processor exceptions','Excepciones del procesador')}</h3>}
  {!mode&&!activeRefund&&history?.collections.filter(c=>c.provider==='stripe'&&c.reconciliationRequired).map(c=><div key={`hold-${c.id}`} className="space-y-2">
   <p role="status">{c.settlementId ? t('Reconciliation required for a settled collection','Se requiere conciliación para un cobro liquidado') : t('Reconciliation required; settlement is on hold','Se requiere conciliación; la liquidación está retenida')}: {c.providerReference} · {c.amount}</p>
   <p>{c.provider} · {c.clientName} · {c.providerAccount} · {c.providerEnvironment} · {c.collectedOn} · {c.currency}</p>
   {c.attestations?.map(a=><p key={a.id}>{t('Evidence','Evidencia')} · {a.evidenceReference} · {a.createdAt}</p>)}
   {history.canAttest&&csrf&&<details><summary>{t('Review evidence','Revisar evidencia')}</summary><AttestationForm collection={c} workspaceId={workspaceIdNumber} receivableId={c.receivableId} csrf={csrf} locale={locale} operationKey={`${operationKey}-attest-${c.id}`} returnHref={returnHref} onSaved={() => void finish('provider-attestation')} /></details>}
  </div>)}
  {!mode&&!activeRefund&&history?.canIdentify&&csrf&&<p><a href={identifyHref}>{t('Identify a collection','Identificar un cobro')}</a></p>}
  {!mode&&!activeRefund&&pending?.canSettle&&csrf&&<p><a href={settleHref}>{t('Settle collections','Liquidar cobros')}</a></p>}
  {mode==='identify'&&history?.canIdentify&&csrf&&<ProviderIdentifyForm workspaceId={workspaceIdNumber} receivableId={receivableId ?? history.collections[0]?.receivableId ?? ''} currency={currency} csrf={csrf} locale={locale} operationKey={`${operationKey}-identify`} canReadStripe={canReadStripe} returnHref={returnHref} onSaved={() => void finish('provider-collection')} />}
  {mode==='settle'&&(!pending?<p role="alert">{t('Unsettled collections are unavailable.','Los cobros pendientes de liquidación no están disponibles.')}</p>:!account||account.archived||account.currency!==currency?<p role="alert">{t('The selected account is unavailable.','La cuenta seleccionada no está disponible.')}</p>:pending.canSettle&&csrf&&<ProviderSettlementForm workspaceId={workspaceIdNumber} currency={currency} csrf={csrf} operationKey={`${operationKey}-settle`} locale={locale} categories={categories} pending={pending} account={account} returnHref={returnHref} onSaved={() => void finish('provider-settlement')} />)}
 </section>
}

function AttestationForm({ collection, workspaceId, receivableId, csrf, locale, operationKey, returnHref, onSaved }: { collection: ProviderCollection; workspaceId: number; receivableId: string; csrf: string; locale: string; operationKey: string; returnHref: string; onSaved: () => void }) {
 const t = (en:string,es:string) => locale==='es'?es:en
 const [stage, setStage] = useState<'edit'|'review'|'unknown'>('edit')
 const [draft, setDraft] = useState<AttestationDraft>({ amount:'', currency:collection.currency, evidenceReference:'', reason:'', fileId:'', attested:false })
 const [savedCollection, setSavedCollection] = useState<{ amount:string; providerReference:string; providerAccount:string; providerEnvironment:string } | null>(null)
 const [error, setError] = useState<string | null>(null)
 const [busy, setBusy] = useState(false)
 const errorRef = useRef<HTMLParagraphElement>(null)
 useEffect(() => { if (error) errorRef.current?.focus() }, [error])
 const summary = <> <dt className="font-medium">{t('Evidence amount','Importe comprobado')} ({collection.currency})</dt><dd>{draft.amount || '—'}</dd><dt className="font-medium">{t('Evidence reference','Referencia de la evidencia')}</dt><dd>{draft.evidenceReference || '—'}</dd><dt className="font-medium">{t('Reason for review','Motivo de la revisión')}</dt><dd>{draft.reason || '—'}</dd><dt className="font-medium">{t('Existing evidence file ID (optional)','ID del archivo de evidencia existente (opcional)')}</dt><dd>{draft.fileId || '—'}</dd></>
 async function preview(event: FormEvent<HTMLFormElement>) {
  event.preventDefault()
  if (busy) return
  setError(null); setBusy(true)
  try {
   const outcome = await previewCollectionAttestation({ data: { workspaceId, receivableId, csrf, collectionId: collection.id, draft } })
   if (outcome.kind === 'ok') { setSavedCollection(outcome.collection); setStage('review'); return }
   if (outcome.kind === 'invalid') { setError(outcome.reason === 'collection' ? t('Choose a valid collection.','Selecciona un cobro válido.') : t('Complete the evidence, reason and attestation. Use a valid file ID if supplied.','Completa la evidencia, el motivo y la declaración. Usa un ID de archivo válido si lo incluyes.')); return }
   if (outcome.kind === 'unavailable') { setError(t('The collection is unavailable.','El cobro no está disponible.')); return }
   if (outcome.kind === 'changed') { setError(t('The collection changed or is unavailable for review.','El cobro cambió o no está disponible para revisión.')); return }
   setError(t('Could not load the collection. Try again.','No se pudo cargar el cobro. Inténtalo de nuevo.'))
  } catch { setError(t('Could not load the collection. Try again.','No se pudo cargar el cobro. Inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy) return
  setError(null); setBusy(true)
  try {
   const outcome = await submitCollectionAttestation({ data: { workspaceId, receivableId, csrf, collectionId: collection.id, operationKey, draft } })
   if (outcome.ok) { onSaved(); return }
   if (outcome.uncertain) { setError(t('The result is unknown; the review may have been saved.','Se desconoce el resultado; es posible que se haya guardado la revisión.')); setStage('unknown'); return }
   setStage('edit')
   if (outcome.status === 409) setError(t('The amount or provider evidence does not match, or the collection changed. The hold remains.','El importe o la evidencia del proveedor no coincide, o el cobro cambió. La retención continúa.'))
   else if (outcome.status === 422) setError(t('Complete the evidence, reason and attestation. Use a valid file ID if supplied.','Completa la evidencia, el motivo y la declaración. Usa un ID de archivo válido si lo incluyes.'))
   else setError(t('Check the evidence, file access and permissions.','Revisa la evidencia, el acceso al archivo y los permisos.'))
  } catch { setError(t('The result is unknown; the review may have been saved.','Se desconoce el resultado; es posible que se haya guardado la revisión.')); setStage('unknown') } finally { setBusy(false) }
 }
 if (stage === 'review' && savedCollection) return <div className="space-y-3">
  <h3 className="font-semibold">{t('Review collection evidence','Revisar evidencia del cobro')}</h3>
  <p>{t('Original collection','Cobro original')}: {savedCollection.amount} · {savedCollection.providerReference} · {savedCollection.providerAccount} · {savedCollection.providerEnvironment}</p>
  <dl>{summary}</dl>
  <p>{t('You attest that you reviewed the evidence and its amount matches the original collection. The review does not create a bank movement.','Declaras que revisaste la evidencia y su importe coincide con el cobro original. La revisión no crea un movimiento bancario.')}</p>
  <div className="flex flex-wrap gap-2">
   <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void confirm()}>{t('Confirm evidence review','Confirmar revisión de evidencia')}</button>
   <button className={buttonVariants({ variant: 'secondary' })} type="button" disabled={busy} onClick={() => { setError(t('Edit the evidence and review it again.','Edita la evidencia y revísala de nuevo.')); setStage('edit') }}>{t('Edit evidence','Editar evidencia')}</button>
   <a href={returnHref}>{t('Cancel','Cancelar')}</a>
  </div>
 </div>
 if (stage === 'unknown') return <div className="space-y-3">
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <p>{t('Check collection history before submitting again.','Consulta el historial de cobros antes de volver a enviar.')}</p>
  <dl>{summary}</dl>
  <a href={returnHref}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a>
 </div>
 return <form className="space-y-3" noValidate onSubmit={(event) => void preview(event)}>
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <p>{t('Review evidence for the original collection amount. A different amount or conflicting provider evidence remains on hold.','Revisa la evidencia por el importe original del cobro. Un importe diferente o evidencia contradictoria mantiene la retención.')}</p>
  <label className="block space-y-1">{t('Evidence amount','Importe comprobado')} ({collection.currency}) <Input name="amount" value={draft.amount} onChange={event => setDraft(current => ({ ...current, amount: event.target.value }))} inputMode="decimal" required /></label>
  <label className="block space-y-1">{t('Evidence reference','Referencia de la evidencia')} <Input name="evidenceReference" value={draft.evidenceReference} onChange={event => setDraft(current => ({ ...current, evidenceReference: event.target.value }))} required maxLength={1000} /></label>
  <label className="block space-y-1">{t('Reason for review','Motivo de la revisión')} <Input name="reason" value={draft.reason} onChange={event => setDraft(current => ({ ...current, reason: event.target.value }))} required maxLength={1000} /></label>
  <label className="block space-y-1">{t('Existing evidence file ID (optional)','ID del archivo de evidencia existente (opcional)')} <Input name="fileId" value={draft.fileId} onChange={event => setDraft(current => ({ ...current, fileId: event.target.value }))} pattern="[23456789abcdefghjkmnpqrstuvwxyz]+" /></label>
  <p><a href={`/workspaces/${encodeURIComponent(String(workspaceId))}/files`} target="_blank" rel="noreferrer">{t('Find an accessible file','Buscar un archivo accesible')}</a> {t('and copy its ID from the file URL.','y copia su ID de la URL del archivo.')}</p>
  <label className="block"><input type="checkbox" name="attested" value="1" checked={draft.attested} onChange={event => setDraft(current => ({ ...current, attested: event.target.checked }))} required /> {t('I attest that I reviewed the evidence and the amount matches the collection.','Declaro que revisé la evidencia y el importe coincide con el cobro.')}</label>
  <button className={buttonVariants()} type="submit" disabled={busy}>{t('Preview review','Vista previa de revisión')}</button>
 </form>
}

const REFUND_FIELD_ORDER: ProviderRefundField[] = ['amount', 'effectiveOn', 'reference', 'accountId']
const REFUND_DISPLAY_FIELDS: (keyof ProviderRefundDraft)[] = ['amount', 'effectiveOn', 'reference', 'reason', 'accountId']

function refundFieldErrorText(code: ProviderRefundFieldError, locale: string): string {
 const t = (en:string,es:string) => locale==='es'?es:en
 switch (code) {
  case 'invalid-amount': return t('Enter a valid positive refund amount.','Introduce un importe de reembolso positivo y válido.')
  case 'invalid-date': return t('Enter a valid effective date on or after the collection date.','Introduce una fecha efectiva válida igual o posterior a la fecha del cobro.')
  case 'invalid-date-settled': return t('Enter a valid effective date on or after the collection and settlement dates.','Introduce una fecha efectiva válida igual o posterior a las fechas del cobro y la liquidación.')
  case 'invalid-reference': return t('Enter a reversal reference of at most 200 characters.','Introduce una referencia de reversión de 200 caracteres como máximo.')
  case 'invalid-account': return t('Enter a valid bank account ID.','Introduce un ID de cuenta bancaria válido.')
  case 'account-mismatch': return t('Choose an active bank account in the collection currency.','Elige una cuenta bancaria activa en la moneda del cobro.')
 }
}

function refundContextErrorText(error: ProviderRefundLoadError, locale: string): string {
 const t = (en:string,es:string) => locale==='es'?es:en
 switch (error.kind) {
  case 'invalid': return t('Choose a valid collection.','Selecciona un cobro válido.')
  case 'history-error':
   if (error.held) return t('Collection or refund history is unavailable and may require reconciliation. Your draft is preserved.','El cobro o el historial de reembolsos no está disponible y puede requerir conciliación. Se conserva tu borrador.')
   if (error.network) return t('Could not load collection history. Your draft is preserved.','No se pudo cargar el historial del cobro. Se conserva tu borrador.')
   return t('Collection or refund history is unavailable. Your draft is preserved.','El cobro o el historial de reembolsos no está disponible. Se conserva tu borrador.')
  case 'collection-unavailable': return t('The collection is unavailable. Your draft is preserved.','El cobro no está disponible. Se conserva tu borrador.')
  case 'settlement-error': return error.reconciliation ? t('The settlement requires reconciliation.','La liquidación requiere conciliación.') : t('Settlement is unavailable.','La liquidación no está disponible.')
 }
}

function ProviderRefundPanel({ collection, workspaceId, receivableId, csrf, locale, operationKey, returnHref, onClose, onSaved }: { collection: ProviderCollection; workspaceId: number; receivableId: string; csrf: string; locale: string; operationKey: string; returnHref: string; onClose: () => void; onSaved: () => void }) {
 const t = (en:string,es:string) => locale==='es'?es:en
 const [stage, setStage] = useState<'loading'|'edit'|'review'|'status'|'unknown'|'recover'>('loading')
 const [context, setContext] = useState<ProviderRefundContextOk | null>(null)
 const [statusReason, setStatusReason] = useState<'reconciliation'|'permission'>('permission')
 const [draft, setDraft] = useState<ProviderRefundDraft>({ amount:'', effectiveOn:'', reference:'', reason:'', accountId:'' })
 const [reviewDraft, setReviewDraft] = useState<ProviderRefundDraft | null>(null)
 const [revised, setRevised] = useState({ account: null as { name:string; balance:string } | null, expectedRevision: '', currency: collection.currency })
 const [fieldErrors, setFieldErrors] = useState<Partial<Record<ProviderRefundField, ProviderRefundFieldError>>>({})
 const [error, setError] = useState<string | null>(null)
 const [busy, setBusy] = useState(false)
 const errorRef = useRef<HTMLParagraphElement>(null)
 const fieldRefs = useRef<Partial<Record<keyof ProviderRefundDraft, HTMLInputElement | null>>>({})
 const labels: Record<keyof ProviderRefundDraft, string> = {
  amount: t('Refund amount','Importe del reembolso'),
  effectiveOn: t('Effective date','Fecha efectiva'),
  reference: t('Unique reversal reference','Referencia única de reversión'),
  reason: t('Reason for a past date','Motivo para fecha pasada'),
  accountId: t('Bank account ID','ID de cuenta bancaria'),
 }
 const settled = Boolean((context?.collection.settlementId ?? collection.settlementId))
 const duplicate=context?.refunds.refunds.find(item=>item.reference===draft.reference.trim()&&item.reference!=='')
 useEffect(() => { if (error) errorRef.current?.focus() }, [error])
 useEffect(() => {
  const first = REFUND_FIELD_ORDER.find(field => fieldErrors[field])
  if (first) fieldRefs.current[first]?.focus()
 }, [fieldErrors])
 useEffect(() => {
  let cancelled = false
  loadProviderRefundContext({ data: { workspaceId, receivableId, collectionId: collection.id } }).then(outcome => {
   if (cancelled) return
   if (outcome.kind === 'ok') {
    setContext(outcome.data)
    setDraft(current => ({ ...current, accountId: outcome.data.settlement?.accountId ?? current.accountId }))
    if (!outcome.data.canRefund || outcome.data.collection.reconciliationRequired) { setStatusReason(outcome.data.collection.reconciliationRequired ? 'reconciliation' : 'permission'); setStage('status') }
    else setStage('edit')
    return
   }
   if (outcome.kind === 'invalid') { setContext(null); setError(refundContextErrorText(outcome, locale)); setStage('status'); return }
   setContext(null); setError(refundContextErrorText(outcome, locale)); setStage('edit')
  }).catch(() => { if (!cancelled) { setError(t('Collection or refund history is unavailable. Your draft is preserved.','El cobro o el historial de reembolsos no está disponible. Se conserva tu borrador.')); setStage('edit') } })
  return () => { cancelled = true }
 }, [workspaceId, receivableId, collection.id, locale])
 async function review(event?: FormEvent<HTMLFormElement>) {
  event?.preventDefault()
  if (busy || duplicate) return
  setError(null); setFieldErrors({}); setBusy(true)
  try {
   const outcome = await reviewProviderRefund({ data: { workspaceId, receivableId, collectionId: collection.id, csrf, draft } })
   if (outcome.kind === 'ok') { setContext(outcome.context); setReviewDraft(draft); setRevised({ account: outcome.account, expectedRevision: outcome.expectedRevision, currency: collection.currency }); setStage('review'); return }
   if (outcome.kind === 'context-error') { setContext(null); setError(refundContextErrorText(outcome.error, locale)); setStage('edit'); return }
   if (outcome.kind === 'status') { setContext(outcome.context); setStatusReason(outcome.reason); setStage('status'); return }
   if (outcome.kind === 'field-errors') { setContext(outcome.context); setFieldErrors(outcome.errors); return }
   if (outcome.kind === 'validate-error') {
    setContext(outcome.context)
    setError(outcome.reason === 'hold' ? t('Could not validate the amount. Check the current refund history and resolve any reconciliation hold before reviewing again. Your draft is preserved.','No se pudo validar el importe. Comprueba el historial actual de reembolsos y resuelve cualquier bloqueo de conciliación antes de revisar de nuevo. Se conserva tu borrador.')
     : outcome.reason === 'forbidden' ? t('Could not validate the amount. Check your access with a workspace administrator. Your draft is preserved.','No se pudo validar el importe. Comprueba tu acceso con un administrador del espacio de trabajo. Se conserva tu borrador.')
     : outcome.reason === 'invalid' ? t('Could not validate the amount. Check the refund details before reviewing again. Your draft is preserved.','No se pudo validar el importe. Comprueba los datos del reembolso antes de revisar de nuevo. Se conserva tu borrador.')
     : t('Could not validate the amount. Your draft is preserved; try again.','No se pudo validar el importe. Se conserva tu borrador; inténtalo de nuevo.'))
    return
   }
   if (outcome.kind === 'account-error') { setContext(outcome.context); setError(t('Bank account unavailable. Your draft is preserved.','La cuenta bancaria no está disponible. Se conserva tu borrador.')); return }
   setError(t('Could not validate the amount. Your draft is preserved; try again.','No se pudo validar el importe. Se conserva tu borrador; inténtalo de nuevo.'))
  } catch { setError(t('Could not validate the amount. Your draft is preserved; try again.','No se pudo validar el importe. Se conserva tu borrador; inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy || !reviewDraft) return
  setError(null); setBusy(true)
  try {
   const outcome = await submitProviderRefund({ data: { workspaceId, receivableId, collectionId: collection.id, csrf, draft: reviewDraft, currency: revised.currency, expectedRevision: revised.expectedRevision, operationKey } })
   if (outcome.kind === 'saved') { onSaved(); return }
   if (outcome.kind === 'unknown') { setError(t('The refund may have been recorded. Check the current refund history before retrying.','El reembolso puede haberse registrado. Consulta el historial actual antes de reintentar.')); setStage('unknown'); return }
   if (outcome.kind === 'context-error') { setContext(null); setError(refundContextErrorText(outcome.error, locale)); setStage('edit'); return }
   if (outcome.kind === 'status') { setContext(outcome.context); setStatusReason(outcome.reason); setStage('status'); return }
   if (outcome.kind === 'failed') {
    setContext(outcome.context); setDraft(reviewDraft); setReviewDraft(null); setFieldErrors({}); setStage('edit')
    setError(outcome.reason === 'invalid' ? t('Refund not saved. Check the refund details and review them again. Your draft is preserved.','Reembolso no guardado. Comprueba los datos del reembolso y revísalos de nuevo. Se conserva tu borrador.')
     : outcome.reason === 'forbidden' ? t('Refund not saved. Check your access with a workspace administrator before trying again. Your draft is preserved.','Reembolso no guardado. Comprueba tu acceso con un administrador del espacio de trabajo antes de volver a intentarlo. Se conserva tu borrador.')
     : outcome.reason === 'conflict' ? t('Refund not saved. Check the current refund history and account details, and resolve any reconciliation hold before reviewing again. Your draft is preserved.','Reembolso no guardado. Comprueba el historial de reembolsos y los datos de la cuenta actuales, y resuelve cualquier bloqueo de conciliación antes de revisar de nuevo. Se conserva tu borrador.')
     : t('Refund not saved. Review the details and try again. Your draft is preserved.','Reembolso no guardado. Revisa los datos e inténtalo de nuevo. Se conserva tu borrador.'))
    return
   }
   setError(t('Refund not saved. Review the details and try again. Your draft is preserved.','Reembolso no guardado. Revisa los datos e inténtalo de nuevo. Se conserva tu borrador.')); setStage('edit')
  } catch { setError(t('The refund may have been recorded. Check the current refund history before retrying.','El reembolso puede haberse registrado. Consulta el historial actual antes de reintentar.')); setStage('unknown') } finally { setBusy(false) }
 }
 async function recover() {
  if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome = await loadProviderRefundContext({ data: { workspaceId, receivableId, collectionId: collection.id } })
   if (outcome.kind === 'ok') {
    setContext(outcome.data)
    if (!outcome.data.canRefund || outcome.data.collection.reconciliationRequired) { setStatusReason(outcome.data.collection.reconciliationRequired ? 'reconciliation' : 'permission'); setStage('status') }
    else setStage('recover')
    return
   }
   if (outcome.kind === 'invalid') { setContext(null); setError(refundContextErrorText(outcome, locale)); setStage('status'); return }
   setContext(null); setError(refundContextErrorText(outcome, locale)); setStage('edit')
  } catch { setError(t('Collection or refund history is unavailable. Your draft is preserved.','El cobro o el historial de reembolsos no está disponible. Se conserva tu borrador.')); setStage('edit') } finally { setBusy(false) }
 }
 if (stage === 'loading') return <section className="space-y-2"><h3 className="text-lg font-semibold">{t('Record collection refund','Registrar reembolso del cobro')}</h3><p role="status">{t('Loading…','Cargando…')}</p></section>
 const shownDraft = stage === 'review' && reviewDraft ? reviewDraft : draft
 const original = context ? <div className="space-y-2">
  <h3 className="text-lg font-semibold">{t('Original collection','Cobro original')}</h3>
  <p>{context.collection.amount} · {context.collection.collectedOn} · {context.collection.provider} · {context.collection.providerReference}</p>
  {context.settlement ? <p>{t('Settlement date','Fecha de liquidación')}: {context.settlement.settledOn} · {t('Original fees','Comisiones originales')}: {context.settlement.fee} · <a href={`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/settlements/${encodeURIComponent(context.collection.settlementId ?? '')}`}>{t('View settlement','Ver liquidación')}</a></p> : null}
  <h3 className="text-lg font-semibold">{t('Previous refunds','Reembolsos anteriores')}</h3>
  {context.refunds.refunds.length ? <ul>{context.refunds.refunds.map(item => <li id={`refund-record-${encodeURIComponent(item.reference)}`} tabIndex={-1} key={`${item.reference}-${item.effectiveOn}`}>{item.amount} · {item.effectiveOn} · {item.reference} {item.movementId ? <a href={`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/accounts/${encodeURIComponent(item.accountId)}#movement-${encodeURIComponent(item.movementId)}`}>{t('Bank movement','Movimiento bancario')}</a> : null}</li>)}</ul> : <p>{t('No refunds recorded.','No hay reembolsos registrados.')}</p>}
 </div> : null
 const submittedDetails = <dl>
  {REFUND_DISPLAY_FIELDS.map(field => <div key={field}><dt>{labels[field]}</dt><dd>{shownDraft[field] || '—'}</dd></div>)}
 </dl>
 const closeLink = <p><a href={returnHref} onClick={(event) => { event.preventDefault(); onClose() }}>{t('Return to receivable history','Volver al historial de la cuenta por cobrar')}</a></p>
 if (stage === 'status') return <section className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Collection refund history','Historial de reembolsos del cobro')}</h3>
  {original}
  <p role="status">{statusReason === 'reconciliation' ? t('Reconciliation is required before recording a refund.','Se requiere conciliación antes de registrar un reembolso.') : t('You cannot record refunds.','No tienes permiso para registrar reembolsos.')}</p>
  {closeLink}
 </section>
 if (stage === 'review' && reviewDraft && context) return <section className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Review collection refund','Revisar reembolso del cobro')}</h3>
  {original}
  <h4 className="font-semibold">{t('Proposed refund','Reembolso propuesto')}</h4>
  <dl>{REFUND_DISPLAY_FIELDS.filter(field => settled || field !== 'accountId').map(field => <div key={field}><dt>{labels[field]}</dt><dd>{shownDraft[field] || '—'}</dd></div>)}</dl>
  {settled && revised.account ? <p>{t('Bank account','Cuenta bancaria')}: {revised.account.name} · {t('Current balance','Saldo actual')}: {revised.account.balance}</p> : null}
  <p>{settled ? t('This records a bank outflow and reopens the receivable. Original settlement and fees remain unchanged.','Esto registra una salida bancaria y reabre la cuenta por cobrar. La liquidación y las comisiones originales no cambian.') : t('This reduces funds in transit and reopens the receivable. No bank movement is created.','Esto reduce los fondos en tránsito y reabre la cuenta por cobrar. No se crea ningún movimiento bancario.')}</p>
  <p>{t('No provider refund is initiated.','No se inicia ningún reembolso al proveedor.')}</p>
  <input type="hidden" name="operationKey" value={operationKey} />
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <div className="flex flex-wrap gap-2">
   <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void confirm()}>{t('Confirm refund record','Registrar reembolso realizado')}</button>
   <button className={buttonVariants({ variant: 'secondary' })} type="button" disabled={busy} onClick={() => { setDraft(reviewDraft); setFieldErrors({}); setError(null); setStage('edit') }}>{t('Edit refund','Editar reembolso')}</button>
  </div>
  {closeLink}
 </section>
 if (stage === 'unknown') return <section className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
  <input type="hidden" name="operationKey" value={operationKey} />
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <p><a href={returnHref} target="_blank" rel="noreferrer">{t('Open receivable history in a new tab','Abrir el historial de la cuenta por cobrar en otra pestaña')}</a></p>
  {submittedDetails}
  <button className={buttonVariants({ variant: 'secondary' })} type="button" disabled={busy} onClick={() => void recover()}>{t('Review the same submission after checking history','Revisar el mismo envío después de consultar el historial')}</button>
 </section>
 if (stage === 'recover') return <section className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Review the same refund submission','Revisar el mismo envío del reembolso')}</h3>
  {original}
  <input type="hidden" name="operationKey" value={operationKey} />
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <p>{t('Check the current history above. Confirm only if you need to retry the same submission; its operation key and reviewed account revision are unchanged.','Revisa el historial actual arriba. Confirma solo si necesitas reintentar el mismo envío; su clave de operación y la revisión de cuenta revisada no cambian.')}</p>
  {submittedDetails}
  <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void confirm()}>{t('Retry the same submission','Reintentar el mismo envío')}</button>
  {closeLink}
 </section>
 const hasErrors = REFUND_FIELD_ORDER.some(field => fieldErrors[field])
 return <section className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Record collection refund','Registrar reembolso del cobro')}</h3>
  {original}
  {context ? <p>{t('Remaining refundable amount','Importe reembolsable restante')}: {context.refunds.remaining}</p> : null}
  <p>{t('This records a refund already made. It does not contact the provider or initiate a refund.','Esto registra un reembolso ya realizado. No contacta al proveedor ni inicia un reembolso.')}</p>
  {duplicate&&<p role="alert"><a className="underline" href={`#refund-record-${encodeURIComponent(duplicate.reference)}`}>{t('Reference already recorded. View refund','Referencia ya registrada. Ver reembolso')} · {duplicate.amount} · {duplicate.effectiveOn}</a></p>}
  {settled ? <p><a href={`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/accounts`} target="_blank" rel="noreferrer">{t('Find a bank account','Buscar una cuenta bancaria')}</a></p> : null}
  <input type="hidden" name="operationKey" value={operationKey} />
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  {hasErrors ? <div id="refund-errors" role="alert" tabIndex={-1} className="outline-none">
   <h4 className="font-semibold">{t('Correct the following errors','Corrige los siguientes errores')}</h4>
   <ul>{REFUND_FIELD_ORDER.filter(field => fieldErrors[field]).map(field => <li key={field}><a href={`#refund-${field}`} onClick={(event) => { event.preventDefault(); fieldRefs.current[field]?.focus() }}>{labels[field]}: {refundFieldErrorText(fieldErrors[field]!, locale)}</a></li>)}</ul>
  </div> : null}
  <form className="space-y-4" noValidate onSubmit={(event) => void review(event)}>
   {REFUND_DISPLAY_FIELDS.filter(field => settled || field !== 'accountId').map(field => {
    const errorCode = field === 'reason' ? undefined : fieldErrors[field]
    return <div key={field}>
     <label className="block space-y-1" htmlFor={`refund-${field}`}>{labels[field]}</label>
     <input
      id={`refund-${field}`}
      ref={(element) => { fieldRefs.current[field] = element }}
      className="min-h-10 w-full rounded border border-input bg-background p-2"
      name={field}
      value={draft[field]}
      onChange={(event) => setDraft(current => ({ ...current, [field]: event.target.value }))}
      type={field === 'effectiveOn' ? 'date' : 'text'}
      inputMode={field === 'amount' ? 'decimal' : undefined}
      required={field !== 'reason'}
      aria-invalid={errorCode ? true : undefined}
      aria-describedby={errorCode ? `refund-${field}-error` : undefined}
     />
     {errorCode ? <p id={`refund-${field}-error`}>{refundFieldErrorText(errorCode, locale)}</p> : null}
    </div>
   })}
   <button className={buttonVariants()} type="submit" disabled={busy||!!duplicate}>{t('Review refund','Revisar reembolso')}</button>
  </form>
  {closeLink}
 </section>
}

function ProviderIdentifyForm({ workspaceId, receivableId, currency, csrf, locale, operationKey, canReadStripe, returnHref, onSaved }: { workspaceId: number; receivableId: string; currency: string; csrf: string; locale: string; operationKey: string; canReadStripe: boolean; returnHref: string; onSaved: () => void }) {
 const t = (en:string,es:string) => locale==='es'?es:en
 const stripeSettingsHref = settingsPageHref(String(workspaceId), 'stripe')
 const [stage, setStage] = useState<'edit'|'review'|'unknown'>('edit')
 const [recovering, setRecovering] = useState(false)
 const [draft, setDraft] = useState<IdentifyCollectionDraft>({ amount:'', currency, collectedOn:'', provider:'manual', providerReference:'', providerAccount:'', providerEnvironment:'', providerObjectType:'', reason:'' })
 const [submitted, setSubmitted] = useState<IdentifyCollectionDraft | null>(null)
 const [attemptKey, setAttemptKey] = useState('')
 const [error, setError] = useState<string | null>(null)
 const [busy, setBusy] = useState(false)
 const errorRef = useRef<HTMLParagraphElement>(null)
 useEffect(() => { if (error) errorRef.current?.focus() }, [error])
 const labels: Record<keyof IdentifyCollectionDraft, string> = {
  amount: t('Amount','Importe'), currency: t('Currency','Moneda'), collectedOn: t('Collection date','Fecha de cobro'), provider: t('Source','Origen'), providerReference: t('Source reference','Referencia de origen'), providerAccount: t('Provider account','Cuenta del proveedor'), providerEnvironment: t('Provider environment','Entorno del proveedor'), providerObjectType: t('Provider object type','Tipo de objeto del proveedor'), reason: t('Reason for past date','Motivo de fecha pasada'),
 }
 function toReview(event: FormEvent<HTMLFormElement>) {
  event.preventDefault()
  setError(null); setAttemptKey(crypto.randomUUID()); setSubmitted(draft); setRecovering(false); setStage('review')
 }
 async function confirm() {
  if (busy) return
  setError(null); setBusy(true)
  try {
   const outcome = await identifyProviderCollection({ data: { workspaceId, receivableId, csrf, operationKey: attemptKey || operationKey, draft: submitted ?? draft } })
   if (outcome.ok) { onSaved(); return }
   if (outcome.uncertain) { setError(t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.')); setStage('unknown'); return }
   setStage('edit'); setRecovering(true)
   if (outcome.status === 409 && (submitted ?? draft).provider === 'stripe') setError(t('No matching reviewed payment could be identified, or this source is already in use. Check the details and review status.','No se pudo identificar un pago revisado coincidente o este origen ya está en uso. Revisa los datos y el estado de revisión.'))
   else if (outcome.status === 409) setError(t('The collection, source or settlement changed or is already in use. Review the current details.','El cobro, origen o liquidación cambió o ya está en uso. Revisa los datos actuales.'))
   else if (outcome.status === 422) setError(t('Check the details and dates. The collection date cannot precede the receivable issue date or be in the future. A past date requires a reason.','Revisa los datos y las fechas. La fecha de cobro no puede preceder la fecha de emisión de la cuenta por cobrar ni estar en el futuro. Una fecha pasada requiere un motivo.'))
   else setError(t('Check the details, source evidence and permissions.','Revisa los datos, la evidencia de origen y los permisos.'))
  } catch { setError(t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.')); setStage('unknown') } finally { setBusy(false) }
 }
 if (stage === 'unknown') return <div className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
  <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>
  <p>{t('Do not submit this confirmation again. Return to the receivable and check the collection and settlement history available to you to reconcile the result.','No vuelvas a enviar esta confirmación. Vuelve a la cuenta por cobrar y consulta el historial de cobros y liquidaciones disponible para ti para conciliar el resultado.')}</p>
  <h3 className="font-semibold">{t('Submitted details','Datos enviados')}</h3>
  <dl>{(Object.keys(labels) as (keyof IdentifyCollectionDraft)[]).map(key => <div key={key}><dt>{labels[key]}</dt><dd>{submitted?.[key] || '—'}</dd></div>)}</dl>
  <a href={returnHref}>{t('Return to receivable history','Volver al historial de la cuenta por cobrar')}</a>
 </div>
 if (stage === 'review' && submitted) return <div className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Review collection','Revisar cobro')}</h3>
  <dl>{(['amount','currency','collectedOn','provider','providerReference','providerAccount','providerEnvironment','providerObjectType','reason'] as (keyof IdentifyCollectionDraft)[]).map(key => <div key={key}><dt className="font-medium">{labels[key]}</dt><dd>{submitted[key] || '—'}</dd></div>)}</dl>
  <p>{t('This identifies a collection; it does not initiate a charge or create a bank movement.','Esto identifica un cobro; no inicia un cargo ni crea un movimiento bancario.')}</p>
  {error ? <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <div className="flex flex-wrap gap-2">
   <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void confirm()}>{t('Confirm','Confirmar')}</button>
   <a href={returnHref}>{t('Cancel','Cancelar')}</a>
  </div>
 </div>
 return <form className="space-y-3" noValidate onSubmit={toReview}>
  {error ? <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <div><label className="block space-y-1">{t('Amount','Importe')} ({currency}) <Input name="amount" value={draft.amount} onChange={event => setDraft(current => ({ ...current, amount: event.target.value }))} inputMode="decimal" required /></label></div>
  <div><label className="block space-y-1">{t('Collection date','Fecha de cobro')} <Input name="collectedOn" type="date" value={draft.collectedOn} onChange={event => setDraft(current => ({ ...current, collectedOn: event.target.value }))} required /></label></div>
  <div><label className="block space-y-1">{t('Reason for past date','Motivo de fecha pasada')} <Input name="reason" value={draft.reason} onChange={event => setDraft(current => ({ ...current, reason: event.target.value }))} /></label></div>
  <div><label className="block space-y-1">{t('Source','Origen')} <select className={`min-h-10 w-full ${controlClass} ${focusRingClass}`} name="provider" value={draft.provider} onChange={event => setDraft(current => ({ ...current, provider: event.target.value }))}><option value="manual">{t('Manual','Manual')}</option><option value="stripe">Stripe</option></select></label></div>
  <div><label className="block space-y-1">{t('Source reference or Stripe object ID','Referencia de origen o ID del objeto Stripe')} <Input name="providerReference" value={draft.providerReference} onChange={event => setDraft(current => ({ ...current, providerReference: event.target.value }))} required /></label></div>
  <p>{t('For Stripe, enter the verified account, environment (test or live), and object type (payment_intent). Leave these blank for manual collections.','Para Stripe, introduce la cuenta verificada, el entorno (test o live) y el tipo de objeto (payment_intent). Déjalos vacíos para cobros manuales.')}</p>
  {canReadStripe&&stripeSettingsHref&&<a href={stripeSettingsHref} target="_blank" rel="noreferrer">{t('Review Stripe payments','Revisar pagos de Stripe')}</a>}
  <div><label className="block space-y-1">{t('Provider account','Cuenta del proveedor')} <Input name="providerAccount" value={draft.providerAccount} onChange={event => setDraft(current => ({ ...current, providerAccount: event.target.value }))} /></label></div>
  <div><label className="block space-y-1">{t('Provider environment','Entorno del proveedor')} <Input name="providerEnvironment" value={draft.providerEnvironment} onChange={event => setDraft(current => ({ ...current, providerEnvironment: event.target.value }))} /></label></div>
  <div><label className="block space-y-1">{t('Provider object type','Tipo de objeto del proveedor')} <Input name="providerObjectType" value={draft.providerObjectType} onChange={event => setDraft(current => ({ ...current, providerObjectType: event.target.value }))} /></label></div>
  <button className={buttonVariants()} type="submit" disabled={busy}>{recovering ? t('Review again','Revisar de nuevo') : t('Review collection','Revisar cobro')}</button>
 </form>
}

function combinedSettlementLines(draft: ProviderSettlementDraft): string {
 const lines = [draft.lines]
 if (draft.feeAmount || draft.feeCategory || draft.feeClassification || draft.feeReference) lines.push(`fee | ${draft.feeAmount} | ${draft.feeCategory} | ${draft.feeClassification} | ${draft.feeReference}`)
 if (draft.adjustmentAmount || draft.adjustmentCategory || draft.adjustmentReference) lines.push(`adjustment | ${draft.adjustmentAmount} | ${draft.adjustmentCategory} | | ${draft.adjustmentReference}`)
 return lines.filter(Boolean).join('\n')
}

function settlementRecoveryDraft(draft: ProviderSettlementDraft): ProviderSettlementDraft {
 return { ...draft, lines: combinedSettlementLines(draft), feeAmount:'', feeCategory:'', feeClassification:'', feeReference:'', adjustmentAmount:'', adjustmentCategory:'', adjustmentReference:'' }
}

function ProviderSettlementForm({ workspaceId, currency, csrf, operationKey, locale, categories, pending, account, returnHref, onSaved }: { workspaceId: number; currency: string; csrf: string; operationKey: string; locale: string; categories: {id:string;name:string;archived:boolean}[] | null; pending: ProviderCollections; account: {id:string;name:string;currency:string;archived:boolean}; returnHref: string; onSaved: () => void }) {
 const t = (en:string,es:string) => locale==='es'?es:en
 const [collections, setCollections] = useState<ProviderCollection[]>(pending.collections)
 const [nextCursor, setNextCursor] = useState(pending.nextCursor)
 const [selected, setSelected] = useState<string[]>([])
 const [draft, setDraft] = useState<ProviderSettlementDraft>({ accountId: account.id, settledOn:'', reason:'', amount:'', currency, reference:'', feeAmount:'', feeCategory:'', feeClassification:'', feeReference:'', adjustmentAmount:'', adjustmentCategory:'', adjustmentReference:'', lines:'' })
 const [stage, setStage] = useState<'edit'|'review'|'unknown'>('edit')
 const [recovering, setRecovering] = useState(false)
  const [preview, setPreview] = useState<Extract<ProviderSettlementPreview, { kind: 'ok' }> | null>(null)
 const [submitted, setSubmitted] = useState<{ draft: ProviderSettlementDraft; selected: string[] } | null>(null)
 const [error, setError] = useState<string | null>(null)
 const [busy, setBusy] = useState(false)
 const errorRef = useRef<HTMLParagraphElement>(null)
 useEffect(() => { if (error) errorRef.current?.focus() }, [error])
 const eligible = collections.filter(c => c.currency===currency && c.settlementId===null && !c.reconciliationRequired && c.inTransitMinor!=='0')
 const selectedRows = collections.filter(c => selected.includes(c.id))
 const collectionText = (c: ProviderCollection) => `${t('In transit','En tránsito')}: ${c.inTransit ?? c.amount} · ${t('Original','Original')}: ${c.amount} · ${c.collectedOn} · ${c.provider} · ${c.providerReference} · ${t('Receivable','Cuenta por cobrar')} ${c.receivableId}`
 const selectedSummary = selectedRows.length ? <div className="space-y-2"><h3 className="text-lg font-semibold">{t('Selected collections','Cobros seleccionados')}</h3><ul className="list-disc space-y-2 pl-5">{selectedRows.map(c => <li key={c.id} className="break-words">{collectionText(c)}</li>)}</ul><p>{t('Bank account','Cuenta bancaria')}: {account.name}</p></div> : null
 async function loadMore() {
  if (busy || !nextCursor) return
  setError(null); setBusy(true)
  try {
   const outcome = await loadProviderCollectionsPage({ data: { workspaceId, after: nextCursor } })
   if (outcome.kind === 'ok') {
    if (!outcome.data.canSettle) { setError(t('You cannot settle these collections.','No tienes permiso para liquidar estos cobros.')); return }
    setCollections(current => {
     const known = new Set(current.map(c => c.id))
     return [...current, ...outcome.data.collections.filter(c => !known.has(c.id))]
    })
    setNextCursor(outcome.data.nextCursor)
    return
   }
   setError(t('Could not load the next collections.','No se pudieron cargar los siguientes cobros.'))
  } catch { setError(t('Could not load the next collections.','No se pudieron cargar los siguientes cobros.')) } finally { setBusy(false) }
 }
 async function review(event: FormEvent<HTMLFormElement>) {
  event.preventDefault()
  if (busy) return
  setError(null); setBusy(true)
  try {
   const outcome = await previewProviderSettlement({ data: { workspaceId, csrf, collectionIds: selected, draft } })
   if (outcome.kind === 'ok') { setPreview(outcome); setSubmitted({ draft, selected: [...selected] }); setStage('review'); setRecovering(false); return }
   setRecovering(true)
   setDraft(current => settlementRecoveryDraft(current))
   if (outcome.code === 'collections-changed') setError(t('The selected collections changed or are unavailable. Return and select them again.','Los cobros seleccionados cambiaron o no están disponibles. Vuelve a seleccionarlos.'))
   else if (outcome.code === 'lines') setError(t('Check each fee or adjustment line and its category, classification and reference.','Revisa la categoría, clasificación y referencia de cada línea de comisión o ajuste.'))
   else if (outcome.code === 'preview-load') setError(t('Could not calculate the settlement. Try again.','No se pudo calcular la liquidación. Inténtalo de nuevo.'))
   else if (outcome.code === 'preview-failed') setError(outcome.status === 422 ? t('The deposit must equal collections minus fees plus adjustments. Check the amounts and try again.','El depósito debe ser igual a los cobros menos las comisiones más los ajustes. Revisa los importes e inténtalo de nuevo.') : t('The settlement could not be reviewed. Check your selection and permissions.','No se pudo revisar la liquidación. Revisa la selección y tus permisos.'))
   else if (outcome.code === 'account-load') setError(t('Could not load the account.','No se pudo cargar la cuenta.'))
   else if (outcome.code === 'account-unavailable') setError(t('The bank account is unavailable.','La cuenta bancaria no está disponible.'))
   else if (outcome.code === 'account-mismatch') setError(t('Choose an active account in the same currency.','Elige una cuenta activa en la misma moneda.'))
   else if (outcome.code === 'load-collections-network') setError(t('Could not load current collections. Try again.','No se pudieron cargar los cobros actuales. Inténtalo de nuevo.'))
   else if (outcome.code === 'load-collections') setError(t('Could not load current collections.','No se pudieron cargar los cobros actuales.'))
   else setError(t('The settlement could not be reviewed. Check your selection and permissions.','No se pudo revisar la liquidación. Revisa la selección y tus permisos.'))
  } catch { setRecovering(true); setDraft(current => settlementRecoveryDraft(current)); setError(t('Could not load current collections. Try again.','No se pudieron cargar los cobros actuales. Inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy || !submitted || !preview) return
  setError(null); setBusy(true)
  try {
   const outcome = await submitProviderSettlement({ data: { workspaceId, csrf, collectionIds: submitted.selected, draft: submitted.draft, expectedRevision: preview.expectedRevision, operationKey } })
   if (outcome.ok) { onSaved(); return }
   if (outcome.uncertain) { setError(t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.')); setStage('unknown'); return }
   setStage('edit'); setRecovering(true); setDraft(settlementRecoveryDraft(submitted.draft)); setSelected(submitted.selected)
   if (outcome.code === 'lines') setError(t('Check each fee or adjustment line and its category, classification and reference.','Revisa la categoría, clasificación y referencia de cada línea de comisión o ajuste.'))
   else if (outcome.status === 409) setError(t('The account or collections changed, or the settlement date precedes a selected collection. Review the current details and dates.','La cuenta o los cobros cambiaron, o la fecha de liquidación precede un cobro seleccionado. Revisa los datos y las fechas actuales.'))
   else if (outcome.status === 422) setError(t('Check the details and dates. The settlement date cannot precede the selected collections or the account opening date, or be in the future. A past date requires a reason.','Revisa los datos y las fechas. La fecha de liquidación no puede preceder los cobros seleccionados ni la apertura de la cuenta, ni estar en el futuro. Una fecha pasada requiere un motivo.'))
   else setError(t('Check the details, source evidence and permissions.','Revisa los datos, la evidencia de origen y los permisos.'))
  } catch { setError(t('The result is unknown; the collection or settlement may have been saved.','Se desconoce el resultado; es posible que se haya guardado el cobro o la liquidación.')); setStage('unknown') } finally { setBusy(false) }
 }
 const setField = <K extends keyof ProviderSettlementDraft>(key: K, value: ProviderSettlementDraft[K]) => setDraft(current => ({ ...current, [key]: value }))
 const toggleSelected = (id: string, checked: boolean) => setSelected(current => checked ? (current.includes(id) ? current : [...current, id]) : current.filter(value => value !== id))
 if (stage === 'unknown') return <div className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
  <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>
  <p>{t('Do not submit this confirmation again. Return to the receivable and check the collection and settlement history available to you to reconcile the result.','No vuelvas a enviar esta confirmación. Vuelve a la cuenta por cobrar y consulta el historial de cobros y liquidaciones disponible para ti para conciliar el resultado.')}</p>
  <h3 className="font-semibold">{t('Submitted details','Datos enviados')}</h3>
  <dl>
   <dt>{t('Settlement date','Fecha de liquidación')}</dt><dd>{submitted?.draft.settledOn || '—'}</dd>
   <dt>{t('Evidenced bank deposit','Depósito bancario comprobado')}</dt><dd>{submitted?.draft.amount || '—'}</dd>
   <dt>{t('Currency','Moneda')}</dt><dd>{currency}</dd>
   <dt>{t('Bank reference','Referencia bancaria')}</dt><dd>{submitted?.draft.reference || '—'}</dd>
   <dt>{t('Reason for past date','Motivo de fecha pasada')}</dt><dd>{submitted?.draft.reason || '—'}</dd>
  </dl>
  {submittedSummary()}
  <a href={returnHref}>{t('Return to receivable history','Volver al historial de la cuenta por cobrar')}</a>
 </div>
 function submittedSummary() {
  const rows = collections.filter(c => submitted?.selected.includes(c.id))
  return rows.length ? <div><h3 className="font-semibold">{t('Selected collections','Cobros seleccionados')}</h3><ul>{rows.map(c => <li key={c.id}>{collectionText(c)}</li>)}</ul><p>{t('Bank account','Cuenta bancaria')}: {account.name}</p></div> : null
 }
 if (stage === 'review' && submitted && preview) return <div className="space-y-3">
  <h3 className="text-lg font-semibold">{t('Review bank settlement','Revisar liquidación bancaria')}</h3>
  <dl>
   <dt>{t('Settlement date','Fecha de liquidación')}</dt><dd>{submitted.draft.settledOn || '—'}</dd>
   <dt>{t('Fee and adjustment lines','Líneas de comisiones y ajustes')}</dt><dd className="whitespace-pre-wrap break-words">{combinedSettlementLines(submitted.draft) || '—'}</dd>
   <dt>{t('Amount','Importe')}</dt><dd>{submitted.draft.amount || '—'}</dd>
   <dt>{t('Currency','Moneda')}</dt><dd>{submitted.draft.currency}</dd>
   <dt>{t('Bank reference','Referencia bancaria')}</dt><dd>{submitted.draft.reference || '—'}</dd>
   <dt>{t('Reason for past date','Motivo de fecha pasada')}</dt><dd>{submitted.draft.reason || '—'}</dd>
   <dt>{t('Account','Cuenta')}</dt><dd>{preview.account.name}</dd>
   <dt>{t('Current balance','Saldo actual')}</dt><dd>{preview.account.balance}</dd>
  </dl>
  <h4 className="text-lg font-semibold">{t('Collections','Cobros')}</h4>
  <ul className="list-disc space-y-2 pl-5">{preview.rows.map(c => <li key={c.id} className="break-words">{collectionText(c)}</li>)}</ul>
  <h4 className="text-lg font-semibold">{t('Reconciled settlement','Liquidación conciliada')}</h4>
  <dl>
   <dt>{t('Gross collections','Cobros brutos')}</dt><dd>{preview.totals.gross}</dd>
   <dt>{t('Fees','Comisiones')}</dt><dd>{preview.totals.fee}</dd>
   <dt>{t('Adjustments','Ajustes')}</dt><dd>{preview.totals.adjustment}</dd>
   <dt>{t('Net bank deposit','Depósito bancario neto')}</dt><dd>{preview.totals.net}</dd>
  </dl>
  <p>{t('This records one bank movement for the selected collections.','Esto registra un movimiento bancario para los cobros seleccionados.')}</p>
  {error ? <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <div className="flex flex-wrap gap-2">
   <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void confirm()}>{t('Confirm','Confirmar')}</button>
   <a href={returnHref}>{t('Cancel','Cancelar')}</a>
  </div>
 </div>
 if (recovering && error) return <div className="space-y-3">
  <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>
  {selectedSummary}
  <input type="hidden" name="accountId" value={account.id} />
  <form className="space-y-3" noValidate onSubmit={(event) => void review(event)}>
   <div><label className="block space-y-1">{t('Settlement date','Fecha de liquidación')} <Input name="settledOn" type="date" value={draft.settledOn} onChange={event => setField('settledOn', event.target.value)} required /></label></div>
   <label className="block space-y-1">{t('Fee and adjustment lines','Líneas de comisiones y ajustes')} <textarea className={`min-h-24 w-full ${controlClass} ${focusRingClass}`} name="lines" value={draft.lines} onChange={event => setField('lines', event.target.value)} /></label>
   <div><label className="block space-y-1">{t('Evidenced bank deposit','Depósito bancario comprobado')} ({draft.currency}) <Input name="amount" inputMode="decimal" value={draft.amount} onChange={event => setField('amount', event.target.value)} required /></label></div>
   <div><label className="block space-y-1">{t('Currency','Moneda')} <Input name="currency" value={draft.currency} onChange={event => setField('currency', event.target.value)} required /></label></div>
   <div><label className="block space-y-1">{t('Bank reference','Referencia bancaria')} <Input name="reference" value={draft.reference} onChange={event => setField('reference', event.target.value)} required /></label></div>
   <div><label className="block space-y-1">{t('Reason for past date','Motivo de fecha pasada')} <Input name="reason" value={draft.reason} onChange={event => setField('reason', event.target.value)} /></label></div>
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Review again','Revisar de nuevo')}</button>
  </form>
  <a href={returnHref}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a>
 </div>
 return <form className="space-y-3" noValidate onSubmit={(event) => void review(event)}>
  {error ? <p id="provider-error" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <p>{t('Select collections in the same currency. Amounts in transit are net of recorded refunds. The evidenced deposit must equal funds in transit minus fees plus adjustments.','Selecciona cobros de la misma moneda. Los importes en tránsito descuentan los reembolsos registrados. El depósito comprobado debe ser igual a los fondos en tránsito menos comisiones más ajustes.')}</p>
  {selectedSummary}
  <input type="hidden" name="accountId" value={account.id} />
  {eligible.length===0?<p>{t('No eligible unsettled collections.','No hay cobros pendientes elegibles.')}</p>:<fieldset className="space-y-2"><legend>{t('Collections to settle','Cobros a liquidar')}</legend>{eligible.map(c=><div key={c.id}><label className="block space-y-1"><input className="size-4 accent-primary" type="checkbox" name="collectionIds" value={c.id} checked={selected.includes(c.id)} onChange={event => toggleSelected(c.id, event.target.checked)} /> {t('In transit','En tránsito')}: {c.inTransit ?? c.amount} · {t('Original','Original')}: {c.amount} · {c.collectedOn} · {c.provider} · {c.providerReference} · {c.clientName} · {c.providerAccount} · {c.providerEnvironment}</label><a href={`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/receivables/${encodeURIComponent(c.receivableId)}`}>{t('Receivable','Cuenta por cobrar')} {c.receivableId}</a></div>)}</fieldset>}
  <p>{t('Bank account','Cuenta bancaria')}: {account.name} ({account.currency})</p>
  <div><label className="block space-y-1">{t('Settlement date','Fecha de liquidación')} <Input name="settledOn" type="date" value={draft.settledOn} onChange={event => setField('settledOn', event.target.value)} required /></label></div>
  <div><label className="block space-y-1">{t('Reason for past date','Motivo de fecha pasada')} <Input name="reason" value={draft.reason} onChange={event => setField('reason', event.target.value)} /></label></div>
  <div><label className="block space-y-1">{t('Evidenced bank deposit','Depósito bancario comprobado')} ({currency}) <Input name="amount" inputMode="decimal" value={draft.amount} onChange={event => setField('amount', event.target.value)} required /></label></div>
  <fieldset className="space-y-2"><legend>{t('Fee (optional)','Comisión (opcional)')}</legend><div><label className="block space-y-1">{t('Fee amount','Importe de comisión')} <Input name="feeAmount" inputMode="decimal" value={draft.feeAmount} onChange={event => setField('feeAmount', event.target.value)} /></label></div><div><label className="block space-y-1">{t('Expense category','Categoría de gasto')} <select className={`min-h-10 w-full ${controlClass} ${focusRingClass}`} name="feeCategory" value={draft.feeCategory} onChange={event => setField('feeCategory', event.target.value)}><option value="">{t('Select category','Selecciona categoría')}</option>{categories?.filter(c=>!c.archived).map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label></div><div><label className="block space-y-1">{t('Classification','Clasificación')} <select className={`min-h-10 w-full ${controlClass} ${focusRingClass}`} name="feeClassification" value={draft.feeClassification} onChange={event => setField('feeClassification', event.target.value)}><option value="">{t('Select classification','Selecciona clasificación')}</option><option value="fixed">{t('Fixed','Fijo')}</option><option value="variable">{t('Variable','Variable')}</option></select></label></div><div><label className="block space-y-1">{t('Fee reference','Referencia de comisión')} <Input name="feeReference" value={draft.feeReference} onChange={event => setField('feeReference', event.target.value)} /></label></div>{!categories&&<p role="alert">{t('Expense categories are unavailable.','Las categorías de gastos no están disponibles.')}</p>}</fieldset>
  <fieldset className="space-y-2"><legend>{t('Adjustment (optional)','Ajuste (opcional)')}</legend><p>{t('Adjustments require an owner or administrator.','Los ajustes requieren un propietario o administrador.')}</p><div><label className="block space-y-1">{t('Signed amount','Importe con signo')} <Input name="adjustmentAmount" inputMode="decimal" value={draft.adjustmentAmount} onChange={event => setField('adjustmentAmount', event.target.value)} /></label></div><div><label className="block space-y-1">{t('Category description','Descripción de categoría')} <Input name="adjustmentCategory" value={draft.adjustmentCategory} onChange={event => setField('adjustmentCategory', event.target.value)} /></label></div><div><label className="block space-y-1">{t('Adjustment reference','Referencia del ajuste')} <Input name="adjustmentReference" value={draft.adjustmentReference} onChange={event => setField('adjustmentReference', event.target.value)} /></label></div></fieldset>
  <details><summary>{t('Additional fee or adjustment lines','Líneas adicionales de comisiones o ajustes')}</summary><label className="block space-y-1">{t('Additional lines','Líneas adicionales')} <textarea className={`min-h-24 w-full ${controlClass} ${focusRingClass}`} name="lines" value={draft.lines} onChange={event => setField('lines', event.target.value)} aria-describedby="settlement-lines-help" /></label><p id="settlement-lines-help">{t('One line per item: kind | amount | category or category ID | classification | reference. Fees use fixed or variable; leave classification empty for adjustments.','Un concepto por línea: tipo | importe | categoría o ID de categoría | clasificación | referencia. Las comisiones usan fixed o variable; deja vacía la clasificación para ajustes.')}</p>{categories&&<ul>{categories.filter(c=>!c.archived).map(c=><li key={c.id}>{c.name}: {c.id}</li>)}</ul>}</details>
  <div><label className="block space-y-1">{t('Bank reference','Referencia bancaria')} <Input name="reference" value={draft.reference} onChange={event => setField('reference', event.target.value)} required /></label></div>
  {nextCursor&&<button className={buttonVariants({ variant: 'secondary' })} type="button" onClick={() => void loadMore()} disabled={busy}>{t('More collections','Más cobros')}</button>}
  <button className={buttonVariants()} type="submit" disabled={busy || eligible.length===0}>{recovering ? t('Review again','Revisar de nuevo') : t('Review settlement','Revisar liquidación')}</button>
 </form>
}
