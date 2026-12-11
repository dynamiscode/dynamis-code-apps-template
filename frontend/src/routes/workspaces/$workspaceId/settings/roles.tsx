import { buttonVariants } from '../../../../components/ui/button'
import { Link, Outlet, createFileRoute, getRouteApi, useMatches } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { workspaceRolesOptions } from '../../../../server/workspace-roles'
import type { WorkspaceRoleSummary } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Access & integrations',
    title: 'Roles',
    description: 'Manage workspace roles and their access.',
    create: 'Create role',
    empty: 'No roles yet.',
    parents: 'Inherited roles',
    grants: 'Grants',
    members: 'Members',
    signedOut: 'Sign in to view roles.',
    denied: 'Roles not available',
    deniedBody: 'Roles are not available with your current permissions.',
    unavailable: 'Roles not available',
    unavailableBody: 'This workspace is not available with your current permissions.',
    home: 'Home',
  },
  es: {
    eyebrow: 'Acceso e integraciones',
    title: 'Roles',
    description: 'Administra los roles del espacio de trabajo y sus accesos.',
    create: 'Crear rol',
    empty: 'Todavía no hay roles.',
    parents: 'Roles heredados',
    grants: 'Permisos',
    members: 'Miembros',
    signedOut: 'Inicia sesión para ver los roles.',
    denied: 'Roles no disponibles',
    deniedBody: 'Los roles no están disponibles con tus permisos actuales.',
    unavailable: 'Roles no disponibles',
    unavailableBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/roles')({
  // Reference data: within the gc window revisits reuse this loader's data
  // (shouldReload:false); role mutations in $roleId invalidate, or full-reload
  // to this list on create/delete, so edits never wait out the window.
  staleTime: 60_000,
  gcTime: 60_000,
  shouldReload: false,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: roles list is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // ROUTER-17 route staleTime/gcTime/shouldReload above stay unchanged:
    // loader reuse within the gc window is router-level, query staleTime:0
    // is the separate Query cache policy. Loader input is { workspaceId }
    // only — no validateSearch, filters, or page — so workspaceId is the
    // complete query identity.
    return context.queryClient.query(workspaceRolesOptions({ workspaceId }))
  },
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
  // QUERY-08 (this route): same options the loader prefetched, so the
  // dehydrated cache entry renders identically; loader data is only the
  // pre-hydration fallback. Invalid workspace ids never prefetched, so
  // never query them either; their loader-provided denied renders as before.
  const routeWorkspaceId = Number(params.workspaceId)
  const { data: queryData } = useQuery({
    ...workspaceRolesOptions({ workspaceId: routeWorkspaceId }),
    enabled: Number.isInteger(routeWorkspaceId) && routeWorkspaceId > 0,
  })
  const data = queryData ?? loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <div>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </div>
    )
  }
  if (data.status === 'denied' || data.status === 'unavailable') {
    return (
      <div role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{data.status === 'denied' ? labels.deniedBody : labels.unavailableBody}</p>
      </div>
    )
  }

  const roles = data.roles.roles
  const namesById = new Map(roles.map((role) => [role.id, role.name]))

  function parentNames(role: WorkspaceRoleSummary): string {
    return role.parentIds
      .map((parentId) => namesById.get(parentId))
      .filter((name): name is string => name !== undefined)
      .join(', ')
  }

  return (
    <div>
      <p className="eyebrow">{labels.eyebrow}</p>
      <h1 className="text-2xl font-bold wrap-anywhere">{labels.title}</h1>
      <p className="settings-intro">{labels.description}</p>
      {data.roles.canCreate ? (
        <p className="mt-3">
          <Link className={buttonVariants({ className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(data.roles.workspaceId), roleId: 'new' }}>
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
                <Link className="cursor-pointer underline wrap-anywhere" to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(data.roles.workspaceId), roleId: String(role.id) }}>
                  {role.name}
                </Link>
                {parents !== '' ? <span> — {labels.parents}: {parents}</span> : null}
                <span> · {labels.grants}: {role.grantCount}</span>
                {role.memberCount !== null ? <span> · {labels.members}: {role.memberCount}</span> : null}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
