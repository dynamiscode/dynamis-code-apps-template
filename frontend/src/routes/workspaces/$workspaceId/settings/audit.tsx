import { EventCell, EventName, eventTableClass } from '../../../../components/EventCell'
import { defineSettingsPage } from '../../../../settings/types'
import { createFileRoute, Link, getRouteApi } from '@tanstack/react-router'
import { RoutePending, TableRouteError } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { DeniedScreen } from '../../../../lib/status-screen'
import { createLabels, withCommonLabels, useLocale, type Locale } from '../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { workspaceAuditHistoryOptions, type WorkspaceAuditHistoryView } from '../../../../server/audit-history'
import type { AuditHistoryEvent } from '../../../../server/private-ui-types'
import { PageHeader } from '../../../../components/PageHeader'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import {
  auditApprovalDecisionLabel,
  auditModeLabel,
  auditOperation,
  auditOutcomeLabel,
  isAIAuditEvent,
} from '../../../../lib/audit-history'
import { headingPageClass, pageStackClass, textLinkClass, stickyTableHeadClass, tableDensityCellsClass, tableDensityClass, useTableDensity } from '../../../../lib/table-classes'
import { useEffect, useState } from 'react'
const rootApi = getRouteApi('__root__')

// TABLE-26 core-only: capped at 100 recent events, no search params for
// sort/page/filter exist, so no optional features (and no client row
// models beyond the core model) are registered.
const auditTableFeatures = tableFeatures({})
type AuditTableFeatures = typeof auditTableFeatures


const LABELS = withCommonLabels({
    eyebrow: 'Data & activity',
    title: 'Audit history',
    description: 'Shows up to 100 recent workspace events, including AI actions and approval outcomes. Payment method IDs are shown; conversation text, sensitive arguments, other target IDs, metadata, request details, and source addresses are hidden.',
    time: 'Time (UTC)',
    event: 'Event',
    actor: 'Actor',
    authMethod: 'Authentication',
    action: 'Action',
    outcome: 'Outcome',
    target: 'Target',
    unknownActor: 'Unknown actor',
    none: 'No audit events.',
    aiAction: 'AI action',
    approvalDecision: 'Approval decision',
    actionMode: 'Mode',
    exceptionUsed: 'Exception used',
    outcomeSuccess: 'Successful',
    outcomeFailure: 'Failed',
    outcomeDenied: 'Denied',
    eventsShown: 'Showing {count} recent audit events.',
    categoryName: 'Expense category',
    categoryBefore: 'Previous category name',
    categoryAfter: 'New category name',
    signedOut: 'Sign in to view audit history.',
    denied: 'Audit history not available',
    deniedBody: 'Audit history is not available with your current permissions.',
    unavailable: 'Audit history not available',
    unavailableBody: 'This workspace is not available with your current permissions.',
}, {
    eyebrow: 'Datos y actividad',
    title: 'Historial de auditoría',
    description: 'Muestra hasta 100 eventos recientes del espacio de trabajo, incluidas las acciones de IA y las decisiones de aprobación. Se muestran los identificadores de métodos de pago; se ocultan el texto de las conversaciones, los argumentos sensibles, otros identificadores de destino, los metadatos, los detalles de solicitud y las direcciones de origen.',
    time: 'Hora (UTC)',
    event: 'Evento',
    actor: 'Actor',
    authMethod: 'Autenticación',
    action: 'Acción',
    outcome: 'Resultado',
    target: 'Destino',
    unknownActor: 'Actor desconocido',
    none: 'No hay eventos de auditoría.',
    aiAction: 'Acción de IA',
    approvalDecision: 'Decisión de aprobación',
    actionMode: 'Modo',
    exceptionUsed: 'Excepción utilizada',
    outcomeSuccess: 'Correcto',
    outcomeFailure: 'Fallido',
    outcomeDenied: 'Denegado',
    eventsShown: 'Se muestran {count} eventos recientes de auditoría.',
    categoryName: 'Categoría de gasto',
    categoryBefore: 'Nombre anterior de la categoría',
    categoryAfter: 'Nuevo nombre de la categoría',
    signedOut: 'Inicia sesión para ver el historial de auditoría.',
    denied: 'Historial de auditoría no disponible',
    deniedBody: 'El historial de auditoría no está disponible con tus permisos actuales.',
    unavailable: 'Historial de auditoría no disponible',
    unavailableBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
  })



