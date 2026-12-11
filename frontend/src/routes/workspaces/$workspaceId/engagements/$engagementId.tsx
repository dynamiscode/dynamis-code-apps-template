import { Checkbox } from '../../../../components/ui/checkbox'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useRouter } from '@tanstack/react-router'
import { handleEngagementDetailPost, loadEngagementDetail, mutateEngagementDetail } from '../../../../server/engagement-detail'
import { EngagementNotesDisplay, EngagementNotesInput } from '../../../../components/engagement-notes'

const page = (value: unknown) => {
  const n = Number(value)
  return Number.isInteger(n) && n > 0 && n <= 1000000 ? n : 1
}

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/$engagementId')({
  server: { handlers: { POST: ({ request, params }) => handleEngagementDetailPost(request, params.workspaceId, params.engagementId) } },
  validateSearch: (search: Record<string, unknown>) => ({ activity_page: page(search.activity_page), agreement_page: page(search.agreement_page) }),
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !params.engagementId) return { status: 'denied' as const }
    const result = await loadEngagementDetail({ data: { workspaceId, engagementId: params.engagementId, activityPage: deps.activity_page, agreementPage: deps.agreement_page } })
    if (result.status === 'signed-out') throw redirect({ href: `/login?return_to=${encodeURIComponent(`/workspaces/${params.workspaceId}/engagements/${params.engagementId}`)}` })
    return result
  },
  component: EngagementDetailPage,
})

function EngagementDetailPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const router = useRouter()
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  if (data.status !== 'ok') return <section><h1>Engagement unavailable</h1><p>You cannot access this engagement.</p></section>
  const { context, csrf } = data
  const item = context.engagement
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
  const members = <><option value="0">{t('Unassigned', 'Sin asignar')}</option>{context.members.map((m) => <option key={m.id} value={m.id}>{m.email}</option>)}</>
  const button = (label: string) => <Button variant="secondary" disabled={busy} type="submit" name="_context" value={JSON.stringify({ csrf, revision: item.notesRevision, version: item.actionVersion, stage: item.stageId, locale: context.locale })}>{label}</Button>
  return <div className="space-y-4 min-w-0">
    <a className="underline underline-offset-2" href={`/workspaces/${params.workspaceId}/engagements`}>{t('Back to engagements', 'Volver a gestiones')}</a>
    <p><a className="underline underline-offset-2" href={`/workspaces/${params.workspaceId}/clients/${item.clientId}`}>{item.clientName}</a></p>
    <h1>{item.name}</h1>
    {saved && <p role="status">{t('Engagement saved.', 'Gestión guardada.')}</p>}
    {error && <div role="alert"><p>{error}</p><Button variant="secondary" type="button" onClick={() => router.invalidate()}>{t('Reload current values', 'Recargar valores actuales')}</Button></div>}
    {context.canUpdate && <details><summary>{t('Edit name', 'Editar nombre')}</summary><form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'name', body: { name: text(f, 'name') } }))}><label>{t('Name', 'Nombre')} <Input  name="name" defaultValue={item.name} maxLength={200} required /></label>{button(t('Save', 'Guardar'))}</form></details>}
    <section><h2>{t('Next action', 'Próxima acción')}</h2><p className="break-words">{item.nextAction.text || t('No next action', 'Sin próxima acción')} {item.nextAction.dueDate}</p>{item.nextAction.text && <p>{t('Owner', 'Responsable')}: {member(item.nextAction.ownerId)}</p>}
      {context.canUpdate && <details><summary>{t('Edit next action', 'Editar próxima acción')}</summary><form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'next-action', body: { text: text(f, 'text'), dueDate: text(f, 'dueDate'), ownerId: Number(text(f, 'ownerId')), version: item.actionVersion, clear: text(f, 'clear') === '1' } }))}><label>{t('Action', 'Acción')} <Input  name="text" defaultValue={item.nextAction.text} maxLength={5000} /></label><label>{t('Due date', 'Fecha límite')} <Input  type="date" name="dueDate" defaultValue={item.nextAction.dueDate} /></label><label>{t('Owner', 'Responsable')} <NativeSelect name="ownerId" defaultValue={item.nextAction.ownerId}>{members}</NativeSelect></label>{button(t('Save action', 'Guardar acción'))}</form></details>}
      {context.canUpdate && item.nextAction.text && <form method="post" onSubmit={(e) => save(e, () => ({ kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: item.actionVersion, clear: true } }))}>{button(t('Clear next action', 'Borrar próxima acción'))}</form>}
    </section>
    {context.canReadStages && <section><h2>{t('Stage', 'Etapa')}</h2><p>{stage(item.stageId)}</p>{context.canUpdate && <form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'stage', body: { stageId: text(f, 'stageId'), expectedStageId: item.stageId } }))}><label>{t('Move to', 'Mover a')} <NativeSelect name="stageId" defaultValue={item.stageId}>{context.stages.filter((s) => !s.archived || s.id === item.stageId).map((s) => <option key={s.id} value={s.id} disabled={s.archived}>{s.name}</option>)}</NativeSelect></label>{button(t('Save stage', 'Guardar etapa'))}</form>}</section>}
    <section><h2>{t('Assignee', 'Asignado a')}</h2><p>{member(item.assigneeId)}</p>{context.canUpdate && <form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'assignee', body: { assigneeId: Number(text(f, 'assigneeId')) } }))}><label>{t('Assignee', 'Asignado a')} <NativeSelect name="assigneeId" defaultValue={item.assigneeId}>{members}</NativeSelect></label>{button(t('Save assignee', 'Guardar asignación'))}</form>}</section>
    <section><h2>{t('Notes', 'Notas')}</h2><EngagementNotesDisplay notes={item.notes} />{context.canUpdate && <details><summary>{t('Edit notes', 'Editar notas')}</summary><form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'notes', body: { notes: text(f, 'notes'), revision: item.notesRevision } }))}><EngagementNotesInput initial={item.notes} label={t('Notes', 'Notas')} spanish={es} />{button(t('Save notes', 'Guardar notas'))}<a className={buttonVariants({ variant: 'secondary' })} href={`/workspaces/${params.workspaceId}/engagements/${params.engagementId}`}>{t('Cancel', 'Cancelar')}</a></form></details>}</section>
    <section><h2>{t('Agreement', 'Acuerdo')}</h2><p>{item.agreement.recorded ? t('Signed agreement recorded', 'Acuerdo firmado registrado') : t('Not recorded', 'No registrado')} {item.agreement.fileId}</p>{context.canUpdate && <details><summary>{t('Edit agreement', 'Editar acuerdo')}</summary><form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'agreement', body: { recorded: f.has('recorded'), fileId: text(f, 'selectedFile') || text(f, 'fileId') } }))}><label><Checkbox type="checkbox" name="recorded" defaultChecked={item.agreement.recorded} /> {t('Signed agreement recorded', 'Acuerdo firmado registrado')}</label>{context.agreementFilesAvailable && <label>{t('Choose a file', 'Selecciona un archivo')} <NativeSelect name="selectedFile"><option value="">{t('Use file ID below', 'Usar el ID de archivo de abajo')}</option>{context.agreementFiles.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}</NativeSelect></label>}<label>{t('File ID', 'ID del archivo')} <Input  name="fileId" defaultValue={item.agreement.fileId} /></label>{button(t('Save agreement', 'Guardar acuerdo'))}</form></details>}</section>
    {context.canUpdate && context.agreementFilesAvailable && context.agreementFilesTotal > 100 && <nav aria-label={t('Agreement file pages', 'Páginas de archivos del acuerdo')}><p>{t('Changing pages discards unsaved agreement changes.', 'Cambiar de página descarta los cambios no guardados del acuerdo.')}</p>{context.agreementFilesPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage - 1}`}>{t('Previous files', 'Archivos anteriores')}</a>} {context.agreementFilesPage * 100 < context.agreementFilesTotal && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage}&agreement_page=${context.agreementFilesPage + 1}`}>{t('Next files', 'Archivos siguientes')}</a>}</nav>}
    <section><h2>{t('Quote', 'Cotización')}</h2><p>{item.quote.status} {item.quote.amount} {item.quote.dateSent}</p>{context.canUpdate && <details><summary>{t('Edit quote', 'Editar cotización')}</summary><form method="post" onSubmit={(e) => save(e, (f) => ({ kind: 'quote', body: { status: text(f, 'status'), amount: text(f, 'amount'), dateSent: text(f, 'dateSent') } }))}><label>{t('Status', 'Estado')} <NativeSelect name="status" defaultValue={item.quote.status}>{['not_sent', 'sent', 'pending', 'accepted', 'declined'].map((s) => <option key={s} value={s}>{s.replace('_', ' ')}</option>)}</NativeSelect></label><label>{t('Amount', 'Importe')} <Input  name="amount" defaultValue={item.quote.amount} /></label><label>{t('Date sent', 'Fecha de envío')} <Input  type="date" name="dateSent" defaultValue={item.quote.dateSent} /></label>{button(t('Save quote', 'Guardar cotización'))}</form></details>}</section>
    <section><h2>{t('Activity', 'Actividad')}</h2>{context.activity.length === 0 ? <p>{t('No activity yet.', 'Todavía no hay actividad.')}</p> : <ol>{context.activity.map((a, i) => <li key={`${a.createdAt}-${i}`} className="break-words">{a.kind === 'stage' ? `${stage(a.fromStageId)} → ${stage(a.toStageId)}` : `${a.outcome}: ${a.text} ${a.dueDate} ${a.ownerName}`} — {a.actorName} <time dateTime={a.createdAt}>{a.createdAt}</time></li>)}</ol>}{context.activityPage > 1 && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage - 1}`}>{t('Previous', 'Anterior')}</a>} {context.activityHasMore && <a className="underline underline-offset-2" href={`?activity_page=${context.activityPage + 1}`}>{t('Next', 'Siguiente')}</a>}</section>
  </div>
}
