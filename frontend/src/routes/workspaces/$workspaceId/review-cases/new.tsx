import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { createReviewCase, reviewQueueOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { StatePage } from '../../../../lib/state-page'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'

const searchSchema = z.object({ clientId: z.string().catch('').prefault(''), sourceId: z.string().catch('').prefault('') })
export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/new')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null || !deps.clientId) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewQueueOptions({ workspaceId, status: 'open', assigneeId: '', clientId: deps.clientId, page: 1 }))
    if (result.status === 'signed-out') {
      const search = new URLSearchParams({ clientId: deps.clientId })
      if (deps.sourceId) search.set('sourceId', deps.sourceId)
      throwSignedOut({ returnTo: `/workspaces/${params.workspaceId}/review-cases/new?${search}` })
    }
    return result
  },
  component: NewReviewCasePage,
})

function NewReviewCasePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const id = parseRouteId(workspaceId)
  const workspace = Route.useRouteContext().shell?.currentWorkspace
  if (id === null || !search.clientId) {
    const canChoose = workspace?.id === id && workspace.features.includes('clients') &&
      ['clients:read', 'review_cases:read', 'review_cases:create'].every(permission => workspace.permissions.includes(permission))
    return <StatePage title={labels.unavailable} text={canChoose ? labels.openClient : labels.cannotCreate}>
      {canChoose && <a className="w-fit underline" href={`/workspaces/${id}/clients`}>{labels.chooseClient}</a>}
    </StatePage>
  }
  return <NewReviewCase workspaceId={workspaceId} id={id} clientId={search.clientId} sourceId={search.sourceId} />
}

function NewReviewCase({ workspaceId, id, clientId, sourceId }: { workspaceId: string; id: number; clientId: string; sourceId: string }) {
  const { data } = useSuspenseQuery(reviewQueueOptions({ workspaceId: id, status: 'open', assigneeId: '', clientId, page: 1 }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (data.status !== 'ok' || !data.queue.canCreate || !data.csrf) return <StatePage title={labels.unavailable} text={labels.cannotCreate} />
  if (data.queue.eligibleAssignees.length === 0) return <StatePage title={labels.unavailable} text={labels.noEligible} />
  const csrf = data.csrf
  const requestKey = data.requestKey
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const value = (key: string) => String(form.get(key) ?? '')
    setError(null)
    setBusy(true)
    try {
      const outcome = await createReviewCase({ data: { workspaceId: id, csrf, body: { clientId, assigneeId: value('assigneeId'), sourceId, reason: value('reason'), nextAction: value('nextAction'), requestKey } } })
      if (outcome.status >= 200 && outcome.status < 300) {
        void navigate({ to: '/workspaces/$workspaceId/clients/$clientId', params: { workspaceId, clientId } })
        return
      }
      setError(outcome.status === 409 ? labels.conflict : outcome.status === 422 ? labels.invalid : labels.notSaved)
    } catch { setError(labels.notSaved) } finally { setBusy(false) }
  }
  return <main className="max-w-2xl space-y-5"><a className="underline underline-offset-4" href={`${root}/clients/${encodeURIComponent(clientId)}`}>{labels.backClient}</a><h1 className="text-2xl font-semibold">{labels.create}</h1>
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    <form className="grid gap-4" noValidate onSubmit={(event) => void onSubmit(event)}>
      <label>{labels.reason}<textarea className="block w-full rounded border p-2" name="reason" maxLength={2000} required /></label>
      <label>{labels.nextAction}<textarea className="block w-full rounded border p-2" name="nextAction" maxLength={2000} required /></label>
      <label>{labels.assignee}<select name="assigneeId" defaultValue={data.queue.eligibleAssignees[0]?.id} required className="block w-full rounded border p-2">{data.queue.eligibleAssignees.map((member) => <option key={member.id} value={member.id}>{member.id === data.queue.currentUserId ? labels.you : member.email}</option>)}</select></label>
      {sourceId && <p>{labels.sourceLinked}</p>}<button className={buttonVariants({ className: 'w-fit' })} type="submit" disabled={busy}>{busy ? labels.saving : labels.createButton}</button>
    </form></main>
}
