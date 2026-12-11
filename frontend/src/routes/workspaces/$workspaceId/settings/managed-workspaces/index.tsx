import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import type { ManagedInvitationSummary, ManagedWorkspaceSummary } from '../../../../../server/private-ui-types'
import { managedWorkspacesOptions, type ManagedWorkspacesView } from '../../../../../server/managed-workspaces'

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data carries the full list.
const managedInvitationsTableFeatures = tableFeatures({})
type ManagedInvitationsTableFeatures = typeof managedInvitationsTableFeatures

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Managed workspaces', home: 'Home',
    signedOut: 'Sign in to view managed workspaces.',
    denied: 'Managed workspaces not available', deniedBody: 'This workspace is not available with your current permissions.',
    workspaces: 'Managed workspaces', emptyWorkspaces: 'No managed workspaces yet.',
    descendants: 'Other managed descendants (read only)',
    invitations: 'Workspace creation invitations', emptyInvitations: 'No creation invitations yet.',
    invitationsScroll: 'Scroll horizontally to see all invitation details.',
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
  },
  es: {
    title: 'Espacios de trabajo gestionados', home: 'Inicio',
    signedOut: 'Inicia sesión para ver los espacios de trabajo gestionados.',
    denied: 'Espacios de trabajo gestionados no disponibles', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    workspaces: 'Espacios de trabajo gestionados', emptyWorkspaces: 'Todavía no hay espacios de trabajo gestionados.',
    descendants: 'Otros descendientes gestionados (solo lectura)',
    invitations: 'Invitaciones para crear espacios de trabajo', emptyInvitations: 'Todavía no hay invitaciones de creación.',
    invitationsScroll: 'Desplázate horizontalmente para ver todos los detalles de las invitaciones.',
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
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/roles): outlet-local skeleton; the root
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/')({
  pendingComponent: RoutePending,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: managed workspaces is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for the component's
    // useSuspenseQuery.
    const result = await context.queryClient.query(managedWorkspacesOptions({ workspaceId }))
    if (result.status === 'ok' && import.meta.env.DEV && result.overview.workspaces.length > 500) {
      console.warn(`[R210] /workspaces/$workspaceId/settings/managed-workspaces loader returned ${result.overview.workspaces.length} rows (>500)`)
    }
    return result
  },
  component: ManagedWorkspacesPage,
})

function ManagedWorkspacesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via ManagedWorkspacesContent below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <ManagedWorkspacesStatusView data={loaderData} />
  }
  return <ManagedWorkspacesContent workspaceId={routeWorkspaceId} />
}

function ManagedWorkspacesStatusView({ data }: { data: ManagedWorkspacesView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{labels.denied}</h1>
      <p className="mt-2">{labels.deniedBody}</p>
    </main>
  )
}

function ManagedWorkspacesContent({ workspaceId: routeWorkspaceId }: { workspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied arrive as resolved values, not throws, so the
  // branches below render them unchanged.
  const { data } = useSuspenseQuery(managedWorkspacesOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const invitations = data.status === 'ok' ? data.invitations : []

  const statusLabel = (invitation: ManagedInvitationSummary): string => labels[`status_${invitation.status}`] ?? invitation.status
  const expiresLabel = (invitation: ManagedInvitationSummary): string =>
    new Date(invitation.expiresAt).toLocaleString(locale === 'es' ? 'es' : 'en')

  const managedInvitationColumns: ColumnDef<ManagedInvitationsTableFeatures, ManagedInvitationSummary>[] = [
    {
      id: 'email',
      header: labels.email,
      accessorFn: (invitation) => invitation.email,
      cell: ({ row }) => row.original.email,
    },
    {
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
    {
      id: 'expires',
      header: labels.expires,
      accessorFn: (invitation) => invitation.expiresAt,
      cell: ({ row }) => expiresLabel(row.original),
    },
  ]

  const table = useTable({ features: managedInvitationsTableFeatures, columns: managedInvitationColumns, data: invitations })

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
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const overview = data.overview
  const workspaceId = String(overview.workspaceId)
  const targets = (workspace: ManagedWorkspaceSummary, direct: boolean) => (
    <>
      {' · '}
      <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.connections}</Link>
      {' · '}
      <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.limits}</Link>
      {' · '}
      <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.features}</Link>
      {direct ? (
        <>
          {' · '}
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId" params={{ workspaceId, targetId: String(workspace.id) }}>{labels.presetApply}</Link>
        </>
      ) : null}
    </>
  )
  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>

      <section aria-labelledby="managed-workspaces-title">
        <h2 id="managed-workspaces-title" className="text-lg font-semibold">{labels.workspaces}</h2>
        {overview.workspaces.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.emptyWorkspaces}</p>
        ) : (
          <ul className="mt-2 flex flex-col gap-1">
            {overview.workspaces.map((workspace) => (
              <li key={workspace.id}>
                <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants" params={{ workspaceId, targetId: String(workspace.id) }}>{workspace.name}</Link>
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
                <li key={workspace.id}>
                  <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants" params={{ workspaceId, targetId: String(workspace.id) }}>{workspace.name}</Link>
                  {targets(workspace, false)}
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </section>

      <section aria-labelledby="managed-invitations-title">
        <h2 id="managed-invitations-title" className="text-lg font-semibold">{labels.invitations}</h2>
        {overview.invitations.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.emptyInvitations}</p>
        ) : (
          <>
            <p id="managed-invitations-scroll" className="mt-2 text-sm opacity-80">{labels.invitationsScroll}</p>
            <div className="mt-2 max-w-full overflow-x-auto" role="region" aria-label={labels.invitationsTable} aria-describedby="managed-invitations-scroll" tabIndex={0}>
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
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
        <h2 id="managed-create-title" className="text-lg font-semibold">{labels.create}</h2>
        {!overview.modeEnabled ? (
          <p className="mt-2 text-sm opacity-80">{labels.singleMode}</p>
        ) : null}
        <p className="mt-2 text-sm opacity-80">{labels.offerExplanation}</p>
        {overview.modeEnabled ? (
          <p className="mt-2">
            <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new" params={{ workspaceId }}>{labels.presetInvite}</Link>
          </p>
        ) : null}
      </section>

      <p>
        <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets" params={{ workspaceId }}>{labels.presets}</Link>
      </p>
    </div>
  )
}
