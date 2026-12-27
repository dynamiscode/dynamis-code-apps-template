import { defineSettingsPage } from '../../../../settings/types'
import { buttonVariants } from '../../../../components/ui/button'
import { Link, Outlet, createFileRoute, useMatches } from '@tanstack/react-router'
import { RoutePending } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { DeniedScreen } from '../../../../lib/status-screen'
import { createLabels, withCommonLabels, useLabels } from '../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import { workspaceRolesOptions, type WorkspaceRolesView } from '../../../../server/workspace-roles'
import type { WorkspaceRoleSummary } from '../../../../server/private-ui-types'
import { PageHeader } from '../../../../components/PageHeader'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'


const LABELS = withCommonLabels({
    eyebrow: 'Access & integrations',
    title: 'Roles',
    description: 'Manage workspace roles and their access.',
    create: 'Create role',
    duplicate: 'Duplicate',
    empty: 'No roles yet.',
    parents: 'Inherited roles',
    grants: 'Grants',
    members: 'Members',
    signedOut: 'Sign in to view roles.',
    denied: 'Roles not available',
    deniedBody: 'Roles are not available with your current permissions.',
    unavailable: 'Roles not available',
    unavailableBody: 'This workspace is not available with your current permissions.',
}, {
    eyebrow: 'Acceso e integraciones',
    title: 'Roles',
    description: 'Administra los roles del espacio de trabajo y sus accesos.',
    create: 'Crear rol',
    duplicate: 'Duplicar',
    empty: 'Todavía no hay roles.',
    parents: 'Roles heredados',
    grants: 'Permisos',
    members: 'Miembros',
    signedOut: 'Inicia sesión para ver los roles.',
    denied: 'Roles no disponibles',
    deniedBody: 'Los roles no están disponibles con tus permisos actuales.',
    unavailable: 'Roles no disponibles',
    unavailableBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
  })



export const settings = defineSettingsPage({ id: 'roles', scope: 'people', path: '/workspaces/$workspaceId/settings/roles', label: { en: 'Roles', es: 'Roles' }, order: 703, icon: 'roles', gate: { anyPermissions: ['roles:read', 'roles:create', 'roles:update', 'roles:delete', 'roles:assign'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/roles')({
  // Reference data: within the gc window revisits reuse this loader's data
  // (shouldReload:false); role mutations in $roleId invalidate, or full-reload
  // to this list on create/delete, so edits never wait out the window.
  staleTime: 60_000,
  gcTime: 60_000,
  shouldReload: false,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: roles list is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // ROUTER-17 route staleTime/gcTime/shouldReload above stay unchanged:
    // loader reuse within the gc window is router-level, query staleTime:0
    // is the separate Query cache policy. Loader input is { workspaceId }
    // only — no validateSearch, filters, or page — so workspaceId is the
    // complete query identity. QUERY-10: this await is the mandatory
    // prefetch for the component's useSuspenseQuery.
    return context.queryClient.query(workspaceRolesOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceRolesRoute,
})

function WorkspaceRolesRoute() {
  const matches = useMatches()
  if (matches.some((match) => match.routeId === '/workspaces/$workspaceId/settings/roles/$roleId')) {
    return <Outlet />
  }
  return <WorkspaceRolesPage />
}

function WorkspaceRolesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceRolesContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceRolesStatusView data={loaderData} />
  }
  return <WorkspaceRolesContent workspaceId={routeWorkspaceId} />
}

function WorkspaceRolesStatusView({ data }: { data: WorkspaceRolesView }) {
  const labels = useLabels(LABELS)
  return <DeniedScreen as="div" title={labels.denied} body={labels.deniedBody} />
}

function WorkspaceRolesContent({ workspaceId: routeWorkspaceId }: { workspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied/unavailable arrive as resolved values, not throws,
  // so the branches below render them unchanged.
  const { data } = useSuspenseQuery(workspaceRolesOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)

  if (data.status === 'signed-out') {
    return (
      <div>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </div>
    )
  }
  if (data.status === 'denied' || data.status === 'unavailable') {
    return <DeniedScreen as="div" title={labels.denied} body={data.status === 'denied' ? labels.deniedBody : labels.unavailableBody} />
  }

  const roles = data.roles
  const namesById = new Map(roles.map((role) => [role.id, role.name]))

  function parentNames(role: WorkspaceRoleSummary): string {
    return role.parentIds
      .map((parentId) => namesById.get(parentId))
      .filter((name): name is string => name !== undefined)
      .join(', ')
  }

  return (
    <div className={pageStackClass}>
      <PageHeader eyebrow={labels.eyebrow} title={labels.title} description={labels.description} />
      {data.canCreate ? (
        <p className="mt-3">
          <Link className={buttonVariants({ className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(data.workspaceId), roleId: 'new' }}>
            {labels.create}
          </Link>
        </p>
      ) : null}
      {roles.length === 0 ? (
        <p className="empty-state">{labels.empty}</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {roles.map((role) => {
            const parents = parentNames(role)
            return (
              <li key={role.id}>
                <Link className="cursor-pointer underline wrap-anywhere" to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(data.workspaceId), roleId: String(role.id) }}>
                  {role.name}
                </Link>
                {parents !== '' ? <span> — {labels.parents}: {parents}</span> : null}
                <span> · {labels.grants}: {role.grantCount}</span>
                {role.memberCount !== null ? <span> · {labels.members}: {role.memberCount}</span> : null}
                {data.canCreate ? (
                  <span> · <Link className="cursor-pointer underline wrap-anywhere" to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(data.workspaceId), roleId: 'new' }} search={{ from: String(role.id) }}>{labels.duplicate}</Link></span>
                ) : null}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
