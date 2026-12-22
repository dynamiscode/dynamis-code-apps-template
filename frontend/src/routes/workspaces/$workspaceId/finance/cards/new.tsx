import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { reviewCard, saveCard, loadCardList, type CardDraft, type CardReview } from '../../../../../server/finance-cards'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/new')({
  validateSearch: z.object({ positionAsOf: z.string().optional().catch(undefined), obligationsCutoff: z.string().optional().catch(undefined) }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardList({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards/new` })
    return result
  },
  component: NewCardPage,
})

function NewCardPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  const [draft, setDraft] = useState({ name: '', currency: '', amount: '', openingOn: '', reference: '', reason: '', evidenceFileId: '', attested: false })
  const [review, setReview] = useState<CardReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create card</h1><p>You do not have permission to create a card.</p><Link href={base}>Back to cards</Link></div>
  const es = result.data.locale === 'es'
  const csrf = result.csrf
  const cardDraft = (): CardDraft => ({ ...draft, effectiveOn: '', operationKey: result.operationKey })
  const reviewDraft = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await reviewCard({ data: { workspaceId: Number(workspaceId), csrf, locale: es ? 'es' : 'en', draft: cardDraft() } })
      if (outcome.status === 'review') { setReview(outcome.review); setUnknown(false); return }
      if (outcome.statusCode === 401) { goToLogin(`${base}/new`); return }
      setFailure(outcome.message)
    } catch {
      setFailure(es ? 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.' : 'Card details are unavailable. Your draft is retained.')
    } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || !review) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveCard({ data: { workspaceId: Number(workspaceId), csrf, locale: es ? 'es' : 'en', draft: cardDraft(), preconditions: review.preconditions } })
      if (outcome.status === 'saved') {
        const destinationSearch = { saved: '1', ...(search.positionAsOf ? { positionAsOf: search.positionAsOf } : {}), ...(search.obligationsCutoff ? { obligationsCutoff: search.obligationsCutoff } : {}) }
        void navigate({ to: '/workspaces/$workspaceId/finance/cards/$cardId', params: { workspaceId, cardId: outcome.id }, search: destinationSearch })
        return
      }
      if (outcome.status === 'unknown') { setUnknown(true); setFailure(outcome.message); return }
      if (outcome.statusCode === 401) { goToLogin(`${base}/new`); return }
      setReview(null); setUnknown(false); setFailure(outcome.message)
    } catch {
      setUnknown(true)
      setFailure(es ? 'El resultado es desconocido. Reintenta la misma solicitud para evitar duplicados.' : 'The result is unknown. Retry the same request to avoid a duplicate.')
    } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setFailure(null) }
  const field = (key: 'name' | 'currency' | 'amount' | 'openingOn' | 'reference' | 'reason' | 'evidenceFileId') => draft[key]
  const setField = (key: 'name' | 'currency' | 'amount' | 'openingOn' | 'reference' | 'reason' | 'evidenceFileId', value: string) => setDraft(previous => ({ ...previous, [key]: value }))
  return <div className="max-w-xl space-y-6"><Link href={base}>{es ? 'Volver a tarjetas' : 'Back to cards'}</Link><h1 className="text-2xl font-bold">{review ? (es ? 'Revisar tarjeta' : 'Review card') : (es ? 'Crear tarjeta' : 'Create card')}</h1>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="card-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {review ? <>
      {unknown ? <Button type="button" name="cardAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Reintentar la misma solicitud' : 'Retry same request'}</Button> : <>
        <dl className="space-y-1">{review.rows.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>
        {review.notes.map(note => <p key={note}>{note}</p>)}
        <div className="flex flex-wrap gap-2"><Button type="button" name="cardAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Crear tarjeta' : 'Create card'}</Button><Button type="button" variant="outline" name="cardAction" value="edit" disabled={busy} onClick={editDraft}>{es ? 'Editar borrador' : 'Edit draft'}</Button></div>
      </>}
    </> : <form className="space-y-4" onSubmit={event => { void reviewDraft(event) }}>
      <div><label htmlFor="card-name">{es ? 'Nombre' : 'Name'}</label><Input id="card-name" name="name" required maxLength={200} aria-describedby={failure ? 'card-error' : undefined} value={field('name')} onChange={event => setField('name', event.target.value)} /></div>
      <div><label htmlFor="card-currency">{es ? 'Código de moneda' : 'Currency code'}</label><Input id="card-currency" name="currency" required maxLength={3} autoCapitalize="characters" aria-describedby={failure ? 'card-error' : undefined} value={field('currency')} onChange={event => setField('currency', event.target.value)} /></div>
      <div><label htmlFor="card-amount">{es ? 'Deuda inicial' : 'Opening liability'}</label><Input id="card-amount" name="amount" inputMode="decimal" required aria-describedby={failure ? 'card-amount-hint card-error' : 'card-amount-hint'} value={field('amount')} onChange={event => setField('amount', event.target.value)} /><p id="card-amount-hint">{es ? 'Introduce un importe no negativo con la precisión de la moneda.' : 'Enter a nonnegative amount using the currency precision.'}</p></div>
      <div><label htmlFor="card-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="card-date" name="openingOn" type="date" required aria-describedby={failure ? 'card-error' : undefined} value={field('openingOn')} onChange={event => setField('openingOn', event.target.value)} /></div>
      <div><label htmlFor="card-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="card-reference" name="reference" required aria-describedby={failure ? 'card-reference-hint card-error' : 'card-reference-hint'} value={field('reference')} onChange={event => setField('reference', event.target.value)} /><p id="card-reference-hint">{es ? 'Una referencia de texto no verifica el documento original.' : 'A text reference does not verify the original document.'}</p></div>
      <div><label htmlFor="card-reason">{es ? 'Motivo' : 'Reason'}</label><Input id="card-reason" name="reason" required aria-describedby={failure ? 'card-error' : undefined} value={field('reason')} onChange={event => setField('reason', event.target.value)} /></div>
      <div><label htmlFor="card-evidence">{es ? 'ID del archivo de evidencia (opcional)' : 'Evidence file ID (optional)'}</label><Input id="card-evidence" name="evidenceFileId" value={field('evidenceFileId')} onChange={event => setField('evidenceFileId', event.target.value)} /></div>
      <label className="flex items-start gap-2"><input type="checkbox" name="attested" value="1" required checked={draft.attested} onChange={event => setDraft(previous => ({ ...previous, attested: event.target.checked }))} />{es ? 'Declaro que la deuda inicial tiene respaldo.' : 'I attest that the opening liability is supported.'}</label>
      <Button type="submit" name="cardAction" value="review" disabled={busy} aria-busy={busy || undefined}>{es ? 'Revisar' : 'Review'}</Button>
    </form>}
  </div>
}
