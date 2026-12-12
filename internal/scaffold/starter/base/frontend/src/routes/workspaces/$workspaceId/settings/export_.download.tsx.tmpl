import { createFileRoute } from '@tanstack/react-router'
import { fetchWorkspaceExportDownload } from '../../../../server/workspace-export'

// Private download handoff: the browser returns only here; Go rechecks the
// session and exports:create and streams the workspace JSON.
export const Route = createFileRoute('/workspaces/$workspaceId/settings/export_/download')({
  server: {
    handlers: {
      GET: async ({ params }) => {
        const workspaceId = Number(params.workspaceId)
        if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
          return new Response(null, { status: 400, headers: { 'Cache-Control': 'no-store' } })
        }
        return fetchWorkspaceExportDownload(workspaceId)
      },
    },
  },
})
