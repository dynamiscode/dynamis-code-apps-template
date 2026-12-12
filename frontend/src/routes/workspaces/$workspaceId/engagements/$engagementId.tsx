import { Button, buttonVariants } from '../../../../components/ui/button'
import { useRef, useState } from 'react'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { engagementDetailOptions, handleEngagementDetailPost, mutateEngagementDetail } from '../../../../server/engagement-detail'
import { EngagementNotesDisplay, EngagementNotesInput } from '../../../../components/engagement-notes'
import { createLabels, useLocale, useLabels } from '../../../../lib/locale'
import { RoutePending, RouteError } from '../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../lib/status-screen'
import { throwSignedOut } from '../../../../lib/auth-redirects'

// catch+prefault: missing/invalid -> 1 (key always present, as manual validator).
// coerce mirrors manual Number(value) (incl. bool/array string edges).
const pageParam = z.coerce.number().int().positive().max(1000000).catch(1).prefault(1)
const engagementDetailSearchSchema = z.object({
  activity_page: pageParam,
  agreement_page: pageParam,
})

const NOTES_LABELS = createLabels({
  formatting: 'Formatting',
  undo: 'Undo',
  redo: 'Redo',
  bold: 'Bold',
  italic: 'Italic',
  underline: 'Underline',
  lists: 'Lists',
  visualEditing: 'Visual editing',
  unsupported: 'This Markdown contains content that cannot be preserved visually. Continue editing it in source mode.',
  loadingEditor: 'Loading editor…',
  checkingFormatting: 'Checking formatting…',
  source: 'Source',
}, {
  formatting: 'Formato',
  undo: 'Deshacer',
  redo: 'Rehacer',
  bold: 'Negrita',
  italic: 'Cursiva',
  underline: 'Subrayado',
  lists: 'Listas',
  visualEditing: 'Edición visual',
  unsupported: 'Este Markdown contiene contenido que no se puede conservar visualmente. Sigue editándolo en modo de código fuente.',
  loadingEditor: 'Cargando editor…',
  checkingFormatting: 'Comprobando el formato…',
  source: 'Código fuente',
})

const NOT_FOUND_LABELS = createLabels({
  notFound: 'Engagement not found.',
  notFoundBody: 'The requested engagement was not found.',
  back: 'Back to engagements',
}, {
  notFound: 'Gestión no encontrada.',
  notFoundBody: 'No se encontró la gestión solicitada.',
  back: 'Volver a gestiones',
})

// ROUTER-16 (board/transactions pattern): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.


