import { createFileRoute } from '@tanstack/react-router'
import { proxyAssistantStream } from '../../../server/assistant'

export const Route = createFileRoute('/workspaces/$workspaceId/assistant_/stream')({
  server: {
    handlers: {
      GET: ({ request, params }) => {
        const conversationId = new URL(request.url).searchParams.get('conversationId') ?? ''
        return proxyAssistantStream(request, params.workspaceId, conversationId)
      },
    },
  },
})
