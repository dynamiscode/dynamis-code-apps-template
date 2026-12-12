import { Outlet, createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets')({
  component: ManagementPresetsLayout,
})

function ManagementPresetsLayout() {
  return <Outlet />
}
