import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { workspaceAuditHistoryOptions, type WorkspaceAuditHistoryView } from '../../../../server/audit-history'
import type { AuditHistoryEvent } from '../../../../server/private-ui-types'

// TABLE-26 core-only: capped at 100 recent events, no search params for
// sort/page/filter exist, so no optional features (and no client row
// models beyond the core model) are registered.
const auditTableFeatures = tableFeatures({})
type AuditTableFeatures = typeof auditTableFeatures

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Data & activity',
    title: 'Audit history',
    description: 'Shows up to 100 recent workspace events. Payment method IDs are shown; other target IDs, metadata, request details, and source addresses are hidden.',
    time: 'Time',
    event: 'Event',
    actor: 'Actor',
    authMethod: 'Authentication',
    action: 'Action',
    outcome: 'Outcome',
    target: 'Target',
    unknownActor: 'Unknown actor',
    none: 'No audit events.',
    scrollHelp: 'Scroll horizontally, or focus the table and use the arrow keys.',
    outcomeSuccess: 'Success',
    outcomeFailure: 'Failed',
    categoryName: 'Expense category',
    categoryBefore: 'Previous category name',
    categoryAfter: 'New category name',
    signedOut: 'Sign in to view audit history.',
    denied: 'Audit history not available',
    deniedBody: 'Audit history is not available with your current permissions.',
    unavailable: 'Audit history not available',
    unavailableBody: 'This workspace is not available with your current permissions.',
    home: 'Home',
  },
  es: {
    eyebrow: 'Datos y actividad',
    title: 'Historial de auditoría',
    description: 'Muestra hasta 100 eventos recientes del espacio de trabajo. Se muestran los identificadores de métodos de pago; se ocultan otros identificadores de destino, los metadatos, los detalles de solicitud y las direcciones de origen.',
    time: 'Hora',
    event: 'Evento',
    actor: 'Actor',
    authMethod: 'Autenticación',
    action: 'Acción',
    outcome: 'Resultado',
    target: 'Destino',
    unknownActor: 'Actor desconocido',
    none: 'No hay eventos de auditoría.',
    scrollHelp: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
    outcomeSuccess: 'Correcto',
    outcomeFailure: 'Fallido',
    categoryName: 'Categoría de gasto',
    categoryBefore: 'Nombre anterior de la categoría',
    categoryAfter: 'Nuevo nombre de la categoría',
    signedOut: 'Inicia sesión para ver el historial de auditoría.',
    denied: 'Historial de auditoría no disponible',
    deniedBody: 'El historial de auditoría no está disponible con tus permisos actuales.',
    unavailable: 'Historial de auditoría no disponible',
    unavailableBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (catalog/transactions): outlet-local skeleton; the root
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/audit')({
  pendingComponent: RoutePending,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const, events: [] }
    // QUERY-17: audit history is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Loader input is { workspaceId } only — no validateSearch, filters,
    // or page — so workspaceId is the complete query identity.
    return context.queryClient.query(workspaceAuditHistoryOptions({ workspaceId }))
  },
  component: WorkspaceAuditHistoryPage,
})

const SPANISH_MONTHS = [
  'enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio',
  'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre',
]

// formatAuditTime mirrors the legacy Go DateTime formatting (UTC): English
// "Jan 2, 2006 3:04 PM", Spanish "2 de enero de 2006 15:04".
function formatAuditTime(value: string, locale: Locale): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  if (locale === 'es') {
    const hh = String(date.getUTCHours()).padStart(2, '0')
    const mm = String(date.getUTCMinutes()).padStart(2, '0')
    return `${date.getUTCDate()} de ${SPANISH_MONTHS[date.getUTCMonth()]} de ${date.getUTCFullYear()} ${hh}:${mm}`
  }
  return new Intl.DateTimeFormat('en', {
    month: 'short', day: 'numeric', year: 'numeric',
    hour: 'numeric', minute: '2-digit', hour12: true, timeZone: 'UTC',
  }).format(date)
}

function WorkspaceAuditHistoryPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10: useSuspenseQuery has no `enabled`, so the invalid-id case
  // (never prefetched by the loader) branches to the loader-provided
  // denied view here instead of querying. Valid ids render via the
  // suspense child below, whose options the loader already prefetched
  // through queryClient.query: on SSR the dehydrated cache entry is
  // present before hydration and on client navigation the loader awaits
  // the same entry before this component commits, so the suspense read
  // resolves synchronously in both paths (no hydration suspend, no
  // mismatch; select derives the identical view on server and client).
  // signed-out/denied/unavailable arrive as resolved values, not thrown
  // errors, so they keep their existing fallback renders below; only a
  // failed load throws, to the same error boundary as the loader await.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <AuditHistoryView data={loaderData} />
  }
  return <AuditHistorySuspense workspaceId={routeWorkspaceId} />
}