export const Route = createFileRoute('/workspaces/$workspaceId/engagements/$engagementId')({
  server: { handlers: { POST: ({ request, params }) => handleEngagementDetailPost(request, params.workspaceId, params.engagementId) } },
  validateSearch: engagementDetailSearchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string; engagementId: string }; deps: { activity_page: number; agreement_page: number }; context: { queryClient: QueryClient } }) => {
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // engagement detail is critical page data and a failed load
    // propagates to the error boundary as before. The suspense read in
    // the component resolves synchronously from this entry on SSR and
    // client nav alike. ROUTER-14 unchanged: signed-out redirects and
    // denied throws notFound() below, before the component renders.
    const result = await context.queryClient.query(
      engagementDetailOptions({ workspaceId: Number(params.workspaceId), engagementId: params.engagementId, activityPage: deps.activity_page, agreementPage: deps.agreement_page }),
    )
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${params.workspaceId}/engagements/${params.engagementId}` })
    // loadEngagementDetail collapses 403/404 to 'denied'; both surface as not-found.
    if (result.status === 'denied') throw notFound()
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
  component: EngagementDetailPage,
  notFoundComponent: () => {
    const params = Route.useParams()
    const labels = useLabels(NOT_FOUND_LABELS)
    return (
      <DeniedScreen title={labels.notFound} body={labels.notFoundBody}>
        <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
      </DeniedScreen>
    )
  },
})

function EngagementDetailPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // (workspaceId + engagementId + validated activity/agreement pages)
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch).
  // Suspend-on-page-change can only occur if the cache entry is absent at
  // commit (e.g. evicted), which the route pendingComponent above covers
  // inside the shell. Signed-out/denied never reach this component (the
  // loader throws redirect/notFound first), so loaderData — the same
  // query() result, narrowed to ok — stays only as the type fallback for
  // unreachable non-ok refetch values; it is never a cold read.
  const { data: queryData } = useSuspenseQuery(
    engagementDetailOptions({ workspaceId: Number(params.workspaceId), engagementId: params.engagementId, activityPage: search.activity_page, agreementPage: search.agreement_page }),
  )
  const data = queryData.status === 'ok' ? queryData : loaderData
  const queryClient = useQueryClient()
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  const { context, csrf } = data
  const item = context.engagement
  const es = context.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const member = (id: number) => context.members.find((m) => m.id === id)?.email ?? t('Unassigned or unavailable', 'Sin asignar o no disponible')
  const stage = (id: string) => context.stages.find((s) => s.id === id)?.name ?? t('Unavailable', 'No disponible')
  type Mutation = Parameters<typeof mutateEngagementDetail>[0]['data']['mutation']
  async function submitMutation(mutation: Mutation) {
    if (!csrf) { setError(t('Session expired. Sign in again.', 'La sesión expiró. Inicia sesión de nuevo.')); return }
    setBusy(true); setError(''); setSaved(false)
    try {
      const outcome = await mutateEngagementDetail({ data: { workspaceId: Number(params.workspaceId), engagementId: params.engagementId, csrf, mutation } })
      if (outcome.status >= 200 && outcome.status < 300) { setSaved(true); await queryClient.invalidateQueries({ queryKey: ['engagement-detail', { workspaceId: Number(params.workspaceId), engagementId: params.engagementId }] }) }
      else if (outcome.status === 409) setError(t('This record changed. Your draft was not saved. Reload and review the current values before trying again.', 'Este registro cambió. No se guardó el borrador. Recarga y revisa los valores actuales antes de volver a intentarlo.'))
      else setError(outcome.problem?.detail ?? t('Unable to save. Check your entries and try again.', 'No se pudo guardar. Revisa los datos e inténtalo de nuevo.'))
    } catch { setError(t('Unable to save. Try again.', 'No se pudo guardar. Inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  // shortcut: the visual notes editor updates only EngagementNotesInput state, so its textarea emits no input event per edit; the notes form re-reads the DOM value at submit (see its onSubmit).
  const notesDomValue = useRef<string | null>(null)
  const nameForm = useAppForm({
    defaultValues: { name: item.name },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'name', body: { name: value.name } }) },
  })
  const nextActionForm = useAppForm({
    defaultValues: { text: item.nextAction.text, dueDate: item.nextAction.dueDate ?? '', ownerId: String(item.nextAction.ownerId) },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'next-action', body: { text: value.text, dueDate: value.dueDate, ownerId: Number(value.ownerId), version: item.actionVersion, clear: false } }) },
  })
  const stageForm = useAppForm({
    defaultValues: { stageId: item.stageId },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'stage', body: { stageId: value.stageId, expectedStageId: item.stageId } }) },
  })
  const assigneeForm = useAppForm({
    defaultValues: { assigneeId: String(item.assigneeId) },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'assignee', body: { assigneeId: Number(value.assigneeId) } }) },
  })
  const notesForm = useAppForm({
    defaultValues: { notes: item.notes },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'notes', body: { notes: notesDomValue.current ?? value.notes, revision: item.notesRevision } }) },
  })
  const agreementForm = useAppForm({
    defaultValues: { recorded: item.agreement.recorded, selectedFile: '', fileId: item.agreement.fileId ?? '' },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'agreement', body: { recorded: Boolean(value.recorded), fileId: value.selectedFile || value.fileId } }) },
  })
  const quoteForm = useAppForm({
    defaultValues: { status: String(item.quote.status), amount: item.quote.amount ?? '', dateSent: item.quote.dateSent ?? '' },
    onSubmit: async ({ value }) => { await submitMutation({ kind: 'quote', body: { status: value.status, amount: value.amount, dateSent: value.dateSent } }) },
  })
  const members = <><option value="0">{t('Unassigned', 'Sin asignar')}</option>{context.members.map((m) => <option key={m.id} value={m.id}>{m.email}</option>)}</>
  const button = (label: string) => <Button variant="secondary" disabled={busy} type="submit" name="_context" value={JSON.stringify({ csrf, revision: item.notesRevision, version: item.actionVersion, stage: item.stageId, locale: context.locale })}>{label}</Button>
  return <div className="space-y-4 min-w-0">
    <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{t('Back to engagements', 'Volver a gestiones')}</Link>
    <p><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/clients/$clientId" params={{ workspaceId: params.workspaceId, clientId: String(item.clientId) }}>{item.clientName}</Link></p>
    <h1>{item.name}</h1>
    {saved && <p role="status">{t('Engagement saved.', 'Gestión guardada.')}</p>}
    {error && <div role="alert"><p>{error}</p><Button variant="secondary" type="button" onClick={() => void queryClient.invalidateQueries({ queryKey: ['engagement-detail', { workspaceId: Number(params.workspaceId), engagementId: params.engagementId }] })}>{t('Reload current values', 'Recargar valores actuales')}</Button></div>}
    {context.canUpdate && <details><summary>{t('Edit name', 'Editar nombre')}</summary><form method="post" onSubmit={(event) => { event.preventDefault(); void nameForm.handleSubmit() }}><nameForm.AppField name="name">{(field) => <field.TextField label={t('Name', 'Nombre')} maxLength={200} required />}</nameForm.AppField>{button(t('Save', 'Guardar'))}</form></details>}
    <section><h2>{t('Next action', 'Próxima acción')}</h2><p className="break-words">{item.nextAction.text || t('No next action', 'Sin próxima acción')} {item.nextAction.dueDate}</p>{item.nextAction.text && <p>{t('Owner', 'Responsable')}: {member(item.nextAction.ownerId)}</p>}
      {context.canUpdate && <details><summary>{t('Edit next action', 'Editar próxima acción')}</summary><form method="post" onSubmit={(event) => { event.preventDefault(); void nextActionForm.handleSubmit() }}><nextActionForm.AppField name="text">{(field) => <field.TextField label={t('Action', 'Acción')} maxLength={5000} />}</nextActionForm.AppField><nextActionForm.AppField name="dueDate">{(field) => <field.TextField label={t('Due date', 'Fecha límite')} type="date" />}</nextActionForm.AppField><nextActionForm.AppField name="ownerId">{(field) => <field.NativeSelectField label={t('Owner', 'Responsable')}>{members}</field.NativeSelectField>}</nextActionForm.AppField>{button(t('Save action', 'Guardar acción'))}</form></details>}
      {context.canUpdate && item.nextAction.text && <form method="post" onSubmit={(event) => { event.preventDefault(); void submitMutation({ kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: item.actionVersion, clear: true } }) }}>{button(t('Clear next action', 'Borrar próxima acción'))}</form>}
    </section>
    {context.canReadStages && <section><h2>{t('Stage', 'Etapa')}</h2><p>{stage(item.stageId)}</p>{context.canUpdate && <form method="post" onSubmit={(event) => { event.preventDefault(); void stageForm.handleSubmit() }}><stageForm.AppField name="stageId">{(field) => <field.NativeSelectField label={t('Move to', 'Mover a')}>{context.stages.filter((s) => !s.archived || s.id === item.stageId).map((s) => <option key={s.id} value={s.id} disabled={s.archived}>{s.name}</option>)}</field.NativeSelectField>}</stageForm.AppField>{button(t('Save stage', 'Guardar etapa'))}</form>}</section>}
    <section><h2>{t('Assignee', 'Asignado a')}</h2><p>{member(item.assigneeId)}</p>{context.canUpdate && <form method="post" onSubmit={(event) => { event.preventDefault(); void assigneeForm.handleSubmit() }}><assigneeForm.AppField name="assigneeId">{(field) => <field.NativeSelectField label={t('Assignee', 'Asignado a')}>{members}</field.NativeSelectField>}</assigneeForm.AppField>{button(t('Save assignee', 'Guardar asignación'))}</form>}</section>
    <section><h2>{t('Notes', 'Notas')}</h2><EngagementNotesDisplay notes={item.notes} />{context.canUpdate && <details><summary>{t('Edit notes', 'Editar notas')}</summary><form method="post" onSubmit={(event) => { event.preventDefault(); notesDomValue.current = String(new FormData(event.currentTarget).get('notes') ?? ''); void notesForm.handleSubmit() }}><notesForm.AppField name="notes">{(field) => <div onInput={(event) => { const target = event.target; if (target instanceof HTMLTextAreaElement && target.name === 'notes') field.handleChange(target.value) }}><EngagementNotesInput initial={item.notes} label={t('Notes', 'Notas')} labels={NOTES_LABELS[es ? 'es' : 'en']} /></div>}</notesForm.AppField>{button(t('Save notes', 'Guardar notas'))}<Link className={buttonVariants({ variant: 'secondary' })} to="/workspaces/$workspaceId/engagements/$engagementId" params={{ workspaceId: params.workspaceId, engagementId: params.engagementId }}>{t('Cancel', 'Cancelar')}</Link></form></details>}</section>
    <section><h2>{t('Agreement', 'Acuerdo')}</h2><p>{item.agreement.recorded ? t('Signed agreement recorded', 'Acuerdo firmado registrado') : t('Not recorded', 'No registrado')} {item.agreement.fileId}</p>{context.canUpdate && <details><summary>{t('Edit agreement', 'Editar acuerdo')}</summary><form method="post" onSubmit={(event) => { event.preventDefault(); void agreementForm.handleSubmit() }}><agreementForm.AppField name="recorded">{(field) => <field.CheckboxField label={t('Signed agreement recorded', 'Acuerdo firmado registrado')} />}</agreementForm.AppField>{context.agreementFilesAvailable && <agreementForm.AppField name="selectedFile">{(field) => <field.NativeSelectField label={t('Choose a file', 'Selecciona un archivo')}><option value="">{t('Use file ID below', 'Usar el ID de archivo de abajo')}</option>{context.agreementFiles.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}</field.NativeSelectField>}</agreementForm.AppField>}<agreementForm.AppField name="fileId">{(field) => <field.TextField label={t('File ID', 'ID del archivo')} />}</agreementForm.AppField>{button(t('Save agreement', 'Guardar acuerdo'))}</form></details>}</section>
    {context.canUpdate && context.agreementFilesAvailable && context.agreementFilesTotal > 100 && <nav aria-label={t('Agreement file pages', 'Páginas de archivos del acuerdo')}><p>{t('Changing pages discards unsaved agreement changes.', 'Cambiar de página descarta los cambios no guardados del acuerdo.')}</p>{context.agreementFilesPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage - 1}`}>{t('Previous files', 'Archivos anteriores')}</a>} {context.agreementFilesPage * 100 < context.agreementFilesTotal && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage + 1}`}>{t('Next files', 'Archivos siguientes')}</a>}</nav>}
    <section><h2>{t('Quote', 'Cotización')}</h2><p>{item.quote.status} {item.quote.amount} {item.quote.dateSent}</p>{context.canUpdate && <details><summary>{t('Edit quote', 'Editar cotización')}</summary><form method="post" onSubmit={(event) => { event.preventDefault(); void quoteForm.handleSubmit() }}><quoteForm.AppField name="status">{(field) => <field.NativeSelectField label={t('Status', 'Estado')}>{['not_sent', 'sent', 'pending', 'accepted', 'declined'].map((s) => <option key={s} value={s}>{s.replace('_', ' ')}</option>)}</field.NativeSelectField>}</quoteForm.AppField><quoteForm.AppField name="amount">{(field) => <field.TextField label={t('Amount', 'Importe')} />}</quoteForm.AppField><quoteForm.AppField name="dateSent">{(field) => <field.TextField label={t('Date sent', 'Fecha de envío')} type="date" />}</quoteForm.AppField>{button(t('Save quote', 'Guardar cotización'))}</form></details>}</section>
    <section><h2>{t('Activity', 'Actividad')}</h2>{context.activity.length === 0 ? <p>{t('No activity yet.', 'Todavía no hay actividad.')}</p> : <ol>{context.activity.map((a, i) => <li key={`${a.createdAt}-${i}`} className="break-words">{a.kind === 'stage' ? `${stage(a.fromStageId)} → ${stage(a.toStageId)}` : `${a.outcome}: ${a.text} ${a.dueDate} ${a.ownerName}`} — {a.actorName} <time dateTime={a.createdAt}>{a.createdAt}</time></li>)}</ol>}{context.activityPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage - 1}`}>{t('Previous', 'Anterior')}</a>} {context.activityHasMore && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage + 1}`}>{t('Next', 'Siguiente')}</a>}</section>
  </div>
}
