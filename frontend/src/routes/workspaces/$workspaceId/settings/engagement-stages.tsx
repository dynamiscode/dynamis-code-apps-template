import { Alert } from '../../../../components/ui/alert'
import { AlertDialog } from '../../../../components/ui/alert-dialog'
import { Dialog } from '../../../../components/ui/dialog'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Toggle } from '../../../../components/ui/toggle'
import { applyProblem, busyFormOptions, CsrfHidden, useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../../lib/auth-redirects'
import { withCommonLabels, useLocale, useLabels } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import {
  archiveEngagementStage,
  createEngagementStage,
  engagementStagesOptions,
  handleEngagementStagesNative,
  renameEngagementStage,
  reorderEngagementStages,
  type EngagementStagesView,
} from '../../../../server/engagement-stages'
import {pageStackClass} from '../../../../lib/table-classes'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import type { EngagementStageItem } from '../../../../server/private-ui-types'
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
import { StageSetup } from '../engagements/-stage-setup'

const KINDS: StageKind[] = ['open', 'won', 'lost']
const NEW_STAGE_ID = '__new_stage__'

// Legacy engagement-stage strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Engagement stages', shortTitle: 'Stages', setup: 'Workspace setup', back: 'Back to engagements',
    help: 'Stages group engagements from open to won or lost. Reorder within a group or move a stage to another group.',
    signedOut: 'Sign in to manage engagement stages.',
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
}, {
    title: 'Etapas de gestión', shortTitle: 'Etapas', setup: 'Configuración del espacio de trabajo', back: 'Volver a gestiones',
    help: 'Las etapas agrupan las gestiones de abiertas a ganadas o perdidas. Reordena dentro de un grupo o mueve una etapa a otro grupo.',
    signedOut: 'Inicia sesión para administrar las etapas de gestión.',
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
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/engagement-stages')({
  head: () => ({ meta: [{ title: 'Engagement stages' }] }),
  server: { handlers: { POST: ({ request, params }) => handleEngagementStagesNative(request, params.workspaceId) } },
  // Reference data: within the gc window revisits reuse this loader's data
  // (shouldReload:false); JS mutations invalidate on success, native POSTs
  // 303-reload the page, so edits never wait out the window.
  staleTime: 60_000,
  gcTime: 60_000,
  shouldReload: false,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: engagement stages is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    const result = await context.queryClient.query(engagementStagesOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: EngagementStagesPage,
})

type PendingMove = { stage: EngagementStageItem; newKind: StageKind; beforeId: string; count: number }

// FORM-22: reorder intent is submit meta (deletion.tsx precedent), not
// form fields synced before submit. 'confirm' carries the pending move's
// count snapshot; initial moves always send count 0 / confirmMove false.
type ReorderMeta =
  | { operation: 'reorder'; stageId: string; kind: StageKind; beforeId: string }
  | { operation: 'confirm'; stageId: string; kind: StageKind; beforeId: string; count: number }

function EngagementStagesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via EngagementStagesContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <EngagementStagesContent workspaceIdNum={workspaceIdNum} loaderData={loaderData} />
}

function EngagementStagesContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: EngagementStagesView }) {
  const params = Route.useParams()
  const navigate = useNavigate()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a client refetch returning it still
  // falls back to the loader-provided view, as before. Form drafts and
  // invalidations below are untouched. Any cold suspend is covered by
  // the route pendingComponent inside the shell.
  const routeWorkspaceId = workspaceIdNum
  const { data: queryData } = useSuspenseQuery(engagementStagesOptions({ workspaceId: routeWorkspaceId }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const locale = useLocale()
  const baseLabels = LABELS[locale]
  const baseEditorLabels = STAGE_EDITOR_COPY[locale]
  const queryClient = useQueryClient()
  const editorRef = useRef<StageEditorHandle>(null)
  const renamingRef = useRef<Set<string>>(new Set())

  const [showArchived, setShowArchived] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  const [confirmArchiveId, setConfirmArchiveId] = useState('')
  const [pendingMove, setPendingMove] = useState<PendingMove | null>(null)
  const [draftNames, setDraftNames] = useState<Record<string, string>>({})
  const [stageErrors, setStageErrors] = useState<Record<string, string>>({})
  const [pendingNew, setPendingNew] = useState<{ name: string; kind: StageKind } | null>(null)
  const [confirmCreateOpen, setConfirmCreateOpen] = useState(false)

  useEffect(() => {
    if (!error) return
    document.getElementById('engagement-stage-error')?.focus()
  }, [error])

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const labels = applyWorkspaceTerms(baseLabels, locale, context?.label, context?.labelPlural)
  const editorLabels = applyWorkspaceTerms(baseEditorLabels, locale, context?.label, context?.labelPlural)

  // FORM-18 array field does not fit reorder: the server RPC moves one stage
  // (stageId/kind/beforeId/snapshot/confirmMove/count) with a confirmation
  // round-trip, so buttons pass the move as submit meta then submit (FORM-22).
  const createForm = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { name: '', kind: 'open' },
    onSubmit: async (value) => {
      clearNotice()
      try {
        const outcome = await createEngagementStage({ data: { workspaceId, name: value.name, kind: value.kind as StageKind, csrf } })
        if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
          createForm.setFieldValue('name', '')
          setPendingNew(null)
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget('new')
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      } finally {
        setConfirmCreateOpen(false)
      }
    },
  }))
  // Busy key is the per-row stage id (from value.stageId), which busyFormOptions' static key cannot express — keep manual set/clear (tokens revoke precedent).
  const archiveForm = useAppForm({
    defaultValues: { stageId: '', confirm: false },
    onSubmit: async ({ value }) => {
      const stage = context?.stages.find((item) => item.id === value.stageId)
      if (!stage) { setError(labels.failure); return }
      clearNotice()
      setBusy(stage.id)
      try {
        const outcome = await archiveEngagementStage({ data: { workspaceId, stageId: stage.id, confirm: true, csrf } })
        if (outcome.status === 200 && outcome.result) {
          setConfirmArchiveId('')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget(stage.id)
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      } finally {
        setBusy(null)
      }
    },
  })
  // Busy key is the per-row stage id (from meta.stageId), which busyFormOptions' static key cannot express — keep manual set/clear (tokens revoke precedent).
  const reorderForm = useAppForm({
    defaultValues: { confirmMove: false },
    onSubmitMeta: { operation: 'reorder', stageId: '', kind: 'open', beforeId: '' } as ReorderMeta,
    onSubmit: async ({ value, meta }) => {
      const stage = context?.stages.find((item) => item.id === meta.stageId)
      if (!stage) { setError(labels.failure); return }
      const confirming = meta.operation === 'confirm'
      clearNotice()
      setBusy(stage.id)
      try {
        const outcome = await reorderEngagementStages({
          data: { workspaceId, stageId: stage.id, kind: meta.kind, beforeId: meta.beforeId, snapshot: context?.snapshot ?? '', confirmMove: confirming ? value.confirmMove : false, count: confirming ? meta.count : 0, csrf },
        })
        if (outcome.status === 200 && outcome.result) {
          if (outcome.result.confirmationRequired) {
            setPendingMove({ stage, newKind: meta.kind, beforeId: meta.beforeId, count: outcome.result.count })
            reorderForm.setFieldValue('confirmMove', false)
          } else {
            setPendingMove(null)
            setSaved(true)
            await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
          }
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget(stage.id)
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      } finally {
        setBusy(null)
      }
    },
  })
  const archiveConfirmed = useSelector(archiveForm.store, (state) => state.values.confirm)
  const savingReorder = useSelector(reorderForm.store, (state) => state.isSubmitting)

  function submitReorder(stageId: string, kind: StageKind, beforeId: string) {
    void reorderForm.handleSubmit({ operation: 'reorder', stageId, kind, beforeId })
  }

  function handleMove(move: StageMove) {
    if (move.stageId === NEW_STAGE_ID) {
      setPendingNew((current) => current && current.kind !== move.kind ? { ...current, kind: move.kind } : current)
      createForm.setFieldValue('kind', move.kind)
      return
    }
    if (!context?.canUpdate) return
    submitReorder(move.stageId, move.kind, move.beforeId)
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
    createForm.setFieldValue('kind', kind)
    requestAnimationFrame(() => editorRef.current?.focusStageName(NEW_STAGE_ID))
  }

  function cancelPendingNew() {
    setConfirmCreateOpen(false)
    setPendingNew(null)
    createForm.setFieldValue('name', '')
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
    createForm.setFieldValue('name', name)
    createForm.setFieldValue('kind', pendingNew.kind)
    setConfirmCreateOpen(true)
  }

  function handleRenameDraft(stageId: string, name: string) {
    if (stageId === NEW_STAGE_ID) {
      setPendingNew((current) => current ? { ...current, name } : current)
      createForm.setFieldValue('name', name)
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
        await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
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
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          codeMap: {
            'stage-invalid': labels.renameInvalid,
            'stage-label-invalid': labels.invalidLabel,
            'engagement-stages-stale': labels.stale,
            'invalid-stage-move': labels.invalidMove,
            'archive-confirmation-required': labels.archiveConfirmationRequired,
          },
          fallback: labels.failure, setError,
          on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
          onMatch: ({ code }) => {
            if (code === 'stage-invalid') {
              setStageErrors((current) => ({ ...current, [stageId]: labels.renameInvalid }))
              if (trigger === 'enter') requestAnimationFrame(() => editorRef.current?.focusStageName(stageId))
            } else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') {
              void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            }
          },
        })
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

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const stagesAction = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
  const stages = data.status === 'ok' ? data.stages : []
  const activeStages = stages.filter((stage) => !stage.archived)
  const archivedStages = stages.filter((stage) => stage.archived)
  const openStages = activeStages.filter((stage) => stage.kind === 'open')
  const needsOpenStage = activeStages.length > 0 && openStages.length === 0
  const hasArchived = archivedStages.length > 0
  const empty = activeStages.length === 0

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

  function openArchive(stageId: string) {
    archiveForm.setFieldValue('stageId', stageId)
    archiveForm.setFieldValue('confirm', false)
    setConfirmArchiveId(stageId)
  }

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

  const kindLabel = (kind: string) => labels[kind] ?? kind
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
          <span>{error}</span>
        </StageEditorNotice>
      ) : null}
    </>
  )

  const moveConfirmation = pendingMove ? (
    <Alert variant="warning" role="alertdialog" aria-labelledby="confirm-stage-move-title" className="mt-4 outline-none">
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
        aria-busy={savingReorder}
        onSubmit={(event) => { event.preventDefault(); const move = pendingMove; if (move) void reorderForm.handleSubmit({ operation: 'confirm', stageId: move.stage.id, kind: move.newKind, beforeId: move.beforeId, count: move.count }) }}
      >
        <CsrfHidden token={csrf} />
        <input type="hidden" name="locale" value={locale} />
        <input type="hidden" name="operation" value="reorder" />
        <input type="hidden" name="stageId" value={pendingMove.stage.id} />
        <input type="hidden" name="kind" value={pendingMove.newKind} />
        <input type="hidden" name="beforeId" value={pendingMove.beforeId} />
        <input type="hidden" name="snapshot" value={context?.snapshot ?? ''} />
        <input type="hidden" name="confirmMove" value="true" />
        <input type="hidden" name="count" value={pendingMove.count} />
      <reorderForm.AppField name="confirmMove">
        {(field) => (
          <field.CheckboxField
            name="confirm"
            value="yes"
            required
            label={labels.confirmMoveCheckbox}
            wrapperClassName="mt-3 flex items-center gap-2"
          />
        )}
      </reorderForm.AppField>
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
  ) : null

  return (
    <div className={pageStackClass}>
      <Link className="cursor-pointer underline w-fit" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link>
      <PageHeader eyebrow={labels.setup} title={labels.title} />
      <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="engagement-stages-heading">
        <h2 id="engagement-stages-heading" className="text-xl font-bold">{labels.shortTitle}</h2>
        <p className="mt-2">{labels.help}</p>

        {moveConfirmation}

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
                  void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
                  void queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId: routeWorkspaceId }] })
                  void queryClient.invalidateQueries({ queryKey: ['new-engagement', { workspaceId: routeWorkspaceId }] })
                }}
                onCreate={() => { void navigate({ to: '/workspaces/$workspaceId/engagements/new', params: { workspaceId: params.workspaceId } }) }}
              />
            ) : (
              <p className="text-sm text-muted-foreground">{labels.none}</p>
            )}
            <div className="flex flex-col gap-2">{notices}</div>
          </div>
        ) : (
          <>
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

            {showArchived ? (
              <div className="mt-6">
                {archivedStages.length === 0 ? (
                  <div className="flex flex-col gap-4">
                    <div className="flex flex-col gap-2">{notices}</div>
                    <p className="text-sm text-muted-foreground">{labels.filteredEmpty}</p>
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
              action={stagesAction}
              className="flex flex-wrap justify-end gap-2"
              onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}
            >
              <CsrfHidden token={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="create" />
              <input type="hidden" name="name" value={pendingNew.name.trim()} />
              <input type="hidden" name="kind" value={pendingNew.kind} />
              <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setConfirmCreateOpen(false)}>
                {labels.cancel}
              </Button>
              <Button type="submit" className="min-h-11" disabled={busy !== null}>
                {busy !== null ? labels.adding : labels.add}
              </Button>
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
                <button type="submit" className={buttonVariants({ className: 'min-h-11' })}>{labels.add}</button>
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
            confirmDisabled={!archiveConfirmed || busy !== null}
            onConfirm={() => archiveForm.handleSubmit()}
            onOpenChange={(nextOpen) => { if (!nextOpen) setConfirmArchiveId('') }}
          >
            <archiveForm.AppField name="confirm">
              {(field) => (
                <field.CheckboxField required
                  name="confirm"
                  value="yes"
                  label={`${labels.archiveConsequence} ${confirmArchiveStage.name}`}
                  wrapperClassName="mt-3 flex items-center gap-2"
                />
              )}
            </archiveForm.AppField>
          </AlertDialog>
        ) : null}
      </section>
    </div>
  )
}