export const settings = defineSettingsPage({ id: 'audit', scope: 'data', path: '/workspaces/$workspaceId/settings/audit', label: { en: 'Audit history', es: 'Historial de auditoría' }, order: 1003, icon: 'audit', gate: { anyPermissions: ['audit:read'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/audit')({
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { data: { status: 'denied' as const, events: [] }, columns: null }
    // QUERY-17: audit history is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Loader input is { workspaceId } only — no validateSearch, filters,
    // or page — so workspaceId is the complete query identity.
    const [data, columnsResult] = await Promise.all([
      context.queryClient.query(workspaceAuditHistoryOptions({ workspaceId })),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'settings.audit' } }),
    ])
    if (data.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    return { data, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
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
    return <AuditHistoryView data={loaderData.data} workspaceId={0} columns={null} />
  }
  return <AuditHistorySuspense workspaceId={routeWorkspaceId} columns={loaderData.columns} />
}

function AuditHistorySuspense({ workspaceId, columns }: { workspaceId: number; columns: ListColumnsState | null }) {
  const { data } = useSuspenseQuery(workspaceAuditHistoryOptions({ workspaceId }))
  return <AuditHistoryView data={data} workspaceId={workspaceId} columns={columns} />
}

function AuditHistoryView({ data, workspaceId, columns: initialColumns }: { data: WorkspaceAuditHistoryView; workspaceId: number; columns: ListColumnsState | null }) {
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()
  const events = data.events
  const csrf = rootApi.useLoaderData().csrf
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [initialColumns])

  function actorLabel(event: AuditHistoryEvent): string {
    if (event.actorUserId > 0) return event.actorEmail !== '' ? event.actorEmail : String(event.actorUserId)
    return labels.unknownActor
  }

  const auditColumnsByKey: Record<string, ColumnDef<AuditTableFeatures, AuditHistoryEvent>> = {
    time: {
      id: 'time',
      header: labels.time,
      accessorFn: (event) => event.createdAt,
      cell: ({ row }) => formatAuditTime(row.original.createdAt, locale),
    },
    event: {
      id: 'event',
      header: labels.event,
      accessorFn: (event) => event.eventType,
      cell: ({ row }) => <EventName code={row.original.eventType} locale={locale} visibleAction={auditColumns.some(column => column.id === 'action') ? auditOperation(row.original) : undefined} />,
    },
    actor: {
      id: 'actor',
      header: labels.actor,
      accessorFn: (event) => event.actorUserId,
      cell: ({ row }) =>
        row.original.actorUserId > 0 && row.original.actorEmail === ''
          ? <code>{actorLabel(row.original)}</code>
          : actorLabel(row.original),
    },
    authMethod: {
      id: 'authMethod',
      header: labels.authMethod,
      accessorFn: (event) => event.authMethod,
      cell: ({ row }) => <code>{row.original.authMethod}</code>,
    },
    action: {
      id: 'action',
      header: labels.action,
      accessorFn: (event) => event.action,
      cell: ({ row }) => {
        const event = row.original
        const ai = isAIAuditEvent(event)
        const decision = ai ? auditApprovalDecisionLabel(event.approvalDecision, locale) : ''
        const mode = ai ? auditModeLabel(event.actionMode, locale) : ''
        return (
          <>
            {ai ? <p className="font-medium">{labels.aiAction}</p> : null}
            <code>{auditOperation(event)}</code>
            {decision !== '' ? <p>{labels.approvalDecision}: {decision}</p> : null}
            {mode !== '' ? <p>{labels.actionMode}: {mode}</p> : null}
            {ai && event.exceptionUsed ? <p>{labels.exceptionUsed}</p> : null}
            {event.categoryName !== '' ? <p>{labels.categoryName}: {event.categoryName}</p> : null}
            {event.categoryPreviousName !== '' && event.categoryNewName !== '' ? (
              <>
                <p>{labels.categoryBefore}: {event.categoryPreviousName}</p>
                <p>{labels.categoryAfter}: {event.categoryNewName}</p>
              </>
            ) : null}
          </>
        )
      },
    },
    outcome: {
      id: 'outcome',
      header: labels.outcome,
      accessorFn: (event) => event.outcome,
      cell: ({ row }) => auditOutcomeLabel(row.original.outcome, locale),
    },
    target: {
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
  }
  const auditColumnOptions = [
    { key: 'time', label: labels.time },
    { key: 'event', label: labels.event },
    { key: 'actor', label: labels.actor },
    { key: 'authMethod', label: labels.authMethod },
    { key: 'action', label: labels.action },
    { key: 'outcome', label: labels.outcome },
    { key: 'target', label: labels.target },
  ]
  const auditColumns = visibleColumnPrefs(auditColumnOptions, columns, columns?.fixed ?? ['time'])
    .map((option) => auditColumnsByKey[option.key])
    .filter((column): column is ColumnDef<AuditTableFeatures, AuditHistoryEvent> => Boolean(column))

  const table = useTable({ features: auditTableFeatures, columns: auditColumns, data: events })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status === 'unavailable') {
    return <DeniedScreen title={labels.denied} body={data.status === 'denied' ? labels.deniedBody : labels.unavailableBody} />
  }

  return (
    <main className={pageStackClass}>
      <PageHeader eyebrow={labels.eyebrow} title={labels.title} description={labels.description} />
      {events.length > 0 ? (
        <>
          <p role="status" className="sr-only">{labels.eventsShown.replace('{count}', String(events.length))}</p>
          {columns ? <div className="mb-3 flex flex-wrap items-center gap-2">
            <ServerColumnSelector
              workspaceId={workspaceId}
              listKey="settings.audit"
              csrf={csrf}
              columns={columns}
              options={auditColumnOptions}
              fixedKeys={['time']}
              locale={locale}
              panelId="audit-columns"
              onColumnsChange={setColumns}
            />
          </div> : null}
          <div className="@container">
            <table className={`${eventTableClass} w-full text-left text-sm [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass}`}>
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
                        <EventCell key={cell.id} field={cell.column.id} label={cell.column.columnDef.header as string}>
                          <table.FlexRender cell={cell} />
                        </EventCell>
                      ))}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <p role="status" className="empty-state">{labels.none}</p>
      )}
    </main>
  )
}
