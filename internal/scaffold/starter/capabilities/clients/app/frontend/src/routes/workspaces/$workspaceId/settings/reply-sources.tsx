import { defineSettingsPage } from '../../../../settings/types'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, Link, useRouter } from '@tanstack/react-router'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useLocale } from '../../../../lib/locale'
import { parseRouteId } from '../../../../lib/route-id'
import { loadReplySources, mutateReplySource } from '../../../../server/reply-sources'

export const settings = defineSettingsPage({ id: 'replySources', scope: 'clients', path: '/workspaces/$workspaceId/settings/reply-sources', label: { en: 'Reply sources', es: 'Fuentes de respuesta' }, order: 60, icon: 'replySources', gate: { feature: 'clients', anyPermissions: ['workspace:update'], roles: ['owner', 'admin'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/reply-sources')({
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    return workspaceId === null ? { status: 'denied' as const } : loadReplySources({ data: { workspaceId } })
  },
  component: ReplySourcesPage,
})

function ReplySourcesPage() {
  const data = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const es = useLocale() === 'es'
  const router = useRouter()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  const t = es ? {
    title: 'Fuentes de respuesta', intro: 'Revisa y aprueba el contenido exacto que se podrá usar en borradores. No se envía contenido a ningún proveedor aquí.', denied: 'No tienes acceso a las fuentes de respuesta.', signIn: 'Inicia sesión para ver las fuentes de respuesta.', question: 'Pregunta', answer: 'Respuesta', save: 'Guardar borrador', add: 'Añadir pregunta y respuesta', fact: 'Seleccionar dato del catálogo', noFacts: 'No hay datos del catálogo disponibles.', select: 'Selecciona un dato', addFact: 'Añadir dato', current: 'Contenido exacto para revisar', approve: 'Aprobar esta versión', archive: 'Archivar', empty: 'Todavía no hay fuentes.', stale: 'El contenido cambió o ya no está disponible. Revísalo antes de volver a aprobarlo.', failure: 'No se guardó el cambio. Revisa la versión actual e inténtalo de nuevo.', saving: 'Guardando…', back: 'Configuración', states: { Draft: 'Borrador', Approved: 'Aprobado', Stale: 'Desactualizado', Archived: 'Archivado' },
  } : {
    title: 'Reply sources', intro: 'Review and approve the exact content that may be used in drafts. This page does not send content to a provider.', denied: 'You cannot access reply sources.', signIn: 'Sign in to view reply sources.', question: 'Question', answer: 'Answer', save: 'Save draft', add: 'Add question and answer', fact: 'Select a catalog fact', noFacts: 'No catalog facts are available.', select: 'Select a fact', addFact: 'Add fact', current: 'Exact content to review', approve: 'Approve this version', archive: 'Archive', empty: 'There are no sources yet.', stale: 'Content changed or is no longer available. Review it before approving again.', failure: 'The change was not saved. Review the current version and try again.', saving: 'Saving…', back: 'Settings', states: { Draft: 'Draft', Approved: 'Approved', Stale: 'Stale', Archived: 'Archived' },
  }
  if (data.status !== 'ok') return <main><h1>{t.title}</h1><p role="alert">{data.status === 'signed-out' ? t.signIn : t.denied}</p></main>
  const csrf = data.csrf
  async function run(event: { preventDefault(): void; currentTarget: EventTarget | null }, body: Parameters<typeof mutateReplySource>[0]['data']['body']) {
    event.preventDefault()
    if (busy) return
    const formElement = event.currentTarget
    setError(null)
    setBusy(true)
    try {
      const outcome = await mutateReplySource({ data: { workspaceId: Number(workspaceId), csrf, body } })
      if (outcome.status >= 200 && outcome.status < 300) {
        if (formElement instanceof HTMLFormElement) formElement.reset()
        await router.invalidate()
        return
      }
      setError(outcome.status === 409 ? t.stale : outcome.status === 403 ? t.denied : t.failure)
    } catch { setError(t.failure) } finally { setBusy(false) }
  }
  function answerBody(form: FormData, source?: { id: string; revision: number }) {
    return { action: 'save' as const, ...(source ?? {}), kind: 'answer' as const, question: String(form.get('question') ?? ''), answer: String(form.get('answer') ?? '') }
  }
  return <main className="space-y-8">
    <p><Link to="/workspaces/$workspaceId/settings" params={ { workspaceId } }>{t.back}</Link></p>
    <header><h1 className="text-2xl font-bold">{t.title}</h1><p>{t.intro}</p></header>
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    <section aria-labelledby="new-answer"><h2 id="new-answer" className="text-xl font-semibold">{t.add}</h2>
      <form className="mt-4 space-y-3" noValidate onSubmit={(event) => { const form = new FormData(event.currentTarget); void run(event, answerBody(form)) }}>
        <label className="block" htmlFor="new-question">{t.question}</label><Input id="new-question" name="question" required maxLength={2000} />
        <label className="block" htmlFor="new-answer-text">{t.answer}</label><Textarea id="new-answer-text" name="answer" required maxLength={10000} />
        <Button type="submit" disabled={busy}>{busy ? t.saving : t.save}</Button>
      </form>
    </section>
    <section aria-labelledby="catalog-fact"><h2 id="catalog-fact" className="text-xl font-semibold">{t.fact}</h2>
      {data.entries.length === 0 ? <p>{t.noFacts}</p> : <form className="mt-4 space-y-3" noValidate onSubmit={(event) => {
        const form = new FormData(event.currentTarget)
        const [entryId, priceId] = String(form.get('fact') ?? '').split('|')
        void run(event, { action: 'save', kind: priceId ? 'catalog_price' : 'catalog_entry', entryId, ...(priceId ? { priceId } : {}) })
      }}>
        <label htmlFor="fact">{t.fact}</label><select id="fact" name="fact" required defaultValue="" className="block w-full rounded border p-2">
          <option value="" disabled>{t.select}</option>{data.entries.map((entry) => <optgroup key={entry.id} label={entry.name}><option value={entry.id}>{entry.name}</option>{entry.prices.map((price) => <option key={price.id} value={`${entry.id}|${price.id}`}>{entry.name} — {price.variant}</option>)}</optgroup>)}
        </select><Button type="submit" disabled={busy}>{busy ? t.saving : t.addFact}</Button>
      </form>}
    </section>
    <section aria-label={t.title} className="space-y-6">{data.sources.length === 0 && <p>{t.empty}</p>}{data.sources.map((source) => <article key={source.id} className="space-y-3 rounded border p-4">
      <h2 className="text-lg font-semibold">{source.kind === 'answer' ? source.question : t.fact}</h2>
      <p><strong>{t.states[source.status]}</strong></p>
      {source.status === 'Stale' && <p role="status">{t.stale}</p>}
      {source.content && <><h3 className="font-semibold">{t.current}</h3><pre className="whitespace-pre-wrap break-words">{source.content}</pre></>}
      {source.status !== 'Archived' && source.kind === 'answer' && <form className="space-y-3" noValidate onSubmit={(event) => {
        const form = new FormData(event.currentTarget)
        const question = String(form.get('question') ?? '')
        const answer = String(form.get('answer') ?? '')
        void run(event, { action: 'save', id: source.id, revision: source.revision, kind: 'answer', question, answer })
      }}>
        <label htmlFor={`question-${source.id}`}>{t.question}</label><Input id={`question-${source.id}`} name="question" defaultValue={source.question} required maxLength={2000} />
        <label htmlFor={`answer-${source.id}`}>{t.answer}</label><Textarea id={`answer-${source.id}`} name="answer" defaultValue={source.answer} required maxLength={10000} />
        <Button type="submit" disabled={busy}>{busy ? t.saving : t.save}</Button>
      </form>}
      {source.status !== 'Archived' && <form className="flex flex-wrap gap-3">
        {source.content && source.status !== 'Approved' && <Button type="button" disabled={busy} onClick={(event) => void run(event, { action: 'approve', id: source.id, revision: source.revision, content: source.content, ...(source.entryRevision !== undefined ? { entryRevision: source.entryRevision } : {}), ...(source.priceRevision !== undefined ? { priceRevision: source.priceRevision } : {}) })}>{t.approve}</Button>}<Button type="button" disabled={busy} variant="outline" onClick={(event) => void run(event as unknown as FormEvent<HTMLFormElement>, { action: 'archive', id: source.id, revision: source.revision, content: source.content, ...(source.entryRevision !== undefined ? { entryRevision: source.entryRevision } : {}), ...(source.priceRevision !== undefined ? { priceRevision: source.priceRevision } : {}) })}>{t.archive}</Button>
      </form>}
    </article>)}</section>
  </main>
}
