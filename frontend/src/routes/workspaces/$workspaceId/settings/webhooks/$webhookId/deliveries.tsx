import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { webhookDeliveriesOptions, type WebhookDeliveriesView } from '../../../../../../server/webhook-deliveries'
import type { WebhookDeliveriesContext } from '../../../../../../server/private-ui-types'

type WebhookDelivery = WebhookDeliveriesContext['deliveries'][number]

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data already carries the full
// capped delivery list.
const deliveriesTableFeatures = tableFeatures({})
type DeliveriesTableFeatures = typeof deliveriesTableFeatures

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

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries')({
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || params.webhookId.length === 0) {
      return { status: 'invalid' as const }
    }
    // QUERY-17: deliveries are critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Loader input is { workspaceId, webhookId } only — no
    // validateSearch, filters, or page — so that pair is the complete
    // query identity. QUERY-10: this await is the mandatory prefetch
    // for the component's useSuspenseQuery.
    return context.queryClient.query(webhookDeliveriesOptions({
      workspaceId,
      webhookId: params.webhookId,
    }))
  },
  pendingComponent: RoutePending,
  component: WebhookDeliveriesPage,
})

function WebhookDeliveriesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid view here instead of querying. Valid ids
  // render via WebhookDeliveriesContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || params.webhookId.length === 0) {
    return <WebhookDeliveriesStatusView data={loaderData} workspaceIdParam={params.workspaceId} />
  }
  return <WebhookDeliveriesContent workspaceId={workspaceId} webhookId={params.webhookId} workspaceIdParam={params.workspaceId} />
}

function WebhookDeliveriesStatusView({ data, workspaceIdParam }: { data: WebhookDeliveriesView; workspaceIdParam: string }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'not-found' || data.status === 'invalid') {
    const notFound = data.status === 'not-found'
    return (
      <main>
        <h1 className="text-2xl font-bold">{notFound ? labels.notFound : labels.invalid}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.invalidBody}</p>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: workspaceIdParam }}>{labels.back}</Link></p>
      </main>
    )
  }
  return null
}

function WebhookDeliveriesContent({ workspaceId, webhookId, workspaceIdParam }: { workspaceId: number; webhookId: string; workspaceIdParam: string }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied/
  // not-found/invalid arrive as resolved values, not throws, so their
  // branches below render unchanged. TABLE core consumes `data` unchanged.
  const { data } = useSuspenseQuery(webhookDeliveriesOptions({ workspaceId, webhookId }))
  const params = { workspaceId: workspaceIdParam, webhookId }
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const deliveries = data.status === 'ok' ? data.context.deliveries : []

  const deliveryColumns: ColumnDef<DeliveriesTableFeatures, WebhookDelivery>[] = [
    {
      id: 'event',
      header: labels.event,
      accessorFn: (delivery) => delivery.eventType,
      cell: ({ row }) => <code>{row.original.eventType}</code>,
    },
    {
      id: 'status',
      header: labels.status,
      accessorFn: (delivery) => delivery.status,
      cell: ({ row }) => row.original.status === 'pending' ? labels.pending : row.original.status === 'delivered' ? labels.deliveredStatus : labels.failed,
    },
    {
      id: 'attempts',
      header: labels.attempts,
      accessorFn: (delivery) => delivery.attemptCount,
      cell: ({ row }) => row.original.attemptCount,
    },
    {
      id: 'httpStatus',
      header: labels.httpStatus,
      accessorFn: (delivery) => delivery.lastStatusCode,
      cell: ({ row }) => row.original.lastStatusCode ?? '—',
    },
    {
      id: 'created',
      header: labels.created,
      accessorFn: (delivery) => delivery.createdAt,
      cell: ({ row }) => new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(row.original.createdAt)),
    },
    {
      id: 'delivered',
      header: labels.delivered,
      accessorFn: (delivery) => delivery.deliveredAt,
      cell: ({ row }) => row.original.deliveredAt ? new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(row.original.deliveredAt)) : '—',
    },
    {
      id: 'error',
      header: labels.error,
      accessorFn: (delivery) => delivery.lastErrorKey,
      cell: ({ row }) => row.original.lastErrorKey ? labels[`error-${row.original.lastErrorKey}`] : '—',
    },
  ]

  const table = useTable({ features: deliveriesTableFeatures, columns: deliveryColumns, data: deliveries })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'not-found' || data.status === 'invalid') {
    const notFound = data.status === 'not-found'
    return (
      <main>
        <h1 className="text-2xl font-bold">{notFound ? labels.notFound : labels.invalid}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.invalidBody}</p>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
      </main>
    )
  }

  const { context } = data

  return (
    <main>
      <p className="eyebrow">{labels.eyebrow}</p>
      <p><Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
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
                  {table.getHeaderGroups()[0]?.headers.map((header) => (
                    <th
                      key={header.id}
                      scope="col"
                      className={header.column.id === 'attempts' || header.column.id === 'httpStatus' ? 'text-right tabular-nums' : undefined}
                    >
                      <table.FlexRender header={header} />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row) => {
                  const delivery = row.original
                  return (
                    <tr key={delivery.id}>
                      {row.getAllCells().map((cell) => (
                        <td
                          key={cell.id}
                          className={
                            cell.column.id === 'event' || cell.column.id === 'error'
                              ? 'max-w-64 whitespace-normal wrap-anywhere'
                              : cell.column.id === 'attempts' || cell.column.id === 'httpStatus'
                                ? 'num'
                                : undefined
                          }
                        >
                          <table.FlexRender cell={cell} />
                        </td>
                      ))}
                    </tr>
                  )
                })}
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
