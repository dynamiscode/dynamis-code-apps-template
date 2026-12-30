import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { loadReviewDetail, resolveReviewCase, reviewDetailOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { actionQueueReturn } from '../../../../lib/action-queue-return'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels } from '../../../../lib/locale'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'
function StatePage({ title, text }: { title: string; text: string }) { return <main role="alert"><h1>{title}</h1><p>{text}</p></main> }

const searchSchema = z.object({ status: z.enum(['open', 'resolved']).catch('open').prefault('open'), assigneeId: z.string().catch('').prefault(''), clientId: z.string().catch('').prefault(''), page: z.coerce.number().int().positive().catch(1).prefault(1), returnTo: z.string().optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/review-cases/$caseId_/resolve')({
  validateSearch: searchSchema,
  loader: async ({ params, context, location }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const result = await context.queryClient.query(reviewDetailOptions({ workspaceId, caseId: params.caseId }))
    if (result.status === 'signed-out') throwSignedOut({ returnTo: location.pathname + location.searchStr })
    return result
  },
  component: ResolveReviewCasePage,
})
function ResolveReviewCasePage() {
  const labels = useLabels(REVIEW_CASE_LABELS)
  const { workspaceId, caseId } = Route.useParams()
  const { returnTo, ...filters } = Route.useSearch()
  const queueReturn = actionQueueReturn(returnTo, workspaceId)
  const search = queueReturn ? { ...filters, returnTo: queueReturn } : filters
  const id = parseRouteId(workspaceId)
  if (id === null) return <StatePage title={labels.unavailable} text={labels.cannotResolve} />
  return <ResolveReviewCase workspaceId={workspaceId} id={id} caseId={caseId} search={search} />
}
function ResolveReviewCase({ workspaceId, id, caseId, search }: { workspaceId: string; id: number; caseId: string; search: z.infer<typeof searchSchema> }) {
  const { data } = useSuspenseQuery(reviewDetailOptions({ workspaceId: id, caseId }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [currentResolution, setCurrentResolution] = useState(data.status === 'ok' ? data.detail.case.resolution : '')
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (data.status !== 'ok' || !data.detail.canResolve || !data.csrf) return <StatePage title={labels.unavailable} text={labels.cannotResolve} />
  const csrf = data.csrf
  const requestKey = data.requestKey
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    setError(null)
    setBusy(true)
    try {
      const outcome = await resolveReviewCase({ data: { workspaceId: id, caseId, csrf, body: { note: String(form.get('note') ?? ''), requestKey } } })
      if (outcome.status >= 200 && outcome.status < 300) {
        void navigate({ to: '/workspaces/$workspaceId/review-cases/$caseId', params: { workspaceId, caseId }, search })
        return
      }
      if (outcome.status === 409) {
        setError(labels.conflict)
        void loadReviewDetail({ data: { workspaceId: id, caseId } }).then(result => {
          if (result.status === 'ok') setCurrentResolution(result.detail.case.resolution)
        }).catch(() => {})
        return
      }
      setError(outcome.status === 400 || outcome.status === 422 ? labels.invalid : labels.notSaved)
    } catch { setError(labels.notSaved) } finally { setBusy(false) }
  }
  return <main className="max-w-2xl space-y-5"><a className="underline underline-offset-4" href={`${root}/review-cases/${encodeURIComponent(caseId)}?${new URLSearchParams({ ...search, page: String(search.page) })}`}>{labels.backCase}</a><h1 className="text-2xl font-semibold">{labels.resolve}</h1>
    {data.detail.case.clientName && <p className="[overflow-wrap:anywhere]">{labels.client}: {data.detail.case.clientName}</p>}
    <p>{labels.reason}: {data.detail.case.reason}</p><p>{labels.nextAction}: {data.detail.case.nextAction}</p>
    {currentResolution ? <p>{labels.resolution}: {currentResolution}</p> : null}
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    <form className="grid gap-3" noValidate onSubmit={(event) => void onSubmit(event)}><label>{labels.resolution}<textarea className="block w-full rounded border p-2" name="note" maxLength={2000} required /></label>{currentResolution ? null : <button className={buttonVariants({ className: 'w-fit' })} type="submit" disabled={busy}>{busy ? labels.saving : labels.resolve}</button>}</form>
  </main>
}
