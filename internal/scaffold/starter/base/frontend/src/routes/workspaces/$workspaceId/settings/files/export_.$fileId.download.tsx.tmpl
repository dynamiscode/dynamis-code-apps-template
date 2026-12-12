import { createFileRoute } from '@tanstack/react-router'
import { fetchExportFile } from '../../../../../server/files-export'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/files/export_/$fileId/download')({
  server: { handlers: { GET: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return new Response(null, { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
    return fetchExportFile(workspaceId, params.fileId)
  } } },
})
