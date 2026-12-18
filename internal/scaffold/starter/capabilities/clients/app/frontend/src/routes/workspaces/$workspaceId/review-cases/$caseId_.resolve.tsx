import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { reviewDetailOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels, useLocale } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'
function StatePage({ title, text }: { title: string; text: string }) { return <main role="alert"><h1>{title}</h1><p>{text}</p></main> }

const searchSchema = z.object({ status: z.enum(['open', 'resolved']).catch('open').prefault('open'), assigneeId: z.string().catch('').prefault(''), clientId: z.string().catch('').prefault(''), page: z.coerce.number().int().positive().catch(1).prefault(1) })
export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/$caseId_/resolve')({
  validateSearch: searchSchema,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewDetailOptions({ workspaceId, caseId: params.caseId }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${params.workspaceId}/review-cases/${params.caseId}/resolve` })
    return result
  },
  component: ResolveReviewCasePage,
})
function ResolveReviewCasePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId, caseId } = Route.useParams()
  const search = Route.useSearch()
  const id = parseRouteId(workspaceId)
  if (id === null) return <StatePage title={labels.unavailable} text={labels.cannotResolve} />
  return <ResolveReviewCase workspaceId={workspaceId} id={id} caseId={caseId} search={search} />
}
function ResolveReviewCase({ workspaceId, id, caseId, search }: { workspaceId: string; id: number; caseId: string; search: z.infer<typeof searchSchema> }) {
  const { data } = useSuspenseQuery(reviewDetailOptions({ workspaceId: id, caseId }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const locale = useLocale()
  if (data.status !== 'ok' || !data.detail.canResolve || !data.csrf) return <StatePage title={labels.unavailable} text={labels.cannotResolve} />
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  const context = new URLSearchParams({ ...search, page: String(search.page) })
  return <main className="max-w-2xl space-y-5"><a className="underline underline-offset-4" href={`${root}/review-cases/${encodeURIComponent(caseId)}?${context}`}>{labels.backCase}</a><h1 className="text-2xl font-semibold">{labels.resolve}</h1><p>{labels.reason}: {data.detail.case.reason}</p><p>{labels.nextAction}: {data.detail.case.nextAction}</p>
    <form method="post" action={`${root}/review-cases`} className="grid gap-3"><input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={locale} /><input type="hidden" name="operation" value="resolve" /><input type="hidden" name="caseId" value={caseId} /><input type="hidden" name="requestKey" value={data.requestKey} /><input type="hidden" name="returnQuery" value={context.toString()} /><label>{labels.resolution}<textarea className="block w-full rounded border p-2" name="note" maxLength={2000} required /></label><button className={buttonVariants({ className: 'w-fit' })} type="submit">{labels.resolve}</button></form>
  </main>
}
