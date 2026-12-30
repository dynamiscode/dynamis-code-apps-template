import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { reviewDetailOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLabels, useLocale } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'
import { actionQueueReturn } from '../../../../lib/action-queue-return'
function StatePage({ title, text }: { title: string; text: string }) { return <main role="alert"><h1>{title}</h1><p>{text}</p></main> }

const searchSchema = z.object({ status: z.enum(['open', 'resolved']).catch('open').prefault('open'), assigneeId: z.string().catch('').prefault(''), clientId: z.string().catch('').prefault(''), page: z.coerce.number().int().positive().catch(1).prefault(1), returnTo: z.string().optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/$caseId')({
  validateSearch: searchSchema,
  loader: async ({ params, context, location }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewDetailOptions({ workspaceId, caseId: params.caseId }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: location.pathname + location.searchStr })
    return result
  },
  component: ReviewCasePage,
})

function ReviewCasePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId, caseId } = Route.useParams()
  const search = Route.useSearch()
  const id = parseRouteId(workspaceId)
  if (id === null) return <StatePage title={labels.unavailable} text={labels.denied} />
  return <ReviewCaseDetail workspaceId={workspaceId} id={id} caseId={caseId} search={search} />
}

function ReviewCaseDetail({ workspaceId, id, caseId, search }: { workspaceId: string; id: number; caseId: string; search: z.infer<typeof searchSchema> }) {
  const { data } = useSuspenseQuery(reviewDetailOptions({ workspaceId: id, caseId }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const locale = useLocale()
  const queueReturn = actionQueueReturn(search.returnTo, workspaceId)
  const backQueue = queueReturn && <p><a className="underline underline-offset-4" href={queueReturn}>{locale === 'es' ? 'Volver a la cola de acciones' : 'Back to action queue'}</a></p>
  if (data.status !== 'ok') return <>{backQueue}<StatePage title={labels.unavailable} text={labels.denied} /></>
  const value = data.detail.case
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  const context = new URLSearchParams({ status: search.status, assigneeId: search.assigneeId, clientId: search.clientId, page: String(search.page) })
  return <main className="max-w-2xl space-y-5">
    {backQueue}
    <a className="underline underline-offset-4" href={`${root}/review-cases?${context}`}>{labels.backCases}</a><h1 className="text-2xl font-semibold">{labels.detail}</h1>
    <dl className="space-y-3">
      {value.clientName && <div><dt className="font-semibold">{labels.client}</dt><dd className="[overflow-wrap:anywhere]">{value.clientName}</dd></div>}
      <div><dt className="font-semibold">{labels.reason}</dt><dd>{value.reason}</dd></div><div><dt className="font-semibold">{labels.nextAction}</dt><dd>{value.nextAction}</dd></div><div><dt className="font-semibold">{labels.assignee}</dt><dd>{data.detail.assigneeName || (value.assigneeId === data.detail.currentUserId ? labels.you : labels.noAssignee)}</dd></div><div><dt className="font-semibold">{labels.state}</dt><dd>{value.resolvedAt ? labels.resolved : labels.open}</dd></div>{value.resolvedAt && <div><dt className="font-semibold">{labels.resolution}</dt><dd>{value.resolution}</dd></div>}</dl>
    <p><a className="underline underline-offset-4" href={`${root}/clients/${encodeURIComponent(value.clientId)}`}>{labels.returnClient}</a></p>
    {value.sourceId && <p><a className="underline underline-offset-4" href={`${root}/clients/${encodeURIComponent(value.clientId)}?timeline_page=${data.detail.sourcePage}#timeline-${encodeURIComponent(value.sourceId)}`}>{labels.source}</a></p>}
    {data.detail.canResolve && <p><a className="underline underline-offset-4" href={`${root}/review-cases/${encodeURIComponent(caseId)}/resolve?${context}${queueReturn ? `&returnTo=${encodeURIComponent(queueReturn)}` : ''}`}>{labels.resolve}</a></p>}
  </main>
}
