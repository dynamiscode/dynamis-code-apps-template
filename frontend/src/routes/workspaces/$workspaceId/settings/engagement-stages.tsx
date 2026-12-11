import { Alert } from '../../../../components/ui/alert'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Toggle } from '@ui-sdk/react/toggle'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  archiveEngagementStage,
  createEngagementStage,
  handleEngagementStagesNative,
  loadEngagementStages,
  reorderEngagementStages,
  setEngagementStageLabel,
} from '../../../../server/engagement-stages'
import type { EngagementStageItem } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'
type StageKind = 'open' | 'won' | 'lost'

const KINDS: StageKind[] = ['open', 'won', 'lost']

// Legacy engagement-stage strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Engagement stages', shortTitle: 'Stages', setup: 'Workspace setup', back: 'Back to engagements',
    help: 'Stages group engagements from open to won or lost. Reorder within a group or move a stage to another group.',
    signedOut: 'Sign in to manage engagement stages.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    label: 'Work item label (leave empty to reset)', saveLabel: 'Save label',
    name: 'Name', kind: 'Kind', add: 'Add stage', adding: 'Adding stage…',
    stageExamplesHint: 'Choose an example or enter your own stage name.',
    exampleDiscovery: 'Discovery', exampleProposal: 'Proposal', exampleDelivery: 'Delivery',
    open: 'Open', won: 'Won', lost: 'Lost',
    status: 'Status', active: 'Active', archived: 'Archived',
    up: 'Move up', down: 'Move down', moveTo: 'Move to', moveStage: 'Move stage',
    archive: 'Archive', archiveNoRestore: 'Archived stages cannot currently be restored. Work can still be moved out.',
    archiveConsequence: 'I understand work stays in this stage, but no work can be moved into it:',
    archiveConfirm: 'Confirm archive', cancel: 'Cancel',
    confirmMoveTitle: 'Confirm stage group change', stage: 'Stage', oldKind: 'Current group', newKind: 'New group',
    affectedCount: 'Affected engagements',
    moveConsequence: 'This changes how these engagements are classified on the dashboard and in the queue. Engagements and their history are preserved.',
    confirmMoveCheckbox: 'I confirm this group change.', confirmMove: 'Confirm stage group change',
    saved: 'Engagement stages saved.',
    invalid: 'Enter a valid name and kind.', invalidLabel: 'Enter a label of at most 100 characters.',
    stale: 'Stages or the number of affected engagements changed. Review the current stages and try again.',
    invalidMove: 'This stage move is not valid. Review the stages and try again.',
    archiveConfirmationRequired: 'Confirm the consequences before archiving this stage.',
    failure: 'The engagement stages could not be saved. Review the current stages and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No stages yet.', filteredEmpty: 'No stages match this status.',
  },
  es: {
    title: 'Etapas de gestión', shortTitle: 'Etapas', setup: 'Configuración del espacio de trabajo', back: 'Volver a gestiones',
    help: 'Las etapas agrupan las gestiones de abiertas a ganadas o perdidas. Reordena dentro de un grupo o mueve una etapa a otro grupo.',
    signedOut: 'Inicia sesión para administrar las etapas de gestión.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    label: 'Nombre del trabajo (dejar vacío para restablecer)', saveLabel: 'Guardar nombre',
    name: 'Nombre', kind: 'Tipo', add: 'Añadir etapa', adding: 'Añadiendo etapa…',
    stageExamplesHint: 'Elige un ejemplo o introduce tu propio nombre de etapa.',
    exampleDiscovery: 'Descubrimiento', exampleProposal: 'Propuesta', exampleDelivery: 'Ejecución',
    open: 'Abierta', won: 'Ganada', lost: 'Perdida',
    status: 'Estado', active: 'Activa', archived: 'Archivada',
    up: 'Subir', down: 'Bajar', moveTo: 'Mover a', moveStage: 'Mover etapa',
    archive: 'Archivar', archiveNoRestore: 'Actualmente no se pueden restaurar las etapas archivadas. Las gestiones todavía se pueden mover fuera de ellas.',
    archiveConsequence: 'Entiendo que las gestiones permanecen en esta etapa, pero no se pueden mover gestiones a ella:',
    archiveConfirm: 'Confirmar archivo', cancel: 'Cancelar',
    confirmMoveTitle: 'Confirmar cambio de grupo de etapa', stage: 'Etapa', oldKind: 'Grupo actual', newKind: 'Nuevo grupo',
    affectedCount: 'Gestiones afectadas',
    moveConsequence: 'Esto cambia la clasificación de estas gestiones en el panel y la cola. Las gestiones y su historial se conservan.',
    confirmMoveCheckbox: 'Confirmo este cambio de grupo.', confirmMove: 'Confirmar cambio de grupo de etapa',
    saved: 'Etapas de gestión guardadas.',
    invalid: 'Introduce un nombre y tipo válidos.', invalidLabel: 'Introduce un nombre de hasta 100 caracteres.',
    stale: 'Las etapas o el número de gestiones afectadas cambiaron. Revisa las etapas actuales y vuelve a intentarlo.',
    invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
    archiveConfirmationRequired: 'Confirma las consecuencias antes de archivar esta etapa.',
    failure: 'Las etapas de gestión no se pudieron guardar. Revisa las etapas actuales e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay etapas.', filteredEmpty: 'No hay etapas que coincidan con este estado.',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/engagement-stages')({
  head: () => ({ meta: [{ title: 'Engagement stages' }] }),
  server: { handlers: { POST: ({ request, params }) => handleEngagementStagesNative(request, params.workspaceId) } },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadEngagementStages({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: EngagementStagesPage,
})

type PendingMove = { stage: EngagementStageItem; newKind: StageKind; beforeId: string; count: number }

function EngagementStagesPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [newName, setNewName] = useState('')
  const [newKind, setNewKind] = useState<StageKind>('open')
  const [labelDraft, setLabelDraft] = useState<string | null>(null)
  const [showArchived, setShowArchived] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  const [confirmArchiveId, setConfirmArchiveId] = useState('')
  const [archiveChecked, setArchiveChecked] = useState<Record<string, boolean>>({})
  const [pendingMove, setPendingMove] = useState<PendingMove | null>(null)
  const [moveChecked, setMoveChecked] = useState(false)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context = data.status === 'ok' ? data.context : null

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`
  const stagesAction = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
  const stages = context?.stages ?? []
  const hasArchived = stages.some((stage) => stage.archived)
  const visible = stages.filter((stage) => stage.archived === showArchived)
  const groupOf = (kind: StageKind) => visible.filter((stage) => stage.kind === kind)

  function showProblem(code: string | undefined, status: number, target: string) {
    setErrorTarget('')
    if (code === 'stage-invalid') {
      setError(labels.invalid); setErrorTarget(target); return
    }
    if (code === 'stage-label-invalid') {
      setError(labels.invalidLabel); setErrorTarget('label'); return
    }
    if (code === 'engagement-stages-stale') {
      setError(labels.stale); void router.invalidate(); return
    }
    if (code === 'invalid-stage-move') {
      setError(labels.invalidMove); void router.invalidate(); return
    }
    if (code === 'archive-confirmation-required') {
      setError(labels.archiveConfirmationRequired); return
    }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    clearNotice()
    setBusy('create')
    try {
      const outcome = await createEngagementStage({ data: { workspaceId, name: newName, kind: newKind, csrf } })
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setNewName('')
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, 'new')
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onSaveLabel(event: FormEvent) {
    event.preventDefault()
    clearNotice()
    setBusy('label')
    try {
      const outcome = await setEngagementStageLabel({ data: { workspaceId, label: labelDraft ?? context?.label ?? '', csrf } })
      if (outcome.status === 200 && outcome.result) {
        setLabelDraft(null)
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, 'label')
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function reorder(stage: EngagementStageItem, kind: StageKind, beforeId: string, confirmMove: boolean, count: number) {
    clearNotice()
    setBusy(stage.id)
    try {
      const outcome = await reorderEngagementStages({
        data: { workspaceId, stageId: stage.id, kind, beforeId, snapshot: context?.snapshot ?? '', confirmMove, count, csrf },
      })
      if (outcome.status === 200 && outcome.result) {
        if (outcome.result.confirmationRequired) {
          setPendingMove({ stage, newKind: kind, beforeId, count: outcome.result.count })
          setMoveChecked(false)
        } else {
          setPendingMove(null)
          setSaved(true)
          await router.invalidate()
        }
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, stage.id)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onArchive(stage: EngagementStageItem) {
    clearNotice()
    setBusy(stage.id)
    try {
      const outcome = await archiveEngagementStage({ data: { workspaceId, stageId: stage.id, confirm: true, csrf } })
      if (outcome.status === 200 && outcome.result) {
        setConfirmArchiveId('')
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, stage.id)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  const failedNew = error !== null && errorTarget === 'new'
  const fieldProps = (target: string) => ({
    'aria-invalid': error !== null && errorTarget === target ? true : undefined,
    'aria-describedby': error !== null && errorTarget === target ? 'engagement-stage-error' : undefined,
  })
  const kindLabel = (kind: string) => labels[kind] ?? kind
  const nativeHidden = (operation: string, extra: Record<string, string>) => (
    <>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="operation" value={operation} />
      {Object.entries(extra).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
    </>
  )
  const nativeStageForms = (stage: EngagementStageItem, kind: StageKind, index: number, group: EngagementStageItem[]) => (
    <noscript>
      {context?.canUpdate ? (
        <div className="mt-3 flex flex-wrap gap-2">
          {index > 0 ? (
            <form method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind, beforeId: group[index - 1]?.id ?? '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.up}: ${stage.name}`}>{labels.up}</button>
            </form>
          ) : null}
          {index < group.length - 1 ? (
            <form method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind, beforeId: group[index + 2]?.id ?? '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.down}: ${stage.name}`}>{labels.down}</button>
            </form>
          ) : null}
          {KINDS.filter((target) => target !== kind).map((target) => (
            <form key={target} method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind: target, beforeId: '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.moveTo} ${kindLabel(target)}: ${stage.name}`}>{labels.moveTo} {kindLabel(target)}</button>
            </form>
          ))}
        </div>
      ) : null}
      {context?.canArchive ? (
        <details className="mt-3">
          <summary>{labels.archive} {stage.name}</summary>
          <form method="post" action={stagesAction}>
            {nativeHidden('archive', { stageId: stage.id })}
            <p>{labels.archiveNoRestore}</p>
            <p><label><input type="checkbox" name="confirm" value="yes" required /> {labels.archiveConsequence} {stage.name}</label></p>
            <p><button type="submit" className="min-h-11">{labels.archiveConfirm}</button></p>
          </form>
        </details>
      ) : null}
    </noscript>
  )

  return (
    <div className="flex flex-col gap-4">
      <a className="cursor-pointer underline w-fit" href={engagementsHref}>{labels.back}</a>
      <header>
        <p className="text-sm opacity-80">{labels.setup}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      <section className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl" aria-labelledby="engagement-stages-heading">
        <h2 id="engagement-stages-heading" className="text-xl font-bold">{labels.shortTitle}</h2>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <Alert variant="success" role="status" className="mt-4">
            <span>{labels.saved}</span>
          </Alert>
        ) : null}

        {error ? (
          <Alert variant="destructive" ref={errorRef} id="engagement-stage-error" tabIndex={-1} role="alert" className="mt-4 outline-none">
            <span>{error}</span>
          </Alert>
        ) : null}

        {context?.canManageLabel ? (
          <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`} className="mt-4 flex max-w-xl flex-col gap-3" noValidate onSubmit={(event) => void onSaveLabel(event)}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="label" />
            <div>
              <label htmlFor="engagement-stage-label" className="block font-medium">{labels.label}</label>
              <Input
                id="engagement-stage-label" name="label" type="text" maxLength={100} autoComplete="off"
                value={labelDraft ?? context.label}
                onChange={(event) => setLabelDraft(event.target.value)}
                {...fieldProps('label')}
                className="mt-1 min-h-11 w-full"
              />
            </div>
            <div>
              <Button type="submit" className="min-h-11" disabled={busy !== null}>
                {labels.saveLabel}
              </Button>
            </div>
          </form>
        ) : context?.label ? (
          <p className="mt-4">{context.label}</p>
        ) : null}

        {context?.canCreate ? (
          <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`} className="mt-6 flex max-w-xl flex-col gap-3" noValidate onSubmit={(event) => void onCreate(event)}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="create" />
            <div>
              <label htmlFor="engagement-stage-name" className="block font-medium">{labels.name}</label>
              <Input
                id="engagement-stage-name" name="name" type="text" maxLength={200} required autoComplete="off"
                autoFocus={failedNew}
                aria-invalid={failedNew ? true : undefined}
                aria-describedby={failedNew ? 'engagement-stage-name-hint engagement-stage-error' : 'engagement-stage-name-hint'}
                list="engagement-stage-name-examples"
                value={newName}
                onChange={(event) => setNewName(event.target.value)}
                className="mt-1 min-h-11 w-full"
              />
              <p id="engagement-stage-name-hint" className="mt-1 text-sm opacity-80">{labels.stageExamplesHint}</p>
              <datalist id="engagement-stage-name-examples">
                <option value={labels.exampleDiscovery} />
                <option value={labels.exampleProposal} />
                <option value={labels.exampleDelivery} />
              </datalist>
            </div>
            <div>
              <label htmlFor="engagement-stage-kind" className="block font-medium">{labels.kind}</label>
              <NativeSelect
                id="engagement-stage-kind" name="kind" required
                value={newKind}
                onChange={(event) => setNewKind(event.target.value as StageKind)}
                className="mt-1 min-h-11 w-full"
              >
                {KINDS.map((kind) => (
                  <option key={kind} value={kind}>{kindLabel(kind)}</option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <Button type="submit" className="min-h-11" disabled={busy !== null}>
                {busy === 'create' ? labels.adding : labels.add}
              </Button>
            </div>
          </form>
        ) : null}

        {hasArchived ? (
          <div className="mt-6 flex flex-wrap items-center gap-2">
            <span>{labels.status}:</span>
            <Toggle
              className={buttonVariants({ variant: showArchived ? 'outline' : 'default', size: 'sm', className: 'min-h-11' })}
              pressed={!showArchived}
              onPressedChange={() => { setShowArchived(false); setConfirmArchiveId('') }}
            >
              {labels.active}
            </Toggle>
            <Toggle
              className={buttonVariants({ variant: showArchived ? 'default' : 'outline', size: 'sm', className: 'min-h-11' })}
              pressed={showArchived}
              onPressedChange={() => { setShowArchived(true); setConfirmArchiveId('') }}
            >
              {labels.archived}
            </Toggle>
          </div>
        ) : null}

        {pendingMove ? (
          <Alert variant="warning" role="alertdialog" aria-labelledby="confirm-stage-move-title" className="mt-6 outline-none">
            <div className="flex w-full flex-col items-start gap-2">
            <h3 id="confirm-stage-move-title" className="text-lg font-bold">{labels.confirmMoveTitle}</h3>
            <dl className="mt-2 grid gap-1">
              <div className="flex gap-2"><dt className="font-medium">{labels.stage}</dt><dd>{pendingMove.stage.name}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.oldKind}</dt><dd>{kindLabel(pendingMove.stage.kind)}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.newKind}</dt><dd>{kindLabel(pendingMove.newKind)}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.affectedCount}</dt><dd>{pendingMove.count}</dd></div>
            </dl>
            <p className="mt-2">{labels.moveConsequence}</p>
            <form
              method="post"
              action={stagesAction}
              onSubmit={(event) => {
                event.preventDefault()
                void reorder(pendingMove.stage, pendingMove.newKind, pendingMove.beforeId, true, pendingMove.count)
              }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="reorder" />
              <input type="hidden" name="stageId" value={pendingMove.stage.id} />
              <input type="hidden" name="kind" value={pendingMove.newKind} />
              <input type="hidden" name="beforeId" value={pendingMove.beforeId} />
              <input type="hidden" name="snapshot" value={context?.snapshot ?? ''} />
              <input type="hidden" name="confirmMove" value="true" />
              <input type="hidden" name="count" value={pendingMove.count} />
            <label className="mt-3 flex items-center gap-2">
              <Checkbox
                name="confirm"
                value="yes"
                required
                checked={moveChecked}
                onChange={(event) => setMoveChecked(event.target.checked)}
              />
              <span>{labels.confirmMoveCheckbox}</span>
            </label>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button
                type="submit" className="min-h-11" disabled={busy !== null}
              >
                {labels.confirmMove}
              </Button>
              <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setPendingMove(null)}>
                {labels.cancel}
              </Button>
            </div>
            </form>
            </div>
          </Alert>
        ) : null}

        {visible.length === 0 ? (
          <p className="mt-4 text-sm opacity-80">{stages.length === 0 ? labels.none : labels.filteredEmpty}</p>
        ) : (
          KINDS.filter((kind) => groupOf(kind).length > 0).map((kind) => {
            const group = groupOf(kind)
            return (
              <section key={kind} className="mt-6" aria-labelledby={`stage-group-${kind}`}>
                <h3 id={`stage-group-${kind}`} className="text-lg font-bold">{kindLabel(kind)}</h3>
                <ul className="mt-2 grid list-none gap-3 p-0">
                  {group.map((stage, index) => (
                    <li key={stage.id} className="settings-record flex flex-col rounded-2xl  bg-muted px-4 py-3">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <span className="min-w-0 font-medium">{stage.name}</span>
                        {stage.archived ? <Badge >{labels.archived}</Badge> : null}
                      </div>
                      {!stage.archived && (context?.canUpdate || context?.canArchive) ? (
                        <div className="mt-3 flex flex-wrap gap-2">
                          {context.canUpdate ? (
                            <>
                              <Button
                                type="button" variant="outline" className="min-h-11" disabled={busy !== null || index === 0}
                                aria-label={`${labels.up}: ${stage.name}`}
                                onClick={() => void reorder(stage, kind, group[index - 1]?.id ?? '', false, 0)}
                              >
                                {labels.up}
                              </Button>
                              <Button
                                type="button" variant="outline" className="min-h-11" disabled={busy !== null || index === group.length - 1}
                                aria-label={`${labels.down}: ${stage.name}`}
                                onClick={() => void reorder(stage, kind, group[index + 2]?.id ?? '', false, 0)}
                              >
                                {labels.down}
                              </Button>
                              {KINDS.filter((target) => target !== kind).map((target) => (
                                <Button
                                  key={target}
                                  type="button" variant="ghost" className="min-h-11" disabled={busy !== null}
                                  aria-label={`${labels.moveTo} ${kindLabel(target)}: ${stage.name}`}
                                  onClick={() => void reorder(stage, target, '', false, 0)}
                                >
                                  {labels.moveTo} {kindLabel(target)}
                                </Button>
                              ))}
                            </>
                          ) : null}
                          {context.canArchive ? (
                            <Button
                              type="button" variant="ghost" className="min-h-11" disabled={busy !== null}
                              aria-label={`${labels.archive}: ${stage.name}`}
                              aria-expanded={confirmArchiveId === stage.id}
                              onClick={() => setConfirmArchiveId(confirmArchiveId === stage.id ? '' : stage.id)}
                            >
                              {labels.archive} {stage.name}
                            </Button>
                          ) : null}
                        </div>
                      ) : null}
                      {!stage.archived ? nativeStageForms(stage, kind, index, group) : null}
                      {confirmArchiveId === stage.id && context?.canArchive && !stage.archived ? (
                        <Alert variant="warning" role="alert" className="mt-3 outline-none">
                          <form
                            method="post"
                            action={stagesAction}
                            className="flex w-full flex-col items-start gap-2"
                            onSubmit={(event) => {
                              event.preventDefault()
                              void onArchive(stage)
                            }}
                          >
                            <input type="hidden" name="csrf" value={csrf} />
                            <input type="hidden" name="locale" value={locale} />
                            <input type="hidden" name="operation" value="archive" />
                            <input type="hidden" name="stageId" value={stage.id} />
                          <p>{labels.archiveNoRestore}</p>
                          <label className="mt-2 flex items-center gap-2">
                            <Checkbox required
                              name="confirm"
                              value="yes"
                              checked={archiveChecked[stage.id] ?? false}
                              onChange={(event) => setArchiveChecked((current) => ({ ...current, [stage.id]: event.target.checked }))}
                            />
                            <span>{labels.archiveConsequence} {stage.name}</span>
                          </label>
                          <div className="mt-3 flex flex-wrap gap-2">
                            <Button
                              type="submit" variant="destructive" className="min-h-11" disabled={busy !== null}
                            >
                              {labels.archiveConfirm}
                            </Button>
                            <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setConfirmArchiveId('')}>
                              {labels.cancel}
                            </Button>
                          </div>
                          </form>
                        </Alert>
                      ) : null}
                    </li>
                  ))}
                </ul>
              </section>
            )
          })
        )}
      </section>
    </div>
  )
}
