import { Suspense, useState } from 'react'
import { Dialog } from '../../../../components/ui/dialog'
import { ReviewCaseDetail } from './$caseId'
import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { reviewQueueOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { StatePage } from '../../../../lib/state-page'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'

const searchSchema = z.object({ status: z.enum(['open', 'resolved']).catch('open').prefault('open'), assigneeId: z.string().catch('').prefault(''), clientId: z.string().catch('').prefault(''), page: z.coerce.number().int().positive().catch(1).prefault(1) })

export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewQueueOptions({ ...deps, workspaceId, page: Number(deps.page) }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${params.workspaceId}/review-cases` })
    return result
  },
  component: ReviewQueuePage,
})

function ReviewQueuePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const id = parseRouteId(workspaceId)
  if (id === null) return <StatePage title={labels.unavailable} text={labels.deniedWorkspace} />
  return <ReviewQueue workspaceId={workspaceId} id={id} search={search} />
}

function ReviewQueue({ workspaceId, id, search }: { workspaceId: string; id: number; search: z.infer<typeof searchSchema> }) {
  const [selected, setSelected] = useState<string | null>(null)
  const { data } = useSuspenseQuery(reviewQueueOptions({ workspaceId: id, ...search }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  if (data.status !== 'ok') return <StatePage title={labels.unavailable} text={labels.deniedWorkspace} />
  const root = `/workspaces/${encodeURIComponent(workspaceId)}/review-cases`
  const context = new URLSearchParams({ status: search.status, assigneeId: search.assigneeId, clientId: search.clientId, page: String(search.page) }).toString()
  return <main className="space-y-6">
    <h1 className="text-2xl font-semibold">{labels.title}</h1>
    <form method="get" className="flex flex-wrap gap-3">
      <label>{labels.status} <select name="status" defaultValue={search.status} className="min-h-11 rounded border border-input bg-background px-3"><option value="open">{labels.open}</option><option value="resolved">{labels.resolved}</option></select></label>
      <label>{labels.assignee} <select name="assigneeId" defaultValue={search.assigneeId} className="min-h-11 rounded border border-input bg-background px-3"><option value="">{labels.all}</option>{data.queue.members.map((member) => <option key={member.id} value={member.id}>{member.email}</option>)}</select></label>
      {search.clientId && <input type="hidden" name="clientId" value={search.clientId} />}
      <button className={buttonVariants({ variant: 'secondary' })} type="submit">{labels.apply}</button>
    </form>
    {data.queue.cases.length === 0 ? <p>{labels.empty}</p> : <ul className="divide-y divide-border border-y border-border">{data.queue.cases.map((item) => <li key={item.id} className="p-3 odd:bg-muted"><a className="inline-flex min-h-11 max-w-full items-center font-semibold underline [overflow-wrap:anywhere]" href={`${root}/${encodeURIComponent(item.id)}?${context}`} onClick={(event) => {
      if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      event.preventDefault()
      setSelected(item.id)
    }}>{item.reason}{item.clientName && ` · ${item.clientName}`}</a><p>{labels.nextAction}: {item.nextAction}</p><p>{labels.assignee}: {data.queue.members.find((member) => member.id === item.assigneeId)?.email ?? (item.assigneeId === data.queue.currentUserId ? labels.you : labels.noAssignee)}</p><p>{item.resolvedAt ? labels.resolved : labels.open}</p></li>)}</ul>}
    <Dialog surface="panel" size="form" open={!!selected} title={labels.detail} closeLabel={labels.backCases} onClose={() => setSelected(null)}>
      {selected && <Suspense fallback={<p role="status">{labels.detail}…</p>}>
        <ReviewCaseDetail panel key={selected} workspaceId={workspaceId} id={id} caseId={selected} search={search} />
      </Suspense>}
    </Dialog>
    <nav aria-label={labels.pages} className="flex gap-4">{search.page > 1 && <a className="underline underline-offset-4" href={`${root}?${new URLSearchParams({ ...search, page: String(search.page - 1) })}`}>{labels.previous}</a>}{data.queue.cases.length === 50 && <a className="underline underline-offset-4" href={`${root}?${new URLSearchParams({ ...search, page: String(search.page + 1) })}`}>{labels.next}</a>}</nav>
  </main>
}
