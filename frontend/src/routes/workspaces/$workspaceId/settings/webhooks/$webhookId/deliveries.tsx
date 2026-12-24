import { defineSettingsPage } from '../../../../../../settings/types'
import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { RoutePending, TableRouteError } from '../../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../../lib/route-id'
import { DeniedScreen } from '../../../../../../lib/status-screen'
import { createLabels, withCommonLabels, useLocale, useLabels, formatDateTimeMedium } from '../../../../../../lib/locale'
import { formatNumber } from '../../../../../../lib/format'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { webhookDeliveriesOptions, type WebhookDeliveriesView } from '../../../../../../server/webhook-deliveries'
import type { WebhookDeliveriesContext } from '../../../../../../server/private-ui-types'
import { headingPageClass, pageStackClass, stickyTableHeadClass, textLinkClass } from '../../../../../../lib/table-classes'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../../server/list-views'
import { useEffect, useState } from 'react'
const rootApi = getRouteApi('__root__')

type WebhookDelivery = WebhookDeliveriesContext['deliveries'][number]

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data already carries the full
// capped delivery list.
const deliveriesTableFeatures = tableFeatures({})
type DeliveriesTableFeatures = typeof deliveriesTableFeatures


const LABELS = withCommonLabels({
    eyebrow: 'Access & integrations',
    back: 'Back to webhooks',
    history: 'Delivery history',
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
    noResponse: 'No response',
    notDelivered: 'Not delivered',
    noError: 'No error',
    'error-authorization-unavailable': 'Delivery authorization unavailable. Check the credential and its permissions.',
    'error-secret-unavailable': 'Signing secret unavailable. Check the server encryption configuration.',
    'error-request-invalid': 'The delivery request is invalid. Check the endpoint settings.',
    'error-network-error': 'Could not reach the endpoint. Check its address and network access.',
    'error-remote-status': 'The endpoint rejected delivery. Check the endpoint and its response.',
    'error-worker-exhausted': 'Delivery retries were exhausted. Check the endpoint and delivery settings.',
    'error-unknown': 'Delivery failed. Check the endpoint and delivery settings.',
    signedOut: 'Sign in to view delivery history.',
    deniedBody: 'Delivery history is not available with your current permissions.',
    notFound: 'Webhook not available',
    notFoundBody: 'This webhook was not found. It may have been deleted.',
    invalid: 'Webhook not available',
    invalidBody: 'This webhook selection is invalid.',
}, {
    eyebrow: 'Acceso e integraciones',
    back: 'Volver a webhooks',
    history: 'Historial de entregas',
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
    noResponse: 'Sin respuesta',
    notDelivered: 'No entregado',
    noError: 'Sin error',
    'error-authorization-unavailable': 'Autorización de entrega no disponible. Comprueba la credencial y sus permisos.',
    'error-secret-unavailable': 'Secreto de firma no disponible. Comprueba la configuración de cifrado del servidor.',
    'error-request-invalid': 'La solicitud de entrega no es válida. Comprueba la configuración del endpoint.',
    'error-network-error': 'No se pudo conectar con el endpoint. Comprueba su dirección y el acceso de red.',
    'error-remote-status': 'El endpoint rechazó la entrega. Comprueba el endpoint y su respuesta.',
    'error-worker-exhausted': 'Se agotaron los reintentos de entrega. Comprueba el endpoint y la configuración de entrega.',
    'error-unknown': 'Falló la entrega. Comprueba el endpoint y la configuración de entrega.',
    signedOut: 'Inicia sesión para ver el historial de entregas.',
    deniedBody: 'El historial de entregas no está disponible con tus permisos actuales.',
    notFound: 'Webhook no disponible',
    notFoundBody: 'Este webhook no se encontró. Es posible que se haya eliminado.',
    invalid: 'Webhook no disponible',
    invalidBody: 'Esta selección de webhook no es válida.',
  })



export const settings = defineSettingsPage({ id: 'webhookDeliveries', scope: 'integrations', path: '/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries', label: { en: 'Delivery history', es: 'Historial de entregas' }, order: 902, hidden: true, gate: { anyPermissions: ['webhooks:read', 'webhooks:create', 'webhooks:delete', 'webhooks:rotate'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries')({
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null || params.webhookId.length === 0) {
      return { status: 'invalid' as const, columns: null }
    }
    // QUERY-17: deliveries are critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Loader input is { workspaceId, webhookId } only — no
    // validateSearch, filters, or page — so that pair is the complete
    // query identity. QUERY-10: this await is the mandatory prefetch
    // for the component's useSuspenseQuery.
    const [result, columnsResult] = await Promise.all([
      context.queryClient.query(webhookDeliveriesOptions({
        workspaceId,
        webhookId: params.webhookId,
      })),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'settings.webhook_deliveries' } }),
    ])
    if (result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    return { ...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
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
  return <WebhookDeliveriesContent workspaceId={workspaceId} webhookId={params.webhookId} workspaceIdParam={params.workspaceId} initialColumns={loaderData.columns} />
}

function WebhookDeliveriesStatusView({ data, workspaceIdParam }: { data: WebhookDeliveriesView; workspaceIdParam: string }) {
  const labels = useLabels(LABELS)
  const backLink = (
    <p className="mt-2"><Link className={textLinkClass} to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: workspaceIdParam }}>{labels.back}</Link></p>
  )
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        {backLink}
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.denied} body={labels.deniedBody} alert={false}>
        {backLink}
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </DeniedScreen>
    )
  }
  if (data.status === 'not-found' || data.status === 'invalid') {
    const notFound = data.status === 'not-found'
    return (
      <main>
        <h1 className={headingPageClass}>{notFound ? labels.notFound : labels.invalid}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.invalidBody}</p>
        <p className="mt-2"><Link className={textLinkClass} to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: workspaceIdParam }}>{labels.back}</Link></p>
      </main>
    )
  }
  return null
}

