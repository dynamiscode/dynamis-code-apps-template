import { cardClass } from '../../../../components/ui/card'
import { Checkbox } from '../../../../components/ui/checkbox'
import { AlertDialog } from '../../../../components/ui/alert-dialog'
import { Dialog } from '../../../../components/ui/dialog'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { StageSetup } from '../engagements/-stage-setup'
import {
  STAGE_EDITOR_COPY,
  StageEditor,
  StageEditorNotice,
  formatStageCopy,
  type StageEditorHandle,
  type StageEditorStage,
  type StageKind,
  type StageMove,
} from '../../../../components/stage-editor'
import {
  archiveEngagementStage,
  createEngagementStage,
  handleEngagementStagesNative,
  loadEngagementStages,
  renameEngagementStage,
  reorderEngagementStages,
  setEngagementStageLabel,
} from '../../../../server/engagement-stages'
import type { EngagementStageItem } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

const KINDS: StageKind[] = ['open', 'won', 'lost']
const NEW_STAGE_ID = '__new_stage__'

// Legacy engagement-stage strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Engagement stages', shortTitle: 'Stages', setup: 'Workspace setup', back: 'Back to engagements',
    help: 'Stages group engagements from open to won or lost. Reorder within a group or move a stage to another group.',
    signedOut: 'Sign in to manage engagement stages.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    label: 'Work item label (leave empty to reset)', saveLabel: 'Save label',
    name: 'Name', kind: 'Kind', add: 'Add stage', adding: 'Adding stage…',
    confirmCreateTitle: 'Create new stage?', confirmCreateBody: 'Add “{name}” to {group} and make it available for engagements?',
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
    renameInvalid: 'Enter a valid stage name.',
    stale: 'Stages or the number of affected engagements changed. Review the current stages and try again.',
    invalidMove: 'This stage move is not valid. Review the stages and try again.',
    archiveConfirmationRequired: 'Confirm the consequences before archiving this stage.',
    failure: 'The engagement stages could not be saved. Review the current stages and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No stages yet.', filteredEmpty: 'No stages match this status.',
    openStageNeeded: 'Add an open stage so engagements can be created.',
  },
  es: {
    title: 'Etapas de gestión', shortTitle: 'Etapas', setup: 'Configuración del espacio de trabajo', back: 'Volver a gestiones',
    help: 'Las etapas agrupan las gestiones de abiertas a ganadas o perdidas. Reordena dentro de un grupo o mueve una etapa a otro grupo.',
    signedOut: 'Inicia sesión para administrar las etapas de gestión.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    label: 'Nombre del trabajo (dejar vacío para restablecer)', saveLabel: 'Guardar nombre',
    name: 'Nombre', kind: 'Tipo', add: 'Añadir etapa', adding: 'Añadiendo etapa…',
    confirmCreateTitle: '¿Crear una etapa nueva?', confirmCreateBody: '¿Añadir «{name}» a {group} y hacerla disponible para las gestiones?',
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
    renameInvalid: 'Introduce un nombre de etapa válido.',
    stale: 'Las etapas o el número de gestiones afectadas cambiaron. Revisa las etapas actuales y vuelve a intentarlo.',
    invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
    archiveConfirmationRequired: 'Confirma las consecuencias antes de archivar esta etapa.',
    failure: 'Las etapas de gestión no se pudieron guardar. Revisa las etapas actuales e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay etapas.', filteredEmpty: 'No hay etapas que coincidan con este estado.',
    openStageNeeded: 'Añade una etapa abierta para poder crear gestiones.',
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
  const editorLabels = STAGE_EDITOR_COPY[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)
  const editorRef = useRef<StageEditorHandle>(null)
  const renamingRef = useRef<Set<string>>(new Set())

  const [pendingNew, setPendingNew] = useState<{ name: string; kind: StageKind } | null>(null)
  const [confirmCreateOpen, setConfirmCreateOpen] = useState(false)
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
  const [draftNames, setDraftNames] = useState<Record<string, string>>({})
  const [stageErrors, setStageErrors] = useState<Record<string, string>>({})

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
  const activeStages = stages.filter((stage) => !stage.archived)
  const archivedStages = stages.filter((stage) => stage.archived)
  const openStages = activeStages.filter((stage) => stage.kind === 'open')
  const needsOpenStage = activeStages.length > 0 && openStages.length === 0
  const hasArchived = archivedStages.length > 0
  const empty = activeStages.length === 0

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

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

  async function submitCreate(event: FormEvent) {
    event.preventDefault()
    if (!pendingNew) return
    clearNotice()
    setBusy('create')
    try {
      const outcome = await createEngagementStage({ data: { workspaceId, name: pendingNew.name.trim(), kind: pendingNew.kind, csrf } })
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setPendingNew(null)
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
      setConfirmCreateOpen(false)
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

  function handleRenameDraft(stageId: string, name: string) {
    if (stageId === NEW_STAGE_ID) {
      setPendingNew((current) => current ? { ...current, name } : current)
      setStageErrors((current) => {
        if (!(NEW_STAGE_ID in current)) return current
        const next = { ...current }
        delete next[NEW_STAGE_ID]
        return next
      })
      if (saved || error) clearNotice()
      return
    }
    setDraftNames((current) => ({ ...current, [stageId]: name }))
    setStageErrors((current) => {
      if (!(stageId in current)) return current
      const next = { ...current }
      delete next[stageId]
      return next
    })
    if (saved || error) clearNotice()
  }

  async function commitRename(stageId: string, rawName: string, trigger: 'enter' | 'blur') {
    if (stageId === NEW_STAGE_ID) {
      if (trigger === 'enter') requestCreateConfirm()
      return
    }
    if (!context?.canUpdate || renamingRef.current.has(stageId)) return
    const stage = context.stages.find((item) => item.id === stageId)
    if (!stage || stage.archived) return
    const name = rawName.trim()
    if (!name) {
      setStageErrors((current) => ({ ...current, [stageId]: editorLabels.stageNameRequired }))
      if (trigger === 'enter') editorRef.current?.focusStageName(stageId)
      return
    }
    if (Array.from(name).length > 200) {
      setStageErrors((current) => ({ ...current, [stageId]: editorLabels.stageNameTooLong }))
      if (trigger === 'enter') editorRef.current?.focusStageName(stageId)
      return
    }
    if (name === stage.name) {
      setDraftNames((current) => {
        if (!(stageId in current)) return current
        const next = { ...current }
        delete next[stageId]
        return next
      })
      setStageErrors((current) => {
        if (!(stageId in current)) return current
        const next = { ...current }
        delete next[stageId]
        return next
      })
      return
    }
    clearNotice()
    renamingRef.current.add(stageId)
    setBusy(stageId)
    try {
      const outcome = await renameEngagementStage({ data: { workspaceId, stageId: stage.id, name, csrf } })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await router.invalidate()
        setDraftNames((current) => {
          if (!(stageId in current)) return current
          const next = { ...current }
          delete next[stageId]
          return next
        })
        setStageErrors((current) => {
          if (!(stageId in current)) return current
          const next = { ...current }
          delete next[stageId]
          return next
        })
        if (trigger === 'enter') requestAnimationFrame(() => editorRef.current?.focusStageName(stageId))
      } else if (outcome.problem) {
        if (outcome.problem.code === 'stage-invalid') {
          setStageErrors((current) => ({ ...current, [stageId]: labels.renameInvalid }))
          if (trigger === 'enter') requestAnimationFrame(() => editorRef.current?.focusStageName(stageId))
        } else {
          showProblem(outcome.problem.code, outcome.status, stageId)
        }
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      renamingRef.current.delete(stageId)
      setBusy(null)
    }
  }

  function openArchive(stageId: string) {
    setArchiveChecked((current) => ({ ...current, [stageId]: false }))
    setConfirmArchiveId(stageId)
  }

  function openCreate(kind: StageKind) {
    clearNotice()
    setConfirmCreateOpen(false)
    setStageErrors((current) => {
      if (!(NEW_STAGE_ID in current)) return current
      const next = { ...current }
      delete next[NEW_STAGE_ID]
      return next
    })
    setPendingNew((current) => ({ name: current?.name ?? '', kind }))
    requestAnimationFrame(() => editorRef.current?.focusStageName(NEW_STAGE_ID))
  }

  function cancelPendingNew() {
    setConfirmCreateOpen(false)
    setPendingNew(null)
    setStageErrors((current) => {
      if (!(NEW_STAGE_ID in current)) return current
      const next = { ...current }
      delete next[NEW_STAGE_ID]
      return next
    })
  }

  function requestCreateConfirm() {
    if (!pendingNew) return
    const name = pendingNew.name.trim()
    if (!name) {
      setStageErrors((current) => ({ ...current, [NEW_STAGE_ID]: editorLabels.stageNameRequired }))
      requestAnimationFrame(() => editorRef.current?.focusStageName(NEW_STAGE_ID))
      return
    }
    if (Array.from(name).length > 200) {
      setStageErrors((current) => ({ ...current, [NEW_STAGE_ID]: editorLabels.stageNameTooLong }))
      requestAnimationFrame(() => editorRef.current?.focusStageName(NEW_STAGE_ID))
      return
    }
    setStageErrors((current) => {
      if (!(NEW_STAGE_ID in current)) return current
      const next = { ...current }
      delete next[NEW_STAGE_ID]
      return next
    })
    setConfirmCreateOpen(true)
  }

  function handleMove(move: StageMove) {
    if (move.stageId === NEW_STAGE_ID) {
      setPendingNew((current) => current && current.kind !== move.kind ? { ...current, kind: move.kind } : current)
      return
    }
    if (!context?.canUpdate) return
    const stage = context.stages.find((item) => item.id === move.stageId)
    if (!stage) return
    void reorder(stage, move.kind, move.beforeId, false, 0)
  }
  const fieldProps = (target: string) => ({
    'aria-invalid': error !== null && errorTarget === target ? true : undefined,
    'aria-describedby': error !== null && errorTarget === target ? 'engagement-stage-error' : undefined,
  })
  const kindLabel = (kind: string) => labels[kind] ?? kind
  const rowErrors: Record<string, string> = {}
  for (const stage of activeStages) {
    const name = draftNames[stage.id] ?? stage.name
    if (!name.trim()) rowErrors[stage.id] = editorLabels.stageNameRequired
    else if (Array.from(name.trim()).length > 200) rowErrors[stage.id] = editorLabels.stageNameTooLong
  }
  Object.assign(rowErrors, stageErrors)
  if (pendingNew && stageErrors[NEW_STAGE_ID]) rowErrors[NEW_STAGE_ID] = stageErrors[NEW_STAGE_ID]
  const editorStages: StageEditorStage[] = activeStages.map((stage) => ({
    id: stage.id,
    name: draftNames[stage.id] ?? stage.name,
    kind: stage.kind,
    archived: false,
    count: stage.count,
  }))
  if (pendingNew) {
    editorStages.push({
      id: NEW_STAGE_ID,
      name: pendingNew.name,
      kind: pendingNew.kind,
      archived: false,
      pending: true,
    })
  }
  const confirmArchiveStage = stages.find((stage) => stage.id === confirmArchiveId)
  const notices = (
    <>
      {saved ? (
        <StageEditorNotice variant="success">
          <span>{labels.saved}</span>
        </StageEditorNotice>
      ) : null}
      {error ? (
        <StageEditorNotice id="engagement-stage-error" variant="destructive">
          <div ref={errorRef} tabIndex={-1} className="outline-none">{error}</div>
        </StageEditorNotice>
      ) : null}
    </>
  )
  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-4 w-fit" href={engagementsHref}>{labels.back}</a>
      <header>
        <p className="text-sm opacity-80">{labels.setup}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      <section className={`${cardClass} settings-panel min-w-0 p-5`} aria-labelledby="engagement-stages-heading">
        <h2 id="engagement-stages-heading" className="text-xl font-bold">{labels.shortTitle}</h2>
        <p className="mt-2">{labels.help}</p>

        {pendingMove ? (
          <div role="alertdialog" aria-labelledby="confirm-stage-move-title" className="mt-6 flex flex-col items-start gap-3 rounded-md border border-border bg-muted p-4">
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
              <button
                type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}
              >
                {labels.confirmMove}
              </button>
              <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null} onClick={() => setPendingMove(null)}>
                {labels.cancel}
              </button>
            </div>
            </form>
          </div>
        ) : null}

        {needsOpenStage ? (
          <div className="mt-4">
            <StageEditorNotice variant="warning">{labels.openStageNeeded}</StageEditorNotice>
          </div>
        ) : null}

        {empty ? (
          <div className="mt-4 flex flex-col gap-4">
            {context?.canCreate ? (
              <StageSetup
                workspaceId={workspaceId}
                locale={locale}
                canReadStages
                onSaved={() => {
                  setSaved(false)
                  void router.invalidate()
                }}
                onCreate={() => {
                  void router.navigate({ to: '/workspaces/$workspaceId/engagements/new', params: { workspaceId: params.workspaceId } })
                }}
              />
            ) : (
              <p className="text-sm opacity-80">{labels.none}</p>
            )}
            <div className="flex flex-col gap-2">{notices}</div>
          </div>
        ) : (
          <>
            {hasArchived ? (
              <div className="mt-6 flex flex-wrap items-center gap-2">
                <span>{labels.status}:</span>
                <button
                  type="button" className={buttonVariants({ variant: showArchived ? 'outline' : 'default', size: 'sm', className: 'min-h-11' })}
                  aria-pressed={!showArchived}
                  onClick={() => { setShowArchived(false); setConfirmArchiveId('') }}
                >
                  {labels.active}
                </button>
                <button
                  type="button" className={buttonVariants({ variant: showArchived ? 'default' : 'outline', size: 'sm', className: 'min-h-11' })}
                  aria-pressed={showArchived}
                  onClick={() => { setShowArchived(true); setConfirmArchiveId('') }}
                >
                  {labels.archived}
                </button>
              </div>
            ) : null}

            {showArchived ? (
              <div className="mt-6">
                {archivedStages.length === 0 ? (
                  <div className="flex flex-col gap-4">
                    <div className="flex flex-col gap-2">{notices}</div>
                    <p className="text-sm opacity-80">{labels.filteredEmpty}</p>
                  </div>
                ) : (
                  <StageEditor
                    mode="manage"
                    stages={[]}
                    archivedStages={archivedStages}
                    labels={editorLabels}
                    readOnly
                    canMove={false}
                    onMove={() => undefined}
                    showGroups={false}
                    showHelp={false}
                    feedback={notices}
                  />
                )}
              </div>
            ) : (
              <div className="mt-6">
                <StageEditor
                  ref={editorRef}
                  mode="manage"
                  stages={editorStages}
                  labels={editorLabels}
                  locked={busy !== null}
                  busy={busy !== null}
                  canMove={Boolean(context?.canUpdate)}
                  onRename={context?.canUpdate || context?.canCreate ? handleRenameDraft : undefined}
                  onRenameCommit={context?.canUpdate || context?.canCreate ? (stageId, name, trigger) => { void commitRename(stageId, name, trigger) } : undefined}
                  canEditRow={(stage) => stage.pending ? Boolean(context?.canCreate) : Boolean(context?.canUpdate)}
                  onMove={handleMove}
                  onAdd={context?.canCreate ? openCreate : undefined}
                  onCancelAdd={context?.canCreate ? cancelPendingNew : undefined}
                  onArchive={context?.canArchive ? openArchive : undefined}
                  rowErrors={rowErrors}
                  feedback={notices}
                  showHelp={Boolean(context?.canUpdate)}
                />
              </div>
            )}
          </>
        )}

        {context?.canManageLabel ? (
          <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`} className="mt-6 flex max-w-xl flex-col gap-3" noValidate onSubmit={(event) => void onSaveLabel(event)}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="label" />
            <div>
              <label htmlFor="engagement-stage-label" className="block font-medium">{labels.label}</label>
              <ShadcnInput
                id="engagement-stage-label" name="label" type="text" maxLength={100} autoComplete="off"
                value={labelDraft ?? context.label}
                onChange={(event) => setLabelDraft(event.target.value)}
                {...fieldProps('label')}
                className="mt-1 min-h-11 w-full"
              />
            </div>
            <div>
              <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                {labels.saveLabel}
              </button>
            </div>
          </form>
        ) : context?.label ? (
          <p className="mt-6">{context.label}</p>
        ) : null}

        {context?.canCreate && pendingNew && confirmCreateOpen ? (
          <Dialog
            open
            onClose={() => { if (busy === null) setConfirmCreateOpen(false) }}
            title={labels.confirmCreateTitle}
            closeLabel={labels.cancel}
            size="sm"
            preventClose={busy !== null}
          >
            <p className="text-sm text-muted-foreground">
              {formatStageCopy(labels.confirmCreateBody, {
                name: pendingNew.name.trim(),
                group: kindLabel(pendingNew.kind),
              })}
            </p>
            <form
              method="post"
              action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`}
              className="flex flex-wrap justify-end gap-2"
              onSubmit={(event) => void submitCreate(event)}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="create" />
              <input type="hidden" name="name" value={pendingNew.name.trim()} />
              <input type="hidden" name="kind" value={pendingNew.kind} />
              <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null} onClick={() => setConfirmCreateOpen(false)}>
                {labels.cancel}
              </button>
              <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                {busy !== null ? labels.adding : labels.add}
              </button>
            </form>
          </Dialog>
        ) : null}

        {context?.canCreate ? (
          <noscript>
            <form method="post" action={stagesAction} className="mt-6 flex max-w-xl flex-col gap-3">
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="create" />
              <div>
                <label htmlFor="engagement-stage-name" className="block font-medium">{labels.name}</label>
                <input id="engagement-stage-name" name="name" type="text" maxLength={200} required autoComplete="off" className="mt-1 min-h-11 w-full" />
              </div>
              <div>
                <label htmlFor="engagement-stage-kind" className="block font-medium">{labels.kind}</label>
                <select id="engagement-stage-kind" name="kind" required className="mt-1 min-h-11 w-full">
                  {KINDS.map((kind) => (
                    <option key={kind} value={kind}>{kindLabel(kind)}</option>
                  ))}
                </select>
              </div>
              <div>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })}>{labels.add}</button>
              </div>
            </form>
          </noscript>
        ) : null}

        {confirmArchiveId && context?.canArchive && confirmArchiveStage && !confirmArchiveStage.archived ? (
          <AlertDialog
            open
            title={`${labels.archive} ${confirmArchiveStage.name}`}
            description={labels.archiveNoRestore}
            confirmLabel={labels.archiveConfirm}
            cancelLabel={labels.cancel}
            confirmVariant="destructive"
            confirmDisabled={!archiveChecked[confirmArchiveId] || busy !== null}
            onConfirm={() => onArchive(confirmArchiveStage)}
            onOpenChange={(open) => { if (!open) setConfirmArchiveId('') }}
          >
            <label className="mt-4 flex items-center gap-2">
              <Checkbox required
                name="confirm"
                value="yes"
                checked={archiveChecked[confirmArchiveId] ?? false}
                onChange={(event) => setArchiveChecked((current) => ({ ...current, [confirmArchiveId]: event.target.checked }))}
              />
              <span>{labels.archiveConsequence} {confirmArchiveStage.name}</span>
            </label>
          </AlertDialog>
        ) : null}
      </section>
    </div>
  )
}
