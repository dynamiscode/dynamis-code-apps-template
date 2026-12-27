import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { reviewCard, saveCard, loadCardList, type CardDraft, type CardReview } from '../../../../../server/finance-cards'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'
import { useQuery } from '@tanstack/react-query'
import { workspaceFilesOptions } from '../../../../../server/files'
import { loadWorkspaceCurrencies } from '../../../../../server/workspace-currencies'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/new')({
  validateSearch: z.object({ positionAsOf: z.string().optional().catch(undefined), obligationsCutoff: z.string().optional().catch(undefined) }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardList({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards/new` })
    if (result.status !== 'ok' || !result.data.canCreate) return { ...result, currencies: [] }
    const settings = await loadWorkspaceCurrencies({ data: { workspaceId } }).catch(() => null)
    return { ...result, currencies: settings?.status === 'ok' && settings.currencies.canRead ? settings.currencies.currencies : [] }
  },
  component: () => <NewCardPage key={Route.useParams().workspaceId} />,
})

function NewCardPage() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  const [draft, setDraft] = useState({ name: '', currency: result.status === 'ok' ? result.currencies.find(item => item.default)?.code ?? '' : '', amount: '', openingOn: '', reference: '', reason: '', evidenceFileId: '', attested: false })
  const [review, setReview] = useState<CardReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create card</h1><p>You do not have permission to create a card.</p><Link href={base}>Back to cards</Link></div>
  const es = pageLocale === 'es'
  const csrf = result.csrf
  const currency = result.currencies.find(item => item.code === draft.currency)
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
    if (busy || unknown || !review) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveCard({ data: { workspaceId: Number(workspaceId), csrf, locale: es ? 'es' : 'en', draft: cardDraft(), preconditions: review.preconditions } })
      if (outcome.status === 'saved') {
        const destinationSearch = { saved: '1', ...(search.positionAsOf ? { positionAsOf: search.positionAsOf } : {}), ...(search.obligationsCutoff ? { obligationsCutoff: search.obligationsCutoff } : {}) }
        void navigate({ to: '/workspaces/$workspaceId/finance/cards/$cardId', params: { workspaceId, cardId: outcome.id }, search: destinationSearch })
        return
      }
      if (outcome.status === 'unknown') { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.'); return }
      if (outcome.statusCode === 401) { goToLogin(`${base}/new`); return }
      setReview(null); setUnknown(false); setFailure(outcome.message)
    } catch {
      setUnknown(true)
      setFailure(es ? 'Resultado sin confirmar. Revisa las tarjetas antes de repetir el alta.' : 'Result unconfirmed. Check the card list before creating another card.')
    } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setFailure(null) }
  const field = (key: 'name' | 'currency' | 'amount' | 'openingOn' | 'reference' | 'reason' | 'evidenceFileId') => draft[key]
  const setField = (key: 'name' | 'currency' | 'amount' | 'openingOn' | 'reference' | 'reason' | 'evidenceFileId', value: string) => setDraft(previous => ({ ...previous, [key]: value }))
  return <div className="max-w-xl space-y-6"><Link href={base}>{es ? 'Volver a tarjetas' : 'Back to cards'}</Link><h1 className="text-2xl font-bold">{review ? (es ? 'Revisar tarjeta' : 'Review card') : (es ? 'Crear tarjeta' : 'Create card')}</h1>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="card-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {review ? <>
      {unknown ? null : <>
        <dl className="space-y-1">{review.rows.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>
        {review.notes.map(note => <p key={note}>{note}</p>)}
        <div className="flex flex-wrap gap-2"><Button type="button" name="cardAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Crear tarjeta' : 'Create card'}</Button><Button type="button" variant="outline" name="cardAction" value="edit" disabled={busy} onClick={editDraft}>{es ? 'Editar borrador' : 'Edit draft'}</Button></div>
      </>}
    </> : <form className="space-y-4" onSubmit={event => { void reviewDraft(event) }}>
      <div><label htmlFor="card-name">{es ? 'Nombre' : 'Name'}</label><Input id="card-name" name="name" required maxLength={200} aria-describedby={failure ? 'card-error' : undefined} value={field('name')} onChange={event => setField('name', event.target.value)} /></div>
      <div><label htmlFor="card-currency">{es ? 'Moneda' : 'Currency'}</label>
        <select id="card-currency" name="currency" className="min-h-11 w-full rounded border bg-background px-3" required value={field('currency')} onChange={event => setField('currency', event.target.value)}>
          <option value="">{es ? 'Selecciona una moneda' : 'Choose a currency'}</option>
          {result.currencies.map(item => <option key={item.code} value={item.code}>{item.code}</option>)}
        </select>
        {!result.currencies.length && <p role="alert">{es ? 'No hay monedas disponibles. Revisa la configuración y tus permisos.' : 'No currencies available. Check settings and permissions.'}</p>}
      </div>
      <div><label htmlFor="card-amount">{es ? 'Deuda inicial' : 'Opening liability'}</label><Input id="card-amount" name="amount" inputMode="decimal" required aria-describedby={failure ? 'card-amount-hint card-error' : 'card-amount-hint'} value={field('amount')} onChange={event => setField('amount', event.target.value)} /><p id="card-amount-hint">{es ? 'Introduce un importe no negativo con la precisión de la moneda.' : 'Enter a nonnegative amount using the currency precision.'} {currency && (es ? `Máximo de decimales: ${currency.decimals}.` : `Maximum decimal places: ${currency.decimals}.`)}</p></div>
      <div><label htmlFor="card-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="card-date" name="openingOn" type="date" required aria-describedby={failure ? 'card-error' : undefined} value={field('openingOn')} onChange={event => setField('openingOn', event.target.value)} /></div>
      <div><label htmlFor="card-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="card-reference" name="reference" required aria-describedby={failure ? 'card-reference-hint card-error' : 'card-reference-hint'} value={field('reference')} onChange={event => setField('reference', event.target.value)} /><p id="card-reference-hint">{es ? 'Una referencia de texto no verifica el documento original.' : 'A text reference does not verify the original document.'}</p></div>
      <div><label htmlFor="card-reason">{es ? 'Motivo' : 'Reason'}</label><Input id="card-reason" name="reason" required aria-describedby={failure ? 'card-error' : undefined} value={field('reason')} onChange={event => setField('reason', event.target.value)} /></div>
      <EvidencePicker workspaceId={Number(workspaceId)} es={es} value={draft.evidenceFileId} onChange={value => setField('evidenceFileId', value)} />
      <label className="flex items-start gap-2"><input type="checkbox" name="attested" value="1" required checked={draft.attested} onChange={event => setDraft(previous => ({ ...previous, attested: event.target.checked }))} />{es ? 'Declaro que la deuda inicial tiene respaldo. Incluso si es cero, debo confirmar el saldo de partida.' : 'I attest that the opening liability is supported. Even a zero balance must be confirmed as the starting point.'}</label>
      <Button type="submit" name="cardAction" value="review" disabled={busy} aria-busy={busy || undefined}>{es ? 'Revisar' : 'Review'}</Button>
    </form>}
  </div>
}

function EvidencePicker({ workspaceId, es, value, onChange }: { workspaceId: number; es: boolean; value: string; onChange: (value: string) => void }) {
  const [page, setPage] = useState(1)
  const query = useQuery({ ...workspaceFilesOptions({ workspaceId, page }), gcTime: 0, retry: false })
  const data = query.data
  if (query.isPending || query.isFetching) return <p role="status">{es ? 'Consultando archivos…' : 'Loading files…'}</p>
  if (query.isError || data?.status !== 'ok' || !data.context.canRead) return <p role="status">
    {es ? 'Archivos no disponibles.' : 'Files unavailable.'}
    {value && <Button type="button" variant="outline" onClick={() => onChange('')}>{es ? 'Quitar vínculo' : 'Remove link'}</Button>}
  </p>
  return <div className="space-y-2">
    <label htmlFor="card-evidence">{es ? 'Archivo de respaldo (opcional)' : 'Supporting file (optional)'}</label>
    <select id="card-evidence" name="evidenceFileId" className="min-h-11 w-full rounded border bg-background px-3" value={value} onChange={event => onChange(event.target.value)}>
      <option value="">{es ? 'Sin archivo' : 'No file'}</option>
      {data.files.map(file => <option key={file.id} value={file.id}>{file.name} · {file.size} bytes</option>)}
      {value && !data.files.some(file => file.id === value) && <option value={value}>{es ? 'Selección anterior' : 'Previous selection'}</option>}
    </select>
    {data.total > data.limit && <div className="flex gap-2">
      <Button type="button" variant="outline" disabled={page <= 1} onClick={() => setPage(page - 1)}>{es ? 'Anteriores' : 'Previous'}</Button>
      <Button type="button" variant="outline" disabled={page * data.limit >= data.total} onClick={() => setPage(page + 1)}>{es ? 'Siguientes' : 'Next'}</Button>
    </div>}
    {value && <a className="underline" target="_blank" rel="noopener noreferrer" href={`/workspaces/${workspaceId}/files/${encodeURIComponent(value)}`}>{es ? 'Revisar archivo antes de vincular (nueva pestaña)' : 'Review file before linking (new tab)'}</a>}
  </div>
}
