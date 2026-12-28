import { defineSettingsPage } from '../../../../../settings/types'
import { createFileRoute, Link, getRouteApi } from '@tanstack/react-router'
import { RoutePending, TableRouteError } from '../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../lib/route-id'
import { DeniedScreen } from '../../../../../lib/status-screen'
import { createLabels, withCommonLabels, useLocale, useLabels, formatTime } from '../../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import type { ManagedInvitationSummary, ManagedWorkspaceSummary } from '../../../../../server/private-ui-types'
import { managedWorkspacesOptions } from '../../../../../server/managed-workspaces'
import { PageHeader } from '../../../../../components/PageHeader'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass, stickyTableHeadClass } from '../../../../../lib/table-classes'
import { EmptyState } from '../../../../../lib/empty-state'
import { useEffect, useState } from 'react'
const rootApi = getRouteApi('__root__')

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data carries the full list.
const managedInvitationsTableFeatures = tableFeatures({})
type ManagedInvitationsTableFeatures = typeof managedInvitationsTableFeatures


const LABELS = withCommonLabels({
    title: 'Managed workspaces',    signedOut: 'Sign in to view managed workspaces.',
    denied: 'Managed workspaces not available',    workspaces: 'Managed workspaces', emptyWorkspaces: 'No managed workspaces yet.',
    descendants: 'Other managed descendants (read only)',
    invitations: 'Workspace creation invitations', emptyInvitations: 'No creation invitations yet.',
    invitationsTable: 'Workspace creation invitations table',
    email: 'Email', status: 'Status', expires: 'Expires',
    status_accepted: 'Accepted', status_declined: 'Declined', status_expired: 'Expired', status_pending: 'Pending', status_revoked: 'Revoked',
    deliveryUnknown: 'Delivery status is unknown. Check with the recipient before resending.',
    deliveryFailed: 'Sending the invitation reported an error. Delivery may have occurred.',
    create: 'Invite someone to create a workspace',
    singleMode: 'Workspace creation and resending are unavailable in single-workspace mode. You can still revoke invitations.',
    offerExplanation: 'The recipient owns the new workspace. Management grants do not give access to workspace data.',
    connections: 'Connections', limits: 'Limits', features: 'Feature restrictions',
    presets: 'Management presets', presetInvite: 'Create an invitation using a preset', presetApply: 'Apply a preset',
}, {
    title: 'Espacios de trabajo gestionados',    signedOut: 'Inicia sesión para ver los espacios de trabajo gestionados.',
    denied: 'Espacios de trabajo gestionados no disponibles',    workspaces: 'Espacios de trabajo gestionados', emptyWorkspaces: 'Todavía no hay espacios de trabajo gestionados.',
    descendants: 'Otros descendientes gestionados (solo lectura)',
    invitations: 'Invitaciones para crear espacios de trabajo', emptyInvitations: 'Todavía no hay invitaciones de creación.',
    invitationsTable: 'Tabla de invitaciones para crear espacios de trabajo',
    email: 'Correo electrónico', status: 'Estado', expires: 'Vence',
    status_accepted: 'Aceptada', status_declined: 'Rechazada', status_expired: 'Caducada', status_pending: 'Pendiente', status_revoked: 'Revocada',
    deliveryUnknown: 'Se desconoce el estado de entrega. Consulta al destinatario antes de reenviar.',
    deliveryFailed: 'Se informó de un error al enviar la invitación. Es posible que se haya entregado.',
    create: 'Invitar a alguien a crear un espacio de trabajo',
    singleMode: 'No se pueden crear espacios ni reenviar invitaciones en el modo de espacio único. Aún puedes revocar invitaciones.',
    offerExplanation: 'La persona destinataria será propietaria del nuevo espacio. Los permisos de gestión no dan acceso a los datos del espacio.',
    connections: 'Conexiones', limits: 'Límites', features: 'Restricciones de funciones',
    presets: 'Preajustes de administración', presetInvite: 'Crear una invitación con un preajuste', presetApply: 'Aplicar un preajuste',
  })



