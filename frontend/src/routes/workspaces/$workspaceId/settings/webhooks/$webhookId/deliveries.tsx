import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { loadWebhookDeliveries } from '../../../../../../server/webhook-deliveries'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Access & integrations',
    back: 'Back to webhooks',
    history: 'Delivery history',
    scrollHelp: 'Scroll horizontally, or focus the table and use the arrow keys.',
    event: 'Event',
    status: 'Status',
    attempts: 'Attempts',
    httpStatus: 'HTTP status',
    created: 'Created',
    delivered: 'Delivered',
    error: 'Error category',
    none: 'No deliveries yet.',
    pending: 'Pending',
    deliveredStatus: 'Delivered',
    failed: 'Failed',
    'error-authorization-unavailable': 'Delivery authorization unavailable. Check the credential and its permissions.',
    'error-secret-unavailable': 'Signing secret unavailable. Check the server encryption configuration.',
    'error-request-invalid': 'The delivery request is invalid. Check the endpoint settings.',
    'error-network-error': 'Could not reach the endpoint. Check its address and network access.',
    'error-remote-status': 'The endpoint rejected delivery. Check the endpoint and its response.',
    'error-worker-exhausted': 'Delivery retries were exhausted. Check the endpoint and delivery settings.',
    'error-unknown': 'Delivery failed. Check the endpoint and delivery settings.',
    signedOut: 'Sign in to view delivery history.',
    denied: 'Workspace not available',
    deniedBody: 'Delivery history is not available with your current permissions.',
    notFound: 'Webhook not available',
    notFoundBody: 'This webhook was not found. It may have been deleted.',
    invalid: 'Webhook not available',
    invalidBody: 'This webhook selection is invalid.',
    home: 'Home',
  },
  es: {
    eyebrow: 'Acceso e integraciones',
    back: 'Volver a webhooks',
    history: 'Historial de entregas',
    scrollHelp: 'Desplázate horizontalmente o enfoca la tabla y usa las flechas.',
    event: 'Evento',
    status: 'Estado',
    attempts: 'Intentos',
    httpStatus: 'Estado HTTP',
    created: 'Creado',
    delivered: 'Entregado',
    error: 'Categoría del error',
    none: 'Aún no hay entregas.',
    pending: 'Pendiente',
    deliveredStatus: 'Entregado',
    failed: 'Fallido',
    'error-authorization-unavailable': 'Autorización de entrega no disponible. Comprueba la credencial y sus permisos.',
    'error-secret-unavailable': 'Secreto de firma no disponible. Comprueba la configuración de cifrado del servidor.',
    'error-request-invalid': 'La solicitud de entrega no es válida. Comprueba la configuración del endpoint.',
    'error-network-error': 'No se pudo conectar con el endpoint. Comprueba su dirección y el acceso de red.',
    'error-remote-status': 'El endpoint rechazó la entrega. Comprueba el endpoint y su respuesta.',
    'error-worker-exhausted': 'Se agotaron los reintentos de entrega. Comprueba el endpoint y la configuración de entrega.',
    'error-unknown': 'Falló la entrega. Comprueba el endpoint y la configuración de entrega.',
    signedOut: 'Inicia sesión para ver el historial de entregas.',
    denied: 'Espacio de trabajo no disponible',
    deniedBody: 'El historial de entregas no está disponible con tus permisos actuales.',
    notFound: 'Webhook no disponible',
    notFoundBody: 'Este webhook no se encontró. Es posible que se haya eliminado.',
    invalid: 'Webhook no disponible',
    invalidBody: 'Esta selección de webhook no es válida.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries')({
  loader: ({ params }: { params: { workspaceId: string; webhookId: string } }) =>
    loadWebhookDeliveries({
      data: { workspaceId: Number(params.workspaceId), webhookId: params.webhookId },
    }),
  component: WebhookDeliveriesPage,
})

function WebhookDeliveriesPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const params = Route.useParams()
  const backHref = `/workspaces/${params.workspaceId}/settings/webhooks`

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><a className="cursor-pointer underline" href="/">{labels.home}</a></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
        <p className="mt-2"><a className="cursor-pointer underline" href="/">{labels.home}</a></p>
      </main>
    )
  }
  if (data.status === 'not-found' || data.status === 'invalid') {
    const notFound = data.status === 'not-found'
    return (
      <main>
        <h1 className="text-2xl font-bold">{notFound ? labels.notFound : labels.invalid}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.invalidBody}</p>
        <p className="mt-2"><a className="cursor-pointer underline" href={backHref}>{labels.back}</a></p>
      </main>
    )
  }

  const { context } = data

  return (
    <main>
      <p className="eyebrow">{labels.eyebrow}</p>
      <p><a className="cursor-pointer underline" href={backHref}>{labels.back}</a></p>
      <h1 className="text-2xl font-bold wrap-anywhere">{context.webhookName}</h1>
      <h2 className="mt-4 text-xl font-bold">{labels.history}</h2>
      {context.deliveries.length > 0 ? (
        <>
          <p id="webhook-deliveries-scroll-help">{labels.scrollHelp}</p>
          <div
            className="max-w-full overflow-x-auto"
            role="region"
            tabIndex={0}
            aria-label={labels.history}
            aria-describedby="webhook-deliveries-scroll-help"
          >
            <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
              <caption className="sr-only">{labels.history}</caption>
              <thead>
                <tr>
                  <th scope="col">{labels.event}</th>
                  <th scope="col">{labels.status}</th>
                  <th scope="col" className="text-right tabular-nums">{labels.attempts}</th>
                  <th scope="col" className="text-right tabular-nums">{labels.httpStatus}</th>
                  <th scope="col">{labels.created}</th>
                  <th scope="col">{labels.delivered}</th>
                  <th scope="col">{labels.error}</th>
                </tr>
              </thead>
              <tbody>
                {context.deliveries.map((delivery) => (
                  <tr key={delivery.id}>
                    <td className="max-w-64 whitespace-normal wrap-anywhere"><code>{delivery.eventType}</code></td>
                    <td>{delivery.status === 'pending' ? labels.pending : delivery.status === 'delivered' ? labels.deliveredStatus : labels.failed}</td>
                    <td className="num">{delivery.attemptCount}</td>
                    <td className="num">{delivery.lastStatusCode ?? '—'}</td>
                    <td>{new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(delivery.createdAt))}</td>
                    <td>{delivery.deliveredAt ? new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(delivery.deliveredAt)) : '—'}</td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere">
                      {delivery.lastErrorKey ? labels[`error-${delivery.lastErrorKey}`] : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <p className="empty-state">{labels.none}</p>
      )}
    </main>
  )
}
