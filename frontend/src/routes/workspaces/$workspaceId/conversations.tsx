import { createFileRoute, Link } from '@tanstack/react-router'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { RoutePending, InvalidIdScreen } from '../../../lib/route-boundaries'
import { parseRouteId } from '../../../lib/route-id'
import { createLabels, withCommonLabels, useLabels } from '../../../lib/locale'
import { assistantConversationsOptions } from '../../../server/assistant'
import { PageHeader } from '../../../components/PageHeader'
import { buttonVariants } from '../../../components/ui/button'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../lib/table-classes'
import { EmptyState } from '../../../lib/empty-state'

const LABELS = withCommonLabels({
  title: 'Conversations', eyebrow: 'Ask AI',
  description: 'Private conversations you started in this workspace. Only you can see them.',
  signedOut: 'Sign in to view your conversations.',
  unable: 'Unable to load your conversations.',
  emptyTitle: 'No conversations yet', emptyBody: 'Open Ask AI from the top bar and send a message to start a conversation.',
  open: 'Open in assistant', newConversation: 'New conversation',
  current: 'Current', active: 'Active', idle: 'Idle', updated: 'Updated',
}, {
  title: 'Conversaciones', eyebrow: 'Preguntar a IA',
  description: 'Conversaciones privadas que iniciaste en este espacio de trabajo. Solo tú puedes verlas.',
  signedOut: 'Inicia sesión para ver tus conversaciones.',
  unable: 'No se pudieron cargar tus conversaciones.',
  emptyTitle: 'Aún no hay conversaciones', emptyBody: 'Abre Preguntar a IA en la barra superior y envía un mensaje para iniciar una conversación.',
  open: 'Abrir en el asistente', newConversation: 'Nueva conversación',
  current: 'Actual', active: 'Activa', idle: 'Inactiva', updated: 'Actualizada',
})

export const Route = createFileRoute('/workspaces/$workspaceId/conversations')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    return context.queryClient.query(assistantConversationsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Conversations' }] }),
  component: AssistantConversationsPage,
})

function AssistantConversationsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const workspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <AssistantConversationsContent workspaceId={workspaceId} />
}

function AssistantConversationsContent({ workspaceId }: { workspaceId: number }) {
  const { data } = useSuspenseQuery(assistantConversationsOptions({ workspaceId }))
  const labels = useLabels(LABELS)
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status !== 'ok') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  const conversations = data.conversations
  return (
    <div className={pageStackClass}>
      <PageHeader eyebrow={labels.eyebrow} title={labels.title} description={labels.description} />
      {conversations.length === 0 ? (
        <EmptyState title={labels.emptyTitle} description={labels.emptyBody} />
      ) : (
        <ul className="flex list-none flex-col gap-3 p-0">
          {conversations.map((conversation) => (
            <li key={conversation.id} className="flex flex-wrap items-center gap-3 rounded-lg border border-border bg-surface p-4 shadow-card">
              <div className="min-w-0 flex-1">
                <h2 className="break-words text-base font-semibold">{conversation.title || labels.newConversation}</h2>
                <p className="mt-1 text-sm text-muted-foreground">
                  {conversation.activeStatus ? `${labels.active}: ${conversation.activeStatus}` : labels.idle}
                  {' · '}{labels.updated}: {conversation.updatedAt}
                </p>
              </div>
              <Link
                to="/workspaces/$workspaceId"
                params={{ workspaceId: String(workspaceId) }}
                search={{ assistantConversation: conversation.id }}
                className={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })}
              >
                {labels.open}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
