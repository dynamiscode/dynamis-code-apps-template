import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { buttonVariants } from '../../../../components/ui/button'
import { useLocale } from '../../../../lib/locale'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { handleStripeForm, loadStripeSettings } from '../../../../server/stripe'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/stripe')({
  validateSearch: z.object({ page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined), reviewId: z.coerce.number().int().positive().optional().catch(undefined), receivablePage: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ page: search.page ?? 1, reviewId: search.reviewId ?? 0, receivablePage: search.receivablePage ?? 1 }),
  server: { handlers: { POST: ({ request, params }) => handleStripeForm(request, params.workspaceId) } },
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadStripeSettings({ data: { workspaceId, ...deps } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/stripe?${new URLSearchParams({page: String(deps.page), ...(deps.reviewId ? {reviewId: String(deps.reviewId), receivablePage: String(deps.receivablePage)} : {})})}` })
    return result
  },
  component: StripeSettingsPage,
})

function providerOutcome(objectType: string, status: string, es: boolean): string {
  if (objectType === 'dispute') return es ? 'Requiere revisión' : 'Needs review'
  if (objectType === 'payment_intent' && status === 'succeeded' || objectType === 'refund' && status === 'succeeded') return es ? 'Confirmado' : 'Confirmed'
  if (objectType === 'refund' && (status === 'pending' || status === 'requires_action')) return es ? 'Pendiente' : 'Pending'
  if (objectType === 'refund' && (status === 'failed' || status === 'canceled')) return es ? 'Fallido' : 'Failed'
  return es ? 'Resultado desconocido' : 'Outcome unknown'
}

function StripeSettingsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  if (result.status !== 'ok' || (!result.data.canRead && !result.data.canManage)) return <div><h1>Stripe</h1><p>{t('Stripe settings are unavailable or you do not have permission to view them.', 'La configuración de Stripe no está disponible o no tienes permiso para verla.')}</p></div>
  const { connection, reviews, canManage, canRead, canReconcile } = result.data
  const csrf = result.csrf
  const selected = reviews.find(review => review.id === search.reviewId)
  const eligibleReceivables = result.receivables?.receivables.filter(item => item.currency.toUpperCase() === selected?.currency.toUpperCase() && ['open', 'partial', 'due', 'overdue'].includes(item.status)) ?? []
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe`
  const selectionURL = (reviewId: number, receivablePage: number) => `${base}?${new URLSearchParams({page: String(result.data.page), reviewId: String(reviewId), receivablePage: String(receivablePage)})}#match-review`
  return <div className="max-w-3xl space-y-8">
    <header><h1 className="text-2xl font-bold">Stripe</h1><p>{t('Connect Stripe and review received payment information. Matching records a provider collection, not a bank deposit.', 'Conecta Stripe y revisa la información de pagos recibida. Una coincidencia registra un cobro del proveedor, no un depósito bancario.')}</p></header>
    {canManage && <section className="space-y-4" aria-labelledby="stripe-connection">
      <h2 id="stripe-connection" className="text-xl font-semibold">{t('Connection', 'Conexión')}</h2>
      <p>{connection.connected ? t('Connected', 'Conectada') : t('Not connected', 'No conectada')}</p>
      {connection.connected && <dl className="space-y-1"><div><dt className="font-medium">{t('Stripe account', 'Cuenta de Stripe')}</dt><dd className="break-all">{connection.accountId}</dd></div><div><dt className="font-medium">{t('Environment', 'Entorno')}</dt><dd>{connection.environment}</dd></div></dl>}
      {canManage && csrf && (connection.connected
        ? <form method="post"><input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/><button className={buttonVariants({ variant: 'outline' })} type="submit" name="action" value="disconnect">{t('Disconnect Stripe', 'Desconectar Stripe')}</button></form>
        : <form method="post" className="max-w-xl space-y-4"><input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/>
          <div><label htmlFor="stripe-environment">{t('Environment', 'Entorno')}</label><select id="stripe-environment" name="environment" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{t('Choose an environment', 'Elige un entorno')}</option><option value="test">{t('Test', 'Prueba')}</option><option value="live">{t('Live', 'Producción')}</option></select></div>
          <div><label htmlFor="stripe-api-key">{t('Stripe API key', 'Clave API de Stripe')}</label><Input id="stripe-api-key" name="apiKey" type="password" autoComplete="off" aria-describedby="stripe-api-key-help" required /><p id="stripe-api-key-help">{t('Use a restricted read-only Stripe key with account, event and refund read access. We cannot verify its permissions.', 'Usa una clave restringida de solo lectura de Stripe con acceso de lectura a cuentas, eventos y reembolsos. No podemos verificar sus permisos.')}</p></div>
          <div><label htmlFor="stripe-webhook-secret">{t('Webhook signing secret', 'Secreto de firma del webhook')}</label><Input id="stripe-webhook-secret" name="webhookSecret" type="password" autoComplete="off" required /></div>
          <button className={buttonVariants()} type="submit" name="action" value="connect">{t('Connect Stripe', 'Conectar Stripe')}</button>
        </form>)}
      {!csrf && <p>{t('Your session cannot submit changes. Sign in again.', 'Tu sesión no puede enviar cambios. Inicia sesión de nuevo.')}</p>}
    </section>}
    {canRead && <section className="space-y-4" aria-labelledby="stripe-reviews"><h2 id="stripe-reviews" className="text-xl font-semibold">{t('Review queue', 'Cola de revisión')}</h2><p>{t('Confirmation by Stripe does not confirm a bank deposit.', 'La confirmación de Stripe no confirma un depósito bancario.')}</p>
      {result.data.unresolvedProviderRecords && <div className="space-y-4">
        <p>{t('Some provider records could not be resolved.', 'No se pudieron resolver algunos registros del proveedor.')}</p>
        {csrf && <form method="post" className="max-w-xl space-y-4" autoComplete="off">
          <h3 className="font-semibold">{t('Provide evidence', 'Proporcionar evidencia')}</h3>
          <p>{t('Enter details obtained independently from Stripe. This does not record a financial settlement.', 'Introduce los datos obtenidos de forma independiente de Stripe. Esto no registra una liquidación financiera.')}</p>
          <input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/><input type="hidden" name="operationKey" value={result.operationKey}/>
          <div><label htmlFor="evidence-account">{t('Stripe account ID', 'ID de cuenta de Stripe')}</label><Input id="evidence-account" name="accountId" required /></div>
          <div><label htmlFor="evidence-environment">{t('Environment', 'Entorno')}</label><select id="evidence-environment" name="environment" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{t('Choose an environment', 'Elige un entorno')}</option><option value="test">{t('Test', 'Prueba')}</option><option value="live">{t('Live', 'Producción')}</option></select></div>
          <div><label htmlFor="evidence-type">{t('Exact object type', 'Tipo exacto del objeto')}</label><Input id="evidence-type" name="objectType" required /></div>
          <div><label htmlFor="evidence-object">{t('Object ID', 'ID del objeto')}</label><Input id="evidence-object" name="objectId" required /></div>
          <div><label htmlFor="evidence-event">{t('Event ID', 'ID del evento')}</label><Input id="evidence-event" name="eventId" required /></div>
          <div><label htmlFor="evidence-payment">{t('Payment intent ID', 'ID de intención de pago')}</label><Input id="evidence-payment" name="paymentIntentId" required /></div>
          <div><label htmlFor="evidence-reference">{t('Evidence reference', 'Referencia de evidencia')}</label><Input id="evidence-reference" name="evidenceReference" required /></div>
          <div><label htmlFor="evidence-reason">{t('Reason', 'Motivo')}</label><Textarea id="evidence-reason" name="reason" maxLength={1000} required /></div>
          <button className={buttonVariants({ variant: 'outline' })} type="submit" name="action" value="review-evidence">{t('Review evidence', 'Revisar evidencia')}</button>
        </form>}
      </div>}
      {reviews.length === 0 ? <p>{t('No items to review.', 'No hay elementos para revisar.')}</p> : <ul className="space-y-6">{reviews.map(review => <li key={review.id} className="space-y-3 border-t pt-4">
        <h3 className="font-semibold break-all">{review.objectType}: {review.objectId}</h3>
        <p><strong>{t('Outcome', 'Resultado')}:</strong> {providerOutcome(review.objectType, review.providerStatus, es)}</p>
        <dl className="space-y-1"><div><dt className="font-medium">{t('Source account', 'Cuenta de origen')}</dt><dd className="break-all">{review.stripeAccountId || t('Unknown', 'Desconocida')} · {review.environment || t('Unknown', 'Desconocido')}</dd></div><div><dt className="font-medium">{t('Event date', 'Fecha del evento')}</dt><dd>{review.eventCreated || t('Unknown', 'Desconocida')}</dd></div><div><dt className="font-medium">{t('Amount in minor units', 'Importe en unidades menores')}</dt><dd>{review.amountMinor === null ? t('Unknown', 'Desconocido') : `${review.amountMinor} ${review.currency}`}</dd></div><div><dt className="font-medium">{t('Stripe status', 'Estado en Stripe')}</dt><dd>{review.providerStatus || t('Unknown', 'Desconocido')}</dd></div><div><dt className="font-medium">{t('Review status', 'Estado de revisión')}</dt><dd>{review.reconciliationStatus || t('Unknown', 'Desconocido')}</dd></div><div><dt className="font-medium">{t('Review note', 'Nota de revisión')}</dt><dd className="whitespace-pre-wrap break-words">{review.reviewNote || '—'}</dd></div></dl>
        {review.alreadyLinked && <p>{review.reconciliationRequired ? t('This record is already linked and needs reconciliation. Review the linked receivable before taking further action; this is not a bank settlement.', 'Este registro ya está vinculado y requiere conciliación. Revisa la cuenta por cobrar vinculada antes de continuar; esto no es una liquidación bancaria.') : t('This record is already linked. Review the linked receivable; do not match it again.', 'Este registro ya está vinculado. Revisa la cuenta por cobrar vinculada; no lo vincules de nuevo.')}</p>}
        {review.linkedReceivableId && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables/${encodeURIComponent(review.linkedReceivableId)}`}>{t('View linked receivable', 'Ver cuenta por cobrar vinculada')}</a></p>}
        {canReconcile && csrf && !review.alreadyLinked && review.amountMinor !== null && review.objectType === 'payment_intent' && review.providerStatus === 'succeeded' && <a href={selectionURL(review.id, 1)}>{t('Match to a receivable', 'Vincular a una cuenta por cobrar')}</a>}
        {review.amountMinor === null && <p>{t('The received amount is unavailable; this record cannot be matched.', 'El importe recibido no está disponible; no se puede vincular este registro.')}</p>}
        {canReconcile && csrf && <form method="post" className="max-w-xl space-y-3"><input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/><input type="hidden" name="reviewId" value={review.id}/>
          <div><label htmlFor={`stripe-status-${review.id}`}>{t('Review status', 'Estado de revisión')}</label><select id={`stripe-status-${review.id}`} name="status" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{t('Choose a status', 'Elige un estado')}</option><option value="reviewed">{t('Reviewed', 'Revisado')}</option><option value="unmatched">{t('Unmatched', 'Sin coincidencia')}</option><option value="unknown">{t('Unknown', 'Desconocido')}</option></select></div>
          <div><label htmlFor={`stripe-note-${review.id}`}>{t('Review note', 'Nota de revisión')}</label><Textarea id={`stripe-note-${review.id}`} name="note" maxLength={1000} /></div>
          <button className={buttonVariants({ variant: 'outline' })} type="submit" name="action" value="reconcile">{t('Save review', 'Guardar revisión')}</button>
        </form>}
      </li>)}</ul>}
      <nav aria-label={t('Review pages', 'Páginas de revisión')} className="flex flex-wrap items-center gap-4">
        {result.data.page > 1 && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe?page=${result.data.page - 1}`}>{t('Previous', 'Anterior')}</a>}
        <span>{t('Page', 'Página')} {result.data.page}</span>
        {result.data.hasNext && result.data.page < 10000 && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/stripe?page=${result.data.page + 1}`}>{t('Next', 'Siguiente')}</a>}
      </nav>
    </section>}
    {selected && !selected.alreadyLinked && selected.amountMinor !== null && selected.objectType === 'payment_intent' && selected.providerStatus === 'succeeded' && canRead && canReconcile && csrf && <section id="match-review" aria-labelledby="match-title" className="space-y-4 border-t pt-6">
      <h2 id="match-title" className="text-xl font-semibold">{t('Match received payment', 'Vincular pago recibido')}</h2>
      <p className="break-all">{selected.objectType}: {selected.objectId} · {selected.amountMinor ?? t('Unknown', 'Desconocido')} {selected.currency}</p>
      {!result.receivables ? <p>{t('Receivables are unavailable or you do not have permission to view them.', 'Las cuentas por cobrar no están disponibles o no tienes permiso para verlas.')}</p> : <form method="post" action={base} className="max-w-xl space-y-4">
        {eligibleReceivables.length === 0 && <p>{t('No eligible receivables on this page.', 'No hay cuentas por cobrar elegibles en esta página.')}</p>}
        <input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/><input type="hidden" name="receivablePage" value={result.receivables.page}/><input type="hidden" name="reviewId" value={selected.id}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="currency" value={selected.currency}/>
        <div><label htmlFor="match-receivable">{t('Receivable', 'Cuenta por cobrar')}</label><select id="match-receivable" name="receivableId" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{t('Choose a receivable', 'Elige una cuenta por cobrar')}</option>{eligibleReceivables.map(item => <option key={item.id} value={item.id}>{t('Client', 'Cliente')} {item.clientId} · {item.amount} {item.currency} · {t('Due', 'Vencimiento')} {item.dueOn || '—'} · {item.status}</option>)}</select></div>
        <div><label htmlFor="match-amount">{t('Amount', 'Importe')} ({selected.currency})</label><Input id="match-amount" name="amount" inputMode="decimal" required /></div>
        <div><label htmlFor="match-date">{t('Collection date', 'Fecha de cobro')}</label><Input id="match-date" name="collectedOn" type="date" required /></div>
        <div><label htmlFor="match-reason">{t('Reason', 'Motivo')}</label><Textarea id="match-reason" name="reason" maxLength={1000} required /></div>
        <button className={buttonVariants()} type="submit" name="action" value="review-match">{t('Review match', 'Revisar coincidencia')}</button>
        <nav aria-label={t('Receivable pages', 'Páginas de cuentas por cobrar')} className="flex flex-wrap gap-4">
          {result.receivables.page > 1 && <button type="submit" name="action" value="previous-match" formNoValidate>{t('Previous', 'Anterior')}</button>}
          <span>{t('Page', 'Página')} {result.receivables.page}</span>
          {result.receivables.hasNext && result.receivables.page < 10000 && <button type="submit" name="action" value="next-match" formNoValidate>{t('Next', 'Siguiente')}</button>}
        </nav>
      </form>}
      <a href={`${base}?page=${result.data.page}#stripe-reviews`}>{t('Defer and return to the queue', 'Dejar para después y volver a la cola')}</a>
    </section>}
  </div>
}
