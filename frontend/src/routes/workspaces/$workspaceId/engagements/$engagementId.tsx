import { Button, buttonVariants } from '../../../../components/ui/button'
import { AskAIButton } from '../../../../components/AskAIButton'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Timeline, TimelineConnector, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '../../../../components/ui/timeline'
import { useRef, useState } from 'react'
import { SelectField, ComboboxField, DateField, useAppForm } from '../../../../lib/app-form'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { engagementDetailOptions, handleEngagementDetailPost, mutateEngagementDetail } from '../../../../server/engagement-detail'
import { EngagementNotesDisplay, EngagementNotesInput } from '../../../../components/engagement-notes'
import { createLabels, useLocale, useLabels } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending, RouteError } from '../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../lib/status-screen'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { actionQueueReturn } from '../../../../lib/action-queue-return'

// catch+prefault: missing/invalid -> 1 (key always present, as manual validator).
// coerce mirrors manual Number(value) (incl. bool/array string edges).
const pageParam = z.coerce.number().int().positive().max(1000000).catch(1).prefault(1)
const engagementDetailSearchSchema = z.object({
  activity_page: pageParam,
  agreement_page: pageParam,
  list: z.string().optional().catch(undefined),
  returnTo: z.string().optional().catch(undefined),
})

const NOTES_LABELS = createLabels({
  formatting: 'Formatting',
  undo: 'Undo',
  redo: 'Redo',
  bold: 'Bold',
  italic: 'Italic',
  underline: 'Underline',
  bulletedList: 'Bulleted list',
  numberedList: 'Numbered list',
  checkList: 'Check list',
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
  bulletedList: 'Lista con viñetas',
  numberedList: 'Lista numerada',
  checkList: 'Lista de verificación',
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
  back_to_action_queue: 'Back to action queue',
}, {
  notFound: 'Gestión no encontrada.',
  notFoundBody: 'No se encontró la gestión solicitada.',
  back: 'Volver a gestiones',
  back_to_action_queue: 'Volver a la cola de acciones',
})

// ROUTER-16 (board/transactions pattern): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.


