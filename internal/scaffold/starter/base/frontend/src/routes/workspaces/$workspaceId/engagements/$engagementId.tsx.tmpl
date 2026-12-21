import { Checkbox } from '../../../../components/ui/checkbox'
import { Combobox } from '../../../../components/ui/combobox'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { DateInput } from '../../../../components/ui/date-input'
import { buttonVariants } from '../../../../components/ui/button'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Timeline, TimelineConnector, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '../../../../components/ui/timeline'
import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useRouter } from '@tanstack/react-router'
import { loadEngagementDetail, mutateEngagementDetail } from '../../../../server/engagement-detail'
import { EngagementNotesDisplay, EngagementNotesInput } from '../../../../components/engagement-notes'
import { actionQueueReturn } from '../../../../lib/action-queue-return'

const page = (value: unknown) => {
  const n = Number(value)
  return Number.isInteger(n) && n > 0 && n <= 1000000 ? n : 1
}

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/$engagementId')({
  validateSearch: (search: Record<string, unknown>) => ({ activity_page: page(search.activity_page), agreement_page: page(search.agreement_page), list: typeof search.list === 'string' ? search.list : undefined, returnTo: typeof search.returnTo === 'string' ? search.returnTo : undefined }),
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !params.engagementId) return { status: 'denied' as const }
    const result = await loadEngagementDetail({ data: { workspaceId, engagementId: params.engagementId, activityPage: deps.activity_page, agreementPage: deps.agreement_page } })
    if (result.status === 'signed-out') {
      const query = new URLSearchParams()
      if (deps.activity_page > 1) query.set('activity_page', String(deps.activity_page))
      if (deps.agreement_page > 1) query.set('agreement_page', String(deps.agreement_page))
      if (deps.list) query.set('list', deps.list)
      if (deps.returnTo) query.set('returnTo', deps.returnTo)
      const suffix = query.toString() ? `?${query}` : ''
      throw redirect({ href: `/login?return_to=${encodeURIComponent(`/workspaces/${params.workspaceId}/engagements/${params.engagementId}${suffix}`)}` })
    }
    return result
  },
  component: EngagementDetailPage,
})

function EngagementDetailPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const queueReturn = actionQueueReturn(search.returnTo, params.workspaceId)
  const shell = Route.useRouteContext().shell
  const financeEnabled = shell?.workspaces.some((workspace) => String(workspace.id) === params.workspaceId && workspace.features?.includes('finance') && workspace.permissions?.includes('finance_accounts:read')) ?? false
  const router = useRouter()
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  if (data.status !== 'ok') return <section><h1>Engagement unavailable</h1><p>You cannot access this engagement.</p>{queueReturn && <p><a className="underline underline-offset-4" href={queueReturn}>Back to action queue</a></p>}</section>
  const { context, csrf } = data
  const item = context.engagement
  const offering = data.offering
  const es = context.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const member = (id: number) => context.members.find((m) => m.id === id)?.email ?? t('Unassigned or unavailable', 'Sin asignar o no disponible')
  const stage = (id: string) => context.stages.find((s) => s.id === id)?.name ?? t('Unavailable', 'No disponible')
  type Mutation = Parameters<typeof mutateEngagementDetail>[0]['data']['mutation']
  async function save(event: FormEvent<HTMLFormElement>, make: (form: FormData) => Mutation) {
    event.preventDefault()
    if (!csrf) { setError(t('Session expired. Sign in again.', 'La sesión expiró. Inicia sesión de nuevo.')); return }
    const form = new FormData(event.currentTarget)
    setBusy(true); setError(''); setSaved(false)
    try {
      const outcome = await mutateEngagementDetail({ data: { workspaceId: Number(params.workspaceId), engagementId: params.engagementId, csrf, mutation: make(form) } })
      if (outcome.status >= 200 && outcome.status < 300) { setSaved(true); await router.invalidate() }
      else if (outcome.status === 409) setError(t('This record changed. Your draft was not saved. Reload and review the current values before trying again.', 'Este registro cambió. No se guardó el borrador. Recarga y revisa los valores actuales antes de volver a intentarlo.'))
      else setError(outcome.problem?.detail ?? t('Unable to save. Check your entries and try again.', 'No se pudo guardar. Revisa los datos e inténtalo de nuevo.'))
    } catch { setError(t('Unable to save. Try again.', 'No se pudo guardar. Inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  const text = (f: FormData, name: string) => String(f.get(name) ?? '')
  const memberItems = [{ value: '0', label: t('Unassigned', 'Sin asignar') }, ...context.members.map((m) => ({ value: String(m.id), label: m.email }))]
  const button = (label: string) => <button className={buttonVariants({ variant: 'outline' })} disabled={busy} type="submit" name="_context" value={JSON.stringify({ csrf, revision: item.notesRevision, version: item.actionVersion, stage: item.stageId, locale: context.locale })}>{label}</button>
  const offeringSection = offering ? <section><h2>{t('Offering request', 'Solicitud sobre una oferta')}</h2><p>{offering.name} — {offering.variant}</p><p>{offering.mode === 'manual' ? t('Price on request', 'Precio a consultar') : offering.amount === null ? t('Price unavailable', 'Precio no disponible') : `${offering.amount} ${offering.currency}`}</p>{offering.eligibility ? <p>{offering.eligibility}</p> : null}<p>{offering.recordedAt}</p><p>{t('Informational snapshot; not a purchase or binding price.', 'Información registrada; no es una compra ni un precio vinculante.')}</p></section> : null
  return <div className="space-y-4 min-w-0">
    <a className="underline underline-offset-4" href={`/workspaces/${params.workspaceId}/engagements`}>{t('Back to engagements', 'Volver a gestiones')}</a>
    {queueReturn && <p><a className="underline underline-offset-4" href={queueReturn}>{t('Back to action queue', 'Volver a la cola de acciones')}</a></p>}
    <p><a className="underline underline-offset-4" href={`/workspaces/${params.workspaceId}/clients/${item.clientId}${search.list ? `?${new URLSearchParams({ list: search.list })}` : ''}`}>{item.clientName}</a></p>
    {financeEnabled && <p><a href={`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables?clientId=${encodeURIComponent(String(item.clientId))}&engagementId=${encodeURIComponent(params.engagementId)}`}>{t('Receivables for this engagement', 'Cuentas por cobrar de esta gestión')}</a></p>}
    <h1>{item.name}</h1>
    {offeringSection}
    {saved && <p role="status">{t('Engagement saved.', 'Gestión guardada.')}</p>}
    {error && <div role="alert"><p>{error}</p><button className={buttonVariants({ variant: 'outline' })} type="button" onClick={() => router.invalidate()}>{t('Reload current values', 'Recargar valores actuales')}</button></div>}
    {context.canUpdate && <Collapsible trigger={t('Edit name', 'Editar nombre')} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form onSubmit={(e) => save(e, (f) => ({ kind: 'name', body: { name: text(f, 'name') } }))}><label>{t('Name', 'Nombre')} <ShadcnInput  name="name" defaultValue={item.name} maxLength={200} required /></label>{button(t('Save', 'Guardar'))}</form></Collapsible>}
    <section><h2>{t('Next action', 'Próxima acción')}</h2><p className="break-words">{item.nextAction.text || t('No next action', 'Sin próxima acción')} {item.nextAction.dueDate}</p>{item.nextAction.text && <p>{t('Owner', 'Responsable')}: {member(item.nextAction.ownerId)}</p>}
      {context.canUpdate && <Collapsible trigger={t('Edit next action', 'Editar próxima acción')} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form onSubmit={(e) => save(e, (f) => ({ kind: 'next-action', body: { text: text(f, 'text'), dueDate: text(f, 'dueDate'), ownerId: Number(text(f, 'ownerId')), version: item.actionVersion, clear: text(f, 'clear') === '1' } }))}><label>{t('Action', 'Acción')} <ShadcnInput  name="text" defaultValue={item.nextAction.text} maxLength={5000} /></label><label id="next-action-due-date-label">{t('Due date', 'Fecha límite')} <DateInput name="dueDate" aria-labelledby="next-action-due-date-label" defaultValue={item.nextAction.dueDate || null} /></label><label>{t('Owner', 'Responsable')} <Combobox name="ownerId" defaultValue={String(item.nextAction.ownerId)} items={memberItems} /></label>{button(t('Save action', 'Guardar acción'))}</form></Collapsible>}
      {context.canUpdate && item.nextAction.text && <form onSubmit={(e) => save(e, () => ({ kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: item.actionVersion, clear: true } }))}>{button(t('Clear next action', 'Borrar próxima acción'))}</form>}
    </section>
    {context.canReadStages && <section><h2>{t('Stage', 'Etapa')}</h2><p>{stage(item.stageId)}</p>{context.canUpdate && <form onSubmit={(e) => save(e, (f) => ({ kind: 'stage', body: { stageId: text(f, 'stageId'), expectedStageId: item.stageId } }))}><label>{t('Move to', 'Mover a')} <ShadcnSelect name="stageId" defaultValue={item.stageId} items={[...context.stages.filter((s) => !s.archived || s.id === item.stageId).map((s) => ({ value: String(s.id), label: s.name, disabled: s.archived }))]} /></label>{button(t('Save stage', 'Guardar etapa'))}</form>}</section>}
    <section><h2>{t('Assignee', 'Asignado a')}</h2><p>{member(item.assigneeId)}</p>{context.canUpdate && <form onSubmit={(e) => save(e, (f) => ({ kind: 'assignee', body: { assigneeId: Number(text(f, 'assigneeId')) } }))}><label>{t('Assignee', 'Asignado a')} <Combobox name="assigneeId" defaultValue={String(item.assigneeId)} items={memberItems} /></label>{button(t('Save assignee', 'Guardar asignación'))}</form>}</section>
    <section><h2>{t('Notes', 'Notas')}</h2><EngagementNotesDisplay notes={item.notes} />{context.canUpdate && <Collapsible trigger={t('Edit notes', 'Editar notas')} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form onSubmit={(e) => save(e, (f) => ({ kind: 'notes', body: { notes: text(f, 'notes'), revision: item.notesRevision } }))}><EngagementNotesInput initial={item.notes} label={t('Notes', 'Notas')} spanish={es} />{button(t('Save notes', 'Guardar notas'))}<a className={buttonVariants({ variant: 'outline' })} href={`/workspaces/${params.workspaceId}/engagements/${params.engagementId}`}>{t('Cancel', 'Cancelar')}</a></form></Collapsible>}</section>
    <section><h2>{t('Agreement', 'Acuerdo')}</h2><p>{item.agreement.recorded ? t('Signed agreement recorded', 'Acuerdo firmado registrado') : t('Not recorded', 'No registrado')} {item.agreement.fileId}</p>{context.canUpdate && <Collapsible trigger={t('Edit agreement', 'Editar acuerdo')} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form onSubmit={(e) => save(e, (f) => ({ kind: 'agreement', body: { recorded: f.has('recorded'), fileId: text(f, 'selectedFile') || text(f, 'fileId') } }))}><label><Checkbox name="recorded" defaultChecked={item.agreement.recorded} /> {t('Signed agreement recorded', 'Acuerdo firmado registrado')}</label>{context.agreementFilesAvailable && <label>{t('Choose a file', 'Selecciona un archivo')} <Combobox name="selectedFile" items={[{ value: '', label: t('Use file ID below', 'Usar el ID de archivo de abajo') }, ...context.agreementFiles.map((f) => ({ value: String(f.id), label: f.name }))]} /></label>}<label>{t('File ID', 'ID del archivo')} <ShadcnInput  name="fileId" defaultValue={item.agreement.fileId} /></label>{button(t('Save agreement', 'Guardar acuerdo'))}</form></Collapsible>}</section>
    {context.canUpdate && context.agreementFilesAvailable && context.agreementFilesTotal > 100 && <nav aria-label={t('Agreement file pages', 'Páginas de archivos del acuerdo')}><p>{t('Changing pages discards unsaved agreement changes.', 'Cambiar de página descarta los cambios no guardados del acuerdo.')}</p>{context.agreementFilesPage > 1 && <a className="underline underline-offset-4" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage - 1}`}>{t('Previous files', 'Archivos anteriores')}</a>} {context.agreementFilesPage * 100 < context.agreementFilesTotal && <a className="underline underline-offset-4" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage + 1}`}>{t('Next files', 'Archivos siguientes')}</a>}</nav>}
    <section><h2>{t('Quote', 'Cotización')}</h2><p>{item.quote.status} {item.quote.amount} {item.quote.dateSent}</p>{context.canUpdate && <Collapsible trigger={t('Edit quote', 'Editar cotización')} triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden" panelClassName="mt-2"><form onSubmit={(e) => save(e, (f) => ({ kind: 'quote', body: { status: text(f, 'status'), amount: text(f, 'amount'), dateSent: text(f, 'dateSent') } }))}><label>{t('Status', 'Estado')} <ShadcnSelect name="status" defaultValue={item.quote.status} items={[...['not_sent', 'sent', 'pending', 'accepted', 'declined'].map((s) => ({ value: String(s), label: s.replace('_', ' ') }))]} /></label><label>{t('Amount', 'Importe')} <ShadcnInput  name="amount" defaultValue={item.quote.amount} /></label><label>{t('Date sent', 'Fecha de envío')} <DateInput name="dateSent" defaultValue={item.quote.dateSent || null} /></label>{button(t('Save quote', 'Guardar cotización'))}</form></Collapsible>}</section>
    <section><h2>{t('Activity', 'Actividad')}</h2>{context.activity.length === 0 ? <p>{t('No activity yet.', 'Todavía no hay actividad.')}</p> : <Timeline>{context.activity.map((a, i) => <TimelineItem key={`${a.createdAt}-${i}`}><TimelineMarker /><TimelineConnector /><TimelineTitle className="break-words">{a.kind === 'stage' ? `${stage(a.fromStageId)} → ${stage(a.toStageId)}` : `${a.outcome}: ${a.text} ${a.dueDate} ${a.ownerName}`} — {a.actorName}</TimelineTitle><TimelineTime dateTime={a.createdAt}>{a.createdAt}</TimelineTime></TimelineItem>)}</Timeline>}{context.activityPage > 1 && <a className="underline underline-offset-4" href={`?activity_page=${context.activityPage - 1}`}>{t('Previous', 'Anterior')}</a>} {context.activityHasMore && <a className="underline underline-offset-4" href={`?activity_page=${context.activityPage + 1}`}>{t('Next', 'Siguiente')}</a>}</section>
  </div>
}
