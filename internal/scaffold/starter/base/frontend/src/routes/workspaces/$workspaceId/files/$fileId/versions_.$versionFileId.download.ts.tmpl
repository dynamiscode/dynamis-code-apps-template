import { createFileRoute } from '@tanstack/react-router'
import { fetchFileVersion } from '../../../../../server/file-versions'

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/versions_/$versionFileId/download')({
  server: { handlers: { GET: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response(null, { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
    return fetchFileVersion(workspaceId, params.fileId, params.versionFileId)
  } } },
})
