import { defineSettingsPage } from '../../../../settings/types'
import { createFileRoute } from '@tanstack/react-router'
import { fetchWorkspaceExportDownload } from '../../../../server/workspace-export'

// Private download handoff: the browser returns only here; Go rechecks the
// session and exports:create and streams the workspace JSON.
export const settings = defineSettingsPage({ id: 'exportDownload', scope: 'data', path: '/workspaces/$workspaceId/settings/export/download', label: { en: 'Workspace export download', es: 'Descarga de exportación del espacio' }, order: 1002, hidden: true, gate: { anyPermissions: ['exports:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/export_/download')({
  server: {
    handlers: {
      GET: async ({ params, request }) => {
        const workspaceId = Number(params.workspaceId)
        if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
          return new Response(null, { status: 400, headers: { 'Cache-Control': 'no-store' } })
        }
        const response = await fetchWorkspaceExportDownload(workspaceId)
        if (response.status === 409 && request.headers.get('sec-fetch-dest') === 'document') {
          return new Response(null, {
            status: 303,
            headers: { Location: `/workspaces/${workspaceId}/settings/export?exportError=limit`, 'Cache-Control': 'no-store' },
          })
        }
        return response
      },
    },
  },
})
