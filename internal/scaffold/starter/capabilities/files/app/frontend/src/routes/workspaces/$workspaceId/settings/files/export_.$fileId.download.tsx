import { defineSettingsPage } from '../../../../../settings/types'
import { createFileRoute } from '@tanstack/react-router'
import { fetchExportFile } from '../../../../../server/files-export'

export const settings = defineSettingsPage({ id: 'filesExportDownload', scope: 'files', path: '/workspaces/$workspaceId/settings/files/export/$fileId/download', label: { en: 'File export download', es: 'Descarga de exportación de archivos' }, order: 502, hidden: true, gate: { feature: 'files', anyPermissions: ['exports:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/files/export_/$fileId/download')({
  server: { handlers: { GET: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return new Response(null, { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
    return fetchExportFile(workspaceId, params.fileId)
  } } },
})
