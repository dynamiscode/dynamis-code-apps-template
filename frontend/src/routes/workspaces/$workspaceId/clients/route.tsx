import { Outlet, createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/workspaces/$workspaceId/clients')({
  component: WorkspaceClientsLayout,
})

function WorkspaceClientsLayout() {
  return <Outlet />
}
