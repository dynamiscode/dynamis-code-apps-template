import { Outlet, createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/workspaces/$workspaceId/settings')({
  component: SettingsLayout,
})

function SettingsLayout() {
  return <Outlet />
}
