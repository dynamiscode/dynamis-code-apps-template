import { Outlet, createFileRoute, useRouterState } from '@tanstack/react-router'
import { SettingsNav } from '../../../../components/SettingsNav'

export const Route = createFileRoute('/workspaces/$workspaceId/settings')({
  component: WorkspaceSettingsLayout,
})

function WorkspaceSettingsLayout() {
  const { workspaceId } = Route.useParams()
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const inManaged = /\/managed-workspaces(?:\/|$)/.test(pathname)
  // Desktop: settings subnav in the AppShell sidebar panel. Narrow
  // (<lg): compact row above content for one-tap section switching
  // (managed-workspaces keeps its own inline tab/preset nav in content).
  return (
    <>
      {!inManaged && (
        <div className="mb-4 lg:hidden">
          <SettingsNav workspaceId={workspaceId} variant="compact" />
        </div>
      )}
      <Outlet />
    </>
  )
}
