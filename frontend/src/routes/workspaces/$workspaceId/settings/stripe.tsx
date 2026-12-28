import { defineSettingsPage } from '../../../../settings/types'
import { useEffect, useRef, useState, type FormEvent, type RefObject } from 'react'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { buttonVariants } from '../../../../components/ui/button'
import { useLocale } from '../../../../lib/locale'
import { goToLogin, throwSignedOut } from '../../../../lib/auth-redirects'
import {
  loadStripeSettings,
  connectStripe,
  disconnectStripe,
  reconcileStripeReview,
  reviewStripeEvidence,
  submitStripeEvidence,
  loadStripeMatchPage,
  reviewStripeMatch,
  confirmStripeMatch,
  type StripeSettings,
  type StripeReceivablesPage,
  type StripeEvidenceDraft,
  type StripeMatchDraft,
  type StripeMatchReview,
} from '../../../../server/stripe'

export const settings = defineSettingsPage({ id: 'stripe', scope: 'finance', path: '/workspaces/$workspaceId/settings/stripe', label: { en: 'Stripe', es: 'Stripe' }, order: 401, icon: 'stripe', gate: { feature: 'finance', anyPermissions: ['finance_accounts:read', 'webhooks:manage'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/stripe')({
  validateSearch: z.object({ page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined), reviewId: z.coerce.number().int().positive().optional().catch(undefined), receivablePage: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ page: search.page ?? 1, reviewId: search.reviewId ?? 0, receivablePage: search.receivablePage ?? 1 }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadStripeSettings({ data: { workspaceId, ...deps } }).catch(() => ({ status: 'unavailable' as const }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/stripe?${new URLSearchParams({page: String(deps.page), ...(deps.reviewId ? {reviewId: String(deps.reviewId), receivablePage: String(deps.receivablePage)} : {})})}` })
    return result
  },
  component: StripeSettingsPage,
})

type Review = StripeSettings['reviews'][number]

function providerOutcome(objectType: string, status: string, es: boolean): string {
  if (objectType === 'dispute') return es ? 'Requiere revisión' : 'Needs review'
  if (objectType === 'payment_intent' && status === 'succeeded' || objectType === 'refund' && status === 'succeeded') return es ? 'Confirmado' : 'Confirmed'
  if (objectType === 'refund' && (status === 'pending' || status === 'requires_action')) return es ? 'Pendiente' : 'Pending'
  if (objectType === 'refund' && (status === 'failed' || status === 'canceled')) return es ? 'Fallido' : 'Failed'
  return es ? 'Resultado desconocido' : 'Outcome unknown'
}

function FormError({ message, errorRef }: { message: string | null; errorRef: RefObject<HTMLDivElement | null> }) {
  if (!message) return null
  return <div ref={errorRef} tabIndex={-1} role="alert" autoFocus className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none"><p>{message}</p></div>
}

function VerifyStripe({ href }: { href: string }) {
  const es = useLocale() === 'es'
  return <p role="alert">{es ? 'Resultado desconocido. Verifica el estado antes de repetir la operación.' : 'Outcome unknown. Verify the current state before repeating the operation.'} <a className="underline" href={href}>{es ? 'Revisar Stripe' : 'Review Stripe settings'}</a></p>
}

function ConnectionPanel({ connection, csrf, workspaceId }: { connection: StripeSettings['connection']; csrf: string; workspaceId: string }) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const router = useRouter()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const [environment, setEnvironment] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [webhookSecret, setWebhookSecret] = useState('')
  const [busy, setBusy] = useState(false)
  const [unknown, setUnknown] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [webhook, setWebhook] = useState<{ message: string; url: string; events: string[] } | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function submit(event: FormEvent<HTMLFormElement>, operation: 'connect' | 'disconnect') {
    event.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = operation === 'connect'
        ? await connectStripe({ data: { workspaceId: Number(workspaceId), csrf, environment, apiKey, webhookSecret, locale: es ? 'es' : 'en' } })
        : await disconnectStripe({ data: { workspaceId: Number(workspaceId), csrf, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401 || outcome.signedOut) { goToLogin(base); return }
      if (outcome.status >= 500) { setUnknown(true); return }
      if (outcome.ok) {
        if (operation === 'connect') {
          if (outcome.webhookURL && outcome.events) setWebhook({ message: outcome.message ?? '', url: outcome.webhookURL, events: outcome.events })
          setEnvironment(''); setApiKey(''); setWebhookSecret('')
        } else setWebhook(null)
        await router.invalidate()
        return
      }
      setError(outcome.message ?? t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'))
    } catch {
      setApiKey(''); setWebhookSecret(''); setUnknown(true)
    } finally { setBusy(false) }
  }

  if (unknown) return <VerifyStripe href={base} />
  return <section className="space-y-4" aria-labelledby="stripe-connection">
    <h2 id="stripe-connection" className="text-xl font-semibold">{t('Connection', 'Conexión')}</h2>
    <p>{connection.connected ? t('Connected', 'Conectada') : t('Not connected', 'No conectada')}</p>
    {connection.connected && <dl className="space-y-1"><div><dt className="font-medium">{t('Stripe account', 'Cuenta de Stripe')}</dt><dd className="break-all">{connection.accountId}</dd></div><div><dt className="font-medium">{t('Environment', 'Entorno')}</dt><dd>{connection.environment === 'live' ? t('Live', 'Producción') : connection.environment === 'test' ? t('Test', 'Prueba') : '—'}</dd></div></dl>}
    {webhook ? <section role="status" className="space-y-2 rounded-md border border-border p-4">
      <p>{webhook.message}</p>
      <p><strong>{t('Webhook URL', 'URL del webhook')}</strong></p>
      <p><code className="break-all">{webhook.url}</code></p>
      <p>{t('Configure this endpoint in Stripe with API version 2026-10-28.endive and these events:', 'Configura este endpoint en Stripe con la versión de API 2026-10-28.endive y estos eventos:')}</p>
      <ul>{webhook.events.map(event => <li key={event}><code>{event}</code></li>)}</ul>
    </section> : null}
    {connection.connected && <p>{t('Disconnecting removes the saved credentials and stops new events. Existing reviews remain.', 'Desconectar elimina las credenciales guardadas y detiene la recepción de eventos. Las revisiones anteriores se conservan.')}</p>}
    <FormError message={error} errorRef={errorRef} />
    {csrf && (connection.connected
      ? <form onSubmit={(event) => void submit(event, 'disconnect')} noValidate><button className={buttonVariants({ variant: 'outline' })} type="submit" disabled={busy}>{t('Disconnect Stripe', 'Desconectar Stripe')}</button></form>
      : <form method="post" className="max-w-xl space-y-4" onSubmit={(event) => void submit(event, 'connect')} noValidate>
        <div><label htmlFor="stripe-environment">{t('Environment', 'Entorno')}</label><select id="stripe-environment" name="environment" className="min-h-11 w-full rounded border bg-background px-3" required value={environment} onChange={(event) => setEnvironment(event.target.value)}><option value="">{t('Choose an environment', 'Elige un entorno')}</option><option value="test">{t('Test', 'Prueba')}</option><option value="live">{t('Live', 'Producción')}</option></select></div>
        <div><label htmlFor="stripe-api-key">{t('Stripe API key', 'Clave API de Stripe')}</label><Input id="stripe-api-key" name="apiKey" type="password" autoComplete="off" aria-describedby="stripe-api-key-help" required value={apiKey} onChange={(event) => setApiKey(event.target.value)} /><p id="stripe-api-key-help">{t('Use a restricted read-only Stripe key with account, event and refund read access. We cannot verify its permissions.', 'Usa una clave restringida de solo lectura de Stripe con acceso de lectura a cuentas, eventos y reembolsos. No podemos verificar sus permisos.')}</p></div>
        <div><label htmlFor="stripe-webhook-secret">{t('Webhook signing secret', 'Secreto de firma del webhook')}</label><Input id="stripe-webhook-secret" name="webhookSecret" type="password" autoComplete="off" required value={webhookSecret} onChange={(event) => setWebhookSecret(event.target.value)} /></div>
        <button className={buttonVariants()} type="submit" disabled={busy}>{t('Connect Stripe', 'Conectar Stripe')}</button>
      </form>)}
    {!csrf && <p>{t('Your session cannot submit changes. Sign in again.', 'Tu sesión no puede enviar cambios. Inicia sesión de nuevo.')}</p>}
  </section>
}

const evidenceLabels = (es: boolean) => [
  ['accountId', es ? 'ID de cuenta de Stripe' : 'Stripe account ID', es ? 'ID de cuenta de Stripe' : 'Stripe account ID'],
  ['environment', es ? 'Entorno' : 'Environment', es ? 'Entorno' : 'Environment'],
  ['objectType', es ? 'Tipo exacto del objeto' : 'Exact object type', es ? 'Tipo de objeto' : 'Object type'],
  ['objectId', es ? 'ID del objeto' : 'Object ID', es ? 'ID del objeto' : 'Object ID'],
  ['eventId', es ? 'ID del evento' : 'Event ID', es ? 'ID del evento' : 'Event ID'],
  ['paymentIntentId', es ? 'ID de intención de pago' : 'Payment intent ID', es ? 'ID de intención de pago' : 'Payment intent ID'],
  ['evidenceReference', es ? 'Referencia de evidencia' : 'Evidence reference', es ? 'Referencia de evidencia' : 'Evidence reference'],
  ['reason', es ? 'Motivo' : 'Reason', es ? 'Motivo' : 'Reason'],
] as const

const evidenceInitialIds: Record<keyof StripeEvidenceDraft, string> = {
  accountId: 'evidence-account', environment: 'evidence-environment', objectType: 'evidence-type', objectId: 'evidence-object',
  eventId: 'evidence-event', paymentIntentId: 'evidence-payment', evidenceReference: 'evidence-reference', reason: 'evidence-reason',
}

function EvidencePanel({ unresolved, csrf, operationKey, workspaceId, recordedMessage, onRecorded, onReload }: {
  unresolved: boolean; csrf: string; operationKey: string; workspaceId: string
  recordedMessage: string | null; onRecorded: (message: string) => void; onReload: () => Promise<void>
}) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const empty = { accountId: '', environment: '', objectType: '', objectId: '', eventId: '', paymentIntentId: '', evidenceReference: '', reason: '' }
  const [draft, setDraft] = useState<StripeEvidenceDraft>(empty)
  const [review, setReview] = useState(false)
  const [editingFromReview, setEditingFromReview] = useState(false)
  const [attested, setAttested] = useState(false)
  const [busy, setBusy] = useState(false)
  const [unknown, setUnknown] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  const labels = evidenceLabels(es)
  const update = <K extends keyof StripeEvidenceDraft>(key: K, value: string) => setDraft(current => ({ ...current, [key]: value }))

  async function submitReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await reviewStripeEvidence({ data: { workspaceId: Number(workspaceId), draft, operationKey, locale: es ? 'es' : 'en' } })
      if (outcome.ok) { setReview(true); setEditingFromReview(false); return }
      setError(outcome.message ?? t('Complete all evidence fields.', 'Completa todos los campos de evidencia.'))
    } catch { setError(t('The evidence could not be validated. Try again.', 'No se pudo validar la evidencia. Inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  async function confirm() {
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await submitStripeEvidence({ data: { workspaceId: Number(workspaceId), csrf, draft, operationKey, attested, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401 || outcome.signedOut) { goToLogin(base); return }
      if (outcome.status >= 500) { setUnknown(true); return }
      if (outcome.ok) {
        onRecorded(outcome.message ?? t('Evidence recorded. This does not record a financial settlement.', 'Evidencia registrada. Esto no registra una liquidación financiera.'))
        setDraft(empty); setReview(false); setEditingFromReview(false); setAttested(false)
        setError(null)
        await onReload()
        return
      }
      setError(outcome.message ?? t('The evidence could not be accepted.', 'No se pudo aceptar la evidencia.'))
    } catch { setUnknown(true) }
    finally { setBusy(false) }
  }

  if (unknown) return <VerifyStripe href={base} />
  if (!unresolved && !recordedMessage) return null
  return <div className="space-y-4">
    {recordedMessage ? <p role="status">{recordedMessage}</p> : null}
    {unresolved ? <>
      <p>{t('Some provider records could not be resolved.', 'No se pudieron resolver algunos registros del proveedor.')}</p>
      {csrf && (review
        ? <section className="max-w-xl space-y-4" aria-label={t('Review evidence', 'Revisar evidencia')}>
          <h3 className="font-semibold">{t('Provide evidence', 'Proporcionar evidencia')}</h3>
          <p>{t('Review the evidence before confirming. This does not record a financial settlement.', 'Revisa la evidencia antes de confirmar. Esto no registra una liquidación financiera.')}</p>
          <FormError message={error} errorRef={errorRef} />
          <dl>{labels.map(([field, initialLabel, editLabel]) => <div key={field}><dt>{editingFromReview ? editLabel : initialLabel}</dt><dd>{draft[field]}</dd></div>)}</dl>
          <label className="flex min-h-11 items-center gap-2"><input type="checkbox" name="attested" value="true" checked={attested} onChange={(event) => setAttested(event.target.checked)} /> {t('I attest that I independently verified this evidence.', 'Declaro que verifiqué esta evidencia de forma independiente.')}</label>
          <div className="flex flex-wrap gap-3">
            <button className={buttonVariants({ variant: 'outline' })} type="button" disabled={busy} onClick={() => void confirm()}>{t('Confirm evidence', 'Confirmar evidencia')}</button>
            <button className={buttonVariants({ variant: 'outline' })} type="button" disabled={busy} onClick={() => { setError(null); setReview(false); setEditingFromReview(true) }}>{t('Edit evidence', 'Editar evidencia')}</button>
          </div>
        </section>
        : <form className="max-w-xl space-y-4" autoComplete="off" noValidate onSubmit={(event) => void submitReview(event)}>
          <h3 className="font-semibold">{t('Provide evidence', 'Proporcionar evidencia')}</h3>
          <p>{t('Enter details obtained independently from Stripe. This does not record a financial settlement.', 'Introduce los datos obtenidos de forma independiente de Stripe. Esto no registra una liquidación financiera.')}</p>
          <input type="hidden" name="operationKey" value={operationKey} readOnly />
          <FormError message={error} errorRef={errorRef} />
          {labels.map(([field, initialLabel, editLabel]) => <div key={field}>
            <label htmlFor={editingFromReview ? `evidence-${field}` : evidenceInitialIds[field]}>{editingFromReview ? editLabel : initialLabel}</label>
            {field === 'environment'
              ? <select id={editingFromReview ? `evidence-${field}` : evidenceInitialIds[field]} name={field} className="min-h-11 w-full rounded border bg-background px-3" required value={draft[field]} onChange={(event) => update(field, event.target.value)}><option value="">{t('Choose an environment', 'Elige un entorno')}</option><option value="test">{t('Test', 'Prueba')}</option><option value="live">{t('Live', 'Producción')}</option></select>
              : field === 'reason'
                ? <Textarea id={editingFromReview ? `evidence-${field}` : evidenceInitialIds[field]} name={field} maxLength={1000} required value={draft[field]} onChange={(event) => update(field, event.target.value)} />
                : <Input id={editingFromReview ? `evidence-${field}` : evidenceInitialIds[field]} name={field} required value={draft[field]} onChange={(event) => update(field, event.target.value)} />}
          </div>)}
          <button className={buttonVariants({ variant: 'outline' })} type="submit" disabled={busy}>{t('Review evidence', 'Revisar evidencia')}</button>
        </form>)}
    </> : null}
  </div>
}

function ReviewItem({ review, canReconcile, csrf, workspaceId, matchHref }: { review: Review; canReconcile: boolean; csrf: string; workspaceId: string; matchHref?: string }) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const router = useRouter()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const [status, setStatus] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [unknown, setUnknown] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await reconcileStripeReview({ data: { workspaceId: Number(workspaceId), csrf, reviewId: String(review.id), status, note, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401 || outcome.signedOut) { goToLogin(base); return }
      if (outcome.status >= 500) { setUnknown(true); return }
      if (outcome.ok) { setStatus(''); setNote(''); await router.invalidate(); return }
      setError(outcome.message ?? t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'))
    } catch { setUnknown(true) }
    finally { setBusy(false) }
  }
  if (unknown) return <li><VerifyStripe href={base} /></li>
  return <li className="space-y-3 border-t pt-4">
    <h3 className="font-semibold break-all">{review.objectType}: {review.objectId}</h3>
    <p><strong>{t('Outcome', 'Resultado')}:</strong> {providerOutcome(review.objectType, review.providerStatus, es)}</p>
    <dl className="space-y-1"><div><dt className="font-medium">{t('Source account', 'Cuenta de origen')}</dt><dd className="break-all">{review.stripeAccountId || t('Unknown', 'Desconocida')} · {review.environment || t('Unknown', 'Desconocido')}</dd></div><div><dt className="font-medium">{t('Event date', 'Fecha del evento')}</dt><dd>{review.eventCreated || t('Unknown', 'Desconocida')}</dd></div><div><dt className="font-medium">{t('Amount in minor units', 'Importe en unidades menores')}</dt><dd>{review.amountMinor === null ? t('Unknown', 'Desconocido') : `${review.amountMinor} ${review.currency}`}</dd></div><div><dt className="font-medium">{t('Stripe status', 'Estado en Stripe')}</dt><dd>{review.providerStatus || t('Unknown', 'Desconocido')}</dd></div></dl>
    {review.alreadyLinked && <p>{review.reconciliationRequired ? t('This record is already linked and needs reconciliation. Review the linked receivable before taking further action; this is not a bank settlement.', 'Este registro ya está vinculado y requiere conciliación. Revisa la cuenta por cobrar vinculada antes de continuar; esto no es una liquidación bancaria.') : t('This record is already linked. Review the linked receivable; do not match it again.', 'Este registro ya está vinculado. Revisa la cuenta por cobrar vinculada; no lo vincules de nuevo.')}</p>}
    {review.linkedReceivableId && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables/${encodeURIComponent(review.linkedReceivableId)}`}>{t('View linked receivable', 'Ver cuenta por cobrar vinculada')}</a></p>}
    {matchHref ? <p><a href={matchHref}>{t('Match to a receivable', 'Vincular a una cuenta por cobrar')}</a></p> : null}
    {review.amountMinor === null && <p>{t('The received amount is unavailable; this record cannot be matched.', 'El importe recibido no está disponible; no se puede vincular este registro.')}</p>}
    {canReconcile && csrf && <form className="max-w-xl space-y-3" noValidate onSubmit={(event) => void submit(event)}>
      <FormError message={error} errorRef={errorRef} />
      <div><label htmlFor={`stripe-status-${review.id}`}>{t('Review status', 'Estado de revisión')}</label><select id={`stripe-status-${review.id}`} name="status" className="min-h-11 w-full rounded border bg-background px-3" required value={status} onChange={(event) => setStatus(event.target.value)}><option value="">{t('Choose a status', 'Elige un estado')}</option><option value="reviewed">{t('Reviewed', 'Revisado')}</option><option value="unmatched">{t('Unmatched', 'Sin coincidencia')}</option><option value="unknown">{t('Unknown', 'Desconocido')}</option></select></div>
      <div><label htmlFor={`stripe-note-${review.id}`}>{t('Review note', 'Nota de revisión')}</label><Textarea id={`stripe-note-${review.id}`} name="note" maxLength={1000} value={note} onChange={(event) => setNote(event.target.value)} /></div>
      <button className={buttonVariants({ variant: 'outline' })} type="submit" disabled={busy}>{t('Save review', 'Guardar revisión')}</button>
    </form>}
  </li>
}

function MatchPanel({ selected, initialReceivables, operationKey, csrf, page, workspaceId, onDone }: {
  selected: Review; initialReceivables: StripeReceivablesPage; operationKey: string; csrf: string; page: number; workspaceId: string
  onDone: () => Promise<void>
}) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const [receivables, setReceivables] = useState(initialReceivables)
  const [draft, setDraft] = useState<StripeMatchDraft>({ receivableId: '', amount: '', currency: selected.currency, collectedOn: '', reason: '', operationKey })
  const [mode, setMode] = useState<'edit' | 'review' | 'error'>('edit')
  const [review, setReview] = useState<StripeMatchReview | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [unknown, setUnknown] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const eligible = receivables.receivables.filter(item => item.currency.toUpperCase() === selected.currency.toUpperCase() && ['open', 'partial', 'due', 'overdue'].includes(item.status))
  const update = <K extends keyof StripeMatchDraft>(key: K, value: StripeMatchDraft[K]) => setDraft(current => ({ ...current, [key]: value }))

  async function loadPage(target: number) {
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await loadStripeMatchPage({ data: { workspaceId: Number(workspaceId), page, reviewId: String(selected.id), receivablePage: target, locale: es ? 'es' : 'en' } })
      if ('receivables' in outcome) { setReceivables(outcome.receivables); setMode('edit'); return }
      setError(outcome.message)
    } catch { setError(t('The review or receivables could not be loaded. Your draft is retained.', 'No se pudo cargar la revisión o las cuentas por cobrar. Se conserva el borrador.')) }
    finally { setBusy(false) }
  }
  async function submitReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await reviewStripeMatch({ data: { workspaceId: Number(workspaceId), page, reviewId: String(selected.id), receivablePage: receivables.page, draft, locale: es ? 'es' : 'en' } })
      if ('review' in outcome) { setReview(outcome.review); setMode('review'); return }
      setError(outcome.message); setMode('error')
    } catch { setError(t('The records could not be loaded. Try reviewing again.', 'No se pudieron cargar los registros. Intenta revisar de nuevo.')); setMode('error') }
    finally { setBusy(false) }
  }
  async function submitConfirm() {
    if (!review || busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await confirmStripeMatch({ data: { workspaceId: Number(workspaceId), csrf, reviewId: String(selected.id), draft, latestEventId: review.latestEventId, expectedOutstandingMinor: review.expectedOutstandingMinor, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401 || outcome.signedOut) { goToLogin(base); return }
      if (outcome.status >= 500) { setUnknown(true); return }
      if (outcome.ok) { await onDone(); return }
      setError(outcome.message ?? t('The match was not accepted. Check the details and permissions, then review again.', 'No se aceptó la coincidencia. Comprueba los datos y permisos y vuelve a revisar.'))
      if (!outcome.retryConfirm) setMode('error')
    } catch { setUnknown(true) }
    finally { setBusy(false) }
  }

  if (unknown) return <VerifyStripe href={`${base}?page=${page}&reviewId=${selected.id}#match-review`} />
  return <section id="match-review" aria-labelledby="match-title" className="space-y-4 border-t pt-6">
    <h2 id="match-title" className="text-xl font-semibold">{t('Match received payment', 'Vincular pago recibido')}</h2>
    <p className="break-all">{selected.objectType}: {selected.objectId} · {selected.amountMinor ?? t('Unknown', 'Desconocido')} {selected.currency}</p>
    {mode === 'error' ? <>
      <FormError message={error} errorRef={errorRef} />
      <p>{t('Your draft is retained. Use Back to review to edit it.', 'Se conserva tu borrador. Usa Volver a la revisión para editarlo.')}</p>
      <button className={buttonVariants({ variant: 'outline' })} type="button" onClick={() => { setError(null); setMode('edit') }}>{t('Back to review', 'Volver a la revisión')}</button>
    </> : mode === 'review' && review ? <>
      <h3 className="text-lg font-semibold">{t('Received Stripe record', 'Registro recibido de Stripe')}</h3>
      <p>{review.review.objectType}: {review.review.objectId}</p>
      <p>{t('Source account', 'Cuenta de origen')}: {review.review.stripeAccountId || '—'} · {review.review.environment || '—'}</p>
      <p>{t('Event date', 'Fecha del evento')}: {review.review.eventCreated || '—'}</p>
      <p>{t('Provider status', 'Estado del proveedor')}: {review.review.providerStatus}</p>
      <p>{t('Received amount in minor units', 'Importe recibido en unidades menores')}: {review.review.amountMinor} {review.review.currency}</p>
      <p>{t('Review note', 'Nota de revisión')}: {review.review.reviewNote || '—'}</p>
      <h3 className="text-lg font-semibold">{t('Receivable', 'Cuenta por cobrar')}</h3>
      <p>{t('Client', 'Cliente')}: {review.receivable.clientId}</p>
      <p>{t('Receivable amount', 'Importe por cobrar')}: {review.receivable.amount} {review.receivable.currency}</p>
      <p>{t('Due date', 'Vencimiento')}: {review.receivable.dueOn || '—'}</p>
      <h3 className="text-lg font-semibold">{t('Match details', 'Detalles de la coincidencia')}</h3>
      <p>{t('Amount', 'Importe')}: {review.draft.amount} {review.draft.currency}</p>
      <p>{t('Collection date', 'Fecha de cobro')}: {review.draft.collectedOn}</p>
      <p>{t('Reason', 'Motivo')}: {review.draft.reason}</p>
      <p>{review.message}</p>
      <p>{t('Outstanding now', 'Pendiente ahora')}: {review.outstanding} {review.outstandingCurrency}</p>
      <FormError message={error} errorRef={errorRef} />
      <div className="flex flex-wrap gap-3">
        <button className={buttonVariants()} type="button" disabled={busy} onClick={() => void submitConfirm()}>{t('Confirm match', 'Confirmar coincidencia')}</button>
        <button className={buttonVariants({ variant: 'outline' })} type="button" disabled={busy} onClick={() => { setError(null); setMode('edit') }}>{t('Back to review', 'Volver a la revisión')}</button>
      </div>
    </> : <>
      <FormError message={error} errorRef={errorRef} />
      <form className="max-w-xl space-y-4" noValidate onSubmit={(event) => void submitReview(event)}>
        <input type="hidden" name="operationKey" value={draft.operationKey} readOnly />
        <div><label htmlFor="match-receivable">{t('Receivable', 'Cuenta por cobrar')}</label><select id="match-receivable" name="receivableId" className="min-h-11 w-full rounded border bg-background px-3" required value={draft.receivableId} onChange={(event) => update('receivableId', event.target.value)}><option value="">{t('Choose a receivable', 'Elige una cuenta por cobrar')}</option>{draft.receivableId && !eligible.some(item => item.id === draft.receivableId) ? <option value={draft.receivableId}>{t('Selected receivable', 'Cuenta por cobrar seleccionada')}: {draft.receivableId}</option> : null}{eligible.map(item => <option key={item.id} value={item.id}>{t('Client', 'Cliente')} {item.clientId} · {item.amount} {item.currency} · {t('Due', 'Vencimiento')} {item.dueOn || '—'} · {item.status}</option>)}</select></div>
        <div><label htmlFor="match-amount">{t('Amount', 'Importe')} ({selected.currency})</label><Input id="match-amount" name="amount" inputMode="decimal" required value={draft.amount} onChange={(event) => update('amount', event.target.value)} /></div>
        <div><label htmlFor="match-date">{t('Collection date', 'Fecha de cobro')}</label><Input id="match-date" name="collectedOn" type="date" required value={draft.collectedOn} onChange={(event) => update('collectedOn', event.target.value)} /></div>
        <div><label htmlFor="match-reason">{t('Reason', 'Motivo')}</label><Textarea id="match-reason" name="reason" maxLength={1000} required value={draft.reason} onChange={(event) => update('reason', event.target.value)} /></div>
        {eligible.length === 0 && <p>{t('No eligible receivables on this page.', 'No hay cuentas por cobrar elegibles en esta página.')}</p>}
        <button className={buttonVariants()} type="submit" disabled={busy}>{t('Review match', 'Revisar coincidencia')}</button>
        <nav aria-label={t('Receivable pages', 'Páginas de cuentas por cobrar')} className="flex flex-wrap items-center gap-4">
          {receivables.page > 1 && <button type="button" disabled={busy} onClick={() => void loadPage(receivables.page - 1)}>{t('Previous', 'Anterior')}</button>}
          <span>{t('Page', 'Página')} {receivables.page}</span>
          {receivables.hasNext && receivables.page < 10000 && <button type="button" disabled={busy} onClick={() => void loadPage(receivables.page + 1)}>{t('Next', 'Siguiente')}</button>}
        </nav>
      </form>
    </>}
    <a href={`${base}?page=${page}#stripe-reviews`}>{t('Defer and return to the queue', 'Dejar para después y volver a la cola')}</a>
  </section>
}

function StripeSettingsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const router = useRouter()
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [evidenceRecorded, setEvidenceRecorded] = useState<string | null>(null)
  if (result.status === 'unavailable') return <div><h1>Stripe</h1><p role="alert">{t('Stripe settings could not be loaded.', 'No se pudo cargar la configuración de Stripe.')}</p><button className={buttonVariants()} onClick={() => void router.invalidate()}>{t('Try again', 'Volver a intentar')}</button></div>
  if (result.status !== 'ok' || (!result.data.canRead && !result.data.canManage)) return <div><h1>Stripe</h1><p>{t('Stripe settings are unavailable or you do not have permission to view them.', 'La configuración de Stripe no está disponible o no tienes permiso para verla.')}</p></div>
  const { connection, reviews, canManage, canRead, canReconcile } = result.data
  const csrf = result.csrf ?? ''
  const selected = reviews.find(review => review.id === search.reviewId)
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const selectionURL = (reviewId: number, receivablePage: number) => `${base}?${new URLSearchParams({page: String(result.data.page), reviewId: String(reviewId), receivablePage: String(receivablePage)})}#match-review`
  const finishMatch = async () => {
    await router.navigate({ to: '/workspaces/$workspaceId/settings/stripe', params: { workspaceId }, search: { page: result.data.page > 1 ? result.data.page : undefined }, replace: true })
    await router.invalidate()
  }
  return <div key={workspaceId} className="max-w-3xl space-y-8">
    <header><h1 className="text-2xl font-bold">Stripe</h1><p>{t('Connect Stripe and review received payment information. Matching records a provider collection, not a bank deposit.', 'Conecta Stripe y revisa la información de pagos recibida. Una coincidencia registra un cobro del proveedor, no un depósito bancario.')}</p></header>
    {canManage && <ConnectionPanel connection={connection} csrf={csrf} workspaceId={workspaceId} />}
    {canManage && canRead && connection.connected && <a className="underline" href="#stripe-reviews">{t('Go to review queue', 'Ir a la cola de revisión')}</a>}
    {canRead && <section className="space-y-4" aria-labelledby="stripe-reviews">
      <h2 id="stripe-reviews" className="text-xl font-semibold">{t('Review queue', 'Cola de revisión')}</h2>
      <p>{t('Confirmation by Stripe does not confirm a bank deposit.', 'La confirmación de Stripe no confirma un depósito bancario.')}</p>
      <EvidencePanel unresolved={result.data.unresolvedProviderRecords} csrf={csrf} operationKey={result.operationKey} workspaceId={workspaceId} recordedMessage={evidenceRecorded} onRecorded={setEvidenceRecorded} onReload={() => router.invalidate()} />
      {reviews.length === 0 ? <p>{t('No items to review.', 'No hay elementos para revisar.')}</p> : <ul className="space-y-6">{reviews.map(review => <ReviewItem
        key={review.id}
        review={review}
        canReconcile={canReconcile}
        csrf={csrf}
        workspaceId={workspaceId}
        matchHref={canReconcile && csrf && !review.alreadyLinked && review.amountMinor !== null && review.objectType === 'payment_intent' && review.providerStatus === 'succeeded' ? selectionURL(review.id, 1) : undefined}
      />)}</ul>}
      <nav aria-label={t('Review pages', 'Páginas de revisión')} className="flex flex-wrap items-center gap-4">
        {result.data.page > 1 && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe?page=${result.data.page - 1}`}>{t('Previous', 'Anterior')}</a>}
        <span>{t('Page', 'Página')} {result.data.page}</span>
        {result.data.hasNext && result.data.page < 10000 && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe?page=${result.data.page + 1}`}>{t('Next', 'Siguiente')}</a>}
      </nav>
    </section>}
    {selected && !selected.alreadyLinked && selected.amountMinor !== null && selected.objectType === 'payment_intent' && selected.providerStatus === 'succeeded' && canRead && canReconcile && csrf && (
      result.receivables
        ? <MatchPanel key={selected.id} selected={selected} initialReceivables={result.receivables} operationKey={result.operationKey} csrf={csrf} page={result.data.page} workspaceId={workspaceId} onDone={finishMatch} />
        : <section id="match-review" aria-labelledby="match-title" className="space-y-4 border-t pt-6">
          <h2 id="match-title" className="text-xl font-semibold">{t('Match received payment', 'Vincular pago recibido')}</h2>
          <p className="break-all">{selected.objectType}: {selected.objectId} · {selected.amountMinor ?? t('Unknown', 'Desconocido')} {selected.currency}</p>
          <p>{t('Receivables are unavailable or you do not have permission to view them.', 'Las cuentas por cobrar no están disponibles o no tienes permiso para verlas.')}</p>
          <a href={`${base}?page=${result.data.page}#stripe-reviews`}>{t('Defer and return to the queue', 'Dejar para después y volver a la cola')}</a>
        </section>
    )}
  </div>
}
