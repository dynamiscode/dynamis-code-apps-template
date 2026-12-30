import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { loadReviewDetail, resolveReviewCase, reviewDetailOptions } from '../../../../server/review-cases'
import { parseRouteId } from '../../../../lib/route-id'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { StatePage } from '../../../../lib/state-page'
import { buttonVariants } from '../../../../components/ui/button'
import { useLabels, useLocale } from '../../../../lib/locale'
import { Dialog } from '../../../../components/ui/dialog'
import { ReviewActions, ReviewDetails } from '../../../../components/TaskReview'
import { actionQueueReturn } from '../../../../lib/action-queue-return'
import { REVIEW_CASE_LABELS } from '../../../../lib/review-case-labels'

const searchSchema = z.object({ status: z.enum(['open', 'resolved']).catch('open').prefault('open'), assigneeId: z.string().catch('').prefault(''), clientId: z.string().catch('').prefault(''), page: z.coerce.number().int().positive().catch(1).prefault(1), returnTo: z.string().optional().catch(undefined) })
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
  return <ResolveReviewCase key={`${workspaceId}/${caseId}`} workspaceId={workspaceId} id={id} caseId={caseId} search={search} />
}
function ResolveReviewCase({ workspaceId, id, caseId, search }: { workspaceId: string; id: number; caseId: string; search: z.infer<typeof searchSchema> }) {
  const { data } = useSuspenseQuery(reviewDetailOptions({ workspaceId: id, caseId }))
  const labels = useLabels(REVIEW_CASE_LABELS)
  const navigate = useNavigate()
  const es = useLocale() === 'es'
  const [note, setNote] = useState('')
  const [requestKey] = useState(data.status === 'ok' ? data.requestKey : '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [currentResolution, setCurrentResolution] = useState(data.status === 'ok' ? data.detail.case.resolution : '')
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (data.status !== 'ok' || !data.detail.canResolve || !data.csrf) return <StatePage title={labels.unavailable} text={labels.cannotResolve} />
  const csrf = data.csrf
  const value = data.detail.case
  const context = new URLSearchParams({ status: search.status, assigneeId: search.assigneeId, clientId: search.clientId, page: String(search.page) })
  const queueReturn = actionQueueReturn(search.returnTo, workspaceId)
  if (queueReturn) context.set('returnTo', queueReturn)
  const root = `/workspaces/${encodeURIComponent(workspaceId)}`
  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const draft = String(new FormData(event.currentTarget).get('note') ?? '')
    if (!draft.trim()) { setError(labels.invalid); return }
    setError(null)
    setNote(draft)
  }
  async function resolve() {
    if (busy || !note || currentResolution) return
    setNote('')
    setError(null)
    setBusy(true)
    try {
      const outcome = await resolveReviewCase({ data: { workspaceId: id, caseId, csrf, body: { note, requestKey } } })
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
  return <main className="max-w-2xl break-words space-y-5"><a className="underline underline-offset-4" href={`${root}/review-cases/${encodeURIComponent(caseId)}?${context}`}>{labels.backCase}</a><h1 className="text-2xl font-semibold">{labels.resolve}</h1>
    {data.detail.case.clientName && <p className="[overflow-wrap:anywhere]">{labels.client}: {data.detail.case.clientName}</p>}
    <p>{labels.reason}: {data.detail.case.reason}</p><p>{labels.nextAction}: {data.detail.case.nextAction}</p>
    {value.sourceId && <p><a className="underline underline-offset-4" target="_blank" rel="noopener noreferrer" href={`${root}/clients/${encodeURIComponent(value.clientId)}?timeline_page=${data.detail.sourcePage}#timeline-${encodeURIComponent(value.sourceId)}`}>{labels.source} ({es ? 'nueva pestaña' : 'new tab'})</a></p>}
    {currentResolution ? <p>{labels.resolution}: {currentResolution}</p> : null}
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    <form className="grid gap-3" noValidate onSubmit={(event) => void onSubmit(event)}><label>{labels.resolution}<textarea className="block w-full rounded border p-2" name="note" maxLength={2000} disabled={busy} required /></label>{currentResolution ? null : <button className={buttonVariants({ className: 'w-fit' })} type="submit" disabled={busy}>{busy ? labels.saving : es ? 'Revisar resolución' : 'Review resolution'}</button>}</form>
    <Dialog open={!!note} closeLabel={labels.backCase} onClose={() => setNote('')} title={labels.resolve}>
      <ReviewDetails rows={[[labels.client, <span className="[overflow-wrap:anywhere]">{value.clientName || value.clientId}</span>], [labels.reason, value.reason], [labels.nextAction, value.nextAction], [labels.resolution, <span className="whitespace-pre-wrap">{note}</span>]]} />
      <p>{es ? 'Se guardará esta resolución y el caso pasará de abiertos a resueltos.' : 'This saves the resolution and moves the case from open to resolved.'}</p>
      <ReviewActions busy={busy} confirmLabel={labels.resolve} editLabel={es ? 'Editar resolución' : 'Edit resolution'} onEdit={() => setNote('')} onConfirm={() => void resolve()} />
    </Dialog>
  </main>
}