function WebhookDeliveriesContent({ workspaceId, webhookId, workspaceIdParam, initialColumns }: { workspaceId: number; webhookId: string; workspaceIdParam: string; initialColumns: ListColumnsState | null }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied/
  // not-found/invalid arrive as resolved values, not throws, so their
  // branches below render unchanged. TABLE core consumes `data` unchanged.
  const { data } = useSuspenseQuery(webhookDeliveriesOptions({ workspaceId, webhookId }))
  const params = { workspaceId: workspaceIdParam, webhookId }
  const locale = useLocale()
  const labels = LABELS[locale]
  const csrf = rootApi.useLoaderData().csrf
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [workspaceId, webhookId, initialColumns])

  const deliveries = data.status === 'ok' ? data.context.deliveries : []

  const deliveryColumnsByKey: Record<string, ColumnDef<DeliveriesTableFeatures, WebhookDelivery>> = {
    event: {
      id: 'event',
      header: labels.event,
      accessorFn: (delivery) => delivery.eventType,
      cell: ({ row }) => <code>{row.original.eventType}</code>,
    },
    status: {
      id: 'status',
      header: labels.status,
      accessorFn: (delivery) => delivery.status,
      cell: ({ row }) => row.original.status === 'pending' ? labels.pending : row.original.status === 'delivered' ? labels.deliveredStatus : labels.failed,
    },
    attempts: {
      id: 'attempts',
      header: labels.attempts,
      accessorFn: (delivery) => delivery.attemptCount,
      cell: ({ row }) => formatNumber(row.original.attemptCount, locale),
    },
    httpStatus: {
      id: 'httpStatus',
      header: labels.httpStatus,
      accessorFn: (delivery) => delivery.lastStatusCode,
      cell: ({ row }) => row.original.lastStatusCode ?? labels.noResponse,
    },
    created: {
      id: 'created',
      header: labels.created,
      accessorFn: (delivery) => delivery.createdAt,
      cell: ({ row }) => formatDateTimeMedium(locale, row.original.createdAt),
    },
    delivered: {
      id: 'delivered',
      header: labels.delivered,
      accessorFn: (delivery) => delivery.deliveredAt,
      cell: ({ row }) => row.original.deliveredAt ? formatDateTimeMedium(locale, row.original.deliveredAt) : labels.notDelivered,
    },
    error: {
      id: 'error',
      header: labels.error,
      accessorFn: (delivery) => delivery.lastErrorKey,
      cell: ({ row }) => row.original.lastErrorKey ? labels[`error-${row.original.lastErrorKey}`] : labels.noError,
    },
  }
  const deliveryColumnOptions = [
    { key: 'event', label: labels.event },
    { key: 'status', label: labels.status },
    { key: 'attempts', label: labels.attempts },
    { key: 'httpStatus', label: labels.httpStatus },
    { key: 'created', label: labels.created },
    { key: 'delivered', label: labels.delivered },
    { key: 'error', label: labels.error },
  ]
  const deliveryColumns = visibleColumnPrefs(deliveryColumnOptions, columns, columns?.fixed ?? ['event'])
    .map((option) => deliveryColumnsByKey[option.key])
    .filter((column): column is ColumnDef<DeliveriesTableFeatures, WebhookDelivery> => Boolean(column))

  const table = useTable({ features: deliveriesTableFeatures, columns: deliveryColumns, data: deliveries })

  const contentBackLink = (
    <p className="mt-2"><Link className={textLinkClass} to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
  )
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        {contentBackLink}
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.denied} body={labels.deniedBody} alert={false}>
        {contentBackLink}
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </DeniedScreen>
    )
  }
  if (data.status === 'not-found' || data.status === 'invalid') {
    const notFound = data.status === 'not-found'
    return (
      <main>
        <h1 className={headingPageClass}>{notFound ? labels.notFound : labels.invalid}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.invalidBody}</p>
        <p className="mt-2"><Link className={textLinkClass} to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
      </main>
    )
  }

  const { context } = data

  return (
    <main className={pageStackClass}>
      <section className="relative overflow-hidden rounded-2xl bg-hero-bg p-6 text-hero-text sm:p-8">
        <div aria-hidden className="absolute -right-20 -top-24 size-80 rounded-full bg-hero-glow" />
        <div className="relative flex flex-col gap-2">
          <p><Link className="text-sm font-medium text-hero-accent underline underline-offset-2" to="/workspaces/$workspaceId/settings/webhooks" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
          <p className="text-xs font-semibold tracking-wide text-hero-accent uppercase">{labels.eyebrow}</p>
          <h1 className={`${headingPageClass} wrap-anywhere`}>{context.webhookName}</h1>
        </div>
      </section>
      <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xl font-bold">{labels.history}</h2>
      </div>
      {context.deliveries.length > 0 ? (
        <>
          {columns ? <div className="flex flex-wrap items-center gap-2">
            <ServerColumnSelector
              workspaceId={workspaceId}
              listKey="settings.webhook_deliveries"
              csrf={csrf}
              columns={columns}
              options={deliveryColumnOptions}
              fixedKeys={['event']}
              locale={locale}
              panelId="webhook-deliveries-columns"
              onColumnsChange={setColumns}
            />
          </div> : null}
          <div
            className="max-w-full overflow-x-auto"
            role="region"
            tabIndex={0}
            aria-label={labels.history}
          >
            <table className={`w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass}`}>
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
      </section>
    </main>
  )
}
