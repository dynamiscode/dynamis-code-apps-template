import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { reviewQueueOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels, useLocale } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'
function StatePage({ title, text }: { title: string; text: string }) { return <main role="alert"><h1>{title}</h1><p>{text}</p></main> }

const searchSchema = z.object({ clientId: z.string().catch('').prefault(''), sourceId: z.string().catch('').prefault('') })
export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/new')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null || !deps.clientId) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewQueueOptions({ workspaceId, status: 'open', assigneeId: '', clientId: deps.clientId, page: 1 }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${params.workspaceId}/review-cases/new?clientId=${encodeURIComponent(deps.clientId)}` })
    return result
  },
  component: NewReviewCasePage,
})

function NewReviewCasePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const id = parseRouteId(workspaceId)
  if (id === null || !search.clientId) return <StatePage title={labels.unavailable} text={labels.openClient} />
  return <NewReviewCase workspaceId={workspaceId} id={id} clientId={search.clientId} sourceId={search.sourceId} />
}

function NewReviewCase({ workspaceId, id, clientId, sourceId }: { workspaceId: string; id: number; clientId: string; sourceId: string }) {
  const { data } = useSuspenseQuery(reviewQueueOptions({ workspaceId: id, status: 'open', assigneeId: '', clientId, page: 1 }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const locale = useLocale()
  if (data.status !== 'ok' || !data.queue.canCreate || !data.csrf) return <StatePage title={labels.unavailable} text={labels.cannotCreate} />
  if (data.queue.eligibleAssignees.length === 0) return <StatePage title={labels.unavailable} text={labels.noEligible} />
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  return <main className="max-w-2xl space-y-5"><a className="underline underline-offset-4" href={`${root}/clients/${encodeURIComponent(clientId)}`}>{labels.backClient}</a><h1 className="text-2xl font-semibold">{labels.create}</h1>
    <form method="post" action={`${root}/review-cases`} className="grid gap-4">
      <input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={locale} /><input type="hidden" name="operation" value="create" /><input type="hidden" name="requestKey" value={data.requestKey} /><input type="hidden" name="clientId" value={clientId} /><input type="hidden" name="sourceId" value={sourceId} />
      <label>{labels.reason}<textarea className="block w-full rounded border p-2" name="reason" maxLength={2000} required /></label>
      <label>{labels.nextAction}<textarea className="block w-full rounded border p-2" name="nextAction" maxLength={2000} required /></label>
      <label>{labels.assignee}<select name="assigneeId" defaultValue={data.queue.eligibleAssignees[0]?.id} required className="block w-full rounded border p-2">{data.queue.eligibleAssignees.map((member) => <option key={member.id} value={member.id}>{member.id === data.queue.currentUserId ? labels.you : member.email}</option>)}</select></label>
      {sourceId && <p>{labels.sourceLinked}</p>}<button className={buttonVariants({ className: 'w-fit' })} type="submit">{labels.createButton}</button>
    </form></main>
}
