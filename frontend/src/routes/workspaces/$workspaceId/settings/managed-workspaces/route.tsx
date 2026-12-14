import { createFileRoute, Link, Outlet, useNavigate, useParams, useRouterState } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { parseRouteId } from '../../../../../lib/route-id'
import { createLabels, useLabels } from '../../../../../lib/locale'
import { cn } from '../../../../../lib/utils'
import { managedWorkspacesOptions } from '../../../../../server/managed-workspaces'

const LABELS = createLabels({
  back: 'Back to managed workspaces',
  title: 'Managed workspaces',
  targetLabel: 'Target workspace',
  targetSection: 'Target workspace sections',
  presetsSection: 'Management presets',
  connections: 'Connections',
  features: 'Features',
  grants: 'Grants',
  limits: 'Limits',
  presets: 'Presets',
  applyPreset: 'Apply a preset',
  newInvitation: 'New invitation',
}, {
  back: 'Volver a espacios de trabajo gestionados',
  title: 'Espacios de trabajo gestionados',
  targetLabel: 'Espacio de trabajo destino',
  targetSection: 'Secciones del espacio de trabajo destino',
  presetsSection: 'Preajustes de administración',
  connections: 'Conexiones',
  features: 'Funciones',
  grants: 'Permisos',
  limits: 'Límites',
  presets: 'Preajustes',
  applyPreset: 'Aplicar un preajuste',
  newInvitation: 'Nueva invitación',
})

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces')({
  component: ManagedWorkspacesLayout,
})

const TARGET_TABS = ['connections', 'features', 'grants', 'limits'] as const
type TargetTab = (typeof TARGET_TABS)[number]

const navLinkClass = cn('inline-flex min-h-11 items-center rounded-md px-2 hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring')

function ManagedWorkspacesLayout() {
  const labels = useLabels(LABELS)
  const { workspaceId } = Route.useParams()
  const workspaceIdNum = parseRouteId(workspaceId)
  const params = useParams({ strict: false })
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const navigate = useNavigate()

  // URL-derived target: $targetId pages carry it as a param; the preset
  // apply page carries it after /presets/apply/.
  const applyTargetId = /\/presets\/apply\/([^/]+)/.exec(pathname)?.[1]
  const targetId = applyTargetId ?? (typeof params.targetId === 'string' ? params.targetId : undefined)

  // Non-suspense read of the same query the index loader prefetches: the
  // chrome below renders from the URL alone, and names/switcher options
  // fill in once data arrives (or stay absent when signed out/denied, so
  // the child page keeps ownership of those screens).
  const { data } = useQuery({
    ...managedWorkspacesOptions({ workspaceId: workspaceIdNum ?? 0 }),
    enabled: workspaceIdNum !== null,
  })
  const targets = data?.status === 'ok'
    ? [...data.overview.workspaces, ...data.overview.descendants]
    : []
  const currentTarget = targets.find((workspace) => String(workspace.id) === targetId)

  const segments = pathname.split('/').filter(Boolean)
  const lastSegment = segments[segments.length - 1]
  const onTargetTab = !applyTargetId && targetId && (TARGET_TABS as readonly string[]).includes(lastSegment ?? '')
    ? (lastSegment as TargetTab)
    : null
  const onPresets = pathname.includes('/presets/')
  const onPresetsIndex = /\/presets\/?$/.test(pathname)
  const onApply = Boolean(applyTargetId)
  const onInvitation = pathname.includes('/presets/invitations/new')

  const switchTarget = (nextTargetId: string) => {
    if (!workspaceIdNum) return
    if (onApply) {
      void navigate({ to: '/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId', params: { workspaceId, targetId: nextTargetId } })
    } else {
      const tab = onTargetTab ?? 'grants'
      const tabRoutes: Record<TargetTab, string> = {
        connections: '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections',
        features: '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features',
        grants: '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants',
        limits: '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits',
      }
      void navigate({ to: tabRoutes[tab] as '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections', params: { workspaceId, targetId: nextTargetId } })
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-col gap-2">
        <p className="text-sm">
          <Link className={navLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces" activeOptions={{ exact: true }} params={{ workspaceId }}>
            <span aria-hidden="true">{'← '}</span>{labels.back}
          </Link>
        </p>
        {targetId ? (
          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor="managed-target-select" className="text-sm font-semibold">{labels.targetLabel}</label>
            {targets.length > 0 ? (
              <select
                id="managed-target-select"
                className="max-w-full rounded-md border border-border bg-background px-2 py-1 text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                value={targetId}
                onChange={(event) => switchTarget(event.currentTarget.value)}
              >
                {targets.map((workspace) => (
                  <option key={workspace.id} value={String(workspace.id)}>{workspace.name}</option>
                ))}
                {!currentTarget ? <option value={targetId}>{`#${targetId}`}</option> : null}
              </select>
            ) : (
              <span className="text-sm">{currentTarget?.name ?? `#${targetId}`}</span>
            )}
          </div>
        ) : null}
        {targetId ? (
          <nav aria-label={labels.targetSection}>
            <ul className="flex flex-wrap gap-1 text-sm">
              {([
                ['connections', '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections'],
                ['features', '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features'],
                ['grants', '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants'],
                ['limits', '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits'],
              ] as const).map(([tab, to]) => (
                <li key={tab}>
                  <Link
                    className={navLinkClass}
                    activeOptions={{ exact: true }}
                    to={to}
                    params={{ workspaceId, targetId }}
                    aria-current={onTargetTab === tab ? 'page' : undefined}
                  >
                    {labels[tab]}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        ) : null}
        <nav aria-label={labels.presetsSection}>
          <ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
            <li>
              <Link
                className={navLinkClass}
                activeOptions={{ exact: true }}
                to="/workspaces/$workspaceId/settings/managed-workspaces/presets"
                params={{ workspaceId }}
                aria-current={onPresetsIndex ? 'page' : undefined}
              >
                {labels.presets}
              </Link>
            </li>
            <li>
              {targetId ? (
                <Link
                  className={navLinkClass}
                  activeOptions={{ exact: true }}
                  to="/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId"
                  params={{ workspaceId, targetId }}
                  aria-current={onApply ? 'page' : undefined}
                >
                  {labels.applyPreset}
                </Link>
              ) : (
                <Link className={navLinkClass} activeOptions={{ exact: true }} to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId }}>
                  {labels.applyPreset}
                </Link>
              )}
            </li>
            <li>
              <Link
                className={navLinkClass}
                activeOptions={{ exact: true }}
                to="/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new"
                params={{ workspaceId }}
                aria-current={onInvitation ? 'page' : undefined}
              >
                {labels.newInvitation}
              </Link>
            </li>
          </ul>
        </nav>
        {onPresets && targetId && currentTarget ? (
          <p className="text-sm opacity-80">{labels.targetLabel}: {currentTarget.name}</p>
        ) : null}
      </header>
      <Outlet />
    </div>
  )
}