export const settings = defineSettingsPage({ id: 'managedWorkspaces', scope: 'managed', path: '/workspaces/$workspaceId/settings/managed-workspaces', label: { en: 'Managed workspaces', es: 'Espacios administrados' }, order: 1101, icon: 'managedWorkspaces', gate: { anyPermissions: ['invitations:read'], roles: ['owner', 'admin'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/')({
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const, columns: null }
    // QUERY-17: managed workspaces is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for the component's
    // useSuspenseQuery.
    const [result, columnsResult] = await Promise.all([
      context.queryClient.query(managedWorkspacesOptions({ workspaceId })),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'settings.managed_workspaces' } }),
    ])
    if (result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    if (result.status === 'ok' && import.meta.env.DEV && result.overview.workspaces.length > 500) {
      console.warn(`[R210] /workspaces/$workspaceId/settings/managed-workspaces loader returned ${result.overview.workspaces.length} rows (>500)`)
    }
    return { ...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
  },
  component: ManagedWorkspacesPage,
})

function ManagedWorkspacesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via ManagedWorkspacesContent below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return loaderData.status === 'denied' ? <DeniedScreen title={labels.denied} body={labels.deniedBody} /> : null
  }
  return <ManagedWorkspacesContent workspaceId={routeWorkspaceId} initialColumns={loaderData.columns} />
}