const DETAIL_LABELS = createLabels({
  unassigned_or_unavailable: "Unassigned or unavailable",
  unavailable: "Unavailable",
  session_expired_sign_in_again: "Session expired. Sign in again.",
  this_record_changed_your_draft_was_not_saved: "This record changed. Your draft was not saved. Reload and review the current values before trying again.",
  unable_to_save_check_your_entries_and_try_ag: "Unable to save. Check your entries and try again.",
  unable_to_save_try_again: "Unable to save. Try again.",
  unassigned: "Unassigned",
  back_to_engagements: "Back to engagements",
  back_to_action_queue: "Back to action queue",
  engagement_saved: "Engagement saved.",
  reload_current_values: "Reload current values",
  edit_name: "Edit name",
  name: "Name",
  save: "Save",
  next_action: "Next action",
  no_next_action: "No next action",
  owner: "Owner",
  edit_next_action: "Edit next action",
  action: "Action",
  due_date: "Due date",
  save_action: "Save action",
  clear_next_action: "Clear next action",
  stage: "Stage",
  move_to: "Move to",
  save_stage: "Save stage",
  assignee: "Assignee",
  save_assignee: "Save assignee",
  notes: "Notes",
  edit_notes: "Edit notes",
  save_notes: "Save notes",
  cancel: "Cancel",
  agreement: "Agreement",
  signed_agreement_recorded: "Signed agreement recorded",
  not_recorded: "Not recorded",
  edit_agreement: "Edit agreement",
  choose_a_file: "Choose a file",
  use_file_id_below: "Use file ID below",
  file_id: "File ID",
  save_agreement: "Save agreement",
  agreement_file_pages: "Agreement file pages",
  changing_pages_discards_unsaved_agreement_ch: "Changing pages discards unsaved agreement changes.",
  previous_files: "Previous files",
  next_files: "Next files",
  quote: "Quote",
  edit_quote: "Edit quote",
  status: "Status",
  amount: "Amount",
  date_sent: "Date sent",
  save_quote: "Save quote",
  activity: "Activity",
  no_activity_yet: "No activity yet.",
  previous: "Previous",
  next: "Next",
}, {
  unassigned_or_unavailable: "Sin asignar o no disponible",
  unavailable: "No disponible",
  session_expired_sign_in_again: "La sesión expiró. Inicia sesión de nuevo.",
  this_record_changed_your_draft_was_not_saved: "Este registro cambió. No se guardó el borrador. Recarga y revisa los valores actuales antes de volver a intentarlo.",
  unable_to_save_check_your_entries_and_try_ag: "No se pudo guardar. Revisa los datos e inténtalo de nuevo.",
  unable_to_save_try_again: "No se pudo guardar. Inténtalo de nuevo.",
  unassigned: "Sin asignar",
  back_to_engagements: "Volver a gestiones",
  back_to_action_queue: "Volver a la cola de acciones",
  engagement_saved: "Gestión guardada.",
  reload_current_values: "Recargar valores actuales",
  edit_name: "Editar nombre",
  name: "Nombre",
  save: "Guardar",
  next_action: "Próxima acción",
  no_next_action: "Sin próxima acción",
  owner: "Responsable",
  edit_next_action: "Editar próxima acción",
  action: "Acción",
  due_date: "Fecha límite",
  save_action: "Guardar acción",
  clear_next_action: "Borrar próxima acción",
  stage: "Etapa",
  move_to: "Mover a",
  save_stage: "Guardar etapa",
  assignee: "Asignado a",
  save_assignee: "Guardar asignación",
  notes: "Notas",
  edit_notes: "Editar notas",
  save_notes: "Guardar notas",
  cancel: "Cancelar",
  agreement: "Acuerdo",
  signed_agreement_recorded: "Acuerdo firmado registrado",
  not_recorded: "No registrado",
  edit_agreement: "Editar acuerdo",
  choose_a_file: "Selecciona un archivo",
  use_file_id_below: "Usar el ID de archivo de abajo",
  file_id: "ID del archivo",
  save_agreement: "Guardar acuerdo",
  agreement_file_pages: "Páginas de archivos del acuerdo",
  changing_pages_discards_unsaved_agreement_ch: "Cambiar de página descarta los cambios no guardados del acuerdo.",
  previous_files: "Archivos anteriores",
  next_files: "Archivos siguientes",
  quote: "Cotización",
  edit_quote: "Editar cotización",
  status: "Estado",
  amount: "Importe",
  date_sent: "Fecha de envío",
  save_quote: "Guardar cotización",
  activity: "Actividad",
  no_activity_yet: "Todavía no hay actividad.",
  previous: "Anterior",
  next: "Siguiente",
})

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/$engagementId')({
  server: { handlers: { POST: ({ request, params }) => handleEngagementDetailPost(request, params.workspaceId, params.engagementId) } },
  validateSearch: engagementDetailSearchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string; engagementId: string }; deps: { activity_page: number; agreement_page: number; list?: string; returnTo?: string }; context: { queryClient: QueryClient } }) => {
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // engagement detail is critical page data and a failed load
    // propagates to the error boundary as before. The suspense read in
    // the component resolves synchronously from this entry on SSR and
    // client nav alike. ROUTER-14 unchanged: signed-out redirects and
    // denied throws notFound() below, before the component renders.
    const result = await context.queryClient.query(
      engagementDetailOptions({ workspaceId: Number(params.workspaceId), engagementId: params.engagementId, activityPage: deps.activity_page, agreementPage: deps.agreement_page }),
    )
    if (result.status === 'signed-out') {
      const query = new URLSearchParams()
      if (deps.activity_page > 1) query.set('activity_page', String(deps.activity_page))
      if (deps.agreement_page > 1) query.set('agreement_page', String(deps.agreement_page))
      if (deps.list) query.set('list', deps.list)
      if (deps.returnTo) query.set('returnTo', deps.returnTo)
      const suffix = query.toString() ? `?${query}` : ''
      throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/${encodeURIComponent(params.engagementId)}${suffix}` })
    }
    // loadEngagementDetail collapses 403/404 to 'denied'; both surface as not-found.
    if (result.status === 'denied') throw notFound()
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
  component: EngagementDetailPage,
  notFoundComponent: () => {
    const params = Route.useParams()
    const search = Route.useSearch()
    const labels = useLabels(NOT_FOUND_LABELS)
    const queueReturn = actionQueueReturn(search.returnTo, params.workspaceId)
    return (
      <DeniedScreen title={labels.notFound} body={labels.notFoundBody}>
        <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
        {queueReturn ? <p className="mt-2"><a className="underline underline-offset-2" href={queueReturn}>{labels.back_to_action_queue}</a></p> : null}
      </DeniedScreen>
    )
  },
})

function EngagementDetailPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const queueReturn = actionQueueReturn(search.returnTo, params.workspaceId)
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
  const labels = applyWorkspaceTerms(DETAIL_LABELS[es ? 'es' : 'en'], es ? 'es' : 'en', context.workItemLabelSingular, context.workItemLabelPlural)
  const member = (id: number) => context.members.find((m) => m.id === id)?.email ?? labels.unassigned_or_unavailable
  const stage = (id: string) => context.stages.find((s) => s.id === id)?.name ?? labels.unavailable
  type Mutation = Parameters<typeof mutateEngagementDetail>[0]['data']['mutation']
  async function submitMutation(mutation: Mutation) {
    if (!csrf) { setError(labels.session_expired_sign_in_again); return }
    setBusy(true); setError(''); setSaved(false)
    try {
      const outcome = await mutateEngagementDetail({ data: { workspaceId: Number(params.workspaceId), engagementId: params.engagementId, csrf, mutation } })
      if (outcome.status >= 200 && outcome.status < 300) { setSaved(true); await queryClient.invalidateQueries({ queryKey: ['engagement-detail', { workspaceId: Number(params.workspaceId), engagementId: params.engagementId }] }) }
      else if (outcome.status === 409) setError(labels.this_record_changed_your_draft_was_not_saved)
      else setError(outcome.problem?.detail ?? labels.unable_to_save_check_your_entries_and_try_ag)
    } catch { setError(labels.unable_to_save_try_again) }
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
  const shell = Route.useRouteContext().shell
  const financeEnabled = shell?.workspaces.some((workspace) => String(workspace.id) === params.workspaceId && workspace.features?.includes('finance') && workspace.permissions?.includes('finance_accounts:read')) ?? false
  const memberItems = [{ value: '0', label: labels.unassigned }, ...context.members.map((m) => ({ value: String(m.id), label: m.email }))]
  const button = (label: string) => <Button variant="secondary" disabled={busy} type="submit" name="_context" value={JSON.stringify({ csrf, revision: item.notesRevision, version: item.actionVersion, stage: item.stageId, locale: context.locale })}>{label}</Button>
  return <div className="space-y-4 min-w-0">
    <section className="relative overflow-hidden rounded-2xl bg-hero-bg p-6 text-hero-text sm:p-8">
      <div aria-hidden className="absolute -right-20 -top-24 size-80 rounded-full bg-hero-glow" />
      <div className="relative flex flex-col gap-2">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-hero-accent">
          <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{labels.back_to_engagements}</Link>
          {queueReturn ? <><span aria-hidden>·</span><a className="underline underline-offset-2" href={queueReturn}>{labels.back_to_action_queue}</a></> : null}
          <span aria-hidden>·</span>
          <a className="underline underline-offset-2" href={`/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(String(item.clientId))}${search.list ? `?${new URLSearchParams({ list: search.list })}` : ''}`}>{item.clientName}</a>
        </p>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex min-w-0 flex-col gap-2">
            <h1 className="break-words text-3xl font-semibold tracking-tight sm:text-4xl">{item.name}</h1>
            <p className="max-w-xl text-base text-hero-text/80">{context.canReadStages ? <>{stage(item.stageId)} · </> : null}{labels.assignee}: {member(item.assigneeId)}{item.nextAction.dueDate ? <> · {labels.due_date}: {item.nextAction.dueDate}</> : null}</p>
          </div>
          <AskAIButton reference={{ kind: 'record', type: 'engagement', id: params.engagementId }} label={item.name} />
          {context.canUpdate && <Collapsible trigger={labels.edit_name} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form method="post" onSubmit={(event) => { event.preventDefault(); void nameForm.handleSubmit() }}><nameForm.AppField name="name">{(field) => <field.TextField label={labels.name} maxLength={200} required />}</nameForm.AppField>{button(labels.save)}</form></Collapsible>}
        </div>
        {saved && <p role="status">{labels.engagement_saved}</p>}
        {error && <div role="alert"><p>{error}</p><Button variant="secondary" type="button" onClick={() => void queryClient.invalidateQueries({ queryKey: ['engagement-detail', { workspaceId: Number(params.workspaceId), engagementId: params.engagementId }] })}>{labels.reload_current_values}</Button></div>}
      </div>
    </section>
    {financeEnabled && <p><a href={`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables?clientId=${encodeURIComponent(String(item.clientId))}&engagementId=${encodeURIComponent(params.engagementId)}`}>{es ? 'Cuentas por cobrar de esta gestión' : 'Receivables for this engagement'}</a></p>}
    {data.offering ? <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card">
      <h2>{es ? 'Solicitud sobre una oferta' : 'Offering request'}</h2>
      <p>{data.offering.name} — {data.offering.variant}</p>
      <p>{data.offering.mode === 'manual' ? (es ? 'Precio a consultar' : 'Price on request') : data.offering.amount === null ? (es ? 'Precio no disponible' : 'Price unavailable') : `${data.offering.amount} ${data.offering.currency}`}</p>
      {data.offering.eligibility ? <p>{data.offering.eligibility}</p> : null}
      <p>{data.offering.recordedAt}</p>
      <p>{es ? 'Información registrada; no es una compra ni un precio vinculante.' : 'Informational snapshot; not a purchase or binding price.'}</p>
    </section> : null}
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.next_action}</h2><p className="break-words">{item.nextAction.text || labels.no_next_action} {item.nextAction.dueDate}</p>{item.nextAction.text && <p>{labels.owner}: {member(item.nextAction.ownerId)}</p>}
      {context.canUpdate && <Collapsible trigger={labels.edit_next_action} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form method="post" onSubmit={(event) => { event.preventDefault(); void nextActionForm.handleSubmit() }}><nextActionForm.AppField name="text">{(field) => <field.TextField label={labels.action} maxLength={5000} />}</nextActionForm.AppField><nextActionForm.AppField name="dueDate">{() => <DateField label={labels.due_date} />}</nextActionForm.AppField><nextActionForm.AppField name="ownerId">{(field) => <ComboboxField label={labels.owner} items={memberItems} />}</nextActionForm.AppField>{button(labels.save_action)}</form></Collapsible>}
      {context.canUpdate && item.nextAction.text && <form method="post" onSubmit={(event) => { event.preventDefault(); void submitMutation({ kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: item.actionVersion, clear: true } }) }}>{button(labels.clear_next_action)}</form>}
    </section>
    {context.canReadStages && <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.stage}</h2><p>{stage(item.stageId)}</p>{context.canUpdate && <form method="post" onSubmit={(event) => { event.preventDefault(); void stageForm.handleSubmit() }}><stageForm.AppField name="stageId">{(field) => <SelectField label={labels.move_to} items={[...context.stages.filter((s) => !s.archived || s.id === item.stageId).map((s) => ({ value: String(s.id), label: s.name, disabled: s.archived }))]} />}</stageForm.AppField>{button(labels.save_stage)}</form>}</section>}
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.assignee}</h2><p>{member(item.assigneeId)}</p>{context.canUpdate && <form method="post" onSubmit={(event) => { event.preventDefault(); void assigneeForm.handleSubmit() }}><assigneeForm.AppField name="assigneeId">{(field) => <ComboboxField label={labels.assignee} items={memberItems} />}</assigneeForm.AppField>{button(labels.save_assignee)}</form>}</section>
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.notes}</h2><EngagementNotesDisplay notes={item.notes} />{context.canUpdate && <Collapsible trigger={labels.edit_notes} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form method="post" onSubmit={(event) => { event.preventDefault(); notesDomValue.current = String(new FormData(event.currentTarget).get('notes') ?? ''); void notesForm.handleSubmit() }}><notesForm.AppField name="notes">{(field) => <div onInput={(event) => { const target = event.target; if (target instanceof HTMLTextAreaElement && target.name === 'notes') field.handleChange(target.value) }}><EngagementNotesInput initial={item.notes} label={labels.notes} labels={NOTES_LABELS[es ? 'es' : 'en']} /></div>}</notesForm.AppField>{button(labels.save_notes)}<Link className={buttonVariants({ variant: 'secondary' })} to="/workspaces/$workspaceId/engagements/$engagementId" params={{ workspaceId: params.workspaceId, engagementId: params.engagementId }}>{labels.cancel}</Link></form></Collapsible>}</section>
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.agreement}</h2><p>{item.agreement.recorded ? labels.signed_agreement_recorded : labels.not_recorded} {item.agreement.fileId}</p>{context.canUpdate && <Collapsible trigger={labels.edit_agreement} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form method="post" onSubmit={(event) => { event.preventDefault(); void agreementForm.handleSubmit() }}><agreementForm.AppField name="recorded">{(field) => <field.CheckboxField label={labels.signed_agreement_recorded} />}</agreementForm.AppField>{context.agreementFilesAvailable && <agreementForm.AppField name="selectedFile">{(field) => <ComboboxField label={labels.choose_a_file} items={[{ value: '', label: labels.use_file_id_below }, ...context.agreementFiles.map((f) => ({ value: String(f.id), label: f.name }))]} />}</agreementForm.AppField>}<agreementForm.AppField name="fileId">{(field) => <field.TextField label={labels.file_id} />}</agreementForm.AppField>{button(labels.save_agreement)}</form></Collapsible>}</section>
    {context.canUpdate && context.agreementFilesAvailable && context.agreementFilesTotal > 100 && <nav aria-label={labels.agreement_file_pages}><p>{labels.changing_pages_discards_unsaved_agreement_ch}</p>{context.agreementFilesPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage - 1}`}>{labels.previous_files}</a>} {context.agreementFilesPage * 100 < context.agreementFilesTotal && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage + 1}`}>{labels.next_files}</a>}</nav>}
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.quote}</h2><p>{item.quote.status} {item.quote.amount} {item.quote.dateSent}</p>{context.canUpdate && <Collapsible trigger={labels.edit_quote} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form method="post" onSubmit={(event) => { event.preventDefault(); void quoteForm.handleSubmit() }}><quoteForm.AppField name="status">{(field) => <SelectField label={labels.status} items={[...['not_sent', 'sent', 'pending', 'accepted', 'declined'].map((s) => ({ value: String(s), label: s.replace('_', ' ') }))]} />}</quoteForm.AppField><quoteForm.AppField name="amount">{(field) => <field.TextField label={labels.amount} />}</quoteForm.AppField><quoteForm.AppField name="dateSent">{() => <DateField label={labels.date_sent} />}</quoteForm.AppField>{button(labels.save_quote)}</form></Collapsible>}</section>
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card"><h2>{labels.activity}</h2>{context.activity.length === 0 ? <p>{labels.no_activity_yet}</p> : <Timeline>{context.activity.map((a, i) => <TimelineItem key={`${a.createdAt}-${i}`}><TimelineMarker /><TimelineConnector /><TimelineTitle className="break-words">{a.kind === 'stage' ? `${stage(a.fromStageId)} → ${stage(a.toStageId)}` : `${a.outcome}: ${a.text} ${a.dueDate} ${a.ownerName}`} — {a.actorName}</TimelineTitle><TimelineTime dateTime={a.createdAt}>{a.createdAt}</TimelineTime></TimelineItem>)}</Timeline>}{context.activityPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage - 1}`}>{labels.previous}</a>} {context.activityHasMore && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage + 1}`}>{labels.next}</a>}</section>
  </div>
}