function AuditHistorySuspense({ workspaceId }: { workspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceAuditHistoryOptions({ workspaceId }))
  return <AuditHistoryView data={data} />
}

function AuditHistoryView({ data }: { data: WorkspaceAuditHistoryView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const events = data.events

  function actorLabel(event: AuditHistoryEvent): string {
    if (event.actorUserId > 0) return event.actorEmail !== '' ? event.actorEmail : String(event.actorUserId)
    return labels.unknownActor
  }

  function outcomeLabel(event: AuditHistoryEvent): string {
    if (event.outcome === 'success') return labels.outcomeSuccess
    if (event.outcome === 'failure') return labels.outcomeFailure
    return event.outcome
  }

  const auditColumns: ColumnDef<AuditTableFeatures, AuditHistoryEvent>[] = [
    {
      id: 'time',
      header: labels.time,
      accessorFn: (event) => event.createdAt,
      cell: ({ row }) => formatAuditTime(row.original.createdAt, locale),
    },
    {
      id: 'event',
      header: labels.event,
      accessorFn: (event) => event.eventType,
      cell: ({ row }) => <code>{row.original.eventType}</code>,
    },
    {
      id: 'actor',
      header: labels.actor,
      accessorFn: (event) => event.actorUserId,
      cell: ({ row }) =>
        row.original.actorUserId > 0 && row.original.actorEmail === ''
          ? <code>{actorLabel(row.original)}</code>
          : actorLabel(row.original),
    },
    {
      id: 'authMethod',
      header: labels.authMethod,
      accessorFn: (event) => event.authMethod,
      cell: ({ row }) => <code>{row.original.authMethod}</code>,
    },
    {
      id: 'action',
      header: labels.action,
      accessorFn: (event) => event.action,
      cell: ({ row }) => (
        <>
          <code>{row.original.action}</code>
          {row.original.categoryName !== '' ? <p>{labels.categoryName}: {row.original.categoryName}</p> : null}
          {row.original.categoryPreviousName !== '' && row.original.categoryNewName !== '' ? (
            <>
              <p>{labels.categoryBefore}: {row.original.categoryPreviousName}</p>
              <p>{labels.categoryAfter}: {row.original.categoryNewName}</p>
            </>
          ) : null}
        </>
      ),
    },
    {
      id: 'outcome',
      header: labels.outcome,
      accessorFn: (event) => event.outcome,
      cell: ({ row }) => outcomeLabel(row.original),
    },
    {
      id: 'target',
      header: labels.target,
      accessorFn: (event) => event.targetType,
      cell: ({ row }) => (
        <>
          <code>{row.original.targetType}</code>
          {row.original.targetLabel !== '' ? <code> {row.original.targetLabel}</code> : null}
        </>
      ),
    },
  ]

  const table = useTable({ features: auditTableFeatures, columns: auditColumns, data: events })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{data.status === 'denied' ? labels.deniedBody : labels.unavailableBody}</p>
      </main>
    )
  }

  return (
    <main>
      <p className="eyebrow">{labels.eyebrow}</p>
      <h1 className="text-2xl font-bold wrap-anywhere">{labels.title}</h1>
      <p className="settings-intro">{labels.description}</p>
      {events.length > 0 ? (
        <>
          <p id="audit-table-scroll-help">{labels.scrollHelp}</p>
          <div
            className="max-w-full overflow-x-auto"
            role="region"
            tabIndex={0}
            aria-label={labels.title}
            aria-describedby="audit-table-scroll-help"
          >
            <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
              <caption className="sr-only">{labels.title}</caption>
              <thead>
                <tr>
                  {table.getHeaderGroups()[0]?.headers.map((header) => (
                    <th key={header.id} scope="col">
                      <table.FlexRender header={header} />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row, index) => {
                  const event = row.original
                  return (
                    <tr key={`${event.createdAt}-${event.eventType}-${index}`}>
                      {row.getAllCells().map((cell) => (
                        <td
                          key={cell.id}
                          className={cell.column.id === 'time' ? undefined : 'max-w-64 whitespace-normal wrap-anywhere'}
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