function ManagedWorkspacesContent({ workspaceId: routeWorkspaceId, initialColumns }: { workspaceId: number; initialColumns: ListColumnsState | null }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied arrive as resolved values, not throws, so the
  // branches below render them unchanged.
  const { data } = useSuspenseQuery(managedWorkspacesOptions({ workspaceId: routeWorkspaceId }))
  const locale = useLocale()
  const labels = LABELS[locale]
  const invitations = data.status === 'ok' ? data.invitations : []
  const csrf = rootApi.useLoaderData().csrf
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [routeWorkspaceId, initialColumns])

  const statusLabel = (invitation: ManagedInvitationSummary): string => labels[`status_${invitation.status}`] ?? invitation.status
  const expiresLabel = (invitation: ManagedInvitationSummary): string =>
    formatTime(locale, invitation.expiresAt)

  const managedInvitationColumnsByKey: Record<string, ColumnDef<ManagedInvitationsTableFeatures, ManagedInvitationSummary>> = {
    email: {
      id: 'email',
      header: labels.email,
      accessorFn: (invitation) => invitation.email,
      cell: ({ row }) => row.original.email,
    },
    status: {
      id: 'status',
      header: labels.status,
      accessorFn: (invitation) => invitation.status,
      cell: ({ row }) => (
        <>
          {statusLabel(row.original)}
          {row.original.status === 'pending' && row.original.deliveryUnknown ? (
            <p>{labels.deliveryUnknown}</p>
          ) : row.original.status === 'pending' && row.original.deliveryFailed ? (
            <p>{labels.deliveryFailed}</p>
          ) : null}
        </>
      ),
    },
    expires: {
      id: 'expires',
      header: labels.expires,
      accessorFn: (invitation) => invitation.expiresAt,
      cell: ({ row }) => expiresLabel(row.original),
    },
  }
  const managedInvitationColumnOptions = [
    { key: 'email', label: labels.email },
    { key: 'status', label: labels.status },
    { key: 'expires', label: labels.expires },
  ]
  const managedInvitationColumns = visibleColumnPrefs(
    managedInvitationColumnOptions,
    columns,
    columns?.fixed ?? ['email'],
  )
    .map((option) => managedInvitationColumnsByKey[option.key])
    .filter((column): column is ColumnDef<ManagedInvitationsTableFeatures, ManagedInvitationSummary> => Boolean(column))

  const table = useTable({ features: managedInvitationsTableFeatures, columns: managedInvitationColumns, data: invitations })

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
  if (data.status === 'denied') {
    return <DeniedScreen title={labels.denied} body={labels.deniedBody} />
  }

  const overview = data.overview
  const workspaceId = String(overview.workspaceId)
  const targets = (workspace: ManagedWorkspaceSummary, direct: boolean) => (
    <>
      <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.connections}</Link>
      <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.limits}</Link>
      <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.features}</Link>
      {direct ? (
        <>
          <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.presetApply}</Link>
        </>
      ) : null}
    </>
  )
  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} />

      <section aria-labelledby="managed-workspaces-title">
        <h2 id="managed-workspaces-title" className={headingSectionClass}>{labels.workspaces}</h2>
        {overview.workspaces.length === 0 ? (
          <EmptyState as="p" className="mt-2 text-sm text-muted-foreground" description={labels.emptyWorkspaces} />
        ) : (
          <ul className="mt-2 flex flex-col gap-1">
            {overview.workspaces.map((workspace) => (
              <li className="flex flex-wrap items-center gap-x-4 border-b py-2 [overflow-wrap:anywhere] [&_a]:min-h-11 [&_a]:content-center [&_a:first-child]:basis-full [&_a:first-child]:font-semibold" key={workspace.id}>
                <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants" params={{ workspaceId, targetId: String(workspace.id) }}>{workspace.name}</Link>
                {targets(workspace, true)}
              </li>
            ))}
          </ul>
        )}
        {overview.descendants.length > 0 ? (
          <>
            <h3 className="mt-4 font-semibold">{labels.descendants}</h3>
            <ul className="mt-2 flex flex-col gap-1">
              {overview.descendants.map((workspace) => (
                <li className="flex flex-wrap items-center gap-x-4 border-b py-2 [overflow-wrap:anywhere] [&_a]:min-h-11 [&_a]:content-center [&_a:first-child]:basis-full [&_a:first-child]:font-semibold" key={workspace.id}>
                  <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants" params={{ workspaceId, targetId: String(workspace.id) }}>{workspace.name}</Link>
                  {targets(workspace, false)}
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </section>

      <section aria-labelledby="managed-invitations-title">
        <h2 id="managed-invitations-title" className={headingSectionClass}>{labels.invitations}</h2>
        {overview.invitations.length === 0 ? (
          <EmptyState as="p" className="mt-2 text-sm text-muted-foreground" description={labels.emptyInvitations} />
        ) : (
          <>
            {columns ? <div className="mt-2 flex flex-wrap items-center gap-2">
              <ServerColumnSelector
                workspaceId={routeWorkspaceId}
                listKey="settings.managed_workspaces"
                csrf={csrf}
                columns={columns}
                options={managedInvitationColumnOptions}
                fixedKeys={['email']}
                locale={locale}
                panelId="managed-invitations-columns"
                onColumnsChange={setColumns}
              />
            </div> : null}
            <div className="mt-2 max-w-full @container" role="region" aria-label={labels.invitationsTable}>
              <table className={`w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass} table-fixed [overflow-wrap:anywhere] [&_td]:align-top [&_tbody_th]:align-top @max-3xl:block @max-3xl:[&_thead]:sr-only @max-3xl:[&_tbody]:block @max-3xl:[&_tbody_tr]:block @max-3xl:[&_tbody_tr]:py-3 @max-3xl:[&_tbody_th]:block @max-3xl:[&_td]:block @max-3xl:[&_tbody_:is(td,th)]:p-1!`}>
                <caption className="sr-only">{labels.invitations}</caption>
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
                  {table.getRowModel().rows.map((row) => {
                    const invitation = row.original
                    return (
                      <tr key={invitation.id}>
                        {row.getAllCells().map((cell) => cell.column.id === 'email' ? (
                          <th key={cell.id} scope="row">
                            <table.FlexRender cell={cell} />
                          </th>
                        ) : (
                          <td key={cell.id}>
                            <span aria-hidden="true" className="hidden @max-3xl:inline text-muted-foreground">{cell.column.columnDef.header as string}: </span>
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
        )}
      </section>

      <section aria-labelledby="managed-create-title">
        <h2 id="managed-create-title" className={headingSectionClass}>{labels.create}</h2>
        {!overview.modeEnabled ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.singleMode}</p>
        ) : null}
        <p className="mt-2 text-sm text-muted-foreground">{labels.offerExplanation}</p>
        {overview.modeEnabled ? (
          <p className="mt-2">
            <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new" params={{ workspaceId }}>{labels.presetInvite}</Link>
          </p>
        ) : null}
      </section>

      <p>
        <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces/presets" activeOptions={{ exact: true }} params={{ workspaceId }}>{labels.presets}</Link>
      </p>
    </div>
  )
}
