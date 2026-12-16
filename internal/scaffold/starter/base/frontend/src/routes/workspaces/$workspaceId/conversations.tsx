import { createFileRoute } from '@tanstack/react-router'
import { useServerFn } from '@tanstack/react-start'
import { useEffect, useState } from 'react'
import { listAssistantConversations } from '../../../server/assistant'
import type { AssistantConversationSummary } from '../../../server/private-ui-types'

export const Route = createFileRoute('/workspaces/$workspaceId/conversations')({
  head: () => ({ meta: [{ title: 'Conversations' }] }),
  component: AssistantConversationsPage,
})

function AssistantConversationsPage() {
  const { workspaceId: rawWorkspaceId } = Route.useParams()
  const workspaceId = Number(rawWorkspaceId)
  const listConversations = useServerFn(listAssistantConversations)
  const [conversations, setConversations] = useState<AssistantConversationSummary[]>([])
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let cancelled = false
    void (async () => {
      try {
        const result = await listConversations({ data: { workspaceId } })
        if (cancelled) return
        if (result.status === 'signed-out') {
          window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}/conversations`)}`
          return
        }
        if (result.status !== 'ok') { setError('Conversations are not available.'); return }
        setConversations(result.conversations)
      } catch {
        if (!cancelled) setError('Unable to load conversations.')
      }
    })()
    return () => { cancelled = true }
  }, [listConversations, workspaceId])
  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-2xl font-bold">Conversations</h1>
      <p className="text-sm text-muted-foreground">Private conversations you started in this workspace. Only you can see them.</p>
      {error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}
      {conversations.length === 0 && !error ? <p className="text-sm text-muted-foreground">No conversations yet.</p> : null}
      <ul className="flex list-none flex-col gap-3 p-0">
        {conversations.map((conversation) => (
          <li key={conversation.id} className="rounded-sm border border-border bg-surface p-4">
            <h2 className="text-base font-semibold">{conversation.title || 'New conversation'}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{conversation.updatedAt}</p>
            <a className="underline" href={`/workspaces/${workspaceId}?assistantConversation=${encodeURIComponent(conversation.id)}`}>Open in assistant</a>
          </li>
        ))}
      </ul>
    </div>
  )
}
