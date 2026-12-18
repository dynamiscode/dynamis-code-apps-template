import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { buttonVariants } from '../../../../components/ui/button'
import { useLocale } from '../../../../lib/locale'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { handleStripeForm, loadStripeSettings } from '../../../../server/stripe'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/stripe')({
  validateSearch: z.object({ page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ page: search.page ?? 1 }),
  server: { handlers: { POST: ({ request, params }) => handleStripeForm(request, params.workspaceId) } },
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadStripeSettings({ data: { workspaceId, page: deps.page } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/stripe?page=${deps.page}` })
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
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  if (result.status !== 'ok' || (!result.data.canRead && !result.data.canManage)) return <div><h1>Stripe</h1><p>{t('Stripe settings are unavailable or you do not have permission to view them.', 'La configuración de Stripe no está disponible o no tienes permiso para verla.')}</p></div>
  const { connection, reviews, canManage, canRead, canReconcile } = result.data
  const csrf = result.csrf
  return <div className="max-w-3xl space-y-8">
    <header><h1 className="text-2xl font-bold">Stripe</h1><p>{t('Connect Stripe and review received payment information. Reviews do not create financial movements.', 'Conecta Stripe y revisa la información de pagos recibida. Las revisiones no crean movimientos financieros.')}</p></header>
    {canManage && <section className="space-y-4" aria-labelledby="stripe-connection">
      <h2 id="stripe-connection" className="text-xl font-semibold">{t('Connection', 'Conexión')}</h2>
      <p>{connection.connected ? t('Connected', 'Conectada') : t('Not connected', 'No conectada')}</p>
      {connection.connected && <dl className="space-y-1"><div><dt className="font-medium">{t('Stripe account', 'Cuenta de Stripe')}</dt><dd className="break-all">{connection.accountId}</dd></div><div><dt className="font-medium">{t('Environment', 'Entorno')}</dt><dd>{connection.environment}</dd></div></dl>}
      {canManage && csrf && (connection.connected
        ? <form method="post"><input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/><button className={buttonVariants({ variant: 'outline' })} type="submit" name="action" value="disconnect">{t('Disconnect Stripe', 'Desconectar Stripe')}</button></form>
        : <form method="post" className="max-w-xl space-y-4"><input type="hidden" name="csrf" value={csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="page" value={result.data.page}/>
          <div><label htmlFor="stripe-environment">{t('Environment', 'Entorno')}</label><select id="stripe-environment" name="environment" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{t('Choose an environment', 'Elige un entorno')}</option><option value="test">{t('Test', 'Prueba')}</option><option value="live">{t('Live', 'Producción')}</option></select></div>
          <div><label htmlFor="stripe-api-key">{t('Stripe API key', 'Clave API de Stripe')}</label><Input id="stripe-api-key" name="apiKey" type="password" autoComplete="off" aria-describedby="stripe-api-key-help" required /><p id="stripe-api-key-help">{t('Use a restricted read-only Stripe key with only account and refund read access. We cannot verify its permissions.', 'Usa una clave restringida de solo lectura de Stripe con acceso de lectura únicamente a cuentas y reembolsos. No podemos verificar sus permisos.')}</p></div>
          <div><label htmlFor="stripe-webhook-secret">{t('Webhook signing secret', 'Secreto de firma del webhook')}</label><Input id="stripe-webhook-secret" name="webhookSecret" type="password" autoComplete="off" required /></div>
          <button className={buttonVariants()} type="submit" name="action" value="connect">{t('Connect Stripe', 'Conectar Stripe')}</button>
        </form>)}
      {!csrf && <p>{t('Your session cannot submit changes. Sign in again.', 'Tu sesión no puede enviar cambios. Inicia sesión de nuevo.')}</p>}
    </section>}
    {canRead && <section className="space-y-4" aria-labelledby="stripe-reviews"><h2 id="stripe-reviews" className="text-xl font-semibold">{t('Review queue', 'Cola de revisión')}</h2><p>{t('Confirmation by Stripe does not confirm a bank deposit.', 'La confirmación de Stripe no confirma un depósito bancario.')}</p>
      {reviews.length === 0 ? <p>{t('No items to review.', 'No hay elementos para revisar.')}</p> : <ul className="space-y-6">{reviews.map(review => <li key={review.id} className="space-y-3 border-t pt-4">
        <h3 className="font-semibold break-all">{review.objectType}: {review.objectId}</h3>
        <p><strong>{t('Outcome', 'Resultado')}:</strong> {providerOutcome(review.objectType, review.providerStatus, es)}</p>
        <dl className="space-y-1"><div><dt className="font-medium">{t('Amount in minor units', 'Importe en unidades menores')}</dt><dd>{review.amountMinor === null ? t('Unknown', 'Desconocido') : `${review.amountMinor} ${review.currency}`}</dd></div><div><dt className="font-medium">{t('Stripe status', 'Estado en Stripe')}</dt><dd>{review.providerStatus || t('Unknown', 'Desconocido')}</dd></div><div><dt className="font-medium">{t('Review status', 'Estado de revisión')}</dt><dd>{review.reconciliationStatus || t('Unknown', 'Desconocido')}</dd></div></dl>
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
  </div>
}
