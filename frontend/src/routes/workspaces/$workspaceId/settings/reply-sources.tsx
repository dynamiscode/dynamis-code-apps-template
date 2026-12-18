import { createFileRoute, Link } from '@tanstack/react-router'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useLocale } from '../../../../lib/locale'
import { parseRouteId } from '../../../../lib/route-id'
import { handleReplySourceForm } from '../../../../server/reply-sources-form'
import { loadReplySources } from '../../../../server/reply-sources'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/reply-sources')({
  server: { handlers: { POST: ({ request, params }) => handleReplySourceForm(request, params.workspaceId) } },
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
  const t = es ? {
    title: 'Fuentes de respuesta', intro: 'Revisa y aprueba el contenido exacto que se podrá usar en borradores. No se envía contenido a ningún proveedor aquí.', denied: 'No tienes acceso a las fuentes de respuesta.', signIn: 'Inicia sesión para ver las fuentes de respuesta.', question: 'Pregunta', answer: 'Respuesta', save: 'Guardar borrador', add: 'Añadir pregunta y respuesta', fact: 'Seleccionar dato del catálogo', noFacts: 'No hay datos del catálogo disponibles.', select: 'Selecciona un dato', addFact: 'Añadir dato', current: 'Contenido exacto para revisar', approve: 'Aprobar esta versión', archive: 'Archivar', empty: 'Todavía no hay fuentes.', stale: 'El contenido cambió o ya no está disponible. Revísalo antes de volver a aprobarlo.', back: 'Configuración', states: { Draft: 'Borrador', Approved: 'Aprobado', Stale: 'Desactualizado', Archived: 'Archivado' },
  } : {
    title: 'Reply sources', intro: 'Review and approve the exact content that may be used in drafts. This page does not send content to a provider.', denied: 'You cannot access reply sources.', signIn: 'Sign in to view reply sources.', question: 'Question', answer: 'Answer', save: 'Save draft', add: 'Add question and answer', fact: 'Select a catalog fact', noFacts: 'No catalog facts are available.', select: 'Select a fact', addFact: 'Add fact', current: 'Exact content to review', approve: 'Approve this version', archive: 'Archive', empty: 'There are no sources yet.', stale: 'Content changed or is no longer available. Review it before approving again.', back: 'Settings', states: { Draft: 'Draft', Approved: 'Approved', Stale: 'Stale', Archived: 'Archived' },
  }
  if (data.status !== 'ok') return <main><h1>{t.title}</h1><p role="alert">{data.status === 'signed-out' ? t.signIn : t.denied}</p></main>
  return <main className="space-y-8">
    <p><Link to="/workspaces/$workspaceId/settings" params={ { workspaceId } }>{t.back}</Link></p>
    <header><h1 className="text-2xl font-bold">{t.title}</h1><p>{t.intro}</p></header>
    <section aria-labelledby="new-answer"><h2 id="new-answer" className="text-xl font-semibold">{t.add}</h2>
      <form method="post" className="mt-4 space-y-3">
        <input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={es ? 'es' : 'en'} />
        <label className="block" htmlFor="new-question">{t.question}</label><Input id="new-question" name="question" required maxLength={2000} />
        <label className="block" htmlFor="new-answer-text">{t.answer}</label><Textarea id="new-answer-text" name="answer" required maxLength={10000} />
        <Button type="submit" name="action" value="save-answer">{t.save}</Button>
      </form>
    </section>
    <section aria-labelledby="catalog-fact"><h2 id="catalog-fact" className="text-xl font-semibold">{t.fact}</h2>
      {data.entries.length === 0 ? <p>{t.noFacts}</p> : <form method="post" className="mt-4 space-y-3">
        <input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={es ? 'es' : 'en'} />
        <label htmlFor="fact">{t.fact}</label><select id="fact" name="fact" required defaultValue="" className="block w-full rounded border p-2">
          <option value="" disabled>{t.select}</option>{data.entries.map((entry) => <optgroup key={entry.id} label={entry.name}><option value={entry.id}>{entry.name}</option>{entry.prices.map((price) => <option key={price.id} value={`${entry.id}|${price.id}`}>{entry.name} — {price.variant}</option>)}</optgroup>)}
        </select><Button type="submit" name="action" value="save-fact">{t.addFact}</Button>
      </form>}
    </section>
    <section aria-label={t.title} className="space-y-6">{data.sources.length === 0 && <p>{t.empty}</p>}{data.sources.map((source) => <article key={source.id} className="space-y-3 rounded border p-4">
      <h2 className="text-lg font-semibold">{source.kind === 'answer' ? source.question : t.fact}</h2>
      <p><strong>{t.states[source.status]}</strong></p>
      {source.status === 'Stale' && <p role="status">{t.stale}</p>}
      {source.content && <><h3 className="font-semibold">{t.current}</h3><pre className="whitespace-pre-wrap break-words">{source.content}</pre></>}
      {source.status !== 'Archived' && source.kind === 'answer' && <form method="post" className="space-y-3">
        <input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={es ? 'es' : 'en'} /><input type="hidden" name="id" value={source.id} /><input type="hidden" name="revision" value={source.revision} />
        <label htmlFor={`question-${source.id}`}>{t.question}</label><Input id={`question-${source.id}`} name="question" defaultValue={source.question} required maxLength={2000} />
        <label htmlFor={`answer-${source.id}`}>{t.answer}</label><Textarea id={`answer-${source.id}`} name="answer" defaultValue={source.answer} required maxLength={10000} />
        <Button type="submit" name="action" value="save-answer">{t.save}</Button>
      </form>}
      {source.status !== 'Archived' && <form method="post" className="flex flex-wrap gap-3">
        <input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="locale" value={es ? 'es' : 'en'} /><input type="hidden" name="id" value={source.id} /><input type="hidden" name="revision" value={source.revision} /><input type="hidden" name="content" value={source.content} />
        {source.entryRevision !== undefined && <input type="hidden" name="entryRevision" value={source.entryRevision} />}{source.priceRevision !== undefined && <input type="hidden" name="priceRevision" value={source.priceRevision} />}
        {source.content && source.status !== 'Approved' && <Button type="submit" name="action" value="approve">{t.approve}</Button>}<Button type="submit" name="action" value="archive" variant="outline">{t.archive}</Button>
      </form>}
    </article>)}</section>
  </main>
}
